package mcp

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/uiux"
)

type toolHandler func(ctx context.Context, p *principal, raw json.RawMessage) (map[string]any, error)

func (s *Service) handlers() map[string]toolHandler {
	return map[string]toolHandler{
		"myflow.get_project":          s.handleGetProject,
		"myflow.get_requirements":     s.handleGetRequirements,
		"myflow.get_architecture":     s.handleGetArchitecture,
		"myflow.get_design_tokens":    s.handleGetDesignTokens,
		"myflow.get_ui_spec":          s.handleGetUISpec,
		"myflow.get_selected_node":    s.handleGetSelectedNode,
		"myflow.get_backend_bindings": s.handleGetBackendBindings,
		"myflow.get_project_context":  s.handleGetProjectContext,
		"myflow.get_task":             s.handleGetTask,
		"myflow.update_task_status":   s.handleUpdateTaskStatus,
		"myflow.submit_change_report": s.handleSubmitChangeReport,
	}
}

// CallTool memvalidasi scope, argumen, dan output schema lalu menjalankan tool
// MCP. Setiap pemanggilan dicatat ke audit_logs (tanpa isi rahasia).
func (s *Service) CallTool(ctx context.Context, p *principal, name string, rawArgs json.RawMessage) (map[string]any, error) {
	started := s.now()
	toolName := strings.TrimSpace(name)
	argProject := genericProjectArg(rawArgs)
	auditProject := argProject
	if p != nil && p.ProjectID != "" {
		auditProject = p.ProjectID
	}

	finish := func(res map[string]any, err error) (map[string]any, error) {
		code := ""
		if err != nil {
			code = apperr.From(err).Code
		}
		s.auditToolCall(ctx, p, toolName, auditProject, err == nil, code, s.now().Sub(started))
		return res, err
	}

	spec, ok := s.toolsByName[toolName]
	if !ok {
		return finish(nil, apperr.Newf(apperr.CodeMCPToolNotFound, "Tool MCP tidak dikenal: %s.", toolName))
	}
	if p == nil {
		return finish(nil, apperr.New(apperr.CodeMCPUnauthorized, "Token MCP tidak valid."))
	}
	if !p.canUse(spec.Scope) {
		return finish(nil, apperr.Newf(apperr.CodeMCPForbidden,
			"Scope token tidak mengizinkan tool %s (butuh scope %s).", toolName, spec.Scope).
			WithDetail("tool", toolName).WithDetail("required_scope", spec.Scope))
	}
	if err := spec.validateArgs(rawArgs); err != nil {
		return finish(nil, err)
	}
	h, ok := s.handlers()[toolName]
	if !ok {
		return finish(nil, apperr.Newf(apperr.CodeMCPToolNotFound, "Tool MCP belum diimplementasikan: %s.", toolName))
	}
	res, err := h(ctx, p, rawArgs)
	if err != nil {
		return finish(nil, err)
	}
	if res == nil {
		res = map[string]any{}
	}
	if err := spec.validateOutput(res); err != nil {
		return finish(nil, err)
	}
	return finish(res, nil)
}

func genericProjectArg(raw json.RawMessage) string {
	var probe struct {
		ProjectID string `json:"project_id"`
	}
	if err := json.Unmarshal(raw, &probe); err != nil {
		return ""
	}
	return strings.TrimSpace(probe.ProjectID)
}

func (s *Service) auditToolCall(ctx context.Context, p *principal, tool, projectID string, ok bool, errCode string, dur time.Duration) {
	actor := "mcp"
	tokenID := ""
	if p != nil {
		actor = p.Actor
		tokenID = p.TokenID
	}
	details := map[string]any{
		"tool":        tool,
		"token_id":    tokenID,
		"project_id":  projectID,
		"ok":          ok,
		"duration_ms": dur.Milliseconds(),
	}
	if errCode != "" {
		details["error_code"] = errCode
	}
	entry := audit.Entry{
		Actor: actor, Action: actionMCPToolCall, EntityType: "mcp_tool", EntityID: tool, Details: details,
	}
	// audit_logs.project_id adalah FK; kosongkan bila proyek tidak ada.
	if projectID != "" {
		var one int
		if err := s.deps.DB.QueryRowContext(ctx,
			`SELECT 1 FROM projects WHERE id = ? AND deleted_at IS NULL`, projectID).Scan(&one); err == nil {
			entry.ProjectID = projectID
		}
	}
	if err := audit.Log(ctx, s.deps.DB, entry); err != nil {
		s.logWarn("gagal mencatat audit panggilan MCP", "tool", tool, "error", err.Error())
	}
}

