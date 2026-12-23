# MYFLOW
## Product Requirements Document (PRD) — v1.1.0
### Production-Ready AI Application Engineering Workspace

**Dokumen:** Master Product Requirements Document  
**Versi:** 1.1.0 (menggantikan `petunjuk1.md` v0 dan `petunjuk2.md` v1.0.0)  
**Status:** Baseline Spesifikasi Final — Disetujui untuk Implementasi  
**Platform:** Windows Desktop  
**Nama Produk:** MyFlow  
**Kategori:** AI-Assisted Software Engineering Workspace  
**Dokumen terkait:** `docs/sesi/README.md`, `docs/sesi/STATUS.md`, `docs/sesi/sesi_NN_*.md`

> **Aturan dokumen:** File ini adalah satu-satunya sumber kebenaran (SSOT) untuk kebutuhan produk, arsitektur, keamanan, dan roadmap. `petunjuk1.md` dan `petunjuk2.md` sudah **tidak berlaku** dan tidak boleh menjadi acuan implementasi. Pengerjaan dilakukan per sesi sesuai `docs/sesi/`.

---

# 0. RINGKASAN REVISI v1.1.0

Perubahan dari v1.0.0 yang wajib dipatuhi:

| # | Area | Perubahan |
|---|---|---|
| 1 | Dokumen | `petunjuk1.md` (seed `tengku/password`) dan `petunjuk2.md` digantikan dokumen ini. |
| 2 | Urutan fase | Git & Versioning dikerjakan **sebelum** Coding Agent agar setiap perubahan agent punya branch, diff, dan rollback. |
| 3 | OpenCode | Native Agent lebih dulu. OpenCode Adapter berada di belakang feature flag (`experimental.opencode.enabled`, default `false`), baru diaktifkan setelah kontrak API-nya diverifikasi terhadap versi OpenCode nyata. Semua engine memakai `Task Contract` + interface `ExecutionEngine` yang sama. |
| 4 | Keamanan kanvas | Kanvas merender HTML hasil AI di dalam `iframe` `sandbox="allow-scripts"` + `srcdoc`, tanpa akses ke runtime Wails. Komunikasi hanya lewat protokol `postMessage` yang terdefinisi. HTML/Markdown hasil AI = untrusted → disanitasi. |
| 5 | Kontrak `data-myflow-id` | Ditambahkan bagian khusus (§6): format, keunikan, kepemilikan, dan aturan stabilitas saat AI meregenerasi HTML. |
| 6 | Permission | Go backend adalah satu-satunya choke point (single enforcement point). Default deny. Permission request OpenCode dipetakan ke approval MyFlow. |
| 7 | Kriptografi & data | Password `argon2id`; API key & token sesi dienkripsi Windows DPAPI. Data di `%LOCALAPPDATA%\MyFlow\`. SQLite: WAL, `busy_timeout`, `foreign_keys=ON`, driver pure-Go `modernc.org/sqlite`. Backup via `VACUUM INTO`, restore hanya setelah `PRAGMA integrity_check`. |
| 8 | AI Layer | Spesifikasi Context Compiler (hash, budget, prioritas, `omitted`, multi-pack), validator (JSON Schema satu sumber, retry maks 2x, no partial persist), structured output, target model kecil (16B), bahasa jawaban = bahasa pengguna. |
| 9 | Navigasi | 6 menu utama **+ Settings (ikon gear di header) + Panel Activity & Approval (header)**. Dashboard memakai rumus progres deterministik. |
| 10 | Task & proses | State machine task AI, antrian per proyek, pembatalan, pemulihan crash (`interrupted`), single-instance lock. |
| 11 | Error & log | Error envelope `{code, message, details, correlation_id}`, structured logging `slog` + rotasi + redaksi rahasia, panic recovery, error global frontend → `debug_logs`. |
| 12 | Kontrak tipe | JSON Schema di `internal/ai/schemas/` = sumber kebenaran output AI; tipe TS di-generate. Zod hanya untuk validasi form. |
| 13 | Skema DB | Ditambah `app_settings`, `schema_migrations`, `knowledge_index` (+ FTS5), `file_index`, `approvals`, `context_packs`, `rate_limit_events`; deletion semantics didokumentasikan (§11.4). |
| 14 | Testing | Playwright: FE dijalankan lewat Vite dev server dengan boundary (Wails bindings) di-mock; Go integration dengan SQLite asli; provider AI diuji dengan fixture/mock. |
| 15 | Lain-lain | Bahasa/i18n (ID default, EN), target model kecil 16B, unduh/update manual v1, tidak ada telemetry, FTS5 untuk knowledge search, undo via `ui_versions`, AC performa, referensi "GPT-LUNA" dihapus. |

---

# 1. PRODUCT OVERVIEW

## 1.1 Product Vision

MyFlow adalah aplikasi desktop Windows untuk membantu manusia merancang, membangun, mengembangkan, menguji, dan memelihara aplikasi perangkat lunak dengan bantuan AI. MyFlow adalah **Single Source of Truth (SSOT)** dan pusat kendali proses pengembangan aplikasi.

MyFlow mengintegrasikan: Project Management, Requirement Engineering, Software Architecture, Design System Engineering, UI/UX Engineering, Backend Engineering, AI Coding Agent, Source Code Management, Testing & Debugging, Project Knowledge Management, Versioning & Recovery, dan MCP Integration.

MyFlow bukan sekadar AI Chatbot, code editor, atau dokumentasi proyek.

## 1.2 Core Philosophy

1. **Single Source of Truth** — semua keputusan, spesifikasi, desain, struktur database, API, dan relasi antarkomponen tersimpan terstruktur. Percakapan bukan satu-satunya sumber.
2. **Visual-to-Context Mapping** — setiap elemen UI yang dapat dipilih memiliki identitas stabil `data-myflow-id` yang dipetakan ke konteks lengkap (identitas, halaman, parent/child, token, perilaku UX, event, backend binding, database mapping, status debug, riwayat).
3. **AI-Assisted Engineering** — AI menganalisis requirement, merancang arsitektur, menghasilkan UI & kode, mengubah kode, memperbaiki bug, menjalankan pengujian, menjelaskan perubahan, membuat dokumentasi.
4. **Human Control** — pengguna pemilik keputusan. AI otonom dalam batas permission; tindakan berisiko tinggi wajib disetujui.
5. **Traceability** — Requirement → Architecture → Design → UI Node → Backend Binding → Source Code → Test → Commit.
6. **Secure by Default** — konten yang dihasilkan AI atau berasal dari luar (HTML kanvas, Markdown, isi file proyek) dianggap **untrusted**. Approval, sandbox, sanitasi, dan enkripsi rahasia adalah default.
7. **Language Bridge** — MyFlow dirancang untuk pengguna yang tidak harus berbahasa Inggris; AI menjawab dan menarasikan perubahan dalam bahasa pengguna.

## 1.3 Ultimate Principle

Human defines the intent. MyFlow maintains the truth. AI understands the context. Agent executes the work. MyFlow validates the result.

---

# 2. PRODUCT SCOPE

## 2.1 Target Platform

Windows Desktop saja. Mendukung Windows 10 (versi yang masih didukung) dan Windows 11, instalasi lokal, penggunaan offline untuk fitur non-cloud, integrasi AI lokal (Ollama/16B) maupun cloud. WebView2 Runtime dicek oleh installer; aplikasi menampilkan pesan instalasi yang jelas bila tidak tersedia. Versi minimum dan matriks kompatibilitas difinalkan pada sesi hardening.

## 2.2 Target Pengguna

Web Developer, Software Developer, Software Architect, Full-stack Developer, pengguna AI Coding Agent — termasuk pengguna yang lebih nyaman berbahasa Indonesia.

## 2.3 Product Boundary

MyFlow bertanggung jawab: pengelolaan proyek, penyimpanan spesifikasi, pengelolaan desain & UI/UX, penyimpanan project knowledge, penyusunan konteks AI, pengelolaan agent, pengawasan perubahan kode, Git, testing & debugging, backup/restore, versioning, integrasi MCP & API.

AI Agent bertanggung jawab: tugas coding, membaca source code, membuat/memperbarui file, menjalankan perintah yang diizinkan, menjalankan pengujian, mengembalikan laporan pekerjaan — semuanya **lewat** Permission Engine MyFlow.

## 2.4 Non-Goals (v1)

- Aplikasi multi-user / kolaborasi server-side (single user lokal).
- Auto-update otomatis (v1: update manual lewat installer; struktur disiapkan).
- Telemetry (tidak ada telemetry by default).
- Symbol-level source code index (v1: `file_index` level file; index simbol out of scope).
- Marketplace/plugin pihak ketiga.
- Menjalankan model AI sendiri di dalam aplikasi (MyFlow memanggil provider eksternal/lokal via adapter).

---

# 3. TECHNOLOGY STACK & ARCHITECTURE

## 3.1 Locked Technology Stack

| Layer | Technology |
|---|---|
| Desktop Framework | Wails v2 (WebView2) |
| Backend | Go (module `myflow`) |
| Frontend | Vue 3 + Vue Router |
| Language | TypeScript (strict) |
| Build Tool | Vite |
| Styling | Tailwind CSS v4 (`@tailwindcss/vite`) |
| State Management | Pinia |
| Database | SQLite via `modernc.org/sqlite` (pure Go, tanpa CGO) |
| Database Access | Repository layer di Go |
| UI Icons | Boxicons v2 (paket npm `boxicons`, bukan CDN) |
| Typography | Inter (paket npm `@fontsource/inter`, di-bundle) |
| Validation | Zod (form frontend), Go validation + JSON Schema (backend/AI) |
| AI Contract | JSON Schema di `internal/ai/schemas/` = SSOT; tipe TS di-generate |
| Version Control | Git CLI (`git`) |
| AI Integration | Provider Adapter + ExecutionEngine (Native Agent; OpenCode Adapter feature-flagged) |
| MCP | MCP-compatible server/client (Streamable HTTP di 127.0.0.1 + stdio) |
| Testing | Vitest + @vue/test-utils (FE), Go testing (BE), Playwright (E2E via Vite dev server) |
| Secrets | Windows DPAPI (current user) |

Dependency dikunci dengan `go.mod`/`go.sum` dan `package-lock.json`. Toolchain referensi: Go ≥ 1.24 (mesin saat ini 1.27.1), Node ≥ 22 (mesin saat ini 24.x), npm ≥ 10, WebView2 Runtime. Bila build Wails memerlukan C compiler, gunakan MSYS2 `C:\msys64\ucrt64\bin` di PATH (terverifikasi tersedia di mesin pengembangan); tidak ada dependensi CGO di kode aplikasi.

## 3.2 Architectural Rules (wajib)

1. Vue tidak boleh mengakses SQLite secara langsung.
2. Semua akses database melalui Go backend (repository layer).
3. Semua komunikasi FE–BE melalui Wails bindings atau IPC terdefinisi.
4. AI Provider tidak boleh mengakses database secara langsung.
5. AI Agent dan engine apa pun tidak boleh melewati Permission Engine.
6. Perubahan data penting dicatat di audit log.
7. Business logic tidak di Vue component.
8. Semua operasi file system melalui service yang memvalidasi path & permission.
9. Setiap modul punya batas tanggung jawab jelas.
10. Tidak ada business logic penting yang hanya ada di frontend.
11. **Permission Engine berada di Go dan merupakan single enforcement point. Default deny.**
12. **Konten untrusted (HTML kanvas, Markdown AI, isi file proyek, respons MCP) tidak pernah dieksekusi dengan hak penuh.** Kanvas wajib di dalam iframe sandbox; Markdown/HTML disanitasi sebelum dirender.
13. **Rahasia (API key, password, token sesi, token MCP) tidak pernah dikirim ke renderer, tidak pernah ditulis ke log, dan tidak pernah ikut backup.** Renderer hanya menerima status (`has_key: true`).
14. Aplikasi hanya berjalan satu instance (single-instance lock); SQLite satu penulis.
15. Semua output terstruktur dari AI divalidasi terhadap JSON Schema sebelum dipersist.
16. Semua error lintas batas Go→Vue memakai error envelope standar (`§14.4`).

## 3.3 Struktur Repository

```text
myFlow/
├── CLAUDE.md                      # instruksi untuk agent sesi
├── wails.json
├── main.go                        # entry point Wails (embed frontend/dist)
├── app.go                         # App struct, bindings tipis
├── go.mod / go.sum
├── build/                         # aset build Wails (ikon, manifest Windows)
├── docs/
│   ├── petunjuk3.md               # PRD ini
│   ├── architecture.md
│   ├── coding-standards.md
│   ├── database.md
│   ├── development.md
│   └── sesi/                      # sesi_01_*.md … sesi_19_*.md, README.md, STATUS.md
├── internal/
│   ├── apperr/                    # error envelope & kode error
│   ├── config/                    # lokasi data %LOCALAPPDATA%\MyFlow, env override
│   ├── logging/                   # slog, rotasi, redaksi
│   ├── version/                   # versi aplikasi & build info
│   ├── secure/                    # DPAPI secret store
│   ├── db/                        # open, pragmas, migrasi (+ migrations/*.sql), repos
│   ├── auth/                      # setup, login, sesi, argon2id, rate limit
│   ├── appmeta/                   # app_settings, info aplikasi
│   ├── projects/                  # multi-project, templates, folder workspace
│   ├── idea/                      # the idea & requirements
│   ├── knowledge/                 # project knowledge, FTS5, file_index
│   ├── architecture/              # chats, decisions registry
│   ├── design/                    # design tokens, komponen, versi
│   ├── uiux/                      # pages, nodes, states, flows, versi
│   ├── backend/                   # api endpoints, bindings, tester
│   ├── ai/                        # providers, context compiler, validator, tasks, permissions, schemas
│   ├── agent/                     # ExecutionEngine, native agent, opencode adapter
│   ├── gitx/                      # integrasi Git CLI
│   ├── backup/                    # backup & restore
│   ├── exportx/                   # import/export
│   ├── mcp/                       # MCP server tools & auth
│   ├── localapi/                  # HTTP API lokal (opt-in)
│   └── debugx/                    # debug logs, crash capture
├── scripts/                       # verify.ps1, gen-contracts.mjs, dll.
├── .github/workflows/ci.yml
└── frontend/
    ├── package.json, package-lock.json, vite.config.ts, tsconfig.json, index.html
    ├── wailsjs/                   # generated oleh Wails (jangan diedit manual)
    └── src/
        ├── main.ts, App.vue, style.css
        ├── router/, stores/, lib/, i18n/
        ├── components/ (layout/, ui/, canvas/, inspector/)
        ├── views/ (Login, Setup, Dashboard, Idea, Architecture, DesignSystem, UiUx, BackendWiring, Settings)
        ├── generated/             # tipe TS hasil generate kontrak
        └── __tests__/ atau *.spec.ts
