// Package projects mengelola proyek, template, folder workspace, indeks file
// workspace, dan ringkasan dashboard (PRD §4.2, §7.5, §8).
package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/config"
	"myflow/internal/db"
)

const (
	StatusActive   = "active"
	StatusArchived = "archived"

	// SettingInitialStack menyimpan catatan stack awal dari metadata template
	// di project_settings. Template tidak memaksa stack (PRD §8.2).
	SettingInitialStack = "initial_stack"

	maxNameLen        = 120
	maxDescriptionLen = 2000
	maxSettingKeyLen  = 128
	maxSettingValLen  = 64 * 1024
)

// Project adalah metadata proyek beserta template dan folder aktifnya.
type Project struct {
	ID           string  `json:"id"`
	UserID       string  `json:"userId"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	Status       string  `json:"status"`
	TemplateID   string  `json:"templateId"`
	TemplateKey  string  `json:"templateKey"`
	TemplateName string  `json:"templateName"`
	DeletedAt    string  `json:"deletedAt"`
	CreatedAt    string  `json:"createdAt"`
	UpdatedAt    string  `json:"updatedAt"`
	Folder       *Folder `json:"folder"`
}

// ProjectDetail adalah proyek + seluruh project_settings.
type ProjectDetail struct {
	Project  Project           `json:"project"`
	Settings map[string]string `json:"settings"`
}

// ProjectInput adalah input pembuatan proyek.
type ProjectInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	TemplateKey string `json:"templateKey"`
	// FolderMode: "" | "none" | "create" | "connect".
	FolderMode string `json:"folderMode"`
	FolderPath string `json:"folderPath"`
}

// ProjectUpdateInput adalah input perubahan metadata proyek.
type ProjectUpdateInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Folder adalah folder workspace aktif/historis milik proyek (tabel project_folders).
type Folder struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Path      string `json:"path"`
	Kind      string `json:"kind"`
	IsActive  bool   `json:"isActive"`
	IsNetwork bool   `json:"isNetwork"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// Activity adalah entri audit_logs ringkas untuk widget Recent Activities.
type Activity struct {
	ID         string `json:"id"`
	Actor      string `json:"actor"`
	Action     string `json:"action"`
	EntityType string `json:"entityType"`
	EntityID   string `json:"entityId"`
	CreatedAt  string `json:"createdAt"`
}

// Service mengelola proyek dan seluruh turunannya.
type Service struct {
	db     *db.DB
	paths  config.Paths
	logger *slog.Logger

	// detectNetwork dapat diganti di test untuk menguji drive jaringan.
	detectNetwork func(absPath string) bool
}

// New membuat Service proyek.
func New(database *db.DB, paths config.Paths, logger *slog.Logger) *Service {
	return &Service{
		db:            database,
		paths:         paths,
		logger:        logger,
		detectNetwork: detectNetworkPath,
	}
}

func (s *Service) logWarn(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Warn(msg, args...)
	}
}

func normalizeProjectText(name, description string) (string, string, error) {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if name == "" {
		return "", "", apperr.New(apperr.CodeValInvalid, "Nama proyek wajib diisi.").WithDetail("field", "name")
	}
	if utf8.RuneCountInString(name) > maxNameLen {
		return "", "", apperr.Newf(apperr.CodeValInvalid, "Nama proyek maksimal %d karakter.", maxNameLen).
			WithDetail("field", "name")
	}
	if utf8.RuneCountInString(description) > maxDescriptionLen {
		return "", "", apperr.Newf(apperr.CodeValInvalid, "Deskripsi proyek maksimal %d karakter.", maxDescriptionLen).
			WithDetail("field", "description")
	}
	return name, description, nil
}

const projectSelect = `
	SELECT p.id, COALESCE(p.user_id, ''), p.name, p.description, p.status,
	       COALESCE(p.template_id, ''), COALESCE(t.template_key, ''), COALESCE(t.name, ''),
	       COALESCE(p.deleted_at, ''), p.created_at, p.updated_at
	FROM projects p
	LEFT JOIN project_templates t ON t.id = p.template_id`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProject(row rowScanner) (Project, error) {
	var p Project
	err := row.Scan(&p.ID, &p.UserID, &p.Name, &p.Description, &p.Status,
		&p.TemplateID, &p.TemplateKey, &p.TemplateName, &p.DeletedAt, &p.CreatedAt, &p.UpdatedAt)
	return p, err
}

func errProjectNotFound() *apperr.Error {
	return apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
}

