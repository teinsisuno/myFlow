# Arsitektur MyFlow

Dokumen ini menjelaskan arsitektur implementasi. Sumber kebenaran kebutuhan tetap `docs/petunjuk3.md`.

## 1. Gambaran Besar

```text
┌─────────────────────────────────────────────────────────────┐
│ Wails WebView2 (Windows)                                    │
│                                                             │
│  Vue 3 + TypeScript + Pinia + Tailwind v4                   │
│  frontend/src                                               │
│      │  memanggil binding Wails (async, Promise)            │
│      ▼                                                      │
│  frontend/wailsjs (generated — jangan diedit manual)        │
└──────┼──────────────────────────────────────────────────────┘
       │ IPC Wails (JSON)
┌──────▼──────────────────────────────────────────────────────┐
│ Go backend (module `myflow`)                                │
│                                                             │
│  main.go            entry point Wails, embed frontend/dist  │
│  app.go             App struct: binding tipis + lifecycle   │
│      │                                                      │
│      ▼                                                      │
│  internal/<domain>  service + repository (business logic)   │
│      │                                                      │
│      ▼                                                      │
│  internal/db        SQLite (modernc.org/sqlite) + migrasi   │
└─────────────────────────────────────────────────────────────┘
```

Aturan lengkap ada di PRD §3.2. Ringkasnya:

1. Vue tidak pernah menyentuh SQLite; semua lewat Go.
2. Binding Wails (`app.go`) tipis: validasi parameter, panggil service, normalkan error. Tidak ada business logic di `app.go` atau di komponen Vue.
3. Business logic di paket `internal/<domain>`; akses data di repository layer di atas `internal/db`.
4. Semua error lintas batas memakai `internal/apperr` (error envelope JSON).
5. Rahasia tidak pernah dikirim ke renderer/tidak pernah masuk log.
6. Semua query terfilter `project_id` (isolasi proyek).

## 2. Alur Request

```text
Vue component → store/lib → binding Wails (App.Method)
  → app.go: validasi + correlation id (+ guard auth mulai sesi_03)
    → service internal/<domain>
      → repository → SQLite (transaksi bila multi-tabel)
    ← hasil / *apperr.Error (JSON envelope)
  ← Promise resolve / reject(string JSON)
Vue lib/api.ts: toApiError() → ApiError { code, message, details, correlationId }
```

## 3. Struktur Paket Go

| Paket | Tanggung jawab | Sesi |
|---|---|---|
| `internal/version` | Versi & info build (bisa dioverride ldflags) | 01 |
| `internal/config` | Lokasi data `%LOCALAPPDATA%\MyFlow`, override `MYFLOW_DATA_DIR` | 01 |
| `internal/apperr` | Error envelope & kode error | 01 |
| `internal/logging` | slog JSON, rotasi file, redaksi rahasia | 01 |
| `internal/db` | Koneksi SQLite + pragma + migration runner + migrasi ter-embed | 01+ |
| `internal/appmeta` | Info aplikasi, health, `app_settings` | 01+ |
| `internal/audit` | Audit log (`audit.Log`, `audit.List`) | 02 |
| `internal/secure` | DPAPI secret store | 03 |
| `internal/auth` | Setup, login, sesi, rate limit | 03 |
| `internal/projects` | Proyek, template, folder workspace, scan `file_index`, ringkasan dashboard | 05 |
| `internal/idea` | The Idea, requirements, stories, AC | 06 |
| `internal/knowledge` | Knowledge index + FTS5, file_index | 07 |
| `internal/architecture` | Chat & decision registry | 07 |
| `internal/design` | Design token & komponen | 08 |
| `internal/uiux` | Pages, nodes, rekonsiliasi ID | 09 |
| `internal/debugx` | Debug logs | 10 |
| `internal/backend` | API endpoint, binding, tester | 11 |
| `internal/ai` | Providers, context compiler, validator, tasks, permissions | 12–14 |
| `internal/agent` | ExecutionEngine, Native Agent, OpenCode adapter | 16–17 |
| `internal/gitx` | Integrasi Git CLI | 15 |
| `internal/versioning` | Snapshot & rollback spesifikasi | 15 |
| `internal/backup` | Backup & restore | 18 |
| `internal/exportx` | Import/export | 18 |
| `internal/mcp` | MCP server | 17 |
| `internal/localapi` | HTTP API lokal (opt-in) | 17 |

## 4. Frontend

```text
frontend/src/
├── main.ts             bootstrap Vue + Pinia + vue-i18n + router
├── App.vue             root: RouterView + layar error fatal (Coba lagi)
├── style.css           token --mf-* (dark default/light) + Tailwind v4 @theme
├── lib/
│   ├── api.ts          ApiError + toApiError() + call()
│   ├── format.ts       formatBytes, truncate
│   ├── idea.ts         transisi status workflow, daftar kind/priority
│   ├── markdown.ts     renderMarkdown: markdown-it (html:false) + DOMPurify
│   ├── canvasBridge.ts protokol postMessage sandbox + sanitasi payload inspect & navigate
│   └── canvasRuntime.ts runtime DEBUG inline (error/console/highlight) + inject srcdoc
├── i18n/               index.ts (vue-i18n), id.ts, en.ts (key identik)
├── router/             index.ts (routes + createAppRouter), guard.ts
├── stores/             auth.ts, ui.ts, project.ts (daftar proyek, proyek aktif, template)
├── composables/        useLogout.ts, useAutosave.ts (debounce 800ms), useCanvasErrors.ts (DEBUG kanvas)
├── components/
│   ├── layout/         AppShell.vue, Sidebar.vue, Header.vue, ActivityPanel.vue
│   ├── common/         PageHeader.vue, EmptyState.vue, ModalDialog.vue
│   ├── project/        ProjectSwitcher.vue, ProjectFormModal.vue, ManageProjectsModal.vue
│   ├── idea/           IdeaForm.vue, RequirementsPanel.vue, UserStoriesPanel.vue,
│   │                   AcceptanceCriteriaPanel.vue, StatusBadge.vue
│   ├── architecture/   ChatPanel.vue, DecisionsPanel.vue, ModulesPanel.vue,
│   │                   DiagramPanel.vue, ExportPanel.vue
│   ├── canvas/         SandboxFrame.vue (iframe sandbox allow-scripts; inspect/navigate)
│   ├── design/         TokenPanel.vue, InspectorPopup.vue, ComponentEditor.vue
│   ├── uiux/           PageSidebar, PageFormModal, CanvasToolbar, HtmlEditorPanel,
│   │                   InspectorDrawer, NodeDefsPanel, UxFlowPanel, VersionHistoryPanel, types
│   └── debug/          CanvasDebugPanel.vue, ErrorHistoryPanel.vue (reusable sesi_11)
├── views/              SetupView, LoginView, DashboardView, IdeaView, ArchitectureView, DesignSystemView…BackendWiringView, SettingsView
└── generated/          tipe TS hasil generate kontrak (sesi_12+)

frontend/e2e/            tes Playwright (Vite dev server + mock window.go)
frontend/playwright.config.ts
```

