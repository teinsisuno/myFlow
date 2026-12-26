# Convert Proyek Lama ke MyFlow — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fitur Convert: pengguna bisa `git clone` repo, menyalin folder, atau memakai folder proyek lama sebagai proyek MyFlow baru, lalu AI menganalisis kode, menambah pointer ke file sumber, dan membuat dokumen (The Idea, 3 dokumen Arsitektur draft, Design System, UI/UX, Backend).

**Architecture:** Paket baru `internal/convert` mengorkestrasi: `projects.Service` (validasi folder + marker + scan), `gitx.Service.Clone`, dan `tasks.Manager.RunAssistantTask` dengan 7 JSON Schema `convert_*` baru. Hasil ditulis lewat service domain yang ada (`idea`, `architecture.ApplyConvertedDraft`, `design`, `uiux`, `backend`); pointer di tabel `source_pointers`; state di `project_conversions` + `convert_steps`. Job latar belakang di goroutine dengan event Wails `convert:progress`. Frontend: rute `/convert`, `ConvertView` + store Pinia + entri Dashboard/Sidebar.

**Tech Stack:** Go 1.x, SQLite (modernc), Wails v2, Vue 3 + TS strict + Pinia + Tailwind v4, Vitest, Playwright, JSON Schema 2020-12.

**Spec:** `docs/superpowers/specs/2026-12-26-convert-proyek-design.md`

## Global Constraints

- Branch kerja: `sesi_21_convert_proyek` (sudah ada; spec sudah di-commit).
- Error lintas binding wajib `*apperr.Error`; kode yang ada saja: `MF-VAL-400`, `MF-DB-404`, `MF-DB-409`, `MF-FS-*`, `MF-GIT-*`, `MF-AI-CONFIG`, `MF-AI-INVALID_OUTPUT`. Pesan error berbahasa Indonesia.
- Binding publik di `*App` hanya lewat `a.protected(...)`; tanpa business logic di `app.go`.
- Semua panggilan AI hanya lewat `tasks.Manager.RunAssistantTask`; schema AI di-embed dari `internal/ai/schemas/*.schema.json`; setelah menambah schema jalankan `cd frontend && npm run gen:contracts` (jangan edit `frontend/src/generated/contracts` manual).
- Binding Wails generated: jangan edit `frontend/wailsjs` manual; regenerate dengan `wails generate module` (PATH: `%USERPROFILE%\go\bin`).
- Path workspace wajib lewat validasi `projects` + `internal/fspath` (junction-aware); salin/baca digest tidak mengikuti symlink/junction.
- Bahasa UI Indonesia default + Inggris (`frontend/src/i18n/id.ts` dan `en.ts`, key identik). Styling hanya token/kelas `mf-*` (tanpa hex hardcode). Ikon Boxicons.
- Tidak ada fitur palsu; tidak ada auto-approve dokumen/endpoint.
- Test frontend dijalankan dari cwd huruf besar: `cd 'G:/uranop.id/myFlow/frontend' && npm run test:unit -- --run ...`.
- Commit per task memakai pesan `<area>: <ringkasan>` dan trailer `Co-Authored-By: Claude Code <noreply@anthropic.com>`.
- Verifikasi akhir: `pwsh -NoProfile -File ./scripts/verify.ps1` dan `pwsh -NoProfile -File ./scripts/security-check.ps1` lulus.

## Review Focus

- URL clone jahat (`ext::…`, `-u…`, `https://user:pass@host`) ditolak sebelum `git` dijalankan; tidak pernah tercatat di DB/log/error (Task 3 test).
- Salin folder: target di dalam sumber (atau sebaliknya) ditolak; symlink/junction tidak diikuti; target sebagian dihapus saat gagal/batal (Task 7 test).
- File rahasia (`.env`, `*.pem`, `*credential*`, `*.key`, isi `.git/`) tidak pernah masuk digest yang dikirim ke AI walau ada di `file_index` (Task 8 test).
- Output AI dengan pointer `../`, path absolut, atau file tak ada ditolak validator dan langkah gagal tanpa pointer tersimpan (Task 4 + Task 9 test).
- Analisis ulang tidak menimpa field The Idea yang sudah diisi pengguna, dokumen arsitektur `final`, atau token yang disunting manual (`notes` tanpa prefix `Convert:`) (Task 10 test).
- Aplikasi ditutup saat konversi `preparing`/`analyzing`: start berikutnya menandai konversi/langkah `running` sebagai `failed` yang bisa diulang, bukan macet selamanya (Task 9 test).

---

### Task 1: Migrasi 0017 + test skema + dokumentasi tabel

**Files:**
- Create: `internal/db/migrations/0017_convert.sql`
- Modify: `internal/db/schema_test.go`
- Modify: `docs/database.md`

**Interfaces:**
- Produces: tabel `project_conversions`, `convert_steps`, `source_pointers` (DDL persis seperti spec §6).

- [ ] **Step 1: Tulis migrasi** `0017_convert.sql` berisi tiga `CREATE TABLE` + index `idx_project_conversions_project`, `idx_convert_steps_project`, `idx_source_pointers_entity`, `idx_source_pointers_unique` persis spec §6 (CHECK status/step/module, FK cascade).
- [ ] **Step 2: Update test** `schema_test.go`: tambah 3 nama tabel ke `TestSchemaContainsAllExpectedTables`; di `TestMigrationsRecorded` ubah `maxVer/want 16` → `17`. Tambah `TestConvertSchemaObjects`: sisip proyek + konversi + 9 langkah → `UNIQUE(conversion_id, step)` menolak duplikat; `status` asing ditolak; hapus proyek → baris `convert_steps` & `source_pointers` ikut terhapus; `source_pointers` unik `(project_id, conversion_id, entity_type, entity_id, rel_path, line_start, symbol)`.
- [ ] **Step 3: Jalankan** `go test ./internal/db/...` — Expected: PASS.
- [ ] **Step 4: Update `docs/database.md`** tambah seksi migrasi 0017 (3 tabel + kolom).
- [ ] **Step 5: Commit** `git add internal/db/migrations/0017_convert.sql internal/db/schema_test.go docs/database.md && git commit -m "feat(db): tabel konversi proyek, langkah, dan pointer sumber"` (+ trailer).

---

### Task 2: Helper `internal/projects` untuk folder siap-pakai

**Files:**
- Create: `internal/projects/convert.go`
- Test: `internal/projects/convert_test.go`

**Interfaces:**
- Consumes: helper existing `validateNewFolder`, `validateExistingFolder`, `insertActiveFolder`, `sameOrInside`, `audit.Log`.
- Produces (package `projects`):
  - `func (s *Service) ValidateFolderTarget(rawPath string) (string, error)` — membungkus `validateNewFolder`.
  - `func (s *Service) ValidateFolderSource(rawPath string) (abs string, isNetwork bool, err error)` — membungkus `validateExistingFolder`.
  - `func PathsOverlap(a, b string) bool` — true bila `a` sama/berada di dalam `b` atau sebaliknya (case-insensitive Windows via `sameOrInside`).
  - `func (s *Service) AttachPreparedFolder(ctx context.Context, projectID, rawPath string) (Folder, error)` — validasi existing lalu `insertActiveFolder(ctx, projectID, resolved, "created", isNetwork)` (kind `created`) diikuti audit; gagal bila proyek tidak ada / folder tidak valid.
  - `func (s *Service) WriteWorkspaceMarker(projectID, name, templateKey, target string, extra map[string]string) error` — tulis `<target>/.myflow/project.json` (field `projectId`, `name`, `templateKey`, `createdAt`, plus `extra` apa adanya); tolak bila `.myflow` sudah ada sebagai file/symlink/junction atau `target` bukan direktori.

- [ ] **Step 1: Tulis test gagal** `convert_test.go` (pakai `newTestEnv` existing):
  - `ValidateFolderTarget`: path existing → `MF-FS-400`; path dengan `..` → `MF-FS-400`; path valid yang belum ada → mengembalikan abs clean.
  - `ValidateFolderSource`: folder existing → abs ter-resolve; tidak ada → `MF-FS-400`.
  - `PathsOverlap`: `/a/b` vs `/a/b/c` true; `/a/b` vs `/a/bc` false; sama persis true.
  - `AttachPreparedFolder`: proyek + folder baru → folder aktif `Kind=="created"`; panggil lagi dengan folder lain → yang lama `is_active=0`; audit `project.folder.attach` bertambah 2.
  - `WriteWorkspaceMarker`: JSON terbaca berisi `projectId`, `extra["sourceKind"]=="copy"`; bila `.myflow` sudah berupa file → error `MF-FS-400`.
