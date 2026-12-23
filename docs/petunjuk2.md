> **SUPERSEDED — DOKUMEN INI TIDAK BERLAKU LAGI.** Digantikan oleh `docs/petunjuk3.md` (PRD v1.1.0). Jangan dipakai sebagai acuan implementasi.

# MYFLOW
## Product Requirements Document (PRD)
### Production-Ready AI Application Engineering Workspace

**Dokumen:** Master Product Requirements Document  
**Versi:** 1.0.0  
**Status:** Baseline Spesifikasi — Disetujui untuk Perancangan dan Implementasi  
**Platform:** Windows Desktop  
**Nama Produk:** MyFlow  
**Kategori:** AI-Assisted Software Engineering Workspace

---

# 1. PRODUCT OVERVIEW

## 1.1 Product Vision

MyFlow adalah aplikasi desktop untuk membantu manusia merancang, membangun, mengembangkan, menguji, dan memelihara aplikasi perangkat lunak dengan bantuan AI.

MyFlow bertindak sebagai pusat informasi dan pengendali proses pengembangan aplikasi (Single Source of Truth / SSOT).

MyFlow mengintegrasikan:
- Project Management.
- Requirement Engineering.
- Software Architecture.
- Design System Engineering.
- UI/UX Engineering.
- Backend Engineering.
- AI Coding Agent.
- Source Code Management.
- Testing & Debugging.
- Project Knowledge Management.
- Versioning & Recovery.
- MCP Integration.

MyFlow bukan sekadar AI Chatbot, code editor, atau dokumentasi proyek.

MyFlow harus menjadi lingkungan kerja yang menyatukan seluruh proses pengembangan aplikasi.

## 1.2 Core Philosophy

Terdapat lima prinsip utama.

### A. Single Source of Truth

Semua keputusan, spesifikasi, desain, struktur database, API, dan hubungan antarkomponen harus tersimpan secara terstruktur.

AI tidak boleh menjadikan percakapan sebagai satu-satunya sumber informasi proyek.

### B. Visual-to-Context Mapping

Setiap elemen UI yang dapat dipilih harus memiliki identitas stabil menggunakan `data-myflow-id`.

Ketika pengguna memilih elemen, MyFlow harus dapat menyusun konteks lengkap mengenai elemen tersebut, termasuk:
- Identitas.
- Lokasi halaman.
- Parent dan child.
- Design token.
- Perilaku UX.
- Event.
- Backend binding.
- Database mapping.
- Status debugging.
- Riwayat perubahan.

### C. AI-Assisted Engineering

AI dapat melakukan pekerjaan secara aktif, bukan hanya memberikan jawaban.

AI dapat:
- Menganalisis requirement.
- Merancang arsitektur.
- Menghasilkan UI.
- Menghasilkan kode.
- Mengubah kode.
- Memperbaiki bug.
- Menjalankan pengujian.
- Menjelaskan perubahan.
- Membuat dokumentasi.

### D. Human Control

Pengguna tetap menjadi pemilik keputusan.

AI boleh bekerja secara otonom dalam batas permission yang ditentukan, tetapi tindakan berisiko tinggi wajib mendapatkan persetujuan.

### E. Traceability

Setiap perubahan harus dapat ditelusuri:

Requirement → Architecture → Design → UI Node → Backend Binding → Source Code → Test → Commit.

---

# 2. PRODUCT SCOPE

## 2.1 Target Platform

Windows Desktop saja.

Target arsitektur harus mendukung:
- Windows 10 versi yang masih didukung oleh kebijakan produk.
- Windows 11.
- Instalasi lokal.
- Penggunaan tanpa koneksi internet untuk fitur yang tidak membutuhkan cloud.
- Integrasi AI lokal maupun cloud.

Versi Windows minimum dan matriks kompatibilitas harus dikonfirmasi pada tahap release engineering.

## 2.2 Target Pengguna

Primary User:
- Web Developer.
- Software Developer.
- Software Architect.
- Full-stack Developer.
- Pengguna AI Coding Agent.

## 2.3 Product Boundary

MyFlow bertanggung jawab terhadap:
1. Pengelolaan proyek.
2. Penyimpanan spesifikasi.
3. Pengelolaan desain.
4. Penyimpanan project knowledge.
5. Penyusunan konteks AI.
6. Pengelolaan agent.
7. Pengawasan perubahan kode.
8. Pengelolaan Git.
9. Testing dan debugging.
10. Integrasi MCP dan API.

AI Agent bertanggung jawab terhadap:
1. Melakukan tugas coding.
2. Membaca source code.
3. Membuat dan memperbarui file.
4. Menjalankan perintah yang diizinkan.
5. Menjalankan pengujian.
6. Mengembalikan laporan pekerjaan.

---

# 3. TECHNOLOGY STACK

## 3.1 Locked Technology Stack

| Layer | Technology |
|---|---|
| Desktop Framework | Wails v2 |
| Backend | Go |
| Frontend | Vue 3 |
| Language | TypeScript |
| Build Tool | Vite |
| Styling | Tailwind CSS v4 |
| State Management | Pinia |
| Database | SQLite |
| Database Access | Go SQLite driver + repository layer |
| UI Icons | Boxicons v2 |
| Typography | Inter |
| Validation | Zod (frontend), Go validation (backend) |
| Version Control | Git |
| AI Integration | Provider Adapter + OpenCode Adapter |
| MCP | MCP-compatible server/client integration |
| Testing Frontend | Vitest |
| Testing Backend | Go testing |
| E2E Testing | Playwright where applicable |

