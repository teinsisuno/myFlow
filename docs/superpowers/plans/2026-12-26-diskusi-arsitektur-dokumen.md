# Diskusi Arsitektur → 3 Dokumen Berversi — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Diskusi Arsitektur menghasilkan tiga dokumen (Keputusan, Struktur Folder & Modul, Diagram DB) yang direvisi lewat chat AI per tab, difinalkan dengan tombol Setuju, disinkronkan ke tabel arsitektur lama, bisa di-export, digerbang ke Design System, dan bisa di-reset dari The Idea.

**Architecture:** Tabel baru `architecture_documents` (+ versions, messages) menyimpan draft/final per tab dengan aturan versi (naik hanya saat dokumen Final direvisi); konten JSON tervalidasi; saat Setuju dokumen disinkronkan ke `architecture_decisions`/`architecture_modules`/`architecture_diagrams` lewat kolom `doc_key`. AI dipanggil melalui `features.Service` → `tasks.RunAssistantTask` dengan JSON Schema baru. UI `ArchitectureView` memakai panel dokumen baru + chat revisi per tab.

**Tech Stack:** Go 1.x, SQLite (modernc), Wails v2 bindings, Vue 3 + TypeScript + Pinia + Vitest, Playwright, JSON Schema 2020-12 + json-schema-to-typescript.

**Spec:** `docs/superpowers/specs/2026-12-26-diskusi-arsitektur-dokumen-design.md`

## Global Constraints

- Bahasa UI Indonesia default, Inggris via `frontend/src/i18n/en.ts`; semua copy baru masuk `id.ts` dan `en.ts` dengan key sama.
- Tidak ada fitur palsu; semua aksi nyata memanggil backend. Error memakai `apperr` terstruktur (`MF-VAL-400`, `MF-DB-409`, dst.).
- Semua panggilan AI melalui `tasks.RunAssistantTask` agar tercatat di Activity Panel + usage.
- Aturan versi: draft/revisi sebelum Setuju = versi sama; versi baru hanya saat dokumen `final` direvisi dengan perubahan isi. Revisi tanpa perubahan isi tidak menaikkan versi dan tidak menurunkan status `final`.
- Kolom `doc_key` menandai baris milik dokumen. Baris dengan `doc_key=''` tidak boleh diubah/dihapus/diadopsi oleh sinkronisasi.
- Migration ditambahkan sebagai `internal/db/migrations/0016_architecture_documents.sql`; update `docs/database.md`.
- Test frontend Vitest harus dijalankan dari cwd huruf besar: `cd 'G:/uranop.id/myFlow/frontend'`.
- Verifikasi akhir wajib: `pwsh -NoProfile -File ./scripts/verify.ps1` dan `pwsh -NoProfile -File ./scripts/security-check.ps1` lulus.

## Review Focus

- AI mengembalikan konten identik untuk dokumen Final (mis. user hanya bertanya): dokumen harus tetap Final vN, versi tidak naik (test di Task 4).
- Hasil revisi AI tiba setelah dokumen diubah/di-approve/di-reset (stale `baseVersion`): harus gagal `MF-DB-409` tanpa menimpa (Task 4).
- Keputusan `locked` berubah/terhapus atau di-rekey oleh dokumen: Setuju ditolak dan rollback; konten sama tetap boleh (Task 5).
- Nama modul dokumen bentrok dengan baris lama `doc_key=''`: Setuju ditolak dengan pesan jelas, tidak mengadopsi baris lama (Task 5).
- Reset saat ada task AI `queued`/`running`/`waiting_approval`: Reset ditolak, seluruh data arsitektur utuh (Task 6).

---

### Task 1: Migrasi 0016 + update test skema

**Files:**
- Create: `internal/db/migrations/0016_architecture_documents.sql`
- Modify: `internal/db/schema_test.go`
- Modify: `internal/db/migrate_fk_test.go`
- Modify: `docs/database.md`

**Interfaces:**
- Produces: tabel `architecture_documents`, `architecture_document_versions`, `architecture_document_messages`; kolom `doc_key` di `architecture_decisions`/`architecture_modules`/`architecture_diagrams`; kolom `folder_path` di `architecture_modules`; unique partial index `(project_id, doc_key) WHERE doc_key <> ''` di ketiga tabel.

- [ ] **Step 1: Tulis migrasi** `0016_architecture_documents.sql` sesuai §4 spec: `CREATE TABLE architecture_documents` (id, project_id FK cascade, tab CHECK `decisions|structure|db_diagram`, version >=1 default 1, status CHECK `draft|final` default draft, content_json default `'{}'`, created_at, updated_at, approved_at, UNIQUE(project_id,tab)); `architecture_document_versions` (document_id FK cascade, version, content_json, approved_at, UNIQUE(document_id,version)); `architecture_document_messages` (document_id FK cascade, role CHECK `user|assistant`, content, meta_json default `'{}'`, created_at + index document_id, created_at); `ALTER TABLE` menambah `doc_key`/`folder_path`; tiga `CREATE UNIQUE INDEX ... WHERE doc_key <> ''`.
- [ ] **Step 2: Update test yang ada** — di `internal/db/schema_test.go`: tambah 3 tabel baru ke `TestSchemaContainsAllExpectedTables`, ubah `maxVer != 15`/`want 15` menjadi 16 (`TestMigrationsRecorded`). Di `internal/db/migrate_fk_test.go` (`TestMigration0015...`): setelah `d.Migrate` kini menerapkan migrasi 15 dan 16, ubah `applied != 1`/`want 1` menjadi 2; pertahankan assertion FK dan data provider.
- [ ] **Step 3: Tambah assertion skema baru** di `internal/db/schema_test.go` (test baru `TestArchitectureDocumentSchemaObjects`): cek kolom `doc_key` ada di tiga tabel, `folder_path` di `architecture_modules`, partial unique index menolak dua `doc_key='sama'` dalam satu proyek tetapi mengizinkan banyak `doc_key=''`, dan menghapus proyek meng-cascade ketiga tabel dokumen baru.
- [ ] **Step 4: Jalankan test** `go test ./internal/db/...` — Expected: semua PASS.
- [ ] **Step 5: Update `docs/database.md`** menambah deskripsi tabel/kolom 0016 (ikuti gaya seksi yang ada).
- [ ] **Step 6: Commit** `git add internal/db/migrations/0016_architecture_documents.sql internal/db/schema_test.go internal/db/migrate_fk_test.go docs/database.md && git commit -m "feat(db): tabel dokumen arsitektur dan kolom doc_key"`

---

### Task 2: Tipe dokumen + validasi konten

**Files:**
- Create: `internal/architecture/documents_types.go`
- Create: `internal/architecture/documents_content.go`
- Test: `internal/architecture/documents_content_test.go`

