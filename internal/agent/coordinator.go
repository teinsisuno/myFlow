package agent

import (
	"context"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"myflow/internal/ai"
	aicontext "myflow/internal/ai/context"
	"myflow/internal/ai/providers"
	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/gitx"
	"myflow/internal/projects"
)

// AgentTaskInput adalah input binding AgentTaskStart.
type AgentTaskInput struct {
	Instruction string `json:"instruction"`
	// PermissionLevel: batas level aksi otomatis agent (1–3; default 2). L4
	// (protected) selalu memerlukan approval pengguna.
	PermissionLevel int    `json:"permissionLevel"`
	EngineID        string `json:"engineId"`
	ProviderID      string `json:"providerId"`
	ModelID         string `json:"modelId"`
	// PrepareBranch opsional: buat & pindah ke branch myflow/task-{id} sebelum
	// task diantrikan (memakai gitx.CreateTaskBranch; wajib repo bersih).
	PrepareBranch bool `json:"prepareBranch,omitempty"`
	// MaxIterations opsional: batas langkah rencana agent (default 20, maks 100).
	MaxIterations int `json:"maxIterations,omitempty"`
}

// Coordinator menjembatani Task Manager (antrian, state machine, event) dengan
// ExecutionEngine terdaftar — PRD §5.5, §7.4.
type Coordinator struct {
	db       *db.DB
	logger   *slog.Logger
	tasks    *tasks.Manager
	compiler *aicontext.Compiler
	registry *Registry
	projects *projects.Service
	ai       *ai.Service
	git      *gitx.Service
}

// NewCoordinator membuat Coordinator.
func NewCoordinator(
	database *db.DB,
	logger *slog.Logger,
	tasksMgr *tasks.Manager,
	compiler *aicontext.Compiler,
	registry *Registry,
	projSvc *projects.Service,
	aiSvc *ai.Service,
	gitSvc *gitx.Service,
) *Coordinator {
	return &Coordinator{
		db: database, logger: logger, tasks: tasksMgr, compiler: compiler,
		registry: registry, projects: projSvc, ai: aiSvc, git: gitSvc,
	}
}

func (c *Coordinator) logWarn(msg string, args ...any) {
	if c.logger != nil {
		c.logger.Warn(msg, args...)
	}
}

func errInvalid(field, message string) *apperr.Error {
	return apperr.New(apperr.CodeValInvalid, message).WithDetail("field", field)
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

// Engines mengembalikan capabilities engine yang terdaftar (jujur).
func (c *Coordinator) Engines() []Capabilities {
	return c.registry.List()
}

func asString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func asInt(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	}
	return 0
}

