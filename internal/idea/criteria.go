package idea

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/knowledge"
)

// AcceptanceCriterion adalah acceptance criteria Given/When/Then (tabel
// acceptance_criteria). Relasi requirement_id dan story_id opsional; AC boleh
// terhubung ke salah satu, keduanya, atau berdiri sendiri.
type AcceptanceCriterion struct {
	ID            string `json:"id"`
	ProjectID     string `json:"projectId"`
	RequirementID string `json:"requirementId"`
	StoryID       string `json:"storyId"`
	Given         string `json:"given"`
	When          string `json:"when"`
	Then          string `json:"then"`
	Status        string `json:"status"`
	Source        string `json:"source"`
	Version       int    `json:"version"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// AcceptanceCriterionInput adalah input pembuatan acceptance criteria.
type AcceptanceCriterionInput struct {
	RequirementID string `json:"requirementId"`
	StoryID       string `json:"storyId"`
	Given         string `json:"given"`
	When          string `json:"when"`
	Then          string `json:"then"`
	Source        string `json:"source"`
}

// AcceptanceCriterionUpdateInput adalah input perubahan acceptance criteria.
// Status kosong berarti status dipertahankan.
type AcceptanceCriterionUpdateInput struct {
	RequirementID string `json:"requirementId"`
	StoryID       string `json:"storyId"`
	Given         string `json:"given"`
	When          string `json:"when"`
	Then          string `json:"then"`
	Status        string `json:"status"`
}

const acceptanceCriterionSelect = `
	SELECT id, project_id, COALESCE(requirement_id, ''), COALESCE(story_id, ''),
	       given_text, when_text, then_text, status, source, version, created_at, updated_at
	FROM acceptance_criteria`

func scanAcceptanceCriterion(row scanner) (AcceptanceCriterion, error) {
	var a AcceptanceCriterion
	err := row.Scan(&a.ID, &a.ProjectID, &a.RequirementID, &a.StoryID, &a.Given, &a.When,
		&a.Then, &a.Status, &a.Source, &a.Version, &a.CreatedAt, &a.UpdatedAt)
	return a, err
}

// ensureStoryInProject memvalidasi story_id opsional milik proyek.
func ensureStoryInProject(ctx context.Context, q rowQuerier, projectID, storyID string) error {
	if strings.TrimSpace(storyID) == "" {
		return nil
	}
	var one int
	err := q.QueryRowContext(ctx,
		`SELECT 1 FROM user_stories WHERE id = ? AND project_id = ?`, storyID, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return errInvalidField("storyId", "User story tidak ditemukan di proyek ini.")
	}
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

type criterionFields struct {
	requirementID string
	storyID       string
	given         string
	when          string
	then          string
}

func normalizeCriterionFields(requirementID, storyID, given, when, then string) (criterionFields, error) {
	var f criterionFields
	var err error
	f.requirementID = strings.TrimSpace(requirementID)
	f.storyID = strings.TrimSpace(storyID)
	if f.given, err = requireField(given, "given", maxShortTextLen); err != nil {
		return f, err
	}
	if f.when, err = requireField(when, "when", maxShortTextLen); err != nil {
		return f, err
	}
	if f.then, err = requireField(then, "then", maxShortTextLen); err != nil {
		return f, err
	}
	return f, nil
}

// AcceptanceCriteriaList mengembalikan seluruh acceptance criteria proyek.
func (s *Service) AcceptanceCriteriaList(ctx context.Context, projectID string) ([]AcceptanceCriterion, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		acceptanceCriterionSelect+` WHERE project_id = ? ORDER BY created_at ASC, rowid ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	list := make([]AcceptanceCriterion, 0)
	for rows.Next() {
		a, err := scanAcceptanceCriterion(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// CreateAcceptanceCriterion membuat acceptance criteria baru berstatus draft,
// version 1 (termasuk draft AI).
func (s *Service) CreateAcceptanceCriterion(ctx context.Context, projectID string, input AcceptanceCriterionInput) (AcceptanceCriterion, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return AcceptanceCriterion{}, err
	}
	f, err := normalizeCriterionFields(input.RequirementID, input.StoryID, input.Given, input.When, input.Then)
	if err != nil {
		return AcceptanceCriterion{}, err
	}
	source, err := normalizeSource(input.Source)
	if err != nil {
		return AcceptanceCriterion{}, err
	}

	id := db.NewID()
	now := db.NowUTC()
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := ensureRequirementInProject(ctx, tx, projectID, f.requirementID); err != nil {
			return err
		}
		if err := ensureStoryInProject(ctx, tx, projectID, f.storyID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO acceptance_criteria(id, project_id, requirement_id, story_id,
				given_text, when_text, then_text, status, source, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			id, projectID, boolNullString(f.requirementID), boolNullString(f.storyID),
			f.given, f.when, f.then, StatusDraft, source, now, now); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "acceptance_criterion.create",
			EntityType: "acceptance_criterion",
			EntityID:   id,
			Details: map[string]any{
				"source": source, "version": 1, "then": f.then,
				"requirement_id": f.requirementID, "story_id": f.storyID,
			},
		})
	})
	if err != nil {
		return AcceptanceCriterion{}, err
	}
	created := AcceptanceCriterion{
		ID: id, ProjectID: projectID, RequirementID: f.requirementID, StoryID: f.storyID,
		Given: f.given, When: f.when, Then: f.then, Status: StatusDraft, Source: source,
		Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityAcceptanceCriterion, id)
	return created, nil
}

