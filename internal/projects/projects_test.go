package projects

import (
	"encoding/json"
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

func TestEnsureTemplatesSeedsBuiltinsIdempotently(t *testing.T) {
	env := newTestEnv(t)

	list, err := env.svc.Templates(env.ctx)
	if err != nil {
		t.Fatalf("Templates: %v", err)
	}
	if len(list) != 6 {
		t.Fatalf("jumlah template bawaan = %d, want 6", len(list))
	}
	wantNames := map[string]string{
		"blank":           "Blank Project",
		"web-app":         "Web Application",
		"admin-dashboard": "Admin Dashboard",
		"saas-app":        "SaaS Application",
		"rest-api":        "REST API",
		"fullstack-app":   "Full-stack Application",
	}
	for _, tpl := range list {
		if tpl.Kind != "builtin" {
			t.Errorf("template %s kind = %q, want builtin", tpl.TemplateKey, tpl.Kind)
		}
		want, ok := wantNames[tpl.TemplateKey]
		if !ok {
			t.Errorf("template key tak terduga: %s", tpl.TemplateKey)
			continue
		}
		if tpl.Name != want {
			t.Errorf("template %s name = %q, want %q", tpl.TemplateKey, tpl.Name, want)
		}
		if tpl.ID == "" {
			t.Errorf("template %s tanpa ID", tpl.TemplateKey)
		}
	}

	// Idempoten: memanggil ulang tidak menggandakan baris.
	if err := env.svc.EnsureTemplates(env.ctx); err != nil {
		t.Fatalf("EnsureTemplates kedua: %v", err)
	}
	if n := env.countRows(t, "project_templates", ""); n != 6 {
		t.Fatalf("jumlah baris project_templates setelah seed ulang = %d, want 6", n)
	}
}

func TestCreateProjectValidation(t *testing.T) {
	env := newTestEnv(t)

	cases := []struct {
		name  string
		input ProjectInput
		field string
	}{
		{"nama kosong", ProjectInput{Name: "   "}, "name"},
		{"nama terlalu panjang", ProjectInput{Name: strings.Repeat("a", 121)}, "name"},
		{"deskripsi terlalu panjang", ProjectInput{Name: "Valid", Description: strings.Repeat("d", 2001)}, "description"},
		{"template tidak dikenal", ProjectInput{Name: "Valid", TemplateKey: "tidak-ada"}, "templateKey"},
		{"folder mode asing", ProjectInput{Name: "Valid", FolderMode: "teleport"}, "folderMode"},
		{"folder mode create tanpa path", ProjectInput{Name: "Valid", FolderMode: "create"}, "folderPath"},
		{"folder mode connect tanpa path", ProjectInput{Name: "Valid", FolderMode: "connect"}, "folderPath"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := env.svc.Create(env.ctx, tc.input)
			ae := requireCode(t, err, apperr.CodeValInvalid)
			if ae.Details["field"] != tc.field {
				t.Errorf("field = %v, want %s", ae.Details["field"], tc.field)
			}
		})
	}
	if n := env.countRows(t, "projects", ""); n != 0 {
		t.Fatalf("project tidak boleh tersimpan saat validasi gagal, count = %d", n)
	}
}

