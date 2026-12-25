package versioning

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"unicode/utf8"

	"myflow/internal/ai/permissions"
	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/knowledge"
	"myflow/internal/version"
)

const (
	snapshotFormatVersion = 1
	maxNoteLen            = 500
	defaultListLimit      = 50
	maxListLimit          = 200
)

// snapshotTables adalah daftar tetap tabel entitas spesifikasi yang
// di-snapshot, dalam urutan aman FK untuk INSERT (parent sebelum child).
// Urutan hapus adalah kebalikannya.
var snapshotTables = []string{
	"project_ideas",
	"requirements",
	"user_stories",
	"acceptance_criteria",
	"architecture_decisions",
	"architecture_modules",
	"architecture_diagrams",
	"design_tokens",
	"design_components",
	"component_versions",
	"database_schemas",
	"database_columns",
	"api_endpoints",
	"ui_pages",
	"ui_nodes",
	"ui_node_relationships",
	"ui_states",
	"ui_interactions",
	"ui_versions",
	"backend_bindings",
	"validation_rules",
	"response_schemas",
}

// KnowledgeIndexer dipenuhi *knowledge.Service (opsional; menyegarkan indeks
// pengetahuan setelah restore).
type KnowledgeIndexer interface {
	ReindexProject(ctx context.Context, projectID string) (knowledge.ReindexResult, error)
}

// Service mengelola snapshot & restore spesifikasi proyek.
type Service struct {
	db      *db.DB
	logger  *slog.Logger
	perms   *permissions.Engine
	indexer KnowledgeIndexer
}

// New membuat Service versioning.
func New(database *db.DB, logger *slog.Logger) *Service {
	return &Service{db: database, logger: logger}
}

// SetPermissions memasang Permission Engine untuk restore (protected action).
func (s *Service) SetPermissions(perms *permissions.Engine) {
	s.perms = perms
}

// SetIndexer memasang hook reindex pengetahuan setelah restore (opsional).
func (s *Service) SetIndexer(indexer KnowledgeIndexer) {
	s.indexer = indexer
}

func (s *Service) logWarn(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Warn(msg, args...)
	}
}

func errInvalid(field, message string) *apperr.Error {
	return apperr.New(apperr.CodeValInvalid, message).WithDetail("field", field)
}

func errNotFound() *apperr.Error {
	return apperr.New(apperr.CodeDBNotFound, "Snapshot tidak ditemukan.")
}

func (s *Service) ensureProject(ctx context.Context, projectID string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
	}
	var one int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM projects WHERE id = ? AND deleted_at IS NULL`, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
	}
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

// snapshotPayload adalah bentuk JSON yang dipersist di
// project_snapshots.snapshot_json. Hash = sha256 atas marshal kanonik payload
// ini (map key terurut oleh encoding/json, baris terurut rowid ASC).
type snapshotPayload struct {
	Version   int                         `json:"version"`
	ProjectID string                      `json:"projectId"`
	Tables    map[string][]map[string]any `json:"tables"`
}

// buildSnapshot membaca seluruh tabel spesifikasi proyek dalam satu transaksi
// baca sehingga konsisten (tidak ada perubahan setengah jalan).
func (s *Service) buildSnapshot(ctx context.Context, projectID string) (*snapshotPayload, map[string]int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	payload := &snapshotPayload{
		Version: snapshotFormatVersion, ProjectID: projectID,
		Tables: make(map[string][]map[string]any, len(snapshotTables)),
	}
	counts := make(map[string]int, len(snapshotTables))
	for _, table := range snapshotTables {
		rows, err := dumpTable(ctx, tx, table, projectID)
		if err != nil {
			return nil, nil, err
		}
		payload.Tables[table] = rows
		counts[table] = len(rows)
	}
	return payload, counts, nil
}

// dumpTable membaca semua baris proyek dari tabel allowlist secara generik.
func dumpTable(ctx context.Context, tx *sql.Tx, table, projectID string) ([]map[string]any, error) {
	rows, err := tx.QueryContext(ctx,
		`SELECT * FROM `+table+` WHERE project_id = ? ORDER BY rowid ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, db.MapError(err)
	}
	out := []map[string]any{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, db.MapError(err)
		}
		row := make(map[string]any, len(cols))
		for i, c := range cols {
			switch v := vals[i].(type) {
			case []byte:
				row[c] = string(v)
			default:
				row[c] = v
			}
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return out, nil
}

