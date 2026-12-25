package versioning

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"myflow/internal/ai/permissions"
	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
)

const testProject = "proj-ver"

func newVersionEnv(t *testing.T) (*Service, *permissions.Engine, *db.DB, string) {
	t.Helper()
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	ctx := context.Background()
	for _, pid := range []string{testProject, "proj-lain"} {
		if _, err := d.ExecContext(ctx,
			`INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES (?, 'Proyek Versi', '', 'active', ?, ?)`,
			pid, now, now); err != nil {
			t.Fatalf("seed project: %v", err)
		}
	}
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := d.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	p := testProject
	mustExec(`INSERT INTO project_ideas(id, project_id, what_to_build, problem, solution, expected_outcome, created_at, updated_at)
		VALUES ('idea-1', ?, 'Aplikasi', 'Masalah', 'Solusi', 'Hasil', ?, ?)`, p, now, now)
	mustExec(`INSERT INTO requirements(id, project_id, title, description, kind, status, source, version, created_at, updated_at)
		VALUES ('req-1', ?, 'Req A', 'deskripsi', 'functional', 'draft', 'user', 1, ?, ?)`, p, now, now)
	mustExec(`INSERT INTO user_stories(id, project_id, requirement_id, title, as_a, i_want, so_that, priority, status, source, version, created_at, updated_at)
		VALUES ('story-1', ?, 'req-1', 'Story', 'pengguna', 'login', 'mengakses', 'medium', 'draft', 'user', 1, ?, ?)`, p, now, now)
	mustExec(`INSERT INTO acceptance_criteria(id, project_id, requirement_id, story_id, given_text, when_text, then_text, status, source, version, created_at, updated_at)
		VALUES ('ac-1', ?, 'req-1', 'story-1', 'given', 'when', 'then', 'draft', 'user', 1, ?, ?)`, p, now, now)
	mustExec(`INSERT INTO architecture_decisions(id, project_id, decision_code, title, description, rationale, alternatives_json, status, version, created_at, updated_at)
		VALUES ('dec-1', ?, 'ADR-001', 'SQLite', 'desc', 'rat', '["alt"]', 'draft', 1, ?, ?)`, p, now, now)
	mustExec(`INSERT INTO architecture_modules(id, project_id, name, description, responsibility, depends_on_json, created_at, updated_at)
		VALUES ('mod-1', ?, 'Auth', 'desc', 'resp', '[]', ?, ?)`, p, now, now)
	mustExec(`INSERT INTO architecture_diagrams(id, project_id, title, kind, source, created_at, updated_at)
		VALUES ('diag-1', ?, 'Alur', 'mermaid', 'flowchart TD', ?, ?)`, p, now, now)
	mustExec(`INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
		VALUES ('tok-1', ?, 'color', 'color-primary', '#3b82f6', '', ?, ?)`, p, now, now)
	mustExec(`INSERT INTO design_components(id, project_id, component_key, name, category, description, html_template, css, tailwind_classes, spec_json, version, created_at, updated_at)
		VALUES ('comp-1', ?, 'ds-button-primary-001', 'Button', 'button', '', '<button>OK</button>', '', '', '{}', 1, ?, ?)`, p, now, now)
	mustExec(`INSERT INTO component_versions(id, project_id, component_id, version, snapshot_json, note, author, created_at)
		VALUES ('cver-1', ?, 'comp-1', 1, '{}', 'awal', 'user', ?)`, p, now)
	mustExec(`INSERT INTO database_schemas(id, project_id, table_name, description, created_at, updated_at)
		VALUES ('sch-1', ?, 'products', '', ?, ?)`, p, now, now)
	mustExec(`INSERT INTO database_columns(id, project_id, schema_id, column_name, data_type, nullable, is_locked, notes, position, created_at, updated_at)
		VALUES ('col-1', ?, 'sch-1', 'name', 'TEXT', 1, 0, '', 0, ?, ?)`, p, now, now)
	mustExec(`INSERT INTO api_endpoints(id, project_id, method, route, summary, description, auth_rules_json, status, version, created_at, updated_at)
		VALUES ('ep-1', ?, 'POST', '/api/products', '', '', '{}', 'draft', 1, ?, ?)`, p, now, now)
	mustExec(`INSERT INTO ui_pages(id, project_id, name, route, description, layout_json, ux_flow_json, responsive_rules_json, html, version, created_at, updated_at)
		VALUES ('page-1', ?, 'Produk', '/produk', '', '{}', '[]', '{}', '<main data-myflow-id="produk-main-01"><button data-myflow-id="produk-btn-01">OK</button></main>', 1, ?, ?)`, p, now, now)
	mustExec(`INSERT INTO ui_nodes(id, project_id, page_id, node_key, tag, label, parent_id, classes, tailwind_classes, position_json, spec_json, created_at, updated_at)
		VALUES ('node-1', ?, 'page-1', 'produk-main-01', 'main', '', NULL, '', '', '{}', '{}', ?, ?)`, p, now, now)
	mustExec(`INSERT INTO ui_nodes(id, project_id, page_id, node_key, tag, label, parent_id, classes, tailwind_classes, position_json, spec_json, created_at, updated_at)
		VALUES ('node-2', ?, 'page-1', 'produk-btn-01', 'button', 'OK', 'node-1', '', '', '{}', '{}', ?, ?)`, p, now, now)
	mustExec(`INSERT INTO ui_node_relationships(id, project_id, from_node_id, to_node_id, relation, created_at)
		VALUES ('rel-1', ?, 'node-1', 'node-2', 'parent_child', ?)`, p, now)
	mustExec(`INSERT INTO ui_states(id, project_id, node_id, state, spec_json, created_at, updated_at)
		VALUES ('state-1', ?, 'node-2', 'hover', '{}', ?, ?)`, p, now, now)
	mustExec(`INSERT INTO ui_interactions(id, project_id, node_id, event, effect_type, target, spec_json, created_at, updated_at)
		VALUES ('int-1', ?, 'node-2', 'click', 'navigate', '/produk', '{}', ?, ?)`, p, now, now)
	mustExec(`INSERT INTO ui_versions(id, project_id, page_id, version, html, nodes_json, note, author, created_at)
		VALUES ('uver-1', ?, 'page-1', 1, '<main></main>', '[]', 'awal', 'user', ?)`, p, now)
	mustExec(`INSERT INTO backend_bindings(id, project_id, node_id, endpoint_id, request_schema_json, response_schema_json, db_mapping_json, validation_json, error_handling_json, status, version, created_at, updated_at)
		VALUES ('bind-1', ?, 'node-2', 'ep-1', '{}', '{}', '{}', '[]', '{}', 'draft', 1, ?, ?)`, p, now, now)
	mustExec(`INSERT INTO validation_rules(id, project_id, binding_id, endpoint_id, field, rule, value, message, created_at, updated_at)
		VALUES ('rule-1', ?, 'bind-1', NULL, 'name', 'required', '', 'Wajib', ?, ?)`, p, now, now)
	mustExec(`INSERT INTO response_schemas(id, project_id, endpoint_id, binding_id, name, schema_json, created_at, updated_at)
		VALUES ('rs-1', ?, 'ep-1', 'bind-1', 'Product', '{}', ?, ?)`, p, now, now)

	perms := permissions.New(d, nil)
	svc := New(d, nil)
	svc.SetPermissions(perms)
	return svc, perms, d, testProject
}