Versi dependency harus dikunci menggunakan lockfile dan diuji kompatibilitasnya sebelum release.

## 3.2 Architectural Rules

1. Vue tidak boleh mengakses SQLite secara langsung.
2. Semua akses database harus melalui Go backend.
3. Semua komunikasi frontend-backend harus melalui Wails bindings atau IPC yang terdefinisi.
4. AI Provider tidak boleh mengakses database secara langsung.
5. AI Agent tidak boleh melewati permission engine.
6. Semua perubahan data penting harus dicatat dalam audit log.
7. Business logic tidak boleh ditempatkan di Vue component.
8. Seluruh operasi file system harus melalui service yang memiliki validasi path dan permission.
9. Semua modul harus memiliki batas tanggung jawab yang jelas.
10. Tidak boleh ada business logic penting yang hanya tersedia di frontend.

---

# 4. APPLICATION INFORMATION ARCHITECTURE

## 4.1 Main Navigation

MyFlow memiliki enam menu utama.

### Menu 01 — Dashboard

URL: `/dashboard`

Fungsi:
- Ringkasan proyek.
- Status pengembangan.
- Progress proyek.
- Aktivitas terakhir.
- Status AI.
- Status Git.
- Error aktif.
- Task AI yang sedang berjalan.

Widget:
- Active Projects.
- Overall Progress.
- Architecture Status.
- Design System Status.
- UI/UX Status.
- Backend Status.
- AI Agent Status.
- Git Status.
- Recent Activities.
- Open Issues.

### Menu 02 — The Idea

URL: `/idea`

Tujuan: mengubah gagasan menjadi requirement terstruktur.

Field wajib:

| Field | Type |
|---|---|
| what_to_build | TEXT |
| problem | TEXT |
| solution | TEXT |
| expected_outcome | TEXT |

Fitur tambahan:
- Project description.
- Target users.
- Business objectives.
- Functional requirements.
- Non-functional requirements.
- Scope.
- Out of scope.
- Constraints.
- Assumptions.
- Risks.

Fitur AI:
- Analyze Idea.
- Refine Requirement.
- Detect Missing Requirements.
- Generate User Stories.
- Generate Acceptance Criteria.
- Generate Requirement Document.

Semua hasil AI harus menunggu persetujuan pengguna sebelum menjadi requirement resmi.

### Menu 03 — Architecture Discussion

URL: `/architecture`

Layout: Split View 70/30.

Panel kiri:
- AI conversation.
- Markdown rendering.
- Code blocks.
- Architecture diagrams.
- Message history.
- Prompt input.
- AI provider selector.
- Model selector.
- Agent selector.

Panel kanan:
- Locked Decisions.
- Technology Stack.
- Folder Structure.
- Database Schema.
- API Architecture.
- Security Architecture.
- Module Architecture.
- Architecture Constraints.

Fitur:
- Create Decision.
- Approve Decision.
- Lock Decision.
- Unlock Decision.
- Compare Decisions.
- Export Architecture.
- Generate Architecture Diagram.

Aturan:
Keputusan yang sudah dikunci tidak boleh diubah oleh AI tanpa persetujuan pengguna.

Setiap keputusan harus memiliki:
- Decision ID.
- Title.
- Description.
- Rationale.
- Alternatives.
- Status.
- Created At.
- Approved At.
- Version.

### Menu 04 — Design System

URL: `/design-system`

Tujuan: membuat dan mengelola design system proyek.

Komponen:
- Color Palette.
- Typography.
- Spacing.
- Border Radius.
- Shadows.
- Breakpoints.
- Layout.
- Buttons.
- Inputs.
- Cards.
- Tables.
- Modals.
- Dropdowns.
- Navigation.
- Form Components.

Mekanisme:
1. Pengguna memilih komponen.
2. MyFlow menampilkan Inspector Popup.
3. Inspector menampilkan spesifikasi komponen.
4. Pengguna mengubah token atau memberikan instruksi.
5. AI mengusulkan perubahan.
6. MyFlow memvalidasi perubahan.
7. Pengguna menyetujui perubahan.
8. Preview dirender ulang.
9. Perubahan disimpan sebagai versi baru.

Setiap komponen harus mempunyai ID stabil.

Contoh:
`ds-button-primary-001`

Inspector menampilkan:
- Component ID.
- HTML Tag.
- CSS Class.
- Tailwind Class.
- Design Token.
- Dimensions.
- States.
- Events.
- Accessibility.
- Component Description.

### Menu 05 — UI/UX Design

URL: `/ui-ux`

Tujuan: merancang halaman aplikasi dan interaksinya.

Fitur:
- Page Management.
- Component Library.
- Interactive Canvas.
- AI HTML/CSS Generation.
- Component Drag and Drop.
- Preview.
- Inspect.
- Debug.
- Responsive Preview.
- UX Flow Mapping.

Setiap proyek dapat memiliki banyak halaman.

Contoh:
- Login.
- Dashboard.
- Product List.
- Product Detail.
- Create Product.
- Edit Product.
- User Management.

Setiap halaman mempunyai:
- Page ID.
- Page Name.
- Route.
- Description.
- Components.
- Layout.
- UX Flow.
- Responsive Rules.
- UI Version.

#### Canvas Modes

PREVIEW:
- Interaksi bekerja seperti aplikasi asli.
- Navigasi internal dapat berjalan.
- Form dapat diuji menggunakan mock data.
- Tidak boleh mengakses data produksi tanpa konfigurasi eksplisit.