- `frontend/wailsjs/` di-generate Wails saat build; jangan diedit manual.
- State global di Pinia store; komponen memanggil binding lewat `lib/api.ts`.
- Semua teks UI lewat i18n (mulai sesi_04).
- E2E Playwright memakai mock `window.go` di `addInitScript` (`e2e/wails-mock.ts`), bukan WebView2 (PRD §19).

## 5. Data & Direktori

Root data: `%LOCALAPPDATA%\MyFlow` (override: `MYFLOW_DATA_DIR`):

```text
MyFlow/
├── data/myflow.db (+ -wal, -shm)
├── backups/
├── logs/myflow.log (+ .1 … .4, rotasi 5 MB × 5)
└── config/session.bin (token sesi terenkripsi DPAPI — sesi_03)
```

Folder workspace proyek dipilih/dibuat pengguna dan terpisah dari lokasi data MyFlow.

## 6. Toolchain & Build

- Wails v2 (`wails.json`: nama `myflow`, output `build/bin/myflow.exe`).
- `main.go` meng-embed `frontend/dist` (`//go:embed all:frontend/dist`).
- Jendela: 1440×900, minimum 1024×640, background `#0F172A`.
- Lifecycle: `App.startup` menginisialisasi config → logging → DB → migrasi; `App.shutdown` menutup DB dan file log.
- Bila inisialisasi gagal, error disimpan di `App.initErr` dan setiap binding mengembalikan error envelope `MF-APP-500` dengan `correlation_id` (tidak panic).
- Build memerlukan Wails CLI + C compiler (MSYS2 `C:\msys64\ucrt64\bin`); lihat `docs/development.md`.

## 7. Autentikasi & Sesi (sesi 03)

- **DPAPI (`internal/secure`)**: `Protect`/`Unprotect` via `crypt32.dll` (`CryptProtectData`/`CryptUnprotectData`, current-user scope, `CRYPTPROTECT_UI_FORBIDDEN`). Dipakai token sesi; sesi_12 memakainya untuk API key provider dan sesi_17 untuk token MCP/Local API.
- **Password (`internal/auth/password.go`)**: argon2id time=3, memory=64 MiB, threads=4, keyLen=32, salt 16 byte, format PHC (`$argon2id$v=19$m=65536,t=3,p=4$…`). `VerifyPassword` constant-time dan membaca parameter dari hash.
- **Service (`internal/auth/service.go`)**: sesi aktif dikelola backend (memori + state); DB `user_sessions` hanya menyimpan SHA-256 token; token aktif disimpan terenkripsi DPAPI di `config\session.bin`. **Token tidak pernah dikirim ke renderer.**
- **First-run**: `AuthStatus` → `needsSetup`; `AuthSetup` membuat akun + langsung sesi; ditolak `MF-AUTH-409` bila akun sudah ada; validasi username 3–32 `[a-zA-Z0-9_.-]`, password ≥ 8.
- **Login + rate limit**: 5 kegagalan dalam 15 menit → kunci 60 detik; ≥10 kegagalan dalam 15 menit → kunci 15 menit (berbasis `rate_limit_events`: `login_failed`, `login_locked`). Setelah kunci berakhir, satu kegagalan baru langsung mengunci 60 detik lagi hingga ambang 10. Login sukses mereset hitungan kegagalan. Kredensial salah selalu `MF-AUTH-401` "Username atau password salah" (seragam untuk user tidak ada/salah password; user tidak dikenal tetap menjalankan verifikasi dummy untuk menyamakan waktu). Terkunci → `MF-AUTH-429` + detail `retry_after_seconds`.
- **Sesi**: idle default 8 jam (sliding, diperbarui `RequireAuth`), absolut 7 hari; dapat dikonfigurasi lewat `app_settings`: `auth.idle_minutes`, `auth.absolute_days` (dibaca `Configure`).
- **Startup**: `RestoreSession` memvalidasi `session.bin` (DPAPI) → hash token → baris `user_sessions` aktif → expiry; file rusak/tampered/token asing/kedaluwarsa → file dihapus + sesi dicabut.
- **Guard binding (`app.go`)**: `public(...)` untuk `AuthStatus`, `AuthSetup`, `AuthLogin`, `AuthLogout`; `protected(...)` (wajib sesi valid → `MF-AUTH-401`) untuk `Health`, `GetAppInfo`, `GetSetting`, `SetSetting`. Panic di boundary ditangkap `recoverBinding` → `MF-APP-500` + `correlation_id` + stack di log.
- **Audit**: `auth.setup`, `auth.login`, `auth.login_failed`, `auth.logout`, `auth.session_expired` (tanpa password/token).
- **UI autentikasi**: `views/SetupView.vue`, `views/LoginView.vue` (string lewat vue-i18n); `App.vue` meneruskan event `authenticated` ke store + router menuju App Shell (§8).

## 8. App Shell, Routing, Tema & i18n (sesi 04)

