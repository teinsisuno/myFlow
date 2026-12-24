package projects

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
)

// Template adalah metadata template proyek (project_templates).
type Template struct {
	ID          string `json:"id"`
	TemplateKey string `json:"templateKey"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Kind        string `json:"kind"`
	StackNote   string `json:"stackNote"`
	CreatedAt   string `json:"createdAt"`
	UpdatedAt   string `json:"updatedAt"`
}

// TemplateInput adalah input pembuatan template pengguna.
type TemplateInput struct {
	Name          string `json:"name"`
	Description   string `json:"description"`
	StackNote     string `json:"stackNote"`
	FromProjectID string `json:"fromProjectId"`
}

type templateContent struct {
	StackNote       string `json:"stackNote,omitempty"`
	SourceProjectID string `json:"sourceProjectId,omitempty"`
}

type builtinTemplate struct {
	Key         string
	Name        string
	Description string
	StackNote   string
}

// Builtin templates (PRD §8.2). Metadata tidak memaksa stack; stackNote hanya
// catatan awal yang disalin ke project_settings saat proyek dibuat.
var builtinTemplates = []builtinTemplate{
	{"blank", "Blank Project", "Proyek kosong tanpa catatan stack awal.", ""},
	{"web-app", "Web Application", "Aplikasi web dengan halaman dan API.", "Catatan awal: aplikasi web (frontend, backend, database). Stack final ditentukan bersama pengguna."},
	{"admin-dashboard", "Admin Dashboard", "Dashboard admin dengan autentikasi dan tabel data.", "Catatan awal: dashboard admin dengan autentikasi, tabel data, dan manajemen pengguna."},
	{"saas-app", "SaaS Application", "Aplikasi SaaS dengan langganan dan akun pengguna.", "Catatan awal: aplikasi SaaS dengan akun pengguna, langganan, dan dashboard."},
	{"rest-api", "REST API", "Layanan REST API dengan validasi request/response.", "Catatan awal: REST API dengan validasi request/response dan database relasional."},
	{"fullstack-app", "Full-stack Application", "Aplikasi full-stack dalam satu workspace.", "Catatan awal: aplikasi full-stack (frontend, backend, database) dalam satu workspace."},
}

// EnsureTemplates men-seed template bawaan secara idempoten. Dipanggil saat startup.
func (s *Service) EnsureTemplates(ctx context.Context) error {
	now := db.NowUTC()
	for _, tpl := range builtinTemplates {
		content, err := json.Marshal(templateContent{StackNote: tpl.StackNote})
		if err != nil {
			return apperr.Wrap(apperr.CodeAppInternal, "gagal menyiapkan template", err)
		}
		_, err = s.db.ExecContext(ctx, `
			INSERT INTO project_templates(id, template_key, name, description, kind, content_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'builtin', ?, ?, ?)
			ON CONFLICT(template_key) DO NOTHING`,
			db.NewID(), tpl.Key, tpl.Name, tpl.Description, string(content), now, now)
		if err != nil {
			return db.MapError(err)
		}
	}
	return nil
}

func scanTemplate(row rowScanner) (Template, error) {
	var tpl Template
	var contentJSON string
	err := row.Scan(&tpl.ID, &tpl.TemplateKey, &tpl.Name, &tpl.Description, &tpl.Kind, &contentJSON, &tpl.CreatedAt, &tpl.UpdatedAt)
	if err != nil {
		return Template{}, err
	}
	var content templateContent
	if contentJSON != "" {
		if err := json.Unmarshal([]byte(contentJSON), &content); err != nil {
			return Template{}, apperr.Wrap(apperr.CodeDBError, "metadata template tidak valid", err)
		}
	}
	tpl.StackNote = content.StackNote
	return tpl, nil
}

const templateSelect = `SELECT id, template_key, name, description, kind, content_json, created_at, updated_at FROM project_templates`

// Templates mengembalikan seluruh template (bawaan lebih dulu, lalu nama).
func (s *Service) Templates(ctx context.Context) ([]Template, error) {
	rows, err := s.db.QueryContext(ctx, templateSelect+
		` ORDER BY CASE kind WHEN 'builtin' THEN 0 ELSE 1 END, name COLLATE NOCASE ASC, template_key ASC`)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	list := make([]Template, 0)
	for rows.Next() {
		tpl, err := scanTemplate(rows)
		if err != nil {
			if _, ok := err.(*apperr.Error); ok {
				return nil, err
			}
			return nil, db.MapError(err)
		}
		list = append(list, tpl)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

func (s *Service) templateByKey(ctx context.Context, key string) (Template, error) {
	return scanTemplate(s.db.QueryRowContext(ctx, templateSelect+` WHERE template_key = ?`, key))
}

// SaveTemplate membuat template pengguna. Bila FromProjectID diisi, metadata
// proyek (deskripsi & catatan stack) disalin sebagai template.
func (s *Service) SaveTemplate(ctx context.Context, input TemplateInput) (Template, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return Template{}, apperr.New(apperr.CodeValInvalid, "Nama template wajib diisi.").WithDetail("field", "name")
	}
	if utf8.RuneCountInString(name) > maxNameLen {
		return Template{}, apperr.Newf(apperr.CodeValInvalid, "Nama template maksimal %d karakter.", maxNameLen).
			WithDetail("field", "name")
	}
	description := strings.TrimSpace(input.Description)
	stackNote := strings.TrimSpace(input.StackNote)
	fromProject := strings.TrimSpace(input.FromProjectID)

	content := templateContent{StackNote: stackNote, SourceProjectID: fromProject}
	if fromProject != "" {
		src, err := s.loadProject(ctx, fromProject, false)
		if err != nil {
			return Template{}, err
		}
		if description == "" {
			description = src.Description
		}
		if stackNote == "" {
			if v, err := s.GetSetting(ctx, fromProject, SettingInitialStack); err == nil {
				content.StackNote = strings.TrimSpace(v)
			}
		}
	}
	if utf8.RuneCountInString(description) > maxDescriptionLen {
		return Template{}, apperr.Newf(apperr.CodeValInvalid, "Deskripsi template maksimal %d karakter.", maxDescriptionLen).
			WithDetail("field", "description")
	}
	if utf8.RuneCountInString(content.StackNote) > 4000 {
		return Template{}, apperr.New(apperr.CodeValInvalid, "Catatan stack terlalu panjang.").WithDetail("field", "stackNote")
	}

	encoded, err := json.Marshal(content)
	if err != nil {
		return Template{}, apperr.Wrap(apperr.CodeAppInternal, "gagal menyiapkan template", err)
	}
	id := db.NewID()
	key := "user-" + id
	now := db.NowUTC()
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO project_templates(id, template_key, name, description, kind, content_json, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'user', ?, ?, ?)`,
			id, key, name, description, string(encoded), now, now); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			Action:     "template.save",
			EntityType: "project_template",
			EntityID:   id,
			Details:    map[string]any{"name": name, "from_project_id": fromProject},
		})
	})
	if err != nil {
		return Template{}, err
	}
	return scanTemplate(s.db.QueryRowContext(ctx, templateSelect+` WHERE id = ?`, id))
}

// DeleteTemplate menghapus template pengguna. Template bawaan ditolak.
func (s *Service) DeleteTemplate(ctx context.Context, id string) error {
	var kind, name string
	err := s.db.QueryRowContext(ctx, `SELECT kind, name FROM project_templates WHERE id = ?`, id).Scan(&kind, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.New(apperr.CodeDBNotFound, "Template tidak ditemukan.")
	}
	if err != nil {
		return db.MapError(err)
	}
	if kind != "user" {
		return apperr.New(apperr.CodeValInvalid, "Template bawaan tidak dapat dihapus.").WithDetail("field", "id")
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM project_templates WHERE id = ? AND kind = 'user'`, id); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			Action:     "template.delete",
			EntityType: "project_template",
			EntityID:   id,
			Details:    map[string]any{"name": name},
		})
	})
}
