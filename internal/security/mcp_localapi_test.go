package security

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"myflow/internal/ai"
	aicontext "myflow/internal/ai/context"
	"myflow/internal/ai/permissions"
	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/architecture"
	"myflow/internal/backend"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
	"myflow/internal/design"
	"myflow/internal/idea"
	"myflow/internal/localapi"
	"myflow/internal/mcp"
	"myflow/internal/projects"
	"myflow/internal/uiux"
)

type secClock struct {
	v time.Time
}

func (c *secClock) Now() time.Time { return c.v }

type mcpSecEnv struct {
	t     *testing.T
	ctx   context.Context
	db    *db.DB
	paths config.Paths
	mcp   *mcp.Service
	api   *localapi.Service
	tasks *tasks.Manager
	p1    string
	p2    string
	clock *secClock
}

func newMcpSecEnv(t *testing.T) *mcpSecEnv {
	t.Helper()
	ctx := context.Background()
	database := dbtest.OpenTemp(t)
	paths := config.FromRoot(t.TempDir())
	if err := paths.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	projSvc := projects.New(database, paths, logger)
	if err := projSvc.EnsureTemplates(ctx); err != nil {
		t.Fatalf("EnsureTemplates: %v", err)
	}
	ideaSvc := idea.New(database, logger)
	archSvc := architecture.New(database, logger)
	designSvc := design.New(database, logger)
	uiuxSvc := uiux.New(database, logger)
	backendSvc := backend.New(database, logger)
	aiSvc := ai.New(database, logger)
	compiler := aicontext.New(database, logger)
	perms := permissions.New(database, logger)
	tasksSvc := tasks.New(database, logger, compiler, aiSvc)
	tasksSvc.SetPermissions(perms)
	clk := &secClock{v: time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)}
	mcpSvc, err := mcp.NewService(mcp.Deps{
		DB: database, Logger: logger, Projects: projSvc, Idea: ideaSvc,
		Architecture: archSvc, Design: designSvc, UIUX: uiuxSvc, Backend: backendSvc,
		Compiler: compiler, Tasks: tasksSvc, TokenDir: filepath.Join(paths.ConfigDir, "mcp_tokens"),
		Version: "test-sec", Clock: clk.Now, RateLimit: 3, RateWindow: time.Minute,
	})
	if err != nil {
		t.Fatalf("mcp.NewService: %v", err)
	}
	apiSvc, err := localapi.NewService(localapi.Deps{
		DB: database, Logger: logger, MCP: mcpSvc, Version: "test-sec",
		TokenDir: filepath.Join(paths.ConfigDir, "localapi_tokens"),
		Clock:    clk.Now, RateLimit: 2, RateWindow: time.Minute,
	})
	if err != nil {
		t.Fatalf("localapi.NewService: %v", err)
	}
	t.Cleanup(func() {
		mcpSvc.Shutdown(context.Background())
		apiSvc.Shutdown(context.Background())
		_ = tasksSvc.Shutdown(context.Background())
	})
	p1, err := projSvc.Create(ctx, projects.ProjectInput{Name: "Proyek Satu"})
	if err != nil {
		t.Fatalf("create p1: %v", err)
	}
	p2, err := projSvc.Create(ctx, projects.ProjectInput{Name: "Proyek Dua"})
	if err != nil {
		t.Fatalf("create p2: %v", err)
	}
	if _, err := ideaSvc.CreateRequirement(ctx, p1.Project.ID, idea.RequirementInput{
		Title: "Fitur satu", Description: "Isi satu", Kind: "functional",
	}); err != nil {
		t.Fatalf("requirement p1: %v", err)
	}
	const secretP2 = "RAHASIA_P2_MCP_8d47"
	if _, err := ideaSvc.CreateRequirement(ctx, p2.Project.ID, idea.RequirementInput{
		Title: secretP2, Description: secretP2, Kind: "functional",
	}); err != nil {
		t.Fatalf("requirement p2: %v", err)
	}
	return &mcpSecEnv{t: t, ctx: ctx, db: database, paths: paths, mcp: mcpSvc, api: apiSvc, tasks: tasksSvc,
		p1: p1.Project.ID, p2: p2.Project.ID, clock: clk}
}

func freeLocalPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func postMCP(t *testing.T, url, body, token string, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, raw
}