**Interfaces:**
- Produces (package `architecture`):
  - const `DocTabDecisions="decisions"`, `DocTabStructure="structure"`, `DocTabDBDiagram="db_diagram"`, `DocStatusDraft="draft"`, `DocStatusFinal="final"`.
  - `type Document struct { ID, ProjectID, Tab string; Version int; Status string; Content json.RawMessage \`json:"content"\`; CreatedAt, UpdatedAt, ApprovedAt string }` (json tags camelCase: `projectId`, `createdAt`, `updatedAt`, `approvedAt`).
  - `type DocumentMessage struct { ID, DocumentID, Role, Content string; Meta map[string]any; CreatedAt string }` (`documentId`, `meta`, `createdAt`).
  - `type RevisionResult struct { Document Document; UserMessage DocumentMessage; AssistantMessage DocumentMessage; TaskID string }` (`taskId`).
  - `type DecisionsDoc { Decisions []DecisionDocItem }`; `DecisionDocItem { Key, Code, Title, Description, Rationale string; Alternatives []string }` (`code,omitempty`).
  - `type StructureDoc { Summary string; Entries []FolderEntry; Modules []StructureModule }`; `FolderEntry { Path, Type, Description string }`; `StructureModule { Key, Name, Folder, Responsibility, Description string; DependsOn []string }` (`dependsOn`).
  - `type DBDiagramDoc { Title, Source, Notes string }`.
  - Internal: `normalizeDocumentContent(tab string, raw json.RawMessage) (canonical []byte, err error)`; `validateDocumentNotEmpty(tab string, canonical []byte) error`.

- [ ] **Step 1: Tulis test gagal** `documents_content_test.go` dengan kasus:
  - decisions valid kanonik: input field terbalik/spasi → output JSON terurut struct, key valid `^[a-z0-9][a-z0-9-]{0,63}$`; key duplikat → `apperr.CodeValInvalid`; `invalid_Key` → invalid; `validateDocumentNotEmpty` decisions kosong → invalid, 1 item valid.
  - structure: path `internal/auth` valid; path `/abs`, `../x`, `a/../b`, duplikat → invalid; `type` selain `folder|file` → invalid; module key duplikat → invalid; nama modul kosong atau duplikat case-insensitive (`Auth`/`auth`) → invalid; `dependsOn` berisi nama tak ada atau diri sendiri → invalid; `entries`/`modules` kosong ditolak `validateDocumentNotEmpty`.
  - db_diagram: `source` diawali `erDiagram` valid; `source: "flowchart TD..."` atau kosong → invalid; title kosong → invalid; `validateDocumentNotEmpty` mewajibkan keduanya.
  - JSON field asing (`{"decisions":[],"extra":1}`) → invalid; raw bukan objek → invalid.
- [ ] **Step 2: Jalankan** `go test ./internal/architecture/ -run 'TestNormalizeDocumentContent|TestValidateDocumentNotEmpty'` — Expected: FAIL (undefined).
- [ ] **Step 3: Implementasi** tipe + validasi. Normalisasi: decode dengan `json.Decoder` `DisallowUnknownFields`, trim string, default array `[]`, key/slug, unique checks, remarshal dengan `json.Marshal` (urutan field struct). Error validasi memakai `errInvalidField(field, msg)` yang sudah ada.
- [ ] **Step 4: Jalankan** `go test ./internal/architecture/ -run 'TestNormalizeDocumentContent|TestValidateDocumentNotEmpty'` — Expected: PASS.
- [ ] **Step 5: Commit** `git add internal/architecture/documents_types.go internal/architecture/documents_content.go internal/architecture/documents_content_test.go && git commit -m "feat(architecture): tipe dan validasi konten dokumen arsitektur"`

---

### Task 3: Penyimpanan dokumen, lazy seeding, daftar pesan

**Files:**
- Create: `internal/architecture/documents.go`
- Test: `internal/architecture/documents_test.go`

**Interfaces:**
- Consumes: Task 2 types + `normalizeDocumentContent`.
- Produces methods:
  - `func (s *Service) GetDocuments(ctx context.Context, projectID string) ([]Document, error)` — ensure + urutan `decisions, structure, db_diagram`.
  - `func (s *Service) GetDocument(ctx context.Context, projectID, tab string) (Document, error)`.
  - `func (s *Service) ListDocumentMessages(ctx context.Context, projectID, tab string) ([]DocumentMessage, error)`.
  - internal `ensureDocuments(ctx, q, projectID) error`.
  - Helper `isValidDocumentTab(tab string) bool`, `marshalDocumentContent(v any) json.RawMessage`.

- [ ] **Step 1: Tulis test gagal** `documents_test.go`:
  - `TestGetDocumentsInitsThreeDrafts`: proyek baru → 3 dokumen, tab berurutan `[decisions,structure,db_diagram]`, version 1, status draft, approvedAt kosong, content valid (`decisions` kosong, `structure` entries/modules `[]`, `db_diagram` `{title:"Diagram Database", source:"", notes:""}`); panggil dua kali → jumlah baris === 3 (idempoten).
  - `TestGetDocumentsSeedsLegacyRows`: seed 2 `architecture_decisions` (ADR-001/002), 1 `architecture_modules`, 1 diagram `source` diawali `erDiagram` dan 1 diagram lain `flowchart`; panggil `GetDocuments` → decisions content memuat kedua item dengan `code` dan key valid; baris DB punya `doc_key` terisi; structure.modules memuat modul; db_diagram memuat diagram ER dan barisnya `doc_key='db_diagram'`; diagram flowchart tetap `doc_key=''`.
  - `TestListDocumentMessagesOrderedAndValidatesTab`: tanpa pesan → `[]`; seed 2 pesan → urut `created_at`; tab invalid → `MF-VAL-400`; proyek tak ada → `MF-DB-404`.
- [ ] **Step 2: Jalankan test** `go test ./internal/architecture/ -run 'TestGetDocuments|TestListDocumentMessages'` — Expected: FAIL.
- [ ] **Step 3: Implementasi** `documents.go`: ensureProject; `ensureDocuments` dalam transaksi membuat dokumen yang belum ada, mengisi `doc_key` legacy (slug judul + potongan id, unik per proyek), menyusun konten sesuai §4 spec lalu menyimpan via `normalizeDocumentContent`; query dokumen & pesan. Seeding diagram ER: cari pertama `WHERE project_id=? AND doc_key='' AND source LIKE 'erDiagram%' ORDER BY created_at ASC, rowid ASC LIMIT 1`.
- [ ] **Step 4: Jalankan test** `go test ./internal/architecture/ -run 'TestGetDocuments|TestListDocumentMessages'` — Expected: PASS.
- [ ] **Step 5: Commit** `git add internal/architecture/documents.go internal/architecture/documents_test.go && git commit -m "feat(architecture): simpan dokumen arsitektur dan inisialisasi dari data lama"`

---

### Task 4: Siklus revisi + versi + sinkronisasi diskusi

