package architecture

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

const maxDocumentRevisionLen = 8000

func insertDocumentMessage(ctx context.Context, tx *sql.Tx, documentID, role, content string, meta map[string]any, now string) (DocumentMessage, error) {
	if meta == nil {
		meta = map[string]any{}
	}
	rawMeta, err := json.Marshal(meta)
	if err != nil {
		return DocumentMessage{}, errInvalidField("meta", "Meta pesan revisi tidak valid.")
	}
	id := db.NewID()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO architecture_document_messages(id, document_id, role, content, meta_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, id, documentID, role, content, string(rawMeta), now); err != nil {
		return DocumentMessage{}, db.MapError(err)
	}
	return DocumentMessage{ID: id, DocumentID: documentID, Role: role, Content: content, Meta: meta, CreatedAt: now}, nil
}

func scanDocumentQueryRow(row *sql.Row) (Document, error) {
	return scanDocument(row)
}

// StartDocumentRevision memvalidasi input, memastikan dokumen terinisialisasi,
// dan menyimpan pesan user ke chat revisi tab. Versi/status dokumen tidak
// diubah di sini; perubahan baru terjadi saat ApplyDocumentRevision sukses.
func (s *Service) StartDocumentRevision(ctx context.Context, projectID, tab, message string) (Document, DocumentMessage, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Document{}, DocumentMessage{}, err
	}
	if !isValidDocumentTab(tab) {
		return Document{}, DocumentMessage{}, errInvalidField("tab", "Tab dokumen tidak valid.")
	}
	message = strings.TrimSpace(message)
	if message == "" {
		return Document{}, DocumentMessage{}, errInvalidField("message", "Pesan revisi wajib diisi.")
	}
	if utf8.RuneCountInString(message) > maxDocumentRevisionLen {
		return Document{}, DocumentMessage{}, errInvalidField("message", "Pesan revisi terlalu panjang (maks 8000 karakter).")
	}

	var doc Document
	var userMsg DocumentMessage
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := ensureDocuments(ctx, tx, projectID); err != nil {
			return err
		}
		d, err := scanDocumentQueryRow(tx.QueryRowContext(ctx,
			documentSelect+` WHERE project_id = ? AND tab = ?`, projectID, tab))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Dokumen arsitektur")
		}
		if err != nil {
			return db.MapError(err)
		}
		msg, err := insertDocumentMessage(ctx, tx, d.ID, "user", message, nil, documentNowUTC())
		if err != nil {
			return err
		}
		doc = d
		userMsg = msg
		return nil
	})
	if err != nil {
		return Document{}, DocumentMessage{}, err
	}
	return doc, userMsg, nil
}

// ApplyDocumentRevision menerapkan hasil revisi AI ke dokumen. Konten identik
// tidak mengubah status/versi (dokumen final tetap final). Konten berbeda pada
// dokumen final menaikkan versi + menurunkan status ke draft.
func (s *Service) ApplyDocumentRevision(ctx context.Context, projectID, tab string, baseVersion int, baseToken, reply string, newContent json.RawMessage, taskID string) (Document, DocumentMessage, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Document{}, DocumentMessage{}, err
	}
	if !isValidDocumentTab(tab) {
		return Document{}, DocumentMessage{}, errInvalidField("tab", "Tab dokumen tidak valid.")
	}
	canonical, err := normalizeDocumentContent(tab, newContent)
	if err != nil {
		return Document{}, DocumentMessage{}, err
	}
	reply = strings.TrimSpace(reply)

	var result Document
	var assistantMsg DocumentMessage
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := ensureDocuments(ctx, tx, projectID); err != nil {
			return err
		}
		doc, err := scanDocumentQueryRow(tx.QueryRowContext(ctx,
			documentSelect+` WHERE project_id = ? AND tab = ?`, projectID, tab))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Dokumen arsitektur")
		}
		if err != nil {
			return db.MapError(err)
		}
		if doc.Version != baseVersion || doc.RevisionToken() != baseToken {
			return apperr.New(apperr.CodeDBConflict, "Dokumen berubah saat AI memproses revisi. Coba lagi.")
		}
		now := documentNowUTC()
		changed := !bytes.Equal(doc.Content, canonical)
		if changed {
			version := doc.Version
			status := doc.Status
			approvedAt := doc.ApprovedAt
			if doc.Status == DocStatusFinal {
				version++
				status = DocStatusDraft
				approvedAt = ""
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE architecture_documents
				SET version = ?, status = ?, content_json = ?, updated_at = ?, approved_at = ?,
					revision_seq = revision_seq + 1
				WHERE id = ? AND project_id = ?`,
				version, status, string(canonical), now, boolNullString(approvedAt), doc.ID, projectID); err != nil {
				return db.MapError(err)
			}
			doc.Version = version
			doc.Status = status
			doc.Content = canonical
			doc.ApprovedAt = approvedAt
			doc.UpdatedAt = now
			doc.RevisionSeq++
		}
		msg, err := insertDocumentMessage(ctx, tx, doc.ID, "assistant", reply, map[string]any{
			"taskId":  taskID,
			"changed": changed,
		}, now)
		if err != nil {
			return err
		}
		result = doc
		assistantMsg = msg
		return nil
	})
	if err != nil {
		return Document{}, DocumentMessage{}, err
	}
	return result, assistantMsg, nil
}

// ApplyDiscussionSync memperbarui konten dokumen draft dari hasil sinkronisasi
// diskusi. Validasi seluruh update dilakukan sebelum transaksi; dokumen final
// dan baseVersion yang tidak cocok dilewati. Mengembalikan jumlah dokumen yang
// berubah.
func (s *Service) ApplyDiscussionSync(ctx context.Context, projectID string, updates map[string]json.RawMessage, baseVersions map[string]int, baseTokens map[string]string) (int, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return 0, err
	}
	normalized := make(map[string][]byte, len(updates))
	for tab, raw := range updates {
		if !isValidDocumentTab(tab) {
			return 0, errInvalidField("tab", "Tab dokumen tidak valid.")
		}
		canonical, err := normalizeDocumentContent(tab, raw)
		if err != nil {
			return 0, err
		}
		normalized[tab] = canonical
	}

	updated := 0
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := ensureDocuments(ctx, tx, projectID); err != nil {
			return err
		}
		now := documentNowUTC()
		for _, tab := range documentTabOrder {
			canonical, ok := normalized[tab]
			if !ok {
				continue
			}
			doc, err := scanDocumentQueryRow(tx.QueryRowContext(ctx,
				documentSelect+` WHERE project_id = ? AND tab = ?`, projectID, tab))
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return db.MapError(err)
			}
			if doc.Status != DocStatusDraft || doc.Version != baseVersions[tab] {
				continue
			}
			expectedToken, ok := baseTokens[tab]
			if !ok || doc.RevisionToken() != expectedToken {
				return apperr.New(apperr.CodeDBConflict, "Dokumen berubah saat sinkronisasi diskusi. Coba lagi.")
			}
			if bytes.Equal(doc.Content, canonical) {
				continue
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE architecture_documents SET content_json = ?, updated_at = ?, revision_seq = revision_seq + 1
				WHERE id = ? AND project_id = ?`, string(canonical), now, doc.ID, projectID); err != nil {
				return db.MapError(err)
			}
			updated++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return updated, nil
}
