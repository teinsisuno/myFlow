package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime/debug"
	"strings"
	"sync"

	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/debugx"
)

type jobRunner func(ctx context.Context, task Task, hooks *taskHooks) (summary string, err error)

type projectQueue struct {
	mu      sync.Mutex
	pending []*job
	running bool
}

type job struct {
	task   Task
	runner jobRunner
	done   chan struct{}

	doneOnce     sync.Once
	mu           sync.Mutex
	cancelled    bool
	started      bool
	shuttingDown bool
	cancel       context.CancelFunc
	resultErr    error
}

func (j *job) finish() {
	j.doneOnce.Do(func() { close(j.done) })
}

func (j *job) markCancelled() {
	_, cancel := j.beginCancel()
	if cancel != nil {
		cancel()
	}
}

// beginCancel menandai job dibatalkan dan melaporkan apakah worker sudah
// memulai eksekusi (started) beserta cancel func bila ada.
func (j *job) beginCancel() (started bool, cancel context.CancelFunc) {
	j.mu.Lock()
	j.cancelled = true
	started = j.started
	cancel = j.cancel
	j.mu.Unlock()
	return started, cancel
}

func (j *job) isCancelled() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.cancelled
}

func (j *job) setCancel(cancel context.CancelFunc) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.cancelled {
		return false
	}
	j.cancel = cancel
	j.started = true
	return true
}

func (j *job) setResultErr(err error) {
	j.mu.Lock()
	j.resultErr = err
	j.mu.Unlock()
}

func (j *job) getResultErr() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.resultErr
}

// submit membuat task queued lalu memasukkannya ke antrian proyek (FIFO,
// maksimal satu task running per proyek).
func (m *Manager) submit(ctx context.Context, input CreateInput, runner jobRunner) (*job, Task, error) {
	if m.shuttingDown.Load() {
		return nil, Task{}, apperr.New(apperr.CodeAITaskState, "Aplikasi sedang ditutup.")
	}
	task, err := m.createTask(ctx, input)
	if err != nil {
		return nil, Task{}, err
	}
	j := &job{task: task, runner: runner, done: make(chan struct{})}

	// Seluruh keputusan mulai-worker + wg.Add berada di bawah m.mu yang sama
	// dengan Shutdown, sehingga tidak ada Add yang berbarengan dengan Wait.
	m.mu.Lock()
	if m.shuttingDown.Load() {
		m.mu.Unlock()
		summary := "Task dibatalkan karena aplikasi ditutup."
		errPayload := map[string]any{"code": apperr.CodeAITaskCancelled, "message": summary}
		_, _ = m.transition(context.Background(), task.ProjectID, task.ID, StatusCancelled,
			transitionOpts{Details: map[string]any{"reason": "shutdown"}, FinalSummary: &summary, ErrorPayload: errPayload})
		j.setResultErr(apperr.New(apperr.CodeAITaskCancelled, summary))
		j.finish()
		return nil, Task{}, apperr.New(apperr.CodeAITaskState, "Aplikasi sedang ditutup.")
	}
	q, ok := m.queues[task.ProjectID]
	if !ok {
		q = &projectQueue{}
		m.queues[task.ProjectID] = q
	}
	m.jobs[task.ID] = j
	q.mu.Lock()
	q.pending = append(q.pending, j)
	start := !q.running
	if start {
		q.running = true
		m.wg.Add(1)
	}
	q.mu.Unlock()
	m.mu.Unlock()
	if start {
		go m.worker(task.ProjectID, q)
	}
	return j, task, nil
}

// worker adalah satu-satunya goroutine pelaksana task untuk satu proyek,
// sehingga maksimal satu task running per proyek tercapai secara alami.
func (m *Manager) worker(projectID string, q *projectQueue) {
	defer m.wg.Done()
	for {
		if m.shuttingDown.Load() {
			q.mu.Lock()
			q.running = false
			q.mu.Unlock()
			return
		}
		q.mu.Lock()
		if len(q.pending) == 0 {
			q.running = false
			q.mu.Unlock()
			return
		}
		j := q.pending[0]
		q.pending = q.pending[1:]
		q.mu.Unlock()
		if j.isCancelled() {
			m.removeJob(j.task.ID)
			j.finish()
			continue
		}
		m.runJob(projectID, j)
	}
}