// loadProject membaca satu proyek. includeDeleted=false menolak proyek soft-deleted.
func (s *Service) loadProject(ctx context.Context, id string, includeDeleted bool) (Project, error) {
	q := projectSelect + ` WHERE p.id = ?`
	if !includeDeleted {
		q += ` AND p.deleted_at IS NULL`
	}
	p, err := scanProject(s.db.QueryRowContext(ctx, q, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, errProjectNotFound()
	}
	if err != nil {
		return Project{}, db.MapError(err)
	}
	return p, nil
}

// Get mengembalikan detail proyek (metadata, folder aktif, settings).
func (s *Service) Get(ctx context.Context, id string) (ProjectDetail, error) {
	p, err := s.loadProject(ctx, id, false)
	if err != nil {
		return ProjectDetail{}, err
	}
	folder, err := s.getActiveFolder(ctx, id)
	if err != nil {
		return ProjectDetail{}, err
	}
	p.Folder = folder
	settings, err := s.getSettings(ctx, id)
	if err != nil {
		return ProjectDetail{}, err
	}
	return ProjectDetail{Project: p, Settings: settings}, nil
}

// List mengembalikan proyek non-deleted. status: ""/"all", "active", atau "archived".
func (s *Service) List(ctx context.Context, status string) ([]Project, error) {
	status = strings.ToLower(strings.TrimSpace(status))
	where := `p.deleted_at IS NULL`
	var args []any
	switch status {
	case "", "all":
	case StatusActive, StatusArchived:
		where += ` AND p.status = ?`
		args = append(args, status)
	default:
		return nil, apperr.New(apperr.CodeValInvalid, "Status proyek tidak valid.").WithDetail("field", "status")
	}

	query := projectSelect + ` WHERE ` + where +
		` ORDER BY CASE p.status WHEN 'active' THEN 0 ELSE 1 END, p.name COLLATE NOCASE ASC, p.created_at ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	list := make([]Project, 0)
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	for i := range list {
		folder, err := s.getActiveFolder(ctx, list[i].ID)
		if err != nil {
			return nil, err
		}
		list[i].Folder = folder
	}
	return list, nil
}

// --- Project settings ---

func (s *Service) getSettings(ctx context.Context, projectID string) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT key, value_json FROM project_settings WHERE project_id = ? ORDER BY key ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	settings := make(map[string]string)
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, db.MapError(err)
		}
		var value string
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			return nil, apperr.Wrap(apperr.CodeDBError, "nilai setting proyek tidak valid", err)
		}
		settings[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return settings, nil
}

// GetSetting membaca satu project_settings. Proyek soft-deleted/tidak ada → 404.
func (s *Service) GetSetting(ctx context.Context, projectID, key string) (string, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return "", apperr.New(apperr.CodeValInvalid, "Key setting wajib diisi.").WithDetail("field", "key")
	}
	if _, err := s.loadProject(ctx, projectID, false); err != nil {
		return "", err
	}
	var raw string
	err := s.db.QueryRowContext(ctx,
		`SELECT value_json FROM project_settings WHERE project_id = ? AND key = ?`, projectID, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", db.MapError(err)
	}
	var value string
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return "", apperr.Wrap(apperr.CodeDBError, "nilai setting proyek tidak valid", err)
	}
	return value, nil
}

// SetSetting menulis satu project_settings (upsert).
func (s *Service) SetSetting(ctx context.Context, projectID, key, value string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return apperr.New(apperr.CodeValInvalid, "Key setting wajib diisi.").WithDetail("field", "key")
	}
	if len(key) > maxSettingKeyLen {
		return apperr.New(apperr.CodeValInvalid, "Key setting terlalu panjang.").WithDetail("field", "key")
	}
	if len(value) > maxSettingValLen {
		return apperr.New(apperr.CodeValInvalid, "Nilai setting terlalu panjang.").WithDetail("field", "value")
	}
	if _, err := s.loadProject(ctx, projectID, false); err != nil {
		return err
	}
	if err := s.setSettingTx(ctx, s.db, projectID, key, value, db.NowUTC()); err != nil {
		return err
	}
	return nil
}

type execContexter interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (s *Service) setSettingTx(ctx context.Context, q execContexter, projectID, key, value, now string) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return apperr.Wrap(apperr.CodeValInvalid, "nilai setting tidak dapat di-encode", err)
	}
	_, err = q.ExecContext(ctx, `
		INSERT INTO project_settings(id, project_id, key, value_json, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(project_id, key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
		db.NewID(), projectID, key, string(encoded), now)
	if err != nil {
		return db.MapError(err)
	}
	return nil
}
