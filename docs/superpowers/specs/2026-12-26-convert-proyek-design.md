# Desain: Convert Proyek Lama ke MyFlow

Tanggal: 2026-12-26
Status: menunggu persetujuan pengguna

## 1. Maksud dan tujuan

Proyek yang dibuat di luar MyFlow (repo Git atau folder proyek lama) belum bisa
dikenali MyFlow: pengguna harus membuat proyek baru dan menghubungkan folder
secara manual, lalu mengisi menu 01–05 dari nol. Fitur **Convert** memungkinkan
pengguna mengambil proyek lama lewat tiga cara — **clone repo Git**, **salin
folder**, atau **pakai folder yang ada** — lalu AI menganalisis kode, menautkan
**pointer** ke file sumber, dan membuat **dokumen** MyFlow:

- **The Idea** (field gagasan diisi dari analisis kode),
- **3 dokumen Arsitektur** (Keputusan, Struktur Folder & Modul, Diagram DB),
- **Design System** (token & komponen),
- **UI/UX** (entri halaman per route),
- **Integrasi Backend** (endpoint API & skema database).

Pendekatan yang dipilih pengguna: **gabungan wizard sekali alur dengan
mekanisme draft/usulan yang sudah ada** — pengalaman satu alur "Convert",
tetapi hasil tiap modul masuk sebagai draft/baseline yang bisa diperiksa dan
disunting lewat menu yang sudah ada (dokumen arsitektur tetap `Draft` sampai
disetujui lewat tombol **Setuju** di Diskusi Arsitektur).

### Prinsip

- **Tidak ada data palsu**: hanya menulis entitas yang didukung isi kode;
  apa yang tidak ditemukan dilaporkan di ringkasan langkah.
- **Non-destruktif**: Convert selalu membuat proyek baru; tidak mengubah
  proyek MyFlow yang sudah ada. Folder "pakai yang ada" tidak diberi file baru
  di dalamnya.
- **Bisa diulang**: analisis ulang bersifat idempoten (upsert berdasarkan kunci
  alami) dan tidak menghapus item buatan pengguna.

## 2. Lingkup

### Termasuk
- Tiga sumber workspace: `git clone` (URL + branch opsional → folder baru),
  salin folder (folder sumber → folder tujuan baru), pakai folder existing.
- Pembuatan proyek MyFlow + folder aktif + scan `file_index` dalam satu alur
  (binding baru `Convert*`, paket baru `internal/convert`, migrasi `0017`).
- Job latar belakang berprogress (event Wails `convert:progress`) untuk
  clone/salin/scan dan analisis AI; bisa dibatalkan; pulih setelah crash.
- Deteksi stack deterministik (tanpa AI) dari manifest & struktur repo.
- Analisis AI bertahap dengan JSON Schema baru + validasi pointer (path harus
  ada di `file_index` proyek).
- Penyimpanan hasil ke tabel domain yang ada sebagai draft/baseline:
  `project_ideas`, `architecture_documents`, `design_tokens`,
  `design_components`, `ui_pages`, `api_endpoints`, `database_schemas` +
  `database_columns`.
- Tabel `source_pointers` (pointer per item ke path/baris/simbol file sumber)
  dan UI daftar pointer di halaman hasil Convert.
- Halaman baru `ConvertView` (rute `/convert`), tombol **Convert Proyek** di
  Dashboard, entri sidebar; i18n id/en.
- Test Go, test keamanan, Vitest, Playwright E2E; dokumentasi
  (`architecture.md`, `database.md`, `user-guide.md`, README).

### Tidak termasuk
- Mengonversi/menggabungkan ke proyek MyFlow yang sudah berisi spesifikasi.
- Form login/kredensial Git di aplikasi; clone memakai credential helper/SSH
  agent sistem, dan gagal dengan pesan bila repo butuh autentikasi interaktif.
- Menyulihkan HTML halaman asli menjadi kanvas UI/UX (hanya entri halaman +
  pointer; HTML halaman memakai starter bawaan `CreatePage`).
- Menyetujui otomatis: dokumen arsitektur tetap draft, endpoint tetap draft,
  tidak ada status final/locked yang diubah.
- Menghapus atau menimpa item yang dibuat/disunting pengguna saat analisis
  ulang; item yang hilang dari hasil analisis baru dibiarkan.
- Mengubah format Export/Import JSON/ZIP; tabel Convert tidak diekspor
  (tetap ikut backup SQLite penuh).
- Analisis otomatis di luar alur Convert (mis. background periodik).

## 3. Pengalaman pengguna

### 3.1 Titik masuk
- **Dashboard**: tombol **Convert Proyek** di samping **Buat Proyek Baru**, dan
  kartu **Konversi terakhir** untuk proyek aktif (status + tautan hasil).
- **Sidebar**: item **Convert** (ikon `bx bx-import`) menuju rute `/convert`.
- Saat proyek aktif sudah memiliki konversi, `/convert` menampilkan panel
  status/hasil proyek itu dengan tombol **Convert proyek lain**.

### 3.2 Wizard — langkah 1: sumber & nama
Tiga kartu pilihan sumber (satu terpilih), field menyesuaikan:

