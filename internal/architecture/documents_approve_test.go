package architecture

import (
	"encoding/json"
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func setDraftDocContent(t *testing.T, env *testEnv, projectID, tab, raw string) Document {
	t.Helper()
	doc := mustDoc(t, env, projectID, tab)
	updates := map[string]json.RawMessage{tab: json.RawMessage(raw)}
	base := map[string]int{tab: doc.Version}
	baseAt := map[string]string{tab: doc.RevisionToken()}
	if _, err := env.svc.ApplyDiscussionSync(env.ctx, projectID, updates, base, baseAt); err != nil {
		t.Fatalf("set draft content %s: %v", tab, err)
	}
	return mustDoc(t, env, projectID, tab)
}

func reopenAndApplyDoc(t *testing.T, env *testEnv, projectID, tab string, baseVersion int, raw string) Document {
	t.Helper()
	started, _, err := env.svc.StartDocumentRevision(env.ctx, projectID, tab, "revisi dokumen")
	if err != nil {
		t.Fatalf("StartDocumentRevision: %v", err)
	}
	if baseVersion != started.Version {
		t.Fatalf("baseVersion %d != started.Version %d", baseVersion, started.Version)
	}
	doc, _, err := env.svc.ApplyDocumentRevision(env.ctx, projectID, tab, started.Version, started.RevisionToken(), "diperbarui", json.RawMessage(raw), "task-test")
	if err != nil {
		t.Fatalf("ApplyDocumentRevision: %v", err)
	}
	return doc
}

func TestApproveRejectsEmptyAndAlreadyFinal(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Approve")

	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions); err == nil {
		t.Fatal("dokumen kosong tidak boleh disetujui")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}

	setDraftDocContent(t, env, projectID, DocTabDecisions, decisionsSatu)
	doc, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions)
	if err != nil {
		t.Fatalf("ApproveDocument: %v", err)
	}
	if doc.Status != DocStatusFinal || doc.ApprovedAt == "" || doc.Version != 1 {
		t.Errorf("dokumen final = %+v", doc)
	}
	if n := env.countRows(t, "architecture_document_versions", "document_id = ? AND version = 1", doc.ID); n != 1 {
		t.Errorf("snapshot v1 = %d, want 1", n)
	}
	if n := env.countRows(t, "audit_logs", "project_id = ? AND action = 'architecture.document.approve'", projectID); n != 1 {
		t.Errorf("audit approve = %d, want 1", n)
	}
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions); err == nil {
		t.Fatal("approve ulang dokumen final harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
}

func TestApproveDecisionsSyncsByKeyPreservingIDAndCode(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Sync Decisions")
	setDraftDocContent(t, env, projectID, DocTabDecisions, `{"decisions":[
		{"key":"a","title":"A","description":"d","rationale":"r","alternatives":[]},
		{"key":"b","title":"B","description":"d","rationale":"r","alternatives":[]}
	]}`)
	doc, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions)
	if err != nil {
		t.Fatalf("approve v1: %v", err)
	}
	type row struct {
		id, code, title, status, docKey string
		version                         int
		approvedAt                      string
	}
	load := func() []row {
		rows, err := env.db.QueryContext(env.ctx, `
			SELECT id, decision_code, title, status, COALESCE(doc_key,''), version, COALESCE(approved_at,'')
			FROM architecture_decisions WHERE project_id = ? ORDER BY decision_code`, projectID)
		if err != nil {
			t.Fatalf("query decisions: %v", err)
		}
		defer rows.Close()
		var out []row
		for rows.Next() {
			var r row
			if err := rows.Scan(&r.id, &r.code, &r.title, &r.status, &r.docKey, &r.version, &r.approvedAt); err != nil {
				t.Fatalf("scan: %v", err)
			}
			out = append(out, r)
		}
		return out
	}
	rows := load()
	if len(rows) != 2 || rows[0].code != "ADR-001" || rows[1].code != "ADR-002" {
		t.Fatalf("rows v1 = %+v", rows)
	}
	for i, r := range rows {
		if r.status != DecisionApproved || r.version != 1 || r.approvedAt == "" {
			t.Errorf("row[%d] = %+v", i, r)
		}
	}
	if rows[0].docKey != "a" || rows[1].docKey != "b" {
		t.Errorf("doc_key = %q, %q", rows[0].docKey, rows[1].docKey)
	}
	idA := rows[0].id

	reopenAndApplyDoc(t, env, projectID, DocTabDecisions, 1, `{"decisions":[
		{"key":"a","title":"A2","description":"d2","rationale":"r2","alternatives":["X"]},
		{"key":"c","title":"C","description":"d","rationale":"r","alternatives":[]}
	]}`)
	doc, err = env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions)
	if err != nil {
		t.Fatalf("approve v2: %v", err)
	}
	if doc.Version != 2 {
		t.Errorf("doc version = %d, want 2", doc.Version)
	}
	rows = load()
	if len(rows) != 2 {
		t.Fatalf("rows v2 = %+v", rows)
	}
	if rows[0].id != idA || rows[0].code != "ADR-001" || rows[0].title != "A2" {
		t.Errorf("baris A berubah identitas: %+v", rows[0])
	}
	if rows[0].version != 2 || rows[1].code != "ADR-003" || rows[1].title != "C" {
		t.Errorf("rows v2 = %+v", rows)
	}
	if n := env.countRows(t, "architecture_document_versions", "document_id = ?", doc.ID); n != 2 {
		t.Errorf("snapshot = %d, want 2", n)
	}
}

