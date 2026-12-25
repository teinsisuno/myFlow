package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

const anthropicVersion = "2023-06-01"

type anthropicProvider struct {
	id      string
	baseURL string
	apiKey  string
	// bearerAuth=true mengirim Authorization: Bearer (OpenCode Console
	// Anthropic Messages) alih-alih x-api-key (Anthropic API langsung).
	bearerAuth bool
	t          *transport
}

func (p *anthropicProvider) ID() string      { return p.id }
func (p *anthropicProvider) BaseURL() string { return p.baseURL }

type antError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
}

type antUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type antEvent struct {
	Type    string `json:"type"`
	Message *struct {
		Model string   `json:"model"`
		Usage antUsage `json:"usage"`
	} `json:"message"`
	Delta *struct {
		Type       string `json:"type"`
		Text       string `json:"text"`
		StopReason string `json:"stop_reason"`
	} `json:"delta"`
	Usage *antUsage `json:"usage"`
	Error *antError `json:"error"`
}

type antContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type antResponse struct {
	Model      string            `json:"model"`
	Content    []antContentBlock `json:"content"`
	StopReason string            `json:"stop_reason"`
	Usage      antUsage          `json:"usage"`
	Error      *antError         `json:"error"`
}

func (p *anthropicProvider) headers(accept string) map[string]string {
	h := map[string]string{
		"anthropic-version": anthropicVersion,
		"Accept":            accept,
	}
	if p.apiKey != "" {
		if p.bearerAuth {
			h["Authorization"] = "Bearer " + p.apiKey
		} else {
			h["x-api-key"] = p.apiKey
		}
	}
	return h
}

func (p *anthropicProvider) ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) (*ChatResult, error) {
	if strings.TrimSpace(req.Model) == "" {
		return nil, apperrConfig("Model AI wajib dipilih.").toAppErr()
	}
	if len(req.Messages) == 0 {
		return nil, apperrConfig("Pesan chat tidak boleh kosong.").toAppErr()
	}

	systemParts := make([]string, 0, 2)
	if strings.TrimSpace(req.System) != "" {
		systemParts = append(systemParts, strings.TrimSpace(req.System))
	}
	messages := make([]Message, 0, len(req.Messages))
	for _, m := range req.Messages {
		if m.Role == "system" {
			if strings.TrimSpace(m.Content) != "" {
				systemParts = append(systemParts, strings.TrimSpace(m.Content))
			}
			continue
		}
		messages = append(messages, m)
	}
	if len(messages) == 0 {
		return nil, apperrConfig("Pesan pengguna untuk Anthropic tidak boleh kosong.").toAppErr()
	}
	maxTokens := req.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	payload := map[string]any{
		"model":      req.Model,
		"max_tokens": maxTokens,
		"messages":   messages,
		"stream":     true,
	}
	if len(systemParts) > 0 {
		payload["system"] = strings.Join(systemParts, "\n\n")
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, apperrConfig("Permintaan provider tidak dapat di-encode.").toAppErr()
	}

	endpoint := p.baseURL + "/messages"
	headers := p.headers("text/event-stream")
	result := &ChatResult{Model: req.Model}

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
	result.Usage.TotalTokens = result.Usage.PromptTokens + result.Usage.CompletionTokens
	return result, nil
}

func anthropicError(errObj *antError) *requestError {
	if errObj == nil {
		return errInvalidResponse(errors.New("error Anthropic kosong"))
	}
	msg := trimMessage(errObj.Message)
	if msg == "" {
		msg = trimMessage(errObj.Type)
	}
	switch errObj.Type {
	case "authentication_error", "permission_error":
		return &requestError{code: "MF-AI-401", message: "Autentikasi provider AI gagal. Periksa API key.", cause: errors.New(msg)}
	case "rate_limit_error":
		return &requestError{code: "MF-AI-429", message: "Provider AI membatasi laju permintaan: " + msg, retryable: true, cause: errors.New(msg)}
	case "overloaded_error", "api_error":
		return &requestError{code: "MF-AI-UPSTREAM", message: "Provider AI sedang bermasalah: " + msg, retryable: true, cause: errors.New(msg)}
	default:
		return &requestError{code: "MF-AI-UPSTREAM", message: "Provider AI mengembalikan kesalahan: " + msg, cause: errors.New(msg)}
	}
}

func (p *anthropicProvider) consumeJSON(resp *http.Response, result *ChatResult, emit func(Chunk) error) error {
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return classifyBodyError(resp.Request.Context(), err)
	}
	var parsed antResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return errInvalidResponse(err)
	}
	if parsed.Error != nil {
		return anthropicError(parsed.Error)
	}
	if parsed.Model != "" {
		result.Model = parsed.Model
	}
	result.FinishReason = parsed.StopReason
	result.Usage = Usage{
		PromptTokens:     parsed.Usage.InputTokens,
		CompletionTokens: parsed.Usage.OutputTokens,
	}
	for _, block := range parsed.Content {
		if block.Type == "text" && block.Text != "" {
			result.Text += block.Text
			if err := emit(Chunk{Delta: block.Text}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *anthropicProvider) consumeSSE(resp *http.Response, result *ChatResult, emit func(Chunk) error) error {
	sawEvent := false
	var emitErr error
	err := readSSE(resp.Body, func(_ string, payload string) error {
		var ev antEvent
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			return errInvalidResponse(err)
		}
		sawEvent = true
		switch ev.Type {
		case "message_start":
			if ev.Message != nil {
				if ev.Message.Model != "" {
					result.Model = ev.Message.Model
				}
				result.Usage.PromptTokens = ev.Message.Usage.InputTokens
				if ev.Message.Usage.OutputTokens > 0 {
					result.Usage.CompletionTokens = ev.Message.Usage.OutputTokens
				}
			}
		case "content_block_delta":
			if ev.Delta != nil && (ev.Delta.Type == "" || ev.Delta.Type == "text_delta") && ev.Delta.Text != "" {
				result.Text += ev.Delta.Text
				if err := emit(Chunk{Delta: ev.Delta.Text}); err != nil {
					emitErr = err
					return err
				}
			}
		case "message_delta":
			if ev.Delta != nil && ev.Delta.StopReason != "" {
				result.FinishReason = ev.Delta.StopReason
			}
			if ev.Usage != nil && ev.Usage.OutputTokens > 0 {
				result.Usage.CompletionTokens = ev.Usage.OutputTokens
			}
		case "error":
			return midStreamError(anthropicError(ev.Error))
		case "message_stop", "ping", "content_block_start", "content_block_stop":
			// tidak menghasilkan delta teks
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
	if !sawEvent {
		return errInvalidResponse(errors.New("stream Anthropic kosong"))
	}
	return nil
}

func (p *anthropicProvider) TestConnection(ctx context.Context) error {
	endpoint := p.baseURL + "/models"
	headers := p.headers("application/json")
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
