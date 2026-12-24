package projects

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"myflow/internal/audit"
	"myflow/internal/db"
)

// ProgressItem adalah satu butir checklist Overall Progress (PRD §4.2).
type ProgressItem struct {
	Key      string `json:"key"`
	Weight   int    `json:"weight"`
	Achieved bool   `json:"achieved"`
}

// ArchitectureStatus merangkum status keputusan arsitektur.
type ArchitectureStatus struct {
	Decisions int `json:"decisions"`
	Locked    int `json:"locked"`
}

// DesignSystemStatus merangkum token & komponen design system.
type DesignSystemStatus struct {
	Tokens     int `json:"tokens"`
	Components int `json:"components"`
}

// UIUXStatus merangkum halaman & node UI/UX.
type UIUXStatus struct {
	Pages           int `json:"pages"`
	Nodes           int `json:"nodes"`
	MissingNodeKeys int `json:"missingNodeKeys"`
}

// BackendStatus merangkum endpoint & binding backend.
type BackendStatus struct {
	Endpoints         int `json:"endpoints"`
	Bindings          int `json:"bindings"`
	ConnectedBindings int `json:"connectedBindings"`
}

// AIStatus merangkum task AI proyek.
type AIStatus struct {
	Tasks           int `json:"tasks"`
	Running         int `json:"running"`
	WaitingApproval int `json:"waitingApproval"`
	Completed       int `json:"completed"`
}

// GitStatus merangkum repo & commit Git yang terdeteksi.
type GitStatus struct {
	Repositories int `json:"repositories"`
	Commits      int `json:"commits"`
}

// DashboardSummary adalah data nyata untuk widget Dashboard (PRD §4.2).
type DashboardSummary struct {
	ActiveProjects   int                `json:"activeProjects"`
	OverallProgress  int                `json:"overallProgress"`
	Checklist        []ProgressItem     `json:"checklist"`
	Architecture     ArchitectureStatus `json:"architecture"`
	DesignSystem     DesignSystemStatus `json:"designSystem"`
	UIUX             UIUXStatus         `json:"uiux"`
	Backend          BackendStatus      `json:"backend"`
	AI               AIStatus           `json:"ai"`
	Git              GitStatus          `json:"git"`
	RecentActivities []Activity         `json:"recentActivities"`
	OpenIssues       int                `json:"openIssues"`
}

func (s *Service) countInt(ctx context.Context, query string, args ...any) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		return 0, db.MapError(err)
	}
	return n, nil
}

// ideaComplete: keempat field wajib project_ideas terisi (non-spasi).
func (s *Service) ideaComplete(ctx context.Context, projectID string) (bool, error) {
	var what, problem, solution, outcome string
	err := s.db.QueryRowContext(ctx,
		`SELECT what_to_build, problem, solution, expected_outcome FROM project_ideas WHERE project_id = ?`,
		projectID).Scan(&what, &problem, &solution, &outcome)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, db.MapError(err)
	}
	for _, v := range []string{what, problem, solution, outcome} {
		if strings.TrimSpace(v) == "" {
			return false, nil
		}
	}
	return true, nil
}

// DashboardSummary menghitung seluruh widget dashboard dari data aktual proyek.
// Rumus Overall Progress deterministik mengikuti bobot PRD §4.2.
func (s *Service) DashboardSummary(ctx context.Context, projectID string) (DashboardSummary, error) {
	if _, err := s.loadProject(ctx, projectID, false); err != nil {
		return DashboardSummary{}, err
	}

	sum := DashboardSummary{
		Checklist:        make([]ProgressItem, 0, 8),
		RecentActivities: make([]Activity, 0),
	}
	var err error

	if sum.ActiveProjects, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM projects WHERE deleted_at IS NULL AND status = 'active'`); err != nil {
		return DashboardSummary{}, err
	}

	ideaOK, err := s.ideaComplete(ctx, projectID)
	if err != nil {
		return DashboardSummary{}, err
	}
	reqApproved, err := s.countInt(ctx,
		`SELECT COUNT(*) FROM requirements WHERE project_id = ? AND status = 'approved'`, projectID)
	if err != nil {
		return DashboardSummary{}, err
	}
	if sum.Architecture.Decisions, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM architecture_decisions WHERE project_id = ?`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.Architecture.Locked, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM architecture_decisions WHERE project_id = ? AND status = 'locked'`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.DesignSystem.Tokens, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM design_tokens WHERE project_id = ?`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.DesignSystem.Components, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM design_components WHERE project_id = ?`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.UIUX.Pages, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM ui_pages WHERE project_id = ?`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.UIUX.Nodes, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM ui_nodes WHERE project_id = ?`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.UIUX.MissingNodeKeys, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM ui_nodes WHERE project_id = ? AND (node_key IS NULL OR TRIM(node_key) = '')`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.Backend.Endpoints, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM api_endpoints WHERE project_id = ?`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.Backend.Bindings, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM backend_bindings WHERE project_id = ?`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.Backend.ConnectedBindings, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM backend_bindings WHERE project_id = ? AND node_id IS NOT NULL`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.AI.Tasks, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM ai_tasks WHERE project_id = ?`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.AI.Running, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM ai_tasks WHERE project_id = ? AND status = 'running'`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.AI.WaitingApproval, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM ai_tasks WHERE project_id = ? AND status = 'waiting_approval'`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.AI.Completed, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM ai_tasks WHERE project_id = ? AND status = 'completed'`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.Git.Repositories, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM git_repositories WHERE project_id = ?`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.Git.Commits, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM git_commits WHERE project_id = ?`, projectID); err != nil {
		return DashboardSummary{}, err
	}
	if sum.OpenIssues, err = s.countInt(ctx,
		`SELECT COUNT(*) FROM debug_logs WHERE project_id = ? AND resolution_status = 'open'`, projectID); err != nil {
		return DashboardSummary{}, err
	}

	activities, err := audit.List(ctx, s.db, audit.Filter{ProjectID: projectID, Limit: 10})
	if err != nil {
		return DashboardSummary{}, err
	}
	for _, a := range activities {
		sum.RecentActivities = append(sum.RecentActivities, Activity{
			ID:         a.ID,
			Actor:      a.Actor,
			Action:     a.Action,
			EntityType: a.EntityType,
			EntityID:   a.EntityID,
			CreatedAt:  a.CreatedAt,
		})
	}

	// Checklist Overall Progress — bobot total 100 (PRD §4.2).
	checks := []struct {
		key      string
		weight   int
		achieved bool
	}{
		{"idea", 10, ideaOK},
		{"requirements", 10, reqApproved >= 1},
		{"architecture", 10, sum.Architecture.Locked >= 1},
		{"designSystem", 10, sum.DesignSystem.Tokens >= 1 && sum.DesignSystem.Components >= 1},
		{"uiux", 20, sum.UIUX.Pages >= 1 && sum.UIUX.MissingNodeKeys == 0},
		{"backend", 15, sum.Backend.ConnectedBindings >= 1},
		{"aiTasks", 15, sum.AI.Completed >= 1},
		{"git", 10, sum.Git.Repositories >= 1 && sum.Git.Commits >= 1},
	}
	for _, c := range checks {
		sum.Checklist = append(sum.Checklist, ProgressItem{Key: c.key, Weight: c.weight, Achieved: c.achieved})
		if c.achieved {
			sum.OverallProgress += c.weight
		}
	}
	return sum, nil
}
