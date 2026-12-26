package architecture

import (
	"encoding/json"
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

func (e *testEnv) seedExportFixture(t *testing.T, projectID string) {
	t.Helper()
	now := db.NowUTC()
	if _, err := e.db.ExecContext(e.ctx, `UPDATE projects SET description = 'Toko daring untuk UMKM' WHERE id = ?`, projectID); err != nil {
		t.Fatalf("update project desc: %v", err)
	}
	e.insertRaw(t, `INSERT INTO project_settings(id, project_id, key, value_json, updated_at) VALUES (?, ?, 'initial_stack', ?, ?)`,
		db.NewID(), projectID, `"Go + Wails + Vue"`, now)
	e.insertRaw(t, `INSERT INTO project_folders(id, project_id, path, kind, is_active, is_network, created_at, updated_at)
		VALUES (?, ?, 'D:/Proyek/toko', 'created', 1, 0, ?, ?)`, db.NewID(), projectID, now, now)
	e.insertRaw(t, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at)
		VALUES (?, ?, 'main.go', 'abc', 10, 'go', ?)`, db.NewID(), projectID, now)
	e.insertRaw(t, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at)
		VALUES (?, ?, 'src/app.ts', 'def', 20, 'typescript', ?)`, db.NewID(), projectID, now)
	e.insertRaw(t, `INSERT INTO database_schemas(id, project_id, table_name, description, created_at, updated_at)
		VALUES ('sch1', ?, 'products', 'Tabel produk', ?, ?)`, projectID, now, now)
	e.insertRaw(t, `INSERT INTO database_columns(id, project_id, schema_id, column_name, data_type, nullable, is_locked, notes, position, created_at, updated_at)
		VALUES ('col1', ?, 'sch1', 'id', 'INTEGER', 0, 1, 'primary key', 1, ?, ?)`, projectID, now, now)
	e.insertRaw(t, `INSERT INTO database_columns(id, project_id, schema_id, column_name, data_type, nullable, is_locked, notes, position, created_at, updated_at)
		VALUES ('col2', ?, 'sch1', 'name', 'TEXT', 0, 0, '', 2, ?, ?)`, projectID, now, now)
	e.insertRaw(t, `INSERT INTO api_endpoints(id, project_id, method, route, summary, description, status, version, created_at, updated_at)
		VALUES ('ep1', ?, 'GET', '/api/v1/products', 'Daftar produk', '', 'locked', 1, ?, ?)`, projectID, now, now)
}

func TestExportArchitectureMarkdown(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko Online")
	env.seedExportFixture(t, projectID)

	if _, err := env.svc.CreateDecision(env.ctx, projectID, DecisionInput{
		Title: "Pakai SQLite", Description: "Database lokal", Rationale: "Ringan dan andal",
		Alternatives: []string{"PostgreSQL", "MySQL"},
	}); err != nil {
		t.Fatalf("create decision: %v", err)
	}
	if _, err := env.svc.GetDocuments(env.ctx, projectID); err != nil {
		t.Fatalf("GetDocuments: %v", err)
	}
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDecisions); err != nil {
		t.Fatalf("approve decisions: %v", err)
	}
	setDraftDocContent(t, env, projectID, DocTabStructure, `{"summary":"Struktur","entries":[
		{"path":"internal/auth","type":"folder","description":"Auth"}
	],"modules":[
		{"key":"auth","name":"Auth","folder":"internal/auth","description":"Autentikasi","responsibility":"Verifikasi pengguna","dependsOn":[]}
	]}`)
	setDraftDocContent(t, env, projectID, DocTabDBDiagram, dbDiagramValid)
	if _, err := env.svc.ApproveDocument(env.ctx, projectID, DocTabDBDiagram); err != nil {
		t.Fatalf("approve db diagram: %v", err)
	}
	if _, err := env.svc.CreateDiagram(env.ctx, projectID, DiagramInput{
		Title: "Alur login", Source: "graph TD\n  A-->B",
	}); err != nil {
		t.Fatalf("create legacy diagram: %v", err)
	}

	res, err := env.svc.ExportArchitecture(env.ctx, projectID, " Markdown ")
	if err != nil {
		t.Fatalf("ExportArchitecture markdown: %v", err)
	}
	if res.Format != "markdown" {
		t.Errorf("Format = %q", res.Format)
	}
	if res.Filename != "arsitektur-toko-online.md" {
		t.Errorf("Filename = %q, want arsitektur-toko-online.md", res.Filename)
	}
	md := res.Content
	for _, want := range []string{
		"# Arsitektur Proyek — Toko Online",
		"- **Project ID**: " + projectID,
		"Toko daring untuk UMKM",
		"## Technology Stack",
		"Go + Wails + Vue",
		"## Dokumen Arsitektur",
		"### Keputusan",
		"#### ADR-001 — Pakai SQLite",
		"- **Key**: `pakai-sqlite",
		"- **Status**: **FINAL**",
		"- **Versi**: 1",
		"Database lokal", "Ringan dan andal", "- PostgreSQL", "- MySQL",
		"### Struktur Folder & Modul",
		"- **Status**: **DRAFT**",
		"`internal/auth` (folder)",
		"#### Auth (key: auth)",
		"Verifikasi pengguna",
		"### Diagram DB",
		"erDiagram",
		"## Diagram Lain",
		"### Alur login (mermaid)",
		"A-->B",
		"## Struktur Folder", "D:/Proyek/toko", "`main.go` (go)", "`src/app.ts` (typescript)",
		"## Database Schema", "### products", "| id | INTEGER | tidak | ya | primary key |",
		"## API", "### GET /api/v1/products", "Daftar produk",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown tidak memuat %q", want)
		}
	}
	for _, unwanted := range []string{
		"## Keputusan Arsitektur", "## Modul", "## Diagram\n",
	} {
		if strings.Contains(md, unwanted) {
			t.Errorf("markdown masih memuat heading duplikat %q", unwanted)
		}
	}
}

