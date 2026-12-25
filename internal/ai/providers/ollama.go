package providers

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

type ollamaProvider struct {
	id      string
	baseURL string
	apiKey  string
	t       *transport
}

func (p *ollamaProvider) ID() string      { return p.id }
func (p *ollamaProvider) BaseURL() string { return p.baseURL }

type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaLine struct {
	Model           string         `json:"model"`
	Message         *ollamaMessage `json:"message"`
	Done            bool           `json:"done"`
	DoneReason      string         `json:"done_reason"`
	PromptEvalCount int            `json:"prompt_eval_count"`
	EvalCount       int            `json:"eval_count"`
	Error           string         `json:"error"`
}

func (p *ollamaProvider) headers() map[string]string {
	h := map[string]string{"Accept": "application/x-ndjson"}
	if p.apiKey != "" {
		h["Authorization"] = "Bearer " + p.apiKey
	}
	return h
}

func (p *ollamaProvider) ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) (*ChatResult, error) {
	if strings.TrimSpace(req.Model) == "" {
		return nil, apperrConfig("Model AI wajib dipilih.").toAppErr()
	}
	if len(req.Messages) == 0 {
		return nil, apperrConfig("Pesan chat tidak boleh kosong.").toAppErr()
	}
	messages := make([]ollamaMessage, 0, len(req.Messages)+1)
	if strings.TrimSpace(req.System) != "" {
		messages = append(messages, ollamaMessage{Role: "system", Content: req.System})
	}
	for _, m := range req.Messages {
		messages = append(messages, ollamaMessage{Role: m.Role, Content: m.Content})
	}
	payload := map[string]any{
		"model":    req.Model,
		"messages": messages,
		"stream":   true,
	}
	options := map[string]any{}
	if req.MaxTokens > 0 {
		options["num_predict"] = req.MaxTokens
	}
	if req.Temperature != nil {
		options["temperature"] = *req.Temperature
	}
	if len(options) > 0 {
		payload["options"] = options
	}
	if req.JSONSchema != nil && req.SupportsJSONSchema {
		payload["format"] = req.JSONSchema.Schema
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, apperrConfig("Permintaan provider tidak dapat di-encode.").toAppErr()
	}

	endpoint := p.baseURL + "/api/chat"
	headers := p.headers()
	result := &ChatResult{Model: req.Model}

	err = p.t.do(ctx, func(attemptCtx context.Context) (*http.Request, error) {
		return newJSONRequest(attemptCtx, http.MethodPost, endpoint, headers, body)
	}, func(resp *http.Response) error {
		return p.consumeNDJSON(resp, result, emit)
	})
	if err != nil {
		return nil, err
	}
	result.Usage.TotalTokens = result.Usage.PromptTokens + result.Usage.CompletionTokens
	return result, nil
}

func (p *ollamaProvider) consumeNDJSON(resp *http.Response, result *ChatResult, emit func(Chunk) error) error {
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	sawLine := false
	var emitErr error
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var parsed ollamaLine
		if err := json.Unmarshal([]byte(line), &parsed); err != nil {
			return errInvalidResponse(err)
		}
		if parsed.Error != "" {
			return errUpstream("Provider AI mengembalikan kesalahan: "+trimMessage(parsed.Error), false, errors.New(parsed.Error))
		}
		sawLine = true
		if parsed.Model != "" {
			result.Model = parsed.Model
		}
		if parsed.Message != nil && parsed.Message.Content != "" {
			result.Text += parsed.Message.Content
			if err := emit(Chunk{Delta: parsed.Message.Content}); err != nil {
				emitErr = err
				break
			}
		}
		if parsed.Done {
			result.FinishReason = parsed.DoneReason
			result.Usage.PromptTokens = parsed.PromptEvalCount
			result.Usage.CompletionTokens = parsed.EvalCount
		}
	}
	if emitErr != nil {
		return emitErr
	}
	if err := scanner.Err(); err != nil {
		if errors.Is(err, errTooLarge) {
			return err
		}
		return classifyBodyError(resp.Request.Context(), err)
	}
	if !sawLine {
		return errInvalidResponse(errors.New("stream Ollama kosong"))
	}
	return nil
}

func (p *ollamaProvider) TestConnection(ctx context.Context) error {
	endpoint := p.baseURL + "/api/tags"
	headers := p.headers()
	headers["Accept"] = "application/json"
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

func (p *ollamaProvider) ListModels(ctx context.Context) ([]ModelInfo, error) {
	endpoint := p.baseURL + "/api/tags"
	headers := p.headers()
	headers["Accept"] = "application/json"
	var models []ModelInfo
	err := p.t.do(ctx, func(attemptCtx context.Context) (*http.Request, error) {
		return newJSONRequest(attemptCtx, http.MethodGet, endpoint, headers, nil)
	}, func(resp *http.Response) error {
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			return classifyBodyError(resp.Request.Context(), err)
		}
		var parsed struct {
			Models []struct {
				Name  string `json:"name"`
				Model string `json:"model"`
			} `json:"models"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil {
			return errInvalidResponse(err)
		}
		for _, m := range parsed.Models {
			id := strings.TrimSpace(m.Model)
			if id == "" {
				id = strings.TrimSpace(m.Name)
			}
			if id == "" {
				continue
			}
			models = append(models, ModelInfo{ID: id, Name: m.Name})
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
