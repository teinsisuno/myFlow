// Package tasks mengimplementasikan Task Engine AI MyFlow: model ai_tasks,
// state machine, antrian per proyek (maks 1 running), event, cancel, crash
// recovery, usage, dan runner task assistant — PRD §5.5, §7.2, §7.4, §11.3,
// sesi_13.
package tasks

import (
	"context"

	"myflow/internal/ai/permissions"
	"myflow/internal/ai/providers"
	"myflow/internal/debugx"
)

// Status task (CHECK ai_tasks.status).
const (
	StatusQueued          = "queued"
	StatusRunning         = "running"
	StatusWaitingApproval = "waiting_approval"
	StatusCompleted       = "completed"
	StatusFailed          = "failed"
	StatusCancelled       = "cancelled"
	StatusInterrupted     = "interrupted"
)

// Engine task (CHECK ai_tasks.engine).
const (
	EngineNative    = "native"
	EngineOpenCode  = "opencode"
	EngineAssistant = "assistant"
)

// Batas & default.
const (
	defaultListLimit   = 50
	maxListLimit       = 200
	maxTaskTypeLen     = 100
	maxInstructionLen  = 10000
	maxFinalSummaryLen = 4000
	maxInputSummaryLen = 500
	maxAgentIDLen      = 100
	defaultSchemaName  = "requirement_draft"
)

// Task adalah satu baris ai_tasks untuk API/binding.
type Task struct {
	ID              string           `json:"id"`
	ProjectID       string           `json:"projectId"`
	AgentID         string           `json:"agentId"`
	Engine          string           `json:"engine"`
	TaskType        string           `json:"taskType"`
	PermissionLevel int              `json:"permissionLevel"`
	Status          string           `json:"status"`
	Instruction     string           `json:"instruction"`
	ContextHash     string           `json:"contextHash"`
	ContextJSON     string           `json:"contextJson,omitempty"`
	InputSummary    string           `json:"inputSummary"`
	ChangedFiles    []string         `json:"changedFiles"`
	CommandHistory  []map[string]any `json:"commandHistory"`
	TestResults     []map[string]any `json:"testResults"`
	FinalSummary    string           `json:"finalSummary"`
	Error           map[string]any   `json:"error,omitempty"`
	CreatedAt       string           `json:"createdAt"`
	StartedAt       string           `json:"startedAt"`
	FinishedAt      string           `json:"finishedAt"`
	UpdatedAt       string           `json:"updatedAt"`
}

// TaskEvent adalah satu baris ai_task_events.
type TaskEvent struct {
	ID        string         `json:"id"`
	ProjectID string         `json:"projectId"`
	TaskID    string         `json:"taskId"`
	Seq       int            `json:"seq"`
	Type      string         `json:"type"`
	Payload   map[string]any `json:"payload"`
	CreatedAt string         `json:"createdAt"`
}

// TaskDetail dikembalikan GetTask: task + events + approvals.
type TaskDetail struct {
	Task      Task                   `json:"task"`
	Events    []TaskEvent            `json:"events"`
	Approvals []permissions.Approval `json:"approvals"`
}

// TaskFilter membatasi ListTasks.
type TaskFilter struct {
	Status   string `json:"status"`
	TaskType string `json:"taskType"`
	Engine   string `json:"engine"`
	Limit    int    `json:"limit"`
}

// CreateInput adalah input pembuatan task queued.
type CreateInput struct {
	// ID opsional (dipakai koordinator agent agar nama branch task dapat dibuat
	// sebelum task diantrikan); kosong = dibuat otomatis.
	ID              string `json:"id,omitempty"`
	ProjectID       string `json:"projectId"`
	AgentID         string `json:"agentId"`
	Engine          string `json:"engine"`
	TaskType        string `json:"taskType"`
	Instruction     string `json:"instruction"`
	PermissionLevel int    `json:"permissionLevel"`
	ContextHash     string `json:"contextHash"`
	ContextJSON     string `json:"contextJson"`
	InputSummary    string `json:"inputSummary"`
}

// TaskSpec adalah input RunAssistantTask (dipakai fitur menu sesi 14).
type TaskSpec struct {
	ProjectID       string `json:"projectId"`
	Type            string `json:"type"`
	Instruction     string `json:"instruction"`
	NodeKey         string `json:"nodeKey,omitempty"`
	PageID          string `json:"pageId,omitempty"`
	ProviderID      string `json:"providerId,omitempty"`
	ModelID         string `json:"modelId,omitempty"`
	SchemaName      string `json:"schemaName,omitempty"`
	Prompt          string `json:"prompt,omitempty"`
	Language        string `json:"language,omitempty"`
	MaxTokens       int    `json:"maxTokens,omitempty"`
	PermissionLevel int    `json:"permissionLevel,omitempty"`
}

// AssistantResult adalah hasil RunAssistantTask.
type AssistantResult struct {
	TaskID      string          `json:"taskId"`
	OK          bool            `json:"ok"`
	Data        any             `json:"data,omitempty"`
	Raw         string          `json:"raw"`
	Attempts    int             `json:"attempts"`
	Errors      []string        `json:"errors"`
	ContextHash string          `json:"contextHash"`
	Usage       providers.Usage `json:"usage"`
}

// UsageSummary merangkum ai_usage_records proyek.
type UsageSummary struct {
	ProjectID        string  `json:"projectId"`
	TotalRequests    int     `json:"totalRequests"`
	PromptTokens     int     `json:"promptTokens"`
	CompletionTokens int     `json:"completionTokens"`
	TotalTokens      int     `json:"totalTokens"`
	Cost             float64 `json:"cost"`
}

// DebugSink dipenuhi *debugx.Service untuk menyimpan error panic task.
type DebugSink interface {
	SaveError(ctx context.Context, projectID string, input debugx.ErrorInput) (debugx.DebugLog, error)
}

// Emitter meneruskan event ke UI (task:update / approval:new / approval:update).
type Emitter func(event string, data ...any)
