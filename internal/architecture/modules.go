package architecture

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

// Module adalah satu modul arsitektur proyek (tabel architecture_modules).
type Module struct {
	ID             string   `json:"id"`
	ProjectID      string   `json:"projectId"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Responsibility string   `json:"responsibility"`
	DependsOn      []string `json:"dependsOn"`
	CreatedAt      string   `json:"createdAt"`
	UpdatedAt      string   `json:"updatedAt"`
}

// ModuleInput adalah input pembuatan/perubahan modul.
type ModuleInput struct {
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Responsibility string   `json:"responsibility"`
	DependsOn      []string `json:"dependsOn"`
}

func normalizeDependsOn(input []string) ([]string, error) {
	out := make([]string, 0, len(input))
	seen := map[string]bool{}
	for _, raw := range input {
		v := strings.TrimSpace(raw)
		if v == "" || seen[v] {
			continue
		}
		if utf8.RuneCountInString(v) > maxDependsOnNameLen {
			return nil, errInvalidField("dependsOn", "Nama dependensi terlalu panjang.")
		}
		seen[v] = true
		out = append(out, v)
	}
	if len(out) > maxDependsOn {
		return nil, errInvalidField("dependsOn", "Terlalu banyak dependensi modul.")
	}
	return out, nil
}

func normalizeModuleInput(input ModuleInput) (ModuleInput, error) {
	var out ModuleInput
	var err error
	if out.Name, err = requireField(input.Name, "name", maxModuleNameLen); err != nil {
		return ModuleInput{}, err
	}
	if out.Description, err = trimField(input.Description, "description", maxModuleTextLen); err != nil {
		return ModuleInput{}, err
	}
	if out.Responsibility, err = trimField(input.Responsibility, "responsibility", maxModuleTextLen); err != nil {
		return ModuleInput{}, err
	}
	if out.DependsOn, err = normalizeDependsOn(input.DependsOn); err != nil {
		return ModuleInput{}, err
	}
	return out, nil
}

func marshalDependsOn(deps []string) string {
	if deps == nil {
		deps = []string{}
	}
	raw, err := json.Marshal(deps)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func unmarshalDependsOn(raw string) []string {
	deps := []string{}
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &deps)
	}
	if deps == nil {
		return []string{}
	}
	return deps
}

const moduleSelect = `
	SELECT id, project_id, name, description, responsibility, depends_on_json, created_at, updated_at
	FROM architecture_modules`

func scanModule(row scanner) (Module, error) {
	var m Module
	var depsJSON string
	err := row.Scan(&m.ID, &m.ProjectID, &m.Name, &m.Description, &m.Responsibility, &depsJSON, &m.CreatedAt, &m.UpdatedAt)
	if err != nil {
		return Module{}, err
	}
	m.DependsOn = unmarshalDependsOn(depsJSON)
	return m, nil
}

// ListModules mengembalikan modul proyek urut nama.
func (s *Service) ListModules(ctx context.Context, projectID string) ([]Module, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		moduleSelect+` WHERE project_id = ? ORDER BY name COLLATE NOCASE ASC, name ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	list := make([]Module, 0)
	for rows.Next() {
		m, err := scanModule(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// CreateModule menambah modul arsitektur; nama unik per proyek.
func (s *Service) CreateModule(ctx context.Context, projectID string, input ModuleInput) (Module, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Module{}, err
	}
	in, err := normalizeModuleInput(input)
	if err != nil {
		return Module{}, err
	}
	id := db.NewID()
	now := db.NowUTC()
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var one int
		err := tx.QueryRowContext(ctx,
			`SELECT 1 FROM architecture_modules WHERE project_id = ? AND name = ?`, projectID, in.Name).Scan(&one)
		if err == nil {
			return apperr.New(apperr.CodeDBConflict, "Nama modul sudah digunakan di proyek ini.").WithDetail("field", "name")
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO architecture_modules(id, project_id, name, description, responsibility, depends_on_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, projectID, in.Name, in.Description, in.Responsibility, marshalDependsOn(in.DependsOn), now, now); err != nil {
			return db.MapError(err)
		}
		return nil
	})
	if err != nil {
		return Module{}, err
	}
	return Module{
		ID: id, ProjectID: projectID, Name: in.Name, Description: in.Description,
		Responsibility: in.Responsibility, DependsOn: in.DependsOn, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// UpdateModule mengubah modul arsitektur.
func (s *Service) UpdateModule(ctx context.Context, projectID, id string, input ModuleInput) (Module, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Module{}, err
	}
	in, err := normalizeModuleInput(input)
	if err != nil {
		return Module{}, err
	}
	var result Module
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanModule(tx.QueryRowContext(ctx,
			moduleSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Modul")
		}
		if err != nil {
			return db.MapError(err)
		}
		var one int
		err = tx.QueryRowContext(ctx,
			`SELECT 1 FROM architecture_modules WHERE project_id = ? AND name = ? AND id <> ?`,
			projectID, in.Name, id).Scan(&one)
		if err == nil {
			return apperr.New(apperr.CodeDBConflict, "Nama modul sudah digunakan di proyek ini.").WithDetail("field", "name")
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return db.MapError(err)
		}
		now := db.NowUTC()
		if _, err := tx.ExecContext(ctx, `
			UPDATE architecture_modules SET name = ?, description = ?, responsibility = ?,
				depends_on_json = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			in.Name, in.Description, in.Responsibility, marshalDependsOn(in.DependsOn), now, id, projectID); err != nil {
			return db.MapError(err)
		}
		result = cur
		result.Name = in.Name
		result.Description = in.Description
		result.Responsibility = in.Responsibility
		result.DependsOn = in.DependsOn
		result.UpdatedAt = now
		return nil
	})
	if err != nil {
		return Module{}, err
	}
	return result, nil
}

// DeleteModule menghapus modul arsitektur.
func (s *Service) DeleteModule(ctx context.Context, projectID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx,
		`DELETE FROM architecture_modules WHERE id = ? AND project_id = ?`, id, projectID)
	if err != nil {
		return db.MapError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errNotFound("Modul")
	}
	return nil
}
