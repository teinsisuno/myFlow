package architecture

import (
	"encoding/json"
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

func mustDoc(t *testing.T, env *testEnv, projectID, tab string) Document {
	t.Helper()
	doc, err := env.svc.GetDocument(env.ctx, projectID, tab)
	if err != nil {
		t.Fatalf("GetDocument(%s): %v", tab, err)
	}
	return doc
}

func canonicalForTest(t *testing.T, tab, raw string) json.RawMessage {
	t.Helper()
	got, err := normalizeDocumentContent(tab, json.RawMessage(raw))
	if err != nil {
		t.Fatalf("normalize(%s): %v", tab, err)
	}
	return got
}

func seedFinalDocForTest(t *testing.T, env *testEnv, projectID, tab, content string) Document {
	t.Helper()
	doc := mustDoc(t, env, projectID, tab)
	canonical := canonicalForTest(t, tab, content)
	now := db.NowUTC()
	if _, err := env.db.ExecContext(env.ctx, `
		UPDATE architecture_documents SET status = 'final', approved_at = ?, content_json = ?, updated_at = ?
		WHERE id = ?`, now, string(canonical), now, doc.ID); err != nil {
		t.Fatalf("set final: %v", err)
	}
	if _, err := env.db.ExecContext(env.ctx, `
		INSERT INTO architecture_document_versions(id, document_id, version, content_json, approved_at)
		VALUES (?, ?, ?, ?, ?)`, db.NewID(), doc.ID, doc.Version, string(canonical), now); err != nil {
		t.Fatalf("insert snapshot: %v", err)
	}
	doc.Status = DocStatusFinal
	doc.ApprovedAt = now
	doc.Content = canonical
	return doc
}

const decisionsSatu = `{"decisions":[{"key":"sqlite","title":"Pakai SQLite","description":"Lokal","rationale":"Ringan","alternatives":["Postgres"]}]}`
const decisionsDua = `{"decisions":[{"key":"sqlite","title":"Pakai SQLite 2","description":"Lokal","rationale":"Ringan","alternatives":["Postgres"]}]}`
const decisionsTiga = `{"decisions":[{"key":"rest","title":"Pakai REST","description":"JSON","rationale":"Sederhana","alternatives":[]}]}`
const structureValid = `{"summary":"Struktur","entries":[{"path":"internal","type":"folder","description":"Kode"}],"modules":[{"key":"core","name":"Core","folder":"internal","description":"","responsibility":"Inti","dependsOn":[]}]}`
const structureAlt = `{"summary":"Struktur 2","entries":[{"path":"cmd","type":"folder","description":"Entry"}],"modules":[{"key":"main","name":"Main","folder":"cmd","description":"","responsibility":"Start","dependsOn":[]}]}`
const dbDiagramValid = `{"title":"ERD","source":"erDiagram\n  A ||--o{ B : has","notes":""}`

func TestRevisionKeepsVersionWhileDraft(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Revisi")
	doc := mustDoc(t, env, projectID, DocTabDecisions)

	started, _, err := env.svc.StartDocumentRevision(env.ctx, projectID, DocTabDecisions, "Tambah keputusan SQLite")
	if err != nil {
		t.Fatalf("Start #1: %v", err)
	}
	updated, assistant, err := env.svc.ApplyDocumentRevision(env.ctx, projectID, DocTabDecisions, started.Version, started.RevisionToken(), "Ditambahkan", json.RawMessage(decisionsSatu), "task-1")
	if err != nil {
		t.Fatalf("Apply #1: %v", err)
	}
	if updated.Version != 1 || updated.Status != DocStatusDraft {
		t.Fatalf("setelah revisi draft = v%d %s, want v1 draft", updated.Version, updated.Status)
	}
	if string(updated.Content) != string(canonicalForTest(t, DocTabDecisions, decisionsSatu)) {
		t.Errorf("content = %s", updated.Content)
	}
	if assistant.Role != "assistant" || assistant.Meta["changed"] != true || assistant.Meta["taskId"] != "task-1" {
		t.Errorf("assistant message = %+v", assistant)
	}

	started, _, err = env.svc.StartDocumentRevision(env.ctx, projectID, DocTabDecisions, "Ubah judul")
	if err != nil {
		t.Fatalf("Start #2: %v", err)
	}
	updated, _, err = env.svc.ApplyDocumentRevision(env.ctx, projectID, DocTabDecisions, started.Version, started.RevisionToken(), "Diubah", json.RawMessage(decisionsDua), "task-2")
	if err != nil {
		t.Fatalf("Apply #2: %v", err)
	}
	if updated.Version != 1 || updated.Status != DocStatusDraft {
		t.Fatalf("setelah revisi kedua = v%d %s, want v1 draft", updated.Version, updated.Status)
	}

	msgs, err := env.svc.ListDocumentMessages(env.ctx, projectID, DocTabDecisions)
	if err != nil {
		t.Fatalf("ListDocumentMessages: %v", err)
	}
	if len(msgs) != 4 {
		t.Fatalf("messages = %d, want 4", len(msgs))
	}
	wantRoles := []string{"user", "assistant", "user", "assistant"}
	for i, want := range wantRoles {
		if msgs[i].Role != want {
			t.Errorf("msg[%d].Role = %q, want %q", i, msgs[i].Role, want)
		}
	}
	if n := env.countRows(t, "architecture_document_versions", "document_id = ?", doc.ID); n != 0 {
		t.Errorf("snapshot versi saat draft = %d, want 0", n)
	}
}

func TestRevisionOnFinalBumpsVersionOnlyOnce(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Final")
	doc := seedFinalDocForTest(t, env, projectID, DocTabDecisions, decisionsSatu)

	started, _, err := env.svc.StartDocumentRevision(env.ctx, projectID, DocTabDecisions, "Ubah")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	updated, assistant, err := env.svc.ApplyDocumentRevision(env.ctx, projectID, DocTabDecisions, started.Version, started.RevisionToken(), "Diubah", json.RawMessage(decisionsDua), "task-1")
	if err != nil {
		t.Fatalf("Apply #1: %v", err)
	}
	if updated.Version != 2 || updated.Status != DocStatusDraft || updated.ApprovedAt != "" {
		t.Fatalf("setelah revisi final = v%d %s approved=%q, want draft v2", updated.Version, updated.Status, updated.ApprovedAt)
	}
	if assistant.Meta["changed"] != true {
		t.Errorf("meta assistant = %+v", assistant.Meta)
	}
	if n := env.countRows(t, "architecture_document_versions", "document_id = ?", doc.ID); n != 1 {
		t.Errorf("snapshot = %d, want 1 (v1 tetap ada)", n)
	}

	started, _, err = env.svc.StartDocumentRevision(env.ctx, projectID, DocTabDecisions, "Ubah lagi")
	if err != nil {
		t.Fatalf("Start #2: %v", err)
	}
	updated, _, err = env.svc.ApplyDocumentRevision(env.ctx, projectID, DocTabDecisions, started.Version, started.RevisionToken(), "Diubah lagi", json.RawMessage(decisionsTiga), "task-2")
	if err != nil {
		t.Fatalf("Apply #2: %v", err)
	}
	if updated.Version != 2 || updated.Status != DocStatusDraft {
		t.Fatalf("revisi dalam draft v2 = v%d %s, want tetap draft v2", updated.Version, updated.Status)
	}
	if n := env.countRows(t, "architecture_document_versions", "document_id = ?", doc.ID); n != 1 {
		t.Errorf("snapshot = %d, want 1", n)
	}
}

func TestRevisionNoopOnFinalStaysFinal(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Noop")
	doc := seedFinalDocForTest(t, env, projectID, DocTabDecisions, decisionsSatu)

	started, _, err := env.svc.StartDocumentRevision(env.ctx, projectID, DocTabDecisions, "Apakah sudah benar?")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	updated, assistant, err := env.svc.ApplyDocumentRevision(env.ctx, projectID, DocTabDecisions, started.Version, started.RevisionToken(), "Sudah benar", json.RawMessage(decisionsSatu), "task-noop")
	if err != nil {
		t.Fatalf("Apply noop: %v", err)
	}
	if updated.Status != DocStatusFinal || updated.Version != 1 {
		t.Fatalf("no-op mengubah status/versi: %+v", updated)
	}
	if updated.ApprovedAt != doc.ApprovedAt {
		t.Errorf("approvedAt berubah: %q -> %q", doc.ApprovedAt, updated.ApprovedAt)
	}
	if assistant.Meta["changed"] != false {
		t.Errorf("meta assistant = %+v, want changed=false", assistant.Meta)
	}
	if n := env.countRows(t, "architecture_document_versions", "document_id = ?", doc.ID); n != 1 {
		t.Errorf("snapshot = %d, want 1", n)
	}
	msgs, err := env.svc.ListDocumentMessages(env.ctx, projectID, DocTabDecisions)
	if err != nil || len(msgs) != 2 {
		t.Errorf("messages = %d, err=%v; want 2", len(msgs), err)
	}
}

func TestApplyRevisionStaleVersionRejected(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Stale")
	doc := seedFinalDocForTest(t, env, projectID, DocTabDecisions, decisionsSatu)

	started, _, err := env.svc.StartDocumentRevision(env.ctx, projectID, DocTabDecisions, "Ubah")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	_, _, err = env.svc.ApplyDocumentRevision(env.ctx, projectID, DocTabDecisions, 99, started.RevisionToken(), "Stale", json.RawMessage(decisionsDua), "task-stale")
	if err == nil {
		t.Fatal("baseVersion salah harus ditolak")
	}
	requireCode(t, err, apperr.CodeDBConflict)

	after := mustDoc(t, env, projectID, DocTabDecisions)
	if after.Status != DocStatusFinal || after.Version != 1 || string(after.Content) != string(doc.Content) {
		t.Errorf("dokumen berubah setelah konflik: %+v", after)
	}
	msgs, err := env.svc.ListDocumentMessages(env.ctx, projectID, DocTabDecisions)
	if err != nil || len(msgs) != 1 || msgs[0].Role != "user" {
		t.Errorf("messages setelah konflik = %+v, err=%v; want hanya pesan user", msgs, err)
	}
}

func TestStartDocumentRevisionValidatesInput(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Validasi")

	for name, msg := range map[string]string{
		"kosong":          strings.Repeat(" ", 5),
		"terlalu panjang": strings.Repeat("a", 8001),
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := env.svc.StartDocumentRevision(env.ctx, projectID, DocTabDecisions, msg)
			if err == nil {
				t.Fatal("input invalid harus ditolak")
			}
			requireCode(t, err, apperr.CodeValInvalid)
		})
	}
	_, _, err := env.svc.StartDocumentRevision(env.ctx, projectID, "bogus", "halo")
	requireCode(t, err, apperr.CodeValInvalid)

	doc, userMsg, err := env.svc.StartDocumentRevision(env.ctx, projectID, DocTabDBDiagram, "  tambah tabel  ")
	if err != nil {
		t.Fatalf("Start valid: %v", err)
	}
	if doc.Tab != DocTabDBDiagram || userMsg.Role != "user" || userMsg.Content != "tambah tabel" || userMsg.ID == "" {
		t.Errorf("hasil Start = doc %+v userMsg %+v", doc, userMsg)
	}
	msgs, err := env.svc.ListDocumentMessages(env.ctx, projectID, DocTabDBDiagram)
	if err != nil || len(msgs) != 1 || msgs[0].ID != userMsg.ID {
		t.Errorf("pesan user tidak tersimpan: %+v, err=%v", msgs, err)
	}
}

