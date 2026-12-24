// Package idea mengelola The Idea, requirements, user stories, dan acceptance
// criteria per proyek (PRD §4.3, §11.3).
package idea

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

// Status siklus hidup requirement, user story, dan acceptance criteria.
const (
	StatusDraft      = "draft"
	StatusApproved   = "approved"
	StatusRejected   = "rejected"
	StatusSuperseded = "superseded"
)

// Source asal data: dibuat pengguna atau draft AI (tidak pernah otomatis resmi).
const (
	SourceUser = "user"
	SourceAI   = "ai"
)

// Status turunan The Idea.
const (
	IdeaStatusDraft    = "draft"
	IdeaStatusComplete = "complete"
)

// Batas panjang isian (rune).
const (
	maxIdeaFieldLen = 20000
	maxTitleLen     = 300
	maxShortTextLen = 2000
	maxLongTextLen  = 10000
)

// KnowledgeIndexer menyegarkan satu entitas di indeks pengetahuan proyek
// setelah data berubah (dipenuhi *knowledge.Service).
type KnowledgeIndexer interface {
	RefreshEntity(ctx context.Context, projectID, entityType, entityID string) error
}

// Service mengelola data The Idea dan turunannya.
type Service struct {
	db      *db.DB
	logger  *slog.Logger
	indexer KnowledgeIndexer
}

// New membuat Service idea.
func New(database *db.DB, logger *slog.Logger) *Service {
	return &Service{db: database, logger: logger}
}

// SetIndexer memasang hook indeks pengetahuan (opsional; nil = tanpa indeks).
func (s *Service) SetIndexer(indexer KnowledgeIndexer) {
	s.indexer = indexer
}

// refreshKnowledge memanggil hook indeks setelah mutasi sukses. Kegagalan
// indeks hanya dicatat ke log; data utama tetap tersimpan (ReindexProject
// dapat membangun ulang indeks).
func (s *Service) refreshKnowledge(ctx context.Context, projectID, entityType, entityID string) {
	if s.indexer == nil {
		return
	}
	if err := s.indexer.RefreshEntity(ctx, projectID, entityType, entityID); err != nil && s.logger != nil {
		s.logger.Warn("gagal memperbarui indeks pengetahuan",
			"entity_type", entityType, "entity_id", entityID, "error", err.Error())
	}
}

// rowQuerier dipenuhi *sql.DB dan *sql.Tx.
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

// trimField memangkas spasi dan memvalidasi panjang maksimum isian.
func trimField(value, field string, maxLen int) (string, error) {
	v := strings.TrimSpace(value)
	if maxLen > 0 && utf8.RuneCountInString(v) > maxLen {
		return "", apperr.Newf(apperr.CodeValInvalid, "Isian maksimal %d karakter.", maxLen).
			WithDetail("field", field)
	}
	return v, nil
}

// requireField memangkas spasi dan menolak isian kosong.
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

// normalizeSource mengubah source kosong menjadi "user" dan menolak nilai asing.
func normalizeSource(source string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(source))
	if s == "" {
		return SourceUser, nil
	}
	if s != SourceUser && s != SourceAI {
		return "", errInvalidField("source", "Sumber tidak valid.")
	}
	return s, nil
}

func isValidStatus(status string) bool {
	switch status {
	case StatusDraft, StatusApproved, StatusRejected, StatusSuperseded:
		return true
	}
	return false
}

// canTransition mengizinkan draft→approved/rejected, approved→superseded,
// rejected→draft. Transisi lain (termasuk ke status yang sama) ditolak.
func canTransition(from, to string) bool {
	switch from {
	case StatusDraft:
		return to == StatusApproved || to == StatusRejected
	case StatusApproved:
		return to == StatusSuperseded
	case StatusRejected:
		return to == StatusDraft
	}
	return false
}

func validateTransition(from, to string) error {
	if !isValidStatus(to) {
		return errInvalidField("status", "Status tidak valid.")
	}
	if !canTransition(from, to) {
		return apperr.Newf(apperr.CodeValInvalid, "Transisi status %s → %s tidak diizinkan.", from, to).
			WithDetail("from", from).WithDetail("to", to)
	}
	return nil
}

func boolNullString(s string) any {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return s
}