```
┌ Convert Proyek ─────────────────────────────────────────────┐
│  (●) Clone Git   ( ) Salin Folder   ( ) Pakai Folder Ada     │
│                                                             │
│  URL repo *        [ https://github.com/user/repo.git     ] │
│  Branch (opsional) [ main                                 ] │
│  Folder tujuan *   [ D:\Projects\repo-baru                ] │
│                                                             │
│  Nama proyek *     [ repo                                  ] │
│  Deskripsi         [                                       ] │
│                                                             │
│  ℹ File sumber terpilih akan dikirim ke provider AI Anda   │
│    saat analisis. File rahasia (.env, kunci, kredensial)    │
│    tidak pernah dibaca.                                     │
│                                   [ Batal ] [ Convert → ]   │
└─────────────────────────────────────────────────────────────┘
```

- **Clone Git**: `GitURL`*, `GitBranch` opsional, `TargetPath`* (path lengkap
  folder baru; harus belum ada), `Name`* (default: basename URL tanpa `.git`).
- **Salin Folder**: `SourcePath`* (folder existing), `TargetPath`* (folder
  baru), `Name`* (default: basename folder sumber).
- **Pakai Folder Ada**: `SourcePath`*, `Name`* (default: basename folder).
- Semua field divalidasi di backend; kesalahan tampil di field terkait
  (`details.field`), tombol **Convert** disabled selama submit.

### 3.3 Setelah klik Convert — halaman status
`ConvertStart` mengembalikan segera setelah proyek + baris konversi dibuat;
pekerjaan berat berjalan di latar belakang dan UI mengikuti event
`convert:progress` (ditambah polling ringan saat mount/reconnect).

```
┌ Convert Proyek ─ myProyekLama ─────────────── [ Buka Dashboard ] ┐
│ Sumber: Clone Git — https://…/repo.git (branch main)            │
│                                                                 │
│ ✓ Menyiapkan workspace  — clone, scan 214 file, deteksi stack   │
│ ✓ The Idea              — 8 field terisi                        │
│ ✓ Keputusan Arsitektur  — 6 keputusan (draft)                   │
│ ✓ Struktur & Modul      — 4 modul, 12 entri folder (draft)      │
│ ✓ Diagram DB            — 7 tabel (draft)                       │
│ ⏳ Design System        — menganalisis token & komponen…        │
│ ○ UI/UX                 — menunggu                              │
│ ○ Backend               — menunggu                              │
│                                                                 │
│                                  [ Batalkan ]                   │
└─────────────────────────────────────────────────────────────────┘
```

- Saat proyek selesai dibuat, proyek langsung dijadikan proyek aktif
  (`projectStore.reload()` + `setActiveProject`).
- **Workspace gagal** (clone ditolak jaringan, salin gagal): langkah
  `workspace` berstatus `failed` dengan pesan; target yang sempat dibuat
  dibersihkan; proyek tetap ada tanpa folder aktif dengan aksi **Coba lagi**
  (`ConvertRetryStep(projectID, "workspace")`) dan **Hapus proyek**.
- **AI belum dikonfigurasi** (`features.Status` → `Configured=false`):
  langkah workspace selesai, langkah AI berstatus `skipped` dengan alasan
  "Belum ada provider/model AI"; tampil tautan ke **Settings** dan tombol
  **Jalankan analisis** (`ConvertStartAnalysis`). Proyek tetap bisa dipakai
  (scan, Agent, Git).
- **Batalkan** selama analisis → langkah aktif `cancelled`, konversi
  `cancelled`; hasil langkah yang sudah selesai dipertahankan.
- Selama berjalan, meninggalkan halaman aman; status tetap terlihat di kartu
  Dashboard.

### 3.4 Halaman hasil
Setelah selesai (`completed`/`partial`) atau saat proyek aktif punya konversi:

```
┌ Hasil Convert — myProyekLama ─────────────── [ Analisis ulang ] ┐
│ Stack: TypeScript, Vue 3, Vite · Go 1.27 · SQLite               │
│                                                                 │
│ The Idea               8 field          [ Buka The Idea ]       │
│   • fitur/files:12 · fitur/store.ts:3 · README.md:1             │
│ Keputusan Arsitektur   6 keputusan      [ Buka Arsitektur ]     │
│   • ADR-001 — backend/queue.go:40 (proses antrean)              │
│ Struktur & Modul       4 modul / 12 entri folder                │
│ Diagram DB             7 tabel                                  │
│ Design System          14 token · 6 komponen                    │
│   • token --color-primary ← src/style.css:12                    │
│ UI/UX                  9 halaman                                │
│   • /login ← src/views/Login.vue:1                              │
│ Backend                12 endpoint · 7 skema                    │
│   • GET /api/users ← server/routes.go:45                        │
│                                                                 │
│ Langkah gagal: UI/UX — Output AI tidak valid (2 percobaan)      │
│                                         [ Ulangi langkah ]      │
└─────────────────────────────────────────────────────────────────┘
```

- Tiap modul menampilkan ringkasan + daftar pointer (`path:line` + simbol +
  catatan) dalam daftar yang bisa di-expand (dimuat lewat
  `ConvertPointersList`); path dapat disalin.
- **Analisis ulang** menjalankan semua langkah analisis lagi dengan aturan
  idempoten §5.5; **Ulangi langkah** hanya untuk satu langkah.
- Tombol **Buka …** menavigasi ke menu terkait (proyek aktif sudah benar).

