# Panduan Pengembangan MyFlow

## Prasyarat (terverifikasi di mesin pengembangan)

| Tool | Versi terpasang | Lokasi / catatan |
|---|---|---|
| Go | 1.27.1 | PATH |
| Node / npm | v24.21.0 / 11.19.0 | PATH |
| Git | 2.55.0 | PATH |
| Wails CLI | v2.17.4 | `%USERPROFILE%\go\bin\wails.exe` — install: `go install github.com/wailsapp/wails/v2/cmd/wails@latest` |
| C compiler | MSYS2 UCRT64 gcc | `C:\msys64\ucrt64\bin` (belum di PATH global; script `verify.ps1` menambahkannya) |
| WebView2 Runtime | 159.x | terpasang di Windows |
| NSIS (`makensis`) | 3.10 (portable zip) | Opsional untuk dev; wajib untuk installer rilis (`wails build -nsis`). Pasang via `choco install nsis -y` (menambah `C:\Program Files (x86)\NSIS` ke PATH) atau ekstrak `nsis-3.10.zip` dan tambahkan folder berisi `makensis.exe` ke PATH. CI memakai `choco install nsis -y`. |

Environment `CGO_ENABLED` default `0`; kode aplikasi tidak memakai CGO (SQLite memakai `modernc.org/sqlite`).

## Perintah

```powershell
# Verifikasi lengkap (gofmt, go vet, go test, Vitest, npm build, wails build)
pwsh -File scripts/verify.ps1

# Hanya quality gate (tanpa build)
pwsh -File scripts/verify.ps1 -SkipBuild

# Development dengan hot reload (frontend + backend)
wails dev

# Build Windows → build/bin/myflow.exe
wails build

# Build rilis: exe (ldflags Version/Commit/BuildDate) + installer NSIS + SHA256SUMS
# (butuh makensis di PATH; opsional SIGN_CERT/SIGN_CERT_PASSWORD untuk code signing)
pwsh -File scripts/build-release.ps1 -Version 1.0.0

# Security gate (security test suite Go + Vitest + scan rahasia/Sandbox pada artefak build)
pwsh -File scripts/security-check.ps1

# Ukur cold start via log app.ready (3 run, target <= 5000 ms)
pwsh -File scripts/measure-startup.ps1

# Benchmark Context Compiler fixture 500 node (target <= 1 dtk)
go test ./internal/ai/context -run TestContextCompile500NodesPerformance -v
go test ./internal/ai/context -run '^$' -bench BenchmarkContextCompile500Nodes -benchtime 5x

# Test Go saja
go test ./...

# Test frontend saja
cd frontend; npm run test:unit -- --run

# Generate tipe TS dari kontrak JSON Schema AI (frontend/src/generated/contracts)
cd frontend; npm run gen:contracts

# Verifikasi kontrak TS sinkron dengan schema (dipakai verify.ps1 & CI)
cd frontend; npm run check:contracts

# E2E Playwright (perlu Chromium sekali: cd frontend; npx playwright install chromium)
npm --prefix frontend run test:e2e

# Regenerate binding Wails (frontend/wailsjs)
wails generate module

# MCP server mode stdio (tanpa GUI; token via env / --token-file / --token)
$env:MYFLOW_MCP_TOKEN = "<token MCP>"; build/bin/myflow.exe mcp --stdio --project <project-id>
```

Jika `wails` atau `gcc` tidak dikenali di shell saat ini:

```powershell
$env:Path = "$env:USERPROFILE\go\bin;C:\msys64\ucrt64\bin;$env:Path"
```

## Environment Variable

| Variable | Fungsi |
|---|---|
| `MYFLOW_DATA_DIR` | Override root data (default `%LOCALAPPDATA%\MyFlow`). Dipakai untuk dev/test agar tidak mengotori data pengguna. |

Contoh dev dengan data terpisah:

```powershell
$env:MYFLOW_DATA_DIR = "G:\uranop.id\myFlow\.devdata"
wails dev
```