- [ ] **Step 2: Jalankan** `go test ./internal/projects/ -run 'TestValidateFolder|TestPathsOverlap|TestAttachPreparedFolder|TestWriteWorkspaceMarker'` — Expected: FAIL (undefined).
- [ ] **Step 3: Implementasi `convert.go`** memakai helper existing; `WriteWorkspaceMarker` menolak `os.Lstat(metaDir)` yang ada dan bukan direktori (atau ModeSymlink != 0) dengan `invalidPath("Struktur .myflow sudah ada dan bukan folder proyek.")`; tulis file mode `0644` via `json.MarshalIndent`.
- [ ] **Step 4: Jalankan** `go test ./internal/projects/...` — Expected: PASS.
- [ ] **Step 5: Commit** `git add internal/projects/convert.go internal/projects/convert_test.go && git commit -m "feat(projects): helper folder siap-pakai dan marker workspace"` (+ trailer).

---

### Task 3: `gitx` — validasi URL clone + `Clone`

**Files:**
- Create: `internal/gitx/clone.go`
- Modify: `internal/gitx/service.go` (ekstrak `runGitIn(ctx, dir string, timeout time.Duration, args ...string)` dari `runGit`; `runGit` memanggil `runGitIn(ctx, dir, gitTimeout, args...)` dengan perilaku/env identik)
- Test: `internal/gitx/clone_test.go`

**Interfaces:**
- Produces (package `gitx`):
  - `const cloneTimeout = 10 * time.Minute`
  - `func ValidateCloneURL(raw string) (string, error)` — error `errInvalid("gitUrl", ...)`.
  - `func ValidateCloneBranch(raw string) (string, error)` — kosong → `("", nil)`; selain itu `validateRefName` lalu bungkus error dengan field `gitBranch`.
  - `func (s *Service) Clone(ctx context.Context, repoURL, branch, targetDir string) error`.

- [ ] **Step 1: Tulis test gagal** `clone_test.go` (skip bila `exec.LookPath("git")` gagal, ikuti `gitx_test.go`):
  - `TestValidateCloneURL`: terima `https://github.com/a/b.git`, `git@github.com:a/b.git`, `ssh://git@host/x.git`, `D:\repos\a`, `/tmp/a`, `file:///D:/repos/a`; tolak `ext::sh -c whoami`, `fd::x`, `-u helper`, `https://user:pass@host/a.git`, `javascript:alert(1)`, string kosong, string > 2048, mengandung spasi/`\n`.
  - `TestValidateCloneBranch`: `""` ok; `main` ok; `feature/x-1` ok; `-bad`, `a..b`, `a/` → error field `gitBranch`.
  - `TestCloneLocalBareRepo`: buat repo sumber di `t.TempDir()` (`git init`, config user, tulis file, `git add .`, `git commit`), lalu `git clone --bare src bare.git`; panggil `svc.Clone(ctx, bareDir, "", target)` → nil; `target/.git` ada dan file terbaca; target sudah ada → error `MF-GIT-*`; branch `tidak-ada` → error dan target tidak tertinggal (`os.Stat(target)` not exist).
- [ ] **Step 2: Jalankan** `go test ./internal/gitx/ -run 'TestValidateClone|TestClone'` — Expected: FAIL.
- [ ] **Step 3: Implementasi**:
  - `ValidateCloneURL`: trim; tolak kosong/`len>2048`/control char/whitespace/awal `-`; lalu terima bila: prefix `https://`, `http://`, `ssh://`, `git://`, `file://` (tolak bila ada `@` di authority untuk http/https/ssh/git dengan `user:pass@` → tolak bila userinfo mengandung `:`), regex scp `^[A-Za-z0-9._-]+@[A-Za-z0-9._-]+:.+$`, atau path absolut lokal (`filepath.IsAbs(raw)`); selain itu tolak.
  - `Clone`: validasi URL & branch & `targetDir != ""`; pastikan `os.Lstat(targetDir)` → not exist; buat `runCtx` dengan `context.WithTimeout(ctx, cloneTimeout)`; args `-c protocol.ext.allow=never -c protocol.fd.allow=never clone --quiet [--branch <branch>] -- <url> <targetDir>` dijalankan dengan `cmd.Dir = filepath.Dir(targetDir)` lewat `runGitIn` (env sama: `GIT_TERMINAL_PROMPT=0`, dst); exit ≠ 0 / error → `os.RemoveAll(targetDir)` lalu kembalikan `MF-GIT-TIMEOUT` (timeout) atau `MF-GIT-FAILED` dengan stderr dipotong 500 char (jangan sertakan URL).
- [ ] **Step 4: Jalankan** `go test ./internal/gitx/...` — Expected: PASS.
- [ ] **Step 5: Commit** `git add internal/gitx/clone.go internal/gitx/clone_test.go internal/gitx/service.go && git commit -m "feat(gitx): clone repo dengan validasi URL dan branch"` (+ trailer).

---

### Task 4: Schema AI `convert_*` + validasi pointer + kontrak TS

**Files:**
- Create: `internal/ai/schemas/convert_idea.schema.json`, `convert_arch_decisions.schema.json`, `convert_arch_structure.schema.json`, `convert_arch_db.schema.json`, `convert_design.schema.json`, `convert_uiux.schema.json`, `convert_backend.schema.json`
- Modify: `internal/ai/schemas/schemas_test.go`
- Modify: `internal/ai/validator/extra.go`
- Test: `internal/ai/validator/convert_test.go`
- Modify: `scripts/gen-contracts.mjs` (`TYPE_NAMES`), regenerate `frontend/src/generated/contracts/*`

