# Database MyFlow

Sumber kebenaran skema lengkap: `docs/petunjuk3.md` §11. Dokumen ini menjelaskan implementasi dan aturan operasionalnya (diperbarui sesi 17).

## 1. Lokasi & Koneksi

- File DB: `%LOCALAPPDATA%\MyFlow\data\myflow.db` (override `MYFLOW_DATA_DIR`).
- Driver: `modernc.org/sqlite` (pure Go, tanpa CGO; FTS5 tersedia).
- Pragma setiap koneksi (`internal/db.Open`):
  - `foreign_keys = ON`
  - `journal_mode = WAL`
  - `busy_timeout = 5000`
  - `synchronous = NORMAL`
- `MaxOpenConns(1)` — SQLite satu penulis; hindari `SQLITE_BUSY`.
- Timestamp: UTC ISO 8601 (`db.NowUTC()` → `2026-01-02T15:04:05Z`). ID: UUID v4 (`db.NewID()`).

## 2. Migrasi

- File SQL bernomor 4 digit di `internal/db/migrations/NNNN_nama.sql`, di-embed ke binary.
- Runner (`DB.Migrate`) membuat `schema_migrations(version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL)`, lalu menjalankan setiap migrasi yang belum diterapkan **dalam satu transaksi** per file (multi-statement didukung driver modernc). Migrasi yang memuat marker `-- myflow:foreign_keys=off` (mis. rebuild tabel yang direferensikan `ON DELETE CASCADE`) dijalankan dengan `PRAGMA foreign_keys=OFF` di luar transaksi, diverifikasi `PRAGMA foreign_key_check` sebelum commit, lalu `foreign_keys=ON` dikembalikan (selalu, termasuk saat gagal).
- Migrasi additive: jangan mengubah file yang sudah dirilis; jangan menghapus kolom/tabel yang sudah dipakai tanpa persetujuan (protected action).
- Saat startup (`App.startup`), `Migrate` dijalankan otomatis.

| Versi | File | Isi |
|---|---|---|
| 0001 | `0001_init.sql` | `app_settings` |
| 0002 | `0002_auth.sql` | `users`, `user_sessions`, `rate_limit_events` |
| 0003 | `0003_projects.sql` | `project_templates`, `projects`, `project_settings`, `project_folders` |
| 0004 | `0004_requirements.sql` | `project_ideas`, `requirements`, `user_stories`, `acceptance_criteria` |
| 0005 | `0005_architecture.sql` | `architecture_chats`, `architecture_decisions`, `architecture_modules`, `architecture_diagrams` |
| 0006 | `0006_design.sql` | `design_tokens`, `design_components`, `component_versions` |
| 0007 | `0007_uiux.sql` | `ui_pages`, `ui_nodes`, `ui_node_relationships`, `ui_interactions`, `ui_states`, `ui_versions` |
| 0008 | `0008_backend.sql` | `api_endpoints`, `database_schemas`, `database_columns`, `backend_bindings`, `validation_rules`, `response_schemas` |
| 0009 | `0009_ai.sql` | `ai_providers`, `ai_models`, `ai_agent_configs`, `ai_sessions`, `ai_messages`, `ai_tasks`, `ai_task_events`, `ai_usage_records`, `approvals`, `context_packs` |
| 0010 | `0010_knowledge.sql` | `knowledge_index`, `knowledge_fts` (FTS5) + trigger sinkronisasi, `file_index` |
| 0011 | `0011_versioning.sql` | `project_snapshots`, `version_changes`, `audit_logs` |
| 0012 | `0012_development.sql` | `git_repositories`, `git_branches`, `git_commits`, `debug_logs`, `test_runs`, `test_results` |
| 0013 | `0013_integration.sql` | `mcp_servers`, `mcp_permissions`, `external_integrations` |
| 0014 | `0014_ai_features.sql` | `ai_proposals` |
| 0015 | `0015_ai_provider_opencode.sql` | rebuild `ai_providers` (CHECK kind + `opencode`) tanpa kehilangan data |

## 3. Skema per Domain (kolom kunci & keputusan desain)

Semua entitas milik proyek memiliki `project_id` (FK ke `projects(id)`; aturan hapus lihat §4). Timestamp disimpan sebagai TEXT UTC ISO 8601.

- `updated_at` hanya ada pada tabel yang dapat diedit. Tabel append-only/log **tidak** memilikinya: `ai_messages`, `ai_task_events`, `ai_usage_records`, `approvals`, `architecture_chats`, `audit_logs`, `component_versions`, `context_packs`, `file_index`, `git_branches`, `git_commits`, `mcp_permissions`, `project_snapshots`, `rate_limit_events`, `schema_migrations`, `test_results`, `test_runs`, `ui_node_relationships`, `ui_versions`, `user_sessions`, `version_changes`.
- Tabel tanpa `created_at` (memakai kolom waktu lain): `app_settings` (`updated_at`), `project_settings` (`updated_at`), `knowledge_index` (`updated_at`), `file_index` (`indexed_at`), `test_runs` (`started_at`), `test_results`, `approvals` (`requested_at`), `schema_migrations` (`applied_at`).
- Seluruh kolom FK memiliki index yang diawali kolom FK tersebut (dijaga test `TestEveryForeignKeyColumnIsIndexed`, PRD §11.1).

