// Package providers mengimplementasikan adapter provider AI MyFlow (OpenAI-
// compatible, Anthropic, Ollama, OpenCode Console inference dengan family
// OpenAI Chat Completions/Responses, Anthropic Messages, dan Gemini
// generate-content) dengan streaming SSE/NDJSON, timeout, retry terbatas untuk
// error transient, normalisasi kode error MF-AI-*, dan batas ukuran respons —
// PRD §5.4, AC-008.
package providers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"myflow/internal/apperr"
)

// Batas default adapter.
const (
	DefaultTimeout          = 120 * time.Second
	defaultMaxRetries       = 2
	defaultRetryBaseDelay   = 500 * time.Millisecond
	defaultMaxResponseBytes = 8 << 20
	maxRetryAfter           = 30 * time.Second
	maxErrorMessageLen      = 300
)

// Kind provider yang didukung (sesuai CHECK ai_providers.kind).
const (
	KindOpenAI           = "openai"
	KindAnthropic        = "anthropic"
	KindDeepSeek         = "deepseek"
	KindOpenRouter       = "openrouter"
	KindOllama           = "ollama"
	KindOpenAICompatible = "openai_compatible"
	// KindOpenCode adalah OpenCode Console API inference (satu API key Bearer
	// untuk family OpenAI Chat Completions, Responses, Anthropic Messages, dan
	// Gemini generate-content; model menentukan endpoint family-nya).
	KindOpenCode = "opencode"
)

// Config adalah konfigurasi pembuatan provider. APIKey hanya hidup di memori;
// pemanggil bertanggung jawab mendekripsi dari DPAPI dan tidak pernah
// mencatatnya.
type Config struct {
	ID               string
	Kind             string
	BaseURL          string
	APIKey           string
	Timeout          time.Duration
	MaxRetries       int // 0 = default 2; negatif = tanpa retry
	RetryBaseDelay   time.Duration
	MaxResponseBytes int64
	HTTPClient       *http.Client
}

// Message adalah satu pesan chat.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// JSONSchemaSpec adalah permintaan structured output.
type JSONSchemaSpec struct {
	Name   string
	Schema json.RawMessage
	Strict bool
}

// ChatRequest adalah permintaan chat ke provider.
type ChatRequest struct {
	Model     string
	System    string
	Messages  []Message
	MaxTokens int
	// Temperature nil berarti memakai default provider.
	Temperature *float64
	// JSONSchema non-nil meminta output JSON terstruktur.
	JSONSchema *JSONSchemaSpec
	// SupportsJSONSchema berasal dari konfigurasi model (ai_models).
	SupportsJSONSchema bool
	// SessionID adalah identitas percakapan yang stabil untuk prompt caching
	// dan routing provider (dikirim sebagai x-opencode-session oleh provider
	// OpenCode). Opsional; provider memakai fallback stabil bila kosong.
	SessionID string
}

// Usage adalah pemakaian token yang dilaporkan provider.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

// Chunk adalah delta streaming.
type Chunk struct {
	Delta        string
	Usage        *Usage
	FinishReason string
}

// ChatResult adalah hasil agregat satu panggilan chat.
type ChatResult struct {
	Text         string `json:"text"`
	Usage        Usage  `json:"usage"`
	FinishReason string `json:"finish_reason"`
	Model        string `json:"model"`
}

// ModelInfo adalah satu model yang dilaporkan provider.
type ModelInfo struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// Provider adalah interface adapter provider AI.
type Provider interface {
	ID() string
	ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) (*ChatResult, error)
	TestConnection(ctx context.Context) error
}

// ModelLister adalah kemampuan opsional untuk mendaftar model provider.
type ModelLister interface {
	ListModels(ctx context.Context) ([]ModelInfo, error)
}

