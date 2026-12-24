package idea

import (
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func TestUserStoryCRUDAndVersioning(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")
	req, err := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{Title: "Login", Kind: "functional"})
	if err != nil {
		t.Fatalf("create requirement: %v", err)
	}

	created, err := env.svc.CreateUserStory(env.ctx, projectID, UserStoryInput{
		RequirementID: req.ID,
		Title:         "  Login pengguna  ",
		AsA:           "  pelanggan  ",
		IWant:         " masuk dengan email ",
		SoThat:        " pesanan saya tersimpan",
	})
	if err != nil {
		t.Fatalf("CreateUserStory: %v", err)
	}
	if created.RequirementID != req.ID || created.Title != "Login pengguna" || created.AsA != "pelanggan" ||
		created.IWant != "masuk dengan email" || created.SoThat != "pesanan saya tersimpan" {
		t.Errorf("field tidak tersimpan/ter-trim: %+v", created)
	}
	if created.Priority != "medium" || created.Status != StatusDraft || created.Source != SourceUser || created.Version != 1 {
		t.Errorf("default = priority %q status %q source %q version %d", created.Priority, created.Status, created.Source, created.Version)
	}
	if env.auditCount(t, "user_story.create") != 1 {
		t.Errorf("audit user_story.create = %d, want 1", env.auditCount(t, "user_story.create"))
	}

	list, err := env.svc.UserStoriesList(env.ctx, projectID)
	if err != nil || len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("UserStoriesList = %+v, %v", list, err)
	}

	updated, err := env.svc.UpdateUserStory(env.ctx, projectID, created.ID, UserStoryUpdateInput{
		RequirementID: req.ID,
		Title:         "Login pelanggan",
		AsA:           "pelanggan",
		IWant:         "masuk dengan email",
		SoThat:        "pesanan saya tersimpan",
		Priority:      "high",
	})
	if err != nil {
		t.Fatalf("UpdateUserStory: %v", err)
	}
	if updated.Version != 2 || updated.Title != "Login pelanggan" || updated.Priority != "high" {
		t.Errorf("hasil update = %+v", updated)
	}
	if updated.Status != StatusDraft || updated.Source != SourceUser || updated.CreatedAt != created.CreatedAt {
		t.Errorf("field yang tidak boleh berubah ikut berubah: %+v", updated)
	}
	if env.auditCount(t, "user_story.update") != 1 {
		t.Errorf("audit user_story.update = %d, want 1", env.auditCount(t, "user_story.update"))
	}
	pid, details := env.lastAuditDetails(t, "user_story.update")
	if pid != projectID || details.Version != 2 {
		t.Errorf("audit update = pid %q details %+v", pid, details)
	}

	// Update tanpa perubahan konten tidak menaikkan version dan tidak menambah audit.
	same, err := env.svc.UpdateUserStory(env.ctx, projectID, created.ID, UserStoryUpdateInput{
		RequirementID: req.ID, Title: "Login pelanggan", AsA: "pelanggan",
		IWant: "masuk dengan email", SoThat: "pesanan saya tersimpan", Priority: "high",
	})
	if err != nil {
		t.Fatalf("UpdateUserStory no-op: %v", err)
	}
	if same.Version != 2 || env.auditCount(t, "user_story.update") != 1 || env.auditCount(t, "user_story.status") != 0 {
		t.Errorf("no-op mengubah data/audit: version %d, update %d, status %d",
			same.Version, env.auditCount(t, "user_story.update"), env.auditCount(t, "user_story.status"))
	}
}