- **Auth**: `users.username` unik **tanpa membedakan huruf besar/kecil** (`COLLATE NOCASE UNIQUE`). `user_sessions.token_hash` unik (SHA-256 token; token asli tidak pernah disimpan). `rate_limit_events.event_type` ∈ `login_failed|login_locked`.
- **Projects**: soft delete via `projects.deleted_at`; `status` ∈ `active|archived`. `project_templates` bawaan (`blank`, `web-app`, `admin-dashboard`, `saas-app`, `rest-api`, `fullstack-app`) di-seed idempoten saat startup oleh `internal/projects.EnsureTemplates` (`kind=builtin`, `content_json` metadata `stackNote`); template pengguna `kind=user` dengan `template_key` `user-<uuid>`. `project_settings` menyimpan key `initial_stack` (catatan stack dari template, tidak memaksa stack). `project_folders`: maksimal **satu folder aktif per proyek** (partial unique index `WHERE is_active = 1`); `kind` ∈ `created|connected`; `is_network` menandai UNC/network drive; baris lama dinonaktifkan (`is_active=0`) saat folder diganti/dilepas. `file_index` diisi `ScanFolder` (hash SHA-256, rel_path memakai `/`, max file 2 MiB).
- **Requirements**: `project_ideas` satu baris per proyek (`project_id UNIQUE`), berisi 4 field wajib + 10 field tambahan PRD §4.3. Status idea tidak disimpan di kolom — dihitung service `internal/idea`: `complete` bila keempat field wajib (`what_to_build`, `problem`, `solution`, `expected_outcome`) non-kosong, selain itu `draft` (field wajib boleh kosong saat autosave draft). `requirements.kind` ∈ `functional|nonfunctional|constraint|assumption|risk|scope`; `requirements`/`user_stories`/`acceptance_criteria` memakai `status` ∈ `draft|approved|rejected|superseded`, `source` ∈ `user|ai`, `version`. Item baru selalu `draft` + `version 1` (termasuk `source=ai`); edit konten menaikkan `version`, transisi status tidak. Transisi status sah: `draft → approved|rejected`, `approved → superseded`, `rejected → draft`; transisi lain (termasuk ke status sama) ditolak `MF-VAL-400`, setiap transisi sukses tercatat di `audit_logs`. `acceptance_criteria.requirement_id` dan `story_id` nullable (AC boleh berdiri sendiri, terhubung requirement, story, atau keduanya). Kolom AC: `given_text`, `when_text`, `then_text` (mewakili given/when/then — `WHEN` keyword SQL).
- **Architecture**: `architecture_decisions.decision_code` unik per proyek (`ADR-001`, …; dibuat `max+1` dalam transaksi); `status` ∈ `draft|approved|locked|superseded`; `approved_at`, `locked_at`. Transisi sah via `SetDecisionStatus`: `draft → approved|superseded`, `approved → locked|superseded`; `locked` hanya bisa keluar lewat `UnlockDecision` (`locked → approved`, `locked_at = NULL`) dan menolak update/delete/supersede/transisi lain; `approved_at` dipertahankan saat unlock. `architecture_chats.session_id` merujuk `ai_sessions.id` tanpa FK (urutan migrasi; divalidasi service); tanpa AI (`sesi_12–14`) pesan disimpan dengan `session_id = ''`. `architecture_modules.name` unik per proyek (`ON DELETE CASCADE`; duplikat → `MF-DB-409`); `depends_on_json` array nama modul. `architecture_diagrams.kind` ∈ `mermaid|json`.
- **Knowledge (operasional sesi 07)**: `knowledge_index` diisi service `internal/knowledge` — `IndexEntity`/`RemoveEntity`/`RefreshEntity` (dipanggil hook idea & architecture) dan `ReindexProject` (hapus + bangun ulang 11 kategori: idea, requirement, user_story, acceptance_criterion, decision, design_token, design_component, ui_page, ui_node, backend_binding, ai_task dalam satu transaksi). `knowledge_fts` tetap disinkronkan trigger; pencarian memakai `MATCH` dengan kata yang dipecah pada non-huruf/angka menjadi prefix `"kata"*` digabung `AND` (mis. `ADR-001` → `"ADR"* AND "001"*`) lalu filter `project_id` + urut `bm25`. `file_index` di-refresh lewat `projects.ScanFolder` (aturan sesi_05); pencarian file memakai `LIKE` ter-escape pada `rel_path`/`language`.
- **Design**: `design_tokens` unik `(project_id, token_key)` (`token_key` `^[a-z0-9][a-z0-9.-]*$`); `category` ∈ `color|typography|spacing|radius|shadow|breakpoint|layout`; nilai divalidasi per kategori (hex/rgb/hsl/`var(--…)`, length, font stack, dsb.) dan di-escape lagi saat dirender ke CSS variable preview. `EnsureDefaultTokens` men-seed 21 token bawaan satu kali per proyek (saat `ProjectCreate`/pertama membuka menu) dan menandai `project_settings.design_tokens_seeded`; proyek lama yang sudah punya token kustom hanya diberi penanda, dan pengguna yang menghapus semua token tidak mendapat seed ulang. `design_components.component_key` unik per proyek (`ds-<category>-<variant>-<nnn>`, ditetapkan backend, tidak berubah saat edit); `spec_json` = `{dimensions, states[], events[], accessibility}`. `component_versions` unik `(component_id, version)` — snapshot lengkap dibuat saat create (v1), setiap update yang mengubah konten (v+1; update identik tidak membuat versi), clone (v1), dan restore (versi baru dari snapshot lama, `component_key` tetap). Menghapus komponen meng-cascade `component_versions`. Perubahan token tidak membuat baris `component_versions` (skema sesi_02: `component_id NOT NULL` FK ke `design_components`) — jejaknya di `audit_logs` (`design.token.*`). Audit: `design.token.create|update|delete`, `design.component.create|update|delete|clone|restore`; hook knowledge `design_token` & `design_component`.
- **UI/UX (operasional sesi 09)**: `ui_pages.route` unik per proyek hanya untuk route **non-kosong** (partial unique index; banyak draft boleh route `''`); service mengembalikan `MF-DB-409` field `route` untuk duplikat. `ui_pages.html` menyimpan HTML terbaru (setelah key sistem disuntikkan); versi penuh di `ui_versions` (unik `(page_id, version)`) berisi `html`, snapshot `nodes_json` (`{nodeKey, tag, label, parentKey, classes, tailwindClasses, positionJson, specJson}`), `note`, `author`. `ui_nodes` unik `(project_id, node_key)`; key wajib format §6 (`^[a-z0-9]+(-[a-z0-9]+){1,6}$`, ≤64) atau diberikan sistem `page-<tag>-<nn>`; `parent_id` self-FK `ON DELETE SET NULL`; `position_json`/`spec_json` milik node tidak ditimpa saat HTML berubah; `ui_node_relationships` `parent_child` dirawat service sesuai `parent_id`. `ui_states.state` ∈ 9 state PRD §4.6, unik `(node_id, state)`; `ui_states.spec_json` & `ui_interactions.spec_json` objek JSON (≤10.000). `ui_interactions.effect_type` pola `^[a-z][a-z0-9_]*$` (divalidasi service). Semua mutasi node/state/interaksi/versi terfilter `project_id`; audit `ui.page.create|update|delete|save|restore`, `ui.state.*`, `ui.interaction.*`; hook knowledge `ui_page` & `ui_node`. Tidak ada perubahan skema di sesi 09.
- **Backend (operasional sesi 11)**: `api_endpoints` unik `(project_id, method, route)`; `status` ∈ `draft|locked`; endpoint `locked` menolak update/delete sampai `UnlockEndpoint` eksplisit (audit `backend.endpoint.unlock`); update menaikkan `version`; hapus endpoint draft membuat `backend_bindings.endpoint_id` NULL (SET NULL). `database_schemas` unik nama tabel per proyek (case-insensitive); `database_columns` unik `(schema_id, column_name)`, `nullable`/`is_locked` boolean 0/1; kolom `is_locked=1` immutable lewat `SaveSchema` (tidak dapat diubah/dibuka kuncinya/dihapus) dan `DeleteSchema` ditolak bila tabel masih direferensikan `db_mapping_json` binding (konflik `MF-DB-409`). `backend_bindings.node_id` FK `ui_nodes` (CASCADE); `endpoint_id` FK `api_endpoints` (SET NULL); `status` ∈ `draft|locked`; `request_schema_json`/`response_schema_json` tervalidasi subset JSON Schema; `db_mapping_json` merujuk tabel & kolom skema proyek (nilai `type`/`nullable`/`locked` dinormalkan dari skema); binding `locked` menolak update/delete sampai `UnlockBinding` eksplisit (audit `backend.binding.unlock`); version naik tiap update; hook knowledge `backend_binding`. `validation_rules`/`response_schemas` dapat terkait `binding_id` atau `endpoint_id` (nullable, CASCADE); `validation_rules.rule` ∈ `required|string|numeric|integer|min|max|regex|enum`. `debug_logs` menerima error endpoint tester via `debugx.SaveError` (source `api`, `node_key`/`page_id` node binding). `test_runs`/`test_results` mencatat pemanggilan Endpoint Tester (kind `endpoint`, status `passed|failed|error`; target tanpa query string, tanpa header/body). Allowlist tester disimpan di `project_settings` key `endpoint_test_allowlist` sebagai string JSON array (default `["http://localhost","http://127.0.0.1"]`). Audit: `backend.endpoint.*`, `backend.binding.*`, `backend.schema.*`, `backend.rule.*`, `backend.response_schema.*`, `backend.allowlist.update`.
- **AI**: `ai_providers.kind` ∈ `openai|anthropic|deepseek|openrouter|ollama|openai_compatible|opencode` (migrasi 0015 membangun ulang tabel untuk memperluas CHECK; data provider + `ai_models` anak dipertahankan; marker `foreign_keys=off`); `api_key_enc BLOB` (DPAPI via `internal/secure.Protect`) + `has_key`; `extra_json` objek; `health_json` (`{ok,message,latencyMs,testedAt}`) + `last_tested_at` diisi `TestProvider`. API key tidak pernah dikembalikan ke renderer/audit/log; update dengan key kosong mempertahankan blob, `ClearProviderKey` mengosongkan (`NULL`, `has_key=0`); mengubah kind/base URL/key atau `ClearProviderKey` mereset `health_json='{}'` dan `last_tested_at=NULL`; `DeleteProvider` ikut menghapus baris `project_settings.ai.default_model_id` yang menunjuk model provider tersebut. `ai_models.context_budget` default 16000; `max_output_tokens` default 4096; `display_name` default `model_id`; `supports_json_schema` 0/1; unik `(provider_id, model_id)`. Model default proyek: `project_settings` key `ai.default_model_id` berisi string JSON id `ai_models` (dihapus otomatis bila model/provider dihapus). `context_packs` menyimpan satu baris per pack hasil Context Compiler (`context_hash` sha256:, `context_json` JSON kanonik, `tokens`, `packs` = jumlah pack dalam kompilasi itu); `ai_tasks.status` ∈ `queued|running|waiting_approval|completed|failed|cancelled|interrupted`; `engine` ∈ `native|opencode|assistant`; kolom `context_hash`, `context_json`, `changed_files_json`, `command_history_json`, `test_results_json`, `final_summary`, `error_json`. `ai_task_events` unik `(task_id, seq)`. `approvals.status` ∈ `pending|approved|denied|expired`; `action_hash` + `expires_at`. Audit sesi 12: `ai.provider.create|update|delete|clear_key|test`, `ai.model.create|update|delete`, `ai.project_default_model.set`, `ai.context.compile`. Operasional sesi 13: status task mengikuti state machine `queued → running → waiting_approval → running → completed|failed|cancelled`, `interrupted` untuk running/waiting_approval saat crash/exit; `ai_task_events` unik `(task_id, seq)` dengan tipe `task.status` untuk tiap transisi dan tipe aktivitas (`task.context`, `usage`, `file.change`, `tool.activity`); `ai_usage_records` diisi per eksekusi assistant (provider_id, model_id eksternal, task_id, prompt/completion tokens, cost); `approvals.status` pending→approved|denied|expired, `action_hash` sha256 kanonik aksi, `expires_at` default +15 menit, **sekali pakai** diverifikasi lewat audit `approval.used` + hash identik + belum kedaluwarsa; recovery startup: approval pending milik task interrupted → `expired`. `project_settings.agent_policy` = string JSON `{"maxAutoLevel":1..3}` (default L2; L4 selalu approval); `project_settings.terminal_allowlist` = string JSON array perintah exact/prefix `:*` (fallback `app_settings.agent.allowlist` bila belum di-set). Audit tambahan: `ai.task.create|cancel|recover`, `approval.request|approve|deny|expire|used`, `agent.policy.set`, `agent.allowlist.set`.
- **Knowledge**: `knowledge_index` unik `(project_id, entity_type, entity_id)`. `knowledge_fts` = FTS5 external-content (`content='knowledge_index'`, tokenizer `unicode61`) dengan trigger `knowledge_index_ai/ad/au` yang menjaga sinkronisasi insert/update/delete. Pencarian:
  ```sql
  SELECT k.* FROM knowledge_fts f JOIN knowledge_index k ON k.rowid = f.rowid
  WHERE knowledge_fts MATCH ? AND k.project_id = ? ORDER BY bm25(knowledge_fts) LIMIT ?;
  ```
  `file_index` unik `(project_id, rel_path)`.