func TestCreateProjectWithBlankTemplateAndAudit(t *testing.T) {
	env := newTestEnv(t)

	detail := env.mustCreate(t, ProjectInput{Name: "  Toko Online  ", Description: "  Aplikasi toko  ", TemplateKey: "blank"})
	p := detail.Project
	if p.ID == "" || p.Name != "Toko Online" || p.Description != "Aplikasi toko" {
		t.Fatalf("project = %+v", p)
	}
	if p.Status != "active" {
		t.Errorf("status = %q, want active", p.Status)
	}
	if p.TemplateKey != "blank" || p.TemplateName != "Blank Project" || p.TemplateID == "" {
		t.Errorf("template = (%q, %q, %q)", p.TemplateKey, p.TemplateName, p.TemplateID)
	}
	if p.Folder != nil {
		t.Errorf("folder harus nil tanpa folderMode, dapat %+v", p.Folder)
	}
	if len(detail.Settings) != 0 {
		t.Errorf("settings = %v, want kosong", detail.Settings)
	}
	if p.CreatedAt == "" || p.UpdatedAt == "" {
		t.Errorf("timestamp kosong: %+v", p)
	}

	got, err := env.svc.Get(env.ctx, p.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Project.Name != "Toko Online" {
		t.Errorf("Get name = %q", got.Project.Name)
	}

	// Template kosong default ke blank.
	other := env.mustCreate(t, ProjectInput{Name: "Tanpa Template"})
	if other.Project.TemplateKey != "blank" {
		t.Errorf("template default = %q, want blank", other.Project.TemplateKey)
	}

	if env.auditCount(t, "project.create") != 2 {
		t.Errorf("audit project.create = %d, want 2", env.auditCount(t, "project.create"))
	}
	pid, _ := env.auditRow(t, "project.create")
	if pid != other.Project.ID {
		t.Errorf("audit project_id = %q, want %q", pid, other.Project.ID)
	}
}

func TestCreateProjectWithTemplateStackNote(t *testing.T) {
	env := newTestEnv(t)
	templates, err := env.svc.Templates(env.ctx)
	if err != nil {
		t.Fatalf("Templates: %v", err)
	}
	var webStackNote string
	for _, tpl := range templates {
		if tpl.TemplateKey == "web-app" {
			webStackNote = tpl.StackNote
		}
	}
	if strings.TrimSpace(webStackNote) == "" {
		t.Fatal("template web-app harus memiliki stackNote metadata")
	}

	detail := env.mustCreate(t, ProjectInput{Name: "Web Saya", TemplateKey: "web-app"})
	if detail.Project.TemplateKey != "web-app" {
		t.Fatalf("template = %q", detail.Project.TemplateKey)
	}
	if got := detail.Settings["initial_stack"]; got != webStackNote {
		t.Errorf("initial_stack = %q, want %q", got, webStackNote)
	}
	// Metadata tidak memaksa stack: nilainya hanya catatan awal di project_settings.
	var raw string
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT value_json FROM project_settings WHERE project_id = ? AND key = 'initial_stack'`, detail.Project.ID).
		Scan(&raw); err != nil {
		t.Fatalf("baca project_settings: %v", err)
	}
	var decoded string
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil || decoded != webStackNote {
		t.Errorf("value_json = %q (%v)", raw, err)
	}
}

func TestUpdateProject(t *testing.T) {
	env := newTestEnv(t)
	created := env.mustCreate(t, ProjectInput{Name: "Awal", Description: "lama"})

	updated, err := env.svc.Update(env.ctx, created.Project.ID, ProjectUpdateInput{Name: "Baru", Description: "baru"})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Name != "Baru" || updated.Description != "baru" {
		t.Errorf("updated = %+v", updated)
	}
	if env.auditCount(t, "project.update") != 1 {
		t.Errorf("audit update = %d", env.auditCount(t, "project.update"))
	}

	if _, err := env.svc.Update(env.ctx, created.Project.ID, ProjectUpdateInput{Name: "  "}); err == nil {
		t.Fatal("Update nama kosong harus gagal")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	if _, err := env.svc.Update(env.ctx, "tidak-ada", ProjectUpdateInput{Name: "X"}); err == nil {
		t.Fatal("Update proyek tak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestListProjectsByStatusExcludesSoftDeleted(t *testing.T) {
	env := newTestEnv(t)
	a := env.mustCreate(t, ProjectInput{Name: "Alpha"}).Project
	b := env.mustCreate(t, ProjectInput{Name: "Beta"}).Project
	c := env.mustCreate(t, ProjectInput{Name: "Gamma"}).Project

	if err := env.svc.Archive(env.ctx, b.ID); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if err := env.svc.SoftDelete(env.ctx, c.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}

	all, err := env.svc.List(env.ctx, "")
	if err != nil {
		t.Fatalf("List all: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("List all = %d, want 2", len(all))
	}
	if all[0].ID != a.ID || all[1].ID != b.ID {
		t.Errorf("urutan List all = [%s, %s], want [Alpha, Beta]", all[0].Name, all[1].Name)
	}
	for _, p := range all {
		if p.ID == c.ID {
			t.Error("proyek soft-deleted muncul di List")
		}
	}

	// Alias "all" sama dengan "".
	allAlias, err := env.svc.List(env.ctx, "all")
	if err != nil || len(allAlias) != 2 {
		t.Fatalf("List all alias = %d, %v", len(allAlias), err)
	}

	active, err := env.svc.List(env.ctx, "active")
	if err != nil || len(active) != 1 || active[0].ID != a.ID {
		t.Fatalf("List active = %+v, %v", active, err)
	}
	archived, err := env.svc.List(env.ctx, "archived")
	if err != nil || len(archived) != 1 || archived[0].ID != b.ID {
		t.Fatalf("List archived = %+v, %v", archived, err)
	}
	if _, err := env.svc.List(env.ctx, "lain"); err == nil {
		t.Fatal("List status asing harus gagal")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
}

func TestArchiveRestoreSoftDeleteAndPurgeReachability(t *testing.T) {
	env := newTestEnv(t)
	p := env.mustCreate(t, ProjectInput{Name: "Proyek"}).Project

	if err := env.svc.Archive(env.ctx, p.ID); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	got, err := env.svc.Get(env.ctx, p.ID)
	if err != nil || got.Project.Status != "archived" {
		t.Fatalf("status setelah archive = %q, %v", got.Project.Status, err)
	}
	// Arsip ulang idempoten, tidak menambah audit.
	if err := env.svc.Archive(env.ctx, p.ID); err != nil {
		t.Fatalf("Archive kedua: %v", err)
	}
	if n := env.auditCount(t, "project.archive"); n != 1 {
		t.Errorf("audit archive = %d, want 1", n)
	}

	if err := env.svc.Restore(env.ctx, p.ID); err != nil {
		t.Fatalf("Restore arsip: %v", err)
	}
	got, err = env.svc.Get(env.ctx, p.ID)
	if err != nil || got.Project.Status != "active" {
		t.Fatalf("status setelah restore = %q, %v", got.Project.Status, err)
	}
	if n := env.auditCount(t, "project.restore"); n != 1 {
		t.Errorf("audit restore = %d, want 1", n)
	}

	if err := env.svc.SoftDelete(env.ctx, p.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}
	if _, err := env.svc.Get(env.ctx, p.ID); err == nil {
		t.Fatal("Get proyek soft-deleted harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if n := env.auditCount(t, "project.delete"); n != 1 {
		t.Errorf("audit delete = %d, want 1", n)
	}
	// Baris proyek masih ada (soft delete).
	if n := env.countRows(t, "projects", "id = ? AND deleted_at IS NOT NULL", p.ID); n != 1 {
		t.Errorf("baris soft-deleted = %d, want 1", n)
	}
	// Aksi lain pada proyek soft-deleted ditolak.
	if err := env.svc.Archive(env.ctx, p.ID); err == nil {
		t.Fatal("Archive proyek soft-deleted harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := env.svc.Update(env.ctx, p.ID, ProjectUpdateInput{Name: "X"}); err == nil {
		t.Fatal("Update proyek soft-deleted harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestSoftDeleteKeepsChildrenAndRestoreBringsBack(t *testing.T) {
	env := newTestEnv(t)
	p := env.mustCreate(t, ProjectInput{Name: "Dengan Anak"}).Project
	if err := env.svc.SetSetting(env.ctx, p.ID, "catatan", "nilai"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	env.insertRaw(t, `INSERT INTO requirements(id, project_id, title, kind, status, source, version, created_at, updated_at)
		VALUES (?, ?, 'R1', 'functional', 'draft', 'user', 1, ?, ?)`, db.NewID(), p.ID, db.NowUTC(), db.NowUTC())

	if err := env.svc.SoftDelete(env.ctx, p.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}
	if n := env.countRows(t, "requirements", "project_id = ?", p.ID); n != 1 {
		t.Errorf("requirements setelah soft delete = %d, want 1", n)
	}
	if n := env.countRows(t, "project_settings", "project_id = ?", p.ID); n != 1 {
		t.Errorf("project_settings setelah soft delete = %d, want 1", n)
	}

	// Pulihkan proyek soft-deleted mengembalikannya ke daftar aktif.
	if err := env.svc.Restore(env.ctx, p.ID); err != nil {
		t.Fatalf("Restore soft-deleted: %v", err)
	}
	got, err := env.svc.Get(env.ctx, p.ID)
	if err != nil || got.Project.Status != "active" {
		t.Fatalf("Get setelah restore = %+v, %v", got, err)
	}
	if got.Settings["catatan"] != "nilai" {
		t.Errorf("settings hilang setelah restore: %v", got.Settings)
	}
}

func TestPurgeRequiresConfirmationAndCascades(t *testing.T) {
	env := newTestEnv(t)
	p := env.mustCreate(t, ProjectInput{Name: "Proyek Hapus"}).Project
	other := env.mustCreate(t, ProjectInput{Name: "Proyek Lain"}).Project

	if err := env.svc.SetSetting(env.ctx, p.ID, "k", "v"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	env.insertRaw(t, `INSERT INTO requirements(id, project_id, title, kind, status, source, version, created_at, updated_at)
		VALUES (?, ?, 'R', 'functional', 'approved', 'user', 1, ?, ?)`, db.NewID(), p.ID, db.NowUTC(), db.NowUTC())
	env.insertRaw(t, `INSERT INTO project_ideas(id, project_id, what_to_build, created_at, updated_at) VALUES (?, ?, 'x', ?, ?)`,
		db.NewID(), p.ID, db.NowUTC(), db.NowUTC())
	env.insertRaw(t, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at) VALUES (?, ?, 'a.txt', 'h', 1, 'text', ?)`,
		db.NewID(), p.ID, db.NowUTC())
	// Proyek lain punya data yang tidak boleh ikut terhapus.
	if err := env.svc.SetSetting(env.ctx, other.ID, "k", "v2"); err != nil {
		t.Fatalf("SetSetting other: %v", err)
	}

	// Konfirmasi salah ditolak tanpa menghapus apa pun.
	err := env.svc.Purge(env.ctx, p.ID, "salah")
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "confirmName" {
		t.Errorf("field = %v", ae.Details["field"])
	}
	if n := env.countRows(t, "projects", "id = ?", p.ID); n != 1 {
		t.Fatal("Purge dengan konfirmasi salah menghapus proyek")
	}
	// Konfirmasi kosong juga ditolak.
	if err := env.svc.Purge(env.ctx, p.ID, ""); err == nil {
		t.Fatal("Purge tanpa konfirmasi harus gagal")
	}

	if err := env.svc.Purge(env.ctx, p.ID, "Proyek Hapus"); err != nil {
		t.Fatalf("Purge benar: %v", err)
	}
	if n := env.countRows(t, "projects", "id = ?", p.ID); n != 0 {
		t.Errorf("project row tersisa = %d", n)
	}
	for _, table := range []string{"project_settings", "requirements", "project_ideas", "file_index", "project_folders"} {
		if n := env.countRows(t, table, "project_id = ?", p.ID); n != 0 {
			t.Errorf("%s tersisa %d baris setelah purge", table, n)
		}
	}
	// Data proyek lain aman.
	if got, err := env.svc.Get(env.ctx, other.ID); err != nil || got.Settings["k"] != "v2" {
		t.Errorf("proyek lain terdampak purge: %+v, %v", got, err)
	}
	// Audit purge tetap ada (global, details memuat id & nama) dan audit lama project_id menjadi NULL.
	if n := env.auditCount(t, "project.purge"); n != 1 {
		t.Errorf("audit purge = %d", n)
	}
	pid, details := env.auditRow(t, "project.purge")
	if pid != "" {
		t.Errorf("audit purge project_id = %q, want kosong (global)", pid)
	}
	if !strings.Contains(details, p.ID) || !strings.Contains(details, "Proyek Hapus") {
		t.Errorf("details audit purge = %s", details)
	}
	if n := env.auditCount(t, "project.create"); n != 2 {
		t.Errorf("audit create hilang setelah purge: %d", n)
	}

	// Purge proyek yang tidak ada → not found.
	if err := env.svc.Purge(env.ctx, "tidak-ada", "X"); err == nil {
		t.Fatal("Purge proyek tak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestDuplicateCopiesMetadataAndSettingsWithoutFolder(t *testing.T) {
	env := newTestEnv(t)
	src := env.mustCreate(t, ProjectInput{Name: "Sumber", Description: "desc", TemplateKey: "web-app"})
	if err := env.svc.SetSetting(env.ctx, src.Project.ID, "agent_policy", `{"max":"L2"}`); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	dir := env.workspaceDir(t, "ws-dup")
	if err := mkdirAll(dir); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if _, err := env.svc.ConnectFolder(env.ctx, src.Project.ID, dir); err != nil {
		t.Fatalf("ConnectFolder: %v", err)
	}

	dup, err := env.svc.Duplicate(env.ctx, src.Project.ID)
	if err != nil {
		t.Fatalf("Duplicate: %v", err)
	}
	if dup.ID == src.Project.ID || dup.Name != "Sumber (Salinan)" {
		t.Errorf("duplicate = %+v", dup)
	}
	if dup.TemplateKey != "web-app" || dup.Description != "desc" || dup.Status != "active" {
		t.Errorf("metadata duplicate = %+v", dup)
	}
	if dup.Folder != nil {
		t.Errorf("duplicate tidak boleh menyalin folder: %+v", dup.Folder)
	}
	got, err := env.svc.Get(env.ctx, dup.ID)
	if err != nil {
		t.Fatalf("Get dup: %v", err)
	}
	if got.Settings["agent_policy"] != `{"max":"L2"}` {
		t.Errorf("settings tidak tersalin: %v", got.Settings)
	}
	if got.Settings["initial_stack"] != src.Settings["initial_stack"] {
		t.Errorf("initial_stack tidak tersalin: %v", got.Settings)
	}
	// Sumber tidak berubah & folder sumber tetap.
	srcGot, err := env.svc.Get(env.ctx, src.Project.ID)
	if err != nil || srcGot.Project.Folder == nil {
		t.Errorf("sumber berubah: %+v, %v", srcGot.Project.Folder, err)
	}
	// Nama panjang dipotong agar tetap ≤ 120 karakter.
	longName := strings.Repeat("a", 118)
	srcLong := env.mustCreate(t, ProjectInput{Name: longName}).Project
	dupLong, err := env.svc.Duplicate(env.ctx, srcLong.ID)
	if err != nil {
		t.Fatalf("Duplicate panjang: %v", err)
	}
	if len([]rune(dupLong.Name)) > 120 {
		t.Errorf("nama duplicate = %d karakter", len([]rune(dupLong.Name)))
	}
	if env.auditCount(t, "project.duplicate") != 2 {
		t.Errorf("audit duplicate = %d", env.auditCount(t, "project.duplicate"))
	}
	if _, err := env.svc.Duplicate(env.ctx, "tidak-ada"); err == nil {
		t.Fatal("Duplicate proyek tak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestProjectSettingsScopedAndValidated(t *testing.T) {
	env := newTestEnv(t)
	a := env.mustCreate(t, ProjectInput{Name: "A"}).Project
	b := env.mustCreate(t, ProjectInput{Name: "B"}).Project

	if err := env.svc.SetSetting(env.ctx, a.ID, "stack", "Go + Vue"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	got, err := env.svc.GetSetting(env.ctx, a.ID, "stack")
	if err != nil || got != "Go + Vue" {
		t.Fatalf("GetSetting A = %q, %v", got, err)
	}
	if got, err := env.svc.GetSetting(env.ctx, b.ID, "stack"); err != nil || got != "" {
		t.Fatalf("GetSetting B = %q, %v (harus terisolasi)", got, err)
	}

	if err := env.svc.SetSetting(env.ctx, a.ID, "  ", "v"); err == nil {
		t.Fatal("key kosong harus gagal")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	if _, err := env.svc.GetSetting(env.ctx, "tidak-ada", "stack"); err == nil {
		t.Fatal("GetSetting proyek tak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if err := env.svc.SetSetting(env.ctx, "tidak-ada", "k", "v"); err == nil {
		t.Fatal("SetSetting proyek tak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}

	// Update nilai (upsert).
	if err := env.svc.SetSetting(env.ctx, a.ID, "stack", "Rust"); err != nil {
		t.Fatalf("SetSetting update: %v", err)
	}
	if got, _ := env.svc.GetSetting(env.ctx, a.ID, "stack"); got != "Rust" {
		t.Errorf("nilai setelah update = %q", got)
	}
	if n := env.countRows(t, "project_settings", "project_id = ? AND key = 'stack'", a.ID); n != 1 {
		t.Errorf("baris setting ganda = %d", n)
	}
}

func TestUserTemplateSaveAndDelete(t *testing.T) {
	env := newTestEnv(t)

	if _, err := env.svc.SaveTemplate(env.ctx, TemplateInput{Name: "  "}); err == nil {
		t.Fatal("SaveTemplate tanpa nama harus gagal")
	} else {
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != "name" {
			t.Errorf("field = %v", ae.Details["field"])
		}
	}

	saved, err := env.svc.SaveTemplate(env.ctx, TemplateInput{
		Name:        "Template Tim",
		Description: "Deskripsi tim",
		StackNote:   "Go + Vue + SQLite",
	})
	if err != nil {
		t.Fatalf("SaveTemplate: %v", err)
	}
	if saved.Kind != "user" || !strings.HasPrefix(saved.TemplateKey, "user-") {
		t.Errorf("template user = %+v", saved)
	}
	if saved.StackNote != "Go + Vue + SQLite" {
		t.Errorf("stackNote = %q", saved.StackNote)
	}

	list, err := env.svc.Templates(env.ctx)
	if err != nil {
		t.Fatalf("Templates: %v", err)
	}
	if len(list) != 7 {
		t.Errorf("jumlah template = %d, want 7", len(list))
	}
	// Builtin muncul lebih dulu.
	if list[0].Kind != "builtin" || list[len(list)-1].Kind != "user" {
		t.Errorf("urutan template tidak builtin-dulu: %q .. %q", list[0].Kind, list[len(list)-1].Kind)
	}

	// Simpan proyek sebagai template.
	proj := env.mustCreate(t, ProjectInput{Name: "Proyek Sumber", TemplateKey: "rest-api"})
	fromProj, err := env.svc.SaveTemplate(env.ctx, TemplateInput{Name: "Dari Proyek", FromProjectID: proj.Project.ID})
	if err != nil {
		t.Fatalf("SaveTemplate dari proyek: %v", err)
	}
	if fromProj.StackNote != proj.Settings["initial_stack"] {
		t.Errorf("stackNote dari proyek = %q, want %q", fromProj.StackNote, proj.Settings["initial_stack"])
	}
	if _, err := env.svc.SaveTemplate(env.ctx, TemplateInput{Name: "X", FromProjectID: "tidak-ada"}); err == nil {
		t.Fatal("SaveTemplate proyek tak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}

	// Hapus template user; template bawaan tidak boleh dihapus.
	if err := env.svc.DeleteTemplate(env.ctx, saved.ID); err != nil {
		t.Fatalf("DeleteTemplate: %v", err)
	}
	if err := env.svc.DeleteTemplate(env.ctx, saved.ID); err == nil {
		t.Fatal("DeleteTemplate kedua harus gagal (not found)")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	var builtinID string
	if err := env.db.QueryRowContext(env.ctx, `SELECT id FROM project_templates WHERE template_key = 'blank'`).Scan(&builtinID); err != nil {
		t.Fatalf("ambil builtin: %v", err)
	}
	if err := env.svc.DeleteTemplate(env.ctx, builtinID); err == nil {
		t.Fatal("DeleteTemplate bawaan harus gagal")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	list, _ = env.svc.Templates(env.ctx)
	if len(list) != 7 {
		t.Errorf("jumlah template setelah hapus = %d, want 7 (6 builtin + 1 dari proyek)", len(list))
	}
}

func TestGetProjectFolderIncludedAndSoftDeletedHidden(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Dengan Folder"}).Project
	dir := env.workspaceDir(t, "ws-include")
	if err := mkdirAll(dir); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	folder, err := env.svc.ConnectFolder(env.ctx, proj.ID, dir)
	if err != nil {
		t.Fatalf("ConnectFolder: %v", err)
	}
	detail, err := env.svc.Get(env.ctx, proj.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if detail.Project.Folder == nil || detail.Project.Folder.ID != folder.ID {
		t.Fatalf("folder tidak muncul di Project: %+v", detail.Project.Folder)
	}
	listed, err := env.svc.List(env.ctx, "")
	if err != nil || len(listed) != 1 || listed[0].Folder == nil {
		t.Fatalf("folder tidak muncul di List: %+v, %v", listed, err)
	}
}