**Files:**
- Create: `internal/architecture/documents_revision.go`
- Test: `internal/architecture/documents_revision_test.go`

**Interfaces:**
- Consumes: Task 2/3.
- Produces:
  - `func (s *Service) StartDocumentRevision(ctx context.Context, projectID, tab, message string) (Document, DocumentMessage, error)`
  - `func (s *Service) ApplyDocumentRevision(ctx context.Context, projectID, tab string, baseVersion int, reply string, newContent json.RawMessage, taskID string) (Document, DocumentMessage, error)`
  - `func (s *Service) ApplyDiscussionSync(ctx context.Context, projectID string, updates map[string]json.RawMessage, baseVersions map[string]int) (int, error)`

Aturan kunci (spec §6.2/§6.1): `StartDocumentRevision` memvalidasi tab/pesan (trim wajib, maks 8000 rune), ensure dokumen, menyisipkan pesan user, mengembalikan dokumen saat ini + pesan. `ApplyDocumentRevision` memvalidasi konten; dalam transaksi memeriksa dokumen ada dan `version == baseVersion` (bila tidak → `apperr.New(apperr.CodeDBConflict, "Dokumen berubah saat AI memproses revisi. Coba lagi.")`); bandingkan kanonik dengan `content_json` sekarang; identik → jangan ubah status/versi/content, hanya tambah pesan assistant (`meta: {taskId, changed:false}`); berbeda → bila `status==final` naikkan versi 1, set `status='draft'`, `approved_at=NULL`; update `content_json`,`updated_at`; tambah pesan assistant `meta: {taskId, changed:true}`. `ApplyDiscussionSync`: validasi semua update dulu (tab hanya 3 dikenal, konten valid), baru satu transaksi; tiap tab hanya diupdate bila dokumen `status=='draft'` dan `version==baseVersions[tab]` dan konten berbeda; return jumlah dokumen berubah.

- [ ] **Step 1: Tulis test gagal** `documents_revision_test.go` (gunakan `newTestEnv` + `createProject`):
  - `TestRevisionKeepsVersionWhileDraft`: Start+Apply 2× pada draft v1 dengan konten berbeda → tetap `draft` v1; `ListDocumentMessages` berisi 4 pesan (user/assistant selang-seling), meta assistant `changed:true`; `architecture_document_versions` tetap 0 baris.
  - `TestRevisionOnFinalBumpsVersionOnlyOnce`: approve dokumen v1 dulu (gunakan helper seed SQL final + snapshot atau panggil Approve dari Task 5? Untuk task ini seed manual dokumen final v1), lalu Start+Apply konten baru → `draft` v2; Apply konten baru lagi dengan baseVersion 2 → tetap `draft` v2.
  - `TestRevisionNoopOnFinalStaysFinal` (Review Focus): dokumen final v1, Apply dengan `baseVersion=1` dan konten kanonik identik → hasil tetap `final` v1, `approvedAt` tetap, pesan assistant tercatat `changed:false`.
  - `TestApplyRevisionStaleVersionRejected`: baseVersion salah → `MF-DB-409`, konten dokumen tidak berubah, pesan assistant tidak ditambahkan.
  - `TestStartDocumentRevisionValidatesInput`: pesan kosong / >8000 rune → `MF-VAL-400`; tab invalid → `MF-VAL-400`; Start menyimpan pesan user walau Apply belum dipanggil.
  - `TestApplyDiscussionSyncDraftOnlyAndAllOrNothing`: 3 dokumen draft v1; updates decisions+structure valid → updated=2, versi tetap, content berubah; set dokumen structure final lalu sync struktur berbeda → dilewati; update berisi db_diagram invalid + decisions valid → error dan decisions tidak berubah.
- [ ] **Step 2: Jalankan** `go test ./internal/architecture/ -run 'TestRevision|TestApplyRevision|TestStartDocumentRevision|TestApplyDiscussionSync'` — Expected: FAIL.
- [ ] **Step 3: Implementasi** `documents_revision.go` sesuai Interfaces. Gunakan `s.db.WithTx`, `json.Marshal` kanonik dari `normalizeDocumentContent`; insert pesan dengan `db.NewID()`/`db.NowUTC()`; meta `json.Marshal`.
- [ ] **Step 4: Jalankan** `go test ./internal/architecture/ -run 'TestRevision|TestApplyRevision|TestStartDocumentRevision|TestApplyDiscussionSync'` — Expected: PASS.
- [ ] **Step 5: Commit** `git add internal/architecture/documents_revision.go internal/architecture/documents_revision_test.go && git commit -m "feat(architecture): siklus revisi dokumen dan sinkronisasi diskusi"`

---

### Task 5: Approve + sinkronisasi ke tabel lama

**Files:**
- Create: `internal/architecture/documents_approve.go`
- Test: `internal/architecture/documents_approve_test.go`

**Interfaces:**
- Consumes: Task 2–4.
- Produces:
  - `func (s *Service) ApproveDocument(ctx context.Context, projectID, tab string) (Document, error)`
  - internal `syncDecisionsTx(ctx, tx, projectID, doc Document, docContent DecisionsDoc) error`, `syncModulesTx(...)`, `syncDBDiagramTx(...)`.

Aturan sinkronisasi persis seperti spec §7: decisions match `doc_key → code`; locked unchanged dibiarkan, locked berubah/dihapus/rekey → error `MF-VAL-400` yang menyebut `terkunci` dan kode ADR; item baru dapat `ADR-nnn` berikutnya; item match update status `approved`, `version=doc.Version`, `approved_at=now`; baris managed tak match dihapus; `doc_key=''` tidak disentuh. Modules unique name case-insensitive (validasi Task 2), match `doc_key → name`, konflik nama dengan baris `doc_key=''` → error, upsert `folder_path`, `depends_on_json`. DB diagram upsert `doc_key='db_diagram'`, `kind='mermaid'`. Approve dalam satu transaksi menyimpan snapshot `architecture_document_versions` + dokumen `final` + `approved_at` + audit `architecture.document.approve`; tolak bila status sudah `final` (`MF-VAL-400`) atau konten gagal `validateDocumentNotEmpty`; rollback penuh bila sync gagal.