func TestApproveDecisionsKeyChangeFallsBackToCode(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Rekey")
	setDraftDocContent(t, env, projectID, DocTabDecisions, `{"decisions":[
		{"key":"lama","title":"Pakai SQLite","description":"d","rationale":"r","alternatives":[]}
	]}`)
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions); err != nil {
		t.Fatalf("approve v1: %v", err)
	}
	var oldID, oldCode string
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT id, decision_code FROM architecture_decisions WHERE project_id = ? AND doc_key = 'lama'`, projectID).
		Scan(&oldID, &oldCode); err != nil {
		t.Fatalf("query lama: %v", err)
	}
	reopenAndApplyDoc(t, env, projectID, DocTabDecisions, 1, `{"decisions":[
		{"key":"baru","code":"`+oldCode+`","title":"Pakai SQLite Baru","description":"d","rationale":"r","alternatives":[]}
	]}`)
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions); err != nil {
		t.Fatalf("approve v2: %v", err)
	}
	var id, code, docKey, title string
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT id, decision_code, doc_key, title FROM architecture_decisions WHERE project_id = ?`, projectID).
		Scan(&id, &code, &docKey, &title); err != nil {
		t.Fatalf("query v2: %v", err)
	}
	if id != oldID || code != oldCode || docKey != "baru" || title != "Pakai SQLite Baru" {
		t.Errorf("fallback code gagal: id=%q code=%q docKey=%q title=%q", id, code, docKey, title)
	}
}

