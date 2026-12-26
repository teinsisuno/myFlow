package convert

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"myflow/internal/backend"
	"myflow/internal/design"
	"myflow/internal/projects"
	"myflow/internal/uiux"
)

func mustMap(t *testing.T, v any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return out
}

func seedConversion(t *testing.T, env *analysisTestEnv, pid string) string {
	t.Helper()
	conv, err := env.svc.newConversion(env.ctx, pid, StartInput{SourceKind: SourceExisting}, "x")
	if err != nil {
		t.Fatalf("newConversion: %v", err)
	}
	return conv.ID
}

func TestApplyDesignUpsertsAndSkipsManual(t *testing.T) {
	env := newAnalysisTestEnv(t, false)
	detail, err := env.projSvc.Create(env.ctx, projects.ProjectInput{Name: "Design", TemplateKey: "blank", FolderMode: "none"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	pid := detail.Project.ID
	convID := seedConversion(t, env, pid)

	manual, err := env.designSvc.CreateToken(env.ctx, pid, design.TokenInput{Category: "color", TokenKey: "color-primary", Value: "#000000"})
	if err != nil {
		t.Fatalf("seed token primary: %v", err)
	}
	brand, err := env.designSvc.CreateToken(env.ctx, pid, design.TokenInput{Category: "color", TokenKey: "color-brand", Value: "#abcdef", Notes: "dipilih desainer"})
	if err != nil {
		t.Fatalf("seed token brand: %v", err)
	}
	_ = manual

	out := designOutput{
		Tokens: []designTokenItem{
			{Category: "color", TokenKey: "color-primary", Value: "#112233", Notes: "primer"},
			{Category: "color", TokenKey: "color-brand", Value: "#000001", Notes: "AI"},
			{Category: "radius", TokenKey: "radius-lg", Value: "8px", Notes: "sudut besar"},
		},
		Components: []designComponentItem{
			{Name: "Tombol", Category: "button", Variant: "primary", Description: "Tombol utama", HTMLTemplate: `<button class="btn">OK</button>`, CSS: ".btn{padding:8px}"},
		},
		Pointers: []pointerSpec{
			{Path: "src/theme.css", LineStart: 2, EntityKey: "radius-lg", Note: "token radius"},
			{Path: "src/button.html", LineStart: 1, EntityKey: "Tombol", Note: "komponen tombol"},
		},
	}
	summary, err := env.svc.applyStep(env.ctx, pid, convID, StepDesign, mustMap(t, out))
	if err != nil {
		t.Fatalf("applyDesign: %v", err)
	}
	if summary["created"] != 2 || summary["updated"] != 1 || summary["skipped"] != 1 {
		t.Fatalf("summary = %+v, want created 2 updated 1 skipped 1", summary)
	}

	tokens, _ := env.designSvc.ListTokens(env.ctx, pid)
	byKey := map[string]design.Token{}
	for _, tok := range tokens {
		byKey[tok.TokenKey] = tok
	}
	if got := byKey["color-primary"]; got.Value != "#112233" || !strings.HasPrefix(got.Notes, "Convert:") {
		t.Fatalf("color-primary = %+v, want value baru + notes Convert:", got)
	}
	if got := byKey["color-brand"]; got.Value != "#abcdef" || got.Notes != "dipilih desainer" || got.ID != brand.ID {
		t.Fatalf("color-brand manual berubah: %+v", got)
	}
	if _, ok := byKey["radius-lg"]; !ok {
		t.Fatal("radius-lg tidak dibuat")
	}
	comps, _ := env.designSvc.ListComponents(env.ctx, pid)
	if len(comps) != 1 || comps[0].Name != "Tombol" {
		t.Fatalf("components = %+v", comps)
	}

	ptrs, err := env.svc.PointersList(env.ctx, pid, ModuleDesign)
	if err != nil || len(ptrs) != 2 {
		t.Fatalf("pointer design = %+v, err=%v; want 2", ptrs, err)
	}
	for _, p := range ptrs {
		if p.EntityID == "" || (p.EntityType != "design_token" && p.EntityType != "design_component") {
			t.Fatalf("pointer entity tidak valid: %+v", p)
		}
	}

	// Apply kedua: pointer diganti (tidak menumpuk), token baru bertambah.
	out2 := designOutput{
		Tokens:   []designTokenItem{{Category: "spacing", TokenKey: "spacing-sm", Value: "4px", Notes: "kecil"}},
		Pointers: []pointerSpec{{Path: "src/theme.css", LineStart: 5, EntityKey: "spacing-sm"}},
	}
	if _, err := env.svc.applyStep(env.ctx, pid, convID, StepDesign, mustMap(t, out2)); err != nil {
		t.Fatalf("applyDesign 2: %v", err)
	}
	tokens2, _ := env.designSvc.ListTokens(env.ctx, pid)
	if len(tokens2) != len(tokens)+1 {
		t.Fatalf("token count = %d, want %d", len(tokens2), len(tokens)+1)
	}
	ptrs2, _ := env.svc.PointersList(env.ctx, pid, ModuleDesign)
	if len(ptrs2) != 1 || ptrs2[0].RelPath != "src/theme.css" {
		t.Fatalf("pointer design setelah apply 2 = %+v", ptrs2)
	}
}

func TestApplyUIUXCreatesMissingPagesOnly(t *testing.T) {
	env := newAnalysisTestEnv(t, false)
	detail, err := env.projSvc.Create(env.ctx, projects.ProjectInput{Name: "UIUX", TemplateKey: "blank", FolderMode: "none"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	pid := detail.Project.ID
	convID := seedConversion(t, env, pid)
	existing, err := env.uiuxSvc.CreatePage(env.ctx, pid, uiux.PageInput{Name: "Login", Route: "/login", Description: "deskripsi lama"})
	if err != nil {
		t.Fatalf("seed page: %v", err)
	}

	out := uiuxOutput{Pages: []uiuxPageItem{
		{Name: "Login", Route: "/login", Description: "deskripsi AI", Pointers: []pointerSpec{{Path: "src/Login.vue"}}},
		{Name: "Dashboard", Route: "/dashboard", Description: "halaman utama", Pointers: []pointerSpec{{Path: "src/Dashboard.vue", LineStart: 1}}},
	}}
	if _, err := env.svc.applyStep(env.ctx, pid, convID, StepUIUX, mustMap(t, out)); err != nil {
		t.Fatalf("applyUIUX: %v", err)
	}
	pages, _ := env.uiuxSvc.ListPages(env.ctx, pid)
	if len(pages) != 2 {
		t.Fatalf("pages = %d, want 2", len(pages))
	}
	for _, p := range pages {
		if p.Route == "/login" {
			if p.Description != "deskripsi lama" || p.ID != existing.ID {
				t.Fatalf("halaman /login berubah: %+v", p)
			}
		}
		if p.Route == "/dashboard" && p.Name != "Dashboard" {
			t.Fatalf("halaman /dashboard = %+v", p)
		}
	}
	ptrs, _ := env.svc.PointersList(env.ctx, pid, ModuleUIUX)
	relSet := map[string]bool{}
	for _, p := range ptrs {
		if p.EntityType != "ui_page" || p.EntityID == "" {
			t.Fatalf("pointer uiux tidak valid: %+v", p)
		}
		relSet[p.RelPath] = true
	}
	if len(ptrs) != 2 || !relSet["src/Dashboard.vue"] || !relSet["src/Login.vue"] {
		t.Fatalf("pointer uiux = %+v, want 2 (login existing + dashboard)", ptrs)
	}

	// Apply ulang → tidak ada duplikat, semua dilewati.
	summary2, err := env.svc.applyStep(env.ctx, pid, convID, StepUIUX, mustMap(t, out))
	if err != nil {
		t.Fatalf("applyUIUX 2: %v", err)
	}
	if summary2["created"] != 0 || summary2["skipped"] != 2 {
		t.Fatalf("summary 2 = %+v, want created 0 skipped 2", summary2)
	}
	pages2, _ := env.uiuxSvc.ListPages(env.ctx, pid)
	if len(pages2) != 2 {
		t.Fatalf("pages setelah apply ulang = %d, want 2", len(pages2))
	}
}

func TestApplyBackendEndpointsAndSchemas(t *testing.T) {
	env := newAnalysisTestEnv(t, false)
	detail, err := env.projSvc.Create(env.ctx, projects.ProjectInput{Name: "Backend", TemplateKey: "blank", FolderMode: "none"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	pid := detail.Project.ID
	convID := seedConversion(t, env, pid)

	if _, err := env.backendSvc.CreateEndpoint(env.ctx, pid, backend.EndpointInput{Method: "GET", Route: "/users"}); err != nil {
		t.Fatalf("seed GET /users: %v", err)
	}
	locked, err := env.backendSvc.CreateEndpoint(env.ctx, pid, backend.EndpointInput{Method: "POST", Route: "/orders", Summary: "lama"})
	if err != nil {
		t.Fatalf("seed POST /orders: %v", err)
	}
	if _, err := env.d.ExecContext(env.ctx, `UPDATE api_endpoints SET status = 'locked' WHERE id = ?`, locked.ID); err != nil {
		t.Fatalf("lock endpoint: %v", err)
	}
	if _, err := env.backendSvc.SaveSchema(env.ctx, pid, backend.SchemaInput{
		TableName: "users", Description: "tabel users",
		Columns: []backend.ColumnInput{{Name: "id", DataType: "INTEGER", Locked: true}},
	}); err != nil {
		t.Fatalf("seed schema users: %v", err)
	}
	if _, err := env.backendSvc.SaveSchema(env.ctx, pid, backend.SchemaInput{
		TableName: "teams", Description: "tabel teams",
		Columns: []backend.ColumnInput{{Name: "id", DataType: "INTEGER"}},
	}); err != nil {
		t.Fatalf("seed schema teams: %v", err)
	}

	out := backendOutput{
		Endpoints: []backendEndpointItem{
			{Method: "GET", Route: "/users", Summary: "Daftar pengguna", Description: "mengembalikan daftar", Pointers: []pointerSpec{{Path: "src/routes.ts", LineStart: 3}}},
			{Method: "POST", Route: "/orders", Summary: "Buat pesanan", Description: "baru"},
			{Method: "DELETE", Route: "/sessions", Summary: "Logout", Description: "hapus sesi"},
		},
		Schemas: []backendSchemaItem{
			{TableName: "users", Description: "baru", Columns: []backendColumnItem{{Name: "id", DataType: "INTEGER"}, {Name: "email", DataType: "TEXT"}}},
			{TableName: "teams", Description: "tabel teams", Columns: []backendColumnItem{{Name: "id", DataType: "INTEGER"}, {Name: "name", DataType: "TEXT", Nullable: true, Notes: "nama tim"}}},
			{TableName: "projects", Description: "tabel proyek", Columns: []backendColumnItem{{Name: "id", DataType: "INTEGER"}}},
		},
	}
	summary, err := env.svc.applyStep(env.ctx, pid, convID, StepBackend, mustMap(t, out))
	if err != nil {
		t.Fatalf("applyBackend: %v", err)
	}
	eps, _ := env.backendSvc.ListEndpoints(env.ctx, pid)
	epByKey := map[string]backend.Endpoint{}
	for _, ep := range eps {
		epByKey[ep.Method+" "+ep.Route] = ep
	}
	if got := epByKey["GET /users"]; got.Summary != "Daftar pengguna" || got.Status != backend.StatusDraft {
		t.Fatalf("GET /users = %+v, want summary terisi", got)
	}
	if got := epByKey["POST /orders"]; got.Summary != "lama" || got.Status != backend.StatusLocked {
		t.Fatalf("POST /orders terkunci berubah: %+v", got)
	}
	if got, ok := epByKey["DELETE /sessions"]; !ok || got.Status != backend.StatusDraft {
		t.Fatalf("DELETE /sessions = %+v, ok=%v", got, ok)
	}

	schemas, _ := env.backendSvc.ListSchemas(env.ctx, pid)
	schByTable := map[string]backend.Schema{}
	for _, s := range schemas {
		schByTable[s.TableName] = s
	}
	if got := schByTable["users"]; len(got.Columns) != 1 || got.Columns[0].Name != "id" {
		t.Fatalf("users (ada kolom locked) harus dilewati: %+v", got)
	}
	if got := schByTable["teams"]; len(got.Columns) != 2 || got.Columns[1].Name != "name" || got.Columns[1].Notes != "nama tim" {
		t.Fatalf("teams tidak diperbarui: %+v", got)
	}
	if _, ok := schByTable["projects"]; !ok {
		t.Fatal("projects tidak dibuat")
	}
	warnings, _ := summary["warnings"].([]string)
	if len(warnings) == 0 {
		t.Fatalf("warnings kosong, want peringatan untuk users: %+v", summary)
	}
	ptrs, _ := env.svc.PointersList(env.ctx, pid, ModuleBackend)
	if len(ptrs) != 1 || ptrs[0].EntityType != "api_endpoint" || ptrs[0].RelPath != "src/routes.ts" {
		t.Fatalf("pointer backend = %+v", ptrs)
	}
}

func TestAnalysisRerunIdempotent(t *testing.T) {
	env := newAnalysisTestEnv(t, true)
	dir := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "main.ts"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	replies := validAIReplies()
	replies[4] = `{"tokens":[{"category":"color","tokenKey":"color-primary","value":"#112233","notes":"primer"}],"components":[],"pointers":[{"path":"src/main.ts","entityKey":"color-primary"}]}`
	replies[5] = `{"pages":[{"name":"Beranda","route":"/","description":"awal","pointers":[{"path":"src/main.ts"}]}]}`
	replies[6] = `{"endpoints":[{"method":"GET","route":"/api/items","summary":"Daftar","description":"","pointers":[{"path":"src/main.ts"}]}],"schemas":[{"tableName":"items","description":"tabel","columns":[{"name":"id","dataType":"INTEGER","nullable":false,"notes":""}],"pointers":[{"path":"src/main.ts"}]}]}`
	env.mockAI.setReplies(replies...)

	res, err := env.svc.Start(env.ctx, StartInput{SourceKind: SourceExisting, Name: "Rerun", SourcePath: dir})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitConv(t, env, res.Project.ID, func(c Conversion) bool {
		if c.Status != StatusCompleted {
			return false
		}
		for _, st := range c.Steps {
			if st.Status != StepDone {
				return false
			}
		}
		return true
	})
	counts := func() map[string]int {
		out := map[string]int{}
		for _, table := range []string{"design_tokens", "design_components", "ui_pages", "api_endpoints", "database_schemas", "source_pointers", "project_ideas", "architecture_documents"} {
			var n int
			if err := env.d.QueryRowContext(env.ctx, `SELECT COUNT(*) FROM `+table+` WHERE project_id = ?`, res.Project.ID).Scan(&n); err != nil {
				t.Fatalf("count %s: %v", table, err)
			}
			out[table] = n
		}
		return out
	}
	first := counts()
	if first["design_tokens"] != 1 || first["ui_pages"] != 1 || first["api_endpoints"] != 1 || first["database_schemas"] != 1 || first["source_pointers"] == 0 {
		t.Fatalf("counts awal = %+v", first)
	}

	env.mockAI.setReplies(replies...)
	if _, err := env.svc.StartAnalysis(env.ctx, res.Project.ID); err != nil {
		t.Fatalf("StartAnalysis: %v", err)
	}
	waitConv(t, env, res.Project.ID, func(c Conversion) bool {
		if c.Status != StatusCompleted {
			return false
		}
		for _, st := range c.Steps {
			if st.Status != StepDone {
				return false
			}
		}
		return true
	})
	second := counts()
	for k, v := range first {
		if second[k] != v {
			t.Errorf("%s berubah setelah analisis ulang: %d -> %d", k, v, second[k])
		}
	}
}
