// Package agent mendefinisikan kontrak ExecutionEngine, registry engine, dan
// Task Coordinator untuk Coding Agent MyFlow — PRD §5.5, §7, §9.1, AC-011.
// Implementasi engine Native ada di internal/agent/native; OpenCode adapter
// didaftarkan pada sesi_17 di belakang feature flag.
package agent

import "context"

// Decision adalah keputusan pengguna untuk approval yang diteruskan ke engine.
type Decision struct {
	Approved bool   `json:"approved"`
	Note     string `json:"note,omitempty"`
}

// Capabilities mendeskripsikan kemampuan engine secara jujur untuk UI.
type Capabilities struct {
	EngineID          string `json:"engineId"`
	DisplayName       string `json:"displayName"`
	Streaming         bool   `json:"streaming"`
	ToolEvents        bool   `json:"toolEvents"`
	FileChanges       bool   `json:"fileChanges"`
	Terminal          bool   `json:"terminal"`
	Git               bool   `json:"git"`
	Available         bool   `json:"available"`
	UnavailableReason string `json:"unavailableReason,omitempty"`
}

// Event adalah callback dari engine ke Task Manager/Coordinator. Tipe yang
// dikenal: task.status (payload status), task.log, tool.activity, file.change,
// approval.request, test.result, usage.
type Event struct {
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload"`
}

// TaskRequest adalah kontrak tugas yang diberikan kepada ExecutionEngine.
// ContextJSON adalah konteks proyek kanonik hasil Context Compiler.
type TaskRequest struct {
	TaskID             string
	ProjectID          string
	WorkspacePath      string
	WorkspaceIsNetwork bool
	Instruction        string
	PermissionLevel    int
	ProviderID         string
	ModelID            string
	ContextJSON        string
	ContextHash        string
	Language           string
	MaxIterations      int
	Emit               func(Event) error
}

// TaskResult adalah hasil akhir eksekusi satu task agent.
type TaskResult struct {
	Summary      string           `json:"summary"`
	ChangedFiles []string         `json:"changedFiles"`
	TestResults  []map[string]any `json:"testResults"`
}

// TaskOutcome adalah nilai yang dikirim melalui channel Done milik TaskHandle.
type TaskOutcome struct {
	Result TaskResult
	Err    error
}

// TaskHandle adalah pegangan eksekusi task yang sedang/akan selesai.
type TaskHandle struct {
	ID   string
	Done <-chan TaskOutcome
}

// ExecutionEngine adalah kontrak bersama seluruh execution engine (native /
// opencode) — PRD §5.5.
type ExecutionEngine interface {
	ID() string
	Capabilities() Capabilities
	StartTask(ctx context.Context, req TaskRequest) (*TaskHandle, error)
	CancelTask(ctx context.Context, taskID string) error
	Approve(ctx context.Context, taskID, approvalID string, decision Decision) error
}
