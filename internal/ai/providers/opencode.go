package providers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"myflow/internal/apperr"
)

const (
	// openCodeBaseURL adalah base URL OpenCode Console API inference
	// (https://opencode.ai/docs/console/api/inference/).
	openCodeBaseURL = "https://opencode.ai/inference"

	openCodeModelsPath = "/v1/models"

	// openCodeSessionHeader membawa ID sesi percakapan yang stabil. OpenCode
	// Console meminta header ini untuk inference (optimasi routing & prompt
	// caching); tanpa header, permintaan ditolak HTTP 400.
	openCodeSessionHeader = "x-opencode-session"

	// Family API chat yang didukung adapter MyFlow.
	ocFamilyChat      = "chat-completions"
	ocFamilyMessages  = "messages"
	ocFamilyResponses = "responses"
	ocFamilyGemini    = "generate-content"
)

var (
	ocFamilySuffix = map[string]string{
		ocFamilyChat:      "/openai/v1",
		ocFamilyMessages:  "/anthropic/v1",
		ocFamilyResponses: "/openai/v1",
		ocFamilyGemini:    "/google/v1beta",
	}
	ocFamilyOrder = []string{ocFamilyChat, ocFamilyMessages, ocFamilyResponses, ocFamilyGemini}
)

const openCodeCatalogTTL = 10 * time.Minute

type openCodeCatalogEntry struct {
	models  []openCodeModel
	fetched time.Time
}

var openCodeCatalogCache sync.Map // baseURL -> openCodeCatalogEntry

// resetOpenCodeCatalogCache hanya untuk test.
func resetOpenCodeCatalogCache() {
	openCodeCatalogCache.Range(func(key, _ any) bool {
		openCodeCatalogCache.Delete(key)
		return true
	})
}

type openCodeModelAPI struct {
	BaseURL string `json:"base_url"`
}

type openCodeModelLimit struct {
	Context int `json:"context"`
	Output  int `json:"output"`
}

type openCodeModelCapabilities struct {
	StructuredOutput bool `json:"structured_output"`
	Temperature      bool `json:"temperature"`
	Tools            struct {
		Supported bool `json:"supported"`
	} `json:"tools"`
	Reasoning struct {
		Supported bool `json:"supported"`
	} `json:"reasoning"`
}

type openCodeModel struct {
	ID             string                      `json:"id"`
	Name           string                      `json:"name"`
	Type           string                      `json:"type"`
	RecommendedAPI string                      `json:"recommended_api"`
	API            map[string]openCodeModelAPI `json:"api"`
	Limit          *openCodeModelLimit         `json:"limit"`
	Capabilities   openCodeModelCapabilities   `json:"capabilities"`
}

// openCodeProvider adalah provider AI OpenCode Console API inference:
// satu API key Bearer untuk semua family endpoint (OpenAI Chat Completions,
// OpenAI Responses, Anthropic Messages, Gemini generateContent). Model yang
// dipilih menentukan family endpoint berdasarkan katalog GET /v1/models.
type openCodeProvider struct {
	id      string
	baseURL string
	apiKey  string
	t       *transport
	// fallbackSession dipakai bila ChatRequest.SessionID kosong, agar
	// permintaan tetap membawa x-opencode-session yang stabil per instance.
	fallbackSession string
}

func newOpenCodeProvider(id, baseURL, apiKey string, t *transport) *openCodeProvider {
	return &openCodeProvider{
		id:              id,
		baseURL:         strings.TrimRight(baseURL, "/"),
		apiKey:          apiKey,
		t:               t,
		fallbackSession: newOpenCodeSessionID(),
	}
}

func newOpenCodeSessionID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err == nil {
		return "myflow-" + hex.EncodeToString(b[:])
	}
	return "myflow-" + time.Now().UTC().Format("20060102150405.000000000")
}

func (p *openCodeProvider) sessionID(requested string) string {
	if s := strings.TrimSpace(requested); s != "" {
		return s
	}
	return p.fallbackSession
}

func (p *openCodeProvider) ID() string      { return p.id }
func (p *openCodeProvider) BaseURL() string { return p.baseURL }

func openCodeHasFamily(m openCodeModel, family string) bool {
	_, ok := m.API[family]
	return ok
}