func TestUserStoryValidation(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")
	reqA, err := env.svc.CreateRequirement(env.ctx, projectA, RequirementInput{Title: "Milik A", Kind: "functional"})
	if err != nil {
		t.Fatalf("create reqA: %v", err)
	}

	_, err = env.svc.CreateUserStory(env.ctx, "tidak-ada", UserStoryInput{AsA: "a", IWant: "b", SoThat: "c"})
	requireCode(t, err, apperr.CodeDBNotFound)

	valid := func() UserStoryInput {
		return UserStoryInput{AsA: "pelanggan", IWant: "beli barang", SoThat: "cepat"}
	}
	cases := []struct {
		name   string
		mutate func(*UserStoryInput)
		field  string
	}{
		{"as_a kosong", func(in *UserStoryInput) { in.AsA = "  " }, "asA"},
		{"i_want kosong", func(in *UserStoryInput) { in.IWant = "" }, "iWant"},
		{"so_that kosong", func(in *UserStoryInput) { in.SoThat = "" }, "soThat"},
		{"title terlalu panjang", func(in *UserStoryInput) { in.Title = strings.Repeat("t", maxTitleLen+1) }, "title"},
		{"as_a terlalu panjang", func(in *UserStoryInput) { in.AsA = strings.Repeat("a", maxShortTextLen+1) }, "asA"},
		{"priority asing", func(in *UserStoryInput) { in.Priority = "urgent" }, "priority"},
		{"source asing", func(in *UserStoryInput) { in.Source = "robot" }, "source"},
		{"requirement tidak ada", func(in *UserStoryInput) { in.RequirementID = "tidak-ada" }, "requirementId"},
		{"requirement proyek lain", func(in *UserStoryInput) { in.RequirementID = reqA.ID }, "requirementId"},
	}
	for _, c := range cases {
		in := valid()
		c.mutate(&in)
		_, err := env.svc.CreateUserStory(env.ctx, projectB, in)
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != c.field {
			t.Errorf("%s: field = %v, want %s", c.name, ae.Details["field"], c.field)
		}
	}
	if n := env.countRows(t, "user_stories", "project_id = ?", projectB); n != 0 {
		t.Errorf("baris tertulis saat validasi gagal = %d", n)
	}

	// Priority kosong → default medium; semua nilai enum sah diterima.
	for _, pr := range []string{"low", "medium", "high", "critical"} {
		in := valid()
		in.Priority = pr
		story, err := env.svc.CreateUserStory(env.ctx, projectA, in)
		if err != nil {
			t.Fatalf("priority %q: %v", pr, err)
		}
		if story.Priority != pr {
			t.Errorf("priority = %q, want %q", story.Priority, pr)
		}
	}
}

func TestUserStoryStatusTransitionsViaUpdate(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")
	base := UserStoryInput{AsA: "admin", IWant: "ekspor data", SoThat: "laporan cepat"}

	newStory := func() UserStory {
		t.Helper()
		s, err := env.svc.CreateUserStory(env.ctx, projectID, base)
		if err != nil {
			t.Fatalf("create story: %v", err)
		}
		return s
	}
	upd := func(s UserStory, status string) UserStoryUpdateInput {
		return UserStoryUpdateInput{
			RequirementID: s.RequirementID, Title: s.Title, AsA: s.AsA,
			IWant: s.IWant, SoThat: s.SoThat, Priority: s.Priority, Status: status,
		}
	}

	// draft → approved (status saja, version tetap).
	s1 := newStory()
	approved, err := env.svc.UpdateUserStory(env.ctx, projectID, s1.ID, upd(s1, StatusApproved))
	if err != nil {
		t.Fatalf("draft→approved: %v", err)
	}
	if approved.Status != StatusApproved || approved.Version != 1 {
		t.Errorf("approved = status %q version %d, want approved/1", approved.Status, approved.Version)
	}
	if env.auditCount(t, "user_story.status") != 1 || env.auditCount(t, "user_story.update") != 0 {
		t.Errorf("audit status/update = %d/%d, want 1/0", env.auditCount(t, "user_story.status"), env.auditCount(t, "user_story.update"))
	}
	_, details := env.lastAuditDetails(t, "user_story.status")
	if details.From != StatusDraft || details.To != StatusApproved {
		t.Errorf("audit draft→approved = %+v", details)
	}

	// approved → superseded sah; approved → draft ditolak.
	sup, err := env.svc.UpdateUserStory(env.ctx, projectID, s1.ID, upd(s1, StatusSuperseded))
	if err != nil || sup.Status != StatusSuperseded {
		t.Fatalf("approved→superseded = %+v, %v", sup, err)
	}
	_, err = env.svc.UpdateUserStory(env.ctx, projectID, s1.ID, upd(s1, StatusDraft))
	requireCode(t, err, apperr.CodeValInvalid)

	// draft → rejected → draft → approved.
	s2 := newStory()
	rej, err := env.svc.UpdateUserStory(env.ctx, projectID, s2.ID, upd(s2, StatusRejected))
	if err != nil || rej.Status != StatusRejected {
		t.Fatalf("draft→rejected = %+v, %v", rej, err)
	}
	_, err = env.svc.UpdateUserStory(env.ctx, projectID, s2.ID, upd(s2, StatusApproved))
	requireCode(t, err, apperr.CodeValInvalid)
	redraft, err := env.svc.UpdateUserStory(env.ctx, projectID, s2.ID, upd(s2, StatusDraft))
	if err != nil || redraft.Status != StatusDraft {
		t.Fatalf("rejected→draft = %+v, %v", redraft, err)
	}

	// Status kosong / tidak dikirim berarti status dipertahankan.
	s3 := newStory()
	kept, err := env.svc.UpdateUserStory(env.ctx, projectID, s3.ID, upd(s3, ""))
	if err != nil || kept.Status != StatusDraft {
		t.Fatalf("status kosong = %+v, %v", kept, err)
	}

	// Transisi tidak dikenal ditolak.
	_, err = env.svc.UpdateUserStory(env.ctx, projectID, s3.ID, upd(s3, "bogus"))
	requireCode(t, err, apperr.CodeValInvalid)

	// Edit konten + transisi status sekaligus: keduanya tercatat.
	s4 := newStory()
	both := upd(s4, StatusRejected)
	both.IWant = "ekspor CSV"
	edited, err := env.svc.UpdateUserStory(env.ctx, projectID, s4.ID, both)
	if err != nil {
		t.Fatalf("edit+status: %v", err)
	}
	if edited.Version != 2 || edited.Status != StatusRejected || edited.IWant != "ekspor CSV" {
		t.Errorf("edit+status = %+v", edited)
	}

	// Draft AI tidak otomatis resmi.
	aiIn := base
	aiIn.Source = SourceAI
	aiDraft, err := env.svc.CreateUserStory(env.ctx, projectID, aiIn)
	if err != nil {
		t.Fatalf("create AI story: %v", err)
	}
	if aiDraft.Status != StatusDraft || aiDraft.Source != SourceAI {
		t.Errorf("AI story = %+v, want draft/ai", aiDraft)
	}
}