type runOutcome struct {
	summary  string
	err      error
	panicked bool
	panicVal any
	stack    []byte
}

func runSafely(ctx context.Context, runner jobRunner, task Task, hooks *taskHooks) (out runOutcome) {
	defer func() {
		if r := recover(); r != nil {
			out = runOutcome{
				err:      fmt.Errorf("panic: %v", r),
				panicked: true,
				panicVal: r,
				stack:    debug.Stack(),
			}
		}
	}()
	summary, err := runner(ctx, task, hooks)
	return runOutcome{summary: summary, err: err}
}

func (m *Manager) runJob(projectID string, j *job) {
	defer j.finish()
	defer m.removeJob(j.task.ID)
	if j.isCancelled() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	if !j.setCancel(cancel) {
		cancel()
		return
	}
	defer cancel()

	if _, err := m.transition(context.Background(), projectID, j.task.ID, StatusRunning,
		transitionOpts{Details: map[string]any{"reason": "worker"}}); err != nil {
		j.setResultErr(err)
		return
	}
	hooks := &taskHooks{m: m, projectID: projectID, taskID: j.task.ID}
	outcome := runSafely(ctx, j.runner, j.task, hooks)

	j.mu.Lock()
	shutting := j.shuttingDown
	j.mu.Unlock()

	if ctx.Err() != nil {
		if shutting || m.shuttingDown.Load() {
			summary := "Task terhenti karena aplikasi ditutup."
			errPayload := map[string]any{
				"code":    "MF-AI-TASK_INTERRUPTED",
				"message": summary,
			}
			j.setResultErr(apperr.New(apperr.CodeAITaskState, summary))
			if _, err := m.transition(context.Background(), projectID, j.task.ID, StatusInterrupted,
				transitionOpts{Details: map[string]any{"reason": "shutdown"}, FinalSummary: &summary, ErrorPayload: errPayload}); err != nil {
				m.logWarn("gagal menandai task interrupted", "task_id", j.task.ID, "error", err.Error())
			}
			return
		}
		summary := "Task dibatalkan oleh pengguna."
		errPayload := map[string]any{
			"code":    apperr.CodeAITaskCancelled,
			"message": summary,
		}
		j.setResultErr(apperr.New(apperr.CodeAITaskCancelled, summary))
		if _, err := m.transition(context.Background(), projectID, j.task.ID, StatusCancelled,
			transitionOpts{Details: map[string]any{"reason": "cancel"}, FinalSummary: &summary, ErrorPayload: errPayload}); err != nil {
			m.logWarn("gagal menandai task dibatalkan", "task_id", j.task.ID, "error", err.Error())
		}
		return
	}
	if outcome.panicked {
		j.setResultErr(m.handlePanic(projectID, j.task, outcome))
		return
	}
	if outcome.err != nil {
		ae := apperr.From(outcome.err)
		payload := map[string]any{"code": ae.Code, "message": ae.Message}
		summary := strings.TrimSpace(outcome.summary)
		if summary == "" {
			summary = "Task gagal: " + ae.Message
		}
		if _, err := m.transition(context.Background(), projectID, j.task.ID, StatusFailed,
			transitionOpts{Details: map[string]any{"reason": "error"}, FinalSummary: &summary, ErrorPayload: payload}); err != nil {
			m.logWarn("gagal menandai task failed", "task_id", j.task.ID, "error", err.Error())
		}
		j.setResultErr(ae)
		m.logWarn("task AI gagal", "task_id", j.task.ID, "code", ae.Code, "message", ae.Message)
		return
	}
	summary := strings.TrimSpace(outcome.summary)
	if summary == "" {
		summary = "Task selesai."
	}
	if _, err := m.transition(context.Background(), projectID, j.task.ID, StatusCompleted,
		transitionOpts{Details: map[string]any{"reason": "done"}, FinalSummary: &summary}); err != nil {
		m.logWarn("gagal menandai task completed", "task_id", j.task.ID, "error", err.Error())
		j.setResultErr(apperr.From(err))
	}
}

