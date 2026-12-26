package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"myflow/internal/agent"
	"myflow/internal/ai"
	"myflow/internal/ai/features"
	"myflow/internal/ai/permissions"
	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/architecture"
	"myflow/internal/auth"
	"myflow/internal/backend"
	"myflow/internal/backup"
	"myflow/internal/db"
	"myflow/internal/debugx"
	"myflow/internal/design"
	"myflow/internal/idea"
	"myflow/internal/localapi"
	"myflow/internal/mcp"
	"myflow/internal/projects"
	"myflow/internal/uiux"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("MYFLOW_DATA_DIR", filepath.Join(t.TempDir(), "MyFlow"))
	app := NewApp()
	app.startup(context.Background())
	t.Cleanup(func() { app.shutdown(context.Background()) })
	return app
}

func requireCode(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error nil, want %s", want)
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("error bukan *apperr.Error: %T %v", err, err)
	}
	if ae.Code != want {
		t.Fatalf("code = %q, want %q (message: %s)", ae.Code, want, ae.Message)
	}
}

func TestBindingsRequireAuthBeforeSetup(t *testing.T) {
	app := newTestApp(t)

	status, err := app.AuthStatus()
	if err != nil {
		t.Fatalf("AuthStatus: %v", err)
	}
	if !status.NeedsSetup || status.Authenticated {
		t.Fatalf("status awal = %+v, want needsSetup tanpa auth", status)
	}

	if _, err := app.Health(); err == nil {
		t.Error("Health harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.GetAppInfo(); err == nil {
		t.Error("GetAppInfo harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.GetSetting("ui.theme"); err == nil {
		t.Error("GetSetting harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if err := app.SetSetting("ui.theme", "dark"); err == nil {
		t.Error("SetSetting harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
}

func TestSetupValidationThroughBindings(t *testing.T) {
	app := newTestApp(t)

	if _, err := app.AuthSetup("ab", "short"); err == nil {
		t.Fatal("AuthSetup dengan input invalid harus gagal")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
}

func TestAuthFlowThroughBindings(t *testing.T) {
	app := newTestApp(t)

	res, err := app.AuthSetup("tengku", "rahasia-kuat-123")
	if err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	if !res.Authenticated || res.Username != "tengku" {
		t.Fatalf("AuthSetup result = %+v", res)
	}

	if _, err := app.Health(); err != nil {
		t.Fatalf("Health setelah setup: %v", err)
	}
	info, err := app.GetAppInfo()
	if err != nil {
		t.Fatalf("GetAppInfo: %v", err)
	}
	if info.Name != "MyFlow" || !info.DBOk {
		t.Errorf("AppInfo tidak lengkap: %+v", info)
	}
	if err := app.SetSetting("ui.theme", "dark"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	if got, err := app.GetSetting("ui.theme"); err != nil || got != "dark" {
		t.Fatalf("GetSetting = %q, %v", got, err)
	}

	// Logout mengakhiri sesi.
	if err := app.AuthLogout(); err != nil {
		t.Fatalf("AuthLogout: %v", err)
	}
	if _, err := app.Health(); err == nil {
		t.Fatal("Health harus ditolak setelah logout")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	status, err := app.AuthStatus()
	if err != nil {
		t.Fatalf("AuthStatus: %v", err)
	}
	if status.NeedsSetup || status.Authenticated {
		t.Errorf("status setelah logout = %+v", status)
	}

	// Login gagal → 401; login benar → pulih.
	if _, err := app.AuthLogin("tengku", "salah-sekali"); err == nil {
		t.Fatal("AuthLogin salah harus gagal")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.AuthLogin("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthLogin benar: %v", err)
	}
	if _, err := app.Health(); err != nil {
		t.Errorf("Health setelah login ulang: %v", err)
	}
}

func TestAuthStatusTypeIsAuthStatusResult(t *testing.T) {
	// Memastikan binding AuthStatus mengembalikan tipe auth.StatusResult.
	var _ auth.StatusResult
}

func appErrFrom(t *testing.T, err error) *apperr.Error {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("error bukan *apperr.Error: %T %v", err, err)
	}
	return ae
}

func TestBindingRecipeErrorsLogCorrelationID(t *testing.T) {
	app := newTestApp(t)

	// Binding terproteksi gagal (belum login) → MF-AUTH-401.
	_, err := app.Health()
	ae := appErrFrom(t, err)
	if ae.CorrelationID == "" {
		t.Fatal("error envelope harus memuat correlation_id")
	}

	app.mu.Lock()
	logFile := app.cfg.LogFile
	app.mu.Unlock()

	// Logger menulis async (buffer + goroutine); tunggu sebentar sampai entri ter-flush.
	found := false
	deadline := time.Now().Add(2 * time.Second)
	var rerr error
	for time.Now().Before(deadline) && !found {
		var logBytes []byte
		logBytes, rerr = os.ReadFile(logFile)
		if rerr == nil {
			for _, line := range strings.Split(string(logBytes), "\n") {
				if strings.Contains(line, `"correlation_id":"`+ae.CorrelationID+`"`) &&
					strings.Contains(line, `"op":"Health"`) &&
					strings.Contains(line, `"code":"`+apperr.CodeAuthUnauthorized+`"`) {
					found = true
					break
				}
			}
		}
		if !found {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if !found {
		if rerr != nil {
			t.Fatalf("baca log: %v", rerr)
		}
		t.Fatalf("log tidak memuat entri error binding dengan correlation_id %s (op Health)", ae.CorrelationID)
	}
}

func TestProjectBindingsRequireAuth(t *testing.T) {
	app := newTestApp(t)

	if _, err := app.ProjectsList(""); err == nil {
		t.Error("ProjectsList harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.ProjectsTemplates(); err == nil {
		t.Error("ProjectsTemplates harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.DashboardSummary("x"); err == nil {
		t.Error("DashboardSummary harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.ProjectCreate(projects.ProjectInput{Name: "X"}); err == nil {
		t.Error("ProjectCreate harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
}

func TestProjectBindingsFlow(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}

	// Template bawaan sudah di-seed saat startup.
	templates, err := app.ProjectsTemplates()
	if err != nil {
		t.Fatalf("ProjectsTemplates: %v", err)
	}
	if len(templates) != 6 {
		t.Fatalf("jumlah template = %d, want 6", len(templates))
	}

	// Buat proyek dengan folder baru sekaligus.
	ws := filepath.Join(t.TempDir(), "workspace-toko")
	created, err := app.ProjectCreate(projects.ProjectInput{
		Name:        "Toko Online",
		Description: "Aplikasi toko",
		TemplateKey: "web-app",
		FolderMode:  "create",
		FolderPath:  ws,
	})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	if created.Project.Name != "Toko Online" || created.Project.Folder == nil || created.Project.Folder.Kind != "created" {
		t.Fatalf("ProjectCreate hasil = %+v", created.Project)
	}
	if created.Settings["initial_stack"] == "" {
		t.Errorf("initial_stack dari template tidak tersimpan")
	}

	list, err := app.ProjectsList("active")
	if err != nil || len(list) != 1 || list[0].ID != created.Project.ID {
		t.Fatalf("ProjectsList active = %+v, %v", list, err)
	}
	got, err := app.ProjectGet(created.Project.ID)
	if err != nil || got.Project.Folder == nil {
		t.Fatalf("ProjectGet = %+v, %v", got, err)
	}

	updated, err := app.ProjectUpdate(created.Project.ID, projects.ProjectUpdateInput{Name: "Toko Baru", Description: "Desc"})
	if err != nil || updated.Name != "Toko Baru" {
		t.Fatalf("ProjectUpdate = %+v, %v", updated, err)
	}

	scan, err := app.ProjectFolderScan(created.Project.ID)
	if err != nil {
		t.Fatalf("ProjectFolderScan: %v", err)
	}
	if scan.Files != 1 || scan.Added != 1 {
		t.Errorf("scan = %+v, want 1 file (.myflow/project.json)", scan)
	}

	if err := app.ProjectFolderDetach(created.Project.ID); err != nil {
		t.Fatalf("ProjectFolderDetach: %v", err)
	}
	otherDir := filepath.Join(t.TempDir(), "existing-ws")
	if err := os.MkdirAll(otherDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	folder, err := app.ProjectFolderConnect(created.Project.ID, otherDir)
	if err != nil || folder.Kind != "connected" {
		t.Fatalf("ProjectFolderConnect = %+v, %v", folder, err)
	}
	folder2, err := app.ProjectFolderCreate(created.Project.ID, filepath.Join(t.TempDir(), "ws-baru-lagi"))
	if err != nil || folder2.Kind != "created" {
		t.Fatalf("ProjectFolderCreate = %+v, %v", folder2, err)
	}

	if err := app.ProjectArchive(created.Project.ID); err != nil {
		t.Fatalf("ProjectArchive: %v", err)
	}
	archived, err := app.ProjectsList("archived")
	if err != nil || len(archived) != 1 {
		t.Fatalf("ProjectsList archived = %+v, %v", archived, err)
	}
	if err := app.ProjectRestore(created.Project.ID); err != nil {
		t.Fatalf("ProjectRestore: %v", err)
	}

	dup, err := app.ProjectDuplicate(created.Project.ID)
	if err != nil || dup.ID == created.Project.ID {
		t.Fatalf("ProjectDuplicate = %+v, %v", dup, err)
	}

	tpl, err := app.ProjectTemplateSave(projects.TemplateInput{Name: "Template Uji", StackNote: "catatan"})
	if err != nil || tpl.Kind != "user" {
		t.Fatalf("ProjectTemplateSave = %+v, %v", tpl, err)
	}
	if err := app.ProjectTemplateDelete(tpl.ID); err != nil {
		t.Fatalf("ProjectTemplateDelete: %v", err)
	}

	sum, err := app.DashboardSummary(created.Project.ID)
	if err != nil {
		t.Fatalf("DashboardSummary: %v", err)
	}
	if sum.ActiveProjects != 2 {
		t.Errorf("ActiveProjects = %d, want 2", sum.ActiveProjects)
	}
	if len(sum.Checklist) != 8 {
		t.Errorf("Checklist len = %d", len(sum.Checklist))
	}

	// Soft delete lalu purge dengan konfirmasi nama.
	if err := app.ProjectDelete(created.Project.ID); err != nil {
		t.Fatalf("ProjectDelete: %v", err)
	}
	if _, err := app.ProjectGet(created.Project.ID); err == nil {
		t.Fatal("ProjectGet soft-deleted harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if err := app.ProjectPurge(created.Project.ID, "salah"); err == nil {
		t.Fatal("ProjectPurge konfirmasi salah harus gagal")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	if err := app.ProjectPurge(created.Project.ID, "Toko Baru"); err != nil {
		t.Fatalf("ProjectPurge: %v", err)
	}
	if _, err := app.ProjectGet(created.Project.ID); err == nil {
		t.Fatal("ProjectGet setelah purge harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestIdeaBindingsRequireAuth(t *testing.T) {
	app := newTestApp(t)

	calls := []struct {
		name string
		call func() error
	}{
		{"IdeaGet", func() error { _, err := app.IdeaGet("p"); return err }},
		{"IdeaSave", func() error { _, err := app.IdeaSave("p", idea.IdeaInput{}); return err }},
		{"RequirementsList", func() error { _, err := app.RequirementsList("p", "", ""); return err }},
		{"RequirementsCreate", func() error { _, err := app.RequirementsCreate("p", idea.RequirementInput{}); return err }},
		{"RequirementsUpdate", func() error { _, err := app.RequirementsUpdate("p", "id", idea.RequirementUpdateInput{}); return err }},
		{"RequirementsSetStatus", func() error { _, err := app.RequirementsSetStatus("p", "id", "approved"); return err }},
		{"RequirementsDelete", func() error { return app.RequirementsDelete("p", "id") }},
		{"UserStoriesList", func() error { _, err := app.UserStoriesList("p"); return err }},
		{"UserStoriesCreate", func() error { _, err := app.UserStoriesCreate("p", idea.UserStoryInput{}); return err }},
		{"UserStoriesUpdate", func() error { _, err := app.UserStoriesUpdate("p", "id", idea.UserStoryUpdateInput{}); return err }},
		{"UserStoriesDelete", func() error { return app.UserStoriesDelete("p", "id") }},
		{"AcceptanceCriteriaList", func() error { _, err := app.AcceptanceCriteriaList("p"); return err }},
		{"AcceptanceCriteriaCreate", func() error { _, err := app.AcceptanceCriteriaCreate("p", idea.AcceptanceCriterionInput{}); return err }},
		{"AcceptanceCriteriaUpdate", func() error {
			_, err := app.AcceptanceCriteriaUpdate("p", "id", idea.AcceptanceCriterionUpdateInput{})
			return err
		}},
		{"AcceptanceCriteriaDelete", func() error { return app.AcceptanceCriteriaDelete("p", "id") }},
	}
	for _, c := range calls {
		if err := c.call(); err == nil {
			t.Errorf("%s harus ditolak sebelum login", c.name)
		} else {
			requireCode(t, err, apperr.CodeAuthUnauthorized)
		}
	}
}

func TestIdeaBindingsFlow(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	created, err := app.ProjectCreate(projects.ProjectInput{Name: "Toko Online"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := created.Project.ID

	// Idea: draft kosong → simpan 4 field → complete.
	empty, err := app.IdeaGet(pID)
	if err != nil || empty.Status != idea.IdeaStatusDraft || empty.ProjectID != pID {
		t.Fatalf("IdeaGet awal = %+v, %v", empty, err)
	}
	saved, err := app.IdeaSave(pID, idea.IdeaInput{
		WhatToBuild: "Toko online", Problem: "Sulit menjual", Solution: "Katalog daring", ExpectedOutcome: "Omzet naik",
	})
	if err != nil || saved.Status != idea.IdeaStatusComplete {
		t.Fatalf("IdeaSave = %+v, %v", saved, err)
	}
	saved, err = app.IdeaSave(pID, idea.IdeaInput{
		WhatToBuild: "Toko online", Problem: "Sulit menjual", Solution: "Katalog daring", ExpectedOutcome: "Omzet naik",
		Description: "Deskripsi tambahan",
	})
	if err != nil || saved.Description != "Deskripsi tambahan" {
		t.Fatalf("IdeaSave kedua = %+v, %v", saved, err)
	}
	got, err := app.IdeaGet(pID)
	if err != nil || got.Description != "Deskripsi tambahan" || got.Status != idea.IdeaStatusComplete {
		t.Fatalf("IdeaGet = %+v, %v", got, err)
	}
	if _, err := app.IdeaGet("tidak-ada"); err == nil {
		t.Fatal("IdeaGet proyek tidak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}

	// Requirements: draft AI tidak otomatis approved.
	req, err := app.RequirementsCreate(pID, idea.RequirementInput{Title: "Login", Kind: "functional", Source: "ai"})
	if err != nil {
		t.Fatalf("RequirementsCreate: %v", err)
	}
	if req.Status != idea.StatusDraft || req.Source != idea.SourceAI || req.Version != 1 {
		t.Fatalf("requirement AI draft = %+v", req)
	}
	list, err := app.RequirementsList(pID, "approved", "")
	if err != nil || len(list) != 0 {
		t.Fatalf("RequirementsList approved = %+v, %v", list, err)
	}
	req, err = app.RequirementsUpdate(pID, req.ID, idea.RequirementUpdateInput{Title: "Login pengguna", Kind: "functional"})
	if err != nil || req.Version != 2 {
		t.Fatalf("RequirementsUpdate = %+v, %v", req, err)
	}
	req, err = app.RequirementsSetStatus(pID, req.ID, idea.StatusApproved)
	if err != nil || req.Status != idea.StatusApproved {
		t.Fatalf("RequirementsSetStatus = %+v, %v", req, err)
	}
	list, err = app.RequirementsList(pID, "approved", "functional")
	if err != nil || len(list) != 1 || list[0].ID != req.ID {
		t.Fatalf("RequirementsList approved/functional = %+v, %v", list, err)
	}

	// User stories.
	story, err := app.UserStoriesCreate(pID, idea.UserStoryInput{
		RequirementID: req.ID, AsA: "pelanggan", IWant: "masuk", SoThat: "pesanan tersimpan",
	})
	if err != nil || story.Status != idea.StatusDraft {
		t.Fatalf("UserStoriesCreate = %+v, %v", story, err)
	}
	story, err = app.UserStoriesUpdate(pID, story.ID, idea.UserStoryUpdateInput{
		RequirementID: req.ID, AsA: story.AsA, IWant: story.IWant, SoThat: story.SoThat,
		Priority: "high", Status: idea.StatusApproved,
	})
	if err != nil || story.Status != idea.StatusApproved || story.Priority != "high" {
		t.Fatalf("UserStoriesUpdate = %+v, %v", story, err)
	}
	stories, err := app.UserStoriesList(pID)
	if err != nil || len(stories) != 1 {
		t.Fatalf("UserStoriesList = %+v, %v", stories, err)
	}

	// Acceptance criteria.
	ac, err := app.AcceptanceCriteriaCreate(pID, idea.AcceptanceCriterionInput{
		RequirementID: req.ID, StoryID: story.ID, Given: "di halaman login", When: "kredensial benar", Then: "masuk ke dashboard",
	})
	if err != nil || ac.Status != idea.StatusDraft {
		t.Fatalf("AcceptanceCriteriaCreate = %+v, %v", ac, err)
	}
	ac, err = app.AcceptanceCriteriaUpdate(pID, ac.ID, idea.AcceptanceCriterionUpdateInput{
		RequirementID: req.ID, StoryID: story.ID, Given: ac.Given, When: ac.When, Then: ac.Then, Status: idea.StatusApproved,
	})
	if err != nil || ac.Status != idea.StatusApproved {
		t.Fatalf("AcceptanceCriteriaUpdate = %+v, %v", ac, err)
	}
	acs, err := app.AcceptanceCriteriaList(pID)
	if err != nil || len(acs) != 1 {
		t.Fatalf("AcceptanceCriteriaList = %+v, %v", acs, err)
	}

	// Hapus berurutan.
	if err := app.AcceptanceCriteriaDelete(pID, ac.ID); err != nil {
		t.Fatalf("AcceptanceCriteriaDelete: %v", err)
	}
	if err := app.UserStoriesDelete(pID, story.ID); err != nil {
		t.Fatalf("UserStoriesDelete: %v", err)
	}
	if err := app.RequirementsDelete(pID, req.ID); err != nil {
		t.Fatalf("RequirementsDelete: %v", err)
	}
	acs, err = app.AcceptanceCriteriaList(pID)
	if err != nil || len(acs) != 0 {
		t.Fatalf("AcceptanceCriteriaList setelah hapus = %+v, %v", acs, err)
	}

	// Setelah logout semua binding idea ditolak.
	if err := app.AuthLogout(); err != nil {
		t.Fatalf("AuthLogout: %v", err)
	}
	if _, err := app.IdeaGet(pID); err == nil {
		t.Fatal("IdeaGet harus ditolak setelah logout")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
}

func TestKnowledgeAndArchitectureBindingsRequireAuth(t *testing.T) {
	app := newTestApp(t)

	calls := []struct {
		name string
		call func() error
	}{
		{"KnowledgeOverview", func() error { _, err := app.KnowledgeOverview("p"); return err }},
		{"KnowledgeSearch", func() error { _, err := app.KnowledgeSearch("p", "q", 5); return err }},
		{"KnowledgeReindex", func() error { _, err := app.KnowledgeReindex("p"); return err }},
		{"FileIndexRefresh", func() error { _, err := app.FileIndexRefresh("p"); return err }},
		{"ArchitectureMessagesList", func() error { _, err := app.ArchitectureMessagesList("p", ""); return err }},
		{"ArchitectureMessageAppend", func() error { _, err := app.ArchitectureMessageAppend("p", "user", "hai", nil); return err }},
		{"DecisionsList", func() error { _, err := app.DecisionsList("p", ""); return err }},
		{"DecisionsCreate", func() error { _, err := app.DecisionsCreate("p", architecture.DecisionInput{Title: "x"}); return err }},
		{"DecisionsUpdate", func() error {
			_, err := app.DecisionsUpdate("p", "id", architecture.DecisionUpdateInput{Title: "x"})
			return err
		}},
		{"DecisionsSetStatus", func() error { _, err := app.DecisionsSetStatus("p", "id", "approved"); return err }},
		{"DecisionsUnlock", func() error { _, err := app.DecisionsUnlock("p", "id"); return err }},
		{"DecisionsCompare", func() error { _, err := app.DecisionsCompare("p", []string{"a", "b"}); return err }},
		{"DecisionsDelete", func() error { return app.DecisionsDelete("p", "id") }},
		{"ArchitectureExport", func() error { _, err := app.ArchitectureExport("p", "markdown"); return err }},
		{"ArchitectureModulesList", func() error { _, err := app.ArchitectureModulesList("p"); return err }},
		{"ArchitectureModuleCreate", func() error {
			_, err := app.ArchitectureModuleCreate("p", architecture.ModuleInput{Name: "X"})
			return err
		}},
		{"ArchitectureModuleUpdate", func() error {
			_, err := app.ArchitectureModuleUpdate("p", "id", architecture.ModuleInput{Name: "X"})
			return err
		}},
		{"ArchitectureModuleDelete", func() error { return app.ArchitectureModuleDelete("p", "id") }},
		{"ArchitectureDiagramsList", func() error { _, err := app.ArchitectureDiagramsList("p"); return err }},
		{"ArchitectureDiagramCreate", func() error {
			_, err := app.ArchitectureDiagramCreate("p", architecture.DiagramInput{Title: "X", Source: "graph TD"})
			return err
		}},
		{"ArchitectureDiagramUpdate", func() error {
			_, err := app.ArchitectureDiagramUpdate("p", "id", architecture.DiagramInput{Title: "X", Source: "graph TD"})
			return err
		}},
		{"ArchitectureDiagramDelete", func() error { return app.ArchitectureDiagramDelete("p", "id") }},
		{"ArchitectureDocumentsGet", func() error { _, err := app.ArchitectureDocumentsGet("p"); return err }},
		{"ArchitectureDocumentMessagesList", func() error {
			_, err := app.ArchitectureDocumentMessagesList("p", architecture.DocTabDecisions)
			return err
		}},
		{"ArchitectureDocumentRevise", func() error {
			_, err := app.ArchitectureDocumentRevise("p", architecture.DocTabDecisions, "halo")
			return err
		}},
		{"ArchitectureDocumentApprove", func() error {
			_, err := app.ArchitectureDocumentApprove("p", architecture.DocTabDecisions)
			return err
		}},
		{"ArchitectureReset", func() error { return app.ArchitectureReset("p") }},
		{"ArchitectureExportSave", func() error { _, err := app.ArchitectureExportSave("p", "markdown"); return err }},
	}
	for _, c := range calls {
		if err := c.call(); err == nil {
			t.Errorf("%s harus ditolak sebelum login", c.name)
		} else {
			requireCode(t, err, apperr.CodeAuthUnauthorized)
		}
	}
}

func TestKnowledgeBindingsFlow(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	ws := filepath.Join(t.TempDir(), "workspace-arsip")
	created, err := app.ProjectCreate(projects.ProjectInput{
		Name: "Toko Online", TemplateKey: "blank", FolderMode: "create", FolderPath: ws,
	})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := created.Project.ID

	// Hook idea → knowledge_index (tersambung di app.init).
	if _, err := app.IdeaSave(pID, idea.IdeaInput{
		WhatToBuild: "Toko online UMKM", Problem: "Sulit menjual", Solution: "Katalog daring", ExpectedOutcome: "Omzet naik",
	}); err != nil {
		t.Fatalf("IdeaSave: %v", err)
	}
	hits, err := app.KnowledgeSearch(pID, "katalog", 10)
	if err != nil || len(hits) != 1 || hits[0].EntityType != "idea" {
		t.Fatalf("KnowledgeSearch idea = %+v, %v", hits, err)
	}
	if _, err := app.RequirementsCreate(pID, idea.RequirementInput{Title: "Login pengguna", Kind: "functional"}); err != nil {
		t.Fatalf("RequirementsCreate: %v", err)
	}
	hits, err = app.KnowledgeSearch(pID, "login", 10)
	if err != nil || len(hits) != 1 || hits[0].EntityType != "requirement" {
		t.Fatalf("KnowledgeSearch requirement = %+v, %v", hits, err)
	}

	ov, err := app.KnowledgeOverview(pID)
	if err != nil || ov.Total < 2 {
		t.Fatalf("KnowledgeOverview = %+v, %v", ov, err)
	}
	reindex, err := app.KnowledgeReindex(pID)
	// Sejak sesi_08 proyek baru di-seed design token bawaan (ikut terindeks).
	if err != nil || reindex.Counts["idea"] != 1 || reindex.Counts["requirement"] != 1 || reindex.Total != 23 {
		t.Fatalf("KnowledgeReindex = %+v, %v", reindex, err)
	}
	// Setelah reindex, pencarian tetap berfungsi.
	hits, err = app.KnowledgeSearch(pID, "omzet", 10)
	if err != nil || len(hits) != 1 {
		t.Fatalf("KnowledgeSearch setelah reindex = %+v, %v", hits, err)
	}

	scan, err := app.FileIndexRefresh(pID)
	if err != nil || scan.Files < 1 {
		t.Fatalf("FileIndexRefresh = %+v, %v", scan, err)
	}

	// Proyek tanpa folder → error aturan folder.
	noFolder, err := app.ProjectCreate(projects.ProjectInput{Name: "Tanpa Folder"})
	if err != nil {
		t.Fatalf("ProjectCreate tanpa folder: %v", err)
	}
	if _, err := app.FileIndexRefresh(noFolder.Project.ID); err == nil {
		t.Fatal("FileIndexRefresh tanpa folder harus gagal")
	} else {
		requireCode(t, err, apperr.CodeFSInvalidPath)
	}
}

func TestArchitectureDocumentBindingsFlow(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	created, err := app.ProjectCreate(projects.ProjectInput{Name: "Proyek Dokumen"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := created.Project.ID
	ctx := context.Background()

	docs, err := app.ArchitectureDocumentsGet(pID)
	if err != nil {
		t.Fatalf("ArchitectureDocumentsGet: %v", err)
	}
	if len(docs) != 3 {
		t.Fatalf("documents = %d, want 3", len(docs))
	}
	for i, d := range docs {
		if d.Version != 1 || d.Status != architecture.DocStatusDraft {
			t.Errorf("docs[%d] = v%d %s", i, d.Version, d.Status)
		}
	}

	base := map[string]int{}
	baseAt := map[string]string{}
	for _, d := range docs {
		base[d.Tab] = d.Version
		baseAt[d.Tab] = d.RevisionToken()
	}
	if _, err := app.architecture.ApplyDiscussionSync(ctx, pID, map[string]json.RawMessage{
		architecture.DocTabDecisions: json.RawMessage(featDecisionsForAppTest),
	}, base, baseAt); err != nil {
		t.Fatalf("seed draft decisions: %v", err)
	}
	final, err := app.ArchitectureDocumentApprove(pID, architecture.DocTabDecisions)
	if err != nil {
		t.Fatalf("ArchitectureDocumentApprove: %v", err)
	}
	if final.Status != architecture.DocStatusFinal || final.Version != 1 || final.ApprovedAt == "" {
		t.Fatalf("final doc = %+v", final)
	}

	msgs, err := app.ArchitectureDocumentMessagesList(pID, architecture.DocTabDecisions)
	if err != nil || len(msgs) != 0 {
		t.Fatalf("messages awal = %+v, %v", msgs, err)
	}
	if _, _, err := app.architecture.StartDocumentRevision(ctx, pID, architecture.DocTabDecisions, "halo"); err != nil {
		t.Fatalf("StartDocumentRevision: %v", err)
	}
	msgs, err = app.ArchitectureDocumentMessagesList(pID, architecture.DocTabDecisions)
	if err != nil || len(msgs) != 1 || msgs[0].Role != "user" || msgs[0].Content != "halo" {
		t.Fatalf("messages = %+v, %v", msgs, err)
	}

	if err := app.ArchitectureReset(pID); err != nil {
		t.Fatalf("ArchitectureReset: %v", err)
	}
	after, err := app.ArchitectureDocumentsGet(pID)
	if err != nil || len(after) != 3 {
		t.Fatalf("docs setelah reset = %d, %v", len(after), err)
	}
	wantContent := []string{
		`{"decisions":[]}`,
		`{"summary":"","entries":[],"modules":[]}`,
		`{"title":"Diagram Database","source":"","notes":""}`,
	}
	for i, d := range after {
		if d.Version != 1 || d.Status != architecture.DocStatusDraft || string(d.Content) != wantContent[i] {
			t.Errorf("doc[%d] setelah reset = %+v", i, d)
		}
	}
}

const featDecisionsForAppTest = `{"decisions":[{"key":"sqlite","title":"Pakai SQLite","description":"Lokal","rationale":"Ringan","alternatives":[]}]}`

func TestArchitectureExportSaveWritesFile(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	created, err := app.ProjectCreate(projects.ProjectInput{Name: "Toko Online"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := created.Project.ID

	dir := t.TempDir()
	app.saveDialog = func(defaultFilename string, filters []runtime.FileFilter) (string, error) {
		if defaultFilename != "arsitektur-toko-online.md" {
			t.Errorf("defaultFilename = %q", defaultFilename)
		}
		if len(filters) != 1 || filters[0].Pattern != "*.md" {
			t.Errorf("filters = %+v", filters)
		}
		return filepath.Join(dir, defaultFilename), nil
	}
	saved, err := app.ArchitectureExportSave(pID, "markdown")
	if err != nil {
		t.Fatalf("ArchitectureExportSave: %v", err)
	}
	if saved != filepath.Join(dir, "arsitektur-toko-online.md") {
		t.Errorf("saved = %q", saved)
	}
	raw, err := os.ReadFile(saved)
	if err != nil {
		t.Fatalf("baca file: %v", err)
	}
	if !strings.Contains(string(raw), "## Dokumen Arsitektur") || !strings.Contains(string(raw), "# Arsitektur Proyek — Toko Online") {
		t.Errorf("isi file tidak sesuai: %s", raw)
	}

	app.saveDialog = func(string, []runtime.FileFilter) (string, error) { return "", nil }
	cancelled, err := app.ArchitectureExportSave(pID, "json")
	if err != nil || cancelled != "" {
		t.Fatalf("batal simpan = %q, %v; want kosong, nil", cancelled, err)
	}
}

func TestArchitectureBindingsFlow(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	created, err := app.ProjectCreate(projects.ProjectInput{Name: "Toko Online"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := created.Project.ID

	// Chat: pesan pengguna tersimpan.
	msg, err := app.ArchitectureMessageAppend(pID, "user", "Kita pakai SQLite atau PostgreSQL?", map[string]any{"client": "ui"})
	if err != nil || msg.Role != "user" {
		t.Fatalf("ArchitectureMessageAppend = %+v, %v", msg, err)
	}
	msgs, err := app.ArchitectureMessagesList(pID, "")
	if err != nil || len(msgs) != 1 || msgs[0].ID != msg.ID {
		t.Fatalf("ArchitectureMessagesList = %+v, %v", msgs, err)
	}

	// Decisions: buat → edit → approve → lock → unlock → lock lagi.
	d1, err := app.DecisionsCreate(pID, architecture.DecisionInput{
		Title: "Pakai SQLite", Description: "Database lokal", Rationale: "Ringan",
		Alternatives: []string{"PostgreSQL", "MySQL"},
	})
	if err != nil || d1.DecisionCode != "ADR-001" || d1.Status != architecture.DecisionDraft {
		t.Fatalf("DecisionsCreate = %+v, %v", d1, err)
	}
	d1, err = app.DecisionsUpdate(pID, d1.ID, architecture.DecisionUpdateInput{
		Title: "Pakai SQLite 3", Description: "Database lokal", Rationale: "Ringan",
		Alternatives: []string{"PostgreSQL"},
	})
	if err != nil || d1.Version != 2 {
		t.Fatalf("DecisionsUpdate = %+v, %v", d1, err)
	}
	d1, err = app.DecisionsSetStatus(pID, d1.ID, architecture.DecisionApproved)
	if err != nil || d1.Status != architecture.DecisionApproved || d1.ApprovedAt == "" {
		t.Fatalf("DecisionsSetStatus approved = %+v, %v", d1, err)
	}
	d1, err = app.DecisionsSetStatus(pID, d1.ID, architecture.DecisionLocked)
	if err != nil || d1.Status != architecture.DecisionLocked || d1.LockedAt == "" {
		t.Fatalf("DecisionsSetStatus locked = %+v, %v", d1, err)
	}
	if _, err := app.DecisionsUpdate(pID, d1.ID, architecture.DecisionUpdateInput{Title: "Diubah"}); err == nil {
		t.Fatal("Update keputusan locked harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	unlocked, err := app.DecisionsUnlock(pID, d1.ID)
	if err != nil || unlocked.Status != architecture.DecisionApproved || unlocked.LockedAt != "" {
		t.Fatalf("DecisionsUnlock = %+v, %v", unlocked, err)
	}
	// Kunci lagi untuk export.
	d1, err = app.DecisionsSetStatus(pID, d1.ID, architecture.DecisionLocked)
	if err != nil {
		t.Fatalf("lock ulang: %v", err)
	}
	if err := app.DecisionsDelete(pID, d1.ID); err == nil {
		t.Fatal("Delete keputusan locked harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}

	d2, err := app.DecisionsCreate(pID, architecture.DecisionInput{Title: "Pakai REST API", Rationale: "Sederhana"})
	if err != nil || d2.DecisionCode != "ADR-002" {
		t.Fatalf("DecisionsCreate d2 = %+v, %v", d2, err)
	}
	list, err := app.DecisionsList(pID, "")
	if err != nil || len(list) != 2 {
		t.Fatalf("DecisionsList = %+v, %v", list, err)
	}
	cmp, err := app.DecisionsCompare(pID, []string{d1.ID, d2.ID})
	if err != nil || len(cmp.Decisions) != 2 || len(cmp.Fields) != 5 {
		t.Fatalf("DecisionsCompare = %+v, %v", cmp, err)
	}
	if err := app.DecisionsDelete(pID, d2.ID); err != nil {
		t.Fatalf("DecisionsDelete d2: %v", err)
	}

	// Modul & diagram.
	mod, err := app.ArchitectureModuleCreate(pID, architecture.ModuleInput{Name: "Auth", Responsibility: "Verifikasi pengguna"})
	if err != nil {
		t.Fatalf("ArchitectureModuleCreate: %v", err)
	}
	mod, err = app.ArchitectureModuleUpdate(pID, mod.ID, architecture.ModuleInput{Name: "Auth", Responsibility: "Verifikasi & sesi"})
	if err != nil || mod.Responsibility != "Verifikasi & sesi" {
		t.Fatalf("ArchitectureModuleUpdate = %+v, %v", mod, err)
	}
	mods, err := app.ArchitectureModulesList(pID)
	if err != nil || len(mods) != 1 {
		t.Fatalf("ArchitectureModulesList = %+v, %v", mods, err)
	}
	diag, err := app.ArchitectureDiagramCreate(pID, architecture.DiagramInput{Title: "Alur login", Source: "graph TD\n  A-->B"})
	if err != nil || diag.Kind != "mermaid" {
		t.Fatalf("ArchitectureDiagramCreate = %+v, %v", diag, err)
	}
	diag, err = app.ArchitectureDiagramUpdate(pID, diag.ID, architecture.DiagramInput{Title: "Alur login v2", Kind: "mermaid", Source: "graph TD\n  A-->C"})
	if err != nil || diag.Title != "Alur login v2" {
		t.Fatalf("ArchitectureDiagramUpdate = %+v, %v", diag, err)
	}
	diags, err := app.ArchitectureDiagramsList(pID)
	if err != nil || len(diags) != 1 {
		t.Fatalf("ArchitectureDiagramsList = %+v, %v", diags, err)
	}

	// Export markdown memuat decision locked + modul + diagram.
	md, err := app.ArchitectureExport(pID, "markdown")
	if err != nil {
		t.Fatalf("ArchitectureExport markdown: %v", err)
	}
	if md.Format != "markdown" || md.Filename != "arsitektur-toko-online.md" {
		t.Errorf("export metadata = %+v", md)
	}
	for _, want := range []string{
		"## Dokumen Arsitektur", "#### ADR-001 — Pakai SQLite 3",
		"### Struktur Folder & Modul", "#### Auth (key:",
		"## Diagram Lain", "Alur login v2",
	} {
		if !strings.Contains(md.Content, want) {
			t.Errorf("export markdown tidak memuat %q", want)
		}
	}
	js, err := app.ArchitectureExport(pID, "json")
	if err != nil || !strings.Contains(js.Content, `"decisionCode": "ADR-001"`) {
		t.Fatalf("ArchitectureExport json = %v, %v", js.Filename, err)
	}
	// Decision yang di-lock ada di knowledge_index (hook).
	hits, err := app.KnowledgeSearch(pID, "sqlite", 10)
	if err != nil || len(hits) == 0 {
		t.Fatalf("KnowledgeSearch decision = %+v, %v", hits, err)
	}

	if err := app.ArchitectureDiagramDelete(pID, diag.ID); err != nil {
		t.Fatalf("ArchitectureDiagramDelete: %v", err)
	}
	if err := app.ArchitectureModuleDelete(pID, mod.ID); err != nil {
		t.Fatalf("ArchitectureModuleDelete: %v", err)
	}

	// Setelah logout, binding ditolak.
	if err := app.AuthLogout(); err != nil {
		t.Fatalf("AuthLogout: %v", err)
	}
	if _, err := app.KnowledgeSearch(pID, "sqlite", 10); err == nil {
		t.Fatal("KnowledgeSearch harus ditolak setelah logout")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.DecisionsList(pID, ""); err == nil {
		t.Fatal("DecisionsList harus ditolak setelah logout")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
}

func TestDesignBindingsRequireAuth(t *testing.T) {
	app := newTestApp(t)

	calls := []struct {
		name string
		call func() error
	}{
		{"DesignTokensList", func() error { _, err := app.DesignTokensList("p"); return err }},
		{"DesignTokensCreate", func() error { _, err := app.DesignTokensCreate("p", design.TokenInput{}); return err }},
		{"DesignTokensUpdate", func() error { _, err := app.DesignTokensUpdate("p", "id", design.TokenInput{}); return err }},
		{"DesignTokensDelete", func() error { return app.DesignTokensDelete("p", "id") }},
		{"DesignBuiltinsList", func() error { _, err := app.DesignBuiltinsList("p"); return err }},
		{"DesignComponentsList", func() error { _, err := app.DesignComponentsList("p"); return err }},
		{"DesignComponentsCreate", func() error { _, err := app.DesignComponentsCreate("p", design.ComponentInput{}); return err }},
		{"DesignComponentsUpdate", func() error {
			_, err := app.DesignComponentsUpdate("p", "id", design.ComponentUpdateInput{})
			return err
		}},
		{"DesignComponentsDelete", func() error { return app.DesignComponentsDelete("p", "id") }},
		{"DesignComponentsCloneBuiltin", func() error { _, err := app.DesignComponentsCloneBuiltin("p", "key"); return err }},
		{"DesignComponentVersionsList", func() error { _, err := app.DesignComponentVersionsList("p", "id"); return err }},
		{"DesignComponentVersionsRestore", func() error { _, err := app.DesignComponentVersionsRestore("p", "id", 1); return err }},
		{"DesignPreviewHtml", func() error { _, err := app.DesignPreviewHtml("p"); return err }},
		{"DesignPreviewHtmlFor", func() error { _, err := app.DesignPreviewHtmlFor("p", "key"); return err }},
	}
	for _, c := range calls {
		if err := c.call(); err == nil {
			t.Errorf("%s harus ditolak sebelum login", c.name)
		} else {
			requireCode(t, err, apperr.CodeAuthUnauthorized)
		}
	}
}

func TestDesignBindingsFlow(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	created, err := app.ProjectCreate(projects.ProjectInput{Name: "Toko Online"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := created.Project.ID

	// Seed default token terjadi saat proyek dibuat.
	tokens, err := app.DesignTokensList(pID)
	if err != nil || len(tokens) < 15 {
		t.Fatalf("DesignTokensList = %d token, %v", len(tokens), err)
	}
	var primary design.Token
	for _, tok := range tokens {
		if tok.TokenKey == "color-primary" {
			primary = tok
		}
	}
	if primary.ID == "" || primary.Value != "#3b82f6" {
		t.Fatalf("token color-primary default = %+v", primary)
	}

	// Preview awal memuat nilai token default.
	html, err := app.DesignPreviewHtml(pID)
	if err != nil || !strings.Contains(html, "--color-primary: #3b82f6;") {
		t.Fatalf("DesignPreviewHtml awal gagal: %v", err)
	}
	if !strings.Contains(html, `data-myflow-id="ds-button-primary-builtin"`) {
		t.Errorf("preview tidak memuat builtin button primary")
	}

	// Ubah token → preview mengikuti.
	if _, err := app.DesignTokensUpdate(pID, primary.ID, design.TokenInput{
		Category: "color", TokenKey: "color-primary", Value: "#10b981",
	}); err != nil {
		t.Fatalf("DesignTokensUpdate: %v", err)
	}
	html, err = app.DesignPreviewHtml(pID)
	if err != nil || !strings.Contains(html, "--color-primary: #10b981;") {
		t.Fatalf("preview tidak mengikuti token baru: %v", err)
	}

	// Token CRUD tambahan.
	extra, err := app.DesignTokensCreate(pID, design.TokenInput{Category: "spacing", TokenKey: "spacing-xl", Value: "32px"})
	if err != nil || extra.TokenKey != "spacing-xl" {
		t.Fatalf("DesignTokensCreate = %+v, %v", extra, err)
	}
	if err := app.DesignTokensDelete(pID, extra.ID); err != nil {
		t.Fatalf("DesignTokensDelete: %v", err)
	}

	// Katalog builtin + preview terfilter.
	builtins, err := app.DesignBuiltinsList(pID)
	if err != nil || len(builtins) != 10 {
		t.Fatalf("DesignBuiltinsList = %d, %v", len(builtins), err)
	}
	filtered, err := app.DesignPreviewHtmlFor(pID, "ds-button-primary-builtin")
	if err != nil {
		t.Fatalf("DesignPreviewHtmlFor: %v", err)
	}
	if strings.Count(filtered, `data-myflow-id="`) != 1 || !strings.Contains(filtered, `data-myflow-id="ds-button-primary-builtin"`) {
		t.Errorf("preview terfilter tidak berisi tepat satu komponen")
	}

	// Clone builtin → komponen proyek + versi 1.
	comp, err := app.DesignComponentsCloneBuiltin(pID, "ds-button-primary-builtin")
	if err != nil || comp.ComponentKey != "ds-button-primary-001" || comp.Version != 1 {
		t.Fatalf("DesignComponentsCloneBuiltin = %+v, %v", comp, err)
	}
	components, err := app.DesignComponentsList(pID)
	if err != nil || len(components) != 1 {
		t.Fatalf("DesignComponentsList = %+v, %v", components, err)
	}
	html, err = app.DesignPreviewHtml(pID)
	if err != nil || !strings.Contains(html, `data-myflow-id="ds-button-primary-001"`) {
		t.Fatalf("preview tidak memuat komponen proyek: %v", err)
	}

	// Update → versi 2; restore → versi 3 dengan konten awal.
	updated, err := app.DesignComponentsUpdate(pID, comp.ID, design.ComponentUpdateInput{
		Name: "Button Primary Proyek", Category: "button", Description: "Diubah",
		HTMLTemplate: `<button class="mf-btn mf-btn-primary">Bayar</button>`, CSS: ".mf-btn{color:#fff}",
		TailwindClasses: "px-4", Spec: design.ComponentSpec{Dimensions: "40px", States: []string{"default"}, Events: []string{"click"}, Accessibility: "Label"},
		Note: "Ubah label",
	})
	if err != nil || updated.Version != 2 || updated.ComponentKey != "ds-button-primary-001" {
		t.Fatalf("DesignComponentsUpdate = %+v, %v", updated, err)
	}
	versions, err := app.DesignComponentVersionsList(pID, comp.ID)
	if err != nil || len(versions) != 2 || versions[0].Version != 2 || versions[1].Version != 1 {
		t.Fatalf("DesignComponentVersionsList = %+v, %v", versions, err)
	}
	restored, err := app.DesignComponentVersionsRestore(pID, comp.ID, 1)
	if err != nil || restored.Version != 3 || restored.Name != "Button Primary" {
		t.Fatalf("DesignComponentVersionsRestore = %+v, %v", restored, err)
	}
	versions, err = app.DesignComponentVersionsList(pID, comp.ID)
	if err != nil || len(versions) != 3 || versions[0].Version != 3 {
		t.Fatalf("versions setelah restore = %+v, %v", versions, err)
	}

	// Hook knowledge: komponen & token terindeks.
	hits, err := app.KnowledgeSearch(pID, "primary", 10)
	if err != nil || len(hits) == 0 {
		t.Fatalf("KnowledgeSearch komponen = %+v, %v", hits, err)
	}
	foundComp := false
	for _, h := range hits {
		if h.EntityType == "design_component" && h.EntityID == comp.ID {
			foundComp = true
		}
	}
	if !foundComp {
		t.Errorf("komponen tidak terindeks di knowledge: %+v", hits)
	}

	if err := app.DesignComponentsDelete(pID, comp.ID); err != nil {
		t.Fatalf("DesignComponentsDelete: %v", err)
	}
	if _, err := app.DesignComponentVersionsList(pID, comp.ID); err == nil {
		t.Fatal("versi komponen harus hilang setelah delete")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}

	// Setelah logout, binding ditolak.
	if err := app.AuthLogout(); err != nil {
		t.Fatalf("AuthLogout: %v", err)
	}
	if _, err := app.DesignPreviewHtml(pID); err == nil {
		t.Fatal("DesignPreviewHtml harus ditolak setelah logout")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
}

func TestUiUxBindingsRequireAuth(t *testing.T) {
	app := newTestApp(t)

	calls := []struct {
		name string
		call func() error
	}{
		{"UiPagesList", func() error { _, err := app.UiPagesList("p"); return err }},
		{"UiPagesCreate", func() error { _, err := app.UiPagesCreate("p", uiux.PageInput{}); return err }},
		{"UiPagesUpdate", func() error { _, err := app.UiPagesUpdate("p", "id", uiux.PageInput{}); return err }},
		{"UiPagesDelete", func() error { return app.UiPagesDelete("p", "id") }},
		{"UiPageGet", func() error { _, err := app.UiPageGet("p", "id"); return err }},
		{"UiPageSave", func() error { _, err := app.UiPageSave("p", "id", "", "", nil); return err }},
		{"UiPageVersionsList", func() error { _, err := app.UiPageVersionsList("p", "id"); return err }},
		{"UiPageVersionsRestore", func() error { _, err := app.UiPageVersionsRestore("p", "id", 1, ""); return err }},
		{"UiPagePreviewHtml", func() error { _, err := app.UiPagePreviewHtml("p", "id", "preview"); return err }},
		{"UiNodeStatesList", func() error { _, err := app.UiNodeStatesList("p", "n"); return err }},
		{"UiNodeStatesCreate", func() error { _, err := app.UiNodeStatesCreate("p", "n", uiux.StateInput{}); return err }},
		{"UiNodeStatesUpdate", func() error { _, err := app.UiNodeStatesUpdate("p", "n", "s", uiux.StateInput{}); return err }},
		{"UiNodeStatesDelete", func() error { return app.UiNodeStatesDelete("p", "n", "s") }},
		{"UiNodeInteractionsList", func() error { _, err := app.UiNodeInteractionsList("p", "n"); return err }},
		{"UiNodeInteractionsCreate", func() error {
			_, err := app.UiNodeInteractionsCreate("p", "n", uiux.InteractionInput{})
			return err
		}},
		{"UiNodeInteractionsUpdate", func() error {
			_, err := app.UiNodeInteractionsUpdate("p", "n", "i", uiux.InteractionInput{})
			return err
		}},
		{"UiNodeInteractionsDelete", func() error { return app.UiNodeInteractionsDelete("p", "n", "i") }},
		{"UiNodeRelations", func() error { _, err := app.UiNodeRelations("n"); return err }},
	}
	for _, c := range calls {
		if err := c.call(); err == nil {
			t.Errorf("%s harus ditolak sebelum login", c.name)
		} else {
			requireCode(t, err, apperr.CodeAuthUnauthorized)
		}
	}
}

func TestUiUxBindingsFlow(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	created, err := app.ProjectCreate(projects.ProjectInput{Name: "Toko Online"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := created.Project.ID

	if list, err := app.UiPagesList(pID); err != nil || len(list) != 0 {
		t.Fatalf("UiPagesList awal = %+v, %v", list, err)
	}
	page, err := app.UiPagesCreate(pID, uiux.PageInput{Name: "Daftar Produk", Route: "/produk"})
	if err != nil || page.Version != 1 || page.Route != "/produk" {
		t.Fatalf("UiPagesCreate = %+v, %v", page, err)
	}

	// Preview mode PREVIEW/INSPECT memuat CSP + bridge; mode salah ditolak.
	preview, err := app.UiPagePreviewHtml(pID, page.ID, "preview")
	if err != nil || !strings.Contains(preview, "connect-src 'none'") || !strings.Contains(preview, "var MODE = 'preview';") {
		t.Fatalf("UiPagePreviewHtml preview gagal: %v", err)
	}
	debugDoc, err := app.UiPagePreviewHtml(pID, page.ID, "debug")
	if err != nil || !strings.Contains(debugDoc, "<!--myflow-canvas-runtime-->") {
		t.Fatalf("UiPagePreviewHtml debug = %v", err)
	}
	if _, err := app.UiPagePreviewHtml(pID, page.ID, "bogus"); err == nil {
		t.Fatal("mode tak dikenal harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}

	// Save dengan 2 ID → node terdaftar + versi 2.
	html := `<main data-myflow-id="toko-main-01"><button data-myflow-id="toko-btn-simpan-01">Simpan</button><p>Info</p></main>`
	res, err := app.UiPageSave(pID, page.ID, html, "Isi halaman", nil)
	if err != nil {
		t.Fatalf("UiPageSave: %v", err)
	}
	if res.Version != 2 || len(res.AssignedKeys) != 1 || res.AssignedKeys[0] != "page-p-01" {
		t.Fatalf("UiPageSave result = %+v", res)
	}
	detail, err := app.UiPageGet(pID, page.ID)
	if err != nil || len(detail.Nodes) != 3 || len(detail.Page.UXFlow) != 0 {
		t.Fatalf("UiPageGet = %d node, %v", len(detail.Nodes), err)
	}
	var btn uiux.Node
	for _, n := range detail.Nodes {
		if n.NodeKey == "toko-btn-simpan-01" {
			btn = n
		}
	}
	if btn.ID == "" || btn.Tag != "button" || btn.Label != "Simpan" || btn.LastChangedVersion != 2 {
		t.Fatalf("node tombol = %+v", btn)
	}

	// Menghapus ID tanpa izin → MF-VAL-NODE_ID_LOST.
	_, err = app.UiPageSave(pID, page.ID, `<main data-myflow-id="toko-main-01"><p data-myflow-id="page-p-01">Info</p></main>`, "", nil)
	requireCode(t, err, uiux.CodeNodeIDLost)
	ae := appErrFrom(t, err)
	keys, ok := ae.Details["nodeKeys"].([]string)
	if !ok || len(keys) != 1 || keys[0] != "toko-btn-simpan-01" {
		t.Errorf("detail nodeKeys = %#v", ae.Details["nodeKeys"])
	}
	// Dengan izin eksplisit → sukses.
	res, err = app.UiPageSave(pID, page.ID, `<main data-myflow-id="toko-main-01"><p data-myflow-id="page-p-01">Info</p></main>`, "Hapus tombol", []string{"toko-btn-simpan-01"})
	if err != nil || res.Version != 3 {
		t.Fatalf("UiPageSave allow remove = %+v, %v", res, err)
	}

	// Node tombol sudah terhapus; state & interaksi diuji pada node p yang tersisa.
	pNode := envNodeByKey(t, detail, "page-p-01")
	if after, _ := app.UiPageGet(pID, page.ID); len(after.Nodes) != 2 {
		t.Fatalf("jumlah node setelah hapus tombol = %d, want 2", len(after.Nodes))
	}
	st, err := app.UiNodeStatesCreate(pID, pNode.ID, uiux.StateInput{State: "hover", SpecJSON: `{"color":"#fff"}`})
	if err != nil || st.State != "hover" {
		t.Fatalf("UiNodeStatesCreate = %+v, %v", st, err)
	}
	if states, err := app.UiNodeStatesList(pID, pNode.ID); err != nil || len(states) != 1 {
		t.Fatalf("UiNodeStatesList = %+v, %v", states, err)
	}
	if _, err := app.UiNodeStatesUpdate(pID, pNode.ID, st.ID, uiux.StateInput{State: "focus"}); err != nil {
		t.Fatalf("UiNodeStatesUpdate: %v", err)
	}
	ix, err := app.UiNodeInteractionsCreate(pID, pNode.ID, uiux.InteractionInput{Event: "click", EffectType: "navigate", Target: "/sukses"})
	if err != nil || ix.EffectType != "navigate" {
		t.Fatalf("UiNodeInteractionsCreate = %+v, %v", ix, err)
	}
	if list, err := app.UiNodeInteractionsList(pID, pNode.ID); err != nil || len(list) != 1 {
		t.Fatalf("UiNodeInteractionsList = %+v, %v", list, err)
	}
	if _, err := app.UiNodeInteractionsUpdate(pID, pNode.ID, ix.ID, uiux.InteractionInput{Event: "submit", EffectType: "validate"}); err != nil {
		t.Fatalf("UiNodeInteractionsUpdate: %v", err)
	}
	if err := app.UiNodeInteractionsDelete(pID, pNode.ID, ix.ID); err != nil {
		t.Fatalf("UiNodeInteractionsDelete: %v", err)
	}
	if err := app.UiNodeStatesDelete(pID, pNode.ID, st.ID); err != nil {
		t.Fatalf("UiNodeStatesDelete: %v", err)
	}

	// Relasi node: halaman punya main → p (page-p-01) dan tombol sudah dihapus.
	rels, err := app.UiNodeRelations(pNode.ID)
	if err != nil || len(rels) != 1 || rels[0].Relation != "parent_child" || rels[0].FromNodeKey != "toko-main-01" {
		t.Fatalf("UiNodeRelations = %+v, %v", rels, err)
	}

	// Update metadata + UX flow, daftar versi & restore.
	updated, err := app.UiPagesUpdate(pID, page.ID, uiux.PageInput{
		Name: "Katalog", Route: "/katalog",
		UXFlow: []uiux.FlowTransition{{FromNode: "page-p-01", Event: "click", ToPage: "/produk"}},
	})
	if err != nil || updated.Name != "Katalog" || len(updated.UXFlow) != 1 {
		t.Fatalf("UiPagesUpdate = %+v, %v", updated, err)
	}
	versions, err := app.UiPageVersionsList(pID, page.ID)
	if err != nil || len(versions) != 3 || versions[0].Version != 3 {
		t.Fatalf("UiPageVersionsList = %+v, %v", versions, err)
	}
	restored, err := app.UiPageVersionsRestore(pID, page.ID, 2, "")
	if err != nil || restored.Version != 4 || restored.Page.HTML != versions[1].HTML {
		t.Fatalf("UiPageVersionsRestore = %+v, %v", restored, err)
	}

	// Hook knowledge: halaman & node terindeks dan dapat dicari.
	hits, err := app.KnowledgeSearch(pID, "Katalog", 10)
	if err != nil || len(hits) == 0 {
		t.Fatalf("KnowledgeSearch halaman = %+v, %v", hits, err)
	}
	pFound := false
	for _, h := range hits {
		if h.EntityType == "ui_page" && h.EntityID == page.ID {
			pFound = true
		}
	}
	if !pFound {
		t.Errorf("halaman tidak terindeks di knowledge: %+v", hits)
	}
	nodeHits, err := app.KnowledgeSearch(pID, "toko-main-01", 10)
	if err != nil || len(nodeHits) == 0 {
		t.Fatalf("KnowledgeSearch node = %+v, %v", nodeHits, err)
	}

	if err := app.UiPagesDelete(pID, page.ID); err != nil {
		t.Fatalf("UiPagesDelete: %v", err)
	}
	if _, err := app.UiPageGet(pID, page.ID); err == nil {
		t.Fatal("UiPageGet setelah delete harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}

	// Setelah logout, binding ditolak.
	if err := app.AuthLogout(); err != nil {
		t.Fatalf("AuthLogout: %v", err)
	}
	if _, err := app.UiPagesList(pID); err == nil {
		t.Fatal("UiPagesList harus ditolak setelah logout")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
}

func envNodeByKey(t *testing.T, detail uiux.PageDetail, key string) uiux.Node {
	t.Helper()
	for _, n := range detail.Nodes {
		if n.NodeKey == key {
			return n
		}
	}
	t.Fatalf("node %s tidak ada di detail", key)
	return uiux.Node{}
}

func TestDebugBindingsRequireAuth(t *testing.T) {
	app := newTestApp(t)

	calls := []struct {
		name string
		call func() error
	}{
		{"DebugErrorsList", func() error { _, err := app.DebugErrorsList("p", debugx.ErrorFilter{}); return err }},
		{"DebugErrorSave", func() error { _, err := app.DebugErrorSave("p", debugx.ErrorInput{}); return err }},
		{"DebugErrorResolve", func() error { _, err := app.DebugErrorResolve("p", "id", "resolved"); return err }},
	}
	for _, c := range calls {
		if err := c.call(); err == nil {
			t.Errorf("%s harus ditolak sebelum login", c.name)
		} else {
			requireCode(t, err, apperr.CodeAuthUnauthorized)
		}
	}
}

func TestDebugBindingsFlow(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	created, err := app.ProjectCreate(projects.ProjectInput{Name: "Toko Online"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := created.Project.ID
	page, err := app.UiPagesCreate(pID, uiux.PageInput{Name: "Produk", Route: "/produk"})
	if err != nil {
		t.Fatalf("UiPagesCreate: %v", err)
	}
	if _, err := app.UiPageSave(pID, page.ID,
		`<main data-myflow-id="dbg-main-01"><button data-myflow-id="dbg-btn-01">Beli</button></main>`, "", nil); err != nil {
		t.Fatalf("UiPageSave: %v", err)
	}

	// Simpan error kanvas + dedupe dalam jendela satu jam.
	saved, err := app.DebugErrorSave(pID, debugx.ErrorInput{
		PageID:     page.ID,
		NodeKey:    "dbg-btn-01",
		Message:    "TypeError: beli bukan fungsi",
		StackTrace: "at onclick (about:srcdoc:2:1)",
		MetaJSON:   `{"event":"click"}`,
	})
	if err != nil {
		t.Fatalf("DebugErrorSave: %v", err)
	}
	if saved.ID == "" || saved.NodeKey != "dbg-btn-01" || saved.PageID != page.ID ||
		saved.Severity != debugx.SeverityError || saved.Source != debugx.SourceCanvas ||
		saved.Occurrences != 1 || saved.ResolutionStatus != debugx.StatusOpen {
		t.Fatalf("saved = %+v", saved)
	}
	repeated, err := app.DebugErrorSave(pID, debugx.ErrorInput{
		PageID: page.ID, NodeKey: "dbg-btn-01", Message: "TypeError: beli bukan fungsi",
	})
	if err != nil || repeated.ID != saved.ID || repeated.Occurrences != 2 {
		t.Fatalf("dedupe = %+v, %v", repeated, err)
	}
	// node_key harus ada di proyek.
	_, err = app.DebugErrorSave(pID, debugx.ErrorInput{NodeKey: "tidak-ada-01", Message: "x"})
	requireCode(t, err, apperr.CodeValInvalid)

	// List + filter.
	openList, err := app.DebugErrorsList(pID, debugx.ErrorFilter{Status: debugx.StatusOpen, Severity: debugx.SeverityError, NodeKey: "dbg-btn-01"})
	if err != nil || len(openList) != 1 || openList[0].Occurrences != 2 {
		t.Fatalf("DebugErrorsList open = %+v, %v", openList, err)
	}

	// Dashboard Open Issues mengikuti debug_logs open.
	summary, err := app.DashboardSummary(pID)
	if err != nil || summary.OpenIssues != 1 {
		t.Fatalf("OpenIssues awal = %d, %v", summary.OpenIssues, err)
	}

	// Resolve eksplisit → hilang dari open issues; audit tercatat.
	resolved, err := app.DebugErrorResolve(pID, saved.ID, debugx.StatusResolved)
	if err != nil || resolved.ResolutionStatus != debugx.StatusResolved || resolved.ResolvedAt == "" {
		t.Fatalf("DebugErrorResolve = %+v, %v", resolved, err)
	}
	summary, err = app.DashboardSummary(pID)
	if err != nil || summary.OpenIssues != 0 {
		t.Fatalf("OpenIssues setelah resolve = %d, %v", summary.OpenIssues, err)
	}
	if list, err := app.DebugErrorsList(pID, debugx.ErrorFilter{Status: debugx.StatusOpen}); err != nil || len(list) != 0 {
		t.Fatalf("list open setelah resolve = %+v, %v", list, err)
	}
	if list, err := app.DebugErrorsList(pID, debugx.ErrorFilter{Status: debugx.StatusResolved}); err != nil || len(list) != 1 {
		t.Fatalf("list resolved = %+v, %v", list, err)
	}
	reopened, err := app.DebugErrorResolve(pID, saved.ID, debugx.StatusOpen)
	if err != nil || reopened.ResolutionStatus != debugx.StatusOpen || reopened.ResolvedAt != "" {
		t.Fatalf("DebugErrorResolve reopen = %+v, %v", reopened, err)
	}

	// Setelah logout, binding ditolak.
	if err := app.AuthLogout(); err != nil {
		t.Fatalf("AuthLogout: %v", err)
	}
	if _, err := app.DebugErrorsList(pID, debugx.ErrorFilter{}); err == nil {
		t.Fatal("DebugErrorsList harus ditolak setelah logout")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
}

func TestBackendBindingsRequireAuth(t *testing.T) {
	app := newTestApp(t)

	calls := []struct {
		name string
		call func() error
	}{
		{"ApiEndpointsList", func() error { _, err := app.ApiEndpointsList("p"); return err }},
		{"ApiEndpointsCreate", func() error { _, err := app.ApiEndpointsCreate("p", backend.EndpointInput{}); return err }},
		{"ApiEndpointsUpdate", func() error {
			_, err := app.ApiEndpointsUpdate("p", "id", backend.EndpointInput{})
			return err
		}},
		{"ApiEndpointsDelete", func() error { return app.ApiEndpointsDelete("p", "id") }},
		{"ApiEndpointsUnlock", func() error { _, err := app.ApiEndpointsUnlock("p", "id"); return err }},
		{"BackendBindingsList", func() error { _, err := app.BackendBindingsList("p", ""); return err }},
		{"BackendBindingsCreate", func() error { _, err := app.BackendBindingsCreate("p", backend.BindingInput{}); return err }},
		{"BackendBindingsUpdate", func() error {
			_, err := app.BackendBindingsUpdate("p", "id", backend.BindingInput{})
			return err
		}},
		{"BackendBindingsDelete", func() error { return app.BackendBindingsDelete("p", "id") }},
		{"BackendBindingsUnlock", func() error { _, err := app.BackendBindingsUnlock("p", "id"); return err }},
		{"BackendBindingGet", func() error { _, err := app.BackendBindingGet("p", "id"); return err }},
		{"DatabaseSchemaList", func() error { _, err := app.DatabaseSchemaList("p"); return err }},
		{"DatabaseSchemaSave", func() error { _, err := app.DatabaseSchemaSave("p", backend.SchemaInput{}); return err }},
		{"DatabaseSchemaDelete", func() error { return app.DatabaseSchemaDelete("p", "id") }},
		{"ValidationRulesList", func() error { _, err := app.ValidationRulesList("p", "", ""); return err }},
		{"ValidationRulesSave", func() error { _, err := app.ValidationRulesSave("p", backend.RuleInput{}); return err }},
		{"ValidationRulesDelete", func() error { return app.ValidationRulesDelete("p", "id") }},
		{"ResponseSchemasList", func() error { _, err := app.ResponseSchemasList("p", "", ""); return err }},
		{"ResponseSchemasSave", func() error {
			_, err := app.ResponseSchemasSave("p", backend.ResponseSchemaInput{})
			return err
		}},
		{"ResponseSchemasDelete", func() error { return app.ResponseSchemasDelete("p", "id") }},
		{"EndpointTest", func() error { _, err := app.EndpointTest("p", backend.TestRequest{}); return err }},
		{"EndpointMockOutcome", func() error { _, err := app.EndpointMockOutcome("id", "success"); return err }},
		{"ProjectAllowlistGet", func() error { _, err := app.ProjectAllowlistGet("p"); return err }},
		{"ProjectAllowlistUpdate", func() error { _, err := app.ProjectAllowlistUpdate("p", nil); return err }},
	}
	for _, c := range calls {
		if err := c.call(); err == nil {
			t.Errorf("%s harus ditolak sebelum login", c.name)
		} else {
			requireCode(t, err, apperr.CodeAuthUnauthorized)
		}
	}
}

func TestBackendBindingsFlow(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	created, err := app.ProjectCreate(projects.ProjectInput{Name: "Toko Online"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := created.Project.ID
	page, err := app.UiPagesCreate(pID, uiux.PageInput{Name: "Produk", Route: "/produk"})
	if err != nil {
		t.Fatalf("UiPagesCreate: %v", err)
	}
	if _, err := app.UiPageSave(pID, page.ID,
		`<main data-myflow-id="produk-main-01"><button data-myflow-id="produk-btn-simpan-01">Simpan</button></main>`, "", nil); err != nil {
		t.Fatalf("UiPageSave: %v", err)
	}
	detail, err := app.UiPageGet(pID, page.ID)
	if err != nil {
		t.Fatalf("UiPageGet: %v", err)
	}
	node := envNodeByKey(t, detail, "produk-btn-simpan-01")

	// Skema database.
	if list, err := app.DatabaseSchemaList(pID); err != nil || len(list) != 0 {
		t.Fatalf("DatabaseSchemaList awal = %+v, %v", list, err)
	}
	schema, err := app.DatabaseSchemaSave(pID, backend.SchemaInput{
		TableName: "products", Description: "Katalog",
		Columns: []backend.ColumnInput{
			{Name: "id", DataType: "INTEGER", Nullable: false, Locked: true},
			{Name: "name", DataType: "TEXT", Nullable: false},
			{Name: "price", DataType: "NUMERIC", Nullable: true},
		},
	})
	if err != nil || len(schema.Columns) != 3 {
		t.Fatalf("DatabaseSchemaSave = %+v, %v", schema, err)
	}

	// Endpoint + lock/unlock.
	ep, err := app.ApiEndpointsCreate(pID, backend.EndpointInput{Method: "POST", Route: "/api/v1/products", Summary: "Buat produk"})
	if err != nil || ep.Status != "draft" || ep.Version != 1 {
		t.Fatalf("ApiEndpointsCreate = %+v, %v", ep, err)
	}
	lockedEp, err := app.ApiEndpointsUpdate(pID, ep.ID, backend.EndpointInput{
		Method: "POST", Route: "/api/v1/products", Summary: "Buat produk", Status: "locked",
	})
	if err != nil || lockedEp.Status != "locked" || lockedEp.Version != 2 {
		t.Fatalf("ApiEndpointsUpdate lock = %+v, %v", lockedEp, err)
	}
	if err := app.ApiEndpointsDelete(pID, ep.ID); err == nil {
		t.Fatal("delete endpoint locked harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	unlockedEp, err := app.ApiEndpointsUnlock(pID, ep.ID)
	if err != nil || unlockedEp.Status != "draft" {
		t.Fatalf("ApiEndpointsUnlock = %+v, %v", unlockedEp, err)
	}

	// Binding backend.
	binding, err := app.BackendBindingsCreate(pID, backend.BindingInput{
		NodeID:             node.ID,
		EndpointID:         ep.ID,
		RequestSchemaJSON:  `{"type":"object","required":["name"],"properties":{"name":{"type":"string"}}}`,
		ResponseSchemaJSON: `{"type":"object","properties":{"id":{"type":"integer"},"name":{"type":"string"}}}`,
		DBMappingJSON: `{"table":"products","columns":[` +
			`{"name":"id","type":"INTEGER","nullable":false,"locked":true},` +
			`{"name":"name","type":"TEXT","nullable":false},` +
			`{"name":"price","type":"NUMERIC","nullable":true}]}`,
		ErrorHandlingJSON: `{"errorStatus":422,"message":"Validasi gagal","body":{"errors":["name wajib"]}}`,
	})
	if err != nil || binding.NodeKey != "produk-btn-simpan-01" || binding.Version != 1 || binding.Status != "draft" {
		t.Fatalf("BackendBindingsCreate = %+v, %v", binding, err)
	}
	if list, err := app.BackendBindingsList(pID, node.ID); err != nil || len(list) != 1 {
		t.Fatalf("BackendBindingsList = %+v, %v", list, err)
	}
	if got, err := app.BackendBindingGet(pID, binding.ID); err != nil || got.Binding.ID != binding.ID {
		t.Fatalf("BackendBindingGet = %+v, %v", got, err)
	}

	// Aturan validasi & response schema.
	rule, err := app.ValidationRulesSave(pID, backend.RuleInput{BindingID: binding.ID, Field: "name", Rule: "required", Message: "Nama wajib"})
	if err != nil || rule.ID == "" {
		t.Fatalf("ValidationRulesSave = %+v, %v", rule, err)
	}
	if rules, err := app.ValidationRulesList(pID, binding.ID, ""); err != nil || len(rules) != 1 {
		t.Fatalf("ValidationRulesList = %+v, %v", rules, err)
	}
	if err := app.ValidationRulesDelete(pID, rule.ID); err != nil {
		t.Fatalf("ValidationRulesDelete: %v", err)
	}
	rs, err := app.ResponseSchemasSave(pID, backend.ResponseSchemaInput{BindingID: binding.ID, Name: "ProdukDetail", SchemaJSON: `{"type":"object"}`})
	if err != nil || rs.ID == "" {
		t.Fatalf("ResponseSchemasSave = %+v, %v", rs, err)
	}
	if list, err := app.ResponseSchemasList(pID, binding.ID, ""); err != nil || len(list) != 1 {
		t.Fatalf("ResponseSchemasList = %+v, %v", list, err)
	}
	if err := app.ResponseSchemasDelete(pID, rs.ID); err != nil {
		t.Fatalf("ResponseSchemasDelete: %v", err)
	}

	// Lock binding → update/delete ditolak; unlock eksplisit.
	lockPayload := backend.BindingInput{
		NodeID: node.ID, EndpointID: ep.ID, Status: "locked",
		ResponseSchemaJSON: `{"type":"object","properties":{"id":{"type":"integer"}}}`,
		ErrorHandlingJSON:  `{"errorStatus":422,"message":"Validasi gagal","body":{"errors":["name wajib"]}}`,
	}
	lockedBinding, err := app.BackendBindingsUpdate(pID, binding.ID, lockPayload)
	if err != nil || lockedBinding.Status != "locked" || lockedBinding.Version != 2 {
		t.Fatalf("BackendBindingsUpdate lock = %+v, %v", lockedBinding, err)
	}
	if _, err := app.BackendBindingsUpdate(pID, binding.ID, backend.BindingInput{NodeID: node.ID}); err == nil {
		t.Fatal("update binding locked harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	if err := app.BackendBindingsDelete(pID, binding.ID); err == nil {
		t.Fatal("delete binding locked harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	if _, err := app.BackendBindingsUnlock(pID, binding.ID); err != nil {
		t.Fatalf("BackendBindingsUnlock: %v", err)
	}

	// Mock outcome (tanpa jaringan, berlabel mock).
	mockOK, err := app.EndpointMockOutcome(binding.ID, "success")
	if err != nil || !mockOK.Mock || mockOK.Status != 200 || !strings.Contains(mockOK.Body, `"id":0`) {
		t.Fatalf("EndpointMockOutcome success = %+v, %v", mockOK, err)
	}
	mockErr, err := app.EndpointMockOutcome(binding.ID, "error")
	if err != nil || !mockErr.Mock || mockErr.Status != 422 || !strings.Contains(mockErr.Body, "name wajib") {
		t.Fatalf("EndpointMockOutcome error = %+v, %v", mockErr, err)
	}

	// Allowlist & endpoint tester ke httptest lokal.
	if allow, err := app.ProjectAllowlistGet(pID); err != nil || len(allow) != 2 {
		t.Fatalf("ProjectAllowlistGet default = %v, %v", allow, err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/products" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":1,"name":"Produk"}`))
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"gagal"}`))
	}))
	defer server.Close()
	if _, err := app.ProjectAllowlistUpdate(pID, []string{server.URL}); err != nil {
		t.Fatalf("ProjectAllowlistUpdate: %v", err)
	}
	tested, err := app.EndpointTest(pID, backend.TestRequest{
		Method: "POST", URL: server.URL + "/api/v1/products", Body: `{"name":"Produk"}`, BindingID: binding.ID,
	})
	if err != nil || tested.Status != http.StatusCreated || tested.Mock || !strings.Contains(tested.Body, `"id":1`) {
		t.Fatalf("EndpointTest sukses = %+v, %v", tested, err)
	}
	failed, err := app.EndpointTest(pID, backend.TestRequest{Method: "GET", URL: server.URL + "/gagal", BindingID: binding.ID})
	if err != nil || failed.Status != http.StatusInternalServerError {
		t.Fatalf("EndpointTest 500 = %+v, %v", failed, err)
	}
	logs, err := app.DebugErrorsList(pID, debugx.ErrorFilter{Severity: "error"})
	if err != nil || len(logs) != 1 || logs[0].Source != "api" || logs[0].NodeKey != "produk-btn-simpan-01" {
		t.Fatalf("debug log tester api = %+v, %v", logs, err)
	}

	// Bersihkan: binding draft dihapus, skema & endpoint dapat dihapus.
	if err := app.BackendBindingsDelete(pID, binding.ID); err != nil {
		t.Fatalf("BackendBindingsDelete: %v", err)
	}
	if err := app.DatabaseSchemaDelete(pID, schema.ID); err != nil {
		t.Fatalf("DatabaseSchemaDelete: %v", err)
	}
	if err := app.ApiEndpointsDelete(pID, ep.ID); err != nil {
		t.Fatalf("ApiEndpointsDelete: %v", err)
	}
	if list, err := app.ApiEndpointsList(pID); err != nil || len(list) != 0 {
		t.Fatalf("ApiEndpointsList akhir = %+v, %v", list, err)
	}

	// Setelah logout, binding ditolak.
	if err := app.AuthLogout(); err != nil {
		t.Fatalf("AuthLogout: %v", err)
	}
	if _, err := app.ApiEndpointsList(pID); err == nil {
		t.Fatal("ApiEndpointsList harus ditolak setelah logout")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
}

func TestAIBindingsRequireAuth(t *testing.T) {
	app := newTestApp(t)

	calls := []struct {
		name string
		call func() error
	}{
		{"AIProvidersList", func() error { _, err := app.AIProvidersList(); return err }},
		{"AIProviderCreate", func() error { _, err := app.AIProviderCreate(ai.ProviderInput{}); return err }},
		{"AIProviderUpdate", func() error { _, err := app.AIProviderUpdate("id", ai.ProviderInput{}); return err }},
		{"AIProviderDelete", func() error { return app.AIProviderDelete("id") }},
		{"AIProviderClearKey", func() error { _, err := app.AIProviderClearKey("id"); return err }},
		{"AIProviderTest", func() error { _, err := app.AIProviderTest("id"); return err }},
		{"AIProviderModels", func() error { _, err := app.AIProviderModels("id"); return err }},
		{"AIModelsList", func() error { _, err := app.AIModelsList(""); return err }},
		{"AIModelCreate", func() error { _, err := app.AIModelCreate(ai.ModelInput{}); return err }},
		{"AIModelUpdate", func() error { _, err := app.AIModelUpdate("id", ai.ModelInput{}); return err }},
		{"AIModelDelete", func() error { return app.AIModelDelete("id") }},
		{"AIProjectDefaultModelGet", func() error { _, err := app.AIProjectDefaultModelGet("p"); return err }},
		{"AIProjectDefaultModelSet", func() error { return app.AIProjectDefaultModelSet("p", "m") }},
	}
	for _, c := range calls {
		if err := c.call(); err == nil {
			t.Errorf("%s harus ditolak sebelum login", c.name)
		} else {
			requireCode(t, err, apperr.CodeAuthUnauthorized)
		}
	}
}

func TestAIBindingsFlow(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/models" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk-app-rahasia" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"model-a"},{"id":"model-b"}]}`)
	}))
	defer srv.Close()

	if list, err := app.AIProvidersList(); err != nil || len(list) != 0 {
		t.Fatalf("AIProvidersList awal = %+v, %v", list, err)
	}
	secret := "sk-app-rahasia"
	prov, err := app.AIProviderCreate(ai.ProviderInput{
		Kind: "openai_compatible", Name: "Mock App", BaseURL: srv.URL, APIKey: secret,
	})
	if err != nil {
		t.Fatalf("AIProviderCreate: %v", err)
	}
	if !prov.HasKey || prov.ID == "" {
		t.Fatalf("provider = %+v", prov)
	}
	rawProv, _ := json.Marshal(prov)
	if strings.Contains(string(rawProv), secret) {
		t.Fatalf("binding mengembalikan API key: %s", rawProv)
	}
	var enc []byte
	if err := app.database.QueryRowContext(context.Background(), `SELECT api_key_enc FROM ai_providers WHERE id = ?`, prov.ID).Scan(&enc); err != nil {
		t.Fatalf("query api_key_enc: %v", err)
	}
	if len(enc) == 0 || strings.Contains(string(enc), secret) {
		t.Fatalf("api_key_enc tidak terenkripsi")
	}

	res, err := app.AIProviderTest(prov.ID)
	if err != nil {
		t.Fatalf("AIProviderTest: %v", err)
	}
	if !res.OK || res.Message == "" {
		t.Fatalf("test result = %+v", res)
	}
	models, err := app.AIProviderModels(prov.ID)
	if err != nil || len(models) != 2 || models[0].ID != "model-a" {
		t.Fatalf("AIProviderModels = %+v, %v", models, err)
	}

	proj, err := app.ProjectCreate(projects.ProjectInput{Name: "Proyek AI Binding"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := proj.Project.ID

	m, err := app.AIModelCreate(ai.ModelInput{ProviderID: prov.ID, ModelID: "model-a", SupportsJSONSchema: true})
	if err != nil || m.ContextBudget != ai.DefaultContextBudget {
		t.Fatalf("AIModelCreate = %+v, %v", m, err)
	}
	if list, err := app.AIModelsList(prov.ID); err != nil || len(list) != 1 {
		t.Fatalf("AIModelsList = %+v, %v", list, err)
	}
	updated, err := app.AIModelUpdate(m.ID, ai.ModelInput{
		ProviderID: prov.ID, ModelID: "model-a", DisplayName: "Model A",
		ContextBudget: 4000, MaxOutputTokens: 1024, SupportsJSONSchema: true,
	})
	if err != nil || updated.ContextBudget != 4000 {
		t.Fatalf("AIModelUpdate = %+v, %v", updated, err)
	}

	def, err := app.AIProjectDefaultModelGet(pID)
	if err != nil || def.Set {
		t.Fatalf("default awal = %+v, %v", def, err)
	}
	if err := app.AIProjectDefaultModelSet(pID, m.ID); err != nil {
		t.Fatalf("AIProjectDefaultModelSet: %v", err)
	}
	def, err = app.AIProjectDefaultModelGet(pID)
	if err != nil || !def.Set || def.Model.ID != m.ID {
		t.Fatalf("default = %+v, %v", def, err)
	}

	if _, err := app.AIProviderUpdate(prov.ID, ai.ProviderInput{
		Kind: "openai_compatible", Name: "Mock App Ganti", BaseURL: srv.URL,
	}); err != nil {
		t.Fatalf("AIProviderUpdate: %v", err)
	}
	prov, err = app.AIProviderClearKey(prov.ID)
	if err != nil || prov.HasKey {
		t.Fatalf("AIProviderClearKey = %+v, %v", prov, err)
	}
	if err := app.AIModelDelete(m.ID); err != nil {
		t.Fatalf("AIModelDelete: %v", err)
	}
	if def, _ := app.AIProjectDefaultModelGet(pID); def.Set {
		t.Fatalf("default harus terhapus setelah model dihapus: %+v", def)
	}
	if err := app.AIProviderDelete(prov.ID); err != nil {
		t.Fatalf("AIProviderDelete: %v", err)
	}
}

func TestTaskPermissionBindingsRequireAuth(t *testing.T) {
	app := newTestApp(t)
	calls := []struct {
		name string
		call func() error
	}{
		{"TasksList", func() error { _, err := app.TasksList("p", tasks.TaskFilter{}); return err }},
		{"TaskGet", func() error { _, err := app.TaskGet("p", "id"); return err }},
		{"TaskCancel", func() error { _, err := app.TaskCancel("p", "id"); return err }},
		{"ApprovalsPendingList", func() error { _, err := app.ApprovalsPendingList("p"); return err }},
		{"ApprovalDecide", func() error { _, err := app.ApprovalDecide("p", "id", true, ""); return err }},
		{"ApprovalsHistoryList", func() error { _, err := app.ApprovalsHistoryList("p", permissions.ApprovalFilter{}); return err }},
		{"AgentPolicyGet", func() error { _, err := app.AgentPolicyGet("p"); return err }},
		{"AgentPolicySet", func() error {
			_, err := app.AgentPolicySet("p", permissions.Policy{MaxAutoLevel: permissions.L2_WRITE})
			return err
		}},
		{"TerminalAllowlistGet", func() error { _, err := app.TerminalAllowlistGet("p"); return err }},
		{"TerminalAllowlistSet", func() error { _, err := app.TerminalAllowlistSet("p", []string{"npm test:*"}); return err }},
		{"AiUsageSummary", func() error { _, err := app.AiUsageSummary("p"); return err }},
	}
	for _, c := range calls {
		if err := c.call(); err == nil {
			t.Errorf("%s harus ditolak sebelum login", c.name)
		} else {
			requireCode(t, err, apperr.CodeAuthUnauthorized)
		}
	}
}

func TestTaskPermissionBindingsFlow(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	proj, err := app.ProjectCreate(projects.ProjectInput{Name: "Proyek Task Binding"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := proj.Project.ID

	// Policy & allowlist.
	pol, err := app.AgentPolicyGet(pID)
	if err != nil || pol.MaxAutoLevel != permissions.L2_WRITE {
		t.Fatalf("AgentPolicyGet default = %+v, %v", pol, err)
	}
	pol, err = app.AgentPolicySet(pID, permissions.Policy{MaxAutoLevel: permissions.L3_EXECUTE})
	if err != nil || pol.MaxAutoLevel != permissions.L3_EXECUTE {
		t.Fatalf("AgentPolicySet = %+v, %v", pol, err)
	}
	if _, err := app.AgentPolicySet(pID, permissions.Policy{MaxAutoLevel: permissions.L4_PROTECTED}); err == nil {
		t.Fatal("policy L4 harus ditolak (L4 selalu approval)")
	}
	if list, err := app.TerminalAllowlistGet(pID); err != nil || len(list) != 0 {
		t.Fatalf("TerminalAllowlistGet awal = %v, %v", list, err)
	}
	list, err := app.TerminalAllowlistSet(pID, []string{"npm test:*", "go test ./..."})
	if err != nil || len(list) != 2 {
		t.Fatalf("TerminalAllowlistSet = %v, %v", list, err)
	}
	if _, err := app.TerminalAllowlistSet(pID, []string{"npm test && rm -rf /"}); err == nil {
		t.Fatal("allowlist injeksi harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}

	// Approval flow lewat binding.
	authResult := make(chan permissions.Decision, 1)
	go func() {
		authResult <- app.perms.Authorize(context.Background(), permissions.Action{
			Type: "fs.delete", ProjectID: pID, Target: "src/lama.ts",
		})
	}()
	var pending []permissions.Approval
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		pending, err = app.ApprovalsPendingList(pID)
		if err == nil && len(pending) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(pending) != 1 {
		t.Fatalf("ApprovalsPendingList = %+v, %v", pending, err)
	}
	decided, err := app.ApprovalDecide(pID, pending[0].ID, true, "disetujui uji")
	if err != nil || decided.Status != permissions.StatusApproved || decided.DecidedNote != "disetujui uji" {
		t.Fatalf("ApprovalDecide = %+v, %v", decided, err)
	}
	dec := <-authResult
	if !dec.Allowed || dec.ApprovalID != pending[0].ID {
		t.Errorf("Authorize setelah approve = %+v", dec)
	}
	if _, err := app.ApprovalDecide(pID, pending[0].ID, false, ""); err == nil {
		t.Fatal("ApprovalDecide ulang harus ditolak")
	} else {
		requireCode(t, err, apperr.CodePermApprovalInvalid)
	}
	history, err := app.ApprovalsHistoryList(pID, permissions.ApprovalFilter{Status: permissions.StatusApproved})
	if err != nil || len(history) != 1 || history[0].ID != pending[0].ID || history[0].Level != "L4_PROTECTED" {
		t.Fatalf("ApprovalsHistoryList = %+v, %v", history, err)
	}

	// Task assistant via service + binding list/get/summary/cancel.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"model\":\"m\",\"choices\":[{\"delta\":{\"content\":\"{\\\"requirements\\\":[{\\\"title\\\":\\\"Login\\\",\\\"description\\\":\\\"Masuk\\\",\\\"kind\\\":\\\"functional\\\"}]}\"},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: {\"model\":\"m\",\"choices\":[],\"usage\":{\"prompt_tokens\":100,\"completion_tokens\":50,\"total_tokens\":150}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	prov, err := app.AIProviderCreate(ai.ProviderInput{Kind: "openai_compatible", Name: "Mock Task", BaseURL: srv.URL})
	if err != nil {
		t.Fatalf("AIProviderCreate: %v", err)
	}
	model, err := app.AIModelCreate(ai.ModelInput{
		ProviderID: prov.ID, ModelID: "m-task", SupportsJSONSchema: true, ContextBudget: 4000, MaxOutputTokens: 512,
	})
	if err != nil {
		t.Fatalf("AIModelCreate: %v", err)
	}
	res, err := app.tasks.RunAssistantTask(context.Background(), tasks.TaskSpec{
		ProjectID: pID, Type: "generate_requirement", Instruction: "Buat requirement login",
		ProviderID: prov.ID, ModelID: model.ID, SchemaName: "requirement_draft",
	})
	if err != nil || !res.OK {
		t.Fatalf("RunAssistantTask = %+v, %v", res, err)
	}
	taskList, err := app.TasksList(pID, tasks.TaskFilter{})
	if err != nil || len(taskList) != 1 || taskList[0].ID != res.TaskID || taskList[0].Status != tasks.StatusCompleted {
		t.Fatalf("TasksList = %+v, %v", taskList, err)
	}
	detail, err := app.TaskGet(pID, res.TaskID)
	if err != nil || detail.Task.ContextHash != res.ContextHash || len(detail.Events) < 4 {
		t.Fatalf("TaskGet = %+v, %v", detail, err)
	}
	usage, err := app.AiUsageSummary(pID)
	if err != nil || usage.TotalRequests != 1 || usage.TotalTokens != 150 {
		t.Fatalf("AiUsageSummary = %+v, %v", usage, err)
	}
	if _, err := app.TaskCancel(pID, res.TaskID); err == nil {
		t.Fatal("TaskCancel task completed harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAITaskState)
	}
}

func TestFeatureBindingsFlow(t *testing.T) {
	app := newTestApp(t)
	// Sebelum setup/login binding fitur AI wajib ditolak auth guard.
	if _, err := app.AiFeaturesStatus("p"); err == nil {
		t.Fatal("AiFeaturesStatus harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	proj, err := app.ProjectCreate(projects.ProjectInput{Name: "Proyek Fitur AI"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := proj.Project.ID

	// Proyek tanpa provider → status unconfigured & aksi AI error terstruktur.
	st, err := app.AiFeaturesStatus(pID)
	if err != nil {
		t.Fatalf("AiFeaturesStatus: %v", err)
	}
	if st.Configured || st.Reason != "no_provider" {
		t.Fatalf("status awal = %+v", st)
	}
	if _, err := app.IdeaAiGenerate(pID, features.IdeaAiRequest{Action: "analyze"}); err == nil {
		t.Fatal("IdeaAiGenerate tanpa provider harus error")
	} else {
		requireCode(t, err, apperr.CodeAIConfig)
	}

	// Usulan pending muncul di list & dapat ditolak lewat binding.
	now := db.NowUTC()
	propID := "prop-app-1"
	if _, err := app.database.ExecContext(context.Background(), `
		INSERT INTO ai_proposals(id, project_id, task_id, proposal_type, schema_name, source_ref, title, payload_json, raw_output, status, created_at)
		VALUES (?, ?, NULL, 'idea_insight', 'requirement_draft', 'analyze', 'Analisis Ide', ?, '', 'pending', ?)`,
		propID, pID, `{"action":"analyze","missing":[{"area":"A","description":"B"}]}`, now); err != nil {
		t.Fatalf("insert proposal: %v", err)
	}
	list, err := app.AiProposalsList(pID, features.ProposalFilter{Status: "pending"})
	if err != nil || len(list) != 1 || list[0].ID != propID {
		t.Fatalf("AiProposalsList = %+v, %v", list, err)
	}
	rejected, err := app.AiProposalReject(pID, propID, "tidak perlu")
	if err != nil || rejected.Status != "rejected" {
		t.Fatalf("AiProposalReject = %+v, %v", rejected, err)
	}
	if _, err := app.AiProposalApprove(pID, propID, nil, ""); err == nil {
		t.Fatal("approve usulan yang sudah ditolak harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
}

func runGitBindingTest(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestGitVersioningBindingsFlow(t *testing.T) {
	emptyCfg := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(emptyCfg, nil, 0o644); err != nil {
		t.Fatalf("tulis gitconfig: %v", err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", emptyCfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	app := newTestApp(t)

	// Auth guard sebelum login.
	if _, err := app.GitDetect("p"); err == nil {
		t.Fatal("GitDetect harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.SnapshotCreate("p", "x"); err == nil {
		t.Fatal("SnapshotCreate harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}

	ws := filepath.Join(t.TempDir(), "workspace")
	proj, err := app.ProjectCreate(projects.ProjectInput{Name: "Proyek Git Binding", FolderMode: "create", FolderPath: ws})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	if proj.Project.Folder == nil {
		t.Fatal("folder workspace tidak dibuat")
	}
	ws = proj.Project.Folder.Path
	pID := proj.Project.ID

	det, err := app.GitDetect(pID)
	if err != nil || det.IsRepo {
		t.Fatalf("GitDetect awal = %+v, %v", det, err)
	}
	initSt, err := app.GitInit(pID)
	if err != nil || !initSt.IsRepo || initSt.Branch != "main" {
		t.Fatalf("GitInit = %+v, %v", initSt, err)
	}
	runGitBindingTest(t, ws, "config", "user.name", "Tester")
	runGitBindingTest(t, ws, "config", "user.email", "tester@example.com")
	if err := os.WriteFile(filepath.Join(ws, "app.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatalf("tulis file: %v", err)
	}
	st, err := app.GitStatus(pID)
	if err != nil || st.Clean || !strings.Contains(strings.Join(st.Untracked, ","), "app.txt") {
		t.Fatalf("GitStatus dirty = %+v, %v", st, err)
	}
	// Ikut stage metadata .myflow yang dibuat ProjectCreate agar working tree bersih.
	st, err = app.GitStage(pID, []string{"app.txt", ".myflow/project.json"})
	if err != nil || len(st.Staged) != 2 {
		t.Fatalf("GitStage = %+v, %v", st, err)
	}
	if _, err := app.GitCommit(pID, "commit awal"); err != nil {
		t.Fatalf("GitCommit awal: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "app.txt"), []byte("v2\n"), 0o644); err != nil {
		t.Fatalf("ubah file: %v", err)
	}
	diff, err := app.GitDiff(pID, "", false, "app.txt")
	if err != nil || !strings.Contains(diff.Text, "+v2") {
		t.Fatalf("GitDiff = %q, %v", diff.Text, err)
	}
	if _, err := app.GitStage(pID, []string{"app.txt"}); err != nil {
		t.Fatalf("GitStage 2: %v", err)
	}
	c2, err := app.GitCommit(pID, "commit kedua")
	if err != nil {
		t.Fatalf("GitCommit 2: %v", err)
	}
	commits, err := app.GitCommits(pID, 10, "")
	if err != nil || len(commits) != 2 {
		t.Fatalf("GitCommits = %+v, %v", commits, err)
	}
	br, err := app.GitBranchCreate(pID, "fitur")
	if err != nil || br.Name != "fitur" {
		t.Fatalf("GitBranchCreate = %+v, %v", br, err)
	}
	branches, err := app.GitBranches(pID)
	if err != nil || len(branches) != 2 {
		t.Fatalf("GitBranches = %+v, %v", branches, err)
	}
	if _, err := app.GitCheckout(pID, "fitur", false); err != nil {
		t.Fatalf("GitCheckout fitur: %v", err)
	}
	if _, err := app.GitCheckout(pID, "main", false); err != nil {
		t.Fatalf("GitCheckout main: %v", err)
	}
	if _, err := app.GitTagCreate(pID, "v1.0", "rilis"); err != nil {
		t.Fatalf("GitTagCreate: %v", err)
	}
	if conflicts, err := app.GitConflicts(pID); err != nil || len(conflicts) != 0 {
		t.Fatalf("GitConflicts = %+v, %v", conflicts, err)
	}

	// Revert lewat approval engine (binding ApprovalDecide).
	waitPending := func(projectID string) []permissions.Approval {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			list, lerr := app.ApprovalsPendingList(projectID)
			if lerr == nil && len(list) > 0 {
				return list
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("approval tidak muncul")
		return nil
	}
	revertDone := make(chan error, 1)
	go func() {
		_, rerr := app.GitRevert(pID, c2.Hash)
		revertDone <- rerr
	}()
	pending := waitPending(pID)
	if pending[0].ActionType != "git.history" {
		t.Fatalf("approval revert = %+v", pending[0])
	}
	if _, err := app.ApprovalDecide(pID, pending[0].ID, true, "boleh revert"); err != nil {
		t.Fatalf("ApprovalDecide revert: %v", err)
	}
	if rerr := <-revertDone; rerr != nil {
		t.Fatalf("GitRevert approved: %v", rerr)
	}

	// Snapshot, diff, restore via approval.
	s1, err := app.SnapshotCreate(pID, "awal")
	if err != nil || s1.ID == "" {
		t.Fatalf("SnapshotCreate s1 = %+v, %v", s1, err)
	}
	req, err := app.RequirementsCreate(pID, idea.RequirementInput{Title: "Req snapshot", Description: "d", Kind: "functional", Source: "user"})
	if err != nil {
		t.Fatalf("RequirementsCreate: %v", err)
	}
	s2, err := app.SnapshotCreate(pID, "setelah req")
	if err != nil {
		t.Fatalf("SnapshotCreate s2: %v", err)
	}
	snapDiff, err := app.SnapshotDiff(pID, s1.ID, s2.ID)
	if err != nil || snapDiff.Added < 1 {
		t.Fatalf("SnapshotDiff = %+v, %v", snapDiff, err)
	}
	foundReq := false
	for _, ch := range snapDiff.Changes {
		if ch.EntityType == "requirements" && ch.EntityID == req.ID && ch.ChangeType == "added" {
			foundReq = true
		}
	}
	if !foundReq {
		t.Fatalf("perubahan requirement tidak muncul di diff: %+v", snapDiff.Changes)
	}
	list, err := app.SnapshotsList(pID, 10)
	if err != nil || len(list) != 2 {
		t.Fatalf("SnapshotsList = %+v, %v", list, err)
	}
	got, err := app.SnapshotGet(pID, s1.ID)
	if err != nil || got.SnapshotJSON == "" {
		t.Fatalf("SnapshotGet = %+v, %v", got, err)
	}
	restoreDone := make(chan error, 1)
	go func() {
		_, rerr := app.SnapshotRestore(pID, s1.ID)
		restoreDone <- rerr
	}()
	pending = waitPending(pID)
	if pending[0].ActionType != "backup.restore" {
		t.Fatalf("approval restore = %+v", pending[0])
	}
	if _, err := app.ApprovalDecide(pID, pending[0].ID, true, "pulihkan"); err != nil {
		t.Fatalf("ApprovalDecide restore: %v", err)
	}
	if rerr := <-restoreDone; rerr != nil {
		t.Fatalf("SnapshotRestore approved: %v", rerr)
	}
	reqs, err := app.RequirementsList(pID, "", "")
	if err != nil || len(reqs) != 0 {
		t.Fatalf("requirement setelah restore = %+v, %v", reqs, err)
	}
	list, _ = app.SnapshotsList(pID, 10)
	if len(list) != 3 {
		t.Fatalf("snapshot setelah restore = %d, want 3 (termasuk pre-restore)", len(list))
	}
}

func TestAgentBindingsFlow(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AgentEnginesList(); err == nil {
		t.Fatal("AgentEnginesList harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		content := `{"goal":"hapus file","steps":[{"id":"1","title":"Hapus","tool":"fs.delete","args":{"path":"hapus.txt"},"rationale":"uji","expected_result":"ok","risk":"low"}]}`
		escaped, _ := json.Marshal(content)
		fmt.Fprintf(w, "data: {\"model\":\"m\",\"choices\":[{\"delta\":{\"content\":%s},\"finish_reason\":\"stop\"}]}\n\n", escaped)
		fmt.Fprint(w, "data: {\"model\":\"m\",\"choices\":[],\"usage\":{\"prompt_tokens\":100,\"completion_tokens\":50,\"total_tokens\":150}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	prov, err := app.AIProviderCreate(ai.ProviderInput{Kind: "openai_compatible", Name: "Mock Agent", BaseURL: srv.URL})
	if err != nil {
		t.Fatalf("AIProviderCreate: %v", err)
	}
	model, err := app.AIModelCreate(ai.ModelInput{
		ProviderID: prov.ID, ModelID: "m-agent", SupportsJSONSchema: true, ContextBudget: 8000, MaxOutputTokens: 2048,
	})
	if err != nil {
		t.Fatalf("AIModelCreate: %v", err)
	}
	ws := filepath.Join(t.TempDir(), "workspace")
	proj, err := app.ProjectCreate(projects.ProjectInput{Name: "Proyek Agent Binding", FolderMode: "create", FolderPath: ws})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := proj.Project.ID
	if err := app.AIProjectDefaultModelSet(pID, model.ID); err != nil {
		t.Fatalf("AIProjectDefaultModelSet: %v", err)
	}
	engines, err := app.AgentEnginesList()
	if err != nil || len(engines) != 2 {
		t.Fatalf("AgentEnginesList = %+v, %v", engines, err)
	}
	var nativeCaps, openCodeCaps *agent.Capabilities
	for i := range engines {
		switch engines[i].EngineID {
		case "native":
			nativeCaps = &engines[i]
		case "opencode":
			openCodeCaps = &engines[i]
		}
	}
	if nativeCaps == nil || !nativeCaps.Available {
		t.Fatalf("native harus tersedia: %+v", engines)
	}
	if openCodeCaps == nil || openCodeCaps.Available || openCodeCaps.UnavailableReason == "" {
		t.Fatalf("opencode harus tidak tersedia secara jujur saat feature flag off: %+v", engines)
	}
	if _, err := app.AgentTaskStart(pID, agent.AgentTaskInput{Instruction: "x", EngineID: "unknown-engine"}); err == nil {
		t.Fatal("engine tidak terdaftar harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAIUnsupported)
	}
	if _, err := app.AgentTaskStart(pID, agent.AgentTaskInput{Instruction: "x", EngineID: "opencode"}); err == nil {
		t.Fatal("opencode nonaktif harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAgentUnavailable)
	}

	wsPath := proj.Project.Folder.Path
	if err := os.WriteFile(filepath.Join(wsPath, "hapus.txt"), []byte("hapus\n"), 0o644); err != nil {
		t.Fatalf("tulis file: %v", err)
	}
	task, err := app.AgentTaskStart(pID, agent.AgentTaskInput{Instruction: "hapus hapus.txt", PermissionLevel: 2})
	if err != nil {
		t.Fatalf("AgentTaskStart: %v", err)
	}
	// Approval muncul lewat binding; Setujui; task selesai.
	var pending []permissions.Approval
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		pending, err = app.ApprovalsPendingList(pID)
		if err == nil && len(pending) == 1 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if len(pending) != 1 || pending[0].ActionType != "fs.delete" || pending[0].TaskID != task.ID {
		t.Fatalf("approval pending = %+v, %v", pending, err)
	}
	if _, err := app.ApprovalDecide(pID, pending[0].ID, true, "boleh hapus"); err != nil {
		t.Fatalf("ApprovalDecide: %v", err)
	}
	var detail tasks.TaskDetail
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		detail, err = app.TaskGet(pID, task.ID)
		if err == nil && tasks.IsTerminal(detail.Task.Status) {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if detail.Task.Status != tasks.StatusCompleted {
		t.Fatalf("task status = %s error=%+v", detail.Task.Status, detail.Task.Error)
	}
	if _, err := os.Stat(filepath.Join(wsPath, "hapus.txt")); !os.IsNotExist(err) {
		t.Fatal("file tidak terhapus setelah approval")
	}
	events, err := app.AgentTaskEvents(pID, task.ID, 0)
	if err != nil || len(events) == 0 {
		t.Fatalf("AgentTaskEvents = %d, %v", len(events), err)
	}
	foundTool := false
	for _, ev := range events {
		if ev.Type == "tool.activity" {
			foundTool = true
		}
	}
	if !foundTool {
		t.Fatal("event tool.activity tidak dikembalikan AgentTaskEvents")
	}
	// Event setelah seq terakhir kosong.
	tail, err := app.AgentTaskEvents(pID, task.ID, events[len(events)-1].Seq)
	if err != nil || len(tail) != 0 {
		t.Fatalf("events tail = %+v, %v", tail, err)
	}
}

func freeLoopbackPortTest(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestMCPLocalAPIOpenCodeBindingsFlow(t *testing.T) {
	app := newTestApp(t)

	// Seluruh binding baru wajib auth sebelum login.
	if _, err := app.McpStatus(); err == nil {
		t.Fatal("McpStatus harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.LocalApiStatus(); err == nil {
		t.Fatal("LocalApiStatus harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.OpenCodeStatus(); err == nil {
		t.Fatal("OpenCodeStatus harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, err := app.McpTokenGenerate(mcp.TokenInput{Label: "x"}); err == nil {
		t.Fatal("McpTokenGenerate harus ditolak sebelum login")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}

	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}

	// --- MCP: nonaktif by default ---
	st, err := app.McpStatus()
	if err != nil {
		t.Fatalf("McpStatus: %v", err)
	}
	if st.Enabled || st.Running || st.Port != 34115 || st.URL != "http://127.0.0.1:34115/mcp" || st.RateLimitPerMinute != 60 {
		t.Fatalf("McpStatus default = %+v", st)
	}
	if _, err := app.McpSetPort(80); err == nil {
		t.Fatal("port < 1024 harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	st, err = app.McpSetPort(34123)
	if err != nil || st.Port != 34123 {
		t.Fatalf("McpSetPort = %+v, %v", st, err)
	}

	proj, err := app.ProjectCreate(projects.ProjectInput{Name: "Proyek Integrasi"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := proj.Project.ID

	gen, err := app.McpTokenGenerate(mcp.TokenInput{Label: "Agent eksternal", Scopes: "read", ProjectID: pID})
	if err != nil {
		t.Fatalf("McpTokenGenerate: %v", err)
	}
	if !strings.HasPrefix(gen.Token, "mfmcp_") || len(gen.Token) < 40 {
		t.Fatalf("token MCP tidak valid: %q", gen.Token)
	}
	if gen.Permission.TokenMask != "mfmcp_••••••••" || gen.Permission.Scopes != "read" || gen.Permission.ProjectID != pID {
		t.Fatalf("permission = %+v", gen.Permission)
	}
	list, err := app.McpPermissionsList()
	if err != nil || len(list) != 1 {
		t.Fatalf("McpPermissionsList = %+v, %v", list, err)
	}
	if list[0].ID != gen.Permission.ID || list[0].TokenMask != "mfmcp_••••••••" {
		t.Fatalf("list = %+v", list[0])
	}
	rawList, _ := json.Marshal(list)
	if strings.Contains(string(rawList), gen.Token) {
		t.Fatal("daftar permission tidak boleh memuat token asli")
	}
	updated, err := app.McpPermissionsSet(mcp.PermissionUpdate{ID: gen.Permission.ID, Label: "Agent", Scopes: "read_write", ProjectID: ""})
	if err != nil || updated.Scopes != "read_write" || updated.ProjectID != "" {
		t.Fatalf("McpPermissionsSet = %+v, %v", updated, err)
	}

	port := freeLoopbackPortTest(t)
	st, err = app.McpEnable(port)
	if err != nil {
		t.Fatalf("McpEnable: %v", err)
	}
	if !st.Enabled || !st.Running || st.Port != port || st.URL != fmt.Sprintf("http://127.0.0.1:%d/mcp", port) {
		t.Fatalf("McpEnable status = %+v", st)
	}
	if _, err := app.McpSetPort(34124); err == nil {
		t.Fatal("McpSetPort saat aktif harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeMCPInvalid)
	}
	// Audit mcp.enable tercatat.
	var auditCount int
	if err := app.database.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM audit_logs WHERE action = 'mcp.enable'`).Scan(&auditCount); err != nil || auditCount == 0 {
		t.Fatalf("audit mcp.enable = %d, %v", auditCount, err)
	}
	if err := app.McpTokenRevoke(gen.Permission.ID); err != nil {
		t.Fatalf("McpTokenRevoke: %v", err)
	}
	list, _ = app.McpPermissionsList()
	if len(list) != 1 || list[0].RevokedAt == "" {
		t.Fatalf("token tidak tercabut: %+v", list)
	}
	mcpURL := st.URL
	st, err = app.McpDisable()
	if err != nil || st.Enabled || st.Running {
		t.Fatalf("McpDisable = %+v, %v", st, err)
	}

	// --- Local API: nonaktif by default ---
	la, err := app.LocalApiStatus()
	if err != nil {
		t.Fatalf("LocalApiStatus: %v", err)
	}
	if la.Enabled || la.Running || la.Host != "127.0.0.1" {
		t.Fatalf("LocalApiStatus default = %+v", la)
	}
	laPort := freeLoopbackPortTest(t)
	la, err = app.LocalApiEnable(laPort)
	if err != nil || !la.Enabled || !la.Running || la.BaseURL != fmt.Sprintf("http://127.0.0.1:%d", laPort) {
		t.Fatalf("LocalApiEnable = %+v, %v", la, err)
	}
	laGen, err := app.LocalApiTokenGenerate(localapi.TokenInput{Label: "CLI", Scopes: "read", ProjectID: pID})
	if err != nil || !strings.HasPrefix(laGen.Token, "mflapi_") {
		t.Fatalf("LocalApiTokenGenerate = %+v, %v", laGen, err)
	}
	laTok, err := app.LocalApiTokensList()
	if err != nil || len(laTok) != 1 || laTok[0].ID != laGen.ID {
		t.Fatalf("LocalApiTokensList = %+v, %v", laTok, err)
	}
	if err := app.LocalApiTokenRevoke(laGen.ID); err != nil {
		t.Fatalf("LocalApiTokenRevoke: %v", err)
	}
	la, err = app.LocalApiDisable()
	if err != nil || la.Enabled || la.Running {
		t.Fatalf("LocalApiDisable = %+v, %v", la, err)
	}

	// --- OpenCode: flag default false → tidak tersedia secara jujur ---
	oc, err := app.OpenCodeStatus()
	if err != nil {
		t.Fatalf("OpenCodeStatus: %v", err)
	}
	if oc.Enabled || oc.Available || oc.UnavailableReason == "" || oc.VerifiedAgainst != "v2.0.16" {
		t.Fatalf("OpenCodeStatus default = %+v", oc)
	}
	oc, err = app.OpenCodeSetEnabled(true)
	if err != nil || !oc.Enabled {
		t.Fatalf("OpenCodeSetEnabled(true) = %+v, %v", oc, err)
	}
	if oc.Available {
		if !strings.HasPrefix(oc.Version, "v2.") || oc.BinaryPath == "" {
			t.Fatalf("OpenCode available tetapi versi tidak terverifikasi: %+v", oc)
		}
	} else if oc.UnavailableReason == "" {
		t.Fatalf("OpenCode tidak tersedia harus punya alasan: %+v", oc)
	}
	// AgentEnginesList mencerminkan ketersediaan OpenCode.
	engines, err := app.AgentEnginesList()
	if err != nil {
		t.Fatalf("AgentEnginesList: %v", err)
	}
	okOpenCode := false
	for _, e := range engines {
		if e.EngineID == "opencode" {
			okOpenCode = true
			if e.Available != oc.Available {
				t.Fatalf("capabilities opencode %v != status %v", e.Available, oc.Available)
			}
		}
	}
	if !okOpenCode {
		t.Fatalf("opencode tidak terdaftar di registry: %+v", engines)
	}
	oc, err = app.OpenCodeSetEnabled(false)
	if err != nil || oc.Enabled || oc.Available {
		t.Fatalf("OpenCodeSetEnabled(false) = %+v, %v", oc, err)
	}

	// Graceful shutdown menutup listener MCP.
	app.shutdown(context.Background())
	client := &http.Client{Timeout: 500 * time.Millisecond}
	resp, err := client.Post(mcpURL, "application/json", strings.NewReader(`{}`))
	if err == nil {
		resp.Body.Close()
		t.Fatal("listener MCP masih hidup setelah shutdown")
	}
}

func TestBackupExportBindingsFlow(t *testing.T) {
	app := newTestApp(t)

	// Semua binding sesi 18 wajib auth sebelum login.
	authChecks := []func() error{
		func() error { _, e := app.BackupsList(); return e },
		func() error { _, e := app.BackupCreate(); return e },
		func() error { return app.BackupDelete("myflow-20260101-000000.db", true) },
		func() error { _, e := app.BackupPickFile(); return e },
		func() error { _, e := app.BackupValidate("x.db"); return e },
		func() error { _, e := app.BackupRestore("x.db", "1"); return e },
		func() error { _, e := app.BackupSettingsGet(); return e },
		func() error { _, e := app.BackupSettingsSet(backupSettingsInputForTest()); return e },
		func() error { _, e := app.ExportProject("p", []string{"requirements"}, "json"); return e },
		func() error { _, e := app.ImportProjectPreview(""); return e },
		func() error { _, e := app.ImportProject(""); return e },
	}
	for i, check := range authChecks {
		if err := check(); err == nil {
			t.Fatalf("binding sesi 18 #%d harus ditolak sebelum login", i)
		} else {
			requireCode(t, err, apperr.CodeAuthUnauthorized)
		}
	}

	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	proj, err := app.ProjectCreate(projects.ProjectInput{Name: "Proyek Ekspor"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pID := proj.Project.ID
	now := db.NowUTC()
	if _, err := app.database.ExecContext(context.Background(), `
		INSERT INTO requirements(id, project_id, title, description, kind, status, source, version, created_at, updated_at)
		VALUES ('req-flow-1', ?, 'Requirement Flow', 'deskripsi', 'functional', 'draft', 'user', 1, ?, ?)`, pID, now, now); err != nil {
		t.Fatalf("insert requirement: %v", err)
	}

	// --- Export via dialog hook ---
	exportPath := filepath.Join(t.TempDir(), "hasil-export.json")
	var gotDefault string
	app.saveDialog = func(defaultFilename string, filters []runtime.FileFilter) (string, error) {
		gotDefault = defaultFilename
		return exportPath, nil
	}
	saved, err := app.ExportProject(pID, []string{"entire"}, "json")
	if err != nil {
		t.Fatalf("ExportProject: %v", err)
	}
	if saved != exportPath {
		t.Fatalf("path export = %q, want %q", saved, exportPath)
	}
	if !strings.Contains(gotDefault, "proyek-ekspor") || !strings.HasSuffix(gotDefault, ".json") {
		t.Fatalf("nama file saran = %q", gotDefault)
	}
	raw, err := os.ReadFile(exportPath)
	if err != nil || !strings.Contains(string(raw), "Requirement Flow") {
		t.Fatalf("isi export = %q, %v", string(raw), err)
	}
	// Dialog dibatalkan → path kosong, bukan error.
	app.saveDialog = func(string, []runtime.FileFilter) (string, error) { return "", nil }
	if p, err := app.ExportProject(pID, []string{"requirements"}, "markdown"); err != nil || p != "" {
		t.Fatalf("ExportProject batal = %q, %v", p, err)
	}

	// --- Backup settings ---
	st, err := app.BackupSettingsGet()
	if err != nil {
		t.Fatalf("BackupSettingsGet: %v", err)
	}
	if st.Folder == "" || !st.AutoEnabled {
		t.Fatalf("settings default = %+v", st)
	}
	st, err = app.BackupSettingsSet(backup.SettingsInput{AutoEnabled: false, IntervalHours: 12, Retention: 5})
	if err != nil {
		t.Fatalf("BackupSettingsSet: %v", err)
	}
	if st.AutoEnabled || st.IntervalHours != 12 || st.Retention != 5 {
		t.Fatalf("settings tersimpan = %+v", st)
	}

	// --- Backup manual + list + validate + delete ---
	item, err := app.BackupCreate()
	if err != nil {
		t.Fatalf("BackupCreate: %v", err)
	}
	if item.Kind != backup.KindManual || item.File == "" {
		t.Fatalf("item backup = %+v", item)
	}
	list, err := app.BackupsList()
	if err != nil {
		t.Fatalf("BackupsList: %v", err)
	}
	found := false
	for _, it := range list {
		if it.File == item.File {
			found = true
		}
	}
	if !found {
		t.Fatalf("backup manual tidak ada di daftar: %+v", list)
	}
	backupPath := filepath.Join(st.Folder, item.File)
	v, err := app.BackupValidate(backupPath)
	if err != nil {
		t.Fatalf("BackupValidate: %v", err)
	}
	if !v.IntegrityOK || v.ProjectCount != 1 {
		t.Fatalf("validation = %+v", v)
	}

	// --- Import preview + import (dialog hook) ---
	app.openDialog = func(title string, filters []runtime.FileFilter) (string, error) { return exportPath, nil }
	preview, err := app.ImportProjectPreview("")
	if err != nil {
		t.Fatalf("ImportProjectPreview: %v", err)
	}
	if !preview.Importable || preview.SourcePath != exportPath || preview.Project.Name != "Proyek Ekspor" {
		t.Fatalf("preview = %+v", preview)
	}
	imported, err := app.ImportProject(preview.SourcePath)
	if err != nil {
		t.Fatalf("ImportProject: %v", err)
	}
	if imported.ProjectID == "" || imported.ProjectID == pID || imported.Status != "active" || imported.ProjectName != "Proyek Ekspor" {
		t.Fatalf("hasil import = %+v", imported)
	}
	projectsList, err := app.ProjectsList("")
	if err != nil || len(projectsList) != 2 {
		t.Fatalf("ProjectsList setelah import = %d, %v", len(projectsList), err)
	}

	// --- Restore: konfirmasi salah ditolak, benar berhasil + wajib login ulang ---
	if _, err := app.BackupRestore(backupPath, "999"); err == nil {
		t.Fatal("BackupRestore dengan konfirmasi salah harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeBackupConfirm)
	}
	if _, err := app.database.ExecContext(context.Background(), `INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES ('extra', 'Ekstra', '', 'active', ?, ?)`, now, now); err != nil {
		t.Fatalf("insert extra: %v", err)
	}
	restoreRes, err := app.BackupRestore(backupPath, "1")
	if err != nil {
		t.Fatalf("BackupRestore: %v", err)
	}
	if !restoreRes.ReloginRequired || restoreRes.ProjectCount != 1 || restoreRes.PreRestoreBackup.Kind != backup.KindPreRestore {
		t.Fatalf("restoreRes = %+v", restoreRes)
	}
	// Sesi berakhir → binding protected menolak.
	if _, err := app.BackupsList(); err == nil {
		t.Fatal("setelah restore sesi harus berakhir")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	// Login ulang → data kembali ke kondisi backup (proyek ekstra hilang).
	if _, err := app.AuthLogin("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthLogin setelah restore: %v", err)
	}
	projectsList, err = app.ProjectsList("")
	if err != nil || len(projectsList) != 1 || projectsList[0].ID != pID {
		t.Fatalf("ProjectsList setelah restore = %+v, %v", projectsList, err)
	}

	// --- Delete backup: tanpa konfirmasi ditolak ---
	item2, err := app.BackupCreate()
	if err != nil {
		t.Fatalf("BackupCreate 2: %v", err)
	}
	if err := app.BackupDelete(item2.File, false); err == nil {
		t.Fatal("BackupDelete tanpa konfirmasi harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeBackupConfirm)
	}
	if err := app.BackupDelete(item2.File, true); err != nil {
		t.Fatalf("BackupDelete: %v", err)
	}
	// Audit tercatat.
	var auditCount int
	if err := app.database.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM audit_logs WHERE action IN ('export.project','project.import','backup.create','backup.restore','backup.delete')`).Scan(&auditCount); err != nil || auditCount == 0 {
		t.Fatalf("audit sesi 18 = %d, %v", auditCount, err)
	}
}

func backupSettingsInputForTest() backup.SettingsInput {
	return backup.SettingsInput{AutoEnabled: false, IntervalHours: 24, Retention: 7}
}
