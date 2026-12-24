package uiux

import (
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/knowledge"
)

func (e *testEnv) createPage(t *testing.T, projectID, name, route string) Page {
	t.Helper()
	p, err := e.svc.CreatePage(e.ctx, projectID, PageInput{Name: name, Route: route})
	if err != nil {
		t.Fatalf("CreatePage: %v", err)
	}
	return p
}

func TestPagesCRUDAndStarterHTML(t *testing.T) {
	env := newTestEnv(t)
	idx := &recordingIndexer{}
	env.svc.SetIndexer(idx)
	projectID := env.createProject(t, "Toko Online")
	otherProject := env.createProject(t, "Proyek Lain")

	page, err := env.svc.CreatePage(env.ctx, projectID, PageInput{
		Name:        "Daftar Produk",
		Route:       "/produk",
		Description: "Halaman katalog produk",
	})
	if err != nil {
		t.Fatalf("CreatePage: %v", err)
	}
	if page.ID == "" || page.ProjectID != projectID || page.Version != 1 {
		t.Fatalf("page awal tidak sesuai: %+v", page)
	}
	if page.Name != "Daftar Produk" || page.Route != "/produk" || page.Description != "Halaman katalog produk" {
		t.Fatalf("metadata page tidak sesuai: %+v", page)
	}
	if page.LayoutJSON != "{}" || page.ResponsiveRulesJSON != "{}" {
		t.Errorf("default JSON metadata = %q / %q, want {}", page.LayoutJSON, page.ResponsiveRulesJSON)
	}
	if page.UXFlow == nil || len(page.UXFlow) != 0 {
		t.Errorf("UXFlow awal harus slice kosong, dapat %#v", page.UXFlow)
	}
	if !strings.HasPrefix(strings.ToLower(page.HTML), "<!doctype html>") {
		t.Errorf("starter HTML harus diawali doctype: %q", page.HTML)
	}
	if !strings.Contains(page.HTML, "<body>") || !strings.Contains(page.HTML, "</body>") {
		t.Errorf("starter HTML harus punya body: %q", page.HTML)
	}
	if !strings.Contains(page.HTML, "Daftar Produk") || !strings.Contains(page.HTML, "font-family:") {
		t.Errorf("starter HTML harus memuat nama halaman & layout dasar: %q", page.HTML)
	}
	if n := env.countRows(t, "ui_nodes", "page_id = ?", page.ID); n != 0 {
		t.Errorf("starter HTML kosong harus menghasilkan 0 node, dapat %d", n)
	}
	versions, err := env.svc.ListVersions(env.ctx, projectID, page.ID)
	if err != nil || len(versions) != 1 || versions[0].Version != 1 {
		t.Fatalf("versi awal = %+v, %v", versions, err)
	}
	if versions[0].HTML != page.HTML || versions[0].Author != "user" {
		t.Errorf("versi 1 tidak menyimpan starter HTML: %+v", versions[0])
	}
	if env.auditCount(t, "ui.page.create") != 1 {
		t.Errorf("audit ui.page.create = %d", env.auditCount(t, "ui.page.create"))
	}
	pid, details := env.lastAuditDetails(t, "ui.page.create")
	if pid != projectID || details["name"] != "Daftar Produk" {
		t.Errorf("audit create tidak sesuai: %s %+v", pid, details)
	}
	if idx.count(knowledge.EntityUIPage, page.ID) == 0 {
		t.Errorf("hook knowledge page tidak dipanggil: %+v", idx.calls)
	}

	// Daftar halaman terfilter proyek.
	list, err := env.svc.ListPages(env.ctx, projectID)
	if err != nil || len(list) != 1 || list[0].ID != page.ID {
		t.Fatalf("ListPages = %+v, %v", list, err)
	}
	otherList, err := env.svc.ListPages(env.ctx, otherProject)
	if err != nil || len(otherList) != 0 {
		t.Fatalf("ListPages proyek lain = %+v, %v", otherList, err)
	}

	// Update metadata: nama, route, deskripsi, layout, responsive, UX flow.
	updated, err := env.svc.UpdatePage(env.ctx, projectID, page.ID, PageInput{
		Name:                "Katalog Produk",
		Route:               "/katalog",
		Description:         "Diperbarui",
		LayoutJSON:          `{"columns":3,"sidebar":false}`,
		ResponsiveRulesJSON: `{"md":"2 kolom"}`,
		UXFlow:              []FlowTransition{{FromNode: "produk-btn-beli-01", Event: "click", ToPage: "/keranjang"}},
	})
	if err != nil {
		t.Fatalf("UpdatePage: %v", err)
	}
	if updated.Name != "Katalog Produk" || updated.Route != "/katalog" || updated.Version != 1 {
		t.Errorf("UpdatePage hasil = %+v", updated)
	}
	if !strings.Contains(updated.LayoutJSON, `"columns":3`) || !strings.Contains(updated.ResponsiveRulesJSON, `"md"`) {
		t.Errorf("layout/responsive tidak tersimpan: %q / %q", updated.LayoutJSON, updated.ResponsiveRulesJSON)
	}
	if len(updated.UXFlow) != 1 || updated.UXFlow[0].FromNode != "produk-btn-beli-01" ||
		updated.UXFlow[0].Event != "click" || updated.UXFlow[0].ToPage != "/keranjang" {
		t.Errorf("UXFlow tersimpan = %+v", updated.UXFlow)
	}
	if env.auditCount(t, "ui.page.update") != 1 {
		t.Errorf("audit ui.page.update tidak tercatat")
	}
	detail, err := env.svc.GetPage(env.ctx, projectID, page.ID)
	if err != nil || detail.Page.Name != "Katalog Produk" {
		t.Fatalf("GetPage = %+v, %v", detail, err)
	}

	// Hapus halaman + cascade versi/node.
	if err := env.svc.DeletePage(env.ctx, projectID, page.ID); err != nil {
		t.Fatalf("DeletePage: %v", err)
	}
	if _, err := env.svc.GetPage(env.ctx, projectID, page.ID); err == nil {
		t.Fatal("GetPage setelah delete harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if n := env.countRows(t, "ui_versions", "page_id = ?", page.ID); n != 0 {
		t.Errorf("versi tidak ter-cascade: %d", n)
	}
	if env.auditCount(t, "ui.page.delete") != 1 {
		t.Errorf("audit ui.page.delete tidak tercatat")
	}
	if idx.count(knowledge.EntityUIPage, page.ID) < 2 {
		t.Errorf("hook knowledge tidak dipanggil saat update/delete: %+v", idx.calls)
	}
}

func TestPageRouteUniquePerProject(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	otherProject := env.createProject(t, "Lain")
	env.createPage(t, projectID, "Satu", "/produk")

	// Route sama di proyek yang sama ditolak.
	_, err := env.svc.CreatePage(env.ctx, projectID, PageInput{Name: "Dua", Route: "/produk"})
	ae := requireCode(t, err, apperr.CodeDBConflict)
	if ae.Details["field"] != "route" {
		t.Errorf("detail field = %v, want route", ae.Details["field"])
	}
	// Route sama di proyek lain boleh.
	env.createPage(t, otherProject, "Satu", "/produk")

	// Banyak halaman dengan route kosong boleh.
	p2 := env.createPage(t, projectID, "Draft A", "")
	p3 := env.createPage(t, projectID, "Draft B", "")
	if p2.Route != "" || p3.Route != "" {
		t.Fatalf("route kosong gagal dibuat")
	}
	// Update ke route yang sudah dipakai ditolak; ke route sendiri boleh.
	if _, err := env.svc.UpdatePage(env.ctx, projectID, p2.ID, PageInput{Name: "Draft A", Route: "/produk"}); err == nil {
		t.Fatal("UpdatePage ke route duplikat harus ditolak")
	} else {
		ae := requireCode(t, err, apperr.CodeDBConflict)
		if ae.Details["field"] != "route" {
			t.Errorf("detail field = %v, want route", ae.Details["field"])
		}
	}
	if _, err := env.svc.UpdatePage(env.ctx, projectID, p2.ID, PageInput{Name: "Draft A", Route: ""}); err != nil {
		t.Fatalf("route kosong harus boleh diupdate: %v", err)
	}
}

func TestPageInputValidation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")

	longName := strings.Repeat("a", maxPageNameLen+1)
	longDesc := strings.Repeat("d", maxPageDescLen+1)
	longRoute := "/" + strings.Repeat("r", maxPageRouteLen)
	cases := []struct {
		name  string
		input PageInput
		field string
	}{
		{"nama kosong", PageInput{Name: "   "}, "name"},
		{"nama terlalu panjang", PageInput{Name: longName}, "name"},
		{"route dengan spasi", PageInput{Name: "A", Route: "/a b"}, "route"},
		{"route karakter aneh", PageInput{Name: "A", Route: "/a<b>"}, "route"},
		{"route terlalu panjang", PageInput{Name: "A", Route: longRoute}, "route"},
		{"deskripsi terlalu panjang", PageInput{Name: "A", Description: longDesc}, "description"},
		{"layout bukan JSON", PageInput{Name: "A", LayoutJSON: "{bukan json"}, "layoutJson"},
		{"layout array", PageInput{Name: "A", LayoutJSON: "[1,2]"}, "layoutJson"},
		{"layout terlalu panjang", PageInput{Name: "A", LayoutJSON: `{"x":"` + strings.Repeat("x", maxPageJSONLen) + `"}`}, "layoutJson"},
		{"responsive invalid", PageInput{Name: "A", ResponsiveRulesJSON: "nope"}, "responsiveRulesJson"},
		{"flow from_node invalid", PageInput{Name: "A", UXFlow: []FlowTransition{{FromNode: "BAD", Event: "click", ToPage: "/x"}}}, "uxFlow"},
		{"flow event invalid", PageInput{Name: "A", UXFlow: []FlowTransition{{FromNode: "a-b-01", Event: "Click!", ToPage: "/x"}}}, "uxFlow"},
		{"flow to_page kosong", PageInput{Name: "A", UXFlow: []FlowTransition{{FromNode: "a-b-01", Event: "click", ToPage: ""}}}, "uxFlow"},
		{"flow to_page invalid", PageInput{Name: "A", UXFlow: []FlowTransition{{FromNode: "a-b-01", Event: "click", ToPage: "/a b"}}}, "uxFlow"},
	}
	for _, tc := range cases {
		_, err := env.svc.CreatePage(env.ctx, projectID, tc.input)
		if err == nil {
			t.Errorf("%s: CreatePage harus gagal", tc.name)
			continue
		}
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != tc.field {
			t.Errorf("%s: detail field = %v, want %s", tc.name, ae.Details["field"], tc.field)
		}
	}
	// Proyek tidak ada / soft-deleted → 404.
	if _, err := env.svc.CreatePage(env.ctx, "tidak-ada", PageInput{Name: "A"}); err == nil {
		t.Fatal("CreatePage proyek tidak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	p := env.createPage(t, projectID, "Valid", "/valid")
	deletedProject := env.createProject(t, "Dihapus")
	env.insertRaw(t, `UPDATE projects SET deleted_at = ? WHERE id = ?`, "2026-01-01T00:00:00Z", deletedProject)
	if _, err := env.svc.ListPages(env.ctx, deletedProject); err == nil {
		t.Fatal("ListPages proyek soft-deleted harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := env.svc.UpdatePage(env.ctx, projectID, "tidak-ada", PageInput{Name: "X"}); err == nil {
		t.Fatal("UpdatePage id tidak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if err := env.svc.DeletePage(env.ctx, projectID, p.ID); err != nil {
		t.Fatalf("DeletePage valid: %v", err)
	}
}

func TestPageIsolationAcrossProjects(t *testing.T) {
	env := newTestEnv(t)
	p1 := env.createProject(t, "P1")
	p2 := env.createProject(t, "P2")
	page := env.createPage(t, p1, "Halaman", "/halaman")

	if _, err := env.svc.GetPage(env.ctx, p2, page.ID); err == nil {
		t.Fatal("GetPage lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := env.svc.UpdatePage(env.ctx, p2, page.ID, PageInput{Name: "X"}); err == nil {
		t.Fatal("UpdatePage lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := env.svc.SavePageVersion(env.ctx, p2, page.ID, "<body><p>x</p></body>", "", SaveOptions{}); err == nil {
		t.Fatal("SavePageVersion lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if err := env.svc.DeletePage(env.ctx, p2, page.ID); err == nil {
		t.Fatal("DeletePage lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := env.svc.ListVersions(env.ctx, p2, page.ID); err == nil {
		t.Fatal("ListVersions lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := env.svc.PreviewHTML(env.ctx, p2, page.ID, ModePreview); err == nil {
		t.Fatal("PreviewHTML lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}
