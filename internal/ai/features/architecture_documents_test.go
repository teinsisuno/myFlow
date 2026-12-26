package features

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/architecture"
)

const featDecisionsLama = `{"decisions":[{"key":"sqlite","title":"Pakai SQLite","description":"Lokal","rationale":"Ringan","alternatives":["Postgres"]}]}`
const featDecisionsBaru = `{"decisions":[{"key":"postgres","title":"Pakai PostgreSQL","description":"Server","rationale":"Skala","alternatives":[]}]}`
const featStructureValid = `{"summary":"Struktur","entries":[{"path":"internal","type":"folder","description":"Kode"}],"modules":[{"key":"core","name":"Core","folder":"internal","description":"","responsibility":"Inti","dependsOn":[]}]}`
const featDBValid = `{"title":"ERD","source":"erDiagram\n  A ||--o{ B : has","notes":""}`

func featSyncReply(decisions, structure, db string) string {
	return `{"reply":"Dokumen diperbarui.","documents":{"decisions":` + decisions + `,"structure":` + structure + `,"db_diagram":` + db + `}}`
}

func setFeatDocContent(t *testing.T, e *testEnv, tab, raw string) architecture.Document {
	t.Helper()
	docs, err := e.arch.GetDocuments(context.Background(), e.project)
	if err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	base := map[string]int{}
	baseAt := map[string]string{}
	for _, d := range docs {
		base[d.Tab] = d.Version
		baseAt[d.Tab] = d.RevisionToken()
	}
	if _, err := e.arch.ApplyDiscussionSync(context.Background(), e.project,
		map[string]json.RawMessage{tab: json.RawMessage(raw)}, base, baseAt); err != nil {
		t.Fatalf("ApplyDiscussionSync: %v", err)
	}
	doc, err := e.arch.GetDocument(context.Background(), e.project, tab)
	if err != nil {
		t.Fatalf("GetDocument: %v", err)
	}
	return doc
}

func TestChatSendSyncsDraftDocuments(t *testing.T) {
	e := newTestEnv(t)
	mock := &mockProvider{replies: []string{
		"Berikut rekomendasi arsitektur.",
		featSyncReply(
			`{"decisions":[{"key":"sqlite","title":"SQLite","description":"lokal","rationale":"ringan","alternatives":[]}]}`,
			`{"summary":"","entries":[{"path":"internal","type":"folder","description":"kode"}],"modules":[{"key":"core","name":"Core","folder":"internal","description":"","responsibility":"inti","dependsOn":[]}]}`,
			`{"title":"DB","source":"erDiagram\n  A ||--o{ B : has","notes":""}`,
		),
	}}
	srv := mock.start(t)
	e.configure(t, srv.URL)
	ctx := context.Background()

	res, err := e.svc.ChatSend(ctx, e.project, "Tolong susun arsitektur")
	if err != nil {
		t.Fatalf("ChatSend: %v", err)
	}
	if res.DocsSyncError != "" {
		t.Fatalf("DocsSyncError = %q, want kosong", res.DocsSyncError)
	}
	docs, err := e.arch.GetDocuments(ctx, e.project)
	if err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	var dec architecture.DecisionsDoc
	if err := json.Unmarshal(docs[0].Content, &dec); err != nil || len(dec.Decisions) != 1 || dec.Decisions[0].Title != "SQLite" {
		t.Errorf("decisions = %s err=%v", docs[0].Content, err)
	}
	var st architecture.StructureDoc
	if err := json.Unmarshal(docs[1].Content, &st); err != nil || len(st.Modules) != 1 || st.Modules[0].Name != "Core" {
		t.Errorf("structure = %s err=%v", docs[1].Content, err)
	}
	var db architecture.DBDiagramDoc
	if err := json.Unmarshal(docs[2].Content, &db); err != nil || !strings.HasPrefix(db.Source, "erDiagram") {
		t.Errorf("db_diagram = %s err=%v", docs[2].Content, err)
	}
	for i, d := range docs {
		if d.Version != 1 || d.Status != architecture.DocStatusDraft {
			t.Errorf("docs[%d] = v%d %s", i, d.Version, d.Status)
		}
	}

	tl, _ := e.mgr.ListTasks(ctx, e.project, tasks.TaskFilter{Engine: tasks.EngineAssistant})
	if len(tl) != 2 {
		t.Fatalf("tasks = %d, want 2", len(tl))
	}
	seen := map[string]string{}
	for _, task := range tl {
		seen[task.TaskType] = task.Status
	}
	if seen["architecture_chat"] != tasks.StatusCompleted || seen["architecture_document_sync"] != tasks.StatusCompleted {
		t.Errorf("task status = %+v", seen)
	}
	if usage, _ := e.mgr.UsageSummary(ctx, e.project); usage.TotalRequests != 2 || usage.PromptTokens != 2000 {
		t.Errorf("usage = %+v", usage)
	}
	msgs, _ := e.arch.ListMessages(ctx, e.project, "")
	if len(msgs) != 2 {
		t.Errorf("chat messages = %d, want 2", len(msgs))
	}
}

