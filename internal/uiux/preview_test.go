package uiux

import (
	"strings"
	"testing"

	"myflow/internal/apperr"
)

const previewPageHTML = `<!doctype html><html lang="id"><head><meta charset="utf-8"><meta http-equiv="refresh" content="0;url=https://evil.test"><meta http-equiv="Content-Security-Policy" content="default-src *"><base href="https://evil.test/"><title>Halaman</title><style>.x{color:var(--color-primary,#3b82f6)}</style></head><body><main data-myflow-id="pv-main-01"><a data-myflow-id="pv-link-01" href="/produk">Ke produk</a><button data-myflow-id="pv-btn-01" onclick="this.textContent='OK'">Ubah</button></main><script>window.__mfTest = 1;</script></body></html>`

func TestPreviewHTMLInjectsCSPTokensAndBridge(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	otherProject := env.createProject(t, "Lain")
	page := env.createPage(t, projectID, "Halaman", "/halaman")
	otherPage := env.createPage(t, otherProject, "Lain", "/lain")

	now := "2026-01-01T00:00:00Z"
	env.insertRaw(t, `INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
		VALUES ('tok-1', ?, 'color', 'color-primary', '#3b82f6', '', ?, ?)`, projectID, now, now)
	env.insertRaw(t, `INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
		VALUES ('tok-evil', ?, 'color', 'color-evil', ?, '', ?, ?)`, projectID, `#fff;}</style><script>alert(1)</script>`, now, now)
	env.insertRaw(t, `INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
		VALUES ('tok-other', ?, 'color', 'color-other', '#000000', '', ?, ?)`, otherProject, now, now)

	saveHTML(t, env, projectID, page.ID, previewPageHTML, SaveOptions{})
	saveHTML(t, env, otherProject, otherPage.ID, `<main data-myflow-id="ot-main-01">x</main>`, SaveOptions{})

	html, err := env.svc.PreviewHTML(env.ctx, projectID, page.ID, ModePreview)
	if err != nil {
		t.Fatalf("PreviewHTML: %v", err)
	}
	// CSP ketat di-inject; meta milik pengguna (refresh/CSP) & base dibuang.
	if strings.Count(html, `http-equiv="Content-Security-Policy"`) != 1 {
		t.Errorf("CSP harus tepat satu: %d", strings.Count(html, `http-equiv="Content-Security-Policy"`))
	}
	for _, want := range []string{"default-src 'none'", "connect-src 'none'", "form-action 'none'", "base-uri 'none'", "script-src 'unsafe-inline'", "style-src 'unsafe-inline'", "img-src data:"} {
		if !strings.Contains(html, want) {
			t.Errorf("CSP tidak memuat %q", want)
		}
	}
	if strings.Contains(strings.ToLower(html), "<base") {
		t.Errorf("base tag pengguna harus dibuang")
	}
	if strings.Contains(html, "evil.test") && strings.Contains(html, "url=https://evil.test") {
		t.Errorf("meta refresh pengguna harus dibuang")
	}
	if strings.Index(html, "Content-Security-Policy") > strings.Index(html, "<title>") {
		t.Errorf("CSP harus berada sebelum konten pengguna")
	}
	// Token proyek menjadi CSS variable; nilai berbahaya di-escape; token proyek lain tidak ikut.
	if !strings.Contains(html, "--color-primary: #3b82f6;") {
		t.Errorf("token color-primary tidak di-inject")
	}
	if strings.Contains(html, "--color-other") {
		t.Errorf("token proyek lain bocor ke preview")
	}
	if strings.Contains(html, "<script>alert(1)</script>") {
		t.Errorf("nilai token berbahaya tidak di-escape: %s", html)
	}
	if !strings.Contains(html, `\3c `) {
		t.Errorf("escape CSS token tidak terlihat")
	}
	// Konten pengguna (termasuk script & handler) dipertahankan untuk PREVIEW.
	if !strings.Contains(html, "window.__mfTest = 1;") {
		t.Errorf("script halaman hilang")
	}
	if !strings.Contains(html, `onclick="this.textContent='OK'"`) {
		t.Errorf("handler onclick halaman hilang")
	}
	// Bridge mode preview disuntikkan sebelum </body>.
	if !strings.Contains(html, "var MODE = 'preview';") {
		t.Errorf("bridge preview tidak memuat mode preview")
	}
	bridgePos := strings.Index(html, "var SOURCE = 'myflow-canvas';")
	bodyEnd := strings.LastIndex(html, "</body>")
	if bridgePos < 0 || bodyEnd < 0 || bridgePos > bodyEnd {
		t.Errorf("bridge harus berada sebelum </body> (bridge=%d body=%d)", bridgePos, bodyEnd)
	}
	if strings.Index(html, "window.__mfTest") > bridgePos {
		t.Errorf("bridge harus setelah konten halaman")
	}

	// Mode INSPECT (case-insensitive) mem-bake mode inspect.
	inspectHTML, err := env.svc.PreviewHTML(env.ctx, projectID, page.ID, "INSPECT")
	if err != nil {
		t.Fatalf("PreviewHTML inspect: %v", err)
	}
	if !strings.Contains(inspectHTML, "var MODE = 'inspect';") {
		t.Errorf("bridge inspect tidak memuat mode inspect")
	}
	// Kosong → default preview.
	defaultHTML, err := env.svc.PreviewHTML(env.ctx, projectID, page.ID, "")
	if err != nil || !strings.Contains(defaultHTML, "var MODE = 'preview';") {
		t.Errorf("mode kosong harus default preview: %v", err)
	}
	// Mode DEBUG: dokumen memuat penanda runtime (disuntik oleh frontend) &
	// tidak memuat bridge PREVIEW/INSPECT; CSP, token, dan pembersihan tetap jalan.
	debugHTML, err := env.svc.PreviewHTML(env.ctx, projectID, page.ID, "DEBUG")
	if err != nil {
		t.Fatalf("PreviewHTML debug: %v", err)
	}
	if !strings.Contains(debugHTML, "<!--myflow-canvas-runtime-->") {
		t.Errorf("preview debug tidak memuat penanda runtime")
	}
	if strings.Contains(debugHTML, "var SOURCE = 'myflow-canvas';") {
		t.Errorf("preview debug tidak boleh memuat bridge mode preview/inspect")
	}
	if strings.Count(debugHTML, `http-equiv="Content-Security-Policy"`) != 1 || !strings.Contains(debugHTML, "connect-src 'none'") {
		t.Errorf("CSP preview debug hilang")
	}
	if !strings.Contains(debugHTML, "--color-primary: #3b82f6;") {
		t.Errorf("token preview debug hilang")
	}
	if strings.Contains(debugHTML, "url=https://evil.test") {
		t.Errorf("meta refresh pengguna lolos di mode debug")
	}
	markerPos := strings.Index(debugHTML, "<!--myflow-canvas-runtime-->")
	mainPos := strings.Index(debugHTML, `data-myflow-id="pv-main-01"`)
	if markerPos < 0 || mainPos < 0 || markerPos > mainPos {
		t.Errorf("penanda runtime harus sebelum konten halaman (marker=%d main=%d)", markerPos, mainPos)
	}
	if !strings.Contains(debugHTML, "window.__mfTest = 1;") {
		t.Errorf("script halaman hilang di mode debug")
	}

	// Mode tak dikenal ditolak.
	if _, err := env.svc.PreviewHTML(env.ctx, projectID, page.ID, "bogus"); err == nil {
		t.Fatal("mode tak dikenal harus ditolak")
	} else {
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != "mode" {
			t.Errorf("detail field = %v, want mode", ae.Details["field"])
		}
	}
	// Halaman proyek lain → 404.
	if _, err := env.svc.PreviewHTML(env.ctx, projectID, otherPage.ID, ModePreview); err == nil {
		t.Fatal("preview halaman proyek lain harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestPreviewHTMLFragmentWithoutBodyGetsBridge(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Fragmen", "/fragmen")
	saveHTML(t, env, projectID, page.ID, `<main data-myflow-id="frag-main-01">Hai</main>`, SaveOptions{})

	html, err := env.svc.PreviewHTML(env.ctx, projectID, page.ID, ModePreview)
	if err != nil {
		t.Fatalf("PreviewHTML fragmen: %v", err)
	}
	if !strings.Contains(html, "var MODE = 'preview';") {
		t.Errorf("bridge tidak disuntikkan pada fragmen tanpa </body>")
	}
	if !strings.HasSuffix(strings.TrimSpace(html), "</script>") {
		t.Errorf("bridge fragmen harus di akhir dokumen: %q", html[len(html)-80:])
	}
	if !strings.HasPrefix(html, "<!doctype html>") {
		t.Errorf("dokumen preview harus diawali doctype")
	}
}
