package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"myflow/internal/apperr"
)

func requireCode(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error nil, want %s", want)
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("error bukan *apperr.Error: %T %v", err, err)
	}
	if ae.Code != want {
		t.Fatalf("code = %q, want %q (message: %q)", ae.Code, want, ae.Message)
	}
}

func testConfig(kind, baseURL, key string) Config {
	return Config{
		ID:             "prov-1",
		Kind:           kind,
		BaseURL:        baseURL,
		APIKey:         key,
		Timeout:        3 * time.Second,
		RetryBaseDelay: time.Millisecond,
	}
}

func collect(t *testing.T, p Provider, req ChatRequest) (*ChatResult, []Chunk, error) {
	t.Helper()
	var chunks []Chunk
	res, err := p.ChatStream(context.Background(), req, func(c Chunk) error {
		chunks = append(chunks, c)
		return nil
	})
	return res, chunks, err
}

func TestNewRejectsUnknownKindAndBadURL(t *testing.T) {
	if _, err := New(Config{Kind: "zhipu"}); err == nil {
		t.Fatal("kind tidak dikenal harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAIConfig)
	}
	if _, err := New(Config{Kind: "openai_compatible", BaseURL: "ftp://contoh"}); err == nil {
		t.Fatal("skema URL selain http/https harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAIConfig)
	}
	if _, err := New(Config{Kind: "openai_compatible"}); err == nil {
		t.Fatal("openai_compatible tanpa base URL harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAIConfig)
	}
	if _, err := New(Config{Kind: "openai", BaseURL: "http://user:rahasia@localhost"}); err == nil {
		t.Fatal("base URL dengan kredensial harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAIConfig)
	}
}

func TestOpenAICompatStreamingStructuredOutputAndUsage(t *testing.T) {
	var gotAuth, gotPath string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		events := []string{
			`{"model":"gpt-x","choices":[{"delta":{"content":"Halo "},"finish_reason":null}]}`,
			`{"model":"gpt-x","choices":[{"delta":{"content":"dunia"},"finish_reason":null}]}`,
			`{"model":"gpt-x","choices":[{"delta":{},"finish_reason":"stop"}]}`,
			`{"model":"gpt-x","choices":[],"usage":{"prompt_tokens":11,"completion_tokens":7,"total_tokens":18}}`,
		}
		for _, ev := range events {
			fmt.Fprintf(w, "data: %s\n\n", ev)
			flusher.Flush()
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
		flusher.Flush()
	}))
	defer srv.Close()

	p, err := New(testConfig("openai_compatible", srv.URL, "sk-rahasia-123"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if p.ID() != "prov-1" {
		t.Fatalf("ID() = %q", p.ID())
	}
	schema := json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"]}`)
	res, chunks, err := collect(t, p, ChatRequest{
		Model:              "gpt-x",
		System:             "Jawab dalam bahasa Indonesia.",
		Messages:           []Message{{Role: "user", Content: "Halo?"}},
		MaxTokens:          128,
		JSONSchema:         &JSONSchemaSpec{Name: "talk", Schema: schema, Strict: true},
		SupportsJSONSchema: true,
	})
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if gotPath != "/chat/completions" {
		t.Errorf("path = %q, want /chat/completions", gotPath)
	}
	if gotAuth != "Bearer sk-rahasia-123" {
		t.Errorf("Authorization = %q", gotAuth)
	}
	if res.Text != "Halo dunia" {
		t.Errorf("Text = %q", res.Text)
	}
	if res.Usage.PromptTokens != 11 || res.Usage.CompletionTokens != 7 || res.Usage.TotalTokens != 18 {
		t.Errorf("Usage = %+v", res.Usage)
	}
	if res.FinishReason != "stop" {
		t.Errorf("FinishReason = %q", res.FinishReason)
	}
	if len(chunks) != 2 || chunks[0].Delta != "Halo " || chunks[1].Delta != "dunia" {
		t.Errorf("chunks = %+v", chunks)
	}
	if body["model"] != "gpt-x" {
		t.Errorf("body model = %v", body["model"])
	}
	if body["stream"] != true {
		t.Errorf("body stream = %v", body["stream"])
	}
	opts, _ := body["stream_options"].(map[string]any)
	if opts["include_usage"] != true {
		t.Errorf("stream_options = %v", body["stream_options"])
	}
	rf, _ := body["response_format"].(map[string]any)
	if rf["type"] != "json_schema" {
		t.Errorf("response_format = %v", body["response_format"])
	}
	js, _ := rf["json_schema"].(map[string]any)
	if js["name"] != "talk" {
		t.Errorf("json_schema = %v", js)
	}
	msgs, _ := body["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("messages = %v", msgs)
	}
	first, _ := msgs[0].(map[string]any)
	if first["role"] != "system" || first["content"] != "Jawab dalam bahasa Indonesia." {
		t.Errorf("system message = %v", first)
	}
}

func TestOpenAICompatOmitsResponseFormatWhenModelUnsupported(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"{}\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()

	p, err := New(testConfig("openai_compatible", srv.URL, "k"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	res, _, err := collect(t, p, ChatRequest{
		Model:              "m",
		Messages:           []Message{{Role: "user", Content: "x"}},
		JSONSchema:         &JSONSchemaSpec{Name: "x", Schema: json.RawMessage(`{"type":"object"}`)},
		SupportsJSONSchema: false,
	})
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if res.Text != "{}" {
		t.Errorf("Text = %q", res.Text)
	}
	if _, ok := body["response_format"]; ok {
		t.Errorf("response_format tidak boleh dikirim bila model tidak mendukung: %v", body["response_format"])
	}
}

func TestOpenAICompatNonStreamJSONFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"model":"m","choices":[{"message":{"role":"assistant","content":"{\"ok\":true}"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":4,"total_tokens":7}}`)
	}))
	defer srv.Close()
	p, err := New(testConfig("openai_compatible", srv.URL, "k"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	res, chunks, err := collect(t, p, ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if res.Text != `{"ok":true}` || res.Usage.TotalTokens != 7 {
		t.Errorf("res = %+v", res)
	}
	if len(chunks) != 1 || chunks[0].Delta != `{"ok":true}` {
		t.Errorf("chunks = %+v", chunks)
	}
}

func TestAnthropicStreamingSeparateSystemAndUsage(t *testing.T) {
	var gotKey, gotVersion, gotPath string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("anthropic-version")
		gotPath = r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "text/event-stream")
		events := []struct{ event, data string }{
			{"message_start", `{"type":"message_start","message":{"model":"claude-x","usage":{"input_tokens":21,"output_tokens":1}}}`},
			{"content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`},
			{"content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Hai "}}`},
			{"content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"semua"}}`},
			{"content_block_stop", `{"type":"content_block_stop","index":0}`},
			{"message_delta", `{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":9}}`},
			{"message_stop", `{"type":"message_stop"}`},
		}
		for _, ev := range events {
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.event, ev.data)
		}
	}))
	defer srv.Close()

	p, err := New(testConfig("anthropic", srv.URL, "sk-ant-rahasia"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	res, chunks, err := collect(t, p, ChatRequest{
		Model:     "claude-x",
		System:    "Jawab singkat.",
		Messages:  []Message{{Role: "system", Content: "Aturan tambahan."}, {Role: "user", Content: "Halo"}},
		MaxTokens: 256,
	})
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if gotPath != "/v1/messages" {
		t.Errorf("path = %q, want /v1/messages", gotPath)
	}
	if gotKey != "sk-ant-rahasia" {
		t.Errorf("x-api-key = %q", gotKey)
	}
	if gotVersion != "2023-06-01" {
		t.Errorf("anthropic-version = %q", gotVersion)
	}
	if res.Text != "Hai semua" {
		t.Errorf("Text = %q", res.Text)
	}
	if res.Usage.PromptTokens != 21 || res.Usage.CompletionTokens != 9 || res.Usage.TotalTokens != 30 {
		t.Errorf("Usage = %+v", res.Usage)
	}
	if res.FinishReason != "end_turn" {
		t.Errorf("FinishReason = %q", res.FinishReason)
	}
	if len(chunks) != 2 {
		t.Errorf("chunks = %+v", chunks)
	}
	if body["system"] != "Jawab singkat.\n\nAturan tambahan." {
		t.Errorf("system = %v", body["system"])
	}
	msgs, _ := body["messages"].([]any)
	if len(msgs) != 1 {
		t.Fatalf("messages = %v", msgs)
	}
	if m, _ := msgs[0].(map[string]any); m["role"] != "user" {
		t.Errorf("messages[0] = %v", m)
	}
	if body["stream"] != true || body["max_tokens"] != float64(256) {
		t.Errorf("body = %v", body)
	}
}

func TestOllamaNDJSONStructuredFormatAndModels(t *testing.T) {
	var chatBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/chat":
			_ = json.NewDecoder(r.Body).Decode(&chatBody)
			w.Header().Set("Content-Type", "application/x-ndjson")
			fmt.Fprint(w, `{"model":"llama3","message":{"role":"assistant","content":"{\"a\":"},"done":false}`+"\n")
			fmt.Fprint(w, `{"model":"llama3","message":{"role":"assistant","content":"1}"},"done":false}`+"\n")
			fmt.Fprint(w, `{"model":"llama3","done":true,"done_reason":"stop","prompt_eval_count":12,"eval_count":5}`+"\n")
		case "/api/tags":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"models":[{"name":"llama3:latest","model":"llama3:latest"},{"name":"qwen2.5:7b","model":"qwen2.5:7b"}]}`)
		default:
			t.Errorf("path tak terduga: %s", r.URL.Path)
		}
	}))
	defer srv.Close()

	p, err := New(testConfig("ollama", srv.URL, ""))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	schema := json.RawMessage(`{"type":"object","properties":{"a":{"type":"integer"}},"required":["a"]}`)
	res, _, err := collect(t, p, ChatRequest{
		Model:              "llama3",
		System:             "Sistem.",
		Messages:           []Message{{Role: "user", Content: "1?"}},
		MaxTokens:          64,
		JSONSchema:         &JSONSchemaSpec{Name: "x", Schema: schema},
		SupportsJSONSchema: true,
	})
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if res.Text != `{"a":1}` {
		t.Errorf("Text = %q", res.Text)
	}
	if res.Usage.PromptTokens != 12 || res.Usage.CompletionTokens != 5 || res.Usage.TotalTokens != 17 {
		t.Errorf("Usage = %+v", res.Usage)
	}
	if res.FinishReason != "stop" {
		t.Errorf("FinishReason = %q", res.FinishReason)
	}
	format, ok := chatBody["format"].(map[string]any)
	if !ok || format["type"] != "object" {
		t.Errorf("format = %v", chatBody["format"])
	}
	if chatBody["stream"] != true {
		t.Errorf("stream = %v", chatBody["stream"])
	}

	lister, ok := p.(ModelLister)
	if !ok {
		t.Fatal("ollama harus mengimplementasikan ModelLister")
	}
	models, err := lister.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) != 2 || models[0].ID != "llama3:latest" || models[1].ID != "qwen2.5:7b" {
		t.Errorf("models = %+v", models)
	}
	if err := p.TestConnection(context.Background()); err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
}

func TestRetryTransientThenSuccess(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if n <= 2 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":{"message":"lambat"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	p, err := New(testConfig("openai_compatible", srv.URL, "k"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	res, _, err := collect(t, p, ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if res.Text != "ok" || hits.Load() != 3 {
		t.Fatalf("Text=%q hits=%d, want ok/3", res.Text, hits.Load())
	}
}

func TestRetryExhaustedAndNonRetryableStatuses(t *testing.T) {
	t.Run("429 habis retry", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":{"message":"rate limited"}}`)
		}))
		defer srv.Close()
		p, _ := New(testConfig("openai_compatible", srv.URL, "k"))
		_, _, err := collect(t, p, ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
		requireCode(t, err, apperr.CodeAIRateLimited)
		if hits.Load() != 3 {
			t.Errorf("hits = %d, want 3 (retry maks 2)", hits.Load())
		}
	})
	t.Run("500 habis retry", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, `{"error":{"message":"down"}}`)
		}))
		defer srv.Close()
		p, _ := New(testConfig("openai_compatible", srv.URL, "k"))
		_, _, err := collect(t, p, ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
		requireCode(t, err, apperr.CodeAIUpstream)
		if hits.Load() != 3 {
			t.Errorf("hits = %d, want 3", hits.Load())
		}
	})
	t.Run("401 tidak di-retry", func(t *testing.T) {
		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":{"message":"invalid api key"}}`)
		}))
		defer srv.Close()
		p, _ := New(testConfig("openai_compatible", srv.URL, "salah"))
		_, _, err := collect(t, p, ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
		requireCode(t, err, apperr.CodeAIAuth)
		if hits.Load() != 1 {
			t.Errorf("hits = %d, want 1", hits.Load())
		}
		if strings.Contains(err.Error(), "salah") {
			t.Errorf("pesan error tidak boleh memuat API key: %v", err)
		}
	})
}

