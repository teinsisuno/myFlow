package projects

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
)

// Create membuat proyek baru. Bila FolderMode "create"/"connect", folder
// workspace dibuat/dihubungkan dalam alur yang sama; kegagalan folder
// membatalkan pembuatan proyek.
func (s *Service) Create(ctx context.Context, input ProjectInput) (ProjectDetail, error) {
	name, description, err := normalizeProjectText(input.Name, input.Description)
	if err != nil {
		return ProjectDetail{}, err
	}

	templateKey := strings.TrimSpace(input.TemplateKey)
	if templateKey == "" {
		templateKey = "blank"
	}
	tpl, err := s.templateByKey(ctx, templateKey)
	if errors.Is(err, sql.ErrNoRows) {
		return ProjectDetail{}, apperr.New(apperr.CodeValInvalid, "Template tidak ditemukan.").WithDetail("field", "templateKey")
	}
	if err != nil {
		return ProjectDetail{}, mapScanError(err)
	}

	mode := strings.ToLower(strings.TrimSpace(input.FolderMode))
	if mode == "" {
		mode = "none"
	}
	var plan *folderPlan
	switch mode {
	case "none":
	case "create":
		if strings.TrimSpace(input.FolderPath) == "" {
			return ProjectDetail{}, apperr.New(apperr.CodeValInvalid, "Path folder wajib diisi untuk folder baru.").
				WithDetail("field", "folderPath")
		}
		target, err := s.validateNewFolder(input.FolderPath)
		if err != nil {
			return ProjectDetail{}, err
		}
		plan = &folderPlan{kind: "created", path: target}
	case "connect":
		if strings.TrimSpace(input.FolderPath) == "" {
			return ProjectDetail{}, apperr.New(apperr.CodeValInvalid, "Path folder wajib diisi untuk menghubungkan folder.").
				WithDetail("field", "folderPath")
		}
		resolved, isNetwork, err := s.validateExistingFolder(input.FolderPath)
		if err != nil {
			return ProjectDetail{}, err
		}
		plan = &folderPlan{kind: "connected", path: resolved, isNetwork: isNetwork}
	default:
		return ProjectDetail{}, apperr.New(apperr.CodeValInvalid, "Mode folder tidak valid.").WithDetail("field", "folderMode")
	}

	projectID := db.NewID()
	now := db.NowUTC()
	createdDir := ""
	if plan != nil && plan.kind == "created" {
		if err := createWorkspaceDir(projectID, name, templateKey, plan.path); err != nil {
			return ProjectDetail{}, err
		}
		createdDir = plan.path
	}

	txErr := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO projects(id, name, description, status, template_id, created_at, updated_at)
			VALUES (?, ?, ?, 'active', ?, ?, ?)`,
			projectID, name, description, tpl.ID, now, now); err != nil {
			return db.MapError(err)
		}
		if tpl.StackNote != "" {
			if err := s.setSettingTx(ctx, tx, projectID, SettingInitialStack, tpl.StackNote, now); err != nil {
				return err
			}
		}
		if plan != nil {
			folderID := db.NewID()
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO project_folders(id, project_id, path, kind, is_active, is_network, created_at, updated_at)
				VALUES (?, ?, ?, ?, 1, ?, ?, ?)`,
				folderID, projectID, plan.path, plan.kind, boolToInt(plan.isNetwork), now, now); err != nil {
				return db.MapError(err)
			}
			if err := audit.Log(ctx, tx, audit.Entry{
				ProjectID:  projectID,
				Action:     "project.folder.attach",
				EntityType: "project_folder",
				EntityID:   folderID,
				Details: map[string]any{
					"kind":       plan.kind,
					"path":       plan.path,
					"is_network": plan.isNetwork,
				},
			}); err != nil {
				return err
			}
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "project.create",
			EntityType: "project",
			EntityID:   projectID,
			Details: map[string]any{
				"name":         name,
				"template_key": tpl.TemplateKey,
				"folder_mode":  mode,
			},
		})
	})
	if txErr != nil {
		if createdDir != "" {
			_ = os.RemoveAll(createdDir)
		}
		return ProjectDetail{}, txErr
	}
	return s.Get(ctx, projectID)
}

