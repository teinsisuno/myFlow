package architecture

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"myflow/internal/audit"
	"myflow/internal/db"
)

// ApplyConvertedDraft menulis konten hasil analisis kode Convert ke dokumen
// tab sebagai draft. Dokumen final tidak pernah ditimpa (updated=false).
// Versi tidak berubah; revision_seq naik dan pesan assistant dicatat agar
// jejak revisi terlihat di chat tab.
func (s *Service) ApplyConvertedDraft(ctx context.Context, projectID, tab string, rawContent json.RawMessage) (Document, bool, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Document{}, false, err
	}
	if !isValidDocumentTab(tab) {
		return Document{}, false, errInvalidField("tab", "Tab dokumen tidak valid.")
	}
	canonical, err := normalizeDocumentContent(tab, rawContent)
	if err != nil {
		return Document{}, false, err
	}

	var result Document
	updated := false
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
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
			result = doc
			return nil
		}
		now := documentNowUTC()
		if _, err := tx.ExecContext(ctx, `
			UPDATE architecture_documents
			SET content_json = ?, revision_seq = revision_seq + 1, updated_at = ?
			WHERE id = ? AND project_id = ?`, string(canonical), now, doc.ID, projectID); err != nil {
			return db.MapError(err)
		}
		if _, err := insertDocumentMessage(ctx, tx, doc.ID, "assistant",
			"Diperbarui dari analisis kode Convert.", map[string]any{"source": "convert"}, now); err != nil {
			return err
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "architecture.document.convert_draft",
			EntityType: "architecture_document",
			EntityID:   doc.ID,
			Details:    map[string]any{"tab": tab, "version": doc.Version},
		}); err != nil {
			return err
		}
		refreshed, err := scanDocument(tx.QueryRowContext(ctx, documentSelect+` WHERE id = ?`, doc.ID))
		if err != nil {
			return db.MapError(err)
		}
		result = refreshed
		updated = true
		return nil
	})
	if err != nil {
		return Document{}, false, err
	}
	return result, updated, nil
}