// openCodeModelFamily menentukan family API yang didukung untuk satu model.
// Hanya model chat yang dilayani; Gemini dengan recommended_api "interactions"
// tetap memakai generate-content (endpoint yang didokumentasikan).
func openCodeModelFamily(m openCodeModel) string {
	if strings.ToLower(strings.TrimSpace(m.Type)) != "chat" {
		return ""
	}
	rec := strings.TrimSpace(m.RecommendedAPI)
	if rec == "interactions" && openCodeHasFamily(m, ocFamilyGemini) {
		return ocFamilyGemini
	}
	if _, ok := ocFamilySuffix[rec]; ok && openCodeHasFamily(m, rec) {
		return rec
	}
	for _, fam := range ocFamilyOrder {
		if openCodeHasFamily(m, fam) {
			return fam
		}
	}
	return ""
}

func findOpenCodeModel(models []openCodeModel, modelID string) (openCodeModel, bool) {
	for i := range models {
		if strings.TrimSpace(models[i].ID) == modelID {
			return models[i], true
		}
	}
	return openCodeModel{}, false
}

func (p *openCodeProvider) fetchCatalog(ctx context.Context) ([]openCodeModel, error) {
	endpoint := p.baseURL + openCodeModelsPath
	headers := map[string]string{"Accept": "application/json"}
	if p.apiKey != "" {
		headers["Authorization"] = "Bearer " + p.apiKey
	}
	var models []openCodeModel
	err := p.t.do(ctx, func(attemptCtx context.Context) (*http.Request, error) {
		return newJSONRequest(attemptCtx, http.MethodGet, endpoint, headers, nil)
	}, func(resp *http.Response) error {
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			return classifyBodyError(resp.Request.Context(), err)
		}
		var parsed struct {
			Data []openCodeModel `json:"data"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return errInvalidResponse(err)
		}
		models = parsed.Data
		return nil
	})
	if err != nil {
		return nil, err
	}
	if models == nil {
		models = []openCodeModel{}
	}
	openCodeCatalogCache.Store(p.baseURL, openCodeCatalogEntry{models: models, fetched: time.Now()})
	return models, nil
}

func (p *openCodeProvider) catalog(ctx context.Context, force bool) ([]openCodeModel, error) {
	if !force {
		if v, ok := openCodeCatalogCache.Load(p.baseURL); ok {
			entry := v.(openCodeCatalogEntry)
			if time.Since(entry.fetched) < openCodeCatalogTTL {
				return entry.models, nil
			}
		}
	}
	return p.fetchCatalog(ctx)
}

// ListModels mengembalikan seluruh model chat OpenCode Console yang family
// API-nya didukung MyFlow, terurut berdasarkan ID.
func (p *openCodeProvider) ListModels(ctx context.Context) ([]ModelInfo, error) {
	models, err := p.catalog(ctx, true)
	if err != nil {
		return nil, err
	}
	out := make([]ModelInfo, 0, len(models))
	seen := map[string]bool{}
	for _, m := range models {
		if openCodeModelFamily(m) == "" {
			continue
		}
		id := strings.TrimSpace(m.ID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		name := strings.TrimSpace(m.Name)
		if name == "" {
			name = id
		}
		out = append(out, ModelInfo{ID: id, Name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (p *openCodeProvider) requireKey() error {
	if strings.TrimSpace(p.apiKey) == "" {
		return apperr.New(apperr.CodeAIConfig,
			"API key OpenCode Console wajib diisi. Model gratis hanya dapat dipakai di dalam aplikasi OpenCode.").
			WithDetail("field", "apiKey")
	}
	return nil
}

// TestConnection memverifikasi konektivitas dan API key dengan mengambil
// katalog model (Authorization Bearer; kunci salah → 401).
func (p *openCodeProvider) TestConnection(ctx context.Context) error {
	if err := p.requireKey(); err != nil {
		return err
	}
	models, err := p.catalog(ctx, true)
	if err != nil {
		return err
	}
	if len(models) == 0 {
		return errInvalidResponse(errors.New("daftar model OpenCode Console kosong")).toAppErr()
	}
	return nil
}

func sameOpenCodeBase(a, b string) bool {
	return strings.EqualFold(strings.TrimRight(strings.TrimSpace(a), "/"), strings.TrimRight(strings.TrimSpace(b), "/"))
}

// familyBaseURL memilih base URL endpoint family: katalog metadata untuk base
// URL default OpenCode, atau base URL kustom pengguna + suffix family (proxy /
// mock server).
func (p *openCodeProvider) familyBaseURL(family string, m openCodeModel) string {
	suffix := ocFamilySuffix[family]
	if !sameOpenCodeBase(p.baseURL, openCodeBaseURL) {
		return strings.TrimRight(p.baseURL, "/") + suffix
	}
	if meta := strings.TrimSpace(m.API[family].BaseURL); meta != "" {
		return strings.TrimRight(meta, "/")
	}
	return openCodeBaseURL + suffix
}

// sessionRoundTripper menyisipkan header sesi pada setiap permintaan keluar
// tanpa mengubah http.Client/transport asli milik provider.
type sessionRoundTripper struct {
	base  http.RoundTripper
	key   string
	value string
}

func (h sessionRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	if clone.Header.Get(h.key) == "" {
		clone.Header.Set(h.key, h.value)
	}
	return h.base.RoundTrip(clone)
}

// withSessionHeader mengembalikan salinan transport yang mengirim header sesi
// pada setiap permintaan.
func withSessionHeader(t *transport, sessionID string) *transport {
	base := t.client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	clientCopy := *t.client
	clientCopy.Transport = sessionRoundTripper{base: base, key: openCodeSessionHeader, value: sessionID}
	tCopy := *t
	tCopy.client = &clientCopy
	return &tCopy
}

// route memetakan model → adapter family yang tepat.
func (p *openCodeProvider) route(ctx context.Context, modelID, requestSessionID string) (Provider, error) {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return nil, apperr.New(apperr.CodeAIConfig, "Model AI wajib dipilih.").WithDetail("field", "model")
	}
	if err := p.requireKey(); err != nil {
		return nil, err
	}
	models, err := p.catalog(ctx, false)
	if err != nil {
		return nil, err
	}
	m, found := findOpenCodeModel(models, modelID)
	if !found {
		// Mungkin katalog cache sudah usang (model baru ditambahkan).
		if models, err = p.catalog(ctx, true); err != nil {
			return nil, err
		}
		m, found = findOpenCodeModel(models, modelID)
	}
	if !found {
		return nil, apperr.Newf(apperr.CodeAINotFound, "Model %q tidak ditemukan di OpenCode Console.", modelID).
			WithDetail("model", modelID)
	}
	if typ := strings.ToLower(strings.TrimSpace(m.Type)); typ != "chat" {
		return nil, apperr.Newf(apperr.CodeAIUnsupported,
			"Model %q bertipe %q (bukan model chat); MyFlow hanya mendukung model chat.", modelID, m.Type).
			WithDetail("model", modelID)
	}
	family := openCodeModelFamily(m)
	if family == "" {
		return nil, apperr.Newf(apperr.CodeAIUnsupported,
			"Model %q memakai API family %q yang belum didukung MyFlow (didukung: chat-completions, messages, responses, generate-content).",
			modelID, m.RecommendedAPI).WithDetail("model", modelID)
	}
	baseURL := p.familyBaseURL(family, m)
	t := withSessionHeader(p.t, p.sessionID(requestSessionID))
	switch family {
	case ocFamilyChat:
		return &openAICompat{id: p.id, kind: KindOpenCode, baseURL: baseURL, apiKey: p.apiKey, t: t}, nil
	case ocFamilyMessages:
		return &anthropicProvider{id: p.id, baseURL: baseURL, apiKey: p.apiKey, t: t, bearerAuth: true}, nil
	case ocFamilyResponses:
		return &responsesProvider{id: p.id, baseURL: baseURL, apiKey: p.apiKey, t: t}, nil
	case ocFamilyGemini:
		return &geminiProvider{id: p.id, baseURL: baseURL, apiKey: p.apiKey, t: t}, nil
	default:
		return nil, apperr.Newf(apperr.CodeAIUnsupported, "API family %q tidak didukung.", family)
	}
}

func (p *openCodeProvider) ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) (*ChatResult, error) {
	delegate, err := p.route(ctx, req.Model, req.SessionID)
	if err != nil {
		return nil, err
	}
	return delegate.ChatStream(ctx, req, emit)
}
