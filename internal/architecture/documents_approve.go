package architecture

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/knowledge"
)

// ApproveDocument memfinalkan dokumen (Setuju): memvalidasi konten, menyinkronkan
// ke tabel arsitektur lama dalam transaksi yang sama, menyimpan snapshot versi,
// lalu menandai dokumen final.
func (s *Service) ApproveDocument(ctx context.Context, projectID, tab string) (Document, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Document{}, err
	}
	if !isValidDocumentTab(tab) {
		return Document{}, errInvalidField("tab", "Tab dokumen tidak valid.")
	}
	var result Document
	var decisionRefreshIDs []string
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := ensureDocuments(ctx, tx, projectID); err != nil {
			return err
		}
		doc, err := scanDocument(tx.QueryRowContext(ctx,
			documentSelect+` WHERE project_id = ? AND tab = ?`, projectID, tab))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Dokumen arsitektur")
		}
		if err != nil {
			return db.MapError(err)
		}
		if doc.Status == DocStatusFinal {
			return errInvalidField("status", "Dokumen sudah final.")
		}
		canonical, err := normalizeDocumentContent(tab, doc.Content)
		if err != nil {
			return err
		}
		if err := validateDocumentNotEmpty(tab, canonical); err != nil {
			return err
		}
		now := documentNowUTC()
		switch tab {
		case DocTabDecisions:
			var content DecisionsDoc
			if err := json.Unmarshal(canonical, &content); err != nil {
				return errInvalidField("content", "Konten dokumen keputusan tidak valid.")
			}
			ids, err := syncDecisionsTx(ctx, tx, projectID, doc, content, now)
			if err != nil {
				return err
			}
			decisionRefreshIDs = ids
		case DocTabStructure:
			var content StructureDoc
			if err := json.Unmarshal(canonical, &content); err != nil {
				return errInvalidField("content", "Konten dokumen struktur tidak valid.")
			}
			if err := syncModulesTx(ctx, tx, projectID, content, now); err != nil {
				return err
			}
		case DocTabDBDiagram:
			var content DBDiagramDoc
			if err := json.Unmarshal(canonical, &content); err != nil {
				return errInvalidField("content", "Konten diagram DB tidak valid.")
			}
			if err := syncDBDiagramTx(ctx, tx, projectID, content, now); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE architecture_documents
			SET status = ?, content_json = ?, approved_at = ?, updated_at = ?, revision_seq = revision_seq + 1
			WHERE id = ? AND project_id = ?`,
			DocStatusFinal, string(canonical), now, now, doc.ID, projectID); err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO architecture_document_versions(id, document_id, version, content_json, approved_at)
			VALUES (?, ?, ?, ?, ?)`,
			db.NewID(), doc.ID, doc.Version, string(canonical), now); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "architecture.document.approve",
			EntityType: "architecture_document",
			EntityID:   doc.ID,
			Details:    map[string]any{"tab": tab, "version": doc.Version},
		}); err != nil {
			return err
		}
		doc.Status = DocStatusFinal
		doc.Content = canonical
		doc.ApprovedAt = now
		doc.UpdatedAt = now
		doc.RevisionSeq++
		result = doc
		return nil
	})
	if err != nil {
		return Document{}, err
	}
	for _, id := range decisionRefreshIDs {
		s.refreshKnowledge(ctx, projectID, knowledge.EntityDecision, id)
	}
	return result, nil
}

type decSyncRow struct {
	id, code, title, description, rationale, alternativesJSON, status, docKey string
}

func lockedDecisionError(code string) *apperr.Error {
	return apperr.Newf(apperr.CodeValInvalid,
		"Keputusan %s berstatus terkunci dan tidak dapat diubah atau dihapus oleh dokumen. Buka kunci terlebih dahulu.", code).
		WithDetail("code", code)
}

func normalizedAlternatives(rawJSON string) []string {
	var alts []string
	_ = json.Unmarshal([]byte(rawJSON), &alts)
	return normalizeStringList(alts, true)
}

