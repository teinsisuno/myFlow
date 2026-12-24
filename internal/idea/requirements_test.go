package idea

import (
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

func TestRequirementCRUDAndVersioning(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	created, err := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{
		Title:       "  Pengguna dapat login  ",
		Description: "Halaman login dengan rate limit",
		Kind:        "functional",
	})
	if err != nil {
		t.Fatalf("CreateRequirement: %v", err)
	}
	if created.ID == "" || created.ProjectID != projectID {
		t.Errorf("identitas tidak terisi: %+v", created)
	}
	if created.Status != StatusDraft || created.Source != SourceUser || created.Version != 1 {
		t.Errorf("status/source/version = %q/%q/%d, want draft/user/1", created.Status, created.Source, created.Version)
	}
	if created.Title != "Pengguna dapat login" {
		t.Errorf("Title = %q, want ter-trim", created.Title)
	}
	if created.CreatedAt == "" || created.UpdatedAt == "" {
		t.Errorf("timestamp kosong: %+v", created)
	}

	list, err := env.svc.RequirementsList(env.ctx, projectID, "", "")
	if err != nil || len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("RequirementsList = %+v, %v", list, err)
	}

	updated, err := env.svc.UpdateRequirement(env.ctx, projectID, created.ID, RequirementUpdateInput{
		Title:       "Pengguna dapat masuk",
		Description: "Diperbarui",
		Kind:        "constraint",
	})
	if err != nil {
		t.Fatalf("UpdateRequirement: %v", err)
	}
	if updated.Version != 2 {
		t.Errorf("Version = %d, want 2", updated.Version)
	}
	if updated.Title != "Pengguna dapat masuk" || updated.Kind != "constraint" || updated.Description != "Diperbarui" {
		t.Errorf("hasil update = %+v", updated)
	}
	if updated.Status != StatusDraft || updated.Source != SourceUser || updated.CreatedAt != created.CreatedAt {
		t.Errorf("field yang tidak boleh berubah ikut berubah: %+v", updated)
	}
	if env.auditCount(t, "requirement.update") != 1 {
		t.Errorf("audit requirement.update = %d, want 1", env.auditCount(t, "requirement.update"))
	}
	pid, details := env.lastAuditDetails(t, "requirement.update")
	if pid != projectID || details.Version != 2 {
		t.Errorf("audit update = pid %q details %+v", pid, details)
	}

	updated2, err := env.svc.UpdateRequirement(env.ctx, projectID, created.ID, RequirementUpdateInput{
		Title: "Pengguna dapat masuk", Description: "Diperbarui lagi", Kind: "functional",
	})
	if err != nil {
		t.Fatalf("UpdateRequirement kedua: %v", err)
	}
	if updated2.Version != 3 {
		t.Errorf("Version = %d, want 3", updated2.Version)
	}
}

func TestRequirementsListFilters(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	r1, err := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{Title: "R1", Kind: "functional"})
	if err != nil {
		t.Fatalf("create R1: %v", err)
	}
	r2, err := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{Title: "R2", Kind: "constraint"})
	if err != nil {
		t.Fatalf("create R2: %v", err)
	}
	if _, err := env.svc.SetRequirementStatus(env.ctx, projectID, r1.ID, StatusApproved); err != nil {
		t.Fatalf("approve R1: %v", err)
	}

	cases := []struct {
		status, kind string
		want         int
	}{
		{"", "", 2},
		{StatusApproved, "", 1},
		{StatusDraft, "", 1},
		{"", "constraint", 1},
		{StatusApproved, "functional", 1},
		{StatusApproved, "constraint", 0},
	}
	for _, c := range cases {
		list, err := env.svc.RequirementsList(env.ctx, projectID, c.status, c.kind)
		if err != nil {
			t.Fatalf("list(%q,%q): %v", c.status, c.kind, err)
		}
		if len(list) != c.want {
			t.Errorf("list(%q,%q) len = %d, want %d", c.status, c.kind, len(list), c.want)
		}
	}

	_, err = env.svc.RequirementsList(env.ctx, projectID, "bogus", "")
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "status" {
		t.Errorf("field = %v, want status", ae.Details["field"])
	}
	_, err = env.svc.RequirementsList(env.ctx, projectID, "", "bogus")
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "kind" {
		t.Errorf("field = %v, want kind", ae.Details["field"])
	}
	_, err = env.svc.RequirementsList(env.ctx, "tidak-ada", "", "")
	requireCode(t, err, apperr.CodeDBNotFound)

	// R2 tetap draft dan tidak ikut muncul di filter approved.
	_ = r2
	list, _ := env.svc.RequirementsList(env.ctx, projectID, StatusApproved, "")
	if len(list) != 1 || list[0].ID != r1.ID {
		t.Errorf("approved list = %+v", list)
	}
}

