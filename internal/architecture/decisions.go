package architecture

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/knowledge"
)

// Decision adalah satu keputusan arsitektur (tabel architecture_decisions).
type Decision struct {
	ID           string   `json:"id"`
	ProjectID    string   `json:"projectId"`
	DecisionCode string   `json:"decisionCode"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Rationale    string   `json:"rationale"`
	Alternatives []string `json:"alternatives"`
	Status       string   `json:"status"`
	Version      int      `json:"version"`
	CreatedAt    string   `json:"createdAt"`
	UpdatedAt    string   `json:"updatedAt"`
	ApprovedAt   string   `json:"approvedAt"`
	LockedAt     string   `json:"lockedAt"`
}

// DecisionInput adalah input pembuatan keputusan (status selalu draft).
type DecisionInput struct {
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Rationale    string   `json:"rationale"`
	Alternatives []string `json:"alternatives"`
}

// DecisionUpdateInput adalah input perubahan konten keputusan non-locked.
type DecisionUpdateInput struct {
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Rationale    string   `json:"rationale"`
	Alternatives []string `json:"alternatives"`
}

// ComparisonDecision adalah ringkasan satu keputusan dalam hasil compare.
type ComparisonDecision struct {
	ID           string `json:"id"`
	DecisionCode string `json:"decisionCode"`
	Title        string `json:"title"`
	Status       string `json:"status"`
	Version      int    `json:"version"`
}

// ComparisonField adalah perbandingan satu field pada N keputusan.
type ComparisonField struct {
	Field  string   `json:"field"`
	Values []string `json:"values"`
	Same   bool     `json:"same"`
}

// DecisionComparison adalah hasil CompareDecisions.
type DecisionComparison struct {
	Decisions []ComparisonDecision `json:"decisions"`
	Fields    []ComparisonField    `json:"fields"`
}

func isValidDecisionStatus(status string) bool {
	switch status {
	case DecisionDraft, DecisionApproved, DecisionLocked, DecisionSuperseded:
		return true
	}
	return false
}

func normalizeAlternatives(input []string) ([]string, error) {
	out := make([]string, 0, len(input))
	seen := map[string]bool{}
	for _, a := range input {
		v := strings.TrimSpace(a)
		if v == "" {
			continue
		}
		if utf8.RuneCountInString(v) > maxAlternativeLen {
			return nil, errInvalidField("alternatives", "Alternatif terlalu panjang.")
		}
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	if len(out) > maxAlternatives {
		return nil, errInvalidField("alternatives", "Jumlah alternatif terlalu banyak.")
	}
	return out, nil
}

func normalizeDecisionFields(title, description, rationale string, alternatives []string) (string, string, string, []string, error) {
	title, err := requireField(title, "title", maxDecisionTitleLen)
	if err != nil {
		return "", "", "", nil, err
	}
	description, err = trimField(description, "description", maxDecisionTextLen)
	if err != nil {
		return "", "", "", nil, err
	}
	rationale, err = trimField(rationale, "rationale", maxDecisionTextLen)
	if err != nil {
		return "", "", "", nil, err
	}
	alts, err := normalizeAlternatives(alternatives)
	if err != nil {
		return "", "", "", nil, err
	}
	return title, description, rationale, alts, nil
}

func marshalAlternatives(alts []string) (string, error) {
	if alts == nil {
		alts = []string{}
	}
	raw, err := json.Marshal(alts)
	if err != nil {
		return "", apperr.Wrap(apperr.CodeValInvalid, "alternatif tidak dapat di-encode", err)
	}
	return string(raw), nil
}

func unmarshalAlternatives(raw string) []string {
	alts := []string{}
	if strings.TrimSpace(raw) != "" {
		_ = json.Unmarshal([]byte(raw), &alts)
	}
	if alts == nil {
		return []string{}
	}
	return alts
}

const decisionSelect = `
	SELECT id, project_id, decision_code, title, description, rationale, alternatives_json,
	       status, version, created_at, updated_at, COALESCE(approved_at, ''), COALESCE(locked_at, '')
	FROM architecture_decisions`

type scanner interface {
	Scan(dest ...any) error
}

func scanDecision(row scanner) (Decision, error) {
	var d Decision
	var altsJSON string
	err := row.Scan(&d.ID, &d.ProjectID, &d.DecisionCode, &d.Title, &d.Description, &d.Rationale,
		&altsJSON, &d.Status, &d.Version, &d.CreatedAt, &d.UpdatedAt, &d.ApprovedAt, &d.LockedAt)
	if err != nil {
		return Decision{}, err
	}
	d.Alternatives = unmarshalAlternatives(altsJSON)
	return d, nil
}

// ListDecisions mengembalikan keputusan proyek (urut decision_code), dengan
// filter status opsional (kosong = semua).
func (s *Service) ListDecisions(ctx context.Context, projectID, status string) ([]Decision, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	status = strings.ToLower(strings.TrimSpace(status))
	query := decisionSelect + ` WHERE project_id = ?`
	args := []any{projectID}
	if status != "" {
		if !isValidDecisionStatus(status) {
			return nil, errInvalidField("status", "Filter status tidak valid.")
		}
		query += ` AND status = ?`
		args = append(args, status)
	}
	query += ` ORDER BY decision_code ASC, created_at ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	list := make([]Decision, 0)
	for rows.Next() {
		d, err := scanDecision(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, d)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// CreateDecision membuat keputusan baru berstatus draft dengan decision_code
// berurutan per proyek: ADR-001, ADR-002, …
func (s *Service) CreateDecision(ctx context.Context, projectID string, input DecisionInput) (Decision, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Decision{}, err
	}
	title, description, rationale, alts, err := normalizeDecisionFields(input.Title, input.Description, input.Rationale, input.Alternatives)
	if err != nil {
		return Decision{}, err
	}
	altsJSON, err := marshalAlternatives(alts)
	if err != nil {
		return Decision{}, err
	}

	id := db.NewID()
	now := db.NowUTC()
	var code string
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var maxNum int
		if err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(MAX(CAST(SUBSTR(decision_code, 5) AS INTEGER)), 0)
			FROM architecture_decisions
			WHERE project_id = ? AND decision_code LIKE 'ADR-%'`, projectID).Scan(&maxNum); err != nil {
			return db.MapError(err)
		}
		code = fmt.Sprintf("ADR-%03d", maxNum+1)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO architecture_decisions(id, project_id, decision_code, title, description,
				rationale, alternatives_json, status, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			id, projectID, code, title, description, rationale, altsJSON, DecisionDraft, now, now); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "decision.create",
			EntityType: "decision",
			EntityID:   id,
			Details:    map[string]any{"code": code, "title": title},
		})
	})
	if err != nil {
		return Decision{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityDecision, id)
	return Decision{
		ID: id, ProjectID: projectID, DecisionCode: code, Title: title, Description: description,
		Rationale: rationale, Alternatives: alts, Status: DecisionDraft, Version: 1,
		CreatedAt: now, UpdatedAt: now,
	}, nil
}

// UpdateDecision mengubah konten keputusan non-locked dan menaikkan version.
// Keputusan locked menolak Update; harus UnlockDecision terlebih dahulu.
func (s *Service) UpdateDecision(ctx context.Context, projectID, id string, input DecisionUpdateInput) (Decision, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Decision{}, err
	}
	title, description, rationale, alts, err := normalizeDecisionFields(input.Title, input.Description, input.Rationale, input.Alternatives)
	if err != nil {
		return Decision{}, err
	}
	altsJSON, err := marshalAlternatives(alts)
	if err != nil {
		return Decision{}, err
	}

	var result Decision
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanDecision(tx.QueryRowContext(ctx,
			decisionSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Keputusan")
		}
		if err != nil {
			return db.MapError(err)
		}
		if cur.Status == DecisionLocked {
			return errInvalidField("status", "Keputusan terkunci tidak dapat diubah. Buka kunci terlebih dahulu.")
		}
		now := db.NowUTC()
		newVersion := cur.Version + 1
		if _, err := tx.ExecContext(ctx, `
			UPDATE architecture_decisions
			SET title = ?, description = ?, rationale = ?, alternatives_json = ?, version = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			title, description, rationale, altsJSON, newVersion, now, id, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "decision.update",
			EntityType: "decision",
			EntityID:   id,
			Details:    map[string]any{"code": cur.DecisionCode, "version": newVersion},
		}); err != nil {
			return err
		}
		result = cur
		result.Title = title
		result.Description = description
		result.Rationale = rationale
		result.Alternatives = alts
		result.Version = newVersion
		result.UpdatedAt = now
		return nil
	})
	if err != nil {
		return Decision{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityDecision, id)
	return result, nil
}

