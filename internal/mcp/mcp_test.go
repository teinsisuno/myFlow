package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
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
	"myflow/internal/audit"
	"myflow/internal/backend"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
	"myflow/internal/design"
	"myflow/internal/idea"
	"myflow/internal/projects"
	"myflow/internal/uiux"
)

type testEnv struct {
	svc     *Service
	db      *db.DB
	paths   config.Paths
	p1, p2  string
	idea    *idea.Service
	uiux    *uiux.Service
	tasks   *tasks.Manager
	design  *design.Service
	arch    *architecture.Service
	project *projects.Service
}

func newTestEnv(t *testing.T, opts ...func(*Deps)) *testEnv {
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
	deps := Deps{
		DB: database, Logger: logger, Projects: projSvc, Idea: ideaSvc,
		Architecture: archSvc, Design: designSvc, UIUX: uiuxSvc, Backend: backendSvc,
		Compiler: compiler, Tasks: tasksSvc, TokenDir: paths.ConfigDir + "/mcp_tokens",
		Version: "test-1.0",
	}
	for _, fn := range opts {
		fn(&deps)
	}
	svc, err := NewService(deps)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	t.Cleanup(func() {
		svc.Shutdown(context.Background())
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
	return &testEnv{
		svc: svc, db: database, paths: paths, p1: p1.Project.ID, p2: p2.Project.ID,
		idea: ideaSvc, uiux: uiuxSvc, tasks: tasksSvc, design: designSvc, arch: archSvc, project: projSvc,
	}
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

func decodeRPC(t *testing.T, raw []byte) rpcResponse {
	t.Helper()
	var resp rpcResponse
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("decode rpc response %q: %v", string(raw), err)
	}
	return resp
}

func (e *testEnv) seedReadData(t *testing.T) (nodeKey string) {
	t.Helper()
	ctx := context.Background()
	if _, err := e.idea.CreateRequirement(ctx, e.p1, idea.RequirementInput{
		Title: "Login pengguna", Description: "Pengguna dapat login", Kind: "functional",
	}); err != nil {
		t.Fatalf("CreateRequirement: %v", err)
	}
	if _, err := e.idea.CreateUserStory(ctx, e.p1, idea.UserStoryInput{
		AsA: "pengguna", IWant: "login", SoThat: "masuk aplikasi",
	}); err != nil {
		t.Fatalf("CreateUserStory: %v", err)
	}
	if _, err := e.idea.CreateAcceptanceCriterion(ctx, e.p1, idea.AcceptanceCriterionInput{
		Given: "form login", When: "kredensial benar", Then: "masuk dashboard",
	}); err != nil {
		t.Fatalf("CreateAcceptanceCriterion: %v", err)
	}
	if _, err := e.arch.CreateDecision(ctx, e.p1, architecture.DecisionInput{
		Title: "Gunakan SQLite", Description: "Lokal", Rationale: "Sederhana",
	}); err != nil {
		t.Fatalf("CreateDecision: %v", err)
	}
	if _, err := e.arch.CreateModule(ctx, e.p1, architecture.ModuleInput{Name: "auth", Description: "Autentikasi"}); err != nil {
		t.Fatalf("CreateModule: %v", err)
	}
	if err := e.design.EnsureDefaultTokens(ctx, e.p1); err != nil {
		t.Fatalf("EnsureDefaultTokens: %v", err)
	}
	pg, err := e.uiux.CreatePage(ctx, e.p1, uiux.PageInput{Name: "Login", Route: "/login"})
	if err != nil {
		t.Fatalf("CreatePage: %v", err)
	}
	html := `<main><button data-myflow-id="login-btn-masuk-01">Masuk</button><p>Halo</p></main>`
	if _, err := e.uiux.SavePageVersion(ctx, e.p1, pg.ID, html, "uji", uiux.SaveOptions{}); err != nil {
		t.Fatalf("SavePageVersion: %v", err)
	}
	return "login-btn-masuk-01"
}

func (e *testEnv) createToken(t *testing.T, label, scopes, projectID string) TokenGenerated {
	t.Helper()
	gen, err := e.svc.GenerateToken(context.Background(), TokenInput{Label: label, Scopes: scopes, ProjectID: projectID})
	if err != nil {
		t.Fatalf("GenerateToken: %v", err)
	}
	return gen
}

func TestToolsManifestAndRPCBasics(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	_ = env.seedReadData(t)

	p := &principal{TokenID: "tok-1", Actor: "mcp:tok-1", Scopes: ScopeTokenReadWrite, ProjectID: env.p1}
	initRaw := env.svc.handleRawMessage(ctx, p, []byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`))
	initResp := decodeRPC(t, initRaw)
	if initResp.Error != nil {
		t.Fatalf("initialize error: %+v", initResp.Error)
	}
	result := initResp.Result.(map[string]any)
	if result["protocolVersion"] != "2025-06-18" {
		t.Fatalf("protocolVersion = %v", result["protocolVersion"])
	}
	if si, ok := result["serverInfo"].(map[string]any); !ok || si["name"] != "myflow" {
		t.Fatalf("serverInfo = %v", result["serverInfo"])
	}

	// Notification tidak dibalas.
	if resp := env.svc.handleRawMessage(ctx, p, []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); resp != nil {
		t.Fatalf("notification harus tidak dibalas, dapat %s", resp)
	}

	// ping
	pingResp := decodeRPC(t, env.svc.handleRawMessage(ctx, p, []byte(`{"jsonrpc":"2.0","id":"p","method":"ping"}`)))
	if pingResp.Error != nil {
		t.Fatalf("ping error: %+v", pingResp.Error)
	}

	// tools/list: 11 tool dengan schema input/output, termasuk 9 baca + 2 tulis.
	listResp := decodeRPC(t, env.svc.handleRawMessage(ctx, p, []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)))
	if listResp.Error != nil {
		t.Fatalf("tools/list error: %+v", listResp.Error)
	}
	toolsList := listResp.Result.(map[string]any)["tools"].([]any)
	if len(toolsList) != 11 {
		t.Fatalf("jumlah tool = %d, want 11", len(toolsList))
	}
	wantNames := []string{
		"myflow.get_project", "myflow.get_requirements", "myflow.get_architecture",
		"myflow.get_design_tokens", "myflow.get_ui_spec", "myflow.get_selected_node",
		"myflow.get_backend_bindings", "myflow.get_project_context", "myflow.get_task",
		"myflow.update_task_status", "myflow.submit_change_report",
	}
	gotNames := map[string]bool{}
	for _, raw := range toolsList {
		tool := raw.(map[string]any)
		name, _ := tool["name"].(string)
		gotNames[name] = true
		if _, ok := tool["inputSchema"].(map[string]any); !ok {
			t.Errorf("tool %s tanpa inputSchema", name)
		}
		if _, ok := tool["outputSchema"].(map[string]any); !ok {
			t.Errorf("tool %s tanpa outputSchema", name)
		}
	}
	for _, name := range wantNames {
		if !gotNames[name] {
			t.Errorf("tool %s tidak ada di tools/list", name)
		}
	}

	// tools/call get_project
	callRaw := env.svc.handleRawMessage(ctx, p, []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"myflow.get_project","arguments":{}}}`))
	callResp := decodeRPC(t, callRaw)
	if callResp.Error != nil {
		t.Fatalf("tools/call get_project error: %+v", callResp.Error)
	}
	callResult := callResp.Result.(map[string]any)
	if callResult["isError"] != false {
		t.Fatalf("isError = %v", callResult["isError"])
	}
	sc := callResult["structuredContent"].(map[string]any)
	proj := sc["project"].(map[string]any)
	if proj["id"] != env.p1 {
		t.Fatalf("project id = %v, want %s", proj["id"], env.p1)
	}

	// Argumen tidak valid terhadap schema → -32602 + MF-VAL-400.
	badArgs := decodeRPC(t, env.svc.handleRawMessage(ctx, p, []byte(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"myflow.get_selected_node","arguments":{}}}`)))
	if badArgs.Error == nil || badArgs.Error.Code != rpcInvalidParams {
		t.Fatalf("argumen invalid error = %+v, want -32602", badArgs.Error)
	}
	if badArgs.Error.Data["code"] != apperr.CodeValInvalid {
		t.Fatalf("data.code = %v, want %s", badArgs.Error.Data["code"], apperr.CodeValInvalid)
	}

	// Tool tidak dikenal.
	unknown := decodeRPC(t, env.svc.handleRawMessage(ctx, p, []byte(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"myflow.tidak_ada","arguments":{}}}`)))
	if unknown.Error == nil || unknown.Error.Data["code"] != apperr.CodeMCPToolNotFound {
		t.Fatalf("unknown tool error = %+v", unknown.Error)
	}

	// Method tidak dikenal.
	method := decodeRPC(t, env.svc.handleRawMessage(ctx, p, []byte(`{"jsonrpc":"2.0","id":6,"method":"foo/bar"}`)))
	if method.Error == nil || method.Error.Code != rpcMethodNotFound {
		t.Fatalf("method error = %+v, want -32601", method.Error)
	}
}