- **Router (`src/router/index.ts`)**: hash history (Wails menyajikan aset statis). `/setup` dan `/login` di luar shell; route aplikasi bersarang di bawah `AppShell`: `/dashboard`, `/idea`, `/architecture`, `/design-system`, `/ui-ux`, `/backend-wiring`, `/settings`; `/` → `/dashboard`; catch-all → `/`. `meta.titleKey` menentukan judul halaman di Header. `/settings` menerima `?tab=umum|ai|agent|mcp|backup|io|tentang` (nilai asing jatuh ke `umum`).
- **Guard (`src/router/guard.ts`)**: `beforeEach` memanggil `auth.refresh()` (binding `AuthStatus`) pada setiap navigasi sehingga sesi kedaluwarsa terdeteksi. Belum setup → `/setup`; belum login → `/login`; sudah login tidak boleh ke `/setup`/`/login` → `/dashboard`. Bila `AuthStatus` gagal, navigasi dihentikan dan `App.vue` menampilkan layar error + tombol Coba lagi.
- **Store**: `stores/auth.ts` (needsSetup, authenticated, username, refresh/setup/login/logout, fatalError); `stores/ui.ts` (theme, locale, activityPanelOpen, settingsTab, activityCount untuk badge Activity — diisi data nyata mulai sesi_13).
- **Tema & bahasa**: `ui.theme` (`dark|light`) dan `ui.locale` (`id|en`) dipersist ke `app_settings` lewat `GetSetting`/`SetSetting` (terproteksi auth), dimuat `AppShell.onMounted`. Perubahan langsung diterapkan (`data-theme`, `document.documentElement.lang`, locale vue-i18n); bila persist gagal pilihan dikembalikan dan `prefsError` ditampilkan.
- **i18n**: `vue-i18n` composition mode; `id.ts` default, `en.ts`; paritas key diuji Vitest. Semua string UI lewat katalog (tidak ada teks hardcode di template).
- **App Shell**: Sidebar 240px (brand, slot `project-switcher` dengan status kosong sampai sesi_05, 6 menu bernomor + ikon Boxicons, footer user + Logout), Header 48px (judul halaman, tombol Activity + badge, Settings, toggle tema, menu pengguna), `ActivityPanel` slide-over 380px (tab Task/Approval dengan empty state jujur sampai data nyata sesi_13).
- **Views**: `DashboardView`…`BackendWiringView` masih placeholder berlabel jelas (`PageHeader` + `EmptyState`, tanpa tombol mati) sampai sesi masing-masing. `SettingsView`: tab Umum (bahasa & tema) dan Tentang (`GetAppInfo`: aplikasi, versi, platform, path data/DB/log, status DB, versi schema) berfungsi; tab lain panel info tanpa kontrol palsu.

## 9. Proyek, Folder Workspace & Dashboard (sesi 05)

- **`internal/projects`**
  - CRUD: `List` (filter `active|archived|all`, exclude soft-deleted, folder aktif disertakan), `Get` (detail + folder + settings), `Create` (validasi nama/deskripsi/template; `FolderMode` `none|create|connect` dengan `FolderPath`; kegagalan folder membatalkan pembuatan proyek), `Update` (nama/deskripsi), `Duplicate` (metadata + `project_settings`, nama `"<nama> (Salinan)"`, tanpa folder), `Archive`, `Restore` (arsip maupun soft delete), `SoftDelete` (`deleted_at`), `Purge` (hard delete + wajib `confirmName` sama dengan nama proyek; seluruh anak ter-cascade via FK; file folder workspace tidak disentuh).
  - Template: 6 template bawaan (`blank`, `web-app`, `admin-dashboard`, `saas-app`, `rest-api`, `fullstack-app`) di-seed idempoten oleh `EnsureTemplates` saat startup; `Templates` (builtin dulu), `SaveTemplate` (template user `kind=user`, opsional dari metadata proyek), `DeleteTemplate` (template bawaan ditolak). Metadata `stackNote` tidak memaksa stack — disalin ke `project_settings.initial_stack` saat proyek dibuat.
  - Folder workspace: divalidasi di `paths.go` — path absolut, `..` ditolak, nama perangkat Windows dicadangkan ditolak, karakter ilegal ditolak, panjang > 260 ditolak, root drive & system dir ditolak, tidak boleh di dalam/berisi root data MyFlow. Symlink/junction di-resolve ke path final via `GetFinalPathNameByHandleW` (`realpath_windows.go`) sehingga tautan ke data dir/keluar workspace tertolak. Network drive/UNC: `ConnectFolder`/`ChangeFolder` diizinkan dengan `is_network=true` (hanya baca); `CreateFolder` di network ditolak. `CreateFolder` membuat folder + struktur minimal (`.myflow/project.json`) dan gagal bila path sudah ada. `CreateFolder`/`ConnectFolder`/`ChangeFolder` menonaktifkan baris folder aktif lama (`is_active=0`) lalu menyisipkan baris aktif baru; `DetachFolder` menonaktifkan tanpa menghapus file.
  - `ScanFolder`: walk folder aktif (tanpa mengikuti symlink/reparse point keluar workspace), exclude `.git`, `node_modules`, `dist`, `build/bin`, file > 2 MiB dilewati; hash SHA-256 + language per ekstensi; diff terhadap `file_index` → upsert added/changed, hapus removed; hasil `{files, changed, added, removed}`.
  - `DashboardSummary`: Overall Progress deterministik = jumlah bobot checklist yang tercapai — Idea lengkap 10, requirement approved ≥1 10, decision locked ≥1 10, token ≥1 & komponen ≥1 10, UI page ≥1 & semua node ber-`node_key` 20, binding backend ke node ≥1 15, AI task completed ≥1 15, repo Git & commit ada 10 (total 100). Widget lain (Active Projects, Architecture, Design System, UI/UX, Backend, AI Agent, Git, Open Issues dari `debug_logs` open, Recent Activities dari `audit_logs` proyek limit 10) dihitung dengan query ber-`project_id` (isolasi proyek).
  - Audit: `project.create`, `project.update`, `project.duplicate`, `project.archive`, `project.restore`, `project.delete`, `project.purge` (global, details memuat `project_id` & nama), `project.folder.attach`/`project.folder.detach`, `template.save`/`template.delete`.
- **Binding (`app.go`, semua `protected`)**: `ProjectsList`, `ProjectGet`, `ProjectCreate`, `ProjectUpdate`, `ProjectArchive`, `ProjectRestore`, `ProjectDelete`, `ProjectPurge`, `ProjectDuplicate`, `ProjectsTemplates`, `ProjectTemplateSave`, `ProjectTemplateDelete`, `ProjectFolderConnect`, `ProjectFolderCreate`, `ProjectFolderDetach`, `ProjectFolderScan`, `DashboardSummary`.
- **Single-instance (`main.go`, `single_instance_windows.go`)**: named mutex `Local\MyFlow.SingleInstance` via `CreateMutex`; `ERROR_ALREADY_EXISTS` → `MessageBox` singkat lalu keluar kode 0. Build non-Windows memakai stub no-op.
- **Frontend**: `stores/project.ts` menyimpan `projects`, `templates`, `activeProjectId` (persist `app_settings.ui.last_project_id`), serta aksi CRUD yang memanggil binding lalu memuat ulang daftar. `AppShell` mengisi slot `project-switcher` Sidebar dengan `ProjectSwitcher.vue` (dropdown ganti proyek, daftar arsip + pulihkan, tombol Proyek Baru & Kelola Proyek). `ProjectFormModal.vue` dipakai untuk buat/ubah proyek (nama, deskripsi, template, mode folder Buat Baru / Hubungkan Folder / Nanti Saja). `ManageProjectsModal.vue` menyediakan aksi arsip, pulihkan, ganduplikasi, ubah, dan hapus permanen dengan konfirmasi mengetik nama proyek. `DashboardView.vue` menampilkan summary nyata (loading/error/retry, empty state jujur saat belum ada proyek/aktif, checklist + widget + aktivitas). `useAutosave` (debounce default 800 ms, status `idle|saving|saved|error`, `flush()` saat unmount) disiapkan untuk form sesi_06+.

