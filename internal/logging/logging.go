// Package logging menyediakan structured logging (slog) dengan rotasi file dan
// redaksi rahasia.
//
// Redaksi wajib (PRD §14.4): key yang mengandung password, passwd, secret,
// token, api_key, authorization, cookie, credential diganti "[REDACTED]",
// termasuk di dalam group.
package logging

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// RedactedValue adalah nilai pengganti untuk atribut sensitif.
const RedactedValue = "[REDACTED]"

var sensitiveFragments = []string{
	"password", "passwd", "secret", "token", "api_key", "apikey",
	"authorization", "cookie", "credential",
}

// IsSensitiveKey melaporkan apakah nama atribut dianggap sensitif.
func IsSensitiveKey(key string) bool {
	lk := strings.ToLower(key)
	for _, f := range sensitiveFragments {
		if strings.Contains(lk, f) {
			return true
		}
	}
	return false
}

// --- Redacting handler ---

type redactHandler struct {
	next slog.Handler
}

// NewRedactingHandler membungkus handler agar atribut sensitif diredaksi.
func NewRedactingHandler(next slog.Handler) slog.Handler {
	return &redactHandler{next: next}
}

func (h *redactHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *redactHandler) Handle(ctx context.Context, r slog.Record) error {
	nr := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		nr.AddAttrs(redactAttr(a))
		return true
	})
	return h.next.Handle(ctx, nr)
}

func (h *redactHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	redacted := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		redacted[i] = redactAttr(a)
	}
	return &redactHandler{next: h.next.WithAttrs(redacted)}
}

func (h *redactHandler) WithGroup(name string) slog.Handler {
	return &redactHandler{next: h.next.WithGroup(name)}
}

func redactAttr(a slog.Attr) slog.Attr {
	if a.Key == "" {
		return a
	}
	a.Value = a.Value.Resolve()
	if a.Value.Kind() == slog.KindGroup {
		group := a.Value.Group()
		out := make([]slog.Attr, len(group))
		for i, ga := range group {
			out[i] = redactAttr(ga)
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(out...)}
	}
	if IsSensitiveKey(a.Key) {
		return slog.String(a.Key, RedactedValue)
	}
	return a
}

// --- Rotating writer ---

// RotatingWriter menulis ke file dengan rotasi berbasis ukuran.
// File aktif: <path>; arsip: <path>.1 … <path>.(maxFiles-1).
type RotatingWriter struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	maxFiles int
	file     *os.File
	size     int64
}

// NewRotatingWriter membuka (atau membuat) file log dengan rotasi.
// maxFiles adalah jumlah total file termasuk file aktif (minimal 1).
// maxBytes adalah ukuran maksimum satu file (minimal 1 byte).
func NewRotatingWriter(path string, maxBytes int64, maxFiles int) (*RotatingWriter, error) {
	if maxBytes <= 0 {
		maxBytes = 5 * 1024 * 1024
	}
	if maxFiles <= 0 {
		maxFiles = 5
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	w := &RotatingWriter{path: path, maxBytes: maxBytes, maxFiles: maxFiles}
	if err := w.open(); err != nil {
		return nil, err
	}
	return w, nil
}

func (w *RotatingWriter) open() error {
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return err
	}
	w.file = f
	w.size = info.Size()
	return nil
}

