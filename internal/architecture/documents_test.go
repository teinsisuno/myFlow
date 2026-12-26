package architecture

import (
	"encoding/json"
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

func TestGetDocumentsInitsThreeDrafts(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Dokumen")

	docs, err := env.svc.GetDocuments(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	if len(docs) != 3 {
		t.Fatalf("documents = %d, want 3", len(docs))
	}
	wantTabs := []string{DocTabDecisions, DocTabStructure, DocTabDBDiagram}
	wantContent := []string{
		`{"decisions":[]}`,
		`{"summary":"","entries":[],"modules":[]}`,
		`{"title":"Diagram Database","source":"","notes":""}`,
	}
	for i, doc := range docs {
		if doc.Tab != wantTabs[i] {
			t.Errorf("docs[%d].Tab = %q, want %q", i, doc.Tab, wantTabs[i])
		}
		if doc.Version != 1 || doc.Status != DocStatusDraft || doc.ApprovedAt != "" {
			t.Errorf("docs[%d] = %+v, want draft v1 tanpa approvedAt", i, doc)
		}
		if string(doc.Content) != wantContent[i] {
			t.Errorf("docs[%d].Content = %s, want %s", i, doc.Content, wantContent[i])
		}
		if doc.ID == "" || doc.ProjectID != projectID || doc.CreatedAt == "" || doc.UpdatedAt == "" {
			t.Errorf("docs[%d] metadata tidak lengkap: %+v", i, doc)
		}
	}

	// Panggilan kedua idempoten: tidak menambah baris dan ID tetap.
	again, err := env.svc.GetDocuments(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetDocuments kedua: %v", err)
	}
	if n := env.countRows(t, "architecture_documents", "project_id = ?", projectID); n != 3 {
		t.Errorf("baris dokumen = %d, want 3", n)
	}
	for i := range docs {
		if again[i].ID != docs[i].ID || string(again[i].Content) != string(docs[i].Content) {
			t.Errorf("dokumen berubah pada panggilan ulang: %+v vs %+v", docs[i], again[i])
		}
	}

	one, err := env.svc.GetDocument(env.ctx, projectID, DocTabStructure)
	if err != nil {
		t.Fatalf("GetDocument: %v", err)
	}
	if one.ID != docs[1].ID || one.Tab != DocTabStructure {
		t.Errorf("GetDocument = %+v, want %+v", one, docs[1])
	}
}

func TestGetDocumentsSeedsLegacyRows(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Lama")
	now := db.NowUTC()

	env.insertRaw(t, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, description, rationale, alternatives_json, status, version, created_at, updated_at)
		VALUES ('dec-1', ?, 'ADR-001', 'Pakai SQLite', 'DB lokal', 'Ringan', '["Postgres"]', 'approved', 2, ?, ?)`, projectID, now, now)
	env.insertRaw(t, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, description, rationale, alternatives_json, status, version, created_at, updated_at)
		VALUES ('dec-2', ?, 'ADR-002', 'Pakai Vue', '', '', '[]', 'draft', 1, ?, ?)`, projectID, now, now)
	env.insertRaw(t, `INSERT INTO architecture_modules(id, project_id, name, description, responsibility, depends_on_json, created_at, updated_at)
		VALUES ('mod-1', ?, 'Core', 'Inti', 'Logika inti', '[]', ?, ?)`, projectID, now, now)
	env.insertRaw(t, `INSERT INTO architecture_diagrams(id, project_id, title, kind, source, created_at, updated_at)
		VALUES ('diag-er', ?, 'ER Database', 'mermaid', ?, ?, ?)`, projectID, "erDiagram\n  USER ||--o{ ORDER : places", now, now)
	env.insertRaw(t, `INSERT INTO architecture_diagrams(id, project_id, title, kind, source, created_at, updated_at)
		VALUES ('diag-flow', ?, 'Alur Umum', 'mermaid', ?, ?, ?)`, projectID, "flowchart TD\n  A-->B", now, now)

	docs, err := env.svc.GetDocuments(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	var dec DecisionsDoc
	if err := json.Unmarshal(docs[0].Content, &dec); err != nil {
		t.Fatalf("unmarshal decisions: %v", err)
	}
	if len(dec.Decisions) != 2 {
		t.Fatalf("decisions = %d, want 2", len(dec.Decisions))
	}
	seenKeys := map[string]bool{}
	codes := map[string]bool{}
	for _, it := range dec.Decisions {
		if !documentKeyPattern.MatchString(it.Key) {
			t.Errorf("key legacy invalid: %q", it.Key)
		}
		if seenKeys[it.Key] {
			t.Errorf("key legacy duplikat: %q", it.Key)
		}
		seenKeys[it.Key] = true
		codes[it.Code] = true
	}
	if !codes["ADR-001"] || !codes["ADR-002"] {
		t.Errorf("code legacy = %v, want ADR-001 & ADR-002", codes)
	}
	if dec.Decisions[0].Title != "Pakai SQLite" || len(dec.Decisions[0].Alternatives) != 1 {
		t.Errorf("item legacy pertama = %+v", dec.Decisions[0])
	}
	for _, id := range []string{"dec-1", "dec-2"} {
		var key string
		if err := env.db.QueryRowContext(env.ctx,
			`SELECT doc_key FROM architecture_decisions WHERE id = ?`, id).Scan(&key); err != nil || key == "" {
			t.Errorf("doc_key %s = %q, err=%v; want terisi", id, key, err)
		}
	}

	var st StructureDoc
	if err := json.Unmarshal(docs[1].Content, &st); err != nil {
		t.Fatalf("unmarshal structure: %v", err)
	}
	if len(st.Modules) != 1 || st.Modules[0].Name != "Core" || st.Modules[0].Responsibility != "Logika inti" {
		t.Errorf("modules = %+v", st.Modules)
	}
	if len(st.Entries) != 0 {
		t.Errorf("entries legacy harus kosong: %+v", st.Entries)
	}
	var modKey, folderPath string
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT doc_key, folder_path FROM architecture_modules WHERE id = 'mod-1'`).Scan(&modKey, &folderPath); err != nil || modKey == "" || folderPath != "" {
		t.Errorf("module legacy doc_key=%q folder_path=%q err=%v", modKey, folderPath, err)
	}

	var dbd DBDiagramDoc
	if err := json.Unmarshal(docs[2].Content, &dbd); err != nil {
		t.Fatalf("unmarshal db_diagram: %v", err)
	}
	if dbd.Title != "ER Database" || !strings.HasPrefix(dbd.Source, "erDiagram") {
		t.Errorf("db_diagram = %+v", dbd)
	}
	var erKey, flowKey string
	if err := env.db.QueryRowContext(env.ctx, `SELECT doc_key FROM architecture_diagrams WHERE id = 'diag-er'`).Scan(&erKey); err != nil || erKey != "db_diagram" {
		t.Errorf("doc_key diagram ER = %q, err=%v; want db_diagram", erKey, err)
	}
	if err := env.db.QueryRowContext(env.ctx, `SELECT doc_key FROM architecture_diagrams WHERE id = 'diag-flow'`).Scan(&flowKey); err != nil || flowKey != "" {
		t.Errorf("doc_key diagram flowchart = %q, err=%v; want kosong", flowKey, err)
	}

	// Panggilan ulang tidak menggandakan item seeded.
	again, err := env.svc.GetDocuments(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetDocuments ulang: %v", err)
	}
	var decAgain DecisionsDoc
	if err := json.Unmarshal(again[0].Content, &decAgain); err != nil || len(decAgain.Decisions) != 2 {
		t.Errorf("decisions setelah panggilan ulang = %d, err=%v", len(decAgain.Decisions), err)
	}
}

func TestListDocumentMessagesOrderedAndValidatesTab(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Pesan")

	docs, err := env.svc.GetDocuments(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	msgs, err := env.svc.ListDocumentMessages(env.ctx, projectID, DocTabDecisions)
	if err != nil {
		t.Fatalf("ListDocumentMessages kosong: %v", err)
	}
	if len(msgs) != 0 {
		t.Fatalf("messages awal = %d, want 0", len(msgs))
	}

	env.insertRaw(t, `INSERT INTO architecture_document_messages(id, document_id, role, content, meta_json, created_at)
		VALUES ('m2', ?, 'assistant', 'Balasan', '{"taskId":"t1"}', '2026-12-26T01:00:02Z')`, docs[0].ID)
	env.insertRaw(t, `INSERT INTO architecture_document_messages(id, document_id, role, content, meta_json, created_at)
		VALUES ('m1', ?, 'user', 'Revisi', '{}', '2026-12-26T01:00:01Z')`, docs[0].ID)
	msgs, err = env.svc.ListDocumentMessages(env.ctx, projectID, DocTabDecisions)
	if err != nil {
		t.Fatalf("ListDocumentMessages: %v", err)
	}
	if len(msgs) != 2 || msgs[0].ID != "m1" || msgs[0].Role != "user" || msgs[1].ID != "m2" || msgs[1].Meta["taskId"] != "t1" {
		t.Fatalf("messages = %+v", msgs)
	}

	if _, err := env.svc.ListDocumentMessages(env.ctx, projectID, "bogus"); err == nil {
		t.Fatal("tab invalid harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	if _, err := env.svc.ListDocumentMessages(env.ctx, "proyek-tidak-ada", DocTabDecisions); err == nil {
		t.Fatal("proyek tidak ada harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := env.svc.GetDocument(env.ctx, projectID, "bogus"); err == nil {
		t.Fatal("GetDocument tab invalid harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
}

func TestGetDocumentsSeedsCaseVariantModuleNames(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Modul Case")
	now := db.NowUTC()
	env.insertRaw(t, `INSERT INTO architecture_modules(id, project_id, name, description, responsibility, depends_on_json, created_at, updated_at)
		VALUES ('mod-a', ?, 'Auth', 'A', 'a', '[]', ?, ?)`, projectID, now, now)
	env.insertRaw(t, `INSERT INTO architecture_modules(id, project_id, name, description, responsibility, depends_on_json, created_at, updated_at)
		VALUES ('mod-b', ?, 'auth', 'B', 'b', '[]', ?, ?)`, projectID, now, now)

	docs, err := env.svc.GetDocuments(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetDocuments dengan nama modul beda case: %v", err)
	}
	var st StructureDoc
	if err := json.Unmarshal(docs[1].Content, &st); err != nil {
		t.Fatalf("unmarshal structure: %v", err)
	}
	if len(st.Modules) != 1 {
		t.Fatalf("modules seeded = %d, want 1 (dedupe case-insensitive)", len(st.Modules))
	}
	var keyA, keyB string
	if err := env.db.QueryRowContext(env.ctx, `SELECT doc_key FROM architecture_modules WHERE id = 'mod-a'`).Scan(&keyA); err != nil {
		t.Fatalf("query mod-a: %v", err)
	}
	if err := env.db.QueryRowContext(env.ctx, `SELECT doc_key FROM architecture_modules WHERE id = 'mod-b'`).Scan(&keyB); err != nil {
		t.Fatalf("query mod-b: %v", err)
	}
	if keyA == "" || keyB != "" {
		t.Errorf("doc_key mod-a=%q mod-b=%q, want mod-a terikat dan mod-b legacy", keyA, keyB)
	}
}

func TestGetDocumentsSeedsLegacyModuleDependsOnCaseInsensitive(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Dependensi Legacy")
	now := db.NowUTC()
	env.insertRaw(t, `INSERT INTO architecture_modules(id, project_id, name, description, responsibility, depends_on_json, created_at, updated_at)
		VALUES ('mod-core', ?, 'Core', 'Inti', 'Inti', '[]', ?, ?)`, projectID, now, now)
	env.insertRaw(t, `INSERT INTO architecture_modules(id, project_id, name, description, responsibility, depends_on_json, created_at, updated_at)
		VALUES ('mod-auth', ?, 'Auth', 'Auth', 'Auth', '["core"]', ?, ?)`, projectID, now, now)
	docs, err := env.svc.GetDocuments(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	var st StructureDoc
	if err := json.Unmarshal(docs[1].Content, &st); err != nil {
		t.Fatalf("unmarshal structure: %v", err)
	}
	if len(st.Modules) != 2 || len(st.Modules[1].DependsOn) != 1 || st.Modules[1].DependsOn[0] != "Core" {
		t.Errorf("dependsOn legacy harus dikanonikkan: %+v", st.Modules)
	}
}