```

## 3.4 Data & Direktori

- Root data: `%LOCALAPPDATA%\MyFlow\` (override env `MYFLOW_DATA_DIR` untuk dev/test).
  - `data\myflow.db` (+ `-wal`, `-shm`)
  - `backups\` (file `myflow-YYYYMMDD-HHMMSS.db` + `manifest.json`)
  - `logs\myflow.log` (rotasi 5 MB × 5 file)
  - `config\session.bin` (token sesi terenkripsi DPAPI)
- Folder proyek pengguna adalah folder terpisah yang dipilih/dibuat pengguna (workspace). MyFlow tidak menyimpan database di dalam workspace proyek.

## 3.5 Error Envelope & Binding

Semua binding Wails mengembalikan `(T, error)`. Error berupa `*apperr.Error` dengan `Error()` = JSON envelope:

```json
{"code":"MF-AUTH-401","message":"Username atau password salah","details":{},"correlation_id":"..."}
```

Frontend `lib/api.ts` mem-parse error menjadi `ApiError { code, message, details, correlationId }`; error non-JSON dibungkus `MF-APP-500`. Kode error memakai prefiks domain: `MF-AUTH-*`, `MF-VAL-*`, `MF-DB-*`, `MF-FS-*`, `MF-AI-*`, `MF-PERM-*`, `MF-GIT-*`, `MF-MCP-*`, `MF-BKP-*`, `MF-APP-*`.

---

# 4. APPLICATION INFORMATION ARCHITECTURE

## 4.1 Main Navigation & Header

Sidebar (240px) berisi enam menu utama:

01 Dashboard `/dashboard`  
02 The Idea `/idea`  
03 Architecture Discussion `/architecture`  
04 Design System `/design-system`  
05 UI/UX Design `/ui-ux`  
06 Backend Wiring `/backend-wiring`

Header (48px) berisi: **Project Switcher** (pilih/ganti proyek aktif), **Panel Activity & Approval** (ikon aktivitas + badge jumlah task berjalan / menunggu approval), **Settings** (ikon gear → `/settings`), toggle tema (dark default / light), menu pengguna (logout).

Rute non-menu: `/setup` (first-run), `/login`, `/settings` (tab: Umum/Bahasa, AI Providers & Models, Agent & Permission, MCP & Local API, Backup & Restore, Import/Export, Tentang).

## 4.2 Menu 01 — Dashboard

Fungsi: ringkasan proyek aktif, status pengembangan, progres, aktivitas terakhir, status AI, status Git, error aktif, task AI berjalan/menunggu approval.

Widget: Active Projects, Overall Progress, Architecture Status, Design System Status, UI/UX Status, Backend Status, AI Agent Status, Git Status, Recent Activities, Open Issues.

**Overall Progress deterministik** (anti data palsu): rata-rata berbobot dari checklist nyata proyek — Idea lengkap (4 field terisi) 10%, Requirements resmi ≥1 10%, Architecture decision locked ≥1 10%, Design tokens ≥1 & komponen ≥1 10%, UI pages ≥1 & semua node ber-ID 20%, Backend bindings ≥1 terhubung ke node 15%, AI task completed ≥1 15%, Git repo terdeteksi & commit ada 10%. Setiap widget menampilkan data aktual atau empty state jujur.

## 4.3 Menu 02 — The Idea

Tujuan: mengubah gagasan menjadi requirement terstruktur.

Field wajib: `what_to_build`, `problem`, `solution`, `expected_outcome` (TEXT).

Tambahan: project description, target users, business objectives, functional requirements, non-functional requirements, scope, out of scope, constraints, assumptions, risks.

Fitur AI: Analyze Idea, Refine Requirement, Detect Missing Requirements, Generate User Stories, Generate Acceptance Criteria, Generate Requirement Document.

Aturan:
- Autosave debounce 800ms + tombol Simpan (sesi_06).
- Semua hasil AI masuk sebagai **draft/pending** dan menunggu persetujuan pengguna sebelum menjadi requirement resmi (status `draft → approved → rejected/superseded`).

## 4.4 Menu 03 — Architecture Discussion

Layout split 70/30. Kiri: chat AI (markdown tersanitasi, code blocks, diagram, riwayat pesan, prompt input, selector provider/model/agent). Kanan: Locked Decisions, Technology Stack, Folder Structure, Database Schema, API Architecture, Security Architecture, Module Architecture, Constraints.

Fitur: Create/Approve/Lock/Unlock Decision, Compare Decisions, Export Architecture (Markdown/JSON), Generate Architecture Diagram.

Aturan: keputusan locked tidak boleh diubah AI tanpa persetujuan (unlock = protected action, tercatat di audit log). Setiap decision: Decision ID, Title, Description, Rationale, Alternatives, Status (`draft|approved|locked|superseded`), Created At, Approved At, Version.

## 4.5 Menu 04 — Design System

Token & komponen proyek: Color Palette, Typography, Spacing, Border Radius, Shadows, Breakpoints, Layout, Buttons, Inputs, Cards, Tables, Modals, Dropdowns, Navigation, Form Components.

Mekanisme: pilih komponen → Inspector Popup (ID, tag, CSS/Tailwind class, token, dimensions, states, events, accessibility, description) → ubah token / instruksi AI → usulan perubahan (divalidasi) → approve → preview render ulang → versi baru tersimpan.

ID komponen stabil, contoh `ds-button-primary-001`. AI merevisi token/komponen; AI tidak mengubah ID yang ada (lihat §6).

## 4.6 Menu 05 — UI/UX Design

Page management, component library, interactive canvas, AI HTML/CSS generation, drag & drop komponen, preview, inspect, debug, responsive preview, UX flow mapping.

Setiap halaman: Page ID, Page Name, Route, Description, Components, Layout, UX Flow, Responsive Rules, UI Version. Node UI: `node_id` (lihat §6), tag, kelas, parent/child (`ui_node_relationships`), posisi, spec, state/interaksi, binding.

Canvas mode:
- **PREVIEW** — interaksi seperti aplikasi asli; navigasi internal; form diuji dengan mock data; tidak boleh mengakses data produksi tanpa konfigurasi eksplisit.
- **INSPECT** — klik memilih node, Inspector tampil, tidak menjalankan aksi bisnis, menampilkan relasi antar-node.
- **DEBUG** — menangkap error, console log, overlay error, relasi error↔node, stack trace, error history.

Semua mode berjalan di dalam **iframe sandbox** (aturan §7.3). Setiap komponen interaktif dapat mendefinisikan state: default, hover, focus, active, disabled, loading, empty, success, error. Perubahan halaman tersimpan di `ui_versions`; undo/pulihkan = restore versi sebelumnya.

## 4.7 Menu 06 — Backend Wiring

Fitur: API endpoint mapping, HTTP method, database mapping, request payload, response schema, validation, authentication, authorization, error mapping, endpoint testing, mock response.

Contoh: Node `btn-save-product-01`, `POST /api/v1/products`, tabel `products`, payload `{name, price, stock}`, validasi name required string; price required numeric min 0; stock required integer min 0.

Setiap binding: Binding ID, Node ID, Endpoint ID, Method, Route, Request Schema, Response Schema, Database Mapping, Validation Rules, Error Handling, Authentication Rules, Status (`draft|locked`). AI tidak boleh mengganti Node ID, route locked, atau nama kolom locked tanpa persetujuan. Endpoint Tester hanya boleh menembak target yang diizinkan (localhost allowlist yang diatur pengguna) dan tercatat di audit log.

## 4.8 Settings & Activity/Approval

- **Settings**: bahasa UI (ID default / EN), AI providers & models (API key via DPAPI, connection test), agent default & engine (Native; OpenCode hanya muncul bila feature flag aktif), allowlist perintah terminal, MCP server & Local API (toggle, port, token), backup/restore, import/export, retensi log, tentang aplikasi/versi.
- **Activity & Approval Panel** (header): daftar task AI (status, progress, waktu), tombol cancel, daftar approval yang menunggu (aksi + detail + context + risiko) dengan tombol Setujui/Tolak, riwayat eksekusi terakhir.

---

# 5. CORE ENGINE ARCHITECTURE

## 5.1 Project Knowledge Engine

Kategori: Requirements, Architecture, Decisions, Design Tokens, UI Specifications, Backend Specifications, Source Code Index, Coding Conventions, Task History, Test Results, Known Issues.

Semua informasi: Project ID, Entity ID, Version, Source, Status, Updated At. Knowledge di-index ke `knowledge_index` + FTS5 (`knowledge_fts`) untuk pencarian/retrieval. `file_index` menyimpan path, hash, size, mtime, language file workspace (di-refresh on-demand; symbol index out of scope v1).

## 5.2 AI Context Compiler

Komponen terpenting. Mengumpulkan data dari DB + workspace + Git dan menyusun konteks yang dapat dipahami AI.

Input: Project, Current Module, Selected Node, User Instruction, Architecture Decisions (termasuk status locked), Design Tokens, UI Specifications, Backend Bindings, Source Code Context, Git Status, Relevant History, Validation/Error context.

Output: **Strict JSON** tervalidasi (JSON Schema `context.schema.json`):

```json
{
  "context_version": "1.0",
  "context_hash": "sha256:hex...",
  "language": "id",
  "project": {"id": "uuid", "name": "Example Project", "progress": {"overall": 42}},
  "task": {"id": "uuid", "type": "modify_ui", "instruction": "Perbaiki tombol utama"},
  "selection": {"node_id": "btn-save-001", "page_id": "product-form"},
  "architecture": {"locked": true, "decisions": []},
  "design_system": {"tokens": []},
  "ui_specifications": [],
  "backend_bindings": [],
  "source_context": {"files": [{"path": "...", "sha256": "...", "content": "..."}], "git_status": "clean"},
  "constraints": [],
  "acceptance_criteria": [],
  "unknowns": [],
  "budget": {"max_tokens": 16000, "used_tokens": 8123, "packs": 1, "omitted": [{"section": "history", "reason": "budget"}]}
}
```

Aturan:
1. JSON wajib valid terhadap schema.
2. Tidak boleh memasukkan data proyek lain (setiap query difilter `project_id`).
3. Keputusan locked harus ditandai `locked: true` dan masuk prioritas tertinggi.
4. Informasi tidak tersedia ditulis eksplisit di `unknowns` (bukan dikarang).
5. Compiler tidak mengarang informasi; semua nilai berasal dari DB/workspace/Git.
6. `context_hash` = SHA-256 atas canonical JSON (RFC 8785/JCS) tanpa field `context_hash`; disimpan di `ai_tasks.context_hash` bersama `context_json` untuk reproduksibilitas.
7. Budget token default **16.000** (cocok untuk model 16B lokal), dapat dikonfigurasi per model di `ai_models.context_budget`. Estimasi token: heuristik `ceil(chars/4)` kecuali provider memberi tokenizer.
8. **Prioritas**: P0 locked decisions + constraints + acceptance criteria + validation rules; P1 instruction + selected node + bindings terkait; P2 token yang dipakai node + UI spec + relasi node; P3 source file terkait; P4 history/ringkasan lain. Item P0/P1 tidak boleh dibuang diam-diam — bila P0/P1 melebihi budget, compiler mengembalikan error `MF-AI-CTX_BUDGET` meminta pengguna mempersempit task.
9. Bila seluruh konteks tidak muat: buat **beberapa context pack** (`pack-1..n`) berdasarkan relevansi (node terkait → halaman → modul → project), masing-masing tervalidasi & ber-hash; task mencatat pack yang dikirim.
10. Field `language` = bahasa pengguna (default `id`); prompt sistem mewajibkan penjelasan dalam bahasa tersebut.
11. Data minimization: hanya file/entitas terkait task; tidak mengirim seluruh source code. Sebelum mengirim ke provider cloud, UI menampilkan ringkasan section & ukuran yang akan dikirim (bisa dilihat pengguna).
12. Context compilation berjalan asynchronous; UI tidak terblokir.

## 5.3 AI Response Validator

Setiap output AI yang dimaksudkan sebagai data terstruktur divalidasi terhadap JSON Schema (`internal/ai/schemas/`) + aturan referensial:
- JSON Schema, required fields, tipe data, enum.
- Entity references ada di DB proyek yang sama.
- Locked decision constraints tidak dilanggar.
- Node ID consistency (lihat §6): tidak boleh mengganti/menghapus ID node yang tidak diminta; ID baru harus format valid & unik.
- Database mapping consistency (nama tabel/kolom locked).

Jika gagal: tandai output invalid (tetap tampil ke pengguna sebagai `invalid`), jangan simpan sebagai keputusan resmi, kirim pesan error perbaikan ke AI, retry **maksimal 2×**. Bila tetap gagal, tampilkan ke pengguna untuk pemeriksaan manual. Output streaming tidak pernah dipersist sebagian ke data resmi; hanya setelah final JSON lolos validasi.

## 5.4 AI Provider Adapter

Provider target: OpenAI, Anthropic, DeepSeek, OpenRouter, Ollama, serta provider OpenAI-compatible melalui adapter. Fitur: konfigurasi provider, API key management (DPAPI), model selection (termasuk `context_budget`, `supports_json_schema`), connection test, timeout, retry (backoff eksponensial untuk error transient 429/5xx), streaming, token usage, cost tracking bila tersedia, health status.

- API key disimpan terenkripsi DPAPI di `ai_providers.api_key_enc`; tidak pernah dikirim ke renderer/log; UI hanya menerima `has_key`.
- Structured output: gunakan JSON Schema/JSON mode bila provider mendukung (OpenAI `response_format` json_schema, Ollama `format: <schema>`, Anthropic tool/JSON, dsb); bila tidak, fallback prompt + validator.
- Base URL dapat dikonfigurasi per provider (untuk mock server di test dan endpoint compatible).

## 5.5 AI Coding Agent Engine

### Kontrak Bersama

Semua execution engine mengimplementasikan interface Go `agent.ExecutionEngine`:

```go
type ExecutionEngine interface {
    ID() string                       // "native" | "opencode"
    Capabilities() Capabilities       // streaming, toolEvents, fileChanges, ...
    StartTask(ctx context.Context, req TaskRequest) (*TaskHandle, error)
    CancelTask(ctx context.Context, taskID string) error
    Approve(ctx context.Context, taskID, approvalID string, decision Decision) error
}
```

`TaskRequest` memuat: task ID, project, workspace path, permission level, context JSON + hash, instruction, allowlist, callbacks event (`task.status`, `task.log`, `tool.activity`, `file.change`, `approval.request`, `usage`). Semua file/terminal action dari engine **wajib** melalui `PermissionEngine` (di-inject ke engine, bukan opsional).

### Mode B — Native Agent (default, selalu tersedia)

Task Planner, Context Injection, File Reader, Code Analyzer, Code Generator, File Modifier, Terminal Executor, Test Runner, Git Integration, Permission Manager. Tool: `fs.read`, `fs.write`, `fs.delete`, `terminal.exec`, `test.run`, `git.status/diff/commit` (lewat service). Setiap tool call dicek permission level dulu.

### Mode A — OpenCode Adapter (feature flag)

`experimental.opencode.enabled` default `false`. Adapter memakai SDK/interface resmi OpenCode yang diverifikasi saat implementasi; jangan mengasumsikan API. Bila tidak terverifikasi/tersedia, adapter melaporkan `unavailable` secara jujur (tidak ada simulasi). Permission request OpenCode dipetakan ke approval MyFlow; yang tidak terpetakan = deny. Model/provider dipilih terpisah sesuai dukungan engine.

---

# 6. VISUAL-TO-CONTEXT CONTRACT (`data-myflow-id`)

1. **Format node UI**: `^[a-z0-9]+(-[a-z0-9]+){1,6}$`, maks 64 karakter, disarankan `<page-slug>-<type>-<slug>-<nn>` (contoh `product-form-btn-save-01`). Komponen design system: `ds-<type>-<variant>-<nnn>` (contoh `ds-button-primary-001`).
2. **Keunikan**: unik dalam satu proyek. Duplikat ditolak validator.
3. **Kepemilikan**: ID ditetapkan MyFlow saat node dibuat/diimpor, atau diusulkan AI saat generate lalu **direkonsiliasi sistem**. AI tidak bebas mengganti ID.
4. **Stabilitas saat AI meregenerasi HTML**:
   - Node yang secara semantik tetap (tag/role/label/posisi sama) **wajib** mempertahankan ID lama.
   - Node baru tanpa ID diberi ID oleh sistem setelah diff (bukan oleh AI).
   - AI tidak boleh menghapus ID node yang tidak diminta dihapus; validator membandingkan set ID lama vs baru: ID hilang tanpa perintah eksplisit → output invalid (minta perbaikan). ID asing/duplikat/format salah → invalid.
   - Semua relasi (binding, state, interaksi, debug log, riwayat) merujuk ke `ui_nodes.id` (UUID internal) dan `node_key` (ID stabil di atas).
5. **Implementasi**: node tersimpan di `ui_nodes` (`id`, `project_id`, `page_id`, `node_key`, `tag`, `label`, `parent_id`, `classes`, `spec_json`, ...). Render kanvas menyuntikkan `data-myflow-id="<node_key>"`. Klik di mode INSPECT mengirim `node_key` ke backend → backend mengembalikan konteks node lengkap.

---

# 7. AGENT PERMISSION & SAFETY

## 7.1 Permission Levels

- **LEVEL 1 — READ**: membaca file, menganalisis struktur, membaca dokumentasi, git status.
- **LEVEL 2 — WRITE**: membuat/mengedit file, dokumentasi, komponen.
- **LEVEL 3 — EXECUTE**: test, build, lint, perintah dalam allowlist.
- **LEVEL 4 — PROTECTED ACTION** (wajib approval pengguna): hapus file/folder, ubah schema database yang sudah dipakai, ubah konfigurasi deployment, migrasi destruktif, ubah keputusan locked, ubah Git history, perintah berisiko, akses resource di luar workspace, unlock decision, restore backup, aktifkan MCP/Local API.

## 7.2 Enforcement

- `PermissionEngine` (Go) adalah satu-satunya penentu izin; semua tool/engine memanggilnya sebelum bertindak. Default deny.
- Approval record: `approvals(id, project_id, task_id, action_type, action_hash, payload_json, status, requested_at, decided_at, expires_at)`. `action_hash` = hash kanonik aksi yang disetujui; approval hanya berlaku untuk aksi yang identik dan belum kedaluwarsa (default 15 menit).
- Setiap task mencatat: Task ID, Agent ID, Project ID, Permission Level, Input Context Hash, Execution Status, Changed Files, Command History, Test Results, Approval Records, Final Summary.
- Allowlist perintah terminal disimpan di Settings (per proyek/global), dicocokkan exact/prefix yang aman; tanpa allowlist → LEVEL 3 selalu minta approval.
- Rollback Git tidak dianggap membatalkan efek command eksternal; gunakan isolasi workspace + backup.

## 7.3 Sandbox Kanvas & Konten Untrusted

- Kanvas UI/UX & Design System dirender dalam `<iframe sandbox="allow-scripts" srcdoc="...">` (tanpa `allow-same-origin`, tanpa akses ke parent/Wails runtime). CSP di dalam frame membatasi script/network hanya ke sumber yang diperlukan.
- Protokol `postMessage`: pesan `{source:"myflow-canvas", type:"ready"|"inspect"|"console"|"error"|"navigate"|"resize", payload}`; parent memverifikasi `event.source === iframe.contentWindow` dan origin `null` (srcdoc). Pesan tidak dikenal diabaikan.
- Di mode DEBUG, error `window.onerror`, `unhandledrejection`, `console.error` dikirim lewat bridge → `debug_logs` dengan `node_key` hasil resolusi dari stack/DOM.
- Markdown hasil AI di chat: dirender tanpa raw HTML (DOMPurify/`markdown-it` html:false + sanitasi link). Link eksternal membuka browser sistem, tidak di dalam WebView.
- Isi file proyek, dokumen, dan respons MCP adalah **data**, tidak pernah diinterpretasikan sebagai instruksi sistem; prompt memisahkan `<untrusted_data>` dan instruksi.
- Kanvas PREVIEW hanya memakai mock data; tidak ada panggilan jaringan nyata ke backend produksi tanpa konfigurasi eksplisit.

## 7.4 Task State Machine & Concurrency

- Status: `queued → running → waiting_approval → running → completed | failed | cancelled`; `interrupted` untuk task yang aktif saat aplikasi crash/exit.
- Maksimal satu task `running` per proyek; task lain `queued`. Cancel menghentikan proses & tool berikutnya.
- Saat startup: task `running`/`waiting_approval` dari sesi sebelumnya ditandai `interrupted` + event tercatat.
- Single-instance lock (named mutex Windows) mencegah dua proses menulis DB.

## 7.5 Workspace Path Validation

- Semua path di-resolve absolut, lalu symlink di-resolve (`EvalSymlinks`); hasil harus berada di dalam root workspace (perbandingan case-insensitive di Windows).
- Tolak path traversal (`..`), perangkat Windows reserved (`CON`, `NUL`, ...), long path di luar dukungan, dan akses ke `.git` secara destruktif.
- Network drive/UNC: ditolak untuk operasi agent tulis/execute; folder proyek pada network drive diperbolehkan hanya untuk baca dengan peringatan eksplisit.

---

# 8. PROJECT MANAGEMENT

## 8.1 Multi-Project

Buat, hapus (soft delete), arsipkan, pulihkan, gandakan, impor, ekspor, ubah metadata, hubungkan folder lokal. Setiap proyek punya workspace dan knowledge base sendiri.

## 8.2 Project Templates

Blank, Web Application, Admin Dashboard, SaaS Application, REST API, Full-stack Application. Template dapat dibuat/disimpan pengguna. Template tidak memaksakan stack tanpa persetujuan.

## 8.3 Project Folder

- **Create New Project**: MyFlow membuat struktur folder kerja.
- **Connect Existing Project**: pengguna memilih folder yang ada.
- Aturan: validasi path (§7.5), proteksi perubahan pengguna yang belum di-commit, deteksi perubahan eksternal (hash file), pengguna dapat mengganti/melepas folder.

---

# 9. GIT INTEGRATION & VERSIONING

Git adalah fitur inti dan **dikerjakan sebelum Coding Agent**.

Fitur wajib: init repo, status, branch management, commit history, diff viewer, staging, commit, checkout, branch creation, merge, revert, tag, conflict detection. Dikerjakan lewat Git CLI (`git -C <workspace>`), output di-parse; tidak menulis `.git` secara langsung.

## 9.1 AI Workflow

1. Pengguna membuat task → 2. MyFlow cek working tree → 3. buat branch `myflow/task-{task-id}` (bila repo ada; bila belum, tawarkan init) → 4. AI mengubah → 5. tampilkan diff → 6. testing → 7. review pengguna → 8. approve commit → 9. commit.

## 9.2 Protection

Jangan menghapus perubahan pengguna, jangan force push otomatis, jangan ganti commit pengguna tanpa persetujuan, jangan hapus branch aktif otomatis, jangan destructive reset tanpa persetujuan.

## 9.3 MyFlow Versioning

Berbeda dari Git. Mengelola: Project Specifications, Architecture Decisions, Design Tokens, UI/UX Specifications, Backend Bindings, Project Knowledge. Fitur: snapshot, version diff, restore, rollback, version notes, author, timestamp. Snapshot = salinan JSON entitas spesifikasi pada titik waktu (`project_snapshots` + `version_changes`) + versi halaman (`ui_versions`) & komponen (`component_versions`).

---

# 10. MCP & API INTEGRATION

## 10.1 MyFlow MCP Server

External AI agent dapat mengakses project knowledge lewat kontrak resmi. Transport: **Streamable HTTP di `127.0.0.1`** (port default 34115, dapat dikonfigurasi) + token bearer; opsional mode **stdio** (`myflow.exe mcp --stdio --project <id>`). **Nonaktif by default**; diaktifkan di Settings (protected action). Semua tool punya input/output JSON Schema terdokumentasi.

Tools:
- Baca (scope `read`): `myflow.get_project`, `myflow.get_requirements`, `myflow.get_architecture`, `myflow.get_design_tokens`, `myflow.get_ui_spec`, `myflow.get_selected_node`, `myflow.get_backend_bindings`, `myflow.get_project_context`, `myflow.get_task`.
- Tulis (scope `write`, butuh izin MCP terpisah): `myflow.update_task_status`, `myflow.submit_change_report`.

Ketentuan: permission read/write terpisah (`mcp_permissions`), project scope per token, rate limit per token, request validation, audit logging setiap panggilan, penolakan origin asing (tanpa CORS wildcard), shutdown cleanup.

## 10.2 OpenCode Integration

Dua arah: MyFlow → OpenCode (adapter `ExecutionEngine`) dan OpenCode → MyFlow (via MCP tools di atas). Adapter berada di belakang feature flag dan diverifikasi terhadap versi OpenCode yang didukung saat implementasi; bila API tidak dapat diverifikasi, fitur ditandai unavailable.

## 10.3 External Local API

API lokal (`127.0.0.1` saja) hanya aktif atas kebutuhan dan diaktifkan eksplisit: token authentication, permission scope, request validation, rate limiting, audit logging, shutdown cleanup. Jangan membuka API ke jaringan publik secara default. Jangan ada CORS wildcard.

---

# 11. DATA ARCHITECTURE

## 11.1 Prinsip

SQLite, `PRAGMA foreign_keys=ON`, `journal_mode=WAL`, `busy_timeout=5000`, migrasi bernomor (`internal/db/migrations/NNNN_*.sql`) yang di-embed dan dijalankan dalam transaksi, `schema_migrations(version, name, applied_at)`. UUID (v4) sebagai identitas entity. Timestamp UTC ISO 8601 (`2026-01-02T15:04:05Z`). Soft delete untuk proyek; cascade untuk entitas anak proyek. Setiap tabel anak memiliki `project_id` + FK. Index pada kolom FK & kolom query utama. Semua penulisan multi-tabel dalam transaksi. Query selalu terfilter `project_id` (isolasi proyek).

## 11.2 Lokasi

Lihat §3.4. Backup tidak pernah berisi rahasia (API key, token sesi, token MCP tidak disimpan di DB dalam bentuk yang bisa dipakai tanpa DPAPI; kolom terenkripsi dieksklusi dari export).

## 11.3 Core Tables

**System/Auth**: `schema_migrations`, `app_settings`, `users`, `user_sessions`, `rate_limit_events`.

**Project**: `projects`, `project_settings`, `project_templates`, `project_folders`.

**Requirements**: `project_ideas`, `requirements`, `user_stories`, `acceptance_criteria`.

**Architecture**: `architecture_chats`, `architecture_decisions`, `architecture_modules`, `architecture_diagrams`.

**Design System**: `design_tokens`, `design_components`, `component_versions`.

**UI/UX**: `ui_pages`, `ui_nodes`, `ui_node_relationships`, `ui_interactions`, `ui_states`, `ui_versions`.

**Backend**: `api_endpoints`, `backend_bindings`, `database_schemas`, `database_columns`, `validation_rules`, `response_schemas`.

**AI**: `ai_providers`, `ai_models`, `ai_agent_configs`, `ai_sessions`, `ai_messages`, `ai_tasks`, `ai_task_events`, `ai_usage_records`, `approvals`, `context_packs`.

**Knowledge**: `knowledge_index`, `knowledge_fts` (FTS5), `file_index`.

**Versioning**: `project_snapshots`, `version_changes`, `audit_logs`.

**Development**: `git_repositories`, `git_branches`, `git_commits`, `debug_logs`, `test_runs`, `test_results`.

**Integration**: `mcp_servers`, `mcp_permissions`, `external_integrations`.

Catatan kolom kunci (detail final di sesi_02):
- `ai_tasks`: `id, project_id, agent_id, engine, permission_level, status, instruction, context_hash, context_json, input_summary, changed_files_json, command_history_json, test_results_json, final_summary, created_at, started_at, finished_at`.
- `approvals`: `id, project_id, task_id, action_type, action_hash, payload_json, risk, status(pending|approved|denied|expired), requested_at, decided_at, expires_at`.
- `knowledge_index`: `id, project_id, entity_type, entity_id, title, body, updated_at`; `knowledge_fts` (FTS5, content=`knowledge_index`, kolom `title, body`).
- `file_index`: `id, project_id, rel_path, sha256, size_bytes, language, indexed_at`.
- `app_settings`: `key TEXT PRIMARY KEY, value_json TEXT, updated_at` (setting global; setting proyek di `project_settings`).
- `ui_nodes`: `id, project_id, page_id, node_key, tag, label, parent_id, classes, tailwind_classes, position_json, spec_json, updated_at` dengan `UNIQUE(project_id, node_key)`.

## 11.4 Hubungan & Deletion Semantics

| Relasi | Perilaku penghapusan |
|---|---|
| user → projects | user tidak dihapus di v1; soft delete project |
| project → requirements/decisions/tokens/pages/nodes/bindings/chats/tasks/knowledge/etc. | `ON DELETE CASCADE` (hard purge saat project di-purge) |
| project → project_folders/settings/snapshots | CASCADE |
| ui_pages → ui_nodes → ui_interactions/ui_states/ui_node_relationships | CASCADE |
| ui_nodes → backend_bindings | CASCADE (binding tanpa node tidak valid) |
| ai_sessions → ai_messages; ai_tasks → ai_task_events/approvals | CASCADE |
| project_snapshots/audit_logs | `ON DELETE SET NULL`/dipertahankan dengan `project_id` nullable sampai purge |
| design_components → component_versions; ui_pages → ui_versions | CASCADE |
| mcp_servers → mcp_permissions | CASCADE |

Soft delete proyek: `projects.deleted_at`; purge permanen = hard delete setelah konfirmasi + backup. Catatan: data yang pernah ada masih tersimpan di file backup sampai backup tersebut dihapus/kedaluwarsa — sampaikan ke pengguna.

## 11.5 Backup Prinsip

Gunakan `VACUUM INTO` (konsisten saat DB terbuka). Restore hanya saat startup/DB ditutup: buka file backup read-only → `PRAGMA integrity_check` = `ok` → cek versi migrasi kompatibel → backup DB aktif dulu → tutup koneksi → ganti file → buka + migrasi. Detail di §16.

---

# 12. UI DESIGN SYSTEM (MyFlow)

## 12.1 Visual Direction

Desktop-native enterprise: professional, clean, compact, technical, minimal noise, high information density, nyaman untuk sesi panjang.

## 12.2 Color Tokens

| Token | Dark | Light |
|---|---|---|
| App Background | `#0F172A` | `#F8FAFC` |
| Surface | `#1E293B` | `#FFFFFF` |
| Canvas | `#FFFFFF` | `#FFFFFF` |
| Border | `#334155` | `#E2E8F0` |
| Text | `#F1F5F9` | `#0F172A` |
| Text Muted | `#94A3B8` | `#475569` |
| Primary | `#3B82F6` | `#3B82F6` |
| Inspect | `#F59E0B` | `#F59E0B` |
| Danger | `#EF4444` | `#EF4444` |
| Success | `#10B981` | `#10B981` |

