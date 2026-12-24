package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
)

type folderPlan struct {
	kind      string
	path      string
	isNetwork bool
}

const folderSelect = `
	SELECT id, project_id, path, kind, is_active, is_network, created_at, updated_at
	FROM project_folders`

func scanFolder(row rowScanner) (Folder, error) {
	var f Folder
	var active, network int
	err := row.Scan(&f.ID, &f.ProjectID, &f.Path, &f.Kind, &active, &network, &f.CreatedAt, &f.UpdatedAt)
	if err != nil {
		return Folder{}, err
	}
	f.IsActive = active == 1
	f.IsNetwork = network == 1
	return f, nil
}

func (s *Service) getActiveFolder(ctx context.Context, projectID string) (*Folder, error) {
	f, err := scanFolder(s.db.QueryRowContext(ctx,
		folderSelect+` WHERE project_id = ? AND is_active = 1 LIMIT 1`, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err)
	}
	return &f, nil
}

// GetFolder mengembalikan folder aktif proyek (nil bila belum ada).
func (s *Service) GetFolder(ctx context.Context, projectID string) (*Folder, error) {
	if _, err := s.loadProject(ctx, projectID, false); err != nil {
		return nil, err
	}
	return s.getActiveFolder(ctx, projectID)
}

// createWorkspaceDir membuat folder proyek baru + struktur minimal (.myflow/project.json).
func createWorkspaceDir(projectID, name, templateKey, target string) error {
	if err := os.Mkdir(target, 0o755); err != nil {
		return apperr.Wrap(apperr.CodeFSInvalidPath, "Folder baru tidak dapat dibuat.", err).
			WithDetail("field", "path")
	}
	cleanup := func() { _ = os.RemoveAll(target) }
	metaDir := filepath.Join(target, ".myflow")
	if err := os.Mkdir(metaDir, 0o755); err != nil {
		cleanup()
		return apperr.Wrap(apperr.CodeFSIO, "Gagal membuat struktur folder proyek.", err)
	}
	meta := map[string]string{
		"projectId":   projectID,
		"name":        name,
		"templateKey": templateKey,
		"createdAt":   db.NowUTC(),
	}
	content, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		cleanup()
		return apperr.Wrap(apperr.CodeAppInternal, "Gagal menyiapkan metadata folder proyek.", err)
	}
	if err := os.WriteFile(filepath.Join(metaDir, "project.json"), content, 0o644); err != nil {
		cleanup()
		return apperr.Wrap(apperr.CodeFSIO, "Gagal menulis metadata folder proyek.", err)
	}
	return nil
}

// CreateFolder membuat folder baru (gagal bila sudah ada) lalu menjadikannya
// folder aktif proyek; folder aktif sebelumnya dinonaktifkan.
func (s *Service) CreateFolder(ctx context.Context, projectID, rawPath string) (Folder, error) {
	p, err := s.loadProject(ctx, projectID, false)
	if err != nil {
		return Folder{}, err
	}
	target, err := s.validateNewFolder(rawPath)
	if err != nil {
		return Folder{}, err
	}
	if err := createWorkspaceDir(p.ID, p.Name, p.TemplateKey, target); err != nil {
		return Folder{}, err
	}
	folder, err := s.insertActiveFolder(ctx, p.ID, target, "created", false)
	if err != nil {
		_ = os.RemoveAll(target)
		return Folder{}, err
	}
	return folder, nil
}

// ConnectFolder menghubungkan folder yang sudah ada sebagai folder aktif proyek.
func (s *Service) ConnectFolder(ctx context.Context, projectID, rawPath string) (Folder, error) {
	return s.ChangeFolder(ctx, projectID, rawPath)
}

// ChangeFolder mengganti folder aktif ke folder existing lain (kind connected).
func (s *Service) ChangeFolder(ctx context.Context, projectID, rawPath string) (Folder, error) {
	if _, err := s.loadProject(ctx, projectID, false); err != nil {
		return Folder{}, err
	}
	resolved, isNetwork, err := s.validateExistingFolder(rawPath)
	if err != nil {
		return Folder{}, err
	}
	return s.insertActiveFolder(ctx, projectID, resolved, "connected", isNetwork)
}

func (s *Service) insertActiveFolder(ctx context.Context, projectID, path, kind string, isNetwork bool) (Folder, error) {
	folderID := db.NewID()
	now := db.NowUTC()
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`UPDATE project_folders SET is_active = 0, updated_at = ? WHERE project_id = ? AND is_active = 1`,
			now, projectID); err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO project_folders(id, project_id, path, kind, is_active, is_network, created_at, updated_at)
			VALUES (?, ?, ?, ?, 1, ?, ?, ?)`,
			folderID, projectID, path, kind, boolToInt(isNetwork), now, now); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "project.folder.attach",
			EntityType: "project_folder",
			EntityID:   folderID,
			Details: map[string]any{
				"kind":       kind,
				"path":       path,
				"is_network": isNetwork,
			},
		})
	})
	if err != nil {
		return Folder{}, err
	}
	return Folder{
		ID:        folderID,
		ProjectID: projectID,
		Path:      path,
		Kind:      kind,
		IsActive:  true,
		IsNetwork: isNetwork,
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

// DetachFolder melepas folder aktif dari proyek (idempoten; file di disk tidak disentuh).
func (s *Service) DetachFolder(ctx context.Context, projectID string) error {
	if _, err := s.loadProject(ctx, projectID, false); err != nil {
		return err
	}
	var folderID string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM project_folders WHERE project_id = ? AND is_active = 1 LIMIT 1`, projectID).Scan(&folderID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return db.MapError(err)
	}
	now := db.NowUTC()
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE project_folders SET is_active = 0, updated_at = ? WHERE project_id = ? AND is_active = 1`,
			now, projectID)
		if err != nil {
			return db.MapError(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "project.folder.detach",
			EntityType: "project_folder",
			EntityID:   folderID,
		})
	})
}