## 4. Menyiapkan workspace

Alur ditangani `internal/convert` dibantu method baru di `internal/projects`
dan `internal/gitx`. Folder baru hasil clone/salin memakai `kind='created'`;
folder existing memakai `kind='connected'` (tidak ada perubahan CHECK
`project_folders.kind`).

### 4.1 Validasi input (sinkron, sebelum proyek dibuat)

- `SourceKind` ∈ `clone|copy|existing`; `Name` valid menurut aturan proyek
  (`normalizeProjectText`); `Description` opsional; template selalu `blank`.
- Target clone/salin divalidasi lewat helper baru
  `projects.Service.ValidateFolderTarget` (membungkus `validateNewFolder`:
  folder belum ada, induk ada, bukan root/folder sistem/folder data MyFlow,
  bukan network drive, tanpa traversal/reserved name/`\\?\`).
- Sumber salin/existing divalidasi lewat
  `projects.Service.ValidateFolderSource` (membungkus `validateExistingFolder`,
  resolve junction/symlink nyata via `fspath`).
- Sumber salin: tolak bila target berada di dalam sumber atau sumber berada di
  dalam target (cegah salin rekursif); tolak juga bila sumber adalah root drive
  (aturan `validateExistingFolder` sudah menolak root).
- URL clone divalidasi `gitx.ValidateCloneURL`: hanya `https://`, `http://`,
  `ssh://`, `git://`, bentuk scp `user@host:path`, path lokal absolut, dan
  `file://`; tolak skema lain (khususnya `ext::`, `fd::`), URL diawali `-`,
  mengandung byte kontrol/whitespace di luar batas, atau melebihi 2048 char.
- `GitBranch` opsional divalidasi `gitx.validateRefName`.

### 4.2 Clone (`gitx.Service.Clone`)
- Method baru `Clone(ctx, repoURL, branch, targetDir) error`. Target sudah
  divalidasi belum ada; buat induk bila perlu tidak diperlukan (induk harus
  ada).
- Perintah: `git -c protocol.ext.allow=never -c protocol.fd.allow=never clone
  --quiet [--branch <branch>] -- <url> <targetDir>` lewat runner aman yang sama
  dengan `runGit` (tanpa shell, `GIT_TERMINAL_PROMPT=0`, env non-interaktif),
  timeout 10 menit. Bila exit ≠ 0 / timeout / dibatalkan → hapus `targetDir`
  yang mungkin dibuat sebagian, kembalikan `apperr` (`MF-GIT-*`, timeout
  `MF-GIT-TIMEOUT`; stderr dipendekkan 500 char dan tidak memuat kredensial
  karena inline URL berpassword ditolak—`user:pass@` di URL ditolak validasi).
- Hasil: repo dengan `.git` dan remote `origin` tetap terpasang, sehingga
  Git Panel langsung mengenali repo. Aturan network drive read-only existing
  tetap berlaku untuk operasi Git berikutnya.

### 4.3 Salin folder (`convert.copyWorkspace`)
- Salin rekursif sumber → target baru dengan `io.Copy` per file, izin file
  dipertahankan secukupnya (`0600`/`0644`), direktori dibuat sesuai kebutuhan;
  memakai `os.Lstat` dan **tidak mengikuti** symlink/junction (dilewati dan
  dihitung di ringkasan).
- Direktori yang dilewati (default, tidak ada opsi UI): `node_modules`,
  `.venv`, `venv`, `vendor`, `dist`, `build`, `.next`, `.nuxt`, `.svelte-kit`,
  `.turbo`, `.cache`, `.parcel-cache`, `coverage`, `__pycache__`, `target`,
  `.gradle`, `.idea`, `.vscode`. `.git` **disalin** (riwayat Git ikut pindah).
- Batas: total ukuran sumber dibaca dari walk awal; tolak bila > 4 GiB atau
  jumlah entri > 200.000 (pesan jelas, tidak ada target tertinggal). Batalkan
  lewat context diperiksa tiap file; kegagalan/batal → hapus target.
- Setelah sukses: tulis `.myflow/project.json` (lihat §4.5).

### 4.4 Pakai folder yang ada
- Proyek dibuat lewat `projects.Create` dengan `FolderMode: "connect"`
  (jalur existing: transaksi proyek + folder `connected` + audit). Folder
  pengguna **tidak** ditulisi `.myflow/project.json`.
- Scan `file_index` lalu analisis dimulai seperti mode lain.

### 4.5 Urutan menyiapkan workspace (mode clone/salin)
1. `projects.Create` (`FolderMode: "none"`) → proyek + audit `project.create`.
2. Insert `project_conversions` + `convert_steps` (`workspace` running,
   langkah lain pending) + audit `convert.start`.
3. Clone atau salin ke target (di luar transaksi DB).
4. Tulis `.myflow/project.json` (`{projectId, name, templateKey, createdAt,
   sourceKind}`) — hanya untuk folder yang dibuat MyFlow.
5. Lampirkan folder aktif: method baru `projects.Service.AttachPreparedFolder
   (ctx, projectID, target)` yang memvalidasi target ada lalu memanggil
   `insertActiveFolder(..., kind: "created")`; audit `project.folder.attach`.
6. `projects.ScanFolder` mengisi `file_index`; ringkasan file/ukuran masuk
   `convert_steps.summary` langkah `workspace`.
7. Gagal di langkah 3–6: hapus target (bila 3/4/5 gagal) atau lepas folder
   bila sudah terlampir sebelum scan gagal; langkah `workspace` `failed`,
   konversi `failed`. Proyek tetap ada (tanpa folder aktif) agar pengguna bisa
   mencoba lagi atau menghapusnya.
8. Sukses → langkah `workspace` `done`; bila AI terkonfigurasi otomatis
   menjalankan analisis (`ready` → `analyzing`), selain itu konversi `ready`.

### 4.6 Marker `.myflow/project.json`
Method baru `projects.Service.WriteWorkspaceMarker(ctx, projectID, name,
templateKey, target, extra map[string]string)` menulis file dengan isi sama
seperti `createWorkspaceDir` ditambah `sourceKind`/`sourceRef` (URL repo
tanpa kredensial atau path asal). Gagal menulis → cleanup target.

## 5. Analisis kode oleh AI

### 5.1 Pemicu & orkestrasi
- Satu konversi berjalan per proyek; permintaan kedua saat status `preparing`
  atau `analyzing` ditolak (`MF-VAL-400`, `details.reason = "busy"`).
- `convert.Service` memegang map `projectID → run` (cancel func + mutex) dan
  menjalankan langkah berurutan di goroutine dengan context turunan dari
  context aplikasi (`app.ctx`) + cancel. Tiap perubahan status langkah
  ditulis ke DB lalu event `convert:progress` di-emit
  `{projectId, conversionId, step, status, summary?, errorCode?, errorMessage?, conversionStatus}`.
- Saat startup aplikasi (`RecoverInterrupted`): konversi berstatus `preparing`
  atau `analyzing` diubah menjadi `failed`/`cancelled` dengan langkah `running`
  → `failed` (`errorCode: MF-AI-TASK_PANIC`, pesan "Terdhenti karena aplikasi
  ditutup") agar bisa diulang.
- Semua panggilan AI lewat `tasks.Manager.RunAssistantTask` (usage tercatat,
  retry validasi maks 2×, tercatat di Activity Panel) dengan `TaskType`
  `convert_<step>` baru; tanpa Context Compiler khusus — digest kode
  ditempelkan ke `Prompt` (lihat §5.3).

### 5.2 Langkah
Urutan tetap (`position` 0..8):

| # | Step | AI | Hasil |
|---|---|---|---|
| 0 | `workspace` | tidak | clone/salin/hubungkan + scan (bagian §4) |
| 1 | `stack` | tidak | deteksi bahasa, framework, package manager, entry point, DB |
| 2 | `idea` | ya | field The Idea |
| 3 | `arch_decisions` | ya | dokumen Keputusan (draft) |
| 4 | `arch_structure` | ya | dokumen Struktur Folder & Modul (draft) |
| 5 | `arch_db` | ya | dokumen Diagram DB (draft) |
| 6 | `design` | ya | token + komponen Design System |
| 7 | `uiux` | ya | halaman UI/UX per route |
| 8 | `backend` | ya | endpoint API + skema & kolom database |

- Langkah AI berjalan berurutan; prompt langkah berikutnya memuat ringkasan
  (`summary`) langkah sebelumnya yang sukses (stack, daftar modul, tabel, dsb.)
  agar konsisten. Kegagalan satu langkah **tidak** menghentikan langkah
  berikutnya; langkah itu `failed` dengan `errorCode`/`errorMessage`, dan
  user dapat mengulanginya (`ConvertRetryStep`).
- Status akhir konversi: `completed` bila semua langkah `done`; `partial` bila
  ada `done` dan ada `failed`; `failed` bila tidak ada langkah AI `done` dan
  semua gagal; `cancelled` bila dibatalkan; `ready` bila belum dianalisis.

### 5.3 Digest kode (deterministik, non-AI)
Dibangun sebelum tiap langkah AI dari `file_index` + pembacaan file langsung
lewat `fspath` (containment ke folder aktif, tolak symlink/junction):

- **Pemilihan file per langkah** (prioritas):
  - `idea`: README*, docs tingkat atas, manifest, entrypoint.
  - `arch_*`: manifest, pohon direktori (maks kedalaman 4, tanpa direktori
    skip §4.3), konfigurasi build, file entry/route tingkat atas, daftar
    dependensi.
  - `design`: file CSS/SCSS/LESS, config Tailwind/theme, file token, contoh
    komponen/view.
  - `uiux`: config router, file halaman/template/komponen (Vue/JSX/TSX/HTML/
    Blade/Astro/Svelte dsb. sesuai `file_index.language`).
  - `backend`: definisi route/handler/controller, model/ORM, migrasi/skema SQL,
    Prisma/schema, file service.
- **Batas**: maks 40 file per panggilan; tiap file dipotong 8 KiB (ditandai
  `…[dipotong]`); total digest ≤ 100 KiB; hanya file ≤ 256 KiB yang dibaca;
  file biner dan lockfile (`package-lock.json`, `yarn.lock`, `pnpm-lock.yaml`,
  `go.sum`, `poetry.lock`, `Cargo.lock`) dilewati.
- **Denylist rahasia** (selalu dilewati, tidak pernah masuk prompt/log/summary):
  `.env`, `.env.*`, `*.pem`, `*.key`, `*.p12`, `*.pfx`, `*.jks`, `*.keystore`,
  `id_rsa*`, `id_ed25519*`, `*credential*`, `*secret*`, `*.secret`, `.npmrc`,
  `.netrc`, `.pypirc`, `service-account*.json`, serta isi `.git/` kecuali
  tidak ada yang dibaca selain daftar nama file.
- **Pernyataan ke pengguna**: teks di wizard (§3.2) bahwa file terpilih
  dikirim ke provider AI pengguna. Digest tidak disimpan ke DB, tidak ditulis
  ke log, dan tidak masuk `convert_steps.summary` (hanya jumlah file/ukuran).
- Digest berformat blok teks per file (`--- path ---` diikuti isi) + pohon
  direktori ringkas; prompt instruksi menegaskan: laporkan hanya yang ada di
  kode, sertakan pointer path relatif terhadap root workspace, jangan mengarang.

### 5.4 Kontrak JSON Schema & retry
Schema baru di `internal/ai/schemas` (dibundel `embed` seperti schema lain):

| File | Dipakai step | Bentuk utama |
|---|---|---|
| `convert_idea.schema.json` | `idea` | `{whatToBuild, problem, solution, expectedOutcome, description, targetUsers, businessObjectives, scope, outOfScope, constraints, assumptions, risks, pointers[]}` |
| `convert_arch_decisions.schema.json` | `arch_decisions` | `{decisions:[{key,code,title,description,rationale,alternatives[]}], pointers[]}` |
| `convert_arch_structure.schema.json` | `arch_structure` | `{summary, entries:[{path,type,description}], modules:[{key,name,folder,responsibility,description,dependsOn[]}], pointers[]}` |
| `convert_arch_db.schema.json` | `arch_db` | `{title, source, notes, pointers[]}` (`source` wajib `erDiagram`) |
| `convert_design.schema.json` | `design` | `{tokens:[{category,tokenKey,value,notes}], components:[{name,category,variant,description,htmlTemplate,css}], pointers:[{... , entityKey}]}` |
| `convert_uiux.schema.json` | `uiux` | `{pages:[{name,route,description,pointers[]}]}` |
| `convert_backend.schema.json` | `backend` | `{endpoints:[{method,route,summary,description,pointers[]}], schemas:[{tableName,description,columns:[{name,dataType,nullable,primaryKey,description}],pointers[]}]}` |

- Objek pointer: `{path, lineStart?, lineEnd?, symbol?, note?}` → divalidasi
  `internal/ai/validator/extra.go` (`case "convert_*"`): `path` relatif tanpa
  `..`/absolut/drive/backslash ganda, terdaftar di `file_index` proyek (atau
  file nyata di dalam folder aktif via `fspath`), `lineStart/lineEnd` ≥ 0 dan
  `lineEnd ≥ lineStart`, `note`/`symbol` ≤ 200 char, maks 300 pointer per
  langkah. Path dari AI harus berupa path persis seperti di kode (bukan
  karangan); pointer yang tidak valid → output ditolak dan di-retry sesuai
  mekanisme validator yang ada.
- Konten dokumen arsitektur memakai normalisasi & validasi yang sudah ada
  (`normalizeDecisionsDoc`, `normalizeStructureDoc`, `normalizeDBDiagramDoc`)
  saat disimpan sebagai draft (§5.5), bukan duplikasi aturan.

### 5.5 Menyimpan hasil (per langkah, idempoten)

Semua penulisan memakai service domain yang ada agar validasi, audit, dan
`knowledge_index` tetap konsisten.

- **`idea`** — `idea.Service.SaveIdea` mengisi The Idea proyek baru (field
  kosong sebelumnya; nilai yang dikembalikan AI dipetakan apa adanya). Pointer
  menempel ke `entity_type='project_idea'`, `entity_id=idea.ID`, modul `idea`.
- **`arch_*`** — method baru `architecture.Service.ApplyConvertedDraft(ctx,
  projectID, tab, rawContent) (updated bool, doc Document, err error)`:
  - normalisasi konten dengan validator tab yang ada;
  - bila dokumen tab berstatus `final` → tidak menimpa, kembalikan
    `updated=false` (langkah `done` dengan catatan "dokumen final — dilewati"
    dan `skipped` pada ringkasan);
  - bila `draft`: update `content`, `revision_seq++`, `updated_at`, tetap
    versi sama; tambah `architecture_document_messages` role `assistant`
    (meta `{"source":"convert"}`) berisi catatan singkat; audit
    `architecture.document.convert_draft`.
  - Dokumen tetap `draft`; pengguna memeriksa di halaman Diskusi Arsitektur
    lalu menekan **Setuju** (alur existing: sinkron ke
    `architecture_decisions/modules/diagrams`, validasi lock) atau minta revisi
    lewat chat. Pointer menempel ke `entity_type='architecture_document'`,
    `entity_id=doc.ID`, modul `architecture`, `note` menyebut kunci item
    (mis. `ADR-001`, `modul api`, `tabel users`).
- **`design`** — token: upsert berdasarkan `tokenKey` (samakan case):
  `UpdateToken` untuk token yang sudah ada (termasuk token bawaan hasil seed),
  `CreateToken` untuk token baru; kategori divalidasi service. Komponen:
  `CreateComponent` bila belum ada komponen dengan `name` sama (case-insensitive),
  selain itu dilewati. Pointer menempel ke token/komponen terkait
  (`entityKey` = `tokenKey` atau nama komponen).
- **`uiux`** — `uiux.Service.CreatePage` untuk route yang belum ada (route
  dinormalkan service); HTML memakai starter bawaan service. Route yang sudah
  ada **tidak** ditimpa (dilewati, dicatat `skipped`). `layoutJson`,
  `responsiveRulesJson`, `uxFlow` dibiarkan kosong/default. Pointer menempel
  ke `ui_page` (by ID).
- **`backend`** — endpoint: cocokkan `method + route` (ternormalisasi); bila
  belum ada → `CreateEndpoint` (status `draft`); bila ada dan status `draft` →
  `UpdateEndpoint` (summary/description); bila `locked` → dilewati. Skema:
  cocokkan `tableName`; belum ada → `SaveSchema`; sudah ada dan tidak punya
  kolom `locked` → `SaveSchema` dengan ID (update); ada kolom locked yang
  berubah → dilewati dengan peringatan. Pointer menempel ke `api_endpoint` /
  `database_schema`.
- **Pointer**: tiap langkah sukses menghapus pointer milik
  `(conversion_id, module)` sebelum menulis ulang (idempoten), lalu insert
  batch dengan `conversion_id`, `entity_type`, `entity_id`, path/baris/simbol/
  catatan. `entity_id` yang gagal disimpan (item dilewati) tidak ditulis.
- **`summary` langkah** (JSON, ditampilkan UI & dipakai prompt berikutnya):
  jumlah item dibuat/diupdate/dilewati + daftar singkat nama/kunci (mis.
  `{created:6,updated:0,skipped:0,keys:["ADR-001",…]}`); stack memuat bahasa/
  framework/entry points; tidak memuat isi file.
- Setiap langkah mencatat audit `convert.step.done` / `convert.step.failed`
  (proyek, step, ringkasan tanpa rahasia) di transaksi yang sama.

### 5.6 Analisis ulang
- `ConvertStartAnalysis` boleh dipanggil saat konversi `ready`, `completed`,
  `partial`, `failed`, atau `cancelled` selama workspace siap dan tidak ada
  run aktif. Langkah `workspace` tidak diulang (kecuali lewat RetryStep saat
  gagal); `stack` dijalankan ulang deterministik.
- Aturan idempoten §5.5 berlaku: nilai/entitas yang sudah ada diperbarui bila
  belum final/locked dan belum disunting? — batasan konkret:
  - The Idea: hanya mengisi field yang masih kosong bila proyek sudah pernah
    dianalisis sebelumnya; pada analisis pertama semua field diisi. (Perubahan
    manual pengguna tidak ditimpa pada analisis ulang.)
  - Dokumen arsitektur: hanya menimpa `draft`; versi/isi final dilewati.
  - Token: update hanya token yang `notes`-nya kosong atau berawalan
    "Convert:" (penanda hasil convert) atau `tokenKey` baru; token yang
    disunting manual tidak ditimpa. Penanda disimpan di `notes` dengan prefix
    `Convert: <catatan AI>` — komponen token tidak punya kolom lain, jadi
    prefix ini yang dipakai untuk mengenali hasil convert.
  - Komponen, halaman, endpoint, skema: hanya dibuat bila belum ada; item yang
    sudah ada tidak ditimpa kecuali endpoint `draft` yang `summary`/
    `description`-nya kosong.
- Item yang ada di DB tetapi tidak lagi muncul di hasil baru **tidak dihapus**.

### 5.7 Batal & pemulihan
- `ConvertCancel(projectID)` membatalkan context run aktif; langkah `running`
  → `cancelled`, konversi `cancelled`. Clone/salin yang dibatalkan dihapus
  targetnya. Analisis yang dibatalkan menyimpan hasil langkah yang sudah
  `done`; langkah yang belum selesai `pending` (dapat dijalankan ulang lewat
  `ConvertStartAnalysis`).
- Run disimpan di memori saja; status persisten di DB. Crash/shutdown:
  `RecoverInterrupted` saat `init()` menandai run yatim `failed` (lihat §5.1).

## 6. Data model — migrasi `0017_convert.sql`

```sql
CREATE TABLE project_conversions (
    id            TEXT PRIMARY KEY,
    project_id    TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    source_kind   TEXT NOT NULL CHECK (source_kind IN ('clone','copy','existing')),
    source_ref    TEXT NOT NULL DEFAULT '',   -- URL repo (tanpa kredensial) / path asal
    source_branch TEXT NOT NULL DEFAULT '',
    target_path   TEXT NOT NULL DEFAULT '',   -- folder tujuan clone/salin
    status        TEXT NOT NULL CHECK (status IN
                    ('preparing','ready','analyzing','completed','partial','failed','cancelled')),
    started_at    TEXT NOT NULL,
    finished_at   TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL,
    updated_at    TEXT NOT NULL
);
CREATE INDEX idx_project_conversions_project ON project_conversions(project_id, created_at);

CREATE TABLE convert_steps (
    id            TEXT PRIMARY KEY,
    conversion_id TEXT NOT NULL REFERENCES project_conversions(id) ON DELETE CASCADE,
    project_id    TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    step          TEXT NOT NULL CHECK (step IN
                    ('workspace','stack','idea','arch_decisions','arch_structure',
                     'arch_db','design','uiux','backend')),
    position      INTEGER NOT NULL,
    status        TEXT NOT NULL CHECK (status IN
                    ('pending','running','done','failed','skipped','cancelled')),
    summary       TEXT NOT NULL DEFAULT '',   -- JSON ringkas (tanpa isi file)
    error_code    TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    started_at    TEXT NOT NULL DEFAULT '',
    finished_at   TEXT NOT NULL DEFAULT '',
    UNIQUE (conversion_id, step)
);
CREATE INDEX idx_convert_steps_project ON convert_steps(project_id, conversion_id, position);

CREATE TABLE source_pointers (
    id            TEXT PRIMARY KEY,
    project_id    TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    conversion_id TEXT NOT NULL REFERENCES project_conversions(id) ON DELETE CASCADE,
    module        TEXT NOT NULL CHECK (module IN ('idea','architecture','design','uiux','backend')),
    entity_type   TEXT NOT NULL,
    entity_id     TEXT NOT NULL,
    rel_path      TEXT NOT NULL,
    line_start    INTEGER NOT NULL DEFAULT 0 CHECK (line_start >= 0),
    line_end      INTEGER NOT NULL DEFAULT 0 CHECK (line_end >= 0),
    symbol        TEXT NOT NULL DEFAULT '',
    note          TEXT NOT NULL DEFAULT '',
    created_at    TEXT NOT NULL
);
CREATE INDEX idx_source_pointers_entity ON source_pointers(project_id, module, entity_id);
CREATE UNIQUE INDEX idx_source_pointers_unique
    ON source_pointers(project_id, conversion_id, entity_type, entity_id, rel_path, line_start, symbol);
```

- `project_folders.kind` tidak diubah (clone/salin = `created`, existing =
  `connected`). Proyek hasil convert tidak mendapat template khusus (template
  `blank`; biarkan seeding bawaan berjalan seperti proyek baru).
- Tabel convert tidak termasuk ekspor JSON/ZIP (`exportx` whitelist tidak
  diubah) tetapi ikut backup penuh SQLite (`backup` tidak diubah).
- Penghapusan proyek (soft-delete/purge) mengikuti FK cascade yang ada;
  penghapusan permanen proyek menghapus baris convert & pointer.
- Indeks pengetahuan: pointer tidak diindeks FTS; entitas domain hasil convert
  terindeks otomatis lewat service masing-masing.

## 7. API binding & event

Binding baru di `app.go` (semua lewat `a.protected(...)`, validasi parameter
tipis, error envelope `*apperr.Error`):

| Binding | Signature | Catatan |
|---|---|---|
| `ConvertStart` | `(input convert.StartInput) (convert.StartResult, error)` | validasi sinkron; buat proyek + konversi; jalankan prep di latar belakang. `StartInput{SourceKind, Name, Description, GitURL, GitBranch, SourcePath, TargetPath}`; `StartResult{Project projects.Project, Conversion convert.Conversion}` |
| `ConvertGet` | `(projectID string) (convert.Conversion, error)` | konversi terbaru proyek + daftar langkah (summary sudah di-parse) + jumlah pointer per modul |
| `ConvertStartAnalysis` | `(projectID string) (convert.Conversion, error)` | mulai/ulangi analisis (tolak bila workspace belum siap / busy / AI belum dikonfigurasi → `MF-AI-CONFIG`) |
| `ConvertRetryStep` | `(projectID, step string) (convert.Conversion, error)` | ulangi satu langkah (`workspace` hanya bisa saat workspace gagal; langkah lain saat tidak ada run aktif; untuk AI butuh konfigurasi) |
| `ConvertCancel` | `(projectID string) (convert.Conversion, error)` | batalkan run aktif |
| `ConvertPointersList` | `(projectID, module string) ([]convert.Pointer, error)` | `module` kosong = semua; urut modul lalu path |

- Event Wails `convert:progress` dengan payload
  `{projectId, conversionId, conversionStatus, step, stepStatus, summary?, errorCode?, errorMessage?}`
  (diemit via mekanisme emitter yang sudah ada; aman saat test tanpa event
  bus).
- Kode error memakai kode existing: `MF-VAL-400` (input tidak valid/busy),
  `MF-DB-404`/`MF-VAL-404` (proyek/konversi tidak ditemukan), `MF-FS-*`
  (path/salin), `MF-GIT-*` (clone), `MF-AI-CONFIG`/`MF-AI-INVALID_OUTPUT`/
  `MF-AI-TASK_*` (analisis). Tidak ada prefix baru.

## 8. Keamanan

- **Injeksi argumen Git**: URL & branch tervalidasi; `--` sebelum URL; nilai
  diawali `-` ditolak; `protocol.ext.allow=never` dan `protocol.fd.allow=never`;
  tanpa shell; `GIT_TERMINAL_PROMPT=0`; URL dengan `user:pass@` ditolak agar
  kredensial tidak tersimpan di DB/log/error; stderr dipendekkan dan tidak
  dicatat mentah bila berpotensi memuat URL bertoken (hanya kode + ringkasan).
- **Path**: semua path sumber/target lewat validasi `projects` + `fspath`
  (resolusi path nyata junction-aware di Windows); target tidak di dalam
  sumber; salin & baca digest tidak mengikuti symlink/junction; `source_pointers
  .rel_path` tervalidasi relatif & containment.
- **Rahasia ke AI**: denylist file sensitif (§5.3) wajib diterapkan sebelum
  membaca/menyusun digest, bukan hanya berupa instruksi prompt; isi file tidak
  pernah ditulis ke log, DB, atau `summary`. Pengguna mendapat pemberitahuan
  eksplisit di wizard bahwa file terpilih dikirim ke provider AI.
- **Privasi**: tidak ada panggilan jaringan selain clone Git ke URL pilihan
  pengguna dan panggilan provider AI yang sudah dikonfigurasi; tidak ada
  telemetri.
- **Batas sumber daya**: batas ukuran/entri salin, batas file & ukuran digest,
  timeout clone, batas panjang `note`/`symbol`, maks pointer per langkah,
  satu run per proyek.
- **Otorisasi**: semua binding `Convert*` melewati guard auth; proyek dicek
  milik/ada (`ensureProject`). Operasi clone/salin hanya target lokal sesuai
  aturan folder yang ada (network drive tidak bisa jadi target baru).
- **Audit**: `convert.start`, `convert.step.done`, `convert.step.failed`,
  `convert.cancel`, `convert.analysis.start` (tanpa rahasia/isi kode).
- Test keamanan baru di `internal/convert/*_security_test.go` dan/atau
  `internal/security/`.

## 9. Pendekatan yang dipertimbangkan

1. **Wizard sekali jalan, hasil langsung ke modul** — satu job multi-tahap
   menulis semua dokumen/modul sendiri. Paling cepat bagi pengguna, tetapi
   menduplikasi validasi, versi, dan preview yang sudah ada serta berisiko
   menimpa data pengguna. *Ditolak sebagai bentuk akhir.*
2. **Convert ringan + tombol "Analisis dari kode" per modul** — hanya
   menyiapkan workspace; tiap menu menganalisis sendiri lewat `ai_proposals`.
   Kode baru paling sedikit, tetapi tidak terasa sebagai satu alur Convert dan
   pengguna harus memulai 5 kali. *Ditolak sebagai bentuk akhir.*
3. **Gabungan 1 + 2 (dipilih)** — wizard/satu job mengorkestrasi persiapan
   workspace dan analisis berurutan; hasil tiap modul ditulis lewat service
   domain yang sudah ada (dokumen arsitektur draft → tombol Setuju existing,
   proposal/preview existing tetap dipakai untuk revisi AI, token/endpoint/
   halaman lewat validasi existing). Pengalaman satu alur, plumbing teruji
   dipakai ulang.

## 10. Yang diserahkan ke builder

- Kalimat prompt tiap langkah AI dan heuristik deteksi stack (daftar manifest/
  framework dapat ditambah selama tetap deterministik dan diuji).
- Susunan komponen Vue (`ConvertWizard`, `ConvertProgress`, `ConvertResult`,
  `PointerList` atau gabungan), salinan teks i18n id/en, ikon.
- Daftar pasti direktori yang dilewati saat salin (§4.3) boleh disesuaikan
  selama `.git` disalin dan direktori dependensi/build dilewati.
- Detail tampilan ringkasan per langkah selama memuat jumlah + pointer.
- Cara menampilkan ringkasan `summary` JSON per langkah di UI.
- Test fixture (repo lokal untuk clone, proyek contoh untuk salin, provider
  AI palsu httptest) dan pemecahan commit.

Keputusan yang sudah diambil di desain ini: tiga sumber workspace; folder
baru `kind='created'` tanpa migrasi CHECK; dokumen arsitektur lewat draft +
Setuju existing; UI/UX tidak menyalin HTML asli; pointer di tabel terpisah;
tanpa kredensial Git di UI; kode error memakai kode existing.

## 11. Verifikasi & dokumentasi

- **Go**: unit test `internal/convert` (validasi input, digest & denylist,
  orkestrasi langkah, idempoten/analisis ulang, cancel, recovery), test
  `internal/gitx` Clone (repo bare lokal via `git init --bare`), test
  `internal/projects` (ValidateFolderTarget/Source, AttachPreparedFolder,
  WriteWorkspaceMarker), test `internal/architecture` ApplyConvertedDraft
  (draft vs final, normalisasi, pesan+audit), test `internal/ai/validator`
  pointer check, test binding di `app_test.go`, test keamanan.
- **Frontend**: Vitest untuk `ConvertView`/store (mode kartu, field per
  sumber, progress dari event, hasil + pointer, error/busy/no-AI, i18n key
  lengkap id/en).
- **Playwright E2E**: buat akun → dashboard → Convert → pakai folder existing
  (folder sementara berisi beberapa file) → proyek aktif terbentuk,
  `file_index` terisi, dan tanpa provider AI tampil status siap + tombol
  jalankan analisis (analisis AI diuji di Go dengan provider palsu).
- **Gate**: `pwsh -File scripts/verify.ps1` dan `scripts/security-check.ps1`
  lulus.
- **Dokumentasi**: `docs/architecture.md` (paket `internal/convert`, alur),
  `docs/database.md` (migrasi 0017 + 3 tabel), `docs/user-guide.md` (bagian
  Convert), README (baris fitur).