func setupLockedDecisionEnv(t *testing.T, name string) (*testEnv, string, Document, Decision, DecisionDocItem) {
	t.Helper()
	env := newTestEnv(t)
	projectID := env.createProject(t, name)
	dec, err := env.svc.CreateDecision(env.ctx, projectID, DecisionInput{
		Title: "Pakai SQLite", Description: "Database lokal", Rationale: "Ringan",
	})
	if err != nil {
		t.Fatalf("CreateDecision: %v", err)
	}
	docs, err := env.svc.GetDocuments(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	if _, err := env.svc.SetDecisionStatus(env.ctx, projectID, dec.ID, DecisionApproved); err != nil {
		t.Fatalf("approve decision: %v", err)
	}
	locked, err := env.svc.SetDecisionStatus(env.ctx, projectID, dec.ID, DecisionLocked)
	if err != nil {
		t.Fatalf("lock decision: %v", err)
	}
	var d DecisionsDoc
	if err := json.Unmarshal(docs[0].Content, &d); err != nil || len(d.Decisions) != 1 {
		t.Fatalf("decisions content = %s err=%v", docs[0].Content, err)
	}
	return env, projectID, docs[0], locked, d.Decisions[0]
}

func TestApproveDecisionsLockedGuard(t *testing.T) {
	t.Run("unchanged locked allowed", func(t *testing.T) {
		env, projectID, _, locked, _ := setupLockedDecisionEnv(t, "Proyek Locked Sama")
		doc, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions)
		if err != nil {
			t.Fatalf("approve dengan locked tidak berubah: %v", err)
		}
		if doc.Status != DocStatusFinal {
			t.Errorf("status = %s", doc.Status)
		}
		var status string
		if err := env.db.QueryRowContext(env.ctx, `SELECT status FROM architecture_decisions WHERE id = ?`, locked.ID).Scan(&status); err != nil || status != DecisionLocked {
			t.Errorf("status locked = %q, err=%v; want locked", status, err)
		}
	})

	t.Run("changed locked rejected and rollback", func(t *testing.T) {
		env, projectID, _, locked, item := setupLockedDecisionEnv(t, "Proyek Locked Ubah")
		changed := DecisionsDoc{Decisions: []DecisionDocItem{{
			Key: item.Key, Code: item.Code, Title: "Judul Baru", Description: item.Description,
			Rationale: item.Rationale, Alternatives: item.Alternatives,
		}}}
		raw, _ := json.Marshal(changed)
		setDraftDocContent(t, env, projectID, DocTabDecisions, string(raw))

		_, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions)
		if err == nil {
			t.Fatal("mengubah keputusan locked harus ditolak")
		}
		requireCode(t, err, apperr.CodeValInvalid)
		if !strings.Contains(err.Error(), "terkunci") || !strings.Contains(err.Error(), locked.DecisionCode) {
			t.Errorf("pesan error = %q", err.Error())
		}
		after := mustDoc(t, env, projectID, DocTabDecisions)
		if after.Status != DocStatusDraft || env.countRows(t, "architecture_document_versions", "document_id = ?", after.ID) != 0 {
			t.Errorf("rollback gagal: doc %+v", after)
		}
		if env.countRows(t, "audit_logs", "project_id = ? AND action = 'architecture.document.approve'", projectID) != 0 {
			t.Error("audit approve tercatat padahal gagal")
		}
		var title, status string
		if err := env.db.QueryRowContext(env.ctx, `SELECT title, status FROM architecture_decisions WHERE id = ?`, locked.ID).Scan(&title, &status); err != nil {
			t.Fatalf("query locked: %v", err)
		}
		if title != "Pakai SQLite" || status != DecisionLocked {
			t.Errorf("baris locked berubah: title=%q status=%q", title, status)
		}
	})

	t.Run("removed locked rejected", func(t *testing.T) {
		env, projectID, _, locked, _ := setupLockedDecisionEnv(t, "Proyek Locked Hapus")
		// Sertakan item lain agar dokumen tidak kosong; item locked dihilangkan.
		setDraftDocContent(t, env, projectID, DocTabDecisions, `{"decisions":[
			{"key":"lain","title":"Lain","description":"","rationale":"","alternatives":[]}
		]}`)
		_, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions)
		if err == nil {
			t.Fatal("menghapus keputusan locked harus ditolak")
		}
		requireCode(t, err, apperr.CodeValInvalid)
		if !strings.Contains(err.Error(), "terkunci") || !strings.Contains(err.Error(), locked.DecisionCode) {
			t.Errorf("pesan error = %q", err.Error())
		}
		var status string
		_ = env.db.QueryRowContext(env.ctx, `SELECT status FROM architecture_decisions WHERE id = ?`, locked.ID).Scan(&status)
		if status != DecisionLocked {
			t.Errorf("keputusan locked hilang/berubah: status=%q", status)
		}
	})

	t.Run("rekeyed locked rejected", func(t *testing.T) {
		env, projectID, _, _, item := setupLockedDecisionEnv(t, "Proyek Locked Rekey")
		rekey := DecisionsDoc{Decisions: []DecisionDocItem{{
			Key: "key-baru", Code: item.Code, Title: item.Title, Description: item.Description,
			Rationale: item.Rationale, Alternatives: item.Alternatives,
		}}}
		raw, _ := json.Marshal(rekey)
		setDraftDocContent(t, env, projectID, DocTabDecisions, string(raw))
		_, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions)
		if err == nil {
			t.Fatal("rekey keputusan locked harus ditolak")
		}
		requireCode(t, err, apperr.CodeValInvalid)
		if !strings.Contains(err.Error(), "terkunci") {
			t.Errorf("pesan error = %q", err.Error())
		}
	})
}