INSPECT:
- Klik memilih komponen.
- Muncul Inspector.
- Tidak menjalankan aksi bisnis.
- Menampilkan relasi antar-node.

DEBUG:
- Menangkap error.
- Menampilkan console log.
- Menampilkan error overlay.
- Menghubungkan error dengan node.
- Menampilkan stack trace.
- Menampilkan error history.

#### UX State Specification

Setiap komponen interaktif harus dapat mendefinisikan:
- Default State.
- Hover State.
- Focus State.
- Active State.
- Disabled State.
- Loading State.
- Empty State.
- Success State.
- Error State.

### Menu 06 — Backend Wiring

URL: `/backend-wiring`

Tujuan: menghubungkan elemen UI dengan backend.

Fitur:
- API Endpoint Mapping.
- HTTP Method.
- Database Mapping.
- Request Payload.
- Response Schema.
- Validation.
- Authentication.
- Authorization.
- Error Mapping.
- Endpoint Testing.
- Mock Response.

Contoh:

Node ID:
`btn-save-product-001`

HTTP:
`POST`

Route:
`/api/v1/products`

Database:
`products`

Payload:
```json
{
  "name": "Example Product",
  "price": 100000,
  "stock": 20
}
```

Validation:
- name: required, string.
- price: required, numeric, min 0.
- stock: required, integer, min 0.

Setiap binding harus memiliki:
- Binding ID.
- Node ID.
- Endpoint ID.
- Method.
- Route.
- Request Schema.
- Response Schema.
- Database Mapping.
- Validation Rules.
- Error Handling.
- Authentication Rules.
- Status.

AI tidak boleh mengganti Node ID, route yang dikunci, maupun nama kolom database yang dikunci tanpa persetujuan.

---

# 5. CORE ENGINE ARCHITECTURE

Core Engine bekerja di belakang enam menu utama.

## 5.1 Project Knowledge Engine

Mengelola seluruh pengetahuan proyek.

Kategori:
- Requirements.
- Architecture.
- Decisions.
- Design Tokens.
- UI Specifications.
- Backend Specifications.
- Source Code Index.
- Coding Conventions.
- Task History.
- Test Results.
- Known Issues.

Semua informasi harus memiliki:
- Project ID.
- Entity ID.
- Version.
- Source.
- Status.
- Updated At.

## 5.2 AI Context Compiler

Komponen paling penting dalam MyFlow.

Tugasnya mengumpulkan informasi dari database dan mengubahnya menjadi konteks yang dapat dipahami AI.

Input:
- Project.
- Current Module.
- Selected Node.
- User Instruction.
- Architecture Decisions.
- Design Tokens.
- UI Specifications.
- Backend Bindings.
- Source Code Context.
- Git Status.
- Relevant History.

Output:
Strict JSON berdasarkan schema yang tervalidasi.

Contoh struktur:

```json
{
  "context_version": "1.0",
  "project": {
    "id": "project_uuid",
    "name": "Example Project"
  },
  "task": {
    "id": "task_uuid",
    "type": "modify_ui",
    "instruction": "Improve primary button"
  },
  "selection": {
    "node_id": "btn-save-001",
    "page_id": "product-form"
  },
  "architecture": {
    "locked": true,
    "decisions": []
  },
  "design_system": {
    "tokens": []
  },
  "ui_specifications": [],
  "backend_bindings": [],
  "source_context": {
    "files": [],
    "git_status": "clean"
  },
  "constraints": [],
  "acceptance_criteria": []
}
```

Aturan:
1. JSON wajib valid.
2. Tidak boleh memasukkan data proyek lain.
3. Keputusan locked harus ditandai.
4. Informasi yang tidak tersedia harus ditandai sebagai unknown.
5. Context Compiler tidak boleh mengarang informasi.
6. Setiap konteks harus mempunyai version/hash.
7. Context harus memiliki batas ukuran yang dapat dikonfigurasi.
8. Informasi penting tidak boleh dibuang secara diam-diam karena keterbatasan token.
9. Jika konteks terlalu besar, sistem harus membuat beberapa paket konteks berdasarkan relevansi.

## 5.3 AI Response Validator

Setiap output AI yang dimaksudkan sebagai data terstruktur harus divalidasi.

Validasi:
- JSON Schema.
- Required Fields.
- Data Types.
- Enum Values.
- Entity References.
- Locked Decision Constraints.
- Node ID Consistency.
- Database Mapping Consistency.

Jika gagal:
1. Tandai output invalid.
2. Jangan menyimpan sebagai keputusan resmi.
3. Berikan pesan error.
4. Minta AI melakukan perbaikan dengan batas percobaan.
5. Jika tetap gagal, tampilkan output untuk pemeriksaan pengguna.

## 5.4 AI Provider Adapter

Provider yang menjadi target integrasi:

- OpenAI.
- Anthropic.
- DeepSeek.
- OpenRouter.
- Ollama.
- Provider lain melalui adapter yang kompatibel.

Fitur:
- Provider Configuration.
- API Key Management.
- Model Selection.
- Connection Test.
- Timeout.
- Retry.
- Streaming.
- Token Usage.
- Cost Tracking jika tersedia.
- Provider Health Status.

API Key wajib dienkripsi menggunakan fasilitas keamanan Windows atau mekanisme secure credential storage yang sesuai.

Jangan menyimpan API Key dalam plaintext di SQLite, log, atau file konfigurasi.