**Interfaces:**
- Produces schema names: `convert_idea`, `convert_arch_decisions`, `convert_arch_structure`, `convert_arch_db`, `convert_design`, `convert_uiux`, `convert_backend`; objek pointer bersama `{path, lineStart, lineEnd, symbol, note}` (path, symbol, note opsional string; lineStart/lineEnd integer ≥ 0 default 0; `additionalProperties:false`; semua object `additionalProperties:false` dan punya `required` sesuai spec §5.4).
- Produces validator rule: untuk schema berawalan `convert_`, `runExtraChecks` memanggil `c.checkConvertPointers(data)`: kumpulkan semua array `pointers` (root maupun item), validasi: total ≤ 300; `path` cocok `^[A-Za-z0-9._/-]+$`, tanpa segmen `..`/`.`/awal `/`, tidak ada `\`/`:`; `lineStart >= 0`, `lineEnd >= lineStart` (bila `lineEnd>0`); `len(symbol)<=200`, `len(note)<=200`; bila DB siap: `SELECT 1 FROM file_index WHERE project_id=? AND rel_path=?` harus ada. Pelanggaran masuk `c.add(...)` (output invalid → retry).

- [ ] **Step 1: Tulis 7 schema JSON** (draft 2020-12, `type:"object"`, field persis spec §5.4):
  - `convert_idea`: 12 field string (boleh string kosong, `maxLength` 2000–10000) + `pointers` (array pointer, max 100).
  - `convert_arch_decisions`: `decisions[ {key: ^[a-z0-9][a-z0-9-]{0,63}$, code?, title, description, rationale, alternatives: string[]} ]` + `pointers`.
  - `convert_arch_structure`: `summary`, `entries[{path, type: enum[folder,file], description}]`, `modules[{key, name, folder, responsibility, description, dependsOn: string[]}]`, `pointers`.
  - `convert_arch_db`: `title`, `source` (pattern `^erDiagram[\s\S]*$`), `notes`, `pointers`.
  - `convert_design`: `tokens[{category: enum[color,typography,spacing,radius,shadow,breakpoint,layout], tokenKey, value, notes}]`, `components[{name, category: enum[button,input,card,table,modal,dropdown,navigation,form,feedback,other], variant, description, htmlTemplate, css}]`, `pointers` (objek pointer + `entityKey`).
  - `convert_uiux`: `pages[{name, route (pattern `^/[A-Za-z0-9/_\-.{}:]*$`), description, pointers}]`.
  - `convert_backend`: `endpoints[{method: enum[GET,POST,PUT,PATCH,DELETE], route, summary, description, pointers}]`, `schemas[{tableName: ^[A-Za-z_][A-Za-z0-9_]*$, description, columns[{name, dataType, nullable, notes}], pointers}]`.
- [ ] **Step 2: Update `schemas_test.go`** `TestNamesCompleteAndSorted` tambah 7 nama (urut alfabetis). Jalankan `go test ./internal/ai/schemas/` — Expected: FAIL.
- [ ] **Step 3: Implementasi validator** `checkConvertPointers` + cabang `strings.HasPrefix(schemaName, "convert_")` di `runExtraChecks`. Jalankan `go test ./internal/ai/schemas/` — Expected: PASS.
- [ ] **Step 4: Tulis test validator** `internal/ai/validator/convert_test.go` (pakai pola test validator existing yang memanggil `runExtraChecks` / `Validate`):
  - path `src/main.ts` ada di `file_index` → lolos; `../secret` → gagal; `/abs/path` → gagal; `src\tidak-ada.ts` → gagal; `lineEnd < lineStart` → gagal; total 301 pointer → gagal.
- [ ] **Step 5: Jalankan** `go test ./internal/ai/validator/...` — Expected: PASS.
- [ ] **Step 6: Generate kontrak**: tambah entri `TYPE_NAMES` (`convert_idea: 'ConvertIdea'`, dst.) di `scripts/gen-contracts.mjs`; jalankan `cd frontend && npm run gen:contracts`; commit hasil generated. Jalankan `cd frontend && npm run check:contracts` — Expected: exit 0.
- [ ] **Step 7: Commit** `git add internal/ai/schemas internal/ai/validator/extra.go internal/ai/validator/convert_test.go scripts/gen-contracts.mjs frontend/src/generated/contracts && git commit -m "feat(ai): kontrak JSON Schema convert dan validasi pointer"` (+ trailer).

---

### Task 5: `architecture.ApplyConvertedDraft`

**Files:**
- Create: `internal/architecture/documents_convert.go`
- Test: `internal/architecture/documents_convert_test.go`

**Interfaces:**
- Consumes: `ensureProject`, `ensureDocuments`, `normalizeDocumentContent`, `documentSelect`, `scanDocumentQueryRow`, `insertDocumentMessage`, `documentNowUTC`, `audit.Log`.
- Produces: `func (s *Service) ApplyConvertedDraft(ctx context.Context, projectID, tab string, rawContent json.RawMessage) (doc Document, updated bool, err error)`.

- [ ] **Step 1: Tulis test gagal** `documents_convert_test.go` (ikuti pola env `internal/architecture/*_test.go`):
  - `TestApplyConvertedDraftReplacesDraft`: proyek baru → kirim konten decisions valid 1 item → `updated==true`, `doc.Status=="draft"`, `doc.Version==1`, `RevisionSeq` naik dari sebelum, `Content` kanonik memuat item; `ListDocumentMessages` terakhir role `assistant` dengan `Meta["source"]=="convert"`; audit `architecture.document.convert_draft` ada.
  - `TestApplyConvertedDraftSkipsFinal`: set dokumen `status='final'`, `contents` lama → panggil → `updated==false`, konten tidak berubah, tidak ada pesan baru, `version` tetap.
  - `TestApplyConvertedDraftRejectsInvalid`: `tab` asing → `MF-VAL-400`; konten `{"decisions":[{"key":"BAD_KEY"}]}` → `MF-VAL-400`; dokumen tidak berubah.
- [ ] **Step 2: Jalankan** `go test ./internal/architecture/ -run 'TestApplyConvertedDraft'` — Expected: FAIL.
- [ ] **Step 3: Implementasi** dalam `WithTx`: `ensureDocuments`; ambil dokumen; bila `Status==DocStatusFinal` return `doc,false,nil`; `UPDATE architecture_documents SET content_json=?, revision_seq=revision_seq+1, updated_at=? WHERE id=?` (status & version tetap); `insertDocumentMessage(tx, doc.ID, "assistant", "Diperbarui dari analisis kode Convert.", {"source":"convert"}, now)`; `audit.Log` action `architecture.document.convert_draft` entity `architecture_document`/id; scan ulang dokumen untuk hasil. `ensureProject` & `isValidDocumentTab` di awal, `normalizeDocumentContent` sebelum tx.
- [ ] **Step 4: Jalankan** `go test ./internal/architecture/...` — Expected: PASS.
- [ ] **Step 5: Commit** `git add internal/architecture/documents_convert.go internal/architecture/documents_convert_test.go && git commit -m "feat(architecture): terapkan draft dokumen hasil convert"` (+ trailer).

---

### Task 6: Paket `internal/convert` — tipe, konstanta, persistensi

**Files:**
- Create: `internal/convert/types.go`, `internal/convert/store.go`
- Test: `internal/convert/store_test.go`

**Interfaces:**
- Produces (package `convert`, persis nama/tipe ini dipakai task berikut):
  - Konstanta: `SourceClone/SourceCopy/SourceExisting` = `"clone"/"copy"/"existing"`; statuses `StatusPreparing/Ready/Analyzing/Completed/Partial/Failed/Cancelled`; steps `StepWorkspace/StepStack/StepIdea/StepArchDecisions/StepArchStructure/StepArchDB/StepDesign/StepUIUX/StepBackend`; step statuses `StepPending/Running/Done/Failed/Skipped/Cancelled`; modules `ModuleIdea="idea"`, `ModuleArchitecture="architecture"`, `ModuleDesign="design"`, `ModuleUIUX="uiux"`, `ModuleBackend="backend"`; `EventProgress = "convert:progress"`; `var stepOrder = []string{...9 step...}`.
  - Struct `StartInput{SourceKind, Name, Description, GitURL, GitBranch, SourcePath, TargetPath string}` (json camelCase), `StartResult{Project projects.Project; Conversion Conversion}`, `Conversion{ID, ProjectID, SourceKind, SourceRef, SourceBranch, TargetPath, Status, StartedAt, FinishedAt, CreatedAt, UpdatedAt string; Steps []Step; PointerCounts map[string]int}`, `Step{ID, Step string; Position int; Status string; Summary map[string]any; ErrorCode, ErrorMessage, StartedAt, FinishedAt string}`, `Pointer{ID, Module, EntityType, EntityID, RelPath string; LineStart, LineEnd int; Symbol, Note string}`, `ProgressEvent{ProjectID, ConversionID, ConversionStatus, Step, StepStatus, ErrorCode, ErrorMessage string}`, `type Emitter func(event string, data ...any)`, `type AIStatus interface{ Status(ctx context.Context, projectID string) (features.Status, error) }`, `type Deps struct{ DB *db.DB; Logger *slog.Logger; Projects *projects.Service; Git *gitx.Service; Tasks *tasks.Manager; AIStatus AIStatus; Idea *idea.Service; Arch *architecture.Service; Design *design.Service; UIUX *uiux.Service; Backend *backend.Service }`, `type Service struct{...}` + `func New(deps Deps) *Service` + `func (s *Service) SetEmitter(emit Emitter)`.
  - Store helpers (unexported, dipakai task 7–10): `newConversion(ctx, projectID string, in StartInput, sourceRef string) (Conversion, error)` (insert konversi + 9 baris langkah; `workspace` running, mulai `started_at`; langkah lain `pending`; semua `started_at=''`), `loadConversion(ctx, conversionID string) (Conversion, error)`, `loadLatestConversion(ctx, projectID string) (*Conversion, error)`, `setStep(ctx, conversionID, step, status, summary map[string]any, errCode, errMsg string) error` (set started_at bila running/pertama kali, finished_at bila status terminal, summary JSON), `setConversionStatus(ctx, conversionID, status string) error` (finished_at diisi untuk status terminal), `replacePointers(ctx, projectID, conversionID, module string, ptrs []pointerRow) error` (tx: delete by project_id+conversion_id+module lalu insert; `pointerRow{EntityType, EntityID, RelPath string; LineStart, LineEnd int; Symbol, Note string}`), `replaceEntityPointers(ctx, projectID, conversionID, module, entityType, entityID string, ptrs []pointerRow) error` (tx: delete by project_id+conversion_id+module+entity_type+entity_id lalu insert), `listPointers(ctx, projectID, module string) ([]Pointer, error)`, `pointerCounts(ctx, projectID, conversionID string) (map[string]int, error)`.
- [ ] **Step 1: Tulis test gagal** `store_test.go` (buat helper `newStoreTestEnv(t)` yang dapat dipakai ulang Task 7–10: `dbtest.OpenTemp`, `projects.New` + temp paths + `EnsureTemplates`, seed proyek `proj-store`, `New(Deps{DB: d, Projects: projSvc})`): buat proyek seed; `newConversion` → 9 langkah berurutan posisi 0..8, `workspace` running, sisanya pending; `setStep` done + summary `{"files":3}` → tersimpan dan `finished_at` terisi; `replacePointers` modul `design` 2 pointer lalu panggil ulang 1 pointer → total 1 (idempoten per modul), modul `uiux` tidak tersentuh; `replaceEntityPointers` untuk entity A lalu entity B pada modul `architecture` → pointer keduanya tetap ada, panggil ulang A → hanya pointer A yang diganti; `pointerCounts` mengembalikan `{"design":1,"uiux":...}`.
- [ ] **Step 2: Jalankan** `go test ./internal/convert/ -run 'TestStore|TestNewConversion'` — Expected: FAIL.
- [ ] **Step 3: Implementasi** `types.go` + `store.go` (query berparameter, JSON summary marshal/unmarshal, `db.NewID()`, `db.NowUTC()`).
- [ ] **Step 4: Jalankan** `go test ./internal/convert/...` — Expected: PASS.
- [ ] **Step 5: Commit** `git add internal/convert/types.go internal/convert/store.go internal/convert/store_test.go && git commit -m "feat(convert): tipe domain dan penyimpanan konversi"` (+ trailer).

---

### Task 7: Workspace — `Start`, salin, stack, clone/attach/scan, retry workspace

**Files:**
- Create: `internal/convert/analysis_stub.go` (file sementara berisi `func (s *Service) runAnalysis(projectID, conversionID string)` yang hanya menandai konversi `ready`), `internal/convert/copy.go`, `internal/convert/stack.go`, `internal/convert/workspace.go`
- Test: `internal/convert/workspace_test.go`

**Interfaces:**
- Consumes: Task 2 (`ValidateFolderTarget`, `ValidateFolderSource`, `PathsOverlap`, `AttachPreparedFolder`, `WriteWorkspaceMarker`), Task 3 (`ValidateCloneURL`, `ValidateCloneBranch`, `Clone`), Task 6 store.
- Produces:
  - `func (s *Service) Start(ctx context.Context, input StartInput) (StartResult, error)` — validasi sinkron; buat proyek (`FolderMode "connect"` untuk existing, `"none"` untuk clone/copy; template `blank`); `newConversion` (sourceRef: URL clone / abs path sumber; targetPath untuk clone/copy); jalankan `go s.runWorkspace(projectID, conversionID, input)`; kembalikan `StartResult` (proyek hasil `projects.Get` + konversi).
  - `func (s *Service) runWorkspace(projectID, conversionID string, input StartInput)` — goroutine berlatar context `s.baseCtx` (diset dari `context.Background()` + cancel oleh `Cancel`/`Shutdown`, lihat Task 9; untuk task ini cukup `context.Background()`).
  - `func (s *Service) RetryStep(ctx, projectID, step string) (Conversion, error)` — untuk task ini hanya `step == StepWorkspace`: tolak (`MF-VAL-400`, `details.reason="busy"`) bila ada run aktif; bila folder aktif sudah ada → jalankan ulang `ScanFolder` + tandai workspace done + panggil `s.afterWorkspace(ctx, projectID, conversionID)`; bila belum ada folder dan langkah gagal → ulangi prep dengan input dari baris konversi (`source_kind`, `source_ref`, `source_branch`, `target_path`). Langkah selain `workspace` → `MF-VAL-400` ("Langkah belum didukung") sampai Task 9.
  - `func (s *Service) Get(ctx context.Context, projectID string) (Conversion, error)` — konversi terbaru + langkah + `PointerCounts`; tidak ada → `apperr.New(apperr.CodeDBNotFound, "Konversi tidak ditemukan.")`.
  - `func (s *Service) PointersList(ctx context.Context, projectID, module string) ([]Pointer, error)` — `module` kosong = semua; validasi module ∈ 5 modul atau kosong (`MF-VAL-400`).
  - Internal: `runWorkspace` langkah: (a) `clone` → `s.Git.Clone(ctx, conversion.SourceRef, conversion.SourceBranch, conversion.TargetPath)`; `copy` → `copyWorkspace(ctx, src, target)`; `existing` → tidak ada; (b) untuk clone/copy: `WriteWorkspaceMarker(projectID, projectName, "blank", target, map[string]string{"sourceKind": kind, "sourceRef": sourceRef})` lalu `AttachPreparedFolder`; (c) `s.Projects.ScanFolder(ctx, projectID)`; (d) gagal → cleanup (`os.RemoveAll(target)` untuk clone/copy; `s.Projects.DetachFolder` bila sudah terlampir), `setStep(workspace, failed, …, code, msg)`, `setConversionStatus(failed)`, event; (e) sukses → `setStep(workspace, done, {"files":n,"added":…,"changed":…,"removed":…})`, lalu `s.runStackStep` (deteksi stack deterministik dari `file_index` + manifest di folder aktif → `setStep(stack, done, summary)`), lalu `s.afterWorkspace`: bila AI belum dikonfigurasi (`AIStatus.Status` → `Configured==false`) tandai langkah AI `skipped` dengan `errorCode="MF-AI-CONFIG"` + pesan, conversion `ready`; tambahkan `runAnalysis` stub sementara di `analysis_stub.go` (hanya menandai conversion `ready`; ini bukan perilaku akhir — diganti/dihapus di Task 9).
  - `copyWorkspace(ctx context.Context, src, dst string) (copySummary, error)` (`copySummary{Files int; Bytes int64; SkippedSymlinks int}`) — membuat `dst` (`os.Mkdir`) lalu menyalin; aturan spec §4.3: skip direktori `node_modules`, `.venv`, `venv`, `vendor`, `dist`, `build`, `.next`, `.nuxt`, `.svelte-kit`, `.turbo`, `.cache`, `.parcel-cache`, `coverage`, `__pycache__`, `target`, `.gradle`, `.idea`, `.vscode`; `.git` disalin; `os.Lstat` tiap entri, lewati symlink/junction (ModeSymlink / non-regular non-dir) dan hitung; batas 4 GiB & 200.000 entri → error `MF-FS-IO`/`MF-VAL-400` pesan jelas; cek `ctx.Err()` tiap file; gagal/batal → `os.RemoveAll(dst)` dan kembalikan error.
  - `detectStack(ctx, projectID string) (map[string]any, error)` di `stack.go`: baca `file_index` (bahasa → jumlah file), manifest (`package.json` deps, `go.mod`, `composer.json`, `requirements.txt`, `pyproject.toml`, `Cargo.toml`, `pubspec.yaml`, `pom.xml`, `build.gradle*`) → `languages`, `frameworks`, `packageManagers`, `entryFiles` (maks 10: `main.go`, `src/main.ts`, `src/main.tsx`, `src/index.*`, `server.*`, `app.*`, `manage.py` dst.), `database` (dari deps/sql/prisma), `fileCount`. Tidak pernah membaca file rahasia (denylist Task 8 dipakai bersama).

- [ ] **Step 1: Tulis test gagal** `workspace_test.go` (env test: `dbtest.OpenTemp`, temp data paths, `projects.New` + `EnsureTemplates`, `gitx.New`, `convert.New` dengan `AIStatus` palsu `configured:false`; seed token AI tidak perlu):
  - `TestStartExistingFolder`: buat folder dgn 2 file teks; `Start({SourceKind:"existing", Name:"Lama", SourcePath: dir})` → proyek aktif + folder `connected`; tunggu event/step selesai (poll `Get` hingga `workspace`/`stack` done, deadline 5s); `Get` → conversion `ready`, langkah AI `skipped` dengan `ErrorCode=="MF-AI-CONFIG"`, `manifest.json` proyek tidak dibuat di folder sumber (`os.Stat(.myflow)` not exist).
  - `TestStartCopyFolder`: folder sumber berisi `a.txt`, `node_modules/x.js`, `.git/HEAD`; `Start({SourceKind:"copy", Name:"Salinan", SourcePath: src, TargetPath: dst})` → tunggu done; `dst/a.txt` & `dst/.git/HEAD` ada, `dst/node_modules` tidak ada, `dst/.myflow/project.json` ada; folder `created`; `file_index` berisi `a.txt`.
  - `TestStartRejectsOverlapAndBadTarget`: target di dalam sumber (`filepath.Join(src,"sub")`) → error `MF-VAL-400` dan tidak ada proyek dibuat; target sudah ada → `MF-FS-400`; clone URL `ext::x` → `MF-VAL-400`; nama kosong → `MF-VAL-400`.
  - `TestStartExistingCopiesNoMarker`: (tercakup di atas).
  - `TestStartCopyCleanupOnCancel`: sumber besar-ish (buat 200 file kecil) + ctx dibatalkan sebelum Start? `Start` membuat goroutine sendiri; uji `copyWorkspace` langsung dengan ctx yang dibatalkan di tengah (hook via ctx cancel setelah N file sulit — cukup: ctx sudah dibatalkan → error dan `dst` tidak ada; dan test `copyWorkspace` langsung dengan symlink: symlink `link` ke file luar dilewati, `SkippedSymlinks==1`).
  - `TestRetryWorkspaceAfterCopyFailure`: `TargetPath` valid tapi buat `copyWorkspace` gagal via target di network? Sulit disuntik — sebagai gantinya: buat proyek+konversi langsung via helper store dengan langkah workspace `failed` dan `target_path` kosong → `RetryStep(workspace)` gagal validasi (`MF-VAL-400`), status tetap failed; lalu set `target_path` folder baru valid + `source_kind=copy`, `source_ref=src` → retry sukses → workspace done.
  - `TestStackDetect`: folder berisi `go.mod` (module + require gin), `main.go`, `web/package.json` (vue, vite, typescript) → summary memuat `"Go"` dan `"Vue"` di frameworks/languages.
- [ ] **Step 2: Jalankan** `go test ./internal/convert/ -run 'TestStart|TestRetryWorkspace|TestStackDetect|TestCopyWorkspace'` — Expected: FAIL (undefined).
- [ ] **Step 3: Implementasi** `copy.go`, `stack.go`, `workspace.go`, `analysis_stub.go` (`runAnalysis` sementara) sesuai Interfaces.
- [ ] **Step 4: Jalankan** `go test ./internal/convert/...` — Expected: PASS.
- [ ] **Step 5: Commit** `git add internal/convert && git commit -m "feat(convert): siapkan workspace clone, salin, dan folder existing"` (+ trailer).

---

### Task 8: Digest kode + denylist rahasia

**Files:**
- Create: `internal/convert/digest.go`
- Test: `internal/convert/digest_test.go`

**Interfaces:**
- Consumes: `db` (tabel `file_index`), `fspath.ResolveReal`, folder aktif via `s.Projects.GetFolder`.
- Produces:
  - `const maxDigestFiles = 40`, `maxDigestFileBytes = 8 * 1024`, `maxDigestTotalBytes = 100 * 1024`, `maxDigestReadBytes = 256 * 1024`
  - `func isDeniedSecretPath(relPath string) bool` — true untuk segmen/nama file: `.env`, `.env.*`, `*.pem`, `*.key`, `*.p12`, `*.pfx`, `*.jks`, `*.keystore`, `id_rsa*`, `id_ed25519*`, `*credential*`, `*secret*`, `*.secret`, `.npmrc`, `.netrc`, `.pypirc`, `service-account*.json`; dan path yang segmen pertamanya `.git` (kecuali tidak ada; semua isi `.git` ditolak).
  - `func skipCopyDir(name string) bool` (dipakai `copy.go` juga: pindahkan daftar skip Task 7 ke fungsi ini; `copy.go` memanggilnya).
  - `func (s *Service) buildDigest(ctx context.Context, projectID, step string) (digest string, stats digestStats, err error)`; `digestStats{Files int; Bytes int; Truncated int}`.
    - Ambil baris `file_index` proyek (`rel_path`, `size_bytes`, `language`); buang `isDeniedSecretPath`, lockfile (`package-lock.json`, `yarn.lock`, `pnpm-lock.yaml`, `go.sum`, `poetry.lock`, `Cargo.lock`), `size_bytes > maxDigestReadBytes`, dan direktori skip (`skipCopyDir` pada segmen).
    - Pilih kandidat per step dengan prioritas (spec §5.3): `idea` → README*/docs top-level/manifest/entry; `arch_*` → manifest + pohon direktori (maks kedalaman 4) + config build + entry/route; `design` → css/scss/less/tailwind config/theme/token/komponen contoh; `uiux` → router/page/template/komponen; `backend` → route/handler/controller/model/ORM/migrasi/SQL/prisma. Ambil maks 40 file, total digest ≤ 100 KiB; tiap file dipotong 8 KiB + baris `…[dipotong]`.
    - Baca file lewat path relatif yang di-resolve ke folder aktif (`filepath.Join`), `os.Lstat` tolak symlink/non-regular, `fspath.ResolveReal` pastikan tetap di dalam folder aktif (compare case-insensitive Windows), batas baca `maxDigestReadBytes+1`. Baca hanya file teks (utf8 valid atau language != executable/binary); file yang gagal dibaca dilewati.
    - Format: header `# Pohon direktori (maks 4 level)` + baris tree; lalu blok `--- <relPath> ---\n<isi>`.
