package convert

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
)

func validSourceKind(kind string) bool {
	switch kind {
	case SourceClone, SourceCopy, SourceExisting:
		return true
	}
	return false
}

func validStep(step string) bool {
	for _, s := range stepOrder {
		if s == step {
			return true
		}
	}
	return false
}

func validModule(module string) bool {
	switch module {
	case ModuleIdea, ModuleArchitecture, ModuleDesign, ModuleUIUX, ModuleBackend:
		return true
	}
	return false
}

func terminalStepStatus(status string) bool {
	switch status {
	case StepDone, StepFailed, StepSkipped, StepCancelled:
		return true
	}
	return false
}

func terminalConversionStatus(status string) bool {
	switch status {
	case StatusCompleted, StatusPartial, StatusFailed, StatusCancelled:
		return true
	}
	return false
}

func errConversionNotFound() *apperr.Error {
	return apperr.New(apperr.CodeDBNotFound, "Konversi tidak ditemukan.")
}

// newConversion membuat baris project_conversions + 9 langkah tetap (workspace
// running, sisanya pending) dalam satu transaksi, beserta audit convert.start.
func (s *Service) newConversion(ctx context.Context, projectID string, in StartInput, sourceRef string) (Conversion, error) {
	convID := db.NewID()
	now := db.NowUTC()
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO project_conversions(id, project_id, source_kind, source_ref, source_branch, target_path,
				status, started_at, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			convID, projectID, in.SourceKind, sourceRef, in.GitBranch, in.TargetPath,
			StatusPreparing, now, now, now); err != nil {
			return db.MapError(err)
		}
		for i, step := range stepOrder {
			status := StepPending
			startedAt := ""
			if step == StepWorkspace {
				status = StepRunning
				startedAt = now
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO convert_steps(id, conversion_id, project_id, step, position, status, started_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)`,
				db.NewID(), convID, projectID, step, i, status, startedAt); err != nil {
				return db.MapError(err)
			}
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "convert.start",
			EntityType: "project_conversion",
			EntityID:   convID,
			Details:    map[string]any{"source_kind": in.SourceKind},
		})
	})
	if err != nil {
		return Conversion{}, err
	}
	return s.loadConversion(ctx, convID)
}

const conversionSelect = `
	SELECT id, project_id, source_kind, source_ref, source_branch, target_path, status,
	       started_at, finished_at, created_at, updated_at
	FROM project_conversions`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanConversion(row rowScanner) (Conversion, error) {
	var c Conversion
	err := row.Scan(&c.ID, &c.ProjectID, &c.SourceKind, &c.SourceRef, &c.SourceBranch,
		&c.TargetPath, &c.Status, &c.StartedAt, &c.FinishedAt, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return Conversion{}, err
	}
	c.Steps = []Step{}
	c.PointerCounts = map[string]int{}
	return c, nil
}

func (s *Service) loadSteps(ctx context.Context, conversionID string) ([]Step, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, step, position, status, summary, error_code, error_message, started_at, finished_at
		FROM convert_steps WHERE conversion_id = ? ORDER BY position ASC`, conversionID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	steps := make([]Step, 0, len(stepOrder))
	for rows.Next() {
		var st Step
		var summary string
		if err := rows.Scan(&st.ID, &st.Step, &st.Position, &st.Status, &summary,
			&st.ErrorCode, &st.ErrorMessage, &st.StartedAt, &st.FinishedAt); err != nil {
			return nil, db.MapError(err)
		}
		if strings.TrimSpace(summary) != "" {
			var m map[string]any
			if err := json.Unmarshal([]byte(summary), &m); err == nil {
				st.Summary = m
			}
		}
		steps = append(steps, st)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return steps, nil
}

// loadConversion memuat satu konversi beserta langkah-langkahnya.
func (s *Service) loadConversion(ctx context.Context, conversionID string) (Conversion, error) {
	conv, err := scanConversion(s.db.QueryRowContext(ctx, conversionSelect+` WHERE id = ?`, conversionID))
	if errors.Is(err, sql.ErrNoRows) {
		return Conversion{}, errConversionNotFound()
	}
	if err != nil {
		return Conversion{}, db.MapError(err)
	}
	steps, err := s.loadSteps(ctx, conversionID)
	if err != nil {
		return Conversion{}, err
	}
	conv.Steps = steps
	return conv, nil
}

// loadLatestConversion memuat konversi terbaru proyek; nil bila belum ada.
func (s *Service) loadLatestConversion(ctx context.Context, projectID string) (*Conversion, error) {
	conv, err := scanConversion(s.db.QueryRowContext(ctx,
		conversionSelect+` WHERE project_id = ? ORDER BY created_at DESC, rowid DESC LIMIT 1`, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err)
	}
	steps, err := s.loadSteps(ctx, conv.ID)
	if err != nil {
		return nil, err
	}
	conv.Steps = steps
	counts, err := s.pointerCounts(ctx, projectID, conv.ID)
	if err != nil {
		return nil, err
	}
	conv.PointerCounts = counts
	return &conv, nil
}

// setStep mengubah status satu langkah beserta summary/error. Transisi ke
// pending membersihkan ringkasan & timestamp; transisi ke running mengisi
// started_at; status terminal mengisi finished_at.
func (s *Service) setStep(ctx context.Context, conversionID, step, status string, summary map[string]any, errCode, errMsg string) error {
	if !validStep(step) {
		return apperr.New(apperr.CodeValInvalid, "Langkah konversi tidak valid.").WithDetail("field", "step")
	}
	now := db.NowUTC()
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var startedAt, finishedAt, curSummary, curErrCode, curErrMsg string
		err := tx.QueryRowContext(ctx, `
			SELECT started_at, finished_at, summary, error_code, error_message
			FROM convert_steps WHERE conversion_id = ? AND step = ?`, conversionID, step).
			Scan(&startedAt, &finishedAt, &curSummary, &curErrCode, &curErrMsg)
		if errors.Is(err, sql.ErrNoRows) {
			return apperr.New(apperr.CodeDBNotFound, "Langkah konversi tidak ditemukan.")
		}
		if err != nil {
			return db.MapError(err)
		}
		newSummary := curSummary
		if summary != nil {
			raw, merr := json.Marshal(summary)
			if merr != nil {
				return apperr.Wrap(apperr.CodeAppInternal, "Ringkasan langkah tidak valid.", merr)
			}
			newSummary = string(raw)
		}
		switch status {
		case StepPending:
			startedAt, finishedAt, newSummary, errCode, errMsg = "", "", "", "", ""
		case StepRunning:
			if startedAt == "" {
				startedAt = now
			}
			finishedAt, errCode, errMsg = "", "", ""
		case StepDone, StepFailed, StepSkipped, StepCancelled:
			if startedAt == "" {
				startedAt = now
			}
			finishedAt = now
			if errCode == "" && status == StepDone {
				errMsg = ""
			}
		default:
			return apperr.New(apperr.CodeValInvalid, "Status langkah tidak valid.").WithDetail("field", "status")
		}
		if err := updateStepRow(ctx, tx, conversionID, step, status, newSummary, errCode, errMsg, startedAt, finishedAt, now); err != nil {
			return err
		}
		return nil
	})
}

func updateStepRow(ctx context.Context, tx *sql.Tx, conversionID, step, status, summary, errCode, errMsg, startedAt, finishedAt, now string) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE convert_steps SET status = ?, summary = ?, error_code = ?, error_message = ?,
		       started_at = ?, finished_at = ?
		WHERE conversion_id = ? AND step = ?`,
		status, summary, errCode, errMsg, startedAt, finishedAt, conversionID, step); err != nil {
		return db.MapError(err)
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE project_conversions SET updated_at = ? WHERE id = ?`, now, conversionID); err != nil {
		return db.MapError(err)
	}
	return nil
}