## 5.5 AI Coding Agent Engine

MyFlow mempunyai dua execution mode.

### Mode A — OpenCode Adapter

OpenCode menjadi external coding agent yang terintegrasi.

Kemampuan yang perlu diintegrasikan:
- Session Management.
- Prompt Submission.
- Task Execution.
- Streaming Output.
- Tool Activity.
- File Change Reporting.
- Permission Handling.
- Error Reporting.
- Session Recovery.

Integrasi harus menggunakan SDK atau interface resmi yang didukung OpenCode pada saat implementasi.

Jangan mengasumsikan API atau nama method yang belum diverifikasi.

### Mode B — MyFlow Native Agent

Native Agent merupakan execution engine internal.

Fitur:
- Task Planner.
- Context Injection.
- File Reader.
- Code Analyzer.
- Code Generator.
- File Modifier.
- Terminal Executor.
- Test Runner.
- Git Integration.
- Permission Manager.

Native Agent tidak harus meniru seluruh fitur OpenCode.

Keduanya harus menggunakan kontrak task dan permission yang sama agar dapat saling menggantikan.

### Agent Routing

Pengguna dapat memilih:
- OpenCode.
- MyFlow Native Agent.

Model/provider dipilih secara terpisah sesuai dukungan execution engine.

---

# 6. AGENT PERMISSION & SAFETY

## 6.1 Permission Levels

LEVEL 1 — READ

Agent dapat:
- Membaca file.
- Menganalisis struktur.
- Membaca dokumentasi.
- Memeriksa Git status.

LEVEL 2 — WRITE

Agent dapat:
- Membuat file.
- Mengedit file.
- Membuat dokumentasi.
- Membuat komponen.

LEVEL 3 — EXECUTE

Agent dapat:
- Menjalankan test.
- Menjalankan build.
- Menjalankan lint.
- Menjalankan perintah yang masuk allowlist.

LEVEL 4 — PROTECTED ACTION

Memerlukan persetujuan:
- Menghapus file atau folder.
- Mengubah schema database yang sudah digunakan.
- Mengubah konfigurasi deployment.
- Menjalankan migrasi destruktif.
- Mengubah keputusan locked.
- Mengubah Git history.
- Menjalankan perintah berisiko.
- Mengakses resource di luar workspace.

## 6.2 Execution Safety

Setiap task harus mempunyai:
- Task ID.
- Agent ID.
- Project ID.
- Permission Level.
- Input Context Hash.
- Execution Status.
- Changed Files.
- Command History.
- Test Results.
- Approval Records.
- Final Summary.

Jangan pernah menganggap rollback Git dapat membatalkan seluruh efek command eksternal. Untuk itu diperlukan backup, isolasi workspace, dan prosedur recovery tersendiri.

---

# 7. PROJECT MANAGEMENT

## 7.1 Multi-Project

Pengguna dapat:
- Membuat proyek.
- Menghapus proyek.
- Mengarsipkan proyek.
- Menggandakan proyek.
- Mengimpor proyek.
- Mengekspor proyek.
- Mengubah metadata proyek.
- Menghubungkan folder lokal.

Setiap proyek mempunyai workspace dan knowledge base sendiri.

## 7.2 Project Templates

Template yang disediakan:
- Blank Project.
- Web Application.
- Admin Dashboard.
- SaaS Application.
- REST API.
- Full-stack Application.

Template harus dapat dikembangkan dan disimpan oleh pengguna.

Template tidak boleh memaksakan technology stack tanpa persetujuan.

## 7.3 Project Folder

Dua skenario:

A. Create New Project:
MyFlow membuat struktur proyek dan folder kerja.

B. Connect Existing Project:
Pengguna memilih folder proyek yang telah tersedia.

Aturan:
- Path harus divalidasi.
- Jangan mengikuti symbolic link keluar workspace tanpa izin.
- Folder `.git` tidak boleh dimodifikasi secara destruktif.
- File pengguna yang belum di-commit harus dilindungi.
- MyFlow harus dapat mendeteksi perubahan eksternal.
- Pengguna harus dapat mengganti atau melepaskan folder proyek.

---

# 8. GIT INTEGRATION

Git merupakan fitur inti.

Fitur wajib:
- Initialize Repository.
- Repository Status.
- Branch Management.
- Commit History.
- Diff Viewer.
- Staging.
- Commit.
- Checkout.
- Branch Creation.
- Merge.
- Revert.
- Tag.
- Conflict Detection.

## 8.1 AI Workflow

Rekomendasi alur:

1. Pengguna membuat task.
2. MyFlow memeriksa working tree.
3. MyFlow membuat branch khusus task.
4. AI melakukan perubahan.
5. MyFlow menampilkan diff.
6. Testing dijalankan.
7. Pengguna melakukan review.
8. Pengguna menyetujui commit.
9. Perubahan disimpan dalam Git.

Branch naming:

`myflow/task-{task-id}`

## 8.2 Protection

Jangan:
- Menghapus perubahan pengguna.
- Menjalankan force push otomatis.
- Mengganti commit pengguna tanpa persetujuan.
- Menghapus branch aktif secara otomatis.
- Melakukan destructive reset tanpa persetujuan.

## 8.3 Versioning

Versioning MyFlow berbeda dengan Git.

Git mengelola source code.

MyFlow Versioning mengelola:
- Project Specifications.
- Architecture Decisions.
- Design Tokens.
- UI/UX Specifications.
- Backend Bindings.
- Project Knowledge.

