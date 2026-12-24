package uiux

import (
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func TestSameNodeKeysAcrossProjectsAreIndependent(t *testing.T) {
	env := newTestEnv(t)
	p1 := env.createProject(t, "P1")
	p2 := env.createProject(t, "P2")
	page1 := env.createPage(t, p1, "Satu", "/satu")
	page2 := env.createPage(t, p2, "Dua", "/dua")

	html := `<main data-myflow-id="page-main-01"><p>Halo</p></main>`
	res1 := saveHTML(t, env, p1, page1.ID, html, SaveOptions{})
	if len(res1.AssignedKeys) != 1 || res1.AssignedKeys[0] != "page-p-01" {
		t.Fatalf("p1 assigned = %v, want [page-p-01]", res1.AssignedKeys)
	}
	res2 := saveHTML(t, env, p2, page2.ID, html, SaveOptions{})
	if len(res2.AssignedKeys) != 1 || res2.AssignedKeys[0] != "page-p-01" {
		t.Fatalf("p2 assigned = %v, want [page-p-01]", res2.AssignedKeys)
	}
	// Simpan ulang masing-masing proyek yang memiliki key identik harus tetap sukses.
	res1b := saveHTML(t, env, p1, page1.ID, res1.HTML, SaveOptions{})
	res2b := saveHTML(t, env, p2, page2.ID, res2.HTML, SaveOptions{})
	if res1b.Version != 3 || res2b.Version != 3 {
		t.Fatalf("versi resave = %d / %d, want 3", res1b.Version, res2b.Version)
	}
	if _, err := env.svc.RestorePageVersion(env.ctx, p1, page1.ID, 2, ""); err != nil {
		t.Fatalf("restore p1 saat proyek lain punya key sama: %v", err)
	}

	// Proyek ketiga juga sah memakai key yang sama...
	p3 := env.createProject(t, "P3")
	page3 := env.createPage(t, p3, "Tiga", "/tiga")
	if _, err := env.svc.SavePageVersion(env.ctx, p3, page3.ID, `<div data-myflow-id="page-main-01">x</div>`, "", SaveOptions{}); err != nil {
		t.Fatalf("p3 harus boleh memakai key sama: %v", err)
	}
	// ...tetapi halaman lain di proyek yang sama tetap asing.
	page1b := env.createPage(t, p1, "Lain", "/lain")
	_, err := env.svc.SavePageVersion(env.ctx, p1, page1b.ID, `<div data-myflow-id="page-main-01">x</div>`, "", SaveOptions{})
	ae := requireCode(t, err, CodeNodeIDForeign)
	if keys, ok := ae.Details["nodeKeys"].([]string); !ok || len(keys) != 1 || keys[0] != "page-main-01" {
		t.Errorf("detail nodeKeys = %#v", ae.Details["nodeKeys"])
	}
}

func TestPreviewStripsMetaAndBaseInForeignContextsAndShortComments(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Halaman", "/halaman")

	html := `<!doctype html><html><head><title>X</title></head><body>
<svg><style><meta http-equiv="refresh" content="0;url=https://evil.test/one"></style><base href="https://evil.test/two"></svg>
<main data-myflow-id="pv-safe-01">Aman</main>
</body></html>`
	if _, err := env.svc.SavePageVersion(env.ctx, projectID, page.ID, html, "", SaveOptions{}); err != nil {
		t.Fatalf("SavePageVersion: %v", err)
	}
	preview, err := env.svc.PreviewHTML(env.ctx, projectID, page.ID, ModePreview)
	if err != nil {
		t.Fatalf("PreviewHTML: %v", err)
	}
	lower := strings.ToLower(preview)
	if strings.Contains(lower, `http-equiv="refresh"`) || strings.Contains(lower, "evil.test") {
		t.Errorf("meta refresh / URL berbahaya lolos ke preview: %s", preview)
	}
	if strings.Contains(lower, "<base") {
		t.Errorf("base lolos ke preview")
	}
	if strings.Count(preview, `http-equiv="Content-Security-Policy"`) != 1 {
		t.Errorf("CSP harus tepat satu")
	}
	if !strings.Contains(preview, `data-myflow-id="pv-safe-01"`) || !strings.Contains(preview, "var MODE = 'preview';") {
		t.Errorf("konten / bridge preview hilang")
	}

	// Komentar pendek <!--> tidak boleh menelan sisa dokumen.
	page2 := env.createPage(t, projectID, "Komentar", "/komentar")
	html2 := `<!--><meta http-equiv="refresh" content="0;url=https://evil.test/short"><main data-myflow-id="short-main-01">Hai</main>`
	if _, err := env.svc.SavePageVersion(env.ctx, projectID, page2.ID, html2, "", SaveOptions{}); err != nil {
		t.Fatalf("SavePageVersion komentar pendek: %v", err)
	}
	preview2, err := env.svc.PreviewHTML(env.ctx, projectID, page2.ID, ModePreview)
	if err != nil {
		t.Fatalf("PreviewHTML komentar pendek: %v", err)
	}
	lower2 := strings.ToLower(preview2)
	if strings.Contains(lower2, `http-equiv="refresh"`) || strings.Contains(lower2, "evil.test/short") {
		t.Errorf("meta refresh setelah <!--> lolos ke preview: %s", preview2)
	}
	if !strings.Contains(preview2, `data-myflow-id="short-main-01"`) {
		t.Errorf("elemen setelah <!--> hilang dari preview")
	}
}

func TestTokenizerBrowserDivergenceGuards(t *testing.T) {
	t.Run("komentar pendek", func(t *testing.T) {
		els := scanElements(`<!--><div data-myflow-id="short-main-01">Hai</div>`)
		if len(els) != 1 || els[0].Key != "short-main-01" || els[0].Label != "Hai" {
			t.Fatalf("els = %+v", els)
		}
	})
	t.Run("xmp dan plaintext bukan elemen", func(t *testing.T) {
		els := scanElements(`<xmp><div data-myflow-id="xmp-fake-01">x</div></xmp><plaintext><p data-myflow-id="pt-fake-01">y</p><span>z</span>`)
		if len(els) != 0 {
			t.Fatalf("els = %+v, want kosong", els)
		}
	})
	t.Run("style di svg berakhir di svg", func(t *testing.T) {
		els := scanElements(`<svg><style>.a{fill:red}</style></svg><div data-myflow-id="after-svg-01">hi</div>`)
		if len(els) != 2 || els[0].Tag != "svg" || els[1].Key != "after-svg-01" || els[1].Tag != "div" {
			t.Fatalf("els = %+v", els)
		}
	})
	t.Run("style di svg tanpa penutup style", func(t *testing.T) {
		els := scanElements(`<svg><style>.a{fill:red}</svg><div data-myflow-id="after-svg-02">hi</div>`)
		if len(els) != 2 || els[0].Tag != "svg" || els[1].Key != "after-svg-02" || els[1].Tag != "div" {
			t.Fatalf("els = %+v", els)
		}
	})
	t.Run("script double escaped", func(t *testing.T) {
		els := scanElements(`<script><!--<script></script><div data-myflow-id="script-fake-01">hi</div></script>--><main data-myflow-id="real-main-01">ok</main>`)
		if len(els) != 1 || els[0].Key != "real-main-01" || els[0].Label != "ok" {
			t.Fatalf("els = %+v", els)
		}
	})
	t.Run("elemen body di-hoist browser tetap dipindai", func(t *testing.T) {
		els := scanElements(`<html><head><div data-myflow-id="head-div-01">d</div><title>x</title></head><p data-myflow-id="between-p-01">p</p><body><main data-myflow-id="body-main-01">m</main></body><span data-myflow-id="after-span-01">s</span></html>`)
		got := make([]string, 0, len(els))
		for _, el := range els {
			got = append(got, el.Key)
		}
		want := []string{"head-div-01", "between-p-01", "body-main-01", "after-span-01"}
		if len(got) != len(want) {
			t.Fatalf("key = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("key[%d] = %q, want %q (semua: %v)", i, got[i], want[i], got)
			}
		}
	})
	t.Run("template berisi body tidak menonaktifkan pemindaian", func(t *testing.T) {
		els := scanElements(`<template><body></body></template><main data-myflow-id="tp-main-01">x</main>`)
		if len(els) != 1 || els[0].Key != "tp-main-01" {
			t.Fatalf("els = %+v", els)
		}
	})
}

func TestPreviewBridgeNotPlacedInsideInertElements(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Halaman", "/halaman")
	html := `<template><div></body></div></template><svg><style></body></style></svg><main data-myflow-id="bp-main-01">x</main>`
	if _, err := env.svc.SavePageVersion(env.ctx, projectID, page.ID, html, "", SaveOptions{}); err != nil {
		t.Fatalf("SavePageVersion: %v", err)
	}
	preview, err := env.svc.PreviewHTML(env.ctx, projectID, page.ID, ModePreview)
	if err != nil {
		t.Fatalf("PreviewHTML: %v", err)
	}
	bridgePos := strings.Index(preview, "var SOURCE = 'myflow-canvas';")
	if bridgePos < 0 {
		t.Fatal("bridge tidak ditemukan")
	}
	tplPos := strings.Index(preview, "</template>")
	mainPos := strings.Index(preview, `data-myflow-id="bp-main-01"`)
	if tplPos < 0 || mainPos < 0 || bridgePos < tplPos || bridgePos < mainPos {
		t.Errorf("bridge harus berada setelah konten halaman (tpl=%d main=%d bridge=%d)", tplPos, mainPos, bridgePos)
	}
}

func TestKeysInsideSkippedSubtreeValidatedAndAvoidCollisions(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Halaman", "/halaman")

	// Format invalid di dalam anak <svg> tetap ditolak.
	_, err := env.svc.SavePageVersion(env.ctx, projectID, page.ID,
		`<svg><g data-myflow-id="BAD_KEY"></g></svg><div>x</div>`, "", SaveOptions{})
	requireCode(t, err, CodeNodeIDFormat)

	// Duplikat antara anak <svg> dan body ditolak.
	_, err = env.svc.SavePageVersion(env.ctx, projectID, page.ID,
		`<svg><g data-myflow-id="dup-key-01"></g></svg><div data-myflow-id="dup-key-01">x</div>`, "", SaveOptions{})
	requireCode(t, err, CodeNodeIDDuplicate)

	// Alokator key sistem menghindari key eksplisit yang ada di subpohon terlewati.
	res, err := env.svc.SavePageVersion(env.ctx, projectID, page.ID,
		`<svg><g data-myflow-id="page-div-01"></g></svg><div>x</div>`, "", SaveOptions{})
	if err != nil {
		t.Fatalf("SavePageVersion: %v", err)
	}
	if strings.Count(res.HTML, `data-myflow-id="page-div-01"`) != 1 {
		t.Errorf("key page-div-01 duplikat di HTML: %s", res.HTML)
	}
	assigned := strings.Join(res.AssignedKeys, ",")
	if strings.Contains(assigned, "page-div-01") {
		t.Errorf("alokator memberi key yang sudah dipakai di subpohon terlewati: %v", res.AssignedKeys)
	}
	for _, k := range []string{"page-svg-01", "page-div-02"} {
		if !hasString(res.AssignedKeys, k) {
			t.Errorf("assignedKeys = %v, want memuat %s", res.AssignedKeys, k)
		}
	}
}

func TestLastChangedVersionCountsRemovalAndReadd(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Halaman", "/halaman")
	withP := `<main data-myflow-id="lc-main-01"><p data-myflow-id="lc-p-01">A</p></main>`
	saveHTML(t, env, projectID, page.ID, withP, SaveOptions{})
	saveHTML(t, env, projectID, page.ID, `<main data-myflow-id="lc-main-01">x</main>`, SaveOptions{
		AllowRemoveKeys: []string{"lc-p-01"},
	})
	saveHTML(t, env, projectID, page.ID, withP, SaveOptions{})
	detail, err := env.svc.GetPage(env.ctx, projectID, page.ID)
	if err != nil {
		t.Fatalf("GetPage: %v", err)
	}
	var p Node
	for _, n := range detail.Nodes {
		if n.NodeKey == "lc-p-01" {
			p = n
		}
	}
	if p.ID == "" || p.LastChangedVersion != 4 {
		t.Errorf("lastChangedVersion lc-p-01 = %d, want 4 (node %+v)", p.LastChangedVersion, p)
	}
}

func TestNodeRelationsRejectsSoftDeletedProject(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Halaman", "/halaman")
	saveHTML(t, env, projectID, page.ID, `<main data-myflow-id="sd-main-01"><p data-myflow-id="sd-p-01">x</p></main>`, SaveOptions{})
	node := env.nodeByKey(t, projectID, "sd-p-01")
	env.insertRaw(t, `UPDATE projects SET deleted_at = ? WHERE id = ?`, "2026-01-01T00:00:00Z", projectID)
	if _, err := env.svc.ListNodeRelations(env.ctx, node.ID); err == nil {
		t.Fatal("ListNodeRelations proyek soft-deleted harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestPreviewEscapesBackslashAndCommentInTokenValue(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Halaman", "/halaman")
	now := "2026-01-01T00:00:00Z"
	env.insertRaw(t, `INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
		VALUES ('tok-bs', ?, 'color', 'color-bs', ?, '', ?, ?)`, projectID, `red\`, now, now)
	env.insertRaw(t, `INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
		VALUES ('tok-cm', ?, 'color', 'color-cm', ?, '', ?, ?)`, projectID, `blue/*`, now, now)
	saveHTML(t, env, projectID, page.ID, `<main data-myflow-id="esc-main-01">x</main>`, SaveOptions{})
	preview, err := env.svc.PreviewHTML(env.ctx, projectID, page.ID, ModePreview)
	if err != nil {
		t.Fatalf("PreviewHTML: %v", err)
	}
	if strings.Contains(preview, `--color-bs: red\;`) {
		t.Errorf("backslash tidak di-escape: %s", preview)
	}
	if strings.Contains(preview, `--color-cm: blue/*;`) {
		t.Errorf("komentar CSS tidak dinetralkan: %s", preview)
	}
}