func TestApplyDiscussionSyncDraftOnlyAndAllOrNothing(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Sync")
	docs, err := env.svc.GetDocuments(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	if len(docs) != 3 {
		t.Fatalf("docs = %d", len(docs))
	}

	updates := map[string]json.RawMessage{
		DocTabDecisions: json.RawMessage(decisionsSatu),
		DocTabStructure: json.RawMessage(structureValid),
	}
	base := map[string]int{DocTabDecisions: 1, DocTabStructure: 1}
	baseAt := map[string]string{DocTabDecisions: docs[0].RevisionToken(), DocTabStructure: docs[1].RevisionToken()}
	updated, err := env.svc.ApplyDiscussionSync(env.ctx, projectID, updates, base, baseAt)
	if err != nil || updated != 2 {
		t.Fatalf("ApplyDiscussionSync = %d, %v; want 2", updated, err)
	}
	dec := mustDoc(t, env, projectID, DocTabDecisions)
	st := mustDoc(t, env, projectID, DocTabStructure)
	if dec.Version != 1 || dec.Status != DocStatusDraft || string(dec.Content) != string(canonicalForTest(t, DocTabDecisions, decisionsSatu)) {
		t.Errorf("decisions setelah sync = v%d %s %s", dec.Version, dec.Status, dec.Content)
	}
	if st.Version != 1 || st.Status != DocStatusDraft || string(st.Content) != string(canonicalForTest(t, DocTabStructure, structureValid)) {
		t.Errorf("structure setelah sync = v%d %s %s", st.Version, st.Status, st.Content)
	}

	// Tandai structure final: sync tidak boleh mengubahnya.
	seedFinalDocForTest(t, env, projectID, DocTabStructure, structureValid)
	updates = map[string]json.RawMessage{
		DocTabDecisions: json.RawMessage(decisionsDua),
		DocTabStructure: json.RawMessage(structureAlt),
	}
	docsNow, err := env.svc.GetDocuments(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetDocuments sebelum sync 2: %v", err)
	}
	baseAt = map[string]string{DocTabDecisions: docsNow[0].RevisionToken(), DocTabStructure: docsNow[1].RevisionToken()}
	updated, err = env.svc.ApplyDiscussionSync(env.ctx, projectID, updates, base, baseAt)
	if err != nil || updated != 1 {
		t.Fatalf("sync dengan structure final = %d, %v; want 1", updated, err)
	}
	dec = mustDoc(t, env, projectID, DocTabDecisions)
	st = mustDoc(t, env, projectID, DocTabStructure)
	if string(dec.Content) != string(canonicalForTest(t, DocTabDecisions, decisionsDua)) {
		t.Errorf("decisions tidak terupdate: %s", dec.Content)
	}
	if st.Status != DocStatusFinal || string(st.Content) != string(canonicalForTest(t, DocTabStructure, structureValid)) {
		t.Errorf("structure final berubah: %+v", st)
	}

	// Satu konten invalid → seluruh sync ditolak, decisions tidak berubah.
	before := string(dec.Content)
	updates = map[string]json.RawMessage{
		DocTabDecisions: json.RawMessage(decisionsTiga),
		DocTabDBDiagram: json.RawMessage(`{"title":"X","source":"flowchart TD\n A-->B","notes":""}`),
	}
	base = map[string]int{DocTabDecisions: 1, DocTabDBDiagram: 1}
	docsNow, err = env.svc.GetDocuments(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetDocuments sebelum sync invalid: %v", err)
	}
	baseAt = map[string]string{DocTabDecisions: docsNow[0].RevisionToken(), DocTabDBDiagram: docsNow[2].RevisionToken()}
	_, err = env.svc.ApplyDiscussionSync(env.ctx, projectID, updates, base, baseAt)
	if err == nil {
		t.Fatal("update invalid harus gagal")
	}
	requireCode(t, err, apperr.CodeValInvalid)
	dec = mustDoc(t, env, projectID, DocTabDecisions)
	if string(dec.Content) != before {
		t.Errorf("decisions berubah padahal sync gagal: %s", dec.Content)
	}

	// baseVersion tidak cocok → dilewati.
	updated, err = env.svc.ApplyDiscussionSync(env.ctx, projectID, map[string]json.RawMessage{
		DocTabDecisions: json.RawMessage(decisionsTiga),
	}, map[string]int{DocTabDecisions: 99}, map[string]string{DocTabDecisions: docsNow[0].RevisionToken()})
	if err != nil || updated != 0 {
		t.Fatalf("sync stale = %d, %v; want 0, nil", updated, err)
	}

	// Tab tak dikenal ditolak.
	_, err = env.svc.ApplyDiscussionSync(env.ctx, projectID, map[string]json.RawMessage{
		"bogus": json.RawMessage(`{}`),
	}, map[string]int{"bogus": 1}, map[string]string{"bogus": "x"})
	requireCode(t, err, apperr.CodeValInvalid)
}

func TestApplyRevisionStaleAfterApproveRejected(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Balapan")
	setDraftDocContent(t, env, projectID, DocTabDecisions, decisionsSatu)
	started, _, err := env.svc.StartDocumentRevision(env.ctx, projectID, DocTabDecisions, "Ubah judul")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions); err != nil {
		t.Fatalf("Approve di tengah revisi: %v", err)
	}
	_, _, err = env.svc.ApplyDocumentRevision(env.ctx, projectID, DocTabDecisions, started.Version, started.RevisionToken(), "Telat", json.RawMessage(decisionsDua), "task-late")
	if err == nil {
		t.Fatal("revisi basi setelah approve harus ditolak")
	}
	requireCode(t, err, apperr.CodeDBConflict)

	after := mustDoc(t, env, projectID, DocTabDecisions)
	if after.Status != DocStatusFinal || after.Version != 1 ||
		string(after.Content) != string(canonicalForTest(t, DocTabDecisions, decisionsSatu)) {
		t.Errorf("dokumen final tertimpa revisi basi: %+v", after)
	}
	msgs, err := env.svc.ListDocumentMessages(env.ctx, projectID, DocTabDecisions)
	if err != nil || len(msgs) != 1 || msgs[0].Role != "user" {
		t.Errorf("messages setelah konflik = %+v, err=%v", msgs, err)
	}
}

