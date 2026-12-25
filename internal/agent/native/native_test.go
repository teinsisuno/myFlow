package native

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"myflow/internal/agent"
	"myflow/internal/ai"
	aicontext "myflow/internal/ai/context"
	"myflow/internal/ai/permissions"
	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
	"myflow/internal/gitx"
	"myflow/internal/projects"
)

// --- Mock planner provider (SSE OpenAI-compatible) ---

type mockPlanner struct {
	mu      sync.Mutex
	replies []string
	hits    int
}

func (m *mockPlanner) setReplies(replies ...string) {
	m.mu.Lock()
	m.replies = replies
	m.hits = 0
	m.mu.Unlock()
}

func (m *mockPlanner) start(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		m.mu.Lock()
		idx := m.hits
		m.hits++
		reply := `{"goal":"x","steps":[]}`
		if len(m.replies) > 0 {
			if idx >= len(m.replies) {
				idx = len(m.replies) - 1
			}
			reply = m.replies[idx]
		}
		m.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		chunk, _ := json.Marshal(map[string]any{
			"model": "mock-planner",
			"choices": []any{map[string]any{
				"delta": map[string]any{"content": reply}, "finish_reason": "stop",
			}},
		})
		fmt.Fprintf(w, "data: %s\n\n", chunk)
		fmt.Fprint(w, `data: {"model":"mock-planner","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":50,"total_tokens":150}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv
}

type nativeEnv struct {
	t         *testing.T
	d         *db.DB
	workspace string
	projectID string
	ai        *ai.Service
	perms     *permissions.Engine
	tasks     *tasks.Manager
	git       *gitx.Service
	engine    *Engine
	coord     *agent.Coordinator
	mock      *mockPlanner
	modelID   string
	provider  string
}

func newNativeEnv(t *testing.T) *nativeEnv {
	t.Helper()
	ctx := context.Background()
	d := dbtest.OpenTemp(t)
	workspace := t.TempDir()
	pid := "proj-agent"
	now := db.NowUTC()
	if _, err := d.ExecContext(ctx,
		`INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES (?, 'Proyek Agent', '', 'active', ?, ?)`,
		pid, now, now); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	if _, err := d.ExecContext(ctx, `
		INSERT INTO project_folders(id, project_id, path, kind, is_active, is_network, created_at, updated_at)
		VALUES ('folder-agent', ?, ?, 'connected', 1, 0, ?, ?)`, pid, workspace, now, now); err != nil {
		t.Fatalf("seed folder: %v", err)
	}
	projSvc := projects.New(d, config.FromRoot(t.TempDir()), nil)
	aiSvc := ai.New(d, nil)
	perms := permissions.New(d, nil)
	gitSvc := gitx.New(d, nil, projSvc)
	gitSvc.SetPermissions(perms)
	compiler := aicontext.New(d, nil)
	mgr := tasks.New(d, nil, compiler, aiSvc)
	mgr.SetPermissions(perms)
	mock := &mockPlanner{}
	srv := mock.start(t)
	prov, err := aiSvc.CreateProvider(ctx, ai.ProviderInput{Kind: "openai_compatible", Name: "Mock Planner", BaseURL: srv.URL})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	model, err := aiSvc.CreateModel(ctx, ai.ModelInput{
		ProviderID: prov.ID, ModelID: "mock-planner", DisplayName: "Mock Planner",
		ContextBudget: 8000, MaxOutputTokens: 2048, SupportsJSONSchema: true,
		Cost: map[string]any{"input_per_1m": 2.0, "output_per_1m": 8.0},
	})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	if err := aiSvc.SetProjectDefaultModel(ctx, pid, model.ID); err != nil {
		t.Fatalf("SetProjectDefaultModel: %v", err)
	}
	eng := New(d, nil, aiSvc, perms, gitSvc)
	reg := agent.NewRegistry()
	reg.Register(eng)
	coord := agent.NewCoordinator(d, nil, mgr, compiler, reg, projSvc, aiSvc, gitSvc)
	return &nativeEnv{
		t: t, d: d, workspace: workspace, projectID: pid, ai: aiSvc, perms: perms,
		tasks: mgr, git: gitSvc, engine: eng, coord: coord, mock: mock,
		modelID: model.ID, provider: prov.ID,
	}
}

func step(id, title, tool string, args map[string]any) map[string]any {
	if args == nil {
		args = map[string]any{}
	}
	return map[string]any{
		"id": id, "title": title, "tool": tool, "args": args,
		"rationale": "pengujian", "expected_result": "berhasil", "risk": "low",
	}
}

func planJSON(goal string, steps ...map[string]any) string {
	raw, _ := json.Marshal(map[string]any{"goal": goal, "steps": steps})
	return string(raw)
}

func (e *nativeEnv) start(input agent.AgentTaskInput) tasks.Task {
	e.t.Helper()
	if input.EngineID == "" {
		input.EngineID = "native"
	}
	task, err := e.coord.StartAgentTask(context.Background(), e.projectID, input)
	if err != nil {
		e.t.Fatalf("StartAgentTask: %v", err)
	}
	return task
}

func (e *nativeEnv) waitTask(taskID string, timeout time.Duration) tasks.TaskDetail {
	e.t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		detail, err := e.tasks.GetTask(context.Background(), e.projectID, taskID)
		if err == nil && tasks.IsTerminal(detail.Task.Status) {
			return detail
		}
		time.Sleep(15 * time.Millisecond)
	}
	e.t.Fatalf("task %s tidak selesai dalam %s", taskID, timeout)
	return tasks.TaskDetail{}
}

func (e *nativeEnv) waitPending(approvalType string) permissions.Approval {
	e.t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		list, err := e.perms.PendingApprovals(context.Background(), e.projectID)
		if err == nil {
			for _, ap := range list {
				if approvalType == "" || ap.ActionType == approvalType {
					return ap
				}
			}
		}
		time.Sleep(15 * time.Millisecond)
	}
	e.t.Fatalf("approval %q tidak muncul", approvalType)
	return permissions.Approval{}
}

func (e *nativeEnv) decide(approvalID string, approve bool, note string) {
	e.t.Helper()
	if _, err := e.perms.DecideInProject(context.Background(), e.projectID, approvalID, approve, note); err != nil {
		e.t.Fatalf("DecideInProject: %v", err)
	}
}

func writeWorkspaceFile(t *testing.T, workspace, rel, content string) {
	t.Helper()
	full := filepath.Join(workspace, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func readWorkspaceFile(t *testing.T, workspace, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(workspace, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func countEvent(detail tasks.TaskDetail, eventType string) int {
	n := 0
	for _, ev := range detail.Events {
		if ev.Type == eventType {
			n++
		}
	}
	return n
}

func errorCode(detail tasks.TaskDetail) string {
	if detail.Task.Error == nil {
		return ""
	}
	code, _ := detail.Task.Error["code"].(string)
	return code
}

func TestNativeAgentPlanReadWriteAndUsage(t *testing.T) {
	e := newNativeEnv(t)
	writeWorkspaceFile(t, e.workspace, "a.txt", "halo\n")
	e.mock.setReplies(planJSON("ubah file teks",
		step("1", "Baca a.txt", "fs.read", map[string]any{"path": "a.txt"}),
		step("2", "Tulis b.txt", "fs.write", map[string]any{"path": "b.txt", "content": "isi baru\n"}),
		step("3", "Perbarui a.txt", "fs.write", map[string]any{"path": "a.txt", "content": "halo dunia\n"}),
	))
	task := e.start(agent.AgentTaskInput{Instruction: "Baca a.txt lalu perbarui dan buat b.txt", PermissionLevel: 2})
	if task.Engine != "native" || task.TaskType != "agent_task" || task.PermissionLevel != 2 {
		t.Fatalf("task awal = %+v", task)
	}
	detail := e.waitTask(task.ID, 20*time.Second)
	if detail.Task.Status != tasks.StatusCompleted {
		t.Fatalf("status = %s, error=%+v, summary=%s", detail.Task.Status, detail.Task.Error, detail.Task.FinalSummary)
	}
	if readWorkspaceFile(t, e.workspace, "b.txt") != "isi baru\n" || readWorkspaceFile(t, e.workspace, "a.txt") != "halo dunia\n" {
		t.Fatal("isi file hasil write tidak sesuai")
	}
	changed := append([]string{}, detail.Task.ChangedFiles...)
	if len(changed) != 2 || changed[0] != "a.txt" || changed[1] != "b.txt" {
		t.Fatalf("changed_files = %v", changed)
	}
	if countEvent(detail, "tool.activity") != 3 || countEvent(detail, "file.change") != 2 || countEvent(detail, "usage") != 1 {
		t.Fatalf("event counts: tool=%d file=%d usage=%d",
			countEvent(detail, "tool.activity"), countEvent(detail, "file.change"), countEvent(detail, "usage"))
	}
	if !strings.Contains(detail.Task.FinalSummary, "Agent menyelesaikan 3 langkah") || !strings.Contains(detail.Task.FinalSummary, "a.txt") {
		t.Fatalf("final summary = %q", detail.Task.FinalSummary)
	}
	if detail.Task.ContextHash == "" || !strings.HasPrefix(detail.Task.ContextHash, "sha256:") {
		t.Fatalf("context hash = %q", detail.Task.ContextHash)
	}
	// Diff ringkasan ada di event file.change.
	foundDiff := false
	for _, ev := range detail.Events {
		if ev.Type == "file.change" {
			if diff, _ := ev.Payload["diff"].(string); strings.Contains(diff, "+halo dunia") {
				foundDiff = true
			}
		}
	}
	if !foundDiff {
		t.Fatal("event file.change tidak memuat diff +halo dunia")
	}
	// Usage record tercatat.
	var usageCount, tokens int
	if err := e.d.QueryRowContext(context.Background(),
		`SELECT COUNT(*), COALESCE(SUM(prompt_tokens + completion_tokens), 0) FROM ai_usage_records WHERE task_id = ?`, task.ID).
		Scan(&usageCount, &tokens); err != nil || usageCount != 1 || tokens != 150 {
		t.Fatalf("usage record = %d rows, %d tokens, %v", usageCount, tokens, err)
	}
	// Audit setiap tool call.
	var auditCount int
	if err := e.d.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM audit_logs WHERE project_id = ? AND action = 'agent.tool'`, e.projectID).Scan(&auditCount); err != nil || auditCount != 3 {
		t.Fatalf("audit agent.tool = %d, %v", auditCount, err)
	}
}

