package tasks

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"myflow/internal/ai"
	aicontext "myflow/internal/ai/context"
	"myflow/internal/ai/permissions"
	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
	"myflow/internal/debugx"
)

func newTestManager(t *testing.T) (*Manager, *db.DB, string, *permissions.Engine, *ai.Service) {
	t.Helper()
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	projectID := "proj-tasks"
	if _, err := d.ExecContext(context.Background(),
		`INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES (?, 'Proyek Task', '', 'active', ?, ?)`,
		projectID, now, now); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	compiler := aicontext.New(d, nil)
	aiSvc := ai.New(d, nil)
	perms := permissions.New(d, nil)
	mgr := New(d, nil, compiler, aiSvc)
	mgr.SetPermissions(perms)
	return mgr, d, projectID, perms, aiSvc
}

func requireCode(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error nil, want %s", want)
	}
	ae := apperr.From(err)
	if ae.Code != want {
		t.Fatalf("code = %q, want %q (message: %q)", ae.Code, want, ae.Message)
	}
}

func createInput(projectID, taskType, instruction string) CreateInput {
	return CreateInput{ProjectID: projectID, TaskType: taskType, Instruction: instruction}
}

func TestCanTransitionMatrix(t *testing.T) {
	legal := [][2]string{
		{StatusQueued, StatusRunning},
		{StatusQueued, StatusCancelled},
		{StatusRunning, StatusWaitingApproval},
		{StatusRunning, StatusCompleted},
		{StatusRunning, StatusFailed},
		{StatusRunning, StatusCancelled},
		{StatusRunning, StatusInterrupted},
		{StatusWaitingApproval, StatusRunning},
		{StatusWaitingApproval, StatusFailed},
		{StatusWaitingApproval, StatusCancelled},
		{StatusWaitingApproval, StatusInterrupted},
	}
	for _, tr := range legal {
		if !CanTransition(tr[0], tr[1]) {
			t.Errorf("CanTransition(%s → %s) = false, want true", tr[0], tr[1])
		}
	}
	illegal := [][2]string{
		{StatusQueued, StatusCompleted},
		{StatusQueued, StatusFailed},
		{StatusQueued, StatusWaitingApproval},
		{StatusQueued, StatusInterrupted},
		{StatusRunning, StatusQueued},
		{StatusWaitingApproval, StatusCompleted},
		{StatusWaitingApproval, StatusQueued},
		{StatusCompleted, StatusRunning},
		{StatusCompleted, StatusCancelled},
		{StatusFailed, StatusRunning},
		{StatusCancelled, StatusRunning},
		{StatusInterrupted, StatusRunning},
		{"", StatusRunning},
		{StatusRunning, ""},
		{StatusRunning, "selesai"},
	}
	for _, tr := range illegal {
		if CanTransition(tr[0], tr[1]) {
			t.Errorf("CanTransition(%s → %s) = true, want false", tr[0], tr[1])
		}
	}
	for _, st := range []string{StatusQueued, StatusRunning, StatusWaitingApproval, StatusCompleted, StatusFailed, StatusCancelled, StatusInterrupted} {
		if !ValidStatus(st) {
			t.Errorf("ValidStatus(%s) = false", st)
		}
	}
	if ValidStatus("aneh") {
		t.Error("ValidStatus(aneh) harus false")
	}
	for _, st := range []string{StatusCompleted, StatusFailed, StatusCancelled, StatusInterrupted} {
		if !IsTerminal(st) {
			t.Errorf("IsTerminal(%s) = false", st)
		}
	}
	for _, st := range []string{StatusQueued, StatusRunning, StatusWaitingApproval} {
		if IsTerminal(st) {
			t.Errorf("IsTerminal(%s) = true", st)
		}
	}
}

