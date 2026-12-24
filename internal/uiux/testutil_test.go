package uiux

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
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

func (r *recordingIndexer) count(entityType, entityID string) int {
	n := 0
	for _, c := range r.calls {
		parts := strings.SplitN(c, "|", 3)
		if len(parts) == 3 && parts[1] == entityType && parts[2] == entityID {
			n++
		}
	}
	return n
}

// nodeByKey mengembalikan Node untuk node_key tertentu (lengkap dengan parent).
func (e *testEnv) nodeByKey(t *testing.T, projectID, nodeKey string) Node {
	t.Helper()
	var id string
	if err := e.db.QueryRowContext(e.ctx,
		`SELECT id FROM ui_nodes WHERE project_id = ? AND node_key = ?`, projectID, nodeKey).Scan(&id); err != nil {
		t.Fatalf("node %s: %v", nodeKey, err)
	}
	var n Node
	var parentID, parentKey *string
	err := e.db.QueryRowContext(e.ctx, `
		SELECT n.id, n.project_id, n.page_id, n.node_key, n.tag, n.label, n.parent_id,
		       p.node_key, n.classes, n.tailwind_classes, n.position_json, n.spec_json,
		       n.created_at, n.updated_at
		FROM ui_nodes n LEFT JOIN ui_nodes p ON p.id = n.parent_id
		WHERE n.id = ?`, id).Scan(
		&n.ID, &n.ProjectID, &n.PageID, &n.NodeKey, &n.Tag, &n.Label, &parentID,
		&parentKey, &n.Classes, &n.TailwindClasses, &n.PositionJSON, &n.SpecJSON,
		&n.CreatedAt, &n.UpdatedAt)
	if err != nil {
		t.Fatalf("scan node %s: %v", nodeKey, err)
	}
	if parentID != nil {
		n.ParentID = *parentID
	}
	if parentKey != nil {
		n.ParentKey = *parentKey
	}
	return n
}

// pageRelations mengembalikan relasi parent_child halaman dalam format
// "<fromNodeKey>><toNodeKey>" (terurut) untuk memudahkan asersi.
func (e *testEnv) pageRelations(t *testing.T, pageID string) []string {
	t.Helper()
	rows, err := e.db.QueryContext(e.ctx, `
		SELECT fn.node_key, tn.node_key
		FROM ui_node_relationships r
		JOIN ui_nodes fn ON fn.id = r.from_node_id
		JOIN ui_nodes tn ON tn.id = r.to_node_id
		WHERE tn.page_id = ? AND r.relation = ?
		ORDER BY fn.node_key, tn.node_key`, pageID, RelationParentChild)
	if err != nil {
		t.Fatalf("page relations: %v", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var from, to string
		if err := rows.Scan(&from, &to); err != nil {
			t.Fatalf("scan relation: %v", err)
		}
		out = append(out, from+">"+to)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("relation rows: %v", err)
	}
	return out
}

func hasString(list []string, want string) bool {
	return slices.Contains(list, want)
}