- [ ] **Step 1: Tulis test gagal** `documents_approve_test.go`:
  - `TestApproveRejectsEmptyAndAlreadyFinal`: dokumen kosong → `MF-VAL-400`; setelah approve valid → status final, approved_at terisi, snapshot `(document_id, version=1)` ada, audit `architecture.document.approve` 1; approve lagi → `MF-VAL-400`.
  - `TestApproveDecisionsSyncsByKeyPreservingIDAndCode`: dokumen decisions berisi 2 item disetujui → 2 baris `architecture_decisions`, kode ADR-001/002, status approved, version dokumen; approve v2 (setelah revisi) yang mengubah title item pertama & menghapus item kedua + menambah item baru → ID+code item pertama tetap, item kedua terhapus, item baru dapat ADR-003. Snapshot versi 1 & 2 ada.
  - `TestApproveDecisionsKeyChangeFallsBackToCode`: item v2 punya `key` baru tetapi `code: "ADR-001"` → ID & code lama dipertahankan, `doc_key` di baris ikut key baru.
  - `TestApproveDecisionsLockedGuard` (Review Focus): seed keputusan locked via Create+Approve+Lock; dokumen memuat item sama → approve sukses tanpa mengubah status locked; dokumen mengubah title / menghapus / rekey item locked → approve gagal `MF-VAL-400` mengandung `terkunci`, status dokumen tetap draft, snapshot tidak bertambah, baris locked utuh.
  - `TestApproveDecisionsLeavesLegacyRowsUntouched`: baris legacy `doc_key=''` + dokumen decisions hanya 1 item → baris legacy tetap, hanya baris managed yang dihapus/diubah.
  - `TestApproveStructureSyncsModules`: approve structure dengan 1 entri folder + 2 modul (dependsOn valid) → baris `architecture_modules` dengan `doc_key`, `folder_path`, `depends_on_json` benar; v2 rename folder/dependsOn + hapus modul → baris diperbarui/dihapus, key/name fallback bila key berubah; entri folder hanya di `content_json` dokumen. Conflict nama modul dengan baris `doc_key=''` → `MF-VAL-400`, rollback (dokumen tetap draft, modul managed lama tidak berubah).
  - `TestApproveDBDiagramUpsertsSingleManagedRow`: approve → 1 baris `architecture_diagrams` `doc_key='db_diagram'`, kind mermaid, title/source cocok; approve v2 → baris sama (ID sama) diupdate; diagram lain tidak tersentuh.
  - `TestApproveFailureRollsBackEverything`: doc draft valid tetapi sync decisions menemui locked conflict → error; documents tetap draft, tidak ada snapshot, tidak ada perubahan tabel lain.
- [ ] **Step 2: Jalankan** `go test ./internal/architecture/ -run 'TestApprove'` — Expected: FAIL.
- [ ] **Step 3: Implementasi** `documents_approve.go`. Ambil id/code existing untuk mapping; gunakan helper `nextDecisionCodeTx` (maks `SUBSTR(decision_code,5)` seperti `CreateDecision`). Untuk locked bila fields sama dan key sama → lewati update; selain itu error. Audit via `audit.Log(ctx, tx, ...)`.
- [ ] **Step 4: Jalankan** `go test ./internal/architecture/ -run 'TestApprove'` — Expected: PASS.
- [ ] **Step 5: Commit** `git add internal/architecture/documents_approve.go internal/architecture/documents_approve_test.go && git commit -m "feat(architecture): finalisasi dokumen dan sinkronisasi ke tabel arsitektur"`

---

### Task 6: Reset + export dokumen

**Files:**
- Create: `internal/architecture/documents_reset.go`
- Modify: `internal/architecture/export.go`
- Modify: `internal/architecture/export_test.go`
- Modify: `app_test.go` (assertion export Markdown di `TestArchitectureBindingsFlow`)
- Test: `internal/architecture/documents_reset_test.go`
- Modify: `docs/architecture.md`, `docs/user-guide.md`

**Interfaces:**
- Consumes: Task 3–5.
- Produces:
  - `func (s *Service) ResetArchitecture(ctx context.Context, projectID string) error`.
  - `type ExportDocument struct { Tab string \`json:"tab"\`; Version int \`json:"version"\`; Status string \`json:"status"\`; ApprovedAt string \`json:"approvedAt"\`; Content json.RawMessage \`json:"content"\` }`; `ExportData` tambah field `ArchitectureDocuments []ExportDocument \`json:"architectureDocuments"\``.
  - internal `listLegacyDiagrams(ctx, projectID) ([]Diagram, error)` (diagram `doc_key=''`).

Reset (spec §8): ensureProject; cek `SELECT COUNT(*) FROM ai_tasks WHERE project_id=? AND status IN ('queued','running','waiting_approval')` → >0 return `MF-VAL-400` "Masih ada task AI berjalan untuk proyek ini."; dalam transaksi hapus `architecture_document_messages`, `architecture_document_versions`, `architecture_documents`, `architecture_chats`, `architecture_decisions`, `architecture_modules`, `architecture_diagrams`, `ai_proposals WHERE project_id=? AND proposal_type IN ('decision','architecture_diagram')`, `knowledge_index WHERE project_id=? AND entity_type=?` (`knowledge.EntityDecision`); tulis audit `architecture.reset`; jangan sentuh `project_ideas`/requirements/tabel lain.

Export: `ExportArchitecture` memanggil `GetDocuments` (agar dokumen terinisialisasi) dan mengisi `ArchitectureDocuments`; JSON mempertahankan field lama; Markdown: hapus render lama untuk decisions/modules/diagrams, tambah bagian `## Dokumen Arsitektur` (satu subseksi per tab: status/versi/approvedAt + isi: keputusan dengan kode/key, struktur folder + modul, blok mermaid Diagram DB) dan `## Diagram Lain` hanya bila `listLegacyDiagrams` tidak kosong; bagian stack/workspace/database schema/API tetap.

- [ ] **Step 1: Tulis test gagal reset** `documents_reset_test.go`:
  - `TestResetArchitectureClearsAllAndKeepsIdea`: seed project_ideas + 2 chat + 3 dokumen (1 final + snapshot + pesan) + decisions/modules/diagrams + `ai_proposals` tipe decision & tipe design_patch + knowledge_index decision; panggil Reset → semua tabel arsitektur/proposal arsitektur/knowledge decision kosong; project_ideas tetap; proposal design_patch tetap; audit `architecture.reset` 1; `GetDocuments` setelah reset membuat 3 draft v1 kosong.
  - `TestResetRejectsActiveAITask` (Review Focus): seed baris `ai_tasks` status `queued` (dan kasus `running`) untuk proyek → Reset `MF-VAL-400`; seluruh data dokumen/decision tetap.
  - `TestResetIsolatesProjects`: data proyek lain tidak terhapus.