## Struktur Data Saat Runtime

```text
<root>/
├── data/myflow.db        SQLite (WAL: -wal, -shm)
├── logs/myflow.log       rotasi 5 MB × 5 (myflow.log.1 … .4)
├── backups/              backup DB (sesi_18)
└── config/
    ├── session.bin       token sesi terenkripsi DPAPI (sesi_03)
    ├── mcp_tokens/       token MCP terenkripsi DPAPI per ID (sesi_17)
    └── localapi_tokens/  token Local API terenkripsi DPAPI per ID (sesi_17)
```

## Menambah Migrasi

Lihat `docs/database.md` §2. Ringkas: tambah `internal/db/migrations/NNNN_nama.sql`, jalankan `go test ./internal/db/...`, perbarui `docs/database.md`.

## Frontend (Vue)

- Struktur: `src/router/` (route + guard auth + `installNavigationTiming`), `src/stores/` (`auth`, `ui`, `project`, `ai`, `tasks`, `mcp`, `backup`, `exportImport`), `src/i18n/` (`index.ts`, `id.ts`, `en.ts`), `src/lib/` (`api`, `format`, `idea`, `markdown`, `canvasBridge`, `canvasRuntime`, `perf`), `src/composables/` (`useLogout`, `useAutosave`, `useCanvasErrors`), `src/components/layout/` (AppShell, Sidebar, Header, ActivityPanel), `src/components/common/` (PageHeader, EmptyState, ModalDialog), `src/components/project/` (ProjectSwitcher, ProjectFormModal, ManageProjectsModal), `src/components/idea/` (IdeaForm, RequirementsPanel, UserStoriesPanel, AcceptanceCriteriaPanel, StatusBadge), `src/components/architecture/` (ChatPanel, DecisionsPanel, ModulesPanel, DiagramPanel, ExportPanel), `src/components/canvas/` (SandboxFrame), `src/components/design/` (TokenPanel, InspectorPopup, ComponentEditor), `src/components/uiux/` (PageSidebar, PageFormModal, CanvasToolbar, HtmlEditorPanel, InspectorDrawer, NodeDefsPanel, UxFlowPanel, VersionHistoryPanel, types), `src/components/debug/` (CanvasDebugPanel, ErrorHistoryPanel), `src/components/backend/` (SpecDrawer, TesterPanel, ValidationRulesPanel), `src/components/settings/` (AiSettingsPanel, AgentSettingsPanel, McpSettingsPanel, BackupSettingsPanel, ImportExportPanel), `src/views/`, `src/generated/contracts/` (tipe TS hasil `npm run gen:contracts` — jangan diedit manual).
- Markdown chat arsitektur dirender lewat `src/lib/markdown.ts`: `markdown-it` (`html: false`) + `DOMPurify.sanitize`. Jangan pernah memasang `v-html` dari sumber lain tanpa sanitasi.
- Preview Design System & kanvas UI/UX memakai `components/canvas/SandboxFrame.vue`: iframe `sandbox="allow-scripts"` tanpa `allow-same-origin`, dokumen srcdoc dari backend (`DesignPreviewHtml` / `UiPagePreviewHtml`; CSP ketat + CSS variable token + bridge), dan `lib/canvasBridge.ts` untuk memvalidasi `postMessage` (`event.source === iframe.contentWindow`, origin `"null"`, tipe dikenal) serta menyaring payload `inspect`/`navigate`/`runtime-error`. Mode DEBUG: `UiPagePreviewHtml(..., 'debug')` mengembalikan penanda `<!--myflow-canvas-runtime-->` tanpa bridge; `lib/canvasRuntime.ts` (`withCanvasRuntime`) menggantinya dengan `<script>` runtime inline (error/rejection/console.error/console.warn, pemetaan `node_key`, highlight `#EF4444`) dan `postCanvasHighlight` mengirim `{source:'myflow-parent', type:'highlight', node_keys}` ke iframe.
- Router memakai hash history; guard memanggil `AuthStatus` di setiap navigasi.
- Preferensi `ui.theme` dan `ui.locale` disimpan di `app_settings` (binding `GetSetting`/`SetSetting`, wajib sesi login) dan dimuat saat AppShell dipasang.
- Test komponen/store me-mock binding dengan `vi.mock('../../wailsjs/go/main/App', ...)` (path relatif sesuai lokasi spec) dan memakai Pinia + `createMemoryHistory()` agar tidak menyentuh backend.