func TestChatSendDoesNotTouchFinalDocument(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	setFeatDocContent(t, e, architecture.DocTabDecisions, featDecisionsLama)
	approved, err := e.arch.ApproveDocument(ctx, e.project, architecture.DocTabDecisions)
	if err != nil {
		t.Fatalf("approve decisions: %v", err)
	}
	before := string(approved.Content)

	mock := &mockProvider{replies: []string{
		"Balasan diskusi.",
		featSyncReply(featDecisionsBaru, featStructureValid, featDBValid),
	}}
	srv := mock.start(t)
	e.configure(t, srv.URL)
	res, err := e.svc.ChatSend(ctx, e.project, "Lanjut diskusi")
	if err != nil {
		t.Fatalf("ChatSend: %v", err)
	}
	if res.DocsSyncError != "" {
		t.Fatalf("DocsSyncError = %q", res.DocsSyncError)
	}
	dec, _ := e.arch.GetDocument(ctx, e.project, architecture.DocTabDecisions)
	if dec.Status != architecture.DocStatusFinal || dec.Version != 1 || string(dec.Content) != before {
		t.Errorf("dokumen final berubah: %+v", dec)
	}
	st, _ := e.arch.GetDocument(ctx, e.project, architecture.DocTabStructure)
	var parsed architecture.StructureDoc
	if err := json.Unmarshal(st.Content, &parsed); err != nil || len(parsed.Modules) != 1 {
		t.Errorf("structure draft tidak terisi: %s err=%v", st.Content, err)
	}
}

func TestChatSendSyncFailureReturnsWarning(t *testing.T) {
	e := newTestEnv(t)
	mock := &mockProvider{replies: []string{
		"Balasan chat tetap tersimpan.",
		"bukan json sama sekali",
	}}
	srv := mock.start(t)
	e.configure(t, srv.URL)
	ctx := context.Background()

	res, err := e.svc.ChatSend(ctx, e.project, "Diskusi")
	if err != nil {
		t.Fatalf("ChatSend harus tetap sukses: %v", err)
	}
	if res.DocsSyncError == "" {
		t.Fatal("DocsSyncError harus berisi peringatan")
	}
	docs, _ := e.arch.GetDocuments(ctx, e.project)
	for _, d := range docs {
		if d.Version != 1 || d.Status != architecture.DocStatusDraft {
			t.Errorf("dokumen berubah saat sync gagal: %+v", d)
		}
	}
	if string(docs[0].Content) != `{"decisions":[]}` {
		t.Errorf("decisions berubah: %s", docs[0].Content)
	}
	tl, _ := e.mgr.ListTasks(ctx, e.project, tasks.TaskFilter{Engine: tasks.EngineAssistant})
	statuses := map[string]string{}
	for _, task := range tl {
		statuses[task.TaskType] = task.Status
	}
	if statuses["architecture_chat"] != tasks.StatusCompleted || statuses["architecture_document_sync"] != tasks.StatusFailed {
		t.Errorf("status tasks = %+v", statuses)
	}
}

func TestArchitectureRevisionSchemaMapping(t *testing.T) {
	cases := map[string]string{
		architecture.DocTabDecisions: "architecture_decisions_revision",
		architecture.DocTabStructure: "architecture_structure_revision",
		architecture.DocTabDBDiagram: "architecture_db_diagram_revision",
	}
	for tab, want := range cases {
		got, err := architectureRevisionSchema(tab)
		if err != nil || got != want {
			t.Errorf("schema(%s) = %q, %v; want %q", tab, got, err, want)
		}
	}
	if _, err := architectureRevisionSchema("bogus"); !hasCode(err, apperr.CodeValInvalid) {
		t.Errorf("tab invalid = %v, want MF-VAL-400", err)
	}
}

