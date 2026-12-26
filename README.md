# MyFlow

Aplikasi desktop Windows (**Wails v2 + Go + Vue 3 + TypeScript + SQLite**) untuk merancang, membangun, menguji, dan memelihara aplikasi dengan bantuan AI — sebagai *Single Source of Truth* pengembangan.

![Ikon MyFlow](build/appicon.png)

Versi: **v1.0.0** · Platform: **Windows 10/11 x64** · Bahasa UI: Indonesia (default) & English

## Fitur utama

| Menu | Kemampuan |
|---|---|
| **Dashboard** | Ringkasan proyek aktif, progress deterministik (bobot PRD §4.2), aktivitas terakhir, Open Issues, status Git/backup. |
| **01 The Idea** | Empat field gagasan utama + field tambahan, autosave, requirements, user stories, acceptance criteria (status Draft/Disetujui/Ditolak, versi). |
| **02 Diskusi Arsitektur** | Chat tersimpan (Markdown tersanitasi), decision registry `ADR-001` berurutan dengan `draft → approved → locked`, modul, diagram, export. |
| **03 Design System** | Token desain per kategori, komponen dengan key stabil, riwayat versi & pemulihan, preview sandbox ber-CSP, Inspector popup. |
| **04 Desain UI/UX** | Halaman HTML + node registry `data-myflow-id` stabil (`MF-VAL-NODE_ID_LOST`), kanvas sandbox PREVIEW/INSPECT/DEBUG dengan breakpoint, state/interaksi/alur UX, versi. |
| **05 Integrasi Backend** | Endpoint API, skema database (kolom terkunci), binding node ↔ endpoint dengan validasi JSON Schema, endpoint tester ber-allowlist, mock outcome. |
| **Settings** | Umum & tema, AI Providers (API key terenkripsi DPAPI), Agent & Permission (policy L1–L4, allowlist terminal, OpenCode feature flag), MCP & Local API (opt-in, token sekali tampil, scope, rate limit), Backup & Restore, Import/Export. |
| **AI** | Provider OpenAI-compatible / Anthropic / Ollama dengan streaming; Context Compiler ber-hash & budget; usulan AI untuk menu 2–5 (draft → setujui/tolak) dan AI Fix Workflow di DEBUG. |
| **Agent** | Native Coding Agent (planner LLM + tool `fs.*`, `terminal.exec`, `test.run`, `git.*`) yang seluruh aksinya melewati Permission Engine; approval L4 sekali pakai; Agent Console real-time; adapter OpenCode di balik feature flag. |
| **Git & Versioning** | Integrasi Git CLI (status/diff/stage/commit/branch/merge/tag/revert ber-approval), snapshot spesifikasi + diff + restore. |
| **MCP & Local API** | MCP server Streamable HTTP di `127.0.0.1` (11 tool, scope read/write, rate limit, audit) + mode stdio; Local API read-only opt-in; CLI eksternal dapat membaca project context. |
| **Import/Export & Backup** | Export JSON/Markdown/HTML/ZIP/SQL/OpenAPI/Git tanpa rahasia; import JSON/ZIP tervalidasi transaksional; backup `VACUUM INTO` + manifest + rotasi otomatis 7 + validasi read-only + restore dengan pre-restore/rollback. |
| **Convert Proyek Lama** | Clone repo Git, salin folder, atau pakai folder proyek lama → proyek MyFlow baru; scan `file_index`, deteksi stack, analisis kode oleh AI, pointer ke file sumber (`source_pointers`), dan draft The Idea / 3 dokumen Arsitektur / Design System / UI/UX / Backend. Bisa dibatalkan, diulang per langkah, dan idempoten. |


Keamanan: autentikasi lokal argon2id + sesi backend DPAPI, API key/token DPAPI, kanvas dalam `<iframe sandbox="allow-scripts">` tanpa `allow-same-origin` + CSP ketat, path workspace divalidasi (traversal, extended path, reserved device, junction/symlink escape ditolak), log teredaksi & non-blocking. Detail: [`docs/security.md`](docs/security.md).

## Prasyarat

- Windows 10 (yang masih didukung) / Windows 11 x64
- **Microsoft Edge WebView2 Runtime** — diperiksa installer NSIS (dipasang otomatis bila belum ada); aplikasi menampilkan pesan jelas + tautan unduh bila runtime tidak tersedia.
- Untuk build dari sumber: Go 1.27+, Node 24/npm 11, Wails CLI v2.17.4, C compiler (MSYS2 UCRT64 gcc), Git, NSIS (`makensis`, untuk installer). Lihat [`docs/development.md`](docs/development.md).

## Instalasi