func syncDecisionsTx(ctx context.Context, tx *sql.Tx, projectID string, doc Document, content DecisionsDoc, now string) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, decision_code, title, description, rationale, alternatives_json, status, doc_key
		FROM architecture_decisions WHERE project_id = ?`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	var existing []decSyncRow
	for rows.Next() {
		var r decSyncRow
		if err := rows.Scan(&r.id, &r.code, &r.title, &r.description, &r.rationale, &r.alternativesJSON, &r.status, &r.docKey); err != nil {
			rows.Close()
			return nil, db.MapError(err)
		}
		existing = append(existing, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, db.MapError(err)
	}
	rows.Close()

	byKey := map[string]*decSyncRow{}
	byCode := map[string]*decSyncRow{}
	for i := range existing {
		r := &existing[i]
		if r.docKey != "" {
			byKey[r.docKey] = r
			byCode[r.code] = r
		}
	}
	var maxNum int
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(CAST(SUBSTR(decision_code, 5) AS INTEGER)), 0)
		FROM architecture_decisions WHERE project_id = ? AND decision_code LIKE 'ADR-%'`, projectID).Scan(&maxNum); err != nil {
		return nil, db.MapError(err)
	}

	matched := map[string]bool{}
	changedIDs := make([]string, 0)
	for _, item := range content.Decisions {
		var target *decSyncRow
		if item.Key != "" {
			target = byKey[item.Key]
		}
		if target == nil && strings.TrimSpace(item.Code) != "" {
			target = byCode[strings.TrimSpace(item.Code)]
		}
		if target != nil {
			if target.status == DecisionLocked {
				unchanged := target.docKey == item.Key &&
					target.title == item.Title &&
					target.description == item.Description &&
					target.rationale == item.Rationale &&
					slices.Equal(normalizedAlternatives(target.alternativesJSON), item.Alternatives)
				if !unchanged {
					return nil, lockedDecisionError(target.code)
				}
				matched[target.id] = true
				continue
			}
			altsJSON, err := json.Marshal(item.Alternatives)
			if err != nil {
				return nil, errInvalidField("alternatives", "Alternatif keputusan tidak valid.")
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE architecture_decisions
				SET doc_key = ?, title = ?, description = ?, rationale = ?, alternatives_json = ?,
					status = ?, version = ?, approved_at = ?, locked_at = NULL, updated_at = ?
				WHERE id = ? AND project_id = ?`,
				item.Key, item.Title, item.Description, item.Rationale, string(altsJSON),
				DecisionApproved, doc.Version, now, now, target.id, projectID); err != nil {
				return nil, db.MapError(err)
			}
			matched[target.id] = true
			changedIDs = append(changedIDs, target.id)
			continue
		}

		maxNum++
		code := fmt.Sprintf("ADR-%03d", maxNum)
		altsJSON, err := json.Marshal(item.Alternatives)
		if err != nil {
			return nil, errInvalidField("alternatives", "Alternatif keputusan tidak valid.")
		}
		id := db.NewID()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO architecture_decisions(id, project_id, decision_code, title, description,
				rationale, alternatives_json, status, version, created_at, updated_at, approved_at, doc_key)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, projectID, code, item.Title, item.Description, item.Rationale, string(altsJSON),
			DecisionApproved, doc.Version, now, now, now, item.Key); err != nil {
			return nil, db.MapError(err)
		}
		matched[id] = true
		changedIDs = append(changedIDs, id)
	}

	for i := range existing {
		r := &existing[i]
		if r.docKey == "" || matched[r.id] {
			continue
		}
		if r.status == DecisionLocked {
			return nil, lockedDecisionError(r.code)
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM architecture_decisions WHERE id = ? AND project_id = ?`, r.id, projectID); err != nil {
			return nil, db.MapError(err)
		}
		changedIDs = append(changedIDs, r.id)
	}
	return changedIDs, nil
}

type modSyncRow struct {
	id, name, description, responsibility, dependsOnJSON, docKey string
}

