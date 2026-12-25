package opencode

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"myflow/internal/agent"
	"myflow/internal/ai/permissions"
	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
	"myflow/internal/projects"
)

type replyRec struct {
	PermissionID string
	Decision     string
	Message      string
}

type mockSession struct {
	mu          sync.Mutex
	id          string
	prompts     []string
	permissions []apiPermission
	replies     []replyRec
	messages    []apiMessage
	outcome     string
	tokens      apiTokens
	cost        float64
	diffs       []apiFileDiff
	interrupted bool
	broken      bool
	onPrompt    func(m *mockOC, s *mockSession)
	onReply     func(m *mockOC, s *mockSession, permID, decision, message string)
}

type mockOC struct {
	t        *testing.T
	mu       sync.Mutex
	seq      int
	sessions map[string]*mockSession
	onCreate func(s *mockSession)
	server   *httptest.Server
}

const mockPassword = "rahasia-uji"

func newMockOC(t *testing.T) *mockOC {
	m := &mockOC{t: t, sessions: map[string]*mockSession{}}
	m.server = httptest.NewServer(http.HandlerFunc(m.handle))
	t.Cleanup(m.server.Close)
	return m
}

func (m *mockOC) newSessionObj(id string) *mockSession {
	s := &mockSession{id: id}
	if m.onCreate != nil {
		m.onCreate(s)
	}
	return s
}

func (m *mockOC) session(id string) *mockSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[id]
}