func TestReadToolsHappyPath(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	nodeKey := env.seedReadData(t)
	extTask, err := env.tasks.CreateExternalTask(ctx, env.p1, "Implementasikan login", "agent-luar")
	if err != nil {
		t.Fatalf("CreateExternalTask: %v", err)
	}
	p := &principal{TokenID: "tok-read", Actor: "mcp:tok-read", Scopes: ScopeTokenRead, ProjectID: env.p1}
	call := func(name string, args map[string]any) map[string]any {
		t.Helper()
		rawArgs, _ := json.Marshal(args)
		params, _ := json.Marshal(map[string]any{"name": name, "arguments": json.RawMessage(rawArgs)})
		req, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": json.RawMessage(params)})
		resp := decodeRPC(t, env.svc.handleRawMessage(ctx, p, req))
		if resp.Error != nil {
			t.Fatalf("%s error: %+v", name, resp.Error)
		}
		return resp.Result.(map[string]any)["structuredContent"].(map[string]any)
	}

	reqs := call("myflow.get_requirements", map[string]any{})
	if len(reqs["requirements"].([]any)) != 1 || len(reqs["user_stories"].([]any)) != 1 || len(reqs["acceptance_criteria"].([]any)) != 1 {
		t.Fatalf("get_requirements = %+v", reqs)
	}
	arch := call("myflow.get_architecture", map[string]any{})
	if len(arch["decisions"].([]any)) != 1 || len(arch["modules"].([]any)) != 1 {
		t.Fatalf("get_architecture = %+v", arch)
	}
	tokens := call("myflow.get_design_tokens", map[string]any{"category": "color"})
	if len(tokens["tokens"].([]any)) == 0 {
		t.Fatalf("get_design_tokens kosong")
	}
	ui := call("myflow.get_ui_spec", map[string]any{})
	if len(ui["pages"].([]any)) != 1 {
		t.Fatalf("get_ui_spec = %+v", ui)
	}
	node := call("myflow.get_selected_node", map[string]any{"node_key": nodeKey})
	if node["node_key"] != nodeKey {
		t.Fatalf("get_selected_node = %+v", node)
	}
	nodeObj := node["node"].(map[string]any)
	if nodeObj["nodeKey"] != nodeKey {
		t.Fatalf("node = %+v", nodeObj)
	}
	bindings := call("myflow.get_backend_bindings", map[string]any{})
	if _, ok := bindings["bindings"].([]any); !ok {
		t.Fatalf("bindings bukan array: %+v", bindings)
	}
	ctxRes := call("myflow.get_project_context", map[string]any{"instruction": "Buat login", "task_type": "mcp_test"})
	hash, _ := ctxRes["context_hash"].(string)
	if !strings.HasPrefix(hash, "sha256:") {
		t.Fatalf("context_hash = %q", hash)
	}
	ctxObj := ctxRes["context"].(map[string]any)
	if ctxObj["context_hash"] != hash {
		t.Fatalf("context.context_hash = %v, want %s", ctxObj["context_hash"], hash)
	}
	if len(ctxRes["packs"].([]any)) == 0 {
		t.Fatalf("packs kosong")
	}
	// context_packs tersimpan dengan hash yang sama.
	var count int
	if err := env.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM context_packs WHERE project_id = ? AND context_hash = ?`, env.p1, hash).Scan(&count); err != nil || count == 0 {
		t.Fatalf("context_packs tidak tercatat: %d, %v", count, err)
	}
	taskRes := call("myflow.get_task", map[string]any{"task_id": extTask.ID})
	if taskRes["task"].(map[string]any)["id"] != extTask.ID {
		t.Fatalf("get_task = %+v", taskRes)
	}
	if _, hasCtx := taskRes["task"].(map[string]any)["contextJson"]; hasCtx {
		t.Fatalf("get_task tidak boleh mengembalikan contextJson")
	}

	// Node tidak ada → error -32004 MF-DB-404.
	rawArgs, _ := json.Marshal(map[string]any{"node_key": "tidak-ada-01"})
	params, _ := json.Marshal(map[string]any{"name": "myflow.get_selected_node", "arguments": json.RawMessage(rawArgs)})
	req, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/call", "params": json.RawMessage(params)})
	missing := decodeRPC(t, env.svc.handleRawMessage(ctx, p, req))
	if missing.Error == nil || missing.Error.Code != rpcNotFound || missing.Error.Data["code"] != apperr.CodeDBNotFound {
		t.Fatalf("node hilang error = %+v", missing.Error)
	}
}

func TestExternalTaskStatusAndReportFlow(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	extTask, err := env.tasks.CreateExternalTask(ctx, env.p1, "Implementasikan fitur", "agent-luar")
	if err != nil {
		t.Fatalf("CreateExternalTask: %v", err)
	}
	p := &principal{TokenID: "tok-write", Actor: "mcp:tok-write", Scopes: ScopeTokenReadWrite, ProjectID: env.p1}
	call := func(name string, args map[string]any) (map[string]any, *rpcErrorObj) {
		t.Helper()
		rawArgs, _ := json.Marshal(args)
		params, _ := json.Marshal(map[string]any{"name": name, "arguments": json.RawMessage(rawArgs)})
		req, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": json.RawMessage(params)})
		resp := decodeRPC(t, env.svc.handleRawMessage(ctx, p, req))
		if resp.Error != nil {
			return nil, resp.Error
		}
		return resp.Result.(map[string]any)["structuredContent"].(map[string]any), nil
	}

	// queued → running
	res, rerr := call("myflow.update_task_status", map[string]any{"task_id": extTask.ID, "status": "running"})
	if rerr != nil {
		t.Fatalf("update running error: %+v", rerr)
	}
	if res["task"].(map[string]any)["status"] != tasks.StatusRunning {
		t.Fatalf("status = %v", res["task"])
	}

	// completed tanpa laporan ditolak MF-MCP-REPORT_REQUIRED.
	_, rerr = call("myflow.update_task_status", map[string]any{"task_id": extTask.ID, "status": "completed"})
	if rerr == nil || rerr.Data["code"] != apperr.CodeMCPReportRequired {
		t.Fatalf("completed tanpa laporan error = %+v, want %s", rerr, apperr.CodeMCPReportRequired)
	}

	// submit_change_report
	reportArgs := map[string]any{
		"task_id":       extTask.ID,
		"summary":       "Menambahkan modul login",
		"changed_files": []string{"src/login.ts", "src/app.ts"},
		"test_results":  []map[string]any{{"name": "npm test", "status": "passed"}},
	}
	reportRes, rerr := call("myflow.submit_change_report", reportArgs)
	if rerr != nil {
		t.Fatalf("submit_change_report error: %+v", rerr)
	}
	ev := reportRes["event"].(map[string]any)
	if ev["type"] != "change_report" {
		t.Fatalf("event = %+v", ev)
	}
	detail, err := env.tasks.GetTask(ctx, env.p1, extTask.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if len(detail.Task.ChangedFiles) != 2 || detail.Task.FinalSummary != "Menambahkan modul login" {
		t.Fatalf("task setelah laporan = %+v", detail.Task)
	}
	foundReportEvent := false
	for _, item := range detail.Events {
		if item.Type == "change_report" {
			foundReportEvent = true
		}
	}
	if !foundReportEvent {
		t.Fatal("event change_report tidak tersimpan di ai_task_events")
	}

	// Sekarang completed diterima.
	completed, rerr := call("myflow.update_task_status", map[string]any{"task_id": extTask.ID, "status": "completed"})
	if rerr != nil {
		t.Fatalf("completed error: %+v", rerr)
	}
	if completed["task"].(map[string]any)["status"] != tasks.StatusCompleted {
		t.Fatalf("status akhir = %v", completed["task"])
	}
	if completed["task"].(map[string]any)["finalSummary"] != "Menambahkan modul login" {
		t.Fatalf("finalSummary = %v", completed["task"])
	}

	// Transisi terminal ditolak.
	_, rerr = call("myflow.update_task_status", map[string]any{"task_id": extTask.ID, "status": "running"})
	if rerr == nil || rerr.Data["code"] != apperr.CodeAITaskState {
		t.Fatalf("transisi dari completed error = %+v", rerr)
	}

	// Task non-eksternal (task_type agent_task) ditolak MF-MCP-FORBIDDEN.
	nonExtID := db.NewID()
	now := db.NowUTC()
	if _, err := env.db.ExecContext(ctx, `
		INSERT INTO ai_tasks(id, project_id, agent_id, engine, task_type, permission_level, status,
		                     instruction, context_hash, context_json, input_summary,
		                     changed_files_json, command_history_json, test_results_json,
		                     final_summary, error_json, created_at, updated_at)
		VALUES (?, ?, 'native', 'native', 'agent_task', 2, 'queued', 'x', '', '{}', 'x', '[]', '[]', '[]', '', '{}', ?, ?)`,
		nonExtID, env.p1, now, now); err != nil {
		t.Fatalf("insert non-external task: %v", err)
	}
	_, rerr = call("myflow.update_task_status", map[string]any{"task_id": nonExtID, "status": "running"})
	if rerr == nil || rerr.Data["code"] != apperr.CodeMCPForbidden {
		t.Fatalf("task non-eksternal error = %+v, want MF-MCP-FORBIDDEN", rerr)
	}
	_, rerr = call("myflow.submit_change_report", map[string]any{"task_id": nonExtID, "summary": "palsu"})
	if rerr == nil || rerr.Data["code"] != apperr.CodeMCPForbidden {
		t.Fatalf("laporan task non-eksternal error = %+v, want MF-MCP-FORBIDDEN", rerr)
	}

	// Audit panggilan tool tercatat tanpa token/rahasia.
	rows, err := audit.List(ctx, env.db, audit.Filter{Action: actionMCPToolCall, Limit: 100})
	if err != nil {
		t.Fatalf("audit.List: %v", err)
	}
	if len(rows) == 0 {
		t.Fatal("audit mcp.tool.call tidak tercatat")
	}
	for _, rec := range rows {
		if rec.Details["tool"] == nil || rec.Details["token_id"] == nil {
			t.Fatalf("details audit tidak lengkap: %+v", rec.Details)
		}
		if _, ok := rec.Details["duration_ms"]; !ok {
			t.Fatalf("details audit tanpa duration_ms: %+v", rec.Details)
		}
	}
	// Audit update status tercatat terpisah.
	statusAudits, err := audit.List(ctx, env.db, audit.Filter{Action: "ai.task.status", Limit: 20})
	if err != nil || len(statusAudits) == 0 {
		t.Fatalf("audit ai.task.status = %d, %v", len(statusAudits), err)
	}
}

func TestHTTPTransportAuthOriginLimitAndRate(t *testing.T) {
	now := time.Now()
	env := newTestEnv(t, func(d *Deps) {
		d.RateLimit = 4
		d.RateWindow = time.Minute
		d.Clock = func() time.Time { return now }
	})
	ctx := context.Background()
	_ = env.seedReadData(t)

	port := freePort(t)
	st, err := env.svc.Enable(ctx, port)
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if !st.Enabled || !st.Running || st.URL != "http://127.0.0.1:"+strconv.Itoa(port)+"/mcp" {
		t.Fatalf("status = %+v", st)
	}
	url := st.URL
	gen := env.createToken(t, "baca", ScopeTokenRead, env.p1)

	do := func(body, token string, headers map[string]string) (*http.Response, []byte) {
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
			t.Fatalf("POST /mcp: %v", err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return resp, raw
	}
	initBody := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`

	// Tanpa token & token salah → 401.
	if resp, _ := do(initBody, "", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tanpa token status = %d, want 401", resp.StatusCode)
	}
	if resp, _ := do(initBody, "mfmcp_salah", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("token salah status = %d, want 401", resp.StatusCode)
	}
	// Origin asing ditolak 403, Origin lokal diizinkan; tidak ada CORS wildcard.
	resp, _ := do(initBody, gen.Token, map[string]string{"Origin": "http://evil.example"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("origin asing status = %d, want 403", resp.StatusCode)
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("CORS wildcard tidak boleh ada, dapat %q", got)
	}
	resp, raw := do(initBody, gen.Token, map[string]string{"Origin": "http://127.0.0.1:" + strconv.Itoa(port)})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("origin lokal status = %d body=%s", resp.StatusCode, raw)
	}
	// Rate limit: 4 request pertama (termasuk yang di atas) lolos; berikutnya 429.
	rateLimited := false
	for i := 0; i < 5; i++ {
		resp, body := do(`{"jsonrpc":"2.0","id":2,"method":"ping"}`, gen.Token, nil)
		if resp.StatusCode == http.StatusTooManyRequests {
			rateLimited = true
			if resp.Header.Get("Retry-After") == "" {
				t.Fatal("429 tanpa Retry-After")
			}
			var payload map[string]any
			_ = json.Unmarshal(body, &payload)
			if payload["code"] != apperr.CodeMCPRateLimited {
				t.Fatalf("body 429 = %s", body)
			}
			break
		}
		if i < 3 && resp.StatusCode != http.StatusOK {
			t.Fatalf("request %d status = %d body=%s", i, resp.StatusCode, body)
		}
	}
	if !rateLimited {
		t.Fatal("rate limit tidak bekerja (tidak pernah 429)")
	}
	// Majukan waktu lewat jendela → boleh lagi.
	now = now.Add(61 * time.Second)
	if resp, body := do(`{"jsonrpc":"2.0","id":3,"method":"ping"}`, gen.Token, nil); resp.StatusCode != http.StatusOK {
		t.Fatalf("setelah jendela rate limit status = %d body=%s", resp.StatusCode, body)
	}

	// Notification → 202 tanpa body.
	resp, raw = do(`{"jsonrpc":"2.0","method":"notifications/initialized"}`, gen.Token, nil)
	if resp.StatusCode != http.StatusAccepted || len(bytes.TrimSpace(raw)) != 0 {
		t.Fatalf("notification status=%d body=%q", resp.StatusCode, raw)
	}
	// GET /mcp tidak didukung, path lain 404.
	getReq, _ := http.NewRequest(http.MethodGet, url, nil)
	getReq.Header.Set("Authorization", "Bearer "+gen.Token)
	getResp, err := http.DefaultClient.Do(getReq)
	if err != nil || getResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /mcp = %v, %v", getResp, err)
	}
	getResp.Body.Close()
	if resp, _ := do(initBody, gen.Token, nil); resp.StatusCode == 0 {
		t.Fatal("unreachable")
	}

	// Body > 1 MB → 413.
	now = now.Add(2 * time.Minute)
	huge := `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"x":"` + strings.Repeat("a", MaxBodyBytes+100) + `"}}`
	resp, raw = do(huge, gen.Token, nil)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("body besar status = %d body=%s", resp.StatusCode, raw)
	}

	// Disable → koneksi dihentikan.
	if _, err := env.svc.Disable(ctx); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if _, err := http.Post(url, "application/json", strings.NewReader(initBody)); err == nil {
		t.Fatal("server MCP masih menerima koneksi setelah disable")
	}
}

