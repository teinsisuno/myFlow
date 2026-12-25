package tasks

import (
	"context"
	"strings"

	"myflow/internal/ai/providers"
	"myflow/internal/apperr"
)

// TaskHooks memberi engine agent akses tercatat ke task yang sedang berjalan
// (event, konteks, file berubah, perintah, hasil test, status approval).
type TaskHooks interface {
	Event(ctx context.Context, eventType string, payload map[string]any) error
	SetContext(ctx context.Context, contextHash, contextJSON, inputSummary string) error
	UpdateChangedFiles(ctx context.Context, files []string) error
	AppendCommand(ctx context.Context, entry map[string]any) error
	SetTestResults(ctx context.Context, results []map[string]any) error
	SetWaitingApproval(ctx context.Context) error
	SetRunning(ctx context.Context) error
}

// AgentRunner adalah implementasi eksekusi satu task agent (native/opencode)
// yang dijalankan oleh worker antrian proyek.
type AgentRunner func(ctx context.Context, task Task, hooks TaskHooks) (summary string, err error)

// validTaskIDChars memeriksa ID task yang diberikan pemanggil (alfanumerik,
// strip, garis bawah; maks 128) agar aman dipakai di nama branch/audit.
func validTaskIDChars(id string) bool {
	if id == "" || len(id) > 128 {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

// SubmitAgentTask membuat task queued lalu menjalankannya secara asynchronous
// lewat antrian proyek (maks 1 running per proyek, FIFO). Fungsi ini tidak
// menunggu task selesai; pemanggil memantau task lewat event/GetTask.
func (m *Manager) SubmitAgentTask(ctx context.Context, input CreateInput, runner AgentRunner) (Task, error) {
	if runner == nil {
		return Task{}, apperr.New(apperr.CodeAppInternal, "Runner agent wajib diisi.")
	}
	if strings.TrimSpace(input.TaskType) == "" {
		input.TaskType = "agent_task"
	}
	_, task, err := m.submit(ctx, input, func(runCtx context.Context, t Task, h *taskHooks) (string, error) {
		return runner(runCtx, t, h)
	})
	if err != nil {
		return Task{}, err
	}
	return task, nil
}

// RecordUsage menyimpan pemakaian token/biaya task (dipakai engine agent).
func (m *Manager) RecordUsage(ctx context.Context, projectID, taskID, providerID, modelID string, usage providers.Usage, cost float64) error {
	return m.recordUsage(ctx, projectID, taskID, providerID, modelID, usage, cost)
}
