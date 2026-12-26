package architecture

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"myflow/internal/db"
)

// documentNowUTC memakai presisi nanodetik untuk token optimistik dokumen
// (updated_at dokumen harus berubah pada setiap mutasi walau dalam detik sama).
func documentNowUTC() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z")
}

type documentQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

var documentTabOrder = []string{DocTabDecisions, DocTabStructure, DocTabDBDiagram}

func marshalDocumentContent(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		return json.RawMessage(`{}`)
	}
	return raw
}

func seedDocKey(title, id string, used map[string]bool) string {
	base := slugify(title)
	if base == "" {
		base = "item"
	}
	short := strings.ToLower(id)
	if len(short) > 8 {
		short = short[:8]
	}
	suffix := "-" + short
	for n := 0; ; n++ {
		candidate := base + suffix
		if n > 0 {
			candidate = base + suffix + "-" + strconv.Itoa(n)
		}
		runes := []rune(candidate)
		if len(runes) > 64 {
			candidate = string(runes[:64])
		}
		candidate = strings.Trim(candidate, "-")
		if candidate != "" && !used[candidate] && documentKeyPattern.MatchString(candidate) {
			used[candidate] = true
			return candidate
		}
	}
}

// ensureDocuments membuat dokumen yang belum ada untuk proyek dan men-seed
// konten draft v1 dari baris arsitektur lama (doc_key dikaitkan). Harus
// dipanggil dengan q yang aman untuk urutan tulis (tx atau DB).
func ensureDocuments(ctx context.Context, q documentQuerier, projectID string) error {
	existing := map[string]bool{}
	rows, err := q.QueryContext(ctx, `SELECT tab FROM architecture_documents WHERE project_id = ?`, projectID)
	if err != nil {
		return db.MapError(err)
	}
	for rows.Next() {
		var tab string
		if err := rows.Scan(&tab); err != nil {
			rows.Close()
			return db.MapError(err)
		}
		existing[tab] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return db.MapError(err)
	}
	rows.Close()
	if len(existing) == 3 {
		return nil
	}

	now := documentNowUTC()

	if !existing[DocTabDecisions] {
		content, err := seedDecisionsDoc(ctx, q, projectID)
		if err != nil {
			return err
		}
		if err := insertDocument(ctx, q, projectID, DocTabDecisions, content, now); err != nil {
			return err
		}
	}
	if !existing[DocTabStructure] {
		content, err := seedStructureDoc(ctx, q, projectID)
		if err != nil {
			return err
		}
		if err := insertDocument(ctx, q, projectID, DocTabStructure, content, now); err != nil {
			return err
		}
	}
	if !existing[DocTabDBDiagram] {
		content, err := seedDBDiagramDoc(ctx, q, projectID)
		if err != nil {
			return err
		}
		if err := insertDocument(ctx, q, projectID, DocTabDBDiagram, content, now); err != nil {
			return err
		}
	}
	return nil
}

func insertDocument(ctx context.Context, q documentQuerier, projectID, tab string, content json.RawMessage, now string) error {
	if _, err := q.ExecContext(ctx, `
		INSERT INTO architecture_documents(id, project_id, tab, version, status, content_json, created_at, updated_at)
		VALUES (?, ?, ?, 1, ?, ?, ?, ?)`,
		db.NewID(), projectID, tab, DocStatusDraft, string(content), now, now); err != nil {
		return db.MapError(err)
	}
	return nil
}

func seedDecisionsDoc(ctx context.Context, q documentQuerier, projectID string) (json.RawMessage, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, decision_code, title, description, rationale, alternatives_json, doc_key
		FROM architecture_decisions WHERE project_id = ?
		ORDER BY created_at ASC, rowid ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	type legacyDecision struct {
		id, code, title, description, rationale, alternatives, docKey string
	}
	var legacy []legacyDecision
	used := map[string]bool{}
	for rows.Next() {
		var d legacyDecision
		if err := rows.Scan(&d.id, &d.code, &d.title, &d.description, &d.rationale, &d.alternatives, &d.docKey); err != nil {
			rows.Close()
			return nil, db.MapError(err)
		}
		legacy = append(legacy, d)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, db.MapError(err)
	}
	rows.Close()

	doc := DecisionsDoc{Decisions: make([]DecisionDocItem, 0, len(legacy))}
	for i := range legacy {
		d := &legacy[i]
		key := strings.TrimSpace(d.docKey)
		if key == "" {
			key = seedDocKey(d.title, d.id, used)
			if _, err := q.ExecContext(ctx, `UPDATE architecture_decisions SET doc_key = ? WHERE id = ?`, key, d.id); err != nil {
				return nil, db.MapError(err)
			}
		} else {
			used[key] = true
		}
		alts := []string{}
		_ = json.Unmarshal([]byte(d.alternatives), &alts)
		doc.Decisions = append(doc.Decisions, DecisionDocItem{
			Key:          key,
			Code:         d.code,
			Title:        d.title,
			Description:  d.description,
			Rationale:    d.rationale,
			Alternatives: alts,
		})
	}
	canonical, err := normalizeDocumentContent(DocTabDecisions, marshalDocumentContent(doc))
	if err != nil {
		return nil, err
	}
	return canonical, nil
}