## 10. The Idea, Requirements, User Stories & Acceptance Criteria (sesi 06)

- **`internal/idea`**
  - `project_ideas` (satu baris per proyek): `GetIdea` mengembalikan draft kosong (bukan error) bila proyek belum punya idea; `SaveIdea` upsert. Semua field di-trim, maksimal 20.000 rune/field; field wajib boleh kosong saat draft autosave. `Idea.Status` dihitung: `complete` bila keempat field wajib non-kosong, selain itu `draft`.
  - `requirements`, `user_stories`, `acceptance_criteria`: CRUD terfilter `project_id`. Item baru selalu `status: draft`, `version: 1`, `source: user|ai` (default `user`) — draft AI tidak pernah otomatis approved. Edit konten menaikkan `version`. Transisi status tervalidasi `draft → approved|rejected`, `approved → superseded`, `rejected → draft`; transisi lain ditolak `MF-VAL-400`, setiap transisi sukses dicatat ke `audit_logs` (`*.status` dengan `from`/`to`).
  - Requirement: `SetRequirementStatus(projectID, id, status)`. User story & acceptance criteria: `Update` menerima konten + `status` sekaligus (status kosong/sama = dipertahankan); perubahan konten dan transisi status diaudit terpisah (`*.update`, `*.status`).
  - Relasi opsional: `user_stories.requirement_id`, `acceptance_criteria.requirement_id`/`story_id` wajib merujuk entitas proyek yang sama (`MF-VAL-400`); AC boleh berdiri sendiri, terkait requirement, story, atau keduanya. Hapus requirement → AC terkait ter-cascade, story tetap (`SET NULL`); hapus story → AC terkait ter-cascade.
  - Validasi isian: requirement `title` wajib (maks 300) + `kind` enum; user story `as_a`/`i_want`/`so_that` wajib (maks 2.000) + `priority` enum `low|medium|high|critical` (default `medium`); AC `given`/`when`/`then` wajib (maks 2.000).
  - Audit action: `requirement.create|update|status|delete`, `user_story.create|update|status|delete`, `acceptance_criterion.create|update|status|delete`. Autosave idea tidak diaudit (mencegah banjir log); label aksi ini tersedia di Dashboard Recent Activities.
  - Isolasi proyek: proyek tidak ada/soft-deleted → `MF-DB-404`; item proyek lain → `MF-DB-404`; relasi ke proyek lain → `MF-VAL-400` field terkait.
- **Binding (`app.go`, semua `protected`)**: `IdeaGet`, `IdeaSave`, `RequirementsList(projectID, status, kind)`, `RequirementsCreate`, `RequirementsUpdate`, `RequirementsSetStatus`, `RequirementsDelete`, `UserStoriesList`, `UserStoriesCreate`, `UserStoriesUpdate`, `UserStoriesDelete`, `AcceptanceCriteriaList`, `AcceptanceCriteriaCreate`, `AcceptanceCriteriaUpdate`, `AcceptanceCriteriaDelete`. Boundary binding memakai struct `services` dan helper `protectedIdea` sehingga binding lama tidak berubah dan service baru mudah ditambahkan.
- **Frontend**: `views/IdeaView.vue` berisi 4 tab (Gagasan/Requirements/User Stories/Acceptance Criteria); memuat daftar requirement/story/AC proyek aktif paralel dengan penjaga respons usang saat ganti proyek. `components/idea/IdeaForm.vue`: grid 2×2 empat textarea wajib, panel field tambahan collapsible, autosave `useAutosave` debounce 800 ms (payload membawa `projectId`), tombol Simpan eksplisit (schedule + flush), badge status `draft|complete`, peringatan field wajib kosong (tidak memblokir autosave), catatan fitur AI belum aktif ("Fitur AI tersedia setelah provider dikonfigurasi (sesi 12–14)") tanpa tombol mati. Panel Requirements/User Stories/Acceptance Criteria menyediakan CRUD via modal, badge status/sumber (dan prioritas), filter status/jenis pada Requirements, tombol transisi sesuai status, konfirmasi hapus inline, serta error + Coba lagi. Semua teks lewat i18n `id`/`en`.

## 11. Project Knowledge Engine & Arsitektur (sesi 07)

- **`internal/knowledge`**
  - `knowledge_index` + `knowledge_fts` (FTS5 external-content + trigger): `IndexEntity` upsert, `RemoveEntity` (idempoten), `RefreshEntity` (membaca ulang satu entitas dari tabel sumbernya; menghapus bila sumber sudah tidak ada), `ReindexProject` (hapus + bangun ulang 11 kategori dalam satu transaksi), `Overview` (jumlah per kategori), `Search` (FTS5 + bm25; kata pengguna dipecah pada non-huruf/angka menjadi prefix `"kata"*` digabung AND sehingga `ADR-001` → `"ADR"* AND "001"*` dan `e-commerce` → `"e"* AND "commerce"*` tetap cocok, sementara operator FTS/input aneh aman; selalu filter `project_id`), `RefreshFileIndex` (delegasi ke `projects.ScanFolder`, aturan sama sesi_05) dan `SearchFiles` (LIKE ter-escape pada `rel_path`/`language`).
  - Hook indeks: `internal/idea` dan `internal/architecture` menerima `SetIndexer(KnowledgeIndexer)` dan memanggil `RefreshEntity` setelah mutasi sukses (termasuk delete → entitas dibersihkan). Kegagalan indeks hanya dicatat ke log; data utama tetap tersimpan dan `KnowledgeReindex` dapat membangun ulang.
