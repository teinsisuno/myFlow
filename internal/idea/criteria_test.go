package idea

import (
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func TestAcceptanceCriterionCRUDAndRelations(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")
	req, err := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{Title: "Checkout", Kind: "functional"})
	if err != nil {
		t.Fatalf("create requirement: %v", err)
	}
	story, err := env.svc.CreateUserStory(env.ctx, projectID, UserStoryInput{
		RequirementID: req.ID, AsA: "pembeli", IWant: "checkout", SoThat: "pesanan diproses",
	})
	if err != nil {
		t.Fatalf("create story: %v", err)
	}

	// Berdiri sendiri (tanpa requirement/story).
	standalone, err := env.svc.CreateAcceptanceCriterion(env.ctx, projectID, AcceptanceCriterionInput{
		Given: "  keranjang berisi barang  ",
		When:  " pengguna menekan checkout ",
		Then:  " pesanan dibuat  ",
	})
	if err != nil {
		t.Fatalf("create standalone: %v", err)
	}
	if standalone.RequirementID != "" || standalone.StoryID != "" {
		t.Errorf("relasi standalone harus kosong: %+v", standalone)
	}
	if standalone.Given != "keranjang berisi barang" || standalone.When != "pengguna menekan checkout" ||
		standalone.Then != "pesanan dibuat" {
		t.Errorf("given/when/then tidak di-trim: %+v", standalone)
	}
	if standalone.Status != StatusDraft || standalone.Source != SourceUser || standalone.Version != 1 {
		t.Errorf("default = %q/%q/%d", standalone.Status, standalone.Source, standalone.Version)
	}
	if env.auditCount(t, "acceptance_criterion.create") != 1 {
		t.Errorf("audit create = %d, want 1", env.auditCount(t, "acceptance_criterion.create"))
	}

	// Terhubung ke requirement saja.
	byReq, err := env.svc.CreateAcceptanceCriterion(env.ctx, projectID, AcceptanceCriterionInput{
		RequirementID: req.ID, Given: "g1", When: "w1", Then: "t1",
	})
	if err != nil || byReq.RequirementID != req.ID || byReq.StoryID != "" {
		t.Fatalf("byReq = %+v, %v", byReq, err)
	}
	// Terhubung ke story saja.
	byStory, err := env.svc.CreateAcceptanceCriterion(env.ctx, projectID, AcceptanceCriterionInput{
		StoryID: story.ID, Given: "g2", When: "w2", Then: "t2",
	})
	if err != nil || byStory.StoryID != story.ID || byStory.RequirementID != "" {
		t.Fatalf("byStory = %+v, %v", byStory, err)
	}
	// Terhubung ke keduanya.
	byBoth, err := env.svc.CreateAcceptanceCriterion(env.ctx, projectID, AcceptanceCriterionInput{
		RequirementID: req.ID, StoryID: story.ID, Given: "g3", When: "w3", Then: "t3",
	})
	if err != nil || byBoth.RequirementID != req.ID || byBoth.StoryID != story.ID {
		t.Fatalf("byBoth = %+v, %v", byBoth, err)
	}

	list, err := env.svc.AcceptanceCriteriaList(env.ctx, projectID)
	if err != nil || len(list) != 4 {
		t.Fatalf("AcceptanceCriteriaList len = %d, %v", len(list), err)
	}

	// Edit konten + relasi → version naik.
	updated, err := env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, standalone.ID, AcceptanceCriterionUpdateInput{
		StoryID: story.ID, Given: "keranjang terisi", When: "checkout diklik", Then: "pesanan tersimpan",
	})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if updated.Version != 2 || updated.StoryID != story.ID || updated.Then != "pesanan tersimpan" {
		t.Errorf("hasil update = %+v", updated)
	}
	if env.auditCount(t, "acceptance_criterion.update") != 1 {
		t.Errorf("audit update = %d, want 1", env.auditCount(t, "acceptance_criterion.update"))
	}
	pid, details := env.lastAuditDetails(t, "acceptance_criterion.update")
	if pid != projectID || details.Version != 2 {
		t.Errorf("audit update = pid %q details %+v", pid, details)
	}

	// Melepas relasi → NULL di database, string kosong di struct, version naik.
	unlinked, err := env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, standalone.ID, AcceptanceCriterionUpdateInput{
		Given: "keranjang terisi", When: "checkout diklik", Then: "pesanan tersimpan",
	})
	if err != nil {
		t.Fatalf("unlink: %v", err)
	}
	if unlinked.StoryID != "" || unlinked.RequirementID != "" || unlinked.Version != 3 {
		t.Errorf("unlink = %+v (relasi berubah → version 3)", unlinked)
	}

	// No-op tidak menaikkan version / menambah audit.
	before := env.auditCount(t, "acceptance_criterion.update")
	_, err = env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, standalone.ID, AcceptanceCriterionUpdateInput{
		Given: "keranjang terisi", When: "checkout diklik", Then: "pesanan tersimpan",
	})
	if err != nil {
		t.Fatalf("no-op: %v", err)
	}
	if env.auditCount(t, "acceptance_criterion.update") != before {
		t.Errorf("no-op menambah audit")
	}
}

