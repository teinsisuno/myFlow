package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// geminiProvider memanggil Gemini generateContent/streamGenerateContent
// (family "generate-content" di OpenCode Console). Streaming memakai
// `:streamGenerateContent?alt=sse`; bila server membalas JSON (array chunk
// atau objek tunggal) tetap diproses.
type geminiProvider struct {
	id      string
	baseURL string
	apiKey  string
	t       *transport
}

func (p *geminiProvider) ID() string      { return p.id }
func (p *geminiProvider) BaseURL() string { return p.baseURL }

type geminiPart struct {
	Text string `json:"text"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiCandidate struct {
	Content      *geminiContent `json:"content"`
	FinishReason string         `json:"finishReason"`
}

type geminiUsageMetadata struct {
	PromptTokenCount     int `json:"promptTokenCount"`
	CandidatesTokenCount int `json:"candidatesTokenCount"`
	TotalTokenCount      int `json:"totalTokenCount"`
}

type geminiBlockFeedback struct {
	BlockReason string `json:"blockReason"`
}

type geminiAPIError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Status  string `json:"status"`
}

type geminiChunk struct {
	Candidates     []geminiCandidate    `json:"candidates"`
	UsageMetadata  *geminiUsageMetadata `json:"usageMetadata"`
	PromptFeedback *geminiBlockFeedback `json:"promptFeedback"`
	Error          *geminiAPIError      `json:"error"`
	ModelVersion   string               `json:"modelVersion"`
}

func geminiError(apiErr *geminiAPIError) *requestError {
	if apiErr == nil {
		return errInvalidResponse(errors.New("error Gemini kosong"))
	}
	msg := trimMessage(apiErr.Message)
	if msg == "" {
		msg = trimMessage(apiErr.Status)
	}
	if msg == "" {
		msg = "Gemini mengembalikan kesalahan."
	}
	status := strings.ToUpper(strings.TrimSpace(apiErr.Status))
	switch {
	case apiErr.Code == http.StatusUnauthorized || apiErr.Code == http.StatusForbidden || status == "UNAUTHENTICATED" || status == "PERMISSION_DENIED":
		return &requestError{code: "MF-AI-401", message: "Autentikasi provider AI gagal. Periksa API key.", cause: errors.New(msg)}
	case apiErr.Code == http.StatusTooManyRequests || status == "RESOURCE_EXHAUSTED":
		return &requestError{code: "MF-AI-429", message: "Provider AI membatasi laju permintaan: " + msg, cause: errors.New(msg)}
	default:
		return &requestError{code: "MF-AI-UPSTREAM", message: "Provider AI mengembalikan kesalahan: " + msg, cause: errors.New(msg)}
	}
}

func (p *geminiProvider) authHeaders(accept string) map[string]string {
	h := map[string]string{"Accept": accept}
	if p.apiKey != "" {
		h["Authorization"] = "Bearer " + p.apiKey
	}
	return h
}

func geminiFinishReason(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "", "FINISH_REASON_UNSPECIFIED":
		return ""
	case "STOP":
		return "stop"
	case "MAX_TOKENS":
		return "length"
	case "SAFETY", "RECITATION", "BLOCKLIST", "PROHIBITED_CONTENT", "SPII":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func (p *geminiProvider) ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) (*ChatResult, error) {
	if strings.TrimSpace(req.Model) == "" {
		return nil, apperrConfig("Model AI wajib dipilih.").toAppErr()
	}
	if len(req.Messages) == 0 {
		return nil, apperrConfig("Pesan chat tidak boleh kosong.").toAppErr()
	}

	var systemParts []string
	if strings.TrimSpace(req.System) != "" {
		systemParts = append(systemParts, strings.TrimSpace(req.System))
	}
	contents := make([]geminiContent, 0, len(req.Messages))
	for _, m := range req.Messages {
		role := strings.TrimSpace(m.Role)
		if role == "system" {
			if strings.TrimSpace(m.Content) != "" {
				systemParts = append(systemParts, strings.TrimSpace(m.Content))
			}
			continue
		}
		gRole := "user"
		if role == "assistant" || role == "model" {
			gRole = "model"
		}
		if len(contents) > 0 && contents[len(contents)-1].Role == gRole {
			contents[len(contents)-1].Parts = append(contents[len(contents)-1].Parts, geminiPart{Text: m.Content})
			continue
		}
		contents = append(contents, geminiContent{Role: gRole, Parts: []geminiPart{{Text: m.Content}}})
	}
	if len(contents) == 0 {
		return nil, apperrConfig("Pesan pengguna untuk Gemini tidak boleh kosong.").toAppErr()
	}

	payload := map[string]any{"contents": contents}
	if len(systemParts) > 0 {
		payload["systemInstruction"] = map[string]any{
			"parts": []map[string]any{{"text": strings.Join(systemParts, "\n\n")}},
		}
	}
	genConfig := map[string]any{}
	if req.MaxTokens > 0 {
		genConfig["maxOutputTokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		genConfig["temperature"] = *req.Temperature
	}
	if req.JSONSchema != nil && req.SupportsJSONSchema {
		// Skema lengkap sudah dimasukkan ke system prompt oleh validator;
		// responseSchema Gemini hanya mendukung subset OpenAPI sehingga cukup
		// minta output JSON valid lewat responseMimeType.
		genConfig["responseMimeType"] = "application/json"
	}
	if len(genConfig) > 0 {
		payload["generationConfig"] = genConfig
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, apperrConfig("Permintaan provider tidak dapat di-encode.").toAppErr()
	}

	modelID := strings.TrimPrefix(strings.TrimSpace(req.Model), "models/")
	endpoint := p.baseURL + "/models/" + url.PathEscape(modelID) + ":streamGenerateContent?alt=sse"
	headers := p.authHeaders("text/event-stream")
	result := &ChatResult{Model: modelID}
	err = p.t.do(ctx, func(attemptCtx context.Context) (*http.Request, error) {
		return newJSONRequest(attemptCtx, http.MethodPost, endpoint, headers, body)
	}, func(resp *http.Response) error {
		if isJSONContentType(resp.Header.Get("Content-Type")) {
			return p.consumeJSON(resp, result, emit)
		}
		return p.consumeSSE(resp, result, emit)
	})
	if err != nil {
		return nil, err
	}
	if result.Usage.TotalTokens == 0 {
		result.Usage.TotalTokens = result.Usage.PromptTokens + result.Usage.CompletionTokens
	}
	return result, nil
}

// applyGeminiChunk memproses satu objek chunk Gemini: teks kandidat, usage,
// finishReason, atau error. Mengembalikan error terstruktur bila chunk error.
func applyGeminiChunk(chunk *geminiChunk, result *ChatResult, emit func(Chunk) error) error {
	if chunk == nil {
		return nil
	}
	if chunk.Error != nil {
		return geminiError(chunk.Error)
	}
	if chunk.ModelVersion != "" {
		result.Model = strings.TrimPrefix(chunk.ModelVersion, "models/")
	}
	if chunk.UsageMetadata != nil {
		u := chunk.UsageMetadata
		result.Usage.PromptTokens = u.PromptTokenCount
		result.Usage.CompletionTokens = u.CandidatesTokenCount
		if u.TotalTokenCount > 0 {
			result.Usage.TotalTokens = u.TotalTokenCount
		}
	}
	if chunk.PromptFeedback != nil && chunk.PromptFeedback.BlockReason != "" && len(chunk.Candidates) == 0 {
		return errUpstream("Konten diblokir oleh filter keamanan provider: "+trimMessage(chunk.PromptFeedback.BlockReason), false, errors.New(chunk.PromptFeedback.BlockReason))
	}
	for _, cand := range chunk.Candidates {
		if cand.Content != nil {
			var b strings.Builder
			for _, part := range cand.Content.Parts {
				b.WriteString(part.Text)
			}
			if b.Len() > 0 {
				text := b.String()
				result.Text += text
				if err := emit(Chunk{Delta: text}); err != nil {
					return err
				}
			}
		}
		if reason := geminiFinishReason(cand.FinishReason); reason != "" {
			result.FinishReason = reason
		}
	}
	return nil
}

func (p *geminiProvider) consumeJSON(resp *http.Response, result *ChatResult, emit func(Chunk) error) error {
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return classifyBodyError(resp.Request.Context(), err)
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return errInvalidResponse(errors.New("respons Gemini kosong"))
	}
	var chunks []geminiChunk
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal(raw, &chunks); err != nil {
			return errInvalidResponse(err)
		}
	} else {
		var single geminiChunk
		if err := json.Unmarshal(raw, &single); err != nil {
			return errInvalidResponse(err)
		}
		chunks = []geminiChunk{single}
	}
	if len(chunks) == 0 {
		return errInvalidResponse(errors.New("respons Gemini tanpa chunk"))
	}
	for i := range chunks {
		if err := applyGeminiChunk(&chunks[i], result, emit); err != nil {
			return err
		}
	}
	return nil
}

func (p *geminiProvider) consumeSSE(resp *http.Response, result *ChatResult, emit func(Chunk) error) error {
	sawChunk := false
	var emitErr error
	err := readSSE(resp.Body, func(_ string, payload string) error {
		trimmed := strings.TrimSpace(payload)
		if trimmed == "" || trimmed == "[DONE]" {
			return nil
		}
		var chunks []geminiChunk
		if strings.HasPrefix(trimmed, "[") {
			if err := json.Unmarshal([]byte(trimmed), &chunks); err != nil {
				return errInvalidResponse(err)
			}
		} else {
			var single geminiChunk
			if err := json.Unmarshal([]byte(trimmed), &single); err != nil {
				return errInvalidResponse(err)
			}
			chunks = []geminiChunk{single}
		}
		for i := range chunks {
			sawChunk = true
			if err := applyGeminiChunk(&chunks[i], result, emit); err != nil {
				var re *requestError
				if errors.As(err, &re) {
					return midStreamError(re)
				}
				emitErr = err
				return err
			}
		}
		return nil
	})
	if emitErr != nil {
		return emitErr
	}
	if err != nil {
		var re *requestError
		if errors.As(err, &re) || errors.Is(err, errTooLarge) {
			return err
		}
		return classifyBodyError(resp.Request.Context(), err)
	}
	if !sawChunk {
		return errInvalidResponse(errors.New("stream Gemini kosong"))
	}
	return nil
}

func (p *geminiProvider) TestConnection(ctx context.Context) error {
	endpoint := p.baseURL + "/models"
	headers := p.authHeaders("application/json")
	return p.t.do(ctx, func(attemptCtx context.Context) (*http.Request, error) {
		return newJSONRequest(attemptCtx, http.MethodGet, endpoint, headers, nil)
	}, func(resp *http.Response) error {
		_, err := io.Copy(io.Discard, resp.Body)
		if err != nil {
			return classifyBodyError(resp.Request.Context(), err)
		}
		return nil
	})
}