// TestMCPHTTPSecurityControls menguji seluruh kontrol keamanan transport MCP:
// autentikasi, scope, project scope, origin, batas body, rate limit, dan
// isolasi rate limit antar token.
func TestMCPHTTPSecurityControls(t *testing.T) {
	env := newMcpSecEnv(t)
	port := freeLocalPort(t)
	st, err := env.mcp.Enable(env.ctx, port)
	if err != nil {
		t.Fatalf("Enable MCP: %v", err)
	}
	url := st.URL
	scoped := func(scope, pid string) string {
		gen, gerr := env.mcp.GenerateToken(env.ctx, mcp.TokenInput{Label: "sec-" + scope, Scopes: scope, ProjectID: pid})
		if gerr != nil {
			t.Fatalf("GenerateToken(%s): %v", scope, gerr)
		}
		return gen.Token
	}
	readP1 := scoped(mcp.ScopeTokenRead, env.p1)
	writeP1 := scoped(mcp.ScopeTokenWrite, env.p1)
	allRead := scoped(mcp.ScopeTokenRead, "")
	genRevoked, err := env.mcp.GenerateToken(env.ctx, mcp.TokenInput{Label: "revoke-me", Scopes: mcp.ScopeTokenRead, ProjectID: env.p1})
	if err != nil {
		t.Fatalf("GenerateToken revoked: %v", err)
	}
	if err := env.mcp.RevokeToken(env.ctx, genRevoked.Permission.ID); err != nil {
		t.Fatalf("RevokeToken: %v", err)
	}

	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`

	// --- Transport controls (sebelum rate limit habis) ---
	if resp, _ := postMCP(t, url, initBody, "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tanpa token = %d, want 401", resp.StatusCode)
	} else if resp.Header.Get("WWW-Authenticate") == "" {
		t.Fatal("401 tanpa WWW-Authenticate")
	}
	if resp, _ := postMCP(t, url, initBody, "Basic dXNlcjpwYXNz", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("skema auth salah = %d, want 401", resp.StatusCode)
	}
	if resp, _ := postMCP(t, url, initBody, "mfmcp_palsu_sekali", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token palsu = %d, want 401", resp.StatusCode)
	}
	if resp, _ := postMCP(t, url, initBody, genRevoked.Token, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token dicabut = %d, want 401", resp.StatusCode)
	}
	resp, _ := postMCP(t, url, initBody, readP1, map[string]string{"Origin": "http://evil.example"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("origin asing = %d, want 403", resp.StatusCode)
	}
	if acao := resp.Header.Get("Access-Control-Allow-Origin"); acao != "" {
		t.Fatalf("CORS wildcard muncul: %q", acao)
	}
	// GET ditolak 405, path lain 404.
	getReq, _ := http.NewRequest(http.MethodGet, url, nil)
	getReq.Header.Set("Authorization", "Bearer "+readP1)
	if getResp, gerr := http.DefaultClient.Do(getReq); gerr != nil || getResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /mcp = %v, %v", getResp, gerr)
	} else {
		getResp.Body.Close()
	}
	otherURL := "http://127.0.0.1:" + strconv.Itoa(port) + "/other"
	if resp, _ := postMCP(t, otherURL, initBody, readP1, nil); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("path lain = %d, want 404", resp.StatusCode)
	}
	if resp, _ := postMCP(t, url, initBody, readP1, map[string]string{"Content-Type": "text/plain"}); resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("content-type salah = %d, want 415", resp.StatusCode)
	}
	// Origin loopback diizinkan.
	if resp, raw := postMCP(t, url, initBody, readP1, map[string]string{"Origin": "http://127.0.0.1:" + strconv.Itoa(port)}); resp.StatusCode != http.StatusOK {
		t.Fatalf("origin lokal = %d body=%s", resp.StatusCode, raw)
	}

	// Body > 1 MB → 413 (pakai token lain agar rate limit readP1 tidak habis duluan).
	huge := `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"x":"` + strings.Repeat("a", mcp.MaxBodyBytes+100) + `"}}`
	if resp, raw := postMCP(t, url, huge, writeP1, nil); resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("body besar = %d body=%s", resp.StatusCode, raw)
	}

	// --- Pindah ke scope & project isolation via JSON-RPC tools/call ---
	callTool := func(token, tool string, args map[string]any) map[string]any {
		t.Helper()
		rawArgs, _ := json.Marshal(args)
		params, _ := json.Marshal(map[string]any{"name": tool, "arguments": json.RawMessage(rawArgs)})
		msg, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 9, "method": "tools/call", "params": json.RawMessage(params)})
		// Reset jendela rate limit dengan memajukan jam + 1 menit per panggilan
		// agar tidak 429 saat menguji scope.
		advanceClock(env, time.Minute)
		resp, raw := postMCP(t, url, string(msg), token, nil)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("tools/call %s status=%d body=%s", tool, resp.StatusCode, raw)
		}
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("decode tools/call: %v (%s)", err, raw)
		}
		return out
	}
	errorCode := func(out map[string]any) string {
		errObj, _ := out["error"].(map[string]any)
		if errObj == nil {
			return ""
		}
		data, _ := errObj["data"].(map[string]any)
		code, _ := data["code"].(string)
		return code
	}
	// read token tidak boleh memanggil tool write.
	if out := callTool(readP1, "myflow.update_task_status", map[string]any{"task_id": "x", "status": "running"}); errorCode(out) != apperr.CodeMCPForbidden {
		t.Errorf("read token → tool write: %v", out)
	}
	// write token tidak boleh memanggil tool baca.
	if out := callTool(writeP1, "myflow.get_project", map[string]any{}); errorCode(out) != apperr.CodeMCPForbidden {
		t.Errorf("write token → tool baca: %v", out)
	}
	// project scope p1 → akses p2 ditolak.
	if out := callTool(readP1, "myflow.get_project", map[string]any{"project_id": env.p2}); errorCode(out) != apperr.CodeMCPForbidden {
		t.Errorf("scope proyek p1 → p2: %v", out)
	}
	// token semua proyek tanpa project_id ditolak.
	if out := callTool(allRead, "myflow.get_project", map[string]any{}); errorCode(out) == "" {
		t.Errorf("token all-project tanpa project_id harus error: %v", out)
	}
	// Token p1 tidak dapat membaca data p2 (tidak ada kebocoran secret p2).
	advanceClock(env, time.Minute)
	rawArgs, _ := json.Marshal(map[string]any{"project_id": env.p1})
	params, _ := json.Marshal(map[string]any{"name": "myflow.get_requirements", "arguments": json.RawMessage(rawArgs)})
	msg, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": json.RawMessage(params)})
	resp2, raw2 := postMCP(t, url, string(msg), readP1, nil)
	if resp2.StatusCode != http.StatusOK || strings.Contains(string(raw2), "RAHASIA_P2_MCP") {
		t.Fatalf("get_requirements p1 bocor / gagal: status=%d body=%s", resp2.StatusCode, raw2)
	}
	// Payload SQL injection pada argumen project_id → error, bukan data/500.
	advanceClock(env, time.Minute)
	rawArgs, _ = json.Marshal(map[string]any{"project_id": `' OR 1=1 --`})
	params, _ = json.Marshal(map[string]any{"name": "myflow.get_project", "arguments": json.RawMessage(rawArgs)})
	msg, _ = json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 4, "method": "tools/call", "params": json.RawMessage(params)})
	resp3, raw3 := postMCP(t, url, string(msg), allRead, nil)
	if resp3.StatusCode != http.StatusOK || strings.Contains(string(raw3), "Proyek Satu") || strings.Contains(string(raw3), "Proyek Dua") {
		t.Fatalf("SQL injection arg MCP membocorkan data: status=%d body=%s", resp3.StatusCode, raw3)
	}

	// --- Rate limit per token ---
	advanceClock(env, 2*time.Minute)
	limited := false
	for i := 0; i < 6; i++ {
		resp, raw := postMCP(t, url, `{"jsonrpc":"2.0","id":1,"method":"ping"}`, allRead, nil)
		if resp.StatusCode == http.StatusTooManyRequests {
			limited = true
			if resp.Header.Get("Retry-After") == "" {
				t.Fatal("429 tanpa Retry-After")
			}
			if !strings.Contains(string(raw), apperr.CodeMCPRateLimited) {
				t.Fatalf("body 429 = %s", raw)
			}
			break
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("ping %d status=%d body=%s", i, resp.StatusCode, raw)
		}
	}
	if !limited {
		t.Fatal("rate limit MCP tidak pernah 429")
	}
	// Token lain tidak ikut terblokir (isolasi per token).
	advanceClock(env, 2*time.Minute)
	if resp, raw := postMCP(t, url, `{"jsonrpc":"2.0","id":5,"method":"ping"}`, writeP1, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("token lain ikut terblokir: status=%d body=%s", resp.StatusCode, raw)
	}
}