func hashSnapshot(raw []byte) string {
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func decodeSnapshot(raw string) (*snapshotPayload, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var payload snapshotPayload
	if err := dec.Decode(&payload); err != nil {
		return nil, apperr.Wrap(apperr.CodeValInvalid, "Data snapshot tidak dapat dibaca.", err)
	}
	if payload.Tables == nil {
		payload.Tables = map[string][]map[string]any{}
	}
	return &payload, nil
}

func countsFromPayload(p *snapshotPayload) map[string]int {
	counts := make(map[string]int, len(snapshotTables))
	if p == nil {
		return counts
	}
	for _, table := range snapshotTables {
		counts[table] = len(p.Tables[table])
	}
	return counts
}

// --- Scan helpers ---

const snapshotColumns = `id, project_id, note, author, app_version, hash, snapshot_json, created_at`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanSnapshot(row rowScanner, includeJSON bool) (Snapshot, error) {
	var snap Snapshot
	var raw string
	if err := row.Scan(&snap.ID, &snap.ProjectID, &snap.Note, &snap.Author, &snap.AppVersion,
		&snap.Hash, &raw, &snap.CreatedAt); err != nil {
		return Snapshot{}, err
	}
	if p, err := decodeSnapshot(raw); err == nil {
		snap.Counts = countsFromPayload(p)
	} else {
		snap.Counts = map[string]int{}
	}
	if includeJSON {
		snap.SnapshotJSON = raw
	}
	return snap, nil
}

func (s *Service) getSnapshotRow(ctx context.Context, projectID, snapshotID string) (Snapshot, error) {
	snap, err := scanSnapshot(s.db.QueryRowContext(ctx,
		`SELECT `+snapshotColumns+` FROM project_snapshots WHERE id = ? AND project_id = ?`, snapshotID, projectID), true)
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, errNotFound()
	}
	if err != nil {
		return Snapshot{}, db.MapError(err)
	}
	return snap, nil
}

// CreateSnapshot membuat snapshot JSON seluruh entitas spesifikasi proyek.
func (s *Service) CreateSnapshot(ctx context.Context, projectID, note string) (Snapshot, error) {
	return s.createSnapshot(ctx, projectID, note, "versioning.snapshot.create")
}

