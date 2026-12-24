package knowledge

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

func TestIndexEntityUpsertSearchAndRemove(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	if err := env.svc.IndexEntity(env.ctx, projectID, EntityRequirement, "r1",
		"Autentikasi Pengguna", "Pengguna dapat login dengan email dan password"); err != nil {
		t.Fatalf("IndexEntity: %v", err)
	}
	hits, err := env.svc.Search(env.ctx, projectID, "autentikasi", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(hits) != 1 {
		t.Fatalf("hits = %d, want 1", len(hits))
	}
	h := hits[0]
	if h.EntityType != EntityRequirement || h.EntityID != "r1" || h.Title != "Autentikasi Pengguna" ||
		!strings.Contains(h.Body, "login dengan email") {
		t.Errorf("hit = %+v", h)
	}

	// Upsert entitas yang sama: satu baris, FTS mengikuti judul/isi baru.
	if err := env.svc.IndexEntity(env.ctx, projectID, EntityRequirement, "r1",
		"Autentikasi Dua Faktor", "Login memakai kode OTP"); err != nil {
		t.Fatalf("IndexEntity upsert: %v", err)
	}
	if n := env.countRows(t, "knowledge_index", "project_id = ?", projectID); n != 1 {
		t.Errorf("baris knowledge_index = %d, want 1", n)
	}
	hits, err = env.svc.Search(env.ctx, projectID, "faktor", 10)
	if err != nil || len(hits) != 1 || hits[0].Title != "Autentikasi Dua Faktor" {
		t.Fatalf("search setelah upsert = %+v, %v", hits, err)
	}
	// FTS trigger delete+insert: istilah lama tidak lagi ditemukan.
	hits, err = env.svc.Search(env.ctx, projectID, "password", 10)
	if err != nil || len(hits) != 0 {
		t.Errorf("search istilah lama = %+v, %v; want kosong", hits, err)
	}
	hits, err = env.svc.Search(env.ctx, projectID, "otp", 10)
	if err != nil || len(hits) != 1 {
		t.Errorf("search otp = %+v, %v; want 1 hit", hits, err)
	}

	if err := env.svc.RemoveEntity(env.ctx, projectID, EntityRequirement, "r1"); err != nil {
		t.Fatalf("RemoveEntity: %v", err)
	}
	hits, err = env.svc.Search(env.ctx, projectID, "faktor", 10)
	if err != nil || len(hits) != 0 {
		t.Errorf("search setelah remove = %+v, %v; want kosong", hits, err)
	}
	// Remove idempoten.
	if err := env.svc.RemoveEntity(env.ctx, projectID, EntityRequirement, "r1"); err != nil {
		t.Errorf("RemoveEntity kedua: %v", err)
	}
}

func TestIndexEntityValidation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	err := env.svc.IndexEntity(env.ctx, "tidak-ada", EntityRequirement, "r1", "T", "B")
	requireCode(t, err, apperr.CodeDBNotFound)

	err = env.svc.IndexEntity(env.ctx, projectID, "", "r1", "T", "B")
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "entityType" {
		t.Errorf("field = %v, want entityType", ae.Details["field"])
	}
	err = env.svc.IndexEntity(env.ctx, projectID, EntityRequirement, "  ", "T", "B")
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "entityID" {
		t.Errorf("field = %v, want entityID", ae.Details["field"])
	}
}