func (m *Manager) handlePanic(projectID string, task Task, out runOutcome) error {
	corr := apperr.NewCorrelationID()
	msg := fmt.Sprintf("Task AI panic (%s): %v", task.TaskType, out.panicVal)
	if m.logger != nil {
		m.logger.Error("panic di goroutine task",
			"task_id", task.ID, "project_id", projectID, "correlation_id", corr,
			"panic", fmt.Sprint(out.panicVal), "stack", string(out.stack))
	}
	if m.debug != nil {
		meta, _ := json.Marshal(map[string]any{
			"task_id": task.ID, "task_type": task.TaskType,
			"correlation_id": corr, "panic": fmt.Sprint(out.panicVal),
		})
		input := debugx.ErrorInput{
			TaskID:     task.ID,
			Severity:   debugx.SeverityError,
			Source:     debugx.SourceAI,
			Message:    truncateRunes(msg, 3900),
			StackTrace: truncateRunes(string(out.stack), 19900),
			MetaJSON:   string(meta),
		}
		if _, err := m.debug.SaveError(context.Background(), projectID, input); err != nil {
			m.logWarn("gagal menyimpan panic task ke debug_logs", "task_id", task.ID, "error", err.Error())
		}
	}
	summary := "Task gagal karena panic internal."
	errPayload := map[string]any{
		"code":           apperr.CodeAITaskPanic,
		"message":        summary,
		"correlation_id": corr,
	}
	if _, err := m.transition(context.Background(), projectID, task.ID, StatusFailed,
		transitionOpts{Details: map[string]any{"reason": "panic", "correlation_id": corr}, FinalSummary: &summary, ErrorPayload: errPayload}); err != nil {
		m.logWarn("gagal menandai task panic failed", "task_id", task.ID, "error", err.Error())
	}
	return apperr.New(apperr.CodeAITaskPanic, summary).WithCorrelation(corr)
}

// taskHooks memberi runner akses tercatat ke event & field task.
type taskHooks struct {
	m         *Manager
	projectID string
	taskID    string
}

// Event menambahkan event aktivitas task (mis. task.log, tool.activity, usage).
func (h *taskHooks) Event(ctx context.Context, eventType string, payload map[string]any) error {
	_, err := h.m.appendEvent(ctx, h.projectID, h.taskID, eventType, payload)
	return err
}

// SetContext menyimpan hash/JSON konteks & ringkasan input task.
func (h *taskHooks) SetContext(ctx context.Context, contextHash, contextJSON, inputSummary string) error {
	contextHash = strings.TrimSpace(contextHash)
	contextJSON = strings.TrimSpace(contextJSON)
	inputSummary = truncateRunes(strings.TrimSpace(inputSummary), maxInputSummaryLen)
	if len(contextJSON) > maxContextJSONLen || (contextJSON != "" && !json.Valid([]byte(contextJSON))) {
		return errInvalid("contextJson", "Konteks task harus berupa JSON valid (maks 2 MiB).")
	}
	res, err := h.m.db.ExecContext(ctx, `
		UPDATE ai_tasks SET context_hash = ?, context_json = ?, input_summary = ?, updated_at = ?
		WHERE id = ? AND project_id = ?`,
		contextHash, contextJSON, inputSummary, db.NowUTC(), h.taskID, h.projectID)
	if err != nil {
		return db.MapError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New(apperr.CodeAITaskNotFound, "Task AI tidak ditemukan.")
	}
	_, err = h.m.appendEvent(ctx, h.projectID, h.taskID, "task.context", map[string]any{
		"context_hash":  contextHash,
		"input_summary": inputSummary,
	})
	return err
}

// SetChangedFiles mencatat daftar file berubah task.
func (h *taskHooks) SetChangedFiles(ctx context.Context, files []string) error {
	if files == nil {
		files = []string{}
	}
	raw, err := json.Marshal(files)
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Daftar file tidak dapat di-encode.", err)
	}
	res, err := h.m.db.ExecContext(ctx, `
		UPDATE ai_tasks SET changed_files_json = ?, updated_at = ? WHERE id = ? AND project_id = ?`,
		string(raw), db.NowUTC(), h.taskID, h.projectID)
	if err != nil {
		return db.MapError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New(apperr.CodeAITaskNotFound, "Task AI tidak ditemukan.")
	}
	_, err = h.m.appendEvent(ctx, h.projectID, h.taskID, "file.change", map[string]any{"files": files})
	return err
}

