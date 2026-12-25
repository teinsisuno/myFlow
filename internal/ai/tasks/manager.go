package tasks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"myflow/internal/ai"
	aicontext "myflow/internal/ai/context"
	"myflow/internal/ai/permissions"
	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
)

const taskColumns = `id, project_id, agent_id, engine, task_type, permission_level, status,
	instruction, context_hash, context_json, input_summary, changed_files_json,
	command_history_json, test_results_json, final_summary, error_json,
	COALESCE(started_at, ''), COALESCE(finished_at, ''), created_at, updated_at`

const maxContextJSONLen = 2 << 20 // 2 MiB

// Manager adalah Task Engine: antrian per proyek, state machine, event, cancel,
// crash recovery, dan runner task assistant.
type Manager struct {
	db       *db.DB
	logger   *slog.Logger
	compiler *aicontext.Compiler
	ai       *ai.Service
	perms    *permissions.Engine
	debug    DebugSink

	mu           sync.Mutex
	emit         Emitter
	queues       map[string]*projectQueue
	jobs         map[string]*job
	wg           sync.WaitGroup
	shuttingDown atomic.Bool
}

// New membuat Manager.
func New(database *db.DB, logger *slog.Logger, compiler *aicontext.Compiler, aiSvc *ai.Service) *Manager {
	return &Manager{
		db:       database,
		logger:   logger,
		compiler: compiler,
		ai:       aiSvc,
		queues:   map[string]*projectQueue{},
		jobs:     map[string]*job{},
	}
}

// SetPermissions memasang Permission Engine untuk GetTask approvals.
func (m *Manager) SetPermissions(perms *permissions.Engine) {
	m.perms = perms
}

// SetDebugSink memasang penyimpan panic ke debug_logs.
func (m *Manager) SetDebugSink(sink DebugSink) {
	m.debug = sink
}

// SetEmitter memasang callback event UI.
func (m *Manager) SetEmitter(emit Emitter) {
	m.mu.Lock()
	m.emit = emit
	m.mu.Unlock()
}

func (m *Manager) emitEvent(event string, data ...any) {
	m.mu.Lock()
	emit := m.emit
	m.mu.Unlock()
	if emit == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil && m.logger != nil {
			m.logger.Warn("emitter task panic", "event", event, "panic", r)
		}
	}()
	emit(event, data...)
}

func (m *Manager) logWarn(msg string, args ...any) {
	if m.logger != nil {
		m.logger.Warn(msg, args...)
	}
}

