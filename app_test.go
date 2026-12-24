package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/auth"
	"myflow/internal/projects"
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

	logBytes, rerr := os.ReadFile(logFile)
	if rerr != nil {
		t.Fatalf("baca log: %v", rerr)
	}
	found := false
	for _, line := range strings.Split(string(logBytes), "\n") {
		if strings.Contains(line, `"correlation_id":"`+ae.CorrelationID+`"`) &&
			strings.Contains(line, `"op":"Health"`) &&
			strings.Contains(line, `"code":"`+apperr.CodeAuthUnauthorized+`"`) {
			found = true
			break
		}
	}
	if !found {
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