func TestApplyRevisionStaleAfterResetRejected(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Reset Balapan")
	started, _, err := env.svc.StartDocumentRevision(env.ctx, projectID, DocTabDecisions, "Revisi lama")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := env.svc.ResetArchitecture(env.ctx, projectID); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	_, _, err = env.svc.ApplyDocumentRevision(env.ctx, projectID, DocTabDecisions, started.Version, started.RevisionToken(), "Telat", json.RawMessage(decisionsSatu), "task-after-reset")
	if err == nil {
		t.Fatal("revisi dari sebelum reset harus ditolak")
	}
	requireCode(t, err, apperr.CodeDBConflict)
	after := mustDoc(t, env, projectID, DocTabDecisions)
	if after.Version != 1 || after.Status != DocStatusDraft || string(after.Content) != `{"decisions":[]}` {
		t.Errorf("dokumen baru setelah reset tertimpa: %+v", after)
	}
}

func TestApplyDiscussionSyncStaleUpdatedAtRejected(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek Sync Stale")
	docs, err := env.svc.GetDocuments(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	updates := map[string]json.RawMessage{DocTabDecisions: json.RawMessage(decisionsSatu)}
	versions := map[string]int{DocTabDecisions: docs[0].Version}
	staleAt := map[string]string{DocTabDecisions: docs[0].RevisionToken()}
	if updated, err := env.svc.ApplyDiscussionSync(env.ctx, projectID, updates, versions, staleAt); err != nil || updated != 1 {
		t.Fatalf("sync pertama = %d, %v", updated, err)
	}
	_, err = env.svc.ApplyDiscussionSync(env.ctx, projectID, map[string]json.RawMessage{
		DocTabDecisions: json.RawMessage(decisionsDua),
	}, versions, staleAt)
	if err == nil {
		t.Fatal("sync dengan updatedAt basi harus ditolak")
	}
	requireCode(t, err, apperr.CodeDBConflict)
	after := mustDoc(t, env, projectID, DocTabDecisions)
	if string(after.Content) != string(canonicalForTest(t, DocTabDecisions, decisionsSatu)) {
		t.Errorf("konten tertimpa sync basi: %s", after.Content)
	}
}