// Write mengimplementasikan io.Writer.
func (w *RotatingWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.file == nil {
		if err := w.open(); err != nil {
			return 0, err
		}
	}
	if w.size > 0 && w.size+int64(len(p)) > w.maxBytes {
		if err := w.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

func (w *RotatingWriter) rotate() error {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	if w.maxFiles > 1 {
		// Hapus arsip paling lama, lalu geser nama arsip.
		oldest := archivePath(w.path, w.maxFiles-1)
		_ = os.Remove(oldest)
		for i := w.maxFiles - 2; i >= 1; i-- {
			_ = os.Rename(archivePath(w.path, i), archivePath(w.path, i+1))
		}
		_ = os.Rename(w.path, archivePath(w.path, 1))
	} else {
		_ = os.Remove(w.path)
	}
	return w.open()
}

func archivePath(path string, index int) string {
	if index <= 0 {
		return path
	}
	return path + "." + itoa(index)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// Close menutup file log.
func (w *RotatingWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

// --- Async writer (non-blocking) ---

// DefaultAsyncBuffer adalah kapasitas antrean default penulis log async.
const DefaultAsyncBuffer = 2048

// asyncWriter menulis ke sink di goroutine terpisah sehingga pemanggilan log
// tidak pernah memblokir request/task (PRD §15.1). Saat antrean penuh, entri
// dibuang dan dihitung (dropped) lalu diringkas saat Close — backpressure
// tidak boleh menghentikan aplikasi.
type asyncWriter struct {
	mu      sync.RWMutex
	closed  bool
	ch      chan []byte
	done    chan struct{}
	dropped atomic.Int64
}

func newAsyncWriter(inner io.Writer, buffer int) *asyncWriter {
	if buffer <= 0 {
		buffer = DefaultAsyncBuffer
	}
	w := &asyncWriter{ch: make(chan []byte, buffer), done: make(chan struct{})}
	go func() {
		defer close(w.done)
		for buf := range w.ch {
			_, _ = inner.Write(buf)
		}
		if n := w.dropped.Load(); n > 0 {
			summary, _ := json.Marshal(map[string]any{
				"time":  time.Now().UTC().Format(time.RFC3339Nano),
				"level": "WARN",
				"msg":   "log entries dropped (buffer penuh)",
				"count": n,
			})
			_, _ = inner.Write(append(summary, '\n'))
		}
	}()
	return w
}

// Write mengantrekan salinan p tanpa menunggu sink menulis.
func (w *asyncWriter) Write(p []byte) (int, error) {
	buf := make([]byte, len(p))
	copy(buf, p)
	w.mu.RLock()
	defer w.mu.RUnlock()
	if w.closed {
		return len(p), nil
	}
	select {
	case w.ch <- buf:
	default:
		w.dropped.Add(1)
	}
	return len(p), nil
}

// Close menutup antrean dan menunggu seluruh entri tertulis. Aman dipanggil
// berulang; sink inner tidak ditutup di sini (ditutup pemiliknya).
func (w *asyncWriter) Close() error {
	w.mu.Lock()
	if !w.closed {
		w.closed = true
		close(w.ch)
	}
	w.mu.Unlock()
	<-w.done
	return nil
}

// --- Logger constructor ---

// Options mengatur pembuatan logger.
type Options struct {
	// FilePath kosong berarti log hanya ke stderr.
	FilePath   string
	Level      slog.Leveler
	AlsoStderr bool
	MaxBytes   int64
	MaxFiles   int
	// BufferSize adalah kapasitas antrean async (default DefaultAsyncBuffer).
	BufferSize int
}

// New membuat logger terstruktur (JSON) dengan redaksi aktif dan penulisan
// non-blocking (buffer + goroutine penulis). Nilai io.Closer yang dikembalikan
// harus ditutup saat shutdown agar seluruh log ter-flush.
func New(opts Options) (*slog.Logger, io.Closer, error) {
	level := opts.Level
	if level == nil {
		level = slog.LevelInfo
	}
	var writers []io.Writer
	closers := []io.Closer{}
	var rw *RotatingWriter

	if opts.FilePath != "" {
		var err error
		rw, err = NewRotatingWriter(opts.FilePath, opts.MaxBytes, opts.MaxFiles)
		if err != nil {
			return nil, nil, err
		}
		writers = append(writers, rw)
	}
	if opts.AlsoStderr || opts.FilePath == "" {
		writers = append(writers, os.Stderr)
	}

	var sink io.Writer
	if len(writers) == 1 {
		sink = writers[0]
	} else {
		sink = io.MultiWriter(writers...)
	}
	aw := newAsyncWriter(sink, opts.BufferSize)
	closers = append(closers, aw)
	if rw != nil {
		// rw ditutup setelah async writer selesai menulis seluruh antrean.
		closers = append(closers, rw)
	}

	base := slog.NewJSONHandler(aw, &slog.HandlerOptions{Level: level})
	logger := slog.New(NewRedactingHandler(base))
	return logger, &multiCloser{closers: closers}, nil
}

type multiCloser struct {
	closers []io.Closer
}

func (m *multiCloser) Close() error {
	var firstErr error
	for _, c := range m.closers {
		if err := c.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// WithCorrelation menambahkan correlation_id ke logger.
func WithCorrelation(logger *slog.Logger, id string) *slog.Logger {
	if logger == nil {
		return slog.Default()
	}
	return logger.With("correlation_id", id)
}
