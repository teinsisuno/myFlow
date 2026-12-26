package db_test

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"myflow/internal/db"
	"myflow/internal/db/dbtest"
)

func mustExec(t *testing.T, d *db.DB, query string, args ...any) sql.Result {
	t.Helper()
	res, err := d.ExecContext(context.Background(), query, args...)
	if err != nil {
		t.Fatalf("exec gagal: %v\nquery: %s", err, query)
	}
	return res
}

func countRows(t *testing.T, d *db.DB, query string, args ...any) int {
	t.Helper()
	var n int
	if err := d.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count gagal: %v\nquery: %s", err, query)
	}
	return n
}

func seedProject(t *testing.T, d *db.DB, name string) string {
	t.Helper()
	id := db.NewID()
	now := db.NowUTC()
	mustExec(t, d, `INSERT INTO projects(id, name, created_at, updated_at) VALUES (?, ?, ?, ?)`, id, name, now, now)
	return id
}

func seedPageAndNode(t *testing.T, d *db.DB, projectID string) (pageID, nodeID string) {
	t.Helper()
	now := db.NowUTC()
	pageID, nodeID = db.NewID(), db.NewID()
	mustExec(t, d, `INSERT INTO ui_pages(id, project_id, name, created_at, updated_at) VALUES (?, ?, 'Halaman', ?, ?)`,
		pageID, projectID, now, now)
	mustExec(t, d, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, created_at, updated_at) VALUES (?, ?, ?, 'page-btn-save-01', ?, ?)`,
		nodeID, projectID, pageID, now, now)
	return pageID, nodeID
}

func tableExists(t *testing.T, d *db.DB, name string) bool {
	t.Helper()
	return countRows(t, d, `SELECT COUNT(*) FROM sqlite_master WHERE type IN ('table','view') AND name = ?`, name) > 0
}

func TestSchemaContainsAllExpectedTables(t *testing.T) {
	d := dbtest.OpenTemp(t)
	expected := []string{
		// System/Auth
		"schema_migrations", "app_settings", "users", "user_sessions", "rate_limit_events",
		// Project
		"projects", "project_settings", "project_templates", "project_folders",
		// Requirements
		"project_ideas", "requirements", "user_stories", "acceptance_criteria",
		// Architecture
		"architecture_chats", "architecture_decisions", "architecture_modules", "architecture_diagrams",
		"architecture_documents", "architecture_document_versions", "architecture_document_messages",
		// Design System
		"design_tokens", "design_components", "component_versions",
		// UI/UX
		"ui_pages", "ui_nodes", "ui_node_relationships", "ui_interactions", "ui_states", "ui_versions",
		// Backend
		"api_endpoints", "backend_bindings", "database_schemas", "database_columns",
		"validation_rules", "response_schemas",
		// AI
		"ai_providers", "ai_models", "ai_agent_configs", "ai_sessions", "ai_messages",
		"ai_tasks", "ai_task_events", "ai_usage_records", "approvals", "context_packs",
		// Knowledge
		"knowledge_index", "knowledge_fts", "file_index",
		// Versioning
		"project_snapshots", "version_changes", "audit_logs",
		// Development
		"git_repositories", "git_branches", "git_commits", "debug_logs", "test_runs", "test_results",
		// Integration
		"mcp_servers", "mcp_permissions", "external_integrations",
		// Convert
		"project_conversions", "convert_steps", "source_pointers",
	}
	for _, name := range expected {
		if !tableExists(t, d, name) {
			t.Errorf("tabel %q tidak ditemukan", name)
		}
	}
}

func TestMigrationsRecorded(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()

	var count, minVer, maxVer int
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*), MIN(version), MAX(version) FROM schema_migrations`).Scan(&count, &minVer, &maxVer); err != nil {
		t.Fatalf("query schema_migrations: %v", err)
	}
	if minVer != 1 {
		t.Errorf("versi minimum = %d, want 1", minVer)
	}
	if maxVer != 17 {
		t.Errorf("versi maksimum = %d, want 17", maxVer)
	}
	if count != maxVer {
		t.Errorf("jumlah migrasi tercatat = %d, want %d (tanpa nomor kosong)", count, maxVer)
	}
	v, err := d.SchemaVersion(ctx)
	if err != nil || v != maxVer {
		t.Errorf("SchemaVersion = %d, %v; want %d", v, err, maxVer)
	}
	// Menjalankan ulang tidak menambah apa pun.
	applied, err := d.Migrate(ctx)
	if err != nil || applied != 0 {
		t.Errorf("Migrate ulang: applied=%d err=%v, want 0, nil", applied, err)
	}
}