- [ ] **Step 2: Update/tambah test export** di `export_test.go` (ganti assertion Markdown lama): dokumen berisi keputusan (final v1), struktur (draft v1), diagram DB (final v1) + 1 diagram legacy `flowchart` → JSON punya `architectureDocuments` length 3 + field lama `decisions`/`modules`/`diagrams`; Markdown memuat `## Dokumen Arsitektur`, status/versi tiap dokumen, judul keputusan, path folder, nama modul, blok mermaid `erDiagram`, `## Diagram Lain` memuat flowchart, dan tidak lagi menduplikasi heading lama `## Keputusan Arsitektur`/`## Modul`/`## Diagram`.
- [ ] **Step 3: Jalankan** `go test ./internal/architecture/ -run 'TestReset|TestExport'` — Expected: FAIL.
- [ ] **Step 4: Implementasi** reset + export + render Markdown.
- [ ] **Step 5: Jalankan** `go test ./internal/architecture/...` — Expected: semua PASS (termasuk test lama). Sesuaikan assertion export lama di `app_test.go` (`TestArchitectureBindingsFlow`) ke heading Markdown baru agar suite app tetap hijau.
- [ ] **Step 6: Update dokumentasi** `docs/architecture.md` (bagian baru alur dokumen berversi) dan `docs/user-guide.md` (langkah Diskusi Arsitektur baru) mengikuti gaya dokumen.
- [ ] **Step 7: Commit** `git add internal/architecture/documents_reset.go internal/architecture/documents_reset_test.go internal/architecture/export.go internal/architecture/export_test.go docs/architecture.md docs/user-guide.md && git commit -m "feat(architecture): reset diskusi dan export dokumen arsitektur"`

---

### Task 7: JSON Schema AI + kontrak TypeScript

**Files:**
- Create: `internal/ai/schemas/architecture_decisions_doc.schema.json`
- Create: `internal/ai/schemas/architecture_structure_doc.schema.json`
- Create: `internal/ai/schemas/architecture_db_diagram_doc.schema.json`
- Create: `internal/ai/schemas/architecture_discussion_sync.schema.json`
- Create: `internal/ai/schemas/architecture_decisions_revision.schema.json`
- Create: `internal/ai/schemas/architecture_structure_revision.schema.json`
- Create: `internal/ai/schemas/architecture_db_diagram_revision.schema.json`
- Modify: `internal/ai/schemas/schemas_test.go`
- Modify: `scripts/gen-contracts.mjs`

**Interfaces:**
- Produces nama schema untuk `validator.GenerateStructured`: `architecture_discussion_sync`, `architecture_decisions_revision`, `architecture_structure_revision`, `architecture_db_diagram_revision`; konten dokumen sesuai spec §5. Key pattern `^[a-z0-9][a-z0-9-]{0,63}$`; `alternatives`/`entries`/`modules`/`dependsOn` array; field wajib sesuai spec (`decisions` doc wajib key,title,description,rationale,alternatives; optional code; structure wajib summary,entries,modules; entry wajib path,type enum folder/file,description; module wajib key,name,folder,responsibility,description,dependsOn; db wajib title,source,notes).
- Discussion sync shape: `{ "reply": string(max 4000), "documents": { "decisions": <DecisionsDoc>, "structure": <StructureDoc>, "db_diagram": <DBDiagramDoc> } }` (pakai `$defs` + `$ref` internal file). Revision shape tiap tab: `{ "reply": string(max 4000), "document": <Doc tab> }`.
- `scripts/gen-contracts.mjs` TYPE_NAMES tambah mapping nama ramah (`architecture_decisions_doc: 'ArchitectureDecisionsDoc'`, dst).

- [ ] **Step 1: Tulis 7 schema JSON** valid draft 2020-12, `additionalProperties:false` di semua objek.
- [ ] **Step 2: Update `schemas_test.go`**: `TestNamesCompleteAndSorted` expected list 16 nama terurut; tambah `TestArchitectureSchemasValidateMinimalAndRejectExtra` (validasi minimal masing-masing schema dan tolak field asing/key invalid).
- [ ] **Step 3: Jalankan** `go test ./internal/ai/schemas/...` — Expected: PASS.
- [ ] **Step 4: Generate kontrak** `cd 'G:/uranop.id/myFlow/frontend' && npm run gen:contracts` — Expected: file TS baru muncul di `frontend/src/generated/contracts/`; cek `npm run check:contracts` lulus.
- [ ] **Step 5: Commit** `git add internal/ai/schemas scripts/gen-contracts.mjs frontend/src/generated/contracts && git commit -m "feat(ai): kontrak JSON Schema dokumen arsitektur"`

---

### Task 8: Integrasi AI — sync otomatis diskusi + revisi per tab

**Files:**
- Create: `internal/ai/features/architecture_documents.go`
- Modify: `internal/ai/features/architecture.go` (`ChatSend` memanggil sync; `ChatResult` di `types.go` tambah `DocsSyncError string \`json:"docsSyncError,omitempty"\``)
- Modify: `internal/ai/features/types.go`
- Test: `internal/ai/features/architecture_documents_test.go`
- Modify: `internal/ai/features/features_test.go` (test `ChatSend` lama mengharapkan 1 task → sesuaikan dengan mock balasan kedua untuk sync)

**Interfaces:**
- Consumes: Task 4 (`ApplyDiscussionSync`, `StartDocumentRevision`, `ApplyDocumentRevision`), Task 7 schemas, existing `RunAssistantTask`.
- Produces on `*features.Service`:
  - `func (s *Service) ReviseArchitectureDocument(ctx context.Context, projectID, tab, message string) (*architecture.RevisionResult, error)`
  - internal `func (s *Service) syncArchitectureDocuments(ctx context.Context, projectID string) string` (string kosong = sukses; berisi pesan error warning bila gagal)
  - internal `func architectureRevisionSchema(tab string) (string, error)`.
- `ChatSend` setelah assistant msg + audit: `syncErr := s.syncArchitectureDocuments(ctx, projectID)` lalu `ChatResult.DocsSyncError = syncErr`; ChatSend tetap sukses meski sync gagal (warning).
- Prompt sync & revisi menyertakan JSON konteks eksplisit `{"documents": {...}, "locked_decisions": [{"code","title"}], "discussion"|"tab_messages": [{"role","content"}]}`; `RunAssistantTask` menambahkan `Konteks proyek (JSON)` otomatis. Task type: sync `"architecture_document_sync"`, revisi `"architecture_document_revision"`.