func (m *Manager) logError(msg string, args ...any) {
	if m.logger != nil {
		m.logger.Error(msg, args...)
	}
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func ensureProject(ctx context.Context, q rowQuerier, projectID string) error {
	if strings.TrimSpace(projectID) == "" {
		return apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
	}
	var one int
	err := q.QueryRowContext(ctx,
		`SELECT 1 FROM projects WHERE id = ? AND deleted_at IS NULL`, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
	}
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

func errInvalid(field, message string) *apperr.Error {
	return apperr.New(apperr.CodeValInvalid, message).WithDetail("field", field)
}

func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string([]rune(s)[:max-1]) + "…"
}

func normalizeCreateInput(input CreateInput) (CreateInput, error) {
	out := input
	out.ID = strings.TrimSpace(input.ID)
	if out.ID != "" && !validTaskIDChars(out.ID) {
		return CreateInput{}, errInvalid("id", "ID task tidak valid.")
	}
	out.ProjectID = strings.TrimSpace(input.ProjectID)
	out.Engine = strings.ToLower(strings.TrimSpace(input.Engine))
	if out.Engine == "" {
		out.Engine = EngineNative
	}
	if !ValidEngine(out.Engine) {
		return CreateInput{}, errInvalid("engine", "Engine task tidak dikenal.")
	}
	out.TaskType = strings.TrimSpace(input.TaskType)
	if out.TaskType == "" {
		return CreateInput{}, errInvalid("taskType", "Jenis task wajib diisi.")
	}
	if utf8.RuneCountInString(out.TaskType) > maxTaskTypeLen {
		return CreateInput{}, errInvalid("taskType", "Jenis task terlalu panjang (maks 100 karakter).")
	}
	out.Instruction = strings.TrimSpace(input.Instruction)
	if out.Instruction == "" {
		return CreateInput{}, errInvalid("instruction", "Instruksi task wajib diisi.")
	}
	if utf8.RuneCountInString(out.Instruction) > maxInstructionLen {
		return CreateInput{}, errInvalid("instruction", "Instruksi task terlalu panjang (maks 10000 karakter).")
	}
	out.PermissionLevel = input.PermissionLevel
	if out.PermissionLevel == 0 {
		out.PermissionLevel = 1
	}
	if out.PermissionLevel < 1 || out.PermissionLevel > 4 {
		return CreateInput{}, errInvalid("permissionLevel", "Permission level harus 1–4.")
	}
	out.AgentID = strings.TrimSpace(input.AgentID)
	if out.AgentID == "" {
		out.AgentID = out.Engine
	}
	if utf8.RuneCountInString(out.AgentID) > maxAgentIDLen {
		return CreateInput{}, errInvalid("agentId", "Agent ID terlalu panjang.")
	}
	out.ContextHash = strings.TrimSpace(input.ContextHash)
	out.ContextJSON = strings.TrimSpace(input.ContextJSON)
	if out.ContextJSON != "" {
		if len(out.ContextJSON) > maxContextJSONLen || !json.Valid([]byte(out.ContextJSON)) {
			return CreateInput{}, errInvalid("contextJson", "Konteks task harus berupa JSON valid (maks 2 MiB).")
		}
	}
	out.InputSummary = truncateRunes(strings.TrimSpace(input.InputSummary), maxInputSummaryLen)
	return out, nil
}

// --- Scan helpers ---

type rowScanner interface {
	Scan(dest ...any) error
}

func scanTask(scanner rowScanner) (Task, error) {
	var t Task
	var contextJSON, changedRaw, cmdRaw, testRaw, errRaw string
	err := scanner.Scan(
		&t.ID, &t.ProjectID, &t.AgentID, &t.Engine, &t.TaskType, &t.PermissionLevel, &t.Status,
		&t.Instruction, &t.ContextHash, &contextJSON, &t.InputSummary, &changedRaw, &cmdRaw,
		&testRaw, &t.FinalSummary, &errRaw, &t.StartedAt, &t.FinishedAt, &t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return Task{}, err
	}
	t.ContextJSON = contextJSON
	t.ChangedFiles = []string{}
	if strings.TrimSpace(changedRaw) != "" {
		_ = json.Unmarshal([]byte(changedRaw), &t.ChangedFiles)
		if t.ChangedFiles == nil {
			t.ChangedFiles = []string{}
		}
	}
	t.CommandHistory = []map[string]any{}
	if strings.TrimSpace(cmdRaw) != "" {
		_ = json.Unmarshal([]byte(cmdRaw), &t.CommandHistory)
		if t.CommandHistory == nil {
			t.CommandHistory = []map[string]any{}
		}
	}
	t.TestResults = []map[string]any{}
	if strings.TrimSpace(testRaw) != "" {
		_ = json.Unmarshal([]byte(testRaw), &t.TestResults)
		if t.TestResults == nil {
			t.TestResults = []map[string]any{}
		}
	}
	t.Error = nil
	if strings.TrimSpace(errRaw) != "" {
		var e map[string]any
		if json.Unmarshal([]byte(errRaw), &e) == nil && len(e) > 0 {
			t.Error = e
		}
	}
	return t, nil
}

func (m *Manager) getTaskRow(ctx context.Context, projectID, taskID string) (Task, error) {
	t, err := scanTask(m.db.QueryRowContext(ctx,
		`SELECT `+taskColumns+` FROM ai_tasks WHERE id = ? AND project_id = ?`, taskID, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, apperr.New(apperr.CodeAITaskNotFound, "Task AI tidak ditemukan.")
	}
	if err != nil {
		return Task{}, db.MapError(err)
	}
	return t, nil
}

// --- Event helpers ---

func insertTaskEvent(ctx context.Context, tx *sql.Tx, projectID, taskID, eventType string, payload map[string]any, now string) (TaskEvent, error) {
	if payload == nil {
		payload = map[string]any{}
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return TaskEvent{}, apperr.Wrap(apperr.CodeAppInternal, "Payload event tidak dapat di-encode.", err)
	}
	var seq int
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(seq), 0) + 1 FROM ai_task_events WHERE task_id = ?`, taskID).Scan(&seq); err != nil {
		return TaskEvent{}, db.MapError(err)
	}
	ev := TaskEvent{
		ID: db.NewID(), ProjectID: projectID, TaskID: taskID, Seq: seq,
		Type: eventType, Payload: payload, CreatedAt: now,
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ai_task_events(id, project_id, task_id, seq, type, payload_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		ev.ID, projectID, taskID, seq, eventType, string(payloadJSON), now); err != nil {
		return TaskEvent{}, db.MapError(err)
	}
	return ev, nil
}

// appendEvent menambahkan event aktivitas task dan mengirim task:update.
func (m *Manager) appendEvent(ctx context.Context, projectID, taskID, eventType string, payload map[string]any) (TaskEvent, error) {
	if strings.TrimSpace(eventType) == "" {
		return TaskEvent{}, errInvalid("type", "Tipe event wajib diisi.")
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return TaskEvent{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	var one int
	err = tx.QueryRowContext(ctx, `SELECT 1 FROM ai_tasks WHERE id = ? AND project_id = ?`, taskID, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return TaskEvent{}, apperr.New(apperr.CodeAITaskNotFound, "Task AI tidak ditemukan.")
	}
	if err != nil {
		return TaskEvent{}, db.MapError(err)
	}
	ev, err := insertTaskEvent(ctx, tx, projectID, taskID, eventType, payload, db.NowUTC())
	if err != nil {
		return TaskEvent{}, err
	}
	if err := tx.Commit(); err != nil {
		return TaskEvent{}, db.MapError(err)
	}
	m.emitEvent("task:update", ev)
	return ev, nil
}

type transitionOpts struct {
	Details      map[string]any
	FinalSummary *string
	ErrorPayload map[string]any
}

// transition menjalankan satu transisi status yang valid secara atomik,
// mencatat event task.status, dan mengirim task:update.
func (m *Manager) transition(ctx context.Context, projectID, taskID, to string, opts transitionOpts) (TaskEvent, error) {
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return TaskEvent{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()

	var from string
	err = tx.QueryRowContext(ctx,
		`SELECT status FROM ai_tasks WHERE id = ? AND project_id = ?`, taskID, projectID).Scan(&from)
	if errors.Is(err, sql.ErrNoRows) {
		return TaskEvent{}, apperr.New(apperr.CodeAITaskNotFound, "Task AI tidak ditemukan.")
	}
	if err != nil {
		return TaskEvent{}, db.MapError(err)
	}
	if !CanTransition(from, to) {
		return TaskEvent{}, apperr.Newf(apperr.CodeAITaskState,
			"Transisi status task tidak valid: %s → %s.", from, to).
			WithDetail("from", from).WithDetail("to", to)
	}

	now := db.NowUTC()
	setParts := []string{"status = ?", "updated_at = ?"}
	args := []any{to, now}
	if to == StatusRunning && from == StatusQueued {
		setParts = append(setParts, "started_at = COALESCE(started_at, ?)")
		args = append(args, now)
	}
	if IsTerminal(to) {
		setParts = append(setParts, "finished_at = ?")
		args = append(args, now)
	}
	payload := map[string]any{}
	for k, v := range opts.Details {
		payload[k] = v
	}
	if opts.FinalSummary != nil {
		summary := truncateRunes(*opts.FinalSummary, maxFinalSummaryLen)
		setParts = append(setParts, "final_summary = ?")
		args = append(args, summary)
		payload["summary"] = summary
	}
	if opts.ErrorPayload != nil {
		raw, merr := json.Marshal(opts.ErrorPayload)
		if merr != nil {
			return TaskEvent{}, apperr.Wrap(apperr.CodeAppInternal, "Error task tidak dapat di-encode.", merr)
		}
		setParts = append(setParts, "error_json = ?")
		args = append(args, string(raw))
		payload["error"] = opts.ErrorPayload
	}
	args = append(args, taskID, projectID, from)
	res, err := tx.ExecContext(ctx,
		`UPDATE ai_tasks SET `+strings.Join(setParts, ", ")+` WHERE id = ? AND project_id = ? AND status = ?`,
		args...)
	if err != nil {
		return TaskEvent{}, db.MapError(err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return TaskEvent{}, db.MapError(err)
	}
	if affected == 0 {
		return TaskEvent{}, apperr.New(apperr.CodeAITaskState, "Status task berubah bersamaan; transisi dibatalkan.")
	}
	payload["from"] = from
	payload["to"] = to
	ev, err := insertTaskEvent(ctx, tx, projectID, taskID, "task.status", payload, now)
	if err != nil {
		return TaskEvent{}, err
	}
	if err := tx.Commit(); err != nil {
		return TaskEvent{}, db.MapError(err)
	}
	m.emitEvent("task:update", ev)
	return ev, nil
}

// --- Create / list / get ---

func (m *Manager) createTask(ctx context.Context, input CreateInput) (Task, error) {
	clean, err := normalizeCreateInput(input)
	if err != nil {
		return Task{}, err
	}
	if err := ensureProject(ctx, m.db, clean.ProjectID); err != nil {
		return Task{}, err
	}
	now := db.NowUTC()
	id := clean.ID
	if id == "" {
		id = db.NewID()
	}
	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ai_tasks(id, project_id, agent_id, engine, task_type, permission_level, status,
		                     instruction, context_hash, context_json, input_summary,
		                     changed_files_json, command_history_json, test_results_json,
		                     final_summary, error_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '[]', '[]', '[]', '', '{}', ?, ?)`,
		id, clean.ProjectID, clean.AgentID, clean.Engine, clean.TaskType, clean.PermissionLevel,
		StatusQueued, clean.Instruction, clean.ContextHash, clean.ContextJSON, clean.InputSummary,
		now, now,
	); err != nil {
		return Task{}, db.MapError(err)
	}
	ev, err := insertTaskEvent(ctx, tx, clean.ProjectID, id, "task.status",
		map[string]any{"from": "", "to": StatusQueued, "reason": "created"}, now)
	if err != nil {
		return Task{}, err
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		ProjectID: clean.ProjectID, Action: "ai.task.create",
		EntityType: "ai_task", EntityID: id,
		Details: map[string]any{
			"task_type": clean.TaskType, "engine": clean.Engine, "permission_level": clean.PermissionLevel,
		},
	}); err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, db.MapError(err)
	}
	m.emitEvent("task:update", ev)
	task, err := m.getTaskRow(ctx, clean.ProjectID, id)
	if err != nil {
		return Task{}, err
	}
	return task, nil
}