func TestArchitectureDocumentSchemaObjects(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	now := db.NowUTC()

	columns := []struct{ table, column string }{
		{"architecture_decisions", "doc_key"},
		{"architecture_modules", "doc_key"},
		{"architecture_modules", "folder_path"},
		{"architecture_diagrams", "doc_key"},
	}
	for _, c := range columns {
		n := countRows(t, d,
			fmt.Sprintf(`SELECT COUNT(*) FROM pragma_table_info('%s') WHERE name = ?`, c.table), c.column)
		if n != 1 {
			t.Errorf("kolom %s.%s tidak ditemukan", c.table, c.column)
		}
	}

	pid := seedProject(t, d, "Dokumen")
	insertDoc := func(tab string) string {
		id := db.NewID()
		mustExec(t, d, `INSERT INTO architecture_documents(id, project_id, tab, version, status, content_json, created_at, updated_at)
			VALUES (?, ?, ?, 1, 'draft', '{}', ?, ?)`, id, pid, tab, now, now)
		return id
	}
	docID := insertDoc("decisions")
	insertDoc("structure")
	if _, err := d.ExecContext(ctx, `INSERT INTO architecture_documents(id, project_id, tab, version, status, content_json, created_at, updated_at)
		VALUES (?, ?, 'decisions', 1, 'draft', '{}', ?, ?)`, db.NewID(), pid, now, now); err == nil {
		t.Fatal("UNIQUE(project_id, tab) harus menolak tab ganda")
	}

	mustExec(t, d, `INSERT INTO architecture_document_versions(id, document_id, version, content_json, approved_at)
		VALUES (?, ?, 1, '{}', ?)`, db.NewID(), docID, now)
	mustExec(t, d, `INSERT INTO architecture_document_messages(id, document_id, role, content, meta_json, created_at)
		VALUES (?, ?, 'user', 'halo', '{}', ?)`, db.NewID(), docID, now)

	// Partial unique doc_key: duplikat non-kosong ditolak, banyak kosong boleh.
	mustExec(t, d, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, doc_key, created_at, updated_at)
		VALUES (?, ?, 'ADR-001', 'Satu', 'kunci-sama', ?, ?)`, db.NewID(), pid, now, now)
	if _, err := d.ExecContext(ctx, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, doc_key, created_at, updated_at)
		VALUES (?, ?, 'ADR-002', 'Dua', 'kunci-sama', ?, ?)`, db.NewID(), pid, now, now); err == nil {
		t.Fatal("unique partial doc_key harus menolak duplikat non-kosong")
	}
	mustExec(t, d, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, doc_key, created_at, updated_at)
		VALUES (?, ?, 'ADR-003', 'Tiga', '', ?, ?)`, db.NewID(), pid, now, now)
	mustExec(t, d, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, doc_key, created_at, updated_at)
		VALUES (?, ?, 'ADR-004', 'Empat', '', ?, ?)`, db.NewID(), pid, now, now)

	// Hapus proyek → dokumen, versi, dan pesan ikut cascade.
	mustExec(t, d, `DELETE FROM projects WHERE id = ?`, pid)
	for _, table := range []string{"architecture_documents", "architecture_document_versions", "architecture_document_messages"} {
		if n := countRows(t, d, `SELECT COUNT(*) FROM `+table); n != 0 {
			t.Errorf("%s tersisa %d setelah proyek dihapus", table, n)
		}
	}
}

