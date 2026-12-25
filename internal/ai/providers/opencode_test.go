package providers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"myflow/internal/apperr"
)

const testOpenCodeKey = "oc-console-rahasia-123"

func openCodeModelsJSON(baseURL string) string {
	api := func(family string) map[string]any {
		return map[string]any{family: map[string]any{"base_url": baseURL + ocFamilySuffix[family]}}
	}
	merge := func(a, b map[string]any) map[string]any {
		for k, v := range b {
			a[k] = v
		}
		return a
	}
	models := []map[string]any{
		{
			"id": "kimi-k3", "name": "Kimi K3", "type": "chat", "recommended_api": "chat-completions",
			"api": api(ocFamilyChat), "capabilities": map[string]any{"structured_output": true, "temperature": true},
		},
		{
			"id": "claude-sonnet-5-5", "name": "Claude Sonnet 5.5", "type": "chat", "recommended_api": "messages",
			"api": api(ocFamilyMessages), "capabilities": map[string]any{"structured_output": true, "temperature": false},
		},
		{
			"id": "gpt-5", "name": "GPT-5", "type": "chat", "recommended_api": "responses",
			"api": api(ocFamilyResponses), "capabilities": map[string]any{"structured_output": true, "temperature": false},
		},
		{
			"id": "gemini-4-argon", "name": "Gemini 4 Argon", "type": "chat", "recommended_api": "interactions",
			"api": merge(api(ocFamilyGemini), map[string]any{
				"interactions": map[string]any{"base_url": baseURL + "/google/v1beta"},
			}),
			"capabilities": map[string]any{"structured_output": true, "temperature": true},
		},
		{
			"id": "text-embedding-3-small", "name": "text-embedding-3-small", "type": "embedding", "recommended_api": "embeddings",
			"api": map[string]any{"embeddings": map[string]any{"base_url": baseURL + "/openai/v1"}},
		},
		{
			"id": "jev-1.13", "name": "Jev 1.13", "type": "decision", "recommended_api": "systemone",
			"api": map[string]any{"systemone": map[string]any{"base_url": baseURL + "/systemone/v1"}},
		},
		{
			"id": "gpt-live-1", "name": "GPT-Live 1", "type": "realtime", "recommended_api": "live",
			"api": map[string]any{"live": map[string]any{"base_url": baseURL + "/openai/v1"}},
		},
	}
	raw, _ := json.Marshal(map[string]any{"object": "list", "data": models})
	return string(raw)
}

type ocGatewayRecorder struct {
	lastPath    string
	lastQuery   string
	lastAuth    string
	lastXAPIKey string
	lastVersion string
	lastBody    map[string]any
	lastAccept  string
	modelsHits  atomic.Int32
}

// TestOpenCodeKindRegistrationAndDefaults memastikan kind provider baru
// terdaftar dan default base URL mengikuti OpenCode Console.
func TestOpenCodeKindRegistrationAndDefaults(t *testing.T) {
	if !ValidKind(KindOpenCode) {
		t.Fatal("ValidKind(opencode) harus true")
	}
	if got := DefaultBaseURL(KindOpenCode); got != "https://opencode.ai/inference" {
		t.Fatalf("DefaultBaseURL(opencode) = %q", got)
	}
	p, err := New(Config{Kind: KindOpenCode})
	if err != nil {
		t.Fatalf("New(openCode): %v", err)
	}
	if p.ID() != KindOpenCode {
		t.Errorf("ID() = %q", p.ID())
	}
	type baseURLer interface{ BaseURL() string }
	if b, ok := p.(baseURLer); !ok || b.BaseURL() != "https://opencode.ai/inference" {
		t.Errorf("BaseURL() = %v", p)
	}
	if _, ok := p.(ModelLister); !ok {
		t.Fatal("provider opencode harus mengimplementasikan ModelLister")
	}
}