Fitur:
- Snapshot.
- Version Diff.
- Restore.
- Rollback.
- Version Notes.
- Author.
- Timestamp.

---

# 9. MCP & API INTEGRATION

## 9.1 MyFlow MCP Server

MyFlow menyediakan MCP Server agar external AI Agent dapat mengakses project knowledge.

Target tools:

- `myflow.get_project`
- `myflow.get_requirements`
- `myflow.get_architecture`
- `myflow.get_design_tokens`
- `myflow.get_ui_spec`
- `myflow.get_selected_node`
- `myflow.get_backend_bindings`
- `myflow.get_project_context`
- `myflow.get_task`
- `myflow.update_task_status`
- `myflow.submit_change_report`

Semua tool harus mempunyai input/output schema yang terdokumentasi.

Operasi read dan write harus mempunyai permission terpisah.

## 9.2 OpenCode Integration

Arah pertama:

MyFlow → OpenCode

MyFlow:
1. Membuat task.
2. Menyusun context.
3. Mengirim instruksi.
4. Memulai session.
5. Memantau proses.
6. Menerima hasil.

Arah kedua:

OpenCode → MyFlow

OpenCode dapat:
1. Meminta informasi proyek.
2. Meminta arsitektur.
3. Membaca spesifikasi UI.
4. Membaca design token.
5. Meminta informasi backend.
6. Mengirimkan status task.
7. Mengirimkan laporan perubahan.

Integrasi harus diuji terhadap versi OpenCode yang didukung.

## 9.3 External API

API lokal hanya boleh aktif sesuai kebutuhan dan harus memiliki autentikasi.

Ketentuan:
- Localhost binding secara default.
- Token authentication.
- Permission scope.
- Request validation.
- Rate limiting.
- Audit logging.
- Shutdown cleanup.

Jangan membuka API ke jaringan publik secara default.

---

# 10. DATABASE DESIGN

## 10.1 Database Principles

- SQLite.
- Foreign Key Enforcement.
- Database Migration.
- Transactional Writes.
- Indexed Queries.
- Soft Delete jika diperlukan.
- Backup & Restore.
- Schema Versioning.

Gunakan UUID sebagai identitas entity.

Semua timestamp disimpan dalam format UTC ISO 8601 atau representasi integer yang konsisten.

## 10.2 Core Tables

### Authentication
- users
- user_sessions

### Project Management
- projects
- project_settings
- project_templates
- project_folders

### Requirements
- project_ideas
- requirements
- user_stories
- acceptance_criteria

### Architecture
- architecture_chats
- architecture_decisions
- architecture_modules
- architecture_diagrams

### Design System
- design_tokens
- design_components
- component_versions

### UI/UX
- ui_pages
- ui_nodes
- ui_node_relationships
- ui_interactions
- ui_states
- ui_versions

### Backend
- api_endpoints
- backend_bindings
- database_schemas
- database_columns
- validation_rules
- response_schemas

### AI
- ai_providers
- ai_models
- ai_agent_configs
- ai_sessions
- ai_messages
- ai_tasks
- ai_task_events
- ai_usage_records

### Versioning
- project_snapshots
- version_changes
- audit_logs

### Development
- git_repositories
- git_branches
- git_commits
- debug_logs
- test_runs
- test_results

### Integration
- mcp_servers
- mcp_permissions
- external_integrations

## 10.3 Important Data Relationships

- One user has many projects.
- One project has many requirements.
- One project has many architecture decisions.
- One project has many design tokens.
- One project has many UI pages.
- One UI page has many UI nodes.
- One UI node may have many interactions.
- One UI node may have multiple backend bindings.
- One project has many AI tasks.
- One AI task may have many execution events.
- One project has many snapshots.
- One project may connect to one or more Git repositories if explicitly supported.

All relations must have documented deletion behavior.

---

# 11. UI DESIGN SYSTEM

## 11.1 Visual Direction

Desktop-native enterprise application.

Karakteristik:
- Professional.
- Clean.
- Compact.
- Technical.
- Minimal visual noise.
- High information density.
- Comfortable for extended sessions.

## 11.2 Color Tokens

| Token | Dark Mode |
|---|---|
| App Background | #0F172A |
| Surface | #1E293B |
| Canvas | #FFFFFF |
| Border | #334155 |
| Primary | #3B82F6 |
| Inspect | #F59E0B |
| Danger | #EF4444 |
| Success | #10B981 |

Light Mode:
- App Background: #F8FAFC.
- Surface: #FFFFFF.
- Canvas: #FFFFFF.
- Text: #0F172A.
- Border: #E2E8F0.

## 11.3 Typography

Font: Inter.

| Element | Size |
|---|---:|
| Page Title | 20px |
| Section Heading | 15px |
| Body | 13px |
| Micro | 11px |

Code, JSON, SQL, dan API menggunakan monospace.

## 11.4 Layout

Main App Shell:
- Sidebar: 240px.
- Header: 48px.
- Workspace: Remaining Width.
- Inspector/Drawer: 380px default.
- Canvas: Flexible.

Panel harus dapat menyesuaikan ukuran jendela.

Minimum window size harus ditentukan melalui usability testing.

## 11.5 Interaction Standards

Semua komponen harus memiliki:
- Hover Feedback.
- Focus Feedback.
- Active Feedback.
- Disabled State.
- Loading State.
- Error State.
- Empty State.

Tidak boleh ada tombol yang hanya dekoratif tanpa fungsi.