func countRows(t *testing.T, d *db.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := d.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count %q: %v", query, err)
	}
	return n
}

func requireCodeV(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error nil, want %s", code)
	}
	ae := apperr.From(err)
	if ae.Code != code {
		t.Fatalf("code = %q, want %q (message: %q)", ae.Code, code, ae.Message)
	}
}

func decideNextV(t *testing.T, perms *permissions.Engine, projectID string, approve bool, note string) permissions.Approval {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		list, err := perms.PendingApprovals(context.Background(), projectID)
		if err == nil && len(list) > 0 {
			decided, err := perms.DecideInProject(context.Background(), projectID, list[0].ID, approve, note)
			if err != nil {
				t.Fatalf("DecideInProject: %v", err)
			}
			return decided
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("approval tidak muncul")
	return permissions.Approval{}
}

func TestSnapshotDeterministicAndListGet(t *testing.T) {
	svc, _, d, p := newVersionEnv(t)
	ctx := context.Background()

	s1, err := svc.CreateSnapshot(ctx, p, "awal")
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	if !strings.HasPrefix(s1.Hash, "sha256:") || len(s1.Hash) != len("sha256:")+64 {
		t.Fatalf("hash = %q", s1.Hash)
	}
	if s1.Author != "user" || s1.Note != "awal" || s1.AppVersion == "" {
		t.Fatalf("snapshot = %+v", s1)
	}
	if s1.Counts["requirements"] != 1 || s1.Counts["ui_pages"] != 1 || s1.Counts["ui_nodes"] != 2 ||
		s1.Counts["acceptance_criteria"] != 1 || s1.Counts["component_versions"] != 1 {
		t.Fatalf("counts = %+v", s1.Counts)
	}
	// Snapshot kedua tanpa perubahan data → hash identik (deterministik).
	time.Sleep(2 * time.Millisecond)
	s2, err := svc.CreateSnapshot(ctx, p, "awal lagi")
	if err != nil {
		t.Fatalf("CreateSnapshot 2: %v", err)
	}
	if s2.Hash != s1.Hash {
		t.Fatalf("hash tidak deterministik: %s vs %s", s1.Hash, s2.Hash)
	}
	// Perubahan data → hash berbeda.
	if _, err := d.ExecContext(ctx, `UPDATE requirements SET title = 'Req diubah' WHERE id = 'req-1'`); err != nil {
		t.Fatalf("update requirement: %v", err)
	}
	s3, err := svc.CreateSnapshot(ctx, p, "setelah ubah")
	if err != nil {
		t.Fatalf("CreateSnapshot 3: %v", err)
	}
	if s3.Hash == s1.Hash {
		t.Fatal("hash harus berubah setelah data berubah")
	}

	got, err := svc.GetSnapshot(ctx, p, s1.ID)
	if err != nil {
		t.Fatalf("GetSnapshot: %v", err)
	}
	if got.SnapshotJSON == "" || got.Hash != s1.Hash || !strings.Contains(got.SnapshotJSON, `"requirements"`) {
		t.Fatalf("GetSnapshot = %+v", got)
	}
	payload, err := decodeSnapshot(got.SnapshotJSON)
	if err != nil || len(payload.Tables) != len(snapshotTables) {
		t.Fatalf("payload tables = %d, %v", len(payload.Tables), err)
	}
	list, err := svc.ListSnapshots(ctx, p, 10)
	if err != nil || len(list) != 3 {
		t.Fatalf("ListSnapshots = %+v, %v", list, err)
	}
	if list[0].ID != s3.ID || list[2].ID != s1.ID {
		t.Fatalf("urutan list = %v", []string{list[0].ID, list[1].ID, list[2].ID})
	}
	for _, snap := range list {
		if snap.SnapshotJSON != "" {
			t.Fatal("ListSnapshots tidak boleh mengirim payload JSON penuh")
		}
	}
	if _, err := svc.GetSnapshot(ctx, "proj-lain", s1.ID); err == nil {
		t.Fatal("snapshot proyek lain harus ditolak")
	} else {
		requireCodeV(t, err, apperr.CodeDBNotFound)
	}
	if _, err := svc.CreateSnapshot(ctx, p, strings.Repeat("x", 501)); err == nil {
		t.Fatal("note terlalu panjang harus ditolak")
	} else {
		requireCodeV(t, err, apperr.CodeValInvalid)
	}
	// Audit create tercatat.
	records, _ := audit.List(ctx, d, audit.Filter{ProjectID: p, Action: "versioning.snapshot.create"})
	if len(records) != 3 {
		t.Fatalf("audit snapshot create = %d, want 3", len(records))
	}
}

func TestDiffSnapshotsAndVersionChanges(t *testing.T) {
	svc, _, d, p := newVersionEnv(t)
	ctx := context.Background()
	s1, err := svc.CreateSnapshot(ctx, p, "awal")
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	// Ubah 1 (changed), tambah 1 (added), hapus 1 (removed).
	if _, err := d.ExecContext(ctx, `UPDATE requirements SET title = 'Req B', version = 2 WHERE id = 'req-1'`); err != nil {
		t.Fatalf("update req: %v", err)
	}
	now := db.NowUTC()
	if _, err := d.ExecContext(ctx, `INSERT INTO requirements(id, project_id, title, description, kind, status, source, version, created_at, updated_at)
		VALUES ('req-2', ?, 'Req Baru', '', 'functional', 'draft', 'user', 1, ?, ?)`, p, now, now); err != nil {
		t.Fatalf("insert req: %v", err)
	}
	if _, err := d.ExecContext(ctx, `DELETE FROM acceptance_criteria WHERE id = 'ac-1'`); err != nil {
		t.Fatalf("delete ac: %v", err)
	}
	s2, err := svc.CreateSnapshot(ctx, p, "setelah perubahan")
	if err != nil {
		t.Fatalf("CreateSnapshot 2: %v", err)
	}
	diff, err := svc.DiffSnapshots(ctx, p, s1.ID, s2.ID)
	if err != nil {
		t.Fatalf("DiffSnapshots: %v", err)
	}
	if diff.Added != 1 || diff.Removed != 1 || diff.Changed != 1 {
		t.Fatalf("hitungan diff = +%d -%d ~%d (%+v)", diff.Added, diff.Removed, diff.Changed, diff.Changes)
	}
	if diff.FromHash != s1.Hash || diff.ToHash != s2.Hash {
		t.Fatalf("hash diff = %s → %s", diff.FromHash, diff.ToHash)
	}
	found := map[string]Change{}
	for _, ch := range diff.Changes {
		found[ch.EntityType+":"+ch.EntityID+":"+ch.ChangeType] = ch
	}
	chChanged, ok := found["requirements:req-1:changed"]
	if !ok || len(chChanged.Fields) < 2 || !strings.Contains(strings.Join(chChanged.Fields, ","), "title") {
		t.Fatalf("change changed = %+v", chChanged)
	}
	if _, ok := found["requirements:req-2:added"]; !ok {
		t.Fatalf("change added tidak ada: %+v", diff.Changes)
	}
	if _, ok := found["acceptance_criteria:ac-1:removed"]; !ok {
		t.Fatalf("change removed tidak ada: %+v", diff.Changes)
	}
	// Persist ke version_changes; diff ulang tidak menggandakan baris.
	if n := countRows(t, d, `SELECT COUNT(*) FROM version_changes WHERE project_id = ? AND from_snapshot_id = ? AND to_snapshot_id = ?`, p, s1.ID, s2.ID); n != 3 {
		t.Fatalf("version_changes = %d, want 3", n)
	}
	if _, err := svc.DiffSnapshots(ctx, p, s1.ID, s2.ID); err != nil {
		t.Fatalf("DiffSnapshots ulang: %v", err)
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM version_changes WHERE project_id = ? AND from_snapshot_id = ? AND to_snapshot_id = ?`, p, s1.ID, s2.ID); n != 3 {
		t.Fatalf("version_changes setelah diff ulang = %d, want 3", n)
	}
	// Diff kebalikan s2→s1: added/removed bertukar.
	rev, err := svc.DiffSnapshots(ctx, p, s2.ID, s1.ID)
	if err != nil || rev.Added != 1 || rev.Removed != 1 || rev.Changed != 1 {
		t.Fatalf("diff balik = %+v, %v", rev, err)
	}
	// Snapshot sama → kosong.
	same, err := svc.DiffSnapshots(ctx, p, s1.ID, s1.ID)
	if err != nil || len(same.Changes) != 0 || same.Added != 0 {
		t.Fatalf("diff sama = %+v, %v", same, err)
	}
	// Snapshot proyek lain → 404.
	if _, err := svc.DiffSnapshots(ctx, "proj-lain", s1.ID, s2.ID); err == nil {
		t.Fatal("diff snapshot proyek lain harus ditolak")
	} else {
		requireCodeV(t, err, apperr.CodeDBNotFound)
	}
}

func TestRestoreSnapshotApprovalPreRestoreAndExactData(t *testing.T) {
	svc, perms, d, p := newVersionEnv(t)
	ctx := context.Background()
	s1, err := svc.CreateSnapshot(ctx, p, "awal")
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	now := db.NowUTC()

	// Mutasi besar: ubah, hapus, tambah, ubah status, ubah halaman & versi.
	stmts := []string{
		`UPDATE requirements SET title = 'Req diubah', description = 'baru', version = 2 WHERE id = 'req-1'`,
		`DELETE FROM acceptance_criteria WHERE id = 'ac-1'`,
		`INSERT INTO requirements(id, project_id, title, description, kind, status, source, version, created_at, updated_at) VALUES ('req-2', '` + p + `', 'Req tambahan', '', 'functional', 'draft', 'user', 1, '` + now + `', '` + now + `')`,
		`UPDATE architecture_decisions SET status = 'locked', locked_at = '` + now + `' WHERE id = 'dec-1'`,
		`INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at) VALUES ('tok-2', '` + p + `', 'color', 'color-baru', '#000000', '', '` + now + `', '` + now + `')`,
		`UPDATE ui_pages SET html = '<main>baru</main>', version = 2 WHERE id = 'page-1'`,
		`INSERT INTO ui_versions(id, project_id, page_id, version, html, nodes_json, note, author, created_at) VALUES ('uver-2', '` + p + `', 'page-1', 2, '<main>baru</main>', '[]', 'ubah', 'user', '` + now + `')`,
		`DELETE FROM ui_states WHERE id = 'state-1'`,
		`UPDATE design_components SET css = '.baru{}', version = 2 WHERE id = 'comp-1'`,
		`DELETE FROM architecture_diagrams WHERE id = 'diag-1'`,
	}
	for _, q := range stmts {
		if _, err := d.ExecContext(ctx, q); err != nil {
			t.Fatalf("mutasi %q: %v", q, err)
		}
	}
	expectedPre, err := svc.CreateSnapshot(ctx, p, "kondisi sebelum restore")
	if err != nil {
		t.Fatalf("CreateSnapshot pre: %v", err)
	}

	type result struct {
		res RestoreResult
		err error
	}
	resCh := make(chan result, 1)
	go func() {
		res, rerr := svc.RestoreSnapshot(ctx, p, s1.ID)
		resCh <- result{res, rerr}
	}()
	approved := decideNextV(t, perms, p, true, "pulihkan ke awal")
	if approved.ActionType != "backup.restore" || approved.Level != "L4_PROTECTED" {
		t.Fatalf("approval restore = %+v", approved)
	}
	out := <-resCh
	if out.err != nil {
		t.Fatalf("RestoreSnapshot: %v", out.err)
	}
	if out.res.RestoredSnapshotID != s1.ID || out.res.RestoredAt == "" {
		t.Fatalf("restore result = %+v", out.res)
	}
	if out.res.PreRestoreSnapshot.ID == "" || out.res.PreRestoreSnapshot.ID == s1.ID || out.res.PreRestoreSnapshot.ID == expectedPre.ID {
		t.Fatalf("pre-restore snapshot id = %+v", out.res.PreRestoreSnapshot)
	}
	// Pre-restore menangkap kondisi tepat sebelum restore (hash sama dengan expectedPre).
	if out.res.PreRestoreSnapshot.Hash != expectedPre.Hash {
		t.Fatalf("hash pre-restore = %s, want %s", out.res.PreRestoreSnapshot.Hash, expectedPre.Hash)
	}
	if out.res.Counts["requirements"] != 1 || out.res.Counts["ui_pages"] != 1 || out.res.Counts["acceptance_criteria"] != 1 {
		t.Fatalf("restore counts = %+v", out.res.Counts)
	}

	// Data persis kembali ke s1.
	var title string
	var version int
	if err := d.QueryRowContext(ctx, `SELECT title, version FROM requirements WHERE id = 'req-1'`).Scan(&title, &version); err != nil || title != "Req A" || version != 1 {
		t.Fatalf("requirement setelah restore = %q v%d, %v", title, version, err)
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM requirements WHERE project_id = ?`, p); n != 1 {
		t.Fatalf("requirements = %d, want 1", n)
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM acceptance_criteria WHERE id = 'ac-1'`); n != 1 {
		t.Fatalf("acceptance_criteria ac-1 hilang setelah restore")
	}
	var decStatus string
	if err := d.QueryRowContext(ctx, `SELECT status FROM architecture_decisions WHERE id = 'dec-1'`).Scan(&decStatus); err != nil || decStatus != "draft" {
		t.Fatalf("decision status = %q, %v", decStatus, err)
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM design_tokens WHERE project_id = ?`, p); n != 1 {
		t.Fatalf("design_tokens = %d, want 1", n)
	}
	var pageHTML string
	var pageVersion int
	if err := d.QueryRowContext(ctx, `SELECT html, version FROM ui_pages WHERE id = 'page-1'`).Scan(&pageHTML, &pageVersion); err != nil || !strings.Contains(pageHTML, "produk-btn-01") || pageVersion != 1 {
		t.Fatalf("ui_page setelah restore = %q v%d, %v", pageHTML, pageVersion, err)
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM ui_versions WHERE project_id = ?`, p); n != 1 {
		t.Fatalf("ui_versions = %d, want 1", n)
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM ui_states WHERE id = 'state-1'`); n != 1 {
		t.Fatalf("ui_states state-1 hilang setelah restore")
	}
	var compCSS string
	var compVersion int
	if err := d.QueryRowContext(ctx, `SELECT css, version FROM design_components WHERE id = 'comp-1'`).Scan(&compCSS, &compVersion); err != nil || compCSS != "" || compVersion != 1 {
		t.Fatalf("component setelah restore = %q v%d, %v", compCSS, compVersion, err)
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM architecture_diagrams WHERE id = 'diag-1'`); n != 1 {
		t.Fatalf("diagram diag-1 hilang setelah restore")
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM ui_node_relationships WHERE project_id = ?`, p); n != 1 {
		t.Fatalf("ui_node_relationships = %d, want 1", n)
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM backend_bindings WHERE project_id = ?`, p); n != 1 {
		t.Fatalf("backend_bindings = %d, want 1", n)
	}

	// Audit & approval used.
	if n := countRows(t, d, `SELECT COUNT(*) FROM audit_logs WHERE project_id = ? AND action = 'versioning.snapshot.restore'`, p); n != 1 {
		t.Fatalf("audit restore = %d", n)
	}
	used, _ := audit.List(ctx, d, audit.Filter{ProjectID: p, Action: "approval.used"})
	if len(used) != 1 {
		t.Fatalf("approval.used = %+v", used)
	}
	// Snapshot pre-restore ada di daftar.
	list, _ := svc.ListSnapshots(ctx, p, 20)
	foundPre := false
	for _, snap := range list {
		if snap.ID == out.res.PreRestoreSnapshot.ID {
			foundPre = true
		}
	}
	if !foundPre {
		t.Fatal("snapshot pre-restore tidak muncul di ListSnapshots")
	}

	// Restore yang ditolak pengguna tidak mengubah data & tidak membuat pre-restore.
	if _, err := d.ExecContext(ctx, `UPDATE requirements SET title = 'Tetap berubah' WHERE id = 'req-1'`); err != nil {
		t.Fatalf("mutasi: %v", err)
	}
	before := countRows(t, d, `SELECT COUNT(*) FROM project_snapshots WHERE project_id = ?`, p)
	denyCh := make(chan error, 1)
	go func() {
		_, rerr := svc.RestoreSnapshot(ctx, p, s1.ID)
		denyCh <- rerr
	}()
	decideNextV(t, perms, p, false, "tidak jadi")
	if rerr := <-denyCh; rerr == nil {
		t.Fatal("restore yang ditolak harus error")
	} else {
		requireCodeV(t, rerr, apperr.CodePermDenied)
	}
	if got := countRows(t, d, `SELECT COUNT(*) FROM project_snapshots WHERE project_id = ?`, p); got != before {
		t.Fatalf("restore ditolak membuat snapshot: %d → %d", before, got)
	}
	if err := d.QueryRowContext(ctx, `SELECT title FROM requirements WHERE id = 'req-1'`).Scan(&title); err != nil || title != "Tetap berubah" {
		t.Fatalf("data berubah padahal restore ditolak: %q", title)
	}
}

func TestRestoreRollbackOnFailureAndInvalidSnapshot(t *testing.T) {
	svc, perms, d, p := newVersionEnv(t)
	ctx := context.Background()
	good, err := svc.CreateSnapshot(ctx, p, "bagus")
	if err != nil {
		t.Fatalf("CreateSnapshot: %v", err)
	}
	// Mutasi kondisi saat ini agar rollback bisa diverifikasi.
	if _, err := d.ExecContext(ctx, `UPDATE requirements SET title = 'Kondisi sekarang' WHERE id = 'req-1'`); err != nil {
		t.Fatalf("update: %v", err)
	}
	now := db.NowUTC()

	// Buat snapshot rusak: duplikat id requirement → gagal di tengah transaksi restore.
	full, err := svc.GetSnapshot(ctx, p, good.ID)
	if err != nil {
		t.Fatalf("GetSnapshot: %v", err)
	}
	payload, err := decodeSnapshot(full.SnapshotJSON)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	reqs := payload.Tables["requirements"]
	if len(reqs) != 1 {
		t.Fatalf("requirements snapshot = %d", len(reqs))
	}
	dup := map[string]any{}
	for k, v := range reqs[0] {
		dup[k] = v
	}
	payload.Tables["requirements"] = append(reqs, dup)
	corruptJSON, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal corrupt: %v", err)
	}
	const corruptID = "snap-corrupt"
	if _, err := d.ExecContext(ctx, `
		INSERT INTO project_snapshots(id, project_id, note, author, app_version, hash, snapshot_json, created_at)
		VALUES (?, ?, 'rusak', 'user', 'test', ?, ?, ?)`,
		corruptID, p, hashSnapshot(corruptJSON), string(corruptJSON), now); err != nil {
		t.Fatalf("insert corrupt: %v", err)
	}
	type result struct {
		res RestoreResult
		err error
	}
	ch := make(chan result, 1)
	go func() {
		res, rerr := svc.RestoreSnapshot(ctx, p, corruptID)
		ch <- result{res, rerr}
	}()
	decideNextV(t, perms, p, true, "coba restore")
	out := <-ch
	if out.err == nil {
		t.Fatal("restore snapshot rusak harus gagal")
	}
	// Transaksi rollback: data kondisi sekarang tetap utuh (tidak terhapus).
	var title string
	if err := d.QueryRowContext(ctx, `SELECT title FROM requirements WHERE id = 'req-1'`).Scan(&title); err != nil || title != "Kondisi sekarang" {
		t.Fatalf("rollback gagal: title = %q, %v", title, err)
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM design_tokens WHERE project_id = ?`, p); n != 1 {
		t.Fatalf("tokens setelah rollback = %d, want 1", n)
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM ui_pages WHERE project_id = ?`, p); n != 1 {
		t.Fatalf("pages setelah rollback = %d, want 1", n)
	}

	// Snapshot dengan kolom tak dikenal ditolak sebelum approval diminta.
	badPayload := map[string]any{
		"version": 1, "projectId": p,
		"tables": map[string]any{
			"requirements": []any{map[string]any{
				"id": "req-x", "project_id": p, "kolom_asi": "x",
			}},
		},
	}
	badJSON, _ := json.Marshal(badPayload)
	const badID = "snap-badcol"
	if _, err := d.ExecContext(ctx, `
		INSERT INTO project_snapshots(id, project_id, note, author, app_version, hash, snapshot_json, created_at)
		VALUES (?, ?, 'bad', 'user', 'test', ?, ?, ?)`,
		badID, p, hashSnapshot(badJSON), string(badJSON), now); err != nil {
		t.Fatalf("insert bad: %v", err)
	}
	pendingBefore, _ := perms.PendingApprovals(ctx, p)
	if _, err := svc.RestoreSnapshot(ctx, p, badID); err == nil {
		t.Fatal("snapshot dengan kolom asing harus ditolak")
	} else {
		requireCodeV(t, err, apperr.CodeValInvalid)
	}
	pendingAfter, _ := perms.PendingApprovals(ctx, p)
	if len(pendingAfter) != len(pendingBefore) {
		t.Fatalf("snapshot invalid meminta approval: %d → %d", len(pendingBefore), len(pendingAfter))
	}
}
