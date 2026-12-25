package permissions

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
)

const (
	defaultApprovalTTL = 15 * time.Minute
	defaultListLimit   = 50
	maxListLimit       = 200
	maxNoteLen         = 1000
)

// Emitter meneruskan event ke UI (Wails EventsEmit di app).
type Emitter func(event string, data ...any)

// Engine adalah Permission Engine (single choke point keputusan izin).
type Engine struct {
	db     *db.DB
	logger *slog.Logger

	clock       func() time.Time
	approvalTTL time.Duration
	emit        Emitter

	mu       sync.Mutex
	waiters  map[string]chan struct{}
	consumed map[string]bool
}

// New membuat Engine dengan default policy L2 dan TTL approval 15 menit.
func New(database *db.DB, logger *slog.Logger) *Engine {
	return &Engine{
		db:          database,
		logger:      logger,
		clock:       time.Now,
		approvalTTL: defaultApprovalTTL,
		waiters:     map[string]chan struct{}{},
		consumed:    map[string]bool{},
	}
}

// SetEmitter memasang callback event UI.
func (e *Engine) SetEmitter(emit Emitter) {
	e.mu.Lock()
	e.emit = emit
	e.mu.Unlock()
}

// SetApprovalTTL mengubah masa berlaku approval (default 15 menit).
func (e *Engine) SetApprovalTTL(ttl time.Duration) {
	if ttl > 0 {
		e.approvalTTL = ttl
	}
}

func (e *Engine) now() time.Time {
	if e.clock != nil {
		return e.clock().UTC()
	}
	return time.Now().UTC()
}