func TestProjectPurgeCascadesChildren(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	now := db.NowUTC()
	projectID := seedProject(t, d, "Cascade")
	pageID, nodeID := seedPageAndNode(t, d, projectID)

	// Isi perwakilan seluruh domain yang memiliki project_id.
	mustExec(t, d, `INSERT INTO project_ideas(id, project_id, created_at, updated_at) VALUES (?, ?, ?, ?)`, db.NewID(), projectID, now, now)
	mustExec(t, d, `INSERT INTO requirements(id, project_id, title, kind, created_at, updated_at) VALUES (?, ?, 'R1', 'functional', ?, ?)`, db.NewID(), projectID, now, now)
	mustExec(t, d, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, created_at, updated_at) VALUES (?, ?, 'ADR-001', 'D1', ?, ?)`, db.NewID(), projectID, now, now)
	mustExec(t, d, `INSERT INTO design_tokens(id, project_id, category, token_key, value, created_at, updated_at) VALUES (?, ?, 'color', 'primary', '#fff', ?, ?)`, db.NewID(), projectID, now, now)
	compID := db.NewID()
	mustExec(t, d, `INSERT INTO design_components(id, project_id, component_key, name, category, created_at, updated_at) VALUES (?, ?, 'ds-button-primary-001', 'Primary', 'button', ?, ?)`, compID, projectID, now, now)
	mustExec(t, d, `INSERT INTO component_versions(id, project_id, component_id, version, snapshot_json, created_at) VALUES (?, ?, ?, 1, '{}', ?)`, db.NewID(), projectID, compID, now)
	mustExec(t, d, `INSERT INTO ui_states(id, project_id, node_id, state, created_at, updated_at) VALUES (?, ?, ?, 'hover', ?, ?)`, db.NewID(), projectID, nodeID, now, now)
	mustExec(t, d, `INSERT INTO ui_interactions(id, project_id, node_id, event, effect_type, created_at, updated_at) VALUES (?, ?, ?, 'click', 'submit', ?, ?)`, db.NewID(), projectID, nodeID, now, now)
	mustExec(t, d, `INSERT INTO ui_versions(id, project_id, page_id, version, html, created_at) VALUES (?, ?, ?, 1, '<div></div>', ?)`, db.NewID(), projectID, pageID, now)
	epID := db.NewID()
	mustExec(t, d, `INSERT INTO api_endpoints(id, project_id, method, route, created_at, updated_at) VALUES (?, ?, 'POST', '/api/v1/products', ?, ?)`, epID, projectID, now, now)
	bindID := db.NewID()
	mustExec(t, d, `INSERT INTO backend_bindings(id, project_id, node_id, endpoint_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, bindID, projectID, nodeID, epID, now, now)
	mustExec(t, d, `INSERT INTO validation_rules(id, project_id, binding_id, field, rule, created_at, updated_at) VALUES (?, ?, ?, 'name', 'required', ?, ?)`, db.NewID(), projectID, bindID, now, now)
	taskID := db.NewID()
	mustExec(t, d, `INSERT INTO ai_tasks(id, project_id, created_at, updated_at) VALUES (?, ?, ?, ?)`, taskID, projectID, now, now)
	mustExec(t, d, `INSERT INTO ai_task_events(id, project_id, task_id, seq, type, created_at) VALUES (?, ?, ?, 1, 'task.created', ?)`, db.NewID(), projectID, taskID, now)
	mustExec(t, d, `INSERT INTO approvals(id, project_id, task_id, action_type, action_hash, requested_at, expires_at) VALUES (?, ?, ?, 'fs.delete', 'hash', ?, ?)`, db.NewID(), projectID, taskID, now, now)
	mustExec(t, d, `INSERT INTO context_packs(id, project_id, context_hash, context_json, created_at) VALUES (?, ?, 'h', '{}', ?)`, db.NewID(), projectID, now)
	mustExec(t, d, `INSERT INTO knowledge_index(id, project_id, entity_type, entity_id, title, body, updated_at) VALUES (?, ?, 'decision', 'd1', 'T', 'B', ?)`, db.NewID(), projectID, now)
	mustExec(t, d, `INSERT INTO file_index(id, project_id, rel_path, sha256, indexed_at) VALUES (?, ?, 'src/main.ts', 'abc', ?)`, db.NewID(), projectID, now)
	mustExec(t, d, `INSERT INTO project_snapshots(id, project_id, created_at) VALUES (?, ?, ?)`, db.NewID(), projectID, now)
	mustExec(t, d, `INSERT INTO debug_logs(id, project_id, page_id, node_key, message, created_at, updated_at) VALUES (?, ?, ?, 'page-btn-save-01', 'err', ?, ?)`, db.NewID(), projectID, pageID, now, now)
	runID := db.NewID()
	mustExec(t, d, `INSERT INTO test_runs(id, project_id, started_at) VALUES (?, ?, ?)`, runID, projectID, now)
	mustExec(t, d, `INSERT INTO test_results(id, project_id, run_id, name) VALUES (?, ?, ?, 'case')`, db.NewID(), projectID, runID)
	auditID := db.NewID()
	mustExec(t, d, `INSERT INTO audit_logs(id, project_id, action, created_at) VALUES (?, ?, 'project.create', ?)`, auditID, projectID, now)

	// Purge proyek.
	if _, err := d.ExecContext(ctx, `DELETE FROM projects WHERE id = ?`, projectID); err != nil {
		t.Fatalf("purge project: %v", err)
	}

	checks := []string{
		"project_ideas", "requirements", "architecture_decisions", "design_tokens",
		"design_components", "component_versions", "ui_pages", "ui_nodes", "ui_states",
		"ui_interactions", "ui_versions", "api_endpoints", "backend_bindings", "validation_rules",
		"ai_tasks", "ai_task_events", "approvals", "context_packs", "knowledge_index",
		"file_index", "project_snapshots", "debug_logs", "test_runs", "test_results",
	}
	for _, table := range checks {
		if n := countRows(t, d, `SELECT COUNT(*) FROM `+table+` WHERE project_id = ?`, projectID); n != 0 {
			t.Errorf("tabel %s masih memiliki %d baris setelah project dihapus", table, n)
		}
	}
	// FTS ikut kosong.
	if n := countRows(t, d, `SELECT COUNT(*) FROM knowledge_fts WHERE knowledge_fts MATCH 'T'`); n != 0 {
		t.Errorf("knowledge_fts masih memiliki %d baris setelah cascade", n)
	}
	// Audit log dipertahankan dengan project_id NULL.
	var auditProject sql.NullString
	if err := d.QueryRowContext(ctx, `SELECT project_id FROM audit_logs WHERE id = ?`, auditID).Scan(&auditProject); err != nil {
		t.Fatalf("audit log hilang setelah purge: %v", err)
	}
	if auditProject.Valid {
		t.Errorf("audit_logs.project_id harus NULL setelah purge, dapat %q", auditProject.String)
	}
}