// setConversionStatus mengubah status konversi; finished_at diisi untuk
// status terminal dan dikosongkan untuk status berjalan.
func (s *Service) setConversionStatus(ctx context.Context, conversionID, status string) error {
	switch status {
	case StatusPreparing, StatusReady, StatusAnalyzing, StatusCompleted, StatusPartial, StatusFailed, StatusCancelled:
	default:
		return apperr.New(apperr.CodeValInvalid, "Status konversi tidak valid.").WithDetail("field", "status")
	}
	now := db.NowUTC()
	finishedAt := ""
	if terminalConversionStatus(status) {
		finishedAt = now
	}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE project_conversions SET status = ?, finished_at = ?, updated_at = ?
			WHERE id = ?`, status, finishedAt, now, conversionID)
		if err != nil {
			return db.MapError(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return errConversionNotFound()
		}
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}

func insertPointerRows(ctx context.Context, tx *sql.Tx, projectID, conversionID, module string, ptrs []pointerRow, now string) error {
	seen := map[string]bool{}
	for _, p := range ptrs {
		rel := strings.TrimSpace(strings.ReplaceAll(p.RelPath, `\`, `/`))
		if rel == "" || strings.HasPrefix(rel, "/") {
			continue
		}
		key := p.EntityType + "\x00" + p.EntityID + "\x00" + rel + "\x00" +
			itoa(p.LineStart) + "\x00" + p.Symbol
		if seen[key] {
			continue
		}
		seen[key] = true
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO source_pointers(id, project_id, conversion_id, module, entity_type, entity_id,
				rel_path, line_start, line_end, symbol, note, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			db.NewID(), projectID, conversionID, module, p.EntityType, p.EntityID,
			rel, p.LineStart, p.LineEnd, truncateText(p.Symbol, 200), truncateText(p.Note, 200), now); err != nil {
			return db.MapError(err)
		}
	}
	return nil
}

// replacePointers mengganti seluruh pointer satu modul untuk konversi ini.
func (s *Service) replacePointers(ctx context.Context, projectID, conversionID, module string, ptrs []pointerRow) error {
	if !validModule(module) {
		return apperr.New(apperr.CodeValInvalid, "Modul pointer tidak valid.").WithDetail("field", "module")
	}
	now := db.NowUTC()
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM source_pointers WHERE project_id = ? AND conversion_id = ? AND module = ?`,
			projectID, conversionID, module); err != nil {
			return db.MapError(err)
		}
		return insertPointerRows(ctx, tx, projectID, conversionID, module, ptrs, now)
	})
}