func TestSearchValidationLimitAndSafeSyntax(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	_, err := env.svc.Search(env.ctx, projectID, "   ", 10)
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "query" {
		t.Errorf("field = %v, want query", ae.Details["field"])
	}
	_, err = env.svc.Search(env.ctx, "tidak-ada", "kata", 10)
	requireCode(t, err, apperr.CodeDBNotFound)

	for i, title := range []string{"Sistem Manajemen Pesanan", "Sistem Manajemen Pesanan"} {
		if err := env.svc.IndexEntity(env.ctx, projectID, EntityRequirement, db.NewID(),
			title, "keranjang belanja dan pembayaran nomor "+strings.Repeat("x", i)); err != nil {
			t.Fatalf("index: %v", err)
		}
	}
	if err := env.svc.IndexEntity(env.ctx, projectID, EntityRequirement, "lain",
		"Laporan Keuangan", "ekspor pdf"); err != nil {
		t.Fatalf("index lain: %v", err)
	}

	// Prefix match: "manaj" menemukan "Manajemen".
	hits, err := env.svc.Search(env.ctx, projectID, "manaj", 10)
	if err != nil || len(hits) != 2 {
		t.Errorf("prefix manaj = %d hits, %v; want 2", len(hits), err)
	}
	// Multi-kata = AND.
	hits, err = env.svc.Search(env.ctx, projectID, "keranjang pembayaran", 10)
	if err != nil || len(hits) != 2 {
		t.Errorf("multi-kata = %d hits, %v; want 2", len(hits), err)
	}
	hits, err = env.svc.Search(env.ctx, projectID, "keranjang pdf", 10)
	if err != nil || len(hits) != 0 {
		t.Errorf("multi-kata AND = %d hits, %v; want 0", len(hits), err)
	}
	// Limit dihormati dan default aman.
	hits, err = env.svc.Search(env.ctx, projectID, "manaj", 1)
	if err != nil || len(hits) != 1 {
		t.Errorf("limit 1 = %d hits, %v", len(hits), err)
	}
	hits, err = env.svc.Search(env.ctx, projectID, "manaj", 0)
	if err != nil || len(hits) != 2 {
		t.Errorf("limit 0 (default) = %d hits, %v", len(hits), err)
	}
	// Input berbahaya/simbol tidak membuat error FTS; token kosong → hasil kosong.
	for _, q := range []string{`"manajemen" OR *`, "--- ***", `NEAR(foo bar)`, "'; DROP TABLE knowledge_index; --"} {
		if _, err := env.svc.Search(env.ctx, projectID, q, 10); err != nil {
			t.Errorf("query %q error: %v", q, err)
		}
	}
	if n := env.countRows(t, "knowledge_index", "project_id = ?", projectID); n != 3 {
		t.Errorf("baris knowledge_index berubah setelah query aneh = %d", n)
	}
}

func TestSearchIsolatedPerProject(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")

	if err := env.svc.IndexEntity(env.ctx, projectA, EntityRequirement, "rahasia",
		"Rencana Rahasia A", "hanya untuk proyek A"); err != nil {
		t.Fatalf("index A: %v", err)
	}
	if err := env.svc.IndexEntity(env.ctx, projectB, EntityRequirement, "rahasia",
		"Rencana Rahasia B", "hanya untuk proyek B"); err != nil {
		t.Fatalf("index B: %v", err)
	}

	hitsA, err := env.svc.Search(env.ctx, projectA, "rahasia", 10)
	if err != nil || len(hitsA) != 1 || hitsA[0].Title != "Rencana Rahasia A" {
		t.Fatalf("search A = %+v, %v", hitsA, err)
	}
	hitsB, err := env.svc.Search(env.ctx, projectB, "rahasia", 10)
	if err != nil || len(hitsB) != 1 || hitsB[0].Title != "Rencana Rahasia B" {
		t.Fatalf("search B = %+v, %v", hitsB, err)
	}
	// Kata yang hanya ada di proyek B tidak bocor ke proyek A.
	if err := env.svc.IndexEntity(env.ctx, projectB, EntityRequirement, "khusus",
		"Kata Khusus B", "unicornbiru"); err != nil {
		t.Fatalf("index khusus B: %v", err)
	}
	hits, err := env.svc.Search(env.ctx, projectA, "unicornbiru", 10)
	if err != nil || len(hits) != 0 {
		t.Errorf("bocor lintas proyek: %+v, %v", hits, err)
	}
}