func TestTimeoutNormalized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(500 * time.Millisecond):
		}
	}))
	defer srv.Close()
	cfg := testConfig("openai_compatible", srv.URL, "k")
	cfg.Timeout = 40 * time.Millisecond
	cfg.MaxRetries = -1
	p, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	_, _, err = collect(t, p, ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
	requireCode(t, err, apperr.CodeAITimeout)
}

func TestInvalidResponseAndSizeLimit(t *testing.T) {
	t.Run("SSE bukan JSON", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {bukan json}\n\n")
		}))
		defer srv.Close()
		p, _ := New(testConfig("openai_compatible", srv.URL, "k"))
		_, _, err := collect(t, p, ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
		requireCode(t, err, apperr.CodeAIInvalidResponse)
	})
	t.Run("body melebihi batas", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			for i := 0; i < 40; i++ {
				fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"%s\"}}]}\n\n", strings.Repeat("x", 100))
			}
		}))
		defer srv.Close()
		cfg := testConfig("openai_compatible", srv.URL, "k")
		cfg.MaxResponseBytes = 512
		p, err := New(cfg)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		_, _, err = collect(t, p, ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
		requireCode(t, err, apperr.CodeAIInvalidResponse)
	})
	t.Run("stream kosong", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "")
		}))
		defer srv.Close()
		p, _ := New(testConfig("openai_compatible", srv.URL, "k"))
		_, _, err := collect(t, p, ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
		requireCode(t, err, apperr.CodeAIInvalidResponse)
	})
	t.Run("anthropic error event", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"overloaded_error\",\"message\":\"overloaded\"}}\n\n")
		}))
		defer srv.Close()
		p, _ := New(testConfig("anthropic", srv.URL, "k"))
		_, _, err := collect(t, p, ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
		requireCode(t, err, apperr.CodeAIUpstream)
	})
}

