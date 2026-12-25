package mcp

import (
	"context"
	"encoding/json"
	"strings"

	aicontext "myflow/internal/ai/context"
	"myflow/internal/apperr"
	"myflow/internal/projects"
)

// ProjectContextOptions adalah opsi penyusunan project context (dipakai tool
// MCP myflow.get_project_context dan Local API agar logikanya sama).
type ProjectContextOptions struct {
	Instruction string
	TaskType    string
	NodeKey     string
	PageID      string
	Language    string
	MaxTokens   int
}

// ListProjects mengembalikan daftar proyek non-deleted (dipakai Local API).
func (s *Service) ListProjects(ctx context.Context, status string) ([]projects.Project, error) {
	return s.deps.Projects.List(ctx, status)
}

// ProjectDetail mengembalikan metadata proyek + settings untuk respons MCP /
// Local API (tanpa duplikasi logika).
func (s *Service) ProjectDetail(ctx context.Context, projectID string) (map[string]any, error) {
	detail, err := s.deps.Projects.Get(ctx, strings.TrimSpace(projectID))
	if err != nil {
		return nil, err
	}
	return map[string]any{"project": detail.Project, "settings": detail.Settings}, nil
}

// ProjectContext menyusun project context kanonik ber-hash lewat Context
// Compiler. Dipakai MCP dan Local API.
func (s *Service) ProjectContext(ctx context.Context, projectID string, opts ProjectContextOptions) (map[string]any, error) {
	pid := strings.TrimSpace(projectID)
	taskType := strings.TrimSpace(opts.TaskType)
	if taskType == "" {
		taskType = "mcp_context"
	}
	instruction := strings.TrimSpace(opts.Instruction)
	if instruction == "" {
		instruction = "Agent eksternal meminta konteks proyek melalui MyFlow."
	}
	language := strings.TrimSpace(opts.Language)
	if language == "" {
		language = "id"
	}
	compiled, err := s.deps.Compiler.Compile(ctx, aicontext.CompileRequest{
		ProjectID:   pid,
		TaskType:    taskType,
		Instruction: instruction,
		NodeKey:     strings.TrimSpace(opts.NodeKey),
		PageID:      strings.TrimSpace(opts.PageID),
		Language:    language,
		MaxTokens:   opts.MaxTokens,
	})
	if err != nil {
		return nil, err
	}
	canon, err := aicontext.CanonicalJSON(compiled)
	if err != nil {
		return nil, err
	}
	var ctxObj map[string]any
	if err := json.Unmarshal([]byte(canon), &ctxObj); err != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "Konteks proyek tidak dapat dibaca kembali", err)
	}
	if strings.TrimSpace(compiled.ContextHash) == "" {
		return nil, apperr.New(apperr.CodeAppInternal, "Context Compiler tidak menghasilkan context hash.")
	}
	packs := make([]map[string]any, 0, len(compiled.Packs))
	for i, pk := range compiled.Packs {
		idx := pk.Index
		if idx == 0 {
			idx = i + 1
		}
		packs = append(packs, map[string]any{
			"index":        idx,
			"pack_id":      pk.PackID,
			"context_hash": pk.ContextHash,
			"tokens":       pk.Tokens,
		})
	}
	return map[string]any{
		"project_id":   pid,
		"context_hash": compiled.ContextHash,
		"context":      ctxObj,
		"packs":        packs,
	}, nil
}

// TaskDetail mengembalikan detail task (task, events, approvals) tanpa
// contextJson, dipakai MCP dan Local API.
func (s *Service) TaskDetail(ctx context.Context, projectID, taskID string) (map[string]any, error) {
	pid := strings.TrimSpace(projectID)
	detail, err := s.deps.Tasks.GetTask(ctx, pid, strings.TrimSpace(taskID))
	if err != nil {
		return nil, err
	}
	taskCopy := detail.Task
	taskCopy.ContextJSON = ""
	return map[string]any{
		"project_id": pid,
		"task":       taskCopy,
		"events":     nonNilSlice(detail.Events),
		"approvals":  nonNilSlice(detail.Approvals),
	}, nil
}
