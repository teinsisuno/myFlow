# Sesi 08 — Design System (Tokens, Components, Versions, Inspector)

| Field | Nilai |
|---|---|
| Session ID | 08 |
| Phase | Phase 3 — Design Engineering |
| Prasyarat | Sesi 07 `DONE` |
| Lingkup | Design token, component registry, versi komponen, preview sandbox, Inspector popup |

## Tujuan

Menu **Design System** berfungsi: pengguna mengelola design token proyek, melihat galeri komponen yang dirender dari token nyata di iframe sandbox, mengklik komponen untuk membuka Inspector, dan setiap perubahan tersimpan sebagai versi yang dapat dipulihkan.

## Baca dulu

- `docs/petunjuk3.md` §4.5, §6, §7.3, §18 AC-005
- `internal/db`, `internal/audit`, `frontend/src/components/`

## Lingkup Pekerjaan

1. **`internal/design`**
   - **Tokens**: CRUD `design_tokens` (category: `color|typography|spacing|radius|shadow|breakpoint|layout`, token_key unik per proyek `^[a-z0-9][a-z0-9.-]*$`, value, notes); validasi value dasar per kategori (color hex/rgb/hsl/var, length px/rem/em/%, dsb.). Seed default token proyek baru (palet netral, primary, radius, spacing, font) saat proyek dibuat atau saat pertama membuka menu.
   - **Components**: CRUD `design_components` dengan `component_key` stabil mengikuti §6 (`ds-<type>-<variant>-<nnn>`, contoh `ds-button-primary-001`) — ditetapkan backend, tidak berubah saat edit. Field: name, category (button|input|card|table|modal|dropdown|navigation|form|feedback), description, html_template, css, tailwind_classes, spec_json (dimensions, states, events, accessibility), version.
   - **Versions**: setiap perubahan komponen/token membuat baris `component_versions` (snapshot json, note, author, created_at, version); `RestoreVersion` membuat versi baru dari snapshot lama; `ListVersions`.
   - **Built-in component library**: definisi komponen bawaan (Button primary/secondary/danger, Input, Card, Table, Modal, Dropdown, Navigation, Form) yang dirender dari token proyek; pengguna dapat menyalinnya menjadi komponen proyek untuk diedit.
   - Knowledge index hook (komponen & token).
2. **Render preview via iframe sandbox** (`lib/canvasBridge.ts` + `components/canvas/SandboxFrame.vue`)
   - `SandboxFrame`: `<iframe sandbox="allow-scripts" :srcdoc="...">` tanpa `allow-same-origin`; CSP di dalam srcdoc; protokol `postMessage` §7.3 (`ready`, `inspect`, `console`, `error`); verifikasi `event.source === iframe.contentWindow`.
   - Dokumen srcdoc dihasilkan dari data token (CSS variables) + HTML komponen yang tiap elemennya diberi `data-myflow-id="<component_key>"`.
   - Inspector tidak boleh mengeksekusi aksi bisnis.
3. **Bindings**: `DesignTokensList/Create/Update/Delete`, `DesignComponentsList/Create/Update/Delete/CloneBuiltin`, `DesignComponentVersionsList/Restore`, `DesignPreviewHtml(projectId)` (mengembalikan HTML galeri yang siap di-srcdoc; semua input di-escape).
4. **Frontend — `views/DesignSystemView.vue`**
   - Panel kiri: kategori & daftar token (edit inline value, tambah, hapus).
   - Area utama: galeri komponen dalam `SandboxFrame`; toolbar (pilih komponen yang ditampilkan, tombol versi).
   - Klik elemen di kanvas (mode inspect aktif default): `InspectorPopup.vue` muncul di dekat elemen (posisi dari koordinat klik yang dikirim lewat bridge, di-clamp ke viewport) menampilkan: Component ID, HTML Tag, CSS Class, Tailwind Class, Design Token, Dimensions, States, Events, Accessibility, Description — dari `spec_json` + data komponen.
   - Panel kanan/bawah: editor komponen terpilih (name, category, description, html_template, css, spec) + tombol Simpan (membuat versi baru) + riwayat versi (daftar, lihat, pulihkan dengan konfirmasi).
   - Area instruksi AI: belum aktif; catatan tersedia setelah sesi 12–14.
   - i18n penuh; semua hover/focus/active/disabled/empty/loading state.
5. **Test**
   - Go: validasi token_key & value; component_key format & unik; edit membuat versi; restore membuat versi baru; clone builtin; preview HTML meng-escape input berbahaya (`<script>` dari nilai token → ter-escape).
   - FE: InspectorPopup menampilkan field benar dari payload; SandboxFrame memverifikasi source pesan & mengabaikan pesan asing; editor menyimpan token memicu reload preview.
   - E2E: buka design system → ubah token primary → preview berubah → klik komponen → Inspector muncul → edit komponen → versi baru muncul di riwayat.

## Acceptance Criteria (AC-005)

- Token dapat dibuat/diedit; preview mengikuti token; Inspector menampilkan komponen yang benar; perubahan menghasilkan versi baru yang dapat dipulihkan.
- Preview berjalan di iframe sandbox tanpa akses ke runtime Wails.
- `scripts/verify.ps1` (+ E2E) lulus.

## Verifikasi

```
npm --prefix frontend run test:e2e
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Revisi via AI (sesi_14); UI/UX pages (sesi_09).

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