- **`internal/architecture`**
  - `architecture_chats`: `AppendMessage(projectID, role user|assistant|system, content, meta)` + `ListMessages(projectID, sessionID?)` (terlama dulu; `session_id` default kosong, siap untuk sesi AI 12–14). Tanpa AI, UI hanya menyimpan pesan pengguna.
  - `architecture_decisions`: kode otomatis `ADR-001` berurutan per proyek (max+1 dalam transaksi). `SetDecisionStatus` mengizinkan `draft → approved|superseded` dan `approved → locked|superseded`; `locked` menolak update, delete, supersede, dan transisi apa pun — hanya `UnlockDecision` eksplisit (`locked → approved`, `locked_at` dikosongkan, `approved_at` dipertahankan) yang tercatat audit `decision.unlock`. `UpdateDecision` non-locked menaikkan `version`. `CompareDecisions` mengembalikan diff field-wise (title, description, rationale, alternatives, status, flag `same`) untuk 2–5 keputusan proyek yang sama. Audit: `decision.create|update|approve|lock|unlock|supersede|delete`.
  - `architecture_modules` CRUD ringan (nama unik per proyek → `MF-DB-409`; `dependsOn` daftar nama modul) dan `architecture_diagrams` CRUD (`kind` mermaid|json; source disimpan; render interaktif belum tersedia).
  - `ExportArchitecture(projectID, format markdown|json)` mengembalikan `{format, filename saran arsitektur-<slug>.md|json, content}`: metadata proyek, stack (`project_settings.initial_stack`), keputusan + status (`LOCKED` dicetak uppercase tebal), modul, folder workspace + file `file_index`, schema database, endpoint API, diagram. JSON = `ExportData` dengan array `[]` (bukan null).
- **Binding (`app.go`, semua `protected`)**: `KnowledgeOverview`, `KnowledgeSearch`, `KnowledgeReindex`, `FileIndexRefresh`, `ArchitectureMessagesList`, `ArchitectureMessageAppend`, `DecisionsList/Create/Update/SetStatus/Unlock/Compare/Delete`, `ArchitectureExport`, ditambah `ArchitectureModulesList/Create/Update/Delete` dan `ArchitectureDiagramsList/Create/Update/Delete` untuk tab Modules & Diagram di UI (daftar binding sesi tidak menyebut keduanya; ditambahkan agar tab berfungsi nyata).
- **Frontend**: `views/ArchitectureView.vue` split 70/30 (kiri `ChatPanel.vue`, kanan panel tab Decisions/Modules/Diagram/Export; panel di-key per proyek). Chat merender markdown tersanitasi via `lib/markdown.ts` (`markdown-it` `html:false` + `DOMPurify.sanitize`), menyimpan pesan pengguna lewat `ArchitectureMessageAppend`, menampilkan catatan "Fitur AI aktif setelah provider dikonfigurasi (sesi 12–14)" dan selector provider/model/agent nonaktif dengan tooltip alasan. `DecisionsPanel`: filter status, CRUD modal, tombol transisi sesuai status, indikator **LOCKED** mencolok + field terkunci tanpa edit/hapus, dialog konfirmasi Buka Kunci, bandingkan 2+ keputusan (modal tabel diff field-wise). `ModulesPanel`, `DiagramPanel` (pratinjau teks source berlabel), `ExportPanel` (tombol Markdown/JSON → nama file saran + konten). Semua teks lewat i18n `id`/`en`; label Dashboard untuk 7 aksi audit decision.

## 12. Design System: Token, Komponen, Versi & Preview Sandbox (sesi 08)

- **`internal/design`**
  - **Token** (`design_tokens`): `ListTokens`, `CreateToken`, `UpdateToken`, `DeleteToken`; `category` ∈ `color|typography|spacing|radius|shadow|breakpoint|layout`; `token_key` unik per proyek (`^[a-z0-9][a-z0-9.-]*$`, maks 100); validasi nilai dasar per kategori (color hex/rgb(a)/hsl(a)/`var(--…)`, typography length/font-stack, spacing/radius 1–4 length, shadow charset aman, breakpoint length px/em/rem, layout charset aman; `var(--nama)` diizinkan untuk semua) maks 200 karakter; notes maks 1000. `EnsureDefaultTokens` men-seed 21 token bawaan (palet netral + primary, radius, spacing, tipografi, shadow, breakpoint, layout) satu kali per proyek — ditandai `project_settings.design_tokens_seeded` sehingga proyek lama bertoken kustom hanya diberi penanda dan daftar yang sengaja dikosongkan pengguna tidak di-seed ulang; dipanggil saat `ProjectCreate`, `DesignTokensList`, dan `PreviewHTML`. Audit `design.token.create|update|delete`; hook knowledge `design_token`.
  - **Komponen** (`design_components`): `ListComponents`, `CreateComponent`, `UpdateComponent`, `DeleteComponent`, `CloneBuiltin`, `ListComponentVersions`, `RestoreComponentVersion`. `component_key` ditetapkan backend `ds-<category>-<variant>-<nnn>` (variant dari input atau slug nama, 1–4 segmen, nomor urut per prefix dalam transaksi; memenuhi pola §6, maks 64) dan tidak berubah saat edit (termasuk edit kategori). `spec_json` = `{dimensions, states[], events[], accessibility}`. Create menulis versi 1; Update dengan konten identik tidak membuat versi/audit baru, selain itu `version+1` + baris `component_versions` (snapshot lengkap, note, author `user`); `RestoreComponentVersion` menyalin snapshot lama menjadi versi baru (`Dipulihkan dari versi N`) tanpa mengubah component_key; delete meng-cascade versi. Audit `design.component.create|update|delete|clone|restore`; hook knowledge `design_component`.
  - **Built-in library**: 10 definisi di Go (`builtinDefs`): Button Primary/Secondary/Danger, Input, Card, Table, Modal, Dropdown, Navigation, Form — HTML+CSS memakai CSS variable token (`var(--color-primary, fallback)`), root elemen ber-`data-mf-token`. `ListBuiltins` mengembalikan metadata katalog; `CloneBuiltin` menyalin definisi menjadi komponen proyek baru (key baru `ds-…-nnn`, version 1 + snapshot).
  - **Preview HTML** (`PreviewHTML(projectID, filterKey)`): dokumen `<!doctype html>` siap `srcdoc` berisi meta CSP (`default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'`), `:root` berisi semua token sebagai CSS variable (`--<token_key>` dengan titik → strip; nilai di-escape CSS `\3c`/`\3e`, `{}`/`;` dibuang), CSS galeri + CSS builtin/komponen (di-escape `<`/`>` agar tak menutup `<style>`), item galeri `<section data-myflow-id="<key>" data-mf-tailwind data-mf-token>` dengan nama di-escape HTML, lalu script bridge `postMessage` (`ready`, `inspect` saat klik — `preventDefault` mencegah aksi bisnis, `console.error`, `error`). `filterKey` kosong = semua komponen; selain itu hanya item dengan key tsb.