## Binding Wails

- Metode publik pada `*App` di `app.go` otomatis menjadi binding di `frontend/wailsjs/go/main/App.js` (generated saat `wails build` / `wails generate module`).
- Jangan edit `frontend/wailsjs` manual.
- Frontend mengimpor binding: `import { Health } from '../wailsjs/go/main/App'` (dari `src/`) dan menormalkan error via `lib/api.ts`.

## E2E Playwright

- Frontend dijalankan lewat Vite dev server (`npm run dev`, port 5173) oleh `playwright.config.ts`; binding `window.go.main.App` di-mock lewat `page.addInitScript` di `frontend/e2e/wails-mock.ts` (mock stateful: auth terautentikasi, `GetSetting`/`SetSetting`, proyek, template, `DashboardSummary` deterministik, The Idea/requirements/user stories/acceptance criteria, plus chat arsitektur, keputusan dengan aturan lock/unlock/transisi, modul, diagram, dan export dengan validasi seperti backend). State mock dipersist ke `sessionStorage` (`myflow-e2e-mock-state`) sehingga `page.reload()` tetap menemukan data yang tersimpan; tiap tes/konteks Playwright baru mulai dari state kosong.
- Sekali di mesin dev: `cd frontend; npx playwright install chromium` (±450 MiB; browser disimpan di `%LOCALAPPDATA%\ms-playwright`).
- Jalankan: `npm --prefix frontend run test:e2e` atau `cd frontend; npm run test:e2e`.
- `scripts/verify.ps1` menjalankan E2E otomatis bila folder `chromium-*` Playwright terdeteksi; bila tidak ada, tahap E2E dilewati dengan pesan.
- Skenario saat ini:
  - `e2e/project-dashboard.spec.ts`: (1) dashboard tanpa proyek → buat proyek lewat modal → proyek muncul di Project Switcher → dashboard menampilkan progress 0% & empty state jujur → Kelola Proyek; (2) dashboard dengan proyek ber-data domain mock menampilkan Overall Progress 100% (8/8 checklist) beserta seluruh widget terhitung (rumus sama dengan `internal/projects.DashboardSummary`).
  - `e2e/idea.spec.ts`: (1) buat proyek → buka The Idea → isi 4 field wajib → autosave "Tersimpan" → reload halaman → keempat field & status "Lengkap" tetap tampil (mock persisten `sessionStorage`); (2) tambah requirement → badge Draft → Setujui → Disetujui, lalu requirement kedua → Tolak → Ditolak.
  - `e2e/architecture.spec.ts`: buka Diskusi Arsitektur → kirim pesan chat (tersimpan) → tambah keputusan ADR-001 → Setujui → Kunci (badge LOCKED, edit/hapus hilang) → percobaan `DecisionsUpdate` langsung ditolak `MF-VAL-400` → dialog Buka Kunci dibatalkan → Export Markdown memuat keputusan `**LOCKED**` → reload mempertahankan chat & keputusan terkunci (edit paksa tidak pernah tersimpan).
  - `e2e/design-system.spec.ts`: buka Design System → preview sandbox merender komponen bawaan dari token (`color-primary`) → ubah token `color-primary` inline → warna tombol di iframe berubah (computed style) → klik tombol di kanvas → Inspector muncul dengan Component ID/tag/description/Design Token → salin komponen bawaan ke proyek → edit nama + catatan → versi 2 muncul di riwayat dan preview memuat komponen proyek. Mock stateful menyimpan token, komponen, versi, dan membangun srcdoc preview (CSP + bridge `postMessage`) seperti backend.
  - `e2e/ui-ux.spec.ts`: buka Desain UI/UX → buat halaman → terapkan HTML dengan 2 `data-myflow-id` (+ elemen tanpa ID yang mendapat key sistem) → PREVIEW: klik tombol menjalankan interaksi halaman di dalam iframe sandbox → INSPECT: klik tombol menampilkan Inspector (Node ID, tag, parent, relasi, classes, catatan binding) tanpa menjalankan aksi → edit HTML menghapus salah satu ID → error `MF-VAL-NODE_ID_LOST` + daftar key tampil → hapus eksplisit → simpan sukses versi 3 & key sistem baru → riwayat menampilkan versi 3/2/1 → reload mempertahankan data. Mock stateful merekonsiliasi node (format/duplikat/asing/hilang/key sistem), menyimpan versi, state/interaksi/relasi, dan membangun srcdoc kanvas (CSP + bridge PREVIEW/INSPECT + `navigate`) seperti backend.
  - `e2e/backend-wiring.spec.ts`: siapkan halaman + node via UI/UX → buka Integrasi Backend → INSPECT klik node di kanvas membuka SpecDrawer → buat endpoint `POST /api/v1/products` → tambah skema database `products` & pilih kolom (penanda locked) → isi Request/Response Schema + error handling → simpan binding → Test Endpoint (mock bridge) menampilkan status 200/body → Mock Success/Mock Error berlabel `MOCK` → kunci binding (dialog konfirmasi, input read-only) → percobaan `BackendBindingsUpdate` langsung ditolak `MF-VAL-400` terkunci → buka kunci eksplisit.
  - `e2e/ui-debug.spec.ts`: buka Desain UI/UX → buat halaman dengan tombol ber-ID yang melempar `Error` & tombol yang `console.warn` → aktifkan mode DEBUG → klik tombol error → error muncul di overlay (`node_key` = ID tombol, stack trace, metadata), node disorot outline `#EF4444` → klik lagi → dedupe jadi satu item dengan counter ×2 → klik tombol console.warn → error warning kedua dengan node berbeda & highlight berpindah → tab Error: Error History menampilkan keduanya → resolve eksplisit → filter status open kosong → dashboard Open Issues bersih. Mock stateful menyimpan `debug_logs` (dedupe open 1 jam, validasi node/halaman, resolusi eksplisit) dan membangun preview `debug` dengan penanda runtime seperti backend.
  - `e2e/ai-providers.spec.ts`: buka Settings → tab AI Providers → tambah provider OpenAI dengan API key password (nilai key tidak muncul di DOM/binding/sessionStorage) → Test Connection menampilkan hasil & latency → edit provider: input key kosong dengan placeholder "Tersimpan — isi untuk mengganti" → tambah model `gpt-4o-mini` (context budget/JSON Schema) → pilih model default proyek → tambah provider Ollama, buka daftar model remote & tambah `qwen2.5:7b` → Hapus Key dengan konfirmasi → reload mempertahankan provider/model/default → hapus model & provider dengan konfirmasi. Mock stateful menyimpan `aiProviders`/`aiModels`/`project_settings` (tanpa nilai API key, validasi mirip backend).
  - `e2e/mcp-local-api.spec.ts`: Settings → MCP & Local API: status nonaktif default + URL loopback + contoh konfigurasi klien → enable MCP dengan dialog konfirmasi (protected action) → generate token (label/scope/project) tampil sekali + salin → tutup panel sekali-tampil → token hilang dari DOM & daftar tersamar (`mfmcp_••••••••`), token asli tidak ada di mock storage → ubah scope → cabut dengan konfirmasi → disable; Local API enable + token terpisah (`mflapi_••••••••`) → reload mempertahankan status & token tersamar tanpa token asli; Settings → Agent: OpenCode Adapter flag off menampilkan "Nonaktif (default)" + alasan → toggle dengan konfirmasi → "Tersedia" v2.0.16 + persist setelah reload → toggle off. Mock stateful menyimpan `mcpEnabled/mcpPort/mcpTokens/localApiEnabled/localApiPort/localApiTokens/openCodeEnabled`.
  - `e2e/performance.spec.ts`: navigasi 6 route lewat klik sidebar (durasi router dari `window.__myflowNavTimings` + klik→heading tampil diukur `performance.now` di halaman) harus ≤ 300 ms; klik INSPECT 5 node di kanvas UI/UX (klik di iframe → field `nodeKey` Inspector berubah) median & tiap klik ≤ 100 ms. Hasil dicatat di `docs/performance.md`.
  - `e2e/backup-export.spec.ts`: (1) Backup & Restore: Backup Sekarang → daftar manual → pengaturan auto backup tersimpan setelah reload → Pulihkan: validasi read-only (Valid, Manifest backup, jumlah proyek) → konfirmasi ketik jumlah proyek (salah ditolak, benar aktif) → hasil restore (pre_restore + wajib login ulang) → Masuk Kembali ke `/login`; (2) hapus backup berkonfirmasi + validasi file eksternal (bukan manifest); (3) file backup rusak ditolak `integrity_check`; (4) Import/Export: 7 format, pilih bagian + format HTML/ZIP → path export tersimpan, import: preview isi → konfirmasi → hasil (knowledge index dibangun ulang) → proyek baru tampil di Project Switcher. Mock stateful `e2e/wails-mock.ts` menyimpan `backups` (snapshot proyek/domain/project_settings untuk restore), `backupSettings`, `sessionCleared`, dan handler export/import.

  - `e2e/ai-tasks-permissions.spec.ts`: seed task (running/queued/completed) & approval (pending/approved) → badge Header = task berjalan + approval pending → buka Activity Panel → Batalkan task running (status cancelled, tombol hilang, badge turun) → tab Approval: level L4/risiko/detail JSON, Setujui dengan konfirmasi + catatan → pending hilang, riwayat approved, badge 0 → reload data persisten → Settings → Agent & Permission: max auto level 2→3 tersimpan, tambah/hapus entri allowlist, injeksi `npm test && rm -rf /` ditolak → reload policy & allowlist tersimpan. Mock stateful menyimpan `tasks`/`approvals`/`agentPolicies`/`terminalAllowlists`.