func asFloat(m map[string]any, key string) float64 {
	if m == nil {
		return 0
	}
	switch v := m[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}

// checkAIConfig memastikan model/provider AI tersedia sebelum task dibuat agar
// pengguna mendapat error terstruktur lebih awal.
func (c *Coordinator) checkAIConfig(ctx context.Context, projectID string, input AgentTaskInput) error {
	modelRowID := strings.TrimSpace(input.ModelID)
	if modelRowID != "" {
		model, err := c.ai.ModelConfig(ctx, modelRowID)
		if err != nil {
			return err
		}
		if pid := strings.TrimSpace(input.ProviderID); pid != "" && pid != model.ProviderID {
			return errInvalid("providerId", "Provider tidak memiliki model yang dipilih.")
		}
		return nil
	}
	def, err := c.ai.GetProjectDefaultModel(ctx, projectID)
	if err != nil {
		return err
	}
	if def == nil {
		return apperr.New(apperr.CodeAIConfig, "Model default proyek belum diatur. Pilih model default di Settings → AI Providers.")
	}
	if pid := strings.TrimSpace(input.ProviderID); pid != "" && pid != def.ProviderID {
		return apperr.New(apperr.CodeAIConfig, "Provider tidak memiliki model default proyek.")
	}
	return nil
}

// StartAgentTask membuat task queued (plus context compile di worker) dan
// menjalankan engine terpilih secara asynchronous. Mengembalikan task segera;
// pantau lewat event task:update / TaskGet.
func (c *Coordinator) StartAgentTask(ctx context.Context, projectID string, input AgentTaskInput) (tasks.Task, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return tasks.Task{}, apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
	}
	detail, err := c.projects.Get(ctx, projectID)
	if err != nil {
		return tasks.Task{}, err
	}
	folder := detail.Project.Folder
	if folder == nil || strings.TrimSpace(folder.Path) == "" {
		return tasks.Task{}, apperr.New(apperr.CodeAgentNoWorkspace, "Folder workspace proyek belum dihubungkan. Hubungkan folder proyek terlebih dahulu.")
	}
	instruction := strings.TrimSpace(input.Instruction)
	if instruction == "" {
		return tasks.Task{}, errInvalid("instruction", "Instruksi wajib diisi.")
	}
	if utf8.RuneCountInString(instruction) > 10000 {
		return tasks.Task{}, errInvalid("instruction", "Instruksi terlalu panjang (maks 10000 karakter).")
	}
	engineID := strings.ToLower(strings.TrimSpace(input.EngineID))
	if engineID == "" {
		engineID = "native"
	}
	engine, ok := c.registry.Get(engineID)
	if !ok {
		return tasks.Task{}, apperr.Newf(apperr.CodeAIUnsupported, "Engine agent tidak tersedia: %s", engineID).
			WithDetail("field", "engineId")
	}
	caps := engine.Capabilities()
	if !caps.Available {
		msg := "Engine agent tidak tersedia."
		if strings.TrimSpace(caps.UnavailableReason) != "" {
			msg = caps.UnavailableReason
		}
		return tasks.Task{}, apperr.New(apperr.CodeAgentUnavailable, msg).WithDetail("field", "engineId")
	}
	level := input.PermissionLevel
	if level == 0 {
		level = 2
	}
	if level < 1 || level > 3 {
		return tasks.Task{}, errInvalid("permissionLevel", "Level izin agent harus L1, L2, atau L3.")
	}
	maxIter := input.MaxIterations
	if maxIter < 0 || maxIter > 100 {
		return tasks.Task{}, errInvalid("maxIterations", "Batas iterasi harus 1–100.")
	}
	// OpenCode memakai provider/model OpenCode sendiri (dipilih terpisah),
	// sedangkan Native Agent memakai provider/model AI MyFlow.
	if engineID == "native" {
		if err := c.checkAIConfig(ctx, projectID, input); err != nil {
			return tasks.Task{}, err
		}
	}

	taskID := db.NewID()
	// Buat branch task SEBELUM task diantrikan (proteksi perubahan pengguna:
	// hanya dari working tree bersih).
	if input.PrepareBranch {
		if _, err := c.git.CreateTaskBranch(ctx, projectID, taskID); err != nil {
			return tasks.Task{}, err
		}
	}

	localEngine := engine
	modelID := strings.TrimSpace(input.ModelID)
	providerID := strings.TrimSpace(input.ProviderID)
	runner := func(runCtx context.Context, task tasks.Task, hooks tasks.TaskHooks) (string, error) {
		compRes, cerr := c.compiler.Compile(runCtx, aicontext.CompileRequest{
			ProjectID:   projectID,
			TaskType:    "agent_task",
			TaskID:      task.ID,
			Instruction: instruction,
			Language:    "id",
		})
		if cerr != nil {
			return "", cerr
		}
		contextJSON, cerr := aicontext.CanonicalJSON(compRes)
		if cerr != nil {
			return "", cerr
		}
		if cerr := hooks.SetContext(runCtx, compRes.ContextHash, string(contextJSON), truncateRunes(instruction, 500)); cerr != nil {
			return "", cerr
		}

		var emitMu sync.Mutex
		changed := []string{}
		changedSet := map[string]bool{}
		testResults := []map[string]any{}

		emit := func(ev Event) error {
			emitMu.Lock()
			defer emitMu.Unlock()
			if runCtx.Err() != nil {
				return apperr.New(apperr.CodeAITaskCancelled, "Task AI dibatalkan.")
			}
			payload := ev.Payload
			if payload == nil {
				payload = map[string]any{}
			}
			switch ev.Type {
			case "task.status":
				switch asString(payload, "status") {
				case tasks.StatusWaitingApproval:
					return hooks.SetWaitingApproval(runCtx)
				case tasks.StatusRunning:
					return hooks.SetRunning(runCtx)
				}
				return nil
			case "tool.activity":
				if cmd := strings.TrimSpace(asString(payload, "command")); cmd != "" {
					return hooks.AppendCommand(runCtx, payload)
				}
				return hooks.Event(runCtx, "tool.activity", payload)
			case "file.change":
				if path := strings.TrimSpace(asString(payload, "path")); path != "" && !changedSet[path] {
					changedSet[path] = true
					changed = append(changed, path)
					sort.Strings(changed)
					if err := hooks.UpdateChangedFiles(runCtx, changed); err != nil {
						return err
					}
				}
				rich := make(map[string]any, len(payload)+1)
				for k, v := range payload {
					rich[k] = v
				}
				rich["files"] = append([]string{}, changed...)
				return hooks.Event(runCtx, "file.change", rich)
			case "test.result":
				if raw, ok := payload["results"]; ok {
					switch list := raw.(type) {
					case []map[string]any:
						testResults = append(testResults, list...)
					case []any:
						for _, item := range list {
							if m, ok := item.(map[string]any); ok {
								testResults = append(testResults, m)
							}
						}
					}
				}
				return hooks.SetTestResults(runCtx, testResults)
			case "usage":
				usage := providers.Usage{
					PromptTokens:     asInt(payload, "promptTokens"),
					CompletionTokens: asInt(payload, "completionTokens"),
					TotalTokens:      asInt(payload, "totalTokens"),
				}
				if err := c.tasks.RecordUsage(runCtx, projectID, task.ID,
					asString(payload, "providerId"), asString(payload, "modelId"), usage, asFloat(payload, "cost")); err != nil {
					c.logWarn("gagal mencatat usage task agent", "task_id", task.ID, "error", err.Error())
				}
				return hooks.Event(runCtx, "usage", payload)
			default:
				return hooks.Event(runCtx, ev.Type, payload)
			}
		}

		req := TaskRequest{
			TaskID:             task.ID,
			ProjectID:          projectID,
			WorkspacePath:      folder.Path,
			WorkspaceIsNetwork: folder.IsNetwork,
			Instruction:        instruction,
			PermissionLevel:    level,
			ProviderID:         providerID,
			ModelID:            modelID,
			ContextJSON:        string(contextJSON),
			ContextHash:        compRes.ContextHash,
			Language:           "id",
			MaxIterations:      maxIter,
			Emit:               emit,
		}
		handle, err := localEngine.StartTask(runCtx, req)
		if err != nil {
			return "", err
		}
		select {
		case out := <-handle.Done:
			if out.Err != nil {
				summary := strings.TrimSpace(out.Result.Summary)
				if summary == "" {
					summary = "Task agent gagal: " + apperr.From(out.Err).Message
				}
				return summary, out.Err
			}
			return strings.TrimSpace(out.Result.Summary), nil
		case <-runCtx.Done():
			cancelCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_ = localEngine.CancelTask(cancelCtx, task.ID)
			cancel()
			select {
			case out := <-handle.Done:
				return out.Result.Summary, apperr.New(apperr.CodeAITaskCancelled, "Task AI dibatalkan.")
			case <-time.After(5 * time.Second):
				return "", apperr.New(apperr.CodeAITaskCancelled, "Task AI dibatalkan.")
			}
		}
	}

	inputCreate := tasks.CreateInput{
		ID:              taskID,
		ProjectID:       projectID,
		AgentID:         engineID,
		Engine:          engineID,
		TaskType:        "agent_task",
		Instruction:     instruction,
		PermissionLevel: level,
		InputSummary:    truncateRunes(instruction, 500),
	}
	return c.tasks.SubmitAgentTask(ctx, inputCreate, runner)
}

// TaskEvents mengembalikan event task agent dengan seq > afterSeq (urut naik).
func (c *Coordinator) TaskEvents(ctx context.Context, projectID, taskID string, afterSeq int) ([]tasks.TaskEvent, error) {
	detail, err := c.tasks.GetTask(ctx, strings.TrimSpace(projectID), strings.TrimSpace(taskID))
	if err != nil {
		return nil, err
	}
	out := make([]tasks.TaskEvent, 0, len(detail.Events))
	for _, ev := range detail.Events {
		if ev.Seq > afterSeq {
			out = append(out, ev)
		}
	}
	return out, nil
}