- **Versioning**: `project_snapshots` menyimpan `snapshot_json`, `hash`, `note`, `author`, `app_version`. `version_changes.change_type` ∈ `added|removed|changed`. `audit_logs.project_id` nullable (`ON DELETE SET NULL`).
- **Development (operasional sesi 10)**: `debug_logs.severity` ∈ `error|warning|info`; `source` ∈ `canvas|backend|ai|api|test|app`; `resolution_status` ∈ `open|resolved|ignored`; `page_id`/`task_id` nullable (divalidasi milik proyek); `node_key` kosong = error tanpa node terkait dan `node_key` terisi wajib ada di `ui_nodes` proyek yang sama. `debugx.SaveError` melakukan dedupe error `open` identik (project, page, node_key, message, severity, source) dalam 1 jam terakhir ke baris sama dengan menaikkan `occurrences`; error `resolved`/`ignored` tidak menerima dedupe. Perubahan status hanya lewat `SetResolution` eksplisit (tidak ada auto-resolve): `resolved`/`ignored` mengisi `resolved_at`, `open` mengosongkannya, dan perubahan dicatat di `audit_logs` (`debug.error.status`, `from`/`to`). `DashboardSummary.OpenIssues` menghitung baris `debug_logs` berstatus `open`. `test_runs.kind` ∈ `endpoint|unit|integration|e2e|build|lint|other`; `status` ∈ `running|passed|failed|error`. `test_results.status` ∈ `passed|failed|error|skipped`.
- **Integration**: `mcp_servers` default `transport=http`, `host=127.0.0.1`, `port=34115`, `enabled=0` (nonaktif by default). `mcp_permissions.scopes` ∈ `read|write|read_write` (`read` = hanya tool baca; `write` = hanya tool tulis; `read_write` = keduanya — PRD §10.1 memisahkan izin read/write); `project_id` NULL = semua proyek; `token_hash` unik. **Token MCP**: DB hanya menyimpan `token_hash` (SHA-256); token asli ditampilkan sekali ke pengguna dan bila perlu disimpan ulang oleh backend terenkripsi DPAPI di luar DB (bukan plaintext di SQLite). `external_integrations.project_id` nullable (NULL = integrasi global), `enabled` 0/1.
- **Kolom lengkap tabel ringkas**: `design_components(id, project_id, component_key, name, category, description, html_template, css, tailwind_classes, spec_json, version, created_at, updated_at)`; `validation_rules(id, project_id, binding_id, endpoint_id, field, rule, value, message, created_at, updated_at)`; `response_schemas(id, project_id, endpoint_id, binding_id, name, schema_json, created_at, updated_at)`; `external_integrations(id, project_id, kind, name, config_json, enabled, created_at, updated_at)`.