// New membuat adapter provider berdasarkan Config. Base URL dapat
// dikonfigurasi (wajib untuk test mock server & endpoint compatible).
func New(cfg Config) (Provider, error) {
	kind := strings.TrimSpace(strings.ToLower(cfg.Kind))
	if !ValidKind(kind) {
		return nil, apperr.Newf(apperr.CodeAIConfig, "Jenis provider AI tidak dikenal: %s", cfg.Kind).
			WithDetail("field", "kind")
	}
	baseURL, err := resolveBaseURL(kind, cfg.BaseURL)
	if err != nil {
		return nil, err
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	maxRetries := cfg.MaxRetries
	if maxRetries == 0 {
		maxRetries = defaultMaxRetries
	}
	if maxRetries < 0 {
		maxRetries = 0
	}
	retryBase := cfg.RetryBaseDelay
	if retryBase <= 0 {
		retryBase = defaultRetryBaseDelay
	}
	maxBytes := cfg.MaxResponseBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxResponseBytes
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{}
	}
	id := cfg.ID
	if id == "" {
		id = kind
	}
	t := &transport{
		client:     client,
		timeout:    timeout,
		maxRetries: maxRetries,
		retryBase:  retryBase,
		maxBytes:   maxBytes,
	}
	switch kind {
	case KindOpenAI, KindDeepSeek, KindOpenRouter, KindOpenAICompatible:
		return &openAICompat{id: id, kind: kind, baseURL: baseURL, apiKey: cfg.APIKey, t: t}, nil
	case KindAnthropic:
		return &anthropicProvider{id: id, baseURL: baseURL, apiKey: cfg.APIKey, t: t}, nil
	case KindOllama:
		return &ollamaProvider{id: id, baseURL: baseURL, apiKey: cfg.APIKey, t: t}, nil
	case KindOpenCode:
		return newOpenCodeProvider(id, baseURL, cfg.APIKey, t), nil
	default:
		return nil, apperr.Newf(apperr.CodeAIConfig, "Jenis provider AI tidak dikenal: %s", cfg.Kind).
			WithDetail("field", "kind")
	}
}

// ValidKind memeriksa apakah kind provider didukung.
func ValidKind(kind string) bool {
	switch kind {
	case KindOpenAI, KindAnthropic, KindDeepSeek, KindOpenRouter, KindOllama, KindOpenAICompatible, KindOpenCode:
		return true
	}
	return false
}

// DefaultBaseURL mengembalikan base URL bawaan untuk kind provider.
func DefaultBaseURL(kind string) string {
	switch kind {
	case KindOpenAI:
		return "https://api.openai.com/v1"
	case KindDeepSeek:
		return "https://api.deepseek.com/v1"
	case KindOpenRouter:
		return "https://openrouter.ai/api/v1"
	case KindAnthropic:
		return "https://api.anthropic.com/v1"
	case KindOllama:
		return "http://localhost:11434"
	case KindOpenCode:
		return openCodeBaseURL
	default:
		return ""
	}
}

func resolveBaseURL(kind, raw string) (string, error) {
	base := strings.TrimSpace(raw)
	if base == "" {
		base = DefaultBaseURL(kind)
	}
	if base == "" {
		return "", apperr.New(apperr.CodeAIConfig, "Base URL wajib diisi untuk provider OpenAI-compatible.").
			WithDetail("field", "baseUrl")
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", apperr.New(apperr.CodeAIConfig, "Base URL provider harus berupa URL http atau https yang valid.").
			WithDetail("field", "baseUrl")
	}
	if u.User != nil {
		return "", apperr.New(apperr.CodeAIConfig, "Base URL tidak boleh memuat kredensial.").
			WithDetail("field", "baseUrl")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", apperr.New(apperr.CodeAIConfig, "Base URL tidak boleh memuat query atau fragmen.").
			WithDetail("field", "baseUrl")
	}
	base = strings.TrimRight(base, "/")
	if kind == KindAnthropic && !strings.HasSuffix(base, "/v1") {
		base += "/v1"
	}
	return base, nil
}

// --- Error normalisasi & retry ---

type requestError struct {
	code       string
	message    string
	retryable  bool
	retryAfter time.Duration
	cause      error
}

func (e *requestError) Error() string { return e.message }
func (e *requestError) Unwrap() error { return e.cause }

func (e *requestError) toAppErr() *apperr.Error {
	ae := apperr.Wrap(e.code, e.message, e.cause)
	return ae
}

func errConfig(msg string, cause error) *requestError {
	return &requestError{code: apperr.CodeAIConfig, message: msg, cause: cause}
}

func errInvalidResponse(cause error) *requestError {
	msg := "Respons provider AI tidak valid."
	if cause != nil {
		msg = "Respons provider AI tidak valid: " + trimMessage(cause.Error())
	}
	return &requestError{code: apperr.CodeAIInvalidResponse, message: msg, cause: cause}
}

