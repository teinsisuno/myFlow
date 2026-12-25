package design

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/knowledge"
)

// Token adalah satu design token proyek (tabel design_tokens).
type Token struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	Category  string `json:"category"`
	TokenKey  string `json:"tokenKey"`
	Value     string `json:"value"`
	Notes     string `json:"notes"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// TokenInput adalah input pembuatan/perubahan token.
type TokenInput struct {
	Category string `json:"category"`
	TokenKey string `json:"tokenKey"`
	Value    string `json:"value"`
	Notes    string `json:"notes"`
}

// SettingTokensSeeded menandai bahwa token bawaan sudah pernah di-seed untuk
// proyek (disimpan di project_settings), sehingga pengguna yang sengaja
// menghapus semua token tidak dipaksa mendapat seed ulang.
const SettingTokensSeeded = "design_tokens_seeded"

var (
	tokenKeyRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]*$`)
	hexColorRe   = regexp.MustCompile(`^#([0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	funcColorRe  = regexp.MustCompile(`^(rgb|rgba|hsl|hsla)\([0-9.,%\s/+-]+\)$`)
	cssVarRe     = regexp.MustCompile(`^var\(--[a-z0-9-]+(,\s*[A-Za-z0-9#%.,\s/-]+)?\)$`)
	lengthRe     = regexp.MustCompile(`^\d+(\.\d+)?(px|rem|em|%|pt)$`)
	spacingLenRe = regexp.MustCompile(`^(0|\d+(\.\d+)?(px|rem|em|%|vh|vw|pt))$`)
	fontStackRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9\s,"'\-._]*$`)
	breakpointRe = regexp.MustCompile(`^\d+(\.\d+)?(px|em|rem)$`)
	shadowRe     = regexp.MustCompile(`^[A-Za-z0-9#%.,()\s/+-]+$`)
	layoutRe     = regexp.MustCompile(`^[A-Za-z0-9#%.,()\s/:_+-]+$`)
)

func normalizeTokenCategory(category string) (string, error) {
	c := strings.ToLower(strings.TrimSpace(category))
	if !tokenCategories[c] {
		return "", errInvalidField("category", "Kategori token tidak valid.")
	}
	return c, nil
}

func validateTokenKey(key string) (string, error) {
	k := strings.TrimSpace(key)
	if k == "" {
		return "", errInvalidField("tokenKey", "Token key wajib diisi.")
	}
	if len(k) > maxTokenKeyLen || !tokenKeyRe.MatchString(k) {
		return "", errInvalidField("tokenKey", "Token key harus huruf kecil, angka, titik, atau strip dan diawali huruf/angka.")
	}
	return k, nil
}

// validateTokenValue memvalidasi nilai dasar per kategori token. Nilai
// `var(--nama)` diizinkan untuk semua kategori.
func validateTokenValue(category, value string) (string, error) {
	v := strings.TrimSpace(value)
	invalid := func() (string, error) {
		return "", errInvalidField("value", "Nilai token tidak valid untuk kategori "+category+".")
	}
	if v == "" {
		return "", errInvalidField("value", "Nilai token wajib diisi.")
	}
	if len(v) > maxTokenValueLen || strings.ContainsAny(v, "<>{}\\") {
		return "", errInvalidField("value", "Nilai token tidak valid.")
	}
	if cssVarRe.MatchString(v) {
		return v, nil
	}
	switch category {
	case CategoryColor:
		if hexColorRe.MatchString(v) || funcColorRe.MatchString(v) {
			return v, nil
		}
	case CategoryTypography:
		if lengthRe.MatchString(v) || fontStackRe.MatchString(v) {
			return v, nil
		}
	case CategorySpacing, CategoryRadius:
		parts := strings.Fields(v)
		if len(parts) >= 1 && len(parts) <= 4 {
			all := true
			for _, part := range parts {
				if !spacingLenRe.MatchString(part) {
					all = false
					break
				}
			}
			if all {
				return v, nil
			}
		}
	case CategoryShadow:
		if (v == "none" || shadowRe.MatchString(v)) && (v == "none" || strings.ContainsAny(v, "0123456789")) {
			return v, nil
		}
	case CategoryBreakpoint:
		if breakpointRe.MatchString(v) {
			return v, nil
		}
	case CategoryLayout:
		if layoutRe.MatchString(v) {
			return v, nil
		}
	}
	return invalid()
}

func normalizeTokenInput(input TokenInput) (TokenInput, error) {
	var out TokenInput
	var err error
	if out.Category, err = normalizeTokenCategory(input.Category); err != nil {
		return TokenInput{}, err
	}
	if out.TokenKey, err = validateTokenKey(input.TokenKey); err != nil {
		return TokenInput{}, err
	}
	if out.Value, err = validateTokenValue(out.Category, input.Value); err != nil {
		return TokenInput{}, err
	}
	if out.Notes, err = trimField(input.Notes, "notes", maxTokenNotesLen); err != nil {
		return TokenInput{}, err
	}
	return out, nil
}

const tokenSelect = `
	SELECT id, project_id, category, token_key, value, notes, created_at, updated_at
	FROM design_tokens`

type scanner interface {
	Scan(dest ...any) error
}

func scanToken(row scanner) (Token, error) {
	var t Token
	err := row.Scan(&t.ID, &t.ProjectID, &t.Category, &t.TokenKey, &t.Value, &t.Notes, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

type defaultToken struct {
	category string
	key      string
	value    string
	notes    string
}

// defaultTokens adalah seed awal proyek: palet netral + primary, radius,
// spacing, tipografi, shadow, breakpoint, dan layout dasar.
var defaultTokens = []defaultToken{
	{CategoryColor, "color-primary", "#3b82f6", "Warna utama aksi"},
	{CategoryColor, "color-surface", "#ffffff", "Latar permukaan"},
	{CategoryColor, "color-background", "#f8fafc", "Latar halaman"},
	{CategoryColor, "color-text", "#0f172a", "Teks utama"},
	{CategoryColor, "color-muted", "#64748b", "Teks sekunder"},
	{CategoryColor, "color-border", "#e2e8f0", "Garis batas"},
	{CategoryColor, "color-danger", "#ef4444", "Aksi/status bahaya"},
	{CategoryColor, "color-success", "#10b981", "Status sukses"},
	{CategoryRadius, "radius-sm", "4px", "Sudut kecil"},
	{CategoryRadius, "radius-md", "8px", "Sudut sedang"},
	{CategorySpacing, "spacing-xs", "4px", ""},
	{CategorySpacing, "spacing-sm", "8px", ""},
	{CategorySpacing, "spacing-md", "16px", ""},
	{CategorySpacing, "spacing-lg", "24px", ""},
	{CategoryTypography, "font-sans", "Inter, system-ui, sans-serif", "Font keluarga utama"},
	{CategoryTypography, "font-size-base", "14px", ""},
	{CategoryTypography, "font-size-lg", "18px", ""},
	{CategoryShadow, "shadow-sm", "0 1px 2px rgba(15, 23, 42, 0.08)", ""},
	{CategoryBreakpoint, "breakpoint-md", "768px", ""},
	{CategoryBreakpoint, "breakpoint-lg", "1024px", ""},
	{CategoryLayout, "layout-max-width", "1280px", ""},
}

// EnsureDefaultTokens mengisi token bawaan satu kali per proyek: saat proyek
// dibuat atau saat menu Design System pertama dibuka. Penanda
// project_settings.design_tokens_seeded mencegah seed ulang setelah pengguna
// sengaja menghapus semua token.
func (s *Service) EnsureDefaultTokens(ctx context.Context, projectID string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	now := db.NowUTC()
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var marker int
		err := tx.QueryRowContext(ctx,
			`SELECT 1 FROM project_settings WHERE project_id = ? AND key = ?`,
			projectID, SettingTokensSeeded).Scan(&marker)
		if err == nil {
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return db.MapError(err)
		}
		var count int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM design_tokens WHERE project_id = ?`, projectID).Scan(&count); err != nil {
			return db.MapError(err)
		}
		// Proyek lama yang sudah punya token kustom tidak di-seed, hanya diberi penanda.
		if count == 0 {
			for _, dt := range defaultTokens {
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
					VALUES (?, ?, ?, ?, ?, ?, ?, ?)
					ON CONFLICT(project_id, token_key) DO NOTHING`,
					db.NewID(), projectID, dt.category, dt.key, dt.value, dt.notes, now, now); err != nil {
					return db.MapError(err)
				}
			}
		}
		// value_json disimpan sebagai string JSON agar terbaca oleh getSettings proyek.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO project_settings(id, project_id, key, value_json, updated_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(project_id, key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
			db.NewID(), projectID, SettingTokensSeeded, `"true"`, now); err != nil {
			return db.MapError(err)
		}
		return nil
	})
}