func TestCreateTaskValidationAndInitialEvent(t *testing.T) {
	mgr, d, projectID, _, _ := newTestManager(t)
	ctx := context.Background()

	bad := []CreateInput{
		{ProjectID: projectID, TaskType: "", Instruction: "x"},
		{ProjectID: projectID, TaskType: "t", Instruction: "  "},
		{ProjectID: projectID, TaskType: "t", Instruction: "x", Engine: "mesin"},
		{ProjectID: projectID, TaskType: "t", Instruction: "x", PermissionLevel: 5},
		{ProjectID: projectID, TaskType: "t", Instruction: "x", ContextJSON: "{bukan json"},
		{ProjectID: "tidak-ada", TaskType: "t", Instruction: "x"},
	}
	for i, in := range bad {
		if _, err := mgr.createTask(ctx, in); err == nil {
			t.Errorf("kasus %d harus ditolak: %+v", i, in)
		}
	}

	var emitted []string
	var mu sync.Mutex
	mgr.SetEmitter(func(event string, _ ...any) {
		mu.Lock()
		emitted = append(emitted, event)
		mu.Unlock()
	})

	task, err := mgr.createTask(ctx, createInput(projectID, "modify_ui", "Perbaiki tombol"))
	if err != nil {
		t.Fatalf("createTask: %v", err)
	}
	if task.Status != StatusQueued || task.Engine != EngineNative || task.AgentID != EngineNative ||
		task.PermissionLevel != 1 || task.TaskType != "modify_ui" || task.Instruction != "Perbaiki tombol" {
		t.Errorf("task = %+v", task)
	}
	if task.StartedAt != "" || task.FinishedAt != "" || task.ChangedFiles == nil || task.CommandHistory == nil || task.TestResults == nil {
		t.Errorf("field awal task = %+v", task)
	}
	detail, err := mgr.GetTask(ctx, projectID, task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if len(detail.Events) != 1 || detail.Events[0].Seq != 1 || detail.Events[0].Type != "task.status" {
		t.Fatalf("events awal = %+v", detail.Events)
	}
	if detail.Events[0].Payload["to"] != StatusQueued {
		t.Errorf("payload awal = %+v", detail.Events[0].Payload)
	}
	mu.Lock()
	gotEmit := append([]string{}, emitted...)
	mu.Unlock()
	if len(gotEmit) != 1 || gotEmit[0] != "task:update" {
		t.Errorf("emitted = %v, want [task:update]", gotEmit)
	}
	var auditN int
	_ = d.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE project_id = ? AND action = 'ai.task.create'`, projectID).Scan(&auditN)
	if auditN != 1 {
		t.Errorf("audit ai.task.create = %d, want 1", auditN)
	}
}

func TestTransitionIllegalRejectedAndLegalFlow(t *testing.T) {
	mgr, _, projectID, _, _ := newTestManager(t)
	ctx := context.Background()
	task, err := mgr.createTask(ctx, createInput(projectID, "modify_ui", "Kerjakan"))
	if err != nil {
		t.Fatalf("createTask: %v", err)
	}
	if _, err := mgr.transition(ctx, projectID, task.ID, StatusCompleted, transitionOpts{}); err == nil {
		t.Fatal("queued → completed harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAITaskState)
	}
	cur, _ := mgr.getTaskRow(ctx, projectID, task.ID)
	if cur.Status != StatusQueued {
		t.Errorf("status berubah setelah transisi ilegal: %s", cur.Status)
	}
	if _, err := mgr.transition(ctx, "proj-lain", task.ID, StatusRunning, transitionOpts{}); err == nil {
		t.Fatal("proyek salah harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAITaskNotFound)
	}

	if _, err := mgr.transition(ctx, projectID, task.ID, StatusRunning, transitionOpts{}); err != nil {
		t.Fatalf("queued → running: %v", err)
	}
	cur, _ = mgr.getTaskRow(ctx, projectID, task.ID)
	if cur.StartedAt == "" {
		t.Error("started_at harus terisi saat running")
	}
	if _, err := mgr.transition(ctx, projectID, task.ID, StatusWaitingApproval, transitionOpts{}); err != nil {
		t.Fatalf("running → waiting_approval: %v", err)
	}
	if _, err := mgr.transition(ctx, projectID, task.ID, StatusCompleted, transitionOpts{}); err == nil {
		t.Fatal("waiting_approval → completed harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAITaskState)
	}
	if _, err := mgr.transition(ctx, projectID, task.ID, StatusRunning, transitionOpts{}); err != nil {
		t.Fatalf("waiting_approval → running: %v", err)
	}
	summary := "Selesai dengan baik."
	ev, err := mgr.transition(ctx, projectID, task.ID, StatusCompleted, transitionOpts{
		Details: map[string]any{"reason": "test"}, FinalSummary: &summary,
	})
	if err != nil {
		t.Fatalf("running → completed: %v", err)
	}
	if ev.Seq != 5 || ev.Payload["from"] != StatusRunning || ev.Payload["to"] != StatusCompleted || ev.Payload["summary"] != summary {
		t.Errorf("event completed = %+v", ev)
	}
	detail, err := mgr.GetTask(ctx, projectID, task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if detail.Task.Status != StatusCompleted || detail.Task.FinishedAt == "" || detail.Task.FinalSummary != summary {
		t.Errorf("task final = %+v", detail.Task)
	}
	if len(detail.Events) != 5 {
		t.Errorf("jumlah events = %d, want 5", len(detail.Events))
	}
	for i, e := range detail.Events {
		if e.Seq != i+1 {
			t.Errorf("seq events[%d] = %d, want %d", i, e.Seq, i+1)
		}
	}
	// Terminal tidak dapat bertransisi lagi.
	if _, err := mgr.transition(ctx, projectID, task.ID, StatusFailed, transitionOpts{}); err == nil {
		t.Fatal("completed → failed harus ditolak")
	}
}

func TestQueueOneRunningPerProjectFIFOAndParallelProjects(t *testing.T) {
	mgr, _, projectID, _, _ := newTestManager(t)
	ctx := context.Background()
	now := db.NowUTC()
	if _, err := mgr.db.ExecContext(ctx,
		`INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES ('proj-b', 'B', '', 'active', ?, ?)`, now, now); err != nil {
		t.Fatalf("seed project B: %v", err)
	}

	gate := make(chan struct{})
	started := make(chan string, 16)
	var mu sync.Mutex
	order := map[string][]string{}
	active := map[string]int{}
	maxActive := map[string]int{}
	var finished atomic.Int32
	runner := func(runCtx context.Context, task Task, hooks *taskHooks) (string, error) {
		mu.Lock()
		order[task.ProjectID] = append(order[task.ProjectID], task.Instruction)
		active[task.ProjectID]++
		if active[task.ProjectID] > maxActive[task.ProjectID] {
			maxActive[task.ProjectID] = active[task.ProjectID]
		}
		mu.Unlock()
		started <- task.ProjectID + ":" + task.Instruction
		if task.Instruction == "a1" {
			select {
			case <-gate:
			case <-runCtx.Done():
				mu.Lock()
				active[task.ProjectID]--
				mu.Unlock()
				return "", runCtx.Err()
			}
		}
		time.Sleep(10 * time.Millisecond)
		mu.Lock()
		active[task.ProjectID]--
		mu.Unlock()
		finished.Add(1)
		return "ok " + task.Instruction, nil
	}

	jobs := make([]*job, 0, 4)
	for _, in := range []CreateInput{
		createInput(projectID, "a1", "a1"),
		createInput(projectID, "a2", "a2"),
		createInput(projectID, "a3", "a3"),
		createInput("proj-b", "b1", "b1"),
	} {
		j, _, err := mgr.submit(ctx, in, runner)
		if err != nil {
			t.Fatalf("submit %s: %v", in.TaskType, err)
		}
		jobs = append(jobs, j)
	}
	// Tunggu a1 dan b1 mulai; b1 harus jalan paralel di proyek lain.
	seen := map[string]bool{}
	for len(seen) < 2 {
		select {
		case s := <-started:
			seen[s] = true
		case <-time.After(2 * time.Second):
			t.Fatalf("timeout menunggu start: %v", seen)
		}
	}
	if !seen[projectID+":a1"] || !seen["proj-b:b1"] {
		t.Fatalf("start seharusnya a1 & b1, dapat %v", seen)
	}
	// Selama a1 blocked, a2/a3 tidak boleh jalan dan status DB: 1 running, sisanya queued.
	time.Sleep(80 * time.Millisecond)
	select {
	case extra := <-started:
		t.Fatalf("task proyek A lain mulai saat a1 masih berjalan: %s", extra)
	default:
	}
	tasks, err := mgr.ListTasks(ctx, projectID, TaskFilter{})
	if err != nil {
		t.Fatalf("ListTasks: %v", err)
	}
	running, queued := 0, 0
	for _, tk := range tasks {
		switch tk.Status {
		case StatusRunning:
			running++
		case StatusQueued:
			queued++
		}
	}
	if running != 1 || queued != 2 {
		t.Errorf("status proyek A saat a1 blocked: running=%d queued=%d, want 1/2", running, queued)
	}
	// b1 selesai sendiri.
	select {
	case <-jobs[3].done:
	case <-time.After(2 * time.Second):
		t.Fatal("b1 tidak selesai")
	}

	close(gate)
	for _, j := range jobs {
		select {
		case <-j.done:
		case <-time.After(3 * time.Second):
			t.Fatal("task tidak selesai setelah gate dibuka")
		}
	}
	mu.Lock()
	aOrder := append([]string{}, order[projectID]...)
	maxA, maxB := maxActive[projectID], maxActive["proj-b"]
	mu.Unlock()
	if strings.Join(aOrder, ",") != "a1,a2,a3" {
		t.Errorf("urutan FIFO proyek A = %v, want a1,a2,a3", aOrder)
	}
	if maxA != 1 || maxB != 1 {
		t.Errorf("max active A=%d B=%d, want 1/1", maxA, maxB)
	}
	if finished.Load() != 4 {
		t.Errorf("finished = %d, want 4", finished.Load())
	}
	for _, j := range jobs {
		detail, err := mgr.GetTask(ctx, projectID, j.task.ID)
		if j.task.ProjectID == "proj-b" {
			detail, err = mgr.GetTask(ctx, "proj-b", j.task.ID)
		}
		if err != nil || detail.Task.Status != StatusCompleted {
			t.Errorf("task %s status = %+v, err=%v", j.task.TaskType, detail.Task.Status, err)
		}
	}
}

func TestCancelRunningAndQueued(t *testing.T) {
	mgr, d, projectID, _, _ := newTestManager(t)
	ctx := context.Background()

	started := make(chan string, 4)
	var ranSecond atomic.Bool
	blockRunner := func(runCtx context.Context, task Task, hooks *taskHooks) (string, error) {
		started <- task.Instruction
		if task.Instruction == "second" {
			ranSecond.Store(true)
			return "second ran", nil
		}
		<-runCtx.Done()
		return "", runCtx.Err()
	}
	j1, t1, err := mgr.submit(ctx, createInput(projectID, "first", "first"), blockRunner)
	if err != nil {
		t.Fatalf("submit first: %v", err)
	}
	j2, t2, err := mgr.submit(ctx, createInput(projectID, "second", "second"), blockRunner)
	if err != nil {
		t.Fatalf("submit second: %v", err)
	}
	select {
	case s := <-started:
		if s != "first" {
			t.Fatalf("started = %q", s)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first tidak mulai")
	}

	cancelled2, err := mgr.CancelTask(ctx, projectID, t2.ID)
	if err != nil {
		t.Fatalf("CancelTask queued: %v", err)
	}
	if cancelled2.Status != StatusCancelled {
		t.Errorf("status queued cancel = %s", cancelled2.Status)
	}
	<-j2.done

	cancelled1, err := mgr.CancelTask(ctx, projectID, t1.ID)
	if err != nil {
		t.Fatalf("CancelTask running: %v", err)
	}
	if cancelled1.Status != StatusCancelled {
		t.Errorf("status running cancel = %s", cancelled1.Status)
	}
	<-j1.done
	if ranSecond.Load() {
		t.Error("task queued yang dibatalkan tidak boleh dijalankan")
	}
	if running, err := mgr.ListTasks(ctx, projectID, TaskFilter{Status: StatusRunning}); err != nil || len(running) != 0 {
		t.Errorf("masih ada task running: %v, %v", running, err)
	}
	detail, _ := mgr.GetTask(ctx, projectID, t1.ID)
	if detail.Task.Status != StatusCancelled || detail.Task.Error["code"] != apperr.CodeAITaskCancelled {
		t.Errorf("detail cancelled = %+v", detail.Task)
	}
	// Cancel task yang sudah terminal ditolak.
	if _, err := mgr.CancelTask(ctx, projectID, t1.ID); err == nil {
		t.Fatal("cancel terminal harus error")
	} else {
		requireCode(t, err, apperr.CodeAITaskState)
	}
	var cancelAudit int
	_ = d.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE project_id = ? AND action = 'ai.task.cancel'`, projectID).Scan(&cancelAudit)
	if cancelAudit < 2 {
		t.Errorf("audit ai.task.cancel = %d, want >= 2", cancelAudit)
	}
}

