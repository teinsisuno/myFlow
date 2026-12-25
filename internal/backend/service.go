// Package backend mengelola API registry, backend bindings node UI, pemetaan
// database, aturan validasi, skema respons, dan endpoint tester yang dibatasi
// allowlist — PRD §4.7, §7.2, §18 AC-007.
package backend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/debugx"
)

// Batas isian & pengujian.
const (
	maxMethodLen        = 10
	maxRouteLen         = 300
	maxSummaryLen       = 300
	maxDescriptionLen   = 4000
	maxNameLen          = 120
	maxJSONLen          = 50000
	maxRulesJSONLen     = 20000
	maxColumnsPerSchema = 100
	maxRuleFieldLen     = 200
	maxRuleValueLen     = 300
	maxRuleMessageLen   = 500
	maxHeaderCount      = 50
	maxHeaderNameLen    = 100
	maxHeaderValueLen   = 2000
	maxRequestBodyLen   = 1 << 20
	maxResponseBytes    = 1 << 20
	maxIDLen            = 128
	defaultTimeout      = 10 * time.Second
	testRunKindEndpoint = "endpoint"
)

// SettingAllowlist adalah key project_settings untuk allowlist endpoint tester.
const SettingAllowlist = "endpoint_test_allowlist"

// Method HTTP yang didukung (CHECK api_endpoints.method).
var validMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true,
}

// KnowledgeIndexer menyegarkan satu entitas di indeks pengetahuan proyek.
type KnowledgeIndexer interface {
	RefreshEntity(ctx context.Context, projectID, entityType, entityID string) error
}

// DebugSink menyimpan error ke debug_logs (dipenuhi *debugx.Service).
type DebugSink interface {
	SaveError(ctx context.Context, projectID string, input debugx.ErrorInput) (debugx.DebugLog, error)
}

// Service mengelola backend wiring per proyek.
type Service struct {
	db      *db.DB
	logger  *slog.Logger
	indexer KnowledgeIndexer
	debug   DebugSink

	// Dapat diubah pada test untuk timeout/limit kecil.
	requestTimeout   time.Duration
	maxResponseBytes int64
}

// New membuat Service backend.
func New(database *db.DB, logger *slog.Logger) *Service {
	return &Service{
		db:               database,
		logger:           logger,
		requestTimeout:   defaultTimeout,
		maxResponseBytes: maxResponseBytes,
	}
}

// SetIndexer memasang hook indeks pengetahuan proyek (opsional).
func (s *Service) SetIndexer(indexer KnowledgeIndexer) {
	s.indexer = indexer
}

// SetDebugSink memasang penyimpan error debug_logs (opsional; nil = tanpa sink).
func (s *Service) SetDebugSink(sink DebugSink) {
	s.debug = sink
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

func (s *Service) saveDebugError(ctx context.Context, projectID, message string, metaJSON string) {
	if s.debug == nil {
		return
	}
	if _, err := s.debug.SaveError(ctx, projectID, debugx.ErrorInput{
		Source:   debugx.SourceAPI,
		Severity: debugx.SeverityError,
		Message:  message,
		MetaJSON: metaJSON,
	}); err != nil && s.logger != nil {
		s.logger.Warn("gagal menyimpan error tester ke debug_logs",
			"project_id", projectID, "error", err.Error())
	}
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type scanner interface {
	Scan(dest ...any) error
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

func errLocked(entity, kind string) *apperr.Error {
	return errInvalidField("status", entity+" dalam status "+kind+". Buka kunci secara eksplisit terlebih dahulu.")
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

// normalizeJSONObject memvalidasi objek JSON (kosong → "{}") & mengembalikan
// bentuk kompak.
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
	if err != nil || len(out) > maxLen {
		return "", errInvalidField(field, "Isian JSON terlalu besar.")
	}
	return string(out), nil
}

// normalizeJSONArray memvalidasi array JSON (kosong → "[]").
func normalizeJSONArray(raw, field string, maxLen int) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "[]", nil
	}
	if len(v) > maxLen {
		return "", errInvalidField(field, "Isian JSON terlalu besar.")
	}
	var arr []any
	if err := json.Unmarshal([]byte(v), &arr); err != nil || arr == nil {
		return "", errInvalidField(field, "Isian harus berupa array JSON yang valid.")
	}
	out, err := json.Marshal(arr)
	if err != nil || len(out) > maxLen {
		return "", errInvalidField(field, "Isian JSON terlalu besar.")
	}
	return string(out), nil
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func trimTo(value string, max int) string {
	value = strings.TrimSpace(value)
	if len(value) > max {
		return value[:max]
	}
	return value
}