// TestOpenCodeListModelsAndCatalog memakai server nyata untuk cek filter & auth.
func TestOpenCodeListModelsAndCatalog(t *testing.T) {
	resetOpenCodeCatalogCache()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			if r.Header.Get("Authorization") != "Bearer "+testOpenCodeKey {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				fmt.Fprint(w, `{"error":{"message":"Invalid credential"}}`)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, openCodeModelsJSON(srv.URL))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p, err := New(Config{ID: "oc", Kind: KindOpenCode, BaseURL: srv.URL, APIKey: testOpenCodeKey, Timeout: 3 * time.Second, RetryBaseDelay: time.Millisecond})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	lister := p.(ModelLister)
	models, err := lister.ListModels(context.Background())
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}
	want := []string{"claude-sonnet-5-5", "gemini-4-argon", "gpt-5", "kimi-k3"}
	if len(models) != len(want) {
		t.Fatalf("models = %+v, want %d chat models", models, len(want))
	}
	for i, w := range want {
		if models[i].ID != w {
			t.Errorf("models[%d].ID = %q, want %q", i, models[i].ID, w)
		}
	}
	if models[0].Name != "Claude Sonnet 5.5" {
		t.Errorf("name = %q", models[0].Name)
	}

	// Key salah → 401 MF-AI-401 (TestConnection & ListModels).
	if _, err := (p.(ModelLister)).ListModels(context.Background()); err != nil {
		// cache tidak dipakai ListModels; server tetap memeriksa key provider yang sama → sukses.
		t.Fatalf("ListModels kedua: %v", err)
	}
	bad, _ := New(Config{ID: "bad", Kind: KindOpenCode, BaseURL: srv.URL, APIKey: "salah", Timeout: 3 * time.Second, RetryBaseDelay: time.Millisecond})
	if err := bad.TestConnection(context.Background()); err == nil {
		t.Fatal("TestConnection key salah harus gagal")
	} else {
		requireCode(t, err, apperr.CodeAIAuth)
	}
	if _, err := bad.(ModelLister).ListModels(context.Background()); err == nil {
		t.Fatal("ListModels key salah harus gagal")
	} else {
		requireCode(t, err, apperr.CodeAIAuth)
	}
	if err := p.TestConnection(context.Background()); err != nil {
		t.Fatalf("TestConnection valid: %v", err)
	}
	// Key kosong → MF-AI-CONFIG sebelum request.
	noKey, _ := New(Config{ID: "nk", Kind: KindOpenCode, BaseURL: srv.URL, Timeout: 3 * time.Second, RetryBaseDelay: time.Millisecond})
	if err := noKey.TestConnection(context.Background()); err == nil {
		t.Fatal("TestConnection tanpa key harus gagal")
	} else {
		requireCode(t, err, apperr.CodeAIConfig)
	}
	if _, _, err := collect(t, noKey, ChatRequest{Model: "kimi-k3", Messages: []Message{{Role: "user", Content: "x"}}}); err == nil {
		t.Fatal("ChatStream tanpa key harus gagal")
	} else {
		requireCode(t, err, apperr.CodeAIConfig)
	}
}