CSS variables `--mf-*` di `style.css` (dark default, `:root[data-theme="light"]` untuk light) dan dipetakan ke `@theme` Tailwind v4. **Token MyFlow (UI aplikasi) dipisahkan dari token proyek (Menu 04).**

## 12.3 Typography

Inter. Page Title 20px/600, Section Heading 15px/600, Body 13px/400, Micro 11px/500. Code/JSON/SQL/API monospace (JetBrains Mono/Consolas fallback `ui-monospace`).

## 12.4 Layout

Sidebar 240px, Header 48px, Workspace sisa lebar, Inspector/Drawer 380px default, Canvas fleksibel. Scrollbar 5px. Panel menyesuaikan ukuran jendela; minimum window 1024×640 (divalidasi usability test). Route/JSON/SQL memakai monospace.

## 12.5 Interaction Standards

Semua komponen punya hover, focus, active, disabled, loading, error, empty state. Tidak ada tombol dekoratif tanpa fungsi. Aksesibilitas: navigasi keyboard, `:focus-visible` jelas, `aria-label` untuk ikon, kontras minimal WCAG AA untuk teks.

## 12.6 Bahasa (i18n)

UI aplikasi mendukung `id` (default) dan `en` lewat `vue-i18n`/store bahasa; semua string UI lewat i18n (tidak hardcode di komponen). Bahasa pengguna dikirim ke Context Compiler agar AI menjawab dalam bahasa yang sama.