- **Binding (`app.go`, semua `protected`)**: `DesignTokensList/Create/Update/Delete`, `DesignComponentsList/Create/Update/Delete`, `DesignComponentsCloneBuiltin`, `DesignComponentVersionsList/Restore`, `DesignPreviewHtml`, plus `DesignBuiltinsList(projectID)` (katalog builtin untuk UI) dan `DesignPreviewHtmlFor(projectID, componentKey)` (filter toolbar). `ProjectCreate` men-seed token default secara best-effort.
- **Frontend**: `lib/canvasBridge.ts` (`isCanvasMessage`, `parseCanvasMessage` memverifikasi `event.source === iframe.contentWindow` + origin `"null"`, `sanitizeInspectPayload`). `components/canvas/SandboxFrame.vue`: `<iframe sandbox="allow-scripts" :srcdoc>` tanpa `allow-same-origin`, meneruskan event `ready/inspect/console/error` dan mengabaikan pesan asing/tipe tak dikenal. `views/DesignSystemView.vue` grid 3 kolom: `TokenPanel` (kiri; token per kategori, edit inline value + Simpan, tambah, hapus dengan konfirmasi), galeri `SandboxFrame` + toolbar (filter komponen via `DesignPreviewHtmlFor`, Tambah Komponen, toggle Versi), `InspectorPopup` (fixed dekat koordinat klik relatif iframe + offset, di-clamp ke viewport; Component ID, HTML Tag, CSS Class, Tailwind Class, Design Token, Dimensions, States, Events, Accessibility, Description), `ComponentEditor` (kanan; form nama/kategori/deskripsi/HTML/CSS/Tailwind/spec, catatan versi, Simpan → versi baru, mode builtin read-only + Salin ke Proyek, riwayat versi dengan Lihat snapshot & Pulihkan via dialog konfirmasi, hapus komponen). Catatan area AI "tersedia setelah provider dikonfigurasi (sesi 12–14)" tanpa tombol aktif. Semua teks i18n id/en; label Dashboard untuk 8 aksi audit `design.*`.

## 13. UI/UX Design: Halaman, Node Registry, Kanvas PREVIEW/INSPECT (sesi 09)

- **`internal/uiux`**
  - **Halaman (`ui_pages`)**: `ListPages`, `GetPage` (detail = page + nodes + states + interactions), `CreatePage`, `UpdatePage`, `DeletePage`. `CreatePage` memvalidasi nama (wajib, maks 120), route (maks 200; `^[A-Za-z0-9/_\-.{}:]*$`; unik per proyek untuk route non-kosong → `MF-DB-409` field `route`; banyak draft route kosong boleh), deskripsi, `layout_json` & `responsive_rules_json` (objek JSON kompak, default `{}`), `ux_flow_json` (daftar `{from_node, event, to_page}`; `from_node` wajib format node_key §6, `event` `^[a-z][a-z0-9_-]*$`, `to_page` route/ID; maks 100 transisi). Halaman baru mendapat starter HTML valid dengan layout dasar (CSS variable token + `main`) dan body kosong sehingga belum ada node; tersimpan sebagai `ui_versions` versi 1 (`note: Halaman dibuat`). `UpdatePage` hanya metadata (HTML hanya lewat save). `DeletePage` cascade node/state/interaksi/versi (FK).
  - **Node registry & rekonsiliasi ID (§6 — inti sesi 09)**: `SavePageVersion(projectID, pageID, html, note, opts{AllowRemoveKeys})` memakai parser HTML ringan tanpa dependensi (`htmlparse.go`): tokenizer sadar comment (termasuk komentar kosong pendek `<!-->`/`<!--->` dan `--!>`), doctype, raw-text HTML (`script` dengan state escaped/double-escaped, `style`/`textarea`/`title`/`xmp`/`iframe`/`noembed`/`noframes`, `plaintext` sampai EOF), atribut ber-quote, tag self-closing/void, konteks asing `<svg>`/`<math>` (raw-text tidak berlaku, anak dilewati), dan `<template>`/`<noscript>` dilewati; elemen non-metadata di mana pun (termasuk yang di-hoist browser dari `<head>`/setelah `</body>`) dipindai; elemen body (kecuali tag dokumen/metadata) menjadi node dengan `tag` lowercase, `classes` (dinormalkan), `tailwind_classes` (dari `data-mf-tailwind` atau heuristik token class ber `-`/`:`), `label` (teks langsung elemen, fallback `aria-label`/`placeholder`/`alt`/`title`/`name`/`value`, maks 160). Validasi seluruh atribut `data-myflow-id` di HTML (termasuk di subpohon terlewati seperti anak `<svg>`/`<template>`): format `^[a-z0-9]+(-[a-z0-9]+){1,6}$` ≤64 → `MF-VAL-NODE_ID_FORMAT`; duplikat dalam HTML → `MF-VAL-NODE_ID_DUPLICATE`; key milik halaman lain di proyek yang sama → `MF-VAL-NODE_ID_FOREIGN` (key yang sama di proyek berbeda sah karena keunikan `node_key` per proyek; semua dengan detail `nodeKeys`). Alokator key sistem juga menghindari key eksplisit di subpohon terlewati. Key lama halaman yang hilang dari HTML → `MF-VAL-NODE_ID_LOST` detail `nodeKeys` kecuali disebut `AllowRemoveKeys` (node dihapus + cascade state/interaksi/relasi). Elemen tanpa `data-myflow-id` diberi key sistem `page-<tag>-<nn>` (unik per proyek; menghindari key eksisting/eksplisit), disuntikkan ke HTML hasil simpan, dilaporkan `assignedKeys`. Node lama di-update (tag/label/classes/parent) tanpa menimpa `position_json`/`spec_json`/`created_at`; node baru `position_json={"index":n}`, `spec_json={}`. `ui_node_relationships` `parent_child` dijaga sesuai `parent_id` (edge lama ke parent berbeda dihapus). Setiap simpan menaikkan `ui_pages.version`, menulis `ui_versions` (html final + snapshot `nodes_json` berisi spec/posisi) + audit `ui.page.save`. Transaksi tunggal; HTML maks 512 KiB; note maks 300.
  - **Versi halaman**: `ListVersions` (terbaru dulu, memuat html + snapshot nodes), `RestorePageVersion(projectID, pageID, version, note)` membuat **versi baru** dari snapshot lama (riwayat tidak dihapus; semua node yang tidak ada di snapshot dihapus karena restorasi eksplisit; `spec_json`/`position_json` node dipulihkan dari snapshot; note default `Dipulihkan dari versi N`; audit `ui.page.restore` `{fromVersion, version}`). `GetPage` menghitung `lastChangedVersion` tiap node dari perubahan snapshot antar versi.
  - **State, interaksi, relasi**: `ListStates/CreateState/UpdateState/DeleteState` (`state` ∈ 9 enum §4.6, unik per node → `MF-DB-409` field `state`; `spec_json` objek JSON maks 10.000), `ListInteractions/CreateInteraction/UpdateInteraction/DeleteInteraction` (`event` `^[a-z][a-z0-9_-]*$`, `effect_type` `^[a-z][a-z0-9_]*$`, `target` maks 300, `spec_json` objek JSON), `ListNodeRelations(nodeID)` (join `ui_nodes` kedua sisi, `direction` in/out, terfilter proyek node). Semua mutasi terfilter `project_id` (node proyek lain → `MF-DB-404`) dan diaudit (`ui.state.*`, `ui.interaction.*`).
  - **Preview kanvas (`PreviewHTML(projectID, pageID, mode)`)**: mode `preview` (default)/`inspect`/`debug` (lainnya → `MF-VAL-400` field `mode`; mode `debug` dibahas di §14). Dokumen srcdoc: meta CSP ketat (`default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-src 'none'; object-src 'none'; font-src 'none'`), token proyek sebagai CSS variable `--token-key` (nilai di-escape `\3c`/`\3e`/`{}`/`;`), HTML tersimpan dibersihkan: sebelum tokenizer seluruh tag `<meta>`/`<base>` dibuang langsung dari sumber (case-insensitive, sadar kutip — menutup konteks asing `<svg>`/`<math>` dan komentar pendek), doctype ganda dibuang, serta script bridge `postMessage` (`ready/inspect/console/error/navigate`) disisipkan sebelum `</body>` nyata (bukan `</body>` di dalam `<template>`/`<noscript>`/`<svg>`/`<math>`) atau di akhir fragmen. Bridge PREVIEW: interaksi & script halaman berjalan di sandbox; klik `a[href]`/`[data-mf-navigate]` & submit form dicegah dan dikirim sebagai `navigate {target}` (skema `javascript:`/`data:`/`vbscript:` diabaikan; anchor `#bagian` dibiarkan). Bridge INSPECT: semua klik & submit di-capture dan di-`preventDefault`/`stopPropagation` (aksi halaman tidak dijalankan, termasuk pada elemen tanpa ID); bila target berada dalam `[data-myflow-id]`, kirim `inspect {id, tag, classes, tailwind, x, y}`.
  - **Hook knowledge**: `RefreshEntity` untuk `ui_page` dan `ui_node` setelah create/update/save/restore/delete (node berubah/baru + node terhapus); audit `ui.page.create|update|delete|save|restore`, `ui.state.create|update|delete`, `ui.interaction.create|update|delete`.