// AppendCommand menambahkan satu entri riwayat perintah task.
func (h *taskHooks) AppendCommand(ctx context.Context, entry map[string]any) error {
	if entry == nil {
		return errInvalid("command", "Entri perintah wajib berupa objek.")
	}
	var raw string
	err := h.m.db.QueryRowContext(ctx,
		`SELECT command_history_json FROM ai_tasks WHERE id = ? AND project_id = ?`,
		h.taskID, h.projectID).Scan(&raw)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return apperr.New(apperr.CodeAITaskNotFound, "Task AI tidak ditemukan.")
		}
		return db.MapError(err)
	}
	var history []map[string]any
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &history)
	}
	history = append(history, entry)
	encoded, err := json.Marshal(history)
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Riwayat perintah tidak dapat di-encode.", err)
	}
	if _, err := h.m.db.ExecContext(ctx, `
		UPDATE ai_tasks SET command_history_json = ?, updated_at = ? WHERE id = ? AND project_id = ?`,
		string(encoded), db.NowUTC(), h.taskID, h.projectID); err != nil {
		return db.MapError(err)
	}
	_, err = h.m.appendEvent(ctx, h.projectID, h.taskID, "tool.activity", entry)
	return err
}

// UpdateChangedFiles memperbarui daftar file berubah task tanpa event tambahan
// (dipakai koordinator agent yang mengirim event file.change kaya diff).
func (h *taskHooks) UpdateChangedFiles(ctx context.Context, files []string) error {
	if files == nil {
		files = []string{}
	}
	raw, err := json.Marshal(files)
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Daftar file tidak dapat di-encode.", err)
	}
	res, err := h.m.db.ExecContext(ctx, `
		UPDATE ai_tasks SET changed_files_json = ?, updated_at = ? WHERE id = ? AND project_id = ?`,
		string(raw), db.NowUTC(), h.taskID, h.projectID)
	if err != nil {
		return db.MapError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New(apperr.CodeAITaskNotFound, "Task AI tidak ditemukan.")
	}
	return nil
}

// SetTestResults menyimpan hasil test task dan menambah event test.result.
func (h *taskHooks) SetTestResults(ctx context.Context, results []map[string]any) error {
	if results == nil {
		results = []map[string]any{}
	}
	raw, err := json.Marshal(results)
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Hasil test tidak dapat di-encode.", err)
	}
	res, err := h.m.db.ExecContext(ctx, `
		UPDATE ai_tasks SET test_results_json = ?, updated_at = ? WHERE id = ? AND project_id = ?`,
		string(raw), db.NowUTC(), h.taskID, h.projectID)
	if err != nil {
		return db.MapError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return apperr.New(apperr.CodeAITaskNotFound, "Task AI tidak ditemukan.")
	}
	_, err = h.m.appendEvent(ctx, h.projectID, h.taskID, "test.result", map[string]any{"results": results})
	return err
}

// setStatusIfNeeded bertransisi ke status target bila belum berada di sana.
func (h *taskHooks) setStatusIfNeeded(ctx context.Context, target, reason string) error {
	var status string
	err := h.m.db.QueryRowContext(ctx,
		`SELECT status FROM ai_tasks WHERE id = ? AND project_id = ?`, h.taskID, h.projectID).Scan(&status)
	if err != nil {
		return db.MapError(err)
	}
	if status == target {
		return nil
	}
	if IsTerminal(status) {
		return apperr.Newf(apperr.CodeAITaskState, "Task sudah berstatus %s.", status).WithDetail("status", status)
	}
	_, err = h.m.transition(ctx, h.projectID, h.taskID, target, transitionOpts{
		Details: map[string]any{"reason": reason},
	})
	return err
}

// SetWaitingApproval menandai task menunggu approval pengguna
// (running → waiting_approval).
func (h *taskHooks) SetWaitingApproval(ctx context.Context) error {
	return h.setStatusIfNeeded(ctx, StatusWaitingApproval, "approval")
}

// SetRunning melanjutkan task setelah approval selesai
// (waiting_approval → running).
func (h *taskHooks) SetRunning(ctx context.Context) error {
	return h.setStatusIfNeeded(ctx, StatusRunning, "approval_resolved")
}