func syncModulesTx(ctx context.Context, tx *sql.Tx, projectID string, content StructureDoc, now string) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, name, description, responsibility, depends_on_json, doc_key
		FROM architecture_modules WHERE project_id = ?`, projectID)
	if err != nil {
		return db.MapError(err)
	}
	var existing []modSyncRow
	for rows.Next() {
		var r modSyncRow
		if err := rows.Scan(&r.id, &r.name, &r.description, &r.responsibility, &r.dependsOnJSON, &r.docKey); err != nil {
			rows.Close()
			return db.MapError(err)
		}
		existing = append(existing, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return db.MapError(err)
	}
	rows.Close()

	byKey := map[string]*modSyncRow{}
	byName := map[string]*modSyncRow{}
	legacyNames := map[string]bool{}
	for i := range existing {
		r := &existing[i]
		if r.docKey != "" {
			byKey[r.docKey] = r
			byName[strings.ToLower(r.name)] = r
		} else {
			legacyNames[strings.ToLower(r.name)] = true
		}
	}

	for _, item := range content.Modules {
		if legacyNames[strings.ToLower(item.Name)] {
			return apperr.Newf(apperr.CodeValInvalid,
				"Modul dengan nama %q sudah ada sebagai modul lama (non-dokumen). Ganti nama modul di dokumen atau hapus modul lama terlebih dahulu.", item.Name).
				WithDetail("name", item.Name)
		}
	}

	matched := map[string]bool{}
	for _, item := range content.Modules {
		target := byKey[item.Key]
		if target == nil {
			target = byName[strings.ToLower(item.Name)]
		}
		depsJSON, err := json.Marshal(item.DependsOn)
		if err != nil {
			return errInvalidField("dependsOn", "Dependensi modul tidak valid.")
		}
		if target != nil {
			if target.docKey == "" {
				return apperr.Newf(apperr.CodeValInvalid,
					"Modul dengan nama %q sudah ada sebagai modul lama (non-dokumen). Ganti nama modul di dokumen atau hapus modul lama terlebih dahulu.", item.Name).
					WithDetail("name", item.Name)
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE architecture_modules
				SET doc_key = ?, name = ?, folder_path = ?, description = ?, responsibility = ?, depends_on_json = ?, updated_at = ?
				WHERE id = ? AND project_id = ?`,
				item.Key, item.Name, item.Folder, item.Description, item.Responsibility, string(depsJSON), now, target.id, projectID); err != nil {
				return db.MapError(err)
			}
			matched[target.id] = true
			continue
		}
		id := db.NewID()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO architecture_modules(id, project_id, name, description, responsibility,
				depends_on_json, doc_key, folder_path, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, projectID, item.Name, item.Description, item.Responsibility, string(depsJSON),
			item.Key, item.Folder, now, now); err != nil {
			return db.MapError(err)
		}
		matched[id] = true
	}

	for i := range existing {
		r := &existing[i]
		if r.docKey == "" || matched[r.id] {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM architecture_modules WHERE id = ? AND project_id = ?`, r.id, projectID); err != nil {
			return db.MapError(err)
		}
	}
	return nil
}

func syncDBDiagramTx(ctx context.Context, tx *sql.Tx, projectID string, content DBDiagramDoc, now string) error {
	var id string
	err := tx.QueryRowContext(ctx, `
		SELECT id FROM architecture_diagrams
		WHERE project_id = ? AND doc_key = 'db_diagram' LIMIT 1`, projectID).Scan(&id)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO architecture_diagrams(id, project_id, title, kind, source, doc_key, created_at, updated_at)
			VALUES (?, ?, ?, 'mermaid', ?, 'db_diagram', ?, ?)`,
			db.NewID(), projectID, content.Title, content.Source, now, now); err != nil {
			return db.MapError(err)
		}
		return nil
	case err != nil:
		return db.MapError(err)
	default:
		if _, err := tx.ExecContext(ctx, `
			UPDATE architecture_diagrams
			SET title = ?, kind = 'mermaid', source = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			content.Title, content.Source, now, id, projectID); err != nil {
			return db.MapError(err)
		}
		return nil
	}
}
