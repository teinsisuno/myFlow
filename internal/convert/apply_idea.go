package convert

import (
	"context"
	"strings"

	"myflow/internal/idea"
)

// applyIdea mengisi The Idea proyek: field kosong diisi dari hasil AI, field
// yang sudah berisi (mis. disunting pengguna) dipertahankan.
func (s *Service) applyIdea(ctx context.Context, projectID string, out ideaOutput) (applyResult, error) {
	cur, err := s.idea.GetIdea(ctx, projectID)
	if err != nil {
		return applyResult{}, err
	}
	filled, kept := 0, 0
	merge := func(existing, generated string) string {
		if strings.TrimSpace(existing) != "" {
			kept++
			return existing
		}
		if strings.TrimSpace(generated) != "" {
			filled++
		}
		return generated
	}
	input := idea.IdeaInput{
		WhatToBuild:               merge(cur.WhatToBuild, out.WhatToBuild),
		Problem:                   merge(cur.Problem, out.Problem),
		Solution:                  merge(cur.Solution, out.Solution),
		ExpectedOutcome:           merge(cur.ExpectedOutcome, out.ExpectedOutcome),
		Description:               merge(cur.Description, out.Description),
		TargetUsers:               merge(cur.TargetUsers, out.TargetUsers),
		BusinessObjectives:        merge(cur.BusinessObjectives, out.BusinessObjectives),
		Scope:                     merge(cur.Scope, out.Scope),
		OutOfScope:                merge(cur.OutOfScope, out.OutOfScope),
		Constraints:               merge(cur.Constraints, out.Constraints),
		Assumptions:               merge(cur.Assumptions, out.Assumptions),
		Risks:                     merge(cur.Risks, out.Risks),
		FunctionalRequirements:    cur.FunctionalRequirements,
		NonFunctionalRequirements: cur.NonFunctionalRequirements,
	}
	saved, err := s.idea.SaveIdea(ctx, projectID, input)
	if err != nil {
		return applyResult{}, err
	}
	return applyResult{
		Summary:  map[string]any{"filled": filled, "kept": kept},
		Module:   ModuleIdea,
		Pointers: pointerRows("project_idea", saved.ID, out.Pointers),
	}, nil
}