## CI & Release (sesi 19)

- `.github/workflows/ci.yml` (windows-latest): `npm ci` + Playwright Chromium → `scripts/verify.ps1` (gofmt, contracts sync, Vitest, build FE, go vet, go test semua paket, Playwright E2E, wails build) → `scripts/security-check.ps1` (security suite + scan artefak).
- `.github/workflows/release.yml`: push tag `v*` → setup Go/Node/Wails/MinGW/NSIS → verify + security gate → opsional decode secret `SIGN_CERT_BASE64` ke `RUNNER_TEMP` (env `SIGN_CERT`) → `scripts/build-release.ps1 -Version <tag>` (exe + installer NSIS + checksum; signing `signtool` bila `SIGN_CERT` ada; installer di-package ulang via `makensis` memuat exe bertanda tangan) → `security-check.ps1 -SkipTests` memindai artefak final → upload artifact `myflow-windows-amd64` → `gh release create` dengan `myflow.exe`, `myflow-amd64-installer.exe`, `SHA256SUMS.txt`. Tidak ada secret di artefak; signing opsional sepenuhnya lewat secret/vars repository (`SIGN_CERT_BASE64`, `SIGN_CERT_PASSWORD`, `vars.SIGN_TIMESTAMP_URL`). Detail: `docs/release.md`.