// SetDecisionStatus menjalankan transisi status keputusan (bukan Unlock):
// draft → approved|superseded, approved → locked|superseded. locked hanya
// dapat kembali ke approved melalui UnlockDecision eksplisit.
func (s *Service) SetDecisionStatus(ctx context.Context, projectID, id, status string) (Decision, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Decision{}, err
	}
	target := strings.ToLower(strings.TrimSpace(status))
	if !isValidDecisionStatus(target) {
		return Decision{}, errInvalidField("status", "Status tidak valid.")
	}

	var result Decision
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanDecision(tx.QueryRowContext(ctx,
			decisionSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Keputusan")
		}
		if err != nil {
			return db.MapError(err)
		}
		if cur.Status == DecisionLocked {
			return errInvalidField("status", "Keputusan terkunci hanya dapat dibuka melalui Unlock.")
		}
		allowed := (cur.Status == DecisionDraft && (target == DecisionApproved || target == DecisionSuperseded)) ||
			(cur.Status == DecisionApproved && (target == DecisionLocked || target == DecisionSuperseded))
		if !allowed {
			return apperr.Newf(apperr.CodeValInvalid, "Transisi status %s → %s tidak diizinkan.", cur.Status, target).
				WithDetail("from", cur.Status).WithDetail("to", target)
		}

		now := db.NowUTC()
		approvedAt := cur.ApprovedAt
		lockedAt := cur.LockedAt
		var action string
		switch target {
		case DecisionApproved:
			action = "decision.approve"
			if approvedAt == "" {
				approvedAt = now
			}
		case DecisionLocked:
			action = "decision.lock"
			lockedAt = now
		case DecisionSuperseded:
			action = "decision.supersede"
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE architecture_decisions SET status = ?, approved_at = ?, locked_at = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			target, boolNullString(approvedAt), boolNullString(lockedAt), now, id, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     action,
			EntityType: "decision",
			EntityID:   id,
			Details:    map[string]any{"code": cur.DecisionCode, "from": cur.Status, "to": target},
		}); err != nil {
			return err
		}
		result = cur
		result.Status = target
		result.ApprovedAt = approvedAt
		result.LockedAt = lockedAt
		result.UpdatedAt = now
		return nil
	})
	if err != nil {
		return Decision{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityDecision, id)
	return result, nil
}