## 4. Deletion Semantics (terimplementasi via FK/relasi)

| Relasi | Perilaku | Implementasi |
|---|---|---|
| user → projects | proyek dipertahankan | `projects.user_id ON DELETE SET NULL` |
| user → user_sessions | terhapus | `ON DELETE CASCADE` |
| project → ideas/requirements/stories/AC/decisions/chats/modules/diagrams/tokens/components/versions/pages/nodes/states/interactions/versions/endpoints/bindings/schemas/columns/rules/response schemas/ai agents/sessions/messages/tasks/events/usage/approvals/context packs/knowledge/file_index/snapshots/version_changes/git_*/debug_logs/test_*/folders/settings/external_integrations, dan `mcp_permissions` yang terikat proyek | terhapus saat **purge** proyek | `ON DELETE CASCADE` |
| project → audit_logs | log dipertahankan | `audit_logs.project_id ON DELETE SET NULL` |
| requirements → acceptance_criteria | terhapus | `acceptance_criteria.requirement_id ON DELETE CASCADE` |
| requirements → user_stories | story dipertahankan (`requirement_id` NULL) | `user_stories.requirement_id ON DELETE SET NULL` |
| user_stories → acceptance_criteria | terhapus | `acceptance_criteria.story_id ON DELETE CASCADE` |
| proyek soft delete | baris + anak tetap ada | `projects.deleted_at` (service sesi_05) |
| ui_pages → ui_nodes | terhapus | `ON DELETE CASCADE` |
| ui_nodes → ui_interactions/ui_states/ui_node_relationships/backend_bindings | terhapus | `ON DELETE CASCADE` |
| ui_nodes.parent_id | anak tetap ada, parent jadi NULL | `ON DELETE SET NULL` |
| backend_bindings.endpoint_id | binding tetap ada | `ON DELETE SET NULL` |
| design_components → component_versions; ui_pages → ui_versions | terhapus | `ON DELETE CASCADE` |
| ai_sessions → ai_messages; ai_tasks → ai_task_events/approvals | terhapus | `ON DELETE CASCADE` |
| ai_tasks → ai_usage_records/debug_logs/test_runs | dipertahankan | `ON DELETE SET NULL` |
| ai_providers → ai_models | model terhapus | `ON DELETE CASCADE` |
| ai_providers → ai_sessions/ai_usage_records | sesi & usage dipertahankan (`ai_tasks` tidak punya kolom `provider_id`) | `ON DELETE SET NULL` pada `provider_id` |
| project_snapshots → version_changes | perubahan dipertahankan | `ON DELETE SET NULL` |
| mcp_servers → mcp_permissions | terhapus | `ON DELETE CASCADE` |
| test_runs → test_results | terhapus | `ON DELETE CASCADE` |

