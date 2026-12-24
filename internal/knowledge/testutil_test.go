package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
	"myflow/internal/projects"
)

type testEnv struct {
	svc     *Service
	projSvc *projects.Service
	db      *db.DB
	ctx     context.Context
	paths   config.Paths
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	d := dbtest.OpenTemp(t)
	paths := config.FromRoot(filepath.Join(t.TempDir(), "MyFlowData"))
	if err := paths.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	proj := projects.New(d, paths, nil)
	ctx := context.Background()
	if err := proj.EnsureTemplates(ctx); err != nil {
		t.Fatalf("EnsureTemplates: %v", err)
	}
	return &testEnv{
		svc:     New(d, proj, nil),
		projSvc: proj,
		db:      d,
		ctx:     ctx,
		paths:   paths,
	}
}

func (e *testEnv) createProject(t *testing.T, name string) string {
	t.Helper()
	detail, err := e.projSvc.Create(e.ctx, projects.ProjectInput{Name: name})
	if err != nil {
		t.Fatalf("create project %s: %v", name, err)
	}
	return detail.Project.ID
}

func (e *testEnv) createProjectWithFolder(t *testing.T, name, folderPath string) string {
	t.Helper()
	detail, err := e.projSvc.Create(e.ctx, projects.ProjectInput{
		Name: name, TemplateKey: "blank", FolderMode: "create", FolderPath: folderPath,
	})
	if err != nil {
		t.Fatalf("create project with folder %s: %v", name, err)
	}
	return detail.Project.ID
}

func (e *testEnv) insertRaw(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := e.db.ExecContext(e.ctx, query, args...); err != nil {
		t.Fatalf("insert raw: %v\nquery: %s", err, query)
	}
}

func (e *testEnv) countRows(t *testing.T, table, where string, args ...any) int {
	t.Helper()
	q := "SELECT COUNT(*) FROM " + table
	if where != "" {
		q += " WHERE " + where
	}
	var n int
	if err := e.db.QueryRowContext(e.ctx, q, args...).Scan(&n); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	return n
}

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

// auditCount menghitung baris audit_logs dengan action tertentu.
func (e *testEnv) auditCount(t *testing.T, action string) int {
	t.Helper()
	return e.countRows(t, "audit_logs", "action = ?", action)
}

// lastAuditDetails mengembalikan details_json entri audit terakhir untuk action.
func (e *testEnv) lastAuditDetails(t *testing.T, action string) map[string]any {
	t.Helper()
	var raw string
	if err := e.db.QueryRowContext(e.ctx,
		`SELECT details_json FROM audit_logs WHERE action = ? ORDER BY rowid DESC LIMIT 1`, action).Scan(&raw); err != nil {
		t.Fatalf("audit row %s: %v", action, err)
	}
	out := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("decode audit details %s: %v", action, err)
	}
	return out
}