func TestUserStoryDeleteAndRequirementRelation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")
	req, err := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{Title: "Req", Kind: "functional"})
	if err != nil {
		t.Fatalf("create req: %v", err)
	}
	story, err := env.svc.CreateUserStory(env.ctx, projectID, UserStoryInput{
		RequirementID: req.ID, AsA: "user", IWant: "fitur", SoThat: "manfaat",
	})
	if err != nil {
		t.Fatalf("create story: %v", err)
	}

	// Menghapus requirement tidak menghapus story; requirement_id menjadi NULL.
	if err := env.svc.DeleteRequirement(env.ctx, projectID, req.ID); err != nil {
		t.Fatalf("DeleteRequirement: %v", err)
	}
	list, err := env.svc.UserStoriesList(env.ctx, projectID)
	if err != nil || len(list) != 1 || list[0].ID != story.ID {
		t.Fatalf("story hilang setelah requirement dihapus: %+v, %v", list, err)
	}
	if list[0].RequirementID != "" {
		t.Errorf("RequirementID = %q, want kosong (SET NULL)", list[0].RequirementID)
	}

	if err := env.svc.DeleteUserStory(env.ctx, projectID, story.ID); err != nil {
		t.Fatalf("DeleteUserStory: %v", err)
	}
	if n := env.countRows(t, "user_stories", "id = ?", story.ID); n != 0 {
		t.Errorf("story masih ada = %d", n)
	}
	if env.auditCount(t, "user_story.delete") != 1 {
		t.Errorf("audit user_story.delete = %d, want 1", env.auditCount(t, "user_story.delete"))
	}
	err = env.svc.DeleteUserStory(env.ctx, projectID, story.ID)
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestUserStoryProjectIsolation(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")

	storyA, err := env.svc.CreateUserStory(env.ctx, projectA, UserStoryInput{
		AsA: "user A", IWant: "fitur A", SoThat: "manfaat A",
	})
	if err != nil {
		t.Fatalf("create story A: %v", err)
	}

	listB, err := env.svc.UserStoriesList(env.ctx, projectB)
	if err != nil || len(listB) != 0 {
		t.Fatalf("List B = %+v, %v", listB, err)
	}
	_, err = env.svc.UpdateUserStory(env.ctx, projectB, storyA.ID, UserStoryUpdateInput{
		AsA: "bajak", IWant: "bajak", SoThat: "bajak",
	})
	requireCode(t, err, apperr.CodeDBNotFound)
	err = env.svc.DeleteUserStory(env.ctx, projectB, storyA.ID)
	requireCode(t, err, apperr.CodeDBNotFound)

	listA, _ := env.svc.UserStoriesList(env.ctx, projectA)
	if len(listA) != 1 || listA[0].AsA != "user A" {
		t.Errorf("story A berubah: %+v", listA)
	}
}