1. Unduh `myflow-amd64-installer.exe` (dan `myflow.exe` portable) dari halaman rilis / `build/bin/`.
2. Verifikasi checksum SHA-256 dengan `SHA256SUMS.txt`:
   ```powershell
   (Get-FileHash -Algorithm SHA256 .\myflow-amd64-installer.exe).Hash.ToLower()
   Get-Content .\SHA256SUMS.txt
   ```
3. Jalankan installer, lalu buka **MyFlow** dari Start Menu/Desktop.
4. First-run: buat akun lokal (username + password minimal 8 karakter). Logout mengakhiri sesi; data tersimpan di `%LOCALAPPDATA%\MyFlow`.

Panduan pemakaian: [`docs/user-guide.md`](docs/user-guide.md).

## Build dari sumber

```powershell
# Verifikasi lengkap (gofmt, contracts sync, Vitest, build FE, go vet/test, Playwright E2E, wails build)
pwsh -File scripts/verify.ps1

# Security gate (security test suite + scan rahasia artefak build)
pwsh -File scripts/security-check.ps1

# Build rilis: exe + installer NSIS + SHA256SUMS (opsional SIGN_CERT untuk signing)
pwsh -File scripts/build-release.ps1 -Version 1.0.0

# Pengembangan dengan hot reload
wails dev

# Ukur cold start (log app.ready)
pwsh -File scripts/measure-startup.ps1
```

Build rilis membutuhkan `makensis` (NSIS, mis. `choco install nsis`) di `PATH` dan menghasilkan:

```text
build/bin/
├── myflow.exe                    aplikasi portable (metadata versi + ikon tertanam)
├── myflow-amd64-installer.exe    installer NSIS (per-machine; memeriksa/memasang WebView2)
└── SHA256SUMS.txt                checksum SHA-256 artefak
```

## Struktur repositori

```text
myFlow/
├── app.go / app_test.go       Binding Wails tipis (*App) + test integrasi
├── main.go                    Entrypoint Wails (embed frontend/dist, WebView2 check, OnDomReady)
├── mcp_cli.go                 Mode CLI `myflow.exe mcp --stdio`
├── internal/                  Logic backend (Go)
│   ├── security/              Security test suite (sesi 19)
│   ├── fspath/                Resolusi symlink/junction Windows (anti-escape)
│   ├── auth/ secure/ config/ logging/ db/ apperr/ appmeta/ audit/
│   ├── projects/ idea/ knowledge/ architecture/ design/ uiux/ debugx/ backend/
│   ├── ai/                    provider, context compiler, validator, permissions, tasks, features
│   ├── agent/                 native agent + opencode adapter
│   ├── gitx/ versioning/ backup/ exportx/ mcp/ localapi/
├── frontend/                  Vue 3 + TypeScript + Tailwind v4
│   ├── src/views/             Dashboard, Idea, Architecture, DesignSystem, UiUx, BackendWiring, Agent, Settings, Login/Setup
│   ├── src/components/        layout, idea, architecture, design, uiux, canvas, debug, backend, ai, agent, git, versioning, settings, project
│   ├── src/stores/ lib/ router/ composables/ i18n/ generated/contracts/
│   ├── src/**/*.spec.ts       Vitest unit/komponen
│   └── e2e/                   Playwright E2E (Wails bindings di-mock di boundary)
├── build/windows/             info.json (metadata Windows), icon.ico, manifest, installer NSIS
├── scripts/                   verify.ps1, security-check.ps1, build-release.ps1, measure-startup.ps1, gen-contracts.mjs
├── docs/                      PRD, arsitektur, database, keamanan, rilis, performa, panduan pengguna, development
└── .github/workflows/         ci.yml (suite lengkap) + release.yml (tag v* → rilis)
```

## Dokumentasi

- PRD (SSOT): [`docs/petunjuk3.md`](docs/petunjuk3.md)
- Arsitektur: [`docs/architecture.md`](docs/architecture.md)
- Database: [`docs/database.md`](docs/database.md)
- Keamanan (model ancaman & kontrol): [`docs/security.md`](docs/security.md)
- Rilis, signing & release gate: [`docs/release.md`](docs/release.md)
- Performa (hasil ukur + perangkat referensi): [`docs/performance.md`](docs/performance.md)
- Panduan pengguna: [`docs/user-guide.md`](docs/user-guide.md)
- Pengembangan: [`docs/development.md`](docs/development.md)
- Coding standards: [`docs/coding-standards.md`](docs/coding-standards.md)
- Peta sesi & status: [`docs/sesi/README.md`](docs/sesi/README.md), [`docs/sesi/STATUS.md`](docs/sesi/STATUS.md)