- [ ] **Step 1: Tulis test gagal** menggunakan `mockProvider` yang sudah ada:
  - `TestChatSendSyncsDraftDocuments`: mock reply 1 = balasan chat streaming; reply 2 = JSON sync valid `{"reply":"ok","documents":{"decisions":{"decisions":[{"key":"sqlite","title":"SQLite","description":"lokal","rationale":"ringan","alternatives":[]}]},"structure":{"summary":"","entries":[{"path":"internal","type":"folder","description":"kode"}],"modules":[{"key":"core","name":"Core","folder":"internal","description":"","responsibility":"inti","dependsOn":[]}]},"db_diagram":{"title":"DB","source":"erDiagram\n  A ||--o{ B : has","notes":""}}}`. Panggil `ChatSend` → `DocsSyncError==""`; `GetDocuments` 3 draft v1 terisi sesuai data; tugas tercatat: 1 `architecture_chat` + 1 `architecture_document_sync`, usage mencakup 2 request; chat messages tetap 2.
  - `TestChatSendDoesNotTouchFinalDocument`: approve decisions dulu (buat konten lalu panggil `arch.ApproveDocument`), lalu sync mengembalikan decisions berbeda + structure valid → decisions tetap final v1 konten lama; structure berubah draft.
  - `TestChatSendSyncFailureReturnsWarning`: mock reply 2 = teks non-JSON (validator retry menghabiskan kuota; siapkan reply invalid 3×) → `ChatSend` sukses, `DocsSyncError != ""`, dokumen tidak berubah.
  - `TestReviseArchitectureDocumentUpdatesDraft`: siapkan dokumen decisions draft v1; configure mock reply JSON `{"reply":"Ditambah REST","document":{"decisions":[...]}}`; panggil `ReviseArchitectureDocument(ctx, project, DocTabDecisions, "tambah REST")` → result Document versi 1 draft konten bertambah; UserMessage & AssistantMessage tersimpan; task `architecture_document_revision` completed; usage bertambah. Test juga untuk tab structure & db_diagram (schemaName sesuai mapping; tab invalid → `MF-VAL-400` tanpa memanggil AI).
  - `TestReviseFinalDocumentBumpsOnChangeOnly`: buat dokumen final v1; mock reply pertama konten identik → hasil final v1; mock reply kedua konten berubah → hasil draft v2.
  - `TestReviseInvalidOutputLeavesDocUnchanged`: mock selalu output invalid → error, dokumen/versi tidak berubah, pesan user tetap tersimpan (via `ListDocumentMessages`), tidak ada assistant msg.
  - `TestSyncPromptIncludesLockedDecisions`: seed keputusan locked; periksa `mock.bodies` permintaan kedua (sync) memuat kode/title locked di prompt; periksa task request prompt/instruction melalui fake? Pakai mock.bodies dan pastikan string code ada (mockProvider merekam body chat completions).
- [ ] **Step 2: Jalankan** `go test ./internal/ai/features/ -run 'TestChatSendSync|TestChatSendDoesNotTouch|TestChatSendSyncFailure|TestRevise'` — Expected: FAIL.
- [ ] **Step 3: Implementasi** `architecture_documents.go` + ubah `ChatSend`/`ChatResult`. Parse `res.Data` dengan helper `toMap`/`asString` existing; untuk docs map gunakan `json.Marshal` ke `json.RawMessage`; baseVersions diambil dari `GetDocuments` sebelum sync. Revisi: `StartDocumentRevision` → prompt → `RunAssistantTask` → parse `reply` + `document` → `ApplyDocumentRevision`. Error `MF-AI-INVALID_OUTPUT` bila `!res.OK`.
- [ ] **Step 4: Sesuaikan test lama**: di `features_test.go` test chat arsitektur sekarang membutuhkan 2 balasan mock (chat + sync); tambahkan reply sync valid atau invalid agar ekspektasi `DocsSyncError`; perbarui jumlah task/usage menjadi 2 bila ai berjalan tanpa error. Jalankan `go test ./internal/ai/features/...` — Expected: PASS.
- [ ] **Step 5: Commit** `git add internal/ai/features && git commit -m "feat(ai): sinkronisasi dokumen arsitektur dan revisi per tab"`

---

### Task 9: Binding Wails + test aplikasi

**Files:**
- Modify: `app.go`
- Modify: `app_test.go`
- Generated (via Wails): `frontend/wailsjs/go/main/App.d.ts`, `App.js`, `models.ts`

**Interfaces:**
- Produces App bindings:
  - `ArchitectureDocumentsGet(projectID string) ([]architecture.Document, error)` via `protectedArchitecture` → `svc.GetDocuments`.
  - `ArchitectureDocumentMessagesList(projectID, tab string) ([]architecture.DocumentMessage, error)` via `protectedArchitecture` → `svc.ListDocumentMessages`.
  - `ArchitectureDocumentApprove(projectID, tab string) (architecture.Document, error)` via `protectedArchitecture` → `svc.ApproveDocument`.
  - `ArchitectureReset(projectID string) error` via `protectedArchitecture` → `svc.ResetArchitecture`.
  - `ArchitectureExportSave(projectID, format string) (string, error)` via `protectedArchitecture`: panggil `ExportArchitecture`, `a.saveFileDialog("Simpan Export Arsitektur", out.Filename, []runtime.FileFilter{{DisplayName:"Export Arsitektur", Pattern:"*"+filepath.Ext(out.Filename)}})`, bila kosong return `"", nil`, tulis `os.WriteFile(target, []byte(out.Content), 0o600)`, return target (error tulis → `apperr.New(apperr.CodeExportInvalid, "Gagal menulis file export arsitektur.")`).
  - `ArchitectureDocumentRevise(projectID, tab, message string) (architecture.RevisionResult, error)` via `protectedFeatures` → `svc.ReviseArchitectureDocument`; error if result nil.
- Semua memakai pola existing di `app.go` (`runBinding`, `failBinding`).

- [ ] **Step 1: Tulis test gagal** di `app_test.go`:
  - `TestArchitectureDocumentBindingsFlow` (setup auth seperti test arsitektur yang ada): panggil `ArchitectureDocumentsGet` → 3 draft v1; seed konten via direct revision? easiest: directly update DB content_json with valid decisions doc & call `ArchitectureDocumentApprove(p, "decisions")` → final v1; `ArchitectureDocumentMessagesList(p,"decisions")` awalnya `[]`; seed message validate list; `ArchitectureReset(p)` → `ArchitectureDocumentsGet` kembali 3 draft v1 kosong.
  - `TestArchitectureExportSaveWritesFile`: stub `app.saveDialog = func(defaultName string, filters []runtime.FileFilter) (string, error) { return filepath.Join(t.TempDir(), defaultName), nil }`; seed project + document; panggil `ArchitectureExportSave(p, "markdown")` → path file ada, isi memuat `## Dokumen Arsitektur`; panggil lagi dengan stub return `""` → hasil `""` tanpa error.
  - `TestArchitectureDocumentBindingsRequireAuth`: tambah binding baru ke slice test auth yang ada (`TestBindingsRequireAuth...` daftar `{name, call}`) untuk `ArchitectureDocumentsGet`, `ArchitectureDocumentMessagesList`, `ArchitectureDocumentRevise`, `ArchitectureDocumentApprove`, `ArchitectureReset`, `ArchitectureExportSave` → `MF-AUTH-401` sebelum setup.
- [ ] **Step 2: Jalankan** `go test . -run 'TestArchitectureDocument|TestArchitectureExportSave'` — Expected: FAIL.
- [ ] **Step 3: Implementasi binding** di `app.go` (letak dekat binding arsitektur yang ada; pastikan import `os` bila belum ada).
- [ ] **Step 4: Regenerate binding Wails** — `cd G:\uranop.id\myFlow; $env:Path = "$env:USERPROFILE\go\bin;C:\msys64\ucrt64\bin;$env:Path"; wails generate module` (atau `wails build` bila generate module tidak tersedia) — Expected: `App.js/App.d.ts/models.ts` memuat fungsi/tipe baru.
- [ ] **Step 5: Jalankan** `go test . -run 'TestArchitectureDocument|TestArchitectureExportSave|TestBindingsRequireAuth'` — Expected: PASS.
- [ ] **Step 6: Commit** `git add app.go app_test.go frontend/wailsjs && git commit -m "feat(app): binding dokumen arsitektur dan simpan export"`