---

# 13. AUTHENTICATION & SECURITY

## 13.1 Local Authentication

Single user. First-run setup: aplikasi menampilkan form buat akun (username + password, minimal 8 karakter); password di-hash **argon2id** (time=3, memory=64 MiB, threads=4, keyLen=32, salt 16 byte, format PHC) dan disimpan di `users`. Login berikutnya wajib autentikasi. **Tidak ada kredensial produksi tertanam.** Akun demo hanya boleh lewat development seed yang ditandai eksplisit dan tidak ikut build release.

## 13.2 Session

Token sesi acak 32 byte; yang disimpan di DB hanya hash SHA-256 (`user_sessions`). Sesi dikelola sepenuhnya di backend: token aktif dienkripsi DPAPI di `config\session.bin` dan tidak pernah dikirim ke renderer. Saat start, backend memulihkan sesi dari file + memvalidasi DB; token tidak valid/kedaluwarsa dihapus. Default masa berlaku: idle 8 jam, absolut 7 hari (dapat dikonfigurasi). Logout = revoke DB + hapus file + hapus state in-memory. Login gagal dibatasi: 5 percobaan gagal dalam 15 menit → kunci 60 detik; 10 gagal → kunci 15 menit (`rate_limit_events`). Perbandingan constant-time. Binding sensitif menolak sesi tidak valid dengan `MF-AUTH-401`.