- [ ] **Step 1: Tulis test gagal** `digest_test.go`:
  - `TestIsDeniedSecretPath`: `.env`, `app/.env.local`, `keys/server.pem`, `deploy.key`, `aws/credentials`, `config/secrets.json`, `.git/config`, `mycredential.txt` → true; `src/main.ts`, `README.md`, `go.mod`, `env.example` → false.
  - `TestBuildDigestExcludesSecretsAndLockfiles`: folder proyek berisi `src/main.ts` (isi `console.log("ok")`), `.env` (`SECRET=topsecret`), `keys/server.pem`, `package-lock.json`, `node_modules/x.js`; scan via `Projects.ScanFolder`; `buildDigest(ctx, pid, StepIdea)` → string memuat `src/main.ts` dan `console.log("ok")`, **tidak** memuat `topsecret`, `server.pem`, `package-lock`, `node_modules`; `stats.Files == 1`.
  - `TestBuildDigestTruncatesLargeFile`: file `.ts` 50 KiB → blok file di digest ≤ 8 KiB + penanda `…[dipotong]`, `stats.Truncated == 1`.
  - `TestBuildDigestSkipsSymlink`: symlink/bila OS mendukung (skip di Windows bila gagal buat symlink) file symlink keluar tidak masuk digest.
- [ ] **Step 2: Jalankan** `go test ./internal/convert/ -run 'TestIsDeniedSecretPath|TestBuildDigest'` — Expected: FAIL.
- [ ] **Step 3: Implementasi** `digest.go` (pindahkan `skipCopyDir` dari `copy.go`; perbarui `copy.go` memakainya).
- [ ] **Step 4: Jalankan** `go test ./internal/convert/...` — Expected: PASS.
- [ ] **Step 5: Commit** `git add internal/convert && git commit -m "feat(convert): digest kode dengan denylist rahasia"` (+ trailer).