func seedStructureDoc(ctx context.Context, q documentQuerier, projectID string) (json.RawMessage, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, name, description, responsibility, depends_on_json, doc_key, folder_path
		FROM architecture_modules WHERE project_id = ?
		ORDER BY created_at ASC, rowid ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	type legacyModule struct {
		id, name, description, responsibility, dependsOn, docKey, folderPath string
	}
	var legacy []legacyModule
	used := map[string]bool{}
	for rows.Next() {
		var m legacyModule
		if err := rows.Scan(&m.id, &m.name, &m.description, &m.responsibility, &m.dependsOn, &m.docKey, &m.folderPath); err != nil {
			rows.Close()
			return nil, db.MapError(err)
		}
		legacy = append(legacy, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, db.MapError(err)
	}
	rows.Close()

	// Tabel lama unik peka huruf besar/kecil; dokumen baru mewajibkan nama
	// modul unik case-insensitive. Lewati duplikat case pertama secara
	// deterministik agar inisialisasi tidak gagal (barisnya tetap legacy).
	keptIdx := make([]int, 0, len(legacy))
	seenLower := map[string]bool{}
	for i := range legacy {
		lower := strings.ToLower(strings.TrimSpace(legacy[i].name))
		if seenLower[lower] {
			continue
		}
		seenLower[lower] = true
		keptIdx = append(keptIdx, i)
	}
	namesByLower := map[string]string{}
	for _, i := range keptIdx {
		trimmed := strings.TrimSpace(legacy[i].name)
		namesByLower[strings.ToLower(trimmed)] = trimmed
	}
	doc := StructureDoc{Summary: "", Entries: []FolderEntry{}, Modules: make([]StructureModule, 0, len(keptIdx))}
	for _, idx := range keptIdx {
		m := &legacy[idx]
		key := strings.TrimSpace(m.docKey)
		if key == "" {
			key = seedDocKey(m.name, m.id, used)
			if _, err := q.ExecContext(ctx, `UPDATE architecture_modules SET doc_key = ? WHERE id = ?`, key, m.id); err != nil {
				return nil, db.MapError(err)
			}
		} else {
			used[key] = true
		}
		deps := unmarshalDependsOn(m.dependsOn)
		kept := make([]string, 0, len(deps))
		for _, dep := range deps {
			actual, ok := namesByLower[strings.ToLower(strings.TrimSpace(dep))]
			if ok && actual != strings.TrimSpace(m.name) {
				kept = append(kept, actual)
			}
		}
		doc.Modules = append(doc.Modules, StructureModule{
			Key:            key,
			Name:           m.name,
			Folder:         strings.TrimSpace(m.folderPath),
			Responsibility: m.responsibility,
			Description:    m.description,
			DependsOn:      kept,
		})
	}
	canonical, err := normalizeDocumentContent(DocTabStructure, marshalDocumentContent(doc))
	if err != nil {
		return nil, err
	}
	return canonical, nil
}

func seedDBDiagramDoc(ctx context.Context, q documentQuerier, projectID string) (json.RawMessage, error) {
	var id, title, source string
	err := q.QueryRowContext(ctx, `
		SELECT id, title, source FROM architecture_diagrams
		WHERE project_id = ? AND doc_key = 'db_diagram'
		ORDER BY created_at ASC, rowid ASC LIMIT 1`, projectID).Scan(&id, &title, &source)
	if errors.Is(err, sql.ErrNoRows) {
		err = q.QueryRowContext(ctx, `
			SELECT id, title, source FROM architecture_diagrams
			WHERE project_id = ? AND doc_key = '' AND source LIKE 'erDiagram%'
			ORDER BY created_at ASC, rowid ASC LIMIT 1`, projectID).Scan(&id, &title, &source)
		if err == nil {
			if _, e := q.ExecContext(ctx, `UPDATE architecture_diagrams SET doc_key = 'db_diagram' WHERE id = ?`, id); e != nil {
				return nil, db.MapError(e)
			}
		}
	}
	doc := DBDiagramDoc{Title: "Diagram Database", Source: "", Notes: ""}
	if err == nil {
		doc.Title = title
		doc.Source = source
	} else if !errors.Is(err, sql.ErrNoRows) {
		return nil, db.MapError(err)
	}
	canonical, err := normalizeDocumentContent(DocTabDBDiagram, marshalDocumentContent(doc))
	if err != nil {
		return nil, err
	}
	return canonical, nil
}

const documentSelect = `
	SELECT id, project_id, tab, version, revision_seq, status, content_json, created_at, updated_at, COALESCE(approved_at, '')
	FROM architecture_documents`

func scanDocument(row scanner) (Document, error) {
	var d Document
	var content string
	err := row.Scan(&d.ID, &d.ProjectID, &d.Tab, &d.Version, &d.RevisionSeq, &d.Status, &content, &d.CreatedAt, &d.UpdatedAt, &d.ApprovedAt)
	if err != nil {
		return Document{}, err
	}
	d.Content = json.RawMessage(content)
	return d, nil
}

func queryDocuments(ctx context.Context, q documentQuerier, projectID string) ([]Document, error) {
	rows, err := q.QueryContext(ctx, documentSelect+`
		WHERE project_id = ?
		ORDER BY CASE tab WHEN 'decisions' THEN 1 WHEN 'structure' THEN 2 WHEN 'db_diagram' THEN 3 ELSE 4 END`,
		projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	docs := make([]Document, 0, 3)
	for rows.Next() {
		d, err := scanDocument(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		docs = append(docs, d)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return docs, nil
}

// GetDocuments memastikan dokumen arsitektur proyek terinisialisasi lalu
// mengembalikan ketiganya berurutan decisions, structure, db_diagram.
func (s *Service) GetDocuments(ctx context.Context, projectID string) ([]Document, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	if err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		return ensureDocuments(ctx, tx, projectID)
	}); err != nil {
		return nil, err
	}
	docs, err := queryDocuments(ctx, s.db, projectID)
	if err != nil {
		return nil, err
	}
	return docs, nil
}

// GetDocument mengembalikan satu dokumen berdasarkan tab.
func (s *Service) GetDocument(ctx context.Context, projectID, tab string) (Document, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Document{}, err
	}
	if !isValidDocumentTab(tab) {
		return Document{}, errInvalidField("tab", "Tab dokumen tidak valid.")
	}
	if err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		return ensureDocuments(ctx, tx, projectID)
	}); err != nil {
		return Document{}, err
	}
	doc, err := scanDocument(s.db.QueryRowContext(ctx, documentSelect+` WHERE project_id = ? AND tab = ?`, projectID, tab))
	if errors.Is(err, sql.ErrNoRows) {
		return Document{}, errNotFound("Dokumen arsitektur")
	}
	if err != nil {
		return Document{}, db.MapError(err)
	}
	return doc, nil
}

