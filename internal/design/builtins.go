package design

import (
	"context"
)

// Builtin adalah metadata komponen bawaan yang ditampilkan di katalog &
// dirender di preview. Definisi HTML/CSS tetap di backend agar kloning dan
// escaping terkendali.
type Builtin struct {
	Key             string        `json:"key"`
	Category        string        `json:"category"`
	Variant         string        `json:"variant"`
	Name            string        `json:"name"`
	Description     string        `json:"description"`
	TailwindClasses string        `json:"tailwindClasses"`
	Tokens          []string      `json:"tokens"`
	Spec            ComponentSpec `json:"spec"`
}

type builtinDef struct {
	Builtin
	html string
	css  string
}

const btnBaseCSS = `.mf-btn{display:inline-flex;align-items:center;justify-content:center;gap:6px;border:1px solid transparent;border-radius:var(--radius-md,8px);padding:var(--spacing-sm,8px) var(--spacing-md,16px);font-family:var(--font-sans,system-ui,sans-serif);font-size:var(--font-size-base,14px);font-weight:600;line-height:1.2;cursor:pointer;background:transparent;color:inherit}.mf-btn:focus-visible{outline:2px solid var(--color-primary,#3b82f6);outline-offset:2px}.mf-btn:disabled{opacity:.5;cursor:not-allowed}`
const btnPrimaryCSS = `.mf-btn-primary{background:var(--color-primary,#3b82f6);color:#ffffff}.mf-btn-primary:hover{filter:brightness(.95)}`
const btnSecondaryCSS = `.mf-btn-secondary{background:var(--color-surface,#ffffff);color:var(--color-text,#0f172a);border-color:var(--color-border,#e2e8f0)}.mf-btn-secondary:hover{background:var(--color-background,#f8fafc)}`
const btnDangerCSS = `.mf-btn-danger{background:var(--color-danger,#ef4444);color:#ffffff}.mf-btn-danger:hover{filter:brightness(.95)}`
const fieldCSS = `.mf-field{display:flex;flex-direction:column;gap:4px;font-family:var(--font-sans,system-ui,sans-serif);font-size:var(--font-size-base,14px);color:var(--color-text,#0f172a)}.mf-input{width:100%;box-sizing:border-box;border:1px solid var(--color-border,#e2e8f0);border-radius:var(--radius-md,8px);padding:var(--spacing-sm,8px);font:inherit;color:var(--color-text,#0f172a);background:var(--color-surface,#ffffff)}.mf-input:focus-visible{outline:2px solid var(--color-primary,#3b82f6);outline-offset:1px}`

var defaultStates = []string{"default", "hover", "focus", "active", "disabled", "loading"}