func advanceClock(env *mcpSecEnv, d time.Duration) {
	env.clock.v = env.clock.v.Add(d)
}

// TestLocalAPIHTTPSecurityControls menguji autentikasi bearer, scope, origin,
// rate limit, dan isolasi proyek Local API.
func TestLocalAPIHTTPSecurityControls(t *testing.T) {
	env := newMcpSecEnv(t)
	port := freeLocalPort(t)
	st, err := env.api.Enable(env.ctx, port)
	if err != nil {
		t.Fatalf("Enable Local API: %v", err)
	}
	base := "http://127.0.0.1:" + strconv.Itoa(port)
	genTok := func(scope, pid, label string) localapi.TokenGenerated {
		t.Helper()
		gen, gerr := env.api.GenerateToken(env.ctx, localapi.TokenInput{Label: label, Scopes: scope, ProjectID: pid})
		if gerr != nil {
			t.Fatalf("GenerateToken(%s): %v", label, gerr)
		}
		return gen
	}
	readP1 := genTok("read", env.p1, "read-p1")
	writeOnly := genTok("write", env.p1, "write-only")
	revoked := genTok("read", env.p1, "revoke")
	if err := env.api.RevokeToken(env.ctx, revoked.ID); err != nil {
		t.Fatalf("RevokeToken: %v", err)
	}

	get := func(path, token string, headers map[string]string) (*http.Response, []byte) {
		t.Helper()
		req, rerr := http.NewRequest(http.MethodGet, base+path, nil)
		if rerr != nil {
			t.Fatalf("new request: %v", rerr)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, derr := http.DefaultClient.Do(req)
		if derr != nil {
			t.Fatalf("GET %s: %v", path, derr)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, raw
	}

	// Tanpa token / token salah / token dicabut → 401.
	for _, tc := range []struct {
		name  string
		token string
	}{
		{"tanpa token", ""},
		{"token palsu", "mflapi_palsu"},
		{"token dicabut", revoked.Token},
		{"token MCP dipakai di Local API", "mfmcp_tidak_berlaku"},
	} {
		if resp, body := get("/api/v1/health", tc.token, nil); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s: status=%d body=%s, want 401", tc.name, resp.StatusCode, body)
		} else if resp.Header.Get("WWW-Authenticate") == "" {
			t.Errorf("%s: 401 tanpa WWW-Authenticate", tc.name)
		}
	}

	// Origin asing ditolak; tanpa Origin + bearer valid diizinkan (tidak ada
	// celah CSRF karena tetap wajib bearer token yang hanya dimiliki klien lokal).
	if resp, _ := get("/api/v1/health", readP1.Token, map[string]string{"Origin": "http://evil.example"}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("origin asing = %d, want 403", resp.StatusCode)
	} else if resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("CORS wildcard muncul di Local API")
	}
	if resp, body := get("/api/v1/health", readP1.Token, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("tanpa Origin + token valid = %d body=%s", resp.StatusCode, body)
	}

	// Scope write-only ditolak untuk endpoint baca.
	advanceClock(env, time.Minute)
	if resp, _ := get("/api/v1/health", writeOnly.Token, nil); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("write-only token = %d, want 403", resp.StatusCode)
	}

	// Isolasi proyek: token p1 hanya melihat p1, dan tidak bisa membaca p2.
	advanceClock(env, time.Minute)
	resp, body := get("/api/v1/projects", readP1.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET projects = %d body=%s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), "Proyek Satu") || strings.Contains(string(body), "Proyek Dua") {
		t.Fatalf("scope proyek bocor: %s", body)
	}
	advanceClock(env, time.Minute)
	if resp, _ := get("/api/v1/projects/"+env.p2+"/context", readP1.Token, nil); resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusNotFound {
		t.Fatalf("token p1 akses context p2 = %d", resp.StatusCode)
	}
	advanceClock(env, time.Minute)
	if resp, body := get("/api/v1/projects/"+env.p1+"/context", readP1.Token, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("context p1 = %d body=%s", resp.StatusCode, body)
	} else if strings.Contains(string(body), "RAHASIA_P2_LocalAPI") || strings.Contains(string(body), "RAHASIA_P2_MCP") {
		t.Fatalf("context p1 memuat data p2: %s", body)
	}

	// Path traversal URL tidak mengembalikan data tanpa token.
	if resp, _ := get("/api/v1/projects/../projects", "", nil); resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusMovedPermanently && resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("traversal tanpa token = %d", resp.StatusCode)
	}

	// Rate limit per token: 2 request/menit; request berikutnya 429.
	advanceClock(env, time.Minute)
	limited := false
	for i := 0; i < 5; i++ {
		resp, body := get("/api/v1/health", readP1.Token, nil)
		if resp.StatusCode == http.StatusTooManyRequests {
			limited = true
			if resp.Header.Get("Retry-After") == "" {
				t.Fatal("429 tanpa Retry-After")
			}
			if !strings.Contains(string(body), apperr.CodeMCPRateLimited) {
				t.Fatalf("body 429 = %s", body)
			}
			break
		}
	}
	if !limited {
		t.Fatal("rate limit Local API tidak pernah 429")
	}
	// Token lain (write-only) tidak terblokir rate limit readP1 (walau ditolak
	// scope → 403, bukan 429).
	advanceClock(env, 2*time.Minute)
	if resp, _ := get("/api/v1/health", writeOnly.Token, nil); resp.StatusCode == http.StatusTooManyRequests {
		t.Fatal("rate limit tidak terisolasi per token")
	}
	// Setelah jendela lewat, token read kembali bisa.
	advanceClock(env, 2*time.Minute)
	if resp, _ := get("/api/v1/health", readP1.Token, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("setelah jendela rate limit = %d, want 200", resp.StatusCode)
	}
	_ = st
}
