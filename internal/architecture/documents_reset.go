package architecture

import (
	"context"
	"database/sql"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/knowledge"
)

// ResetArchitecture mengulang Diskusi Arsitektur dari nol untuk proyek: hapus
// chat, dokumen + versi + pesan, data arsitektur lama, proposal arsitektur, dan
// indeks pengetahuan keputusan. The Idea dan data proyek lain tidak disentuh.
// Ditolak bila masih ada task AI aktif untuk proyek.
func (s *Service) ResetArchitecture(ctx context.Context, projectID string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var active int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(*) FROM ai_tasks
			WHERE project_id = ? AND status IN ('queued', 'running', 'waiting_approval')`, projectID).Scan(&active); err != nil {
			return db.MapError(err)
		}
		if active > 0 {
			return apperr.New(apperr.CodeValInvalid,
				"Masih ada task AI berjalan untuk proyek ini. Selesaikan atau batalkan task terlebih dahulu.")
		}

		stmts := []string{
			`DELETE FROM architecture_document_messages WHERE document_id IN (
				SELECT id FROM architecture_documents WHERE project_id = ?)`,
			`DELETE FROM architecture_document_versions WHERE document_id IN (
				SELECT id FROM architecture_documents WHERE project_id = ?)`,
			`DELETE FROM architecture_documents WHERE project_id = ?`,
			`DELETE FROM architecture_chats WHERE project_id = ?`,
			`DELETE FROM architecture_decisions WHERE project_id = ?`,
			`DELETE FROM architecture_modules WHERE project_id = ?`,
			`DELETE FROM architecture_diagrams WHERE project_id = ?`,
			`DELETE FROM ai_proposals WHERE project_id = ? AND proposal_type IN ('decision', 'architecture_diagram')`,
			`DELETE FROM knowledge_index WHERE project_id = ? AND entity_type = ?`,
		}
		for i, stmt := range stmts {
			var err error
			if i == len(stmts)-1 {
				_, err = tx.ExecContext(ctx, stmt, projectID, knowledge.EntityDecision)
			} else {
				_, err = tx.ExecContext(ctx, stmt, projectID)
			}
			if err != nil {
				return db.MapError(err)
			}
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "architecture.reset",
			EntityType: "project",
			EntityID:   projectID,
			Details:    map[string]any{},
		}); err != nil {
			return err
		}
		return nil
	})
}