// ListTokens mengembalikan seluruh token proyek urut kategori lalu token_key.
func (s *Service) ListTokens(ctx context.Context, projectID string) ([]Token, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		tokenSelect+` WHERE project_id = ? ORDER BY category ASC, token_key ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	list := make([]Token, 0)
	for rows.Next() {
		t, err := scanToken(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, t)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// CreateToken menambah design token proyek (token_key unik per proyek).
func (s *Service) CreateToken(ctx context.Context, projectID string, input TokenInput) (Token, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Token{}, err
	}
	in, err := normalizeTokenInput(input)
	if err != nil {
		return Token{}, err
	}
	id := db.NewID()
	now := db.NowUTC()
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var one int
		qerr := tx.QueryRowContext(ctx,
			`SELECT 1 FROM design_tokens WHERE project_id = ? AND token_key = ?`, projectID, in.TokenKey).Scan(&one)
		if qerr == nil {
			return apperr.New(apperr.CodeDBConflict, "Token key sudah digunakan di proyek ini.").WithDetail("field", "tokenKey")
		}
		if !errors.Is(qerr, sql.ErrNoRows) {
			return db.MapError(qerr)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, projectID, in.Category, in.TokenKey, in.Value, in.Notes, now, now); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "design.token.create",
			EntityType: "design_token",
			EntityID:   id,
			Details:    map[string]any{"tokenKey": in.TokenKey, "category": in.Category},
		})
	})
	if err != nil {
		return Token{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityDesignToken, id)
	return Token{
		ID: id, ProjectID: projectID, Category: in.Category, TokenKey: in.TokenKey,
		Value: in.Value, Notes: in.Notes, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// UpdateToken mengubah token proyek (termasuk mengganti token_key bila unik).
func (s *Service) UpdateToken(ctx context.Context, projectID, id string, input TokenInput) (Token, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Token{}, err
	}
	in, err := normalizeTokenInput(input)
	if err != nil {
		return Token{}, err
	}
	var result Token
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanToken(tx.QueryRowContext(ctx,
			tokenSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Token")
		}
		if err != nil {
			return db.MapError(err)
		}
		var one int
		qerr := tx.QueryRowContext(ctx,
			`SELECT 1 FROM design_tokens WHERE project_id = ? AND token_key = ? AND id <> ?`,
			projectID, in.TokenKey, id).Scan(&one)
		if qerr == nil {
			return apperr.New(apperr.CodeDBConflict, "Token key sudah digunakan di proyek ini.").WithDetail("field", "tokenKey")
		}
		if !errors.Is(qerr, sql.ErrNoRows) {
			return db.MapError(qerr)
		}
		now := db.NowUTC()
		if _, err := tx.ExecContext(ctx, `
			UPDATE design_tokens SET category = ?, token_key = ?, value = ?, notes = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			in.Category, in.TokenKey, in.Value, in.Notes, now, id, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "design.token.update",
			EntityType: "design_token",
			EntityID:   id,
			Details:    map[string]any{"tokenKey": in.TokenKey, "category": in.Category},
		}); err != nil {
			return err
		}
		result = cur
		result.Category = in.Category
		result.TokenKey = in.TokenKey
		result.Value = in.Value
		result.Notes = in.Notes
		result.UpdatedAt = now
		return nil
	})
	if err != nil {
		return Token{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityDesignToken, id)
	return result, nil
}

// DeleteToken menghapus token proyek.
func (s *Service) DeleteToken(ctx context.Context, projectID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanToken(tx.QueryRowContext(ctx,
			tokenSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Token")
		}
		if err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM design_tokens WHERE id = ? AND project_id = ?`, id, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "design.token.delete",
			EntityType: "design_token",
			EntityID:   id,
			Details:    map[string]any{"tokenKey": cur.TokenKey, "category": cur.Category},
		})
	})
	if err != nil {
		return err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityDesignToken, id)
	return nil
}

// ValidateTokenInput memvalidasi & menormalkan input token tanpa menulis ke DB
// (dipakai fitur AI untuk memeriksa seluruh patch sebelum menerapkan).
func ValidateTokenInput(input TokenInput) (TokenInput, error) {
	return normalizeTokenInput(input)
}
