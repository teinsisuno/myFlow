package localapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"myflow/internal/ai"
	aicontext "myflow/internal/ai/context"
	"myflow/internal/ai/permissions"
	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/architecture"
	"myflow/internal/audit"
	"myflow/internal/backend"
	"myflow/internal/config"
	"myflow/internal/db/dbtest"
	"myflow/internal/design"
	"myflow/internal/idea"
	"myflow/internal/mcp"
	"myflow/internal/projects"
	"myflow/internal/uiux"
)

type laEnv struct {
	svc     *Service
	mcpSvc  *mcp.Service
	p1, p2  string
	tasks   *tasks.Manager
	nowFunc func() time.Time
}

func newLAEnv(t *testing.T, rateLimit int) *laEnv {
	t.Helper()
	database := dbtest.OpenTemp(t)
	paths := config.FromRoot(t.TempDir())
	if err := paths.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	projSvc := projects.New(database, paths, logger)
	if err := projSvc.EnsureTemplates(context.Background()); err != nil {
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
	mcpSvc, err := mcp.NewService(mcp.Deps{
		DB: database, Logger: logger, Projects: projSvc, Idea: ideaSvc,
		Architecture: archSvc, Design: designSvc, UIUX: uiuxSvc, Backend: backendSvc,
		Compiler: compiler, Tasks: tasksSvc, TokenDir: paths.ConfigDir + "/mcp_tokens",
		Version: "test-1.0",
	})
	if err != nil {
		t.Fatalf("mcp.NewService: %v", err)
	}
	now := time.Now()
	clock := func() time.Time { return now }
	svc, err := NewService(Deps{
		DB: database, Logger: logger, MCP: mcpSvc, Version: "test-1.0",
		TokenDir: paths.ConfigDir + "/localapi_tokens",
		Clock:    clock, RateLimit: rateLimit, RateWindow: time.Minute,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	t.Cleanup(func() {
		svc.Shutdown(context.Background())
		mcpSvc.Shutdown(context.Background())
		tasksSvc.Shutdown(context.Background())
	})
	ctx := context.Background()
	p1, err := projSvc.Create(ctx, projects.ProjectInput{Name: "Proyek Satu"})
	if err != nil {
		t.Fatalf("ProjectCreate p1: %v", err)
	}
	p2, err := projSvc.Create(ctx, projects.ProjectInput{Name: "Proyek Dua"})
	if err != nil {
		t.Fatalf("ProjectCreate p2: %v", err)
	}
	env := &laEnv{svc: svc, mcpSvc: mcpSvc, p1: p1.Project.ID, p2: p2.Project.ID, tasks: tasksSvc}
	env.nowFunc = clock
	return env
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestDisabledByDefaultAndEnableDisable(t *testing.T) {
	env := newLAEnv(t, 60)
	ctx := context.Background()
	st, err := env.svc.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Enabled || st.Running {
		t.Fatalf("Local API harus nonaktif by default: %+v", st)
	}
	var raw string
	_ = env.svc.deps.DB.QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = 'localapi.enabled'`).Scan(&raw)
	if raw != `"false"` {
		t.Fatalf("app_settings localapi.enabled = %s, want \"false\"", raw)
	}
	port := freePort(t)
	st, err = env.svc.Enable(ctx, port)
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if !st.Enabled || !st.Running || st.Host != "127.0.0.1" || st.Port != port {
		t.Fatalf("status enable = %+v", st)
	}
	// Koneksi tanpa token tetap mendapat 401 (listener hidup hanya di loopback).
	resp, err := http.Get(st.BaseURL + "/api/v1/health")
	if err != nil {
		t.Fatalf("GET health: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("health tanpa token = %d, want 401", resp.StatusCode)
	}
	if _, err := env.svc.SetPort(ctx, 34198); err == nil {
		t.Fatal("SetPort saat aktif harus ditolak")
	}
	st, err = env.svc.Disable(ctx)
	if err != nil || st.Enabled || st.Running {
		t.Fatalf("Disable = %+v, %v", st, err)
	}
	if _, err := http.Get(st.BaseURL + "/api/v1/health"); err == nil {
		t.Fatal("listener Local API masih hidup setelah disable")
	}
	// Shutdown menghentikan listener tanpa mengubah enabled.
	port2 := freePort(t)
	if _, err := env.svc.Enable(ctx, port2); err != nil {
		t.Fatalf("Enable port2: %v", err)
	}
	env.svc.Shutdown(ctx)
	if st, _ := env.svc.Status(ctx); st.Running {
		t.Fatalf("status setelah shutdown masih running: %+v", st)
	}
	for _, action := range []string{"localapi.enable", "localapi.disable"} {
		rows, err := audit.List(ctx, env.svc.deps.DB, audit.Filter{Action: action, Limit: 10})
		if err != nil || len(rows) == 0 {
			t.Fatalf("audit %s tidak tercatat (%d, %v)", action, len(rows), err)
		}
	}
}

func TestEndpointsAuthScopeRateLimitAudit(t *testing.T) {
	env := newLAEnv(t, 12)
	ctx := context.Background()
	taskP1, err := env.tasks.CreateExternalTask(ctx, env.p1, "Kerjakan fitur", "agent")
	if err != nil {
		t.Fatalf("CreateExternalTask: %v", err)
	}
	port := freePort(t)
	st, err := env.svc.Enable(ctx, port)
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}
	readTok, err := env.svc.GenerateToken(ctx, TokenInput{Label: "baca", Scopes: ScopeRead, ProjectID: env.p1})
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	if !strings.HasPrefix(readTok.Token, tokenPrefix) {
		t.Fatalf("format token = %q", readTok.Token)
	}
	allTok, err := env.svc.GenerateToken(ctx, TokenInput{Label: "semua", Scopes: ScopeRead})
	if err != nil {
		t.Fatalf("GenerateToken all: %v", err)
	}
	writeTok, err := env.svc.GenerateToken(ctx, TokenInput{Label: "tulis", Scopes: ScopeWrite, ProjectID: env.p1})
	if err != nil {
		t.Fatalf("GenerateToken write: %v", err)
	}
	// Token tidak tersimpan plaintext di app_settings.
	var settingsDump string
	_ = env.svc.deps.DB.QueryRowContext(ctx, `SELECT group_concat(value_json, '~') FROM app_settings`).Scan(&settingsDump)
	if strings.Contains(settingsDump, readTok.Token) {
		t.Fatal("token Local API plaintext tersimpan di app_settings")
	}

	do := func(method, path, token string, headers map[string]string) (*http.Response, map[string]any) {
		t.Helper()
		req, err := http.NewRequest(method, st.BaseURL+path, nil)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		return resp, body
	}

	// Tanpa token & token salah → 401.
	if resp, _ := do(http.MethodGet, "/api/v1/health", "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tanpa token = %d, want 401", resp.StatusCode)
	}
	if resp, _ := do(http.MethodGet, "/api/v1/health", "mflapi_salah", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token salah = %d, want 401", resp.StatusCode)
	}
	// Origin asing ditolak 403 tanpa CORS wildcard.
	resp, _ := do(http.MethodGet, "/api/v1/health", readTok.Token, map[string]string{"Origin": "http://evil.example"})
	if resp.StatusCode != http.StatusForbidden || resp.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("origin asing = %d, CORS=%q", resp.StatusCode, resp.Header.Get("Access-Control-Allow-Origin"))
	}
	// health
	resp, body := do(http.MethodGet, "/api/v1/health", readTok.Token, nil)
	if resp.StatusCode != http.StatusOK || body["status"] != "ok" || body["version"] != "test-1.0" {
		t.Fatalf("health = %d %+v", resp.StatusCode, body)
	}
	// projects: token proyek hanya melihat proyeknya.
	resp, body = do(http.MethodGet, "/api/v1/projects", readTok.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("projects = %d %+v", resp.StatusCode, body)
	}
	projectsList := body["projects"].([]any)
	if len(projectsList) != 1 || projectsList[0].(map[string]any)["id"] != env.p1 {
		t.Fatalf("projects token p1 = %+v", projectsList)
	}
	// project lain → 403.
	resp, body = do(http.MethodGet, "/api/v1/projects/"+env.p2+"/context", readTok.Token, nil)
	if resp.StatusCode != http.StatusForbidden || body["code"] != apperr.CodeMCPForbidden {
		t.Fatalf("context proyek lain = %d %+v", resp.StatusCode, body)
	}
	// context proyek sendiri → 200 ber-hash.
	resp, body = do(http.MethodGet, "/api/v1/projects/"+env.p1+"/context?instruction=Buat+login&task_type=localapi_test", readTok.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("context = %d %+v", resp.StatusCode, body)
	}
	hash, _ := body["context_hash"].(string)
	if !strings.HasPrefix(hash, "sha256:") {
		t.Fatalf("context_hash = %q", hash)
	}
	ctxObj := body["context"].(map[string]any)
	if ctxObj["context_hash"] != hash {
		t.Fatalf("context.context_hash = %v, want %s", ctxObj["context_hash"], hash)
	}
	// tasks/{id}
	resp, body = do(http.MethodGet, "/api/v1/tasks/"+taskP1.ID, readTok.Token, nil)
	if resp.StatusCode != http.StatusOK || body["task"].(map[string]any)["id"] != taskP1.ID {
		t.Fatalf("task = %d %+v", resp.StatusCode, body)
	}
	// token semua proyek melihat kedua proyek; tasks tanpa project_id memakai proyek task.
	resp, body = do(http.MethodGet, "/api/v1/projects", allTok.Token, nil)
	if resp.StatusCode != http.StatusOK || len(body["projects"].([]any)) != 2 {
		t.Fatalf("projects all = %d %+v", resp.StatusCode, body)
	}
	resp, body = do(http.MethodGet, "/api/v1/tasks/"+taskP1.ID, allTok.Token, nil)
	if resp.StatusCode != http.StatusOK || body["project_id"] != env.p1 {
		t.Fatalf("task all-project = %d %+v", resp.StatusCode, body)
	}
	resp, body = do(http.MethodGet, "/api/v1/projects/"+env.p2+"/context", allTok.Token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("context p2 all = %d %+v", resp.StatusCode, body)
	}
	// scope write-only ditolak 403.
	resp, body = do(http.MethodGet, "/api/v1/health", writeTok.Token, nil)
	if resp.StatusCode != http.StatusForbidden || body["code"] != apperr.CodeMCPForbidden {
		t.Fatalf("write-only token = %d %+v", resp.StatusCode, body)
	}
	// validasi query.
	resp, body = do(http.MethodGet, "/api/v1/projects/"+env.p1+"/context?max_tokens=abc", readTok.Token, nil)
	if resp.StatusCode != http.StatusBadRequest || body["code"] != apperr.CodeValInvalid {
		t.Fatalf("max_tokens invalid = %d %+v", resp.StatusCode, body)
	}
	// endpoint tidak dikenal → 404 JSON.
	resp, body = do(http.MethodGet, "/api/v1/tidak-ada", readTok.Token, nil)
	if resp.StatusCode != http.StatusNotFound || body["code"] != apperr.CodeValNotFound {
		t.Fatalf("endpoint asing = %d %+v", resp.StatusCode, body)
	}

	// Rate limit per token → 429 + Retry-After.
	limited := false
	for i := 0; i < 20; i++ {
		resp, body = do(http.MethodGet, "/api/v1/health", readTok.Token, nil)
		if resp.StatusCode == http.StatusTooManyRequests {
			limited = true
			if resp.Header.Get("Retry-After") == "" || body["code"] != apperr.CodeMCPRateLimited {
				t.Fatalf("429 tanpa Retry-After/body: %q %+v", resp.Header.Get("Retry-After"), body)
			}
			break
		}
	}
	if !limited {
		t.Fatal("rate limit Local API tidak bekerja")
	}

	// Revoke → 401.
	if err := env.svc.RevokeToken(ctx, readTok.ID); err != nil {
		t.Fatalf("RevokeToken: %v", err)
	}
	if resp, _ := do(http.MethodGet, "/api/v1/health", readTok.Token, nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token dicabut = %d, want 401", resp.StatusCode)
	}

	// Audit tercatat.
	for _, action := range []string{"localapi.enable", "localapi.token.generate", "localapi.token.revoke", "localapi.request"} {
		rows, err := audit.List(ctx, env.svc.deps.DB, audit.Filter{Action: action, Limit: 5})
		if err != nil || len(rows) == 0 {
			t.Fatalf("audit %s tidak tercatat (%d, %v)", action, len(rows), err)
		}
	}
	reqRows, _ := audit.List(ctx, env.svc.deps.DB, audit.Filter{Action: "localapi.request", Limit: 50})
	foundHealth := false
	for _, r := range reqRows {
		if r.Details["path"] == "/api/v1/health" && r.Details["method"] == "GET" {
			foundHealth = true
			if _, ok := r.Details["duration_ms"]; !ok {
				t.Fatalf("audit request tanpa duration_ms: %+v", r.Details)
			}
		}
		if strings.Contains(strings.ToLower(r.Actor), readTok.Token) {
			t.Fatalf("audit memuat token rahasia: %+v", r)
		}
	}
	if !foundHealth {
		t.Fatal("audit localapi.request untuk /api/v1/health tidak ditemukan")
	}
}