func TestRequirementValidation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	_, err := env.svc.CreateRequirement(env.ctx, "tidak-ada", RequirementInput{Title: "X", Kind: "functional"})
	requireCode(t, err, apperr.CodeDBNotFound)

	cases := []struct {
		name  string
		input RequirementInput
		field string
	}{
		{"judul kosong", RequirementInput{Title: "   ", Kind: "functional"}, "title"},
		{"judul terlalu panjang", RequirementInput{Title: strings.Repeat("a", maxTitleLen+1), Kind: "functional"}, "title"},
		{"deskripsi terlalu panjang", RequirementInput{Title: "X", Kind: "functional", Description: strings.Repeat("d", maxLongTextLen+1)}, "description"},
		{"kind kosong", RequirementInput{Title: "X", Kind: ""}, "kind"},
		{"kind asing", RequirementInput{Title: "X", Kind: "lainnya"}, "kind"},
		{"source asing", RequirementInput{Title: "X", Kind: "functional", Source: "robot"}, "source"},
	}
	for _, c := range cases {
		_, err := env.svc.CreateRequirement(env.ctx, projectID, c.input)
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != c.field {
			t.Errorf("%s: field = %v, want %s", c.name, ae.Details["field"], c.field)
		}
	}
	if n := env.countRows(t, "requirements", "project_id = ?", projectID); n != 0 {
		t.Errorf("baris tertulis saat validasi gagal = %d", n)
	}

	created, err := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{Title: "Valid", Kind: "scope"})
	if err != nil {
		t.Fatalf("create valid: %v", err)
	}
	_, err = env.svc.UpdateRequirement(env.ctx, projectID, created.ID, RequirementUpdateInput{Title: " ", Kind: "scope"})
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "title" {
		t.Errorf("update title kosong field = %v", ae.Details["field"])
	}
	_, err = env.svc.UpdateRequirement(env.ctx, projectID, created.ID, RequirementUpdateInput{Title: "Valid", Kind: "asing"})
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "kind" {
		t.Errorf("update kind asing field = %v", ae.Details["field"])
	}

	// Source AI yang dikirim saat create tetap disimpan sebagai draft.
	aiDraft, err := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{
		Title: "Draft AI", Kind: "functional", Source: SourceAI,
	})
	if err != nil {
		t.Fatalf("create AI draft: %v", err)
	}
	if aiDraft.Source != SourceAI || aiDraft.Status != StatusDraft || aiDraft.Version != 1 {
		t.Errorf("AI draft = %+v, want source ai, draft, version 1", aiDraft)
	}
}