func TestOpenAICompatTestConnectionAndModels(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		if r.URL.Path != "/models" {
			t.Errorf("path = %q", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"gpt-a"},{"id":"gpt-b"}]}`)
	}))
	defer srv.Close()
	p, err := New(testConfig("openai_compatible", srv.URL, "sk-kunci"))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := p.TestConnection(context.Background()); err != nil {
		t.Fatalf("TestConnection: %v", err)
	}
	if auth != "Bearer sk-kunci" {
		t.Errorf("Authorization = %q", auth)
	}
	lister, ok := p.(ModelLister)
	if !ok {
		t.Fatal("openai_compat harus mengimplementasikan ModelLister")
	}
	models, err := lister.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	if len(models) != 2 || models[0].ID != "gpt-a" || models[1].ID != "gpt-b" {
		t.Errorf("models = %+v", models)
	}
}

func TestSetDefaultsBaseURLPerKind(t *testing.T) {
	cases := map[string]string{
		"openai":     "https://api.openai.com/v1",
		"deepseek":   "https://api.deepseek.com/v1",
		"openrouter": "https://openrouter.ai/api/v1",
		"anthropic":  "https://api.anthropic.com/v1",
		"ollama":     "http://localhost:11434",
	}
	for kind, want := range cases {
		p, err := New(Config{Kind: kind})
		if err != nil {
			t.Fatalf("New(%s): %v", kind, err)
		}
		type baseURLer interface{ BaseURL() string }
		b, ok := p.(baseURLer)
		if !ok {
			t.Fatalf("%s tidak mengembalikan base URL", kind)
		}
		if b.BaseURL() != want {
			t.Errorf("%s base URL = %q, want %q", kind, b.BaseURL(), want)
		}
	}
}

func TestEmitErrorStopsStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\ndata: {\"choices\":[{\"delta\":{\"content\":\"b\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	p, _ := New(testConfig("openai_compatible", srv.URL, "k"))
	boom := errors.New("berhenti")
	_, err := p.ChatStream(context.Background(), ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}}, func(Chunk) error {
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want emit error", err)
	}
}

var _ = io.Discard

type timeoutNetErr struct{}

func (timeoutNetErr) Error() string   { return "i/o timeout" }
func (timeoutNetErr) Timeout() bool   { return true }
func (timeoutNetErr) Temporary() bool { return true }

type flakyBody struct {
	sent bool
}

func (b *flakyBody) Read(p []byte) (int, error) {
	if !b.sent {
		b.sent = true
		data := []byte("data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\n")
		n := copy(p, data)
		return n, nil
	}
	return 0, timeoutNetErr{}
}

func (b *flakyBody) Close() error { return nil }

type scriptedTransport struct {
	calls atomic.Int32
}

func (s *scriptedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	n := s.calls.Add(1)
	var body io.ReadCloser
	if n == 1 {
		body = &flakyBody{}
	} else {
		body = io.NopCloser(strings.NewReader(
			"data: {\"choices\":[{\"delta\":{\"content\":\"b\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n",
		))
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       body,
		Request:    req,
	}, nil
}

func TestNoRetryAfterStreamStarted(t *testing.T) {
	tr := &scriptedTransport{}
	cfg := testConfig("openai_compatible", "http://mock.invalid", "k")
	cfg.HTTPClient = &http.Client{Transport: tr}
	p, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	res, chunks, err := collect(t, p, ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
	requireCode(t, err, apperr.CodeAITimeout)
	if res != nil {
		t.Errorf("hasil tidak boleh dikembalikan saat stream gagal: %+v", res)
	}
	if tr.calls.Load() != 1 {
		t.Errorf("koneksi di-retry setelah delta terkirim: calls=%d, want 1 (duplikat delta)", tr.calls.Load())
	}
	if len(chunks) > 1 {
		t.Errorf("delta terkirim ulang: %+v", chunks)
	}
}

func TestTimeoutBeforeResponseIsRetried(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			select {
			case <-r.Context().Done():
			case <-time.After(200 * time.Millisecond):
			}
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	cfg := testConfig("openai_compatible", srv.URL, "k")
	cfg.Timeout = 40 * time.Millisecond
	p, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	res, _, err := collect(t, p, ChatRequest{Model: "m", Messages: []Message{{Role: "user", Content: "x"}}})
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if res.Text != "ok" || hits.Load() != 2 {
		t.Fatalf("Text=%q hits=%d, want ok/2", res.Text, hits.Load())
	}
}
