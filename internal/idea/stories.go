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

// UserStory adalah user story proyek (tabel user_stories). Update menerima
// konten dan status sekaligus: perubahan konten menaikkan Version, perubahan
// status harus mengikuti transisi yang sah dan diaudit.
type UserStory struct {
	ID            string `json:"id"`
	ProjectID     string `json:"projectId"`
	RequirementID string `json:"requirementId"`
	Title         string `json:"title"`
	AsA           string `json:"asA"`
	IWant         string `json:"iWant"`
	SoThat        string `json:"soThat"`
	Priority      string `json:"priority"`
	Status        string `json:"status"`
	Source        string `json:"source"`
	Version       int    `json:"version"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// UserStoryInput adalah input pembuatan user story. Status selalu draft.
type UserStoryInput struct {
	RequirementID string `json:"requirementId"`
	Title         string `json:"title"`
	AsA           string `json:"asA"`
	IWant         string `json:"iWant"`
	SoThat        string `json:"soThat"`
	Priority      string `json:"priority"`
	Source        string `json:"source"`
}

// UserStoryUpdateInput adalah input perubahan user story. Status kosong berarti
// status dipertahankan; status berbeda harus merupakan transisi yang sah.
type UserStoryUpdateInput struct {
	RequirementID string `json:"requirementId"`
	Title         string `json:"title"`
	AsA           string `json:"asA"`
	IWant         string `json:"iWant"`
	SoThat        string `json:"soThat"`
	Priority      string `json:"priority"`
	Status        string `json:"status"`
}

var storyPriorities = map[string]bool{
	"low":      true,
	"medium":   true,
	"high":     true,
	"critical": true,
}

func normalizePriority(priority string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(priority))
	if p == "" {
		return "medium", nil
	}
	if !storyPriorities[p] {
		return "", errInvalidField("priority", "Prioritas tidak valid.")
	}
	return p, nil
}

const userStorySelect = `
	SELECT id, project_id, COALESCE(requirement_id, ''), title, as_a, i_want, so_that,
	       priority, status, source, version, created_at, updated_at
	FROM user_stories`

func scanUserStory(row scanner) (UserStory, error) {
	var u UserStory
	err := row.Scan(&u.ID, &u.ProjectID, &u.RequirementID, &u.Title, &u.AsA, &u.IWant,
		&u.SoThat, &u.Priority, &u.Status, &u.Source, &u.Version, &u.CreatedAt, &u.UpdatedAt)
	return u, err
}

// ensureRequirementInProject memvalidasi requirement_id opsional milik proyek.
func ensureRequirementInProject(ctx context.Context, q rowQuerier, projectID, requirementID string) error {
	if strings.TrimSpace(requirementID) == "" {
		return nil
	}
	var one int
	err := q.QueryRowContext(ctx,
		`SELECT 1 FROM requirements WHERE id = ? AND project_id = ?`, requirementID, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return errInvalidField("requirementId", "Requirement tidak ditemukan di proyek ini.")
	}
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

type storyFields struct {
	requirementID string
	title         string
	asA           string
	iWant         string
	soThat        string
	priority      string
}

func normalizeStoryFields(requirementID, title, asA, iWant, soThat, priority string) (storyFields, error) {
	var f storyFields
	var err error
	f.requirementID = strings.TrimSpace(requirementID)
	if f.title, err = trimField(title, "title", maxTitleLen); err != nil {
		return f, err
	}
	if f.asA, err = requireField(asA, "asA", maxShortTextLen); err != nil {
		return f, err
	}
	if f.iWant, err = requireField(iWant, "iWant", maxShortTextLen); err != nil {
		return f, err
	}
	if f.soThat, err = requireField(soThat, "soThat", maxShortTextLen); err != nil {
		return f, err
	}
	if f.priority, err = normalizePriority(priority); err != nil {
		return f, err
	}
	return f, nil
}

// UserStoriesList mengembalikan seluruh user story proyek.
func (s *Service) UserStoriesList(ctx context.Context, projectID string) ([]UserStory, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		userStorySelect+` WHERE project_id = ? ORDER BY created_at ASC, rowid ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	list := make([]UserStory, 0)
	for rows.Next() {
		u, err := scanUserStory(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, u)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// CreateUserStory membuat user story baru berstatus draft, version 1.
func (s *Service) CreateUserStory(ctx context.Context, projectID string, input UserStoryInput) (UserStory, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return UserStory{}, err
	}
	f, err := normalizeStoryFields(input.RequirementID, input.Title, input.AsA, input.IWant, input.SoThat, input.Priority)
	if err != nil {
		return UserStory{}, err
	}
	source, err := normalizeSource(input.Source)
	if err != nil {
		return UserStory{}, err
	}

	id := db.NewID()
	now := db.NowUTC()
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := ensureRequirementInProject(ctx, tx, projectID, f.requirementID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO user_stories(id, project_id, requirement_id, title, as_a, i_want, so_that,
				priority, status, source, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			id, projectID, boolNullString(f.requirementID), f.title, f.asA, f.iWant, f.soThat,
			f.priority, StatusDraft, source, now, now); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "user_story.create",
			EntityType: "user_story",
			EntityID:   id,
			Details: map[string]any{
				"priority": f.priority, "source": source, "version": 1, "title": f.title,
			},
		})
	})
	if err != nil {
		return UserStory{}, err
	}
	created := UserStory{
		ID: id, ProjectID: projectID, RequirementID: f.requirementID, Title: f.title,
		AsA: f.asA, IWant: f.iWant, SoThat: f.soThat, Priority: f.priority,
		Status: StatusDraft, Source: source, Version: 1, CreatedAt: now, UpdatedAt: now,
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityUserStory, id)
	return created, nil
}