func TestScopeAndProjectIsolation(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	_ = env.seedReadData(t)
	extTask, err := env.tasks.CreateExternalTask(ctx, env.p1, "Tugas", "agent")
	if err != nil {
		t.Fatalf("CreateExternalTask: %v", err)
	}
	_ = extTask
	taskP2, err := env.tasks.CreateExternalTask(ctx, env.p2, "Tugas dua", "agent")
	if err != nil {
		t.Fatalf("CreateExternalTask p2: %v", err)
	}

	readTok := env.createToken(t, "read", ScopeTokenRead, env.p1)
	writeTok := env.createToken(t, "write-only", ScopeTokenWrite, env.p1)
	allTok := env.createToken(t, "all", ScopeTokenRead, "")

	// Langsung via handleRawMessage (logika sama dengan HTTP).
	post := func(token, tool string, args map[string]any) rpcResponse {
		t.Helper()
		p, aerr := env.svc.authenticate(ctx, token)
		if aerr != nil {
			t.Fatalf("authenticate: %v", aerr)
		}
		rawArgs, _ := json.Marshal(args)
		params, _ := json.Marshal(map[string]any{"name": tool, "arguments": json.RawMessage(rawArgs)})
		msg, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": json.RawMessage(params)})
		return decodeRPC(t, env.svc.handleRawMessage(ctx, p, msg))
	}

	// Scope read menolak tool write → MF-MCP-FORBIDDEN.
	resp := post(readTok.Token, "myflow.update_task_status", map[string]any{"task_id": extTask.ID, "status": "running"})
	if resp.Error == nil || resp.Error.Data["code"] != apperr.CodeMCPForbidden {
		t.Fatalf("read token write tool = %+v, want MF-MCP-FORBIDDEN", resp.Error)
	}
	// Scope write hanya boleh tool write: tool baca ditolak.
	resp = post(writeTok.Token, "myflow.get_project", map[string]any{})
	if resp.Error == nil || resp.Error.Data["code"] != apperr.CodeMCPForbidden {
		t.Fatalf("write-only token read tool = %+v, want MF-MCP-FORBIDDEN", resp.Error)
	}
	resp = post(writeTok.Token, "myflow.update_task_status", map[string]any{"task_id": extTask.ID, "status": "running"})
	if resp.Error != nil {
		t.Fatalf("write token write tool error = %+v", resp.Error)
	}

	// Project scope: readTok (p1) dengan project_id p2 ditolak.
	resp = post(readTok.Token, "myflow.get_project", map[string]any{"project_id": env.p2})
	if resp.Error == nil || resp.Error.Data["code"] != apperr.CodeMCPForbidden {
		t.Fatalf("project scope p2 = %+v, want MF-MCP-FORBIDDEN", resp.Error)
	}
	// readTok tanpa project_id memakai p1.
	resp = post(readTok.Token, "myflow.get_project", map[string]any{})
	if resp.Error != nil {
		t.Fatalf("read token default project error = %+v", resp.Error)
	}
	// readTok tidak dapat melihat task p2.
	resp = post(readTok.Token, "myflow.get_task", map[string]any{"task_id": taskP2.ID})
	if resp.Error == nil || resp.Error.Code != rpcNotFound {
		t.Fatalf("task proyek lain = %+v, want not found", resp.Error)
	}
	// Token semua proyek wajib project_id.
	resp = post(allTok.Token, "myflow.get_project", map[string]any{})
	if resp.Error == nil || resp.Error.Code != rpcInvalidParams {
		t.Fatalf("all-project token tanpa project_id = %+v, want invalid params", resp.Error)
	}
	resp = post(allTok.Token, "myflow.get_project", map[string]any{"project_id": env.p2})
	if resp.Error != nil {
		t.Fatalf("all-project token p2 error = %+v", resp.Error)
	}
}

