package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRedactingHandlerRedactsSensitiveKeys(t *testing.T) {
	var buf bytes.Buffer
	base := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})
	logger := slog.New(NewRedactingHandler(base))

	logger.Info("login attempt",
		"username", "tengku",
		"password", "rahasia123",
		"api_key", "sk-secret",
		"Authorization", "Bearer abc",
		"nested", slog.Group("cfg", "token", "tok-1", "safe", "ok"),
	)
	logger.With("session_token", "xyz").Info("with attrs")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("jumlah log = %d, want 2", len(lines))
	}
	for i, line := range lines {
		for _, leak := range []string{"rahasia123", "sk-secret", "Bearer abc", "tok-1", "xyz"} {
			if strings.Contains(line, leak) {
				t.Errorf("baris %d bocor %q: %s", i, leak, line)
			}
		}
		if !strings.Contains(line, RedactedValue) {
			t.Errorf("baris %d tidak memuat %s: %s", i, RedactedValue, line)
		}
	}

	var first map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("log bukan JSON: %v", err)
	}
	if first["username"] != "tengku" {
		t.Errorf("username termutasi: %v", first["username"])
	}
	if first["password"] != RedactedValue || first["api_key"] != RedactedValue {
		t.Errorf("redaksi gagal: %v %v", first["password"], first["api_key"])
	}
}

func TestIsSensitiveKey(t *testing.T) {
	for _, k := range []string{"password", "user_password", "API_KEY", "access_token", "authorization", "Cookie", "credentials", "client_secret"} {
		if !IsSensitiveKey(k) {
			t.Errorf("%q harus sensitif", k)
		}
	}
	for _, k := range []string{"username", "path", "count", "model"} {
		if IsSensitiveKey(k) {
			t.Errorf("%q tidak boleh sensitif", k)
		}
	}
}

func TestRotatingWriterRotates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "myflow.log")
	w, err := NewRotatingWriter(path, 64, 3)
	if err != nil {
		t.Fatalf("NewRotatingWriter: %v", err)
	}
	chunk := []byte(strings.Repeat("a", 40) + "\n") // 41 byte
	for i := 0; i < 5; i++ {
		if _, err := w.Write(chunk); err != nil {
			t.Fatalf("Write %d: %v", i, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("file aktif tidak ada: %v", err)
	}
	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatalf("arsip .1 tidak ada: %v", err)
	}
	if _, err := os.Stat(path + ".2"); err != nil {
		t.Fatalf("arsip .2 tidak ada: %v", err)
	}
	if _, err := os.Stat(path + ".3"); err == nil {
		t.Fatal("arsip .3 tidak boleh ada (maxFiles=3)")
	}
	info, _ := os.Stat(path)
	if info.Size() > 64 {
		t.Errorf("ukuran file aktif %d melebihi maxBytes 64", info.Size())
	}
}

func TestNewCreatesLogFileAndRedacts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "logs", "myflow.log")
	logger, closer, err := New(Options{FilePath: path, Level: slog.LevelDebug})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	logger.Info("hello", "secret", "jangan-bocor")
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("baca log: %v", err)
	}
	if strings.Contains(string(content), "jangan-bocor") {
		t.Fatalf("secret bocor ke file log: %s", content)
	}
	if !strings.Contains(string(content), "hello") {
		t.Fatalf("log tidak tertulis: %s", content)
	}
}

func TestNewLoggerAsyncFlushesAllEntriesOnClose(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "logs", "myflow.log")
	logger, closer, err := New(Options{FilePath: path, Level: slog.LevelInfo})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	const n = 200
	for i := 0; i < n; i++ {
		logger.Info("baris async", "i", i)
	}
	if err := closer.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("baca log: %v", err)
	}
	if got := strings.Count(string(content), `"msg":"baris async"`); got != n {
		t.Fatalf("entri ter-flush = %d, want %d", got, n)
	}
	// Close berulang aman (idempotent).
	_ = closer.Close()
}

type slowSink struct {
	mu    sync.Mutex
	lines int
}

func (s *slowSink) Write(p []byte) (int, error) {
	time.Sleep(20 * time.Millisecond)
	s.mu.Lock()
	s.lines++
	s.mu.Unlock()
	return len(p), nil
}

func (s *slowSink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lines
}

func TestAsyncWriterNonBlockingDropsWhenFull(t *testing.T) {
	sink := &slowSink{}
	w := newAsyncWriter(sink, 8)
	start := time.Now()
	for i := 0; i < 100; i++ {
		if _, err := w.Write([]byte("baris\n")); err != nil {
			t.Fatalf("Write: %v", err)
		}
	}
	elapsed := time.Since(start)
	if elapsed > 100*time.Millisecond {
		t.Fatalf("Write memblokir selama %v (harus non-blocking)", elapsed)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got := sink.count(); got > 10 {
		t.Fatalf("sink menulis %d baris, want <=10 (buffer 8 + ringkasan drop)", got)
	}
	if w.dropped.Load() == 0 {
		t.Fatal("tidak ada entri yang dihitung dropped saat buffer penuh")
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close kedua: %v", err)
	}
}