// builtinDefs mengembalikan definisi 10 komponen bawaan (Button primary/
// secondary/danger, Input, Card, Table, Modal, Dropdown, Navigation, Form).
func builtinDefs() []builtinDef {
	return []builtinDef{
		{
			Builtin: Builtin{
				Key: "ds-button-primary-builtin", Category: KindButton, Variant: "primary",
				Name: "Button Primary", Description: "Tombol aksi utama dengan latar warna primary.",
				TailwindClasses: "bg-blue-500 text-white px-4 py-2 rounded-md text-sm font-semibold",
				Tokens:          []string{"color-primary", "radius-md", "spacing-sm", "spacing-md", "font-sans", "font-size-base"},
				Spec: ComponentSpec{
					Dimensions: "min-height 36px; padding 8px 16px", States: append([]string{}, defaultStates...),
					Events: []string{"click"}, Accessibility: "Gunakan <button type=button> dengan label teks jelas; fokus terlihat.",
				},
			},
			html: `<button type="button" class="mf-btn mf-btn-primary" data-mf-token="color-primary radius-md spacing-sm spacing-md font-sans font-size-base">Simpan</button>`,
			css:  btnBaseCSS + btnPrimaryCSS,
		},
		{
			Builtin: Builtin{
				Key: "ds-button-secondary-builtin", Category: KindButton, Variant: "secondary",
				Name: "Button Secondary", Description: "Tombol aksi sekunder dengan latar permukaan dan garis tepi.",
				TailwindClasses: "bg-white text-slate-900 border border-slate-200 px-4 py-2 rounded-md text-sm font-semibold",
				Tokens:          []string{"color-surface", "color-text", "color-border", "radius-md", "spacing-sm", "spacing-md", "font-sans"},
				Spec: ComponentSpec{
					Dimensions: "min-height 36px; padding 8px 16px", States: append([]string{}, defaultStates...),
					Events: []string{"click"}, Accessibility: "Tombol sekunder dengan kontras teks/latar memadai.",
				},
			},
			html: `<button type="button" class="mf-btn mf-btn-secondary" data-mf-token="color-surface color-text color-border radius-md spacing-sm spacing-md font-sans">Batal</button>`,
			css:  btnBaseCSS + btnSecondaryCSS,
		},
		{
			Builtin: Builtin{
				Key: "ds-button-danger-builtin", Category: KindButton, Variant: "danger",
				Name: "Button Danger", Description: "Tombol untuk aksi berisiko/merusak dengan warna bahaya.",
				TailwindClasses: "bg-red-500 text-white px-4 py-2 rounded-md text-sm font-semibold",
				Tokens:          []string{"color-danger", "radius-md", "spacing-sm", "spacing-md", "font-sans"},
				Spec: ComponentSpec{
					Dimensions: "min-height 36px; padding 8px 16px", States: append([]string{}, defaultStates...),
					Events: []string{"click"}, Accessibility: "Aksi destruktif sebaiknya memerlukan konfirmasi.",
				},
			},
			html: `<button type="button" class="mf-btn mf-btn-danger" data-mf-token="color-danger radius-md spacing-sm spacing-md font-sans">Hapus</button>`,
			css:  btnBaseCSS + btnDangerCSS,
		},
		{
			Builtin: Builtin{
				Key: "ds-input-default-builtin", Category: KindInput, Variant: "default",
				Name: "Input", Description: "Field input teks dengan label di atasnya.",
				TailwindClasses: "w-full border rounded-md px-2 py-2 text-sm",
				Tokens:          []string{"color-text", "color-border", "color-surface", "radius-md", "spacing-sm", "font-sans"},
				Spec: ComponentSpec{
					Dimensions: "tinggi 36px; lebar 100%", States: []string{"default", "hover", "focus", "disabled", "error"},
					Events: []string{"input", "focus", "blur"}, Accessibility: "Label terhubung ke input; placeholder bersifat contoh.",
				},
			},
			html: `<label class="mf-field" data-mf-token="color-text color-border color-surface radius-md spacing-sm font-sans"><span>Email</span><input type="email" class="mf-input" placeholder="nama@contoh.com" /></label>`,
			css:  fieldCSS,
		},
		{
			Builtin: Builtin{
				Key: "ds-card-default-builtin", Category: KindCard, Variant: "default",
				Name: "Card", Description: "Kartu konten dengan judul dan ringkasan.",
				TailwindClasses: "bg-white border rounded-lg p-4 shadow-sm",
				Tokens:          []string{"color-surface", "color-border", "color-text", "color-muted", "radius-md", "spacing-md", "shadow-sm", "font-sans"},
				Spec: ComponentSpec{
					Dimensions: "lebar 100%; padding 16px", States: []string{"default"},
					Events: []string{}, Accessibility: "Gunakan elemen semantik article dengan judul heading.",
				},
			},
			html: `<article class="mf-card" data-mf-token="color-surface color-border color-text color-muted radius-md spacing-md shadow-sm font-sans"><h3>Judul Kartu</h3><p>Ringkasan konten kartu yang memakai token proyek.</p></article>`,
			css:  `.mf-card{background:var(--color-surface,#ffffff);border:1px solid var(--color-border,#e2e8f0);border-radius:var(--radius-md,8px);padding:var(--spacing-md,16px);box-shadow:var(--shadow-sm,0 1px 2px rgba(15,23,42,.08));font-family:var(--font-sans,system-ui,sans-serif);color:var(--color-text,#0f172a)}.mf-card h3{margin:0 0 4px;font-size:var(--font-size-lg,18px)}.mf-card p{margin:0;color:var(--color-muted,#64748b);font-size:var(--font-size-base,14px)}`,
		},
		{
			Builtin: Builtin{
				Key: "ds-table-default-builtin", Category: KindTable, Variant: "default",
				Name: "Table", Description: "Tabel data sederhana dengan header kolom.",
				TailwindClasses: "w-full text-sm text-left border-collapse",
				Tokens:          []string{"color-surface", "color-border", "color-text", "color-muted", "spacing-sm", "font-sans"},
				Spec: ComponentSpec{
					Dimensions: "lebar 100%", States: []string{"default"},
					Events: []string{}, Accessibility: "Gunakan thead/tbody dan header kolom yang jelas.",
				},
			},
			html: `<table class="mf-table" data-mf-token="color-surface color-border color-text color-muted spacing-sm font-sans"><thead><tr><th>Nama</th><th>Status</th></tr></thead><tbody><tr><td>Produk A</td><td>Aktif</td></tr><tr><td>Produk B</td><td>Draft</td></tr></tbody></table>`,
			css:  `.mf-table{width:100%;border-collapse:collapse;font-family:var(--font-sans,system-ui,sans-serif);font-size:var(--font-size-base,14px);color:var(--color-text,#0f172a);background:var(--color-surface,#ffffff)}.mf-table th,.mf-table td{padding:var(--spacing-sm,8px);border-bottom:1px solid var(--color-border,#e2e8f0);text-align:left}.mf-table th{font-weight:600;color:var(--color-muted,#64748b);font-size:12px;text-transform:uppercase;letter-spacing:.03em}`,
		},
		{
			Builtin: Builtin{
				Key: "ds-modal-default-builtin", Category: KindModal, Variant: "default",
				Name: "Modal", Description: "Dialog modal dengan judul, isi, dan aksi.",
				TailwindClasses: "bg-white rounded-lg p-4 shadow-lg max-w-sm",
				Tokens:          []string{"color-surface", "color-text", "color-muted", "color-primary", "radius-md", "spacing-md", "shadow-sm", "font-sans"},
				Spec: ComponentSpec{
					Dimensions: "lebar maks 320px; padding 16px", States: []string{"default", "open", "closed"},
					Events: []string{"open", "close"}, Accessibility: "role=dialog, aria-modal=true, aria-label; fokus masuk ke dialog.",
				},
			},
			html: `<div class="mf-modal-backdrop" data-mf-token="color-surface color-text color-muted color-primary radius-md spacing-md shadow-sm font-sans"><div class="mf-modal" role="dialog" aria-modal="true" aria-label="Contoh modal"><h3>Judul Modal</h3><p>Deskripsi singkat modal contoh.</p><div class="mf-modal-actions"><button type="button" class="mf-btn mf-btn-secondary">Batal</button><button type="button" class="mf-btn mf-btn-primary">Ya, Lanjutkan</button></div></div></div>`,
			css:  `.mf-modal-backdrop{display:flex;align-items:center;justify-content:center;padding:12px;background:rgba(15,23,42,.35);border-radius:var(--radius-md,8px)}.mf-modal{width:100%;max-width:320px;background:var(--color-surface,#ffffff);color:var(--color-text,#0f172a);border-radius:var(--radius-md,8px);padding:var(--spacing-md,16px);box-shadow:var(--shadow-sm,0 1px 2px rgba(15,23,42,.08));font-family:var(--font-sans,system-ui,sans-serif)}.mf-modal h3{margin:0 0 6px;font-size:var(--font-size-lg,18px)}.mf-modal p{margin:0 0 12px;color:var(--color-muted,#64748b);font-size:var(--font-size-base,14px)}.mf-modal-actions{display:flex;justify-content:flex-end;gap:8px}` + btnBaseCSS + btnPrimaryCSS + btnSecondaryCSS,
		},
		{
			Builtin: Builtin{
				Key: "ds-dropdown-default-builtin", Category: KindDropdown, Variant: "default",
				Name: "Dropdown", Description: "Pilihan dropdown dengan label.",
				TailwindClasses: "w-full border rounded-md px-2 py-2 text-sm bg-white",
				Tokens:          []string{"color-text", "color-border", "color-surface", "radius-md", "spacing-sm", "font-sans"},
				Spec: ComponentSpec{
					Dimensions: "tinggi 36px; lebar 100%", States: []string{"default", "hover", "focus", "disabled", "open"},
					Events: []string{"change", "open", "close"}, Accessibility: "Gunakan elemen select dengan label yang terhubung.",
				},
			},
			html: `<label class="mf-field" data-mf-token="color-text color-border color-surface radius-md spacing-sm font-sans"><span>Pilih kategori</span><select class="mf-input"><option>Semua</option><option>Produk</option><option>Layanan</option></select></label>`,
			css:  fieldCSS,
		},
		{
			Builtin: Builtin{
				Key: "ds-navigation-default-builtin", Category: KindNavigation, Variant: "default",
				Name: "Navigation", Description: "Bar navigasi dengan tautan utama.",
				TailwindClasses: "flex gap-2 items-center p-2 bg-white border rounded-md",
				Tokens:          []string{"color-surface", "color-border", "color-text", "color-primary", "radius-md", "radius-sm", "spacing-sm", "font-sans"},
				Spec: ComponentSpec{
					Dimensions: "tinggi 44px; padding 8px", States: []string{"default", "hover", "focus", "active"},
					Events: []string{"click", "navigate"}, Accessibility: "Gunakan nav dengan aria-label dan penanda halaman aktif.",
				},
			},
			html: `<nav class="mf-nav" aria-label="Navigasi contoh" data-mf-token="color-surface color-border color-text color-primary radius-md radius-sm spacing-sm font-sans"><a href="#" class="mf-nav-active">Beranda</a><a href="#">Produk</a><a href="#">Kontak</a></nav>`,
			css:  `.mf-nav{display:flex;flex-wrap:wrap;gap:var(--spacing-sm,8px);align-items:center;padding:var(--spacing-sm,8px);background:var(--color-surface,#ffffff);border:1px solid var(--color-border,#e2e8f0);border-radius:var(--radius-md,8px);font-family:var(--font-sans,system-ui,sans-serif)}.mf-nav a{color:var(--color-text,#0f172a);text-decoration:none;padding:6px 10px;border-radius:var(--radius-sm,4px);font-size:var(--font-size-base,14px)}.mf-nav a:hover{background:var(--color-background,#f8fafc)}.mf-nav a.mf-nav-active{background:var(--color-primary,#3b82f6);color:#ffffff}`,
		},
		{
			Builtin: Builtin{
				Key: "ds-form-default-builtin", Category: KindForm, Variant: "default",
				Name: "Form", Description: "Formulir sederhana berisi dua field dan tombol kirim.",
				TailwindClasses: "flex flex-col gap-3 max-w-sm",
				Tokens:          []string{"color-text", "color-border", "color-surface", "color-primary", "radius-md", "spacing-sm", "spacing-md", "font-sans"},
				Spec: ComponentSpec{
					Dimensions: "lebar maks 320px", States: []string{"default", "validating", "submitting", "error", "success"},
					Events: []string{"submit", "input"}, Accessibility: "Setiap field berlabel; tombol submit bertipe submit.",
				},
			},
			html: `<form class="mf-form" data-mf-token="color-text color-border color-surface color-primary radius-md spacing-sm spacing-md font-sans"><label class="mf-field"><span>Nama</span><input type="text" class="mf-input" placeholder="Nama lengkap" /></label><label class="mf-field"><span>Email</span><input type="email" class="mf-input" placeholder="nama@contoh.com" /></label><button type="submit" class="mf-btn mf-btn-primary">Kirim</button></form>`,
			css:  `.mf-form{display:flex;flex-direction:column;gap:12px;max-width:320px}` + fieldCSS + btnBaseCSS + btnPrimaryCSS,
		},
	}
}

// ListBuiltins mengembalikan katalog komponen bawaan (metadata untuk UI).
func (s *Service) ListBuiltins(ctx context.Context, projectID string) ([]Builtin, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	defs := builtinDefs()
	out := make([]Builtin, 0, len(defs))
	for _, d := range defs {
		b := d.Builtin
		b.Tokens = append([]string{}, d.Tokens...)
		b.Spec.States = append([]string{}, d.Spec.States...)
		b.Spec.Events = append([]string{}, d.Spec.Events...)
		out = append(out, b)
	}
	return out, nil
}
