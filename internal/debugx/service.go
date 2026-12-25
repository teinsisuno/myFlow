// Package debugx mengelola log error/debug proyek (`debug_logs`) untuk kanvas
// UI/UX, backend, AI, API, dan test — PRD §14.1, §14.2. Resolusi error hanya
// terjadi lewat aksi eksplisit pengguna/verifikasi melalui SetResolution; tidak
// ada auto-resolve dari AI maupun proses latar.
package debugx

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
)

// Level severity (CHECK debug_logs.severity).
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
	SeverityInfo    = "info"
)

// Sumber error (CHECK debug_logs.source).
const (
	SourceCanvas  = "canvas"
	SourceBackend = "backend"
	SourceAI      = "ai"
	SourceAPI     = "api"
	SourceTest    = "test"
	SourceApp     = "app"
)

// Status resolusi (CHECK debug_logs.resolution_status).
const (
	StatusOpen     = "open"
	StatusResolved = "resolved"
	StatusIgnored  = "ignored"
)

// Batas isian.
const (
	maxMessageLen    = 4000
	maxStackLen      = 20000
	maxMetaLen       = 10000
	maxIDLen         = 128
	listLimit        = 500
	dedupeWindow     = time.Hour
	auditActionState = "debug.error.status"
)

var (
	validSeverities = map[string]bool{SeverityError: true, SeverityWarning: true, SeverityInfo: true}
	validSources    = map[string]bool{
		SourceCanvas: true, SourceBackend: true, SourceAI: true,
		SourceAPI: true, SourceTest: true, SourceApp: true,
	}
	validStatuses = map[string]bool{StatusOpen: true, StatusResolved: true, StatusIgnored: true}
)

// ErrorInput adalah input pencatatan satu error ke debug_logs.
type ErrorInput struct {
	PageID     string `json:"pageId"`
	NodeKey    string `json:"nodeKey"`
	TaskID     string `json:"taskId"`
	Severity   string `json:"severity"`
	Source     string `json:"source"`
	Message    string `json:"message"`
	StackTrace string `json:"stackTrace"`
	MetaJSON   string `json:"metaJson"`
}

// ErrorFilter adalah filter daftar error.
type ErrorFilter struct {
	Status   string `json:"status"`
	Severity string `json:"severity"`
	PageID   string `json:"pageId"`
	NodeKey  string `json:"nodeKey"`
}

// DebugLog adalah satu baris debug_logs dengan kolom nullable dinormalkan ke
// string kosong (pageId/taskId/resolvedAt kosong = NULL di database).
type DebugLog struct {
	ID               string `json:"id"`
	ProjectID        string `json:"projectId"`
	PageID           string `json:"pageId"`
	NodeKey          string `json:"nodeKey"`
	TaskID           string `json:"taskId"`
	Severity         string `json:"severity"`
	Source           string `json:"source"`
	Message          string `json:"message"`
	StackTrace       string `json:"stackTrace"`
	MetaJSON         string `json:"metaJson"`
	ResolutionStatus string `json:"resolutionStatus"`
	Occurrences      int    `json:"occurrences"`
	CreatedAt        string `json:"createdAt"`
	UpdatedAt        string `json:"updatedAt"`
	ResolvedAt       string `json:"resolvedAt"`
}

// Service mengelola debug_logs per proyek.
type Service struct {
	db     *db.DB
	logger *slog.Logger
}