- **Binding (`app.go`, semua `protected` via `protectedUiUx`)**: `UiPagesList/Create/Update/Delete`, `UiPageGet`, `UiPageSave(projectID, id, html, note, allowRemoveKeys)`, `UiPageVersionsList/Restore`, `UiPagePreviewHtml(projectID, pageID, mode)`, `UiNodeStatesList/Create/Update/Delete`, `UiNodeInteractionsList/Create/Update/Delete`, `UiNodeRelations(nodeID)`. Service `uiux` di-wire di `init` + `SetIndexer(knowledgeSvc)`.
- **Frontend**: `views/UiUxView.vue` grid responsif (sidebar halaman | kanvas + editor HTML | panel tab). `components/uiux/PageSidebar.vue` (daftar halaman, pilih, tambah, ubah, hapus dengan konfirmasi) + `PageFormModal.vue` (nama, route, deskripsi, layout & responsive JSON opsional). `CanvasToolbar.vue`: toggle **PREVIEW**/**INSPECT**, penanda non-interaktif `DEBUG · sesi 10` (bukan tombol mati), breakpoint Desktop 1280/Tablet 768/Mobile 390 (mengubah lebar `data-frame-viewport` di dalam host scroll), tombol **Simpan Versi** & **Riwayat**. `SandboxFrame.vue` meneruskan event `inspect` & `navigate` (payload disanitasi `sanitizeNavigatePayload`); `UiUxView` hanya menangani `navigate` pada mode PREVIEW dengan mencocokkan target ke route/ID halaman proyek (pindah halaman bila cocok, notice bila tidak). Pemuatan detail/versi/preview halaman dipisah sehingga toggle mode di tengah pemuatan tidak membatalkan detail; state halaman lama dikosongkan dan aksi simpan dikunci sampai detail halaman aktif siap. `HtmlEditorPanel.vue`: textarea monospace + catatan versi + **Terapkan ke Kanvas**; menampilkan status tersimpan, daftar `assignedKeys`, error, dan panel `NODE_ID_LOST` dengan daftar key + tombol hapus eksplisit. `InspectorDrawer.vue` (tab Inspeksi): Node ID, tag, label, parent, children, relasi (`UiNodeRelations`), classes, tailwind, design token relevan (dicocokkan dari class/spec terhadap token proyek), state, interaksi, catatan binding backend kosong sampai sesi 11, versi terakhir berubah. `NodeDefsPanel.vue` (tab Definisi): CRUD state & interaksi node terpilih. `UxFlowPanel.vue` (tab Alur UX): editor transisi `{from_node, event, to_page}` disimpan via `UiPagesUpdate`. `VersionHistoryPanel.vue` (tab Riwayat): daftar versi, lihat HTML, pulihkan dengan dialog konfirmasi + catatan (dialog tidak dapat ditutup selama restore berjalan; respons untuk halaman yang sudah ditinggalkan diabaikan). Perubahan HTML belum diterapkan memicu dialog konfirmasi saat pindah halaman/navigasi. Semua teks i18n `id`/`en`; label Dashboard untuk 11 aksi audit `ui.*`.

## 14. Canvas DEBUG Mode & Error Mapping (sesi 10)

- **`internal/debugx`**
  - `SaveError(projectID, ErrorInput{pageId?, nodeKey?, taskId?, severity, source, message, stackTrace, metaJson})` → `debug_logs`: `severity` default `error` (`error|warning|info`), `source` default `canvas` (`canvas|backend|ai|api|test|app`), `message` wajib (maks 4.000), `stackTrace` maks 20.000, `metaJson` objek JSON kompak (maks 10.000). Validasi referensi milik proyek: `pageId` → `ui_pages`, `nodeKey` → `ui_nodes` (node_key harus ada di proyek), `taskId` → `ai_tasks`; gagal → `MF-VAL-400` field terkait. **Dedupe**: error `open` identik (project, page, node_key, message, severity, source) dengan `updated_at` dalam 1 jam terakhir digabung ke baris yang sama — `occurrences++`, `updated_at` diperbarui, stack/meta lama dipertahankan bila kiriman baru kosong. Error `resolved`/`ignored` tidak menerima dedupe (kejadian baru membuat baris baru). `node_key` kosong = error tanpa node terkait (tidak ditebak).
  - `ListErrors(projectID, ErrorFilter{status?, severity?, pageId?, nodeKey?})`: filter tervalidasi (`MF-VAL-400` field status/severity), terbaru dulu (`updated_at DESC, rowid DESC`), maks 500 baris; isolasi proyek. `SetResolution(projectID, id, status open|resolved|ignored)`: satu-satunya jalur perubahan status (eksplisit; tidak ada auto-resolve AI/proses latar). `resolved`/`ignored` mengisi `resolved_at`, `open` mengosongkannya; perubahan status dicatat audit `debug.error.status` `{from, to, nodeKey, pageId}`; ID lintas proyek → `MF-DB-404`. `DashboardSummary.OpenIssues` (sesi_05) menghitung `debug_logs` berstatus `open`.
- **Binding (`app.go`, semua `protected` via `protectedDebugx`)**: `DebugErrorsList(projectID, filter)`, `DebugErrorSave(projectID, input)`, `DebugErrorResolve(projectID, id, status)`.
- **`internal/uiux` preview DEBUG**: `UiPagePreviewHtml(projectID, pageID, "debug")` mengembalikan dokumen CSP ketat + token + HTML tersimpan dengan penanda `<!--myflow-canvas-runtime-->` sebelum konten halaman dan **tanpa** bridge PREVIEW/INSPECT; mode tak dikenal tetap `MF-VAL-400` field `mode`.
- **Frontend runtime (`lib/canvasRuntime.ts`)**: `CANVAS_RUNTIME_SCRIPT` (script inline yang disuntik `withCanvasRuntime()` ke srcdoc di posisi penanda, atau sebelum `</body>`, atau di akhir) memasang listener `error` capture, `unhandledrejection`, serta pembungkus `console.error` & `console.warn` (level `warning`). Pemetaan `node_key`: `event.target` ber-ID (`[data-myflow-id]`/`[data-myflow-node]`) → `document.activeElement` → elemen ber-ID dari interaksi DOM sinkron terakhir (click/keydown/submit, hanya selama dispatch) → `null` (jujur; stack trace disimpan/ditampilkan tanpa menebak). Mengirim `{source:'myflow-canvas', type:'runtime-error'|'console', payload:{message, stack, level, node_key, timestamp}}` dan menerima `{source:'myflow-parent', type:'highlight', node_keys}` (+ `payload.node_keys`) untuk outline `2px solid #EF4444` + `outline-offset:2px` (dipulihkan saat highlight berubah/kosong). Interaksi halaman tetap berjalan di DEBUG seperti PREVIEW (termasuk navigasi internal).
- **`lib/canvasBridge.ts` / `SandboxFrame.vue`**: tipe pesan `runtime-error` + `sanitizeRuntimeErrorPayload` (level `warn`/`warning` → `warning`, `info`, lainnya `error`; `node_key` non-string/kosong → `null`; batas panjang). `SandboxFrame` meneruskan event `runtime-error`; `console` dari runtime DEBUG (payload ber-`node_key`/`timestamp`) juga dipetakan ke `runtime-error`; prop opsional `highlightKeys` mengirim pesan highlight ke iframe saat berubah dan saat frame `ready`.
- **Composable & komponen reusable**: `composables/useCanvasErrors.ts` (`reportRuntimeError` upsert berdasarkan id + auto-pilih error terbaru, `highlightedKeys` dari error terpilih, `saveError`, `loadHistory`/`applyHistoryFilter`, `setResolution` dengan `resolvingId`/`actionError`, hook `onFixRequest` belum dihubungkan untuk sesi 14, reset error sesi saat `pageId` berubah, muat ulang history saat proyek berubah). `components/debug/CanvasDebugPanel.vue` (daftar error + badge severity/status + counter `×occurrences`, tombol Tandai Selesai/Abaikan/Buka Lagi, detail terpilih: node, metadata, stack trace monospace, catatan non-aktif "Perbaiki dengan AI… sesi 14"). `components/debug/ErrorHistoryPanel.vue` (filter status/severity via `DebugErrorsList`, memakai `CanvasDebugPanel`).
- **`views/UiUxView.vue`**: toggle tiga mode PREVIEW | INSPECT | DEBUG (penanda tunda sesi 09 dihapus). Mode DEBUG: preview dibungkus `withCanvasRuntime`, overlay daftar error sesi di bawah kanvas (error baru otomatis dipilih & menyorot node-nya), `runtime-error`/`console` hanya diproses saat mode DEBUG dan halaman siap; tab panel baru **Error** berisi Error History; mode non-DEBUG mengabaikan `runtime-error`; `navigate` tetap hanya PREVIEW. Label Dashboard untuk aksi audit `debug.error.status`.
- **Test**: Go `internal/debugx` (dedupe, validasi & referensi, filter, resolusi eksplisit + audit, isolasi) + `TestDebugBindingsFlow` (termasuk Dashboard Open Issues kembali 0 setelah resolve); FE `canvasRuntime.spec.ts` (runtime di jsdom: error/rejection/console/highlight/pemetaan node), `canvasBridge`/`SandboxFrame`, `useCanvasErrors`, `CanvasDebugPanel`, `UiUxView`; E2E `ui-debug.spec.ts` (tombol ber-ID melempar error → DEBUG → overlay & `DebugErrorSave` dengan `node_key` benar → outline `#EF4444` → dedupe ×2 → console.warn warning → Error History → resolve → Open Issues 0).