func TestAcceptanceCriterionValidation(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")
	reqA, _ := env.svc.CreateRequirement(env.ctx, projectA, RequirementInput{Title: "Req A", Kind: "functional"})
	storyA, _ := env.svc.CreateUserStory(env.ctx, projectA, UserStoryInput{AsA: "a", IWant: "b", SoThat: "c"})

	_, err := env.svc.CreateAcceptanceCriterion(env.ctx, "tidak-ada", AcceptanceCriterionInput{Given: "g", When: "w", Then: "t"})
	requireCode(t, err, apperr.CodeDBNotFound)

	valid := func() AcceptanceCriterionInput {
		return AcceptanceCriterionInput{Given: "g", When: "w", Then: "t"}
	}
	cases := []struct {
		name   string
		mutate func(*AcceptanceCriterionInput)
		field  string
	}{
		{"given kosong", func(in *AcceptanceCriterionInput) { in.Given = " " }, "given"},
		{"when kosong", func(in *AcceptanceCriterionInput) { in.When = "" }, "when"},
		{"then kosong", func(in *AcceptanceCriterionInput) { in.Then = "\t" }, "then"},
		{"given terlalu panjang", func(in *AcceptanceCriterionInput) { in.Given = strings.Repeat("g", maxShortTextLen+1) }, "given"},
		{"requirement tidak ada", func(in *AcceptanceCriterionInput) { in.RequirementID = "tidak-ada" }, "requirementId"},
		{"requirement proyek lain", func(in *AcceptanceCriterionInput) { in.RequirementID = reqA.ID }, "requirementId"},
		{"story tidak ada", func(in *AcceptanceCriterionInput) { in.StoryID = "tidak-ada" }, "storyId"},
		{"story proyek lain", func(in *AcceptanceCriterionInput) { in.StoryID = storyA.ID }, "storyId"},
		{"source asing", func(in *AcceptanceCriterionInput) { in.Source = "robot" }, "source"},
	}
	for _, c := range cases {
		in := valid()
		c.mutate(&in)
		_, err := env.svc.CreateAcceptanceCriterion(env.ctx, projectB, in)
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != c.field {
			t.Errorf("%s: field = %v, want %s", c.name, ae.Details["field"], c.field)
		}
	}
	if n := env.countRows(t, "acceptance_criteria", "project_id = ?", projectB); n != 0 {
		t.Errorf("baris tertulis saat validasi gagal = %d", n)
	}
}

func TestAcceptanceCriterionStatusTransitions(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	newAC := func(source string) AcceptanceCriterion {
		t.Helper()
		ac, err := env.svc.CreateAcceptanceCriterion(env.ctx, projectID, AcceptanceCriterionInput{
			Given: "g", When: "w", Then: "t", Source: source,
		})
		if err != nil {
			t.Fatalf("create ac: %v", err)
		}
		return ac
	}
	upd := func(ac AcceptanceCriterion, status string) AcceptanceCriterionUpdateInput {
		return AcceptanceCriterionUpdateInput{
			RequirementID: ac.RequirementID, StoryID: ac.StoryID,
			Given: ac.Given, When: ac.When, Then: ac.Then, Status: status,
		}
	}

	// Draft AI tidak otomatis resmi.
	aiAC := newAC(SourceAI)
	if aiAC.Status != StatusDraft || aiAC.Source != SourceAI {
		t.Fatalf("AC AI = %+v, want draft/ai", aiAC)
	}

	// draft → approved → superseded.
	approved, err := env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, aiAC.ID, upd(aiAC, StatusApproved))
	if err != nil {
		t.Fatalf("draft→approved: %v", err)
	}
	if approved.Status != StatusApproved || approved.Version != 1 {
		t.Errorf("approved = status %q version %d", approved.Status, approved.Version)
	}
	_, details := env.lastAuditDetails(t, "acceptance_criterion.status")
	if details.From != StatusDraft || details.To != StatusApproved {
		t.Errorf("audit draft→approved = %+v", details)
	}
	sup, err := env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, aiAC.ID, upd(aiAC, StatusSuperseded))
	if err != nil || sup.Status != StatusSuperseded {
		t.Fatalf("approved→superseded = %+v, %v", sup, err)
	}
	_, err = env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, aiAC.ID, upd(aiAC, StatusApproved))
	requireCode(t, err, apperr.CodeValInvalid)

	// draft → rejected → draft → approved.
	ac2 := newAC(SourceUser)
	if _, err := env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, ac2.ID, upd(ac2, StatusRejected)); err != nil {
		t.Fatalf("draft→rejected: %v", err)
	}
	_, err = env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, ac2.ID, upd(ac2, StatusApproved))
	requireCode(t, err, apperr.CodeValInvalid)
	if _, err := env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, ac2.ID, upd(ac2, StatusDraft)); err != nil {
		t.Fatalf("rejected→draft: %v", err)
	}
	if _, err := env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, ac2.ID, upd(ac2, StatusApproved)); err != nil {
		t.Fatalf("draft→approved: %v", err)
	}

	// Status tidak dikenal dan status kosong.
	ac3 := newAC(SourceUser)
	_, err = env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, ac3.ID, upd(ac3, "bogus"))
	requireCode(t, err, apperr.CodeValInvalid)
	kept, err := env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, ac3.ID, upd(ac3, ""))
	if err != nil || kept.Status != StatusDraft {
		t.Fatalf("status kosong = %+v, %v", kept, err)
	}

	// Edit konten + status sekaligus.
	both := upd(ac3, StatusRejected)
	both.Then = "hasil baru"
	edited, err := env.svc.UpdateAcceptanceCriterion(env.ctx, projectID, ac3.ID, both)
	if err != nil {
		t.Fatalf("edit+status: %v", err)
	}
	if edited.Version != 2 || edited.Status != StatusRejected || edited.Then != "hasil baru" {
		t.Errorf("edit+status = %+v", edited)
	}

	// Transisi sukses: aiAC 2, ac2 3, ac3 1 = 6.
	if got := env.auditCount(t, "acceptance_criterion.status"); got != 6 {
		t.Errorf("audit acceptance_criterion.status = %d, want 6", got)
	}
}

