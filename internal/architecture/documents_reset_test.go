package architecture

import (
	"encoding/json"
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

func TestResetArchitectureClearsAllAndKeepsIdea(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Reset")
	now := db.NowUTC()

	env.insertRaw(t, `INSERT INTO project_ideas(id, project_id, what_to_build, created_at, updated_at)
		VALUES (?, ?, 'Aplikasi kasir', ?, ?)`, db.NewID(), projectID, now, now)
	if _, err := env.svc.GetDocuments(env.ctx, projectID); err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	setDraftDocContent(t, env, projectID, DocTabDecisions, decisionsSatu)
	doc, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions)
	if err != nil {
		t.Fatalf("approve decisions: %v", err)
	}
	if _, _, err := env.svc.StartDocumentRevision(env.ctx, projectID, DocTabDecisions, "halo"); err != nil {
		t.Fatalf("StartDocumentRevision: %v", err)
	}
	if _, err := env.svc.AppendMessage(env.ctx, projectID, "user", "mulai", nil); err != nil {
		t.Fatalf("AppendMessage 1: %v", err)
	}
	if _, err := env.svc.AppendMessage(env.ctx, projectID, "assistant", "balas", nil); err != nil {
		t.Fatalf("AppendMessage 2: %v", err)
	}
	if _, err := env.svc.CreateModule(env.ctx, projectID, ModuleInput{Name: "LegacyMod", Description: "x"}); err != nil {
		t.Fatalf("CreateModule: %v", err)
	}
	if _, err := env.svc.CreateDiagram(env.ctx, projectID, DiagramInput{Title: "LegacyDiag", Source: "flowchart TD"}); err != nil {
		t.Fatalf("CreateDiagram: %v", err)
	}
	env.insertRaw(t, `INSERT INTO ai_proposals(id, project_id, proposal_type, schema_name, payload_json, created_at)
		VALUES ('prop-dec', ?, 'decision', 'decision_extraction', '{}', ?)`, projectID, now)
	env.insertRaw(t, `INSERT INTO ai_proposals(id, project_id, proposal_type, schema_name, payload_json, created_at)
		VALUES ('prop-wing', ?, 'design_patch', 'design_tokens_patch', '{}', ?)`, projectID, now)
	env.insertRaw(t, `INSERT INTO knowledge_index(id, project_id, entity_type, entity_id, title, body, updated_at)
		VALUES (?, ?, 'decision', ?, 'Pakai SQLite', 'isi', ?)`, db.NewID(), projectID, doc.ID, now)

	if err := env.svc.ResetArchitecture(env.ctx, projectID); err != nil {
		t.Fatalf("ResetArchitecture: %v", err)
	}

	for _, table := range []string{
		"architecture_documents",
		"architecture_chats", "architecture_decisions", "architecture_modules", "architecture_diagrams",
	} {
		if n := env.countRows(t, table, "project_id = ?", projectID); n != 0 {
			t.Errorf("%s tersisa %d", table, n)
		}
	}
	for _, table := range []string{"architecture_document_messages", "architecture_document_versions"} {
		if n := env.countRows(t, table, ""); n != 0 {
			t.Errorf("%s tersisa %d", table, n)
		}
	}
	if n := env.countRows(t, "ai_proposals", "project_id = ? AND proposal_type IN ('decision','architecture_diagram')", projectID); n != 0 {
		t.Errorf("proposal arsitektur tersisa %d", n)
	}
	if n := env.countRows(t, "ai_proposals", "project_id = ? AND proposal_type = 'design_patch'", projectID); n != 1 {
		t.Errorf("proposal design_patch = %d, want 1", n)
	}
	if n := env.countRows(t, "knowledge_index", "project_id = ? AND entity_type = 'decision'", projectID); n != 0 {
		t.Errorf("knowledge decision tersisa %d", n)
	}
	if n := env.countRows(t, "project_ideas", "project_id = ?", projectID); n != 1 {
		t.Errorf("project_ideas = %d, want 1", n)
	}
	if n := env.countRows(t, "audit_logs", "project_id = ? AND action = 'architecture.reset'", projectID); n != 1 {
		t.Errorf("audit reset = %d, want 1", n)
	}

	docs, err := env.svc.GetDocuments(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetDocuments setelah reset: %v", err)
	}
	wantContent := []string{
		`{"decisions":[]}`,
		`{"summary":"","entries":[],"modules":[]}`,
		`{"title":"Diagram Database","source":"","notes":""}`,
	}
	for i, d := range docs {
		if d.Version != 1 || d.Status != DocStatusDraft || string(d.Content) != wantContent[i] {
			t.Errorf("doc[%d] setelah reset = v%d %s %s", i, d.Version, d.Status, d.Content)
		}
	}
}

func TestResetRejectsActiveAITask(t *testing.T) {
	for _, status := range []string{"queued", "running"} {
		t.Run(status, func(t *testing.T) {
			env := newTestEnv(t)
			projectID := env.createProject(t, "Proyek Sibuk")
			setDraftDocContent(t, env, projectID, DocTabDecisions, decisionsSatu)
			now := db.NowUTC()
			env.insertRaw(t, `INSERT INTO ai_tasks(id, project_id, status, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?)`, db.NewID(), projectID, status, now, now)

			err := env.svc.ResetArchitecture(env.ctx, projectID)
			if err == nil {
				t.Fatal("reset saat task aktif harus ditolak")
			}
			requireCode(t, err, apperr.CodeValInvalid)
			if !strings.Contains(strings.ToLower(err.Error()), "task") {
				t.Errorf("pesan error = %q", err.Error())
			}
			if n := env.countRows(t, "architecture_documents", "project_id = ?", projectID); n != 3 {
				t.Errorf("dokumen hilang setelah reset ditolak: %d", n)
			}
			doc := mustDoc(t, env, projectID, DocTabDecisions)
			if string(doc.Content) == `{"decisions":[]}` {
				t.Error("konten dokumen berubah setelah reset ditolak")
			}
		})
	}
}

func TestResetIsolatesProjects(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")
	for _, pid := range []string{projectA, projectB} {
		setDraftDocContent(t, env, pid, DocTabDecisions, decisionsSatu)
		if _, err := env.svc.CreateModule(env.ctx, pid, ModuleInput{Name: "Mod", Description: "x"}); err != nil {
			t.Fatalf("CreateModule %s: %v", pid, err)
		}
	}
	if err := env.svc.ResetArchitecture(env.ctx, projectA); err != nil {
		t.Fatalf("Reset A: %v", err)
	}
	if n := env.countRows(t, "architecture_documents", "project_id = ?", projectA); n != 0 {
		t.Errorf("dokumen A tersisa %d", n)
	}
	if n := env.countRows(t, "architecture_documents", "project_id = ?", projectB); n != 3 {
		t.Errorf("dokumen B = %d, want 3", n)
	}
	if n := env.countRows(t, "architecture_modules", "project_id = ?", projectB); n != 1 {
		t.Errorf("modul B = %d, want 1", n)
	}
	docB := mustDoc(t, env, projectB, DocTabDecisions)
	var content DecisionsDoc
	if err := json.Unmarshal(docB.Content, &content); err != nil || len(content.Decisions) != 1 {
		t.Errorf("konten B berubah: %s err=%v", docB.Content, err)
	}
}