func TestApproveDecisionsLeavesLegacyRowsUntouched(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Legacy")
	if _, err := env.svc.GetDocuments(env.ctx, projectID); err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	legacy, err := env.svc.CreateDecision(env.ctx, projectID, DecisionInput{Title: "Legacy", Description: "d", Rationale: "r"})
	if err != nil {
		t.Fatalf("CreateDecision: %v", err)
	}
	setDraftDocContent(t, env, projectID, DocTabDecisions, `{"decisions":[
		{"key":"managed","title":"Managed","description":"d","rationale":"r","alternatives":[]}
	]}`)
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions); err != nil {
		t.Fatalf("approve: %v", err)
	}
	var legacyKey, legacyStatus, managedCode string
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT COALESCE(doc_key,''), status FROM architecture_decisions WHERE id = ?`, legacy.ID).
		Scan(&legacyKey, &legacyStatus); err != nil {
		t.Fatalf("query legacy: %v", err)
	}
	if legacyKey != "" || legacyStatus != DecisionDraft {
		t.Errorf("legacy berubah: doc_key=%q status=%q", legacyKey, legacyStatus)
	}
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT decision_code FROM architecture_decisions WHERE project_id = ? AND doc_key = 'managed'`, projectID).
		Scan(&managedCode); err != nil || managedCode != "ADR-002" {
		t.Errorf("managed code = %q err=%v, want ADR-002", managedCode, err)
	}
}

const structureDua = `{"summary":"S2","entries":[{"path":"cmd","type":"folder","description":"Entry"}],"modules":[
	{"key":"auth","name":"Auth","folder":"internal/auth2","description":"Auth desc","responsibility":"Auth baru","dependsOn":[]},
	{"key":"user-baru","name":"User","folder":"internal/user","description":"User desc","responsibility":"User baru","dependsOn":["Auth"]}
]}`
const structureTiga = `{"summary":"S3","entries":[{"path":"cmd","type":"folder","description":"Entry"}],"modules":[
	{"key":"auth","name":"Auth","folder":"internal/security","description":"Auth desc","responsibility":"Auth baru","dependsOn":[]}
]}`

func TestApproveStructureSyncsModules(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Struktur")
	setDraftDocContent(t, env, projectID, DocTabStructure, `{"summary":"S1","entries":[{"path":"internal","type":"folder","description":"Kode"}],"modules":[
		{"key":"auth","name":"Auth","folder":"internal/auth","description":"Auth desc","responsibility":"Auth","dependsOn":[]},
		{"key":"user","name":"User","folder":"internal/user","description":"User desc","responsibility":"User","dependsOn":["Auth"]}
	]}`)
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabStructure); err != nil {
		t.Fatalf("approve v1: %v", err)
	}
	type mod struct{ id, name, folder, deps, docKey string }
	load := func() map[string]mod {
		rows, err := env.db.QueryContext(env.ctx, `
			SELECT id, name, folder_path, depends_on_json, COALESCE(doc_key,'')
			FROM architecture_modules WHERE project_id = ?`, projectID)
		if err != nil {
			t.Fatalf("query modules: %v", err)
		}
		defer rows.Close()
		out := map[string]mod{}
		for rows.Next() {
			var m mod
			if err := rows.Scan(&m.id, &m.name, &m.folder, &m.deps, &m.docKey); err != nil {
				t.Fatalf("scan: %v", err)
			}
			out[m.name] = m
		}
		return out
	}
	mods := load()
	if len(mods) != 2 {
		t.Fatalf("modules = %+v", mods)
	}
	authID, userID := mods["Auth"].id, mods["User"].id
	if mods["Auth"].folder != "internal/auth" || mods["Auth"].docKey != "auth" || mods["User"].deps != `["Auth"]` {
		t.Errorf("modul v1 = %+v", mods)
	}

	reopenAndApplyDoc(t, env, projectID, DocTabStructure, 1, structureDua)
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabStructure); err != nil {
		t.Fatalf("approve v2: %v", err)
	}
	mods = load()
	if len(mods) != 2 || mods["Auth"].id != authID || mods["User"].id != userID {
		t.Errorf("identitas modul berubah: %+v", mods)
	}
	if mods["Auth"].folder != "internal/auth2" || mods["User"].docKey != "user-baru" || mods["User"].deps != `["Auth"]` {
		t.Errorf("modul v2 = %+v", mods)
	}
	doc := mustDoc(t, env, projectID, DocTabStructure)
	var st StructureDoc
	if err := json.Unmarshal(doc.Content, &st); err != nil || len(st.Entries) != 1 || st.Entries[0].Path != "cmd" {
		t.Errorf("entri folder di dokumen = %+v err=%v", st.Entries, err)
	}

	reopenAndApplyDoc(t, env, projectID, DocTabStructure, 2, structureTiga)
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabStructure); err != nil {
		t.Fatalf("approve v3: %v", err)
	}
	mods = load()
	if len(mods) != 1 || mods["Auth"].id != authID || mods["Auth"].folder != "internal/security" {
		t.Errorf("modul v3 = %+v", mods)
	}
}