---

### Task 10: Komponen `ArchitectureDocumentPanel.vue` + `ExportPanel` + `ChatPanel`

**Files:**
- Create: `frontend/src/components/architecture/ArchitectureDocumentPanel.vue`
- Test: `frontend/src/components/architecture/ArchitectureDocumentPanel.spec.ts`
- Modify: `frontend/src/components/architecture/ExportPanel.vue`
- Modify: `frontend/src/components/architecture/ExportPanel.spec.ts`
- Modify: `frontend/src/components/architecture/ChatPanel.vue`
- Modify: `frontend/src/components/architecture/ChatPanel.spec.ts`
- Modify: `frontend/src/i18n/id.ts`, `frontend/src/i18n/en.ts`

**Interfaces:**
- Props `ArchitectureDocumentPanel`: `{ projectId: string; doc: architecture.Document; messages: architecture.DocumentMessage[]; lockedDecisions: architecture.Decision[]; loading: boolean; error: string | null }`; emits `changed`, `retry`.
- Panel memanggil binding: `ArchitectureDocumentRevise(projectId, doc.tab, text)`, `ArchitectureDocumentApprove(projectId, doc.tab)`, `DecisionsUnlock(projectId, id)`. Expose data attributes: `[data-doc-panel]`, `[data-doc-status]`, `[data-doc-version]`, `[data-action="approve-doc"]`, `[data-doc-revise-input]`, `[data-action="revise-doc"]`, `[data-doc-message]`, `[data-action="unlock-decision"]`, `[data-doc-mermaid]`.
- Panel menampilkan badge `Draft vN` / `Final vN` (data-doc-status berisi `draft|final`), tombol Setuju disabled bila busy atau konten kosong (helper `isDocEmpty(doc)` cek minimal: decisions length>=1; structure entries>=1 && modules>=1; db title && source startsWith `erDiagram`), daftar pesan revisi, input + tombol kirim; error `role="alert"`; locked banner untuk tab decisions berisi tombol Buka kunci per item.
- `ExportPanel`: tambah tombol `data-export-save="markdown"` dan `data-export-save="json"` memanggil `ArchitectureExportSave`; tampilkan path tersimpan (`data-export-saved`) atau tetap diam bila dibatalkan.
- `ChatPanel`: hapus tombol/emit `decision-from-message`; tangkap hasil `ArchitectureChatSend`, bila `res.docsSyncError` tampil `<p data-chat-sync-warning role="status">` dengan pesan error + i18n `architecture.chat.syncWarning`; bersihkan saat kirim berikutnya.
- i18n baru (minimal): `architecture.tabs.decisions`, `.structure`, `.dbDiagram`, `.export`; `architecture.doc.{draft,final,approve,approveHint,revising,revisionPlaceholder,revisionSend,revisionEmpty,unlock,lockedBanner,emptyLabel,...}`; keys render content; `architecture.reset.*`; `architecture.continue.*`; `architecture.export.save*`; `architecture.chat.syncWarning`. Semua ada di `id.ts` dan `en.ts`.

- [ ] **Step 1: Tulis test gagal**:
  - `ArchitectureDocumentPanel.spec.ts`: mock bindings; render draft decisions doc dengan 2 item → badge `Draft v1`, tombol Setuju enabled; doc kosong → Setuju disabled; klik Setuju memanggil `ArchitectureDocumentApprove(projectId, tab)` lalu emit `changed`; kirim revisi → `ArchitectureDocumentRevise` dipanggil dengan teks, emit changed, input dikosongkan; error binding tampil `role=alert`; doc final → badge `Final v2`, tombol Setuju disabled (atau tidak ada); render structure (entries path + module name + dependsOn) dan db_diagram (`data-doc-mermaid` memuat `erDiagram`); lockedDecisions banner tampil di tab decisions dan klik unlock memanggil `DecisionsUnlock` + emit changed.
  - `ExportPanel.spec.ts`: tombol simpan markdown memanggil `ArchitectureExportSave('p1','markdown')`, path tampil di `[data-export-saved]`; cancel path `''` tidak menampilkan error.
  - `ChatPanel.spec.ts`: hapus assertion tombol `decision-from-message`; tambah test `ArchitectureChatSend` mengembalikan `{docsSyncError:'sync gagal'}` → peringatan `[data-chat-sync-warning]` tampil; kirim berikutnya dengan warning kosong menghapus peringatan.
- [ ] **Step 2: Jalankan** `cd 'G:/uranop.id/myFlow/frontend' && npx vitest run src/components/architecture/ArchitectureDocumentPanel.spec.ts src/components/architecture/ExportPanel.spec.ts src/components/architecture/ChatPanel.spec.ts` — Expected: FAIL.
- [ ] **Step 3: Implementasi** komponen + i18n. Gunakan kelas Tailwind/token `mf-*` yang sudah ada, `ModalDialog` bila diperlukan untuk konfirmasi unlock? Spec cukup tombol unlock di banner (boleh langsung dengan tombol konfirmasi kecil inline seperti pola delete panel lama). Pastikan aksesibilitas label/role.
- [ ] **Step 4: Jalankan test** command Step 2 — Expected: PASS.
- [ ] **Step 5: Commit** `git add frontend/src/components/architecture frontend/src/i18n && git commit -m "feat(frontend): panel dokumen arsitektur, revisi chat, dan simpan export"`

---

### Task 11: Integrasi `ArchitectureView` + gate Design System + reset

**Files:**
- Modify: `frontend/src/views/ArchitectureView.vue`
- Modify: `frontend/src/views/ArchitectureView.spec.ts`
- Possibly modify: `frontend/src/i18n/id.ts`, `en.ts` (key lanjutan/reset yang belum dibuat di Task 10)

**Interfaces:**
- Consumes: Task 10 components; bindings `ArchitectureDocumentsGet`, `ArchitectureDocumentMessagesList`, `ArchitectureReset`, `DecisionsList`, `ArchitectureMessagesList`.
- Right tabs: `decisions`, `structure`, `db_diagram`, `export`; default `decisions`. Hapus state/tab AI lama (`archAi*`, `aiProposals`, `decisionDraft`, `onDecisionFromMessage`, import `ArchitectureAiGenerate`, `DecisionsList/ModulesList/DiagramsList` load lama; `DecisionsList(projectId,'locked')` tetap dipakai untuk locked banner).
- Load: `loadCollections` → Promise.all `ArchitectureMessagesList(projectId,'')`, `ArchitectureDocumentsGet(projectId)`, `DecisionsList(projectId,'locked')`; active doc tab messages via `ArchitectureDocumentMessagesList(projectId, activeTab)` (reload saat tab berubah; export tab tidak perlu).
- Reset: tombol `data-action="reset-architecture"` → buka `ModalDialog` konfirmasi (judul/deskripsi i18n, tombol `data-action="confirm-reset"`), panggil `ArchitectureReset(projectId)`, error ditampilkan di modal, sukses tutup + reload semua; tombol disabled saat `resetting` atau ada aksi? setidaknya saat reset.
- Gate: hitung `finalCount = documents.filter(d => d.status === 'final').length`; tombol `data-action="continue-design-system"` disabled bila `finalCount !== 3 || documents.length !== 3`; label memuat `{{ finalCount }}/3` (i18n placeholder); klik `router.push({ name: 'design-system' })` (gunakan `useRouter`); tampil hint i18n bahwa semua dokumen harus final.

