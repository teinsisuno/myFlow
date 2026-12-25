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

// Requirement adalah satu butir requirement proyek (tabel requirements).
// Edit konten menaikkan Version; transisi status tervalidasi dan diaudit.
type Requirement struct {
	ID          string `json:"id"`
	ProjectID   string `json:"projectId"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	Source      string `json:"source"`
	Version     int    `json:"version"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

// RequirementInput adalah input pembuatan requirement. Status selalu draft.
type RequirementInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	Source      string `json:"source"`
}

// RequirementUpdateInput adalah input perubahan konten requirement.
type RequirementUpdateInput struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
}

var requirementKinds = map[string]bool{
	"functional":    true,
	"nonfunctional": true,
	"constraint":    true,
	"assumption":    true,
	"risk":          true,
	"scope":         true,
}

func normalizeKind(kind string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(kind))
	if !requirementKinds[k] {
		return "", errInvalidField("kind", "Jenis requirement tidak valid.")
	}
	return k, nil
}

const requirementSelect = `
	SELECT id, project_id, title, description, kind, status, source, version, created_at, updated_at
	FROM requirements`

type scanner interface {
	Scan(dest ...any) error
}

func scanRequirement(row scanner) (Requirement, error) {
	var r Requirement
	err := row.Scan(&r.ID, &r.ProjectID, &r.Title, &r.Description, &r.Kind,
		&r.Status, &r.Source, &r.Version, &r.CreatedAt, &r.UpdatedAt)
	return r, err
}

// RequirementsList mengembalikan requirement proyek dengan filter opsional
// status dan kind (kosong = semua).
func (s *Service) RequirementsList(ctx context.Context, projectID, status, kind string) ([]Requirement, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	status = strings.ToLower(strings.TrimSpace(status))
	kind = strings.ToLower(strings.TrimSpace(kind))
	if status != "" && !isValidStatus(status) {
		return nil, errInvalidField("status", "Filter status tidak valid.")
	}
	if kind != "" && !requirementKinds[kind] {
		return nil, errInvalidField("kind", "Filter jenis requirement tidak valid.")
	}

	query := requirementSelect + ` WHERE project_id = ?`
	args := []any{projectID}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	if kind != "" {
		query += ` AND kind = ?`
		args = append(args, kind)
	}
	query += ` ORDER BY created_at ASC, rowid ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	list := make([]Requirement, 0)
	for rows.Next() {
		r, err := scanRequirement(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// CreateRequirement membuat requirement baru. Status selalu draft dan version 1,
// termasuk draft yang berasal dari AI (tidak pernah otomatis approved).
func (s *Service) CreateRequirement(ctx context.Context, projectID string, input RequirementInput) (Requirement, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Requirement{}, err
	}
	title, err := requireField(input.Title, "title", maxTitleLen)
	if err != nil {
		return Requirement{}, err
	}
	description, err := trimField(input.Description, "description", maxLongTextLen)
	if err != nil {
		return Requirement{}, err
	}
	kind, err := normalizeKind(input.Kind)
	if err != nil {
		return Requirement{}, err
	}
	source, err := normalizeSource(input.Source)
	if err != nil {
		return Requirement{}, err
	}

	id := db.NewID()
	now := db.NowUTC()
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO requirements(id, project_id, title, description, kind, status, source, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			id, projectID, title, description, kind, StatusDraft, source, now, now); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "requirement.create",
			EntityType: "requirement",
			EntityID:   id,
			Details:    map[string]any{"kind": kind, "source": source, "version": 1, "title": title},
		})
	})
	if err != nil {
		return Requirement{}, err
	}
	created := Requirement{
		ID: id, ProjectID: projectID, Title: title, Description: description,
		Kind: kind, Status: StatusDraft, Source: source, Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityRequirement, id)
	return created, nil
}

// UpdateRequirement mengubah konten requirement dan menaikkan version.
func (s *Service) UpdateRequirement(ctx context.Context, projectID, id string, input RequirementUpdateInput) (Requirement, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Requirement{}, err
	}
	title, err := requireField(input.Title, "title", maxTitleLen)
	if err != nil {
		return Requirement{}, err
	}
	description, err := trimField(input.Description, "description", maxLongTextLen)
	if err != nil {
		return Requirement{}, err
	}
	kind, err := normalizeKind(input.Kind)
	if err != nil {
		return Requirement{}, err
	}

	var result Requirement
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanRequirement(tx.QueryRowContext(ctx,
			requirementSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Requirement")
		}
		if err != nil {
			return db.MapError(err)
		}
		now := db.NowUTC()
		newVersion := cur.Version + 1
		if _, err := tx.ExecContext(ctx, `
			UPDATE requirements SET title = ?, description = ?, kind = ?, version = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			title, description, kind, newVersion, now, id, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "requirement.update",
			EntityType: "requirement",
			EntityID:   id,
			Details:    map[string]any{"version": newVersion, "kind": kind},
		}); err != nil {
			return err
		}
		result = cur
		result.Title = title
		result.Description = description
		result.Kind = kind
		result.Version = newVersion
		result.UpdatedAt = now
		return nil
	})
	if err != nil {
		return Requirement{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityRequirement, id)
	return result, nil
}

// SetRequirementStatus menjalankan transisi status yang tervalidasi dan mencatat
// setiap transisi ke audit log.
func (s *Service) SetRequirementStatus(ctx context.Context, projectID, id, status string) (Requirement, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Requirement{}, err
	}
	target := strings.ToLower(strings.TrimSpace(status))
	if !isValidStatus(target) {
		return Requirement{}, errInvalidField("status", "Status tidak valid.")
	}

	var result Requirement
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanRequirement(tx.QueryRowContext(ctx,
			requirementSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Requirement")
		}
		if err != nil {
			return db.MapError(err)
		}
		if err := validateTransition(cur.Status, target); err != nil {
			return err
		}
		now := db.NowUTC()
		if _, err := tx.ExecContext(ctx,
			`UPDATE requirements SET status = ?, updated_at = ? WHERE id = ? AND project_id = ?`,
			target, now, id, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "requirement.status",
			EntityType: "requirement",
			EntityID:   id,
			Details:    map[string]any{"from": cur.Status, "to": target, "source": cur.Source},
		}); err != nil {
			return err
		}
		result = cur
		result.Status = target
		result.UpdatedAt = now
		return nil
	})
	if err != nil {
		return Requirement{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityRequirement, id)
	return result, nil
}

// DeleteRequirement menghapus requirement (AC terkait ter-cascade, story tetap
// ada dengan requirement_id NULL sesuai FK).
func (s *Service) DeleteRequirement(ctx context.Context, projectID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanRequirement(tx.QueryRowContext(ctx,
			requirementSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Requirement")
		}
		if err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM requirements WHERE id = ? AND project_id = ?`, id, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "requirement.delete",
			EntityType: "requirement",
			EntityID:   id,
			Details:    map[string]any{"title": cur.Title},
		})
	})
	if err != nil {
		return err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityRequirement, id)
	return nil
}