// --- Read tools ---

func (s *Service) handleGetProject(ctx context.Context, p *principal, raw json.RawMessage) (map[string]any, error) {
	var a struct {
		ProjectID string `json:"project_id"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errInvalid("", "Argumen tidak valid.")
	}
	pid, err := s.authorizeProject(p, a.ProjectID)
	if err != nil {
		return nil, err
	}
	return s.ProjectDetail(ctx, pid)
}

func (s *Service) handleGetRequirements(ctx context.Context, p *principal, raw json.RawMessage) (map[string]any, error) {
	var a struct {
		ProjectID string `json:"project_id"`
		Status    string `json:"status"`
		Kind      string `json:"kind"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errInvalid("", "Argumen tidak valid.")
	}
	pid, err := s.authorizeProject(p, a.ProjectID)
	if err != nil {
		return nil, err
	}
	reqs, err := s.deps.Idea.RequirementsList(ctx, pid, strings.TrimSpace(a.Status), strings.TrimSpace(a.Kind))
	if err != nil {
		return nil, err
	}
	stories, err := s.deps.Idea.UserStoriesList(ctx, pid)
	if err != nil {
		return nil, err
	}
	criteria, err := s.deps.Idea.AcceptanceCriteriaList(ctx, pid)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"project_id":          pid,
		"requirements":        nonNilSlice(reqs),
		"user_stories":        nonNilSlice(stories),
		"acceptance_criteria": nonNilSlice(criteria),
	}, nil
}

func (s *Service) handleGetArchitecture(ctx context.Context, p *principal, raw json.RawMessage) (map[string]any, error) {
	var a struct {
		ProjectID string `json:"project_id"`
		Status    string `json:"status"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errInvalid("", "Argumen tidak valid.")
	}
	pid, err := s.authorizeProject(p, a.ProjectID)
	if err != nil {
		return nil, err
	}
	decisions, err := s.deps.Architecture.ListDecisions(ctx, pid, strings.TrimSpace(a.Status))
	if err != nil {
		return nil, err
	}
	modules, err := s.deps.Architecture.ListModules(ctx, pid)
	if err != nil {
		return nil, err
	}
	diagrams, err := s.deps.Architecture.ListDiagrams(ctx, pid)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"project_id": pid,
		"decisions":  nonNilSlice(decisions),
		"modules":    nonNilSlice(modules),
		"diagrams":   nonNilSlice(diagrams),
	}, nil
}

func (s *Service) handleGetDesignTokens(ctx context.Context, p *principal, raw json.RawMessage) (map[string]any, error) {
	var a struct {
		ProjectID string `json:"project_id"`
		Category  string `json:"category"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errInvalid("", "Argumen tidak valid.")
	}
	pid, err := s.authorizeProject(p, a.ProjectID)
	if err != nil {
		return nil, err
	}
	tokens, err := s.deps.Design.ListTokens(ctx, pid)
	if err != nil {
		return nil, err
	}
	category := strings.TrimSpace(a.Category)
	out := make([]any, 0, len(tokens))
	for _, t := range tokens {
		if category == "" || t.Category == category {
			out = append(out, t)
		}
	}
	return map[string]any{"project_id": pid, "tokens": out}, nil
}

type uiPageSpec struct {
	Page         uiux.Page          `json:"page"`
	Nodes        []uiux.Node        `json:"nodes"`
	States       []uiux.NodeState   `json:"states"`
	Interactions []uiux.Interaction `json:"interactions"`
}