// TestOpenCodeRoutesByModelFamily memakai satu gateway mock dengan base URL
// kustom (suffix family) dan menguji keempat family + parameter request.
func TestOpenCodeRoutesByModelFamily(t *testing.T) {
	type call struct {
		path, query, auth, xAPIKey, version, accept, xSession string
		body                                                  map[string]any
	}
	calls := make(chan call, 8)
	modelsHits := atomic.Int32{}

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := call{path: r.URL.Path, query: r.URL.RawQuery, auth: r.Header.Get("Authorization"),
			xAPIKey: r.Header.Get("x-api-key"), version: r.Header.Get("anthropic-version"), accept: r.Header.Get("Accept"),
			xSession: r.Header.Get("x-opencode-session")}
		_ = json.NewDecoder(r.Body).Decode(&rec.body)
		calls <- rec
		w.Header().Set("Content-Type", "text/event-stream")
		switch r.URL.Path {
		case "/custom/v1/models":
			modelsHits.Add(1)
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, openCodeModelsJSON("https://opencode.ai/inference"))
		case "/custom/openai/v1/chat/completions":
			fmt.Fprint(w, "data: {\"model\":\"kimi-k3\",\"choices\":[{\"delta\":{\"content\":\"Halo \"}}]}\n\n")
			fmt.Fprint(w, "data: {\"model\":\"kimi-k3\",\"choices\":[{\"delta\":{\"content\":\"Kimi\"},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":4,\"total_tokens\":14}}\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
		case "/custom/anthropic/v1/messages":
			fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"model\":\"claude-sonnet-5-5\",\"usage\":{\"input_tokens\":20,\"output_tokens\":1}}}\n\n")
			fmt.Fprint(w, "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"delta\":{\"type\":\"text_delta\",\"text\":\"Halo Claude\"}}\n\n")
			fmt.Fprint(w, "event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":5}}\n\n")
			fmt.Fprint(w, "event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
		case "/custom/openai/v1/responses":
			fmt.Fprint(w, "event: response.created\ndata: {\"type\":\"response.created\",\"response\":{\"id\":\"resp_1\",\"status\":\"in_progress\"}}\n\n")
			fmt.Fprint(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"Halo \"}\n\n")
			fmt.Fprint(w, "event: response.output_text.delta\ndata: {\"type\":\"response.output_text.delta\",\"delta\":\"GPT\"}\n\n")
			fmt.Fprint(w, "event: response.completed\ndata: {\"type\":\"response.completed\",\"response\":{\"id\":\"resp_1\",\"model\":\"gpt-5\",\"status\":\"completed\",\"usage\":{\"input_tokens\":30,\"output_tokens\":7,\"total_tokens\":37}}}\n\n")
		case "/custom/google/v1beta/models/gemini-4-argon:streamGenerateContent":
			fmt.Fprint(w, "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"text\":\"Halo \"}]}}],\"modelVersion\":\"gemini-4-argon\"}\n\n")
			fmt.Fprint(w, "data: {\"candidates\":[{\"content\":{\"role\":\"model\",\"parts\":[{\"text\":\"Gemini\"}]},\"finishReason\":\"STOP\"}],\"usageMetadata\":{\"promptTokenCount\":12,\"candidatesTokenCount\":3,\"totalTokenCount\":15}}\n\n")
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"error":{"message":"not found"}}`)
		}
	}))
	defer srv.Close()

	resetOpenCodeCatalogCache()
	p, err := New(Config{ID: "prov-oc", Kind: KindOpenCode, BaseURL: srv.URL + "/custom", APIKey: testOpenCodeKey, Timeout: 3 * time.Second, RetryBaseDelay: time.Millisecond})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	schema := json.RawMessage(`{"type":"object","properties":{"ok":{"type":"boolean"}},"required":["ok"]}`)

	// --- chat-completions (kimi-k3) ---
	res, chunks, err := collect(t, p, ChatRequest{
		Model: "kimi-k3", System: "Sistem.", Messages: []Message{{Role: "user", Content: "Halo"}},
		MaxTokens: 100, JSONSchema: &JSONSchemaSpec{Name: "talk", Schema: schema, Strict: true}, SupportsJSONSchema: true,
	})
	if err != nil {
		t.Fatalf("chat-completions: %v", err)
	}
	c := <-calls // ListModels? Tidak: route memanggil /custom/v1/models dulu
	if c.path != "/custom/v1/models" || c.auth != "Bearer "+testOpenCodeKey {
		t.Fatalf("katalog call = %+v", c)
	}
	c = <-calls
	if c.path != "/custom/openai/v1/chat/completions" || c.auth != "Bearer "+testOpenCodeKey || c.xSession == "" {
		t.Fatalf("chat-completions call = %+v", c)
	}
	if c.body["model"] != "kimi-k3" || c.body["stream"] != true || c.body["max_tokens"] != float64(100) {
		t.Errorf("chat body = %v", c.body)
	}
	if _, ok := c.body["response_format"]; !ok {
		t.Errorf("response_format tidak dikirim: %v", c.body)
	}
	if res.Text != "Halo Kimi" || res.Usage.PromptTokens != 10 || res.Usage.CompletionTokens != 4 || res.FinishReason != "stop" {
		t.Errorf("chat result = %+v", res)
	}
	if len(chunks) != 2 || chunks[0].Delta != "Halo " {
		t.Errorf("chat chunks = %+v", chunks)
	}

	// --- messages (claude-sonnet-5-5) memakai Bearer, bukan x-api-key ---
	res, chunks, err = collect(t, p, ChatRequest{
		Model: "claude-sonnet-5-5", System: "Sistem.", Messages: []Message{{Role: "system", Content: "Tambahan."}, {Role: "user", Content: "Halo"}},
	})
	if err != nil {
		t.Fatalf("messages: %v", err)
	}
	c = <-calls
	if c.path != "/custom/anthropic/v1/messages" || c.xSession == "" {
		t.Fatalf("messages path = %q x-opencode-session = %q", c.path, c.xSession)
	}
	if c.auth != "Bearer "+testOpenCodeKey || c.xAPIKey != "" {
		t.Errorf("messages auth: Authorization=%q x-api-key=%q", c.auth, c.xAPIKey)
	}
	if c.version == "" {
		t.Error("anthropic-version tidak dikirim")
	}
	if c.body["model"] != "claude-sonnet-5-5" || c.body["max_tokens"] != float64(4096) {
		t.Errorf("messages body = %v", c.body)
	}
	if c.body["system"] != "Sistem.\n\nTambahan." {
		t.Errorf("messages system = %v", c.body["system"])
	}
	if res.Text != "Halo Claude" || res.Usage.TotalTokens != 25 || res.FinishReason != "end_turn" || len(chunks) != 1 {
		t.Errorf("messages result=%+v chunks=%+v", res, chunks)
	}

	// --- responses (gpt-5) ---
	temp := 0.2
	res, chunks, err = collect(t, p, ChatRequest{
		Model: "gpt-5", System: "Sistem.", Messages: []Message{{Role: "system", Content: "Tambahan."}, {Role: "user", Content: "Halo"}, {Role: "assistant", Content: "Hai"}, {Role: "user", Content: "Lanjut"}},
		MaxTokens: 256, Temperature: &temp,
		JSONSchema: &JSONSchemaSpec{Name: "talk", Schema: schema, Strict: true}, SupportsJSONSchema: true,
	})
	if err != nil {
		t.Fatalf("responses: %v", err)
	}
	c = <-calls
	if c.path != "/custom/openai/v1/responses" || c.auth != "Bearer "+testOpenCodeKey || c.xSession == "" {
		t.Fatalf("responses call = %+v", c)
	}
	if c.body["model"] != "gpt-5" || c.body["stream"] != true || c.body["max_output_tokens"] != float64(256) || c.body["temperature"] != 0.2 {
		t.Errorf("responses body = %v", c.body)
	}
	if c.body["instructions"] != "Sistem.\n\nTambahan." {
		t.Errorf("instructions = %v", c.body["instructions"])
	}
	inputs, _ := c.body["input"].([]any)
	if len(inputs) != 3 {
		t.Fatalf("input = %v", inputs)
	}
	if first, _ := inputs[0].(map[string]any); first["role"] != "user" || first["content"] != "Halo" {
		t.Errorf("input[0] = %v", first)
	}
	textFmt, _ := c.body["text"].(map[string]any)
	format, _ := textFmt["format"].(map[string]any)
	if format["type"] != "json_schema" || format["name"] != "talk" {
		t.Errorf("text.format = %v", c.body["text"])
	}
	if res.Text != "Halo GPT" || res.Usage.PromptTokens != 30 || res.Usage.CompletionTokens != 7 || res.Usage.TotalTokens != 37 {
		t.Errorf("responses result = %+v", res)
	}
	if res.FinishReason != "stop" || len(chunks) != 2 {
		t.Errorf("responses finish=%q chunks=%+v", res.FinishReason, chunks)
	}

	// --- Gemini generate-content (gemini-4-argon, recommended interactions) ---
	res, chunks, err = collect(t, p, ChatRequest{
		Model: "gemini-4-argon", System: "Sistem.", Messages: []Message{{Role: "user", Content: "Halo"}, {Role: "user", Content: "Lagi"}, {Role: "assistant", Content: "Jawab"}, {Role: "user", Content: "Lanjut"}},
		MaxTokens: 200, Temperature: &temp,
		JSONSchema: &JSONSchemaSpec{Name: "talk", Schema: schema, Strict: true}, SupportsJSONSchema: true,
	})
	if err != nil {
		t.Fatalf("gemini: %v", err)
	}
	c = <-calls
	if c.path != "/custom/google/v1beta/models/gemini-4-argon:streamGenerateContent" || c.query != "alt=sse" || c.auth != "Bearer "+testOpenCodeKey || c.xSession == "" {
		t.Fatalf("gemini call = %+v", c)
	}
	contents, _ := c.body["contents"].([]any)
	if len(contents) != 3 {
		t.Fatalf("gemini contents = %v (user berturut-turut harus digabung)", contents)
	}
	firstContent, _ := contents[0].(map[string]any)
	if firstContent["role"] != "user" {
		t.Errorf("contents[0].role = %v", firstContent["role"])
	}
	secondContent, _ := contents[1].(map[string]any)
	if secondContent["role"] != "model" {
		t.Errorf("contents[1].role = %v", secondContent["role"])
	}
	sys, _ := c.body["systemInstruction"].(map[string]any)
	if sys == nil {
		t.Errorf("systemInstruction tidak ada: %v", c.body)
	}
	genCfg, _ := c.body["generationConfig"].(map[string]any)
	if genCfg["maxOutputTokens"] != float64(200) || genCfg["temperature"] != 0.2 || genCfg["responseMimeType"] != "application/json" {
		t.Errorf("generationConfig = %v", genCfg)
	}
	if res.Text != "Halo Gemini" || res.Usage.TotalTokens != 15 || res.FinishReason != "stop" || len(chunks) != 2 {
		t.Errorf("gemini result=%+v chunks=%+v", res, chunks)
	}
	if got := modelsHits.Load(); got != 1 {
		t.Errorf("katalog /v1/models diambil %d kali, want 1 (cache)", got)
	}

	// Model yang tidak ada → MF-AI-404 (dengan refresh katalog sekali).
	_, _, err = collect(t, p, ChatRequest{Model: "model-tidak-ada", Messages: []Message{{Role: "user", Content: "x"}}})
	requireCode(t, err, apperr.CodeAINotFound)
	<-calls // refresh katalog paksa (model tidak ada di cache)
	if modelsHits.Load() != 2 {
		t.Errorf("katalog hits setelah miss = %d, want 2", modelsHits.Load())
	}
	// Model non-chat / family tak didukung → MF-AI-UNSUPPORTED.
	for _, id := range []string{"text-embedding-3-small", "jev-1.13", "gpt-live-1"} {
		_, _, err = collect(t, p, ChatRequest{Model: id, Messages: []Message{{Role: "user", Content: "x"}}})
		requireCode(t, err, apperr.CodeAIUnsupported)
	}
}

// TestOpenCodeSendsStableSessionHeader memastikan setiap permintaan inference
// OpenCode membawa x-opencode-session: memakai SessionID dari ChatRequest bila
// ada, atau ID fallback stabil per provider bila tidak diisi.
func TestOpenCodeSendsStableSessionHeader(t *testing.T) {
	resetOpenCodeCatalogCache()
	var mu sync.Mutex
	var got []string
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, openCodeModelsJSON(srv.URL))
		case "/openai/v1/chat/completions":
			mu.Lock()
			got = append(got, r.Header.Get("x-opencode-session"))
			mu.Unlock()
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	p, err := New(Config{ID: "oc", Kind: KindOpenCode, BaseURL: srv.URL, APIKey: testOpenCodeKey, Timeout: 3 * time.Second, RetryBaseDelay: time.Millisecond})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	msgs := []Message{{Role: "user", Content: "Halo"}}
	if _, _, err := collect(t, p, ChatRequest{Model: "kimi-k3", SessionID: "percakapan-42", Messages: msgs}); err != nil {
		t.Fatalf("ChatStream dengan SessionID: %v", err)
	}
	if _, _, err := collect(t, p, ChatRequest{Model: "kimi-k3", Messages: msgs}); err != nil {
		t.Fatalf("ChatStream tanpa SessionID #1: %v", err)
	}
	if _, _, err := collect(t, p, ChatRequest{Model: "kimi-k3", Messages: msgs}); err != nil {
		t.Fatalf("ChatStream tanpa SessionID #2: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 3 {
		t.Fatalf("jumlah request inference = %d, want 3", len(got))
	}
	if got[0] != "percakapan-42" {
		t.Errorf("x-opencode-session = %q, want %q", got[0], "percakapan-42")
	}
	if got[1] == "" {
		t.Error("x-opencode-session fallback kosong")
	}
	if got[1] != got[2] {
		t.Errorf("fallback session tidak stabil: %q vs %q", got[1], got[2])
	}
}

// TestOpenCodeDefaultBaseUsesCatalogMetadataURL memastikan dengan base URL
// default OpenCode, endpoint family diambil dari metadata katalog model.
func TestOpenCodeDefaultBaseUsesCatalogMetadataURL(t *testing.T) {
	resetOpenCodeCatalogCache()
	var srv *httptest.Server
	var gotModelsPath, gotModelPath, gotAuth string
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			gotModelsPath = r.URL.Path
			gotAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, openCodeModelsJSON(srv.URL))
		case "/openai/v1/chat/completions":
			gotModelPath = r.URL.Path
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// Transport khusus test: permintaan ke https://opencode.ai/inference/v1/models
	// diarahkan ke server lokal; permintaan ke metadata base URL (srv.URL) langsung.
	rt := rewriteTransport{next: http.DefaultTransport, targetScheme: "http", targetHost: srv.Listener.Addr().String()}
	client := &http.Client{Transport: rt}
	p, err := New(Config{ID: "oc-default", Kind: KindOpenCode, APIKey: testOpenCodeKey, Timeout: 3 * time.Second, RetryBaseDelay: time.Millisecond, HTTPClient: client})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	res, _, err := collect(t, p, ChatRequest{Model: "kimi-k3", Messages: []Message{{Role: "user", Content: "Halo"}}})
	if err != nil {
		t.Fatalf("ChatStream default base: %v", err)
	}
	if res.Text != "ok" {
		t.Errorf("Text = %q", res.Text)
	}
	if gotModelsPath != "/v1/models" || gotAuth != "Bearer "+testOpenCodeKey {
		t.Errorf("katalog: path=%q auth=%q", gotModelsPath, gotAuth)
	}
	if gotModelPath != "/openai/v1/chat/completions" {
		t.Errorf("chat path via metadata base_url = %q, want /openai/v1/chat/completions", gotModelPath)
	}
}

type rewriteTransport struct {
	next         http.RoundTripper
	targetScheme string
	targetHost   string
}

func (rt rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	if clone.URL.Host == "opencode.ai" && strings.HasPrefix(clone.URL.Path, "/inference/") {
		clone.URL.Scheme = rt.targetScheme
		clone.URL.Host = rt.targetHost
		clone.Host = rt.targetHost
		clone.URL.Path = strings.TrimPrefix(clone.URL.Path, "/inference")
		clone.URL.RawPath = ""
	}
	return rt.next.RoundTrip(clone)
}

// TestResponsesJSONFallbackAndErrorEvent menguji fallback JSON non-stream dan
// error event SSE untuk adapter Responses.
func TestResponsesJSONFallbackAndErrorEvent(t *testing.T) {
	var mode atomic.Value
	mode.Store("json")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load().(string) {
		case "json":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"id":"resp_2","model":"gpt-5","status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"{\"ok\":true}"}]}],"usage":{"input_tokens":5,"output_tokens":6,"total_tokens":11}}`)
		case "error":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"invalid_request_error\",\"message\":\"Model tidak mendukung temperature\"}}\n\n")
		}
	}))
	defer srv.Close()

	p := &responsesProvider{id: "r", baseURL: srv.URL, apiKey: "k", t: &transport{client: srv.Client(), timeout: 3 * time.Second, maxRetries: 0, retryBase: time.Millisecond, maxBytes: defaultMaxResponseBytes}}
	res, chunks, err := collect(t, p, ChatRequest{Model: "gpt-5", Messages: []Message{{Role: "user", Content: "x"}}})
	if err != nil {
		t.Fatalf("JSON fallback: %v", err)
	}
	if res.Text != `{"ok":true}` || res.Usage.TotalTokens != 11 || res.FinishReason != "stop" || len(chunks) != 1 {
		t.Errorf("JSON fallback result = %+v chunks=%+v", res, chunks)
	}

	mode.Store("error")
	_, _, err = collect(t, p, ChatRequest{Model: "gpt-5", Messages: []Message{{Role: "user", Content: "x"}}})
	if err == nil {
		t.Fatal("error event harus gagal")
	}
	requireCode(t, err, apperr.CodeAIUpstream)
	if !strings.Contains(err.Error(), "temperature") {
		t.Errorf("pesan error = %q", err.Error())
	}
}