// ListTasks mengembalikan task proyek (terbaru lebih dulu).
func (m *Manager) ListTasks(ctx context.Context, projectID string, filter TaskFilter) ([]Task, error) {
	projectID = strings.TrimSpace(projectID)
	if err := ensureProject(ctx, m.db, projectID); err != nil {
		return nil, err
	}
	status := strings.TrimSpace(filter.Status)
	if status != "" && !ValidStatus(status) {
		return nil, errInvalid("status", "Status task tidak dikenal.")
	}
	engine := strings.TrimSpace(filter.Engine)
	if engine != "" && !ValidEngine(engine) {
		return nil, errInvalid("engine", "Engine task tidak dikenal.")
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	query := `SELECT ` + taskColumns + ` FROM ai_tasks WHERE project_id = ?`
	args := []any{projectID}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	if tt := strings.TrimSpace(filter.TaskType); tt != "" {
		query += ` AND task_type = ?`
		args = append(args, tt)
	}
	if engine != "" {
		query += ` AND engine = ?`
		args = append(args, engine)
	}
	query += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := m.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	out := make([]Task, 0)
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		t.ContextJSON = ""
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return out, nil
}

// GetTask mengembalikan detail task beserta events dan approvals.
func (m *Manager) GetTask(ctx context.Context, projectID, taskID string) (TaskDetail, error) {
	projectID = strings.TrimSpace(projectID)
	taskID = strings.TrimSpace(taskID)
	if err := ensureProject(ctx, m.db, projectID); err != nil {
		return TaskDetail{}, err
	}
	task, err := m.getTaskRow(ctx, projectID, taskID)
	if err != nil {
		return TaskDetail{}, err
	}
	rows, err := m.db.QueryContext(ctx, `
		SELECT id, project_id, task_id, seq, type, payload_json, created_at
		FROM ai_task_events WHERE task_id = ? AND project_id = ? ORDER BY seq ASC`, taskID, projectID)
	if err != nil {
		return TaskDetail{}, db.MapError(err)
	}
	events := make([]TaskEvent, 0)
	for rows.Next() {
		var ev TaskEvent
		var payloadRaw string
		if err := rows.Scan(&ev.ID, &ev.ProjectID, &ev.TaskID, &ev.Seq, &ev.Type, &payloadRaw, &ev.CreatedAt); err != nil {
			rows.Close()
			return TaskDetail{}, db.MapError(err)
		}
		ev.Payload = map[string]any{}
		if strings.TrimSpace(payloadRaw) != "" {
			_ = json.Unmarshal([]byte(payloadRaw), &ev.Payload)
			if ev.Payload == nil {
				ev.Payload = map[string]any{}
			}
		}
		events = append(events, ev)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return TaskDetail{}, db.MapError(err)
	}
	rows.Close()
	approvals := make([]permissions.Approval, 0)
	if m.perms != nil {
		approvals, err = m.perms.ListForTask(ctx, projectID, taskID)
		if err != nil {
			return TaskDetail{}, err
		}
	}
	return TaskDetail{Task: task, Events: events, Approvals: approvals}, nil
}

// --- Crash recovery & cleanup ---

// RecoverInterrupted menandai task running/waiting_approval yang tersisa dari
// sesi sebelumnya sebagai interrupted dan meng-expire approval pending miliknya.
func (m *Manager) RecoverInterrupted(ctx context.Context) (int, error) {
	now := db.NowUTC()
	recoveredErr := map[string]any{
		"code":    "MF-AI-TASK_INTERRUPTED",
		"message": "Task terhenti karena aplikasi ditutup atau crash.",
	}
	errJSON, _ := json.Marshal(recoveredErr)
	summary := "Terhenti karena aplikasi ditutup atau crash."

	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()

	type staleTask struct {
		id, projectID, status string
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, project_id, status FROM ai_tasks
		WHERE status IN (?, ?) ORDER BY created_at ASC, id ASC`,
		StatusRunning, StatusWaitingApproval)
	if err != nil {
		return 0, db.MapError(err)
	}
	var stale []staleTask
	for rows.Next() {
		var s staleTask
		if err := rows.Scan(&s.id, &s.projectID, &s.status); err != nil {
			rows.Close()
			return 0, db.MapError(err)
		}
		stale = append(stale, s)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, db.MapError(err)
	}
	rows.Close()
	if len(stale) == 0 {
		return 0, nil
	}
	type expiredApproval struct {
		id, projectID string
	}
	var expired []expiredApproval
	events := make([]TaskEvent, 0, len(stale))
	for _, s := range stale {
		if _, err := tx.ExecContext(ctx, `
			UPDATE ai_tasks SET status = ?, finished_at = ?, updated_at = ?, error_json = ?, final_summary = ?
			WHERE id = ? AND project_id = ? AND status = ?`,
			StatusInterrupted, now, now, string(errJSON), summary, s.id, s.projectID, s.status); err != nil {
			return 0, db.MapError(err)
		}
		ev, err := insertTaskEvent(ctx, tx, s.projectID, s.id, "task.status",
			map[string]any{"from": s.status, "to": StatusInterrupted, "reason": "recovery"}, now)
		if err != nil {
			return 0, err
		}
		events = append(events, ev)

		appRows, err := tx.QueryContext(ctx,
			`SELECT id, project_id, action_type FROM approvals WHERE task_id = ? AND status = ?`,
			s.id, permissions.StatusPending)
		if err != nil {
			return 0, db.MapError(err)
		}
		var pendingIDs []string
		var pendingActions []string
		for appRows.Next() {
			var id, pid, act string
			if err := appRows.Scan(&id, &pid, &act); err != nil {
				appRows.Close()
				return 0, db.MapError(err)
			}
			pendingIDs = append(pendingIDs, id)
			pendingActions = append(pendingActions, act)
		}
		if err := appRows.Err(); err != nil {
			appRows.Close()
			return 0, db.MapError(err)
		}
		appRows.Close()
		for i, aid := range pendingIDs {
			if _, err := tx.ExecContext(ctx,
				`UPDATE approvals SET status = ?, decided_at = ? WHERE id = ? AND status = ?`,
				permissions.StatusExpired, now, aid, permissions.StatusPending); err != nil {
				return 0, db.MapError(err)
			}
			if err := audit.Log(ctx, tx, audit.Entry{
				ProjectID: s.projectID, Action: "approval.expire",
				EntityType: "approval", EntityID: aid,
				Details: map[string]any{"action_type": pendingActions[i], "during": "recovery"},
			}); err != nil {
				return 0, err
			}
			expired = append(expired, expiredApproval{id: aid, projectID: s.projectID})
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID: s.projectID, Action: "ai.task.recover",
			EntityType: "ai_task", EntityID: s.id,
			Details: map[string]any{"from": s.status, "to": StatusInterrupted},
		}); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, db.MapError(err)
	}
	for _, ev := range events {
		m.emitEvent("task:update", ev)
	}
	_ = expired
	return len(stale), nil
}

// CleanupOld menghapus task terminal yang selesai sebelum olderThan.
func (m *Manager) CleanupOld(ctx context.Context, olderThan time.Time) (int, error) {
	cutoff := olderThan.UTC().Format(time.RFC3339)
	res, err := m.db.ExecContext(ctx, `
		DELETE FROM ai_tasks
		WHERE status IN (?, ?, ?, ?) AND COALESCE(finished_at, updated_at) < ?`,
		StatusCompleted, StatusFailed, StatusCancelled, StatusInterrupted, cutoff)
	if err != nil {
		return 0, db.MapError(err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, db.MapError(err)
	}
	return int(n), nil
}

// CancelTask membatalkan task queued/running/waiting_approval.
func (m *Manager) CancelTask(ctx context.Context, projectID, taskID string) (Task, error) {
	projectID = strings.TrimSpace(projectID)
	taskID = strings.TrimSpace(taskID)
	if err := ensureProject(ctx, m.db, projectID); err != nil {
		return Task{}, err
	}
	task, err := m.getTaskRow(ctx, projectID, taskID)
	if err != nil {
		return Task{}, err
	}
	if IsTerminal(task.Status) {
		return Task{}, apperr.Newf(apperr.CodeAITaskState,
			"Task sudah berstatus %s dan tidak dapat dibatalkan.", task.Status).
			WithDetail("status", task.Status)
	}
	m.mu.Lock()
	j := m.jobs[taskID]
	m.mu.Unlock()

	cancelErrPayload := map[string]any{
		"code": apperr.CodeAITaskCancelled, "message": "Task dibatalkan oleh pengguna.",
	}
	cancelSummary := "Task dibatalkan oleh pengguna."
	waitJob := func(j *job) error {
		select {
		case <-j.done:
			return nil
		case <-ctx.Done():
			return apperr.New(apperr.CodeAITaskCancelled, "Menunggu pembatalan task melewati batas waktu.")
		}
	}

	if j != nil {
		started, cancel := j.beginCancel()
		if cancel != nil {
			cancel()
		}
		if started {
			if err := waitJob(j); err != nil {
				return Task{}, err
			}
		} else {
			// Job belum diambil worker: transisi queued → cancelled langsung.
			if _, err := m.transition(ctx, projectID, taskID, StatusCancelled, transitionOpts{
				Details: map[string]any{"reason": "cancel"}, FinalSummary: &cancelSummary, ErrorPayload: cancelErrPayload,
			}); err != nil {
				// Jika ternyata worker sudah memulai (race), tunggu worker selesai.
				if werr := waitJob(j); werr != nil {
					return Task{}, err
				}
			} else {
				j.setResultErr(apperr.New(apperr.CodeAITaskCancelled, cancelSummary))
				m.removeJob(taskID)
				j.finish()
			}
		}
	} else {
		if _, err := m.transition(ctx, projectID, taskID, StatusCancelled, transitionOpts{
			Details: map[string]any{"reason": "cancel"}, FinalSummary: &cancelSummary, ErrorPayload: cancelErrPayload,
		}); err != nil {
			return Task{}, err
		}
	}
	updated, err := m.getTaskRow(ctx, projectID, taskID)
	if err != nil {
		return Task{}, err
	}
	if updated.Status != StatusCancelled {
		return updated, apperr.Newf(apperr.CodeAITaskState,
			"Task sudah berstatus %s sebelum dibatalkan.", updated.Status).WithDetail("status", updated.Status)
	}
	m.auditCancel(ctx, projectID, taskID, task.Status)
	return updated, nil
}

func (m *Manager) auditCancel(ctx context.Context, projectID, taskID, fromStatus string) {
	if err := audit.Log(ctx, m.db, audit.Entry{
		ProjectID: projectID, Action: "ai.task.cancel",
		EntityType: "ai_task", EntityID: taskID,
		Details: map[string]any{"from": fromStatus, "to": StatusCancelled},
	}); err != nil {
		m.logWarn("gagal mencatat audit pembatalan task", "task_id", taskID, "error", err.Error())
	}
}

// --- Queue management helpers ---

func (m *Manager) queueFor(projectID string) *projectQueue {
	m.mu.Lock()
	defer m.mu.Unlock()
	q, ok := m.queues[projectID]
	if !ok {
		q = &projectQueue{}
		m.queues[projectID] = q
	}
	return q
}

func (m *Manager) removeJob(taskID string) {
	m.mu.Lock()
	delete(m.jobs, taskID)
	m.mu.Unlock()
}

// Shutdown menghentikan task aktif (menjadi interrupted) dan menunggu worker
// selesai sebelum database ditutup.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	m.shuttingDown.Store(true)
	jobs := make([]*job, 0, len(m.jobs))
	for _, j := range m.jobs {
		jobs = append(jobs, j)
	}
	m.mu.Unlock()
	for _, j := range jobs {
		j.mu.Lock()
		j.shuttingDown = true
		started := j.started || j.cancel != nil
		cancel := j.cancel
		if !started {
			j.cancelled = true
		}
		j.mu.Unlock()
		if started {
			if cancel != nil {
				cancel()
			}
			continue
		}
		// Job queued yang belum mulai tidak akan pernah dijalankan setelah
		// shutdown: tandai cancelled di DB agar tidak menggantung selamanya.
		summary := "Task dibatalkan karena aplikasi ditutup."
		errPayload := map[string]any{"code": apperr.CodeAITaskCancelled, "message": summary}
		bctx, bcancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, terr := m.transition(bctx, j.task.ProjectID, j.task.ID, StatusCancelled, transitionOpts{
			Details: map[string]any{"reason": "shutdown"}, FinalSummary: &summary, ErrorPayload: errPayload,
		})
		bcancel()
		if terr != nil {
			j.setResultErr(terr)
		} else {
			j.setResultErr(apperr.New(apperr.CodeAITaskCancelled, summary))
		}
		m.removeJob(j.task.ID)
		j.finish()
	}
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("tasks: shutdown timeout: %w", ctx.Err())
	}
}
