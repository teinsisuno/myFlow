package tasks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
)

// TaskTypeExternal menandai task yang dibuat untuk integrasi/agent eksternal
// (mis. OpenCode lewat MCP). Hanya task jenis ini yang statusnya boleh diubah
// dari luar melalui MCP — PRD §10.1, sesi 17.
const TaskTypeExternal = "external_agent"

// EngineExternal adalah nilai ai_tasks.engine untuk task integrasi eksternal
// (CHECK constraint DB hanya mengizinkan native|opencode|assistant).
const EngineExternal = EngineOpenCode

// Batas laporan perubahan dari agent eksternal.
const (
	maxReportFiles      = 200
	maxReportPathLen    = 300
	maxReportResults    = 100
	maxReportResultsRaw = 128 * 1024
)

// ChangeReport adalah laporan perubahan yang dikirim agent eksternal untuk
// sebuah task (myflow.submit_change_report).
type ChangeReport struct {
	Summary      string           `json:"summary"`
	ChangedFiles []string         `json:"changedFiles"`
	TestResults  []map[string]any `json:"testResults"`
}

// externalTransitions adalah transisi status yang diizinkan dari luar. Lebih
// sempit dari state machine internal: task eksternal tidak dapat kembali ke
// queued/interrupted dan completed selalu membutuhkan laporan perubahan.
var externalTransitions = map[string]map[string]bool{
	StatusQueued:          {StatusRunning: true, StatusCancelled: true},
	StatusRunning:         {StatusWaitingApproval: true, StatusCompleted: true, StatusFailed: true, StatusCancelled: true},
	StatusWaitingApproval: {StatusRunning: true, StatusFailed: true, StatusCancelled: true},
}

// CreateExternalTask membuat task queued untuk agent eksternal (integrasi MCP).
func (m *Manager) CreateExternalTask(ctx context.Context, projectID, instruction, agentID string) (Task, error) {
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		agentID = "external"
	}
	return m.createTask(ctx, CreateInput{
		ProjectID:       projectID,
		AgentID:         agentID,
		Engine:          EngineExternal,
		TaskType:        TaskTypeExternal,
		Instruction:     instruction,
		PermissionLevel: 1,
	})
}