Catatan: data yang pernah ada masih tersimpan di file backup sampai backup dihapus/kedaluwarsa (PRD §11.4).

## 5. Helper & Paket

- `internal/db`:
  - `NewID() string` — UUID v4.
  - `NowUTC() string` — UTC RFC 3339.
  - `(*DB).WithTx(ctx, fn func(*sql.Tx) error) error` — commit sukses; rollback saat error/panic (panic diteruskan). **Di dalam callback, gunakan `tx` (bukan `d`)** untuk semua query/exec — dengan `MaxOpenConns(1)`, memakai `d` di dalam transaksi berpotensi deadlock.
  - `MapError(err) error` — memetakan error SQLite ke `*apperr.Error`: unique/PK, CHECK, dan trigger constraint → `MF-DB-409`, FK → `MF-DB-422`, NOT NULL → `MF-DB-400`, busy/locked → `MF-DB-503`, error database lainnya → `MF-DB-500` (detail `sqlite_code` = extended result code SQLite); `*apperr.Error` diteruskan apa adanya; nil → nil. `sql.ErrNoRows` tidak dipetakan — repository mengubah "tidak ditemukan" menjadi `apperr.CodeDBNotFound` (`MF-DB-404`) sesuai konteks.
  - `internal/db/dbtest.OpenTemp(t)` — DB sementara + migrasi penuh untuk test.
