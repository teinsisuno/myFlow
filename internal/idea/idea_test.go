package idea

import (
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

func TestGetIdeaReturnsDraftWhenNoRowExists(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	got, err := env.svc.GetIdea(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetIdea: %v", err)
	}
	if got.ProjectID != projectID {
		t.Errorf("ProjectID = %q, want %q", got.ProjectID, projectID)
	}
	if got.Status != "draft" {
		t.Errorf("Status = %q, want draft", got.Status)
	}
	if got.WhatToBuild != "" || got.Problem != "" || got.Solution != "" || got.ExpectedOutcome != "" {
		t.Errorf("idea baru harus kosong: %+v", got)
	}
}

func TestGetIdeaRejectsUnknownOrDeletedProject(t *testing.T) {
	env := newTestEnv(t)
	_, err := env.svc.GetIdea(env.ctx, "tidak-ada")
	requireCode(t, err, apperr.CodeDBNotFound)

	projectID := env.createProject(t, "Dihapus")
	now := db.NowUTC()
	if _, err := env.db.ExecContext(env.ctx,
		`UPDATE projects SET deleted_at = ? WHERE id = ?`, now, projectID); err != nil {
		t.Fatalf("soft delete fixture: %v", err)
	}
	_, err = env.svc.GetIdea(env.ctx, projectID)
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestSaveIdeaPersistsFourRequiredFieldsTrimmed(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	saved, err := env.svc.SaveIdea(env.ctx, projectID, IdeaInput{
		WhatToBuild:     "  Aplikasi toko online  ",
		Problem:         "\tUMKM sulit menjual daring\n",
		Solution:        "Toko online sederhana",
		ExpectedOutcome: "Penjualan naik 20%",
	})
	if err != nil {
		t.Fatalf("SaveIdea: %v", err)
	}
	if saved.Status != "complete" {
		t.Errorf("Status = %q, want complete", saved.Status)
	}
	if saved.WhatToBuild != "Aplikasi toko online" || saved.Problem != "UMKM sulit menjual daring" {
		t.Errorf("field wajib tidak di-trim: %+v", saved)
	}
	if saved.ID == "" || saved.CreatedAt == "" || saved.UpdatedAt == "" {
		t.Errorf("metadata tidak terisi: %+v", saved)
	}

	got, err := env.svc.GetIdea(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetIdea: %v", err)
	}
	if got.ID != saved.ID || got.WhatToBuild != saved.WhatToBuild || got.Problem != saved.Problem ||
		got.Solution != saved.Solution || got.ExpectedOutcome != saved.ExpectedOutcome {
		t.Errorf("GetIdea = %+v, want %+v", got, saved)
	}
	if got.Status != "complete" {
		t.Errorf("GetIdea status = %q, want complete", got.Status)
	}
}

func TestSaveIdeaUpsertsSingleRowAndRecomputesStatus(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	first, err := env.svc.SaveIdea(env.ctx, projectID, IdeaInput{
		WhatToBuild: "A", Problem: "B", Solution: "C", ExpectedOutcome: "D",
	})
	if err != nil {
		t.Fatalf("SaveIdea pertama: %v", err)
	}
	second, err := env.svc.SaveIdea(env.ctx, projectID, IdeaInput{
		WhatToBuild: "A2", Problem: "B2", Solution: "C2",
	})
	if err != nil {
		t.Fatalf("SaveIdea kedua: %v", err)
	}
	if second.ID != first.ID {
		t.Errorf("upsert membuat baris baru: id %q → %q", first.ID, second.ID)
	}
	if second.Status != "draft" {
		t.Errorf("status saat expected_outcome kosong = %q, want draft", second.Status)
	}
	if n := env.countRows(t, "project_ideas", "project_id = ?", projectID); n != 1 {
		t.Errorf("jumlah baris project_ideas = %d, want 1", n)
	}
	if second.CreatedAt != first.CreatedAt {
		t.Errorf("created_at berubah saat upsert: %q → %q", first.CreatedAt, second.CreatedAt)
	}

	got, err := env.svc.GetIdea(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetIdea: %v", err)
	}
	if got.WhatToBuild != "A2" || got.Problem != "B2" || got.Solution != "C2" || got.ExpectedOutcome != "" {
		t.Errorf("nilai setelah upsert = %+v", got)
	}
}

func TestSaveIdeaPersistsAllAdditionalFields(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	in := IdeaInput{
		WhatToBuild:               "Bangun",
		Problem:                   "Masalah",
		Solution:                  "Solusi",
		ExpectedOutcome:           "Hasil",
		Description:               "Deskripsi proyek",
		TargetUsers:               "UMKM",
		BusinessObjectives:        "Omzet naik",
		Scope:                     "Katalog & checkout",
		OutOfScope:                "Pembayaran internasional",
		Constraints:               "Anggaran terbatas",
		Assumptions:               "Pengguna punya ponsel",
		Risks:                     "Kompetitor",
		FunctionalRequirements:    "Login, katalog, keranjang",
		NonFunctionalRequirements: "Cepat, aman",
	}
	saved, err := env.svc.SaveIdea(env.ctx, projectID, in)
	if err != nil {
		t.Fatalf("SaveIdea: %v", err)
	}
	if saved.Description != in.Description || saved.TargetUsers != in.TargetUsers ||
		saved.BusinessObjectives != in.BusinessObjectives || saved.Scope != in.Scope ||
		saved.OutOfScope != in.OutOfScope || saved.Constraints != in.Constraints ||
		saved.Assumptions != in.Assumptions || saved.Risks != in.Risks ||
		saved.FunctionalRequirements != in.FunctionalRequirements ||
		saved.NonFunctionalRequirements != in.NonFunctionalRequirements {
		t.Errorf("field tambahan tidak tersimpan lengkap: %+v", saved)
	}

	got, err := env.svc.GetIdea(env.ctx, projectID)
	if err != nil {
		t.Fatalf("GetIdea: %v", err)
	}
	if got.TargetUsers != "UMKM" || got.Risks != "Kompetitor" || got.NonFunctionalRequirements != "Cepat, aman" {
		t.Errorf("GetIdea field tambahan = %+v", got)
	}
}

func TestSaveIdeaAllowsEmptyRequiredFieldsDuringDraftAutosave(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	saved, err := env.svc.SaveIdea(env.ctx, projectID, IdeaInput{WhatToBuild: "   "})
	if err != nil {
		t.Fatalf("draft autosave dengan field wajib kosong harus diterima: %v", err)
	}
	if saved.Status != "draft" {
		t.Errorf("Status = %q, want draft", saved.Status)
	}
	if saved.WhatToBuild != "" {
		t.Errorf("WhatToBuild = %q, want kosong setelah trim", saved.WhatToBuild)
	}
}

func TestSaveIdeaValidation(t *testing.T) {
	env := newTestEnv(t)

	_, err := env.svc.SaveIdea(env.ctx, "tidak-ada", IdeaInput{WhatToBuild: "X"})
	requireCode(t, err, apperr.CodeDBNotFound)

	projectID := env.createProject(t, "Proyek A")
	_, err = env.svc.SaveIdea(env.ctx, projectID, IdeaInput{
		WhatToBuild: strings.Repeat("a", maxIdeaFieldLen+1),
	})
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "whatToBuild" {
		t.Errorf("detail field = %v, want whatToBuild", ae.Details["field"])
	}

	_, err = env.svc.SaveIdea(env.ctx, projectID, IdeaInput{
		Risks: strings.Repeat("r", maxIdeaFieldLen+1),
	})
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "risks" {
		t.Errorf("detail field = %v, want risks", ae.Details["field"])
	}

	// Tidak ada baris yang tertulis saat validasi gagal.
	if n := env.countRows(t, "project_ideas", "project_id = ?", projectID); n != 0 {
		t.Errorf("baris tertulis = %d, want 0", n)
	}
}