// UpdateUserStory mengubah konten dan/atau menjalankan transisi status story.
func (s *Service) UpdateUserStory(ctx context.Context, projectID, id string, input UserStoryUpdateInput) (UserStory, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return UserStory{}, err
	}
	f, err := normalizeStoryFields(input.RequirementID, input.Title, input.AsA, input.IWant, input.SoThat, input.Priority)
	if err != nil {
		return UserStory{}, err
	}
	targetStatus := strings.ToLower(strings.TrimSpace(input.Status))
	if targetStatus != "" && !isValidStatus(targetStatus) {
		return UserStory{}, errInvalidField("status", "Status tidak valid.")
	}

	var result UserStory
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanUserStory(tx.QueryRowContext(ctx,
			userStorySelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("User story")
		}
		if err != nil {
			return db.MapError(err)
		}
		if err := ensureRequirementInProject(ctx, tx, projectID, f.requirementID); err != nil {
			return err
		}

		contentChanged := cur.RequirementID != f.requirementID || cur.Title != f.title ||
			cur.AsA != f.asA || cur.IWant != f.iWant || cur.SoThat != f.soThat || cur.Priority != f.priority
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
			UPDATE user_stories SET requirement_id = ?, title = ?, as_a = ?, i_want = ?, so_that = ?,
				priority = ?, status = ?, version = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			boolNullString(f.requirementID), f.title, f.asA, f.iWant, f.soThat,
			f.priority, newStatus, newVersion, now, id, projectID); err != nil {
			return db.MapError(err)
		}
		if contentChanged {
			if err := audit.Log(ctx, tx, audit.Entry{
				ProjectID:  projectID,
				Action:     "user_story.update",
				EntityType: "user_story",
				EntityID:   id,
				Details:    map[string]any{"version": newVersion, "priority": f.priority},
			}); err != nil {
				return err
			}
		}
		if statusChanged {
			if err := audit.Log(ctx, tx, audit.Entry{
				ProjectID:  projectID,
				Action:     "user_story.status",
				EntityType: "user_story",
				EntityID:   id,
				Details:    map[string]any{"from": cur.Status, "to": newStatus},
			}); err != nil {
				return err
			}
		}
		result = cur
		result.RequirementID = f.requirementID
		result.Title = f.title
		result.AsA = f.asA
		result.IWant = f.iWant
		result.SoThat = f.soThat
		result.Priority = f.priority
		result.Status = newStatus
		result.Version = newVersion
		result.UpdatedAt = now
		return nil
	})
	if err != nil {
		return UserStory{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityUserStory, id)
	return result, nil
}

// DeleteUserStory menghapus user story (AC yang terhubung via story_id ikut
// terhapus sesuai FK ON DELETE CASCADE).
func (s *Service) DeleteUserStory(ctx context.Context, projectID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanUserStory(tx.QueryRowContext(ctx,
			userStorySelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("User story")
		}
		if err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM user_stories WHERE id = ? AND project_id = ?`, id, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "user_story.delete",
			EntityType: "user_story",
			EntityID:   id,
			Details:    map[string]any{"title": cur.Title},
		})
	})
	if err != nil {
		return err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityUserStory, id)
	return nil
}
