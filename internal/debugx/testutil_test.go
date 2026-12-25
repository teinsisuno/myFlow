package debugx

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

func (e *testEnv) createPage(t *testing.T, projectID, name string) string {
	t.Helper()
	id := db.NewID()
	now := db.NowUTC()
	if _, err := e.db.ExecContext(e.ctx, `
		INSERT INTO ui_pages(id, project_id, name, route, description, layout_json, ux_flow_json,
			responsive_rules_json, html, version, created_at, updated_at)
		VALUES (?, ?, ?, '', '', '{}', '[]', '{}', '', 1, ?, ?)`,
		id, projectID, name, now, now); err != nil {
		t.Fatalf("insert page: %v", err)
	}
	return id
}

func (e *testEnv) createNode(t *testing.T, projectID, pageID, nodeKey string) string {
	t.Helper()
	id := db.NewID()
	now := db.NowUTC()
	if _, err := e.db.ExecContext(e.ctx, `
		INSERT INTO ui_nodes(id, project_id, page_id, node_key, tag, label, classes, tailwind_classes,
			position_json, spec_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, 'button', '', '', '', '{}', '{}', ?, ?)`,
		id, projectID, pageID, nodeKey, now, now); err != nil {
		t.Fatalf("insert node: %v", err)
	}
	return id
}

func (e *testEnv) createTask(t *testing.T, projectID string) string {
	t.Helper()
	id := db.NewID()
	now := db.NowUTC()
	if _, err := e.db.ExecContext(e.ctx, `
		INSERT INTO ai_tasks(id, project_id, engine, status, instruction, created_at, updated_at)
		VALUES (?, ?, 'native', 'failed', 'tugas', ?, ?)`,
		id, projectID, now, now); err != nil {
		t.Fatalf("insert task: %v", err)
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

func (e *testEnv) lastAuditDetails(t *testing.T, action string) (string, map[string]any) {
	t.Helper()
	var pid *string
	var raw string
	if err := e.db.QueryRowContext(e.ctx,
		`SELECT project_id, details_json FROM audit_logs WHERE action = ? ORDER BY rowid DESC LIMIT 1`, action).
		Scan(&pid, &raw); err != nil {
		t.Fatalf("audit %s: %v", action, err)
	}
	details := map[string]any{}
	if err := json.Unmarshal([]byte(raw), &details); err != nil {
		t.Fatalf("decode audit details: %v", err)
	}
	if pid == nil {
		return "", details
	}
	return *pid, details
}

func hasString(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