func TestUserDeleteKeepsProjectAndDropsSessions(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	now := db.NowUTC()
	userID := db.NewID()
	mustExec(t, d, `INSERT INTO users(id, username, password_hash, created_at, updated_at) VALUES (?, 'tengku', 'h', ?, ?)`, userID, now, now)
	sessionID := db.NewID()
	mustExec(t, d, `INSERT INTO user_sessions(id, user_id, token_hash, created_at, expires_at, last_seen_at) VALUES (?, ?, 'th', ?, ?, ?)`, sessionID, userID, now, now, now)
	projectID := db.NewID()
	mustExec(t, d, `INSERT INTO projects(id, user_id, name, created_at, updated_at) VALUES (?, ?, 'P', ?, ?)`, projectID, userID, now, now)

	mustExec(t, d, `DELETE FROM users WHERE id = ?`, userID)

	if n := countRows(t, d, `SELECT COUNT(*) FROM user_sessions WHERE id = ?`, sessionID); n != 0 {
		t.Error("user_sessions harus ter-cascade")
	}
	var owner sql.NullString
	if err := d.QueryRowContext(ctx, `SELECT user_id FROM projects WHERE id = ?`, projectID).Scan(&owner); err != nil {
		t.Fatalf("project ikut terhapus: %v", err)
	}
	if owner.Valid {
		t.Errorf("projects.user_id harus NULL, dapat %q", owner.String)
	}
}

func TestProjectSoftDeleteKeepsRowAndChildren(t *testing.T) {
	d := dbtest.OpenTemp(t)
	projectID := seedProject(t, d, "Arsip")
	seedPageAndNode(t, d, projectID)

	mustExec(t, d, `UPDATE projects SET deleted_at = ?, status = 'archived' WHERE id = ?`, db.NowUTC(), projectID)

	if n := countRows(t, d, `SELECT COUNT(*) FROM projects WHERE id = ? AND deleted_at IS NOT NULL`, projectID); n != 1 {
		t.Error("soft delete harus mempertahankan baris proyek")
	}
	if n := countRows(t, d, `SELECT COUNT(*) FROM ui_nodes WHERE project_id = ?`, projectID); n != 1 {
		t.Error("anak proyek harus tetap ada selama soft delete")
	}
}

func TestStatusCheckConstraintsRejectInvalidValues(t *testing.T) {
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	projectID := seedProject(t, d, "Check")

	cases := []struct {
		name  string
		query string
		args  []any
	}{
		{
			name:  "architecture_decisions status",
			query: `INSERT INTO architecture_decisions(id, project_id, decision_code, title, status, created_at, updated_at) VALUES (?, ?, 'ADR-001', 'x', 'unknown', ?, ?)`,
			args:  []any{db.NewID(), projectID, now, now},
		},
		{
			name:  "requirements status",
			query: `INSERT INTO requirements(id, project_id, title, kind, status, created_at, updated_at) VALUES (?, ?, 'x', 'functional', 'resmi', ?, ?)`,
			args:  []any{db.NewID(), projectID, now, now},
		},
		{
			name:  "requirements kind",
			query: `INSERT INTO requirements(id, project_id, title, kind, created_at, updated_at) VALUES (?, ?, 'x', 'lainnya', ?, ?)`,
			args:  []any{db.NewID(), projectID, now, now},
		},
		{
			name:  "ai_tasks status",
			query: `INSERT INTO ai_tasks(id, project_id, status, created_at, updated_at) VALUES (?, ?, 'done', ?, ?)`,
			args:  []any{db.NewID(), projectID, now, now},
		},
		{
			name:  "approvals status",
			query: `INSERT INTO approvals(id, project_id, action_type, action_hash, status, requested_at, expires_at) VALUES (?, ?, 'a', 'h', 'maybe', ?, ?)`,
			args:  []any{db.NewID(), projectID, now, now},
		},
		{
			name:  "debug_logs severity",
			query: `INSERT INTO debug_logs(id, project_id, severity, message, created_at, updated_at) VALUES (?, ?, 'fatal', 'x', ?, ?)`,
			args:  []any{db.NewID(), projectID, now, now},
		},
		{
			name:  "design_tokens category",
			query: `INSERT INTO design_tokens(id, project_id, category, token_key, value, created_at, updated_at) VALUES (?, ?, 'warna', 'k', 'v', ?, ?)`,
			args:  []any{db.NewID(), projectID, now, now},
		},
	}
	for _, tc := range cases {
		if _, err := d.ExecContext(context.Background(), tc.query, tc.args...); err == nil {
			t.Errorf("%s: nilai invalid seharusnya ditolak CHECK constraint", tc.name)
		}
	}
}

