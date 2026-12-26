package convert

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	"myflow/internal/projects"
	"myflow/internal/uiux"
)

type mockAI struct {
	mu      sync.Mutex
	replies []string
	hits    int
	bodies  []string
	delay   time.Duration
}

func (m *mockAI) setReplies(replies ...string) {
	m.mu.Lock()
	m.replies = replies
	m.hits = 0
	m.bodies = nil
	m.mu.Unlock()
}

func (m *mockAI) allBodies() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.bodies))
	copy(out, m.bodies)
	return out
}

func (m *mockAI) start(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var raw json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&raw)
		m.mu.Lock()
		idx := m.hits
		m.hits++
		m.bodies = append(m.bodies, string(raw))
		reply := ""
		if len(m.replies) > 0 {
			if idx >= len(m.replies) {
				idx = len(m.replies) - 1
			}
			reply = m.replies[idx]
		}
		delay := m.delay
		m.mu.Unlock()
		if delay > 0 {
			time.Sleep(delay)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunk, _ := json.Marshal(map[string]any{
			"model": "mock-model",
			"choices": []any{map[string]any{
				"delta": map[string]any{"content": reply}, "finish_reason": "",
			}},
		})
		fmt.Fprintf(w, "data: %s\n\n", chunk)
		fmt.Fprint(w, `data: {"model":"mock-model","choices":[{"delta":{},"finish_reason":"stop"}]}`+"\n\n")
		fmt.Fprint(w, `data: {"model":"mock-model","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":50,"total_tokens":150}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv
}

func validAIReplies() []string {
	return []string{
		`{"whatToBuild":"Aplikasi contoh","problem":"Masalah","solution":"Solusi","expectedOutcome":"Hasil","description":"Deskripsi","targetUsers":"Pengguna","businessObjectives":"Tujuan","scope":"Lingkup","outOfScope":"Luar","constraints":"Batasan","assumptions":"Asumsi","risks":"Risiko","pointers":[{"path":"src/main.ts","lineStart":1,"lineEnd":1,"symbol":"main","note":"titik masuk"}]}`,
		`{"decisions":[{"key":"pakai-typescript","code":"ADR-001","title":"Pakai TypeScript","description":"Bahasa utama","rationale":"Ditemukan di kode","alternatives":["JavaScript"]}],"pointers":[{"path":"src/main.ts","lineStart":1,"lineEnd":1,"note":"ADR-001"}]}`,
		`{"summary":"Struktur proyek","entries":[{"path":"src","type":"folder","description":"kode sumber"}],"modules":[{"key":"app","name":"Aplikasi","folder":"src","responsibility":"logika","description":"modul utama","dependsOn":[]}],"pointers":[{"path":"src/main.ts","lineStart":1,"lineEnd":1}]}`,
		`{"title":"Diagram Database","source":"erDiagram\n  USERS ||--o{ ORDERS : membuat","notes":"Dua tabel","pointers":[{"path":"src/main.ts","lineStart":1,"lineEnd":1}]}`,
		`{"tokens":[],"components":[],"pointers":[]}`,
		`{"pages":[]}`,
		`{"endpoints":[],"schemas":[]}`,
	}
}

type analysisTestEnv struct {
	t          *testing.T
	d          *db.DB
	svc        *Service
	projSvc    *projects.Service
	ctx        context.Context
	ai         *fakeAIStatus
	mockAI     *mockAI
	aiSvc      *ai.Service
	ideaSvc    *idea.Service
	archSvc    *architecture.Service
	designSvc  *design.Service
	uiuxSvc    *uiux.Service
	backendSvc *backend.Service
}

func newAnalysisTestEnv(t *testing.T, configured bool) *analysisTestEnv {
	t.Helper()
	d := dbtest.OpenTemp(t)
	paths := config.FromRoot(filepath.Join(t.TempDir(), "MyFlowData"))
	if err := paths.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	ctx := context.Background()
	projSvc := projects.New(d, paths, nil)
	if err := projSvc.EnsureTemplates(ctx); err != nil {
		t.Fatalf("EnsureTemplates: %v", err)
	}
	ideaSvc := idea.New(d, nil)
	archSvc := architecture.New(d, nil)
	designSvc := design.New(d, nil)
	uiuxSvc := uiux.New(d, nil)
	backendSvc := backend.New(d, nil)
	aiSvc := ai.New(d, nil)
	compiler := aicontext.New(d, nil)
	perms := permissions.New(d, nil)
	mgr := tasks.New(d, nil, compiler, aiSvc)
	mgr.SetPermissions(perms)
	aiStatus := &fakeAIStatus{configured: configured}
	mock := &mockAI{replies: validAIReplies()}
	svc := New(Deps{
		DB: d, Projects: projSvc, Tasks: mgr, AIStatus: aiStatus,
		Idea: ideaSvc, Arch: archSvc, Design: designSvc, UIUX: uiuxSvc, Backend: backendSvc,
	})
	env := &analysisTestEnv{
		t: t, d: d, svc: svc, projSvc: projSvc, ctx: ctx, ai: aiStatus, mockAI: mock,
		aiSvc: aiSvc, ideaSvc: ideaSvc, archSvc: archSvc, designSvc: designSvc,
		uiuxSvc: uiuxSvc, backendSvc: backendSvc,
	}
	if configured {
		srv := mock.start(t)
		tpl, err := projSvc.Create(ctx, projects.ProjectInput{Name: "Template AI", TemplateKey: "blank", FolderMode: "none"})
		if err != nil {
			t.Fatalf("Create template: %v", err)
		}
		prov, err := aiSvc.CreateProvider(ctx, ai.ProviderInput{Kind: "openai_compatible", Name: "Mock", BaseURL: srv.URL})
		if err != nil {
			t.Fatalf("CreateProvider: %v", err)
		}
		model, err := aiSvc.CreateModel(ctx, ai.ModelInput{
			ProviderID: prov.ID, ModelID: "mock-model", DisplayName: "Mock", ContextBudget: 8000,
			MaxOutputTokens: 2048, SupportsJSONSchema: true,
		})
		if err != nil {
			t.Fatalf("CreateModel: %v", err)
		}
		if err := aiSvc.SetProjectDefaultModel(ctx, tpl.Project.ID, model.ID); err != nil {
			t.Fatalf("SetProjectDefaultModel: %v", err)
		}
	}
	return env
}

func newSourceFolder(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "lama")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	for rel, content := range map[string]string{
		"src/main.ts": `console.log("hello dari kode")`,
		"README.md":   "# Proyek Lama\nAplikasi contoh.",
		".env":        "SECRET=rahasia-sekali",
	} {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	return dir
}

func waitConv(t *testing.T, env *analysisTestEnv, projectID string, cond func(Conversion) bool) Conversion {
	t.Helper()
	var last Conversion
	waitFor(t, "kondisi konversi", func() bool {
		c, err := env.svc.Get(env.ctx, projectID)
		if err != nil {
			return false
		}
		last = c
		return cond(c)
	})
	return last
}

func isTerminalStatus(status string) bool {
	switch status {
	case StatusCompleted, StatusPartial, StatusFailed, StatusCancelled, StatusReady:
		return true
	}
	return false
}

func TestStartConfiguredRunsIdeaAndArch(t *testing.T) {
	env := newAnalysisTestEnv(t, true)
	src := newSourceFolder(t)

	res, err := env.svc.Start(env.ctx, StartInput{SourceKind: SourceExisting, Name: "Proyek Lama", SourcePath: src})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	conv := waitConv(t, env, res.Project.ID, func(c Conversion) bool {
		return c.Status == StatusPartial || c.Status == StatusCompleted
	})
	steps := map[string]Step{}
	for _, st := range conv.Steps {
		steps[st.Step] = st
	}
	if steps[StepIdea].Status != StepDone {
		t.Fatalf("idea step = %+v, want done", steps[StepIdea])
	}
	for _, s := range []string{StepArchDecisions, StepArchStructure, StepArchDB} {
		if steps[s].Status != StepDone || steps[s].Summary["updated"] != true {
			t.Fatalf("step %s = %+v, want done updated", s, steps[s])
		}
	}
	ideaDoc, err := env.ideaSvc.GetIdea(env.ctx, res.Project.ID)
	if err != nil {
		t.Fatalf("GetIdea: %v", err)
	}
	if ideaDoc.WhatToBuild != "Aplikasi contoh" {
		t.Fatalf("WhatToBuild = %q", ideaDoc.WhatToBuild)
	}
	decDoc, err := env.archSvc.GetDocument(env.ctx, res.Project.ID, architecture.DocTabDecisions)
	if err != nil {
		t.Fatalf("GetDocument: %v", err)
	}
	if decDoc.Status != architecture.DocStatusDraft || !strings.Contains(string(decDoc.Content), "pakai-typescript") {
		t.Fatalf("dokumen keputusan = %+v", decDoc)
	}
	ptrs, err := env.svc.PointersList(env.ctx, res.Project.ID, ModuleIdea)
	if err != nil || len(ptrs) == 0 {
		t.Fatalf("pointer idea = %+v, err=%v", ptrs, err)
	}
	if ptrs[0].RelPath != "src/main.ts" || ptrs[0].EntityType != "project_idea" || ptrs[0].EntityID == "" {
		t.Fatalf("pointer idea = %+v", ptrs[0])
	}
	archPtrs, err := env.svc.PointersList(env.ctx, res.Project.ID, ModuleArchitecture)
	if err != nil || len(archPtrs) != 3 {
		t.Fatalf("pointer arsitektur = %d, err=%v; want 3 (satu per dokumen)", len(archPtrs), err)
	}

	// Prompt berisi digest kode, tanpa file rahasia.
	bodies := env.mockAI.allBodies()
	if len(bodies) == 0 {
		t.Fatal("mock AI tidak dipanggil")
	}
	joined := strings.Join(bodies, "\n")
	if !strings.Contains(joined, "src/main.ts") || !strings.Contains(joined, "hello dari kode") {
		t.Fatal("prompt tidak memuat digest kode")
	}
	if idx := strings.Index(joined, "rahasia-sekali"); idx >= 0 {
		t.Fatalf("prompt memuat isi .env: ...%s...", joined[max(0, idx-200):min(len(joined), idx+100)])
	}
	if idx := strings.Index(joined, ".env"); idx >= 0 {
		t.Fatalf("prompt memuat .env: ...%s...", joined[max(0, idx-200):min(len(joined), idx+100)])
	}
}

func TestAnalysisKeepsUserIdeaOnRerun(t *testing.T) {
	env := newAnalysisTestEnv(t, true)
	src := newSourceFolder(t)
	res, err := env.svc.Start(env.ctx, StartInput{SourceKind: SourceExisting, Name: "Proyek Lama", SourcePath: src})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitConv(t, env, res.Project.ID, func(c Conversion) bool { return isTerminalStatus(c.Status) && c.Status != StatusReady })

	cur, err := env.ideaSvc.GetIdea(env.ctx, res.Project.ID)
	if err != nil {
		t.Fatalf("GetIdea: %v", err)
	}
	input := idea.IdeaInput{
		WhatToBuild: "manual pengguna", Problem: cur.Problem, Solution: cur.Solution,
		ExpectedOutcome: cur.ExpectedOutcome, Description: cur.Description, TargetUsers: cur.TargetUsers,
		BusinessObjectives: cur.BusinessObjectives, Scope: cur.Scope, OutOfScope: cur.OutOfScope,
		Constraints: cur.Constraints, Assumptions: cur.Assumptions, Risks: cur.Risks,
	}
	if _, err := env.ideaSvc.SaveIdea(env.ctx, res.Project.ID, input); err != nil {
		t.Fatalf("SaveIdea: %v", err)
	}

	env.mockAI.setReplies(validAIReplies()...)
	if _, err := env.svc.StartAnalysis(env.ctx, res.Project.ID); err != nil {
		t.Fatalf("StartAnalysis: %v", err)
	}
	conv := waitConv(t, env, res.Project.ID, func(c Conversion) bool {
		if !isTerminalStatus(c.Status) || c.Status == StatusReady || c.Status == StatusAnalyzing {
			return false
		}
		for _, st := range c.Steps {
			if st.Step == StepIdea {
				return st.Status == StepDone && st.StartedAt != ""
			}
		}
		return false
	})
	_ = conv
	got, err := env.ideaSvc.GetIdea(env.ctx, res.Project.ID)
	if err != nil {
		t.Fatalf("GetIdea: %v", err)
	}
	if got.WhatToBuild != "manual pengguna" {
		t.Fatalf("WhatToBuild tertimpa analisis ulang: %q", got.WhatToBuild)
	}
	if got.Problem != "Masalah" {
		t.Fatalf("field lain tidak terisi: %q", got.Problem)
	}
}

func TestRetryStepArchOnly(t *testing.T) {
	env := newAnalysisTestEnv(t, true)
	src := newSourceFolder(t)
	bad := `{"decisions":[{"key":"BAD KEY"}]}`
	replies := validAIReplies()
	// idea valid; arch_decisions invalid 3 attempt (retry validator 2x); sisanya valid.
	env.mockAI.setReplies(replies[0], bad, bad, bad, replies[2], replies[3], replies[4], replies[5], replies[6])

	res, err := env.svc.Start(env.ctx, StartInput{SourceKind: SourceExisting, Name: "Proyek Lama", SourcePath: src})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	conv := waitConv(t, env, res.Project.ID, func(c Conversion) bool {
		return c.Status == StatusPartial || c.Status == StatusCompleted
	})
	stepStatus := func(c Conversion, step string) Step {
		for _, st := range c.Steps {
			if st.Step == step {
				return st
			}
		}
		return Step{}
	}
	if st := stepStatus(conv, StepArchDecisions); st.Status != StepFailed || st.ErrorCode == "" {
		t.Fatalf("arch_decisions = %+v, want failed", st)
	}
	if st := stepStatus(conv, StepIdea); st.Status != StepDone {
		t.Fatalf("idea = %+v, want done", st)
	}

	env.mockAI.setReplies(validAIReplies()[1])
	if _, err := env.svc.RetryStep(env.ctx, res.Project.ID, StepArchDecisions); err != nil {
		t.Fatalf("RetryStep: %v", err)
	}
	after := waitConv(t, env, res.Project.ID, func(c Conversion) bool {
		st := stepStatus(c, StepArchDecisions)
		return st.Status == StepDone && st.FinishedAt != ""
	})
	if st := stepStatus(after, StepArchDecisions); st.Status != StepDone {
		t.Fatalf("arch_decisions setelah retry = %+v", st)
	}
	decDoc, err := env.archSvc.GetDocument(env.ctx, res.Project.ID, architecture.DocTabDecisions)
	if err != nil || !strings.Contains(string(decDoc.Content), "pakai-typescript") {
		t.Fatalf("dokumen keputusan setelah retry = %+v, err=%v", decDoc, err)
	}
}

func TestCancelAnalysis(t *testing.T) {
	env := newAnalysisTestEnv(t, true)
	src := newSourceFolder(t)
	env.mockAI.mu.Lock()
	env.mockAI.delay = 300 * time.Millisecond
	env.mockAI.mu.Unlock()

	res, err := env.svc.Start(env.ctx, StartInput{SourceKind: SourceExisting, Name: "Proyek Lama", SourcePath: src})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitConv(t, env, res.Project.ID, func(c Conversion) bool { return c.Status == StatusAnalyzing })
	conv, err := env.svc.Cancel(env.ctx, res.Project.ID)
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if conv.Status != StatusCancelled {
		t.Fatalf("status setelah cancel = %q, want cancelled", conv.Status)
	}
	for _, st := range conv.Steps {
		if st.Status == StepRunning {
			t.Errorf("langkah %s masih running setelah cancel", st.Step)
		}
	}
	// Idempoten saat tidak ada run.
	if conv2, err := env.svc.Cancel(env.ctx, res.Project.ID); err != nil || conv2.Status != StatusCancelled {
		t.Fatalf("Cancel kedua = %+v, err=%v", conv2, err)
	}
}

func TestRecoverInterrupted(t *testing.T) {
	env := newAnalysisTestEnv(t, true)
	dir := filepath.Join(t.TempDir(), "src")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatalf("mkdir src: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "main.ts"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	detail, err := env.projSvc.Create(env.ctx, projects.ProjectInput{Name: "Crash", TemplateKey: "blank", FolderMode: "connect", FolderPath: dir})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	env.svc.copyDefaultModel(env.ctx, detail.Project.ID)
	if _, err := env.projSvc.ScanFolder(env.ctx, detail.Project.ID); err != nil {
		t.Fatalf("ScanFolder: %v", err)
	}
	conv, err := env.svc.newConversion(env.ctx, detail.Project.ID, StartInput{SourceKind: SourceExisting}, dir)
	if err != nil {
		t.Fatalf("newConversion: %v", err)
	}
	if err := env.svc.setStep(env.ctx, conv.ID, StepWorkspace, StepDone, map[string]any{"files": 1}, "", ""); err != nil {
		t.Fatalf("setStep workspace: %v", err)
	}
	if err := env.svc.setStep(env.ctx, conv.ID, StepStack, StepDone, map[string]any{}, "", ""); err != nil {
		t.Fatalf("setStep stack: %v", err)
	}
	if err := env.svc.setStep(env.ctx, conv.ID, StepIdea, StepRunning, nil, "", ""); err != nil {
		t.Fatalf("setStep idea: %v", err)
	}
	if err := env.svc.setConversionStatus(env.ctx, conv.ID, StatusAnalyzing); err != nil {
		t.Fatalf("setConversionStatus: %v", err)
	}

	n, err := env.svc.RecoverInterrupted(env.ctx)
	if err != nil || n != 1 {
		t.Fatalf("RecoverInterrupted = %d, %v; want 1", n, err)
	}
	loaded, err := env.svc.Get(env.ctx, detail.Project.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if loaded.Status != StatusFailed {
		t.Fatalf("status = %q, want failed", loaded.Status)
	}
	ideaStep := Step{}
	for _, st := range loaded.Steps {
		if st.Step == StepIdea {
			ideaStep = st
		}
	}
	if ideaStep.Status != StepFailed || ideaStep.ErrorCode != apperr.CodeAITaskPanic {
		t.Fatalf("step idea = %+v, want failed MF-AI-TASK_PANIC", ideaStep)
	}
	// Bisa diulang dan berhasil.
	env.mockAI.setReplies(validAIReplies()...)
	if _, err := env.svc.RetryStep(env.ctx, detail.Project.ID, StepIdea); err != nil {
		t.Fatalf("RetryStep idea: %v", err)
	}
	waitConv(t, env, detail.Project.ID, func(c Conversion) bool {
		for _, st := range c.Steps {
			if st.Step == StepIdea {
				return st.Status == StepDone
			}
		}
		return false
	})
}

func TestStartAnalysisRequiresAIAndNotBusy(t *testing.T) {
	// Tanpa AI.
	env := newAnalysisTestEnv(t, false)
	src := newSourceFolder(t)
	res, err := env.svc.Start(env.ctx, StartInput{SourceKind: SourceExisting, Name: "Proyek Lama", SourcePath: src})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitConv(t, env, res.Project.ID, func(c Conversion) bool { return c.Status == StatusReady })
	if _, err := env.svc.StartAnalysis(env.ctx, res.Project.ID); err == nil {
		t.Fatal("StartAnalysis tanpa AI harus error")
	} else {
		requireAppCode(t, err, apperr.CodeAIConfig)
	}

	// Busy.
	env2 := newAnalysisTestEnv(t, true)
	env2.mockAI.mu.Lock()
	env2.mockAI.delay = 300 * time.Millisecond
	env2.mockAI.mu.Unlock()
	src2 := newSourceFolder(t)
	res2, err := env2.svc.Start(env2.ctx, StartInput{SourceKind: SourceExisting, Name: "Sibuk", SourcePath: src2})
	if err != nil {
		t.Fatalf("Start2: %v", err)
	}
	waitConv(t, env2, res2.Project.ID, func(c Conversion) bool { return c.Status == StatusAnalyzing })
	if _, err := env2.svc.RetryStep(env2.ctx, res2.Project.ID, StepIdea); err == nil {
		t.Fatal("RetryStep saat busy harus error")
	} else {
		ae := requireAppCode(t, err, apperr.CodeValInvalid)
		if ae.Details["reason"] != "busy" {
			t.Fatalf("details = %+v, want reason busy", ae.Details)
		}
	}
	if _, err := env2.svc.StartAnalysis(env2.ctx, res2.Project.ID); err == nil {
		t.Fatal("StartAnalysis saat busy harus error")
	} else {
		ae := requireAppCode(t, err, apperr.CodeValInvalid)
		if ae.Details["reason"] != "busy" {
			t.Fatalf("details = %+v, want reason busy", ae.Details)
		}
	}
	_, _ = env2.svc.Cancel(env2.ctx, res2.Project.ID)
}
