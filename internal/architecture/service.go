// Package architecture mengelola diskusi arsitektur, decision registry,
// modul, diagram, dan export arsitektur per proyek (PRD §4.4).
package architecture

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

// Status decision arsitektur (PRD §4.4).
const (
	DecisionDraft      = "draft"
	DecisionApproved   = "approved"
	DecisionLocked     = "locked"
	DecisionSuperseded = "superseded"
)

// Batas panjang isian (rune).
const (
	maxMessageLen       = 20000
	maxMessageMetaBytes = 16 * 1024
	maxDecisionTitleLen = 300
	maxDecisionTextLen  = 10000
	maxAlternatives     = 20
	maxAlternativeLen   = 2000
	maxCompareDecisions = 5
	maxModuleNameLen    = 120
	maxModuleTextLen    = 4000
	maxDependsOn        = 50
	maxDependsOnNameLen = 120
	maxDiagramTitleLen  = 200
	maxDiagramSourceLen = 50000
)

// KnowledgeIndexer menyegarkan satu entitas di indeks pengetahuan proyek
// setelah data berubah (dipenuhi *knowledge.Service).
type KnowledgeIndexer interface {
	RefreshEntity(ctx context.Context, projectID, entityType, entityID string) error
}

// Service mengelola data arsitektur proyek.
type Service struct {
	db      *db.DB
	logger  *slog.Logger
	indexer KnowledgeIndexer
}

// New membuat Service architecture.
func New(database *db.DB, logger *slog.Logger) *Service {
	return &Service{db: database, logger: logger}
}

// SetIndexer memasang hook indeks pengetahuan (opsional; nil = tanpa indeks).
func (s *Service) SetIndexer(indexer KnowledgeIndexer) {
	s.indexer = indexer
}

// refreshKnowledge memanggil hook indeks setelah mutasi sukses. Kegagalan
// indeks hanya dicatat ke log; data utama tetap tersimpan.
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