---

# 12. AUTHENTICATION & SECURITY

## 12.1 Local Authentication

Single user.

Login lokal wajib tersedia.

Initial Setup:
1. Pengguna membuka aplikasi.
2. Aplikasi menampilkan setup akun pertama.
3. Pengguna menentukan username dan password.
4. Password di-hash menggunakan algoritma password hashing modern.
5. Akun disimpan.
6. Login berikutnya memerlukan autentikasi.

Jangan menanamkan kredensial produksi `tengku/password`.

Jika diperlukan akun demonstrasi, akun tersebut hanya boleh tersedia melalui development seed.

## 12.2 Session

- Session disimpan secara aman.
- Logout menghapus session.
- Session expiration dapat dikonfigurasi.
- Login failure memiliki rate limit.
- Password tidak boleh masuk log.

## 12.3 Data Security

- API Key dienkripsi.
- Database memiliki backup.
- Project data terisolasi.
- File access dibatasi workspace.
- Perintah terminal dikendalikan.
- MCP memiliki authentication.
- Semua tindakan sensitif tercatat.

## 12.4 Privacy

Pengguna harus mengetahui informasi yang dikirim kepada provider cloud.

Jangan mengirim seluruh source code tanpa kebutuhan.

Context Compiler harus menerapkan data minimization.

---

# 13. DEBUGGING & OBSERVABILITY

## 13.1 Debug Engine

Menangkap:
- JavaScript Errors.
- Unhandled Promise Rejections.
- Console Errors.
- Runtime Errors.
- Backend Errors.
- API Errors.
- Test Failures.
- Build Failures.

## 13.2 Error Mapping

Setiap error harus dapat dihubungkan dengan:
- Project ID.
- Page ID.
- Node ID jika tersedia.
- Task ID jika berasal dari AI.
- Timestamp.
- Stack Trace.
- Severity.
- Resolution Status.

## 13.3 AI Fix Workflow

1. Pilih error.
2. MyFlow mengumpulkan konteks.
3. Context Compiler menyusun error report.
4. AI menganalisis.
5. AI mengusulkan perbaikan.
6. Permission Engine memeriksa tindakan.
7. Perubahan diterapkan.
8. Test dijalankan.
9. Hasil ditampilkan.

Jangan otomatis menandai error resolved hanya karena AI menyatakan berhasil.

Error baru dianggap resolved jika verifikasi yang relevan berhasil.

---

# 14. NON-FUNCTIONAL REQUIREMENTS

## 14.1 Performance

Target awal untuk validasi:
- Cold start aplikasi maksimal 5 detik pada perangkat referensi.
- Navigasi halaman internal maksimal 300ms untuk operasi lokal normal.
- Penyimpanan ringan tidak memblokir UI.
- Context compilation harus mendukung operasi asynchronous.
- UI tetap responsif selama streaming AI.
- Log dan event harus menggunakan mekanisme yang tidak menghambat proses utama.

Target harus diuji menggunakan perangkat referensi yang terdokumentasi.

## 14.2 Reliability

- Database transaction.
- Crash recovery.
- Automatic backup.
- Error recovery.
- Graceful shutdown.
- Task state persistence.
- Retry untuk operasi yang aman diulang.
- Idempotency untuk operasi kritis.

## 14.3 Maintainability

- Modular architecture.
- Typed interfaces.
- Dependency injection pada backend.
- Centralized error handling.
- Automated tests.
- Database migration.
- Dependency pinning.
- Structured logging.

## 14.4 Scalability

Walaupun aplikasi single-user, desain database dan service harus mendukung pertumbuhan:
- Banyak proyek.
- Banyak halaman.
- Banyak UI nodes.
- Banyak AI sessions.
- Riwayat versi.
- Banyak execution tasks.

---

# 15. BACKUP & DISASTER RECOVERY

MyFlow harus memiliki:
- Manual Backup.
- Automatic Backup.
- Backup Scheduling.
- Restore.
- Backup Validation.
- Recovery After Crash.

Backup mencakup:
- SQLite Database.
- Project Knowledge.
- Project Metadata.
- MyFlow Configuration.

Source code proyek harus mempunyai strategi backup tersendiri.

Restore harus memiliki preview dan konfirmasi.

Jangan menimpa database aktif sebelum backup dan validasi berhasil.

---

# 16. IMPORT & EXPORT

Format yang didukung:

| Format | Tujuan |
|---|---|
| JSON | Machine-readable context |
| Markdown | Human-readable documentation |
| HTML | Preview/documentation |
| ZIP | Project specification package |
| SQL | Database schema documentation |
| OpenAPI | API contract |
| Git | Source code history |

Export harus dapat memilih:
- Entire Project.
- Requirements.
- Architecture.
- Design System.
- UI/UX.
- Backend.
- AI Context.
- Full Project Knowledge.

Hasil export harus memiliki version dan timestamp.

---

# 17. ACCEPTANCE CRITERIA

## AC-001 — Authentication
- Aplikasi menampilkan setup awal jika belum memiliki akun.
- Login bekerja.
- Login gagal menampilkan pesan yang tepat.
- Logout mengakhiri session.
- Password tidak disimpan plaintext.

## AC-002 — Multi-project
- Pengguna dapat membuat proyek.
- Proyek dapat dibuka kembali.
- Data antarproyek tidak tercampur.
- Proyek dapat diarsipkan dan dipulihkan.