func TestUniqueConstraintsPerProject(t *testing.T) {
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	p1 := seedProject(t, d, "P1")
	p2 := seedProject(t, d, "P2")
	page1, _ := seedPageAndNode(t, d, p1)

	// node_key unik per proyek, sama di proyek lain boleh.
	if _, err := d.ExecContext(context.Background(),
		`INSERT INTO ui_nodes(id, project_id, page_id, node_key, created_at, updated_at) VALUES (?, ?, ?, 'page-btn-save-01', ?, ?)`,
		db.NewID(), p1, page1, now, now); err == nil {
		t.Error("node_key duplikat dalam proyek yang sama harus ditolak")
	}
	page2, _ := seedPageAndNode(t, d, p2)
	if page2 == "" {
		t.Fatal("seed halaman proyek kedua gagal")
	}

	// decision_code unik per proyek.
	mustExec(t, d, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, created_at, updated_at) VALUES (?, ?, 'ADR-001', 'A', ?, ?)`, db.NewID(), p1, now, now)
	if _, err := d.ExecContext(context.Background(),
		`INSERT INTO architecture_decisions(id, project_id, decision_code, title, created_at, updated_at) VALUES (?, ?, 'ADR-001', 'B', ?, ?)`,
		db.NewID(), p1, now, now); err == nil {
		t.Error("decision_code duplikat dalam proyek yang sama harus ditolak")
	}
	mustExec(t, d, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, created_at, updated_at) VALUES (?, ?, 'ADR-001', 'A', ?, ?)`, db.NewID(), p2, now, now)

	// token_key unik per proyek.
	mustExec(t, d, `INSERT INTO design_tokens(id, project_id, category, token_key, value, created_at, updated_at) VALUES (?, ?, 'color', 'primary', '#111', ?, ?)`, db.NewID(), p1, now, now)
	if _, err := d.ExecContext(context.Background(),
		`INSERT INTO design_tokens(id, project_id, category, token_key, value, created_at, updated_at) VALUES (?, ?, 'color', 'primary', '#222', ?, ?)`,
		db.NewID(), p1, now, now); err == nil {
		t.Error("token_key duplikat dalam proyek yang sama harus ditolak")
	}

	// ui_states unik per (node, state).
	_, node1 := seedPageAndNodeExtra(t, d, p1)
	mustExec(t, d, `INSERT INTO ui_states(id, project_id, node_id, state, created_at, updated_at) VALUES (?, ?, ?, 'hover', ?, ?)`, db.NewID(), p1, node1, now, now)
	if _, err := d.ExecContext(context.Background(),
		`INSERT INTO ui_states(id, project_id, node_id, state, created_at, updated_at) VALUES (?, ?, ?, 'hover', ?, ?)`,
		db.NewID(), p1, node1, now, now); err == nil {
		t.Error("state duplikat untuk node yang sama harus ditolak")
	}
	if _, err := d.ExecContext(context.Background(),
		`INSERT INTO ui_states(id, project_id, node_id, state, created_at, updated_at) VALUES (?, ?, ?, 'terbang', ?, ?)`,
		db.NewID(), p1, node1, now, now); err == nil {
		t.Error("state tidak dikenal harus ditolak CHECK constraint")
	}

	// project_ideas satu per proyek.
	mustExec(t, d, `INSERT INTO project_ideas(id, project_id, created_at, updated_at) VALUES (?, ?, ?, ?)`, db.NewID(), p1, now, now)
	if _, err := d.ExecContext(context.Background(),
		`INSERT INTO project_ideas(id, project_id, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		db.NewID(), p1, now, now); err == nil {
		t.Error("dua project_ideas untuk proyek yang sama harus ditolak")
	}
}

// seedPageAndNodeExtra membuat halaman + node unik dengan key berbeda.
func seedPageAndNodeExtra(t *testing.T, d *db.DB, projectID string) (pageID, nodeID string) {
	t.Helper()
	now := db.NowUTC()
	pageID, nodeID = db.NewID(), db.NewID()
	mustExec(t, d, `INSERT INTO ui_pages(id, project_id, name, created_at, updated_at) VALUES (?, ?, 'Ekstra', ?, ?)`, pageID, projectID, now, now)
	mustExec(t, d, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		nodeID, projectID, pageID, "extra-node-"+nodeID[:8], now, now)
	return pageID, nodeID
}

func TestBattlePageRoutePartialUnique(t *testing.T) {
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	p := seedProject(t, d, "Routes")

	// Dua halaman dengan route kosong (draft) diperbolehkan.
	mustExec(t, d, `INSERT INTO ui_pages(id, project_id, name, route, created_at, updated_at) VALUES (?, ?, 'Draft 1', '', ?, ?)`, db.NewID(), p, now, now)
	mustExec(t, d, `INSERT INTO ui_pages(id, project_id, name, route, created_at, updated_at) VALUES (?, ?, 'Draft 2', '', ?, ?)`, db.NewID(), p, now, now)
	// Route non-kosong harus unik.
	mustExec(t, d, `INSERT INTO ui_pages(id, project_id, name, route, created_at, updated_at) VALUES (?, ?, 'Produk', '/products', ?, ?)`, db.NewID(), p, now, now)
	if _, err := d.ExecContext(context.Background(),
		`INSERT INTO ui_pages(id, project_id, name, route, created_at, updated_at) VALUES (?, ?, 'Produk 2', '/products', ?, ?)`,
		db.NewID(), p, now, now); err == nil {
		t.Error("route duplikat non-kosong dalam proyek sama harus ditolak")
	}
}

func TestProjectFolderOnlyOneActive(t *testing.T) {
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	p := seedProject(t, d, "Folder")

	mustExec(t, d, `INSERT INTO project_folders(id, project_id, path, kind, is_active, created_at, updated_at) VALUES (?, ?, 'G:\\a', 'created', 1, ?, ?)`, db.NewID(), p, now, now)
	if _, err := d.ExecContext(context.Background(),
		`INSERT INTO project_folders(id, project_id, path, kind, is_active, created_at, updated_at) VALUES (?, ?, 'G:\\b', 'connected', 1, ?, ?)`,
		db.NewID(), p, now, now); err == nil {
		t.Error("dua folder aktif untuk satu proyek harus ditolak")
	}
	// Non-aktif boleh banyak.
	mustExec(t, d, `INSERT INTO project_folders(id, project_id, path, kind, is_active, created_at, updated_at) VALUES (?, ?, 'G:\\old1', 'connected', 0, ?, ?)`, db.NewID(), p, now, now)
	mustExec(t, d, `INSERT INTO project_folders(id, project_id, path, kind, is_active, created_at, updated_at) VALUES (?, ?, 'G:\\old2', 'connected', 0, ?, ?)`, db.NewID(), p, now, now)
}

func TestDeleteNodeCascadesBindingsAndClearsParentOfChildren(t *testing.T) {
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	p := seedProject(t, d, "Nodes")
	pageID, parentID := seedPageAndNode(t, d, p)
	childID := db.NewID()
	mustExec(t, d, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, parent_id, created_at, updated_at) VALUES (?, ?, ?, 'child-node-01', ?, ?, ?)`,
		childID, p, pageID, parentID, now, now)
	epID := db.NewID()
	mustExec(t, d, `INSERT INTO api_endpoints(id, project_id, method, route, created_at, updated_at) VALUES (?, ?, 'GET', '/x', ?, ?)`, epID, p, now, now)
	bindID := db.NewID()
	mustExec(t, d, `INSERT INTO backend_bindings(id, project_id, node_id, endpoint_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`, bindID, p, parentID, epID, now, now)

	mustExec(t, d, `DELETE FROM ui_nodes WHERE id = ?`, parentID)

	if n := countRows(t, d, `SELECT COUNT(*) FROM backend_bindings WHERE id = ?`, bindID); n != 0 {
		t.Error("binding harus ter-cascade saat node dihapus")
	}
	var parent sql.NullString
	if err := d.QueryRowContext(context.Background(), `SELECT parent_id FROM ui_nodes WHERE id = ?`, childID).Scan(&parent); err != nil {
		t.Fatalf("child node ikut terhapus: %v", err)
	}
	if parent.Valid {
		t.Errorf("parent_id child harus NULL setelah parent dihapus, dapat %q", parent.String)
	}
}