func errTimeout(cause error, retryable bool) *requestError {
	return &requestError{
		code:      apperr.CodeAITimeout,
		message:   "Permintaan ke provider AI melewati batas waktu.",
		retryable: retryable,
		cause:     cause,
	}
}

func errUpstream(msg string, retryable bool, cause error) *requestError {
	if msg == "" {
		msg = "Provider AI mengembalikan kesalahan."
	}
	return &requestError{code: apperr.CodeAIUpstream, message: msg, retryable: retryable, cause: cause}
}

// midStreamError menonaktifkan retry untuk error yang terjadi setelah aliran
// mulai dikonsumsi agar delta parsial tidak terkirim dua kali.
func midStreamError(e *requestError) *requestError {
	if e == nil {
		return nil
	}
	cp := *e
	cp.retryable = false
	return &cp
}

func statusRequestError(status int, header http.Header, body []byte) *requestError {
	detail := extractErrorMessage(body)
	msg := fmt.Sprintf("Provider AI menolak permintaan (HTTP %d).", status)
	if detail != "" {
		msg = fmt.Sprintf("Provider AI menolak permintaan (HTTP %d): %s", status, detail)
	}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &requestError{code: apperr.CodeAIAuth, message: "Autentikasi provider AI gagal. Periksa API key.", cause: fmt.Errorf("http %d", status)}
	case status == http.StatusTooManyRequests:
		return &requestError{
			code:       apperr.CodeAIRateLimited,
			message:    "Provider AI membatasi laju permintaan (HTTP 429). Coba lagi nanti.",
			retryable:  true,
			retryAfter: parseRetryAfter(header.Get("Retry-After")),
			cause:      fmt.Errorf("http %d", status),
		}
	case status == http.StatusRequestTimeout || status == http.StatusGatewayTimeout:
		return &requestError{code: apperr.CodeAITimeout, message: "Provider AI melewati batas waktu (HTTP timeout).", retryable: true, cause: fmt.Errorf("http %d", status)}
	case status >= 500:
		return &requestError{code: apperr.CodeAIUpstream, message: msg, retryable: true, cause: fmt.Errorf("http %d", status)}
	default:
		return &requestError{code: apperr.CodeAIUpstream, message: msg, retryable: false, cause: fmt.Errorf("http %d", status)}
	}
}

func parseRetryAfter(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(raw); err == nil {
		if secs < 0 {
			return 0
		}
		d := time.Duration(secs) * time.Second
		if d > maxRetryAfter {
			return maxRetryAfter
		}
		return d
	}
	if t, err := http.ParseTime(raw); err == nil {
		d := time.Until(t)
		if d < 0 {
			return 0
		}
		if d > maxRetryAfter {
			return maxRetryAfter
		}
		return d
	}
	return 0
}