## AC-003 — The Idea
- Empat field utama tersedia.
- Autosave bekerja.
- Data bertahan setelah restart.
- AI dapat membuat draft requirement.
- Draft tidak otomatis menjadi requirement resmi.

## AC-004 — Architecture
- Diskusi tersimpan.
- Keputusan dapat dibuat.
- Keputusan dapat dikunci.
- AI tidak dapat mengubah keputusan locked tanpa persetujuan.

## AC-005 — Design System
- Token dapat dibuat dan diedit.
- Preview mengikuti token.
- Inspector menampilkan komponen yang benar.
- Perubahan menghasilkan versi baru.

## AC-006 — UI/UX
- Canvas dapat merender halaman.
- Semua node mempunyai ID stabil.
- Preview, Inspect, Debug bekerja sesuai definisi.
- UI dapat diubah menggunakan AI.
- Error dapat dipetakan ke node jika sumbernya tersedia.

## AC-007 — Backend Wiring
- Node dapat dihubungkan dengan endpoint.
- Request dan response schema tervalidasi.
- Endpoint tester dapat menjalankan request pada target yang diizinkan.
- Perubahan locked binding memerlukan persetujuan.

## AC-008 — AI Provider
- Provider dapat dikonfigurasi.
- Connection test bekerja.
- Streaming bekerja.
- Error ditangani.
- API Key disimpan aman.

## AC-009 — OpenCode
- MyFlow dapat menghubungkan OpenCode.
- Session dapat dibuat.
- Task dapat dikirim.
- Output dapat dipantau.
- Hasil perubahan dapat diperiksa.
- Permission tetap dikendalikan MyFlow.

## AC-010 — Git
- Repository dapat dideteksi.
- Diff dapat ditampilkan.
- Branch dapat dibuat.
- Commit dapat dilakukan.
- Perubahan pengguna yang belum di-commit dilindungi.

## AC-011 — MCP
- MCP Server dapat dijalankan.
- External agent dapat membaca project context.
- Tool permissions bekerja.
- Perubahan melalui MCP tercatat.

## AC-012 — Versioning
- Snapshot dapat dibuat.
- Diff dapat dilihat.
- Rollback dapat dilakukan.
- Data tidak rusak setelah restore.

## AC-013 — Production Release
- Installer Windows tersedia.
- Aplikasi dapat dijalankan tanpa development environment.
- Database migration berjalan.
- Error log tersedia.
- Backup dan restore bekerja.
- Automated test lulus.
- Tidak ada credential rahasia di dalam build.

---

# 18. TESTING STRATEGY

## Unit Tests
- Context Compiler.
- Permission Engine.
- Repository Layer.
- Validators.
- Git Services.
- Provider Adapters.
- Project Services.

## Integration Tests
- Go + SQLite.
- Wails bindings.
- AI Provider.
- OpenCode Adapter.
- MCP.
- Git.
- Filesystem.
- Backup and Restore.

## End-to-End Tests
- First-time Setup.
- Login.
- Create Project.
- Save Idea.
- Architecture Decision.
- Design Token.
- UI Inspector.
- Backend Binding.
- AI Task.
- Git Commit.
- Version Rollback.
- MCP Connection.

## Security Tests
- Path Traversal.
- Unauthorized File Access.
- Secret Leakage.
- Permission Bypass.
- Invalid MCP Requests.
- SQL Injection.
- Command Injection.
- Session Abuse.

## Release Gate

Build tidak boleh dinyatakan production-ready jika:
- Critical test gagal.
- Data migration gagal.
- Backup restore gagal.
- Permission bypass ditemukan.
- Secret leakage ditemukan.
- Critical security vulnerability belum diselesaikan.

---

# 19. IMPLEMENTATION ROADMAP

Seluruh tahap berikut merupakan tahapan implementasi production product, bukan pembagian MVP dan produk final.

## Phase 0 — Engineering Foundation

Deliverables:
- Repository Setup.
- Wails Application.
- Vue Architecture.
- Go Service Architecture.
- SQLite Migration.
- Logging.
- Error Handling.
- CI Pipeline.
- Coding Standards.
- Architecture Documentation.

Exit Criteria:
Aplikasi dapat dibangun dan dijalankan melalui development dan release build.

## Phase 1 — Core Application

Deliverables:
- Authentication.
- App Shell.
- Sidebar.
- Header.
- Dashboard.
- Multi-project.
- Project Templates.
- Folder Integration.
- Autosave.

Exit Criteria:
Pengguna dapat membuat dan mengelola banyak proyek.

## Phase 2 — Project Knowledge

Deliverables:
- The Idea.
- Requirement Management.
- Architecture Discussion.
- Decision Registry.
- Locked Decision.
- Project Knowledge Engine.

Exit Criteria:
Informasi proyek dapat disimpan, dibaca, dan divalidasi.

## Phase 3 — Design Engineering

Deliverables:
- Design System.
- Design Token.
- Component Registry.
- Canvas.
- UI Node Registry.
- Inspector.
- Preview/Inspect/Debug.
- UX Flow.

Exit Criteria:
Elemen visual dapat dipetakan menjadi konteks terstruktur.

## Phase 4 — Backend Engineering

Deliverables:
- API Registry.
- Backend Wiring.
- Database Schema Mapping.
- Validation Engine.
- Endpoint Tester.
- Error Mapping.

Exit Criteria:
UI node dapat dihubungkan dengan backend specification.

## Phase 5 — AI Intelligence Layer