---

### Task 9: Orkestrasi analisis AI + The Idea + dokumen Arsitektur + cancel/recovery

**Files:**
- Modify: `internal/convert/workspace.go` (ganti stub `runAnalysis` dengan orkestrasi penuh; tambah field `runs map[string]*runHandle` + mutex di `Service`; tambah `baseCtx`, `baseCancel` diset di `New`), `internal/convert/types.go` (field Service)
- Create: `internal/convert/analysis.go`, `internal/convert/apply_idea.go`, `internal/convert/apply_arch.go`, `internal/convert/ai.go`
- Delete: `analysis_stub.go` (dari Task 7)
- Modify: `internal/convert` tests: tambah `analysis_test.go` (dengan mock provider seperti `internal/ai/features/features_test.go`).

**Interfaces:**
- Consumes: `tasks.Manager.RunAssistantTask`, `TaskSpec`, `features.Status`, Task 5 `ApplyConvertedDraft`, `idea.Service` (`GetIdea`, `SaveIdea`), Task 8 digest, Task 6 store.
- Produces:
  - `StartAnalysis(ctx, projectID string) (Conversion, error)` — tolak `MF-VAL-400` reason `busy` bila run aktif; `MF-AI-CONFIG` bila AI belum siap; `MF-VAL-400` bila langkah workspace belum `done` / folder aktif tidak ada; set langkah AI (kecuali workspace) kembali `pending` lalu jalankan `go s.runAnalysis(projectID, conversionID)`; kembalikan `Get`.
  - `RetryStep(ctx, projectID, step)` — perluas Task 7: `step == StepStack` atau step AI dijalankan di goroutine (run map) tanpa mengulang workspace; butuh AI terkonfigurasi untuk step AI (`MF-AI-CONFIG`); `stack` deterministik; `workspace` tetap seperti Task 7.
  - `Cancel(ctx, projectID string) (Conversion, error)` — batalkan run aktif (cancel func), tunggu goroutine selesai (channel done, timeout 3 detik); langkah `running` → `cancelled`, langkah `pending` tetap, conversion `cancelled`; idempoten bila tak ada run.
  - `RecoverInterrupted(ctx context.Context) (int, error)` — semua konversi `preparing`/`analyzing`: langkah `running` → `failed` (`errorCode "MF-AI-TASK_PANIC"`, pesan "Terdhenti karena aplikasi ditutup"), conversion → `failed`; kembalikan jumlah konversi yang diubah.
  - `Shutdown(ctx context.Context)` — cancel semua run + tunggu (timeout context).
  - `emitProgress(projectID, conversionID, step, stepStatus string)` — event `convert:progress` via emitter (recover panic seperti `tasks.Manager`); payload `ProgressEvent` (status conversion dibaca ulang).
  - Internal:
    - `runAnalysis(projectID, conversionID string)`: status `analyzing`; jika langkah `stack` belum done jalankan stack; lalu untuk step AI berurutan `StepIdea`, `StepArchDecisions`, `StepArchStructure`, `StepArchDB`, `StepDesign`, `StepUIUX`, `StepBackend`: lewati yang sudah `done` **hanya** bila dipanggil dari `RetryStep`/`StartAnalysis`? — aturan: `StartAnalysis` mereset semua langkah AI ke `pending`, `runAnalysis` menjalankan semua yang `pending`/`failed`/`cancelled`; langkah `done` di-skip. Tiap langkah: `setStep(running)` + emit; `runAIStep`; sukses → `apply` → `setStep(done, summary)` + audit `convert.step.done`; gagal → `setStep(failed, errorCode, msg)` + audit `convert.step.failed` + emit, lanjut step berikutnya; ctx dibatalkan → hentikan loop, langkah aktif `cancelled`, conversion `cancelled`; setelah loop: status akhir `completed` (semua step AI done/skipped yang tidak failed), `partial` (ada done & ada failed), `failed` (tak ada done dan ada failed), `cancelled`; set conversion + emit.
    - `runAIStep(ctx, projectID, conversionID, step) (map[string]any, []pointerRow, error)`: `schemaName`, `taskType`, `instruction` per step (`convert_idea`→`convert_idea`, dst.; `taskType = "convert_" + step`); prompt = instruksi bahasa Indonesia yang menegaskan "laporkan hanya yang ada di kode; sertakan pointer path relatif; jangan mengarang" + `Ringkasan langkah sebelumnya (JSON):` summary step sebelumnya yang done + `digest`; panggil `s.Tasks.RunAssistantTask(ctx, tasks.TaskSpec{ProjectID, Type, SchemaName, Instruction: instruction, Prompt: prompt, Language: "id", PermissionLevel: 1})`; error → kembalikan; `res.Data` decode JSON ke struct output per step (definisi di `ai.go`).
    - Apply idea (`apply_idea.go`): `ideaOutput` 12 string + `pointers []pointerSpec`; `current := s.Idea.GetIdea`; untuk tiap field: `if strings.TrimSpace(existing) != "" → pakai existing` (mempertahankan isian pengguna; pada proyek baru semua kosong → semua terisi); `SaveIdea` dengan `IdeaInput` lengkap (bawa `FunctionalRequirements`/`NonFunctionalRequirements` existing); summary `{"filled": n, "kept": m}`; pointer → `pointerRow{EntityType:"project_idea", EntityID: saved.ID, ...}` modul `ModuleIdea`.
    - Apply arch (`apply_arch.go`): `archDecisionsOutput{Decisions []decisionsDocItem; Pointers []pointerSpec}` (field sama `DecisionsDoc`); struktur `{Summary, Entries [], Modules [], Pointers}`; db `{Title, Source, Notes, Pointers}`; marshal konten sesuai shape existing (`DecisionsDoc`/`StructureDoc`/`DBDiagramDoc`) → `ApplyConvertedDraft(ctx, projectID, tab, raw)`; `updated==false` → summary `{"updated":false,"skippedFinal":true}`; `updated==true` → summary `{"updated":true,"items":len}`; pointer per tab ditulis dengan `replaceEntityPointers(ctx, projectID, conversionID, ModuleArchitecture, "architecture_document", doc.ID, ptrs)` (tiap tab punya ID dokumen berbeda sehingga ketiga step arch tidak saling menimpa pointer).
    - `replacePointers` dipanggil setelah apply sukses per modul `design`, `uiux`, `backend`, dan untuk `idea` dengan entity `"project_idea"` (pakai `replacePointers` modul `ModuleIdea`).