func TestAcceptanceCriterionCascadeAndDelete(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	req, _ := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{Title: "Req", Kind: "functional"})
	story, _ := env.svc.CreateUserStory(env.ctx, projectID, UserStoryInput{AsA: "a", IWant: "b", SoThat: "c"})

	acByReq, err := env.svc.CreateAcceptanceCriterion(env.ctx, projectID, AcceptanceCriterionInput{
		RequirementID: req.ID, Given: "g", When: "w", Then: "t",
	})
	if err != nil {
		t.Fatalf("ac by req: %v", err)
	}
	acByStory, err := env.svc.CreateAcceptanceCriterion(env.ctx, projectID, AcceptanceCriterionInput{
		StoryID: story.ID, Given: "g", When: "w", Then: "t",
	})
	if err != nil {
		t.Fatalf("ac by story: %v", err)
	}
	acStandalone, err := env.svc.CreateAcceptanceCriterion(env.ctx, projectID, AcceptanceCriterionInput{
		Given: "g", When: "w", Then: "t",
	})
	if err != nil {
		t.Fatalf("ac standalone: %v", err)
	}

	if err := env.svc.DeleteRequirement(env.ctx, projectID, req.ID); err != nil {
		t.Fatalf("DeleteRequirement: %v", err)
	}
	if n := env.countRows(t, "acceptance_criteria", "id = ?", acByReq.ID); n != 0 {
		t.Errorf("AC terkait requirement tidak ter-cascade")
	}

	if err := env.svc.DeleteUserStory(env.ctx, projectID, story.ID); err != nil {
		t.Fatalf("DeleteUserStory: %v", err)
	}
	if n := env.countRows(t, "acceptance_criteria", "id = ?", acByStory.ID); n != 0 {
		t.Errorf("AC terkait story tidak ter-cascade")
	}

	// AC standalone tetap ada dan dapat dihapus mandiri.
	list, err := env.svc.AcceptanceCriteriaList(env.ctx, projectID)
	if err != nil || len(list) != 1 || list[0].ID != acStandalone.ID {
		t.Fatalf("AC standalone = %+v, %v", list, err)
	}
	if err := env.svc.DeleteAcceptanceCriterion(env.ctx, projectID, acStandalone.ID); err != nil {
		t.Fatalf("DeleteAcceptanceCriterion: %v", err)
	}
	if env.auditCount(t, "acceptance_criterion.delete") != 1 {
		t.Errorf("audit delete = %d, want 1", env.auditCount(t, "acceptance_criterion.delete"))
	}
	err = env.svc.DeleteAcceptanceCriterion(env.ctx, projectID, acStandalone.ID)
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestAcceptanceCriterionProjectIsolation(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")

	acA, err := env.svc.CreateAcceptanceCriterion(env.ctx, projectA, AcceptanceCriterionInput{
		Given: "g A", When: "w A", Then: "t A",
	})
	if err != nil {
		t.Fatalf("create AC A: %v", err)
	}
	listB, err := env.svc.AcceptanceCriteriaList(env.ctx, projectB)
	if err != nil || len(listB) != 0 {
		t.Fatalf("List B = %+v, %v", listB, err)
	}
	_, err = env.svc.UpdateAcceptanceCriterion(env.ctx, projectB, acA.ID, AcceptanceCriterionUpdateInput{
		Given: "bajak", When: "bajak", Then: "bajak",
	})
	requireCode(t, err, apperr.CodeDBNotFound)
	err = env.svc.DeleteAcceptanceCriterion(env.ctx, projectB, acA.ID)
	requireCode(t, err, apperr.CodeDBNotFound)

	listA, _ := env.svc.AcceptanceCriteriaList(env.ctx, projectA)
	if len(listA) != 1 || listA[0].Given != "g A" {
		t.Errorf("AC A berubah: %+v", listA)
	}
}