func TestKnowledgeFTSSyncsOnInsertUpdateDelete(t *testing.T) {
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	p := seedProject(t, d, "FTS")
	kid := db.NewID()

	mustExec(t, d, `INSERT INTO knowledge_index(id, project_id, entity_type, entity_id, title, body, updated_at) VALUES (?, ?, 'requirement', 'r1', 'Faktur', 'sistem membuat faktur otomatis', ?)`, kid, p, now)

	search := func(term string) int {
		return countRows(t, d, `SELECT COUNT(*) FROM knowledge_fts f JOIN knowledge_index k ON k.rowid = f.rowid WHERE knowledge_fts MATCH ? AND k.project_id = ?`, term, p)
	}
	if n := search("faktur"); n != 1 {
		t.Fatalf("MATCH 'faktur' = %d, want 1", n)
	}

	// Update: istilah lama hilang, istilah baru ditemukan.
	mustExec(t, d, `UPDATE knowledge_index SET title = 'Nota', body = 'sistem mencetak nota penjualan' WHERE id = ?`, kid)
	if n := search("faktur"); n != 0 {
		t.Errorf("MATCH 'faktur' setelah update = %d, want 0", n)
	}
	if n := search("nota"); n != 1 {
		t.Errorf("MATCH 'nota' setelah update = %d, want 1", n)
	}

	// Delete: tidak ditemukan lagi.
	mustExec(t, d, `DELETE FROM knowledge_index WHERE id = ?`, kid)
	if n := search("nota"); n != 0 {
		t.Errorf("MATCH 'nota' setelah delete = %d, want 0", n)
	}
}