// ListDocumentMessages mengembalikan riwayat chat revisi satu tab dokumen.
func (s *Service) ListDocumentMessages(ctx context.Context, projectID, tab string) ([]DocumentMessage, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	if !isValidDocumentTab(tab) {
		return nil, errInvalidField("tab", "Tab dokumen tidak valid.")
	}
	if err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		return ensureDocuments(ctx, tx, projectID)
	}); err != nil {
		return nil, err
	}
	doc, err := scanDocument(s.db.QueryRowContext(ctx, documentSelect+` WHERE project_id = ? AND tab = ?`, projectID, tab))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound("Dokumen arsitektur")
	}
	if err != nil {
		return nil, db.MapError(err)
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, document_id, role, content, meta_json, created_at
		FROM architecture_document_messages WHERE document_id = ?
		ORDER BY created_at ASC, rowid ASC`, doc.ID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	out := make([]DocumentMessage, 0)
	for rows.Next() {
		var m DocumentMessage
		var rawMeta string
		if err := rows.Scan(&m.ID, &m.DocumentID, &m.Role, &m.Content, &rawMeta, &m.CreatedAt); err != nil {
			return nil, db.MapError(err)
		}
		m.Meta = map[string]any{}
		if strings.TrimSpace(rawMeta) != "" {
			_ = json.Unmarshal([]byte(rawMeta), &m.Meta)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return out, nil
}