func TestReviseArchitectureDocumentUpdatesDraft(t *testing.T) {
	cases := []struct {
		name  string
		tab   string
		reply string
		check func(t *testing.T, doc architecture.Document)
	}{
		{
			name: "decisions", tab: architecture.DocTabDecisions,
			reply: `{"reply":"Ditambah REST","document":{"decisions":[{"key":"rest","title":"REST","description":"API","rationale":"Sederhana","alternatives":[]}]}}`,
			check: func(t *testing.T, doc architecture.Document) {
				var d architecture.DecisionsDoc
				if err := json.Unmarshal(doc.Content, &d); err != nil || len(d.Decisions) != 1 || d.Decisions[0].Key != "rest" {
					t.Errorf("decisions content = %s err=%v", doc.Content, err)
				}
			},
		},
		{
			name: "structure", tab: architecture.DocTabStructure,
			reply: `{"reply":"Struktur diperbarui","document":` + featStructureValid + `}`,
			check: func(t *testing.T, doc architecture.Document) {
				var d architecture.StructureDoc
				if err := json.Unmarshal(doc.Content, &d); err != nil || len(d.Modules) != 1 || d.Modules[0].Name != "Core" {
					t.Errorf("structure content = %s err=%v", doc.Content, err)
				}
			},
		},
		{
			name: "db_diagram", tab: architecture.DocTabDBDiagram,
			reply: `{"reply":"Diagram diperbarui","document":` + featDBValid + `}`,
			check: func(t *testing.T, doc architecture.Document) {
				var d architecture.DBDiagramDoc
				if err := json.Unmarshal(doc.Content, &d); err != nil || !strings.HasPrefix(d.Source, "erDiagram") {
					t.Errorf("db diagram content = %s err=%v", doc.Content, err)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			mock := &mockProvider{replies: []string{tc.reply}}
			srv := mock.start(t)
			e.configure(t, srv.URL)
			ctx := context.Background()

			res, err := e.svc.ReviseArchitectureDocument(ctx, e.project, tc.tab, "  tambah sesuatu  ")
			if err != nil {
				t.Fatalf("ReviseArchitectureDocument: %v", err)
			}
			if res == nil {
				t.Fatal("hasil nil")
			}
			if res.Document.Version != 1 || res.Document.Status != architecture.DocStatusDraft {
				t.Errorf("doc = v%d %s, want v1 draft", res.Document.Version, res.Document.Status)
			}
			tc.check(t, res.Document)
			if res.UserMessage.Role != "user" || res.UserMessage.Content != "tambah sesuatu" {
				t.Errorf("user message = %+v", res.UserMessage)
			}
			if res.AssistantMessage.Role != "assistant" || res.AssistantMessage.Content == "" || res.TaskID == "" {
				t.Errorf("assistant message = %+v task=%q", res.AssistantMessage, res.TaskID)
			}
			msgs, err := e.arch.ListDocumentMessages(ctx, e.project, tc.tab)
			if err != nil || len(msgs) != 2 || msgs[0].Role != "user" || msgs[1].Role != "assistant" {
				t.Errorf("document messages = %+v err=%v", msgs, err)
			}
			tl, _ := e.mgr.ListTasks(ctx, e.project, tasks.TaskFilter{Engine: tasks.EngineAssistant})
			if len(tl) != 1 || tl[0].TaskType != "architecture_document_revision" || tl[0].Status != tasks.StatusCompleted {
				t.Errorf("tasks = %+v", tl)
			}
			if usage, _ := e.mgr.UsageSummary(ctx, e.project); usage.TotalRequests != 1 {
				t.Errorf("usage = %+v", usage)
			}
		})
	}

	t.Run("invalid tab rejects without AI call", func(t *testing.T) {
		e := newTestEnv(t)
		mock := &mockProvider{replies: []string{`{}`}}
		srv := mock.start(t)
		e.configure(t, srv.URL)
		_, err := e.svc.ReviseArchitectureDocument(context.Background(), e.project, "bogus", "halo")
		if !hasCode(err, apperr.CodeValInvalid) {
			t.Fatalf("err = %v, want MF-VAL-400", err)
		}
		if mock.hits != 0 {
			t.Errorf("mock hits = %d, want 0", mock.hits)
		}
	})
}

func TestReviseFinalDocumentBumpsOnChangeOnly(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	setFeatDocContent(t, e, architecture.DocTabDecisions, featDecisionsLama)
	approved, err := e.arch.ApproveDocument(ctx, e.project, architecture.DocTabDecisions)
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	mock := &mockProvider{replies: []string{
		`{"reply":"Tidak ada perubahan","document":` + featDecisionsLama + `}`,
		`{"reply":"Judul diubah","document":{"decisions":[{"key":"sqlite","title":"Pakai SQLite 2","description":"Lokal","rationale":"Ringan","alternatives":["Postgres"]}]}}`,
	}}
	srv := mock.start(t)
	e.configure(t, srv.URL)

	noop, err := e.svc.ReviseArchitectureDocument(ctx, e.project, architecture.DocTabDecisions, "Apakah sudah benar?")
	if err != nil {
		t.Fatalf("revisi no-op: %v", err)
	}
	if noop.Document.Status != architecture.DocStatusFinal || noop.Document.Version != 1 {
		t.Fatalf("no-op = v%d %s, want final v1", noop.Document.Version, noop.Document.Status)
	}
	if noop.Document.ApprovedAt != approved.ApprovedAt {
		t.Errorf("approvedAt berubah: %q -> %q", approved.ApprovedAt, noop.Document.ApprovedAt)
	}

	changed, err := e.svc.ReviseArchitectureDocument(ctx, e.project, architecture.DocTabDecisions, "Ubah judul")
	if err != nil {
		t.Fatalf("revisi berubah: %v", err)
	}
	if changed.Document.Status != architecture.DocStatusDraft || changed.Document.Version != 2 || changed.Document.ApprovedAt != "" {
		t.Fatalf("berubah = v%d %s approved=%q, want draft v2", changed.Document.Version, changed.Document.Status, changed.Document.ApprovedAt)
	}
	if !strings.Contains(string(changed.Document.Content), "Pakai SQLite 2") {
		t.Errorf("content = %s", changed.Document.Content)
	}
}

func TestReviseInvalidOutputLeavesDocUnchanged(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	before := setFeatDocContent(t, e, architecture.DocTabDecisions, featDecisionsLama)
	mock := &mockProvider{replies: []string{"bukan json"}}
	srv := mock.start(t)
	e.configure(t, srv.URL)

	_, err := e.svc.ReviseArchitectureDocument(ctx, e.project, architecture.DocTabDecisions, "Revisi gagal")
	if err == nil {
		t.Fatal("output invalid harus error")
	}
	if !hasCode(err, apperr.CodeAIInvalidOutput) {
		t.Errorf("err = %v, want MF-AI-INVALID_OUTPUT", err)
	}
	doc, _ := e.arch.GetDocument(ctx, e.project, architecture.DocTabDecisions)
	if doc.Version != before.Version || doc.Status != before.Status || string(doc.Content) != string(before.Content) {
		t.Errorf("dokumen berubah saat output invalid: %+v", doc)
	}
	msgs, _ := e.arch.ListDocumentMessages(ctx, e.project, architecture.DocTabDecisions)
	if len(msgs) != 1 || msgs[0].Role != "user" {
		t.Errorf("messages = %+v, want hanya pesan user", msgs)
	}
	tl, _ := e.mgr.ListTasks(ctx, e.project, tasks.TaskFilter{Engine: tasks.EngineAssistant})
	if len(tl) != 1 || tl[0].Status != tasks.StatusFailed {
		t.Errorf("tasks = %+v", tl)
	}
}

func TestSyncPromptIncludesLockedDecisions(t *testing.T) {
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
	mock := &mockProvider{replies: []string{
		"Baik, dicatat.",
		featSyncReply(featDecisionsLama, featStructureValid, featDBValid),
	}}
	srv := mock.start(t)
	e.configure(t, srv.URL)

	if _, err := e.svc.ChatSend(ctx, e.project, "Catat keputusan"); err != nil {
		t.Fatalf("ChatSend: %v", err)
	}
	mock.mu.Lock()
	defer mock.mu.Unlock()
	if len(mock.bodies) != 2 {
		t.Fatalf("request bodies = %d, want 2", len(mock.bodies))
	}
	raw, _ := json.Marshal(mock.bodies[1])
	body := string(raw)
	if !strings.Contains(body, locked.DecisionCode) || !strings.Contains(body, "Database SQLite") || !strings.Contains(body, "locked_decisions") {
		t.Errorf("prompt sync tidak memuat locked decisions: %s", body)
	}
}

func TestReviseRequiresAIConfig(t *testing.T) {
	e := newTestEnv(t)
	_, err := e.svc.ReviseArchitectureDocument(context.Background(), e.project, architecture.DocTabDecisions, "Revisi tanpa provider")
	if !hasCode(err, apperr.CodeAIConfig) {
		t.Fatalf("err = %v, want MF-AI-CONFIG", err)
	}
	msgs, err := e.arch.ListDocumentMessages(context.Background(), e.project, architecture.DocTabDecisions)
	if err != nil || len(msgs) != 0 {
		t.Errorf("pesan user tersimpan tanpa provider: %+v err=%v", msgs, err)
	}
	if n := countRows(t, e.d, `SELECT COUNT(*) FROM ai_tasks WHERE project_id = ?`, e.project); n != 0 {
		t.Errorf("task AI dibuat tanpa provider: %d", n)
	}
}
