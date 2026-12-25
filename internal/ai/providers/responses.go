package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
)

// responsesProvider memanggil OpenAI Responses API (POST /responses) dengan
// streaming SSE dan fallback JSON non-stream. Dipakai untuk model GPT family
// di OpenCode Console (recommended_api "responses").
type responsesProvider struct {
	id      string
	baseURL string
	apiKey  string
	t       *transport
}

func (p *responsesProvider) ID() string      { return p.id }
func (p *responsesProvider) BaseURL() string { return p.baseURL }

type responsesUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

type responsesOutputContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type responsesOutputItem struct {
	Type    string                   `json:"type"`
	Content []responsesOutputContent `json:"content"`
}

func (it *responsesOutputItem) text() string {
	if it == nil {
		return ""
	}
	var b strings.Builder
	for _, c := range it.Content {
		if c.Type == "output_text" || c.Type == "text" || c.Type == "" {
			b.WriteString(c.Text)
		}
	}
	return b.String()
}

type responsesAPIError struct {
	Message string `json:"message"`
	Type    string `json:"type"`
	Code    any    `json:"code"`
}

type responsesIncomplete struct {
	Reason string `json:"reason"`
}

type responsesObject struct {
	ID                string                `json:"id"`
	Model             string                `json:"model"`
	Status            string                `json:"status"`
	Output            []responsesOutputItem `json:"output"`
	OutputText        string                `json:"output_text"`
	Usage             *responsesUsage       `json:"usage"`
	IncompleteDetails *responsesIncomplete  `json:"incomplete_details"`
	Error             *responsesAPIError    `json:"error"`
}

func (o *responsesObject) text() string {
	if o == nil {
		return ""
	}
	var b strings.Builder
	for i := range o.Output {
		item := &o.Output[i]
		if item.Type != "" && item.Type != "message" {
			continue
		}
		b.WriteString(item.text())
	}
	if b.Len() == 0 && o.OutputText != "" {
		return o.OutputText
	}
	return b.String()
}

func (o *responsesObject) finishReason() string {
	if o == nil {
		return ""
	}
	if o.IncompleteDetails != nil && strings.TrimSpace(o.IncompleteDetails.Reason) != "" {
		return o.IncompleteDetails.Reason
	}
	if o.Status == "" || o.Status == "completed" {
		return "stop"
	}
	return o.Status
}

type responsesStreamEvent struct {
	Type     string               `json:"type"`
	Delta    string               `json:"delta"`
	Text     string               `json:"text"`
	Message  string               `json:"message"`
	Error    *responsesAPIError   `json:"error"`
	Response *responsesObject     `json:"response"`
	Item     *responsesOutputItem `json:"item"`
}

func responsesError(apiErr *responsesAPIError) *requestError {
	if apiErr == nil {
		return errInvalidResponse(errors.New("error Responses kosong"))
	}
	msg := trimMessage(apiErr.Message)
	if msg == "" {
		msg = trimMessage(apiErr.Type)
	}
	if msg == "" {
		msg = "Respons AI mengembalikan kesalahan."
	}
	typ := strings.ToLower(apiErr.Type)
	switch {
	case strings.Contains(typ, "auth") || strings.Contains(typ, "api_key") || strings.Contains(typ, "permission"):
		return &requestError{code: "MF-AI-401", message: "Autentikasi provider AI gagal. Periksa API key.", cause: errors.New(msg)}
	case strings.Contains(typ, "rate_limit") || strings.Contains(typ, "quota"):
		return &requestError{code: "MF-AI-429", message: "Provider AI membatasi laju permintaan: " + msg, cause: errors.New(msg)}
	default:
		return &requestError{code: "MF-AI-UPSTREAM", message: "Provider AI mengembalikan kesalahan: " + msg, cause: errors.New(msg)}
	}
}

func (p *responsesProvider) authHeaders(accept string) map[string]string {
	h := map[string]string{"Accept": accept}
	if p.apiKey != "" {
		h["Authorization"] = "Bearer " + p.apiKey
	}
	return h
}

