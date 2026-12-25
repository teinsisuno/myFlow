package tasks

import (
	"context"
	"strings"
	"time"

	"myflow/internal/ai"
	aicontext "myflow/internal/ai/context"
	"myflow/internal/ai/validator"
	"myflow/internal/apperr"
)

// RunAssistantTask menjalankan task assistant end-to-end:
// compile context → GenerateStructured → validasi → usage → state machine.
// Hasil terstruktur dikembalikan ke pemanggil (dipakai fitur AI sesi 14).
// Output invalid tetap dikembalikan sebagai OK=false (task failed), sedangkan
// error pipeline (konfigurasi/konteks/provider) dikembalikan sebagai error Go.
func (m *Manager) RunAssistantTask(ctx context.Context, spec TaskSpec) (*AssistantResult, error) {
	if m.compiler == nil || m.ai == nil {
		return nil, apperr.New(apperr.CodeAIConfig, "Layanan AI belum diinisialisasi.")
	}
	input := CreateInput{
		ProjectID:       spec.ProjectID,
		AgentID:         EngineAssistant,
		Engine:          EngineAssistant,
		TaskType:        spec.Type,
		Instruction:     spec.Instruction,
		PermissionLevel: spec.PermissionLevel,
		InputSummary:    truncateRunes(strings.TrimSpace(spec.Instruction), maxInputSummaryLen),
	}

	var capturedResult *AssistantResult
	var capturedErr error
	runner := func(runCtx context.Context, task Task, h *taskHooks) (string, error) {
		model, err := m.assistantModel(runCtx, spec)
		if err != nil {
			capturedErr = err
			return "", err
		}
		provider, err := m.ai.RuntimeProvider(runCtx, model.ProviderID)
		if err != nil {
			capturedErr = err
			return "", err
		}
		maxTokens := spec.MaxTokens
		if maxTokens <= 0 {
			maxTokens = model.ContextBudget
		}
		compRes, err := m.compiler.Compile(runCtx, aicontext.CompileRequest{
			ProjectID:   spec.ProjectID,
			TaskType:    spec.Type,
			TaskID:      task.ID,
			Instruction: spec.Instruction,
			NodeKey:     spec.NodeKey,
			PageID:      spec.PageID,
			Language:    spec.Language,
			MaxTokens:   maxTokens,
		})
		if err != nil {
			capturedErr = err
			return "", err
		}
		contextJSON, err := aicontext.CanonicalJSON(compRes)
		if err != nil {
			capturedErr = err
			return "", err
		}
		if err := h.SetContext(runCtx, compRes.ContextHash, contextJSON, input.InputSummary); err != nil {
			capturedErr = err
			return "", err
		}
		schemaName := strings.TrimSpace(spec.SchemaName)
		if schemaName == "" {
			schemaName = defaultSchemaName
		}
		prompt := strings.TrimSpace(spec.Prompt)
		if prompt == "" {
			prompt = strings.TrimSpace(spec.Instruction)
		}
		prompt += "\n\nKonteks proyek (JSON):\n" + contextJSON

		res, err := validator.GenerateStructured(runCtx, provider, model.ModelID, prompt, schemaName, validator.Options{
			SupportsJSONSchema: model.SupportsJSONSchema,
			MaxTokens:          model.MaxOutputTokens,
			Language:           compRes.Language,
			SessionID:          "myflow-task-" + task.ID,
			Extra: validator.ExtraChecks{
				DB:        m.db,
				ProjectID: spec.ProjectID,
			},
		})
		if err != nil {
			capturedErr = apperr.From(err)
			return "", err
		}
		cost := costForUsage(model, res.Usage)
		if err := m.recordUsage(runCtx, spec.ProjectID, task.ID, model.ProviderID, model.ModelID, res.Usage, cost); err != nil {
			m.logWarn("gagal mencatat usage task", "task_id", task.ID, "error", err.Error())
		}
		_ = h.Event(runCtx, "usage", map[string]any{
			"provider_id":       model.ProviderID,
			"model_id":          model.ModelID,
			"prompt_tokens":     res.Usage.PromptTokens,
			"completion_tokens": res.Usage.CompletionTokens,
			"total_tokens":      res.Usage.TotalTokens,
			"cost":              cost,
		})
		capturedResult = &AssistantResult{
			TaskID:      task.ID,
			OK:          res.OK,
			Data:        res.Data,
			Raw:         res.Raw,
			Attempts:    res.Attempts,
			Errors:      res.Errors,
			ContextHash: compRes.ContextHash,
			Usage:       res.Usage,
		}
		if !res.OK {
			ae := apperr.Newf(apperr.CodeAIInvalidOutput,
				"Output AI tidak valid setelah %d percobaan.", res.Attempts).
				WithDetail("attempts", res.Attempts).
				WithDetail("errors", res.Errors)
			capturedErr = ae
			return "", ae
		}
		return "Task assistant selesai.", nil
	}

	j, task, err := m.submit(ctx, input, runner)
	if err != nil {
		return nil, err
	}
	select {
	case <-j.done:
	case <-ctx.Done():
		cancelCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _ = m.CancelTask(cancelCtx, spec.ProjectID, task.ID)
		cancel()
		return nil, apperr.New(apperr.CodeAITaskCancelled, "Task AI dibatalkan.")
	}
	if capturedResult != nil {
		return capturedResult, nil
	}
	if err := j.getResultErr(); err != nil {
		return nil, err
	}
	if capturedErr != nil {
		return nil, capturedErr
	}
	return nil, apperr.New(apperr.CodeAITaskState, "Task AI selesai tanpa hasil.")
}

func (m *Manager) assistantModel(ctx context.Context, spec TaskSpec) (ai.Model, error) {
	providerID := strings.TrimSpace(spec.ProviderID)
	modelRowID := strings.TrimSpace(spec.ModelID)
	var model ai.Model
	if modelRowID != "" {
		row, err := m.ai.ModelConfig(ctx, modelRowID)
		if err != nil {
			return ai.Model{}, err
		}
		model = row
		if providerID != "" && providerID != model.ProviderID {
			return ai.Model{}, errInvalid("providerId", "Provider tidak memiliki model yang dipilih.")
		}
	} else {
		def, err := m.ai.GetProjectDefaultModel(ctx, spec.ProjectID)
		if err != nil {
			return ai.Model{}, err
		}
		if def == nil {
			return ai.Model{}, apperr.New(apperr.CodeAIConfig, "Model default proyek belum diatur.")
		}
		model = *def
		if providerID != "" && providerID != model.ProviderID {
			return ai.Model{}, apperr.New(apperr.CodeAIConfig, "Provider tidak memiliki model default proyek.")
		}
	}
	if strings.TrimSpace(model.ProviderID) == "" {
		return ai.Model{}, apperr.New(apperr.CodeAIConfig, "Provider model tidak valid.")
	}
	return model, nil
}