- `internal/audit`:
  - `audit.Log(ctx, Execer, Entry{ProjectID, Actor, Action, EntityType, EntityID, Details})` — menerima `*sql.DB`, `*sql.Tx`, atau `*db.DB` (bisa ikut transaksi). Action wajib; Actor default `"user"`; `ProjectID` kosong = entri global.
  - `audit.List(ctx, Querier, Filter{ProjectID, Action, Limit})` — terbaru dulu; default limit 50, maks 500.
  - **Rahasia dilarang** masuk `Entry.Details` (mis. nilai API key, token, password) — audit log tidak dienkripsi (PRD §14.4). Catat fakta perubahan (mis. `{"has_key": true}`), bukan nilainya.

## 6. Prinsip Query

- Selalu parameterized (`?`), jangan interpolasi string.
- Selalu filter `project_id` untuk entitas milik proyek (isolasi proyek — PRD §3.2, §11.1).
- Penulisan multi-tabel dalam transaksi (`WithTx`).
- Bungkus error hasil query/exec dengan `db.MapError` sebelum dikembalikan ke binding.

## 7. Pengujian

- Test skema (`internal/db/schema_test.go`): semua tabel ada, migrasi tercatat & idempotent, cascade seluruh domain, FK `SET NULL`, CHECK constraint menolak nilai invalid, unique per proyek, partial unique (route, folder aktif), FTS5 sinkron insert/update/delete, audit log bertahan setelah purge.
- Test helper (`helpers_test.go`), audit (`internal/audit/audit_test.go`), dan test lama disesuaikan agar tidak mengasumsikan jumlah migrasi tetap.

## 8. Menambah Migrasi

1. Buat `internal/db/migrations/NNNN_nama.sql` (nomor berikutnya, additive).
2. Tambahkan test yang memverifikasi tabel/constraint/perilaku baru di `internal/db/schema_test.go` (tulis dulu, lihat gagal). Ingat: setiap kolom FK baru wajib punya index yang diawali kolom tsb (`TestEveryForeignKeyColumnIsIndexed`).
3. Jalankan `go test ./internal/db/...` dan `pwsh -File scripts/verify.ps1`.
4. Perbarui tabel migrasi & skema di dokumen ini.

## 9. Backup & Restore (ringkas — implementasi `internal/backup` di sesi_18)

- Backup memakai `VACUUM INTO` (konsisten saat DB terbuka; bukan menyalin file DB/`-wal` langsung). `VACUUM INTO` mempertahankan rowid & hasil pencarian FTS5 external-content (diverifikasi pada review sesi_02).
- Restore hanya saat startup/DB tertutup: buka backup read-only → `PRAGMA integrity_check` = `ok` → cek `schema_migrations` kompatibel → backup DB aktif dulu (`pre_restore`) → tutup koneksi → ganti file DB (+ hapus `-wal`/`-shm` lama) → buka + `Migrate`.
- Jangan menimpa DB aktif sebelum validasi & backup aktif berhasil.
- Rahasia tidak diekspor polos: `ai_providers.api_key_enc` terikat DPAPI user (setelah restore di mesin/user lain `has_key` dianggap tidak valid → pengguna mengisi ulang), `mcp_permissions.token_hash` tidak berguna tanpa token asli, `users.password_hash` tetap hash argon2id.

## 10. Usulan AI — `ai_proposals` (sesi 14)

