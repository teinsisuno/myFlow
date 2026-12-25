package exportx

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	aicontext "myflow/internal/ai/context"
	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/knowledge"
)

const (
	testSecretAPIKey = "sk-SECRET-xyz-123"
	testSecretToken  = "SECRET-TOKEN-xyz"
)

type stubCompiler struct{ called int }

func (s *stubCompiler) Compile(_ context.Context, req aicontext.CompileRequest) (*aicontext.Context, error) {
	s.called++
	return &aicontext.Context{
		ContextVersion: "1.0",
		ContextHash:    "sha256:abc123",
		Language:       "id",
		Project:        aicontext.ProjectRef{ID: req.ProjectID, Name: "Proyek Test"},
		DesignSystem:   &aicontext.DesignSystem{Tokens: []aicontext.TokenRef{{ID: "tok-1", Category: "color", Key: "color-primary", Value: "#3B82F6"}}},
		Unknowns:       []string{},
		Budget:         aicontext.Budget{MaxTokens: 16000, UsedTokens: 120, Packs: 1},
	}, nil
}

type stubIndexer struct{ calls []string }

func (s *stubIndexer) ReindexProject(_ context.Context, projectID string) (knowledge.ReindexResult, error) {
	s.calls = append(s.calls, projectID)
	return knowledge.ReindexResult{}, nil
}

type testEnv struct {
	t     *testing.T
	db    *db.DB
	svc   *Service
	comp  *stubCompiler
	index *stubIndexer
	now   time.Time
}