## 13.3 Data Security

- API key & token (provider, MCP, local API) dienkripsi DPAPI (current user) lewat `internal/secure`; tidak pernah plaintext di SQLite/log/config; tidak pernah dikirim ke renderer; dieksklusi dari backup/export.
- Database di `%LOCALAPPDATA%\MyFlow\data`; backup terpisah; file access dibatasi workspace; terminal dikendalikan Permission Engine; MCP/local API ber-token; semua tindakan sensitif di audit log.
- Sanitasi output AI (Markdown/HTML); kanvas sandbox (§7.3).

## 13.4 Privacy

Pengguna mengetahui informasi yang dikirim ke provider cloud (ringkasan context pack sebelum kirim; provider lokal ditandai). Jangan mengirim seluruh source code tanpa kebutuhan. Context Compiler menerapkan data minimization. Tidak ada telemetry.

---

# 14. DEBUGGING & OBSERVABILITY

## 14.1 Debug Engine

Menangkap: JavaScript errors, unhandled promise rejections, console errors, runtime errors, backend errors/panics, API errors, test failures, build failures.

## 14.2 Error Mapping

Setiap error terkait dengan: Project ID, Page ID, Node ID (`node_key`) jika tersedia, Task ID jika dari AI, Timestamp, Stack Trace, Severity, Resolution Status (`open|resolved|ignored`). Tabel `debug_logs`.

