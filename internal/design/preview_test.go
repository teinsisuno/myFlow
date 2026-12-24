package design

import (
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

func countPreviewItems(html string) int {
	return strings.Count(html, `data-myflow-id="`)
}

func TestPreviewHTMLGalleryAndTokens(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	// PreviewHTML men-seed token default bila belum ada.
	html, err := env.svc.PreviewHTML(env.ctx, projectID, "")
	if err != nil {
		t.Fatalf("PreviewHTML: %v", err)
	}
	for _, want := range []string{
		"<!doctype html>",
		"Content-Security-Policy",
		"default-src 'none'",
		"script-src 'unsafe-inline'",
		":root",
		"--color-primary: #3b82f6;",
		"--radius-md: 8px;",
		"--font-sans: Inter, system-ui, sans-serif;",
		"myflow-canvas",
		"postMessage",
		"closest('[data-myflow-id]')",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("preview tidak memuat %q", want)
		}
	}
	builtins, _ := env.svc.ListBuiltins(env.ctx, projectID)
	for _, b := range builtins {
		if !strings.Contains(html, `data-myflow-id="`+b.Key+`"`) {
			t.Errorf("preview tidak memuat builtin %s", b.Key)
		}
	}
	if got := countPreviewItems(html); got != len(builtins) {
		t.Errorf("jumlah item preview = %d, want %d (builtin)", got, len(builtins))
	}

	// Token berubah → variabel CSS di preview mengikuti.
	tokens, _ := env.svc.ListTokens(env.ctx, projectID)
	var primaryID string
	for _, tok := range tokens {
		if tok.TokenKey == "color-primary" {
			primaryID = tok.ID
		}
	}
	if _, err := env.svc.UpdateToken(env.ctx, projectID, primaryID, TokenInput{
		Category: CategoryColor, TokenKey: "color-primary", Value: "#10b981",
	}); err != nil {
		t.Fatalf("update token: %v", err)
	}
	html, err = env.svc.PreviewHTML(env.ctx, projectID, "")
	if err != nil {
		t.Fatalf("PreviewHTML setelah update token: %v", err)
	}
	if !strings.Contains(html, "--color-primary: #10b981;") {
		t.Errorf("preview tidak mengikuti token baru")
	}
	if strings.Contains(html, "--color-primary: #3b82f6;") {
		t.Errorf("preview masih memuat nilai token lama")
	}

	// Komponen proyek ikut dirender di galeri.
	comp, err := env.svc.CreateComponent(env.ctx, projectID, ComponentInput{
		Name: "Kartu Uji", Category: "card",
		HTMLTemplate:    `<div class="my-card">Halo</div>`,
		CSS:             `.my-card{color:var(--color-primary);padding:4px}`,
		TailwindClasses: "p-4 rounded-md",
	})
	if err != nil {
		t.Fatalf("create component: %v", err)
	}
	if comp.ComponentKey != "ds-card-kartu-uji-001" {
		t.Fatalf("key = %q", comp.ComponentKey)
	}
	html, _ = env.svc.PreviewHTML(env.ctx, projectID, "")
	if !strings.Contains(html, `data-myflow-id="ds-card-kartu-uji-001"`) {
		t.Errorf("preview tidak memuat komponen proyek")
	}
	for _, want := range []string{`<div class="my-card">Halo</div>`, `.my-card{color:var(--color-primary);padding:4px}`, "Kartu Uji", `data-mf-tailwind="p-4 rounded-md"`} {
		if !strings.Contains(html, want) {
			t.Errorf("preview tidak memuat %q", want)
		}
	}
	if got := countPreviewItems(html); got != len(builtins)+1 {
		t.Errorf("jumlah item preview = %d, want %d", got, len(builtins)+1)
	}

	// Filter komponen yang ditampilkan.
	onlyBuiltin, err := env.svc.PreviewHTML(env.ctx, projectID, "ds-button-primary-builtin")
	if err != nil {
		t.Fatalf("preview filter builtin: %v", err)
	}
	if got := countPreviewItems(onlyBuiltin); got != 1 {
		t.Errorf("filter builtin: item = %d, want 1", got)
	}
	if !strings.Contains(onlyBuiltin, `data-myflow-id="ds-button-primary-builtin"`) {
		t.Errorf("filter builtin tidak memuat komponen yang diminta")
	}
	onlyComp, err := env.svc.PreviewHTML(env.ctx, projectID, comp.ComponentKey)
	if err != nil {
		t.Fatalf("preview filter komponen: %v", err)
	}
	if got := countPreviewItems(onlyComp); got != 1 || !strings.Contains(onlyComp, comp.ComponentKey) {
		t.Errorf("filter komponen: item = %d", got)
	}
	none, err := env.svc.PreviewHTML(env.ctx, projectID, "tidak-ada")
	if err != nil {
		t.Fatalf("preview filter asing: %v", err)
	}
	if got := countPreviewItems(none); got != 0 {
		t.Errorf("filter asing: item = %d, want 0", got)
	}

	_, err = env.svc.PreviewHTML(env.ctx, "tidak-ada", "")
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestPreviewHTMLEscapesDangerousInput(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")
	now := db.NowUTC()

	// Token berbahaya disisipkan langsung ke DB (melewati validasi service).
	env.insertRaw(t, `INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
		VALUES (?, ?, 'color', 'evil', '<script>alert(1)</script>', '', ?, ?)`, db.NewID(), projectID, now, now)
	env.insertRaw(t, `INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
		VALUES (?, ?, 'color', 'color-primary', 'red;}</style><script>alert(2)</script>', '', ?, ?)`, db.NewID(), projectID, now, now)
	// Nama/tailwind berbahaya pada komponen proyek.
	env.insertRaw(t, `INSERT INTO design_components(id, project_id, component_key, name, category, description, html_template, css, tailwind_classes, spec_json, version, created_at, updated_at)
		VALUES (?, ?, 'ds-card-evil-001', '<img src=x onerror=alert(1)>', 'card', '', '<div class="safe">ok</div>', '.x{content:"</style><script>alert(3)</script>"}', '"><script>alert(4)</script>', '{}', 1, ?, ?)`,
		db.NewID(), projectID, now, now)

	html, err := env.svc.PreviewHTML(env.ctx, projectID, "")
	if err != nil {
		t.Fatalf("PreviewHTML: %v", err)
	}
	for _, raw := range []string{
		"<script>alert(1)</script>",
		"<script>alert(2)</script>",
		"</style><script>alert(2)",
		"</style><script>alert(3)",
		"<script>alert(4)</script>",
		"<img src=x onerror=alert(1)>",
	} {
		if strings.Contains(html, raw) {
			t.Errorf("preview memuat input berbahaya mentah: %q", raw)
		}
	}
	// Nilai token di-escape menjadi CSS escape; teks nama di-escape HTML.
	for _, escaped := range []string{
		`\3c script\3e alert(1)\3c /script\3e`,
		`&lt;img src=x onerror=alert(1)&gt;`,
		`&quot;&gt;&lt;script&gt;alert(4)&lt;/script&gt;`,
		`<div class="safe">ok</div>`,
	} {
		if !strings.Contains(html, escaped) {
			t.Errorf("preview tidak memuat bentuk ter-escape %q", escaped)
		}
	}
}
