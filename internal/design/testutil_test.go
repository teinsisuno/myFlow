package design

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
)

type testEnv struct {
	svc *Service
	db  *db.DB
	ctx context.Context
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	d := dbtest.OpenTemp(t)
	return &testEnv{svc: New(d, nil), db: d, ctx: context.Background()}
}

func (e *testEnv) createProject(t *testing.T, name string) string {
	t.Helper()
	id := db.NewID()
	now := db.NowUTC()
	if _, err := e.db.ExecContext(e.ctx,
		`INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES (?, ?, '', 'active', ?, ?)`,
		id, name, now, now); err != nil {
		t.Fatalf("insert project: %v", err)
	}
	return id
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

func (e *testEnv) auditCount(t *testing.T, action string) int {
	t.Helper()
	return e.countRows(t, "audit_logs", "action = ?", action)
}

func (e *testEnv) lastAuditDetails(t *testing.T, action string) (projectID string, details map[string]any) {
	t.Helper()
	var pid *string
	var raw string
	err := e.db.QueryRowContext(e.ctx,
		`SELECT project_id, details_json FROM audit_logs WHERE action = ? ORDER BY rowid DESC LIMIT 1`, action).
		Scan(&pid, &raw)
	if err != nil {
		t.Fatalf("audit row %s: %v", action, err)
	}
	if pid != nil {
		projectID = *pid
	}
	details = map[string]any{}
	if err := json.Unmarshal([]byte(raw), &details); err != nil {
		t.Fatalf("decode audit details %s: %v", action, err)
	}
	return projectID, details
}

type recordingIndexer struct {
	calls []string
	err   error
}

func (r *recordingIndexer) RefreshEntity(_ context.Context, projectID, entityType, entityID string) error {
	r.calls = append(r.calls, projectID+"|"+entityType+"|"+entityID)
	return r.err
}
