package architecture

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func TestDecisionCodeSequenceAndList(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")

	d1, err := env.svc.CreateDecision(env.ctx, projectA, DecisionInput{
		Title: "  Pakai SQLite  ", Description: "Database lokal", Rationale: "Ringan",
		Alternatives: []string{" PostgreSQL ", "MySQL", "  ", "MySQL"},
	})
	if err != nil {
		t.Fatalf("CreateDecision 1: %v", err)
	}
	if d1.DecisionCode != "ADR-001" {
		t.Errorf("code = %q, want ADR-001", d1.DecisionCode)
	}
	if d1.Title != "Pakai SQLite" || d1.Status != DecisionDraft || d1.Version != 1 {
		t.Errorf("decision awal = %+v", d1)
	}
	if len(d1.Alternatives) != 2 || d1.Alternatives[0] != "PostgreSQL" || d1.Alternatives[1] != "MySQL" {
		t.Errorf("alternatives = %#v, want trim+dedupe", d1.Alternatives)
	}
	if d1.ApprovedAt != "" || d1.LockedAt != "" || d1.CreatedAt == "" || d1.UpdatedAt == "" {
		t.Errorf("timestamp = %+v", d1)
	}

	d2, err := env.svc.CreateDecision(env.ctx, projectA, DecisionInput{Title: "Pakai REST"})
	if err != nil {
		t.Fatalf("CreateDecision 2: %v", err)
	}
	d3, err := env.svc.CreateDecision(env.ctx, projectA, DecisionInput{Title: "Pakai Vue"})
	if err != nil {
		t.Fatalf("CreateDecision 3: %v", err)
	}
	if d2.DecisionCode != "ADR-002" || d3.DecisionCode != "ADR-003" {
		t.Errorf("codes = %q, %q", d2.DecisionCode, d3.DecisionCode)
	}
	if len(d2.Alternatives) != 0 {
		t.Errorf("alternatives kosong harus [], dapat %#v", d2.Alternatives)
	}

	// Proyek lain mulai dari ADR-001 lagi.
	b1, err := env.svc.CreateDecision(env.ctx, projectB, DecisionInput{Title: "Milik B"})
	if err != nil || b1.DecisionCode != "ADR-001" {
		t.Fatalf("decision proyek B = %+v, %v", b1, err)
	}

	list, err := env.svc.ListDecisions(env.ctx, projectA, "")
	if err != nil || len(list) != 3 {
		t.Fatalf("ListDecisions = %d, %v", len(list), err)
	}
	if list[0].DecisionCode != "ADR-001" || list[1].DecisionCode != "ADR-002" || list[2].DecisionCode != "ADR-003" {
		t.Errorf("urutan = %s, %s, %s", list[0].DecisionCode, list[1].DecisionCode, list[2].DecisionCode)
	}
	if env.auditCount(t, "decision.create") != 4 {
		t.Errorf("audit decision.create = %d, want 4", env.auditCount(t, "decision.create"))
	}
	pid, details := env.lastAuditDetails(t, "decision.create")
	if pid != projectB || details["code"] != "ADR-001" {
		t.Errorf("audit create = pid %q details %v", pid, details)
	}

	// Filter status.
	if _, err := env.svc.SetDecisionStatus(env.ctx, projectA, d1.ID, DecisionApproved); err != nil {
		t.Fatalf("approve d1: %v", err)
	}
	approved, err := env.svc.ListDecisions(env.ctx, projectA, DecisionApproved)
	if err != nil || len(approved) != 1 || approved[0].ID != d1.ID {
		t.Errorf("list approved = %+v, %v", approved, err)
	}
	drafts, err := env.svc.ListDecisions(env.ctx, projectA, DecisionDraft)
	if err != nil || len(drafts) != 2 {
		t.Errorf("list draft = %d, %v", len(drafts), err)
	}
	_, err = env.svc.ListDecisions(env.ctx, projectA, "bogus")
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "status" {
		t.Errorf("field = %v, want status", ae.Details["field"])
	}
	_, err = env.svc.ListDecisions(env.ctx, "tidak-ada", "")
	requireCode(t, err, apperr.CodeDBNotFound)

	// Menghapus decision tengah tidak membuat kode berikutnya bentrok.
	if err := env.svc.DeleteDecision(env.ctx, projectA, d2.ID); err != nil {
		t.Fatalf("delete d2: %v", err)
	}
	d4, err := env.svc.CreateDecision(env.ctx, projectA, DecisionInput{Title: "Pakai GraphQL"})
	if err != nil || d4.DecisionCode != "ADR-004" {
		t.Errorf("code setelah hapus = %q, %v; want ADR-004", d4.DecisionCode, err)
	}
}

