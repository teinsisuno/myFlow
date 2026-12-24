// Package design mengelola design token, component registry, versi komponen,
// built-in library, dan dokumen preview sandbox Design System (PRD §4.5, §6, §7.3).
package design

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

// Kategori design token.
const (
	CategoryColor      = "color"
	CategoryTypography = "typography"
	CategorySpacing    = "spacing"
	CategoryRadius     = "radius"
	CategoryShadow     = "shadow"
	CategoryBreakpoint = "breakpoint"
	CategoryLayout     = "layout"
)

// Kategori komponen (sesuai CHECK design_components.category).
const (
	ComponentButton     = "button"
	ComponentInput      = "input"
	ComponentCard       = "card"
	ComponentTable      = "table"
	ComponentModal      = "modal"
	ComponentDropdown   = "dropdown"
	ComponentNavigation = "navigation"
	ComponentForm       = "form"
	ComponentFeedback   = "feedback"
	ComponentOther      = "other"
)

// Batas panjang isian (rune / byte).
const (
	maxTokenKeyLen      = 100
	maxTokenValueLen    = 200
	maxTokenNotesLen    = 1000
	maxComponentNameLen = 120
	maxComponentDescLen = 2000
	maxTemplateLen      = 50000
	maxCSSTextLen       = 50000
	maxTailwindLen      = 1000
	maxVariantLen       = 30
	maxVersionNoteLen   = 300
	maxSpecDimensionLen = 200
	maxSpecAccessLen    = 500
	maxSpecListItems    = 20
	maxSpecItemLen      = 60
)

var (
	tokenCategories = map[string]bool{
		CategoryColor: true, CategoryTypography: true, CategorySpacing: true,
		CategoryRadius: true, CategoryShadow: true, CategoryBreakpoint: true, CategoryLayout: true,
	}
	componentCategories = map[string]bool{
		ComponentButton: true, ComponentInput: true, ComponentCard: true, ComponentTable: true,
		ComponentModal: true, ComponentDropdown: true, ComponentNavigation: true,
		ComponentForm: true, ComponentFeedback: true, ComponentOther: true,
	}
)

// KnowledgeIndexer menyegarkan satu entitas di indeks pengetahuan proyek
// setelah data berubah (dipenuhi *knowledge.Service).
type KnowledgeIndexer interface {
	RefreshEntity(ctx context.Context, projectID, entityType, entityID string) error
}

// Service mengelola design token, komponen, versi, dan preview proyek.
type Service struct {
	db      *db.DB
	logger  *slog.Logger
	indexer KnowledgeIndexer
}

// New membuat Service design.
func New(database *db.DB, logger *slog.Logger) *Service {
	return &Service{db: database, logger: logger}
}

// SetIndexer memasang hook indeks pengetahuan (opsional; nil = tanpa indeks).
func (s *Service) SetIndexer(indexer KnowledgeIndexer) {
	s.indexer = indexer
}

func (s *Service) refreshKnowledge(ctx context.Context, projectID, entityType, entityID string) {
	if s.indexer == nil {
		return
	}
	if err := s.indexer.RefreshEntity(ctx, projectID, entityType, entityID); err != nil && s.logger != nil {
		s.logger.Warn("gagal memperbarui indeks pengetahuan",
			"entity_type", entityType, "entity_id", entityID, "error", err.Error())
	}
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func errProjectNotFound() *apperr.Error {
	return apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
}

func errNotFound(entity string) *apperr.Error {
	return apperr.New(apperr.CodeDBNotFound, entity+" tidak ditemukan.")
}

func errInvalidField(field, message string) *apperr.Error {
	return apperr.New(apperr.CodeValInvalid, message).WithDetail("field", field)
}

// ensureProject memastikan proyek ada dan tidak soft-deleted (isolasi proyek).
func ensureProject(ctx context.Context, q rowQuerier, projectID string) error {
	if strings.TrimSpace(projectID) == "" {
		return errProjectNotFound()
	}
	var one int
	err := q.QueryRowContext(ctx,
		`SELECT 1 FROM projects WHERE id = ? AND deleted_at IS NULL`, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return errProjectNotFound()
	}
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

func trimField(value, field string, maxLen int) (string, error) {
	v := strings.TrimSpace(value)
	if maxLen > 0 && utf8.RuneCountInString(v) > maxLen {
		return "", apperr.Newf(apperr.CodeValInvalid, "Isian maksimal %d karakter.", maxLen).
			WithDetail("field", field)
	}
	return v, nil
}

func requireField(value, field string, maxLen int) (string, error) {
	v, err := trimField(value, field, maxLen)
	if err != nil {
		return "", err
	}
	if v == "" {
		return "", errInvalidField(field, "Isian wajib diisi.")
	}
	return v, nil
}

func boolNullString(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