## 14.3 AI Fix Workflow

1. Pilih error → 2. Context Compiler menyusun error report (error + node + spec + binding + source) → 3. AI menganalisis → 4. usulkan perbaikan → 5. Permission Engine memeriksa → 6. (approval bila perlu) terapkan → 7. test/verifikasi dijalankan → 8. hasil ditampilkan.

Error **tidak otomatis** dianggap resolved karena AI menyatakan berhasil; resolved hanya setelah verifikasi relevan berhasil (test lulus / error tidak muncul lagi / pengguna menandai manual).

## 14.4 Logging & Observability

- `internal/logging`: Go `log/slog`, JSON lines ke `logs\myflow.log` (dev: juga stderr), rotasi 5 MB × 5 file.
- Redaksi wajib: key/attr yang namanya mengandung `password`, `passwd`, `secret`, `token`, `api_key`, `authorization`, `cookie`, `credential` → `"[REDACTED]"`.
- `correlation_id` dibuat per request/binding/task dan disertakan di log & error envelope.
- Panic recovery di boundary binding & goroutine task → log + `debug_logs` + error envelope `MF-APP-500`.
- Audit log (`audit_logs`): login/logout, perubahan locked decision, approval, eksekusi command, file delete, MCP call, restore backup, perubahan provider/API key (tanpa nilai rahasia).

