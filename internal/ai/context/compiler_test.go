package context

import (
	"bytes"
	stdctx "context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"myflow/internal/ai/schemas"
	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
)

type fixture struct {
	c        *Compiler
	d        *db.DB
	projectA string
	projectB string
	ws       string
	now      string
}

func execExec(t testing.TB, d *db.DB, q string, args ...any) {
	t.Helper()
	if _, err := d.ExecContext(stdctx.Background(), q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func sha256Hex(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func seedBaseProject(t testing.TB, d *db.DB, id, name, ws string, now string) {
	t.Helper()
	execExec(t, d, `INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES (?, ?, 'Deskripsi proyek', 'active', ?, ?)`, id, name, now, now)
	if ws != "" {
		execExec(t, d, `INSERT INTO project_folders(id, project_id, path, kind, is_active, is_network, created_at, updated_at) VALUES (?, ?, ?, 'connected', 1, 0, ?, ?)`, "folder-"+id, id, ws, now, now)
	}
}

func seedFullFixture(t *testing.T) *fixture {
	t.Helper()
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	ws := filepath.Join(t.TempDir(), "workspace")
	if err := os.MkdirAll(filepath.Join(ws, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	projectA, projectB := "proj-a", "proj-b"
	seedBaseProject(t, d, projectA, "Proyek Produk A", ws, now)
	seedBaseProject(t, d, projectB, "Proyek Rahasia B", ws, now)

	// Idea proyek A.
	execExec(t, d, `INSERT INTO project_ideas(id, project_id, what_to_build, problem, solution, expected_outcome,
		description, target_users, business_objectives, scope, out_of_scope, constraints, assumptions, risks,
		functional_requirements, non_functional_requirements, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		"idea-a", projectA,
		"Aplikasi toko produk", "Checkout lambat", "Form produk cepat", "Checkout < 2 detik",
		"Deskripsi", "UMKM", "Naikkan konversi", "Katalog & checkout", "Aplikasi mobile",
		"Tidak boleh ada data proyek lain\nHanya satu penulis database",
		"Pengguna punya akses internet", "Perubahan regulasi",
		"FR-1", "NFR-1", now, now)

	// Requirements proyek A.
	execExec(t, d, `INSERT INTO requirements(id, project_id, title, description, kind, status, source, version, created_at, updated_at)
		VALUES ('req-a-1', ?, 'Pengguna bisa menyimpan produk', 'Form produk dapat disimpan', 'functional', 'approved', 'user', 2, ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO requirements(id, project_id, title, description, kind, status, source, version, created_at, updated_at)
		VALUES ('req-a-2', ?, 'Harga wajib bilangan bulat', 'Validasi harga', 'constraint', 'approved', 'user', 1, ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO requirements(id, project_id, title, description, kind, status, source, version, created_at, updated_at)
		VALUES ('req-a-draft', ?, 'Draft tidak dikirim', 'Draft', 'functional', 'draft', 'user', 1, ?, ?)`, projectA, now, now)

	execExec(t, d, `INSERT INTO user_stories(id, project_id, requirement_id, title, as_a, i_want, so_that, priority, status, source, version, created_at, updated_at)
		VALUES ('story-a-1', ?, 'req-a-1', 'Admin simpan produk', 'admin', 'menyimpan produk', 'katalog terisi', 'high', 'approved', 'user', 1, ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO acceptance_criteria(id, project_id, requirement_id, story_id, given_text, when_text, then_text, status, source, version, created_at, updated_at)
		VALUES ('ac-a-1', ?, 'req-a-1', 'story-a-1', 'admin di form produk', 'menekan simpan', 'produk muncul di katalog', 'approved', 'user', 1, ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO acceptance_criteria(id, project_id, requirement_id, story_id, given_text, when_text, then_text, status, source, version, created_at, updated_at)
		VALUES ('ac-a-draft', ?, 'req-a-1', 'story-a-1', 'draft', 'draft', 'draft', 'draft', 'user', 1, ?, ?)`, projectA, now, now)

	// Decisions proyek A.
	execExec(t, d, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, description, rationale, alternatives_json, status, version, created_at, updated_at, approved_at, locked_at)
		VALUES ('dec-a-locked', ?, 'ADR-001', 'Pakai SQLite', 'Database lokal SQLite', 'Ringan dan andal', '["PostgreSQL","MySQL"]', 'locked', 3, ?, ?, ?, ?)`,
		projectA, now, now, now, now)
	execExec(t, d, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, description, rationale, alternatives_json, status, version, created_at, updated_at, approved_at, locked_at)
		VALUES ('dec-a-approved', ?, 'ADR-002', 'REST API', 'Endpoint REST', 'Sederhana', '["GraphQL"]', 'approved', 1, ?, ?, ?, NULL)`,
		projectA, now, now, now)
	execExec(t, d, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, description, rationale, alternatives_json, status, version, created_at, updated_at, approved_at, locked_at)
		VALUES ('dec-a-draft', ?, 'ADR-003', 'Draft', 'Tidak dikirim', 'x', '[]', 'draft', 1, ?, ?, NULL, NULL)`,
		projectA, now, now)

	// Design tokens & komponen proyek A.
	execExec(t, d, `INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
		VALUES ('tok-a-1', ?, 'color', 'color-primary', '#3B82F6', 'Warna utama', ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
		VALUES ('tok-a-2', ?, 'spacing', 'spacing-md', '16px', '', ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO design_components(id, project_id, component_key, name, category, description, html_template, css, tailwind_classes, spec_json, version, created_at, updated_at)
		VALUES ('comp-a-1', ?, 'ds-button-primary-001', 'Tombol Primer', 'button', '', '', '', '', '{}', 1, ?, ?)`, projectA, now, now)

	// Halaman & node proyek A.
	execExec(t, d, `INSERT INTO ui_pages(id, project_id, name, route, description, layout_json, created_at, updated_at)
		VALUES ('page-a-1', ?, 'Produk', '/produk', 'Halaman produk', '{"columns":2}', ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, tag, label, parent_id, classes, tailwind_classes, spec_json, created_at, updated_at)
		VALUES ('node-a-1', ?, 'page-a-1', 'produk-main-01', 'main', 'Konten', NULL, 'container', 'p-4', '{}', ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, tag, label, parent_id, classes, tailwind_classes, spec_json, created_at, updated_at)
		VALUES ('node-a-2', ?, 'page-a-1', 'produk-btn-simpan-01', 'button', 'Simpan', 'node-a-1', 'btn', 'bg-blue-500', '{"role":"submit"}', ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO ui_node_relationships(id, project_id, from_node_id, to_node_id, relation, created_at)
		VALUES ('rel-a-1', ?, 'node-a-1', 'node-a-2', 'parent_child', ?)`, projectA, now)
	execExec(t, d, `INSERT INTO ui_interactions(id, project_id, node_id, event, effect_type, target, spec_json, created_at, updated_at)
		VALUES ('int-a-1', ?, 'node-a-2', 'click', 'submit', 'form-produk', '{}', ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO ui_states(id, project_id, node_id, state, spec_json, created_at, updated_at)
		VALUES ('state-a-1', ?, 'node-a-2', 'hover', '{"opacity":"0.9"}', ?, ?)`, projectA, now, now)

	// Backend wiring proyek A.
	execExec(t, d, `INSERT INTO api_endpoints(id, project_id, method, route, summary, status, version, created_at, updated_at)
		VALUES ('ep-a-1', ?, 'POST', '/api/products', 'Simpan produk', 'draft', 1, ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO backend_bindings(id, project_id, node_id, endpoint_id, request_schema_json, response_schema_json, db_mapping_json, validation_json, error_handling_json, status, version, created_at, updated_at)
		VALUES ('bind-a-1', ?, 'node-a-2', 'ep-a-1', '{"type":"object"}', '{"type":"object"}', '{"tables":["products"]}', '[]', '{}', 'draft', 1, ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO validation_rules(id, project_id, binding_id, endpoint_id, field, rule, value, message, created_at, updated_at)
		VALUES ('rule-a-1', ?, 'bind-a-1', 'ep-a-1', 'price', 'min', '1', 'Harga minimal 1', ?, ?)`, projectA, now, now)

	// File workspace & file_index proyek A.
	writeFile(t, filepath.Join(ws, "src", "produk", "page.ts"), "export const produk = 1\n")
	writeFile(t, filepath.Join(ws, "src", "lib", "other.ts"), "export const other = 2\n")
	writeFile(t, filepath.Join(ws, "src", "rahasia-b", "page.ts"), "SECRET_B_CONTENT")

	execExec(t, d, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at) VALUES (?, ?, ?, ?, ?, 'typescript', ?)`,
		"fi-a-1", projectA, "src/produk/page.ts", sha256Hex("export const produk = 1\n"), 25, now)
	execExec(t, d, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at) VALUES (?, ?, ?, ?, ?, 'typescript', ?)`,
		"fi-a-2", projectA, "src/lib/other.ts", sha256Hex("export const other = 2\n"), 24, now)
	execExec(t, d, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at) VALUES (?, ?, ?, ?, ?, 'typescript', ?)`,
		"fi-b-1", projectB, "src/rahasia-b/page.ts", sha256Hex("SECRET_B_CONTENT"), 16, now)

	// Riwayat proyek A.
	execExec(t, d, `INSERT INTO architecture_chats(id, project_id, role, content, created_at) VALUES ('chat-a-1', ?, 'user', 'Pakai SQLite?', ?)`, projectA, now)
	execExec(t, d, `INSERT INTO architecture_chats(id, project_id, role, content, created_at) VALUES ('chat-a-2', ?, 'assistant', 'Ya, SQLite cocok.', ?)`, projectA, now)
	execExec(t, d, `INSERT INTO debug_logs(id, project_id, page_id, node_key, severity, source, message, resolution_status, occurrences, created_at, updated_at)
		VALUES ('err-a-1', ?, 'page-a-1', 'produk-btn-simpan-01', 'error', 'canvas', 'TypeError simpan', 'open', 1, ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO debug_logs(id, project_id, page_id, node_key, severity, source, message, resolution_status, occurrences, created_at, updated_at)
		VALUES ('err-a-resolved', ?, NULL, '', 'error', 'api', 'error lama selesai', 'resolved', 1, ?, ?)`, projectA, now, now)
	execExec(t, d, `INSERT INTO ai_tasks(id, project_id, task_type, status, instruction, created_at, updated_at)
		VALUES ('task-a-1', ?, 'modify_ui', 'completed', 'Perbaiki tombol', ?, ?)`, projectA, now, now)

	// Progress 100%: git repo + commit.
	execExec(t, d, `INSERT INTO git_repositories(id, project_id, path, current_branch, created_at, updated_at) VALUES ('repo-a', ?, ?, 'main', ?, ?)`, projectA, ws, now, now)
	execExec(t, d, `INSERT INTO git_commits(id, project_id, repo_id, commit_hash, branch, author, message, committed_at, created_at)
		VALUES ('commit-a', ?, 'repo-a', 'abc123', 'main', 'Tengku', 'init', ?, ?)`, projectA, now, now)

	// Provider/model default proyek A.
	execExec(t, d, `INSERT INTO ai_providers(id, kind, name, base_url, has_key, created_at, updated_at) VALUES ('prov-a', 'ollama', 'Ollama Lokal', '', 0, ?, ?)`, now, now)
	execExec(t, d, `INSERT INTO ai_models(id, provider_id, model_id, display_name, context_budget, max_output_tokens, supports_json_schema, created_at, updated_at)
		VALUES ('model-a', 'prov-a', 'llama3', 'Llama 3', 8000, 2048, 1, ?, ?)`, now, now)
	execExec(t, d, `INSERT INTO project_settings(id, project_id, key, value_json, updated_at) VALUES ('ps-a-1', ?, ?, ?, ?)`,
		projectA, "ai.default_model_id", `"model-a"`, now)

	// Data proyek B (penanda isolasi).
	execExec(t, d, `INSERT INTO project_ideas(id, project_id, what_to_build, created_at, updated_at) VALUES ('idea-b', ?, 'SECRET_B_IDEA', ?, ?)`, projectB, now, now)
	execExec(t, d, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, description, rationale, alternatives_json, status, version, created_at, updated_at)
		VALUES ('dec-b-locked', ?, 'ADR-B-001', 'Rahasia B', 'Rahasia B', 'x', '[]', 'locked', 1, ?, ?)`, projectB, now, now)
	execExec(t, d, `INSERT INTO ui_pages(id, project_id, name, route, created_at, updated_at) VALUES ('page-b-1', ?, 'Rahasia B', '/b', ?, ?)`, projectB, now, now)
	execExec(t, d, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, created_at, updated_at) VALUES ('node-b-1', ?, 'page-b-1', 'b-rahasia-01', ?, ?)`, projectB, now, now)

	c := New(d, nil)
	c.gitStatus = func(stdctx.Context, string) (string, error) { return " M src/produk/page.ts", nil }
	return &fixture{c: c, d: d, projectA: projectA, projectB: projectB, ws: ws, now: now}
}

func validateAgainstContextSchema(t *testing.T, raw string) {
	t.Helper()
	schemaRaw, err := schemas.Get("context")
	if err != nil {
		t.Fatalf("schemas.Get(context): %v", err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(schemaRaw))
	if err != nil {
		t.Fatalf("UnmarshalJSON schema: %v", err)
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource("context.schema.json", doc); err != nil {
		t.Fatalf("AddResource: %v", err)
	}
	sch, err := compiler.Compile("context.schema.json")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	inst, err := jsonschema.UnmarshalJSON(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("UnmarshalJSON output: %v", err)
	}
	if err := sch.Validate(inst); err != nil {
		t.Fatalf("context JSON tidak valid terhadap context.schema.json: %v\n%s", err, raw)
	}
}

func decodeJSONMap(t *testing.T, raw string) map[string]any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var out map[string]any
	if err := dec.Decode(&out); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	return out
}

func verifyContextHash(t *testing.T, raw string) {
	t.Helper()
	m := decodeJSONMap(t, raw)
	got, _ := m["context_hash"].(string)
	delete(m, "context_hash")
	canon, err := CanonicalJSON(m)
	if err != nil {
		t.Fatalf("CanonicalJSON: %v", err)
	}
	sum := sha256.Sum256([]byte(canon))
	want := "sha256:" + hex.EncodeToString(sum[:])
	if got != want {
		t.Fatalf("context_hash = %s, want %s", got, want)
	}
}

func compileReq(projectID string) CompileRequest {
	return CompileRequest{
		ProjectID:   projectID,
		TaskType:    "modify_ui",
		Instruction: "Perbaiki tombol utama",
		NodeKey:     "produk-btn-simpan-01",
		PageID:      "page-a-1",
		Language:    "id",
	}
}

func TestCompileGoldenFullProject(t *testing.T) {
	f := seedFullFixture(t)
	ctx := stdctx.Background()
	res, err := f.c.Compile(ctx, compileReq(f.projectA))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	raw, err := CanonicalJSON(res)
	if err != nil {
		t.Fatalf("CanonicalJSON: %v", err)
	}
	validateAgainstContextSchema(t, raw)
	verifyContextHash(t, raw)

	if res.ContextVersion != "1.0" || res.Language != "id" {
		t.Errorf("header = %s / %s", res.ContextVersion, res.Language)
	}
	if res.Project.ID != f.projectA || res.Project.Name != "Proyek Produk A" {
		t.Errorf("project = %+v", res.Project)
	}
	if res.Project.Progress == nil || res.Project.Progress.Overall != 100 {
		t.Errorf("progress = %+v, want 100", res.Project.Progress)
	}
	if res.Task.Type != "modify_ui" || res.Task.Instruction != "Perbaiki tombol utama" {
		t.Errorf("task = %+v", res.Task)
	}
	if res.Selection == nil || res.Selection.NodeKey != "produk-btn-simpan-01" || res.Selection.Node == nil || res.Selection.Node.Tag != "button" {
		t.Errorf("selection = %+v", res.Selection)
	}
	if res.Architecture == nil || !res.Architecture.Locked || len(res.Architecture.Decisions) != 2 {
		t.Fatalf("architecture = %+v", res.Architecture)
	}
	locked := res.Architecture.Decisions[0]
	if locked.Code != "ADR-001" || !locked.Locked || locked.Status != "locked" {
		t.Errorf("locked decision = %+v", locked)
	}
	for _, d := range res.Architecture.Decisions {
		if d.Code == "ADR-003" {
			t.Error("keputusan draft tidak boleh masuk konteks")
		}
	}
	if len(res.Constraints) < 3 {
		t.Errorf("constraints = %v", res.Constraints)
	}
	joinedConstraints := strings.Join(res.Constraints, "|")
	if !strings.Contains(joinedConstraints, "Tidak boleh ada data proyek lain") || !strings.Contains(joinedConstraints, "Harga wajib bilangan bulat") {
		t.Errorf("constraints tidak lengkap: %v", res.Constraints)
	}
	if len(res.AcceptanceCriteria) != 1 || res.AcceptanceCriteria[0].ID != "ac-a-1" {
		t.Errorf("acceptance_criteria = %+v", res.AcceptanceCriteria)
	}
	if len(res.ValidationRules) != 1 || res.ValidationRules[0].Rule != "min" {
		t.Errorf("validation_rules = %+v", res.ValidationRules)
	}
	if len(res.BackendBindings) != 1 || res.BackendBindings[0].ID != "bind-a-1" || res.BackendBindings[0].Method != "POST" {
		t.Errorf("backend_bindings = %+v", res.BackendBindings)
	}
	if res.DesignSystem == nil || len(res.DesignSystem.Tokens) != 2 {
		t.Errorf("design_system = %+v", res.DesignSystem)
	}
	if len(res.Requirements) != 2 {
		t.Errorf("requirements = %+v", res.Requirements)
	}
	for _, r := range res.Requirements {
		if r.ID == "req-a-draft" {
			t.Error("requirement draft tidak boleh masuk konteks")
		}
	}
	if res.Idea == nil || res.Idea.WhatToBuild != "Aplikasi toko produk" {
		t.Errorf("idea = %+v", res.Idea)
	}
	kinds := map[string]int{}
	for _, s := range res.UISpecifications {
		kinds[s.Kind]++
	}
	for _, k := range []string{"page", "node", "relationship", "interaction", "state"} {
		if kinds[k] == 0 {
			t.Errorf("ui_specifications tidak memuat kind %s: %+v", k, kinds)
		}
	}
	if res.SourceContext == nil || len(res.SourceContext.Files) != 1 {
		t.Fatalf("source_context = %+v", res.SourceContext)
	}
	file := res.SourceContext.Files[0]
	if file.Path != "src/produk/page.ts" || file.Content != "export const produk = 1\n" || file.SHA256 != sha256Hex("export const produk = 1\n") {
		t.Errorf("file = %+v", file)
	}
	if res.SourceContext.GitStatus != " M src/produk/page.ts" {
		t.Errorf("git_status = %q", res.SourceContext.GitStatus)
	}
	if res.History == nil || len(res.History.ChatMessages) != 2 || len(res.History.OpenErrors) != 1 || len(res.History.RecentTasks) != 1 {
		t.Errorf("history = %+v", res.History)
	}
	if res.History.OpenErrors[0].ID != "err-a-1" {
		t.Errorf("open error = %+v", res.History.OpenErrors[0])
	}
	for _, u := range res.Unknowns {
		if strings.Contains(u, "belum ada") || strings.Contains(u, "tidak") {
			t.Logf("unknown: %s", u)
		}
	}

	// Budget default dari model proyek (8000), hash terpasang, packs terisi.
	if res.Budget.MaxTokens != 8000 {
		t.Errorf("max_tokens = %d, want 8000 (context_budget model proyek)", res.Budget.MaxTokens)
	}
	if res.Budget.UsedTokens <= 0 || res.Budget.UsedTokens > res.Budget.MaxTokens {
		t.Errorf("used_tokens = %d (max %d)", res.Budget.UsedTokens, res.Budget.MaxTokens)
	}
	if res.Budget.Packs != 1 || len(res.Packs) != 1 || res.Budget.Omitted == nil || len(res.Budget.Omitted) != 0 {
		t.Errorf("budget = %+v packs=%+v", res.Budget, res.Packs)
	}
	if !strings.HasPrefix(res.ContextHash, "sha256:") || len(res.ContextHash) != len("sha256:")+64 {
		t.Errorf("context_hash = %q", res.ContextHash)
	}
	if res.Packs[0].ContextHash != res.ContextHash || res.Packs[0].Index != 1 {
		t.Errorf("packs[0] = %+v", res.Packs[0])
	}

	// Persist ke context_packs.
	var dbHash, dbJSON string
	var dbTokens, dbPacks int
	if err := f.d.QueryRowContext(ctx,
		`SELECT context_hash, context_json, tokens, packs FROM context_packs WHERE project_id = ?`, f.projectA).
		Scan(&dbHash, &dbJSON, &dbTokens, &dbPacks); err != nil {
		t.Fatalf("query context_packs: %v", err)
	}
	if dbHash != res.ContextHash || dbJSON != raw || dbTokens != res.Budget.UsedTokens || dbPacks != 1 {
		t.Errorf("context_packs = hash %s tokens %d packs %d; res hash %s tokens %d packs %d",
			dbHash, dbTokens, dbPacks, res.ContextHash, res.Budget.UsedTokens, res.Budget.Packs)
	}
	var taskType string
	_ = f.d.QueryRowContext(ctx, `SELECT task_type FROM context_packs WHERE project_id = ?`, f.projectA).Scan(&taskType)
	if taskType != "modify_ui" {
		t.Errorf("task_type = %q", taskType)
	}
}

func TestCompileDeterministic(t *testing.T) {
	f := seedFullFixture(t)
	ctx := stdctx.Background()
	req := compileReq(f.projectA)
	a, err := f.c.Compile(ctx, req)
	if err != nil {
		t.Fatalf("Compile #1: %v", err)
	}
	b, err := f.c.Compile(ctx, req)
	if err != nil {
		t.Fatalf("Compile #2: %v", err)
	}
	if a.ContextHash != b.ContextHash {
		t.Fatalf("hash berbeda: %s vs %s", a.ContextHash, b.ContextHash)
	}
	ja, _ := CanonicalJSON(a)
	jb, _ := CanonicalJSON(b)
	if ja != jb {
		t.Fatalf("canonical JSON berbeda:\n%s\n---\n%s", ja, jb)
	}
	if a.Budget.UsedTokens != b.Budget.UsedTokens {
		t.Errorf("used_tokens berbeda: %d vs %d", a.Budget.UsedTokens, b.Budget.UsedTokens)
	}
}

func TestCompileIsolationAcrossProjects(t *testing.T) {
	f := seedFullFixture(t)
	ctx := stdctx.Background()
	res, err := f.c.Compile(ctx, compileReq(f.projectA))
	if err != nil {
		t.Fatalf("Compile A: %v", err)
	}
	raw, _ := CanonicalJSON(res)
	for _, marker := range []string{"Proyek Rahasia B", "SECRET_B_CONTENT", "SECRET_B_IDEA", "ADR-B-001", "dec-b-locked", "Rahasia B"} {
		if strings.Contains(raw, marker) {
			t.Errorf("konteks proyek A membocorkan data proyek B: %s", marker)
		}
	}

	// Seleksi node milik proyek B dari proyek A → tidak ditemukan, jadi unknown.
	req := compileReq(f.projectA)
	req.NodeKey = "b-rahasia-01"
	req.PageID = "page-b-1"
	resB, err := f.c.Compile(ctx, req)
	if err != nil {
		t.Fatalf("Compile A dengan pilihan proyek B: %v", err)
	}
	if resB.Selection != nil {
		t.Errorf("selection lintas proyek tidak boleh terisi: %+v", resB.Selection)
	}
	rawB, _ := CanonicalJSON(resB)
	if strings.Contains(rawB, "Rahasia B") || strings.Contains(rawB, "SECRET_B") || strings.Contains(rawB, "ADR-B-001") || strings.Contains(rawB, "dec-b-locked") {
		t.Errorf("konteks membocorkan data node proyek B: %s", rawB)
	}
	joined := strings.Join(resB.Unknowns, "|")
	if !strings.Contains(joined, "b-rahasia-01") && !strings.Contains(joined, "halaman") {
		t.Errorf("unknowns harus menyebut pilihan yang tidak ditemukan: %v", resB.Unknowns)
	}
}

func TestCompileBudgetResolution(t *testing.T) {
	f := seedFullFixture(t)
	ctx := stdctx.Background()

	res, err := f.c.Compile(ctx, compileReq(f.projectA))
	if err != nil {
		t.Fatalf("Compile default model: %v", err)
	}
	if res.Budget.MaxTokens != 8000 {
		t.Errorf("default model budget = %d, want 8000", res.Budget.MaxTokens)
	}

	req := compileReq(f.projectA)
	req.MaxTokens = 12000
	res, err = f.c.Compile(ctx, req)
	if err != nil {
		t.Fatalf("Compile override: %v", err)
	}
	if res.Budget.MaxTokens != 12000 {
		t.Errorf("override max_tokens = %d, want 12000", res.Budget.MaxTokens)
	}

	execExec(t, f.d, `DELETE FROM project_settings WHERE project_id = ? AND key = 'ai.default_model_id'`, f.projectA)
	res, err = f.c.Compile(ctx, compileReq(f.projectA))
	if err != nil {
		t.Fatalf("Compile fallback: %v", err)
	}
	if res.Budget.MaxTokens != DefaultMaxTokens {
		t.Errorf("fallback max_tokens = %d, want %d", res.Budget.MaxTokens, DefaultMaxTokens)
	}
}

func TestCompileOmittedRecordedWhenBudgetTight(t *testing.T) {
	f := seedFullFixture(t)
	ctx := stdctx.Background()
	// Hapus riwayat dulu untuk mengukur ukuran core.
	execExec(t, f.d, `DELETE FROM architecture_chats WHERE project_id = ?`, f.projectA)
	execExec(t, f.d, `DELETE FROM debug_logs WHERE project_id = ?`, f.projectA)
	execExec(t, f.d, `DELETE FROM ai_tasks WHERE project_id = ?`, f.projectA)
	core, err := f.c.Compile(ctx, compileReq(f.projectA))
	if err != nil {
		t.Fatalf("Compile core: %v", err)
	}
	coreUsed := core.Budget.UsedTokens

	// Tambahkan riwayat besar yang tidak mungkin muat dalam sisa budget.
	big := strings.Repeat("riwayat panjang ", 400) // dipotong ke maxChatMessageLen (~500 token)
	execExec(t, f.d, `INSERT INTO architecture_chats(id, project_id, role, content, created_at) VALUES ('chat-big', ?, 'assistant', ?, ?)`, f.projectA, big, f.now)

	req := compileReq(f.projectA)
	req.MaxTokens = coreUsed
	res, err := f.c.Compile(ctx, req)
	if err != nil {
		t.Fatalf("Compile tight: %v", err)
	}
	raw, _ := CanonicalJSON(res)
	validateAgainstContextSchema(t, raw)
	verifyContextHash(t, raw)
	if res.Budget.Packs != 1 {
		t.Errorf("packs = %d, want 1 (item terlalu besar untuk pack tambahan)", res.Budget.Packs)
	}
	if res.History != nil {
		t.Errorf("history harus dikeluarkan dari pack: %+v", res.History)
	}
	if len(res.Budget.Omitted) == 0 {
		t.Fatalf("budget.omitted harus mencatat yang dibuang: %+v", res.Budget)
	}
	found := false
	for _, o := range res.Budget.Omitted {
		if o.Section == "history" && o.Reason == "budget" {
			found = true
		}
	}
	if !found {
		t.Errorf("omitted = %+v, want section history reason budget", res.Budget.Omitted)
	}
	if res.Budget.UsedTokens > res.Budget.MaxTokens {
		t.Errorf("used_tokens %d > max_tokens %d", res.Budget.UsedTokens, res.Budget.MaxTokens)
	}
	// P0/P1 tetap ada.
	if res.Architecture == nil || len(res.Architecture.Decisions) == 0 || res.Selection == nil {
		t.Errorf("bagian P0/P1 tidak boleh hilang: arch=%v selection=%v", res.Architecture, res.Selection)
	}

	// Dengan budget cukup, history masuk.
	req.MaxTokens = 16000
	full, err := f.c.Compile(ctx, req)
	if err != nil {
		t.Fatalf("Compile longgar: %v", err)
	}
	if full.History == nil || len(full.History.ChatMessages) != 1 {
		t.Errorf("history harus masuk saat budget cukup: %+v", full.History)
	}
	if len(full.Budget.Omitted) != 0 {
		t.Errorf("omitted saat budget cukup = %+v", full.Budget.Omitted)
	}
}

func TestCompileCoreOverflowReturnsBudgetError(t *testing.T) {
	f := seedFullFixture(t)
	ctx := stdctx.Background()
	req := compileReq(f.projectA)
	req.MaxTokens = 20
	_, err := f.c.Compile(ctx, req)
	if err == nil {
		t.Fatal("P0/P1 melebihi budget harus error")
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.CodeAICtxBudget {
		t.Fatalf("err = %v, want %s", err, apperr.CodeAICtxBudget)
	}
	var count int
	_ = f.d.QueryRowContext(ctx, `SELECT COUNT(*) FROM context_packs WHERE project_id = ?`, f.projectA).Scan(&count)
	if count != 0 {
		t.Errorf("error budget tidak boleh mempersist context_packs: %d", count)
	}
}

func TestCompileMultiPackSplitsRelevantFiles(t *testing.T) {
	f := seedFullFixture(t)
	ctx := stdctx.Background()
	// Hapus riwayat agar budget terfokus ke file.
	execExec(t, f.d, `DELETE FROM architecture_chats WHERE project_id = ?`, f.projectA)
	execExec(t, f.d, `DELETE FROM debug_logs WHERE project_id = ?`, f.projectA)
	execExec(t, f.d, `DELETE FROM ai_tasks WHERE project_id = ?`, f.projectA)
	// Hanya file relevan (mengandung token halaman "produk").
	execExec(t, f.d, `DELETE FROM file_index WHERE project_id = ?`, f.projectA)
	core, err := f.c.Compile(ctx, compileReq(f.projectA))
	if err != nil {
		t.Fatalf("Compile core: %v", err)
	}
	coreUsed := core.Budget.UsedTokens

	content := strings.Repeat("x", 1200) // ~300 token + overhead
	for _, name := range []string{"a", "b", "c"} {
		rel := "src/produk/" + name + ".ts"
		writeFile(t, filepath.Join(f.ws, "src", "produk", name+".ts"), content+"-"+name)
		execExec(t, f.d, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at) VALUES (?, ?, ?, ?, ?, 'typescript', ?)`,
			"fi-"+name, f.projectA, rel, sha256Hex(content+"-"+name), len(content)+2, f.now)
	}

	req := compileReq(f.projectA)
	req.MaxTokens = coreUsed + 520
	execExec(t, f.d, `DELETE FROM context_packs WHERE project_id = ?`, f.projectA)
	res, err := f.c.Compile(ctx, req)
	if err != nil {
		t.Fatalf("Compile multipack: %v", err)
	}
	if res.Budget.Packs < 2 {
		t.Fatalf("packs = %d, want >= 2 (used=%d max=%d)", res.Budget.Packs, res.Budget.UsedTokens, res.Budget.MaxTokens)
	}
	if len(res.Packs) != res.Budget.Packs {
		t.Fatalf("len(Packs) = %d, budget.packs = %d", len(res.Packs), res.Budget.Packs)
	}
	if res.SourceContext == nil || len(res.SourceContext.Files) == 0 {
		t.Fatalf("pack pertama harus memuat minimal satu file: %+v", res.SourceContext)
	}
	for i, p := range res.Packs {
		if p.Index != i+1 || p.ContextHash == "" {
			t.Errorf("pack[%d] = %+v", i, p)
		}
		validateAgainstContextSchema(t, p.JSON)
		verifyContextHash(t, p.JSON)
		m := decodeJSONMap(t, p.JSON)
		budget, _ := m["budget"].(map[string]any)
		if fmt.Sprint(budget["packs"]) != fmt.Sprint(res.Budget.Packs) {
			t.Errorf("pack %d budget.packs = %v, want %d", i+1, budget["packs"], res.Budget.Packs)
		}
		// Setiap pack tetap memuat locked decision.
		if !strings.Contains(p.JSON, "ADR-001") {
			t.Errorf("pack %d tidak memuat locked decision", i+1)
		}
		if len(p.JSON) == 0 {
			t.Errorf("pack %d JSON kosong", i+1)
		}
	}
	// File terdistribusi lintas pack: pack 1 tidak memuat semua file.
	if strings.Count(res.Packs[0].JSON, "src/produk/a.ts") != 1 || strings.Contains(res.Packs[0].JSON, "src/produk/b.ts") {
		t.Errorf("distribusi pack 1 tidak sesuai: %s", res.Packs[0].JSON)
	}
	var persisted, total int
	_ = f.d.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(MAX(packs),0) FROM context_packs WHERE project_id = ?`, f.projectA).Scan(&persisted, &total)
	if persisted != res.Budget.Packs || total != res.Budget.Packs {
		t.Errorf("context_packs rows=%d max(packs)=%d, want %d", persisted, total, res.Budget.Packs)
	}
}

func TestCompileFileLimitsAndPathTraversal(t *testing.T) {
	f := seedFullFixture(t)
	ctx := stdctx.Background()

	// Path traversal di file_index harus diabaikan.
	outside := filepath.Join(filepath.Dir(f.ws), "outside.txt")
	writeFile(t, outside, "OUTSIDE_SECRET")
	execExec(t, f.d, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at) VALUES (?, ?, ?, ?, ?, 'text', ?)`,
		"fi-evil", f.projectA, "../outside.txt", sha256Hex("OUTSIDE_SECRET"), 14, f.now)
	// File relevan besar untuk diuji pemotongan.
	bigContent := strings.Repeat("y", 200)
	writeFile(t, filepath.Join(f.ws, "src", "produk", "big.ts"), bigContent)
	execExec(t, f.d, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at) VALUES (?, ?, ?, ?, ?, 'typescript', ?)`,
		"fi-big", f.projectA, "src/produk/big.ts", sha256Hex(bigContent), len(bigContent), f.now)

	f.c.maxFileBytes = 32
	res, err := f.c.Compile(ctx, compileReq(f.projectA))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	raw, _ := CanonicalJSON(res)
	if strings.Contains(raw, "OUTSIDE_SECRET") {
		t.Error("path di luar workspace tidak boleh dibaca atau dikirim")
	}
	for _, sf := range res.SourceContext.Files {
		if strings.Contains(sf.Path, "outside") {
			t.Errorf("file di luar workspace ikut terkirim: %+v", sf)
		}
	}
	joinedUnknowns := strings.Join(res.Unknowns, "|")
	if !strings.Contains(joinedUnknowns, "di luar folder") {
		t.Errorf("unknowns harus mencatat path ditolak: %v", res.Unknowns)
	}
	var big *SourceFile
	for i := range res.SourceContext.Files {
		if res.SourceContext.Files[i].Path == "src/produk/big.ts" {
			big = &res.SourceContext.Files[i]
		}
	}
	if big == nil {
		t.Fatalf("file big.ts tidak ditemukan: %+v", res.SourceContext.Files)
	}
	if len(big.Content) != 32 || !big.Truncated {
		t.Errorf("pemotongan file gagal: len=%d truncated=%v", len(big.Content), big.Truncated)
	}
	if big.SHA256 != sha256Hex(big.Content) {
		t.Errorf("sha256 = %s, want hash isi yang dikirim %s", big.SHA256, sha256Hex(big.Content))
	}

	// Batas total ukuran file dicatat sebagai omitted.
	f.c.maxFileBytes = 1024
	f.c.maxTotalSourceBytes = 40
	res2, err := f.c.Compile(ctx, compileReq(f.projectA))
	if err != nil {
		t.Fatalf("Compile total limit: %v", err)
	}
	foundSizeLimit := false
	for _, o := range res2.Budget.Omitted {
		if o.Section == "source_context.files" && o.Reason == "size_limit" {
			foundSizeLimit = true
		}
	}
	if !foundSizeLimit {
		t.Errorf("omitted = %+v, want source_context.files size_limit", res2.Budget.Omitted)
	}
}

func TestCompileGitStatusAndUnknowns(t *testing.T) {
	f := seedFullFixture(t)
	ctx := stdctx.Background()

	// git status clean digambar sebagai "clean".
	f.c.gitStatus = func(stdctx.Context, string) (string, error) { return "   \n", nil }
	res, err := f.c.Compile(ctx, compileReq(f.projectA))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.SourceContext == nil || res.SourceContext.GitStatus != "clean" {
		t.Errorf("git_status = %+v, want clean", res.SourceContext)
	}

	// Folder tanpa .git → unknown, helper tidak dipanggil.
	if err := os.RemoveAll(filepath.Join(f.ws, ".git")); err != nil {
		t.Fatalf("remove .git: %v", err)
	}
	called := false
	f.c.gitStatus = func(stdctx.Context, string) (string, error) { called = true; return "x", nil }
	res2, err := f.c.Compile(ctx, compileReq(f.projectA))
	if err != nil {
		t.Fatalf("Compile tanpa git: %v", err)
	}
	if called {
		t.Error("git status tidak boleh dijalankan bila .git tidak ada")
	}
	if res2.SourceContext != nil && res2.SourceContext.GitStatus != "" {
		t.Errorf("git_status harus kosong tanpa repo: %+v", res2.SourceContext)
	}
	joined := strings.Join(res2.Unknowns, "|")
	if !strings.Contains(joined, "git") && !strings.Contains(joined, "Git") {
		t.Errorf("unknowns harus mencatat git tidak tersedia: %v", res2.Unknowns)
	}
}

func TestCompileMissingImportantDataReportedInUnknowns(t *testing.T) {
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	seedBaseProject(t, d, "proj-kosong", "Proyek Kosong", "", now)
	c := New(d, nil)
	res, err := c.Compile(stdctx.Background(), CompileRequest{
		ProjectID: "proj-kosong", TaskType: "general", Instruction: "Apa saja?", Language: "en",
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	raw, _ := CanonicalJSON(res)
	validateAgainstContextSchema(t, raw)
	verifyContextHash(t, raw)
	if res.Language != "en" {
		t.Errorf("language = %q", res.Language)
	}
	if res.Architecture != nil || res.DesignSystem != nil || res.SourceContext != nil || res.History != nil {
		t.Errorf("section kosong tidak boleh dikirim: %+v", res)
	}
	joined := strings.Join(res.Unknowns, "|")
	for _, want := range []string{"idea", "requirements", "keputusan", "token", "folder"} {
		if !strings.Contains(strings.ToLower(joined), want) {
			t.Errorf("unknowns tidak menyebut %q: %v", want, res.Unknowns)
		}
	}
	if res.Budget.MaxTokens != DefaultMaxTokens {
		t.Errorf("default max_tokens = %d, want %d", res.Budget.MaxTokens, DefaultMaxTokens)
	}
}

func TestCompileUnknownProjectAndInvalidInput(t *testing.T) {
	f := seedFullFixture(t)
	ctx := stdctx.Background()
	if _, err := f.c.Compile(ctx, CompileRequest{ProjectID: "tidak-ada", TaskType: "general"}); err == nil {
		t.Fatal("proyek tidak ada harus error")
	} else if apperr.From(err).Code != apperr.CodeDBNotFound {
		t.Errorf("code = %q", apperr.From(err).Code)
	}
	req := compileReq(f.projectA)
	req.Language = "x"
	if _, err := f.c.Compile(ctx, req); err == nil {
		t.Fatal("bahasa tidak valid harus error")
	} else if apperr.From(err).Code != apperr.CodeValInvalid {
		t.Errorf("code = %q", apperr.From(err).Code)
	}
	req = compileReq(f.projectA)
	req.MaxTokens = -5
	if _, err := f.c.Compile(ctx, req); err == nil {
		t.Fatal("MaxTokens negatif harus error")
	} else if apperr.From(err).Code != apperr.CodeValInvalid {
		t.Errorf("code = %q", apperr.From(err).Code)
	}
}

func TestCanonicalJSONJCS(t *testing.T) {
	input := map[string]any{
		"b": "nilai \"kutip\"\nbaris",
		"a": []any{json.Number("2"), json.Number("10"), true, nil},
		"c": map[string]any{"z": 1, "y": "é"},
	}
	got, err := CanonicalJSON(input)
	if err != nil {
		t.Fatalf("CanonicalJSON: %v", err)
	}
	want := `{"a":[2,10,true,null],"b":"nilai \"kutip\"\nbaris","c":{"y":"é","z":1}}`
	if got != want {
		t.Fatalf("canonical = %s\nwant      = %s", got, want)
	}
	// Control char U+0001 di-escape \u0001 huruf kecil.
	got2, err := CanonicalJSON(map[string]any{"x": "\u0001"})
	if err != nil {
		t.Fatalf("CanonicalJSON control: %v", err)
	}
	if got2 != `{"x":"\u0001"}` {
		t.Errorf("control = %s", got2)
	}
}

func TestRunGitStatusHelper(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git tidak tersedia di PATH")
	}
	dir := t.TempDir()
	cmd := exec.Command("git", "-C", dir, "init")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("git init gagal: %v %s", err, out)
	}
	out, err := runGitStatus(stdctx.Background(), dir)
	if err != nil {
		t.Fatalf("runGitStatus clean: %v", err)
	}
	if strings.TrimSpace(out) != "" {
		t.Errorf("repo baru harus bersih: %q", out)
	}
	writeFile(t, filepath.Join(dir, "baru.txt"), "x")
	out, err = runGitStatus(stdctx.Background(), dir)
	if err != nil {
		t.Fatalf("runGitStatus dirty: %v", err)
	}
	if !strings.Contains(out, "baru.txt") {
		t.Errorf("status dirty = %q, harus menyebut baru.txt", out)
	}
}

func TestCompileSourceSymlinkEscapeIgnored(t *testing.T) {
	f := seedFullFixture(t)
	ctx := stdctx.Background()
	outsideDir := t.TempDir()
	writeFile(t, filepath.Join(outsideDir, "outside.txt"), "SYMLINK_SECRET")
	link := filepath.Join(f.ws, "src", "produk", "link")
	if err := os.Symlink(outsideDir, link); err != nil {
		cmd := exec.Command("cmd", "/c", "mklink", "/J", link, outsideDir)
		if out, jerr := cmd.CombinedOutput(); jerr != nil {
			t.Skipf("symlink/junction tidak tersedia: %v / %v: %s", err, jerr, out)
		}
	}
	defer os.Remove(link)
	rel := "src/produk/link/outside.txt"
	execExec(t, f.d, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at) VALUES (?, ?, ?, ?, ?, 'text', ?)`,
		"fi-link", f.projectA, rel, sha256Hex("SYMLINK_SECRET"), 14, f.now)

	res, err := f.c.Compile(ctx, compileReq(f.projectA))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	raw, _ := CanonicalJSON(res)
	if strings.Contains(raw, "SYMLINK_SECRET") {
		t.Fatal("file di luar workspace lewat symlink/junction induk tidak boleh dibaca")
	}
	for _, sf := range res.SourceContext.Files {
		if strings.Contains(sf.Path, "outside.txt") {
			t.Errorf("file di luar workspace terkirim: %+v", sf)
		}
	}
	if !strings.Contains(strings.Join(res.Unknowns, "|"), "di luar folder") {
		t.Errorf("unknowns harus mencatat path symlink ditolak: %v", res.Unknowns)
	}
}

func TestCompileCrossProjectReferencesIgnored(t *testing.T) {
	f := seedFullFixture(t)
	ctx := stdctx.Background()
	execExec(t, f.d, `INSERT INTO api_endpoints(id, project_id, method, route, summary, status, version, created_at, updated_at)
		VALUES ('ep-foreign', ?, 'GET', '/api/rahasia-b', 'Rahasia B', 'draft', 1, ?, ?)`, f.projectB, f.now, f.now)
	execExec(t, f.d, `UPDATE backend_bindings SET endpoint_id = 'ep-foreign' WHERE id = 'bind-a-1'`)
	execExec(t, f.d, `INSERT INTO ui_node_relationships(id, project_id, from_node_id, to_node_id, relation, created_at)
		VALUES ('rel-foreign', ?, 'node-a-1', 'node-b-1', 'sibling', ?)`, f.projectA, f.now)

	res, err := f.c.Compile(ctx, compileReq(f.projectA))
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	raw, _ := CanonicalJSON(res)
	if strings.Contains(raw, "/api/rahasia-b") || strings.Contains(raw, "node-b-1") {
		t.Fatalf("referensi lintas proyek bocor ke konteks: %s", raw)
	}
	for _, b := range res.BackendBindings {
		if b.ID == "bind-a-1" && (b.EndpointID != "" || b.Method != "" || b.Route != "") {
			t.Errorf("endpoint proyek lain tidak boleh memperkaya binding: %+v", b)
		}
	}
	for _, s := range res.UISpecifications {
		if s.ID == "rel-foreign" {
			t.Errorf("relasi lintas proyek tidak boleh dikirim: %+v", s)
		}
	}
}

func TestCompileApprovedDecisionsBudgetedNotCore(t *testing.T) {
	f := seedFullFixture(t)
	ctx := stdctx.Background()
	baseRes, err := f.c.Compile(ctx, compileReq(f.projectA))
	if err != nil {
		t.Fatalf("Compile baseline: %v", err)
	}
	baseUsed := baseRes.Budget.UsedTokens

	bigDesc := strings.Repeat("keputusan panjang ", 600)
	execExec(t, f.d, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, description, rationale, alternatives_json, status, version, created_at, updated_at, approved_at, locked_at)
		VALUES ('dec-a-big', ?, 'ADR-004', 'Keputusan Besar', ?, 'Terlalu panjang', '[]', 'approved', 1, ?, ?, ?, NULL)`,
		f.projectA, bigDesc, f.now, f.now, f.now)

	req := compileReq(f.projectA)
	req.MaxTokens = baseUsed + 50
	res, err := f.c.Compile(ctx, req)
	if err != nil {
		t.Fatalf("approved decision yang besar tidak boleh memicu MF-AI-CTX_BUDGET: %v", err)
	}
	raw, _ := CanonicalJSON(res)
	validateAgainstContextSchema(t, raw)
	verifyContextHash(t, raw)
	if res.Architecture == nil || !res.Architecture.Locked {
		t.Fatalf("architecture locked harus tetap ada di core: %+v", res.Architecture)
	}
	foundLocked := false
	for _, d := range res.Architecture.Decisions {
		if d.ID == "dec-a-locked" {
			foundLocked = true
		}
		if d.ID == "dec-a-big" {
			t.Errorf("approved decision besar tidak boleh masuk pack saat budget sempit")
		}
	}
	if !foundLocked {
		t.Errorf("locked decision hilang dari core: %+v", res.Architecture.Decisions)
	}
	omittedFound := false
	for _, o := range res.Budget.Omitted {
		if o.Section == "architecture" && o.Reason == "budget" {
			omittedFound = true
		}
	}
	if !omittedFound {
		t.Errorf("approved decision yang dibuang harus tercatat di omitted: %+v", res.Budget.Omitted)
	}
}
