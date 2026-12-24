// Package knowledge mengelola indeks pengetahuan proyek (knowledge_index +
// FTS5 knowledge_fts) dan indeks file workspace (file_index) — PRD §5.1.
package knowledge

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"unicode"

	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/projects"
)

// Kategori entitas yang diindeks (sesi_07 ReindexProject).
const (
	EntityIdea                = "idea"
	EntityRequirement         = "requirement"
	EntityUserStory           = "user_story"
	EntityAcceptanceCriterion = "acceptance_criterion"
	EntityDecision            = "decision"
	EntityDesignToken         = "design_token"
	EntityDesignComponent     = "design_component"
	EntityUIPage              = "ui_page"
	EntityUINode              = "ui_node"
	EntityBackendBinding      = "backend_binding"
	EntityAITask              = "ai_task"
)

// Batas hasil pencarian.
const (
	defaultSearchLimit = 20
	maxSearchLimit     = 100
	defaultFileLimit   = 50
	maxFileLimit       = 500
)

// FolderScanner dipenuhi *projects.Service (aturan scan folder workspace sesi_05).
type FolderScanner interface {
	ScanFolder(ctx context.Context, projectID string) (projects.ScanResult, error)
}

// Service mengelola indeks pengetahuan dan file workspace per proyek.
type Service struct {
	db      *db.DB
	scanner FolderScanner
	logger  *slog.Logger
}

// New membuat Service knowledge.
func New(database *db.DB, scanner FolderScanner, logger *slog.Logger) *Service {
	return &Service{db: database, scanner: scanner, logger: logger}
}

// SearchHit adalah satu hasil pencarian knowledge_index via FTS5.
type SearchHit struct {
	ID         string `json:"id"`
	EntityType string `json:"entityType"`
	EntityID   string `json:"entityId"`
	Title      string `json:"title"`
	Body       string `json:"body"`
	UpdatedAt  string `json:"updatedAt"`
}

// OverviewItem adalah jumlah entitas terindeks per kategori.
type OverviewItem struct {
	EntityType string `json:"entityType"`
	Count      int    `json:"count"`
}

// Overview merangkum isi knowledge_index proyek.
type Overview struct {
	Total int            `json:"total"`
	Items []OverviewItem `json:"items"`
}

// ReindexResult merangkum hasil ReindexProject.
type ReindexResult struct {
	Total  int            `json:"total"`
	Counts map[string]int `json:"counts"`
}

// FileEntry adalah satu baris file_index hasil pencarian file.
type FileEntry struct {
	ID        string `json:"id"`
	RelPath   string `json:"relPath"`
	SHA256    string `json:"sha256"`
	SizeBytes int64  `json:"sizeBytes"`
	Language  string `json:"language"`
	IndexedAt string `json:"indexedAt"`
}

func errProjectNotFound() *apperr.Error {
	return apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
}

