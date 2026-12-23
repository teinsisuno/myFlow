# Sesi 09 — UI Pages, Node Registry & Canvas (PREVIEW / INSPECT)

| Field | Nilai |
|---|---|
| Session ID | 09 |
| Phase | Phase 3 — Design Engineering |
| Prasyarat | Sesi 08 `DONE` |
| Lingkup | Pages, node registry + rekonsiliasi `data-myflow-id`, versi halaman, kanvas sandbox, mode PREVIEW/INSPECT, UX state & flow |

## Tujuan

Menu **UI/UX Design** berfungsi: pengguna mengelola halaman aplikasi proyek, merender HTML halaman di kanvas sandbox, sistem memelihara registry node dengan ID stabil sesuai §6, mode PREVIEW dan INSPECT bekerja, serta UX state/flow dapat didefinisikan.

## Baca dulu

- `docs/petunjuk3.md` §4.6, §6, §7.3, §18 AC-006
- `internal/design` (pola token & versi), `lib/canvasBridge.ts`, `components/canvas/SandboxFrame.vue`

## Lingkup Pekerjaan

1. **`internal/uiux`**
   - **Pages**: CRUD `ui_pages` (`name`, `route`, `description`, `layout_json`, `responsive_rules_json`, `ux_flow_json`, `version`); route unik per proyek; halaman baru mendapat starter HTML kosong yang valid (dibungkus layout dasar).
   - **Node registry & rekonsiliasi ID (§6 — inti sesi ini)**:
     - Input simpan halaman: `html` baru + daftar node yang diekstrak backend dari HTML (parse ringan: tag dengan `data-myflow-id`, parent terdekat ber-ID, atribut class/tailwind, label teks ringkas). Backend memvalidasi format ID (`^[a-z0-9]+(-[a-z0-9]+){1,6}$`, ≤64), keunikan dalam proyek.
     - `SavePageVersion(projectID, pageID, html, note, opts{AllowRemoveKeys []string})`:
       - ID lama yang hilang dari HTML: **invalid** (`MF-VAL-NODE_ID_LOST`, detail daftar key) kecuali key disebut di `AllowRemoveKeys` → node dihapus.
       - ID baru dari AI/user yang formatnya salah/duplikat/asing tanpa usul → invalid.
       - Node dengan ID baru yang valid → dibuat; node dengan ID lama → di-update (tag/label/classes/parent), posisi & spec dipertahankan.
       - Node tanpa `data-myflow-id` di HTML: sistem memberi key baru `page-<tag>-<nn>` (atau `<page-slug>-<type>-<nn>`), menyuntikkannya ke HTML hasil simpan, dan mencatatnya di hasil `{html, assignedKeys}` (reconciliation). Sistem, bukan AI, yang menetapkan key baru.
     - `ui_nodes` upsert + `ui_node_relationships` (parent-child) + `ui_versions` (snapshot html + nodes + note + created_at). `RestorePageVersion` membuat versi baru dari snapshot lama (tidak menghapus riwayat). `ListVersions`.
   - **UX state & interaksi**: CRUD `ui_states` (node_id, state: default|hover|focus|active|disabled|loading|empty|success|error, spec_json) dan `ui_interactions` (node_id, event: click|submit|change|load|..., effect_type: navigate|api_call|show_modal|validate|..., target, spec_json). `ux_flow_json` halaman: daftar transisi `{from_node, event, to_page}`.
   - Knowledge index hook (pages/nodes).
2. **Bindings**: `UiPagesList/Create/Update/Delete`, `UiPageGet` (html versi terbaru + nodes + states + interactions), `UiPageSave`, `UiPageVersionsList/Restore`, `UiNodeStates*`, `UiNodeInteractions*`, `UiNodeRelations(nodeID)`.
3. **Frontend — `views/UiUxView.vue`**
   - Layout: sidebar halaman (daftar/tambah/hapus/ganti nama/route) | kanvas | panel/panel bawah.
   - Toolbar kanvas: toggle mode **PREVIEW** / **INSPECT** (DEBUG diisi sesi_10, tombolnya belum ditampilkan atau berlabel "sesi 10"); pilih breakpoint responsive (desktop 1280 / tablet 768 / mobile 390) mengubah lebar frame; tombol Simpan Versi; riwayat versi.
   - Editor HTML: panel kode (textarea monospace) + tombol "Terapkan ke Kanvas" (reconcile lewat `UiPageSave`; tampilkan daftar key baru yang diberikan sistem & error `MF-VAL-NODE_ID_LOST` dengan opsi hapus eksplisit).
   - **PREVIEW**: iframe sandbox menjalankan halaman; interaksi internal (form, tombol) bekerja di dalam frame dengan mock data; navigasi mengirim pesan `navigate` → ditangani shell (pindah halaman jika target adalah page lain di proyek).
   - **INSPECT**: klik elemen → `inspect` dengan `node_key` → `InspectorDrawer`/popover menampilkan: Node ID, tag, parent/children (relasi), classes, design token yang relevan, UX states (semua state + spec), interaksi, daftar backend binding (kosong sampai sesi_11), riwayat versi terakhir node. Di mode ini klik tidak menjalankan aksi halaman (overlay click intercept di parent frame / script bridge).
   - Panel definisi: editor state & interaksi per node terpilih; editor UX flow sederhana (daftar transisi).
   - Semua teks i18n; tidak ada aksi bisnis dieksekusi di INSPECT/PREVIEW.
4. **Test**
   - Go (wajib banyak): rekonsiliasi — ID lama dipertahankan; ID hilang tanpa izin → invalid; dengan `AllowRemoveKeys` → node dihapus; duplikat/format salah → invalid; node tanpa ID diberi key sistem & disuntik ke HTML; key baru unik lintas proyek? (unik per proyek); restore versi; route unik; states/interactions CRUD.
   - FE: bridge memverifikasi source; UiUxView mode switch; inspect mengirim node_key; error save ditampilkan.
   - E2E: buat halaman → terapkan HTML dengan 2 ID → INSPECT klik → info node benar → edit HTML menghapus salah satu ID → error `NODE_ID_LOST` tampil → hapus eksplisit → simpan sukses → versi bertambah.

## Acceptance Criteria (AC-006 bagian PREVIEW/INSPECT)

- Canvas merender halaman di iframe sandbox; semua node punya `node_key` stabil; ID lama dipertahankan saat HTML berubah; duplikat/asing ditolak; PREVIEW dan INSPECT bekerja sesuai definisi; versi tersimpan & dapat dipulihkan.
- `scripts/verify.ps1` (+ E2E) lulus.

## Verifikasi

```
npm --prefix frontend run test:e2e
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Mode DEBUG & penangkapan error (sesi_10); generate HTML via AI (sesi_14); drag & drop komponen lanjutan boleh disederhanakan menjadi "sisipkan komponen dari library" (tombol insert snippet) dan dicatat di laporan.

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