func TestNativeAgentDeleteApprovalApproveDenyAndCancel(t *testing.T) {
	e := newNativeEnv(t)
	ctx := context.Background()

	// 1. Approve fs.delete (L4).
	writeWorkspaceFile(t, e.workspace, "hapus.txt", "hapus aku\n")
	e.mock.setReplies(planJSON("hapus file", step("1", "Hapus hapus.txt", "fs.delete", map[string]any{"path": "hapus.txt"})))
	task := e.start(agent.AgentTaskInput{Instruction: "hapus hapus.txt", PermissionLevel: 2})
	ap := e.waitPending("fs.delete")
	if ap.Level != "L4_PROTECTED" || ap.Risk != "high" || ap.TaskID != task.ID {
		t.Fatalf("approval = %+v", ap)
	}
	// Saat menunggu approval: status waiting_approval, file masih ada, event approval.request.
	deadline := time.Now().Add(5 * time.Second)
	var pendingDetail tasks.TaskDetail
	for time.Now().Before(deadline) {
		d, _ := e.tasks.GetTask(ctx, e.projectID, task.ID)
		if d.Task.Status == tasks.StatusWaitingApproval && countEvent(d, "approval.request") >= 1 {
			pendingDetail = d
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if pendingDetail.Task.Status != tasks.StatusWaitingApproval || countEvent(pendingDetail, "approval.request") == 0 {
		t.Fatalf("status saat menunggu approval = %s, events=%d", pendingDetail.Task.Status, countEvent(pendingDetail, "approval.request"))
	}
	if _, err := os.Stat(filepath.Join(e.workspace, "hapus.txt")); err != nil {
		t.Fatal("file terhapus sebelum approval")
	}
	e.decide(ap.ID, true, "boleh hapus")
	detail := e.waitTask(task.ID, 15*time.Second)
	if detail.Task.Status != tasks.StatusCompleted {
		t.Fatalf("status approve = %s error=%+v", detail.Task.Status, detail.Task.Error)
	}
	if _, err := os.Stat(filepath.Join(e.workspace, "hapus.txt")); !os.IsNotExist(err) {
		t.Fatal("file hapus.txt masih ada setelah disetujui")
	}
	if len(detail.Task.ChangedFiles) != 1 || detail.Task.ChangedFiles[0] != "hapus.txt" {
		t.Fatalf("changed files = %v", detail.Task.ChangedFiles)
	}

	// 2. Deny fs.delete → task failed, file tetap ada.
	writeWorkspaceFile(t, e.workspace, "hapus2.txt", "jangan hapus\n")
	e.mock.setReplies(planJSON("hapus file 2", step("1", "Hapus hapus2.txt", "fs.delete", map[string]any{"path": "hapus2.txt"})))
	task2 := e.start(agent.AgentTaskInput{Instruction: "hapus hapus2.txt", PermissionLevel: 2})
	ap2 := e.waitPending("fs.delete")
	e.decide(ap2.ID, false, "jangan")
	detail2 := e.waitTask(task2.ID, 15*time.Second)
	if detail2.Task.Status != tasks.StatusFailed || errorCode(detail2) != apperr.CodePermDenied {
		t.Fatalf("deny status=%s error=%+v", detail2.Task.Status, detail2.Task.Error)
	}
	if !strings.Contains(detail2.Task.FinalSummary, "ditolak") {
		t.Fatalf("summary deny = %q", detail2.Task.FinalSummary)
	}
	if _, err := os.Stat(filepath.Join(e.workspace, "hapus2.txt")); err != nil {
		t.Fatal("file terhapus padahal approval ditolak")
	}

	// 3. Cancel saat menunggu approval → task cancelled, file tetap ada, approval expired.
	writeWorkspaceFile(t, e.workspace, "hapus3.txt", "batal\n")
	e.mock.setReplies(planJSON("hapus file 3", step("1", "Hapus hapus3.txt", "fs.delete", map[string]any{"path": "hapus3.txt"})))
	task3 := e.start(agent.AgentTaskInput{Instruction: "hapus hapus3.txt", PermissionLevel: 2})
	ap3 := e.waitPending("fs.delete")
	if _, err := e.tasks.CancelTask(ctx, e.projectID, task3.ID); err != nil {
		t.Fatalf("CancelTask: %v", err)
	}
	detail3 := e.waitTask(task3.ID, 10*time.Second)
	if detail3.Task.Status != tasks.StatusCancelled {
		t.Fatalf("status cancel = %s", detail3.Task.Status)
	}
	if _, err := os.Stat(filepath.Join(e.workspace, "hapus3.txt")); err != nil {
		t.Fatal("file terhapus padahal task dibatalkan")
	}
	hist, _ := e.perms.ListApprovals(ctx, e.projectID, permissions.ApprovalFilter{Status: permissions.StatusExpired})
	foundExpired := false
	for _, a := range hist {
		if a.ID == ap3.ID {
			foundExpired = true
		}
	}
	if !foundExpired {
		t.Fatal("approval pending tidak expired setelah cancel")
	}
}

func TestNativeAgentTerminalAllowlistInjectionAndCap(t *testing.T) {
	e := newNativeEnv(t)
	ctx := context.Background()
	// Policy L3 + allowlist "go version" → terminal allowlisted berjalan otomatis.
	if _, err := e.perms.SetPolicy(ctx, e.projectID, permissions.Policy{MaxAutoLevel: permissions.L3_EXECUTE}); err != nil {
		t.Fatalf("SetPolicy: %v", err)
	}
	if _, err := e.perms.SetAllowlist(ctx, e.projectID, []string{"go version"}); err != nil {
		t.Fatalf("SetAllowlist: %v", err)
	}

	// 1. Allowlisted → otomatis tanpa approval.
	e.mock.setReplies(planJSON("cek versi go", step("1", "Go version", "terminal.exec", map[string]any{"command": "go version"})))
	task := e.start(agent.AgentTaskInput{Instruction: "jalankan go version", PermissionLevel: 3})
	detail := e.waitTask(task.ID, 20*time.Second)
	if detail.Task.Status != tasks.StatusCompleted {
		t.Fatalf("allowlisted status = %s error=%+v summary=%s", detail.Task.Status, detail.Task.Error, detail.Task.FinalSummary)
	}
	if pending, _ := e.perms.PendingApprovals(ctx, e.projectID); len(pending) != 0 {
		t.Fatalf("allowlisted command meminta approval: %+v", pending)
	}
	if len(detail.Task.CommandHistory) != 1 {
		t.Fatalf("command history = %+v", detail.Task.CommandHistory)
	}
	entry := detail.Task.CommandHistory[0]
	if entry["command"] != "go version" {
		t.Fatalf("command history entry = %+v", entry)
	}
	foundTool := false
	for _, ev := range detail.Events {
		if ev.Type == "tool.activity" && ev.Payload["tool"] == "terminal.exec" {
			foundTool = true
			if ev.Payload["approved"] == true {
				t.Fatalf("allowlisted command ditandai approved: %+v", ev.Payload)
			}
			if ev.Payload["status"] != "ok" {
				t.Fatalf("tool status = %+v", ev.Payload)
			}
		}
	}
	if !foundTool {
		t.Fatal("event tool.activity terminal tidak ditemukan")
	}

	// 2. Tidak allowlisted → approval L4, lalu disetujui.
	e.mock.setReplies(planJSON("cek versi git", step("1", "Git version", "terminal.exec", map[string]any{"command": "git --version"})))
	task2 := e.start(agent.AgentTaskInput{Instruction: "jalankan git --version", PermissionLevel: 3})
	ap := e.waitPending("terminal.exec")
	if ap.Level != "L4_PROTECTED" {
		t.Fatalf("approval terminal = %+v", ap)
	}
	e.decide(ap.ID, true, "boleh")
	detail2 := e.waitTask(task2.ID, 20*time.Second)
	if detail2.Task.Status != tasks.StatusCompleted {
		t.Fatalf("unallowlisted approved status = %s error=%+v", detail2.Task.Status, detail2.Task.Error)
	}
	foundApproved := false
	for _, ev := range detail2.Events {
		if ev.Type == "tool.activity" && ev.Payload["tool"] == "terminal.exec" && ev.Payload["approved"] == true {
			foundApproved = true
		}
	}
	if !foundApproved {
		t.Fatal("tool.activity harus menandai approved=true")
	}

	// 3. Injeksi shell & program asing ditolak tanpa approval.
	badCommands := []string{
		"go version && echo hacked",
		"go version ; echo hacked",
		"go version | more",
		"go version $(echo hacked)",
		"go version `echo hacked`",
		"powershell -Command whoami",
		"cmd /c whoami",
		"C:/Windows/System32/cmd.exe /c whoami",
	}
	for _, cmd := range badCommands {
		e.mock.setReplies(planJSON("injeksi", step("1", "Perintah berbahaya", "terminal.exec", map[string]any{"command": cmd})))
		tk := e.start(agent.AgentTaskInput{Instruction: "jalankan " + cmd, PermissionLevel: 3})
		dt := e.waitTask(tk.ID, 10*time.Second)
		if dt.Task.Status != tasks.StatusFailed || errorCode(dt) != apperr.CodeAgentTool {
			t.Errorf("command %q: status=%s code=%s", cmd, dt.Task.Status, errorCode(dt))
		}
		if pending, _ := e.perms.PendingApprovals(ctx, e.projectID); len(pending) != 0 {
			t.Errorf("command %q meminta approval padahal harus ditolak: %+v", cmd, pending)
		}
	}

	// 4. Batas level izin task: fs.write dengan PermissionLevel L1 → ditolak tanpa approval.
	e.mock.setReplies(planJSON("tulis", step("1", "Tulis", "fs.write", map[string]any{"path": "x.txt", "content": "x"})))
	tkCap := e.start(agent.AgentTaskInput{Instruction: "tulis x.txt", PermissionLevel: 1})
	dtCap := e.waitTask(tkCap.ID, 10*time.Second)
	if dtCap.Task.Status != tasks.StatusFailed || errorCode(dtCap) != apperr.CodePermDenied {
		t.Fatalf("cap status=%s code=%s", dtCap.Task.Status, errorCode(dtCap))
	}
	if _, err := os.Stat(filepath.Join(e.workspace, "x.txt")); !os.IsNotExist(err) {
		t.Fatal("file x.txt ditulis padahal melebihi cap L1")
	}
}

func TestNativeAgentPathEscapeRejected(t *testing.T) {
	e := newNativeEnv(t)
	ctx := context.Background()
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "luar.txt")
	if err := os.WriteFile(outsideFile, []byte("rahasia\n"), 0o644); err != nil {
		t.Fatalf("tulis luar: %v", err)
	}
	badSteps := []struct {
		label string
		step  map[string]any
	}{
		{"traversal read", step("1", "baca", "fs.read", map[string]any{"path": "../luar.txt"})},
		{"absolute write", step("1", "tulis", "fs.write", map[string]any{"path": outsideFile, "content": "x"})},
		{"git config", step("1", "tulis", "fs.write", map[string]any{"path": ".git/config", "content": "x"})},
		{"delete .git", step("1", "hapus", "fs.delete", map[string]any{"path": ".git/hooks/pre-commit"})},
		{"drive abs", step("1", "baca", "fs.read", map[string]any{"path": "C:/Windows/win.ini"})},
		{"reserved name", step("1", "tulis", "fs.write", map[string]any{"path": "CON.txt", "content": "x"})},
	}
	for _, tc := range badSteps {
		e.mock.setReplies(planJSON("path jahat", tc.step))
		tk := e.start(agent.AgentTaskInput{Instruction: "jalankan " + tc.label, PermissionLevel: 2})
		dt := e.waitTask(tk.ID, 10*time.Second)
		if dt.Task.Status != tasks.StatusFailed || errorCode(dt) != apperr.CodeAgentPath {
			t.Errorf("%s: status=%s code=%s summary=%s", tc.label, dt.Task.Status, errorCode(dt), dt.Task.FinalSummary)
		}
	}
	if raw, err := os.ReadFile(outsideFile); err != nil || string(raw) != "rahasia\n" {
		t.Fatalf("file di luar workspace berubah: %q, %v", raw, err)
	}

	// Symlink di dalam workspace yang mengarah keluar → ditolak.
	outsideLink := filepath.Join(e.workspace, "link.txt")
	if err := os.Symlink(outsideFile, outsideLink); err == nil {
		e.mock.setReplies(planJSON("baca symlink", step("1", "baca symlink", "fs.read", map[string]any{"path": "link.txt"})))
		tk := e.start(agent.AgentTaskInput{Instruction: "baca link.txt", PermissionLevel: 2})
		dt := e.waitTask(tk.ID, 10*time.Second)
		if dt.Task.Status != tasks.StatusFailed || errorCode(dt) != apperr.CodeAgentPath {
			t.Errorf("symlink keluar: status=%s code=%s", dt.Task.Status, errorCode(dt))
		}
	} else {
		t.Logf("os.Symlink tidak tersedia di lingkungan ini (%v); pemeriksaan symlink dilewati", err)
	}

	// Unit test normalizeRelPath / resolveWorkspacePath.
	badPaths := []string{"", "../x", "a/../../x", "/abs", "C:/x", "a:b", ".git/config", "a/.GIT/x", "CON", "file.", "a/<>"}
	for _, raw := range badPaths {
		if _, err := normalizeRelPath(raw); err == nil {
			t.Errorf("normalizeRelPath(%q) harus ditolak", raw)
		}
	}
	for _, ok := range []string{"a.txt", "src/app.ts", "dir/sub/file name.txt", "."} {
		if _, err := normalizeRelPath(ok); err != nil {
			t.Errorf("normalizeRelPath(%q) harus valid: %v", ok, err)
		}
	}
	_ = ctx
}

func gitCmdTest(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=Tester", "GIT_AUTHOR_EMAIL=tester@example.com",
		"GIT_COMMITTER_NAME=Tester", "GIT_COMMITTER_EMAIL=tester@example.com",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func TestNativeAgentTestRunGitCommitAndTaskBranch(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git tidak tersedia")
	}
	// Isolasi config global git agar identitas lokal repo yang dipakai.
	emptyCfg := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(emptyCfg, nil, 0o644); err != nil {
		t.Fatalf("tulis gitconfig: %v", err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", emptyCfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	e := newNativeEnv(t)
	ctx := context.Background()
	if _, err := e.git.Init(ctx, e.projectID); err != nil {
		t.Fatalf("git init: %v", err)
	}
	gitCmdTest(t, e.workspace, "config", "user.name", "Tester")
	gitCmdTest(t, e.workspace, "config", "user.email", "tester@example.com")
	writeWorkspaceFile(t, e.workspace, "base.txt", "base\n")
	if _, err := e.git.Stage(ctx, e.projectID, []string{"base.txt"}); err != nil {
		t.Fatalf("stage base: %v", err)
	}
	if _, err := e.git.Commit(ctx, e.projectID, "base commit"); err != nil {
		t.Fatalf("commit base: %v", err)
	}

	if _, err := e.perms.SetPolicy(ctx, e.projectID, permissions.Policy{MaxAutoLevel: permissions.L3_EXECUTE}); err != nil {
		t.Fatalf("SetPolicy: %v", err)
	}
	if _, err := e.perms.SetAllowlist(ctx, e.projectID, []string{"go test ./..."}); err != nil {
		t.Fatalf("SetAllowlist: %v", err)
	}
	goMod := "module example.com/agenttest\n\ngo 1.21\n"
	xGo := "package agenttest\n\nfunc Add(a, b int) int { return a + b }\n"
	xTest := "package agenttest\n\nimport \"testing\"\n\nfunc TestAdd(t *testing.T) {\n\tif Add(1, 2) != 3 {\n\t\tt.Fatal(\"bad\")\n\t}\n}\n"
	e.mock.setReplies(planJSON("tambah fitur dan commit",
		step("1", "Tulis go.mod", "fs.write", map[string]any{"path": "go.mod", "content": goMod}),
		step("2", "Tulis x.go", "fs.write", map[string]any{"path": "x.go", "content": xGo}),
		step("3", "Tulis x_test.go", "fs.write", map[string]any{"path": "x_test.go", "content": xTest}),
		step("4", "Jalankan test", "test.run", map[string]any{}),
		step("5", "Status git", "git.status", map[string]any{}),
		step("6", "Diff git", "git.diff", map[string]any{"path": "x.go"}),
		step("7", "Commit", "git.commit", map[string]any{"message": "agent: tambah fitur", "paths": []any{"x.go"}}),
	))
	task := e.start(agent.AgentTaskInput{Instruction: "tambah fitur Add dan commit", PermissionLevel: 3})
	ap := e.waitPending("git.commit")
	if ap.Level != "L4_PROTECTED" {
		t.Fatalf("approval git.commit level = %s", ap.Level)
	}
	e.decide(ap.ID, true, "boleh commit")
	detail := e.waitTask(task.ID, 120*time.Second)
	if detail.Task.Status != tasks.StatusCompleted {
		t.Fatalf("status = %s error=%+v summary=%s", detail.Task.Status, detail.Task.Error, detail.Task.FinalSummary)
	}
	// test results tercatat di task + DB.
	if len(detail.Task.TestResults) != 1 || detail.Task.TestResults[0]["status"] != "passed" {
		t.Fatalf("test_results = %+v", detail.Task.TestResults)
	}
	var testRuns, testResults int
	if err := e.d.QueryRowContext(ctx, `SELECT COUNT(*) FROM test_runs WHERE project_id = ? AND task_id = ?`, e.projectID, task.ID).Scan(&testRuns); err != nil || testRuns != 1 {
		t.Fatalf("test_runs = %d, %v", testRuns, err)
	}
	if err := e.d.QueryRowContext(ctx, `SELECT COUNT(*) FROM test_results WHERE project_id = ? AND status = 'passed'`, e.projectID).Scan(&testResults); err != nil || testResults != 1 {
		t.Fatalf("test_results = %d, %v", testResults, err)
	}
	// Commit agent ada di git log.
	logOut := gitCmdTest(t, e.workspace, "log", "--oneline", "-5")
	if !strings.Contains(logOut, "agent: tambah fitur") {
		t.Fatalf("git log tidak memuat commit agent:\n%s", logOut)
	}
	// Changed files memuat 3 file yang ditulis.
	joined := strings.Join(detail.Task.ChangedFiles, ",")
	for _, want := range []string{"go.mod", "x.go", "x_test.go"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("changed files %v tidak memuat %s", detail.Task.ChangedFiles, want)
		}
	}
	if !strings.Contains(detail.Task.FinalSummary, "Commit:") || !strings.Contains(detail.Task.FinalSummary, "Test:") {
		t.Fatalf("summary = %q", detail.Task.FinalSummary)
	}
	// Command history memuat test.run + git.commit + git.diff? (git.diff tidak punya command).
	foundCommitCmd := false
	for _, entry := range detail.Task.CommandHistory {
		if cmd, _ := entry["command"].(string); cmd == "go test ./..." {
			foundCommitCmd = true
		}
	}
	if !foundCommitCmd {
		t.Fatalf("command history tidak memuat go test ./...: %+v", detail.Task.CommandHistory)
	}

	// Bersihkan working tree untuk uji branch task.
	gitCmdTest(t, e.workspace, "add", "-A")
	gitCmdTest(t, e.workspace, "commit", "-m", "rapikan")
	e.mock.setReplies(planJSON("daftar file", step("1", "List", "fs.list", map[string]any{})))
	// PrepareBranch saat working tree kotor ditolak.
	writeWorkspaceFile(t, e.workspace, "dirty.txt", "x\n")
	before := countTasks(t, e)
	if _, err := e.coord.StartAgentTask(ctx, e.projectID, agent.AgentTaskInput{Instruction: "list", PermissionLevel: 2, PrepareBranch: true}); err == nil {
		t.Fatal("PrepareBranch dengan working tree kotor harus ditolak")
	} else if apperr.From(err).Code != apperr.CodeGitDirty {
		t.Fatalf("PrepareBranch dirty code = %s", apperr.From(err).Code)
	}
	if countTasks(t, e) != before {
		t.Fatal("task dibuat padahal PrepareBranch gagal")
	}
	if err := os.Remove(filepath.Join(e.workspace, "dirty.txt")); err != nil {
		t.Fatalf("remove dirty: %v", err)
	}
	taskBranch := e.start(agent.AgentTaskInput{Instruction: "list", PermissionLevel: 2, PrepareBranch: true})
	dtBranch := e.waitTask(taskBranch.ID, 15*time.Second)
	if dtBranch.Task.Status != tasks.StatusCompleted {
		t.Fatalf("task branch status = %s error=%+v", dtBranch.Task.Status, dtBranch.Task.Error)
	}
	branchName := "myflow/task-" + taskBranch.ID
	branches, err := e.git.Branches(ctx, e.projectID)
	if err != nil {
		t.Fatalf("Branches: %v", err)
	}
	found := false
	for _, b := range branches {
		if b.Name == branchName && b.Current {
			found = true
		}
	}
	if !found {
		t.Fatalf("branch task %s tidak aktif: %+v", branchName, branches)
	}
}

func countTasks(t *testing.T, e *nativeEnv) int {
	t.Helper()
	var n int
	if err := e.d.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM ai_tasks WHERE project_id = ?`, e.projectID).Scan(&n); err != nil {
		t.Fatalf("count tasks: %v", err)
	}
	return n
}

func TestNativeAgentIterationLimitInvalidPlanAndEngineErrors(t *testing.T) {
	e := newNativeEnv(t)
	ctx := context.Background()

	// 1. Batas iterasi.
	e.mock.setReplies(planJSON("tiga langkah",
		step("1", "L1", "fs.list", map[string]any{}),
		step("2", "L2", "fs.list", map[string]any{}),
		step("3", "L3", "fs.list", map[string]any{}),
	))
	task := e.start(agent.AgentTaskInput{Instruction: "list 3x", PermissionLevel: 2, MaxIterations: 2})
	detail := e.waitTask(task.ID, 15*time.Second)
	if detail.Task.Status != tasks.StatusFailed || errorCode(detail) != apperr.CodeAgentLimit {
		t.Fatalf("limit status=%s code=%s", detail.Task.Status, errorCode(detail))
	}
	if countEvent(detail, "tool.activity") != 0 {
		t.Fatal("langkah dieksekusi padahal melebihi batas iterasi")
	}

	// 2. Rencana invalid (validator retry 3×) → task failed MF-AI-INVALID_OUTPUT.
	e.mock.setReplies(`{"goal":"x","steps":[]}`)
	task2 := e.start(agent.AgentTaskInput{Instruction: "rencana invalid", PermissionLevel: 2})
	detail2 := e.waitTask(task2.ID, 20*time.Second)
	if detail2.Task.Status != tasks.StatusFailed || errorCode(detail2) != apperr.CodeAIInvalidOutput {
		t.Fatalf("invalid plan status=%s code=%s", detail2.Task.Status, errorCode(detail2))
	}
	if e.mock.hits < 3 {
		t.Fatalf("validator retry tidak terjadi: hits=%d", e.mock.hits)
	}

	// 3. Engine tidak dikenal & validasi input.
	if _, err := e.coord.StartAgentTask(ctx, e.projectID, agent.AgentTaskInput{Instruction: "x", EngineID: "opencode"}); err == nil {
		t.Fatal("engine opencode belum terdaftar harus error")
	} else if apperr.From(err).Code != apperr.CodeAIUnsupported {
		t.Fatalf("engine unknown code = %s", apperr.From(err).Code)
	}
	if _, err := e.coord.StartAgentTask(ctx, e.projectID, agent.AgentTaskInput{Instruction: ""}); err == nil {
		t.Fatal("instruksi kosong harus ditolak")
	} else if apperr.From(err).Code != apperr.CodeValInvalid {
		t.Fatalf("instruksi kosong code = %s", apperr.From(err).Code)
	}
	if _, err := e.coord.StartAgentTask(ctx, e.projectID, agent.AgentTaskInput{Instruction: "x", PermissionLevel: 4}); err == nil {
		t.Fatal("permissionLevel 4 harus ditolak")
	} else if apperr.From(err).Code != apperr.CodeValInvalid {
		t.Fatalf("permissionLevel 4 code = %s", apperr.From(err).Code)
	}
	engines := e.coord.Engines()
	if len(engines) != 1 || engines[0].EngineID != "native" || !engines[0].Available || !engines[0].ToolEvents {
		t.Fatalf("engines = %+v", engines)
	}

	// 4. Proyek tanpa folder workspace → MF-AI-AGENT_NO_WORKSPACE.
	now := db.NowUTC()
	if _, err := e.d.ExecContext(ctx,
		`INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES ('proj-nofolder', 'Tanpa Folder', '', 'active', ?, ?)`,
		now, now); err != nil {
		t.Fatalf("seed nofolder: %v", err)
	}
	if _, err := e.coord.StartAgentTask(ctx, "proj-nofolder", agent.AgentTaskInput{Instruction: "x"}); err == nil {
		t.Fatal("proyek tanpa folder harus error")
	} else if apperr.From(err).Code != apperr.CodeAgentNoWorkspace {
		t.Fatalf("no workspace code = %s", apperr.From(err).Code)
	}
	// Proyek dengan folder tapi tanpa model default → MF-AI-CONFIG.
	if _, err := e.d.ExecContext(ctx,
		`INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES ('proj-nomodel', 'Tanpa Model', '', 'active', ?, ?)`,
		now, now); err != nil {
		t.Fatalf("seed nomodel: %v", err)
	}
	if _, err := e.d.ExecContext(ctx, `
		INSERT INTO project_folders(id, project_id, path, kind, is_active, is_network, created_at, updated_at)
		VALUES ('folder-nomodel', 'proj-nomodel', ?, 'connected', 1, 0, ?, ?)`, t.TempDir(), now, now); err != nil {
		t.Fatalf("seed folder nomodel: %v", err)
	}
	if _, err := e.coord.StartAgentTask(ctx, "proj-nomodel", agent.AgentTaskInput{Instruction: "x"}); err == nil {
		t.Fatal("proyek tanpa model default harus error MF-AI-CONFIG")
	} else if apperr.From(err).Code != apperr.CodeAIConfig {
		t.Fatalf("no default model code = %s", apperr.From(err).Code)
	}
}

func TestNativeAgentCancelRunningCommandKillsProcessTree(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node tidak tersedia")
	}
	e := newNativeEnv(t)
	ctx := context.Background()
	// Perintah node yang menjalankan child process penulis heartbeat.
	childScript := "setInterval(function(){require(String.fromCharCode(102,115)).appendFileSync(String.fromCharCode(104,101,97,114,116,98,101,97,116,46,116,120,116),String.fromCharCode(120))},80)"
	command := "node -e \"require('child_process').spawn(process.execPath,['-e','" + childScript + "'],{stdio:'ignore'})\""
	if _, _, _, perr := parseCommandLine(command); perr != nil {
		t.Fatalf("parse command uji: %v", perr)
	}
	e.mock.setReplies(planJSON("jalankan node", step("1", "Node lama", "terminal.exec", map[string]any{"command": command, "timeout_seconds": 60})))
	task := e.start(agent.AgentTaskInput{Instruction: "jalankan proses node", PermissionLevel: 3})
	ap := e.waitPending("terminal.exec")
	e.decide(ap.ID, true, "boleh")
	heartbeat := filepath.Join(e.workspace, "heartbeat.txt")
	// Tunggu file heartbeat muncul (child hidup & menulis).
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if info, err := os.Stat(heartbeat); err == nil && info.Size() > 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	info1, err := os.Stat(heartbeat)
	if err != nil || info1.Size() == 0 {
		t.Fatalf("child process tidak menulis heartbeat: %v", err)
	}
	// Cancel task: proses induk & anak harus berhenti.
	cancelStart := time.Now()
	if _, err := e.tasks.CancelTask(ctx, e.projectID, task.ID); err != nil {
		t.Fatalf("CancelTask: %v", err)
	}
	detail := e.waitTask(task.ID, 10*time.Second)
	if detail.Task.Status != tasks.StatusCancelled {
		t.Fatalf("status = %s", detail.Task.Status)
	}
	if time.Since(cancelStart) > 8*time.Second {
		t.Fatalf("cancel terlalu lama: %s", time.Since(cancelStart))
	}
	sizeAfterCancel := info1.Size()
	time.Sleep(600 * time.Millisecond)
	info2, err := os.Stat(heartbeat)
	if err != nil {
		return // file hilang juga berarti proses berhenti
	}
	if info2.Size() != sizeAfterCancel {
		t.Fatalf("child process masih menulis setelah cancel: %d → %d byte", sizeAfterCancel, info2.Size())
	}
}