func (s *Service) createSnapshot(ctx context.Context, projectID, note, auditAction string) (Snapshot, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return Snapshot{}, err
	}
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxNoteLen {
		return Snapshot{}, errInvalid("note", "Catatan snapshot terlalu panjang (maks 500 karakter).")
	}
	payload, counts, err := s.buildSnapshot(ctx, projectID)
	if err != nil {
		return Snapshot{}, err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return Snapshot{}, apperr.Wrap(apperr.CodeAppInternal, "Snapshot tidak dapat di-encode.", err)
	}
	hash := hashSnapshot(raw)
	id := db.NewID()
	now := db.NowUTC()
	appVer := version.Version
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Snapshot{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO project_snapshots(id, project_id, note, author, app_version, hash, snapshot_json, created_at)
		VALUES (?, ?, ?, 'user', ?, ?, ?, ?)`,
		id, projectID, note, appVer, hash, string(raw), now); err != nil {
		return Snapshot{}, db.MapError(err)
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		ProjectID: projectID, Action: auditAction, EntityType: "project_snapshot", EntityID: id,
		Details: map[string]any{"hash": hash, "note": note, "counts": counts},
	}); err != nil {
		return Snapshot{}, err
	}
	if err := tx.Commit(); err != nil {
		return Snapshot{}, db.MapError(err)
	}
	return Snapshot{
		ID: id, ProjectID: projectID, Note: note, Author: "user", AppVersion: appVer,
		Hash: hash, CreatedAt: now, Counts: counts,
	}, nil
}

// ListSnapshots mengembalikan snapshot proyek (terbaru dulu) tanpa payload JSON.
func (s *Service) ListSnapshots(ctx context.Context, projectID string, limit int) ([]Snapshot, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = defaultListLimit
	}
	if limit > maxListLimit {
		limit = maxListLimit
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+snapshotColumns+` FROM project_snapshots WHERE project_id = ?
		 ORDER BY created_at DESC, rowid DESC LIMIT ?`, projectID, limit)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	out := make([]Snapshot, 0)
	for rows.Next() {
		snap, err := scanSnapshot(rows, false)
		if err != nil {
			return nil, db.MapError(err)
		}
		out = append(out, snap)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return out, nil
}

// GetSnapshot mengembalikan metadata + payload JSON satu snapshot proyek.
func (s *Service) GetSnapshot(ctx context.Context, projectID, snapshotID string) (Snapshot, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return Snapshot{}, err
	}
	snapshotID = strings.TrimSpace(snapshotID)
	if snapshotID == "" {
		return Snapshot{}, errInvalid("id", "ID snapshot wajib diisi.")
	}
	return s.getSnapshotRow(ctx, projectID, snapshotID)
}

// --- Diff ---

func canonicalValue(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(raw)
}

func rowID(row map[string]any) string {
	if v, ok := row["id"].(string); ok {
		return v
	}
	return ""
}

func entityLabel(table string, row map[string]any) string {
	for _, key := range []string{"title", "name", "token_key", "component_key", "node_key", "table_name", "field", "route", "subject", "state"} {
		if v, ok := row[key].(string); ok && strings.TrimSpace(v) != "" {
			return truncateRunes(strings.TrimSpace(v), 80)
		}
	}
	if id := rowID(row); id != "" {
		return truncateRunes(id, 60)
	}
	return table
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

// DiffSnapshots membandingkan dua snapshot proyek per entitas (added, removed,
// changed + ringkasan field) dan menyimpan hasilnya ke version_changes.
func (s *Service) DiffSnapshots(ctx context.Context, projectID, fromID, toID string) (SnapshotDiff, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return SnapshotDiff{}, err
	}
	fromID, toID = strings.TrimSpace(fromID), strings.TrimSpace(toID)
	if fromID == "" || toID == "" {
		return SnapshotDiff{}, errInvalid("snapshotId", "Pilih dua snapshot untuk dibandingkan.")
	}
	fromSnap, err := s.getSnapshotRow(ctx, projectID, fromID)
	if err != nil {
		return SnapshotDiff{}, err
	}
	toSnap, err := s.getSnapshotRow(ctx, projectID, toID)
	if err != nil {
		return SnapshotDiff{}, err
	}
	fromPayload, err := decodeSnapshot(fromSnap.SnapshotJSON)
	if err != nil {
		return SnapshotDiff{}, err
	}
	toPayload, err := decodeSnapshot(toSnap.SnapshotJSON)
	if err != nil {
		return SnapshotDiff{}, err
	}

	diff := SnapshotDiff{
		ProjectID: projectID, FromSnapshotID: fromID, ToSnapshotID: toID,
		FromHash: fromSnap.Hash, ToHash: toSnap.Hash, Changes: []Change{},
	}
	for _, table := range snapshotTables {
		fromRows := map[string]map[string]any{}
		for _, row := range fromPayload.Tables[table] {
			fromRows[rowID(row)] = row
		}
		toRows := map[string]map[string]any{}
		for _, row := range toPayload.Tables[table] {
			toRows[rowID(row)] = row
		}
		ids := make([]string, 0, len(fromRows)+len(toRows))
		seen := map[string]bool{}
		for id := range fromRows {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		for id := range toRows {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		for _, id := range ids {
			fromRow, inFrom := fromRows[id]
			toRow, inTo := toRows[id]
			switch {
			case !inFrom && inTo:
				diff.Added++
				diff.Changes = append(diff.Changes, Change{
					EntityType: table, EntityID: id, ChangeType: "added",
					Summary: "Ditambahkan: " + entityLabel(table, toRow), Fields: []string{},
				})
			case inFrom && !inTo:
				diff.Removed++
				diff.Changes = append(diff.Changes, Change{
					EntityType: table, EntityID: id, ChangeType: "removed",
					Summary: "Dihapus: " + entityLabel(table, fromRow), Fields: []string{},
				})
			case inFrom && inTo:
				if canonicalValue(fromRow) == canonicalValue(toRow) {
					continue
				}
				diff.Changed++
				fields := changedFields(fromRow, toRow)
				diff.Changes = append(diff.Changes, Change{
					EntityType: table, EntityID: id, ChangeType: "changed",
					Summary: "Berubah: " + strings.Join(fields, ", "), Fields: fields,
				})
			}
		}
	}

	now := db.NowUTC()
	diff.CreatedAt = now
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return SnapshotDiff{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM version_changes WHERE project_id = ? AND from_snapshot_id = ? AND to_snapshot_id = ?`,
		projectID, fromID, toID); err != nil {
		return SnapshotDiff{}, db.MapError(err)
	}
	for _, ch := range diff.Changes {
		details, _ := json.Marshal(map[string]any{"fields": ch.Fields})
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO version_changes(id, project_id, from_snapshot_id, to_snapshot_id, entity_type, entity_id,
				change_type, summary, details_json, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			db.NewID(), projectID, fromID, toID, ch.EntityType, ch.EntityID,
			ch.ChangeType, truncateRunes(ch.Summary, 500), string(details), now); err != nil {
			return SnapshotDiff{}, db.MapError(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return SnapshotDiff{}, db.MapError(err)
	}
	return diff, nil
}

func changedFields(from, to map[string]any) []string {
	keys := map[string]bool{}
	for k := range from {
		keys[k] = true
	}
	for k := range to {
		keys[k] = true
	}
	fields := make([]string, 0, len(keys))
	for k := range keys {
		if canonicalValue(from[k]) != canonicalValue(to[k]) {
			fields = append(fields, k)
		}
	}
	sort.Strings(fields)
	return fields
}

// --- Restore ---

func (s *Service) authorizeRestore(ctx context.Context, projectID, snapshotID string) error {
	if s.perms == nil {
		return apperr.New(apperr.CodePermDenied, "Permission Engine belum diinisialisasi.")
	}
	action := permissions.Action{
		Type: "backup.restore", ProjectID: projectID, Target: snapshotID,
		Params: map[string]any{"op": "restore_snapshot", "snapshotId": snapshotID},
	}
	decision := s.perms.Authorize(ctx, action)
	if !decision.Allowed {
		if decision.Error != nil {
			return decision.Error
		}
		return apperr.New(apperr.CodePermDenied, "Aksi tidak diizinkan.")
	}
	if decision.ApprovalID != "" {
		action.ApprovalID = decision.ApprovalID
		ok, err := s.perms.CheckApproved(ctx, action)
		if err != nil {
			return err
		}
		if !ok {
			return apperr.New(apperr.CodePermApprovalInvalid, "Approval tidak valid atau sudah dipakai.")
		}
	}
	return nil
}

func snapshotArg(v any) any {
	switch t := v.(type) {
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i
		}
		if f, err := t.Float64(); err == nil {
			return f
		}
		return t.String()
	case string, float64, int64, bool, nil:
		return t
	default:
		raw, _ := json.Marshal(t)
		return string(raw)
	}
}