---

# 15. NON-FUNCTIONAL REQUIREMENTS

## 15.1 Performance (perangkat referensi: Windows 10/11 x64, 4 core CPU, RAM 8 GB, SSD)

- Cold start ≤ 5 detik.
- Navigasi halaman internal ≤ 300 ms untuk operasi lokal normal.
- Penyimpanan ringan tidak memblokir UI (async binding + debounce autosave).
- Context compilation asynchronous; target ≤ 1 detik untuk proyek tipikal (≤ 500 node).
- UI tetap responsif selama streaming AI (time-to-first-token mengikuti provider; tidak ada blocking render).
- Log & event non-blocking (buffer + writer goroutine).
- Kanvas: interaksi INSPECT ≤ 100 ms per klik node.

## 15.2 Reliability

Database transaction, crash recovery (task `interrupted`), automatic backup, error recovery, graceful shutdown, task state persistence, retry untuk operasi idempoten yang aman, idempotency key untuk operasi kritis.

## 15.3 Maintainability

Modular architecture, typed interfaces, dependency injection di backend (`internal/app` wiring), centralized error handling, automated tests, database migration, dependency pinning, structured logging.

## 15.4 Scalability

Mendukung banyak proyek, halaman, UI nodes, AI sessions, riwayat versi, task eksekusi. Semua query ter-index dan terfilter `project_id`.

---

# 16. BACKUP & DISASTER RECOVERY

Fitur: Manual Backup, Automatic Backup, Backup Scheduling, Restore, Backup Validation, Recovery After Crash.

- Auto backup: saat startup bila backup otomatis terakhir > 24 jam, dan periodik tiap 24 jam selama aplikasi berjalan; simpan 7 terbaru (rotasi). Manual: tidak dibatasi sampai pengguna menghapus.
- Metode: `VACUUM INTO` ke `backups\myflow-YYYYMMDD-HHMMSS.db`, lalu tulis `manifest.json` (timestamp, app version, schema version, sha256, ukuran).
- Validasi restore: buka read-only → `PRAGMA integrity_check` = `ok` → `schema_migrations` kompatibel → tampilkan preview (waktu, ukuran, jumlah proyek) → konfirmasi.
- Restore: backup DB aktif dulu → tutup koneksi → ganti file → buka + migrasi. Jangan menimpa DB aktif sebelum validasi & backup aktif berhasil.
- Backup tidak menyertakan rahasia; source code proyek punya strategi backup sendiri (Git).
- Export/import proyek = format spesifikasi (§17), bukan pengganti backup DB.

---

# 17. IMPORT & EXPORT

Format: JSON (machine-readable context), Markdown (dokumentasi), HTML (preview/dokumentasi), ZIP (paket spesifikasi proyek), SQL (dokumentasi schema), OpenAPI (kontrak API), Git (riwayat source code).

Export dapat memilih: Entire Project, Requirements, Architecture, Design System, UI/UX, Backend, AI Context, Full Project Knowledge. Hasil export punya version & timestamp. Export tidak pernah memuat rahasia (API key/token). Import memvalidasi schema + membuat entitas dalam transaksi; konflik ID → ditolak atau dilaporkan.

---

# 18. ACCEPTANCE CRITERIA

## AC-001 — Authentication
First-run setup muncul bila belum ada akun; login bekerja; login gagal menampilkan pesan tepat + rate limit; logout mengakhiri sesi; password argon2id (tidak plaintext); tidak ada credential tertanam.

## AC-002 — Multi-project
Buat/buka kembali proyek; data antarproyek tidak tercampur; arsip dan pulihkan; gandakan; template tersedia.

## AC-003 — The Idea
4 field utama tersedia; autosave bekerja; data bertahan setelah restart; AI membuat draft requirement; draft tidak otomatis menjadi requirement resmi.

## AC-004 — Architecture
Diskusi tersimpan; keputusan dibuat/dikunci; AI tidak dapat mengubah keputusan locked tanpa persetujuan; unlock tercatat di audit log.

## AC-005 — Design System
Token dibuat/diedit; preview mengikuti token; Inspector menampilkan komponen yang benar; perubahan menghasilkan versi baru.

## AC-006 — UI/UX
Canvas merender halaman dalam iframe sandbox; semua node punya `node_key` stabil; PREVIEW/INSPECT/DEBUG bekerja; UI diubah memakai AI dengan ID dipertahankan; error terpetakan ke node; node key duplikat ditolak.

## AC-007 — Backend Wiring
Node dihubungkan dengan endpoint; request/response schema tervalidasi; endpoint tester bekerja pada target yang diizinkan; perubahan locked binding butuh persetujuan.

## AC-008 — AI Provider
Provider dikonfigurasi; connection test; streaming; error ditangani; API key terenkripsi DPAPI dan tidak pernah keluar ke renderer/log.

## AC-009 — AI Context & Validator
Context JSON valid + ber-hash; tidak ada data proyek lain; locked decisions ditandai; unknowns eksplisit; output invalid tidak dipersist; retry maks 2×; budget & pemecahan pack bekerja; bahasa jawaban mengikuti pengguna.

## AC-010 — Git (dikerjakan sebelum agent)
Repository dideteksi; diff ditampilkan; branch `myflow/task-{id}` dibuat; commit dilakukan; perubahan pengguna yang belum di-commit dilindungi.

## AC-011 — Coding Agent (Native)
Agent menerima Task Contract + context; semua tool lewat Permission Engine; protected action meminta approval; task state machine & cancel bekerja; task crash ditandai `interrupted`; execution log lengkap. (OpenCode: adapter tersedia di belakang feature flag; bila belum terverifikasi ditandai unavailable.)

## AC-012 — MCP & Local API
MCP server dapat dijalankan (opt-in, 127.0.0.1, token); external agent membaca project context; permission read/write terpisah; perubahan via MCP tercatat; rate limit bekerja.

## AC-013 — Versioning & Backup
Snapshot dibuat; diff dilihat; rollback dilakukan; backup `VACUUM INTO` valid; restore ditolak bila `integrity_check` gagal; data tidak rusak setelah restore.

## AC-014 — Keamanan Kanvas & Konten
Iframe sandbox tanpa akses Wails; postMessage terverifikasi; Markdown/HTML AI tersanitasi; path traversal & symlink keluar workspace ditolak; secret tidak muncul di log/backup/export/renderer.

## AC-015 — Performance
Cold start ≤ 5 detik, navigasi ≤ 300 ms, context compile ≤ 1 detik (proyek tipikal) di perangkat referensi terdokumentasi.

## AC-016 — Production Release
Installer Windows tersedia (NSIS/Wails); aplikasi jalan tanpa dev environment; migrasi berjalan; error log tersedia; backup/restore bekerja; automated test lulus; tidak ada credential rahasia di build; dokumentasi lengkap.

---

# 19. TESTING STRATEGY

## Unit (Go)
Context Compiler, Permission Engine, Validator, Repository, Git service (parse), Provider adapters (mock HTTP server), auth (argon2id, rate limit), path validation, logging redaction.

## Unit (Frontend, Vitest)
Stores, lib/api error parsing, i18n, komponen kunci (Inspector, canvas bridge), sanitasi markdown.

## Integration (Go + SQLite asli di temp dir)
Migrasi naik dari kosong + idempotent, repository per domain, Wails bindings logic (tanpa GUI), backup/restore, MCP handler (httptest), local API, Git (repo temp nyata), filesystem.