- `ai_proposals` menyimpan setiap output AI tervalidasi (dari task `engine=assistant`) sebelum menjadi data resmi: `id`, `project_id`, `task_id` (SET NULL), `proposal_type` (`idea_insight`, `decision`, `architecture_diagram`, `design_tokens_patch`, `ui_page_generation`, `ux_suggestion`, `binding_draft`, `error_fix`), `schema_name`, `source_ref` (page/node/message/error id atau aksi), `title`, `payload_json` (output tervalidasi; dapat diedit pengguna sebelum disetujui), `raw_output`, `status` (`pending` → `approved`/`rejected`), `decided_at`, `decided_note`, `applied_summary`, `created_at`.
- Index: `(project_id, status)`, `(project_id, proposal_type)`, `task_id`. Semua query terfilter `project_id`.
- Persetujuan menerapkan payload secara terpisah per jenis (keputusan → draft keputusan; diagram → `architecture_diagrams`; patch design → token/komponen + `component_versions`; halaman UI → `ui_pages`/`ui_versions` lewat rekonsiliasi `data-myflow-id`; UX → `ui_states`/`ui_interactions`/UX flow; binding → endpoint draft (bila usulan) + `backend_bindings` draft + `validation_rules`; `idea_insight`/`error_fix` hanya dicatat tanpa mengubah data resmi/status error). Validasi schema + referensial diulang saat approve.
- Draft The Idea (`requirements`/`user_stories`/`acceptance_criteria` dengan `source='ai'`, `status='draft'`) disimpan langsung sebagai draft resmi dan menunggu transisi status eksplisit (`approved`/`rejected`).

## 11. Git Cache & MyFlow Versioning (sesi 15)

- `git_repositories(project_id, path, current_branch, last_synced_at)`, `git_branches(repo_id, name, is_current)`, `git_commits(repo_id, commit_hash, branch, author, message, committed_at)` adalah **cache metadata** yang disinkronkan best-effort oleh `internal/gitx` setelah operasi Git; sumber kebenaran tetap repositori Git di folder workspace. Dashboard (`Overall Progress` & widget Git) menghitung baris cache ini. Semua operasi selalu menjalankan `git` CLI langsung di workspace dan memfilter `project_id`.
- `project_snapshots(id, project_id, note, author, app_version, hash, snapshot_json, created_at)` menyimpan snapshot JSON deterministik 22 tabel spesifikasi proyek (+ `ui_versions`/`component_versions`); `hash = "sha256:"+hex` atas JSON kanonik payload `{version, projectId, tables}` (map key terurut, baris `ORDER BY rowid ASC`). Snapshot yang identik secara isi menghasilkan hash sama.
- `version_changes(id, project_id, from_snapshot_id, to_snapshot_id, entity_type, entity_id, change_type added|removed|changed, summary, details_json, created_at)` diisi oleh `SnapshotDiff` (baris untuk pasangan from→to yang sama diganti, bukan diduplikasi); `details_json` berisi `{"fields":[...]}`.
- `RestoreSnapshot` adalah protected action L4 (`backup.restore` lewat `approvals`), membuat snapshot pre-restore otomatis, lalu dalam satu transaksi menghapus (`DELETE ... WHERE project_id = ?`, urutan child→parent) dan menulis ulang semua tabel snapshot (urutan parent→child, kolom divalidasi terhadap `PRAGMA table_info`). `project_snapshots`/`audit_logs` tidak ikut dipulihkan.

## 12. Native Agent, Test Run & Usage (sesi 16)

- Tidak ada migrasi baru: task agent memakai `ai_tasks` (`engine=native`, `task_type=agent_task`, `permission_level` 1–3, `changed_files_json`, `command_history_json`, `test_results_json`, `final_summary`, `error_json`, `context_hash`, `context_json`), `ai_task_events` (tipe `task.status`, `task.context`, `task.log`, `tool.activity`, `file.change`, `approval.request`, `test.result`, `usage`), `approvals` (aksi L4 `fs.delete`, `terminal.exec` di luar allowlist, `git.commit` dengan `require_approval`), dan `ai_usage_records` (usage/cost planner).
- `test_runs(kind=unit, target=<perintah>, status=passed|failed|error, started_at, finished_at, duration_ms, summary_json)` dan `test_results(run_id, name=<perintah>, status, message=<tail output>, duration_ms, details_json)` ditulis oleh tool `test.run` agent (task_id merujuk `ai_tasks`).
- Setiap pemanggilan tool agent dicatat di `audit_logs` dengan action `agent.tool` (entity `ai_task`, details: task_id, tool, target, level, approved, status, command?, error_code?).

## 13. MCP Server, Local API & OpenCode Adapter (sesi 17)