func TestRequirementStatusTransitionsAndAudit(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	newReq := func(title string) Requirement {
		t.Helper()
		r, err := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{Title: title, Kind: "functional"})
		if err != nil {
			t.Fatalf("create %s: %v", title, err)
		}
		if n := env.auditCount(t, "requirement.create"); n == 0 {
			t.Fatal("requirement.create harus tercatat di audit")
		}
		return r
	}
	statusOf := func(id string) string {
		t.Helper()
		list, err := env.svc.RequirementsList(env.ctx, projectID, "", "")
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		for _, r := range list {
			if r.ID == id {
				return r.Status
			}
		}
		t.Fatalf("requirement %s tidak ditemukan", id)
		return ""
	}

	// Alur sah: draft → approved → superseded.
	r1 := newReq("R1")
	if _, err := env.svc.SetRequirementStatus(env.ctx, projectID, r1.ID, "bogus"); err == nil {
		t.Error("status asing harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	got, err := env.svc.SetRequirementStatus(env.ctx, projectID, r1.ID, StatusApproved)
	if err != nil {
		t.Fatalf("draft→approved: %v", err)
	}
	if got.Status != StatusApproved {
		t.Errorf("status = %q, want approved", got.Status)
	}
	_, details := env.lastAuditDetails(t, "requirement.status")
	if details.From != StatusDraft || details.To != StatusApproved {
		t.Errorf("audit draft→approved = %+v", details)
	}
	got, err = env.svc.SetRequirementStatus(env.ctx, projectID, r1.ID, StatusSuperseded)
	if err != nil || got.Status != StatusSuperseded {
		t.Fatalf("approved→superseded = %+v, %v", got, err)
	}
	_, details = env.lastAuditDetails(t, "requirement.status")
	if details.From != StatusApproved || details.To != StatusSuperseded {
		t.Errorf("audit approved→superseded = %+v", details)
	}

	// Alur sah: draft → rejected → draft → approved.
	r2 := newReq("R2")
	if _, err := env.svc.SetRequirementStatus(env.ctx, projectID, r2.ID, StatusRejected); err != nil {
		t.Fatalf("draft→rejected: %v", err)
	}
	if _, err := env.svc.SetRequirementStatus(env.ctx, projectID, r2.ID, StatusDraft); err != nil {
		t.Fatalf("rejected→draft: %v", err)
	}
	if _, err := env.svc.SetRequirementStatus(env.ctx, projectID, r2.ID, StatusApproved); err != nil {
		t.Fatalf("draft→approved (kedua): %v", err)
	}

	// R3: approved, untuk uji transisi terlarang.
	r3 := newReq("R3")
	if _, err := env.svc.SetRequirementStatus(env.ctx, projectID, r3.ID, StatusApproved); err != nil {
		t.Fatalf("approve R3: %v", err)
	}
	r4 := newReq("R4")
	if _, err := env.svc.SetRequirementStatus(env.ctx, projectID, r4.ID, StatusRejected); err != nil {
		t.Fatalf("reject R4: %v", err)
	}

	auditBefore := env.auditCount(t, "requirement.status")
	invalid := []struct {
		id  string
		to  string
		cur string
	}{
		{r1.ID, StatusDraft, StatusSuperseded},
		{r1.ID, StatusApproved, StatusSuperseded},
		{r3.ID, StatusDraft, StatusApproved},
		{r3.ID, StatusRejected, StatusApproved},
		{r3.ID, StatusApproved, StatusApproved},
		{r4.ID, StatusApproved, StatusRejected},
		{r4.ID, StatusSuperseded, StatusRejected},
		{r2.ID, StatusDraft, StatusApproved},
		{r2.ID, StatusApproved, StatusApproved},
	}
	for _, c := range invalid {
		_, err := env.svc.SetRequirementStatus(env.ctx, projectID, c.id, c.to)
		requireCode(t, err, apperr.CodeValInvalid)
		if statusOf(c.id) != c.cur {
			t.Errorf("status berubah setelah transisi ditolak: %s → %s", c.cur, c.to)
		}
	}
	if got := env.auditCount(t, "requirement.status"); got != auditBefore {
		t.Errorf("transisi ditolak ikut tercatat: audit %d → %d", auditBefore, got)
	}

	// Total transisi sukses: r1 2, r2 3, r3 1, r4 1 = 7.
	if got := env.auditCount(t, "requirement.status"); got != 7 {
		t.Errorf("audit requirement.status = %d, want 7", got)
	}
	if _, err := env.svc.SetRequirementStatus(env.ctx, projectID, "tidak-ada", StatusApproved); err == nil {
		t.Error("SetRequirementStatus id tidak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestRequirementAIDraftDoesNotBecomeApprovedWithoutAction(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	aiDraft, err := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{
		Title: "Draft dari AI", Kind: "functional", Source: SourceAI,
	})
	if err != nil {
		t.Fatalf("create AI draft: %v", err)
	}
	if aiDraft.Status != StatusDraft {
		t.Fatalf("draft AI langsung berstatus %q, want draft", aiDraft.Status)
	}
	if n := env.countRows(t, "requirements", "project_id = ? AND status = 'approved'", projectID); n != 0 {
		t.Fatalf("requirement approved tanpa aksi = %d", n)
	}
	if n := env.auditCount(t, "requirement.status"); n != 0 {
		t.Fatalf("audit transisi tanpa aksi = %d", n)
	}

	approved, err := env.svc.SetRequirementStatus(env.ctx, projectID, aiDraft.ID, StatusApproved)
	if err != nil {
		t.Fatalf("SetRequirementStatus approved: %v", err)
	}
	if approved.Status != StatusApproved || approved.Source != SourceAI {
		t.Errorf("setelah aksi eksplisit = %+v", approved)
	}
	if n := env.countRows(t, "requirements", "project_id = ? AND status = 'approved'", projectID); n != 1 {
		t.Errorf("approved setelah aksi = %d, want 1", n)
	}
}

func TestRequirementDelete(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	created, err := env.svc.CreateRequirement(env.ctx, projectID, RequirementInput{Title: "Akan dihapus", Kind: "risk"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := env.svc.DeleteRequirement(env.ctx, projectID, created.ID); err != nil {
		t.Fatalf("DeleteRequirement: %v", err)
	}
	if n := env.countRows(t, "requirements", "id = ?", created.ID); n != 0 {
		t.Errorf("baris masih ada setelah delete = %d", n)
	}
	if env.auditCount(t, "requirement.delete") != 1 {
		t.Errorf("audit requirement.delete = %d, want 1", env.auditCount(t, "requirement.delete"))
	}
	if _, details := env.lastAuditDetails(t, "requirement.delete"); details.Title != "Akan dihapus" {
		t.Errorf("details delete = %+v", details)
	}
	err = env.svc.DeleteRequirement(env.ctx, projectID, created.ID)
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestRequirementProjectIsolation(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")

	reqA, err := env.svc.CreateRequirement(env.ctx, projectA, RequirementInput{Title: "Milik A", Kind: "functional"})
	if err != nil {
		t.Fatalf("create A: %v", err)
	}
	reqB, err := env.svc.CreateRequirement(env.ctx, projectB, RequirementInput{Title: "Milik B", Kind: "functional"})
	if err != nil {
		t.Fatalf("create B: %v", err)
	}

	listB, err := env.svc.RequirementsList(env.ctx, projectB, "", "")
	if err != nil || len(listB) != 1 || listB[0].ID != reqB.ID {
		t.Fatalf("List B = %+v, %v", listB, err)
	}

	_, err = env.svc.UpdateRequirement(env.ctx, projectB, reqA.ID, RequirementUpdateInput{Title: "Bajak", Kind: "functional"})
	requireCode(t, err, apperr.CodeDBNotFound)
	_, err = env.svc.SetRequirementStatus(env.ctx, projectB, reqA.ID, StatusApproved)
	requireCode(t, err, apperr.CodeDBNotFound)
	err = env.svc.DeleteRequirement(env.ctx, projectB, reqA.ID)
	requireCode(t, err, apperr.CodeDBNotFound)

	listA, _ := env.svc.RequirementsList(env.ctx, projectA, "", "")
	if len(listA) != 1 || listA[0].ID != reqA.ID || listA[0].Title != "Milik A" || listA[0].Status != StatusDraft {
		t.Errorf("requirement A berubah setelah aksi lintas proyek: %+v", listA)
	}

	// Proyek soft-deleted diperlakukan sebagai tidak ditemukan.
	now := db.NowUTC()
	if _, err := env.db.ExecContext(env.ctx, `UPDATE projects SET deleted_at = ? WHERE id = ?`, now, projectA); err != nil {
		t.Fatalf("soft delete A: %v", err)
	}
	_, err = env.svc.RequirementsList(env.ctx, projectA, "", "")
	requireCode(t, err, apperr.CodeDBNotFound)
}