func tableColumns(ctx context.Context, tx *sql.Tx, table string) (map[string]bool, []string, error) {
	rows, err := tx.QueryContext(ctx, `PRAGMA table_info(`+table+`)`)
	if err != nil {
		return nil, nil, db.MapError(err)
	}
	defer rows.Close()
	set := map[string]bool{}
	order := []string{}
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, nil, db.MapError(err)
		}
		set[name] = true
		order = append(order, name)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, db.MapError(err)
	}
	return set, order, nil
}

// validatePayloadColumns memeriksa sebelum approval bahwa seluruh kolom dan
// project_id pada payload dikenal/valid, sehingga snapshot rusak tidak
// meminta persetujuan pengguna.
func (s *Service) validatePayloadColumns(ctx context.Context, projectID string, payload *snapshotPayload) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, table := range snapshotTables {
		rows := payload.Tables[table]
		if len(rows) == 0 {
			continue
		}
		colsAllowed, _, cerr := tableColumns(ctx, tx, table)
		if cerr != nil {
			return cerr
		}
		for _, row := range rows {
			if pid, _ := row["project_id"].(string); pid != projectID {
				return errInvalid("snapshot", "Snapshot memuat entitas proyek lain pada tabel "+table+".")
			}
			for k := range row {
				if !colsAllowed[k] {
					return errInvalid("snapshot", "Snapshot memuat kolom tidak dikenal ("+table+"."+k+").")
				}
			}
		}
	}
	return nil
}