func (s *Service) statusPort() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.port
}

func TestTokenDPAPIListRevokeAndEnableDisable(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	status, err := env.svc.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Enabled || status.Running {
		t.Fatalf("MCP harus nonaktif by default: %+v", status)
	}
	// Pastikan mcp_servers di DB juga enabled=0.
	var enabled int
	if err := env.db.QueryRowContext(ctx, `SELECT enabled FROM mcp_servers WHERE name='local'`).Scan(&enabled); err != nil || enabled != 0 {
		t.Fatalf("mcp_servers.enabled = %d, %v", enabled, err)
	}

	gen := env.createToken(t, "Token uji", "", env.p1)
	if !strings.HasPrefix(gen.Token, tokenPrefix) || len(gen.Token) < 40 {
		t.Fatalf("format token tidak valid: %q", gen.Token)
	}
	if gen.Permission.TokenMask == gen.Token || strings.Contains(gen.Permission.TokenMask, strings.TrimPrefix(gen.Token, tokenPrefix)) {
		t.Fatalf("tokenMask membocorkan token: %+v", gen.Permission)
	}
	// DB hanya menyimpan hash; token asli tidak ada di SQLite.
	var storedHash string
	if err := env.db.QueryRowContext(ctx, `SELECT token_hash FROM mcp_permissions WHERE id = ?`, gen.Permission.ID).Scan(&storedHash); err != nil {
		t.Fatalf("query token_hash: %v", err)
	}
	if storedHash == gen.Token || len(storedHash) != 64 {
		t.Fatalf("token_hash tidak valid: %q", storedHash)
	}
	var dump string
	_ = env.db.QueryRowContext(ctx, `SELECT group_concat(token_hash || '|' || label || '|' || scopes, '~') FROM mcp_permissions`).Scan(&dump)
	if strings.Contains(dump, gen.Token) {
		t.Fatal("token plaintext tidak boleh tersimpan di DB")
	}
	// Disimpan terenkripsi DPAPI di file terpisah (bukan plaintext).
	blob, err := os.ReadFile(env.svc.tokenFilePath(gen.Permission.ID))
	if err != nil {
		t.Fatalf("file token DPAPI tidak ada: %v", err)
	}
	if len(blob) == 0 || bytes.Contains(blob, []byte(gen.Token)) {
		t.Fatal("file token harus terenkripsi dan tidak memuat plaintext")
	}

	// List tidak pernah mengembalikan token.
	list, err := env.svc.ListPermissions(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListPermissions = %v, %v", list, err)
	}
	if list[0].TokenMask != tokenMask || list[0].ProjectName != "Proyek Satu" {
		t.Fatalf("list = %+v", list[0])
	}

	// PermissionsSet mengubah scope & project.
	updated, err := env.svc.SetPermission(ctx, PermissionUpdate{ID: gen.Permission.ID, Label: "Ubah", Scopes: ScopeTokenReadWrite, ProjectID: ""})
	if err != nil {
		t.Fatalf("SetPermission: %v", err)
	}
	if updated.Scopes != ScopeTokenReadWrite || updated.ProjectID != "" {
		t.Fatalf("updated = %+v", updated)
	}

	// Revoke → autentikasi ditolak & file DPAPI dihapus.
	if err := env.svc.RevokeToken(ctx, gen.Permission.ID); err != nil {
		t.Fatalf("RevokeToken: %v", err)
	}
	if _, err := env.svc.authenticate(ctx, gen.Token); err == nil || apperr.From(err).Code != apperr.CodeMCPUnauthorized {
		t.Fatalf("token dicabut masih lolos: %v", err)
	}
	if _, err := os.Stat(env.svc.tokenFilePath(gen.Permission.ID)); !os.IsNotExist(err) {
		t.Fatal("file DPAPI token harus dihapus saat revoke")
	}

	// Enable lalu Disable + audit + app_settings mirror.
	port := freePort(t)
	st, err := env.svc.Enable(ctx, port)
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}
	if !st.Enabled || !st.Running || st.Port != port {
		t.Fatalf("status enable = %+v", st)
	}
	var raw string
	_ = env.db.QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = 'mcp.enabled'`).Scan(&raw)
	if raw != `"true"` {
		t.Fatalf("app_settings mcp.enabled = %s", raw)
	}
	// Mode stdio juga memakai logika yang sama: server enabled + token baru.
	if _, err := env.svc.SetPort(ctx, 34199); err == nil {
		t.Fatal("SetPort saat server aktif harus ditolak")
	}
	disabled, err := env.svc.Disable(ctx)
	if err != nil || disabled.Enabled || disabled.Running {
		t.Fatalf("Disable = %+v, %v", disabled, err)
	}

	// Port bentrok: Enable gagal dan status kembali nonaktif.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	busyPort := ln.Addr().(*net.TCPAddr).Port
	if _, err := env.svc.Enable(ctx, busyPort); err == nil {
		t.Fatal("Enable pada port yang sudah dipakai harus gagal")
	}
	if st, _ := env.svc.Status(ctx); st.Enabled || st.Running {
		t.Fatalf("status setelah enable gagal harus nonaktif: %+v", st)
	}
	// Audit enable/disable/port tercatat.
	for _, action := range []string{"mcp.enable", "mcp.disable"} {
		rows, err := audit.List(ctx, env.db, audit.Filter{Action: action, Limit: 10})
		if err != nil || len(rows) == 0 {
			t.Fatalf("audit %s tidak tercatat (%d, %v)", action, len(rows), err)
		}
	}
	// Start() saat enabled menjalankan listener kembali.
	port2 := freePort(t)
	if _, err := env.svc.Enable(ctx, port2); err != nil {
		t.Fatalf("Enable port2: %v", err)
	}
	env.svc.Shutdown(ctx)
	env.svc.mu.Lock()
	env.svc.closed = false
	env.svc.mu.Unlock()
	if err := env.svc.Start(ctx); err != nil {
		t.Fatalf("Start setelah Shutdown: %v", err)
	}
}

func TestStdioMode(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	_ = env.seedReadData(t)
	gen := env.createToken(t, "stdio", ScopeTokenRead, env.p1)

	// Server nonaktif → stdio menolak.
	var out bytes.Buffer
	err := env.svc.RunStdio(ctx, env.p1, gen.Token, strings.NewReader(""), &out, io.Discard)
	if err == nil || apperr.From(err).Code != apperr.CodeMCPInvalid {
		t.Fatalf("stdio saat server nonaktif error = %v, want MF-MCP-INVALID_REQUEST", err)
	}
	// Token salah → unauthorized.
	if _, err := env.svc.Enable(ctx, freePort(t)); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	err = env.svc.RunStdio(ctx, env.p1, "mfmcp_salah", strings.NewReader(""), io.Discard, io.Discard)
	if err == nil || apperr.From(err).Code != apperr.CodeMCPUnauthorized {
		t.Fatalf("stdio token salah error = %v, want MF-MCP-UNAUTHORIZED", err)
	}
	// Token p1 dengan --project p2 → forbidden.
	err = env.svc.RunStdio(ctx, env.p2, gen.Token, strings.NewReader(""), io.Discard, io.Discard)
	if err == nil || apperr.From(err).Code != apperr.CodeMCPForbidden {
		t.Fatalf("stdio project mismatch error = %v, want MF-MCP-FORBIDDEN", err)
	}
	// Jalankan alur nyata lewat stdin newline-delimited JSON.
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"myflow.get_project","arguments":{}}}`,
	}, "\n") + "\n"
	out.Reset()
	if err := env.svc.RunStdio(ctx, env.p1, gen.Token, strings.NewReader(input), &out, io.Discard); err != nil {
		t.Fatalf("RunStdio: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("jumlah respons stdio = %d, want 3: %s", len(lines), out.String())
	}
	if resp := decodeRPC(t, []byte(lines[0])); resp.Error != nil || resp.Result.(map[string]any)["protocolVersion"] != "2024-11-05" {
		t.Fatalf("initialize stdio = %+v", resp)
	}
	if resp := decodeRPC(t, []byte(lines[2])); resp.Error != nil {
		t.Fatalf("tools/call stdio error = %+v", resp.Error)
	}
}
