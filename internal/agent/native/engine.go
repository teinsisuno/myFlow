package native

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"myflow/internal/agent"
	"myflow/internal/ai"
	"myflow/internal/ai/permissions"
	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/gitx"
)

// Engine adalah Native Coding Agent MyFlow (implementasi ExecutionEngine).
// Semua tool call melewati Permission Engine sebelum eksekusi; aksi L4 /
// di luar allowlist meminta approval pengguna; tidak ada shell bebas.
type Engine struct {
	db     *db.DB
	logger *slog.Logger
	ai     *ai.Service
	perms  *permissions.Engine
	git    *gitx.Service

	mu   sync.Mutex
	runs map[string]*runHandle
}

type runHandle struct {
	cancel    context.CancelFunc
	projectID string
	taskID    string
}

// New membuat Engine Native Agent.
func New(database *db.DB, logger *slog.Logger, aiSvc *ai.Service, perms *permissions.Engine, gitSvc *gitx.Service) *Engine {
	return &Engine{
		db: database, logger: logger, ai: aiSvc, perms: perms, git: gitSvc,
		runs: map[string]*runHandle{},
	}
}

// ID mengembalikan identitas engine.
func (e *Engine) ID() string { return "native" }

// Capabilities melaporkan kemampuan engine secara jujur.
func (e *Engine) Capabilities() agent.Capabilities {
	available := e.ai != nil && e.perms != nil
	reason := ""
	if !available {
		reason = "Native Agent belum dikonfigurasi lengkap."
	}
	return agent.Capabilities{
		EngineID:          "native",
		DisplayName:       "Native Agent",
		Streaming:         false,
		ToolEvents:        true,
		FileChanges:       true,
		Terminal:          true,
		Git:               true,
		Available:         available,
		UnavailableReason: reason,
	}
}

// StartTask memulai eksekusi rencana agent secara asynchronous dan
// mengembalikan TaskHandle (Done menerima hasil akhir).
func (e *Engine) StartTask(ctx context.Context, req agent.TaskRequest) (*agent.TaskHandle, error) {
	if e.ai == nil || e.perms == nil {
		return nil, apperr.New(apperr.CodeAIConfig, "Native Agent belum dikonfigurasi lengkap.")
	}
	req.TaskID = strings.TrimSpace(req.TaskID)
	req.ProjectID = strings.TrimSpace(req.ProjectID)
	if req.TaskID == "" || req.ProjectID == "" {
		return nil, apperr.New(apperr.CodeValInvalid, "TaskID dan ProjectID wajib diisi.")
	}
	if strings.TrimSpace(req.WorkspacePath) == "" {
		return nil, apperr.New(apperr.CodeAgentNoWorkspace, "Folder workspace proyek belum dihubungi.")
	}
	runCtx, cancel := context.WithCancel(ctx)
	rh := &runHandle{cancel: cancel, projectID: req.ProjectID, taskID: req.TaskID}
	e.mu.Lock()
	if old, ok := e.runs[req.TaskID]; ok {
		old.cancel()
	}
	e.runs[req.TaskID] = rh
	e.mu.Unlock()

	done := make(chan agent.TaskOutcome, 1)
	go func() {
		defer cancel()
		defer func() {
			e.mu.Lock()
			if cur, ok := e.runs[req.TaskID]; ok && cur == rh {
				delete(e.runs, req.TaskID)
			}
			e.mu.Unlock()
		}()
		r := &runner{engine: e, req: req, changedSet: map[string]bool{}}
		res, err := r.run(runCtx)
		done <- agent.TaskOutcome{Result: res, Err: err}
		close(done)
	}()
	return &agent.TaskHandle{ID: req.TaskID, Done: done}, nil
}

// CancelTask menghentikan task (proses anak ikut dihentikan lewat process tree).
func (e *Engine) CancelTask(_ context.Context, taskID string) error {
	e.mu.Lock()
	rh, ok := e.runs[strings.TrimSpace(taskID)]
	e.mu.Unlock()
	if !ok {
		return nil
	}
	rh.cancel()
	return nil
}

// Approve meneruskan keputusan approval ke Permission Engine untuk task aktif.
func (e *Engine) Approve(ctx context.Context, taskID, approvalID string, decision agent.Decision) error {
	e.mu.Lock()
	rh, ok := e.runs[strings.TrimSpace(taskID)]
	e.mu.Unlock()
	if !ok {
		return apperr.New(apperr.CodeAITaskNotFound, "Task agent tidak ditemukan atau sudah selesai.")
	}
	if e.perms == nil {
		return apperr.New(apperr.CodePermDenied, "Permission Engine belum diinisialisasi.")
	}
	_, err := e.perms.DecideInProject(ctx, rh.projectID, approvalID, decision.Approved, decision.Note)
	return err
}