// restorePayload menghapus seluruh entitas spesifikasi proyek lalu menulis
// ulang dari snapshot dalam satu transaksi (rollback bila ada kegagalan).
func (s *Service) restorePayload(ctx context.Context, projectID string, payload *snapshotPayload) (map[string]int, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	for i := len(snapshotTables) - 1; i >= 0; i-- {
		table := snapshotTables[i]
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE project_id = ?`, projectID); err != nil {
			return nil, db.MapError(err)
		}
	}
	counts := make(map[string]int, len(snapshotTables))
	for _, table := range snapshotTables {
		colsAllowed, _, cerr := tableColumns(ctx, tx, table)
		if cerr != nil {
			return nil, cerr
		}
		rows := payload.Tables[table]
		counts[table] = len(rows)
		if len(rows) == 0 {
			continue
		}
		if !colsAllowed["project_id"] {
			return nil, apperr.Newf(apperr.CodeAppInternal, "Tabel %s tidak memiliki kolom project_id.", table)
		}
		for ri, row := range rows {
			if pid, _ := row["project_id"].(string); pid != projectID {
				return nil, errInvalid("snapshot", "Snapshot memuat entitas proyek lain pada tabel "+table+".")
			}
			cols := make([]string, 0, len(row))
			for k := range row {
				if !colsAllowed[k] {
					return nil, errInvalid("snapshot", "Snapshot memuat kolom tidak dikenal ("+table+"."+k+").")
				}
				cols = append(cols, k)
			}
			sort.Strings(cols)
			placeholders := strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")
			args := make([]any, 0, len(cols))
			for _, c := range cols {
				args = append(args, snapshotArg(row[c]))
			}
			query := `INSERT INTO ` + table + ` (` + strings.Join(cols, ", ") + `) VALUES (` + placeholders + `)`
			if _, err := tx.ExecContext(ctx, query, args...); err != nil {
				return nil, apperr.Wrap(apperr.CodeDBError,
					fmt.Sprintf("Gagal memulihkan tabel %s (baris %d).", table, ri+1), err).
					WithDetail("table", table)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, db.MapError(err)
	}
	return counts, nil
}

// RestoreSnapshot memulihkan spesifikasi proyek ke kondisi snapshot tertentu.
// Protected action: wajib disetujui pengguna lewat Permission Engine. Snapshot
// pre-restore dibuat otomatis sebelum penulisan ulang sehingga kondisi terkini
// tidak hilang. Seluruh penulisan berjalan dalam satu transaksi.
func (s *Service) RestoreSnapshot(ctx context.Context, projectID, snapshotID string) (RestoreResult, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return RestoreResult{}, err
	}
	snapshotID = strings.TrimSpace(snapshotID)
	if snapshotID == "" {
		return RestoreResult{}, errInvalid("id", "ID snapshot wajib diisi.")
	}
	target, err := s.getSnapshotRow(ctx, projectID, snapshotID)
	if err != nil {
		return RestoreResult{}, err
	}
	// Validasi payload sebelum meminta approval agar snapshot rusak tidak
	// menunggu persetujuan sia-sia.
	payload, err := decodeSnapshot(target.SnapshotJSON)
	if err != nil {
		return RestoreResult{}, err
	}
	if payload.ProjectID != "" && payload.ProjectID != projectID {
		return RestoreResult{}, errInvalid("snapshot", "Snapshot milik proyek lain.")
	}
	// Semua tabel yang dirujuk harus dikenal & kolomnya valid.
	allowed := map[string]bool{}
	for _, t := range snapshotTables {
		allowed[t] = true
	}
	for table := range payload.Tables {
		if !allowed[table] {
			return RestoreResult{}, errInvalid("snapshot", "Snapshot memuat tabel yang tidak dikenal: "+table)
		}
	}
	if err := s.validatePayloadColumns(ctx, projectID, payload); err != nil {
		return RestoreResult{}, err
	}
	if err := s.authorizeRestore(ctx, projectID, snapshotID); err != nil {
		return RestoreResult{}, err
	}
	// Buat snapshot pre-restore setelah approval (kondisi terkini saat aksi
	// disetujui pengguna).
	preNote := "Pre-restore sebelum memulihkan snapshot " + truncateRunes(snapshotID, 12) +
		" (" + target.CreatedAt + ")"
	pre, err := s.createSnapshot(ctx, projectID, preNote, "versioning.snapshot.create")
	if err != nil {
		return RestoreResult{}, err
	}
	counts, err := s.restorePayload(ctx, projectID, payload)
	if err != nil {
		return RestoreResult{}, err
	}
	now := db.NowUTC()
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID: projectID, Action: "versioning.snapshot.restore", EntityType: "project_snapshot", EntityID: snapshotID,
		Details: map[string]any{
			"restoredSnapshotId": snapshotID, "preRestoreSnapshotId": pre.ID,
			"hash": target.Hash, "counts": counts,
		},
	}); err != nil {
		s.logWarn("gagal mencatat audit versioning.snapshot.restore", "error", err.Error())
	}
	if s.indexer != nil {
		if _, ierr := s.indexer.ReindexProject(ctx, projectID); ierr != nil {
			s.logWarn("gagal membangun ulang indeks pengetahuan setelah restore", "project_id", projectID, "error", ierr.Error())
		}
	}
	return RestoreResult{
		RestoredSnapshotID: snapshotID, PreRestoreSnapshot: pre, Counts: counts, RestoredAt: now,
	}, nil
}