- [ ] **Step 1: Tulis test gagal** `analysis_test.go`:
  - Setup env seperti Task 7 + `ai.New`, `aicontext.New`, `permissions.New`, `tasks.New`, `idea.New`, `architecture.New`, `design.New`, `uiux.New`, `backend.New`, dan fake `AIStatus` (struct tes: field `configured bool`, method `Status` mengembalikan `features.Status{Configured: s.configured, ProjectID: projectID}`); daftarkan mock provider HTTP (pola `features_test.go`: `CreateProvider` openai_compatible ke `httptest.Server` SSE yang mengembalikan JSON sesuai schema per request — pilih balasan berdasarkan `schema` di body atau antrean `replies`; `CreateModel` + `SetProjectDefaultModel` proyek).
  - `TestStartConfiguredRunsIdeaAndArch`: folder existing berisi `README.md`, `src/main.ts`; `Start(...existing...)` → tunggu sampai conversion `completed`/`partial` (deadline 10s); assert `idea.GetIdea(projectID).WhatToBuild` terisi dari balasan mock; `arch.GetDocument(projectID,"decisions")` memuat keputusan dari mock dan `Status=="draft"`; `PointersList(projectID,"idea")` ≥1 dengan `RelPath=="src/main.ts"`; mock menerima prompt yang memuat isi `src/main.ts` dan tidak memuat isi `.env` (letakkan `.env` di folder).
  - `TestAnalysisKeepsUserIdeaOnRerun`: setelah run pertama, `SaveIdea` ubah `WhatToBuild="manual"`; `StartAnalysis` (mock mengembalikan nilai baru) → setelah selesai `WhatToBuild` tetap `"manual"`; field lain terisi.
  - `TestRetryStepArchOnly`: buat mock gagal (balasan invalid) untuk `arch_decisions` lalu valid pada retry — atau lebih deterministik: set langkah `arch_decisions` failed lewat run dengan mock balasan invalid sekali (`replies` queue); assert conversion `partial`, langkah lain tetap done; panggil `RetryStep(projectID, StepArchDecisions)` dengan balasan valid → step done.
  - `TestCancelAnalysis`: mock SSE lambat (tunda balasan 200ms); mulai `StartAnalysis`, panggil `Cancel` → conversion `cancelled`, tidak ada langkah `running`.
  - `TestRecoverInterrupted`: seed proyek+konversi `analyzing` + satu langkah `running` di DB → `RecoverInterrupted` → 1, konversi `failed`, langkah `failed` dengan `ErrorCode=="MF-AI-TASK_PANIC"`, bisa `RetryStep`/`StartAnalysis` (mock valid → sukses).
  - `TestStartAnalysisRequiresAIAndNotBusy`: `StartAnalysis` saat AI belum dikonfigurasi → `MF-AI-CONFIG`; `RetryStep(step idea)` saat busy → `MF-VAL-400` reason `busy`.
- [ ] **Step 2: Jalankan** `go test ./internal/convert/ -run 'TestStartConfigured|TestAnalysisKeeps|TestRetryStep|TestCancelAnalysis|TestRecoverInterrupted|TestStartAnalysis'` — Expected: FAIL.
- [ ] **Step 3: Implementasi** sesuai Interfaces; hapus `analysis_stub.go`; perbarui `RetryStep` untuk step AI; audit log `convert.start`, `convert.step.done`, `convert.step.failed`, `convert.cancel`, `convert.analysis.start` memakai `audit.Log` dengan `s.DB`.
- [ ] **Step 4: Jalankan** `go test ./internal/convert/...` — Expected: PASS.
- [ ] **Step 5: Commit** `git add internal/convert && git commit -m "feat(convert): orkestrasi analisis AI, The Idea, dan dokumen arsitektur"` (+ trailer).

---

### Task 10: Terapkan Design System, UI/UX, Backend + analisis ulang idempoten

**Files:**
- Create: `internal/convert/apply_design.go`, `internal/convert/apply_uiux.go`, `internal/convert/apply_backend.go`
- Modify: `internal/convert/analysis.go` (dispatch apply per step)
- Test: `internal/convert/apply_test.go`

**Interfaces:**
- Consumes: `design.Service` (`ListTokens`, `CreateToken`, `UpdateToken`, `ListComponents`, `CreateComponent`), `uiux.Service` (`ListPages`, `CreatePage`), `backend.Service` (`ListEndpoints`, `CreateEndpoint`, `UpdateEndpoint`, `ListSchemas`, `SaveSchema`), Task 6 store.
- Produces: fungsi apply per step; tiap apply mengembalikan `summary map[string]any` (berisi `created`, `updated`, `skipped`, `warnings []string`) dan `ptrs []pointerRow`.
  - Design: token baru → `CreateToken(TokenInput{Category, TokenKey, Value, Notes: "Convert: "+notes})`, token ada (samakan `strings.ToLower(tokenKey)`) → update hanya bila `strings.TrimSpace(existing.Notes)=="" || strings.HasPrefix(existing.Notes, "Convert:")`; error validasi per token (kategori/nilai invalid) → masuk `warnings` & `skipped`, tidak menggagalkan langkah. Komponen: bila nama sudah ada (case-insensitive) → skip; baru → `CreateComponent(ComponentInput{Name, Category, Variant, Description, HTMLTemplate, CSS})`; error validasi → `warnings`. Pointer entity type `design_token`/`design_component`, entity ID hasil, modul `ModuleDesign`; kumpulkan semua pointer langkah ini lalu panggil `replacePointers(ctx, projectID, conversionID, ModuleDesign, ptrs)`.
  - UIUX: `ListPages` → set route lowercase; untuk tiap page AI: route sudah ada → skip; baru → `CreatePage(PageInput{Name, Route, Description})` (starter HTML otomatis dari service); `layoutJson=""`, `responsiveRulesJson=""`, `uxFlow=nil`; error → `warnings`. Pointer entity `ui_page`, modul `ModuleUIUX`, `replacePointers`.
  - Backend: endpoint match `strings.ToUpper(method)+" "+route`; belum ada → `CreateEndpoint(EndpointInput{Method, Route, Summary, Description})`; ada dengan `Status=="draft"` dan `Summary=="" && Description==""` → `UpdateEndpoint` mengisi summary/description (bawa `AuthRulesJSON` & `Status` existing); selain itu skip. Schema: match `tableName` case-insensitive (`ListSchemas`); belum ada → `SaveSchema(SchemaInput{TableName, Description, Columns})`; ada dan `any column.Locked` → skip + warning; ada tanpa kolom locked → `SaveSchema` dengan `ID: existing.ID`, `Description` diisi bila existing kosong, columns dari AI (`ColumnInput{Name, DataType, Nullable, Notes}`). Error → warnings/skip. Pointer entity `api_endpoint`/`database_schema`, modul `ModuleBackend`, `replacePointers`.
  - Idempoten: `replaceEntityPointers`/`replacePointers` per modul; item yang ada di DB tapi tidak ada di hasil baru tidak dihapus.