func TestUsersUsernameCaseInsensitiveUnique(t *testing.T) {
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	mustExec(t, d, `INSERT INTO users(id, username, password_hash, created_at, updated_at) VALUES (?, 'Tengku', 'h', ?, ?)`, db.NewID(), now, now)
	_, err := d.ExecContext(context.Background(), `INSERT INTO users(id, username, password_hash, created_at, updated_at) VALUES (?, 'tengku', 'h', ?, ?)`, db.NewID(), now, now)
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "unique") {
		t.Fatalf("username beda kapitalisasi harus ditolak unique, dapat: %v", err)
	}
}

func TestRateLimitEventsInsert(t *testing.T) {
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	mustExec(t, d, `INSERT INTO rate_limit_events(id, username, event_type, created_at) VALUES (?, 'tengku', 'login_failed', ?)`, db.NewID(), now)
	if n := countRows(t, d, `SELECT COUNT(*) FROM rate_limit_events WHERE username = 'tengku'`); n != 1 {
		t.Fatalf("rate_limit_events count = %d", n)
	}
	if _, err := d.ExecContext(context.Background(), `INSERT INTO rate_limit_events(id, username, event_type, created_at) VALUES (?, 'tengku', 'bogus', ?)`, db.NewID(), now); err == nil {
		t.Error("event_type tidak dikenal harus ditolak CHECK")
	}
}