## Security & Performance gate (sesi 19)

- Security test suite: `internal/security/`, `internal/agent/native/security_test.go`, `internal/gitx/security_test.go`, root `app_security_test.go` (`TestSecurity*`), FE `src/lib/security.spec.ts`; gate artefak `scripts/security-check.ps1`. Lihat `docs/security.md`.
- Platform security: `internal/agent/native/fs.go` & `internal/ai/context/gather.go` memakai `internal/fspath.ResolveReal` (junction-aware, `GetFinalPathNameByHandle`) — jangan kembali ke `filepath.EvalSymlinks` untuk pemeriksaan containment workspace.
- Binding `GetSetting`/`SetSetting` dibatasi ke preferensi UI (`ui.theme`, `ui.locale`, `ui.last_project_id`); setting internal hanya lewat service/binding domainnya masing-masing.
- Logger (`internal/logging`) menulis async (buffer + goroutine); `Close()` wajib dipanggil saat shutdown agar antrean ter-flush (sudah oleh `App.shutdown`). Test yang membaca file log harus menutup logger dulu atau membuka file dengan share `ReadWrite/Delete` (`scripts/measure-startup.ps1` `Read-SharedText`).
- Cold start: log `app.ready` ditulis `App.domReady` (Wails `OnDomReady`); `scripts/measure-startup.ps1` membaca `since_start_ms`.
- Build/versi: `internal/version.Version` default `1.0.0`, `wails.json info.productVersion` `1.0.0`, `build/windows/info.json` wajib `fixed.file_version`/`fixed.product_version` 4 bagian + string `FileVersion`/`ProductVersion` agar metadata exe terisi. `scripts/build-release.ps1` menyuntik `Commit`/`BuildDate` lewat `-ldflags`.
- WebView2: `main.go` memeriksa registry runtime (`webview2_windows.go`) dan menampilkan MessageBox berisi tautan Evergreen Bootstrapper bila tidak ada; installer NSIS juga memeriksa/memasang runtime.

