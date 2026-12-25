package features

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"myflow/internal/ai/validator"
	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/design"
)

const proposalColumns = `id, project_id, COALESCE(task_id, ''), proposal_type, schema_name,
	COALESCE(source_ref, ''), title, payload_json, raw_output, status,
	COALESCE(decided_at, ''), decided_note, applied_summary, created_at`

func scanProposal(row interface{ Scan(dest ...any) error }) (Proposal, error) {
	var p Proposal
	var payloadRaw string
	err := row.Scan(&p.ID, &p.ProjectID, &p.TaskID, &p.Type, &p.SchemaName, &p.SourceRef,
		&p.Title, &payloadRaw, &p.Raw, &p.Status, &p.DecidedAt, &p.DecidedNote,
		&p.AppliedSummary, &p.CreatedAt)
	if err != nil {
		return Proposal{}, err
	}
	p.Payload = map[string]any{}
	if strings.TrimSpace(payloadRaw) != "" {
		_ = json.Unmarshal([]byte(payloadRaw), &p.Payload)
		if p.Payload == nil {
			p.Payload = map[string]any{}
		}
	}
	return p, nil
}

func (s *Service) getProposal(ctx context.Context, projectID, id string) (Proposal, error) {
	p, err := scanProposal(s.db.QueryRowContext(ctx,
		`SELECT `+proposalColumns+` FROM ai_proposals WHERE id = ? AND project_id = ?`, id, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return Proposal{}, errNotFound("Usulan AI")
	}
	if err != nil {
		return Proposal{}, db.MapError(err)
	}
	return p, nil
}

func (s *Service) createProposal(
	ctx context.Context, projectID, taskID, proposalType, schemaName, sourceRef, title string,
	payload map[string]any, raw string,
) (Proposal, error) {
	if payload == nil {
		payload = map[string]any{}
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return Proposal{}, apperr.Wrap(apperr.CodeAppInternal, "Payload usulan tidak dapat di-encode.", err)
	}
	id := db.NewID()
	now := db.NowUTC()
	title = truncateRunes(strings.TrimSpace(title), maxProposalTitleLen)
	var taskParam any
	if strings.TrimSpace(taskID) != "" {
		taskParam = taskID
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Proposal{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ai_proposals(id, project_id, task_id, proposal_type, schema_name, source_ref,
			title, payload_json, raw_output, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, projectID, taskParam, proposalType, schemaName, sourceRef, title,
		string(payloadJSON), raw, ProposalPending, now); err != nil {
		return Proposal{}, db.MapError(err)
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		ProjectID:  projectID,
		Action:     actionProposalCreate,
		EntityType: "ai_proposal",
		EntityID:   id,
		Details: map[string]any{
			"type": proposalType, "schema": schemaName, "taskId": taskID, "sourceRef": sourceRef,
		},
	}); err != nil {
		return Proposal{}, err
	}
	if err := tx.Commit(); err != nil {
		return Proposal{}, db.MapError(err)
	}
	return Proposal{
		ID: id, ProjectID: projectID, TaskID: taskID, Type: proposalType, SchemaName: schemaName,
		SourceRef: sourceRef, Title: title, Payload: payload, Raw: raw,
		Status: ProposalPending, CreatedAt: now,
	}, nil
}

// ListProposals mengembalikan usulan proyek (terbaru lebih dulu) beserta
// preview/diff yang dihitung dari data saat ini.
func (s *Service) ListProposals(ctx context.Context, projectID string, filter ProposalFilter) ([]Proposal, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return nil, err
	}
	status := strings.ToLower(strings.TrimSpace(filter.Status))
	if status != "" && status != ProposalPending && status != ProposalApproved && status != ProposalRejected {
		return nil, errInvalid("status", "Status usulan harus pending, approved, atau rejected.")
	}
	typ := strings.TrimSpace(filter.Type)
	if typ != "" && !validProposalType(typ) {
		return nil, errInvalid("type", "Jenis usulan tidak dikenal.")
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultProposalLimit
	}
	if limit > maxProposalLimit {
		limit = maxProposalLimit
	}
	query := `SELECT ` + proposalColumns + ` FROM ai_proposals WHERE project_id = ?`
	args := []any{projectID}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	}
	if typ != "" {
		query += ` AND proposal_type = ?`
		args = append(args, typ)
	}
	query += ` ORDER BY created_at DESC, rowid DESC LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	out := make([]Proposal, 0)
	for rows.Next() {
		p, err := scanProposal(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	// Koneksi SQLite dibatasi 1: tutup rows sebelum query preview/diff di dalam
	// perulangan agar tidak menunggu koneksi yang sedang dipakai rows.
	rows.Close()
	for i := range out {
		s.attachPreview(ctx, projectID, &out[i])
	}
	return out, nil
}

// GetProposal mengembalikan satu usulan beserta preview.
func (s *Service) GetProposal(ctx context.Context, projectID, id string) (Proposal, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return Proposal{}, err
	}
	p, err := s.getProposal(ctx, projectID, strings.TrimSpace(id))
	if err != nil {
		return Proposal{}, err
	}
	s.attachPreview(ctx, projectID, &p)
	return p, nil
}

func validProposalType(t string) bool {
	switch t {
	case TypeIdeaInsight, TypeDecision, TypeDiagram, TypeDesignPatch, TypeUIPage,
		TypeUXSuggestion, TypeBinding, TypeErrorFix:
		return true
	}
	return false
}

// payloadForValidation mengembalikan schema + JSON yang divalidasi untuk satu
// payload usulan. Usulan keputusan/diagram dibungkus ke envelope
// decision_extraction; idea_insight bersifat informatif (tanpa schema).
func payloadForValidation(proposalType string, payload map[string]any) (schemaName, rawJSON string, err error) {
	switch proposalType {
	case TypeIdeaInsight:
		return "", "", nil
	case TypeDecision:
		raw, merr := json.Marshal(map[string]any{"decisions": []any{payload}})
		if merr != nil {
			return "", "", apperr.Wrap(apperr.CodeAppInternal, "Payload usulan tidak dapat di-encode.", merr)
		}
		return "decision_extraction", string(raw), nil
	case TypeDiagram:
		raw, merr := json.Marshal(map[string]any{"decisions": []any{}, "diagrams": []any{payload}})
		if merr != nil {
			return "", "", apperr.Wrap(apperr.CodeAppInternal, "Payload usulan tidak dapat di-encode.", merr)
		}
		return "decision_extraction", string(raw), nil
	case TypeDesignPatch:
		return "design_tokens_patch", mustJSON(payload), nil
	case TypeUIPage:
		return "ui_page_generation", mustJSON(payload), nil
	case TypeUXSuggestion:
		return "ux_suggestion", mustJSON(payload), nil
	case TypeBinding:
		return "binding_draft", mustJSON(payload), nil
	case TypeErrorFix:
		return "error_fix", mustJSON(payload), nil
	}
	return "", "", errInvalid("type", "Jenis usulan tidak dikenal.")
}

func mustJSON(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

// ApproveProposal menyetujui usulan: payload (atau editedPayload bila diisi)
// divalidasi ulang terhadap schema + referensi data terkini, lalu diterapkan ke
// data resmi. Bila validasi/penerapan gagal, usulan tetap pending dan tidak ada
// perubahan status. Audit mencatat siapa yang menyetujui (actor pengguna).
func (s *Service) ApproveProposal(ctx context.Context, projectID, id string, edited map[string]any, note string) (Proposal, error) {
	projectID = strings.TrimSpace(projectID)
	id = strings.TrimSpace(id)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return Proposal{}, err
	}
	p, err := s.getProposal(ctx, projectID, id)
	if err != nil {
		return Proposal{}, err
	}
	if p.Status != ProposalPending {
		return Proposal{}, errInvalid("status", "Usulan sudah diputuskan ("+p.Status+").")
	}
	payload := p.Payload
	if edited != nil {
		payload = edited
	}
	if payload == nil {
		payload = map[string]any{}
	}
	schemaName, rawJSON, err := payloadForValidation(p.Type, payload)
	if err != nil {
		return Proposal{}, err
	}
	if schemaName != "" {
		validation, err := validator.Validate(ctx, schemaName, rawJSON, validator.ExtraChecks{
			DB: s.db, ProjectID: projectID,
		})
		if err != nil {
			return Proposal{}, err
		}
		if !validation.Valid {
			return Proposal{}, apperr.New(apperr.CodeValInvalid, "Usulan AI tidak valid: "+strings.Join(validation.Errors, "; ")).
				WithDetail("field", "payload").WithDetail("errors", validation.Errors)
		}
	}

	summary, updatedPayload, err := s.applyProposal(ctx, projectID, p, payload)
	if err != nil {
		return Proposal{}, err
	}
	if updatedPayload == nil {
		updatedPayload = payload
	}
	finalJSON, err := json.Marshal(updatedPayload)
	if err != nil {
		return Proposal{}, apperr.Wrap(apperr.CodeAppInternal, "Payload usulan tidak dapat di-encode.", err)
	}
	now := db.NowUTC()
	decidedNote := normalizeNote(note)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Proposal{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `
		UPDATE ai_proposals SET status = ?, payload_json = ?, decided_at = ?, decided_note = ?, applied_summary = ?
		WHERE id = ? AND project_id = ? AND status = ?`,
		ProposalApproved, string(finalJSON), now, decidedNote, truncateRunes(summary, 1000), id, projectID, ProposalPending)
	if err != nil {
		return Proposal{}, db.MapError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Proposal{}, errInvalid("status", "Usulan sudah diputuskan atau tidak ditemukan.")
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		ProjectID:  projectID,
		Action:     actionProposalApprove,
		EntityType: "ai_proposal",
		EntityID:   id,
		Details: map[string]any{
			"type": p.Type, "taskId": p.TaskID, "schema": p.SchemaName,
			"sourceRef": p.SourceRef, "note": decidedNote, "summary": truncateRunes(summary, 300),
		},
	}); err != nil {
		return Proposal{}, err
	}
	if err := tx.Commit(); err != nil {
		return Proposal{}, db.MapError(err)
	}
	updated, err := s.getProposal(ctx, projectID, id)
	if err != nil {
		return Proposal{}, err
	}
	s.attachPreview(ctx, projectID, &updated)
	return updated, nil
}

// RejectProposal menolak usulan: status menjadi rejected, data resmi tidak
// berubah. Audit mencatat keputusan dan catatan pengguna.
func (s *Service) RejectProposal(ctx context.Context, projectID, id, note string) (Proposal, error) {
	projectID = strings.TrimSpace(projectID)
	id = strings.TrimSpace(id)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return Proposal{}, err
	}
	p, err := s.getProposal(ctx, projectID, id)
	if err != nil {
		return Proposal{}, err
	}
	if p.Status != ProposalPending {
		return Proposal{}, errInvalid("status", "Usulan sudah diputuskan ("+p.Status+").")
	}
	now := db.NowUTC()
	decidedNote := normalizeNote(note)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Proposal{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `
		UPDATE ai_proposals SET status = ?, decided_at = ?, decided_note = ?, applied_summary = ''
		WHERE id = ? AND project_id = ? AND status = ?`,
		ProposalRejected, now, decidedNote, id, projectID, ProposalPending)
	if err != nil {
		return Proposal{}, db.MapError(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Proposal{}, errInvalid("status", "Usulan sudah diputuskan atau tidak ditemukan.")
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		ProjectID:  projectID,
		Action:     actionProposalReject,
		EntityType: "ai_proposal",
		EntityID:   id,
		Details: map[string]any{
			"type": p.Type, "taskId": p.TaskID, "schema": p.SchemaName,
			"sourceRef": p.SourceRef, "note": decidedNote,
		},
	}); err != nil {
		return Proposal{}, err
	}
	if err := tx.Commit(); err != nil {
		return Proposal{}, db.MapError(err)
	}
	updated, err := s.getProposal(ctx, projectID, id)
	if err != nil {
		return Proposal{}, err
	}
	s.attachPreview(ctx, projectID, &updated)
	return updated, nil
}

// applyProposal menerapkan payload usulan sesuai jenisnya. Mengembalikan
// ringkasan penerapan dan payload final (boleh diperkaya ID hasil).
func (s *Service) applyProposal(ctx context.Context, projectID string, p Proposal, payload map[string]any) (string, map[string]any, error) {
	switch p.Type {
	case TypeIdeaInsight:
		return "Temuan AI ditandai ditindaklanjuti.", nil, nil
	case TypeErrorFix:
		return "Rencana perbaikan disetujui. Perubahan file diterapkan lewat Native Agent (sesi 16) atau manual, lalu verifikasi dilakukan sebelum error ditandai selesai.", nil, nil
	case TypeDecision:
		return s.applyDecision(ctx, projectID, payload)
	case TypeDiagram:
		return s.applyDiagram(ctx, projectID, payload)
	case TypeDesignPatch:
		return s.applyDesignPatch(ctx, projectID, payload)
	case TypeUIPage:
		return s.applyUIPage(ctx, projectID, payload)
	case TypeUXSuggestion:
		return s.applyUXSuggestion(ctx, projectID, payload)
	case TypeBinding:
		return s.applyBinding(ctx, projectID, payload)
	}
	return "", nil, errInvalid("type", "Jenis usulan tidak dikenal.")
}

// --- Preview/diff (tidak dipersist) ---

func (s *Service) attachPreview(ctx context.Context, projectID string, p *Proposal) {
	switch p.Type {
	case TypeDesignPatch:
		p.Preview = s.designPatchPreview(ctx, projectID, p.Payload)
	case TypeUIPage:
		p.Preview = s.uiPagePreview(ctx, projectID, p.Payload)
	}
}

var previewNodeKeyRe = regexp.MustCompile(`(?i)data-myflow-id\s*=\s*(?:"([^"]*)"|'([^']*)')`)