func TestConvertSchemaObjects(t *testing.T) {
	d := dbtest.OpenTemp(t)
	ctx := context.Background()
	now := db.NowUTC()
	pid := seedProject(t, d, "Convert")

	convID := db.NewID()
	mustExec(t, d, `INSERT INTO project_conversions(id, project_id, source_kind, status, started_at, created_at, updated_at)
		VALUES (?, ?, 'copy', 'preparing', ?, ?, ?)`, convID, pid, now, now, now)
	if _, err := d.ExecContext(ctx, `INSERT INTO project_conversions(id, project_id, source_kind, status, started_at, created_at, updated_at)
		VALUES (?, ?, 'magic', 'preparing', ?, ?, ?)`, db.NewID(), pid, now, now, now); err == nil {
		t.Error("source_kind tidak dikenal harus ditolak CHECK")
	}
	if _, err := d.ExecContext(ctx, `INSERT INTO project_conversions(id, project_id, source_kind, status, started_at, created_at, updated_at)
		VALUES (?, ?, 'clone', 'aneh', ?, ?, ?)`, db.NewID(), pid, now, now, now); err == nil {
		t.Error("status tidak dikenal harus ditolak CHECK")
	}

	steps := []string{"workspace", "stack", "idea", "arch_decisions", "arch_structure", "arch_db", "design", "uiux", "backend"}
	for i, s := range steps {
		mustExec(t, d, `INSERT INTO convert_steps(id, conversion_id, project_id, step, position, status)
			VALUES (?, ?, ?, ?, ?, 'pending')`, db.NewID(), convID, pid, s, i)
	}
	if _, err := d.ExecContext(ctx, `INSERT INTO convert_steps(id, conversion_id, project_id, step, position, status)
		VALUES (?, ?, ?, 'idea', 2, 'pending')`, db.NewID(), convID, pid); err == nil {
		t.Error("UNIQUE(conversion_id, step) harus menolak langkah ganda")
	}
	if _, err := d.ExecContext(ctx, `INSERT INTO convert_steps(id, conversion_id, project_id, step, position, status)
		VALUES (?, ?, ?, 'bogus', 9, 'pending')`, db.NewID(), convID, pid); err == nil {
		t.Error("step tidak dikenal harus ditolak CHECK")
	}

	ptrID := db.NewID()
	mustExec(t, d, `INSERT INTO source_pointers(id, project_id, conversion_id, module, entity_type, entity_id, rel_path, line_start, line_end, symbol, note, created_at)
		VALUES (?, ?, ?, 'idea', 'project_idea', 'idea-1', 'src/main.ts', 3, 9, 'main', 'titik masuk', ?)`,
		ptrID, pid, convID, now)
	if _, err := d.ExecContext(ctx, `INSERT INTO source_pointers(id, project_id, conversion_id, module, entity_type, entity_id, rel_path, line_start, symbol, created_at)
		VALUES (?, ?, ?, 'idea', 'project_idea', 'idea-1', 'src/main.ts', 3, 'main', ?)`, db.NewID(), pid, convID, now); err == nil {
		t.Error("pointer ganda pada kunci unik yang sama harus ditolak")
	}
	if _, err := d.ExecContext(ctx, `INSERT INTO source_pointers(id, project_id, conversion_id, module, entity_type, entity_id, rel_path, created_at)
		VALUES (?, ?, ?, 'lain', 'x', 'y', 'a.ts', ?)`, db.NewID(), pid, convID, now); err == nil {
		t.Error("module di luar daftar harus ditolak CHECK")
	}
	if _, err := d.ExecContext(ctx, `INSERT INTO source_pointers(id, project_id, conversion_id, module, entity_type, entity_id, rel_path, line_start, created_at)
		VALUES (?, ?, ?, 'idea', 'project_idea', 'idea-2', 'a.ts', -1, ?)`, db.NewID(), pid, convID, now); err == nil {
		t.Error("line_start negatif harus ditolak CHECK")
	}

	// Hapus proyek → seluruh baris convert ikut terhapus (cascade).
	mustExec(t, d, `DELETE FROM projects WHERE id = ?`, pid)
	for _, table := range []string{"project_conversions", "convert_steps", "source_pointers"} {
		if n := countRows(t, d, `SELECT COUNT(*) FROM `+table); n != 0 {
			t.Errorf("%s masih %d baris setelah proyek dihapus", table, n)
		}
	}
}

func TestMcpPermissionsScopesAndCascade(t *testing.T) {
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	p := seedProject(t, d, "MCP")
	srvID := db.NewID()
	mustExec(t, d, `INSERT INTO mcp_servers(id, name, created_at, updated_at) VALUES (?, 'local', ?, ?)`, srvID, now, now)
	mustExec(t, d, `INSERT INTO mcp_permissions(id, server_id, token_hash, scopes, project_id, created_at) VALUES (?, ?, 'hash-1', 'read', ?, ?)`, db.NewID(), srvID, p, now)
	// PRD §10.1: izin read dan write terpisah → token write-only harus valid.
	mustExec(t, d, `INSERT INTO mcp_permissions(id, server_id, token_hash, scopes, created_at) VALUES (?, ?, 'hash-write', 'write', ?)`, db.NewID(), srvID, now)
	mustExec(t, d, `INSERT INTO mcp_permissions(id, server_id, token_hash, scopes, created_at) VALUES (?, ?, 'hash-rw', 'read_write', ?)`, db.NewID(), srvID, now)
	if _, err := d.ExecContext(context.Background(), `INSERT INTO mcp_permissions(id, server_id, token_hash, scopes, created_at) VALUES (?, ?, 'hash-2', 'admin', ?)`, db.NewID(), srvID, now); err == nil {
		t.Error("scope tidak dikenal harus ditolak CHECK")
	}
	mustExec(t, d, `DELETE FROM mcp_servers WHERE id = ?`, srvID)
	if n := countRows(t, d, `SELECT COUNT(*) FROM mcp_permissions WHERE server_id = ?`, srvID); n != 0 {
		t.Error("mcp_permissions harus ter-cascade")
	}
}