// replaceEntityPointers mengganti pointer milik satu entity saja (dipakai
// ketiga dokumen arsitektur yang berbagi modul architecture).
func (s *Service) replaceEntityPointers(ctx context.Context, projectID, conversionID, module, entityType, entityID string, ptrs []pointerRow) error {
	if !validModule(module) {
		return apperr.New(apperr.CodeValInvalid, "Modul pointer tidak valid.").WithDetail("field", "module")
	}
	now := db.NowUTC()
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM source_pointers
			WHERE project_id = ? AND conversion_id = ? AND module = ? AND entity_type = ? AND entity_id = ?`,
			projectID, conversionID, module, entityType, entityID); err != nil {
			return db.MapError(err)
		}
		return insertPointerRows(ctx, tx, projectID, conversionID, module, ptrs, now)
	})
}

// listPointers mengembalikan pointer proyek (module kosong = semua).
func (s *Service) listPointers(ctx context.Context, projectID, module string) ([]Pointer, error) {
	query := `
		SELECT id, module, entity_type, entity_id, rel_path, line_start, line_end, symbol, note
		FROM source_pointers WHERE project_id = ?`
	args := []any{projectID}
	if module != "" {
		query += ` AND module = ?`
		args = append(args, module)
	}
	query += ` ORDER BY module ASC, rel_path ASC, line_start ASC, symbol ASC, note ASC`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	out := make([]Pointer, 0)
	for rows.Next() {
		var p Pointer
		if err := rows.Scan(&p.ID, &p.Module, &p.EntityType, &p.EntityID, &p.RelPath,
			&p.LineStart, &p.LineEnd, &p.Symbol, &p.Note); err != nil {
			return nil, db.MapError(err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return out, nil
}

func (s *Service) pointerCounts(ctx context.Context, projectID, conversionID string) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT module, COUNT(*) FROM source_pointers
		WHERE project_id = ? AND conversion_id = ? GROUP BY module`, projectID, conversionID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	counts := map[string]int{}
	for rows.Next() {
		var module string
		var n int
		if err := rows.Scan(&module, &n); err != nil {
			return nil, db.MapError(err)
		}
		counts[module] = n
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return counts, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func truncateText(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max])
}