func TestOverview(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")
	other := env.createProject(t, "Proyek B")

	if err := env.svc.IndexEntity(env.ctx, projectID, EntityRequirement, "r1", "R1", "b"); err != nil {
		t.Fatalf("index r1: %v", err)
	}
	if err := env.svc.IndexEntity(env.ctx, projectID, EntityRequirement, "r2", "R2", "b"); err != nil {
		t.Fatalf("index r2: %v", err)
	}
	if err := env.svc.IndexEntity(env.ctx, projectID, EntityDecision, "d1", "ADR-001", "b"); err != nil {
		t.Fatalf("index d1: %v", err)
	}
	if err := env.svc.IndexEntity(env.ctx, other, EntityDecision, "d9", "ADR lain", "b"); err != nil {
		t.Fatalf("index other: %v", err)
	}

	ov, err := env.svc.Overview(env.ctx, projectID)
	if err != nil {
		t.Fatalf("Overview: %v", err)
	}
	if ov.Total != 3 {
		t.Errorf("Total = %d, want 3", ov.Total)
	}
	if len(ov.Items) != 2 {
		t.Fatalf("Items = %+v", ov.Items)
	}
	byType := map[string]int{}
	for _, item := range ov.Items {
		byType[item.EntityType] = item.Count
	}
	if byType[EntityRequirement] != 2 || byType[EntityDecision] != 1 {
		t.Errorf("counts = %v", byType)
	}

	empty, err := env.svc.Overview(env.ctx, env.createProject(t, "Kosong"))
	if err != nil || empty.Total != 0 || len(empty.Items) != 0 {
		t.Errorf("overview kosong = %+v, %v", empty, err)
	}
	_, err = env.svc.Overview(env.ctx, "tidak-ada")
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestReindexProjectAllSources(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")
	now := db.NowUTC()

	// Fixture satu baris untuk tiap sumber di proyek A.
	env.insertRaw(t, `INSERT INTO project_ideas(id, project_id, what_to_build, problem, solution, expected_outcome, created_at, updated_at)
		VALUES (?, ?, 'Toko online', 'Sulit menjual', 'Katalog daring', 'Omzet naik', ?, ?)`,
		"idea-a", projectA, now, now)
	env.insertRaw(t, `INSERT INTO requirements(id, project_id, title, description, kind, created_at, updated_at)
		VALUES (?, ?, 'Login pengguna', 'kredensial unikreq', 'functional', ?, ?)`,
		"req-a", projectA, now, now)
	env.insertRaw(t, `INSERT INTO user_stories(id, project_id, title, as_a, i_want, so_that, created_at, updated_at)
		VALUES (?, ?, 'Masuk', 'pelanggan', 'masuk cepat', 'pesanan tersimpan', ?, ?)`,
		"story-a", projectA, now, now)
	env.insertRaw(t, `INSERT INTO acceptance_criteria(id, project_id, given_text, when_text, then_text, created_at, updated_at)
		VALUES (?, ?, 'sudah registrasi', 'menekan login', 'masuk dashboard', ?, ?)`,
		"ac-a", projectA, now, now)
	env.insertRaw(t, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, description, rationale, alternatives_json, status, version, created_at, updated_at, approved_at, locked_at)
		VALUES (?, ?, 'ADR-001', 'Pakai SQLite', 'database lokal', 'sederhana', '["PostgreSQL","MySQL"]', 'locked', 2, ?, ?, ?, ?)`,
		"dec-a", projectA, now, now, now, now)
	env.insertRaw(t, `INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
		VALUES (?, ?, 'color', 'color-primary', '#3b82f6', 'warna utama', ?, ?)`,
		"tok-a", projectA, now, now)
	env.insertRaw(t, `INSERT INTO design_components(id, project_id, component_key, name, category, description, created_at, updated_at)
		VALUES (?, ?, 'ds-button-primary-001', 'Tombol Utama', 'button', 'tombol aksi utama', ?, ?)`,
		"comp-a", projectA, now, now)
	env.insertRaw(t, `INSERT INTO ui_pages(id, project_id, name, route, description, created_at, updated_at)
		VALUES (?, ?, 'Dashboard', '/dashboard', 'halaman ringkasan', ?, ?)`,
		"page-a", projectA, now, now)
	env.insertRaw(t, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, tag, label, created_at, updated_at)
		VALUES (?, ?, ?, 'btn-save-product-01', 'button', 'Simpan Produk', ?, ?)`,
		"node-a", projectA, "page-a", now, now)
	env.insertRaw(t, `INSERT INTO api_endpoints(id, project_id, method, route, summary, created_at, updated_at)
		VALUES (?, ?, 'POST', '/api/v1/products', 'Buat produk', ?, ?)`,
		"ep-a", projectA, now, now)
	env.insertRaw(t, `INSERT INTO backend_bindings(id, project_id, node_id, endpoint_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		"bind-a", projectA, "node-a", "ep-a", now, now)
	env.insertRaw(t, `INSERT INTO ai_tasks(id, project_id, task_type, status, instruction, final_summary, created_at, updated_at)
		VALUES (?, ?, 'assistant', 'completed', 'rapikan modul', 'modul selesai dirapikan', ?, ?)`,
		"task-a", projectA, now, now)
	// Proyek B punya data sendiri yang tidak boleh ikut terindeks ke A.
	env.insertRaw(t, `INSERT INTO requirements(id, project_id, title, description, kind, created_at, updated_at)
		VALUES (?, ?, 'Milik B', 'rahasiaB', 'functional', ?, ?)`,
		"req-b", projectB, now, now)

	res, err := env.svc.ReindexProject(env.ctx, projectA)
	if err != nil {
		t.Fatalf("ReindexProject: %v", err)
	}
	if res.Total != 11 {
		t.Errorf("Total = %d, want 11 (counts %v)", res.Total, res.Counts)
	}
	wantTypes := []string{
		EntityIdea, EntityRequirement, EntityUserStory, EntityAcceptanceCriterion,
		EntityDecision, EntityDesignToken, EntityDesignComponent, EntityUIPage,
		EntityUINode, EntityBackendBinding, EntityAITask,
	}
	for _, et := range wantTypes {
		if res.Counts[et] != 1 {
			t.Errorf("counts[%s] = %d, want 1", et, res.Counts[et])
		}
	}
	if n := env.countRows(t, "knowledge_index", "project_id = ?", projectB); n != 0 {
		t.Errorf("proyek B ikut terindeks: %d baris", n)
	}

	// Pencarian memakai isi hasil reindex.
	hits, err := env.svc.Search(env.ctx, projectA, "kredensial", 10)
	if err != nil || len(hits) != 1 || hits[0].EntityType != EntityRequirement {
		t.Errorf("search kredensial = %+v, %v", hits, err)
	}
	hits, err = env.svc.Search(env.ctx, projectA, "sqlite", 10)
	if err != nil || len(hits) != 1 || hits[0].EntityType != EntityDecision ||
		!strings.Contains(hits[0].Title, "ADR-001") {
		t.Errorf("search sqlite = %+v, %v", hits, err)
	}
	hits, err = env.svc.Search(env.ctx, projectA, "simpan produk", 10)
	if err != nil || len(hits) != 1 || hits[0].EntityType != EntityUINode {
		t.Errorf("search node = %+v, %v", hits, err)
	}

	// Entitas usang yang tidak ada di sumber dibersihkan saat reindex.
	if err := env.svc.IndexEntity(env.ctx, projectA, EntityRequirement, "stale", "Usang", "tidak ada di sumber"); err != nil {
		t.Fatalf("index stale: %v", err)
	}
	res, err = env.svc.ReindexProject(env.ctx, projectA)
	if err != nil {
		t.Fatalf("ReindexProject ulang: %v", err)
	}
	if res.Total != 11 {
		t.Errorf("Total setelah reindex ulang = %d, want 11", res.Total)
	}
	if n := env.countRows(t, "knowledge_index", "project_id = ? AND entity_id = 'stale'", projectA); n != 0 {
		t.Errorf("entitas stale tidak dibersihkan")
	}

	// Overview mengikuti hasil reindex.
	ov, err := env.svc.Overview(env.ctx, projectA)
	if err != nil || ov.Total != 11 {
		t.Errorf("Overview = %+v, %v", ov, err)
	}

	_, err = env.svc.ReindexProject(env.ctx, "tidak-ada")
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestRefreshEntity(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")
	now := db.NowUTC()
	env.insertRaw(t, `INSERT INTO requirements(id, project_id, title, description, kind, created_at, updated_at)
		VALUES (?, ?, 'Login', 'deskripsi awal', 'functional', ?, ?)`, "r1", projectID, now, now)

	if err := env.svc.RefreshEntity(env.ctx, projectID, EntityRequirement, "r1"); err != nil {
		t.Fatalf("RefreshEntity: %v", err)
	}
	hits, err := env.svc.Search(env.ctx, projectID, "deskripsi", 10)
	if err != nil || len(hits) != 1 || hits[0].EntityID != "r1" {
		t.Fatalf("search setelah refresh = %+v, %v", hits, err)
	}

	if _, err := env.db.ExecContext(env.ctx,
		`UPDATE requirements SET title = 'Login Biometrik', description = 'sidik jari unik' WHERE id = 'r1'`); err != nil {
		t.Fatalf("update requirement: %v", err)
	}
	if err := env.svc.RefreshEntity(env.ctx, projectID, EntityRequirement, "r1"); err != nil {
		t.Fatalf("RefreshEntity update: %v", err)
	}
	hits, err = env.svc.Search(env.ctx, projectID, "sidik", 10)
	if err != nil || len(hits) != 1 || hits[0].Title != "Login Biometrik" {
		t.Errorf("search sidik = %+v, %v", hits, err)
	}

	// Entitas yang sudah dihapus dari sumber → dibersihkan dari indeks.
	if _, err := env.db.ExecContext(env.ctx, `DELETE FROM requirements WHERE id = 'r1'`); err != nil {
		t.Fatalf("delete requirement: %v", err)
	}
	if err := env.svc.RefreshEntity(env.ctx, projectID, EntityRequirement, "r1"); err != nil {
		t.Fatalf("RefreshEntity delete: %v", err)
	}
	if n := env.countRows(t, "knowledge_index", "project_id = ?", projectID); n != 0 {
		t.Errorf("indeks tidak dibersihkan setelah sumber dihapus: %d", n)
	}

	err = env.svc.RefreshEntity(env.ctx, projectID, "entitas_asing", "x")
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "entityType" {
		t.Errorf("field = %v, want entityType", ae.Details["field"])
	}
	err = env.svc.RefreshEntity(env.ctx, "tidak-ada", EntityRequirement, "r1")
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestRefreshFileIndexAndSearchFiles(t *testing.T) {
	env := newTestEnv(t)
	ws := filepath.Join(t.TempDir(), "workspace-a")
	projectID := env.createProjectWithFolder(t, "Proyek A", ws)

	mustWrite := func(rel, content string) {
		t.Helper()
		full := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	mustWrite("main.go", "package main\nfunc main() {}\n")
	mustWrite("src/app.ts", "export const app = 1\n")

	res, err := env.svc.RefreshFileIndex(env.ctx, projectID)
	if err != nil {
		t.Fatalf("RefreshFileIndex: %v", err)
	}
	// .myflow/project.json dibuat saat folder proyek dibuat, + 2 file baru.
	if res.Files != 3 || res.Added != 3 || res.Changed != 0 || res.Removed != 0 {
		t.Errorf("ScanResult = %+v, want files 3 added 3", res)
	}
	var lang, sha string
	var size int
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT language, sha256, size_bytes FROM file_index WHERE project_id = ? AND rel_path = 'main.go'`, projectID).
		Scan(&lang, &sha, &size); err != nil {
		t.Fatalf("query file_index: %v", err)
	}
	if lang != "go" || len(sha) != 64 || size != len("package main\nfunc main() {}\n") {
		t.Errorf("file_index main.go = lang %q sha %q size %d", lang, sha, size)
	}

	files, err := env.svc.SearchFiles(env.ctx, projectID, "main", 10)
	if err != nil || len(files) != 1 || files[0].RelPath != "main.go" {
		t.Fatalf("SearchFiles main = %+v, %v", files, err)
	}
	files, err = env.svc.SearchFiles(env.ctx, projectID, "typescript", 10)
	if err != nil || len(files) != 1 || files[0].RelPath != "src/app.ts" {
		t.Fatalf("SearchFiles typescript = %+v, %v", files, err)
	}
	// Query kosong = semua file, urut rel_path.
	files, err = env.svc.SearchFiles(env.ctx, projectID, "", 10)
	if err != nil || len(files) != 3 {
		t.Fatalf("SearchFiles semua = %d, %v", len(files), err)
	}
	if files[0].RelPath != ".myflow/project.json" || files[1].RelPath != "main.go" || files[2].RelPath != "src/app.ts" {
		t.Errorf("urutan = %v", []string{files[0].RelPath, files[1].RelPath, files[2].RelPath})
	}
	// Wildcard LIKE di-escape: '%' tidak mencocokkan semua file.
	files, err = env.svc.SearchFiles(env.ctx, projectID, "%", 10)
	if err != nil || len(files) != 0 {
		t.Errorf("SearchFiles %% = %+v, %v; want kosong", files, err)
	}

	// Perubahan eksternal: ubah satu file, hapus satu file.
	mustWrite("main.go", "package main\nfunc main() { println(1) }\n")
	if err := os.Remove(filepath.Join(ws, "src", "app.ts")); err != nil {
		t.Fatalf("remove: %v", err)
	}
	res, err = env.svc.RefreshFileIndex(env.ctx, projectID)
	if err != nil {
		t.Fatalf("RefreshFileIndex kedua: %v", err)
	}
	if res.Files != 2 || res.Changed != 1 || res.Removed != 1 || res.Added != 0 {
		t.Errorf("ScanResult kedua = %+v", res)
	}

	// Proyek lain tidak melihat file proyek ini.
	other := env.createProject(t, "Proyek B")
	files, err = env.svc.SearchFiles(env.ctx, other, "", 10)
	if err != nil || len(files) != 0 {
		t.Errorf("SearchFiles proyek lain = %+v, %v", files, err)
	}
	_, err = env.svc.SearchFiles(env.ctx, "tidak-ada", "x", 10)
	requireCode(t, err, apperr.CodeDBNotFound)

	// Proyek tanpa folder workspace → error aturan folder dari projects.
	_, err = env.svc.RefreshFileIndex(env.ctx, other)
	requireCode(t, err, apperr.CodeFSInvalidPath)
}

func TestSearchSplitsTokensOnPunctuation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	if err := env.svc.IndexEntity(env.ctx, projectID, EntityDecision, "d1",
		"ADR-001: Pakai SQLite",
		"Rute e-commerce dan Node.js dilayani dari src/app.ts"); err != nil {
		t.Fatalf("index: %v", err)
	}

	// Kode keputusan, istilah bertanda hubung/titik, dan path harus tetap ditemukan.
	for _, q := range []string{"ADR-001", "e-commerce", "Node.js", "src/app.ts", "ADR-001 e-commerce"} {
		hits, err := env.svc.Search(env.ctx, projectID, q, 10)
		if err != nil {
			t.Fatalf("Search(%q): %v", q, err)
		}
		if len(hits) != 1 || hits[0].EntityID != "d1" {
			t.Errorf("Search(%q) = %d hits (%+v), want 1 hit d1", q, len(hits), hits)
		}
	}

	// Token yang tidak cocok tetap menolak (AND).
	hits, err := env.svc.Search(env.ctx, projectID, "ADR-999", 10)
	if err != nil || len(hits) != 0 {
		t.Errorf("Search(ADR-999) = %+v, %v; want 0 hits", hits, err)
	}
}