func newEnv(t *testing.T) *testEnv {
	t.Helper()
	root := filepath.Join(t.TempDir(), "MyFlow")
	if err := os.MkdirAll(filepath.Join(root, "data"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	d, err := db.Open(filepath.Join(root, "data", "myflow.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	if _, err := d.Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	env := &testEnv{t: t, db: d, comp: &stubCompiler{}, index: &stubIndexer{}, now: time.Date(2026, 12, 25, 12, 30, 0, 0, time.UTC)}
	env.svc = New(Deps{
		DB: d, Compiler: env.comp, Indexer: env.index, AppVersion: "1.2.3",
		Now: func() time.Time { return env.now },
	})
	return env
}

func (e *testEnv) exec(query string, args ...any) {
	e.t.Helper()
	if _, err := e.db.ExecContext(context.Background(), query, args...); err != nil {
		e.t.Fatalf("exec: %v\n%s", err, query)
	}
}

func seedProject(e *testEnv, projectID string) {
	now := "2026-12-25T00:00:00Z"
	e.exec(`INSERT INTO project_templates(id, template_key, name, description, kind, content_json, created_at, updated_at)
		VALUES ('tpl-web', 'web-app', 'Web App', 'Template web', 'builtin', '{}', ?, ?)`, now, now)
	e.exec(`INSERT INTO projects(id, name, description, status, template_id, created_at, updated_at)
		VALUES (?, 'Proyek Test', 'Deskripsi proyek', 'active', 'tpl-web', ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO project_settings(id, project_id, key, value_json, updated_at) VALUES ('ps-1', ?, 'initial_stack', '"Go + Vue"', ?)`, projectID, now)
	e.exec(`INSERT INTO project_settings(id, project_id, key, value_json, updated_at) VALUES ('ps-2', ?, 'design_tokens_seeded', '"1"', ?)`, projectID, now)
	e.exec(`INSERT INTO project_settings(id, project_id, key, value_json, updated_at) VALUES ('ps-3', ?, 'localapi.tokens', ?, ?)`, projectID, `"`+testSecretToken+`"`, now)

	// Provider dengan API key (tidak boleh ikut export).
	e.exec(`INSERT INTO ai_providers(id, kind, name, base_url, api_key_enc, has_key, extra_json, health_json, created_at, updated_at)
		VALUES ('prov-secret', 'openai', 'Provider Rahasia', 'https://api.example.com', ?, 1, '{}', '{}', ?, ?)`, []byte(testSecretAPIKey), now, now)

	e.exec(`INSERT INTO project_ideas(id, project_id, what_to_build, problem, solution, expected_outcome, created_at, updated_at)
		VALUES ('idea-1', ?, 'Aplikasi kasir', 'Pencatatan manual', 'POS web', 'Laporan real-time', ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO requirements(id, project_id, title, description, kind, status, source, version, created_at, updated_at)
		VALUES ('req-1', ?, 'Kelola produk <script>alert(1)</script>', 'CRUD produk', 'functional', 'approved', 'user', 2, ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO user_stories(id, project_id, requirement_id, title, as_a, i_want, so_that, priority, status, source, version, created_at, updated_at)
		VALUES ('story-1', ?, 'req-1', 'Tambah produk', 'admin', 'menambah produk', 'produk tercatat', 'high', 'draft', 'user', 1, ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO acceptance_criteria(id, project_id, requirement_id, story_id, given_text, when_text, then_text, status, source, version, created_at, updated_at)
		VALUES ('ac-1', ?, 'req-1', 'story-1', 'admin login', 'menyimpan produk', 'produk tampil di daftar', 'draft', 'user', 1, ?, ?)`, projectID, now, now)

	e.exec(`INSERT INTO architecture_decisions(id, project_id, decision_code, title, description, rationale, alternatives_json, status, version, created_at, updated_at)
		VALUES ('dec-1', ?, 'ADR-001', 'Gunakan SQLite', 'Database lokal', 'Sederhana', '["PostgreSQL"]', 'locked', 2, ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO architecture_modules(id, project_id, name, description, responsibility, depends_on_json, created_at, updated_at)
		VALUES ('mod-1', ?, 'auth', 'Modul autentikasi', 'Login & sesi', '[]', ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO architecture_diagrams(id, project_id, title, kind, source, created_at, updated_at)
		VALUES ('diag-1', ?, 'Alur login', 'mermaid', 'graph TD; A-->B;', ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO architecture_chats(id, project_id, session_id, role, content, meta_json, created_at)
		VALUES ('chat-1', ?, '', 'user', 'Diskusi arsitektur', '{}', ?)`, projectID, now)

	e.exec(`INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
		VALUES ('tok-1', ?, 'color', 'color-primary', '#3B82F6', 'Primer', ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO design_components(id, project_id, component_key, name, category, description, html_template, css, tailwind_classes, spec_json, version, created_at, updated_at)
		VALUES ('comp-1', ?, 'ds-button-primary-001', 'Tombol Primer', 'button', 'Tombol utama', '<button>OK</button>', '.btn{}', '', '{}', 1, ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO component_versions(id, project_id, component_id, version, snapshot_json, note, author, created_at)
		VALUES ('cv-1', ?, 'comp-1', 1, '{"name":"Tombol Primer"}', 'awal', 'user', ?)`, projectID, now)

	e.exec(`INSERT INTO ui_pages(id, project_id, name, route, description, layout_json, ux_flow_json, responsive_rules_json, html, version, created_at, updated_at)
		VALUES ('page-1', ?, 'Daftar Produk', '/products', 'Halaman produk', '{}', '[]', '{}', '<div data-myflow-id="product-list"></div>', 2, ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO ui_pages(id, project_id, name, route, description, layout_json, ux_flow_json, responsive_rules_json, html, version, created_at, updated_at)
		VALUES ('page-2', ?, 'Draft', '', 'Halaman draft', '{}', '[]', '{}', '', 1, ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO ui_nodes(id, project_id, page_id, node_key, tag, label, parent_id, classes, tailwind_classes, position_json, spec_json, created_at, updated_at)
		VALUES ('node-1', ?, 'page-1', 'product-list', 'div', 'Daftar', NULL, '', '', '{}', '{}', ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO ui_nodes(id, project_id, page_id, node_key, tag, label, parent_id, classes, tailwind_classes, position_json, spec_json, created_at, updated_at)
		VALUES ('node-2', ?, 'page-1', 'product-card', 'article', 'Kartu', 'node-1', '', '', '{}', '{}', ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO ui_node_relationships(id, project_id, from_node_id, to_node_id, relation, created_at)
		VALUES ('rel-1', ?, 'node-1', 'node-2', 'parent_child', ?)`, projectID, now)
	e.exec(`INSERT INTO ui_states(id, project_id, node_id, state, spec_json, created_at, updated_at)
		VALUES ('state-1', ?, 'node-1', 'hover', '{"color":"blue"}', ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO ui_interactions(id, project_id, node_id, event, effect_type, target, spec_json, created_at, updated_at)
		VALUES ('int-1', ?, 'node-1', 'click', 'navigate', '/products/new', '{}', ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO ui_versions(id, project_id, page_id, version, html, nodes_json, note, author, created_at)
		VALUES ('uv-1', ?, 'page-1', 1, '<div></div>', '[]', 'awal', 'user', ?)`, projectID, now)

	e.exec(`INSERT INTO api_endpoints(id, project_id, method, route, summary, description, auth_rules_json, status, version, created_at, updated_at)
		VALUES ('ep-1', ?, 'POST', '/api/v1/products', 'Buat produk', 'Endpoint buat produk', '{}', 'draft', 1, ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO api_endpoints(id, project_id, method, route, summary, description, auth_rules_json, status, version, created_at, updated_at)
		VALUES ('ep-2', ?, 'GET', '/api/v1/products/:id', 'Detail produk', '', '{}', 'draft', 1, ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO database_schemas(id, project_id, table_name, description, created_at, updated_at)
		VALUES ('schema-1', ?, 'products', 'Tabel produk', ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO database_columns(id, project_id, schema_id, column_name, data_type, nullable, is_locked, notes, position, created_at, updated_at)
		VALUES ('col-1', ?, 'schema-1', 'id', 'TEXT', 0, 1, 'primary key', 0, ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO database_columns(id, project_id, schema_id, column_name, data_type, nullable, is_locked, notes, position, created_at, updated_at)
		VALUES ('col-2', ?, 'schema-1', 'name', 'VARCHAR(120)', 0, 0, 'nama produk', 1, ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO backend_bindings(id, project_id, node_id, endpoint_id, request_schema_json, response_schema_json, db_mapping_json, validation_json, error_handling_json, status, version, created_at, updated_at)
		VALUES ('bind-1', ?, 'node-1', 'ep-1', '{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}', '{"type":"object","properties":{"id":{"type":"string"}}}', '{}', '[]', '{}', 'draft', 1, ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO validation_rules(id, project_id, binding_id, endpoint_id, field, rule, value, message, created_at, updated_at)
		VALUES ('vr-1', ?, 'bind-1', NULL, 'name', 'required', '', 'Nama wajib', ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO response_schemas(id, project_id, endpoint_id, binding_id, name, schema_json, created_at, updated_at)
		VALUES ('rs-1', ?, 'ep-1', 'bind-1', 'ProductResponse', '{"type":"object"}', ?, ?)`, projectID, now, now)

	e.exec(`INSERT INTO ai_agent_configs(id, project_id, engine, permission_level, config_json, created_at, updated_at)
		VALUES ('agent-1', ?, 'native', 2, '{"maxIterations":10}', ?, ?)`, projectID, now, now)
	e.exec(`INSERT INTO knowledge_index(id, project_id, entity_type, entity_id, title, body, updated_at)
		VALUES ('ki-1', ?, 'requirement', 'req-1', 'Kelola produk', 'CRUD produk', ?)`, projectID, now)
}

func (e *testEnv) build(projectID, format string, sections ...string) *ExportResult {
	e.t.Helper()
	res, err := e.svc.Build(context.Background(), ExportRequest{ProjectID: projectID, Sections: sections, Format: format})
	if err != nil {
		e.t.Fatalf("Build(%s): %v", format, err)
	}
	return res
}

func requireErrCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error nil, want %s", code)
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("error bukan apperr: %T %v", err, err)
	}
	if ae.Code != code {
		t.Fatalf("code = %q, want %q (%s)", ae.Code, code, ae.Message)
	}
}

func assertNoSecrets(t *testing.T, format string, data []byte) {
	t.Helper()
	s := string(data)
	for _, secret := range []string{testSecretAPIKey, testSecretToken} {
		if strings.Contains(s, secret) {
			t.Fatalf("format %s memuat rahasia %q", format, secret)
		}
	}
	if strings.Contains(s, "api_key_enc") {
		t.Fatalf("format %s memuat kolom api_key_enc", format)
	}
}

func TestExportFormatsValidAndNoSecrets(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	seedProject(env, "p1")
	all := []string{SectionEntire}

	// JSON
	res := env.build("p1", FormatJSON, all...)
	assertNoSecrets(t, FormatJSON, res.Data)
	if !strings.HasSuffix(res.FileName, ".json") || !strings.Contains(res.FileName, "myflow-proyek-test-entire-20261225-123000") {
		t.Fatalf("fileName = %q", res.FileName)
	}
	var payload map[string]any
	if err := json.Unmarshal(res.Data, &payload); err != nil {
		t.Fatalf("JSON tidak valid: %v", err)
	}
	if payload["format_version"].(float64) != 1 || payload["app_version"] != "1.2.3" || payload["exported_at"] != "2026-12-25T12:30:00Z" {
		t.Fatalf("header JSON = %+v", payload)
	}
	sections := payload["sections"].(map[string]any)
	for _, sec := range AllSections {
		if _, ok := sections[sec]; !ok {
			t.Fatalf("section %s tidak ada di JSON export", sec)
		}
	}
	reqRows := sections["requirements"].(map[string]any)["tables"].(map[string]any)["requirements"].([]any)
	if len(reqRows) != 1 {
		t.Fatalf("requirements rows = %d", len(reqRows))
	}
	// project settings rahasia tidak ikut.
	proj := payload["project"].(map[string]any)
	settings, _ := proj["settings"].(map[string]any)
	if _, exists := settings["localapi.tokens"]; exists {
		t.Fatal("setting rahasia ikut ter-export")
	}
	if settings["initial_stack"] != "Go + Vue" {
		t.Fatalf("settings = %+v", settings)
	}
	if env.comp.called == 0 {
		t.Fatal("compiler tidak dipanggil untuk ai_context")
	}
	aiCtx := sections["ai_context"].(map[string]any)
	if aiCtx["context"] == nil {
		t.Fatal("konteks AI tidak ada di section ai_context")
	}

	// Markdown
	md := env.build("p1", FormatMarkdown, all...)
	assertNoSecrets(t, FormatMarkdown, md.Data)
	mdStr := string(md.Data)
	for _, want := range []string{"# Proyek Test", "ADR-001", "Gunakan SQLite", "color-primary", "ds-button-primary-001", "product-list", "POST", "/api/v1/products", "Kelola produk", "AI Context"} {
		if !strings.Contains(mdStr, want) {
			t.Fatalf("markdown tidak memuat %q", want)
		}
	}

	// HTML
	htmlRes := env.build("p1", FormatHTML, all...)
	assertNoSecrets(t, FormatHTML, htmlRes.Data)
	htmlStr := string(htmlRes.Data)
	if !strings.HasPrefix(htmlStr, "<!doctype html>") {
		t.Fatalf("HTML tidak dimulai doctype: %q", htmlStr[:30])
	}
	if strings.Contains(strings.ToLower(htmlStr), "<script") {
		t.Fatal("HTML memuat tag script")
	}
	if strings.Contains(htmlStr, "<script>alert(1)</script>") {
		t.Fatal("konten HTML tidak di-escape")
	}
	if !strings.Contains(htmlStr, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatal("isi requirement ter-escape tidak ditemukan di HTML")
	}
	if !strings.Contains(htmlStr, "Kelola produk") || !strings.Contains(htmlStr, "<style>") {
		t.Fatal("HTML tidak memuat data/CSS inline")
	}

	// ZIP
	zipRes := env.build("p1", FormatZip, all...)
	assertNoSecrets(t, FormatZip, zipRes.Data)
	zr, err := zip.NewReader(bytes.NewReader(zipRes.Data), int64(len(zipRes.Data)))
	if err != nil {
		t.Fatalf("ZIP tidak valid: %v", err)
	}
	found := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(rc)
		_ = rc.Close()
		found[f.Name] = buf.Bytes()
	}
	for _, name := range []string{"manifest.json", "spec.json", "README.md", "sections/requirements.json", "sections/requirements.md", "sections/design.md"} {
		if _, ok := found[name]; !ok {
			t.Fatalf("ZIP tidak memuat %s (ada: %v)", name, mapKeys(found))
		}
	}
	var manifest map[string]any
	if err := json.Unmarshal(found["manifest.json"], &manifest); err != nil {
		t.Fatalf("manifest tidak valid: %v", err)
	}
	if manifest["format_version"].(float64) != 1 || manifest["app_version"] != "1.2.3" || manifest["spec_sha256"] != sha256Hex(found["spec.json"]) {
		t.Fatalf("manifest = %+v", manifest)
	}
	if manifest["project"] != "Proyek Test" {
		t.Fatalf("manifest project = %v", manifest["project"])
	}
	if _, ok := manifest["files"].([]any); !ok {
		t.Fatal("manifest files tidak ada")
	}

	// SQL
	sqlRes := env.build("p1", FormatSQL, all...)
	assertNoSecrets(t, FormatSQL, sqlRes.Data)
	sqlStr := string(sqlRes.Data)
	for _, want := range []string{"CREATE TABLE \"products\"", "\"id\" TEXT NOT NULL", "\"name\" VARCHAR(120) NOT NULL", "exported_at", "bukan dump data"} {
		if !strings.Contains(sqlStr, want) {
			t.Fatalf("SQL tidak memuat %q\n%s", want, sqlStr)
		}
	}
	if strings.Contains(sqlStr, "Kelola produk") {
		t.Fatal("SQL memuat data proyek (bukan sekadar DDL)")
	}

	// OpenAPI
	oaRes := env.build("p1", FormatOpenAPI, all...)
	assertNoSecrets(t, FormatOpenAPI, oaRes.Data)
	var oa map[string]any
	if err := json.Unmarshal(oaRes.Data, &oa); err != nil {
		t.Fatalf("OpenAPI JSON tidak valid: %v", err)
	}
	if oa["openapi"] != "3.0.3" {
		t.Fatalf("openapi = %v", oa["openapi"])
	}
	info := oa["info"].(map[string]any)
	if info["title"] != "Proyek Test API" || info["version"] != "1.2.3" {
		t.Fatalf("info = %+v", info)
	}
	paths := oa["paths"].(map[string]any)
	post, ok := paths["/api/v1/products"].(map[string]any)["post"].(map[string]any)
	if !ok {
		t.Fatalf("path POST /api/v1/products tidak ada: %+v", paths)
	}
	if post["requestBody"] == nil || post["responses"] == nil {
		t.Fatalf("operasi OpenAPI tidak lengkap: %+v", post)
	}
	paramPath, _ := paths["/api/v1/products/{id}"].(map[string]any)
	if _, ok := paramPath["get"]; !ok {
		t.Fatalf("konversi path param gagal: %+v", paths)
	}

	// Format tidak dikenal / section tidak dikenal.
	_, err = env.svc.Build(ctx, ExportRequest{ProjectID: "p1", Sections: []string{"requirements"}, Format: "xml"})
	requireErrCode(t, err, apperr.CodeValInvalid)
	_, err = env.svc.Build(ctx, ExportRequest{ProjectID: "p1", Sections: []string{"tidak_ada"}, Format: FormatJSON})
	requireErrCode(t, err, apperr.CodeValInvalid)
	_, err = env.svc.Build(ctx, ExportRequest{ProjectID: "p1", Sections: nil, Format: FormatJSON})
	requireErrCode(t, err, apperr.CodeValInvalid)
	_, err = env.svc.Build(ctx, ExportRequest{ProjectID: "tidak-ada", Sections: []string{"requirements"}, Format: FormatJSON})
	requireErrCode(t, err, apperr.CodeDBNotFound)

	// Bagian tunggal hanya memuat section itu.
	one := env.build("p1", FormatJSON, "requirements")
	var onePayload struct {
		Sections map[string]any `json:"sections"`
	}
	_ = json.Unmarshal(one.Data, &onePayload)
	if len(onePayload.Sections) != 1 || onePayload.Sections["requirements"] == nil {
		t.Fatalf("sections export tunggal = %+v", onePayload.Sections)
	}
}

func mapKeys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestWriteExportAndAudit(t *testing.T) {
	env := newEnv(t)
	seedProject(env, "p1")
	res := env.build("p1", FormatJSON, "requirements")
	target := filepath.Join(t.TempDir(), "out", "hasil.json")
	path, err := env.svc.WriteExport(context.Background(), "p1", res, target)
	if err != nil {
		t.Fatalf("WriteExport: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("file hasil tidak ada: %v", err)
	}
	raw, _ := os.ReadFile(path)
	if !bytes.Equal(raw, res.Data) {
		t.Fatal("isi file berbeda dengan hasil Build")
	}
	var n int
	if err := env.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM audit_logs WHERE action = 'export.project'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit export.project = %d, %v", n, err)
	}
}

func TestImportRoundTripJSONAndZIP(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	seedProject(env, "p1")

	for _, format := range []string{FormatJSON, FormatZip} {
		res := env.build("p1", format, "entire")
		dir := t.TempDir()
		src := filepath.Join(dir, res.FileName)
		if err := os.WriteFile(src, res.Data, 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
		preview, err := env.svc.PreviewImport(ctx, src)
		if err != nil {
			t.Fatalf("PreviewImport(%s): %v", format, err)
		}
		if !preview.Importable || len(preview.Conflicts) != 0 || preview.Project.Name != "Proyek Test" {
			t.Fatalf("preview(%s) = %+v", format, preview)
		}
		if preview.Format != format || preview.FormatVersion != 1 || preview.AppVersion != "1.2.3" || preview.ExportedAt == "" {
			t.Fatalf("preview header(%s) = %+v", format, preview)
		}
		if preview.Counts["requirements"] == 0 || preview.Counts["uiux"] == 0 || preview.Counts["backend"] == 0 {
			t.Fatalf("preview counts(%s) = %+v", format, preview.Counts)
		}
		if len(preview.Warnings) == 0 {
			t.Fatalf("preview warnings(%s) kosong", format)
		}

		// Tidak boleh ada proyek baru sebelum Import.
		var before int
		_ = env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects`).Scan(&before)

		result, err := env.svc.Import(ctx, src)
		if err != nil {
			t.Fatalf("Import(%s): %v", format, err)
		}
		if result.ProjectID == "" || result.ProjectID == "p1" || result.ProjectName != "Proyek Test" || result.Status != "active" {
			t.Fatalf("result(%s) = %+v", format, result)
		}
		if !result.Reindexed || len(env.index.calls) == 0 || env.index.calls[len(env.index.calls)-1] != result.ProjectID {
			t.Fatalf("reindex tidak dipanggil untuk %s", format)
		}
		var after int
		_ = env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects`).Scan(&after)
		if after != before+1 {
			t.Fatalf("jumlah proyek %d → %d", before, after)
		}
		// Status aktif & settings tersalin (tanpa rahasia).
		var status string
		if err := env.db.QueryRowContext(ctx, `SELECT status FROM projects WHERE id = ?`, result.ProjectID).Scan(&status); err != nil || status != "active" {
			t.Fatalf("status proyek import = %q, %v", status, err)
		}
		var settingCount int
		_ = env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM project_settings WHERE project_id = ?`, result.ProjectID).Scan(&settingCount)
		if settingCount != 2 {
			t.Fatalf("project_settings import = %d, want 2", settingCount)
		}
		var secretSettingCount int
		_ = env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM project_settings WHERE project_id = ? AND key = 'localapi.tokens'`, result.ProjectID).Scan(&secretSettingCount)
		if secretSettingCount != 0 {
			t.Fatal("setting rahasia ikut terimpor")
		}

		// Bandingkan seluruh tabel ekspor (kecuali knowledge_index).
		for _, sec := range AllSections {
			for _, table := range sectionExportTables[sec] {
				if table == "knowledge_index" {
					continue
				}
				var origCount, newCount int
				_ = env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE project_id = 'p1'`).Scan(&origCount)
				_ = env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+` WHERE project_id = ?`, result.ProjectID).Scan(&newCount)
				if origCount != newCount {
					t.Fatalf("%s: jumlah baris %d → %d (%s)", table, origCount, newCount, format)
				}
			}
		}
		// ID baru & remap FK benar.
		var reqID, reqProject, reqTitle string
		if err := env.db.QueryRowContext(ctx, `SELECT id, project_id, title FROM requirements WHERE project_id = ?`, result.ProjectID).Scan(&reqID, &reqProject, &reqTitle); err != nil {
			t.Fatalf("query requirement import: %v", err)
		}
		if reqID == "req-1" || reqProject != result.ProjectID || reqTitle != "Kelola produk <script>alert(1)</script>" {
			t.Fatalf("requirement import = %q %q %q", reqID, reqProject, reqTitle)
		}
		var storyReq string
		_ = env.db.QueryRowContext(ctx, `SELECT requirement_id FROM user_stories WHERE project_id = ?`, result.ProjectID).Scan(&storyReq)
		if storyReq != reqID {
			t.Fatalf("user_stories.requirement_id = %q, want %q", storyReq, reqID)
		}
		var nodeParent string
		_ = env.db.QueryRowContext(ctx, `SELECT parent_id FROM ui_nodes WHERE project_id = ? AND node_key = 'product-card'`, result.ProjectID).Scan(&nodeParent)
		var parentID string
		_ = env.db.QueryRowContext(ctx, `SELECT id FROM ui_nodes WHERE project_id = ? AND node_key = 'product-list'`, result.ProjectID).Scan(&parentID)
		if nodeParent != parentID || nodeParent == "node-1" {
			t.Fatalf("parent_id import = %q, want %q (parentID %q)", nodeParent, parentID, parentID)
		}
		var bindNode, bindEndpoint string
		_ = env.db.QueryRowContext(ctx, `SELECT node_id, endpoint_id FROM backend_bindings WHERE project_id = ?`, result.ProjectID).Scan(&bindNode, &bindEndpoint)
		var newNode, newEndpoint string
		_ = env.db.QueryRowContext(ctx, `SELECT id FROM ui_nodes WHERE project_id = ? AND node_key = 'product-list'`, result.ProjectID).Scan(&newNode)
		_ = env.db.QueryRowContext(ctx, `SELECT id FROM api_endpoints WHERE project_id = ? AND route = '/api/v1/products' AND method = 'POST'`, result.ProjectID).Scan(&newEndpoint)
		if bindNode != newNode || bindEndpoint != newEndpoint {
			t.Fatalf("binding FK import salah: node %q/%q endpoint %q/%q", bindNode, newNode, bindEndpoint, newEndpoint)
		}
		// Audit project.import.
		var auditCount int
		_ = env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE action = 'project.import' AND project_id = ?`, result.ProjectID).Scan(&auditCount)
		if auditCount != 1 {
			t.Fatalf("audit project.import = %d", auditCount)
		}
	}
}

func writeTemp(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return p
}

func minimalPayload(extra string) string {
	return `{
		"format_version": 1,
		"app_version": "1.2.3",
		"exported_at": "2026-12-25T12:00:00Z",
		"project": {"name": "Proyek Impor", "description": "desc"},
		"sections": {"requirements": {"tables": {"requirements": [{"id": "r1", "project_id": "x", "title": "Req Impor", "description": "", "kind": "functional", "status": "draft", "source": "user", "version": 1, "created_at": "2026-12-25T00:00:00Z", "updated_at": "2026-12-25T00:00:00Z"}]}}}` + extra + `
	}`
}

func TestImportRejectsInvalidAndUnknownVersion(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	countProjects := func() int {
		var n int
		_ = env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects`).Scan(&n)
		return n
	}

	cases := []struct {
		name string
		body string
		code string
	}{
		{"bukan json", "halo dunia", apperr.CodeExportInvalid},
		{"tanpa format_version", `{"project":{"name":"X"},"sections":{}}`, apperr.CodeExportInvalid},
		{"versi lebih baru", `{"format_version":99,"project":{"name":"X"},"sections":{}}`, apperr.CodeExportVersion},
		{"versi 0", `{"format_version":0,"project":{"name":"X"},"sections":{}}`, apperr.CodeExportInvalid},
		{"kunci asing", `{"format_version":1,"project":{"name":"X"},"sections":{},"tersembunyi":1}`, apperr.CodeExportInvalid},
		{"kunci rahasia", `{"format_version":1,"project":{"name":"X","settings":{"api_key":"rahasia"}},"sections":{}}`, apperr.CodeExportInvalid},
		{"kunci rahasia token", `{"format_version":1,"project":{"name":"X","settings":{"mcp.token":"rahasia"}},"sections":{}}`, apperr.CodeExportInvalid},
		{"tanpa nama proyek", `{"format_version":1,"project":{},"sections":{}}`, apperr.CodeExportInvalid},
		{"section asing", `{"format_version":1,"project":{"name":"X"},"sections":{"rahasia":{}}}`, apperr.CodeExportInvalid},
		{"tabel asing", `{"format_version":1,"project":{"name":"X"},"sections":{"requirements":{"tables":{"ai_providers":[]}}}}`, apperr.CodeExportInvalid},
		{"kolom asing", `{"format_version":1,"project":{"name":"X"},"sections":{"requirements":{"tables":{"requirements":[{"id":"r1","kolom_aneh":"x"}]}}}}`, apperr.CodeExportInvalid},
		{"kolom rahasia", `{"format_version":1,"project":{"name":"X"},"sections":{"ai_context":{"tables":{"ai_agent_configs":[{"id":"a1","api_key":"x"}]}}}}`, apperr.CodeExportInvalid},
		{"json trailing", `{"format_version":1,"project":{"name":"X"},"sections":{}} {"x":1}`, apperr.CodeExportInvalid},
	}
	before := countProjects()
	for _, tc := range cases {
		p := writeTemp(t, "case.json", tc.body)
		_, err := env.svc.Import(ctx, p)
		if err == nil {
			t.Fatalf("%s: harus gagal", tc.name)
		}
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Code != tc.code {
			t.Fatalf("%s: error = %v, want %s", tc.name, err, tc.code)
		}
		if countProjects() != before {
			t.Fatalf("%s: DB berubah setelah import gagal", tc.name)
		}
	}

	// ZIP rusak/tanpa manifest.
	badZip := filepath.Join(t.TempDir(), "bad.zip")
	_ = os.WriteFile(badZip, []byte("PK\x03\x04bukan zip"), 0o644)
	_, err := env.svc.Import(ctx, badZip)
	requireErrCode(t, err, apperr.CodeExportInvalid)

	// File tidak ada.
	_, err = env.svc.Import(ctx, filepath.Join(t.TempDir(), "tidak-ada.json"))
	requireErrCode(t, err, apperr.CodeExportInvalid)

	// ZIP dengan manifest tapi spec_sha256 tidak cocok.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w1, _ := zw.Create("manifest.json")
	_, _ = w1.Write([]byte(`{"format_version":1,"spec_sha256":"0000"}`))
	w2, _ := zw.Create("spec.json")
	_, _ = w2.Write([]byte(minimalPayload("")))
	_ = zw.Close()
	p := filepath.Join(t.TempDir(), "mismatch.zip")
	_ = os.WriteFile(p, buf.Bytes(), 0o644)
	_, err = env.svc.Import(ctx, p)
	requireErrCode(t, err, apperr.CodeExportInvalid)
	if countProjects() != before {
		t.Fatal("DB berubah setelah import zip gagal")
	}
}

func TestImportConflictReportedAndRejected(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	now := "2026-12-25T00:00:00Z"
	// Minimal 2 halaman route sama, 2 node key sama, 2 decision code sama.
	body := `{
		"format_version": 1,
		"app_version": "1",
		"exported_at": "2026-12-25T00:00:00Z",
		"project": {"name": "Konflik"},
		"sections": {
			"requirements": {"tables": {"project_ideas": [{"id":"i1","project_id":"x","what_to_build":"","problem":"","solution":"","expected_outcome":"","description":"","target_users":"","business_objectives":"","scope":"","out_of_scope":"","constraints":"","assumptions":"","risks":"","functional_requirements":"","non_functional_requirements":"","created_at":"` + now + `","updated_at":"` + now + `"}]}},
			"architecture": {"tables": {"architecture_decisions": [
				{"id":"d1","project_id":"x","decision_code":"ADR-001","title":"A","description":"","rationale":"","alternatives_json":"[]","status":"draft","version":1,"created_at":"` + now + `","updated_at":"` + now + `"},
				{"id":"d2","project_id":"x","decision_code":"ADR-001","title":"B","description":"","rationale":"","alternatives_json":"[]","status":"draft","version":1,"created_at":"` + now + `","updated_at":"` + now + `"}
			]}},
			"uiux": {"tables": {
				"ui_pages": [
					{"id":"pg1","project_id":"x","name":"A","route":"/sama","description":"","layout_json":"{}","ux_flow_json":"[]","responsive_rules_json":"{}","html":"","version":1,"created_at":"` + now + `","updated_at":"` + now + `"},
					{"id":"pg2","project_id":"x","name":"B","route":"/sama","description":"","layout_json":"{}","ux_flow_json":"[]","responsive_rules_json":"{}","html":"","version":1,"created_at":"` + now + `","updated_at":"` + now + `"}
				],
				"ui_nodes": [
					{"id":"n1","project_id":"x","page_id":"pg1","node_key":"key-sama","tag":"div","label":"","parent_id":null,"classes":"","tailwind_classes":"","position_json":"{}","spec_json":"{}","created_at":"` + now + `","updated_at":"` + now + `"},
					{"id":"n2","project_id":"x","page_id":"pg1","node_key":"key-sama","tag":"div","label":"","parent_id":null,"classes":"","tailwind_classes":"","position_json":"{}","spec_json":"{}","created_at":"` + now + `","updated_at":"` + now + `"}
				]
			}}
		}
	}`
	p := writeTemp(t, "konflik.json", body)
	preview, err := env.svc.PreviewImport(ctx, p)
	if err != nil {
		t.Fatalf("PreviewImport: %v", err)
	}
	if preview.Importable || len(preview.Conflicts) != 3 {
		t.Fatalf("preview konflik = importable:%v conflicts:%+v", preview.Importable, preview.Conflicts)
	}
	entities := map[string]int{}
	for _, c := range preview.Conflicts {
		entities[c.Entity]++
	}
	if entities["node_key"] != 1 || entities["route"] != 1 || entities["decision_code"] != 1 {
		t.Fatalf("conflicts = %+v", preview.Conflicts)
	}
	_, err = env.svc.Import(ctx, p)
	requireErrCode(t, err, apperr.CodeExportConflict)
	var n int
	_ = env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects`).Scan(&n)
	if n != 0 {
		t.Fatalf("proyek terbuat walau konflik: %d", n)
	}
}

func TestImportRollbackOnDBFailure(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	// Requirement tanpa title (NOT NULL) → INSERT gagal; seluruh transaksi rollback.
	now := "2026-12-25T00:00:00Z"
	body := `{
		"format_version": 1, "app_version": "1", "exported_at": "` + now + `",
		"project": {"name": "Gagal Tengah Jalan"},
		"sections": {"requirements": {"tables": {
			"project_ideas": [{"id":"i1","project_id":"x","what_to_build":"","problem":"","solution":"","expected_outcome":"","description":"","target_users":"","business_objectives":"","scope":"","out_of_scope":"","constraints":"","assumptions":"","risks":"","functional_requirements":"","non_functional_requirements":"","created_at":"` + now + `","updated_at":"` + now + `"}],
			"requirements": [{"id":"r1","project_id":"x","description":"tanpa title","kind":"functional","status":"draft","source":"user","version":1,"created_at":"` + now + `","updated_at":"` + now + `"}]
		}}}
	}`
	p := writeTemp(t, "gagal.json", body)
	_, err := env.svc.Import(ctx, p)
	if err == nil {
		t.Fatal("Import harus gagal karena NOT NULL")
	}
	var projCount, ideaCount, reqCount int
	_ = env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects`).Scan(&projCount)
	_ = env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM project_ideas`).Scan(&ideaCount)
	_ = env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM requirements`).Scan(&reqCount)
	if projCount != 0 || ideaCount != 0 || reqCount != 0 {
		t.Fatalf("rollback gagal: projects=%d ideas=%d requirements=%d", projCount, ideaCount, reqCount)
	}
}

func TestImportReferentialConflict(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	now := "2026-12-25T00:00:00Z"
	body := `{
		"format_version": 1, "app_version": "1", "exported_at": "` + now + `",
		"project": {"name": "Ref Hilang"},
		"sections": {"requirements": {"tables": {"user_stories": [
			{"id":"s1","project_id":"x","requirement_id":"tidak-ada","title":"Story","as_a":"a","i_want":"b","so_that":"c","priority":"low","status":"draft","source":"user","version":1,"created_at":"` + now + `","updated_at":"` + now + `"}
		]}}}
	}`
	p := writeTemp(t, "ref.json", body)
	preview, err := env.svc.PreviewImport(ctx, p)
	if err != nil {
		t.Fatalf("PreviewImport: %v", err)
	}
	if preview.Importable || len(preview.Conflicts) != 1 || preview.Conflicts[0].Entity != "reference" {
		t.Fatalf("preview ref = %+v", preview)
	}
	_, err = env.svc.Import(ctx, p)
	requireErrCode(t, err, apperr.CodeExportConflict)
}

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git CLI tidak tersedia")
	}
}

func TestExportGitArchiveInZip(t *testing.T) {
	requireGit(t)
	env := newEnv(t)
	ctx := context.Background()
	seedProject(env, "p1")
	ws := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", ws}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-b", "main")
	run("config", "user.email", "test@example.com")
	run("config", "user.name", "Tester")
	if err := os.WriteFile(filepath.Join(ws, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	run("add", ".")
	run("commit", "-m", "commit pertama")
	env.exec(`INSERT INTO project_folders(id, project_id, path, kind, is_active, is_network, created_at, updated_at)
		VALUES ('pf-1', 'p1', ?, 'connected', 1, 0, '2026-12-25T00:00:00Z', '2026-12-25T00:00:00Z')`, ws)

	res := env.build("p1", FormatGit, "entire")
	assertNoSecrets(t, FormatGit, res.Data)
	if !strings.HasSuffix(res.FileName, ".zip") {
		t.Fatalf("fileName git = %q", res.FileName)
	}
	zr, err := zip.NewReader(bytes.NewReader(res.Data), int64(len(res.Data)))
	if err != nil {
		t.Fatalf("zip git tidak valid: %v", err)
	}
	entries := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(rc)
		_ = rc.Close()
		entries[f.Name] = buf.Bytes()
	}
	for _, name := range []string{"manifest.json", "README.md", "git/commits.json", "git/archive.zip"} {
		if _, ok := entries[name]; !ok {
			t.Fatalf("git zip tidak memuat %s", name)
		}
	}
	var manifest map[string]any
	_ = json.Unmarshal(entries["manifest.json"], &manifest)
	if manifest["git_archive"] != true || manifest["format"] != "git" {
		t.Fatalf("manifest git = %+v", manifest)
	}
	var commits []map[string]any
	if err := json.Unmarshal(entries["git/commits.json"], &commits); err != nil || len(commits) != 1 || commits[0]["subject"] != "commit pertama" {
		t.Fatalf("commits = %+v (%v)", commits, err)
	}
	inner, err := zip.NewReader(bytes.NewReader(entries["git/archive.zip"]), int64(len(entries["git/archive.zip"])))
	if err != nil {
		t.Fatalf("git archive bukan zip: %v", err)
	}
	foundMain := false
	for _, f := range inner.File {
		if f.Name == "main.go" {
			foundMain = true
		}
		if strings.HasPrefix(f.Name, ".git/") {
			t.Fatal("git archive tidak boleh memuat folder .git")
		}
	}
	if !foundMain {
		t.Fatal("git archive tidak memuat main.go")
	}

	// Tanpa folder workspace → error MF-EXP-GIT.
	env.exec(`UPDATE project_folders SET is_active = 0 WHERE id = 'pf-1'`)
	_, err = env.svc.Build(ctx, ExportRequest{ProjectID: "p1", Sections: []string{"entire"}, Format: FormatGit})
	requireErrCode(t, err, apperr.CodeExportGit)
}