// Update mengubah nama & deskripsi proyek.
func (s *Service) Update(ctx context.Context, id string, input ProjectUpdateInput) (Project, error) {
	name, description, err := normalizeProjectText(input.Name, input.Description)
	if err != nil {
		return Project{}, err
	}
	if _, err := s.loadProject(ctx, id, false); err != nil {
		return Project{}, err
	}
	now := db.NowUTC()
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE projects SET name = ?, description = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`,
			name, description, now, id)
		if err != nil {
			return db.MapError(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errProjectNotFound()
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID: id, Action: "project.update", EntityType: "project", EntityID: id,
			Details: map[string]any{"name": name},
		})
	})
	if err != nil {
		return Project{}, err
	}
	p, err := s.loadProject(ctx, id, false)
	if err != nil {
		return Project{}, err
	}
	folder, err := s.getActiveFolder(ctx, id)
	if err != nil {
		return Project{}, err
	}
	p.Folder = folder
	return p, nil
}

// Archive mengarsipkan proyek (idempoten).
func (s *Service) Archive(ctx context.Context, id string) error {
	p, err := s.loadProject(ctx, id, false)
	if err != nil {
		return err
	}
	if p.Status == StatusArchived {
		return nil
	}
	now := db.NowUTC()
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`UPDATE projects SET status = 'archived', updated_at = ? WHERE id = ? AND deleted_at IS NULL`, now, id); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID: id, Action: "project.archive", EntityType: "project", EntityID: id,
			Details: map[string]any{"name": p.Name},
		})
	})
}

// Restore memulihkan proyek dari arsip atau dari soft delete menjadi aktif.
func (s *Service) Restore(ctx context.Context, id string) error {
	p, err := s.loadProject(ctx, id, true)
	if err != nil {
		return err
	}
	if p.DeletedAt == "" && p.Status == StatusActive {
		return nil
	}
	now := db.NowUTC()
	fromDeleted := p.DeletedAt != ""
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`UPDATE projects SET status = 'active', deleted_at = NULL, updated_at = ? WHERE id = ?`, now, id); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID: id, Action: "project.restore", EntityType: "project", EntityID: id,
			Details: map[string]any{"name": p.Name, "from_deleted": fromDeleted},
		})
	})
}

// SoftDelete menandai proyek terhapus tanpa menghapus baris/anak.
func (s *Service) SoftDelete(ctx context.Context, id string) error {
	p, err := s.loadProject(ctx, id, false)
	if err != nil {
		return err
	}
	now := db.NowUTC()
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE projects SET deleted_at = ?, updated_at = ? WHERE id = ? AND deleted_at IS NULL`, now, now, id)
		if err != nil {
			return db.MapError(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errProjectNotFound()
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID: id, Action: "project.delete", EntityType: "project", EntityID: id,
			Details: map[string]any{"name": p.Name},
		})
	})
}

// Purge menghapus permanen proyek beserta seluruh anaknya (FK CASCADE).
// confirmName wajib sama dengan nama proyek. File di folder workspace pengguna
// tidak disentuh.
func (s *Service) Purge(ctx context.Context, id, confirmName string) error {
	p, err := s.loadProject(ctx, id, true)
	if err != nil {
		return err
	}
	if strings.TrimSpace(confirmName) != p.Name {
		return apperr.New(apperr.CodeValInvalid, "Nama konfirmasi tidak cocok dengan nama proyek.").
			WithDetail("field", "confirmName")
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM projects WHERE id = ?`, id); err != nil {
			return db.MapError(err)
		}
		// Audit global agar entri tetap terbaca setelah proyek (dan FK-nya) hilang.
		return audit.Log(ctx, tx, audit.Entry{
			Action: "project.purge", EntityType: "project", EntityID: id,
			Details: map[string]any{"project_id": id, "name": p.Name},
		})
	})
}

// Duplicate menyalin metadata & project_settings proyek menjadi proyek aktif
// baru tanpa menyalin folder workspace.
func (s *Service) Duplicate(ctx context.Context, id string) (Project, error) {
	src, err := s.loadProject(ctx, id, false)
	if err != nil {
		return Project{}, err
	}
	newID := db.NewID()
	newName := copyProjectName(src.Name)
	now := db.NowUTC()

	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO projects(id, user_id, name, description, status, template_id, created_at, updated_at)
			SELECT ?, user_id, ?, description, 'active', template_id, ?, ? FROM projects WHERE id = ? AND deleted_at IS NULL`,
			newID, newName, now, now, id)
		if err != nil {
			return db.MapError(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errProjectNotFound()
		}

		rows, err := tx.QueryContext(ctx, `SELECT key, value_json FROM project_settings WHERE project_id = ?`, id)
		if err != nil {
			return db.MapError(err)
		}
		type kv struct{ key, raw string }
		var settings []kv
		for rows.Next() {
			var item kv
			if err := rows.Scan(&item.key, &item.raw); err != nil {
				_ = rows.Close()
				return db.MapError(err)
			}
			settings = append(settings, item)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return db.MapError(err)
		}
		_ = rows.Close()
		for _, item := range settings {
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO project_settings(id, project_id, key, value_json, updated_at) VALUES (?, ?, ?, ?, ?)`,
				db.NewID(), newID, item.key, item.raw, now); err != nil {
				return db.MapError(err)
			}
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID: newID, Action: "project.duplicate", EntityType: "project", EntityID: newID,
			Details: map[string]any{"source_project_id": id, "name": newName},
		})
	})
	if err != nil {
		return Project{}, err
	}
	return s.loadProject(ctx, newID, false)
}

func copyProjectName(name string) string {
	const suffix = " (Salinan)"
	limit := maxNameLen - utf8.RuneCountInString(suffix)
	runes := []rune(strings.TrimSpace(name))
	if len(runes) > limit {
		runes = runes[:limit]
	}
	return string(runes) + suffix
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func mapScanError(err error) error {
	if err == nil {
		return nil
	}
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return err
	}
	return db.MapError(err)
}