Deliverables:
- Provider Adapters.
- Model Configuration.
- Context Compiler.
- Response Validator.
- AI Task Engine.
- Permission Engine.
- AI Usage Tracking.

Exit Criteria:
AI dapat menerima konteks yang konsisten dan menghasilkan output tervalidasi.

## Phase 6 — Coding Agent Integration

Deliverables:
- OpenCode Adapter.
- Native Agent.
- Task Management.
- File Operations.
- Terminal Execution.
- Approval Workflow.
- Execution Logs.

Exit Criteria:
Agent dapat melakukan perubahan kode dengan kontrol permission.

## Phase 7 — Git & Versioning

Deliverables:
- Git Integration.
- Branch Management.
- Diff Viewer.
- Commit.
- Snapshot.
- Version Comparison.
- Rollback.

Exit Criteria:
Perubahan kode dan spesifikasi dapat dilacak dan dipulihkan.

## Phase 8 — MCP & External Integration

Deliverables:
- MCP Server.
- MCP Client.
- OpenCode Bidirectional Integration.
- Local API.
- External Context Access.
- Integration Security.

Exit Criteria:
External AI Agent dapat membaca dan mengirimkan informasi melalui kontrak resmi.

## Phase 9 — Production Hardening

Deliverables:
- Performance Optimization.
- Security Audit.
- Recovery.
- Backup.
- Installer.
- Application Signing.
- Release Pipeline.
- Documentation.
- Automated Test Suite.

Exit Criteria:
Semua release gates terpenuhi.

---

# 20. MASTER ENGINEERING RULES FOR GPT-LUNA

Instruksi berikut bersifat wajib bagi coding agent.

## Rule 1 — Read Before Build

Sebelum coding:
- Baca seluruh PRD.
- Baca architecture document.
- Baca database schema.
- Baca coding standards.
- Periksa struktur repository.
- Periksa dependency yang sudah tersedia.

Jangan membuat implementasi berdasarkan asumsi jika dokumentasi sudah tersedia.

## Rule 2 — No Unapproved Architecture Changes

Dilarang:
- Mengganti framework.
- Mengganti database.
- Mengubah struktur inti.
- Menghapus modul.
- Mengubah kontrak API.
- Mengubah locked decision.

Perubahan arsitektur memerlukan persetujuan pengguna.

## Rule 3 — No Fake Functionality

Dilarang membuat:
- Tombol tanpa fungsi.
- Data dummy yang seolah-olah data asli.
- AI response palsu.
- Simulasi sukses tanpa eksekusi.
- Integrasi palsu.
- Status task yang tidak sesuai kondisi sebenarnya.

Mock hanya boleh digunakan dalam development dan testing serta harus diberi label jelas.

## Rule 4 — Implement Complete Features

Setiap fitur harus memiliki:
- UI.
- Business Logic.
- Database Integration jika diperlukan.
- Validation.
- Error Handling.
- Loading State.
- Empty State.
- Permission.
- Tests.
- Documentation.

## Rule 5 — Preserve Existing Work

Sebelum mengubah file:
- Periksa isi file.
- Periksa Git status.
- Identifikasi perubahan pengguna.
- Hindari overwrite.
- Buat backup atau branch sesuai kebutuhan.

## Rule 6 — Verify Everything

Setelah setiap implementasi:
1. Jalankan formatter.
2. Jalankan lint.
3. Jalankan unit tests.
4. Jalankan integration tests yang relevan.
5. Jalankan build.
6. Periksa error log.
7. Periksa hasil implementasi.

Jangan menyatakan fitur selesai jika pengujian belum dilakukan.

## Rule 7 — Report Progress

Setiap fase harus menghasilkan laporan:

- Completed Tasks.
- Modified Files.
- New Files.
- Database Changes.
- Test Results.
- Known Issues.
- Pending Work.
- Architectural Decisions.

## Rule 8 — Stop on Ambiguity

Jika requirement tidak cukup jelas dan memengaruhi:
- Database.
- Architecture.
- Security.
- Data Integrity.
- API Contract.
- User Workflow.

Agent harus berhenti pada bagian tersebut dan meminta keputusan pengguna.

Jangan membuat asumsi yang mengubah desain sistem.

## Rule 9 — Definition of Done

Sebuah task baru boleh berstatus DONE jika:
- Implementasi selesai.
- Acceptance criteria terpenuhi.
- Test relevan berhasil.
- Tidak ada regression yang diketahui.
- Dokumentasi diperbarui.
- Perubahan dapat ditelusuri.

---

# 21. FINAL PRODUCT DEFINITION

MyFlow adalah aplikasi desktop Windows yang menjadikan seluruh proses pengembangan perangkat lunak terstruktur, terhubung, dapat dilacak, dan dapat dieksekusi dengan bantuan AI.

MyFlow bukan sekadar tempat AI menulis kode.

MyFlow adalah tempat AI memahami:
- Apa yang sedang dibangun.
- Mengapa aplikasi tersebut dibangun.
- Bagaimana arsitekturnya.
- Bagaimana desainnya.
- Bagaimana UI bekerja.
- Bagaimana backend terhubung.
- File apa yang harus diubah.
- Keputusan apa yang tidak boleh dilanggar.
- Bagaimana perubahan harus diuji.
- Bagaimana perubahan dapat dipulihkan.

**Ultimate Principle:**

Human defines the intent.  
MyFlow maintains the truth.  
AI understands the context.  
Agent executes the work.  
MyFlow validates the result.

---

**END OF MASTER PRD — VERSION 1.0.0**