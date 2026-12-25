package security

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	jsBlockCommentRe = regexp.MustCompile(`(?s)/\*.*?\*/`)
	jsLineCommentRe  = regexp.MustCompile(`(?m)//[^\n]*`)
	htmlCommentRe    = regexp.MustCompile(`(?s)<!--.*?-->`)
)

// stripSourceComments membuang komentar agar pemeriksaan string tidak
// tertipu oleh komentar penjelas (mis. "tanpa allow-same-origin").
func stripSourceComments(content string) string {
	content = htmlCommentRe.ReplaceAllString(content, "")
	content = jsBlockCommentRe.ReplaceAllString(content, "")
	return jsLineCommentRe.ReplaceAllString(content, "")
}

// repoRoot mengembalikan root repo dari folder paket internal/security.
func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	root := filepath.Clean(filepath.Join(wd, "..", ".."))
	if _, err := os.Stat(filepath.Join(root, "wails.json")); err != nil {
		t.Fatalf("root repo tidak ditemukan dari %s: %v", wd, err)
	}
	return root
}

// TestStaticSandboxFrameAndFrontendHardening memeriksa invarian keamanan
// frontend: iframe kanvas selalu sandbox="allow-scripts" tanpa allow-same-origin,
// tidak ada v-html tanpa renderMarkdown, dan tidak ada allow-same-origin di
// sumber frontend/backend non-test.
func TestStaticSandboxFrameAndFrontendHardening(t *testing.T) {
	root := repoRoot(t)

	sandboxVue := readAll(t, filepath.Join(root, "frontend", "src", "components", "canvas", "SandboxFrame.vue"))
	if !strings.Contains(sandboxVue, `sandbox="allow-scripts"`) {
		t.Fatal("SandboxFrame.vue harus memakai sandbox=\"allow-scripts\"")
	}
	for _, forbidden := range []string{"allow-same-origin", "allow-forms", "allow-popups", "allow-top-navigation", "allow-modals", "allow-downloads", "allow-pointer-lock"} {
		if strings.Contains(sandboxVue, forbidden) {
			t.Errorf("SandboxFrame.vue memuat izin sandbox terlarang: %s", forbidden)
		}
	}
	if !strings.Contains(sandboxVue, "parseCanvasMessage") {
		t.Fatal("SandboxFrame.vue harus memverifikasi pesan lewat parseCanvasMessage")
	}

	srcDir := filepath.Join(root, "frontend", "src")
	iframeRe := regexp.MustCompile(`(?i)<iframe\b[^>]*>`)
	vHtmlRe := regexp.MustCompile(`v-html\s*=\s*"([^"]*)"`)
	violations := 0
	iframeCount := 0
	err := filepath.WalkDir(srcDir, func(path string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if strings.HasSuffix(path, ".spec.ts") || strings.HasSuffix(path, ".test.ts") {
			return nil
		}
		if ext != ".vue" && ext != ".ts" && ext != ".js" && ext != ".html" {
			return nil
		}
		raw := readAll(t, path)
		content := stripSourceComments(raw)
		lower := strings.ToLower(content)
		rel, _ := filepath.Rel(root, path)
		if strings.Contains(lower, "allow-same-origin") {
			t.Errorf("%s: memuat allow-same-origin", rel)
			violations++
		}
		if strings.Contains(lower, "allow-scripts allow-") || strings.Contains(lower, "allow-forms") ||
			strings.Contains(lower, "allow-top-navigation") || strings.Contains(lower, "allow-popups") {
			t.Errorf("%s: kombinasi izin sandbox longgar", rel)
			violations++
		}
		if ext == ".vue" {
			for _, m := range iframeRe.FindAllString(content, -1) {
				iframeCount++
				if !strings.Contains(strings.ToLower(m), "sandbox=") {
					t.Errorf("%s: <iframe> tanpa sandbox: %s", rel, m)
					violations++
				}
			}
			// v-html hanya boleh dari renderMarkdown (markdown-it html:false + DOMPurify).
			for _, m := range vHtmlRe.FindAllStringSubmatch(content, -1) {
				expr := m[1]
				if !strings.Contains(expr, "renderMarkdown(") {
					t.Errorf("%s: v-html tanpa renderMarkdown: %q", rel, expr)
					violations++
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk frontend src: %v", err)
	}
	if iframeCount == 0 {
		t.Fatal("tidak ada <iframe> terdeteksi di frontend/src; pemeriksaan statis tidak bermakna")
	}
	if violations != 0 {
		t.Fatalf("ditemukan %d pelanggaran statis frontend", violations)
	}

	// Backend non-test tidak boleh menghasilkan isolasi sandbox yang longgar.
	internalDir := filepath.Join(root, "internal")
	internalFiles := 0
	if err := filepath.WalkDir(internalDir, func(path string, d os.DirEntry, werr error) error {
		if werr != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return werr
		}
		internalFiles++
		content := strings.ToLower(stripSourceComments(readAll(t, path)))
		if strings.Contains(content, "allow-same-origin") {
			rel, _ := filepath.Rel(root, path)
			t.Errorf("%s: backend memuat allow-same-origin", rel)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk internal: %v", err)
	}
	if internalFiles == 0 {
		t.Fatal("tidak ada file Go backend terdeteksi")
	}

	// Binding Wails tidak boleh dipakai dari runtime kanvas (sandbox tidak
	// punya akses ke parent), dan bridge harus memakai source tetap.
	bridge := readAll(t, filepath.Join(root, "frontend", "src", "lib", "canvasBridge.ts"))
	if !strings.Contains(bridge, "event.source") || !strings.Contains(bridge, "contentWindow") {
		t.Error("canvasBridge harus memverifikasi event.source === iframe.contentWindow")
	}
	markdown := readAll(t, filepath.Join(root, "frontend", "src", "lib", "markdown.ts"))
	if !strings.Contains(markdown, "html: false") || !strings.Contains(markdown, "DOMPurify.sanitize") {
		t.Error("markdown.ts harus memakai html:false + DOMPurify.sanitize")
	}
}