func (s *Service) designPatchPreview(ctx context.Context, projectID string, payload map[string]any) *DesignPatchPreview {
	preview := &DesignPatchPreview{
		Tokens:     []DesignTokenPreview{},
		Components: []DesignComponentPreview{},
	}
	tokensByKey := map[string]map[string]any{}
	if list, err := s.design.ListTokens(ctx, projectID); err == nil {
		for _, t := range list {
			tokensByKey[t.TokenKey] = map[string]any{
				"category": t.Category, "value": t.Value, "notes": t.Notes,
			}
		}
	}
	for _, patch := range asMapSlice(payload["patches"]) {
		action := strings.ToLower(asString(patch, "action"))
		key := strings.TrimSpace(asString(patch, "token_key"))
		row := DesignTokenPreview{Action: action, TokenKey: key, Valid: true}
		before, exists := tokensByKey[key]
		if exists {
			row.Before = before
		}
		switch action {
		case "create":
			if exists {
				row.Valid = false
				row.Note = "Token sudah ada."
			}
			row.After = map[string]any{
				"category": asString(patch, "category"),
				"value":    asString(patch, "value"),
				"notes":    asString(patch, "notes"),
			}
		case "update":
			if !exists {
				row.Valid = false
				row.Note = "Token tidak ditemukan."
				break
			}
			after := map[string]any{"category": before["category"], "value": before["value"], "notes": before["notes"]}
			if v := asString(patch, "category"); v != "" {
				after["category"] = v
			}
			if v, ok := patch["value"].(string); ok {
				after["value"] = v
			}
			if v, ok := patch["notes"].(string); ok {
				after["notes"] = v
			}
			row.After = after
		case "delete":
			if !exists {
				row.Valid = false
				row.Note = "Token tidak ditemukan."
			}
			row.After = nil
		default:
			row.Valid = false
			row.Note = "Aksi tidak dikenal."
		}
		preview.Tokens = append(preview.Tokens, row)
	}

	componentsByKey := map[string]map[string]any{}
	if list, err := s.design.ListComponents(ctx, projectID); err == nil {
		for _, c := range list {
			componentsByKey[c.ComponentKey] = map[string]any{
				"name": c.Name, "category": c.Category, "description": c.Description,
				"htmlTemplate": c.HTMLTemplate, "css": c.CSS, "tailwindClasses": c.TailwindClasses,
				"spec": componentSpecMap(c.Spec), "version": c.Version,
			}
		}
	}
	for _, patch := range asMapSlice(payload["components"]) {
		key := strings.TrimSpace(asString(patch, "component_key"))
		row := DesignComponentPreview{ComponentKey: key, Valid: true}
		before, exists := componentsByKey[key]
		if !exists {
			row.Valid = false
			row.Note = "Komponen tidak ditemukan."
			preview.Components = append(preview.Components, row)
			continue
		}
		row.Before = cloneMap(before)
		after := cloneMap(before)
		changed := []string{}
		fieldMap := map[string]string{
			"name": "name", "category": "category", "description": "description",
			"html_template": "htmlTemplate", "css": "css", "tailwind_classes": "tailwindClasses",
		}
		for src, dst := range fieldMap {
			if v, ok := patch[src].(string); ok && asString(before, dst) != v {
				after[dst] = v
				changed = append(changed, dst)
			}
		}
		if specPatch, ok := patch["spec"].(map[string]any); ok && len(specPatch) > 0 {
			beforeSpec := asMap(before["spec"])
			afterSpec := cloneMap(beforeSpec)
			for k, v := range specPatch {
				if !jsonEqual(beforeSpec[k], v) {
					afterSpec[k] = v
					changed = append(changed, "spec."+k)
				}
			}
			if len(changed) > 0 && hasChanged(changed, "spec.") {
				after["spec"] = afterSpec
			}
		}
		if asString(patch, "new_component_key") != "" && asString(patch, "new_component_key") != key {
			row.Valid = false
			row.Note = "component_key tidak boleh diubah."
		}
		if action := strings.ToLower(asString(patch, "action")); action != "" && action != "update" {
			row.Valid = false
			row.Note = "Hanya update komponen yang diizinkan."
		}
		beforeVersion := 0
		if v, ok := before["version"].(int); ok {
			beforeVersion = v
		} else if f, ok := before["version"].(float64); ok {
			beforeVersion = int(f)
		}
		row.After = after
		row.Changed = changed
		if len(changed) == 0 {
			row.VersionAfter = beforeVersion
		} else {
			row.VersionAfter = beforeVersion + 1
		}
		preview.Components = append(preview.Components, row)
	}
	return preview
}

