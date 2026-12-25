package tasks

import (
	"context"
	"encoding/json"
	"strings"

	"myflow/internal/ai"
	"myflow/internal/ai/providers"
	"myflow/internal/db"
)

// recordUsage menyimpan satu baris ai_usage_records untuk task.
func (m *Manager) recordUsage(ctx context.Context, projectID, taskID, providerID, modelName string, usage providers.Usage, cost float64) error {
	total := usage.TotalTokens
	if total == 0 {
		total = usage.PromptTokens + usage.CompletionTokens
	}
	_ = total // total dihitung ulang saat ringkasan; kolom menyimpan prompt/completion
	var taskParam any
	if taskID != "" {
		taskParam = taskID
	}
	var providerParam any
	if providerID != "" {
		providerParam = providerID
	}
	_, err := m.db.ExecContext(ctx, `
		INSERT INTO ai_usage_records(id, project_id, task_id, provider_id, model_id, prompt_tokens, completion_tokens, cost, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		db.NewID(), projectID, taskParam, providerParam, modelName,
		usage.PromptTokens, usage.CompletionTokens, cost, db.NowUTC())
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

func numericCost(cost map[string]any, keys ...string) (float64, bool) {
	if cost == nil {
		return 0, false
	}
	for _, key := range keys {
		v, ok := cost[key]
		if !ok {
			continue
		}
		switch n := v.(type) {
		case float64:
			return n, true
		case int:
			return float64(n), true
		case int64:
			return float64(n), true
		case json.Number:
			if f, err := n.Float64(); err == nil {
				return f, true
			}
		}
	}
	return 0, false
}

// costForUsage menghitung perkiraan biaya bila cost_json model memuat tarif
// per 1 juta token: input_per_1m/output_per_1m atau input/output.
func costForUsage(model ai.Model, usage providers.Usage) float64 {
	inRate, okIn := numericCost(model.Cost, "input_per_1m", "input")
	outRate, okOut := numericCost(model.Cost, "output_per_1m", "output")
	if !okIn && !okOut {
		return 0
	}
	cost := float64(usage.PromptTokens)/1e6*inRate + float64(usage.CompletionTokens)/1e6*outRate
	if cost < 0 {
		return 0
	}
	return cost
}

// UsageSummary merangkum ai_usage_records proyek.
func (m *Manager) UsageSummary(ctx context.Context, projectID string) (UsageSummary, error) {
	projectID = strings.TrimSpace(projectID)
	if err := ensureProject(ctx, m.db, projectID); err != nil {
		return UsageSummary{}, err
	}
	var count, prompt, completion int
	var cost float64
	if err := m.db.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(SUM(prompt_tokens), 0), COALESCE(SUM(completion_tokens), 0), COALESCE(SUM(cost), 0)
		FROM ai_usage_records WHERE project_id = ?`, projectID).Scan(&count, &prompt, &completion, &cost); err != nil {
		return UsageSummary{}, db.MapError(err)
	}
	return UsageSummary{
		ProjectID:        projectID,
		TotalRequests:    count,
		PromptTokens:     prompt,
		CompletionTokens: completion,
		TotalTokens:      prompt + completion,
		Cost:             cost,
	}, nil
}
