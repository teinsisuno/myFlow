package architecture

import (
	"encoding/json"
	"strings"
	"testing"
)

const testDecisionsJSON = `{"decisions":[{"key":"pakai-sqlite","code":"ADR-001","title":"Pakai SQLite","description":"Database lokal","rationale":"Ringan","alternatives":["postgres"]}]}`

func TestApplyConvertedDraftReplacesDraft(t *testing.T) {
	env := newTestEnv(t)
	pid := env.createProject(t, "Convert")
	before, err := env.svc.GetDocument(env.ctx, pid, DocTabDecisions)
	if err != nil {
		t.Fatalf("GetDocument: %v", err)
	}

	doc, updated, err := env.svc.ApplyConvertedDraft(env.ctx, pid, DocTabDecisions, json.RawMessage(testDecisionsJSON))
	if err != nil {
		t.Fatalf("ApplyConvertedDraft: %v", err)
	}
	if !updated {
		t.Fatal("updated harus true untuk draft")
	}
	if doc.ID != before.ID || doc.Status != DocStatusDraft || doc.Version != 1 {
		t.Fatalf("doc = %+v, want draft v1 id sama", doc)
	}
	if doc.RevisionSeq <= before.RevisionSeq {
		t.Fatalf("RevisionSeq tidak naik: %d -> %d", before.RevisionSeq, doc.RevisionSeq)
	}
	var content DecisionsDoc
	if err := json.Unmarshal(doc.Content, &content); err != nil {
		t.Fatalf("decode content: %v", err)
	}
	if len(content.Decisions) != 1 || content.Decisions[0].Key != "pakai-sqlite" || content.Decisions[0].Code != "ADR-001" {
		t.Fatalf("content = %+v", content)
	}

	msgs, err := env.svc.ListDocumentMessages(env.ctx, pid, DocTabDecisions)
	if err != nil {
		t.Fatalf("ListDocumentMessages: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Role != "assistant" || msgs[0].Meta["source"] != "convert" {
		t.Fatalf("messages = %+v", msgs)
	}
	if n := env.auditCount(t, "architecture.document.convert_draft"); n != 1 {
		t.Fatalf("audit convert_draft = %d, want 1", n)
	}
	// Dokumen lain tidak tersentuh.
	other, err := env.svc.GetDocument(env.ctx, pid, DocTabStructure)
	if err != nil {
		t.Fatalf("GetDocument structure: %v", err)
	}
	if strings.Contains(string(other.Content), "pakai-sqlite") {
		t.Fatal("dokumen structure ikut berubah")
	}
}

func TestApplyConvertedDraftSkipsFinal(t *testing.T) {
	env := newTestEnv(t)
	pid := env.createProject(t, "Convert Final")
	if _, _, err := env.svc.ApplyConvertedDraft(env.ctx, pid, DocTabStructure,
		json.RawMessage(`{"summary":"awal","entries":[{"path":"internal","type":"folder","description":"kode"}],"modules":[{"key":"auth","name":"Auth","folder":"internal/auth","responsibility":"r","description":"d","dependsOn":[]}]}`)); err != nil {
		t.Fatalf("ApplyConvertedDraft awal: %v", err)
	}
	if _, err := env.svc.ApproveDocument(env.ctx, pid, DocTabStructure); err != nil {
		t.Fatalf("ApproveDocument: %v", err)
	}
	finalDoc, err := env.svc.GetDocument(env.ctx, pid, DocTabStructure)
	if err != nil {
		t.Fatalf("GetDocument: %v", err)
	}
	msgsBefore := env.countRows(t, "architecture_document_messages", "document_id = ?", finalDoc.ID)

	updatedDoc, updated, err := env.svc.ApplyConvertedDraft(env.ctx, pid, DocTabStructure,
		json.RawMessage(`{"summary":"baru","entries":[{"path":"web","type":"folder","description":"web"}],"modules":[]}`))
	if err != nil {
		t.Fatalf("ApplyConvertedDraft final: %v", err)
	}
	if updated {
		t.Fatal("dokumen final tidak boleh ditimpa")
	}
	if updatedDoc.Version != finalDoc.Version || updatedDoc.Status != DocStatusFinal || string(updatedDoc.Content) != string(finalDoc.Content) {
		t.Fatalf("dokumen final berubah: %+v vs %+v", finalDoc, updatedDoc)
	}
	if n := env.countRows(t, "architecture_document_messages", "document_id = ?", finalDoc.ID); n != msgsBefore {
		t.Fatalf("pesan = %d, want %d", n, msgsBefore)
	}
}

func TestApplyConvertedDraftRejectsInvalid(t *testing.T) {
	env := newTestEnv(t)
	pid := env.createProject(t, "Convert Invalid")
	before, err := env.svc.GetDocument(env.ctx, pid, DocTabDecisions)
	if err != nil {
		t.Fatalf("GetDocument: %v", err)
	}
	if _, _, err := env.svc.ApplyConvertedDraft(env.ctx, pid, "bogus", json.RawMessage(`{}`)); err == nil {
		t.Fatal("tab asing harus ditolak")
	} else {
		requireCode(t, err, "MF-VAL-400")
	}
	if _, _, err := env.svc.ApplyConvertedDraft(env.ctx, pid, DocTabDecisions,
		json.RawMessage(`{"decisions":[{"key":"BAD_KEY","title":"x","description":"","rationale":"","alternatives":[]}]}`)); err == nil {
		t.Fatal("konten invalid harus ditolak")
	} else {
		requireCode(t, err, "MF-VAL-400")
	}
	after, err := env.svc.GetDocument(env.ctx, pid, DocTabDecisions)
	if err != nil {
		t.Fatalf("GetDocument: %v", err)
	}
	if string(after.Content) != string(before.Content) || after.RevisionSeq != before.RevisionSeq {
		t.Fatal("dokumen berubah walau konten invalid")
	}
}