func (s *Service) uiPagePreview(ctx context.Context, projectID string, payload map[string]any) *UIPagePreview {
	pageID := strings.TrimSpace(asString(payload, "page_id"))
	html := asString(payload, "html")
	removed := asStringSlice(payload["removed_node_keys"])
	preview := &UIPagePreview{
		PageID: pageID, IsNewPage: pageID == "",
		PageName:        asString(payload, "name"),
		Route:           asString(payload, "route"),
		HTML:            html,
		RemovedNodeKeys: removed,
		Notes:           asString(payload, "notes"),
		LostNodeKeys:    []string{},
	}
	if pageID == "" {
		return preview
	}
	if page, err := s.uiux.GetPage(ctx, projectID, pageID); err == nil {
		preview.CurrentVersion = page.Page.Version
		preview.PageName = page.Page.Name
		preview.Route = page.Page.Route
		removedSet := map[string]bool{}
		for _, k := range removed {
			removedSet[k] = true
		}
		htmlKeys := map[string]bool{}
		for _, m := range previewNodeKeyRe.FindAllStringSubmatch(html, -1) {
			key := m[1]
			if key == "" {
				key = m[2]
			}
			htmlKeys[key] = true
		}
		for _, n := range page.Nodes {
			if !htmlKeys[n.NodeKey] && !removedSet[n.NodeKey] {
				preview.LostNodeKeys = append(preview.LostNodeKeys, n.NodeKey)
			}
		}
	}
	return preview
}

func hasChanged(changed []string, prefix string) bool {
	for _, c := range changed {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func cloneMap(in map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range in {
		raw, err := json.Marshal(v)
		if err != nil {
			out[k] = v
			continue
		}
		var cp any
		if err := json.Unmarshal(raw, &cp); err != nil {
			out[k] = v
			continue
		}
		out[k] = cp
	}
	return out
}

func jsonEqual(a, b any) bool {
	ra, errA := json.Marshal(a)
	rb, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(ra) == string(rb)
}

func componentSpecMap(spec design.ComponentSpec) map[string]any {
	states := make([]any, 0, len(spec.States))
	for _, s := range spec.States {
		states = append(states, s)
	}
	events := make([]any, 0, len(spec.Events))
	for _, e := range spec.Events {
		events = append(events, e)
	}
	return map[string]any{
		"dimensions":    spec.Dimensions,
		"states":        states,
		"events":        events,
		"accessibility": spec.Accessibility,
	}
}