func (s *Service) handleGetUISpec(ctx context.Context, p *principal, raw json.RawMessage) (map[string]any, error) {
	var a struct {
		ProjectID string `json:"project_id"`
		PageID    string `json:"page_id"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errInvalid("", "Argumen tidak valid.")
	}
	pid, err := s.authorizeProject(p, a.ProjectID)
	if err != nil {
		return nil, err
	}
	pages, err := s.deps.UIUX.ListPages(ctx, pid)
	if err != nil {
		return nil, err
	}
	pageID := strings.TrimSpace(a.PageID)
	if pageID != "" {
		found := false
		for _, pg := range pages {
			if pg.ID == pageID {
				found = true
				break
			}
		}
		if !found {
			return nil, apperr.New(apperr.CodeDBNotFound, "Halaman UI tidak ditemukan.")
		}
	}
	out := make([]uiPageSpec, 0, len(pages))
	for _, pg := range pages {
		if pageID != "" && pg.ID != pageID {
			continue
		}
		detail, err := s.deps.UIUX.GetPage(ctx, pid, pg.ID)
		if err != nil {
			return nil, err
		}
		pageCopy := detail.Page
		pageCopy.HTML = ""
		out = append(out, uiPageSpec{
			Page: pageCopy, Nodes: nonNilSlice(detail.Nodes),
			States: nonNilSlice(detail.States), Interactions: nonNilSlice(detail.Interactions),
		})
	}
	return map[string]any{"project_id": pid, "pages": out}, nil
}

func (s *Service) handleGetSelectedNode(ctx context.Context, p *principal, raw json.RawMessage) (map[string]any, error) {
	var a struct {
		ProjectID string `json:"project_id"`
		NodeKey   string `json:"node_key"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errInvalid("", "Argumen tidak valid.")
	}
	pid, err := s.authorizeProject(p, a.ProjectID)
	if err != nil {
		return nil, err
	}
	nodeKey := strings.TrimSpace(a.NodeKey)
	var nodeID, pageID string
	err = s.deps.DB.QueryRowContext(ctx, `
		SELECT n.id, n.page_id FROM ui_nodes n
		JOIN ui_pages pg ON pg.id = n.page_id AND pg.project_id = n.project_id
		WHERE n.project_id = ? AND n.node_key = ?`, pid, nodeKey).Scan(&nodeID, &pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.New(apperr.CodeDBNotFound, "Node UI tidak ditemukan untuk node_key tersebut.")
	}
	if err != nil {
		return nil, apperr.New(apperr.CodeDBError, "Gagal membaca node UI.")
	}
	detail, err := s.deps.UIUX.GetPage(ctx, pid, pageID)
	if err != nil {
		return nil, err
	}
	var node *uiux.Node
	for i := range detail.Nodes {
		if detail.Nodes[i].ID == nodeID {
			node = &detail.Nodes[i]
			break
		}
	}
	if node == nil {
		return nil, apperr.New(apperr.CodeDBNotFound, "Node UI tidak ditemukan.")
	}
	states, err := s.deps.UIUX.ListStates(ctx, pid, nodeID)
	if err != nil {
		return nil, err
	}
	interactions, err := s.deps.UIUX.ListInteractions(ctx, pid, nodeID)
	if err != nil {
		return nil, err
	}
	relations, err := s.deps.UIUX.ListNodeRelations(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	bindings, err := s.deps.Backend.ListBindings(ctx, pid, nodeID)
	if err != nil {
		return nil, err
	}
	pageCopy := detail.Page
	pageCopy.HTML = ""
	return map[string]any{
		"project_id":   pid,
		"node_key":     nodeKey,
		"node":         node,
		"page":         pageCopy,
		"states":       nonNilSlice(states),
		"interactions": nonNilSlice(interactions),
		"relations":    nonNilSlice(relations),
		"bindings":     nonNilSlice(bindings),
	}, nil
}

func (s *Service) handleGetBackendBindings(ctx context.Context, p *principal, raw json.RawMessage) (map[string]any, error) {
	var a struct {
		ProjectID string `json:"project_id"`
		NodeID    string `json:"node_id"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errInvalid("", "Argumen tidak valid.")
	}
	pid, err := s.authorizeProject(p, a.ProjectID)
	if err != nil {
		return nil, err
	}
	bindings, err := s.deps.Backend.ListBindings(ctx, pid, strings.TrimSpace(a.NodeID))
	if err != nil {
		return nil, err
	}
	return map[string]any{"project_id": pid, "bindings": nonNilSlice(bindings)}, nil
}

func (s *Service) handleGetProjectContext(ctx context.Context, p *principal, raw json.RawMessage) (map[string]any, error) {
	var a struct {
		ProjectID   string `json:"project_id"`
		Instruction string `json:"instruction"`
		TaskType    string `json:"task_type"`
		NodeKey     string `json:"node_key"`
		PageID      string `json:"page_id"`
		MaxTokens   int    `json:"max_tokens"`
		Language    string `json:"language"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errInvalid("", "Argumen tidak valid.")
	}
	pid, err := s.authorizeProject(p, a.ProjectID)
	if err != nil {
		return nil, err
	}
	return s.ProjectContext(ctx, pid, ProjectContextOptions{
		Instruction: a.Instruction,
		TaskType:    a.TaskType,
		NodeKey:     a.NodeKey,
		PageID:      a.PageID,
		Language:    a.Language,
		MaxTokens:   a.MaxTokens,
	})
}

func (s *Service) handleGetTask(ctx context.Context, p *principal, raw json.RawMessage) (map[string]any, error) {
	var a struct {
		ProjectID string `json:"project_id"`
		TaskID    string `json:"task_id"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errInvalid("", "Argumen tidak valid.")
	}
	pid, err := s.authorizeProject(p, a.ProjectID)
	if err != nil {
		return nil, err
	}
	return s.TaskDetail(ctx, pid, a.TaskID)
}

// --- Write tools ---

func (s *Service) handleUpdateTaskStatus(ctx context.Context, p *principal, raw json.RawMessage) (map[string]any, error) {
	var a struct {
		ProjectID string `json:"project_id"`
		TaskID    string `json:"task_id"`
		Status    string `json:"status"`
		Summary   string `json:"summary"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errInvalid("", "Argumen tidak valid.")
	}
	pid, err := s.authorizeProject(p, a.ProjectID)
	if err != nil {
		return nil, err
	}
	task, err := s.deps.Tasks.UpdateExternalTaskStatus(ctx, pid, strings.TrimSpace(a.TaskID), a.Status, a.Summary, p.Actor)
	if err != nil {
		return nil, err
	}
	return map[string]any{"project_id": pid, "task": task}, nil
}

func (s *Service) handleSubmitChangeReport(ctx context.Context, p *principal, raw json.RawMessage) (map[string]any, error) {
	var a struct {
		ProjectID    string           `json:"project_id"`
		TaskID       string           `json:"task_id"`
		Summary      string           `json:"summary"`
		ChangedFiles []string         `json:"changed_files"`
		TestResults  []map[string]any `json:"test_results"`
	}
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, errInvalid("", "Argumen tidak valid.")
	}
	pid, err := s.authorizeProject(p, a.ProjectID)
	if err != nil {
		return nil, err
	}
	task, err := s.deps.Tasks.SubmitChangeReport(ctx, pid, strings.TrimSpace(a.TaskID), tasks.ChangeReport{
		Summary: a.Summary, ChangedFiles: a.ChangedFiles, TestResults: a.TestResults,
	})
	if err != nil {
		return nil, err
	}
	detail, err := s.deps.Tasks.GetTask(ctx, pid, task.ID)
	if err != nil {
		return nil, err
	}
	var lastEvent map[string]any
	for i := len(detail.Events) - 1; i >= 0; i-- {
		if detail.Events[i].Type == "change_report" {
			ev := detail.Events[i]
			lastEvent = map[string]any{"id": ev.ID, "seq": ev.Seq, "type": ev.Type, "created_at": ev.CreatedAt}
			break
		}
	}
	if lastEvent == nil {
		return nil, apperr.New(apperr.CodeAppInternal, "Event laporan perubahan tidak ditemukan.")
	}
	taskCopy := task
	taskCopy.ContextJSON = ""
	return map[string]any{"project_id": pid, "task": taskCopy, "event": lastEvent}, nil
}

// nonNilSlice memastikan slice kosong dikodekan sebagai [] (bukan null).
func nonNilSlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