// runner adalah state satu eksekusi task agent.
type runner struct {
	engine      *Engine
	req         agent.TaskRequest
	emitMu      sync.Mutex
	changed     []string
	changedSet  map[string]bool
	testResults []map[string]any
	commits     []string
	stepsDone   int
}

func (r *runner) emit(ev agent.Event) error {
	if r.req.Emit == nil {
		return nil
	}
	if ev.Payload == nil {
		ev.Payload = map[string]any{}
	}
	r.emitMu.Lock()
	defer r.emitMu.Unlock()
	return r.req.Emit(ev)
}

func truncateRunes(s string, max int) string { return truncateText(s, max) }

func (r *runner) result() agent.TaskResult {
	return agent.TaskResult{
		ChangedFiles: append([]string{}, r.changed...),
		TestResults:  append([]map[string]any{}, r.testResults...),
	}
}

func (r *runner) buildSummary(goal string, ok bool, failErr error) string {
	goal = truncateText(strings.TrimSpace(goal), 200)
	var b strings.Builder
	if ok {
		fmt.Fprintf(&b, "Agent menyelesaikan %d langkah untuk tujuan: %s.", r.stepsDone, goal)
	} else {
		msg := "tidak diketahui"
		if failErr != nil {
			msg = apperr.From(failErr).Message
		}
		fmt.Fprintf(&b, "Task agent gagal setelah %d langkah: %s.", r.stepsDone, truncateText(msg, 500))
	}
	if len(r.changed) > 0 {
		b.WriteString(" File berubah: " + strings.Join(r.changed, ", ") + ".")
	} else {
		b.WriteString(" Tidak ada file berubah.")
	}
	if len(r.commits) > 0 {
		short := make([]string, 0, len(r.commits))
		for _, h := range r.commits {
			if len(h) > 8 {
				short = append(short, h[:8])
			} else {
				short = append(short, h)
			}
		}
		b.WriteString(" Commit: " + strings.Join(short, ", ") + ".")
	}
	if len(r.testResults) > 0 {
		parts := make([]string, 0, len(r.testResults))
		for _, tr := range r.testResults {
			parts = append(parts, fmt.Sprintf("%v=%v", tr["name"], tr["status"]))
		}
		b.WriteString(" Test: " + strings.Join(parts, ", ") + ".")
	}
	if ok {
		b.WriteString(" Tidak ada masalah tersisa yang dilaporkan.")
	}
	return truncateText(b.String(), 4000)
}

// run menjalankan alur lengkap: rencana → eksekusi berurutan → ringkasan.
func (r *runner) run(ctx context.Context) (agent.TaskResult, error) {
	maxIter := r.maxIterations()
	_ = r.emit(agentEvent("task.log", map[string]any{"message": "Menyusun rencana agent…"}))
	plan, err := r.makePlan(ctx)
	if err != nil {
		msg := apperr.From(err).Message
		return agent.TaskResult{Summary: truncateText("Gagal menyusun rencana agent: "+msg, 4000)}, err
	}
	if len(plan.Steps) > maxIter {
		e := apperr.Newf(apperr.CodeAgentLimit,
			"Rencana agent memiliki %d langkah, melebihi batas iterasi %d.", len(plan.Steps), maxIter).
			WithDetail("steps", len(plan.Steps)).WithDetail("maxIterations", maxIter)
		return agent.TaskResult{Summary: e.Message}, e
	}
	_ = r.emit(agentEvent("task.log", map[string]any{
		"message": fmt.Sprintf("Rencana: %s (%d langkah)", truncateText(plan.Goal, 200), len(plan.Steps)),
	}))
	for i, step := range plan.Steps {
		if ctx.Err() != nil {
			res := r.result()
			res.Summary = r.buildSummary(plan.Goal, false, apperr.New(apperr.CodeAITaskCancelled, "Task AI dibatalkan."))
			return res, apperr.New(apperr.CodeAITaskCancelled, "Task AI dibatalkan.")
		}
		_ = r.emit(agentEvent("task.log", map[string]any{
			"message": fmt.Sprintf("Langkah %d/%d: %s (%s)", i+1, len(plan.Steps), step.Title, step.Tool),
			"step":    i + 1,
		}))
		if serr := r.executeStep(ctx, i+1, step); serr != nil {
			res := r.result()
			res.Summary = r.buildSummary(plan.Goal, false, serr)
			return res, serr
		}
		r.stepsDone++
	}
	res := r.result()
	res.Summary = r.buildSummary(plan.Goal, true, nil)
	return res, nil
}
