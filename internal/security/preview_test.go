package security

import (
	"strings"
	"testing"

	"myflow/internal/uiux"
)

// TestCanvasPreviewCSPAndSanitization memastikan dokumen preview kanvas
// UI/UX selalu ber-CSP ketat, tidak memuat ulang navigasi/refresh/base dari
// konten halaman, dan mode DEBUG tidak menyertakan bridge preview/inspect.
func TestCanvasPreviewCSPAndSanitization(t *testing.T) {
	env := newSecEnv(t)
	if err := env.design.EnsureDefaultTokens(env.ctx, env.projectID); err != nil {
		t.Fatalf("EnsureDefaultTokens: %v", err)
	}
	page, err := env.uiux.CreatePage(env.ctx, env.projectID, uiux.PageInput{Name: "Login", Route: "/login"})
	if err != nil {
		t.Fatalf("CreatePage: %v", err)
	}
	malicious := `<!doctype html><html><head>
<meta http-equiv="refresh" content="0;url=https://evil.example/steal">
<base href="https://evil.example/">
</head><body>
<a href="javascript:alert(1)" data-myflow-id="btn-masuk-01">Masuk</a>
<a href="data:text/html,<script>alert(1)</script>" data-myflow-id="btn-lihat-01">Lihat</a>
<form action="https://evil.example/post" data-myflow-id="form-login-1"></form>
<script src="https://evil.example/x.js"></script>
<img src="https://evil.example/pixel.png" data-myflow-id="img-logo-01">
</body></html>`
	if _, err := env.uiux.SavePageVersion(env.ctx, env.projectID, page.ID, malicious, "uji", uiux.SaveOptions{}); err != nil {
		t.Fatalf("SavePageVersion: %v", err)
	}

	previewDoc, err := env.uiux.PreviewHTML(env.ctx, env.projectID, page.ID, "preview")
	if err != nil {
		t.Fatalf("PreviewHTML preview: %v", err)
	}
	requireStrictCSP(t, "uiux preview", previewDoc)
	if strings.Contains(strings.ToLower(previewDoc), `http-equiv="refresh"`) {
		t.Fatal("meta refresh halaman lolos ke dokumen preview")
	}
	if strings.Contains(strings.ToLower(previewDoc), "<base") {
		t.Fatal("tag <base> halaman lolos ke dokumen preview")
	}
	if !strings.Contains(previewDoc, "var SOURCE = 'myflow-canvas';") {
		t.Fatal("bridge preview tidak ada")
	}
	if !strings.Contains(previewDoc, "parent.postMessage") {
		t.Fatal("bridge preview tidak memakai parent.postMessage")
	}
	// Navigasi berbahaya dari halaman ditolak oleh bridge.
	for _, blocked := range []string{"javascript", "data", "vbscript"} {
		if !strings.Contains(previewDoc, blocked) {
			t.Logf("bridge tidak menyebut skema %s secara eksplisit", blocked)
		}
	}
	if !strings.Contains(previewDoc, "/^(javascript|data|vbscript):/i") {
		t.Fatal("bridge tidak memblokir skema javascript/data/vbscript")
	}

	inspectDoc, err := env.uiux.PreviewHTML(env.ctx, env.projectID, page.ID, "inspect")
	if err != nil {
		t.Fatalf("PreviewHTML inspect: %v", err)
	}
	requireStrictCSP(t, "uiux inspect", inspectDoc)
	if !strings.Contains(inspectDoc, "var MODE = 'inspect';") {
		t.Fatal("mode inspect tidak tertanam di bridge")
	}

	debugDoc, err := env.uiux.PreviewHTML(env.ctx, env.projectID, page.ID, "debug")
	if err != nil {
		t.Fatalf("PreviewHTML debug: %v", err)
	}
	requireStrictCSP(t, "uiux debug", debugDoc)
	if !strings.Contains(debugDoc, "<!--myflow-canvas-runtime-->") {
		t.Fatal("penanda runtime DEBUG tidak ada")
	}
	if strings.Contains(debugDoc, "var SOURCE = 'myflow-canvas';") {
		t.Fatal("mode DEBUG tidak boleh menyertakan bridge preview/inspect")
	}

	// Mode asing ditolak.
	if _, err := env.uiux.PreviewHTML(env.ctx, env.projectID, page.ID, "evil"); err == nil {
		t.Fatal("mode preview asing harus ditolak")
	}

	// PreviewSourceHTML (usulan AI) juga menerapkan CSP yang sama.
	srcDoc, err := env.uiux.PreviewSourceHTML(env.ctx, env.projectID, malicious, "preview")
	if err != nil {
		t.Fatalf("PreviewSourceHTML: %v", err)
	}
	requireStrictCSP(t, "uiux preview source", srcDoc)
}

// TestDesignPreviewCSP memastikan preview Design System ber-CSP ketat.
func TestDesignPreviewCSP(t *testing.T) {
	env := newSecEnv(t)
	if err := env.design.EnsureDefaultTokens(env.ctx, env.projectID); err != nil {
		t.Fatalf("EnsureDefaultTokens: %v", err)
	}
	doc, err := env.design.PreviewHTML(env.ctx, env.projectID, "")
	if err != nil {
		t.Fatalf("Design PreviewHTML: %v", err)
	}
	requireStrictCSP(t, "design preview", doc)
	if !strings.Contains(doc, "parent.postMessage") {
		t.Fatal("bridge design preview tidak ada")
	}
}

func requireStrictCSP(t *testing.T, label, doc string) {
	t.Helper()
	lower := strings.ToLower(doc)
	if !strings.Contains(lower, `http-equiv="content-security-policy"`) {
		t.Fatalf("%s: meta CSP tidak ada", label)
	}
	for _, directive := range []string{
		"default-src 'none'", "connect-src 'none'", "base-uri 'none'",
		"frame-src 'none'", "object-src 'none'", "form-action 'none'",
	} {
		if !strings.Contains(doc, directive) {
			t.Errorf("%s: CSP tidak memuat %q", label, directive)
		}
	}
	if strings.Contains(doc, "connect-src *") || strings.Contains(doc, "default-src *") || strings.Contains(doc, "unsafe-eval") {
		t.Errorf("%s: CSP terlalu longgar", label)
	}
}