func formatTS(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func (e *Engine) maxAutoDefault() Policy {
	return Policy{MaxAutoLevel: L2_WRITE}
}

func errInvalidField(field, message string) *apperr.Error {
	return apperr.New(apperr.CodeValInvalid, message).WithDetail("field", field)
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func ensureProject(ctx context.Context, q rowQuerier, projectID string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
	}
	var one int
	err := q.QueryRowContext(ctx,
		`SELECT 1 FROM projects WHERE id = ? AND deleted_at IS NULL`, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
	}
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

// --- Klasifikasi ---

// Classify mengklasifikasikan action memakai allowlist efektif proyek.
func (e *Engine) Classify(ctx context.Context, action Action) (Classification, error) {
	_, known, requiresAllowlist := classifyStatic(strings.TrimSpace(action.Type))
	if !known || !requiresAllowlist {
		return classifyAction(action, nil), nil
	}
	allowlist, err := e.effectiveAllowlist(ctx, action.ProjectID)
	if err != nil {
		return Classification{}, err
	}
	return classifyAction(action, allowlist), nil
}

// --- Authorize ---

// Authorize menentukan izin sebuah Action. Untuk aksi yang memerlukan
// approval, Authorize membuat baris approvals, mengirim event approval:new,
// lalu menunggu keputusan hingga disetujui/ditolak/kedaluwarsa/ctx batal.
func (e *Engine) Authorize(ctx context.Context, action Action) Decision {
	if ctx == nil {
		ctx = context.Background()
	}
	action.Type = strings.TrimSpace(action.Type)
	action.ProjectID = strings.TrimSpace(action.ProjectID)
	if action.Type == "" {
		err := errInvalidField("type", "Jenis aksi wajib diisi.")
		return Decision{Reason: err.Message, Error: err}
	}
	if action.ProjectID == "" {
		err := errInvalidField("projectId", "Proyek wajib diisi.")
		return Decision{Reason: err.Message, Error: err}
	}
	if err := ensureProject(ctx, e.db, action.ProjectID); err != nil {
		ae := apperr.From(err)
		return Decision{Reason: ae.Message, Error: ae}
	}
	cls, err := e.Classify(ctx, action)
	if err != nil {
		ae := apperr.From(err)
		return Decision{Reason: ae.Message, Error: ae}
	}
	if !cls.Known {
		ae := apperr.Newf(apperr.CodePermDenied, "Aksi tidak diizinkan: %s (default deny).", action.Type).
			WithDetail("action_type", action.Type)
		return Decision{Allowed: false, Reason: "Aksi tidak dikenal (default deny).", Error: ae}
	}
	policy, err := e.GetPolicy(ctx, action.ProjectID)
	if err != nil {
		ae := apperr.From(err)
		return Decision{Reason: ae.Message, Error: ae}
	}
	auto := false
	switch cls.Level {
	case L4_PROTECTED:
		auto = false
	case L3_EXECUTE:
		auto = cls.Allowlisted && policy.MaxAutoLevel >= L3_EXECUTE
	default:
		auto = policy.MaxAutoLevel >= cls.Level
	}
	if auto {
		return Decision{
			Allowed: true,
			Reason:  "Diizinkan otomatis (" + cls.Level.String() + " dalam batas max auto level).",
		}
	}
	return e.requestApproval(ctx, action, cls)
}

// --- Canonical action hash ---

type canonicalAction struct {
	Type      string         `json:"type"`
	ProjectID string         `json:"projectId"`
	TaskID    string         `json:"taskId"`
	Target    string         `json:"target"`
	Params    map[string]any `json:"params"`
}

func canonicalActionJSON(action Action) ([]byte, error) {
	params := action.Params
	if params == nil {
		params = map[string]any{}
	}
	return json.Marshal(canonicalAction{
		Type:      action.Type,
		ProjectID: action.ProjectID,
		TaskID:    action.TaskID,
		Target:    action.Target,
		Params:    params,
	})
}

func hashActionBytes(payload []byte) string {
	sum := sha256.Sum256(payload)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// HashAction menghitung sha256 kanonik aksi (tanpa ApprovalID).
func HashAction(action Action) (string, error) {
	payload, err := canonicalActionJSON(action)
	if err != nil {
		return "", apperr.Wrap(apperr.CodeAppInternal, "Aksi tidak dapat dikanonikalisasi.", err)
	}
	return hashActionBytes(payload), nil
}

// --- Approval request & wait ---

type approvalRow struct {
	ID          string
	ProjectID   string
	TaskID      string
	ActionType  string
	ActionHash  string
	PayloadJSON string
	Risk        string
	Status      string
	RequestedAt string
	DecidedAt   string
	DecidedNote string
	ExpiresAt   string
}

const approvalColumns = `id, project_id, COALESCE(task_id, ''), action_type, action_hash,
	COALESCE(payload_json, '{}'), risk, status, requested_at,
	COALESCE(decided_at, ''), decided_note, expires_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanApprovalRow(scanner rowScanner) (approvalRow, error) {
	var r approvalRow
	err := scanner.Scan(&r.ID, &r.ProjectID, &r.TaskID, &r.ActionType, &r.ActionHash, &r.PayloadJSON,
		&r.Risk, &r.Status, &r.RequestedAt, &r.DecidedAt, &r.DecidedNote, &r.ExpiresAt)
	return r, err
}

func decodeAction(row approvalRow) Action {
	var act Action
	if strings.TrimSpace(row.PayloadJSON) != "" {
		_ = json.Unmarshal([]byte(row.PayloadJSON), &act)
	}
	if act.Type == "" {
		act.Type = row.ActionType
	}
	if act.ProjectID == "" {
		act.ProjectID = row.ProjectID
	}
	if act.TaskID == "" {
		act.TaskID = row.TaskID
	}
	act.ApprovalID = ""
	return act
}

func makeApprovalDTO(row approvalRow, action Action, level Level) Approval {
	return Approval{
		ID:          row.ID,
		ProjectID:   row.ProjectID,
		TaskID:      row.TaskID,
		ActionType:  row.ActionType,
		ActionHash:  row.ActionHash,
		Action:      action,
		Target:      action.Target,
		Level:       level.String(),
		Risk:        row.Risk,
		Status:      row.Status,
		RequestedAt: row.RequestedAt,
		DecidedAt:   row.DecidedAt,
		DecidedNote: row.DecidedNote,
		ExpiresAt:   row.ExpiresAt,
	}
}

func (e *Engine) approvalDTO(row approvalRow, allowlist []string) Approval {
	act := decodeAction(row)
	cls := classifyAction(act, allowlist)
	return makeApprovalDTO(row, act, cls.Level)
}

func (e *Engine) emitEvent(event string, data ...any) {
	e.mu.Lock()
	emit := e.emit
	e.mu.Unlock()
	if emit == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil && e.logger != nil {
			e.logger.Warn("emitter permission panic", "event", event, "panic", r)
		}
	}()
	emit(event, data...)
}

func (e *Engine) acquireWaiter(id string) chan struct{} {
	ch := make(chan struct{})
	e.mu.Lock()
	e.waiters[id] = ch
	e.mu.Unlock()
	return ch
}

func (e *Engine) removeWaiter(id string, ch chan struct{}) {
	e.mu.Lock()
	if cur, ok := e.waiters[id]; ok && cur == ch {
		delete(e.waiters, id)
	}
	e.mu.Unlock()
}

func (e *Engine) wakeWaiter(id string) {
	e.mu.Lock()
	ch, ok := e.waiters[id]
	if ok {
		delete(e.waiters, id)
		close(ch)
	}
	e.mu.Unlock()
}

func (e *Engine) requestApproval(ctx context.Context, action Action, cls Classification) Decision {
	payload, err := canonicalActionJSON(action)
	if err != nil {
		ae := apperr.From(err)
		return Decision{Reason: ae.Message, Error: ae}
	}
	hash := hashActionBytes(payload)

	if action.TaskID != "" {
		var one int
		err := e.db.QueryRowContext(ctx,
			`SELECT 1 FROM ai_tasks WHERE id = ? AND project_id = ?`, action.TaskID, action.ProjectID).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			ae := apperr.New(apperr.CodeDBNotFound, "Task AI tidak ditemukan.")
			return Decision{Reason: ae.Message, Error: ae}
		}
		if err != nil {
			ae := apperr.From(db.MapError(err))
			return Decision{Reason: ae.Message, Error: ae}
		}
	}

	now := e.now()
	ttl := e.approvalTTL
	if ttl <= 0 {
		ttl = defaultApprovalTTL
	}
	expires := now.Add(ttl)
	id := db.NewID()
	risk := RiskHigh
	if cls.Level != L4_PROTECTED {
		risk = RiskMedium
	}
	var taskParam any
	if action.TaskID != "" {
		taskParam = action.TaskID
	}

	// Daftarkan waiter SEBELUM baris approval di-commit agar keputusan yang
	// masuk tepat setelah commit tidak hilang (wakeWaiter selalu menemukan ch).
	ch := e.acquireWaiter(id)
	committed := false
	defer func() {
		if !committed {
			e.removeWaiter(id, ch)
		}
	}()

	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		ae := apperr.From(db.MapError(err))
		return Decision{Reason: ae.Message, Error: ae}
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO approvals(id, project_id, task_id, action_type, action_hash, payload_json, risk, status, requested_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, action.ProjectID, taskParam, action.Type, hash, string(payload), risk, StatusPending,
		formatTS(now), formatTS(expires),
	); err != nil {
		ae := apperr.From(db.MapError(err))
		return Decision{Reason: ae.Message, Error: ae}
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		ProjectID:  action.ProjectID,
		Action:     actionApprovalRequest,
		EntityType: "approval",
		EntityID:   id,
		Details: map[string]any{
			"action_type": action.Type,
			"level":       cls.Level.String(),
			"risk":        risk,
		},
	}); err != nil {
		ae := apperr.From(err)
		return Decision{Reason: ae.Message, Error: ae}
	}
	if err := tx.Commit(); err != nil {
		ae := apperr.From(db.MapError(err))
		return Decision{Reason: ae.Message, Error: ae}
	}
	committed = true

	row := approvalRow{
		ID: id, ProjectID: action.ProjectID, TaskID: action.TaskID,
		ActionType: action.Type, ActionHash: hash, PayloadJSON: string(payload),
		Risk: risk, Status: StatusPending, RequestedAt: formatTS(now), ExpiresAt: formatTS(expires),
	}
	e.emitEvent("approval:new", makeApprovalDTO(row, action, cls.Level))

	timer := time.NewTimer(ttl)
	defer timer.Stop()
	select {
	case <-ch:
		e.removeWaiter(id, ch)
		return e.evaluateAfterWait(ctx, action, hash, id, false)
	case <-ctx.Done():
		e.removeWaiter(id, ch)
		e.expireForCancel(id)
		return e.evaluateAfterWait(context.Background(), action, hash, id, true)
	case <-timer.C:
		e.removeWaiter(id, ch)
		e.expireIfPending(id)
		return e.evaluateAfterWait(context.Background(), action, hash, id, false)
	}
}

func (e *Engine) evaluateAfterWait(ctx context.Context, action Action, expectedHash, id string, cancelled bool) Decision {
	row, err := scanApprovalRow(e.db.QueryRowContext(ctx,
		`SELECT `+approvalColumns+` FROM approvals WHERE id = ?`, id))
	if err != nil {
		ae := apperr.From(db.MapError(err))
		return Decision{NeedsApproval: true, ApprovalID: id, Reason: ae.Message, Error: ae}
	}
	if row.ActionHash != expectedHash {
		ae := apperr.New(apperr.CodePermApprovalInvalid, "Approval tidak cocok dengan aksi yang diminta.")
		return Decision{NeedsApproval: true, ApprovalID: id, Reason: ae.Message, Error: ae}
	}
	switch row.Status {
	case StatusApproved:
		exp, perr := time.Parse(time.RFC3339, row.ExpiresAt)
		if perr != nil || !e.now().Before(exp) {
			ae := apperr.New(apperr.CodePermApprovalExpired, "Approval sudah kedaluwarsa.")
			return Decision{NeedsApproval: true, ApprovalID: id, Reason: "Approval kedaluwarsa.", Error: ae}
		}
		return Decision{
			Allowed: true, NeedsApproval: true, ApprovalID: id,
			Reason: "Disetujui pengguna.",
		}
	case StatusDenied:
		msg := "Aksi ditolak oleh pengguna."
		if note := strings.TrimSpace(row.DecidedNote); note != "" {
			msg += " Catatan: " + note
		}
		ae := apperr.New(apperr.CodePermDenied, msg)
		return Decision{NeedsApproval: true, ApprovalID: id, Reason: "Ditolak pengguna.", Error: ae}
	case StatusExpired:
		if cancelled {
			ae := apperr.New(apperr.CodePermDenied, "Permintaan approval dibatalkan.")
			return Decision{NeedsApproval: true, ApprovalID: id, Reason: "Permintaan approval dibatalkan.", Error: ae}
		}
		ae := apperr.New(apperr.CodePermApprovalExpired, "Approval kedaluwarsa.")
		return Decision{NeedsApproval: true, ApprovalID: id, Reason: "Approval kedaluwarsa.", Error: ae}
	default:
		ae := apperr.New(apperr.CodePermApprovalInvalid, "Approval belum diputuskan.")
		return Decision{NeedsApproval: true, ApprovalID: id, Reason: ae.Message, Error: ae}
	}
}

func (e *Engine) expireIfPending(id string) {
	e.expireApproval(id, false, "")
}

// expireForCancel meng-expire approval yang masih pending ATAU baru saja
// approved saat pemanggil Authorize dibatalkan, agar tidak ada approval
// tersisa yang dapat dipakai untuk pemanggil yang sudah dibatalkan.
func (e *Engine) expireForCancel(id string) {
	e.expireApproval(id, true, "cancel")
}

func (e *Engine) expireApproval(id string, includeApproved bool, during string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	now := e.now()
	nowStr := formatTS(now)
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer func() { _ = tx.Rollback() }()
	row, err := scanApprovalRow(tx.QueryRowContext(ctx, `SELECT `+approvalColumns+` FROM approvals WHERE id = ?`, id))
	if err != nil {
		return
	}
	allowed := row.Status == StatusPending || (includeApproved && row.Status == StatusApproved)
	if !allowed {
		return
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE approvals SET status = ?, decided_at = ? WHERE id = ? AND status = ?`,
		StatusExpired, nowStr, id, row.Status); err != nil {
		return
	}
	details := map[string]any{"action_type": row.ActionType, "previous_status": row.Status}
	if during != "" {
		details["during"] = during
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		ProjectID: row.ProjectID, Action: actionApprovalExpire,
		EntityType: "approval", EntityID: id,
		Details: details,
	}); err != nil {
		return
	}
	if err := tx.Commit(); err != nil {
		return
	}
	e.wakeWaiter(id)
	allow, _ := e.effectiveAllowlist(ctx, row.ProjectID)
	row.Status = StatusExpired
	row.DecidedAt = nowStr
	e.emitEvent("approval:update", e.approvalDTO(row, allow))
}