func TestPanicRecoveryMarksFailedWithDebugLogAndQueueContinues(t *testing.T) {
	mgr, d, projectID, _, _ := newTestManager(t)
	ctx := context.Background()
	mgr.SetDebugSink(debugx.New(d, nil))

	panicRunner := func(runCtx context.Context, task Task, hooks *taskHooks) (string, error) {
		panic("boom task")
	}
	j1, t1, err := mgr.submit(ctx, createInput(projectID, "boom", "panic"), panicRunner)
	if err != nil {
		t.Fatalf("submit panic: %v", err)
	}
	j2, t2, err := mgr.submit(ctx, createInput(projectID, "next", "lanjut"), func(runCtx context.Context, task Task, hooks *taskHooks) (string, error) {
		return "lanjut ok", nil
	})
	if err != nil {
		t.Fatalf("submit next: %v", err)
	}
	for _, j := range []*job{j1, j2} {
		select {
		case <-j.done:
		case <-time.After(3 * time.Second):
			t.Fatal("task tidak selesai")
		}
	}
	d1, err := mgr.GetTask(ctx, projectID, t1.ID)
	if err != nil {
		t.Fatalf("GetTask panic: %v", err)
	}
	if d1.Task.Status != StatusFailed || d1.Task.Error["code"] != apperr.CodeAITaskPanic {
		t.Fatalf("task panic = %+v", d1.Task)
	}
	if d1.Task.Error["correlation_id"] == "" {
		t.Error("panic error harus memuat correlation_id")
	}
	if j1.getResultErr() == nil {
		t.Error("resultErr panic harus terisi")
	}
	var logs int
	var msg, stack string
	_ = d.QueryRowContext(ctx, `SELECT COUNT(*) FROM debug_logs WHERE project_id = ? AND task_id = ? AND source = 'ai'`, projectID, t1.ID).Scan(&logs)
	if logs != 1 {
		t.Errorf("debug_logs panic = %d, want 1", logs)
	}
	_ = d.QueryRowContext(ctx, `SELECT message, stack_trace FROM debug_logs WHERE project_id = ? AND task_id = ?`, projectID, t1.ID).Scan(&msg, &stack)
	if !strings.Contains(msg, "panic") || strings.TrimSpace(stack) == "" {
		t.Errorf("debug log panic message=%q stack(len)=%d", msg, len(stack))
	}
	d2, _ := mgr.GetTask(ctx, projectID, t2.ID)
	if d2.Task.Status != StatusCompleted || d2.Task.FinalSummary != "lanjut ok" {
		t.Errorf("task berikutnya harus tetap jalan: %+v", d2.Task)
	}
}