// UnlockDecision membuka keputusan locked → approved. Ini satu-satunya jalur
// keluar dari status locked dan selalu tercatat di audit log (`decision.unlock`).
func (s *Service) UnlockDecision(ctx context.Context, projectID, id string) (Decision, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Decision{}, err
	}
	var result Decision
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanDecision(tx.QueryRowContext(ctx,
			decisionSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Keputusan")
		}
		if err != nil {
			return db.MapError(err)
		}
		if cur.Status != DecisionLocked {
			return errInvalidField("status", "Keputusan tidak dalam status terkunci.")
		}
		now := db.NowUTC()
		if _, err := tx.ExecContext(ctx, `
			UPDATE architecture_decisions SET status = 'approved', locked_at = NULL, updated_at = ?
			WHERE id = ? AND project_id = ?`, now, id, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "decision.unlock",
			EntityType: "decision",
			EntityID:   id,
			Details:    map[string]any{"code": cur.DecisionCode, "from": DecisionLocked, "to": DecisionApproved},
		}); err != nil {
			return err
		}
		result = cur
		result.Status = DecisionApproved
		result.LockedAt = ""
		result.UpdatedAt = now
		return nil
	})
	if err != nil {
		return Decision{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityDecision, id)
	return result, nil
}

// SupersedeDecision menandai keputusan superseded. Keputusan locked ditolak
// sampai dibuka melalui UnlockDecision.
func (s *Service) SupersedeDecision(ctx context.Context, projectID, id string) (Decision, error) {
	return s.SetDecisionStatus(ctx, projectID, id, DecisionSuperseded)
}

