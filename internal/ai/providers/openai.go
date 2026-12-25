package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type openAICompat struct {
	id      string
	kind    string
	baseURL string
	apiKey  string
	t       *transport
}

func (p *openAICompat) ID() string      { return p.id }
func (p *openAICompat) BaseURL() string { return p.baseURL }

type oaUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type oaError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    any    `json:"code"`
}

type oaChunk struct {
	Model   string     `json:"model"`
	Choices []oaChoice `json:"choices"`
	Usage   *oaUsage   `json:"usage"`
	Error   *oaError   `json:"error"`
}

type oaChoice struct {
	Delta struct {
		Content string `json:"content"`
		Role    string `json:"role"`
	} `json:"delta"`
	Message *struct {
		Content string `json:"content"`
		Role    string `json:"role"`
	} `json:"message"`
	FinishReason *string `json:"finish_reason"`
}

func (p *openAICompat) authHeaders() map[string]string {
	h := map[string]string{
		"Accept": "text/event-stream",
	}
	if p.apiKey != "" {
		h["Authorization"] = "Bearer " + p.apiKey
	}
	return h
}

func (p *openAICompat) ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) (*ChatResult, error) {
	if strings.TrimSpace(req.Model) == "" {
		return nil, apperrConfig("Model AI wajib dipilih.").toAppErr()
	}
	if len(req.Messages) == 0 {
		return nil, apperrConfig("Pesan chat tidak boleh kosong.").toAppErr()
	}
	payload := map[string]any{
		"model":          req.Model,
		"stream":         true,
		"stream_options": map[string]any{"include_usage": true},
	}
	messages := make([]Message, 0, len(req.Messages)+1)
	if strings.TrimSpace(req.System) != "" {
		messages = append(messages, Message{Role: "system", Content: req.System})
	}
	messages = append(messages, req.Messages...)
	payload["messages"] = messages
	if req.MaxTokens > 0 {
		payload["max_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if req.JSONSchema != nil && req.SupportsJSONSchema {
		name := req.JSONSchema.Name
		if name == "" {
			name = "response"
		}
		payload["response_format"] = map[string]any{
			"type": "json_schema",
			"json_schema": map[string]any{
				"name":   name,
				"strict": req.JSONSchema.Strict,
				"schema": req.JSONSchema.Schema,
			},
		}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, apperrConfig("Permintaan provider tidak dapat di-encode.").toAppErr()
	}

	endpoint := p.baseURL + "/chat/completions"
	result := &ChatResult{Model: req.Model}
	headers := p.authHeaders()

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
	if result.Usage.TotalTokens == 0 && result.Usage.PromptTokens+result.Usage.CompletionTokens > 0 {
		result.Usage.TotalTokens = result.Usage.PromptTokens + result.Usage.CompletionTokens
	}
	return result, nil
}

func (p *openAICompat) consumeJSON(resp *http.Response, result *ChatResult, emit func(Chunk) error) error {
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return classifyBodyError(resp.Request.Context(), err)
	}
	var chunk oaChunk
	if err := json.Unmarshal(raw, &chunk); err != nil {
		return errInvalidResponse(err)
	}
	if chunk.Error != nil {
		return errInvalidResponse(fmt.Errorf("provider: %s", trimMessage(chunk.Error.Message)))
	}
	if chunk.Model != "" {
		result.Model = chunk.Model
	}
	if chunk.Usage != nil {
		result.Usage = Usage{
			PromptTokens:     chunk.Usage.PromptTokens,
			CompletionTokens: chunk.Usage.CompletionTokens,
			TotalTokens:      chunk.Usage.TotalTokens,
		}
	}
	for _, ch := range chunk.Choices {
		content := ch.Delta.Content
		if content == "" && ch.Message != nil {
			content = ch.Message.Content
		}
		if content != "" {
			result.Text += content
			if err := emit(Chunk{Delta: content}); err != nil {
				return err
			}
		}
		if ch.FinishReason != nil && *ch.FinishReason != "" {
			result.FinishReason = *ch.FinishReason
		}
	}
	return nil
}

func (p *openAICompat) consumeSSE(resp *http.Response, result *ChatResult, emit func(Chunk) error) error {
	sawEvent := false
	sawDone := false
	var emitErr error
	err := readSSE(resp.Body, func(_ string, payload string) error {
		if strings.TrimSpace(payload) == "[DONE]" {
			sawDone = true
			return errStopSSE
		}
		var chunk oaChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			return errInvalidResponse(err)
		}
		if chunk.Error != nil {
			msg := trimMessage(chunk.Error.Message)
			if msg == "" {
				msg = trimMessage(chunk.Error.Type)
			}
			return errInvalidResponse(fmt.Errorf("provider: %s", msg))
		}
		sawEvent = true
		if chunk.Model != "" {
			result.Model = chunk.Model
		}
		if chunk.Usage != nil {
			result.Usage = Usage{
				PromptTokens:     chunk.Usage.PromptTokens,
				CompletionTokens: chunk.Usage.CompletionTokens,
				TotalTokens:      chunk.Usage.TotalTokens,
			}
		}
		for _, ch := range chunk.Choices {
			if ch.Delta.Content != "" {
				result.Text += ch.Delta.Content
				if err := emit(Chunk{Delta: ch.Delta.Content}); err != nil {
					emitErr = err
					return err
				}
			}
			if ch.FinishReason != nil && *ch.FinishReason != "" {
				result.FinishReason = *ch.FinishReason
			}
		}
		return nil
	})
	if errors.Is(err, errStopSSE) {
		err = nil
	}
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
	if !sawEvent && !sawDone {
		return errInvalidResponse(errors.New("stream SSE kosong"))
	}
	return nil
}

func (p *openAICompat) TestConnection(ctx context.Context) error {
	endpoint := p.baseURL + "/models"
	headers := map[string]string{"Accept": "application/json"}
	if p.apiKey != "" {
		headers["Authorization"] = "Bearer " + p.apiKey
	}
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

func (p *openAICompat) ListModels(ctx context.Context) ([]ModelInfo, error) {
	endpoint := p.baseURL + "/models"
	headers := map[string]string{"Accept": "application/json"}
	if p.apiKey != "" {
		headers["Authorization"] = "Bearer " + p.apiKey
	}
	var models []ModelInfo
	err := p.t.do(ctx, func(attemptCtx context.Context) (*http.Request, error) {
		return newJSONRequest(attemptCtx, http.MethodGet, endpoint, headers, nil)
	}, func(resp *http.Response) error {
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			return classifyBodyError(resp.Request.Context(), err)
		}
		var parsed struct {
			Data []struct {
				ID string `json:"id"`
			} `json:"data"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return errInvalidResponse(err)
		}
		for _, d := range parsed.Data {
			if strings.TrimSpace(d.ID) != "" {
				models = append(models, ModelInfo{ID: d.ID})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if models == nil {
		models = []ModelInfo{}
	}
	return models, nil
}

func classifyBodyError(ctx context.Context, err error) error {
	if errors.Is(err, errTooLarge) {
		return err
	}
	var re *requestError
	if errors.As(err, &re) {
		return err
	}
	if errors.Is(err, context.DeadlineExceeded) || isNetTimeout(err) {
		return errTimeout(err, ctx.Err() == nil)
	}
	if errors.Is(err, context.Canceled) {
		return errTimeout(err, false)
	}
	return errInvalidResponse(err)
}

func apperrConfig(msg string) *requestError {
	return &requestError{code: "MF-AI-CONFIG", message: msg}
}