- [ ] **Step 1: Update test** `ArchitectureView.spec.ts`: ganti mock binding ke set baru; fixture `doc(tab,{version,status,content})`; test:
  - tab kanan berurutan `[decisions,structure,db_diagram,export]`; default decisions; klik structure/db_diagram memanggil `ArchitectureDocumentMessagesList` dengan tab benar; export merender ExportPanel.
  - `ArchitectureDocumentsGet` mengembalikan 3 draft → tombol Lanjut disabled dan menampilkan `0/3 final`; ubah 3 final → enabled; klik memanggil router push `design-system` (mock `vue-router` `useRouter` atau pasang router memory).
  - Reset: klik `reset-architecture` → modal tampil; batal tidak memanggil `ArchitectureReset`; konfirmasi memanggil `ArchitectureReset('p1')` lalu reload documents/messages.
  - Peringatan loading/error existing tetap lulus; `ChatPanel` menerima messages; tidak ada lagi tab AI/badge.
- [ ] **Step 2: Jalankan** `cd 'G:/uranop.id/myFlow/frontend' && npx vitest run src/views/ArchitectureView.spec.ts` — Expected: FAIL.
- [ ] **Step 3: Implementasi** `ArchitectureView.vue` sesuai Interfaces (pertahankan pola `requestSeq` untuk proyek berpindah; pastikan tab export tetap ada).
- [ ] **Step 4: Jalankan** `npx vitest run src/views/ArchitectureView.spec.ts src/components/architecture` — Expected: PASS (jika komponen lama tetap dites, dibiarkan lulus).
- [ ] **Step 5: Commit** `git add frontend/src/views/ArchitectureView.vue frontend/src/views/ArchitectureView.spec.ts frontend/src/i18n && git commit -m "feat(frontend): integrasi dokumen arsitektur, reset, dan lanjut ke Design System"`

---

### Task 12: E2E, mock Wails, dokumentasi akhir, verifikasi penuh

**Files:**
- Modify: `frontend/e2e/wails-mock.ts`
- Modify: `frontend/e2e/architecture.spec.ts`
- Modify: `frontend/e2e/ai-features.spec.ts`
- Modify: relevant docs (`docs/architecture.md`, `docs/user-guide.md`, `docs/database.md`) if not already updated
- Modify: `docs/sesi/STATUS.md`? Hanya bila pola repo mengharuskan catatan pasca-rilis; minimal tidak perlu sesi baru.

**Interfaces:**
- Mock state per project: documents (3) with content/status/version/approvedAt, documentMessages map, locked decisions; bindings baru mensimulasikan aturan versi (revisi final menaikkan versi; no-op tetap final), approve mengubah status + mengisi decisions/modules/diagrams mock, reset mengosongkan arch state project (idea tetap), export markdown/json menyertakan `## Dokumen Arsitektur`, save returns fake path. `ArchitectureChatSend` mengisi 3 draft doc dari balasan mock agar alur diskusi→dokumen terlihat.

- [ ] **Step 1: Update `wails-mock.ts`** implement binding baru + perilaku; pastikan `DecisionsList`/`ModulesList`/`DiagramsList` konsisten dengan data hasil approve.
- [ ] **Step 2: Tulis ulang `architecture.spec.ts`** untuk alur baru: buka `/#/architecture`, kirim chat → 3 tab dokumen terisi draft v1; buka tab Keputusan → lihat item; kirim revisi chat di tab → konten berubah tetap Draft v1; klik Setuju → Final v1; ulangi Setuju untuk 3 tab → tombol Lanjut enabled `3/3 final`; klik → URL `/#/design-system`; kembali ke architecture; export Markdown memuat `## Dokumen Arsitektur`; klik Reset → modal → batal lalu konfirmasi → chat & dokumen bersih (draft v1 kosong), The Idea tetap; reload persist state mock.
- [ ] **Step 3: Update `ai-features.spec.ts`** bagian arsitektur: hapus langkah "Jadikan Keputusan"/tab AI lama; ganti dengan verifikasi chat memicu sinkronisasi mock dan dokumen tab terisi; pastikan tidak ada selector lama yang hilang.
- [ ] **Step 4: Jalankan E2E** `cd 'G:/uranop.id/myFlow/frontend' && npx playwright test e2e/architecture.spec.ts e2e/ai-features.spec.ts` — Expected: PASS.
- [ ] **Step 5: Jalankan verifikasi penuh** `cd G:\uranop.id\myFlow; pwsh -NoProfile -File .\scripts\verify.ps1` lalu `pwsh -NoProfile -File .\scripts\security-check.ps1` — Expected: keduanya `SEMUA VERIFIKASI LULUS`/exit 0 (Go tests, Vitest, Playwright, wails build, security check). Perbaiki regresi yang muncul sebelum lanjut.
- [ ] **Step 6: Perbarui dokumentasi yang tersisa** bila belum sinkron dengan implementasi final (terutama `docs/architecture.md` bagian binding/AI, `docs/database.md`, `docs/user-guide.md`).
- [ ] **Step 7: Commit** `git add frontend/e2e docs && git commit -m "test(e2e): alur dokumen arsitektur berversi, reset, dan gate Design System"`

---

## Self-review ringkas sebelum eksekusi

- Cakupan spec: migrasi/tabel (T1), konten & validasi (T2), seeding/messages (T3), versi/no-op/sync draft (T4), Setuju/sync/locked/conflict (T5), reset/export (T6), schema kontrak (T7), AI sync & revisi (T8), binding termasuk export save (T9), komponen dokumen/export/chat (T10), view/tab/reset/gate (T11), E2E + verifikasi penuh (T12).
- Review Focus tiap poin punya test: no-op final (T4), stale version (T4), locked (T5), module name conflict legacy (T5), reset active task (T6).
- Tipe dan nama method konsisten di semua task (`GetDocuments`, `StartDocumentRevision`, `ApplyDocumentRevision`, `ApplyDiscussionSync`, `ApproveDocument`, `ResetArchitecture`, `ReviseArchitectureDocument`, `ArchitectureExportSave`).
