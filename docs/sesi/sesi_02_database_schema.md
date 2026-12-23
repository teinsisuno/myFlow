# Sesi 02 — Database Schema & Repository Foundation

| Field | Nilai |
|---|---|
| Session ID | 02 |
| Phase | Phase 0/1 — Data Architecture |
| Prasyarat | Sesi 01 `DONE` |
| Lingkup | Migrasi skema lengkap, deletion semantics, index, helper DB, audit log, test |

## Tujuan

Mewujudkan skema database MyFlow sesuai `docs/petunjuk3.md` §11 secara lengkap dan teruji, beserta helper transaksi/ID/waktu dan layanan audit log, sebagai fondasi semua domain.

## Baca dulu

- `docs/petunjuk3.md` §4.2, §6, §7.2, §11, §9.3, §14.2, §15.2
- `docs/database.md`, `internal/db/`

## Lingkup Pekerjaan

1. **Migrasi `0002_schema.sql`** (boleh dipecah per domain `0002..000N` bila lebih rapi) berisi semua tabel §11.3 dengan UUID `TEXT` PK, `project_id` + FK, timestamp UTC ISO 8601 `TEXT`, kolom status dengan CHECK constraint, dan index pada FK/kolom query utama:
   - System/Auth: `users` (username UNIQUE NOCASE, password_hash), `user_sessions` (user_id FK, token_hash UNIQUE, created_at, expires_at, last_seen_at, revoked_at), `rate_limit_events`.
   - Project: `projects` (soft delete `deleted_at`, status, template_id, timestamps), `project_settings` (project_id + key unik), `project_templates`, `project_folders` (project_id, path, kind, is_active).
   - Requirements: `project_ideas` (4 field wajib + field tambahan), `requirements`, `user_stories`, `acceptance_criteria` (relasi ke requirement/story, status draft/approved/rejected/superseded).
   - Architecture: `architecture_chats`, `architecture_decisions` (decision_code unik per proyek, title, description, rationale, alternatives_json, status draft/approved/locked/superseded, version, approved_at), `architecture_modules`, `architecture_diagrams`.
   - Design: `design_tokens` (category, token_key, value; UNIQUE(project_id, token_key)), `design_components` (component_key UNIQUE per proyek, name, category, html, css, tailwind, spec_json, description, version), `component_versions`.
   - UI/UX: `ui_pages` (name, route, description, layout_json, ux_flow_json, responsive_rules_json, version), `ui_nodes` (page_id, node_key, tag, label, parent_id, classes, tailwind_classes, position_json, spec_json; UNIQUE(project_id, node_key)), `ui_node_relationships`, `ui_interactions`, `ui_states`, `ui_versions`.
   - Backend: `api_endpoints` (method, route, summary, auth_rules_json, status, UNIQUE(project_id, method, route)), `backend_bindings` (node_id FK ui_nodes, endpoint_id FK, request_schema_json, response_schema_json, db_mapping_json, validation_json, error_handling_json, status draft/locked), `database_schemas`, `database_columns`, `validation_rules`, `response_schemas`.
   - AI: `ai_providers` (kind, name, base_url, api_key_enc BLOB NULL, has_key flag, extra_json), `ai_models` (provider_id, model_id, context_budget, supports_json_schema, cost_json), `ai_agent_configs`, `ai_sessions`, `ai_messages`, `ai_tasks` (kolom §11.3 + status CHECK), `ai_task_events`, `ai_usage_records`, `approvals`, `context_packs`.
   - Knowledge: `knowledge_index` (+ FTS5 virtual table `knowledge_fts` content=`knowledge_index` + trigger sinkronisasi), `file_index`.
   - Versioning: `project_snapshots`, `version_changes`, `audit_logs`.
   - Development: `git_repositories`, `git_branches`, `git_commits`, `debug_logs` (page_id, node_key, task_id, severity, message, stack_trace, source, resolution_status open/resolved/ignored, debug meta), `test_runs`, `test_results`.
   - Integration: `mcp_servers`, `mcp_permissions`, `external_integrations`.
2. **Deletion semantics** sesuai tabel §11.4 (CASCADE untuk anak proyek; SET NULL untuk snapshot/audit; soft delete proyek; purge permanen menghapus baris).
3. **Helper DB** (`internal/db`):
   - `WithTx(ctx, db, fn)` rollback on error/panic; `NewID()` UUID v4 (crypto/rand); `NowUTC()` string ISO 8601; `dbtest.OpenTemp(t)` membuka SQLite temp + migrasi penuh untuk test.
   - Pastikan error constraint dipetakan ke `apperr` `MF-DB-*` yang jelas.
4. **Audit log** (`internal/audit`): `Log(ctx, execer, Entry{Actor, Action, EntityType, EntityID, ProjectID, DetailsJSON})` dan `List(ctx, db, filter)`; dipakai sesi-sesi berikutnya.
5. **Dokumentasi** `docs/database.md`: daftar tabel per domain, relasi penting, tabel deletion behavior §11.4, cara menambah migrasi.
6. **Test**:
   - Migrasi dari kosong sampai versi terbaru sukses; menjalankan ulang tidak error.
   - Setiap tabel yang diharapkan ada (query `sqlite_master`).
   - FK enforcement: insert anak dengan parent tidak ada gagal; hapus proyek meng-cascade anak; `ui_nodes.node_key` unik per proyek.
   - FTS5: insert `knowledge_index` → `knowledge_fts` dapat dicari; update/hapus tersinkron.
   - Audit log insert/list.

## Acceptance Criteria

- Seluruh tabel §11.3 ada dengan FK & index; CHECK constraint status menolak nilai tidak valid.
- Semua test pada poin 6 lulus.
- `docs/database.md` akurat.
- `scripts/verify.ps1` lulus.

## Verifikasi

```
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Repository/service per domain (dibuat di sesi masing-masing di atas helper ini).
- Seed data (kecuali template bawaan yang ditentukan sesi_05).

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