- [ ] **Step 1: Tulis test gagal** `apply_test.go`:
  - `TestApplyDesignUpsertsAndSkipsManual`: seed token existing `color-primary` notes `""` + token manual `color-brand` notes `"dipilih desainer"` (tanpa prefix Convert); output AI: update `color-primary` (value baru), update `color-brand` (value AI), token baru `radius-lg`, komponen `Tombol`; → `color-primary.Value` berubah dan `Notes` prefix `Convert:`, `color-brand.Value` **tidak** berubah, `radius-lg` dibuat, komponen `Tombol` dibuat; jalankan apply kedua dengan token baru berbeda → jumlah token bertambah, pointer modul design diganti (tidak duplikat).
  - `TestApplyUIUXCreatesMissingPagesOnly`: seed page route `/login`; output AI pages `/login` (desc baru), `/dashboard`; → `/login` tidak berubah description/HTML, `/dashboard` dibuat; apply ulang → tidak ada duplikat, `skipped>=1`.
  - `TestApplyBackendEndpointsAndSchemas`: seed endpoint `GET /users` draft (summary kosong) + `POST /orders` locked; output AI: `GET /users` (summary "Daftar pengguna"), `POST /orders` (summary baru), `DELETE /sessions`; → `GET /users` summary terisi, `POST /orders` tidak berubah, `DELETE /sessions` dibuat draft. Seed schema `users` dengan 1 kolom locked + `teams` tanpa lock; output AI: update `users` (kolom baru), update `teams`, create `projects`; → `users` dilewati + warning, `teams` diperbarui, `projects` dibuat; pointer backend terganti.
  - `TestAnalysisRerunIdempotent`: E2E dengan mock provider untuk semua 7 langkah pada folder contoh; run pertama → counts > 0; run kedua (`StartAnalysis`) → jumlah baris `design_tokens`, `ui_pages`, `api_endpoints`, `database_schemas`, `architecture_decisions` (setelah Setuju? belum disetujui → 0; cek isi dokumen sama), `source_pointers` tidak bertambah ganda; item yang dihapus manual tidak muncul lagi **hanya** bila AI tidak mengembalikannya (mock statis: hapus 1 page lalu run ulang → page muncul lagi karena AI mengembalikannya; sesuai spec: upsert by key).
- [ ] **Step 2: Jalankan** `go test ./internal/convert/ -run 'TestApply|TestAnalysisRerun'` — Expected: FAIL.
- [ ] **Step 3: Implementasi** `apply_design.go`, `apply_uiux.go`, `apply_backend.go`, sambungkan di `analysis.go`; `applyArch` memakai `replaceEntityPointers`.
- [ ] **Step 4: Jalankan** `go test ./internal/convert/...` — Expected: PASS.
- [ ] **Step 5: Commit** `git add internal/convert && git commit -m "feat(convert): terapkan design system, UI/UX, dan backend hasil analisis"` (+ trailer).

---

### Task 11: Wiring `app.go`, binding Wails, regenerate bindings, test binding

**Files:**
- Create: `app_convert.go` (binding `Convert*`)
- Modify: `app.go` (`App.convert`, `services.convert`, `App.init` buat `convert.New(...)`, `SetEmitter(emit)`, `RecoverInterrupted` saat init, `Shutdown` di shutdown, field check di `appServices`)
- Modify: `frontend/src/views/DashboardView.vue` (ACTIVITY_LABELS aksi `convert.*` — label i18n ditambah Task 12)
- Modify: `frontend/wailsjs/**` (generated via `wails generate module`)
- Test: `app_convert_test.go`

**Interfaces:**
- Produces binding di `*App` (persis signature; semua `a.protected`):
  - `func (a *App) ConvertStart(input convert.StartInput) (res convert.StartResult, err error)`
  - `func (a *App) ConvertGet(projectID string) (res convert.Conversion, err error)`
  - `func (a *App) ConvertStartAnalysis(projectID string) (res convert.Conversion, err error)`
  - `func (a *App) ConvertRetryStep(projectID, step string) (res convert.Conversion, err error)`
  - `func (a *App) ConvertCancel(projectID string) (res convert.Conversion, err error)`
  - `func (a *App) ConvertPointersList(projectID, module string) (res []convert.Pointer, err error)`
- Wiring `convert.Deps{DB: database, Logger: logger, Projects: projSvc, Git: gitSvc, Tasks: tasksSvc, AIStatus: featuresSvc, Idea: ideaSvc, Arch: archSvc, Design: designSvc, UIUX: uiuxSvc, Backend: backendSvc}`; `convertSvc.SetEmitter(emit)`; setelah `tasksSvc.RecoverInterrupted`, panggil `convertSvc.RecoverInterrupted(ctx)` (log bila n>0 / error); `shutdown`: `convertSvc.Shutdown(sctx)` sebelum DB ditutup; `a.convert = nil` saat shutdown; `appServices` cek `a.convert != nil`.

- [ ] **Step 1: Tulis test gagal** `app_convert_test.go` (ikuti helper test di `app_test.go`/`app_security_test.go` untuk inisialisasi app temp + login):
  - `TestConvertBindingsAuthGuard`: panggil `ConvertGet("x")` tanpa sesi → error `MF-AUTH-401`.
  - `TestConvertStartExistingAndGet`: login; folder existing berisi `a.txt`; `ConvertStart({SourceKind:"existing", Name:"Lama", SourcePath:dir})` → `Project.Name=="Lama"`, `Conversion.Steps` 9; tunggu hingga `ConvertGet` status `ready` (deadline 5s, tanpa AI); step AI `skipped`, `PointersList` → array kosong (bukan null); `ConvertGet` proyek lain tanpa konversi → `MF-DB-404`.
  - `TestConvertStartInvalid`: `SourceKind:"clone", GitURL:"ext::x", TargetPath:t.TempDir()+"/x"` → `MF-VAL-400`.
- [ ] **Step 2: Jalankan** `go test . -run 'TestConvert'` — Expected: FAIL.
- [ ] **Step 3: Implementasi** wiring + binding; jalankan `go test . -run 'TestConvert'` → PASS; lalu regenerate bindings: `export PATH="$HOME/go/bin:$PATH"; wails generate module` (dari root repo) — pastikan `frontend/wailsjs/go/main/App.d.ts|App.js`, `models.ts` memuat tipe `convert.*`.
- [ ] **Step 4: Jalankan** `go build ./...` dan `cd frontend && npx vue-tsc --noEmit` — Expected: PASS (ACTIVITY_LABELS belum perlu i18n key sampai Task 12; tambahkan key di Task 12).
- [ ] **Step 5: Commit** `git add app.go app_convert.go app_convert_test.go frontend/wailsjs frontend/src/views/DashboardView.vue && git commit -m "feat(app): binding Convert dan wiring layanan"` (+ trailer).

---

### Task 12: Frontend — store, `ConvertView`, router, sidebar, Dashboard, i18n, Vitest

**Files:**
- Create: `frontend/src/stores/convert.ts`, `frontend/src/views/ConvertView.vue`, `frontend/src/views/ConvertView.spec.ts`, `frontend/src/components/convert/ConvertWizard.vue`, `ConvertProgress.vue`, `ConvertResult.vue`, `PointerList.vue`
- Modify: `frontend/src/router/index.ts`, `frontend/src/components/layout/Sidebar.vue`, `frontend/src/views/DashboardView.vue`, `frontend/src/i18n/id.ts`, `frontend/src/i18n/en.ts`

**Interfaces:**
- Store `useConvertStore` (Pinia setup store):
  - state: `current: Ref<convert.Conversion | null>`, `loading`, `loaded`, `error`, `actionError`, `starting`, `pointers: Ref<Record<string, convert.Pointer[]>>`, `pointersLoading: Ref<Record<string, boolean>>`, `projectId`.
  - actions: `load(projectId: string | null)` (panggil `ConvertGet`; `ApiError.code === 'MF-DB-404'` → `current=null`, tanpa error), `start(input: convert.StartInput): Promise<convert.StartResult>` (set `current = res.conversion`), `startAnalysis()`, `retryStep(step: string)`, `cancel()`, `loadPointers(module: string)`; `subscribe()`/`unsubscribe()` untuk event `convert:progress` (pakai `EventsOn`/runtime guard seperti `stores/tasks.ts`; handler update langkah di `current` bila `projectId` cocok lalu panggil `load(currentProjectId)` best-effort).
- `ConvertView.vue`:
  - Tanpa proyek aktif atau klik **Convert proyek lain** → `ConvertWizard`.
  - Kartu sumber radio (Clone Git / Salin Folder / Pakai Folder Ada) dengan field per mode (label via i18n): `gitUrl`, `gitBranch`, `sourcePath`, `targetPath`, `name`, `description`; catatan persetujuan (`convert.consentNotice` teks: file sumber terpilih dikirim ke provider AI; file rahasia `.env`, kunci, kredensial tidak pernah dibaca). Submit → store.start → `projectStore.reload()` → `projectStore.setActiveProject(res.project.id)`; error `ApiError` tampil di atas form atau field (`details.field`).
  - Status/progress: daftar 9 langkah (label `convert.step.<step>`), ikon status, error per langkah, tombol **Batalkan** saat `preparing`/`analyzing`, **Ulangi langkah** pada langkah `failed`, **Jalankan analisis** saat `ready`/`cancelled` atau saat AI belum dikonfigurasi (tautan ke Settings `router.push({name:'settings'})`), **Analisis ulang** saat selesai; tampilan stack (`summary` langkah `stack`) ringkas.
  - Hasil: kartu per modul dengan jumlah (idea: `filled`, architecture: dari langkah done, design/uiux/backend dari summary `created/updated`), daftar pointer dimuat lewat `loadPointers(module)` saat di-expand (menampilkan `relPath:lineStart`, `symbol`, `note`), tombol **Buka The Idea/Arsitektur/Design System/UI/UX/Backend** → `router.push({name})`.
  - `aria-live="polite"` untuk status; tombol disabled saat loading/berjalan.