func (m *mockOC) handle(w http.ResponseWriter, r *http.Request) {
	user, pass, ok := r.BasicAuth()
	if !ok || user != "opencode" || pass != mockPassword {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	path := r.URL.Path
	writeJSON := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	switch {
	case r.Method == http.MethodPost && path == "/api/session":
		m.mu.Lock()
		m.seq++
		id := "ses_mock" + string(rune('0'+m.seq))
		s := m.newSessionObj(id)
		m.sessions[id] = s
		m.mu.Unlock()
		writeJSON(map[string]any{"data": apiSession{ID: id, Title: "mock"}})
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/session/") && !strings.Contains(strings.TrimPrefix(path, "/api/session/"), "/"):
		id := strings.TrimPrefix(path, "/api/session/")
		s := m.session(id)
		if s == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.broken {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		writeJSON(map[string]any{"data": apiSession{
			ID: s.id, Outcome: s.outcome, Tokens: s.tokens, Cost: s.cost,
			Model: apiModelRef{ID: "model-mock", ProviderID: "provider-mock"},
		}})
	case r.Method == http.MethodDelete && strings.HasPrefix(path, "/api/session/"):
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/prompt"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/session/"), "/prompt")
		s := m.session(id)
		if s == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body struct {
			Text string `json:"text"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.mu.Lock()
		s.prompts = append(s.prompts, body.Text)
		if s.broken {
			s.mu.Unlock()
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		cb := s.onPrompt
		s.mu.Unlock()
		if cb != nil {
			cb(m, s)
		}
		writeJSON(map[string]any{"data": map[string]any{"id": "msg_inbox"}})
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/message"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/session/"), "/message")
		s := m.session(id)
		if s == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		s.mu.Lock()
		msgs := append([]apiMessage{}, s.messages...)
		s.mu.Unlock()
		writeJSON(map[string]any{"data": msgs, "cursor": map[string]any{}})
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/permission"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/session/"), "/permission")
		s := m.session(id)
		if s == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		s.mu.Lock()
		perms := append([]apiPermission{}, s.permissions...)
		s.mu.Unlock()
		writeJSON(map[string]any{"data": perms})
	case r.Method == http.MethodPost && strings.Contains(path, "/permission/") && strings.HasSuffix(path, "/reply"):
		trimmed := strings.TrimPrefix(path, "/api/session/")
		parts := strings.Split(trimmed, "/")
		if len(parts) != 4 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		s := m.session(parts[0])
		if s == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body struct {
			Decision string `json:"decision"`
			Message  string `json:"message"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		s.mu.Lock()
		kept := s.permissions[:0]
		for _, p := range s.permissions {
			if p.ID != parts[2] {
				kept = append(kept, p)
			}
		}
		s.permissions = kept
		s.replies = append(s.replies, replyRec{PermissionID: parts[2], Decision: body.Decision, Message: body.Message})
		cb := s.onReply
		s.mu.Unlock()
		if cb != nil {
			cb(m, s, parts[2], body.Decision, body.Message)
		}
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/interrupt"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/session/"), "/interrupt")
		s := m.session(id)
		if s == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		s.mu.Lock()
		s.interrupted = true
		if s.outcome == "" {
			s.outcome = "interrupted"
		}
		s.mu.Unlock()
		writeJSON(map[string]any{"interrupted": true})
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/diff"):
		id := strings.TrimSuffix(strings.TrimPrefix(path, "/api/session/"), "/diff")
		s := m.session(id)
		if s == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		s.mu.Lock()
		diffs := append([]apiFileDiff{}, s.diffs...)
		s.mu.Unlock()
		writeJSON(map[string]any{"data": diffs})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newTestEngineEnv(t *testing.T) (*Engine, *db.DB, string, string, *permissions.Engine) {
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
	proj, err := projSvc.Create(context.Background(), projects.ProjectInput{Name: "Proyek OpenCode"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	perms := permissions.New(database, logger)
	tasksMgr := tasks.New(database, logger, nil, nil)
	task, err := tasksMgr.CreateExternalTask(context.Background(), proj.Project.ID, "Instruksi uji", "opencode-test")
	if err != nil {
		t.Fatalf("CreateExternalTask: %v", err)
	}
	eng := New(database, logger, perms)
	return eng, database, proj.Project.ID, task.ID, perms
}

func fakeProbe(t *testing.T, eng *Engine, version string) {
	t.Helper()
	eng.lookPath = func(string) (string, error) { return "/fake/opencode", nil }
	eng.runVersion = func(context.Context, string) (string, error) { return "opencode " + version, nil }
	eng.clearProbe()
}

type eventLog struct {
	mu     sync.Mutex
	events []agent.Event
}

func (l *eventLog) emit(ev agent.Event) error {
	l.mu.Lock()
	l.events = append(l.events, ev)
	l.mu.Unlock()
	return nil
}

func (l *eventLog) snapshot() []agent.Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := make([]agent.Event, len(l.events))
	copy(out, l.events)
	return out
}

func hasEvent(events []agent.Event, typ string, pred func(map[string]any) bool) bool {
	for _, ev := range events {
		if ev.Type == typ && (pred == nil || pred(ev.Payload)) {
			return true
		}
	}
	return false
}

func TestCapabilitiesHonestFlagAndVersion(t *testing.T) {
	eng, database, _, _, _ := newTestEngineEnv(t)
	ctx := context.Background()

	// Default: flag nonaktif → tidak tersedia dengan alasan jelas.
	st, err := eng.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Enabled || st.Available || st.UnavailableReason == "" || st.VerifiedAgainst != VerifiedAgainst {
		t.Fatalf("status default = %+v", st)
	}
	if caps := eng.Capabilities(); caps.Available || caps.UnavailableReason == "" {
		t.Fatalf("Capabilities default = %+v", caps)
	}

	// Flag on tetapi binary tidak ditemukan → tidak tersedia (bukan simulasi).
	eng.lookPath = func(string) (string, error) { return "", errors.New("not found") }
	eng.runVersion = func(context.Context, string) (string, error) { return "", errors.New("no") }
	eng.clearProbe()
	st, err = eng.SetEnabled(ctx, true)
	if err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	if !st.Enabled || st.Available || !strings.Contains(st.UnavailableReason, "tidak dapat diverifikasi") {
		t.Fatalf("status tanpa binary = %+v", st)
	}
	var raw string
	_ = database.QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = ?`, SettingEnabled).Scan(&raw)
	if raw != `"true"` {
		t.Fatalf("app_settings flag = %s", raw)
	}

	// Versi terverifikasi → tersedia.
	fakeProbe(t, eng, "v2.0.16")
	st, err = eng.Status(ctx)
	if err != nil || !st.Enabled || !st.Available || st.Version != "v2.0.16" || st.BinaryPath != "/fake/opencode" {
		t.Fatalf("status v2 = %+v, %v", st, err)
	}
	if st.Contract == "" || !strings.Contains(st.Contract, "v2.0.16") {
		t.Fatalf("contract = %q", st.Contract)
	}
	if caps := eng.Capabilities(); !caps.Available || caps.EngineID != "opencode" || !caps.Streaming || !caps.ToolEvents || !caps.FileChanges {
		t.Fatalf("Capabilities v2 = %+v", caps)
	}

	// Versi tidak didukung → tidak tersedia dengan alasan.
	fakeProbe(t, eng, "v1.9.0")
	st, _ = eng.Status(ctx)
	if st.Available || !strings.Contains(st.UnavailableReason, "tidak didukung") {
		t.Fatalf("status v1 = %+v", st)
	}
	// Output versi tidak dikenali → tidak tersedia.
	eng.runVersion = func(context.Context, string) (string, error) { return "garbage", nil }
	eng.clearProbe()
	st, _ = eng.Status(ctx)
	if st.Available || st.UnavailableReason == "" {
		t.Fatalf("status output garbage = %+v", st)
	}

	// Flag off lagi → tidak tersedia.
	eng.runVersion = func(context.Context, string) (string, error) { return "opencode v2.0.16", nil }
	eng.clearProbe()
	st, err = eng.SetEnabled(ctx, false)
	if err != nil || st.Enabled || st.Available {
		t.Fatalf("SetEnabled(false) = %+v, %v", st, err)
	}
	// Engine baru membaca flag dari DB.
	eng2 := New(database, slog.New(slog.NewTextHandler(io.Discard, nil)), nil)
	fakeProbe(t, eng2, "v2.0.16")
	st, _ = eng2.Status(ctx)
	if st.Enabled || st.Available {
		t.Fatalf("engine baru masih menganggap enabled: %+v", st)
	}
}

func TestPermissionMapping(t *testing.T) {
	cases := []struct {
		perm     apiPermission
		wantType string
		ok       bool
	}{
		{apiPermission{Action: "read", Resources: []string{"main.go"}}, "fs.read", true},
		{apiPermission{Action: "edit", Resources: []string{"src/a.ts"}}, "fs.write", true},
		{apiPermission{Action: "write", Resources: []string{"src/b.ts"}}, "fs.write", true},
		{apiPermission{Action: "bash", Resources: []string{"go test ./..."}}, "terminal.exec", true},
		{apiPermission{Action: "bash", Resources: nil}, "", false},
		{apiPermission{Action: "edit", Resources: nil}, "", false},
		{apiPermission{Action: "webfetch", Resources: []string{"http://x"}}, "", false},
		{apiPermission{Action: "todowrite", Resources: []string{}}, "", false},
		{apiPermission{Action: "external_directory", Resources: []string{"/etc"}}, "", false},
	}
	for _, tc := range cases {
		action, ok := mapPermissionAction("p1", "t1", tc.perm)
		if ok != tc.ok || (ok && action.Type != tc.wantType) {
			t.Errorf("mapPermissionAction(%+v) = %+v, %v; want type %q ok=%v", tc.perm, action, ok, tc.wantType, tc.ok)
		}
	}
	action, _ := mapPermissionAction("p1", "t1", apiPermission{Action: "bash", Resources: []string{"go test ./..."}})
	if action.Params["command"] != "go test ./..." || action.Target != "go test ./..." {
		t.Errorf("action bash = %+v", action)
	}
}

func TestAdapterFlowWithMockServer(t *testing.T) {
	eng, _, projectID, taskID, perms := newTestEngineEnv(t)
	ctx := context.Background()
	if _, err := eng.SetEnabled(ctx, true); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	fakeProbe(t, eng, "v2.0.16")
	eng.pollInterval = 10 * time.Millisecond

	mock := newMockOC(t)
	mock.onCreate = func(s *mockSession) {
		s.onPrompt = func(m *mockOC, s *mockSession) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.messages = []apiMessage{
				{
					ID: "msg_a1", Type: "assistant",
					Content: []apiContent{
						{Type: "text", Text: "Saya membaca file."},
						{Type: "tool", ID: "tool_1", Name: "read", State: apiContentState{Status: "completed", Input: json.RawMessage(`{"filePath":"main.go"}`), Content: []apiToolContent{{Type: "text", Text: "package main"}}}},
					},
				},
			}
			s.permissions = []apiPermission{
				{ID: "per_1", SessionID: s.id, Action: "read", Resources: []string{"main.go"}},
				{ID: "per_2", SessionID: s.id, Action: "bash", Resources: []string{"go test ./..."}},
			}
		}
		s.onReply = func(m *mockOC, s *mockSession, permID, decision, message string) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if permID == "per_2" && decision == "once" {
				s.messages = append(s.messages, apiMessage{
					ID: "msg_a2", Type: "assistant",
					Content: []apiContent{{Type: "text", Text: "Selesai mengubah kode."}},
					Time: struct {
						Created   float64 `json:"created"`
						Completed float64 `json:"completed"`
					}{Created: 2, Completed: 3},
				})
				s.outcome = "succeeded"
				s.tokens = apiTokens{Input: 120, Output: 45}
				s.cost = 0.0123
				s.diffs = []apiFileDiff{{File: "src/a.go", Patch: "@@ -1 +1 @@\n-old\n+new", Additions: 1, Deletions: 1, Status: "modified"}}
			}
		}
	}
	eng.launch = func(ctx context.Context, workspace string, logger *slog.Logger) (*ocServer, error) {
		return &ocServer{baseURL: mock.server.URL, password: mockPassword}, nil
	}

	events := &eventLog{}
	handle, err := eng.StartTask(ctx, agent.TaskRequest{
		TaskID: taskID, ProjectID: projectID, WorkspacePath: t.TempDir(),
		Instruction: "Perbaiki bug login", PermissionLevel: 2,
		ContextJSON: `{"project":{"id":"` + projectID + `"}}`, ContextHash: "sha256:ctx",
		Emit: events.emit,
	})
	if err != nil {
		t.Fatalf("StartTask: %v", err)
	}

	// Setujui approval terminal.exec (go test ./... tidak ada di allowlist → approval).
	decided := false
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && !decided {
		pending, perr := perms.PendingApprovals(ctx, projectID)
		if perr == nil {
			for _, ap := range pending {
				if ap.TaskID == taskID && ap.ActionType == "terminal.exec" {
					if _, derr := perms.DecideInProject(ctx, projectID, ap.ID, true, "boleh jalankan test"); derr != nil {
						t.Fatalf("DecideInProject: %v", derr)
					}
					decided = true
					break
				}
			}
		}
		if !decided {
			time.Sleep(10 * time.Millisecond)
			select {
			case out := <-handle.Done:
				t.Fatalf("task selesai sebelum approval: %+v", out)
			default:
			}
		}
	}
	if !decided {
		t.Fatal("approval terminal.exec tidak pernah muncul")
	}

	select {
	case out := <-handle.Done:
		if out.Err != nil {
			t.Fatalf("task error: %v", out.Err)
		}
		if !strings.Contains(out.Result.Summary, "Selesai mengubah kode.") {
			t.Fatalf("summary = %q", out.Result.Summary)
		}
		if len(out.Result.ChangedFiles) != 1 || out.Result.ChangedFiles[0] != "src/a.go" {
			t.Fatalf("changedFiles = %+v", out.Result.ChangedFiles)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("timeout menunggu task OpenCode selesai")
	}

	// Verifikasi mock: prompt berisi instruksi + konteks, reply "once" untuk kedua permission.
	sess := mock.session("ses_mock1")
	if sess == nil {
		t.Fatal("sesi mock tidak dibuat")
	}
	sess.mu.Lock()
	prompts := append([]string{}, sess.prompts...)
	replies := append([]replyRec{}, sess.replies...)
	sess.mu.Unlock()
	if len(prompts) != 1 || !strings.Contains(prompts[0], "Perbaiki bug login") || !strings.Contains(prompts[0], "sha256:ctx") {
		t.Fatalf("prompts = %+v", prompts)
	}
	if len(replies) != 2 {
		t.Fatalf("replies = %+v, want 2", replies)
	}
	for _, rep := range replies {
		if rep.Decision != "once" {
			t.Errorf("reply %s = %q, want once (msg %q)", rep.PermissionID, rep.Decision, rep.Message)
		}
	}

	evs := events.snapshot()
	if !hasEvent(evs, "task.log", func(p map[string]any) bool {
		msg, _ := p["message"].(string)
		return strings.Contains(msg, "Saya membaca file.") || strings.Contains(msg, "Selesai mengubah kode.")
	}) {
		t.Errorf("event task.log teks assistant tidak ada: %+v", evs)
	}
	if !hasEvent(evs, "tool.activity", func(p map[string]any) bool {
		return p["tool"] == "read" && p["status"] == "ok"
	}) {
		t.Errorf("event tool.activity read tidak ada")
	}
	if !hasEvent(evs, "tool.activity", func(p map[string]any) bool {
		tool, _ := p["tool"].(string)
		return (tool == "bash" || tool == "opencode.bash") && p["status"] == "ok"
	}) {
		t.Errorf("event tool.activity permission bash disetujui tidak ada")
	}
	if !hasEvent(evs, "file.change", func(p map[string]any) bool {
		return p["path"] == "src/a.go" && p["change"] == "updated" && strings.Contains(p["diff"].(string), "+new")
	}) {
		t.Errorf("event file.change diff tidak ada")
	}
	if !hasEvent(evs, "usage", func(p map[string]any) bool {
		return p["promptTokens"] == float64(120) || p["promptTokens"] == 120
	}) {
		t.Errorf("event usage tidak ada")
	}
	if !hasEvent(evs, "approval.request", nil) {
		t.Errorf("event approval.request tidak ada")
	}
	if !hasEvent(evs, "task.status", func(p map[string]any) bool {
		return p["status"] == tasks.StatusWaitingApproval
	}) {
		t.Errorf("event task.status waiting_approval tidak ada")
	}
}

func TestUnmappedPermissionDenied(t *testing.T) {
	eng, _, projectID, taskID, perms := newTestEngineEnv(t)
	ctx := context.Background()
	if _, err := eng.SetEnabled(ctx, true); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	fakeProbe(t, eng, "v2.0.16")
	eng.pollInterval = 10 * time.Millisecond

	mock := newMockOC(t)
	mock.onCreate = func(s *mockSession) {
		s.onPrompt = func(m *mockOC, s *mockSession) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.permissions = []apiPermission{{ID: "per_web", SessionID: s.id, Action: "webfetch", Resources: []string{"https://example.com"}}}
		}
		s.onReply = func(m *mockOC, s *mockSession, permID, decision, message string) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if decision == "reject" {
				s.outcome = "succeeded"
				s.messages = []apiMessage{{ID: "msg_final", Type: "assistant", Content: []apiContent{{Type: "text", Text: "Akses web ditolak."}}}}
			}
		}
	}
	eng.launch = func(ctx context.Context, workspace string, logger *slog.Logger) (*ocServer, error) {
		return &ocServer{baseURL: mock.server.URL, password: mockPassword}, nil
	}
	events := &eventLog{}
	handle, err := eng.StartTask(ctx, agent.TaskRequest{
		TaskID: taskID, ProjectID: projectID, WorkspacePath: t.TempDir(),
		Instruction: "Ambil data web", PermissionLevel: 2, Emit: events.emit,
	})
	if err != nil {
		t.Fatalf("StartTask: %v", err)
	}
	select {
	case out := <-handle.Done:
		if out.Err != nil {
			t.Fatalf("task error: %v", out.Err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout")
	}
	sess := mock.session("ses_mock1")
	sess.mu.Lock()
	replies := append([]replyRec{}, sess.replies...)
	sess.mu.Unlock()
	if len(replies) != 1 || replies[0].Decision != "reject" || !strings.Contains(replies[0].Message, "tidak terpetakan") {
		t.Fatalf("replies = %+v, want reject (tidak terpetakan)", replies)
	}
	// Tidak boleh ada approval dibuat untuk aksi yang tidak terpetakan.
	if pending, _ := perms.PendingApprovals(ctx, projectID); len(pending) != 0 {
		t.Fatalf("pending approval tidak boleh ada: %+v", pending)
	}
	if !hasEvent(events.snapshot(), "tool.activity", func(p map[string]any) bool {
		return p["tool"] == "opencode.webfetch" && p["status"] == "error" && p["level"] == "UNMAPPED"
	}) {
		t.Fatalf("event tool.activity penolakan tidak ada: %+v", events.snapshot())
	}
}

func TestCancelTaskInterruptsSession(t *testing.T) {
	eng, _, projectID, taskID, _ := newTestEngineEnv(t)
	ctx := context.Background()
	if _, err := eng.SetEnabled(ctx, true); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	fakeProbe(t, eng, "v2.0.16")
	eng.pollInterval = 10 * time.Millisecond
	mock := newMockOC(t)
	mock.onCreate = func(s *mockSession) {
		s.onPrompt = func(m *mockOC, s *mockSession) {}
	}
	eng.launch = func(ctx context.Context, workspace string, logger *slog.Logger) (*ocServer, error) {
		return &ocServer{baseURL: mock.server.URL, password: mockPassword}, nil
	}
	handle, err := eng.StartTask(ctx, agent.TaskRequest{
		TaskID: taskID, ProjectID: projectID, WorkspacePath: t.TempDir(),
		Instruction: "Tugas panjang", PermissionLevel: 2,
	})
	if err != nil {
		t.Fatalf("StartTask: %v", err)
	}
	// Tunggu prompt terkirim.
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if s := mock.session("ses_mock1"); s != nil {
			s.mu.Lock()
			n := len(s.prompts)
			s.mu.Unlock()
			if n > 0 {
				break
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := eng.CancelTask(ctx, taskID); err != nil {
		t.Fatalf("CancelTask: %v", err)
	}
	select {
	case out := <-handle.Done:
		if out.Err == nil || apperr.From(out.Err).Code != apperr.CodeAITaskCancelled {
			t.Fatalf("cancel outcome err = %v, want MF-AI-TASK_CANCELLED", out.Err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timeout menunggu cancel")
	}
}

func TestRecoveryRestartsServerAndResumesSession(t *testing.T) {
	eng, _, projectID, taskID, _ := newTestEngineEnv(t)
	ctx := context.Background()
	if _, err := eng.SetEnabled(ctx, true); err != nil {
		t.Fatalf("SetEnabled: %v", err)
	}
	fakeProbe(t, eng, "v2.0.16")
	eng.pollInterval = 10 * time.Millisecond

	// Server pertama: prompt gagal 500 → adapter harus restart & memulihkan sesi.
	first := newMockOC(t)
	first.onCreate = func(s *mockSession) { s.broken = true }
	second := newMockOC(t)
	second.onCreate = func(s *mockSession) {
		s.onPrompt = func(m *mockOC, s *mockSession) {
			s.mu.Lock()
			defer s.mu.Unlock()
			s.messages = []apiMessage{{ID: "msg_r", Type: "assistant", Content: []apiContent{{Type: "text", Text: "Dipulihkan & selesai."}}}}
			s.outcome = "succeeded"
		}
	}
	var launchMu sync.Mutex
	launches := 0
	eng.launch = func(ctx context.Context, workspace string, logger *slog.Logger) (*ocServer, error) {
		launchMu.Lock()
		defer launchMu.Unlock()
		launches++
		if launches == 1 {
			return &ocServer{baseURL: first.server.URL, password: mockPassword}, nil
		}
		return &ocServer{baseURL: second.server.URL, password: mockPassword}, nil
	}
	events := &eventLog{}
	handle, err := eng.StartTask(ctx, agent.TaskRequest{
		TaskID: taskID, ProjectID: projectID, WorkspacePath: t.TempDir(),
		Instruction: "Selesaikan tugas", PermissionLevel: 2, Emit: events.emit,
	})
	if err != nil {
		t.Fatalf("StartTask: %v", err)
	}
	select {
	case out := <-handle.Done:
		if out.Err != nil {
			t.Fatalf("task error setelah recovery: %v", out.Err)
		}
		if !strings.Contains(out.Result.Summary, "Dipulihkan & selesai.") {
			t.Fatalf("summary = %q", out.Result.Summary)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("timeout menunggu recovery")
	}
	launchMu.Lock()
	gotLaunches := launches
	launchMu.Unlock()
	if gotLaunches != 2 {
		t.Fatalf("launch count = %d, want 2 (restart server)", gotLaunches)
	}
	// Sesi lama tidak ada di server kedua → sesi baru dibuat & prompt pemulihan dikirim.
	var foundPrompt string
	second.mu.Lock()
	for _, s := range second.sessions {
		s.mu.Lock()
		if len(s.prompts) > 0 {
			foundPrompt = s.prompts[0]
		}
		s.mu.Unlock()
	}
	second.mu.Unlock()
	if !strings.Contains(foundPrompt, "dipulihkan") || !strings.Contains(foundPrompt, "Selesaikan tugas") {
		t.Fatalf("prompt pemulihan = %q", foundPrompt)
	}
	if !hasEvent(events.snapshot(), "task.log", func(p map[string]any) bool {
		msg, _ := p["message"].(string)
		return strings.Contains(msg, "memulihkan sesi OpenCode")
	}) {
		t.Fatalf("event log pemulihan tidak ada")
	}
}

// TestRealOpenCodeContract adalah test integrasi terhadap binary OpenCode
// nyata (skip otomatis bila tidak ada). Hanya memverifikasi kontrak yang
// tidak memanggil model LLM: start server, Basic auth, buat sesi, baca sesi/
// pesan/permission/diff, hapus sesi — tanpa prompt ke provider.
func TestRealOpenCodeContract(t *testing.T) {
	bin, err := exec.LookPath("opencode")
	if err != nil {
		t.Skip("binary opencode tidak tersedia; test integrasi dilewati")
	}
	ctx := context.Background()
	versionOut, err := defaultRunVersion(ctx, bin)
	if err != nil {
		t.Fatalf("opencode --version: %v", err)
	}
	m := versionRe.FindStringSubmatch(versionOut)
	if m == nil {
		t.Fatalf("versi OpenCode tidak dapat diparse: %q", versionOut)
	}
	version := "v" + m[1]
	major, ok := parseMajor(version)
	if !ok || major != RequiredMajor {
		t.Skipf("versi OpenCode terpasang %s bukan major v%d yang didukung", version, RequiredMajor)
	}
	workspace := t.TempDir()
	srv, err := launchOpenCodeServer(ctx, workspace, nil)
	if err != nil {
		t.Fatalf("launchOpenCodeServer: %v", err)
	}
	defer srv.stop()
	if !strings.HasPrefix(srv.baseURL, "http://127.0.0.1:") {
		t.Fatalf("baseURL server = %q", srv.baseURL)
	}
	client := newAPIClient(srv.baseURL, srv.password)
	sess, err := client.createSession(ctx, "MyFlow contract test", workspace)
	if err != nil {
		t.Fatalf("createSession: %v", err)
	}
	if !strings.HasPrefix(sess.ID, "ses_") {
		t.Fatalf("session id = %q", sess.ID)
	}
	got, err := client.getSession(ctx, sess.ID)
	if err != nil || got.ID != sess.ID {
		t.Fatalf("getSession = %+v, %v", got, err)
	}
	if msgs, err := client.listMessages(ctx, sess.ID); err != nil || len(msgs) != 0 {
		t.Fatalf("listMessages = %d, %v", len(msgs), err)
	}
	if perms, err := client.listPermissions(ctx, sess.ID); err != nil || len(perms) != 0 {
		t.Fatalf("listPermissions = %d, %v", len(perms), err)
	}
	if diffs, err := client.sessionDiff(ctx, sess.ID); err != nil || len(diffs) != 0 {
		t.Fatalf("sessionDiff = %d, %v", len(diffs), err)
	}
	if err := client.deleteSession(ctx, sess.ID); err != nil {
		t.Fatalf("deleteSession: %v", err)
	}
	if _, err := client.getSession(ctx, sess.ID); err == nil {
		t.Fatal("sesi masih ada setelah dihapus")
	}
}
