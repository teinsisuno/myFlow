package opencode

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// maxResponseBytes membatasi respons API OpenCode yang dibaca (8 MiB).
const maxResponseBytes = 8 << 20

// apiError adalah error HTTP dari OpenCode server.
type apiError struct {
	Status int
	Body   string
	method string
	path   string
}

func (e *apiError) Error() string {
	msg := strings.TrimSpace(e.Body)
	if len(msg) > 300 {
		msg = msg[:300] + "…"
	}
	return fmt.Sprintf("opencode API %s %s → HTTP %d: %s", e.method, e.path, e.Status, msg)
}

func (e *apiError) notFound() bool { return e.Status == http.StatusNotFound }

// apiClient adalah klien HTTP OpenCode v2 API dengan Basic auth (username
// "opencode", password dari output `opencode serve`).
type apiClient struct {
	baseURL  string
	password string
	http     *http.Client
}

func newAPIClient(baseURL, password string) *apiClient {
	return &apiClient{
		baseURL:  strings.TrimRight(baseURL, "/"),
		password: password,
		http:     &http.Client{Timeout: 15 * time.Second},
	}
}

func (c *apiClient) do(ctx context.Context, method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode body: %w", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	req.SetBasicAuth("opencode", c.password)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return &apiError{Status: resp.StatusCode, Body: string(raw), method: method, path: path}
	}
	if out != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode %s %s: %w", method, path, err)
		}
	}
	return nil
}

// --- Model API (kontrak terverifikasi: OpenCode v2.0.16 /openapi.json) ---

type apiStructuredError struct {
	Type    string `json:"type"`
	Message string `json:"message"`
	Status  int    `json:"status,omitempty"`
}

type apiModelRef struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerID"`
}

type apiTokens struct {
	Input     float64 `json:"input"`
	Output    float64 `json:"output"`
	Reasoning float64 `json:"reasoning"`
	Cache     struct {
		Read  float64 `json:"read"`
		Write float64 `json:"write"`
	} `json:"cache"`
}

type apiSession struct {
	ID      string         `json:"id"`
	Outcome string         `json:"outcome,omitempty"`
	Title   string         `json:"title"`
	Cost    float64        `json:"cost"`
	Tokens  apiTokens      `json:"tokens"`
	Model   apiModelRef    `json:"model"`
	Time    map[string]any `json:"time"`
}

type apiSessionEnvelope struct {
	Data apiSession `json:"data"`
}

type apiInboxEnvelope struct {
	Data struct {
		ID string `json:"id"`
	} `json:"data"`
}

type apiContentState struct {
	Status  string                 `json:"status"`
	Input   json.RawMessage        `json:"input,omitempty"`
	Content []apiToolContent       `json:"content,omitempty"`
	Error   *apiStructuredError    `json:"error,omitempty"`
	Meta    map[string]interface{} `json:"metadata,omitempty"`
}

type apiToolContent struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

type apiContent struct {
	Type  string          `json:"type"`
	Text  string          `json:"text,omitempty"`
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	State apiContentState `json:"state,omitempty"`
}

type apiMessage struct {
	ID      string              `json:"id"`
	Type    string              `json:"type"`
	Content []apiContent        `json:"content,omitempty"`
	Outcome string              `json:"outcome,omitempty"`
	Error   *apiStructuredError `json:"error,omitempty"`
	Time    struct {
		Created   float64 `json:"created"`
		Completed float64 `json:"completed"`
	} `json:"time"`
}

type apiMessagesEnvelope struct {
	Data []apiMessage `json:"data"`
}

type apiPermission struct {
	ID        string   `json:"id"`
	SessionID string   `json:"sessionID"`
	Action    string   `json:"action"`
	Resources []string `json:"resources"`
	Save      []string `json:"save,omitempty"`
	Message   string   `json:"message,omitempty"`
}

type apiPermissionsEnvelope struct {
	Data []apiPermission `json:"data"`
}

type apiFileDiff struct {
	File      string `json:"file"`
	Patch     string `json:"patch"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Status    string `json:"status"`
}

type apiDiffEnvelope struct {
	Data []apiFileDiff `json:"data"`
}

func (c *apiClient) createSession(ctx context.Context, title, directory string) (apiSession, error) {
	body := map[string]any{"title": title}
	if strings.TrimSpace(directory) != "" {
		body["location"] = map[string]any{"directory": directory}
	}
	var env apiSessionEnvelope
	if err := c.do(ctx, http.MethodPost, "/api/session", body, &env); err != nil {
		return apiSession{}, err
	}
	return env.Data, nil
}

func (c *apiClient) getSession(ctx context.Context, sessionID string) (apiSession, error) {
	var env apiSessionEnvelope
	if err := c.do(ctx, http.MethodGet, "/api/session/"+url.PathEscape(sessionID), nil, &env); err != nil {
		return apiSession{}, err
	}
	return env.Data, nil
}

func (c *apiClient) deleteSession(ctx context.Context, sessionID string) error {
	err := c.do(ctx, http.MethodDelete, "/api/session/"+url.PathEscape(sessionID), nil, nil)
	if ae, ok := err.(*apiError); ok && ae.notFound() {
		return nil
	}
	return err
}

func (c *apiClient) promptSession(ctx context.Context, sessionID, text string, resume bool) error {
	body := map[string]any{"text": text}
	if resume {
		body["resume"] = true
	}
	return c.do(ctx, http.MethodPost, "/api/session/"+url.PathEscape(sessionID)+"/prompt", body, &apiInboxEnvelope{})
}

func (c *apiClient) interruptSession(ctx context.Context, sessionID string) error {
	return c.do(ctx, http.MethodPost, "/api/session/"+url.PathEscape(sessionID)+"/interrupt", nil, nil)
}

func (c *apiClient) listMessages(ctx context.Context, sessionID string) ([]apiMessage, error) {
	var env apiMessagesEnvelope
	path := "/api/session/" + url.PathEscape(sessionID) + "/message?order=asc&limit=200"
	if err := c.do(ctx, http.MethodGet, path, nil, &env); err != nil {
		return nil, err
	}
	return env.Data, nil
}

func (c *apiClient) listPermissions(ctx context.Context, sessionID string) ([]apiPermission, error) {
	var env apiPermissionsEnvelope
	if err := c.do(ctx, http.MethodGet, "/api/session/"+url.PathEscape(sessionID)+"/permission", nil, &env); err != nil {
		return nil, err
	}
	return env.Data, nil
}

// replyPermission menjawab permission request OpenCode: "once" (setujui satu
// kali) atau "reject" (tolak).
func (c *apiClient) replyPermission(ctx context.Context, sessionID, requestID, decision, message string) error {
	body := map[string]any{"decision": decision}
	if strings.TrimSpace(message) != "" {
		body["message"] = message
	}
	path := "/api/session/" + url.PathEscape(sessionID) + "/permission/" + url.PathEscape(requestID) + "/reply"
	return c.do(ctx, http.MethodPost, path, body, nil)
}

func (c *apiClient) sessionDiff(ctx context.Context, sessionID string) ([]apiFileDiff, error) {
	var env apiDiffEnvelope
	if err := c.do(ctx, http.MethodGet, "/api/session/"+url.PathEscape(sessionID)+"/diff", nil, &env); err != nil {
		return nil, err
	}
	return env.Data, nil
}