func TestApproveStructureRejectsLegacyModuleNameConflict(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Konflik Modul")
	if _, err := env.svc.GetDocuments(env.ctx, projectID); err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	legacy, err := env.svc.CreateModule(env.ctx, projectID, ModuleInput{Name: "Shared", Description: "lama", Responsibility: "lama"})
	if err != nil {
		t.Fatalf("CreateModule: %v", err)
	}
	// Tambah managed module lain agar rollback terlihat.
	setDraftDocContent(t, env, projectID, DocTabStructure, `{"summary":"","entries":[{"path":"a","type":"folder","description":""}],"modules":[
		{"key":"core","name":"Core","folder":"a","description":"","responsibility":"inti","dependsOn":[]}
	]}`)
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabStructure); err != nil {
		t.Fatalf("approve awal: %v", err)
	}
	// Draft v2: Core diubah, tambah Shared yang bentrok dengan baris legacy.
	reopenAndApplyDoc(t, env, projectID, DocTabStructure, 1, `{"summary":"","entries":[{"path":"b","type":"folder","description":""}],"modules":[
		{"key":"core","name":"Core","folder":"b","description":"","responsibility":"inti baru","dependsOn":[]},
		{"key":"shared","name":"shared","folder":"b","description":"","responsibility":"x","dependsOn":[]}
	]}`)
	_, err = env.svc.ApproveDocument(env.ctx, projectID, DocTabStructure)
	if err == nil {
		t.Fatal("bentrok nama modul legacy harus ditolak")
	}
	requireCode(t, err, apperr.CodeValInvalid)
	if !strings.Contains(strings.ToLower(err.Error()), "modul") || !strings.Contains(strings.ToLower(err.Error()), "shared") {
		t.Errorf("pesan error = %q", err.Error())
	}
	doc := mustDoc(t, env, projectID, DocTabStructure)
	if doc.Status != DocStatusDraft || doc.Version != 2 {
		t.Errorf("dokumen = v%d %s, want draft v2", doc.Version, doc.Status)
	}
	if n := env.countRows(t, "architecture_document_versions", "document_id = ?", doc.ID); n != 1 {
		t.Errorf("snapshot = %d, want 1 (v1)", n)
	}
	var legacyKey string
	if err := env.db.QueryRowContext(env.ctx, `SELECT doc_key FROM architecture_modules WHERE id = ?`, legacy.ID).Scan(&legacyKey); err != nil || legacyKey != "" {
		t.Errorf("baris legacy berubah: doc_key=%q err=%v", legacyKey, err)
	}
	var coreFolder string
	if err := env.db.QueryRowContext(env.ctx, `SELECT folder_path FROM architecture_modules WHERE project_id = ? AND doc_key = 'core'`, projectID).Scan(&coreFolder); err != nil || coreFolder != "a" {
		t.Errorf("managed Core berubah padahal rollback: folder=%q err=%v", coreFolder, err)
	}
}

func TestApproveDBDiagramUpsertsSingleManagedRow(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Diagram")
	if _, err := env.svc.GetDocuments(env.ctx, projectID); err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	legacy, err := env.svc.CreateDiagram(env.ctx, projectID, DiagramInput{Title: "Alur", Kind: "mermaid", Source: "flowchart TD\n A-->B"})
	if err != nil {
		t.Fatalf("CreateDiagram: %v", err)
	}
	setDraftDocContent(t, env, projectID, DocTabDBDiagram, dbDiagramValid)
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDBDiagram); err != nil {
		t.Fatalf("approve v1: %v", err)
	}
	var id, kind, title, source string
	if err := env.db.QueryRowContext(env.ctx, `
		SELECT id, kind, title, source FROM architecture_diagrams
		WHERE project_id = ? AND doc_key = 'db_diagram'`, projectID).Scan(&id, &kind, &title, &source); err != nil {
		t.Fatalf("query managed: %v", err)
	}
	if kind != "mermaid" || title != "ERD" || !strings.HasPrefix(source, "erDiagram") {
		t.Errorf("managed diagram = %q %q %q", kind, title, source)
	}
	var legacyKey string
	if err := env.db.QueryRowContext(env.ctx, `SELECT doc_key FROM architecture_diagrams WHERE id = ?`, legacy.ID).Scan(&legacyKey); err != nil || legacyKey != "" {
		t.Errorf("diagram legacy berubah doc_key=%q err=%v", legacyKey, err)
	}

	reopenAndApplyDoc(t, env, projectID, DocTabDBDiagram, 1, `{"title":"ERD 2","source":"erDiagram\n  A ||--o{ B : has\n  B ||--o{ C : owns","notes":"n"}`)
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDBDiagram); err != nil {
		t.Fatalf("approve v2: %v", err)
	}
	var id2, title2 string
	if err := env.db.QueryRowContext(env.ctx, `
		SELECT id, title FROM architecture_diagrams WHERE project_id = ? AND doc_key = 'db_diagram'`, projectID).Scan(&id2, &title2); err != nil {
		t.Fatalf("query managed v2: %v", err)
	}
	if id2 != id || title2 != "ERD 2" {
		t.Errorf("managed v2 id=%q title=%q (want id %q)", id2, title2, id)
	}
	if n := env.countRows(t, "architecture_diagrams", "project_id = ? AND doc_key = 'db_diagram'", projectID); n != 1 {
		t.Errorf("baris managed = %d, want 1", n)
	}
}

