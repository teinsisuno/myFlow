package idea

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"myflow/internal/db"
	"myflow/internal/knowledge"
)

// Idea adalah isi project_ideas untuk satu proyek. Status dihitung:
// "complete" bila keempat field wajib terisi, selain itu "draft".
type Idea struct {
	ID                        string `json:"id"`
	ProjectID                 string `json:"projectId"`
	WhatToBuild               string `json:"whatToBuild"`
	Problem                   string `json:"problem"`
	Solution                  string `json:"solution"`
	ExpectedOutcome           string `json:"expectedOutcome"`
	Description               string `json:"description"`
	TargetUsers               string `json:"targetUsers"`
	BusinessObjectives        string `json:"businessObjectives"`
	Scope                     string `json:"scope"`
	OutOfScope                string `json:"outOfScope"`
	Constraints               string `json:"constraints"`
	Assumptions               string `json:"assumptions"`
	Risks                     string `json:"risks"`
	FunctionalRequirements    string `json:"functionalRequirements"`
	NonFunctionalRequirements string `json:"nonFunctionalRequirements"`
	Status                    string `json:"status"`
	CreatedAt                 string `json:"createdAt"`
	UpdatedAt                 string `json:"updatedAt"`
}

// IdeaInput adalah input penyimpanan The Idea. Field wajib boleh kosong saat
// draft autosave; kelengkapan tercermin di Idea.Status.
type IdeaInput struct {
	WhatToBuild               string `json:"whatToBuild"`
	Problem                   string `json:"problem"`
	Solution                  string `json:"solution"`
	ExpectedOutcome           string `json:"expectedOutcome"`
	Description               string `json:"description"`
	TargetUsers               string `json:"targetUsers"`
	BusinessObjectives        string `json:"businessObjectives"`
	Scope                     string `json:"scope"`
	OutOfScope                string `json:"outOfScope"`
	Constraints               string `json:"constraints"`
	Assumptions               string `json:"assumptions"`
	Risks                     string `json:"risks"`
	FunctionalRequirements    string `json:"functionalRequirements"`
	NonFunctionalRequirements string `json:"nonFunctionalRequirements"`
}

const ideaSelect = `
	SELECT id, project_id, what_to_build, problem, solution, expected_outcome,
	       description, target_users, business_objectives, scope, out_of_scope,
	       constraints, assumptions, risks, functional_requirements,
	       non_functional_requirements, created_at, updated_at
	FROM project_ideas`

func computeIdeaStatus(i *Idea) string {
	for _, v := range []string{i.WhatToBuild, i.Problem, i.Solution, i.ExpectedOutcome} {
		if strings.TrimSpace(v) == "" {
			return IdeaStatusDraft
		}
	}
	return IdeaStatusComplete
}

// GetIdea mengembalikan idea proyek. Bila belum pernah disimpan, mengembalikan
// draft kosong (bukan error) selama proyek ada dan tidak soft-deleted.
func (s *Service) GetIdea(ctx context.Context, projectID string) (Idea, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Idea{}, err
	}
	var i Idea
	err := s.db.QueryRowContext(ctx, ideaSelect+` WHERE project_id = ?`, projectID).Scan(
		&i.ID, &i.ProjectID, &i.WhatToBuild, &i.Problem, &i.Solution, &i.ExpectedOutcome,
		&i.Description, &i.TargetUsers, &i.BusinessObjectives, &i.Scope, &i.OutOfScope,
		&i.Constraints, &i.Assumptions, &i.Risks, &i.FunctionalRequirements,
		&i.NonFunctionalRequirements, &i.CreatedAt, &i.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Idea{ProjectID: projectID, Status: IdeaStatusDraft}, nil
	}
	if err != nil {
		return Idea{}, db.MapError(err)
	}
	i.Status = computeIdeaStatus(&i)
	return i, nil
}

// SaveIdea melakukan upsert idea proyek (satu baris per proyek).
func (s *Service) SaveIdea(ctx context.Context, projectID string, input IdeaInput) (Idea, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Idea{}, err
	}

	var v IdeaInput
	assign := func(name string, raw string, dst *string) error {
		val, err := trimField(raw, name, maxIdeaFieldLen)
		if err != nil {
			return err
		}
		*dst = val
		return nil
	}
	if err := assign("whatToBuild", input.WhatToBuild, &v.WhatToBuild); err != nil {
		return Idea{}, err
	}
	if err := assign("problem", input.Problem, &v.Problem); err != nil {
		return Idea{}, err
	}
	if err := assign("solution", input.Solution, &v.Solution); err != nil {
		return Idea{}, err
	}
	if err := assign("expectedOutcome", input.ExpectedOutcome, &v.ExpectedOutcome); err != nil {
		return Idea{}, err
	}
	if err := assign("description", input.Description, &v.Description); err != nil {
		return Idea{}, err
	}
	if err := assign("targetUsers", input.TargetUsers, &v.TargetUsers); err != nil {
		return Idea{}, err
	}
	if err := assign("businessObjectives", input.BusinessObjectives, &v.BusinessObjectives); err != nil {
		return Idea{}, err
	}
	if err := assign("scope", input.Scope, &v.Scope); err != nil {
		return Idea{}, err
	}
	if err := assign("outOfScope", input.OutOfScope, &v.OutOfScope); err != nil {
		return Idea{}, err
	}
	if err := assign("constraints", input.Constraints, &v.Constraints); err != nil {
		return Idea{}, err
	}
	if err := assign("assumptions", input.Assumptions, &v.Assumptions); err != nil {
		return Idea{}, err
	}
	if err := assign("risks", input.Risks, &v.Risks); err != nil {
		return Idea{}, err
	}
	if err := assign("functionalRequirements", input.FunctionalRequirements, &v.FunctionalRequirements); err != nil {
		return Idea{}, err
	}
	if err := assign("nonFunctionalRequirements", input.NonFunctionalRequirements, &v.NonFunctionalRequirements); err != nil {
		return Idea{}, err
	}

	now := db.NowUTC()
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO project_ideas(
				id, project_id, what_to_build, problem, solution, expected_outcome,
				description, target_users, business_objectives, scope, out_of_scope,
				constraints, assumptions, risks, functional_requirements,
				non_functional_requirements, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(project_id) DO UPDATE SET
				what_to_build = excluded.what_to_build,
				problem = excluded.problem,
				solution = excluded.solution,
				expected_outcome = excluded.expected_outcome,
				description = excluded.description,
				target_users = excluded.target_users,
				business_objectives = excluded.business_objectives,
				scope = excluded.scope,
				out_of_scope = excluded.out_of_scope,
				constraints = excluded.constraints,
				assumptions = excluded.assumptions,
				risks = excluded.risks,
				functional_requirements = excluded.functional_requirements,
				non_functional_requirements = excluded.non_functional_requirements,
				updated_at = excluded.updated_at`,
			db.NewID(), projectID, v.WhatToBuild, v.Problem, v.Solution, v.ExpectedOutcome,
			v.Description, v.TargetUsers, v.BusinessObjectives, v.Scope, v.OutOfScope,
			v.Constraints, v.Assumptions, v.Risks, v.FunctionalRequirements,
			v.NonFunctionalRequirements, now, now)
		if err != nil {
			return db.MapError(err)
		}
		return nil
	})
	if err != nil {
		return Idea{}, err
	}
	saved, err := s.GetIdea(ctx, projectID)
	if err != nil {
		return Idea{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityIdea, saved.ID)
	return saved, nil
}
