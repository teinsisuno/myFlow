package projects

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
)

type testEnv struct {
	svc   *Service
	db    *db.DB
	paths config.Paths
	ctx   context.Context
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	d := dbtest.OpenTemp(t)
	paths := config.FromRoot(filepath.Join(t.TempDir(), "MyFlowData"))
	if err := paths.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	svc := New(d, paths, nil)
	ctx := context.Background()
	if err := svc.EnsureTemplates(ctx); err != nil {
		t.Fatalf("EnsureTemplates: %v", err)
	}
	return &testEnv{svc: svc, db: d, paths: paths, ctx: ctx}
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

func (e *testEnv) mustCreate(t *testing.T, input ProjectInput) ProjectDetail {
	t.Helper()
	detail, err := e.svc.Create(e.ctx, input)
	if err != nil {
		t.Fatalf("Create(%+v): %v", input, err)
	}
	return detail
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

func (e *testEnv) auditCount(t *testing.T, action string) int {
	t.Helper()
	return e.countRows(t, "audit_logs", "action = ?", action)
}

func (e *testEnv) auditRow(t *testing.T, action string) (projectID string, details string) {
	t.Helper()
	var pid *string
	var det string
	err := e.db.QueryRowContext(e.ctx,
		`SELECT project_id, details_json FROM audit_logs WHERE action = ? ORDER BY rowid DESC LIMIT 1`, action).
		Scan(&pid, &det)
	if err != nil {
		t.Fatalf("audit row %s: %v", action, err)
	}
	if pid != nil {
		projectID = *pid
	}
	return projectID, det
}

func (e *testEnv) workspaceDir(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join(t.TempDir(), name)
}

// insertRaw menjalankan query INSERT mentah untuk fixture lintas-domain (tabel anak).
func (e *testEnv) insertRaw(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := e.db.ExecContext(e.ctx, query, args...); err != nil {
		t.Fatalf("insert raw: %v\nquery: %s", err, query)
	}
}

func containsFold(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}

func mkdirAll(dir string) error {
	return os.MkdirAll(dir, 0o755)
}