- Tidak ada migrasi baru. Tabel `mcp_servers` dan `mcp_permissions` (0013) dipakai untuk konfigurasi & token MCP; `external_integrations` belum dipakai.
- `mcp_servers` memiliki satu baris `name='local'` (`transport=http`, `host=127.0.0.1`, `port` default 34115, `enabled` default 0) yang dibuat idempoten oleh `internal/mcp.NewService`. `app_settings` mencerminkan `mcp.enabled` (`"true"`/`"false"`) dan `mcp.port`.
- Token MCP: string acak 32 byte (`crypto/rand`, prefix `mfmcp_`, base64url). DB hanya menyimpan `mcp_permissions.token_hash` (SHA-256 hex); token terenkripsi DPAPI disimpan di `config/mcp_tokens/<id>.bin` (tidak pernah plaintext di SQLite/audit/log). `scopes` ∈ `read|write|read_write`; `project_id` NULL = semua proyek; `revoked_at` mencabut token (file DPAPI dihapus); `last_used_at` diperbarui saat autentikasi berhasil. Daftar token tidak pernah mengembalikan token asli (`tokenMask` statis `mfmcp_••••••••`).
- Local API (opt-in) tidak punya tabel: status & token disimpan di `app_settings` (`localapi.enabled`, `localapi.port` default 34116, `localapi.tokens` = string JSON array record `{id,label,tokenHash,scopes,projectId,revokedAt,lastUsedAt,createdAt}`). Token plaintext hanya di `config/localapi_tokens/<id>.bin` terenkripsi DPAPI; prefix token `mflapi_`; terpisah dari token MCP.
- Feature flag OpenCode: `app_settings.experimental.opencode.enabled` (`"true"`/`"false"`, default false) diubah lewat `OpenCodeSetEnabled` (audit `agent.opencode.set`).
- Task integrasi eksternal (MCP write tools): `ai_tasks.task_type = 'external_agent'`, `engine = 'opencode'` (CHECK constraint DB hanya mengizinkan `native|opencode|assistant`). Dibuat oleh `tasks.CreateExternalTask`. Transisi status dari luar dibatasi: `queued→running|cancelled`, `running→waiting_approval|completed|failed|cancelled`, `waiting_approval→running|failed|cancelled`. Status `completed` wajib sudah ada event `change_report` (selain itu `MF-MCP-REPORT_REQUIRED`); task non-`external_agent` ditolak `MF-MCP-FORBIDDEN` untuk `myflow.update_task_status` dan `myflow.submit_change_report`.
- `myflow.submit_change_report` memperbarui `ai_tasks.changed_files_json`, `test_results_json`, `final_summary` lalu menyisipkan `ai_task_events.type = 'change_report'` dengan payload `{summary, changed_files, test_results}`.
- Audit sesi 17: `mcp.enable`, `mcp.disable`, `mcp.port.set`, `mcp.token.generate`, `mcp.token.revoke`, `mcp.permissions.set`, `mcp.tool.call` (Actor `mcp:<token_id>`, details tool/token_id/project_id/ok/duration_ms/error_code), `localapi.enable`, `localapi.disable`, `localapi.port.set`, `localapi.token.generate`, `localapi.token.revoke`, `localapi.request` (method/path/token_id/project_id/status/duration_ms/error_code), `ai.task.status` (source `external`), `agent.opencode.set`. Tidak ada token/rahasia di details.

## Sesi 18 — Backup & Import/Export (tanpa perubahan skema)

- Tidak ada migrasi baru. Backup memakai `VACUUM INTO` (salinan konsisten DB terbuka) ke `backups/myflow-YYYYMMDD-HHMMSS.db` + `backups/manifest.json` (bukan tabel DB). Restore menutup koneksi lewat `db.DB.ReplaceFile`, mengganti file `myflow.db` (+ menghapus `-wal`/`-shm` lama), lalu `Migrate` + `PRAGMA integrity_check`; bila gagal, file dikembalikan dari backup `pre_restore`.
- `app_settings` key baru: `backup.auto_enabled` (`"1"`/`"0"`, default `1`), `backup.interval_hours` (`1`–`720`, default `24`), `backup.retention` (`1`–`100`, default `7`). `auto` backup berotasi menyimpan `retention` terbaru; `manual` dan `pre_restore` tidak pernah dihapus otomatis.
- Export/import proyek memakai tabel yang sudah ada; daftar tabel & FK yang dipetakan ulang saat import: `project_ideas`, `requirements`, `user_stories` (`requirement_id`), `acceptance_criteria` (`requirement_id`, `story_id`), `architecture_decisions`, `architecture_modules`, `architecture_diagrams`, `architecture_chats`, `design_tokens`, `design_components`, `component_versions` (`component_id`), `database_schemas`, `database_columns` (`schema_id`), `api_endpoints`, `ui_pages`, `ui_nodes` (`page_id`, `parent_id`), `ui_node_relationships` (`from_node_id`, `to_node_id`), `ui_states` (`node_id`), `ui_interactions` (`node_id`), `ui_versions` (`page_id`), `backend_bindings` (`node_id`, `endpoint_id`), `validation_rules` (`binding_id`, `endpoint_id`), `response_schemas` (`endpoint_id`, `binding_id`), `ai_agent_configs`. `knowledge_index` diekspor di section `knowledge` tetapi tidak diimpor langsung — dibangun ulang lewat `ReindexProject` setelah commit. Import menjalankan `project.import` audit dan menghapus konflik (`node_key`, `route`, `decision_code`, dll.) sebelum transaksi; ID internal selalu baru.
- Audit action baru: `backup.create`, `backup.delete`, `backup.restore`, `backup.restore.failed`, `backup.settings.update`, `export.project`, `project.import`.