func (p *responsesProvider) ChatStream(ctx context.Context, req ChatRequest, emit func(Chunk) error) (*ChatResult, error) {
	if strings.TrimSpace(req.Model) == "" {
		return nil, apperrConfig("Model AI wajib dipilih.").toAppErr()
	}
	if len(req.Messages) == 0 {
		return nil, apperrConfig("Pesan chat tidak boleh kosong.").toAppErr()
	}

	var instructions []string
	if strings.TrimSpace(req.System) != "" {
		instructions = append(instructions, strings.TrimSpace(req.System))
	}
	input := make([]map[string]any, 0, len(req.Messages))
	for _, m := range req.Messages {
		role := strings.TrimSpace(m.Role)
		if role == "system" || role == "developer" {
			if strings.TrimSpace(m.Content) != "" {
				instructions = append(instructions, strings.TrimSpace(m.Content))
			}
			continue
		}
		if role == "" {
			role = "user"
		}
		input = append(input, map[string]any{"role": role, "content": m.Content})
	}
	if len(input) == 0 {
		return nil, apperrConfig("Pesan pengguna untuk Responses API tidak boleh kosong.").toAppErr()
	}

	payload := map[string]any{
		"model":  req.Model,
		"input":  input,
		"stream": true,
	}
	if len(instructions) > 0 {
		payload["instructions"] = strings.Join(instructions, "\n\n")
	}
	if req.MaxTokens > 0 {
		payload["max_output_tokens"] = req.MaxTokens
	}
	if req.Temperature != nil {
		payload["temperature"] = *req.Temperature
	}
	if req.JSONSchema != nil && req.SupportsJSONSchema {
		name := req.JSONSchema.Name
		if name == "" {
			name = "response"
		}
		payload["text"] = map[string]any{
			"format": map[string]any{
				"type":   "json_schema",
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

	endpoint := p.baseURL + "/responses"
	result := &ChatResult{Model: req.Model}
	headers := p.authHeaders("text/event-stream")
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

func (p *responsesProvider) consumeJSON(resp *http.Response, result *ChatResult, emit func(Chunk) error) error {
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return classifyBodyError(resp.Request.Context(), err)
	}
	var obj responsesObject
	if err := json.Unmarshal(raw, &obj); err != nil {
		return errInvalidResponse(err)
	}
	if obj.Error != nil {
		return responsesError(obj.Error)
	}
	if obj.Model != "" {
		result.Model = obj.Model
	}
	result.FinishReason = obj.finishReason()
	applyResponsesUsage(result, obj.Usage)
	if text := obj.text(); text != "" {
		result.Text = text
		if err := emit(Chunk{Delta: text}); err != nil {
			return err
		}
	}
	return nil
}

func applyResponsesUsage(result *ChatResult, usage *responsesUsage) {
	if usage == nil {
		return
	}
	result.Usage.PromptTokens = usage.InputTokens
	result.Usage.CompletionTokens = usage.OutputTokens
	result.Usage.TotalTokens = usage.TotalTokens
}

func (p *responsesProvider) consumeSSE(resp *http.Response, result *ChatResult, emit func(Chunk) error) error {
	sawEvent := false
	sawDelta := false
	var emitErr error
	err := readSSE(resp.Body, func(eventName, payload string) error {
		if strings.TrimSpace(payload) == "[DONE]" {
			return errStopSSE
		}
		var ev responsesStreamEvent
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			return errInvalidResponse(err)
		}
		typ := ev.Type
		if typ == "" {
			typ = eventName
		}
		switch typ {
		case "response.output_text.delta":
			sawEvent = true
			if ev.Delta != "" {
				sawDelta = true
				result.Text += ev.Delta
				if err := emit(Chunk{Delta: ev.Delta}); err != nil {
					emitErr = err
					return err
				}
			}
		case "response.output_text.done":
			sawEvent = true
			if !sawDelta && result.Text == "" && ev.Text != "" {
				result.Text = ev.Text
				if err := emit(Chunk{Delta: ev.Text}); err != nil {
					emitErr = err
					return err
				}
			}
		case "response.output_item.done":
			sawEvent = true
			if !sawDelta && result.Text == "" && ev.Item != nil {
				if text := ev.Item.text(); text != "" {
					result.Text = text
					if err := emit(Chunk{Delta: text}); err != nil {
						emitErr = err
						return err
					}
				}
			}
		case "response.completed", "response.incomplete":
			sawEvent = true
			if ev.Response != nil {
				if ev.Response.Model != "" {
					result.Model = ev.Response.Model
				}
				applyResponsesUsage(result, ev.Response.Usage)
				result.FinishReason = ev.Response.finishReason()
				if !sawDelta && result.Text == "" {
					if text := ev.Response.text(); text != "" {
						result.Text = text
						if err := emit(Chunk{Delta: text}); err != nil {
							emitErr = err
							return err
						}
					}
				}
			} else if result.FinishReason == "" {
				result.FinishReason = "stop"
			}
			return errStopSSE
		case "response.failed":
			sawEvent = true
			if ev.Response != nil && ev.Response.Error != nil {
				return midStreamError(responsesError(ev.Response.Error))
			}
			if ev.Error != nil {
				return midStreamError(responsesError(ev.Error))
			}
			if ev.Message != "" {
				return errUpstream("Respons AI gagal: "+trimMessage(ev.Message), false, errors.New(ev.Message))
			}
			return errUpstream("Respons AI gagal.", false, errors.New("response.failed"))
		case "error":
			sawEvent = true
			if ev.Error != nil {
				return midStreamError(responsesError(ev.Error))
			}
			msg := trimMessage(ev.Message)
			if msg == "" {
				msg = "Respons AI mengembalikan error."
			}
			return errUpstream("Provider AI mengembalikan kesalahan: "+msg, false, errors.New(msg))
		default:
			// Event metadata lain (response.created/in_progress, content_part.*,
			// output_item.added, keep-alive) tidak menghasilkan teks.
			if typ != "" {
				sawEvent = true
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
	if !sawEvent {
		return errInvalidResponse(errors.New("stream Responses kosong"))
	}
	return nil
}

func (p *responsesProvider) TestConnection(ctx context.Context) error {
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