// New membuat Service debugx.
func New(database *db.DB, logger *slog.Logger) *Service {
	return &Service{db: database, logger: logger}
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func errProjectNotFound() *apperr.Error {
	return apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
}

func errErrorNotFound() *apperr.Error {
	return apperr.New(apperr.CodeDBNotFound, "Log error tidak ditemukan.")
}

func errInvalidField(field, message string) *apperr.Error {
	return apperr.New(apperr.CodeValInvalid, message).WithDetail("field", field)
}

// ensureProject memastikan proyek ada dan tidak soft-deleted (isolasi proyek).
func ensureProject(ctx context.Context, q rowQuerier, projectID string) error {
	if strings.TrimSpace(projectID) == "" {
		return errProjectNotFound()
	}
	var one int
	err := q.QueryRowContext(ctx,
		`SELECT 1 FROM projects WHERE id = ? AND deleted_at IS NULL`, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return errProjectNotFound()
	}
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

func trimField(value, field string, maxLen int) (string, error) {
	v := strings.TrimSpace(value)
	if maxLen > 0 && utf8.RuneCountInString(v) > maxLen {
		return "", apperr.Newf(apperr.CodeValInvalid, "Isian maksimal %d karakter.", maxLen).
			WithDetail("field", field)
	}
	return v, nil
}

func requireField(value, field string, maxLen int) (string, error) {
	v, err := trimField(value, field, maxLen)
	if err != nil {
		return "", err
	}
	if v == "" {
		return "", errInvalidField(field, "Isian wajib diisi.")
	}
	return v, nil
}

// normalizeJSONObject memvalidasi objek JSON (kosong → "{}") dan
// mengembalikannya dalam bentuk kompak.
func normalizeJSONObject(raw, field string, maxLen int) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "{}", nil
	}
	if len(v) > maxLen {
		return "", errInvalidField(field, "Isian JSON terlalu besar.")
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(v), &obj); err != nil || obj == nil {
		return "", errInvalidField(field, "Isian harus berupa objek JSON yang valid.")
	}
	out, err := json.Marshal(obj)
	if err != nil || len(out) > maxLen {
		return "", errInvalidField(field, "Isian JSON terlalu besar.")
	}
	return string(out), nil
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

const debugSelect = `
	SELECT id, project_id, COALESCE(page_id, ''), node_key, COALESCE(task_id, ''),
	       severity, source, message, stack_trace, meta_json, resolution_status,
	       occurrences, created_at, updated_at, COALESCE(resolved_at, '')
	FROM debug_logs`

type scanner interface {
	Scan(dest ...any) error
}

func scanDebugLog(row scanner) (DebugLog, error) {
	var l DebugLog
	err := row.Scan(&l.ID, &l.ProjectID, &l.PageID, &l.NodeKey, &l.TaskID,
		&l.Severity, &l.Source, &l.Message, &l.StackTrace, &l.MetaJSON,
		&l.ResolutionStatus, &l.Occurrences, &l.CreatedAt, &l.UpdatedAt, &l.ResolvedAt)
	return l, err
}

func checkRefExists(ctx context.Context, q rowQuerier, query, projectID, value, field, message string) error {
	if value == "" {
		return nil
	}
	var one int
	err := q.QueryRowContext(ctx, query, value, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return errInvalidField(field, message)
	}
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

// SaveError mencatat error ke debug_logs. Error terbuka yang identik (message,
// page, node_key, severity, source sama) dalam satu jam terakhir digabung ke
// baris yang sama dengan menaikkan `occurrences` (dedupe sederhana).
func (s *Service) SaveError(ctx context.Context, projectID string, input ErrorInput) (DebugLog, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return DebugLog{}, err
	}
	severity := strings.ToLower(strings.TrimSpace(input.Severity))
	if severity == "" {
		severity = SeverityError
	}
	if !validSeverities[severity] {
		return DebugLog{}, errInvalidField("severity", "Severity harus error, warning, atau info.")
	}
	source := strings.ToLower(strings.TrimSpace(input.Source))
	if source == "" {
		source = SourceCanvas
	}
	if !validSources[source] {
		return DebugLog{}, errInvalidField("source", "Source harus canvas, backend, ai, api, test, atau app.")
	}
	message, err := requireField(input.Message, "message", maxMessageLen)
	if err != nil {
		return DebugLog{}, err
	}
	stackTrace, err := trimField(input.StackTrace, "stackTrace", maxStackLen)
	if err != nil {
		return DebugLog{}, err
	}
	metaJSON, err := normalizeJSONObject(input.MetaJSON, "metaJson", maxMetaLen)
	if err != nil {
		return DebugLog{}, err
	}
	pageID, err := trimField(input.PageID, "pageId", maxIDLen)
	if err != nil {
		return DebugLog{}, err
	}
	nodeKey, err := trimField(input.NodeKey, "nodeKey", maxIDLen)
	if err != nil {
		return DebugLog{}, err
	}
	taskID, err := trimField(input.TaskID, "taskId", maxIDLen)
	if err != nil {
		return DebugLog{}, err
	}

	var saved DebugLog
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := checkRefExists(ctx, tx,
			`SELECT 1 FROM ui_pages WHERE id = ? AND project_id = ?`,
			projectID, pageID, "pageId", "Halaman tidak ditemukan di proyek."); err != nil {
			return err
		}
		if err := checkRefExists(ctx, tx,
			`SELECT 1 FROM ui_nodes WHERE node_key = ? AND project_id = ?`,
			projectID, nodeKey, "nodeKey", "Node tidak ditemukan di proyek."); err != nil {
			return err
		}
		if err := checkRefExists(ctx, tx,
			`SELECT 1 FROM ai_tasks WHERE id = ? AND project_id = ?`,
			projectID, taskID, "taskId", "Task tidak ditemukan di proyek."); err != nil {
			return err
		}

		now := db.NowUTC()
		cutoff := time.Now().UTC().Add(-dedupeWindow).Format(time.RFC3339)

		// Dedupe: baris open identik yang masih dalam jendela satu jam.
		var existing DebugLog
		row := tx.QueryRowContext(ctx, debugSelect+`
			WHERE project_id = ? AND COALESCE(page_id, '') = ? AND node_key = ?
			  AND message = ? AND severity = ? AND source = ?
			  AND resolution_status = ? AND updated_at >= ?
			ORDER BY updated_at DESC, rowid DESC LIMIT 1`,
			projectID, pageID, nodeKey, message, severity, source, StatusOpen, cutoff)
		existing, qerr := scanDebugLog(row)
		if qerr != nil && !errors.Is(qerr, sql.ErrNoRows) {
			return db.MapError(qerr)
		}
		if qerr == nil {
			newStack := stackTrace
			if newStack == "" {
				newStack = existing.StackTrace
			}
			newMeta := metaJSON
			if newMeta == "{}" && existing.MetaJSON != "" {
				newMeta = existing.MetaJSON
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE debug_logs SET occurrences = occurrences + 1, stack_trace = ?,
					meta_json = ?, updated_at = ?
				WHERE id = ? AND project_id = ?`,
				newStack, newMeta, now, existing.ID, projectID); err != nil {
				return db.MapError(err)
			}
			existing.Occurrences++
			existing.StackTrace = newStack
			existing.MetaJSON = newMeta
			existing.UpdatedAt = now
			saved = existing
			return nil
		}

		id := db.NewID()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO debug_logs(id, project_id, page_id, node_key, task_id, severity, source,
				message, stack_trace, meta_json, resolution_status, occurrences, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			id, projectID, nullableString(pageID), nodeKey, nullableString(taskID),
			severity, source, message, stackTrace, metaJSON, StatusOpen, now, now); err != nil {
			return db.MapError(err)
		}
		saved = DebugLog{
			ID: id, ProjectID: projectID, PageID: pageID, NodeKey: nodeKey, TaskID: taskID,
			Severity: severity, Source: source, Message: message, StackTrace: stackTrace,
			MetaJSON: metaJSON, ResolutionStatus: StatusOpen, Occurrences: 1,
			CreatedAt: now, UpdatedAt: now,
		}
		return nil
	})
	if err != nil {
		return DebugLog{}, err
	}
	return saved, nil
}

// ListErrors mengembalikan log error proyek (terbaru dulu) dengan filter
// status, severity, halaman, dan node_key.
func (s *Service) ListErrors(ctx context.Context, projectID string, filter ErrorFilter) ([]DebugLog, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	status := strings.ToLower(strings.TrimSpace(filter.Status))
	if status != "" && !validStatuses[status] {
		return nil, errInvalidField("status", "Status harus open, resolved, atau ignored.")
	}
	severity := strings.ToLower(strings.TrimSpace(filter.Severity))
	if severity != "" && !validSeverities[severity] {
		return nil, errInvalidField("severity", "Severity harus error, warning, atau info.")
	}
	pageID, err := trimField(filter.PageID, "pageId", maxIDLen)
	if err != nil {
		return nil, err
	}
	nodeKey, err := trimField(filter.NodeKey, "nodeKey", maxIDLen)
	if err != nil {
		return nil, err
	}

	query := debugSelect + ` WHERE project_id = ?`
	args := []any{projectID}
	if status != "" {
		query += ` AND resolution_status = ?`
		args = append(args, status)
	}
	if severity != "" {
		query += ` AND severity = ?`
		args = append(args, severity)
	}
	if pageID != "" {
		query += ` AND page_id = ?`
		args = append(args, pageID)
	}
	if nodeKey != "" {
		query += ` AND node_key = ?`
		args = append(args, nodeKey)
	}
	query += ` ORDER BY updated_at DESC, rowid DESC LIMIT ?`
	args = append(args, listLimit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]DebugLog, 0)
	for rows.Next() {
		l, err := scanDebugLog(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, l)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// SetResolution mengubah status resolusi error secara eksplisit (open,
// resolved, ignored) dan mencatat audit log. Status resolved/ignored mengisi
// resolved_at; membuka kembali (open) mengosongkannya. Tidak ada auto-resolve.
func (s *Service) SetResolution(ctx context.Context, projectID, id, status string) (DebugLog, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return DebugLog{}, err
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if !validStatuses[status] {
		return DebugLog{}, errInvalidField("status", "Status harus open, resolved, atau ignored.")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return DebugLog{}, errErrorNotFound()
	}

	var updated DebugLog
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanDebugLog(tx.QueryRowContext(ctx,
			debugSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errErrorNotFound()
		}
		if err != nil {
			return db.MapError(err)
		}
		now := db.NowUTC()
		resolvedAt := ""
		if status != StatusOpen {
			if cur.ResolutionStatus == status && cur.ResolvedAt != "" {
				resolvedAt = cur.ResolvedAt
			} else {
				resolvedAt = now
			}
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE debug_logs SET resolution_status = ?, resolved_at = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			status, nullableString(resolvedAt), now, id, projectID); err != nil {
			return db.MapError(err)
		}
		if cur.ResolutionStatus != status {
			if err := audit.Log(ctx, tx, audit.Entry{
				ProjectID:  projectID,
				Action:     auditActionState,
				EntityType: "debug_log",
				EntityID:   id,
				Details: map[string]any{
					"from":    cur.ResolutionStatus,
					"to":      status,
					"nodeKey": cur.NodeKey,
					"pageId":  cur.PageID,
				},
			}); err != nil {
				return err
			}
		}
		updated = cur
		updated.ResolutionStatus = status
		updated.ResolvedAt = resolvedAt
		updated.UpdatedAt = now
		return nil
	})
	if err != nil {
		return DebugLog{}, err
	}
	return updated, nil
}