// DeleteDecision menghapus keputusan non-locked beserta audit log.
func (s *Service) DeleteDecision(ctx context.Context, projectID, id string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := scanDecision(tx.QueryRowContext(ctx,
			decisionSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound("Keputusan")
		}
		if err != nil {
			return db.MapError(err)
		}
		if cur.Status == DecisionLocked {
			return errInvalidField("status", "Keputusan terkunci tidak dapat dihapus. Buka kunci terlebih dahulu.")
		}
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM architecture_decisions WHERE id = ? AND project_id = ?`, id, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "decision.delete",
			EntityType: "decision",
			EntityID:   id,
			Details:    map[string]any{"code": cur.DecisionCode, "title": cur.Title},
		})
	})
	if err != nil {
		return err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityDecision, id)
	return nil
}

// CompareDecisions mengembalikan perbandingan field-wise untuk 2–5 keputusan
// dalam proyek yang sama.
func (s *Service) CompareDecisions(ctx context.Context, projectID string, ids []string) (DecisionComparison, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return DecisionComparison{}, err
	}
	unique := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			return DecisionComparison{}, errInvalidField("ids", "ID keputusan tidak valid.")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	if len(unique) < 2 {
		return DecisionComparison{}, errInvalidField("ids", "Pilih minimal dua keputusan untuk dibandingkan.")
	}
	if len(unique) > maxCompareDecisions {
		return DecisionComparison{}, errInvalidField("ids", "Terlalu banyak keputusan untuk dibandingkan.")
	}

	decisions := make([]Decision, 0, len(unique))
	for _, id := range unique {
		d, err := scanDecision(s.db.QueryRowContext(ctx,
			decisionSelect+` WHERE id = ? AND project_id = ?`, id, projectID))
		if errors.Is(err, sql.ErrNoRows) {
			return DecisionComparison{}, errNotFound("Keputusan")
		}
		if err != nil {
			return DecisionComparison{}, db.MapError(err)
		}
		decisions = append(decisions, d)
	}

	cmp := DecisionComparison{
		Decisions: make([]ComparisonDecision, 0, len(decisions)),
		Fields:    make([]ComparisonField, 0, 5),
	}
	for _, d := range decisions {
		cmp.Decisions = append(cmp.Decisions, ComparisonDecision{
			ID: d.ID, DecisionCode: d.DecisionCode, Title: d.Title, Status: d.Status, Version: d.Version,
		})
	}
	fieldDefs := []struct {
		name  string
		value func(Decision) string
	}{
		{"title", func(d Decision) string { return d.Title }},
		{"description", func(d Decision) string { return d.Description }},
		{"rationale", func(d Decision) string { return d.Rationale }},
		{"alternatives", func(d Decision) string { return strings.Join(d.Alternatives, "\n") }},
		{"status", func(d Decision) string { return d.Status }},
	}
	for _, fd := range fieldDefs {
		values := make([]string, 0, len(decisions))
		same := true
		for i, d := range decisions {
			v := fd.value(d)
			values = append(values, v)
			if i > 0 && v != values[0] {
				same = false
			}
		}
		cmp.Fields = append(cmp.Fields, ComparisonField{Field: fd.name, Values: values, Same: same})
	}
	return cmp, nil
}