// DecideInProject memastikan approval milik proyek yang diminta sebelum
// memutuskan (mencegah approval proyek lain disetujui dari proyek berbeda).
func (e *Engine) DecideInProject(ctx context.Context, projectID, approvalID string, approve bool, note string) (Approval, error) {
	projectID = strings.TrimSpace(projectID)
	approvalID = strings.TrimSpace(approvalID)
	if projectID == "" || approvalID == "" {
		return Approval{}, apperr.New(apperr.CodeDBNotFound, "Approval tidak ditemukan.")
	}
	var pid string
	err := e.db.QueryRowContext(ctx, `SELECT project_id FROM approvals WHERE id = ?`, approvalID).Scan(&pid)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && pid != projectID) {
		return Approval{}, apperr.New(apperr.CodeDBNotFound, "Approval tidak ditemukan.")
	}
	if err != nil {
		return Approval{}, db.MapError(err)
	}
	return e.Decide(ctx, approvalID, approve, note)
}

// Decide memutuskan approval pending (approve/deny). Hanya berlaku untuk
// approval pending yang belum kedaluwarsa; keputusan tercatat di audit log.
func (e *Engine) Decide(ctx context.Context, approvalID string, approve bool, note string) (Approval, error) {
	approvalID = strings.TrimSpace(approvalID)
	if approvalID == "" {
		return Approval{}, errInvalidField("approvalId", "ID approval wajib diisi.")
	}
	note = strings.TrimSpace(note)
	if len([]rune(note)) > maxNoteLen {
		return Approval{}, errInvalidField("note", "Catatan keputusan terlalu panjang (maks 1000 karakter).")
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return Approval{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()

	row, err := scanApprovalRow(tx.QueryRowContext(ctx,
		`SELECT `+approvalColumns+` FROM approvals WHERE id = ?`, approvalID))
	if errors.Is(err, sql.ErrNoRows) {
		return Approval{}, apperr.New(apperr.CodeDBNotFound, "Approval tidak ditemukan.")
	}
	if err != nil {
		return Approval{}, db.MapError(err)
	}
	if row.Status == StatusExpired {
		return Approval{}, apperr.New(apperr.CodePermApprovalExpired, "Approval sudah kedaluwarsa.")
	}
	if row.Status != StatusPending {
		return Approval{}, apperr.New(apperr.CodePermApprovalInvalid, "Approval sudah diputuskan sebelumnya.")
	}
	now := e.now()
	nowStr := formatTS(now)
	exp, perr := time.Parse(time.RFC3339, row.ExpiresAt)
	if perr != nil || !now.Before(exp) {
		committed := false
		if _, err := tx.ExecContext(ctx,
			`UPDATE approvals SET status = ?, decided_at = ? WHERE id = ? AND status = ?`,
			StatusExpired, nowStr, approvalID, StatusPending); err == nil {
			if aerr := audit.Log(ctx, tx, audit.Entry{
				ProjectID: row.ProjectID, Action: actionApprovalExpire,
				EntityType: "approval", EntityID: approvalID,
				Details: map[string]any{"action_type": row.ActionType, "during": "decide"},
			}); aerr == nil && tx.Commit() == nil {
				committed = true
			}
		}
		e.wakeWaiter(approvalID)
		if committed {
			row.Status = StatusExpired
			row.DecidedAt = nowStr
			allow, _ := e.effectiveAllowlist(ctx, row.ProjectID)
			e.emitEvent("approval:update", e.approvalDTO(row, allow))
		}
		return Approval{}, apperr.New(apperr.CodePermApprovalExpired, "Approval sudah kedaluwarsa.")
	}

	newStatus := StatusDenied
	auditAction := actionApprovalDeny
	if approve {
		newStatus = StatusApproved
		auditAction = actionApprovalApprove
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE approvals SET status = ?, decided_at = ?, decided_note = ? WHERE id = ? AND status = ?`,
		newStatus, nowStr, note, approvalID, StatusPending); err != nil {
		return Approval{}, db.MapError(err)
	}
	details := map[string]any{
		"action_type": row.ActionType,
		"risk":        row.Risk,
		"approved":    approve,
	}
	if note != "" {
		details["note"] = note
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		ProjectID: row.ProjectID, Action: auditAction,
		EntityType: "approval", EntityID: approvalID, Details: details,
	}); err != nil {
		return Approval{}, err
	}
	if err := tx.Commit(); err != nil {
		return Approval{}, db.MapError(err)
	}
	row.Status = newStatus
	row.DecidedAt = nowStr
	row.DecidedNote = note
	allow, _ := e.effectiveAllowlist(ctx, row.ProjectID)
	dto := e.approvalDTO(row, allow)
	e.wakeWaiter(approvalID)
	e.emitEvent("approval:update", dto)
	return dto, nil
}

// ExpireStale menandai semua approval pending yang lewat expires_at menjadi
// expired dan mengembalikan jumlah baris yang kedaluwarsa.
func (e *Engine) ExpireStale(ctx context.Context) (int, error) {
	nowStr := formatTS(e.now())
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(ctx,
		`SELECT `+approvalColumns+` FROM approvals WHERE status = ? AND expires_at <= ? ORDER BY expires_at ASC, id ASC`,
		StatusPending, nowStr)
	if err != nil {
		return 0, db.MapError(err)
	}
	var stale []approvalRow
	for rows.Next() {
		row, err := scanApprovalRow(rows)
		if err != nil {
			rows.Close()
			return 0, db.MapError(err)
		}
		stale = append(stale, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, db.MapError(err)
	}
	rows.Close()
	if len(stale) == 0 {
		return 0, nil
	}
	for i := range stale {
		if _, err := tx.ExecContext(ctx,
			`UPDATE approvals SET status = ?, decided_at = ? WHERE id = ? AND status = ?`,
			StatusExpired, nowStr, stale[i].ID, StatusPending); err != nil {
			return 0, db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID: stale[i].ProjectID, Action: actionApprovalExpire,
			EntityType: "approval", EntityID: stale[i].ID,
			Details: map[string]any{"action_type": stale[i].ActionType},
		}); err != nil {
			return 0, err
		}
		stale[i].Status = StatusExpired
		stale[i].DecidedAt = nowStr
	}
	if err := tx.Commit(); err != nil {
		return 0, db.MapError(err)
	}
	allowCache := map[string][]string{}
	for _, row := range stale {
		e.wakeWaiter(row.ID)
		allow, ok := allowCache[row.ProjectID]
		if !ok {
			allow, _ = e.effectiveAllowlist(ctx, row.ProjectID)
			allowCache[row.ProjectID] = allow
		}
		e.emitEvent("approval:update", e.approvalDTO(row, allow))
	}
	return len(stale), nil
}

// CheckApproved memverifikasi bahwa approval untuk action tertentu sudah
// approved, hash identik, belum kedaluwarsa, dan belum pernah dipakai
// (sekali pakai; pemakaian dicatat di audit_logs sebagai approval.used).
func (e *Engine) CheckApproved(ctx context.Context, action Action) (bool, error) {
	approvalID := strings.TrimSpace(action.ApprovalID)
	if approvalID == "" {
		return false, nil
	}
	action.ProjectID = strings.TrimSpace(action.ProjectID)
	if action.ProjectID == "" || strings.TrimSpace(action.Type) == "" {
		return false, nil
	}
	payload, err := canonicalActionJSON(action)
	if err != nil {
		return false, err
	}
	expectedHash := hashActionBytes(payload)

	e.mu.Lock()
	already := e.consumed[approvalID]
	e.mu.Unlock()
	if already {
		return false, nil
	}

	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return false, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	row, err := scanApprovalRow(tx.QueryRowContext(ctx,
		`SELECT `+approvalColumns+` FROM approvals WHERE id = ? AND project_id = ?`,
		approvalID, action.ProjectID))
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, db.MapError(err)
	}
	if row.Status != StatusApproved || row.ActionHash != expectedHash {
		return false, nil
	}
	exp, perr := time.Parse(time.RFC3339, row.ExpiresAt)
	if perr != nil || !e.now().Before(exp) {
		return false, nil
	}
	var used int
	err = tx.QueryRowContext(ctx,
		`SELECT 1 FROM audit_logs WHERE action = ? AND entity_type = 'approval' AND entity_id = ? LIMIT 1`,
		actionApprovalUsed, approvalID).Scan(&used)
	if err == nil {
		e.mu.Lock()
		e.consumed[approvalID] = true
		e.mu.Unlock()
		return false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, db.MapError(err)
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		ProjectID: action.ProjectID, Action: actionApprovalUsed,
		EntityType: "approval", EntityID: approvalID,
		Details: map[string]any{"action_type": action.Type},
	}); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, db.MapError(err)
	}
	e.mu.Lock()
	e.consumed[approvalID] = true
	e.mu.Unlock()
	return true, nil
}

// --- Policy & allowlist ---

// GetPolicy membaca project_settings.agent_policy (default L2).
func (e *Engine) GetPolicy(ctx context.Context, projectID string) (Policy, error) {
	if err := ensureProject(ctx, e.db, projectID); err != nil {
		return Policy{}, err
	}
	var raw string
	err := e.db.QueryRowContext(ctx,
		`SELECT value_json FROM project_settings WHERE project_id = ? AND key = ?`,
		projectID, settingPolicy).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return e.maxAutoDefault(), nil
	}
	if err != nil {
		return Policy{}, db.MapError(err)
	}
	policy, derr := decodePolicy(raw)
	if derr != nil || !ValidAutoLevel(policy.MaxAutoLevel) {
		return Policy{}, apperr.New(apperr.CodeDBError, "Kebijakan izin agent proyek tidak valid.")
	}
	return policy, nil
}

func decodePolicy(raw string) (Policy, error) {
	inner := raw
	var s string
	if err := json.Unmarshal([]byte(raw), &s); err == nil {
		inner = s
	}
	var p Policy
	if err := json.Unmarshal([]byte(inner), &p); err != nil {
		return Policy{}, err
	}
	return p, nil
}

// SetPolicy menyimpan kebijakan izin proyek (max auto level L1–L3).
func (e *Engine) SetPolicy(ctx context.Context, projectID string, policy Policy) (Policy, error) {
	if err := ensureProject(ctx, e.db, projectID); err != nil {
		return Policy{}, err
	}
	if !ValidAutoLevel(policy.MaxAutoLevel) {
		return Policy{}, errInvalidField("maxAutoLevel", "Max auto level harus L1, L2, atau L3 (L4 selalu memerlukan approval).")
	}
	now := e.now()
	inner, err := json.Marshal(policy)
	if err != nil {
		return Policy{}, apperr.Wrap(apperr.CodeAppInternal, "Kebijakan tidak dapat disimpan.", err)
	}
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return Policy{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := setProjectSettingString(ctx, tx, projectID, settingPolicy, string(inner), formatTS(now)); err != nil {
		return Policy{}, err
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		ProjectID: projectID, Action: actionPolicySet,
		EntityType: "project_setting", EntityID: projectID,
		Details: map[string]any{"maxAutoLevel": int(policy.MaxAutoLevel)},
	}); err != nil {
		return Policy{}, err
	}
	if err := tx.Commit(); err != nil {
		return Policy{}, db.MapError(err)
	}
	return policy, nil
}

// GetAllowlist mengembalikan allowlist efektif proyek (project_settings
// terminal_allowlist; fallback ke global app_settings agent.allowlist).
func (e *Engine) GetAllowlist(ctx context.Context, projectID string) ([]string, error) {
	if err := ensureProject(ctx, e.db, projectID); err != nil {
		return nil, err
	}
	return e.effectiveAllowlist(ctx, projectID)
}

func (e *Engine) effectiveAllowlist(ctx context.Context, projectID string) ([]string, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return []string{}, nil
	}
	var raw string
	err := e.db.QueryRowContext(ctx,
		`SELECT value_json FROM project_settings WHERE project_id = ? AND key = ?`,
		projectID, settingAllowlist).Scan(&raw)
	if err == nil {
		list, derr := decodeStringList(raw)
		if derr != nil {
			return nil, apperr.New(apperr.CodeDBError, "Allowlist terminal proyek tidak valid.")
		}
		return list, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, db.MapError(err)
	}
	err = e.db.QueryRowContext(ctx,
		`SELECT value_json FROM app_settings WHERE key = ?`, globalAllowlist).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return []string{}, nil
	}
	if err != nil {
		return nil, db.MapError(err)
	}
	list, derr := decodeStringList(raw)
	if derr != nil {
		return nil, apperr.New(apperr.CodeDBError, "Allowlist terminal global tidak valid.")
	}
	return list, nil
}

// SetAllowlist memvalidasi & menyimpan allowlist terminal proyek.
func (e *Engine) SetAllowlist(ctx context.Context, projectID string, entries []string) ([]string, error) {
	if err := ensureProject(ctx, e.db, projectID); err != nil {
		return nil, err
	}
	normalized, err := normalizeAllowlist(entries)
	if err != nil {
		return nil, err
	}
	inner, err := json.Marshal(normalized)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "Allowlist tidak dapat disimpan.", err)
	}
	now := formatTS(e.now())
	tx, err := e.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := setProjectSettingString(ctx, tx, projectID, settingAllowlist, string(inner), now); err != nil {
		return nil, err
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		ProjectID: projectID, Action: actionAllowlistSet,
		EntityType: "project_setting", EntityID: projectID,
		Details: map[string]any{"count": len(normalized)},
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, db.MapError(err)
	}
	return normalized, nil
}

func decodeStringList(raw string) ([]string, error) {
	inner := raw
	var s string
	if err := json.Unmarshal([]byte(raw), &s); err == nil {
		inner = s
	}
	var list []string
	if err := json.Unmarshal([]byte(inner), &list); err != nil {
		return nil, err
	}
	if list == nil {
		list = []string{}
	}
	return list, nil
}

type settingExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func setProjectSettingString(ctx context.Context, q settingExecer, projectID, key, value, now string) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return apperr.Wrap(apperr.CodeValInvalid, "Nilai setting tidak dapat di-encode.", err)
	}
	_, err = q.ExecContext(ctx, `
		INSERT INTO project_settings(id, project_id, key, value_json, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(project_id, key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
		db.NewID(), projectID, key, string(encoded), now)
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

// --- Daftar approval ---

// ListApprovals mengembalikan approval proyek (opsional filter status).
func (e *Engine) ListApprovals(ctx context.Context, projectID string, filter ApprovalFilter) ([]Approval, error) {
	if err := ensureProject(ctx, e.db, projectID); err != nil {
		return nil, err
	}
	status := strings.TrimSpace(filter.Status)
	if status != "" && status != StatusPending && status != StatusApproved && status != StatusDenied && status != StatusExpired {
		return nil, errInvalidField("status", "Status approval tidak dikenal.")
	}
	limit := filter.Limit
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	allow, err := e.effectiveAllowlist(ctx, projectID)
	if err != nil {
		return nil, err
	}
	query := `SELECT ` + approvalColumns + ` FROM approvals WHERE project_id = ?`
	args := []any{projectID}
	if status != "" {
		query += ` AND status = ?`
		args = append(args, status)
	} else if filter.ExcludePending {
		query += ` AND status <> ?`
		args = append(args, StatusPending)
	}
	query += ` ORDER BY requested_at DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := e.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	out := make([]Approval, 0)
	for rows.Next() {
		row, err := scanApprovalRow(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		out = append(out, e.approvalDTO(row, allow))
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return out, nil
}

// PendingApprovals mengembalikan approval pending proyek setelah
// membersihkan approval yang kedaluwarsa.
func (e *Engine) PendingApprovals(ctx context.Context, projectID string) ([]Approval, error) {
	if _, err := e.ExpireStale(ctx); err != nil {
		return nil, err
	}
	return e.ListApprovals(ctx, projectID, ApprovalFilter{Status: StatusPending, Limit: maxListLimit})
}

// ListForTask mengembalikan approval milik satu task.
func (e *Engine) ListForTask(ctx context.Context, projectID, taskID string) ([]Approval, error) {
	if err := ensureProject(ctx, e.db, projectID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(taskID) == "" {
		return []Approval{}, nil
	}
	allow, err := e.effectiveAllowlist(ctx, projectID)
	if err != nil {
		return nil, err
	}
	rows, err := e.db.QueryContext(ctx,
		`SELECT `+approvalColumns+` FROM approvals WHERE project_id = ? AND task_id = ? ORDER BY requested_at ASC, id ASC`,
		projectID, taskID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	out := make([]Approval, 0)
	for rows.Next() {
		row, err := scanApprovalRow(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		out = append(out, e.approvalDTO(row, allow))
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return out, nil
}