// TestGeminiJSONArrayFallbackAndBlocked menguji fallback JSON array chunk dan
// prompt feedback blocked untuk adapter Gemini.
func TestGeminiJSONArrayFallbackAndBlocked(t *testing.T) {
	var mode atomic.Value
	mode.Store("array")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load().(string) {
		case "array":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `[{"candidates":[{"content":{"role":"model","parts":[{"text":"Satu "}]}}]},{"candidates":[{"content":{"role":"model","parts":[{"text":"Dua"}]},"finishReason":"MAX_TOKENS"}],"usageMetadata":{"promptTokenCount":2,"candidatesTokenCount":3,"totalTokenCount":5}}]`)
		case "blocked":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"promptFeedback":{"blockReason":"SAFETY"}}`)
		}
	}))
	defer srv.Close()

	p := &geminiProvider{id: "g", baseURL: srv.URL, apiKey: "k", t: &transport{client: srv.Client(), timeout: 3 * time.Second, maxRetries: 0, retryBase: time.Millisecond, maxBytes: defaultMaxResponseBytes}}
	res, chunks, err := collect(t, p, ChatRequest{Model: "gemini-4-argon", Messages: []Message{{Role: "user", Content: "x"}}})
	if err != nil {
		t.Fatalf("Gemini array fallback: %v", err)
	}
	if res.Text != "Satu Dua" || res.FinishReason != "length" || res.Usage.TotalTokens != 5 || len(chunks) != 2 {
		t.Errorf("gemini result=%+v chunks=%+v", res, chunks)
	}

	mode.Store("blocked")
	_, _, err = collect(t, p, ChatRequest{Model: "gemini-4-argon", Messages: []Message{{Role: "user", Content: "x"}}})
	if err == nil {
		t.Fatal("promptFeedback blocked harus gagal")
	}
	requireCode(t, err, apperr.CodeAIUpstream)
}

// TestOpenCodeTestConnectionEmptyModelsInvalid memastikan daftar model kosong
// dianggap respons tidak valid.
func TestOpenCodeTestConnectionEmptyModelsInvalid(t *testing.T) {
	resetOpenCodeCatalogCache()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"object":"list","data":[]}`)
	}))
	defer srv.Close()
	p, _ := New(Config{ID: "oc", Kind: KindOpenCode, BaseURL: srv.URL, APIKey: testOpenCodeKey, Timeout: 3 * time.Second, RetryBaseDelay: time.Millisecond})
	err := p.TestConnection(context.Background())
	requireCode(t, err, apperr.CodeAIInvalidResponse)
}