func TestExportArchitectureJSONAndEmpty(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko Online")
	env.seedExportFixture(t, projectID)
	d1, err := env.svc.CreateDecision(env.ctx, projectID, DecisionInput{
		Title: "Pakai SQLite", Alternatives: []string{"PostgreSQL"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := env.svc.SetDecisionStatus(env.ctx, projectID, d1.ID, DecisionApproved); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := env.svc.SetDecisionStatus(env.ctx, projectID, d1.ID, DecisionLocked); err != nil {
		t.Fatalf("lock: %v", err)
	}
	if _, err := env.svc.CreateModule(env.ctx, projectID, ModuleInput{Name: "Auth", DependsOn: []string{"Core"}}); err != nil {
		t.Fatalf("module: %v", err)
	}
	if _, err := env.svc.CreateDiagram(env.ctx, projectID, DiagramInput{Title: "Alur", Source: "graph TD"}); err != nil {
		t.Fatalf("diagram: %v", err)
	}

	res, err := env.svc.ExportArchitecture(env.ctx, projectID, "json")
	if err != nil {
		t.Fatalf("ExportArchitecture json: %v", err)
	}
	if res.Format != "json" || res.Filename != "arsitektur-toko-online.json" {
		t.Errorf("metadata export = %+v", res)
	}
	var data ExportData
	if err := json.Unmarshal([]byte(res.Content), &data); err != nil {
		t.Fatalf("JSON tidak valid: %v", err)
	}
	if data.ExportedAt == "" || data.Project.ID != projectID || data.Project.Name != "Toko Online" ||
		data.Project.Description != "Toko daring untuk UMKM" {
		t.Errorf("project/exportedAt = %+v", data)
	}
	if data.Stack != "Go + Wails + Vue" {
		t.Errorf("stack = %q", data.Stack)
	}
	if len(data.Decisions) != 1 || data.Decisions[0].DecisionCode != "ADR-001" ||
		data.Decisions[0].Status != DecisionLocked || data.Decisions[0].LockedAt == "" ||
		len(data.Decisions[0].Alternatives) != 1 || data.Decisions[0].Alternatives[0] != "PostgreSQL" {
		t.Errorf("decisions = %+v", data.Decisions)
	}
	if len(data.Modules) != 1 || data.Modules[0].Name != "Auth" {
		t.Errorf("modules = %+v", data.Modules)
	}
	if data.Folder.Path != "D:/Proyek/toko" || len(data.Folder.Files) != 2 || data.Folder.Files[0].RelPath != "main.go" {
		t.Errorf("folder = %+v", data.Folder)
	}
	if len(data.DatabaseSchemas) != 1 || data.DatabaseSchemas[0].TableName != "products" ||
		len(data.DatabaseSchemas[0].Columns) != 2 || data.DatabaseSchemas[0].Columns[0].Name != "id" ||
		!data.DatabaseSchemas[0].Columns[0].Locked {
		t.Errorf("schemas = %+v", data.DatabaseSchemas)
	}
	if len(data.APIEndpoints) != 1 || data.APIEndpoints[0].Method != "GET" || data.APIEndpoints[0].Route != "/api/v1/products" {
		t.Errorf("api = %+v", data.APIEndpoints)
	}
	if len(data.Diagrams) != 1 || data.Diagrams[0].Title != "Alur" {
		t.Errorf("diagrams = %+v", data.Diagrams)
	}
	if len(data.ArchitectureDocuments) != 3 {
		t.Fatalf("architectureDocuments = %d, want 3", len(data.ArchitectureDocuments))
	}
	wantTabs := []string{DocTabDecisions, DocTabStructure, DocTabDBDiagram}
	for i, d := range data.ArchitectureDocuments {
		if d.Tab != wantTabs[i] || d.Version != 1 || d.Status != DocStatusDraft || len(d.Content) == 0 {
			t.Errorf("architectureDocuments[%d] = %+v", i, d)
		}
	}

	// Proyek kosong: semua bagian tetap ada, array JSON [] bukan null.
	empty := env.createProject(t, "Kosong")
	emptyRes, err := env.svc.ExportArchitecture(env.ctx, empty, "markdown")
	if err != nil {
		t.Fatalf("export kosong markdown: %v", err)
	}
	for _, want := range []string{
		"_Belum ada catatan stack._", "_Belum ada keputusan arsitektur._",
		"_Belum ada entri folder._", "_Belum ada modul._", "_Belum ada diagram database._",
		"_Belum ada folder workspace._", "_Belum ada skema database._", "_Belum ada endpoint API._",
	} {
		if !strings.Contains(emptyRes.Content, want) {
			t.Errorf("export kosong tidak memuat %q", want)
		}
	}
	if strings.Contains(emptyRes.Content, "## Diagram Lain") {
		t.Error("Diagram Lain tidak boleh muncul bila tidak ada diagram legacy")
	}
	emptyJSON, err := env.svc.ExportArchitecture(env.ctx, empty, "json")
	if err != nil {
		t.Fatalf("export kosong json: %v", err)
	}
	for _, want := range []string{`"decisions": []`, `"modules": []`, `"databaseSchemas": []`, `"apiEndpoints": []`, `"diagrams": []`, `"files": []`, `"columns": []`, `"architectureDocuments": [`} {
		if want == `"columns": []` {
			continue // kolom hanya ada di dalam schema
		}
		if !strings.Contains(emptyJSON.Content, want) {
			t.Errorf("json kosong tidak memuat %s", want)
		}
	}
	var emptyData ExportData
	if err := json.Unmarshal([]byte(emptyJSON.Content), &emptyData); err != nil {
		t.Fatalf("json kosong invalid: %v", err)
	}
	if emptyData.Decisions == nil || emptyData.Modules == nil || emptyData.Folder.Files == nil || emptyData.ArchitectureDocuments == nil {
		t.Errorf("slice JSON kosong harus [] bukan null: %+v", emptyData)
	}
	if len(emptyData.ArchitectureDocuments) != 3 {
		t.Errorf("architectureDocuments kosong = %d, want 3 draft", len(emptyData.ArchitectureDocuments))
	}
}

func TestExportArchitectureValidation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	_, err := env.svc.ExportArchitecture(env.ctx, projectID, "pdf")
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "format" {
		t.Errorf("field = %v, want format", ae.Details["field"])
	}
	_, err = env.svc.ExportArchitecture(env.ctx, "tidak-ada", "markdown")
	requireCode(t, err, apperr.CodeDBNotFound)

	// Nama proyek dengan karakter tidak aman untuk nama file disanitasi.
	weird := env.createProject(t, "Aplikasi Toko & Gudang (v2) / MVP")
	res, err := env.svc.ExportArchitecture(env.ctx, weird, "markdown")
	if err != nil {
		t.Fatalf("export nama aneh: %v", err)
	}
	if res.Filename != "arsitektur-aplikasi-toko-gudang-v2-mvp.md" {
		t.Errorf("Filename = %q", res.Filename)
	}
}
