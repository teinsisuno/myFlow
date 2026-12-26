package features

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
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
	"myflow/internal/audit"
	"myflow/internal/backend"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
	"myflow/internal/debugx"
	"myflow/internal/design"
	"myflow/internal/idea"
	"myflow/internal/uiux"
)

const testProjectID = "proj-ai"

type testEnv struct {
	t        *testing.T
	d        *db.DB
	aiSvc    *ai.Service
	idea     *idea.Service
	arch     *architecture.Service
	design   *design.Service
	uiux     *uiux.Service
	backend  *backend.Service
	debugx   *debugx.Service
	mgr      *tasks.Manager
	svc      *Service
	project  string
	otherPro string
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	now := db.NowUTC()
	for _, pid := range []string{testProjectID, "proj-other"} {
		name := "Proyek AI"
		if pid == "proj-other" {
			name = "Proyek Lain"
		}
		if _, err := d.ExecContext(ctx,
			`INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES (?, ?, '', 'active', ?, ?)`,
			pid, name, now, now); err != nil {
			t.Fatalf("seed project: %v", err)
		}
	}
	aiSvc := ai.New(d, nil)
	ideaSvc := idea.New(d, nil)
	archSvc := architecture.New(d, nil)
	designSvc := design.New(d, nil)
	uiuxSvc := uiux.New(d, nil)
	debugxSvc := debugx.New(d, nil)
	backendSvc := backend.New(d, nil)
	backendSvc.SetDebugSink(debugxSvc)
	compiler := aicontext.New(d, nil)
	perms := permissions.New(d, nil)
	mgr := tasks.New(d, nil, compiler, aiSvc)
	mgr.SetPermissions(perms)
	mgr.SetDebugSink(debugxSvc)
	svc := New(d, nil, aiSvc, mgr, ideaSvc, archSvc, designSvc, uiuxSvc, backendSvc, debugxSvc)
	return &testEnv{
		t: t, d: d, aiSvc: aiSvc, idea: ideaSvc, arch: archSvc, design: designSvc,
		uiux: uiuxSvc, backend: backendSvc, debugx: debugxSvc, mgr: mgr, svc: svc,
		project: testProjectID, otherPro: "proj-other",
	}
}

func (e *testEnv) configure(t *testing.T, baseURL string) (ai.Provider, ai.Model) {
	t.Helper()
	ctx := context.Background()
	prov, err := e.aiSvc.CreateProvider(ctx, ai.ProviderInput{
		Kind: "openai_compatible", Name: "Mock Provider", BaseURL: baseURL,
	})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	model, err := e.aiSvc.CreateModel(ctx, ai.ModelInput{
		ProviderID: prov.ID, ModelID: "mock-model", DisplayName: "Mock Model",
		ContextBudget: 4000, MaxOutputTokens: 512, SupportsJSONSchema: true,
		Cost: map[string]any{"input_per_1m": 2.0, "output_per_1m": 8.0},
	})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	if err := e.aiSvc.SetProjectDefaultModel(ctx, e.project, model.ID); err != nil {
		t.Fatalf("SetProjectDefaultModel: %v", err)
	}
	return prov, model
}

// --- Mock provider HTTP server (OpenAI-compatible SSE) ---

type mockProvider struct {
	mu      sync.Mutex
	replies []string
	hits    int
	bodies  []map[string]any
}