## E2E (Playwright)
Frontend dijalankan di **Vite dev server** dengan Wails bindings di-mock di boundary (`window.go`) — WebView2 tidak di-drive Playwright langsung. Skenario: First-time Setup, Login, Create Project, Save Idea, Architecture Decision, Design Token, UI Inspector, Backend Binding, AI Task (mock provider), Git Commit, Version Rollback, MCP Connection (HTTP). Skenario yang bergantung binary desktop diuji manual/script smoke.

## Security Tests
Path traversal, unauthorized file access, symlink escape, secret leakage (log/renderer/backup/export), permission bypass, invalid MCP requests, SQL injection, command injection, session abuse, XSS kanvas/markdown.

## Release Gate
Build tidak production-ready jika: critical test gagal; data migration gagal; backup restore gagal; permission bypass ditemukan; secret leakage ditemukan; critical vulnerability belum selesai.

Perintah verifikasi standar (lihat `docs/development.md`):
`go vet ./...`, `go test ./...`, `npm test`, `npm run build`, `wails build`, `scripts/verify.ps1`.

---

# 20. IMPLEMENTATION ROADMAP & SESSION MAPPING

Seluruh tahap adalah bagian implementasi produk final (bukan MVP), dikerjakan satu sesi per file di `docs/sesi/`. Setiap sesi harus berakhir dengan build hijau, test lulus, STATUS diperbarui, dan laporan.

| Urutan | Phase | Sesi | Fokus |
|---|---|---|---|
| 1 | Phase 0 — Engineering Foundation | `sesi_01_engineering_foundation.md` | Repo, Wails+Vue scaffold, config, logging, error, SQLite+migration runner, CI, docs, build |
| 2 | Phase 0/1 — Database & Repository | `sesi_02_database_schema.md` | Skema lengkap, deletion semantics, index, helper DB, audit log, test migrasi |
| 3 | Phase 1 — Auth & Session | `sesi_03_auth_session.md` | First-run setup, argon2id, login, sesi, rate limit, DPAPI, auth guard |
| 4 | Phase 1 — App Shell | `sesi_04_app_shell.md` | Router, Sidebar/Header, tema, i18n, Settings & Activity frames, route guard |
| 5 | Phase 1 — Projects & Dashboard | `sesi_05_projects_dashboard.md` | Multi-project, template, folder workspace, autosave, dashboard deterministik, single-instance, E2E infra |
| 6 | Phase 2 — Idea & Requirements | `sesi_06_idea_requirements.md` | The Idea 4 field + autosave, requirements/stories/AC, draft→approved |
| 7 | Phase 2 — Knowledge & Architecture | `sesi_07_knowledge_architecture.md` | Knowledge engine + FTS5, file_index, chat arsitektur, decision registry + lock, compare, export |
| 8 | Phase 3 — Design System | `sesi_08_design_system.md` | Token, komponen, versi, preview, Inspector popup |
| 9 | Phase 3 — UI Pages & Canvas | `sesi_09_ui_pages_canvas.md` | Pages, node registry + rekonsiliasi ID, kanvas sandbox, PREVIEW/INSPECT, UX state, flow |
| 10 | Phase 3 — Canvas Debug Mode | `sesi_10_ui_debug_mode.md` | Mode DEBUG, bridge error/console, overlay, pemetaan node, debug_logs, riwayat error |
| 11 | Phase 4 — Backend Wiring | `sesi_11_backend_wiring.md` | API registry, bindings, validation, response schema, endpoint tester, error mapping |
| 12 | Phase 5 — AI Providers & Context | `sesi_12_ai_providers_context.md` | Provider adapters, enkripsi key, JSON Schema, Context Compiler, Response Validator, Settings AI |
| 13 | Phase 5 — AI Tasks & Permission | `sesi_13_ai_tasks_permissions.md` | Task engine + state machine, antrian, cancel, crash recovery, Permission Engine, approvals, usage, Activity panel |
| 14 | Phase 5 — AI Features | `sesi_14_ai_features.md` | Integrasi AI di menu 2–5 (draft + approval), AI fix workflow |
| 15 | Phase 7 — Git & Versioning (dimajukan) | `sesi_15_git_versioning.md` | Git CLI integration, branch/diff/commit protection, snapshot/diff/rollback |
| 16 | Phase 6 — Native Coding Agent | `sesi_16_native_agent.md` | ExecutionEngine, Task Contract, Native Agent, tool, approval, log, crash recovery |
| 17 | Phase 8 — MCP, Local API, OpenCode | `sesi_17_mcp_local_api_opencode.md` | MCP server + tools + permission, Local API, OpenCode adapter (flag) |
| 18 | Phase 9 — Import/Export & Backup | `sesi_18_import_export_backup.md` | Export/import semua format, backup/restore/scheduling, validasi |
| 19 | Phase 9 — Production Hardening | `sesi_19_production_hardening.md` | Security test suite, performance, installer, signing docs, CI release, dokumentasi final, release gate |

Exit criteria per sesi ada di masing-masing file. File `docs/sesi/STATUS.md` mencatat sesi yang sudah selesai.

---

# 21. MASTER ENGINEERING RULES (untuk coding agent)

1. **Read Before Build** — baca `petunjuk3.md`, sesi file yang diminta, `docs/sesi/STATUS.md`, dokumen arsitektur terkait, dan kode yang ada sebelum menulis. Jangan berasumsi bila dokumentasi tersedia.
2. **No Unapproved Architecture Changes** — dilarang mengganti framework/database/mengubah struktur inti/menghapus modul/mengubah kontrak API/mengubah locked decision tanpa persetujuan pengguna.
3. **No Fake Functionality** — dilarang tombol tanpa fungsi, data dummy yang tampak asli, AI response palsu, simulasi sukses tanpa eksekusi, integrasi palsu, status task palsu. Mock hanya untuk dev/test dan diberi label jelas.
4. **Implement Complete Features** — UI, business logic, DB integration, validation, error handling, loading/empty state, permission, tests, documentation.
5. **Preserve Existing Work** — periksa isi file & git status, identifikasi perubahan pengguna, hindari overwrite, backup/branch bila perlu.
6. **Verify Everything** — formatter, lint/vet, unit test, integration test relevan, build, cek error log. Jangan menyatakan selesai sebelum bukti verifikasi ada.
7. **Report Progress** — laporan berisi: Completed Tasks, Modified Files, New Files, Database Changes, Test Results, Known Issues, Pending Work, Architectural Decisions.
8. **Stop on Ambiguity** — bila ketidakjelasan memengaruhi database, architecture, security, data integrity, API contract, atau user workflow → berhenti dan tanya pengguna (atau catat di laporan sebagai blocker). Jangan mengasumsikan perubahan desain sistem.
9. **Definition of Done** — implementasi selesai, acceptance criteria sesi terpenuhi, test relevan lulus, tidak ada regression diketahui, dokumentasi diperbarui, perubahan dapat ditelusuri.
10. **Session Discipline** — hanya kerjakan lingkup sesi yang diminta; jangan melompati sesi berikutnya; bila menemukan pekerjaan untuk sesi lain, catat di `Pending Work`.

---

# 22. SESSION WORKFLOW

1. Pengguna menulis perintah: `kerjakan sesi_01_engineering_foundation.md` (atau nama sesi lain).
2. Agent membaca `CLAUDE.md` → `docs/petunjuk3.md` → file sesi → `docs/sesi/STATUS.md` → dokumen/kode terkait.
3. Agent membuat todo per item deliverable sesi, mengerjakan, menjalankan verifikasi.
4. Agent memperbarui `docs/sesi/STATUS.md` (status sesi, tanggal, catatan) dan menulis laporan akhir sesuai format sesi.
5. Sesi berikutnya dimulai hanya setelah sesi sebelumnya selesai (kecuali pengguna mengizinkan lain).

Detail aturan & format laporan ada di `docs/sesi/README.md`.

---

# 23. FINAL PRODUCT DEFINITION

MyFlow adalah aplikasi desktop Windows yang menjadikan seluruh proses pengembangan perangkat lunak terstruktur, terhubung, dapat dilacak, dan dapat dieksekusi dengan bantuan AI. MyFlow adalah tempat AI memahami apa yang dibangun, mengapa, bagaimana arsitekturnya, desainnya, cara kerja UI-nya, bagaimana backend terhubung, file mana yang diubah, keputusan apa yang tidak boleh dilanggar, bagaimana perubahan diuji, dan bagaimana perubahan dipulihkan.

**END OF MASTER PRD — VERSION 1.1.0**