func TestApproveDecisionsDoesNotAdoptLegacyByCode(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Kode Legacy")
	if _, err := env.svc.GetDocuments(env.ctx, projectID); err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	legacy, err := env.svc.CreateDecision(env.ctx, projectID, DecisionInput{Title: "Legacy Asli", Description: "lama", Rationale: "lama"})
	if err != nil {
		t.Fatalf("CreateDecision: %v", err)
	}
	setDraftDocContent(t, env, projectID, DocTabDecisions, `{"decisions":[
		{"key":"managed","code":"`+legacy.DecisionCode+`","title":"Dokumen Baru","description":"d","rationale":"r","alternatives":[]}
	]}`)
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions); err != nil {
		t.Fatalf("ApproveDocument: %v", err)
	}
	var legacyKey, legacyTitle, legacyStatus string
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT COALESCE(doc_key,''), title, status FROM architecture_decisions WHERE id = ?`, legacy.ID).
		Scan(&legacyKey, &legacyTitle, &legacyStatus); err != nil {
		t.Fatalf("query legacy: %v", err)
	}
	if legacyKey != "" || legacyTitle != "Legacy Asli" || legacyStatus != DecisionDraft {
		t.Errorf("baris legacy diadopsi/diubah: doc_key=%q title=%q status=%q", legacyKey, legacyTitle, legacyStatus)
	}
	var managedCode string
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT decision_code FROM architecture_decisions WHERE project_id = ? AND doc_key = 'managed'`, projectID).
		Scan(&managedCode); err != nil {
		t.Fatalf("query managed: %v", err)
	}
	if managedCode != "ADR-002" {
		t.Errorf("managed code = %q, want ADR-002", managedCode)
	}
}

func TestApproveDecisionsRefreshesKnowledgeIndex(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Knowledge")
	idx := &recordingIndexer{}
	env.svc.SetIndexer(idx)
	raw := `{"decisions":[
		{"key":"a","title":"A","description":"d","rationale":"r","alternatives":[]},
		{"key":"b","title":"B","description":"d","rationale":"r","alternatives":[]}
	]}`
	setDraftDocContent(t, env, projectID, DocTabDecisions, raw)
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions); err != nil {
		t.Fatalf("approve v1: %v", err)
	}
	rows, err := env.db.QueryContext(env.ctx,
		`SELECT id FROM architecture_decisions WHERE project_id = ? AND doc_key IN ('a','b')`, projectID)
	if err != nil {
		t.Fatalf("query decisions: %v", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan: %v", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) != 2 || len(idx.calls) < 2 {
		t.Fatalf("ids=%v refresh calls=%v", ids, idx.calls)
	}
	for _, id := range ids {
		found := false
		for _, call := range idx.calls {
			if call == projectID+"|decision|"+id {
				found = true
			}
		}
		if !found {
			t.Errorf("refreshKnowledge tidak dipanggil untuk %s: %v", id, idx.calls)
		}
	}

	idx.calls = nil
	reopenAndApplyDoc(t, env, projectID, DocTabDecisions, 1, `{"decisions":[
		{"key":"c","title":"C","description":"d","rationale":"r","alternatives":[]}
	]}`)
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions); err != nil {
		t.Fatalf("approve v2: %v", err)
	}
	for _, id := range ids {
		found := false
		for _, call := range idx.calls {
			if call == projectID+"|decision|"+id {
				found = true
			}
		}
		if !found {
			t.Errorf("refreshKnowledge tidak dipanggil untuk keputusan terhapus %s: %v", id, idx.calls)
		}
	}
}