// SubmitChangeReport menyimpan laporan perubahan (ringkasan, file berubah,
// hasil test) ke task eksternal dan mencatat event `change_report`.
func (m *Manager) SubmitChangeReport(ctx context.Context, projectID, taskID string, report ChangeReport) (Task, error) {
	projectID = strings.TrimSpace(projectID)
	taskID = strings.TrimSpace(taskID)
	if err := ensureProject(ctx, m.db, projectID); err != nil {
		return Task{}, err
	}
	task, err := m.getTaskRow(ctx, projectID, taskID)
	if err != nil {
		return Task{}, err
	}
	if task.TaskType != TaskTypeExternal {
		return Task{}, apperr.New(apperr.CodeMCPForbidden,
			"Laporan perubahan hanya diterima untuk task integrasi/eksternal.").WithDetail("task_type", task.TaskType)
	}
	if IsTerminal(task.Status) {
		return Task{}, apperr.Newf(apperr.CodeAITaskState,
			"Task sudah berstatus %s dan tidak dapat menerima laporan baru.", task.Status).
			WithDetail("status", task.Status)
	}
	clean, err := normalizeChangeReport(report)
	if err != nil {
		return Task{}, err
	}
	changedRaw, err := json.Marshal(clean.ChangedFiles)
	if err != nil {
		return Task{}, apperr.Wrap(apperr.CodeAppInternal, "Daftar file berubah tidak dapat di-encode.", err)
	}
	resultsRaw, err := json.Marshal(clean.TestResults)
	if err != nil {
		return Task{}, apperr.Wrap(apperr.CodeAppInternal, "Hasil test tidak dapat di-encode.", err)
	}
	summary := truncateRunes(clean.Summary, maxFinalSummaryLen)
	now := db.NowUTC()

	tx, err := m.db.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()

	var status string
	if err := tx.QueryRowContext(ctx,
		`SELECT status FROM ai_tasks WHERE id = ? AND project_id = ?`, taskID, projectID).Scan(&status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Task{}, apperr.New(apperr.CodeAITaskNotFound, "Task AI tidak ditemukan.")
		}
		return Task{}, db.MapError(err)
	}
	if IsTerminal(status) {
		return Task{}, apperr.Newf(apperr.CodeAITaskState,
			"Task sudah berstatus %s dan tidak dapat menerima laporan baru.", status).WithDetail("status", status)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE ai_tasks SET changed_files_json = ?, test_results_json = ?, final_summary = ?, updated_at = ?
		WHERE id = ? AND project_id = ?`,
		string(changedRaw), string(resultsRaw), summary, now, taskID, projectID); err != nil {
		return Task{}, db.MapError(err)
	}
	ev, err := insertTaskEvent(ctx, tx, projectID, taskID, "change_report", map[string]any{
		"summary":       summary,
		"changed_files": clean.ChangedFiles,
		"test_results":  clean.TestResults,
	}, now)
	if err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, db.MapError(err)
	}
	m.emitEvent("task:update", ev)
	return m.getTaskRow(ctx, projectID, taskID)
}

// UpdateExternalTaskStatus mengubah status task integrasi/eksternal sesuai
// transisi yang diizinkan dari luar. Status completed ditolak
// (MF-MCP-REPORT_REQUIRED) bila belum ada laporan perubahan yang tersimpan.
func (m *Manager) UpdateExternalTaskStatus(ctx context.Context, projectID, taskID, to, summary, actor string) (Task, error) {
	projectID = strings.TrimSpace(projectID)
	taskID = strings.TrimSpace(taskID)
	to = strings.ToLower(strings.TrimSpace(to))
	if err := ensureProject(ctx, m.db, projectID); err != nil {
		return Task{}, err
	}
	task, err := m.getTaskRow(ctx, projectID, taskID)
	if err != nil {
		return Task{}, err
	}
	if task.TaskType != TaskTypeExternal {
		return Task{}, apperr.New(apperr.CodeMCPForbidden,
			"Status hanya dapat diubah dari luar untuk task integrasi/eksternal.").
			WithDetail("task_type", task.TaskType)
	}
	if !ValidStatus(to) {
		return Task{}, errInvalid("status", "Status task tidak dikenal.")
	}
	allowed := externalTransitions[task.Status]
	if !allowed[to] {
		return Task{}, apperr.Newf(apperr.CodeAITaskState,
			"Transisi status dari luar tidak diizinkan: %s → %s.", task.Status, to).
			WithDetail("from", task.Status).WithDetail("to", to)
	}

	finalSummary := strings.TrimSpace(summary)
	if to == StatusCompleted {
		hasReport, err := m.hasChangeReport(ctx, projectID, taskID)
		if err != nil {
			return Task{}, err
		}
		if !hasReport {
			return Task{}, apperr.New(apperr.CodeMCPReportRequired,
				"Task tidak dapat ditandai completed tanpa laporan perubahan (myflow.submit_change_report).")
		}
		if finalSummary == "" {
			finalSummary = task.FinalSummary
		}
		if strings.TrimSpace(finalSummary) == "" {
			return Task{}, errInvalid("summary", "Ringkasan wajib diisi untuk menyelesaikan task.")
		}
	}
	if utf8.RuneCountInString(finalSummary) > maxFinalSummaryLen {
		finalSummary = truncateRunes(finalSummary, maxFinalSummaryLen)
	}

	opts := transitionOpts{Details: map[string]any{"reason": "external", "actor": strings.TrimSpace(actor)}}
	if finalSummary != "" {
		opts.FinalSummary = &finalSummary
	}
	if to == StatusFailed {
		msg := finalSummary
		if msg == "" {
			msg = "Task dilaporkan gagal oleh agent eksternal."
		}
		opts.ErrorPayload = map[string]any{"code": "MF-MCP-EXTERNAL_FAILED", "message": msg}
	}
	if _, err := m.transition(ctx, projectID, taskID, to, opts); err != nil {
		return Task{}, err
	}
	if err := audit.Log(ctx, m.db, audit.Entry{
		ProjectID: projectID, Actor: actor, Action: "ai.task.status",
		EntityType: "ai_task", EntityID: taskID,
		Details: map[string]any{"from": task.Status, "to": to, "source": "external"},
	}); err != nil {
		m.logWarn("gagal mencatat audit status task eksternal", "task_id", taskID, "error", err.Error())
	}
	return m.getTaskRow(ctx, projectID, taskID)
}

func (m *Manager) hasChangeReport(ctx context.Context, projectID, taskID string) (bool, error) {
	var one int
	err := m.db.QueryRowContext(ctx, `
		SELECT 1 FROM ai_task_events
		WHERE project_id = ? AND task_id = ? AND type = 'change_report' LIMIT 1`,
		projectID, taskID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, db.MapError(err)
	}
	return true, nil
}

func normalizeChangeReport(report ChangeReport) (ChangeReport, error) {
	out := ChangeReport{}
	out.Summary = strings.TrimSpace(report.Summary)
	if out.Summary == "" {
		return ChangeReport{}, errInvalid("summary", "Ringkasan laporan wajib diisi.")
	}
	if utf8.RuneCountInString(out.Summary) > maxFinalSummaryLen {
		return ChangeReport{}, errInvalid("summary", "Ringkasan laporan terlalu panjang (maks 4000 karakter).")
	}
	files := report.ChangedFiles
	if files == nil {
		files = []string{}
	}
	if len(files) > maxReportFiles {
		return ChangeReport{}, errInvalid("changed_files", "Daftar file berubah terlalu banyak (maks 200).")
	}
	out.ChangedFiles = make([]string, 0, len(files))
	seen := map[string]bool{}
	for _, raw := range files {
		path := strings.TrimSpace(raw)
		if path == "" {
			return ChangeReport{}, errInvalid("changed_files", "Path file berubah tidak boleh kosong.")
		}
		if utf8.RuneCountInString(path) > maxReportPathLen {
			return ChangeReport{}, errInvalid("changed_files", "Path file berubah terlalu panjang (maks 300 karakter).")
		}
		for _, r := range path {
			if r < 0x20 || r == 0x7f {
				return ChangeReport{}, errInvalid("changed_files", "Path file berubah memuat karakter kontrol.")
			}
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		out.ChangedFiles = append(out.ChangedFiles, path)
	}
	results := report.TestResults
	if results == nil {
		results = []map[string]any{}
	}
	if len(results) > maxReportResults {
		return ChangeReport{}, errInvalid("test_results", "Hasil test terlalu banyak (maks 100).")
	}
	if raw, err := json.Marshal(results); err == nil && len(raw) > maxReportResultsRaw {
		return ChangeReport{}, errInvalid("test_results", "Hasil test terlalu besar (maks 128 KiB).")
	}
	out.TestResults = results
	return out, nil
}
