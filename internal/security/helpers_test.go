// Package security berisi security test suite lintas domain MyFlow (sesi 19):
// path traversal, injeksi, kebocoran rahasia, bypass izin, MCP/Local API HTTP,
// serta hardening sandbox kanvas & CSP preview.
package security

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"myflow/internal/ai"
	aicontext "myflow/internal/ai/context"
	"myflow/internal/ai/permissions"
	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/architecture"
	"myflow/internal/backend"
	"myflow/internal/backup"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
	"myflow/internal/design"
	"myflow/internal/exportx"
	"myflow/internal/gitx"
	"myflow/internal/idea"
	"myflow/internal/knowledge"
	"myflow/internal/projects"
	"myflow/internal/uiux"
)

type secEnv struct {
	t            *testing.T
	ctx          context.Context
	db           *db.DB
	paths        config.Paths
	logger       *slog.Logger
	projects     *projects.Service
	knowledge    *knowledge.Service
	compiler     *aicontext.Compiler
	perms        *permissions.Engine
	git          *gitx.Service
	backup       *backup.Service
	export       *exportx.Service
	design       *design.Service
	uiux         *uiux.Service
	idea         *idea.Service
	architecture *architecture.Service
	backend      *backend.Service
	ai           *ai.Service
	tasks        *tasks.Manager
	projectID    string
}

func newSecEnv(t *testing.T) *secEnv {
	t.Helper()
	ctx := context.Background()
	database := dbtest.OpenTemp(t)
	paths := config.FromRoot(filepath.Join(t.TempDir(), "MyFlowData"))
	if err := paths.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	projSvc := projects.New(database, paths, logger)
	if err := projSvc.EnsureTemplates(ctx); err != nil {
		t.Fatalf("EnsureTemplates: %v", err)
	}
	knowSvc := knowledge.New(database, projSvc, logger)
	compiler := aicontext.New(database, logger)
	permsSvc := permissions.New(database, logger)
	gitSvc := gitx.New(database, logger, projSvc)
	gitSvc.SetPermissions(permsSvc)
	designSvc := design.New(database, logger)
	uiuxSvc := uiux.New(database, logger)
	ideaSvc := idea.New(database, logger)
	archSvc := architecture.New(database, logger)
	backendSvc := backend.New(database, logger)
	aiSvc := ai.New(database, logger)
	tasksSvc := tasks.New(database, logger, compiler, aiSvc)
	tasksSvc.SetPermissions(permsSvc)
	t.Cleanup(func() { _ = tasksSvc.Shutdown(context.Background()) })

	backupSvc := backup.New(backup.Deps{DB: database, Paths: paths, Logger: logger, AppVersion: "test-1.0"})
	exportSvc := exportx.New(exportx.Deps{DB: database, Logger: logger, Compiler: compiler, Indexer: knowSvc, AppVersion: "test-1.0"})
	detail, err := projSvc.Create(ctx, projects.ProjectInput{Name: "Proyek Keamanan"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	return &secEnv{
		t: t, ctx: ctx, db: database, paths: paths, logger: logger,
		projects: projSvc, knowledge: knowSvc, compiler: compiler, perms: permsSvc,
		git: gitSvc, backup: backupSvc, export: exportSvc, design: designSvc, uiux: uiuxSvc,
		idea: ideaSvc, architecture: archSvc, backend: backendSvc, ai: aiSvc, tasks: tasksSvc,
		projectID: detail.Project.ID,
	}
}

// requireCode memastikan err adalah *apperr.Error dengan kode tertentu.
func requireCode(t *testing.T, err error, want string) *apperr.Error {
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
	return ae
}

func requireAnyCode(t *testing.T, err error, wants ...string) *apperr.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("error nil, want salah satu dari %v", wants)
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("error bukan *apperr.Error: %T %v", err, err)
	}
	for _, w := range wants {
		if ae.Code == w {
			return ae
		}
	}
	t.Fatalf("code = %q, want salah satu dari %v (message: %s)", ae.Code, wants, ae.Message)
	return ae
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	mustMkdir(t, filepath.Dir(path))
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// createJunction membuat junction Windows (tidak butuh hak admin). Mengembalikan
// false bila platform bukan Windows atau mklink gagal.
func createJunction(t *testing.T, link, target string) bool {
	t.Helper()
	if runtime.GOOS != "windows" {
		// Di Unix, symlink direktori memiliki efek yang sama untuk uji escape.
		if err := os.Symlink(target, link); err != nil {
			t.Logf("symlink dir tidak dapat dibuat: %v", err)
			return false
		}
		return true
	}
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		t.Logf("mklink /J gagal: %v (%s)", err, stringsTrim(string(out)))
		return false
	}
	return true
}

func stringsTrim(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

func readAll(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}
