// Package audit mencatat dan membaca audit log (tabel audit_logs).
//
// Semua tindakan sensitif (login, lock/unlock keputusan, approval, eksekusi
// command, restore backup, panggilan MCP, perubahan provider) dicatat lewat
// paket ini. Log menerima *sql.DB maupun *sql.Tx sehingga dapat ditulis di
// dalam transaksi yang sama dengan perubahan data.
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

// Execer dipenuhi oleh *sql.DB, *sql.Tx, dan *db.DB.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Querier dipenuhi oleh *sql.DB, *sql.Tx, dan *db.DB.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Batas jumlah record yang dikembalikan List.
const (
	DefaultLimit = 50
	MaxLimit     = 500
)

// Entry adalah data yang ditulis ke audit log.
type Entry struct {
	// ProjectID kosong berarti entri global (tidak terikat proyek).
	ProjectID string
	// Actor kosong default "user".
	Actor      string
	Action     string
	EntityType string
	EntityID   string
	Details    map[string]any
}

// Filter membatasi hasil List. Field kosong berarti tidak memfilter.
type Filter struct {
	ProjectID string
	Action    string
	Limit     int
}

// Record adalah satu baris audit_logs.
type Record struct {
	ID         string         `json:"id"`
	ProjectID  string         `json:"projectId"`
	Actor      string         `json:"actor"`
	Action     string         `json:"action"`
	EntityType string         `json:"entityType"`
	EntityID   string         `json:"entityId"`
	Details    map[string]any `json:"details"`
	CreatedAt  string         `json:"createdAt"`
}

// Log menulis satu entri audit.
func Log(ctx context.Context, q Execer, e Entry) error {
	action := strings.TrimSpace(e.Action)
	if action == "" {
		return apperr.New(apperr.CodeValInvalid, "action audit wajib diisi")
	}
	actor := strings.TrimSpace(e.Actor)
	if actor == "" {
		actor = "user"
	}
	details := e.Details
	if details == nil {
		details = map[string]any{}
	}
	detailsJSON, err := json.Marshal(details)
	if err != nil {
		return apperr.Wrap(apperr.CodeValInvalid, "details audit tidak dapat di-encode", err)
	}

	var projectID any
	if e.ProjectID != "" {
		projectID = e.ProjectID
	}

	_, err = q.ExecContext(ctx, `
		INSERT INTO audit_logs(id, project_id, actor, action, entity_type, entity_id, details_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		db.NewID(), projectID, actor, action, e.EntityType, e.EntityID, string(detailsJSON), db.NowUTC(),
	)
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

// List membaca audit log terbaru lebih dulu.
func List(ctx context.Context, q Querier, f Filter) ([]Record, error) {
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}

	var where []string
	var args []any
	if f.ProjectID != "" {
		where = append(where, "project_id = ?")
		args = append(args, f.ProjectID)
	}
	if f.Action != "" {
		where = append(where, "action = ?")
		args = append(args, f.Action)
	}

	query := `SELECT id, project_id, actor, action, entity_type, entity_id, details_json, created_at FROM audit_logs`
	if len(where) > 0 {
		query += " WHERE " + strings.Join(where, " AND ")
	}
	query += " ORDER BY created_at DESC, rowid DESC LIMIT ?"
	args = append(args, limit)

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	records := make([]Record, 0)
	for rows.Next() {
		var r Record
		var projectID sql.NullString
		var detailsJSON string
		if err := rows.Scan(&r.ID, &projectID, &r.Actor, &r.Action, &r.EntityType, &r.EntityID, &detailsJSON, &r.CreatedAt); err != nil {
			return nil, apperr.Wrap(apperr.CodeDBError, "gagal membaca audit log", err)
		}
		if projectID.Valid {
			r.ProjectID = projectID.String
		}
		r.Details = map[string]any{}
		if detailsJSON != "" {
			_ = json.Unmarshal([]byte(detailsJSON), &r.Details)
		}
		records = append(records, r)
	}
	if err := rows.Err(); err != nil {
		return nil, apperr.Wrap(apperr.CodeDBError, "gagal membaca audit log", err)
	}
	return records, nil
}