func extractErrorMessage(body []byte) string {
	var parsed struct {
		Error any `json:"error"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil && parsed.Error != nil {
		switch v := parsed.Error.(type) {
		case string:
			return trimMessage(v)
		case map[string]any:
			if m, ok := v["message"].(string); ok {
				return trimMessage(m)
			}
		}
	}
	return ""
}

func trimMessage(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > maxErrorMessageLen {
		return s[:maxErrorMessageLen] + "…"
	}
	return s
}

// transport menangani eksekusi HTTP dengan timeout per percobaan, retry
// backoff eksponensial untuk error transient, dan batas ukuran respons.
type transport struct {
	client     *http.Client
	timeout    time.Duration
	maxRetries int
	retryBase  time.Duration
	maxBytes   int64
}

var errTooLarge = errors.New("respons melebihi batas ukuran")

type countingLimitReader struct {
	r   io.Reader
	n   int64
	max int64
}

func (l *countingLimitReader) Read(p []byte) (int, error) {
	n, err := l.r.Read(p)
	l.n += int64(n)
	if l.n > l.max {
		return n, errTooLarge
	}
	return n, err
}

// do menjalankan request dengan retry. buildReq dipanggil ulang tiap
// percobaan dengan context ber-timeout baru. consume hanya dipanggil untuk
// status 2xx. Error dari consume yang bukan requestError/errTooLarge (mis.
// error emit pemanggil) diteruskan apa adanya tanpa retry.
func (t *transport) do(
	ctx context.Context,
	buildReq func(ctx context.Context) (*http.Request, error),
	consume func(resp *http.Response) error,
) error {
	attempts := t.maxRetries + 1
	for attempt := 0; attempt < attempts; attempt++ {
		retryAfter, err := t.attempt(ctx, buildReq, consume)
		if err == nil {
			return nil
		}
		var re *requestError
		if !errors.As(err, &re) || !re.retryable || attempt == attempts-1 {
			return t.finalize(ctx, err)
		}
		delay := t.retryBase * (1 << attempt)
		if retryAfter > 0 {
			delay = retryAfter
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return errTimeout(ctx.Err(), false).toAppErr()
		case <-timer.C:
		}
	}
	return nil
}

func (t *transport) attempt(
	ctx context.Context,
	buildReq func(ctx context.Context) (*http.Request, error),
	consume func(resp *http.Response) error,
) (time.Duration, error) {
	if err := ctx.Err(); err != nil {
		return 0, errTimeout(err, false)
	}
	attemptCtx, cancel := context.WithTimeout(ctx, t.timeout)
	defer cancel()
	req, err := buildReq(attemptCtx)
	if err != nil {
		return 0, errConfig("Gagal menyiapkan permintaan provider AI.", err)
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return 0, classifyTransportError(ctx, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		re := statusRequestError(resp.StatusCode, resp.Header, body)
		return re.retryAfter, re
	}

	limited := &countingLimitReader{r: io.LimitReader(resp.Body, t.maxBytes+1), max: t.maxBytes}
	origBody := resp.Body
	resp.Body = io.NopCloser(limited)
	err = consume(resp)
	resp.Body = origBody
	if err != nil {
		if errors.Is(err, errTooLarge) {
			return 0, errInvalidResponse(errTooLarge)
		}
		var re *requestError
		if errors.As(err, &re) {
			// Error setelah status 2xx/stream dimulai tidak boleh di-retry:
			// delta parsial mungkin sudah terkirim ke pemanggil.
			return re.retryAfter, midStreamError(re)
		}
		// Error dari emit pemanggil: hormati tanpa retry.
		return 0, err
	}
	return 0, nil
}

func (t *transport) finalize(ctx context.Context, err error) error {
	var re *requestError
	if errors.As(err, &re) {
		return re.toAppErr()
	}
	return err
}

func classifyTransportError(parent context.Context, err error) *requestError {
	if errors.Is(err, context.DeadlineExceeded) || isNetTimeout(err) {
		return errTimeout(err, parent.Err() == nil)
	}
	if errors.Is(err, context.Canceled) {
		return errTimeout(err, false)
	}
	if parent.Err() != nil {
		return errTimeout(parent.Err(), false)
	}
	return errUpstream("Tidak dapat terhubung ke provider AI.", true, err)
}

func isNetTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

// --- SSE ---

var errStopSSE = errors.New("sse selesai")

// readSSE membaca aliran Server-Sent Events dan memanggil onEvent untuk
// setiap event yang memiliki data. Baris komentar (":") dan field tak dikenal
// diabaikan.
func readSSE(r io.Reader, onEvent func(event, data string) error) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var event string
	var data []string
	dispatch := func() error {
		if len(data) == 0 {
			event = ""
			return nil
		}
		payload := strings.Join(data, "\n")
		ev := event
		event = ""
		data = nil
		return onEvent(ev, payload)
	}
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if line == "" {
			if err := dispatch(); err != nil {
				return err
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value, found := strings.Cut(line, ":")
		if !found {
			field = line
			value = ""
		} else {
			value = strings.TrimPrefix(value, " ")
		}
		switch field {
		case "event":
			event = value
		case "data":
			data = append(data, value)
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return dispatch()
}

func isJSONContentType(ct string) bool {
	ct = strings.ToLower(ct)
	return strings.Contains(ct, "application/json") || strings.Contains(ct, "+json")
}

func newJSONRequest(ctx context.Context, method, endpoint string, headers map[string]string, body []byte) (*http.Request, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "MyFlow")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	return req, nil
}

func bearerHeader(apiKey string) map[string]string {
	if apiKey == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + apiKey}
}

func decodeUsage(prompt, completion int) Usage {
	total := prompt + completion
	return Usage{PromptTokens: prompt, CompletionTokens: completion, TotalTokens: total}
}
