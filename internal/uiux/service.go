// Package uiux mengelola halaman UI proyek, registry node dengan ID stabil
// data-myflow-id dan rekonsiliasinya, versi halaman, state/interaksi/relasi
// node, alur UX, serta dokumen preview kanvas sandbox (PRD §4.6, §6, §7.3).
package uiux

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

// Mode kanvas: PREVIEW, INSPECT, dan DEBUG (runtime error disuntikkan
// frontend lewat lib/canvasRuntime.ts pada penanda dokumen mode debug).
const (
	ModePreview = "preview"
	ModeInspect = "inspect"
	ModeDebug   = "debug"
)

// Relasi node (CHECK ui_node_relationships.relation).
const (
	RelationParentChild = "parent_child"
	RelationSibling     = "sibling"
	RelationTriggers    = "triggers"
	RelationNavigatesTo = "navigates_to"
)

// Kode error khusus registry node (prefiks domain MF-VAL sesuai §6).
const (
	CodeNodeIDLost      = "MF-VAL-NODE_ID_LOST"
	CodeNodeIDFormat    = "MF-VAL-NODE_ID_FORMAT"
	CodeNodeIDDuplicate = "MF-VAL-NODE_ID_DUPLICATE"
	CodeNodeIDForeign   = "MF-VAL-NODE_ID_FOREIGN"
)

// Batas isian.
const (
	maxPageNameLen          = 120
	maxPageRouteLen         = 200
	maxPageDescLen          = 2000
	maxPageJSONLen          = 20000
	maxUXFlowLen            = 100
	maxHTMLLen              = 512 * 1024
	maxNoteLen              = 300
	maxNodeKeyLen           = 64
	maxLabelLen             = 160
	maxClassesLen           = 2000
	maxTailwindLen          = 1000
	maxSpecLen              = 10000
	maxEventLen             = 40
	maxEffectTypeLen        = 40
	maxInteractionTargetLen = 300
	maxFlowEventLen         = 40
	maxFlowToPageLen        = 200
	maxStarterTitleLen      = 200
	defaultVersionNote      = "Halaman dibuat"
	restoreNotePrefix       = "Dipulihkan dari versi "
)

// nodeKeyRe adalah format ID stabil §6: 2–7 segmen [a-z0-9] dipisah satu
// strip (contoh produk-btn-simpan-01), maksimal 64 karakter.
var nodeKeyRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+){1,6}$`)

var (
	pageRouteRe = regexp.MustCompile(`^[A-Za-z0-9/_\-.{}:]*$`)
	eventRe     = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)
	effectRe    = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	toPageRe    = regexp.MustCompile(`^[A-Za-z0-9/_\-.{}:]+$`)

	validStates = map[string]bool{
		"default": true, "hover": true, "focus": true, "active": true, "disabled": true,
		"loading": true, "empty": true, "success": true, "error": true,
	}
)

// KnowledgeIndexer menyegarkan satu entitas di indeks pengetahuan proyek
// setelah data berubah (dipenuhi *knowledge.Service).
type KnowledgeIndexer interface {
	RefreshEntity(ctx context.Context, projectID, entityType, entityID string) error
}

// Service mengelola halaman, node registry, versi, dan definisi UX proyek.
type Service struct {
	db      *db.DB
	logger  *slog.Logger
	indexer KnowledgeIndexer
}

// New membuat Service uiux.
func New(database *db.DB, logger *slog.Logger) *Service {
	return &Service{db: database, logger: logger}
}

// SetIndexer memasang hook indeks pengetahuan (opsional; nil = tanpa indeks).
func (s *Service) SetIndexer(indexer KnowledgeIndexer) {
	s.indexer = indexer
}

func (s *Service) refreshKnowledge(ctx context.Context, projectID, entityType, entityID string) {
	if s.indexer == nil || entityID == "" {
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

// normalizeJSONObject memvalidasi bahwa raw (bila diisi) adalah objek JSON,
// lalu mengembalikannya dalam bentuk kompak dan terurut kunci. Kosong → "{}".
func normalizeJSONObject(raw, field string, maxLen int) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "{}", nil
	}
	if len(v) > maxLen {
		return "", errInvalidField(field, "Isian JSON terlalu besar.")
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(v), &obj); err != nil || obj == nil {
		return "", errInvalidField(field, "Isian harus berupa objek JSON yang valid.")
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return "", errInvalidField(field, "Isian harus berupa objek JSON yang valid.")
	}
	if len(out) > maxLen {
		return "", errInvalidField(field, "Isian JSON terlalu besar.")
	}
	return string(out), nil
}