// UpdateAcceptanceCriterion mengubah konten, relasi, dan/atau status AC.
func (s *Service) UpdateAcceptanceCriterion(ctx context.Context, projectID, id string, input AcceptanceCriterionUpdateInput) (AcceptanceCriterion, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return AcceptanceCriterion{}, err
	}
	f, err := normalizeCriterionFields(input.RequirementID, input.StoryID, input.Given, input.When, input.Then)
	if err != nil {
		return AcceptanceCriterion{}, err
	}
	targetStatus := strings.ToLower(strings.TrimSpace(input.Status))
	if targetStatus != "" && !isValidStatus(targetStatus) {
		return AcceptanceCriterion{}, errInvalidField("status", "Status tidak valid.")
	}

	var result AcceptanceCriterion
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanAcceptanceCriterion(tx.QueryRowContext(ctx,
			acceptanceCriterionSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Acceptance criteria")
		}
		if err != nil {
			return db.MapError(err)
		}
		if err := ensureRequirementInProject(ctx, tx, projectID, f.requirementID); err != nil {
			return err
		}
		if err := ensureStoryInProject(ctx, tx, projectID, f.storyID); err != nil {
			return err
		}

		contentChanged := cur.RequirementID != f.requirementID || cur.StoryID != f.storyID ||
			cur.Given != f.given || cur.When != f.when || cur.Then != f.then
		statusChanged := targetStatus != "" && targetStatus != cur.Status
		if statusChanged {
			if err := validateTransition(cur.Status, targetStatus); err != nil {
				return err
			}
		}
		if !contentChanged && !statusChanged {
			result = cur
			return nil
		}

		now := db.NowUTC()
		newVersion := cur.Version
		if contentChanged {
			newVersion++
		}
		newStatus := cur.Status
		if statusChanged {
			newStatus = targetStatus
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE acceptance_criteria SET requirement_id = ?, story_id = ?,
				given_text = ?, when_text = ?, then_text = ?, status = ?, version = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			boolNullString(f.requirementID), boolNullString(f.storyID),
			f.given, f.when, f.then, newStatus, newVersion, now, id, projectID); err != nil {
			return db.MapError(err)
		}
		if contentChanged {
			if err := audit.Log(ctx, tx, audit.Entry{
				ProjectID:  projectID,
				Action:     "acceptance_criterion.update",
				EntityType: "acceptance_criterion",
				EntityID:   id,
				Details:    map[string]any{"version": newVersion},
			}); err != nil {
				return err
			}
		}
		if statusChanged {
			if err := audit.Log(ctx, tx, audit.Entry{
				ProjectID:  projectID,
				Action:     "acceptance_criterion.status",
				EntityType: "acceptance_criterion",
				EntityID:   id,
				Details:    map[string]any{"from": cur.Status, "to": newStatus},
			}); err != nil {
				return err
			}
		}
		result = cur
		result.RequirementID = f.requirementID
		result.StoryID = f.storyID
		result.Given = f.given
		result.When = f.when
		result.Then = f.then
		result.Status = newStatus
		result.Version = newVersion
		result.UpdatedAt = now
		return nil
	})
	if err != nil {
		return AcceptanceCriterion{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityAcceptanceCriterion, id)
	return result, nil
}

// DeleteAcceptanceCriterion menghapus acceptance criteria.
func (s *Service) DeleteAcceptanceCriterion(ctx context.Context, projectID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanAcceptanceCriterion(tx.QueryRowContext(ctx,
			acceptanceCriterionSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Acceptance criteria")
		}
		if err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM acceptance_criteria WHERE id = ? AND project_id = ?`, id, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "acceptance_criterion.delete",
			EntityType: "acceptance_criterion",
			EntityID:   id,
			Details:    map[string]any{"then": cur.Then},
		})
	})
	if err != nil {
		return err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityAcceptanceCriterion, id)
	return nil
}