func TestRecoverInterruptedAndExpireApprovals(t *testing.T) {
	mgr, d, projectID, _, _ := newTestManager(t)
	ctx := context.Background()

	run, _ := mgr.createTask(ctx, createInput(projectID, "run", "running"))
	wait, _ := mgr.createTask(ctx, createInput(projectID, "wait", "waiting"))
	queued, _ := mgr.createTask(ctx, createInput(projectID, "queued", "queued"))
	other, _ := mgr.createTask(ctx, createInput(projectID, "other", "other"))
	if _, err := mgr.transition(ctx, projectID, run.ID, StatusRunning, transitionOpts{}); err != nil {
		t.Fatalf("run → running: %v", err)
	}
	if _, err := mgr.transition(ctx, projectID, wait.ID, StatusRunning, transitionOpts{}); err != nil {
		t.Fatalf("wait → running: %v", err)
	}
	if _, err := mgr.transition(ctx, projectID, wait.ID, StatusWaitingApproval, transitionOpts{}); err != nil {
		t.Fatalf("wait → waiting_approval: %v", err)
	}
	if _, err := mgr.transition(ctx, projectID, other.ID, StatusRunning, transitionOpts{}); err != nil {
		t.Fatalf("other → running: %v", err)
	}
	if _, err := mgr.transition(ctx, projectID, other.ID, StatusCompleted, transitionOpts{}); err != nil {
		t.Fatalf("other → completed: %v", err)
	}
	now := db.NowUTC()
	future := time.Now().UTC().Add(10 * time.Minute).Format(time.RFC3339)
	for _, ap := range []struct {
		id, taskID string
	}{
		{"ap-run", run.ID}, {"ap-wait", wait.ID}, {"ap-other", other.ID},
	} {
		if _, err := d.ExecContext(ctx, `
			INSERT INTO approvals(id, project_id, task_id, action_type, action_hash, payload_json, risk, status, requested_at, expires_at)
			VALUES (?, ?, ?, 'fs.delete', 'h', '{}', 'high', 'pending', ?, ?)`,
			ap.id, projectID, ap.taskID, now, future); err != nil {
			t.Fatalf("seed approval %s: %v", ap.id, err)
		}
	}

	n, err := mgr.RecoverInterrupted(ctx)
	if err != nil || n != 2 {
		t.Fatalf("RecoverInterrupted = %d, %v; want 2", n, err)
	}
	for _, id := range []string{run.ID, wait.ID} {
		detail, err := mgr.GetTask(ctx, projectID, id)
		if err != nil {
			t.Fatalf("GetTask %s: %v", id, err)
		}
		if detail.Task.Status != StatusInterrupted || detail.Task.FinishedAt == "" || detail.Task.FinalSummary == "" {
			t.Errorf("task %s setelah recovery = %+v", id, detail.Task)
		}
		last := detail.Events[len(detail.Events)-1]
		if last.Payload["to"] != StatusInterrupted || last.Payload["reason"] != "recovery" {
			t.Errorf("event recovery %s = %+v", id, last.Payload)
		}
		if len(detail.Approvals) != 1 || detail.Approvals[0].Status != permissions.StatusExpired {
			t.Errorf("approval task %s = %+v", id, detail.Approvals)
		}
	}
	dq, _ := mgr.GetTask(ctx, projectID, queued.ID)
	if dq.Task.Status != StatusQueued {
		t.Errorf("task queued tidak boleh di-interrupt: %s", dq.Task.Status)
	}
	var apOther string
	_ = d.QueryRowContext(ctx, `SELECT status FROM approvals WHERE id = 'ap-other'`).Scan(&apOther)
	if apOther != permissions.StatusPending {
		t.Errorf("approval task lain = %s, want pending", apOther)
	}
	n, _ = mgr.RecoverInterrupted(ctx)
	if n != 0 {
		t.Errorf("RecoverInterrupted kedua = %d, want 0", n)
	}
	var expires int
	_ = d.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE project_id = ? AND action = 'approval.expire' AND details_json LIKE '%recovery%'`, projectID).Scan(&expires)
	if expires != 2 {
		t.Errorf("audit approval.expire recovery = %d, want 2", expires)
	}
}

func TestCleanupOldOnlyTerminalOldTasks(t *testing.T) {
	mgr, d, projectID, _, _ := newTestManager(t)
	ctx := context.Background()
	oldTs := "2020-01-01T00:00:00Z"
	makeTask := func(typ, status string) string {
		tk, err := mgr.createTask(ctx, createInput(projectID, typ, "x"))
		if err != nil {
			t.Fatalf("create %s: %v", typ, err)
		}
		switch status {
		case StatusCompleted:
			if _, err := mgr.transition(ctx, projectID, tk.ID, StatusRunning, transitionOpts{}); err != nil {
				t.Fatal(err)
			}
			if _, err := mgr.transition(ctx, projectID, tk.ID, StatusCompleted, transitionOpts{}); err != nil {
				t.Fatal(err)
			}
		case StatusFailed:
			if _, err := mgr.transition(ctx, projectID, tk.ID, StatusRunning, transitionOpts{}); err != nil {
				t.Fatal(err)
			}
			if _, err := mgr.transition(ctx, projectID, tk.ID, StatusFailed, transitionOpts{}); err != nil {
				t.Fatal(err)
			}
		case StatusCancelled:
			if _, err := mgr.CancelTask(ctx, projectID, tk.ID); err != nil {
				t.Fatal(err)
			}
		case StatusRunning:
			if _, err := mgr.transition(ctx, projectID, tk.ID, StatusRunning, transitionOpts{}); err != nil {
				t.Fatal(err)
			}
		}
		return tk.ID
	}
	oldCompleted := makeTask("old-completed", StatusCompleted)
	oldFailed := makeTask("old-failed", StatusFailed)
	oldCancelled := makeTask("old-cancelled", StatusCancelled)
	oldRunning := makeTask("old-running", StatusRunning)
	oldQueued := makeTask("old-queued", StatusQueued)
	recentCompleted := makeTask("recent-completed", StatusCompleted)
	for _, id := range []string{oldCompleted, oldFailed, oldCancelled, oldRunning, oldQueued} {
		if _, err := d.ExecContext(ctx, `UPDATE ai_tasks SET updated_at = ?, finished_at = CASE WHEN finished_at = '' THEN '' ELSE ? END WHERE id = ?`, oldTs, oldTs, id); err != nil {
			t.Fatalf("backdate %s: %v", id, err)
		}
	}
	cutoff := time.Now().UTC().Add(-time.Hour)
	n, err := mgr.CleanupOld(ctx, cutoff)
	if err != nil || n != 3 {
		t.Fatalf("CleanupOld = %d, %v; want 3", n, err)
	}
	for _, id := range []string{oldRunning, oldQueued, recentCompleted} {
		var one int
		if err := d.QueryRowContext(ctx, `SELECT 1 FROM ai_tasks WHERE id = ?`, id).Scan(&one); err != nil {
			t.Errorf("task %s tidak boleh terhapus: %v", id, err)
		}
	}
	for _, id := range []string{oldCompleted, oldFailed, oldCancelled} {
		var one int
		err := d.QueryRowContext(ctx, `SELECT 1 FROM ai_tasks WHERE id = ?`, id).Scan(&one)
		if err == nil {
			t.Errorf("task %s seharusnya terhapus", id)
		}
	}
}

func TestListGetFilterIsolation(t *testing.T) {
	mgr, _, projectID, _, _ := newTestManager(t)
	ctx := context.Background()
	now := db.NowUTC()
	if _, err := mgr.db.ExecContext(ctx, `INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES ('proj-other', 'Lain', '', 'active', ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	t1, _ := mgr.createTask(ctx, createInput(projectID, "modify_ui", "A"))
	t2, _ := mgr.createTask(ctx, createInput(projectID, "generate_test", "B"))
	other, _ := mgr.createTask(ctx, createInput("proj-other", "modify_ui", "C"))
	_ = t2
	_ = other

	list, err := mgr.ListTasks(ctx, projectID, TaskFilter{})
	if err != nil || len(list) != 2 {
		t.Fatalf("ListTasks = %+v, %v", list, err)
	}
	for _, tk := range list {
		if tk.ProjectID != projectID {
			t.Errorf("ListTasks bocor proyek lain: %+v", tk)
		}
		if tk.ContextJSON != "" {
			t.Error("ListTasks tidak boleh mengirim contextJson besar")
		}
	}
	filtered, err := mgr.ListTasks(ctx, projectID, TaskFilter{TaskType: "modify_ui"})
	if err != nil || len(filtered) != 1 || filtered[0].ID != t1.ID {
		t.Fatalf("ListTasks filter taskType = %+v, %v", filtered, err)
	}
	if _, err := mgr.ListTasks(ctx, projectID, TaskFilter{Status: "aneh"}); err == nil {
		t.Fatal("status filter aneh harus error")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	if _, err := mgr.GetTask(ctx, "proj-other", t1.ID); err == nil {
		t.Fatal("GetTask lintas proyek harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAITaskNotFound)
	}
	if _, err := mgr.CancelTask(ctx, "proj-other", t1.ID); err == nil {
		t.Fatal("CancelTask lintas proyek harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAITaskNotFound)
	}
}

// --- RunAssistantTask ---

type mockAI struct {
	mu      sync.Mutex
	replies []string
	bodies  []map[string]any
	hits    int
}

func (m *mockAI) start(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		m.mu.Lock()
		m.bodies = append(m.bodies, body)
		idx := m.hits
		m.hits++
		reply := ""
		if len(m.replies) > 0 {
			if idx >= len(m.replies) {
				idx = len(m.replies) - 1
			}
			reply = m.replies[idx]
		}
		m.mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		chunk, _ := json.Marshal(map[string]any{
			"model": "mock-model",
			"choices": []any{map[string]any{
				"delta": map[string]any{"content": reply}, "finish_reason": "stop",
			}},
		})
		fmt.Fprintf(w, "data: %s\n\n", chunk)
		fmt.Fprint(w, `data: {"model":"mock-model","choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":500,"total_tokens":1500}}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv
}

func setupAssistantProvider(t *testing.T, d *db.DB, aiSvc *ai.Service, projectID string, baseURL string) (ai.Provider, ai.Model) {
	t.Helper()
	ctx := context.Background()
	prov, err := aiSvc.CreateProvider(ctx, ai.ProviderInput{
		Kind: "openai_compatible", Name: "Mock Assistant", BaseURL: baseURL,
	})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	m, err := aiSvc.CreateModel(ctx, ai.ModelInput{
		ProviderID: prov.ID, ModelID: "mock-model", DisplayName: "Mock Model",
		ContextBudget: 4000, MaxOutputTokens: 512, SupportsJSONSchema: true,
		Cost: map[string]any{"input_per_1m": 2.0, "output_per_1m": 8.0},
	})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	if err := aiSvc.SetProjectDefaultModel(ctx, projectID, m.ID); err != nil {
		t.Fatalf("SetProjectDefaultModel: %v", err)
	}
	return prov, m
}

func TestRunAssistantTaskEndToEndAndUsage(t *testing.T) {
	mgr, d, projectID, _, aiSvc := newTestManager(t)
	ctx := context.Background()
	mock := &mockAI{replies: []string{
		`{"requirements":[{"title":"Login","description":"Pengguna bisa login","kind":"functional"}]}`,
		`{"requirements":[{"title":"Logout","description":"Pengguna bisa keluar","kind":"functional"}]}`,
	}}
	srv := mock.start(t)
	prov, model := setupAssistantProvider(t, d, aiSvc, projectID, srv.URL)

	res, err := mgr.RunAssistantTask(ctx, TaskSpec{
		ProjectID:   projectID,
		Type:        "generate_requirement",
		Instruction: "Buat requirement login",
		ProviderID:  prov.ID,
		ModelID:     model.ID,
		SchemaName:  "requirement_draft",
		Language:    "id",
	})
	if err != nil {
		t.Fatalf("RunAssistantTask: %v", err)
	}
	if !res.OK || res.Attempts != 1 || len(res.Errors) != 0 {
		t.Fatalf("result = %+v", res)
	}
	data, _ := res.Data.(map[string]any)
	if reqs, _ := data["requirements"].([]any); len(reqs) != 1 {
		t.Errorf("data = %+v", res.Data)
	}
	if !strings.HasPrefix(res.ContextHash, "sha256:") || len(res.ContextHash) != len("sha256:")+64 {
		t.Errorf("contextHash = %q", res.ContextHash)
	}
	if res.Usage.PromptTokens != 1000 || res.Usage.CompletionTokens != 500 || res.Usage.TotalTokens != 1500 {
		t.Errorf("usage = %+v", res.Usage)
	}
	if res.TaskID == "" {
		t.Fatal("taskId kosong")
	}

	detail, err := mgr.GetTask(ctx, projectID, res.TaskID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if detail.Task.Status != StatusCompleted || detail.Task.Engine != EngineAssistant ||
		detail.Task.ContextHash != res.ContextHash || detail.Task.ContextJSON == "" ||
		!strings.Contains(detail.Task.ContextJSON, "Proyek Task") || detail.Task.StartedAt == "" ||
		detail.Task.FinishedAt == "" || detail.Task.FinalSummary == "" || detail.Task.InputSummary == "" {
		t.Errorf("task = %+v", detail.Task)
	}
	types := map[string]int{}
	for _, ev := range detail.Events {
		types[ev.Type]++
	}
	if types["task.status"] < 3 || types["task.context"] != 1 || types["usage"] != 1 {
		t.Errorf("event types = %v", types)
	}

	// Request provider memakai schema & model yang benar.
	mock.mu.Lock()
	body := mock.bodies[0]
	mock.mu.Unlock()
	if body["model"] != "mock-model" {
		t.Errorf("model request = %v", body["model"])
	}
	if rf, _ := body["response_format"].(map[string]any); rf["type"] != "json_schema" {
		t.Errorf("response_format = %v", body["response_format"])
	}
	msgs, _ := body["messages"].([]any)
	joined := fmt.Sprint(msgs)
	if !strings.Contains(joined, "Buat requirement login") || !strings.Contains(joined, "Konteks proyek (JSON)") || !strings.Contains(joined, "Proyek Task") {
		t.Errorf("prompt tidak memuat instruksi + konteks: %s", joined)
	}

	// Usage record tersimpan.
	var upTokens, ucTokens int
	var uCost float64
	var uModel, uTask string
	if err := d.QueryRowContext(ctx, `
		SELECT model_id, task_id, prompt_tokens, completion_tokens, cost FROM ai_usage_records WHERE project_id = ?`,
		projectID).Scan(&uModel, &uTask, &upTokens, &ucTokens, &uCost); err != nil {
		t.Fatalf("query usage: %v", err)
	}
	if uModel != "mock-model" || uTask != res.TaskID || upTokens != 1000 || ucTokens != 500 {
		t.Errorf("usage row = model %s task %s prompt %d completion %d", uModel, uTask, upTokens, ucTokens)
	}
	if math.Abs(uCost-0.006) > 1e-9 {
		t.Errorf("cost = %v, want 0.006", uCost)
	}

	// Panggilan kedua tanpa ModelID/ProviderID memakai model default proyek.
	res2, err := mgr.RunAssistantTask(ctx, TaskSpec{
		ProjectID:   projectID,
		Type:        "refine_requirement",
		Instruction: "Rapikan requirement logout",
		Language:    "id",
	})
	if err != nil {
		t.Fatalf("RunAssistantTask default model: %v", err)
	}
	if !res2.OK {
		t.Fatalf("result2 = %+v", res2)
	}
	data2, _ := res2.Data.(map[string]any)
	if reqs, _ := data2["requirements"].([]any); len(reqs) != 1 {
		t.Errorf("data2 = %+v", res2.Data)
	}
	summary, err := mgr.UsageSummary(ctx, projectID)
	if err != nil {
		t.Fatalf("UsageSummary: %v", err)
	}
	if summary.TotalRequests != 2 || summary.PromptTokens != 2000 || summary.CompletionTokens != 1000 ||
		summary.TotalTokens != 3000 || math.Abs(summary.Cost-0.012) > 1e-9 {
		t.Errorf("summary = %+v", summary)
	}
}

func TestRunAssistantTaskInvalidOutputFailsTaskAndReturnsOKFalse(t *testing.T) {
	mgr, d, projectID, _, aiSvc := newTestManager(t)
	ctx := context.Background()
	mock := &mockAI{replies: []string{`{"title":""}`}}
	srv := mock.start(t)
	prov, model := setupAssistantProvider(t, d, aiSvc, projectID, srv.URL)

	res, err := mgr.RunAssistantTask(ctx, TaskSpec{
		ProjectID: projectID, Type: "generate_requirement", Instruction: "Buat requirement",
		ProviderID: prov.ID, ModelID: model.ID, SchemaName: "requirement_draft",
	})
	if err != nil {
		t.Fatalf("invalid output harus mengembalikan hasil OK=false, bukan error: %v", err)
	}
	if res.OK || res.Attempts != 3 || res.Data != nil || len(res.Errors) < 3 || res.Raw == "" {
		t.Fatalf("res = %+v", res)
	}
	if mock.hits != 3 {
		t.Errorf("hits = %d, want 3", mock.hits)
	}
	detail, _ := mgr.GetTask(ctx, projectID, res.TaskID)
	if detail.Task.Status != StatusFailed || detail.Task.Error["code"] != apperr.CodeAIInvalidOutput {
		t.Errorf("task invalid = %+v", detail.Task)
	}
	var usageRows int
	_ = d.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_usage_records WHERE project_id = ?`, projectID).Scan(&usageRows)
	if usageRows != 1 {
		t.Errorf("usage rows = %d, want 1", usageRows)
	}
}

func TestRunAssistantTaskConfigErrors(t *testing.T) {
	mgr, _, projectID, _, _ := newTestManager(t)
	ctx := context.Background()
	// Tanpa model default & tanpa ModelID → error konfigurasi, task failed.
	res, err := mgr.RunAssistantTask(ctx, TaskSpec{ProjectID: projectID, Type: "t", Instruction: "x"})
	if res != nil || err == nil {
		t.Fatalf("res=%v err=%v, want error konfigurasi", res, err)
	}
	requireCode(t, err, apperr.CodeAIConfig)
	tasks, _ := mgr.ListTasks(ctx, projectID, TaskFilter{})
	if len(tasks) != 1 || tasks[0].Status != StatusFailed || tasks[0].Error["code"] != apperr.CodeAIConfig {
		t.Errorf("task gagal konfigurasi = %+v", tasks)
	}
	if _, err := mgr.UsageSummary(ctx, "proj-tidak-ada"); err == nil {
		t.Error("UsageSummary proyek tidak ada harus error")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestShutdownMarksRunningInterrupted(t *testing.T) {
	mgr, _, projectID, _, _ := newTestManager(t)
	ctx := context.Background()
	started := make(chan struct{}, 1)
	_, task, err := mgr.submit(ctx, createInput(projectID, "long", "jalan lama"), func(runCtx context.Context, t Task, hooks *taskHooks) (string, error) {
		started <- struct{}{}
		<-runCtx.Done()
		return "", runCtx.Err()
	})
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	<-started
	sctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := mgr.Shutdown(sctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	detail, err := mgr.GetTask(ctx, projectID, task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	if detail.Task.Status != StatusInterrupted {
		t.Errorf("status setelah Shutdown = %s, want interrupted", detail.Task.Status)
	}
}

func TestRunAssistantTaskQueuedCancelReturnsCancelled(t *testing.T) {
	mgr, _, projectID, _, _ := newTestManager(t)
	ctx := context.Background()
	blockStarted := make(chan struct{}, 1)
	_, _, err := mgr.submit(ctx, createInput(projectID, "blocker", "blocker"), func(runCtx context.Context, task Task, hooks *taskHooks) (string, error) {
		blockStarted <- struct{}{}
		<-runCtx.Done()
		return "", runCtx.Err()
	})
	if err != nil {
		t.Fatalf("submit blocker: %v", err)
	}
	<-blockStarted

	resultCh := make(chan struct {
		res *AssistantResult
		err error
	}, 1)
	go func() {
		res, err := mgr.RunAssistantTask(ctx, TaskSpec{
			ProjectID: projectID, Type: "queued_task", Instruction: "Menunggu di antrian",
		})
		resultCh <- struct {
			res *AssistantResult
			err error
		}{res, err}
	}()
	var queuedID string
	for i := 0; i < 100; i++ {
		list, _ := mgr.ListTasks(ctx, projectID, TaskFilter{Status: StatusQueued})
		if len(list) == 1 {
			queuedID = list[0].ID
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if queuedID == "" {
		t.Fatal("task assistant tidak masuk antrian queued")
	}
	// Batalkan task queued dari luar; RunAssistantTask harus menerima error cancelled
	// (bukan 'selesai tanpa hasil' / error provider).
	// Hentikan blocker lebih dulu agar test bisa selesai setelah cancel.
	if _, err := mgr.CancelTask(ctx, projectID, queuedID); err != nil {
		t.Fatalf("CancelTask queued: %v", err)
	}
	out := <-resultCh
	if out.err == nil {
		t.Fatalf("RunAssistantTask queued cancel harus error, dapat res=%+v", out.res)
	}
	requireCode(t, out.err, apperr.CodeAITaskCancelled)

	// Bersihkan blocker.
	if running, _ := mgr.ListTasks(ctx, projectID, TaskFilter{Status: StatusRunning}); len(running) == 1 {
		_, _ = mgr.CancelTask(ctx, projectID, running[0].ID)
	}
}

func TestRunAssistantTaskRunningCancelReturnsCancelled(t *testing.T) {
	mgr, d, projectID, _, aiSvc := newTestManager(t)
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		if flusher != nil {
			flusher.Flush()
		}
		<-r.Context().Done()
	}))
	defer srv.Close()
	prov, model := setupAssistantProvider(t, d, aiSvc, projectID, srv.URL)

	type outcome struct {
		res *AssistantResult
		err error
	}
	ch := make(chan outcome, 1)
	go func() {
		res, err := mgr.RunAssistantTask(ctx, TaskSpec{
			ProjectID: projectID, Type: "slow_task", Instruction: "Lambat",
			ProviderID: prov.ID, ModelID: model.ID, SchemaName: "requirement_draft",
		})
		ch <- outcome{res, err}
	}()
	var runningID string
	for i := 0; i < 200; i++ {
		list, _ := mgr.ListTasks(ctx, projectID, TaskFilter{Status: StatusRunning})
		if len(list) == 1 {
			runningID = list[0].ID
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if runningID == "" {
		t.Fatal("task assistant tidak masuk running")
	}
	if _, err := mgr.CancelTask(ctx, projectID, runningID); err != nil {
		t.Fatalf("CancelTask running: %v", err)
	}
	select {
	case out := <-ch:
		if out.err == nil {
			t.Fatalf("running cancel harus error cancelled, dapat res=%+v", out.res)
		}
		requireCode(t, out.err, apperr.CodeAITaskCancelled)
	case <-time.After(3 * time.Second):
		t.Fatal("RunAssistantTask tidak kembali setelah cancel")
	}
}

func TestShutdownCancelsQueuedJobsInDB(t *testing.T) {
	mgr, _, projectID, _, _ := newTestManager(t)
	ctx := context.Background()
	started := make(chan struct{}, 1)
	_, _, err := mgr.submit(ctx, createInput(projectID, "long", "long"), func(runCtx context.Context, task Task, hooks *taskHooks) (string, error) {
		started <- struct{}{}
		<-runCtx.Done()
		return "", runCtx.Err()
	})
	if err != nil {
		t.Fatalf("submit long: %v", err)
	}
	<-started
	_, queued, err := mgr.submit(ctx, createInput(projectID, "queued", "queued"), func(runCtx context.Context, task Task, hooks *taskHooks) (string, error) {
		t.Error("queued job tidak boleh dijalankan saat shutdown")
		return "x", nil
	})
	if err != nil {
		t.Fatalf("submit queued: %v", err)
	}
	sctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := mgr.Shutdown(sctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	detail, err := mgr.GetTask(ctx, projectID, queued.ID)
	if err != nil {
		t.Fatalf("GetTask queued: %v", err)
	}
	if detail.Task.Status != StatusCancelled {
		t.Errorf("queued saat shutdown = %s, want cancelled", detail.Task.Status)
	}
}