func TestDecisionValidation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	_, err := env.svc.CreateDecision(env.ctx, "tidak-ada", DecisionInput{Title: "X"})
	requireCode(t, err, apperr.CodeDBNotFound)

	_, err = env.svc.CreateDecision(env.ctx, projectID, DecisionInput{Title: "   "})
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "title" {
		t.Errorf("field = %v, want title", ae.Details["field"])
	}
	_, err = env.svc.CreateDecision(env.ctx, projectID, DecisionInput{Title: strings.Repeat("t", maxDecisionTitleLen+1)})
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "title" {
		t.Errorf("field = %v, want title", ae.Details["field"])
	}
	_, err = env.svc.CreateDecision(env.ctx, projectID, DecisionInput{
		Title: "X", Description: strings.Repeat("d", maxDecisionTextLen+1),
	})
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "description" {
		t.Errorf("field = %v, want description", ae.Details["field"])
	}
	tooMany := make([]string, maxAlternatives+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("alt-%d", i)
	}
	_, err = env.svc.CreateDecision(env.ctx, projectID, DecisionInput{Title: "X", Alternatives: tooMany})
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "alternatives" {
		t.Errorf("field = %v, want alternatives", ae.Details["field"])
	}

	created, err := env.svc.CreateDecision(env.ctx, projectID, DecisionInput{Title: "Valid"})
	if err != nil {
		t.Fatalf("create valid: %v", err)
	}
	_, err = env.svc.UpdateDecision(env.ctx, projectID, created.ID, DecisionUpdateInput{Title: " "})
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "title" {
		t.Errorf("update field = %v, want title", ae.Details["field"])
	}
	_, err = env.svc.SetDecisionStatus(env.ctx, projectID, created.ID, "bogus")
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "status" {
		t.Errorf("status field = %v, want status", ae.Details["field"])
	}
	_, err = env.svc.SetDecisionStatus(env.ctx, projectID, "tidak-ada", DecisionApproved)
	requireCode(t, err, apperr.CodeDBNotFound)
	_, err = env.svc.UnlockDecision(env.ctx, projectID, "tidak-ada")
	requireCode(t, err, apperr.CodeDBNotFound)
	err = env.svc.DeleteDecision(env.ctx, projectID, "tidak-ada")
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestDecisionLifecycleApproveLockUnlockSupersede(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	d, err := env.svc.CreateDecision(env.ctx, projectID, DecisionInput{
		Title: "Pakai SQLite", Description: "Database lokal", Rationale: "Ringan",
		Alternatives: []string{"PostgreSQL"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// draft → locked tidak sah (harus approved dulu).
	_, err = env.svc.SetDecisionStatus(env.ctx, projectID, d.ID, DecisionLocked)
	requireCode(t, err, apperr.CodeValInvalid)

	// Edit draft → version 2.
	d, err = env.svc.UpdateDecision(env.ctx, projectID, d.ID, DecisionUpdateInput{
		Title: "Pakai SQLite 3", Description: "Database lokal", Rationale: "Ringan dan andal",
		Alternatives: []string{"PostgreSQL", "MySQL"},
	})
	if err != nil || d.Version != 2 || d.Title != "Pakai SQLite 3" || d.Status != DecisionDraft {
		t.Fatalf("update draft = %+v, %v", d, err)
	}
	if env.auditCount(t, "decision.update") != 1 {
		t.Errorf("audit decision.update = %d, want 1", env.auditCount(t, "decision.update"))
	}
	pid, details := env.lastAuditDetails(t, "decision.update")
	if pid != projectID || details["version"] != float64(2) {
		t.Errorf("audit update = pid %q details %v", pid, details)
	}

	// draft → approved.
	d, err = env.svc.SetDecisionStatus(env.ctx, projectID, d.ID, DecisionApproved)
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if d.Status != DecisionApproved || d.ApprovedAt == "" || d.LockedAt != "" || d.Version != 2 {
		t.Errorf("setelah approve = %+v", d)
	}
	if env.auditCount(t, "decision.approve") != 1 {
		t.Errorf("audit decision.approve = %d, want 1", env.auditCount(t, "decision.approve"))
	}
	_, details = env.lastAuditDetails(t, "decision.approve")
	if details["from"] != DecisionDraft || details["to"] != DecisionApproved || details["code"] != "ADR-001" {
		t.Errorf("audit approve details = %v", details)
	}
	approvedAt := d.ApprovedAt

	// Edit approved masih boleh (non-locked) → version 3.
	d, err = env.svc.UpdateDecision(env.ctx, projectID, d.ID, DecisionUpdateInput{
		Title: "Pakai SQLite 3", Description: "Database lokal", Rationale: "Ringan, andal, tanpa server",
	})
	if err != nil || d.Version != 3 || d.Status != DecisionApproved {
		t.Fatalf("update approved = %+v, %v", d, err)
	}

	// approved → locked.
	d, err = env.svc.SetDecisionStatus(env.ctx, projectID, d.ID, DecisionLocked)
	if err != nil {
		t.Fatalf("lock: %v", err)
	}
	if d.Status != DecisionLocked || d.LockedAt == "" || d.ApprovedAt != approvedAt {
		t.Errorf("setelah lock = %+v", d)
	}
	if env.auditCount(t, "decision.lock") != 1 {
		t.Errorf("audit decision.lock = %d, want 1", env.auditCount(t, "decision.lock"))
	}
	_, details = env.lastAuditDetails(t, "decision.lock")
	if details["from"] != DecisionApproved || details["to"] != DecisionLocked {
		t.Errorf("audit lock details = %v", details)
	}

	// Locked menolak Update, Delete, Supersede, dan transisi SetStatus apa pun.
	updateBefore := env.auditCount(t, "decision.update")
	_, err = env.svc.UpdateDecision(env.ctx, projectID, d.ID, DecisionUpdateInput{Title: "Diubah paksa"})
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "status" && ae.Message == "" {
		t.Errorf("error locked tidak jelas: %+v", ae)
	}
	err = env.svc.DeleteDecision(env.ctx, projectID, d.ID)
	requireCode(t, err, apperr.CodeValInvalid)
	_, err = env.svc.SetDecisionStatus(env.ctx, projectID, d.ID, DecisionSuperseded)
	requireCode(t, err, apperr.CodeValInvalid)
	_, err = env.svc.SetDecisionStatus(env.ctx, projectID, d.ID, DecisionApproved)
	requireCode(t, err, apperr.CodeValInvalid)
	_, err = env.svc.SupersedeDecision(env.ctx, projectID, d.ID)
	requireCode(t, err, apperr.CodeValInvalid)
	if env.auditCount(t, "decision.update") != updateBefore {
		t.Errorf("update locked menambah audit")
	}

	// Unlock eksplisit: locked → approved, locked_at kosong, approved_at tetap.
	unlocked, err := env.svc.UnlockDecision(env.ctx, projectID, d.ID)
	if err != nil {
		t.Fatalf("unlock: %v", err)
	}
	if unlocked.Status != DecisionApproved || unlocked.LockedAt != "" || unlocked.ApprovedAt != approvedAt {
		t.Errorf("setelah unlock = %+v", unlocked)
	}
	if env.auditCount(t, "decision.unlock") != 1 {
		t.Errorf("audit decision.unlock = %d, want 1", env.auditCount(t, "decision.unlock"))
	}
	_, details = env.lastAuditDetails(t, "decision.unlock")
	if details["from"] != DecisionLocked || details["to"] != DecisionApproved || details["code"] != "ADR-001" {
		t.Errorf("audit unlock details = %v", details)
	}
	// Unlock pada yang tidak terkunci ditolak.
	_, err = env.svc.UnlockDecision(env.ctx, projectID, d.ID)
	requireCode(t, err, apperr.CodeValInvalid)

	// Setelah unlock, edit kembali boleh → version 4.
	d, err = env.svc.UpdateDecision(env.ctx, projectID, d.ID, DecisionUpdateInput{
		Title: "Pakai SQLite 3", Description: "Database lokal", Rationale: "Ringan, andal, tanpa server",
	})
	if err != nil || d.Version != 4 || d.Status != DecisionApproved {
		t.Fatalf("update setelah unlock = %+v, %v", d, err)
	}

	// approved → superseded lewat SupersedeDecision.
	sup, err := env.svc.SupersedeDecision(env.ctx, projectID, d.ID)
	if err != nil || sup.Status != DecisionSuperseded {
		t.Fatalf("supersede = %+v, %v", sup, err)
	}
	if env.auditCount(t, "decision.supersede") != 1 {
		t.Errorf("audit decision.supersede = %d, want 1", env.auditCount(t, "decision.supersede"))
	}
	_, details = env.lastAuditDetails(t, "decision.supersede")
	if details["from"] != DecisionApproved || details["to"] != DecisionSuperseded {
		t.Errorf("audit supersede details = %v", details)
	}

	// Superseded tidak bisa berpindah status lagi.
	for _, target := range []string{DecisionDraft, DecisionApproved, DecisionLocked} {
		_, err := env.svc.SetDecisionStatus(env.ctx, projectID, d.ID, target)
		requireCode(t, err, apperr.CodeValInvalid)
	}

	// Delete decision non-locked + audit.
	if err := env.svc.DeleteDecision(env.ctx, projectID, d.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if env.auditCount(t, "decision.delete") != 1 {
		t.Errorf("audit decision.delete = %d, want 1", env.auditCount(t, "decision.delete"))
	}
	if env.countRows(t, "architecture_decisions", "id = ?", d.ID) != 0 {
		t.Errorf("decision masih ada setelah delete")
	}
	err = env.svc.DeleteDecision(env.ctx, projectID, d.ID)
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestDecisionSupersedeDraftAndInvalidTransitions(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	d, err := env.svc.CreateDecision(env.ctx, projectID, DecisionInput{Title: "Coba"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	// draft → superseded sah; draft → draft / draft → approved → locked → supersede.
	for _, target := range []string{DecisionDraft, DecisionLocked} {
		_, err := env.svc.SetDecisionStatus(env.ctx, projectID, d.ID, target)
		requireCode(t, err, apperr.CodeValInvalid)
	}
	sup, err := env.svc.SetDecisionStatus(env.ctx, projectID, d.ID, DecisionSuperseded)
	if err != nil || sup.Status != DecisionSuperseded {
		t.Fatalf("draft→superseded = %+v, %v", sup, err)
	}
	if env.auditCount(t, "decision.supersede") != 1 {
		t.Errorf("audit supersede = %d", env.auditCount(t, "decision.supersede"))
	}
}

func TestCompareDecisions(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	d1, err := env.svc.CreateDecision(env.ctx, projectID, DecisionInput{
		Title: "Pakai SQLite", Description: "Database lokal", Rationale: "Ringan",
		Alternatives: []string{"PostgreSQL", "MySQL"},
	})
	if err != nil {
		t.Fatalf("create d1: %v", err)
	}
	d2, err := env.svc.CreateDecision(env.ctx, projectID, DecisionInput{
		Title: "Pakai PostgreSQL", Description: "Database lokal", Rationale: "Skalabel",
		Alternatives: []string{"SQLite", "MySQL"},
	})
	if err != nil {
		t.Fatalf("create d2: %v", err)
	}
	if _, err := env.svc.SetDecisionStatus(env.ctx, projectID, d1.ID, DecisionApproved); err != nil {
		t.Fatalf("approve d1: %v", err)
	}
	if _, err := env.svc.SetDecisionStatus(env.ctx, projectID, d1.ID, DecisionLocked); err != nil {
		t.Fatalf("lock d1: %v", err)
	}
	if _, err := env.svc.SetDecisionStatus(env.ctx, projectID, d2.ID, DecisionApproved); err != nil {
		t.Fatalf("approve d2: %v", err)
	}

	cmp, err := env.svc.CompareDecisions(env.ctx, projectID, []string{d1.ID, d2.ID})
	if err != nil {
		t.Fatalf("CompareDecisions: %v", err)
	}
	if len(cmp.Decisions) != 2 || cmp.Decisions[0].DecisionCode != "ADR-001" || cmp.Decisions[1].DecisionCode != "ADR-002" {
		t.Fatalf("decisions = %+v", cmp.Decisions)
	}
	if cmp.Decisions[0].Status != DecisionLocked || cmp.Decisions[1].Status != DecisionApproved {
		t.Errorf("status di header = %+v", cmp.Decisions)
	}
	byField := map[string]ComparisonField{}
	for _, f := range cmp.Fields {
		byField[f.Field] = f
	}
	if len(cmp.Fields) != 5 {
		t.Errorf("jumlah field = %d, want 5", len(cmp.Fields))
	}
	if f := byField["title"]; f.Same || len(f.Values) != 2 || f.Values[0] != "Pakai SQLite" || f.Values[1] != "Pakai PostgreSQL" {
		t.Errorf("field title = %+v", f)
	}
	if f := byField["description"]; !f.Same || f.Values[0] != "Database lokal" || f.Values[1] != "Database lokal" {
		t.Errorf("field description = %+v", f)
	}
	if f := byField["rationale"]; f.Same {
		t.Errorf("field rationale harus berbeda: %+v", f)
	}
	if f := byField["alternatives"]; f.Same || f.Values[0] != "PostgreSQL\nMySQL" || f.Values[1] != "SQLite\nMySQL" {
		t.Errorf("field alternatives = %+v", f)
	}
	if f := byField["status"]; f.Same || f.Values[0] != DecisionLocked || f.Values[1] != DecisionApproved {
		t.Errorf("field status = %+v", f)
	}

	// 3 decision.
	d3, _ := env.svc.CreateDecision(env.ctx, projectID, DecisionInput{Title: "Pakai SQLite", Description: "Database lokal", Rationale: "Ringan", Alternatives: []string{"PostgreSQL", "MySQL"}})
	cmp3, err := env.svc.CompareDecisions(env.ctx, projectID, []string{d1.ID, d2.ID, d3.ID})
	if err != nil || len(cmp3.Decisions) != 3 || len(cmp3.Fields) != 5 {
		t.Fatalf("compare 3 = %+v, %v", cmp3, err)
	}

	// Validasi: minimal 2 id unik.
	_, err = env.svc.CompareDecisions(env.ctx, projectID, []string{d1.ID})
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "ids" {
		t.Errorf("field = %v, want ids", ae.Details["field"])
	}
	_, err = env.svc.CompareDecisions(env.ctx, projectID, []string{d1.ID, d1.ID})
	requireCode(t, err, apperr.CodeValInvalid)
	_, err = env.svc.CompareDecisions(env.ctx, projectID, nil)
	requireCode(t, err, apperr.CodeValInvalid)

	other := env.createProject(t, "Proyek B")
	otherDecision, _ := env.svc.CreateDecision(env.ctx, other, DecisionInput{Title: "Milik B"})
	_, err = env.svc.CompareDecisions(env.ctx, projectID, []string{d1.ID, otherDecision.ID})
	requireCode(t, err, apperr.CodeDBNotFound)
	_, err = env.svc.CompareDecisions(env.ctx, projectID, []string{d1.ID, "tidak-ada"})
	requireCode(t, err, apperr.CodeDBNotFound)
	_, err = env.svc.CompareDecisions(env.ctx, "tidak-ada", []string{d1.ID, d2.ID})
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestDecisionProjectIsolationAndKnowledgeHook(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")

	rec := &recordingIndexer{}
	env.svc.SetIndexer(rec)
	d, err := env.svc.CreateDecision(env.ctx, projectA, DecisionInput{Title: "Milik A"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(rec.calls) != 1 || rec.calls[0] != projectA+"|decision|"+d.ID {
		t.Errorf("hook create = %v", rec.calls)
	}
	if _, err := env.svc.UpdateDecision(env.ctx, projectA, d.ID, DecisionUpdateInput{Title: "Milik A v2"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if _, err := env.svc.SetDecisionStatus(env.ctx, projectA, d.ID, DecisionApproved); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := env.svc.SetDecisionStatus(env.ctx, projectA, d.ID, DecisionLocked); err != nil {
		t.Fatalf("lock: %v", err)
	}
	if _, err := env.svc.UnlockDecision(env.ctx, projectA, d.ID); err != nil {
		t.Fatalf("unlock: %v", err)
	}
	if err := env.svc.DeleteDecision(env.ctx, projectA, d.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	wantCalls := 6
	if len(rec.calls) != wantCalls {
		t.Errorf("jumlah hook = %d, want %d: %v", len(rec.calls), wantCalls, rec.calls)
	}

	// Kegagalan hook tidak menggagalkan mutasi.
	env.svc.SetIndexer(&recordingIndexer{err: errors.New("indeks sibuk")})
	if _, err := env.svc.CreateDecision(env.ctx, projectB, DecisionInput{Title: "Tetap dibuat"}); err != nil {
		t.Fatalf("create dengan hook gagal: %v", err)
	}

	// Isolasi proyek.
	env.svc.SetIndexer(nil)
	aDecision, err := env.svc.CreateDecision(env.ctx, projectA, DecisionInput{Title: "A2"})
	if err != nil {
		t.Fatalf("create A2: %v", err)
	}
	listB, err := env.svc.ListDecisions(env.ctx, projectB, "")
	if err != nil || len(listB) != 1 || listB[0].Title != "Tetap dibuat" {
		t.Fatalf("list B = %+v, %v", listB, err)
	}
	_, err = env.svc.UpdateDecision(env.ctx, projectB, aDecision.ID, DecisionUpdateInput{Title: "Bajak"})
	requireCode(t, err, apperr.CodeDBNotFound)
	_, err = env.svc.SetDecisionStatus(env.ctx, projectB, aDecision.ID, DecisionApproved)
	requireCode(t, err, apperr.CodeDBNotFound)
	_, err = env.svc.UnlockDecision(env.ctx, projectB, aDecision.ID)
	requireCode(t, err, apperr.CodeDBNotFound)
	err = env.svc.DeleteDecision(env.ctx, projectB, aDecision.ID)
	requireCode(t, err, apperr.CodeDBNotFound)
	listA, _ := env.svc.ListDecisions(env.ctx, projectA, "")
	if len(listA) != 1 || listA[0].Title != "A2" || listA[0].Status != DecisionDraft {
		t.Errorf("decision A berubah: %+v", listA)
	}
}