- Router: route `{ path: 'convert', name: 'convert', component: ConvertView, meta: { titleKey: 'pages.convert.title' } }`.
- Sidebar: tambah tautan utilitas **Convert** (di bawah `navItems`, ikon `bx-import`, `labelKey: 'nav.convert'`, aktif bila `route.name === 'convert'`).
- Dashboard: tombol tautan **Convert Proyek** (gaya tombol sekunder existing, ikon `bx-import`, `router.push({name:'convert'})`) di samping **Buat Proyek Baru**; kartu kecil **Konversi terakhir** untuk proyek aktif (memuat `ConvertGet` saat proyek aktif berubah; bila ada tampil status + tombol **Lihat hasil** → `/convert`; bila 404 tidak tampil).
- i18n keys (id + en, sama persis; id contoh copy):
  - `nav.convert: "Convert"`, `pages.convert.title: "Convert Proyek"`.
  - `dashboard.convertButton: "Convert Proyek"`, `dashboard.lastConversion.title: "Konversi terakhir"`, `dashboard.lastConversion.open: "Lihat hasil"`, `dashboard.actions.convertStart: "Konversi dimulai"`, `dashboard.actions.convertStepDone: "Langkah konversi selesai"`, `dashboard.actions.convertStepFailed: "Langkah konversi gagal"`, `dashboard.actions.convertCancel: "Konversi dibatalkan"`.
  - `convert.*` → minimal: `title`, `subtitle`, `source.label`, `source.clone`, `source.copy`, `source.existing`, `source.cloneHint`, `source.copyHint`, `source.existingHint`, `field.gitUrl`, `field.gitBranch`, `field.sourcePath`, `field.targetPath`, `field.name`, `field.description`, `field.required`, `consentNotice`, `submit`, `submitting`, `cancel`, `another`, `status.preparing`, `status.ready`, `status.analyzing`, `status.completed`, `status.partial`, `status.failed`, `status.cancelled`, `step.workspace`, `step.stack`, `step.idea`, `step.arch_decisions`, `step.arch_structure`, `step.arch_db`, `step.design`, `step.uiux`, `step.backend`, `stepStatus.pending`, `stepStatus.running`, `stepStatus.done`, `stepStatus.failed`, `stepStatus.skipped`, `stepStatus.cancelled`, `result.title`, `result.stack`, `result.modules.idea`, `result.modules.architecture`, `result.modules.design`, `result.modules.uiux`, `result.modules.backend`, `result.open.idea`, `result.open.architecture`, `result.open.design`, `result.open.uiux`, `result.open.backend`, `result.pointers`, `result.noPointers`, `result.rerun`, `result.retryStep`, `result.cancel`, `result.startAnalysis`, `result.noAiNotice`, `result.goSettings`, `result.failedSteps`, `result.loadPointersError`, `error.load`, `error.start`, `error.action`.
- [ ] **Step 1: Tulis test Vitest gagal** `ConvertView.spec.ts` (pola `vi.mock('../../wailsjs/go/main/App', ...)` + pinia + `createMemoryHistory` + `router.push`; mock `convert` models sebagai objek biasa):
  - tanpa proyek aktif → wizard tampil dengan 3 kartu sumber; pilih **Pakai Folder Ada** → field `sourcePath` tampil, field `gitUrl` hilang; submit memanggil `ConvertStart` dengan `{sourceKind:'existing', name, sourcePath}` dan setelah sukses header proyek aktif jadi nama proyek.
  - `ConvertGet` mengembalikan konversi `ready` dengan langkah AI `skipped` (`errorCode: 'MF-AI-CONFIG'`) → tampil notice AI + tombol **Jalankan analisis**; klik memanggil `ConvertStartAnalysis`.
  - `ConvertGet` mengembalikan konversi `completed` dengan summary → kartu modul & tombol buka; expand pointer memanggil `ConvertPointersList` dan menampilkan `src/main.ts:3`.
  - `ConvertGet` melempar `MF-DB-404` → wizard tampil tanpa pesan error.
  - tombol **Batalkan** saat `analyzing` memanggil `ConvertCancel`.
- [ ] **Step 2: Jalankan** `cd 'G:/uranop.id/myFlow/frontend' && npm run test:unit -- --run src/views/ConvertView.spec.ts` — Expected: FAIL.
- [ ] **Step 3: Implementasi** store, komponen, view, router, sidebar, dashboard, i18n.
- [ ] **Step 4: Jalankan** `cd 'G:/uranop.id/myFlow/frontend' && npm run test:unit -- --run src/views/ConvertView.spec.ts src/views/DashboardView.spec.ts` lalu `npm run build` — Expected: PASS.
- [ ] **Step 5: Commit** `git add frontend/src && git commit -m "feat(frontend): halaman dan store Convert"` (+ trailer).

---

### Task 13: Playwright E2E + mock Wails

**Files:**
- Modify: `frontend/e2e/wails-mock.ts` (seed `conversions` + handler binding `ConvertGet`, `ConvertStart`, `ConvertStartAnalysis`, `ConvertRetryStep`, `ConvertCancel`, `ConvertPointersList`)
- Create: `frontend/e2e/convert.spec.ts`

**Interfaces:**
- Mock menyimpan state konversi per proyek: `ConvertStart` membuat proyek baru + konversi `ready` (langkah `workspace`/`stack` done, step AI `skipped` `MF-AI-CONFIG`) dan mengembalikan `{project, conversion}`; `ConvertGet` → konversi atau error JSON `MF-DB-404`; `ConvertPointersList` → pointer seed; `ConvertStartAnalysis`/`ConvertRetryStep`/`ConvertCancel` memperbarui state dan mengembalikan konversi (cukup perubahan status sesuai skenario test).

- [ ] **Step 1: Tulis test E2E gagal** `convert.spec.ts`:
  - `test('dashboard → Convert Proyek → pakai folder existing → hasil dan pointer tampil')`: `installWailsMock(page)`; buka `/`; klik **Convert Proyek** atau tautan sidebar **Convert**; pilih **Pakai Folder Ada**, isi nama `Proyek Lama` & path `D:\\Projects\\lama`, submit; halaman hasil menampilkan `Proyek Lama`, semua 9 langkah, notice AI belum dikonfigurasi + tombol **Jalankan analisis**; expand modul The Idea → `README.md` tampil; tombol **Buka The Idea** mengganti header halaman ke `The Idea`; tidak ada `pageerror`.
  - `test('dashboard menampilkan kartu konversi terakhir untuk proyek aktif')`: seed proyek + konversi `completed`; buka `/` → kartu **Konversi terakhir** berisi status dan tombol **Lihat hasil** menuju `/convert`.
- [ ] **Step 2: Jalankan** `cd 'G:/uranop.id/myFlow/frontend' && npx playwright test e2e/convert.spec.ts` — Expected: FAIL.
- [ ] **Step 3: Implementasi** mock + perbaikan UI bila perlu.
- [ ] **Step 4: Jalankan** `cd 'G:/uranop.id/myFlow/frontend' && npx playwright test e2e/convert.spec.ts` — Expected: PASS.
- [ ] **Step 5: Commit** `git add frontend/e2e && git commit -m "test(e2e): alur Convert proyek dan kartu dashboard"` (+ trailer).

---

### Task 14: Dokumentasi + verifikasi akhir

**Files:**
- Modify: `docs/architecture.md` (tabel paket: `internal/convert`; alur Convert ringkas), `docs/user-guide.md` (bagian **Convert Proyek Lama**: tiga sumber, analisis AI, hasil draft, pointer, batasan tanpa kredensial Git di UI), `README.md` (baris tabel fitur Convert), `docs/database.md` (bila belum lengkap)

- [ ] **Step 1: Update dokumentasi** sesuai daftar di atas; pastikan i18n key id/en sinkron (`grep`/test existing bila ada test paritas key).
- [ ] **Step 2: Jalankan verifikasi penuh**:
  - `pwsh -NoProfile -File ./scripts/verify.ps1` — Expected: gofmt bersih, contracts sync, Vitest, build FE, go vet, go test semua paket, Playwright E2E, wails build lulus.
  - `pwsh -NoProfile -File ./scripts/security-check.ps1` — Expected: lulus.
- [ ] **Step 3: Commit** `git add docs README.md && git commit -m "docs(convert): panduan dan arsitektur fitur Convert"` (+ trailer).