func ensureProject(ctx context.Context, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, projectID string) error {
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

// IndexEntity melakukan upsert knowledge_index untuk satu entitas; trigger
// menjaga knowledge_fts tetap tersinkron.
func (s *Service) IndexEntity(ctx context.Context, projectID, entityType, entityID, title, body string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	entityType = strings.TrimSpace(entityType)
	entityID = strings.TrimSpace(entityID)
	if entityType == "" {
		return apperr.New(apperr.CodeValInvalid, "Jenis entitas wajib diisi.").WithDetail("field", "entityType")
	}
	if entityID == "" {
		return apperr.New(apperr.CodeValInvalid, "ID entitas wajib diisi.").WithDetail("field", "entityID")
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO knowledge_index(id, project_id, entity_type, entity_id, title, body, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(project_id, entity_type, entity_id) DO UPDATE SET
			title = excluded.title,
			body = excluded.body,
			updated_at = excluded.updated_at`,
		db.NewID(), projectID, entityType, entityID, strings.TrimSpace(title), body, db.NowUTC())
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

// RemoveEntity menghapus satu entitas dari indeks (idempoten).
func (s *Service) RemoveEntity(ctx context.Context, projectID, entityType, entityID string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM knowledge_index WHERE project_id = ? AND entity_type = ? AND entity_id = ?`,
		projectID, strings.TrimSpace(entityType), strings.TrimSpace(entityID)); err != nil {
		return db.MapError(err)
	}
	return nil
}

// Overview menghitung jumlah entitas terindeks per kategori untuk proyek.
func (s *Service) Overview(ctx context.Context, projectID string) (Overview, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Overview{}, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT entity_type, COUNT(*) FROM knowledge_index
		WHERE project_id = ?
		GROUP BY entity_type
		ORDER BY entity_type ASC`, projectID)
	if err != nil {
		return Overview{}, db.MapError(err)
	}
	defer rows.Close()

	ov := Overview{Items: make([]OverviewItem, 0)}
	for rows.Next() {
		var item OverviewItem
		if err := rows.Scan(&item.EntityType, &item.Count); err != nil {
			return Overview{}, db.MapError(err)
		}
		ov.Items = append(ov.Items, item)
		ov.Total += item.Count
	}
	if err := rows.Err(); err != nil {
		return Overview{}, db.MapError(err)
	}
	return ov, nil
}

// buildMatchQuery mengubah input pengguna menjadi ekspresi FTS5 yang aman:
// setiap kata dipecah pada non-huruf/angka menjadi token huruf/angka (sama
// seperti tokenizer unicode61 pada teks terindeks) lalu dijadikan prefix token
// yang dihubungkan AND. Contoh: "ADR-001" → "ADR"* AND "001"*; "e-commerce" →
// "e"* AND "commerce"*. Simbol operator FTS diabaikan karena token dikutip.
func buildMatchQuery(query string) string {
	seen := map[string]bool{}
	tokens := make([]string, 0)
	add := func(token string) {
		if token == "" || seen[token] {
			return
		}
		seen[token] = true
		tokens = append(tokens, `"`+token+`"*`)
	}
	for _, field := range strings.Fields(query) {
		var current strings.Builder
		flush := func() {
			if current.Len() > 0 {
				add(current.String())
				current.Reset()
			}
		}
		for _, r := range field {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				current.WriteRune(r)
			} else {
				flush()
			}
		}
		flush()
	}
	return strings.Join(tokens, " AND ")
}

// Search mencari entitas proyek memakai FTS5 + bm25. Hanya proyek yang diminta.
func (s *Service) Search(ctx context.Context, projectID, query string, limit int) ([]SearchHit, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(query) == "" {
		return nil, apperr.New(apperr.CodeValInvalid, "Kata kunci pencarian wajib diisi.").WithDetail("field", "query")
	}
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	if limit > maxSearchLimit {
		limit = maxSearchLimit
	}
	match := buildMatchQuery(query)
	hits := make([]SearchHit, 0)
	if match == "" {
		return hits, nil
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT k.id, k.entity_type, k.entity_id, k.title, k.body, k.updated_at
		FROM knowledge_fts
		JOIN knowledge_index k ON k.rowid = knowledge_fts.rowid
		WHERE knowledge_fts MATCH ? AND k.project_id = ?
		ORDER BY bm25(knowledge_fts), k.entity_type, k.entity_id
		LIMIT ?`, match, projectID, limit)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	for rows.Next() {
		var h SearchHit
		if err := rows.Scan(&h.ID, &h.EntityType, &h.EntityID, &h.Title, &h.Body, &h.UpdatedAt); err != nil {
			return nil, db.MapError(err)
		}
		hits = append(hits, h)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return hits, nil
}

// RefreshFileIndex memindai folder workspace proyek ke file_index dengan
// aturan yang sama seperti projects.ScanFolder (sesi_05).
func (s *Service) RefreshFileIndex(ctx context.Context, projectID string) (projects.ScanResult, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return projects.ScanResult{}, err
	}
	if s.scanner == nil {
		return projects.ScanResult{}, apperr.New(apperr.CodeAppInternal, "Pemindai folder workspace tidak tersedia.")
	}
	return s.scanner.ScanFolder(ctx, projectID)
}

func escapeLike(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(value)
}

// SearchFiles mencari file_index proyek berdasarkan rel_path atau bahasa.
func (s *Service) SearchFiles(ctx context.Context, projectID, query string, limit int) ([]FileEntry, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = defaultFileLimit
	}
	if limit > maxFileLimit {
		limit = maxFileLimit
	}

	base := `SELECT id, rel_path, sha256, size_bytes, language, indexed_at FROM file_index WHERE project_id = ?`
	args := []any{projectID}
	if q := strings.TrimSpace(query); q != "" {
		pattern := "%" + escapeLike(q) + "%"
		base += ` AND (rel_path LIKE ? ESCAPE '\' OR language LIKE ? ESCAPE '\')`
		args = append(args, pattern, pattern)
	}
	base += ` ORDER BY rel_path COLLATE NOCASE ASC, rel_path ASC LIMIT ?`
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, base, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	files := make([]FileEntry, 0)
	for rows.Next() {
		var f FileEntry
		if err := rows.Scan(&f.ID, &f.RelPath, &f.SHA256, &f.SizeBytes, &f.Language, &f.IndexedAt); err != nil {
			return nil, db.MapError(err)
		}
		files = append(files, f)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return files, nil
}