OpenCode Adapter (sesi 17): binary OpenCode terpasang di mesin dev adalah **v2.0.16** (`opencode --version`); kontrak HTTP API v2 (`opencode serve --hostname 127.0.0.1 --port <n>`, Basic auth `opencode:<password dari stdout>`, endpoint `/api/session…`) diverifikasi terhadap versi ini lewat `/openapi.json` dan test integrasi `TestRealOpenCodeContract` (otomatis skip bila binary tidak ada; tidak memanggil LLM). Fitur tetap di belakang feature flag `experimental.opencode.enabled` (default false) di Settings → Agent.

Dependency sesi 12: Go `github.com/santhosh-tekuri/jsonschema/v6` (validasi output AI di `internal/ai/validator`) dan devDependency FE `json-schema-to-typescript` (generator `scripts/gen-contracts.mjs`; di-resolve lewat `createRequire(frontend/package.json)` sehingga script dapat dijalankan dari folder `frontend`).

## Catatan Verifikasi Toolchain (sesi 01, 2026-12-24)

- `wails doctor` (v2.17.4) → **SUCCESS — Your system is ready for Wails development!** WebView2 159.0.4402.78, Node 24.21.0, npm 11.19.0, NSIS tersedia (opsional, dipakai sesi_19), upx opsional tidak dipakai.
- `wails build` → `build/bin/myflow.exe` (±18.8 MB) berhasil dalam ±18–20 detik; binding dibuat ke `frontend/wailsjs/`.
- Smoke test: `MYFLOW_DATA_DIR=<folder uji> build/bin/myflow.exe` → proses hidup, WebView2 environment dibuat, log `myflow started` tertulis di `<folder uji>/logs/myflow.log`, database `<folder uji>/data/myflow.db` (+ `-wal`, `-shm`) terbentuk, folder `backups/` & `config/` dibuat; proses dihentikan dengan `taskkill` (WM_CLOSE) tanpa error.
- Versi dependency FE terkunci di `frontend/package-lock.json` (saat ini: Vue 3.5.x, Vue Router 5.x, Pinia 4.x, vue-i18n 11.x, Vite 8.x, Vitest 5.x, Tailwind CSS 4.3.x, TypeScript 6.x). Sesi berikutnya harus memakai API yang sesuai versi tersebut.