func (m *mockProvider) start(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		m.mu.Lock()
		idx := m.hits
		m.hits++
		m.bodies = append(m.bodies, body)
		reply := ""
		if len(m.replies) > 0 {
			if idx >= len(m.replies) {
				idx = len(m.replies) - 1
			}
			reply = m.replies[idx]
		}
		m.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		chunks := []string{reply}
		if len(reply) > 2 {
			mid := len(reply) / 2
			chunks = []string{reply[:mid], reply[mid:]}
		}
		for _, chunkText := range chunks {
			if chunkText == "" {
				continue
			}
			chunk, _ := json.Marshal(map[string]any{
				"model": "mock-model",
				"choices": []any{map[string]any{
					"delta": map[string]any{"content": chunkText}, "finish_reason": "",
				}},
			})
			fmt.Fprintf(w, "data: %s\n\n", chunk)
		}
		fmt.Fprint(w, `data: {"model":"mock-model","choices":[{"delta":{},"finish_reason":"stop"}]}`+"\n\n")
		fmt.Fprint(w, `data: {"model":"mock-model","choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":500,"total_tokens":1500}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv
}

func hasCode(err error, code string) bool {
	if err == nil {
		return false
	}
	return apperr.From(err).Code == code
}

func countRows(t *testing.T, d *db.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := d.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return n
}

func TestStatusAndUnconfiguredError(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()

	st, err := e.svc.Status(ctx, e.project)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Configured || st.Reason != ReasonNoProvider {
		t.Fatalf("status awal = %+v, want unconfigured no_provider", st)
	}
	if _, err := e.svc.IdeaAiGenerate(ctx, e.project, IdeaAiRequest{Action: IdeaActionAnalyze}); !hasCode(err, apperr.CodeAIConfig) {
		t.Fatalf("IdeaAiGenerate tanpa provider = %v, want MF-AI-CONFIG", err)
	}
	if _, err := e.svc.ChatSend(ctx, e.project, "halo"); !hasCode(err, apperr.CodeAIConfig) {
		t.Fatalf("ChatSend tanpa provider = %v, want MF-AI-CONFIG", err)
	}
	// Pesan pengguna tidak tersimpan saat AI belum dikonfigurasi.
	if n := countRows(t, e.d, `SELECT COUNT(*) FROM architecture_chats WHERE project_id = ?`, e.project); n != 0 {
		t.Fatalf("chat rows = %d, want 0", n)
	}

	prov, err := e.aiSvc.CreateProvider(ctx, ai.ProviderInput{Kind: "openai_compatible", Name: "Mock", BaseURL: "http://127.0.0.1:1"})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	st, _ = e.svc.Status(ctx, e.project)
	if st.Configured || st.Reason != ReasonNoModel {
		t.Fatalf("status tanpa model = %+v", st)
	}
	model, err := e.aiSvc.CreateModel(ctx, ai.ModelInput{ProviderID: prov.ID, ModelID: "m1", ContextBudget: 4000})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	st, _ = e.svc.Status(ctx, e.project)
	if st.Configured || st.Reason != ReasonNoDefaultModel {
		t.Fatalf("status tanpa default = %+v", st)
	}
	if err := e.aiSvc.SetProjectDefaultModel(ctx, e.project, model.ID); err != nil {
		t.Fatalf("SetProjectDefaultModel: %v", err)
	}
	st, _ = e.svc.Status(ctx, e.project)
	if !st.Configured || st.Reason != "" || st.DefaultModel == nil || st.DefaultModel.ID != model.ID {
		t.Fatalf("status lengkap = %+v", st)
	}
}

func TestIdeaGenerateCreatesDraftOnlyAndInsight(t *testing.T) {
	e := newTestEnv(t)
	mock := &mockProvider{replies: []string{
		`{"requirements":[{"title":"Login pengguna","description":"Pengguna dapat masuk","kind":"functional","priority":"high"}],` +
			`"user_stories":[{"title":"Masuk","as_a":"Pengguna","i_want":"masuk dengan email","so_that":"mengakses dasbor","priority":"high"}],` +
			`"acceptance_criteria":[{"given":"pengguna terdaftar","when":"mengirim kredensial valid","then":"masuk ke dasbor"}],` +
			`"missing":[{"area":"Lupa password","description":"Alur reset belum ada","suggestion":"Tambahkan reset via email"}],` +
			`"risks":[{"title":"Brute force","description":"Belum ada rate limit","mitigation":"Batasi percobaan"}]}`,
		`{"document":"# Dokumen Requirement\n\n## Ringkasan\nAplikasi login."}`,
	}}
	srv := mock.start(t)
	e.configure(t, srv.URL)
	ctx := context.Background()

	gr, err := e.svc.IdeaAiGenerate(ctx, e.project, IdeaAiRequest{Action: IdeaActionAnalyze})
	if err != nil {
		t.Fatalf("IdeaAiGenerate: %v", err)
	}
	if !gr.Valid || gr.TaskID == "" || len(gr.Proposals) != 1 {
		t.Fatalf("result = %+v", gr)
	}
	// Draft resmi tersimpan dengan source ai status draft (tidak pernah auto-approved).
	reqs, err := e.idea.RequirementsList(ctx, e.project, "", "")
	if err != nil || len(reqs) != 1 {
		t.Fatalf("requirements = %+v, %v", reqs, err)
	}
	if reqs[0].Source != "ai" || reqs[0].Status != "draft" || reqs[0].Title != "Login pengguna" {
		t.Fatalf("requirement = %+v, want source ai status draft", reqs[0])
	}
	stories, _ := e.idea.UserStoriesList(ctx, e.project)
	if len(stories) != 1 || stories[0].Source != "ai" || stories[0].Status != "draft" {
		t.Fatalf("stories = %+v", stories)
	}
	criteria, _ := e.idea.AcceptanceCriteriaList(ctx, e.project)
	if len(criteria) != 1 || criteria[0].Source != "ai" || criteria[0].Status != "draft" {
		t.Fatalf("criteria = %+v", criteria)
	}
	// Temuan (missing/risks) jadi usulan pending.
	prop := gr.Proposals[0]
	if prop.Type != TypeIdeaInsight || prop.Status != ProposalPending || prop.SourceRef != IdeaActionAnalyze {
		t.Fatalf("proposal = %+v", prop)
	}
	missing := asMapSlice(prop.Payload["missing"])
	risks := asMapSlice(prop.Payload["risks"])
	if len(missing) != 1 || len(risks) != 1 {
		t.Fatalf("payload usulan = %+v", prop.Payload)
	}

	// Task & usage tercatat (Activity Panel).
	tl, err := e.mgr.ListTasks(ctx, e.project, tasks.TaskFilter{})
	if err != nil || len(tl) != 1 || tl[0].Engine != tasks.EngineAssistant || tl[0].Status != tasks.StatusCompleted || tl[0].TaskType != "idea_analyze" {
		t.Fatalf("tasks = %+v, %v", tl, err)
	}
	if usage, _ := e.mgr.UsageSummary(ctx, e.project); usage.TotalRequests != 1 || usage.TotalTokens != 1500 {
		t.Fatalf("usage = %+v", usage)
	}

	// Setujui usulan insight → approved (tanpa mengubah data resmi).
	approved, err := e.svc.ApproveProposal(ctx, e.project, prop.ID, nil, "catat")
	if err != nil {
		t.Fatalf("ApproveProposal: %v", err)
	}
	if approved.Status != ProposalApproved || approved.DecidedAt == "" || approved.DecidedNote != "catat" {
		t.Fatalf("approved = %+v", approved)
	}
	// Requirement tetap draft sampai pengguna menyetujui item.
	reqs, _ = e.idea.RequirementsList(ctx, e.project, "", "")
	if reqs[0].Status != "draft" {
		t.Fatalf("requirement berubah otomatis: %+v", reqs[0])
	}

	// Generate Requirement Document → preview markdown pada usulan.
	gr2, err := e.svc.IdeaAiGenerate(ctx, e.project, IdeaAiRequest{Action: IdeaActionDocument})
	if err != nil {
		t.Fatalf("IdeaAiGenerate document: %v", err)
	}
	if !gr2.Valid || len(gr2.Proposals) != 1 || !strings.Contains(asString(gr2.Proposals[0].Payload, "document"), "# Dokumen Requirement") {
		t.Fatalf("document result = %+v", gr2)
	}

	// Output invalid → tidak ada draft/usulan baru, raw + errors dikembalikan, task failed.
	beforeReqs := countRows(t, e.d, `SELECT COUNT(*) FROM requirements WHERE project_id = ?`, e.project)
	beforeProps := countRows(t, e.d, `SELECT COUNT(*) FROM ai_proposals WHERE project_id = ?`, e.project)
	mock.mu.Lock()
	mock.hits = 0
	mock.replies = []string{`{"requirements":[{"title":""}]}`}
	mock.mu.Unlock()
	gr3, err := e.svc.IdeaAiGenerate(ctx, e.project, IdeaAiRequest{Action: IdeaActionStories})
	if err != nil {
		t.Fatalf("IdeaAiGenerate invalid: %v", err)
	}
	if gr3.Valid || gr3.Raw == "" || len(gr3.Errors) == 0 || len(gr3.Proposals) != 0 || gr3.Attempts != 3 {
		t.Fatalf("invalid result = %+v", gr3)
	}
	if got := countRows(t, e.d, `SELECT COUNT(*) FROM requirements WHERE project_id = ?`, e.project); got != beforeReqs {
		t.Fatalf("output invalid menambah requirement: %d → %d", beforeReqs, got)
	}
	if got := countRows(t, e.d, `SELECT COUNT(*) FROM ai_proposals WHERE project_id = ?`, e.project); got != beforeProps {
		t.Fatalf("output invalid menambah proposal: %d → %d", beforeProps, got)
	}
	detail, err := e.mgr.GetTask(ctx, e.project, gr3.TaskID)
	if err != nil || detail.Task.Status != tasks.StatusFailed {
		t.Fatalf("task invalid = %+v, %v", detail.Task, err)
	}
}

func TestArchitectureChatStreamingAndStorage(t *testing.T) {
	e := newTestEnv(t)
	mock := &mockProvider{replies: []string{
		"Berikut rekomendasi **arsitektur**: gunakan SQLite + Go.",
		`{"reply":"Dokumen disinkronkan.","documents":{"decisions":{"decisions":[]},"structure":{"summary":"","entries":[],"modules":[]},"db_diagram":{"title":"Diagram Database","source":"","notes":""}}}`,
	}}
	srv := mock.start(t)
	e.configure(t, srv.URL)
	ctx := context.Background()

	var streamed []string
	e.svc.SetEmitter(func(event string, data ...any) {
		if event != "ai:stream" || len(data) == 0 {
			return
		}
		if m, ok := data[0].(map[string]any); ok {
			if d, ok := m["delta"].(string); ok {
				streamed = append(streamed, d)
			}
		}
	})
	res, err := e.svc.ChatSend(ctx, e.project, "Bagaimana arsitektur yang cocok?")
	if err != nil {
		t.Fatalf("ChatSend: %v", err)
	}
	full := strings.Join(streamed, "")
	if full != "Berikut rekomendasi **arsitektur**: gunakan SQLite + Go." || !strings.Contains(res.AssistantMessage.Content, "SQLite") {
		t.Fatalf("stream = %q, reply = %q", full, res.AssistantMessage.Content)
	}
	if res.UserMessage.Role != "user" || res.AssistantMessage.Role != "assistant" || res.TaskID == "" {
		t.Fatalf("result = %+v", res)
	}
	msgs, err := e.arch.ListMessages(ctx, e.project, "")
	if err != nil || len(msgs) != 2 || msgs[0].Role != "user" || msgs[1].Role != "assistant" {
		t.Fatalf("messages = %+v, %v", msgs, err)
	}
	if msgs[1].Meta["taskId"] != res.TaskID {
		t.Fatalf("meta assistant = %+v", msgs[1].Meta)
	}
	if res.DocsSyncError != "" {
		t.Fatalf("DocsSyncError = %q, want kosong", res.DocsSyncError)
	}
	tl, _ := e.mgr.ListTasks(ctx, e.project, tasks.TaskFilter{Engine: tasks.EngineAssistant})
	if len(tl) != 2 {
		t.Fatalf("tasks = %+v, want 2 (chat + sync)", tl)
	}
	taskTypes := map[string]string{}
	for _, task := range tl {
		taskTypes[task.TaskType] = task.Status
	}
	if taskTypes["architecture_chat"] != tasks.StatusCompleted || taskTypes["architecture_document_sync"] != tasks.StatusCompleted {
		t.Fatalf("tasks = %+v", taskTypes)
	}
	if usage, _ := e.mgr.UsageSummary(ctx, e.project); usage.TotalRequests != 2 || usage.PromptTokens != 2000 {
		t.Fatalf("usage = %+v", usage)
	}
	if n := countRows(t, e.d, `SELECT COUNT(*) FROM audit_logs WHERE project_id = ? AND action = ?`, e.project, actionChatSend); n != 1 {
		t.Fatalf("audit chat = %d", n)
	}
	// Pesan kosong ditolak.
	if _, err := e.svc.ChatSend(ctx, e.project, "   "); !hasCode(err, apperr.CodeValInvalid) {
		t.Fatalf("pesan kosong = %v", err)
	}
}

func TestDecisionExtractionLockedGuardAndApproveDraft(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	locked, err := e.arch.CreateDecision(ctx, e.project, architecture.DecisionInput{
		Title: "Database SQLite", Description: "Pakai SQLite", Rationale: "Lokal",
	})
	if err != nil {
		t.Fatalf("CreateDecision: %v", err)
	}
	if _, err := e.arch.SetDecisionStatus(ctx, e.project, locked.ID, architecture.DecisionApproved); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := e.arch.SetDecisionStatus(ctx, e.project, locked.ID, architecture.DecisionLocked); err != nil {
		t.Fatalf("lock: %v", err)
	}
	// Mock pertama: mencoba update keputusan locked → harus invalid setelah retry.
	mock := &mockProvider{replies: []string{
		fmt.Sprintf(`{"decisions":[{"title":"Ganti Postgres","description":"x","rationale":"y","action":"update","target_decision_id":%q}]}`, locked.ID),
	}}
	srv := mock.start(t)
	e.configure(t, srv.URL)
	gr, err := e.svc.ArchitectureAiGenerate(ctx, e.project, ArchitectureAiRequest{Action: "extract_decisions"})
	if err != nil {
		t.Fatalf("ArchitectureAiGenerate: %v", err)
	}
	if gr.Valid || len(gr.Proposals) != 0 || !strings.Contains(strings.Join(gr.Errors, " "), "locked") {
		t.Fatalf("update locked harus invalid: %+v", gr)
	}
	if n := countRows(t, e.d, `SELECT COUNT(*) FROM ai_proposals WHERE project_id = ? AND proposal_type = ?`, e.project, TypeDecision); n != 0 {
		t.Fatalf("proposal untuk output invalid = %d", n)
	}
	var title string
	if err := e.d.QueryRowContext(ctx, `SELECT title FROM architecture_decisions WHERE id = ?`, locked.ID).Scan(&title); err != nil || title != "Database SQLite" {
		t.Fatalf("keputusan locked berubah: %q, %v", title, err)
	}

	// Mock valid: keputusan baru draft + diagram.
	mock.mu.Lock()
	mock.hits = 0
	mock.replies = []string{`{"decisions":[{"title":"REST API","description":"API JSON","rationale":"Sederhana","alternatives":["GraphQL"],"action":"create"}],` +
		`"diagrams":[{"title":"Arsitektur","kind":"mermaid","source":"flowchart TD\nA-->B"}]}`}
	mock.mu.Unlock()
	gr2, err := e.svc.ArchitectureAiGenerate(ctx, e.project, ArchitectureAiRequest{Action: "extract_decisions"})
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if !gr2.Valid || len(gr2.Proposals) != 2 {
		t.Fatalf("proposals = %+v", gr2)
	}
	var decisionProp, diagramProp Proposal
	for _, p := range gr2.Proposals {
		switch p.Type {
		case TypeDecision:
			decisionProp = p
		case TypeDiagram:
			diagramProp = p
		}
	}
	approved, err := e.svc.ApproveProposal(ctx, e.project, decisionProp.ID, nil, "")
	if err != nil {
		t.Fatalf("approve decision: %v", err)
	}
	if approved.Status != ProposalApproved {
		t.Fatalf("status = %s", approved.Status)
	}
	decisions, _ := e.arch.ListDecisions(ctx, e.project, "")
	if len(decisions) != 2 {
		t.Fatalf("decisions = %+v", decisions)
	}
	newDec := decisions[1]
	if newDec.Title != "REST API" || newDec.Status != architecture.DecisionDraft {
		t.Fatalf("keputusan baru = %+v, harus draft", newDec)
	}
	if _, err := e.svc.ApproveProposal(ctx, e.project, diagramProp.ID, nil, ""); err != nil {
		t.Fatalf("approve diagram: %v", err)
	}
	diagrams, _ := e.arch.ListDiagrams(ctx, e.project)
	if len(diagrams) != 1 || diagrams[0].Kind != "mermaid" || !strings.Contains(diagrams[0].Source, "flowchart") {
		t.Fatalf("diagrams = %+v", diagrams)
	}

	// Approve ulang usulan yang sudah diputuskan ditolak.
	if _, err := e.svc.ApproveProposal(ctx, e.project, decisionProp.ID, nil, ""); !hasCode(err, apperr.CodeValInvalid) {
		t.Fatalf("approve ulang = %v, want MF-VAL-400", err)
	}
	// Audit mencatat persetujuan usulan AI.
	records, _ := audit.List(ctx, e.d, audit.Filter{ProjectID: e.project, Action: actionProposalApprove})
	if len(records) != 2 || records[0].Actor != "user" {
		t.Fatalf("audit approve = %+v", records)
	}
}

func TestDesignPatchDiffApproveRejectImmutableKey(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	tok, err := e.design.CreateToken(ctx, e.project, design.TokenInput{
		Category: design.CategoryColor, TokenKey: "color-primary", Value: "#3B82F6", Notes: "Utama",
	})
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	comp, err := e.design.CreateComponent(ctx, e.project, design.ComponentInput{
		Name: "Button Primary", Category: design.KindButton, Variant: "primary",
		Description: "Tombol", HTMLTemplate: `<button>OK</button>`, CSS: `.a{color:red}`,
		TailwindClasses: "bg-blue-500", Spec: design.ComponentSpec{Dimensions: "36px", States: []string{"default"}, Events: []string{"click"}, Accessibility: "label"},
	})
	if err != nil {
		t.Fatalf("CreateComponent: %v", err)
	}
	if comp.ComponentKey == "" {
		t.Fatal("component key kosong")
	}

	// Output yang mencoba mengubah component_key ditolak validator.
	mock := &mockProvider{replies: []string{
		fmt.Sprintf(`{"components":[{"component_key":%q,"new_component_key":"ds-button-primary-999"}]}`, comp.ComponentKey),
	}}
	srv := mock.start(t)
	e.configure(t, srv.URL)
	grBad, err := e.svc.DesignAiPatch(ctx, e.project, DesignAiRequest{Instruction: "ganti key"})
	if err != nil {
		t.Fatalf("DesignAiPatch: %v", err)
	}
	if grBad.Valid || len(grBad.Proposals) != 0 || !strings.Contains(strings.Join(grBad.Errors, " "), "component_key") {
		t.Fatalf("perubahan key harus invalid: %+v", grBad)
	}

	// Usulan patch valid: update token + komponen.
	validReply := fmt.Sprintf(
		`{"patches":[{"action":"update","token_key":"color-primary","value":"#111827"}],`+
			`"components":[{"component_key":%q,"css":".a{color:blue}","note":"Kontras"}]}`, comp.ComponentKey)
	mock.mu.Lock()
	mock.hits = 0
	mock.replies = []string{validReply}
	mock.mu.Unlock()
	gr, err := e.svc.DesignAiPatch(ctx, e.project, DesignAiRequest{Instruction: "Perbaiki kontras warna"})
	if err != nil {
		t.Fatalf("DesignAiPatch valid: %v", err)
	}
	if !gr.Valid || len(gr.Proposals) != 1 {
		t.Fatalf("valid result = %+v", gr)
	}
	prop := gr.Proposals[0]

	// Preview diff sebelum/sesudah.
	listed, err := e.svc.ListProposals(ctx, e.project, ProposalFilter{Status: ProposalPending, Type: TypeDesignPatch})
	if err != nil || len(listed) != 1 || listed[0].Preview == nil {
		t.Fatalf("list = %+v, %v", listed, err)
	}
	preview, ok := listed[0].Preview.(*DesignPatchPreview)
	if !ok || len(preview.Tokens) != 1 || len(preview.Components) != 1 {
		t.Fatalf("preview = %#v", listed[0].Preview)
	}
	if preview.Tokens[0].Before["value"] != "#3B82F6" || preview.Tokens[0].After["value"] != "#111827" {
		t.Fatalf("diff token = %+v", preview.Tokens[0])
	}
	if preview.Components[0].VersionAfter != 2 || preview.Components[0].ComponentKey != comp.ComponentKey {
		t.Fatalf("diff komponen = %+v", preview.Components[0])
	}

	// Tolak → tidak ada perubahan.
	if _, err := e.svc.RejectProposal(ctx, e.project, prop.ID, "tidak perlu"); err != nil {
		t.Fatalf("RejectProposal: %v", err)
	}
	toks, _ := e.design.ListTokens(ctx, e.project)
	if toks[0].Value != "#3B82F6" {
		t.Fatalf("token berubah setelah reject: %+v", toks[0])
	}
	comps, _ := e.design.ListComponents(ctx, e.project)
	if comps[0].Version != 1 || comps[0].CSS != ".a{color:red}" {
		t.Fatalf("komponen berubah setelah reject: %+v", comps[0])
	}

	// Generate lagi lalu setujui → diterapkan + versi baru.
	mock.mu.Lock()
	mock.hits = 0
	mock.replies = []string{validReply}
	mock.mu.Unlock()
	gr2, err := e.svc.DesignAiPatch(ctx, e.project, DesignAiRequest{Instruction: "Perbaiki kontras warna"})
	if err != nil {
		t.Fatalf("DesignAiPatch kedua: %v", err)
	}
	approved, err := e.svc.ApproveProposal(ctx, e.project, gr2.Proposals[0].ID, nil, "")
	if err != nil {
		t.Fatalf("ApproveProposal: %v", err)
	}
	if approved.Status != ProposalApproved || !strings.Contains(approved.AppliedSummary, "Revisi Design System #1") || !strings.Contains(approved.AppliedSummary, "1 komponen") {
		t.Fatalf("approved = %+v", approved)
	}
	toks, _ = e.design.ListTokens(ctx, e.project)
	if toks[0].ID != tok.ID || toks[0].Value != "#111827" {
		t.Fatalf("token setelah approve = %+v", toks[0])
	}
	comps, _ = e.design.ListComponents(ctx, e.project)
	if comps[0].Version != 2 || comps[0].CSS != ".a{color:blue}" || comps[0].ComponentKey != comp.ComponentKey {
		t.Fatalf("komponen setelah approve = %+v", comps[0])
	}
	versions, _ := e.design.ListComponentVersions(ctx, e.project, comp.ID)
	if len(versions) != 2 {
		t.Fatalf("versions = %d, want 2", len(versions))
	}
	st, _ := e.svc.Status(ctx, e.project)
	if st.DesignVersion != 1 {
		t.Fatalf("designVersion = %d, want 1", st.DesignVersion)
	}

	// Edit payload saat approve yang mengubah key ditolak & usulan tetap pending.
	mock.mu.Lock()
	mock.hits = 0
	mock.mu.Unlock()
	gr3, err := e.svc.DesignAiPatch(ctx, e.project, DesignAiRequest{Instruction: "perbaiki lagi"})
	if err != nil {
		t.Fatalf("DesignAiPatch ketiga: %v", err)
	}
	edited := map[string]any{
		"components": []any{map[string]any{"component_key": comp.ComponentKey, "new_component_key": "ds-button-primary-999"}},
	}
	if _, err := e.svc.ApproveProposal(ctx, e.project, gr3.Proposals[0].ID, edited, ""); !hasCode(err, apperr.CodeValInvalid) {
		t.Fatalf("approve edit key = %v, want MF-VAL-400", err)
	}
	pending, _ := e.svc.ListProposals(ctx, e.project, ProposalFilter{Status: ProposalPending})
	if len(pending) != 1 || pending[0].ID != gr3.Proposals[0].ID {
		t.Fatalf("proposal harus tetap pending: %+v", pending)
	}
}

func TestUIPageGenerationReconciliationAndPreview(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	page, err := e.uiux.CreatePage(ctx, e.project, uiux.PageInput{Name: "Produk", Route: "/produk"})
	if err != nil {
		t.Fatalf("CreatePage: %v", err)
	}
	baseHTML := `<main data-myflow-id="produk-main-01"><button type="button" data-myflow-id="produk-btn-simpan-01">Simpan</button></main>`
	// Buat node dari HTML awal lewat save (tambah node utama dulu agar key eksplisit).
	// Halaman dibuat dengan starter HTML tanpa node; simpan HTML awal sebagai versi 2.
	if _, err := e.uiux.SavePageVersion(ctx, e.project, page.ID, baseHTML, "awal", uiux.SaveOptions{}); err != nil {
		t.Fatalf("SavePageVersion awal: %v", err)
	}
	v, _ := e.uiux.GetPage(ctx, e.project, page.ID)
	if len(v.Nodes) != 2 {
		t.Fatalf("nodes awal = %d, want 2", len(v.Nodes))
	}

	mock := &mockProvider{}
	srv := mock.start(t)
	e.configure(t, srv.URL)

	// AI menghapus ID lama tanpa izin → invalid (validator + retry).
	mock.mu.Lock()
	mock.replies = []string{fmt.Sprintf(`{"page_id":%q,"html":"<main data-myflow-id=\"produk-main-01\"><p>kosong</p></main>"}`, page.ID)}
	mock.mu.Unlock()
	grBad, err := e.svc.UiUxAiGenerate(ctx, e.project, UiPageAiRequest{Action: "modify_page", PageID: page.ID, Instruction: "Hapus tombol"})
	if err != nil {
		t.Fatalf("modify invalid: %v", err)
	}
	if grBad.Valid || len(grBad.Proposals) != 0 || !strings.Contains(strings.Join(grBad.Errors, " "), "produk-btn-simpan-01") {
		t.Fatalf("ID hilang tanpa izin harus invalid: %+v", grBad)
	}

	// AI mempertahankan ID lama + menambah node baru tanpa ID.
	goodHTML := `<main data-myflow-id="produk-main-01"><button type="button" data-myflow-id="produk-btn-simpan-01">Simpan</button><input type="text" placeholder="Cari"></main>`
	mock.mu.Lock()
	mock.hits = 0
	mock.replies = []string{fmt.Sprintf(`{"page_id":%q,"html":%q,"notes":"tambah input"}`, page.ID, goodHTML)}
	mock.mu.Unlock()
	gr, err := e.svc.UiUxAiGenerate(ctx, e.project, UiPageAiRequest{Action: "modify_page", PageID: page.ID, Instruction: "Tambah input cari"})
	if err != nil {
		t.Fatalf("modify valid: %v", err)
	}
	if !gr.Valid || len(gr.Proposals) != 1 {
		t.Fatalf("modify result = %+v", gr)
	}
	prop := gr.Proposals[0]
	// Preview sandbox memuat CSP, token, dan HTML usulan.
	previewHTML, err := e.svc.ProposalPreviewHTML(ctx, e.project, prop.ID)
	if err != nil {
		t.Fatalf("ProposalPreviewHTML: %v", err)
	}
	if !strings.Contains(previewHTML, "Content-Security-Policy") || !strings.Contains(previewHTML, "produk-btn-simpan-01") || !strings.Contains(previewHTML, "Cari") {
		t.Fatalf("preview tidak sesuai: %s", previewHTML[:min(len(previewHTML), 300)])
	}
	// Data resmi belum berubah sebelum disetujui.
	detail, _ := e.uiux.GetPage(ctx, e.project, page.ID)
	if detail.Page.Version != 2 || len(detail.Nodes) != 2 {
		t.Fatalf("halaman berubah sebelum approve: v%d nodes=%d", detail.Page.Version, len(detail.Nodes))
	}

	// Approve dengan payload editan yang menghilangkan ID tanpa izin → ditolak, usulan tetap pending.
	badEdit := map[string]any{"page_id": page.ID, "html": `<main data-myflow-id="produk-main-01"><p>tanpa tombol</p></main>`}
	if _, err := e.svc.ApproveProposal(ctx, e.project, prop.ID, badEdit, ""); !hasCode(err, apperr.CodeValInvalid) {
		t.Fatalf("approve edit menghapus ID = %v, want MF-VAL-400", err)
	}

	// Approve payload asli → versi baru, key lama tetap, node baru diberi key sistem.
	approved, err := e.svc.ApproveProposal(ctx, e.project, prop.ID, nil, "ok")
	if err != nil {
		t.Fatalf("ApproveProposal: %v", err)
	}
	if approved.Status != ProposalApproved || !strings.Contains(approved.AppliedSummary, "versi 3") {
		t.Fatalf("approved = %+v", approved)
	}
	detail, _ = e.uiux.GetPage(ctx, e.project, page.ID)
	keys := map[string]bool{}
	for _, n := range detail.Nodes {
		keys[n.NodeKey] = true
	}
	if detail.Page.Version != 3 || len(detail.Nodes) != 3 || !keys["produk-btn-simpan-01"] || !keys["produk-main-01"] {
		t.Fatalf("nodes setelah approve = %+v", detail.Nodes)
	}
	foundNew := false
	for k := range keys {
		if strings.HasPrefix(k, "page-input-") {
			foundNew = true
		}
	}
	if !foundNew {
		t.Fatalf("key sistem untuk input baru tidak ditemukan: %v", keys)
	}

	// Generate halaman baru → halaman dibuat saat disetujui.
	newHTML := `<!doctype html><html><head><title>Keranjang</title></head><body><main><button type="button">Checkout</button></main></body></html>`
	mock.mu.Lock()
	mock.hits = 0
	mock.replies = []string{fmt.Sprintf(`{"name":"Keranjang","route":"/keranjang","description":"Halaman keranjang","html":%q,"notes":"baru"}`, newHTML)}
	mock.mu.Unlock()
	grNew, err := e.svc.UiUxAiGenerate(ctx, e.project, UiPageAiRequest{Action: "generate_page", Description: "Halaman keranjang dengan tombol checkout"})
	if err != nil {
		t.Fatalf("generate page: %v", err)
	}
	if !grNew.Valid || len(grNew.Proposals) != 1 {
		t.Fatalf("generate result = %+v", grNew)
	}
	pagesBefore := countRows(t, e.d, `SELECT COUNT(*) FROM ui_pages WHERE project_id = ?`, e.project)
	approvedNew, err := e.svc.ApproveProposal(ctx, e.project, grNew.Proposals[0].ID, nil, "")
	if err != nil {
		t.Fatalf("approve new page: %v", err)
	}
	if appliedPageID, _ := approvedNew.Payload["page_id"].(string); appliedPageID == "" {
		t.Fatalf("payload page_id tidak diisi: %+v", approvedNew.Payload)
	}
	pagesAfter := countRows(t, e.d, `SELECT COUNT(*) FROM ui_pages WHERE project_id = ?`, e.project)
	if pagesAfter != pagesBefore+1 {
		t.Fatalf("halaman baru tidak dibuat: %d → %d", pagesBefore, pagesAfter)
	}
	var newPageID string
	if err := e.d.QueryRowContext(ctx,
		`SELECT id FROM ui_pages WHERE project_id = ? AND route = '/keranjang'`, e.project).Scan(&newPageID); err != nil {
		t.Fatalf("query halaman baru: %v", err)
	}
	newDetail, _ := e.uiux.GetPage(ctx, e.project, newPageID)
	if newDetail.Page.Version != 2 || len(newDetail.Nodes) < 2 {
		t.Fatalf("halaman baru = v%d nodes=%d", newDetail.Page.Version, len(newDetail.Nodes))
	}
}

func TestUXSuggestionProposalApprove(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	page, _ := e.uiux.CreatePage(ctx, e.project, uiux.PageInput{Name: "Produk", Route: "/produk"})
	html := `<main data-myflow-id="produk-main-01"><button type="button" data-myflow-id="produk-btn-simpan-01">Simpan</button></main>`
	if _, err := e.uiux.SavePageVersion(ctx, e.project, page.ID, html, "awal", uiux.SaveOptions{}); err != nil {
		t.Fatalf("SavePageVersion: %v", err)
	}
	reply := fmt.Sprintf(`{"page_id":%q,`+
		`"states":[{"node_key":"produk-btn-simpan-01","state":"hover","spec":{"opacity":0.9}}],`+
		`"interactions":[{"node_key":"produk-btn-simpan-01","event":"click","effect_type":"navigate","target":"/keranjang","spec":{"delay":0}}],`+
		`"flow":[{"from_node":"produk-btn-simpan-01","event":"click","to_page":"/keranjang"}]}`, page.ID)
	mock := &mockProvider{replies: []string{reply}}
	srv := mock.start(t)
	e.configure(t, srv.URL)

	gr, err := e.svc.UiUxAiGenerate(ctx, e.project, UiPageAiRequest{Action: "suggest_ux", PageID: page.ID})
	if err != nil {
		t.Fatalf("suggest_ux: %v", err)
	}
	if !gr.Valid || len(gr.Proposals) != 1 || gr.Proposals[0].Type != TypeUXSuggestion {
		t.Fatalf("result = %+v", gr)
	}
	// Belum ada state/interaksi sebelum disetujui.
	if n := countRows(t, e.d, `SELECT COUNT(*) FROM ui_states WHERE project_id = ?`, e.project); n != 0 {
		t.Fatalf("state tersimpan sebelum approve: %d", n)
	}
	if _, err := e.svc.ApproveProposal(ctx, e.project, gr.Proposals[0].ID, nil, ""); err != nil {
		t.Fatalf("approve ux: %v", err)
	}
	detail, _ := e.uiux.GetPage(ctx, e.project, page.ID)
	if len(detail.States) != 1 || detail.States[0].State != "hover" || !strings.Contains(detail.States[0].SpecJSON, "0.9") {
		t.Fatalf("states = %+v", detail.States)
	}
	if len(detail.Interactions) != 1 || detail.Interactions[0].Event != "click" || detail.Interactions[0].EffectType != "navigate" {
		t.Fatalf("interactions = %+v", detail.Interactions)
	}
	if len(detail.Page.UXFlow) != 1 || detail.Page.UXFlow[0].ToPage != "/keranjang" {
		t.Fatalf("flow = %+v", detail.Page.UXFlow)
	}
}

func TestBindingDraftProposalApproveAndLockedUntouched(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	page, _ := e.uiux.CreatePage(ctx, e.project, uiux.PageInput{Name: "Produk", Route: "/produk"})
	html := `<main data-myflow-id="produk-main-01"><button type="button" data-myflow-id="produk-btn-simpan-01">Simpan</button></main>`
	saveRes, err := e.uiux.SavePageVersion(ctx, e.project, page.ID, html, "awal", uiux.SaveOptions{})
	if err != nil {
		t.Fatalf("SavePageVersion: %v", err)
	}
	detail, _ := e.uiux.GetPage(ctx, e.project, page.ID)
	var nodeID, nodeKey string
	for _, n := range detail.Nodes {
		if n.NodeKey == "produk-btn-simpan-01" {
			nodeID, nodeKey = n.ID, n.NodeKey
		}
	}
	if nodeID == "" {
		t.Fatal("node tombol tidak ditemukan")
	}
	_ = saveRes
	if _, err := e.backend.SaveSchema(ctx, e.project, backend.SchemaInput{
		TableName: "products", Description: "Produk",
		Columns: []backend.ColumnInput{{Name: "name", DataType: "TEXT"}, {Name: "price", DataType: "INTEGER"}},
	}); err != nil {
		t.Fatalf("SaveSchema: %v", err)
	}
	// Endpoint + binding locked yang sudah ada; AI tidak boleh mengubahnya.
	lockedEp, err := e.backend.CreateEndpoint(ctx, e.project, backend.EndpointInput{Method: "POST", Route: "/api/products"})
	if err != nil {
		t.Fatalf("CreateEndpoint: %v", err)
	}
	if _, err := e.backend.UpdateEndpoint(ctx, e.project, lockedEp.ID, backend.EndpointInput{
		Method: "POST", Route: "/api/products", Status: backend.StatusLocked,
	}); err != nil {
		t.Fatalf("lock endpoint: %v", err)
	}
	mock := &mockProvider{}
	srv := mock.start(t)
	e.configure(t, srv.URL)

	// AI mengusulkan endpoint baru + binding + validasi.
	reply := fmt.Sprintf(`{"node_key":%q,`+
		`"endpoint":{"method":"POST","route":"/api/products/create","summary":"Buat produk"},`+
		`"binding":{"request_schema":{"type":"object","required":["name"],"properties":{"name":{"type":"string"},"price":{"type":"integer","minimum":0}}},`+
		`"response_schema":{"type":"object","properties":{"id":{"type":"integer"}}},`+
		`"db_mapping":{"table":"products","columns":[{"name":"name"},{"name":"price"}]},`+
		`"validation":[{"field":"name","rule":"required","message":"Nama wajib"},{"field":"price","rule":"min","value":"0"}],`+
		`"error_handling":{"errorStatus":422,"message":"Data tidak valid"}}}`, nodeKey)
	mock.mu.Lock()
	mock.replies = []string{reply}
	mock.mu.Unlock()
	gr, err := e.svc.BindingAiDraft(ctx, e.project, BindingAiRequest{NodeID: nodeID, Instruction: "Buat binding simpan produk"})
	if err != nil {
		t.Fatalf("BindingAiDraft: %v", err)
	}
	if !gr.Valid || len(gr.Proposals) != 1 || gr.Proposals[0].Type != TypeBinding {
		t.Fatalf("result = %+v", gr)
	}
	if n := countRows(t, e.d, `SELECT COUNT(*) FROM backend_bindings WHERE project_id = ?`, e.project); n != 0 {
		t.Fatalf("binding tersimpan sebelum approve: %d", n)
	}
	approved, err := e.svc.ApproveProposal(ctx, e.project, gr.Proposals[0].ID, nil, "")
	if err != nil {
		t.Fatalf("approve binding: %v", err)
	}
	if approved.Status != ProposalApproved || !strings.Contains(approved.AppliedSummary, "POST /api/products/create") {
		t.Fatalf("approved = %+v", approved)
	}
	bindings, err := e.backend.ListBindings(ctx, e.project, nodeID)
	if err != nil || len(bindings) != 1 {
		t.Fatalf("bindings = %+v, %v", bindings, err)
	}
	b := bindings[0]
	if b.Status != backend.StatusDraft || b.EndpointMethod != "POST" || b.EndpointRoute != "/api/products/create" {
		t.Fatalf("binding = %+v", b)
	}
	rules, _ := e.backend.ListValidationRules(ctx, e.project, b.ID, "")
	if len(rules) != 2 {
		t.Fatalf("rules = %+v", rules)
	}
	// Endpoint locked lama tetap utuh.
	eps, _ := e.backend.ListEndpoints(ctx, e.project)
	lockedStill := false
	for _, ep := range eps {
		if ep.ID == lockedEp.ID {
			lockedStill = ep.Status == backend.StatusLocked && ep.Route == "/api/products"
		}
	}
	if !lockedStill {
		t.Fatalf("endpoint locked berubah: %+v", eps)
	}

	// Output dengan tabel database yang tidak ada → invalid, tanpa usulan.
	mock.mu.Lock()
	mock.hits = 0
	mock.replies = []string{fmt.Sprintf(`{"node_key":%q,"endpoint_id":%q,"binding":{"db_mapping":{"table":"tabel_hilang","columns":[]}}}`, nodeKey, lockedEp.ID)}
	mock.mu.Unlock()
	grBad, err := e.svc.BindingAiDraft(ctx, e.project, BindingAiRequest{NodeID: nodeID})
	if err != nil {
		t.Fatalf("BindingAiDraft invalid: %v", err)
	}
	if grBad.Valid || len(grBad.Proposals) != 0 || !strings.Contains(strings.Join(grBad.Errors, " "), "tabel_hilang") {
		t.Fatalf("tabel tidak ada harus invalid: %+v", grBad)
	}
}

func TestErrorFixWorkflowNeverAutoResolves(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	page, _ := e.uiux.CreatePage(ctx, e.project, uiux.PageInput{Name: "Produk", Route: "/produk"})
	html := `<main data-myflow-id="produk-main-01"><button type="button" data-myflow-id="produk-btn-simpan-01">Simpan</button></main>`
	if _, err := e.uiux.SavePageVersion(ctx, e.project, page.ID, html, "awal", uiux.SaveOptions{}); err != nil {
		t.Fatalf("SavePageVersion: %v", err)
	}
	log, err := e.debugx.SaveError(ctx, e.project, debugx.ErrorInput{
		PageID: page.ID, NodeKey: "produk-btn-simpan-01", Severity: debugx.SeverityError,
		Source: debugx.SourceCanvas, Message: "TypeError: simpan is not a function",
		StackTrace: "at \u003cbutton\u003e (canvas:1:1)",
	})
	if err != nil {
		t.Fatalf("SaveError: %v", err)
	}
	reply := fmt.Sprintf(`{"error_id":%q,"page_id":%q,"node_key":"produk-btn-simpan-01",`+
		`"analysis":"Handler klik memanggil fungsi yang belum didefinisikan.",`+
		`"root_cause":"Nama fungsi salah ketik pada script halaman.",`+
		`"proposed_changes":[{"file":"frontend/src/pages/product.js","description":"Perbaiki nama fungsi menjadi simpanProduk","diff":"- simpan()\n+ simpanProduk()"}],`+
		`"verification_steps":["Jalankan ulang halaman di mode DEBUG","Klik tombol Simpan dan pastikan error hilang"]}`, log.ID, page.ID)
	mock := &mockProvider{replies: []string{reply}}
	srv := mock.start(t)
	e.configure(t, srv.URL)

	fix, err := e.svc.ErrorFixAI(ctx, e.project, log.ID)
	if err != nil {
		t.Fatalf("ErrorFixAI: %v", err)
	}
	if !fix.Result.Valid || fix.Proposal == nil || fix.Proposal.Type != TypeErrorFix || fix.Proposal.Status != ProposalPending {
		t.Fatalf("fix result = %+v", fix)
	}
	if asString(fix.Proposal.Payload, "root_cause") == "" || len(asMapSlice(fix.Proposal.Payload["proposed_changes"])) != 1 {
		t.Fatalf("payload fix = %+v", fix.Proposal.Payload)
	}
	// Error tetap open — AI tidak pernah auto-resolve.
	var resolution string
	if err := e.d.QueryRowContext(ctx, `SELECT resolution_status FROM debug_logs WHERE id = ?`, log.ID).Scan(&resolution); err != nil || resolution != debugx.StatusOpen {
		t.Fatalf("status error = %q, %v", resolution, err)
	}
	// Setujui rencana perbaikan → error tetap open sampai verifikasi/pengguna menandai selesai.
	approved, err := e.svc.ApproveProposal(ctx, e.project, fix.Proposal.ID, nil, "rencana ok")
	if err != nil {
		t.Fatalf("ApproveProposal fix: %v", err)
	}
	if !strings.Contains(approved.AppliedSummary, "Native Agent") {
		t.Fatalf("applied summary = %q", approved.AppliedSummary)
	}
	if err := e.d.QueryRowContext(ctx, `SELECT resolution_status FROM debug_logs WHERE id = ?`, log.ID).Scan(&resolution); err != nil || resolution != debugx.StatusOpen {
		t.Fatalf("approve fix mengubah status error = %q", resolution)
	}

	// Output dengan error_id proyek lain → invalid (validasi referensial), tanpa usulan.
	mock.mu.Lock()
	mock.hits = 0
	mock.replies = []string{`{"error_id":"tidak-ada","analysis":"a","root_cause":"b","proposed_changes":[],"verification_steps":[]}`}
	mock.mu.Unlock()
	fixBad, err := e.svc.ErrorFixAI(ctx, e.project, log.ID)
	if err != nil {
		t.Fatalf("ErrorFixAI invalid: %v", err)
	}
	if fixBad.Result.Valid || fixBad.Proposal != nil || !strings.Contains(strings.Join(fixBad.Result.Errors, " "), "debug log") {
		t.Fatalf("error_id asing harus invalid: %+v", fixBad)
	}
}

func TestProposalIsolationAndAudit(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	mock := &mockProvider{replies: []string{`{"requirements":[{"title":"Fitur X","description":"Deskripsi","kind":"functional"}],"missing":[{"area":"A","description":"B"}]}`}}
	srv := mock.start(t)
	e.configure(t, srv.URL)
	gr, err := e.svc.IdeaAiGenerate(ctx, e.project, IdeaAiGenerateRequestHelper())
	if err != nil {
		t.Fatalf("IdeaAiGenerate: %v", err)
	}
	if len(gr.Proposals) != 1 {
		t.Fatalf("proposals = %+v", gr.Proposals)
	}
	propID := gr.Proposals[0].ID
	// Proyek lain tidak dapat melihat/menyetujui usulan proyek ini.
	if list, err := e.svc.ListProposals(ctx, e.otherPro, ProposalFilter{}); err != nil || len(list) != 0 {
		t.Fatalf("list proyek lain = %+v, %v", list, err)
	}
	if _, err := e.svc.GetProposal(ctx, e.otherPro, propID); !hasCode(err, apperr.CodeDBNotFound) {
		t.Fatalf("get lintas proyek = %v, want MF-DB-404", err)
	}
	if _, err := e.svc.ApproveProposal(ctx, e.otherPro, propID, nil, ""); !hasCode(err, apperr.CodeDBNotFound) {
		t.Fatalf("approve lintas proyek = %v, want MF-DB-404", err)
	}
	if _, err := e.svc.RejectProposal(ctx, e.otherPro, propID, ""); !hasCode(err, apperr.CodeDBNotFound) {
		t.Fatalf("reject lintas proyek = %v, want MF-DB-404", err)
	}
	// Reject proyek sendiri → rejected + audit.
	rejected, err := e.svc.RejectProposal(ctx, e.project, propID, "tidak relevan")
	if err != nil {
		t.Fatalf("RejectProposal: %v", err)
	}
	if rejected.Status != ProposalRejected || rejected.DecidedNote != "tidak relevan" {
		t.Fatalf("rejected = %+v", rejected)
	}
	records, _ := audit.List(ctx, e.d, audit.Filter{ProjectID: e.project, Action: actionProposalReject})
	if len(records) != 1 || records[0].Actor != "user" || records[0].EntityID != propID {
		t.Fatalf("audit reject = %+v", records)
	}
	// Filter status/type invalid ditolak.
	if _, err := e.svc.ListProposals(ctx, e.project, ProposalFilter{Status: "aneh"}); !hasCode(err, apperr.CodeValInvalid) {
		t.Fatalf("filter status invalid = %v", err)
	}
	if _, err := e.svc.ListProposals(ctx, e.project, ProposalFilter{Type: "aneh"}); !hasCode(err, apperr.CodeValInvalid) {
		t.Fatalf("filter type invalid = %v", err)
	}
}

func IdeaAiGenerateRequestHelper() IdeaAiRequest {
	return IdeaAiRequest{Action: IdeaActionAnalyze}
}

// Ensure unused imports are kept meaningful for future edits.
var _ = time.Second
var _ = json.Marshal
