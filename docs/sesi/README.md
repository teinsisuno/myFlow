# Sesi Pengerjaan MyFlow

Folder ini memecah implementasi `docs/petunjuk3.md` (PRD v1.1.0) menjadi sesi-sesi berurutan. Setiap sesi dirancang selesai dalam satu percakapan agent.

## Cara memulai sesi

Tulis perintah ke agent, contoh:

```
kerjakan sesi_01_engineering_foundation.md
```

Agent wajib membaca, berurutan:
1. `CLAUDE.md` (root repo)
2. `docs/petunjuk3.md` (PRD — SSOT)
3. File sesi yang diminta
4. `docs/sesi/STATUS.md`
5. Dokumen & kode terkait yang disebut di file sesi

## Daftar sesi

| # | File | Phase | Fokus |
|---|---|---|---|
| 01 | `sesi_01_engineering_foundation.md` | 0 | Repo, scaffold Wails+Vue, config, logging, error, SQLite + migration runner, CI, docs, build |
| 02 | `sesi_02_database_schema.md` | 0/1 | Skema lengkap + deletion semantics + helper DB + audit log |
| 03 | `sesi_03_auth_session.md` | 1 | First-run setup, argon2id, login, sesi, rate limit, DPAPI, auth guard |
| 04 | `sesi_04_app_shell.md` | 1 | Router, sidebar/header, tema, i18n, Settings & Activity frame, route guard |
| 05 | `sesi_05_projects_dashboard.md` | 1 | Multi-project, template, folder workspace, autosave, dashboard, single-instance, E2E infra |
| 06 | `sesi_06_idea_requirements.md` | 2 | The Idea, requirements, user stories, acceptance criteria |
| 07 | `sesi_07_knowledge_architecture.md` | 2 | Knowledge engine + FTS5, file_index, chat arsitektur, decision registry + lock, export |
| 08 | `sesi_08_design_system.md` | 3 | Design token, komponen, versi, preview sandbox, Inspector popup |
| 09 | `sesi_09_ui_pages_canvas.md` | 3 | UI pages, node registry + rekonsiliasi `data-myflow-id`, kanvas sandbox, PREVIEW/INSPECT, UX state/flow |
| 10 | `sesi_10_ui_debug_mode.md` | 3 | Mode DEBUG, bridge error/console, overlay, pemetaan node, `debug_logs` |
| 11 | `sesi_11_backend_wiring.md` | 4 | API registry, backend bindings, validasi, endpoint tester, error mapping |
| 12 | `sesi_12_ai_providers_context.md` | 5 | Provider adapter, enkripsi API key DPAPI, JSON Schema, Context Compiler, Response Validator |
| 13 | `sesi_13_ai_tasks_permissions.md` | 5 | Task engine + state machine, antrian, cancel, crash recovery, Permission Engine, approvals |
| 14 | `sesi_14_ai_features.md` | 5 | Fitur AI di menu 2–5 + approval draft, AI fix workflow |
| 15 | `sesi_15_git_versioning.md` | 7 | Git CLI integration, proteksi perubahan, snapshot, diff, rollback |
| 16 | `sesi_16_native_agent.md` | 6 | ExecutionEngine, Task Contract, Native Agent, tool + approval, log, crash recovery |
| 17 | `sesi_17_mcp_local_api_opencode.md` | 8 | MCP server + tools + permission, Local API, OpenCode adapter (feature flag) |
| 18 | `sesi_18_import_export_backup.md` | 9 | Import/export semua format, backup/restore/scheduling, validasi |
| 19 | `sesi_19_production_hardening.md` | 9 | Security test suite, performa, installer, signing, CI release, release gate |

## Aturan sesi

1. **Hanya kerjakan lingkup sesi.** Jangan melompati sesi berikutnya. Temuan untuk sesi lain dicatat di bagian "Pending Work" laporan.
2. **Prasyarat belum selesai?** Jika sesi sebelumnya belum ada di `STATUS.md` sebagai `DONE`, berhenti dan laporkan ke pengguna.
3. **Verifikasi wajib.** Setiap sesi harus lulus `scripts/verify.ps1` (atau perintah setara) dan kriteria tambahan di file sesi. Jangan klaim selesai tanpa output verifikasi.
4. **Tanpa fitur palsu.** Tidak ada tombol tanpa fungsi, data dummy yang tampak asli, atau simulasi sukses. Placeholder yang belum berfungsi harus berlabel jelas.
5. **Kontrak lintas sesi mengikuti `docs/petunjuk3.md`** — nama tabel, binding, event, format ID, kode error. Bila PRD ambigu dan menyangkut DB/keamanan/arsitektur, berhenti dan tanya pengguna.
6. **Perbarui `docs/sesi/STATUS.md`** setelah selesai (status, tanggal, catatan singkat) dan tulis laporan akhir.
7. **Git**: commit perubahan per sesi (pesan jelas) setelah verifikasi lulus; jangan commit node_modules/dist/build/bin/DB lokal.
8. **Dokumentasi**: perbarui `docs/architecture.md`, `docs/database.md`, `docs/development.md`, `docs/coding-standards.md` bila sesi mengubahnya.

## Format laporan akhir sesi

```markdown
## Laporan sesi_NN — <judul>

### Completed Tasks
- ...

### Modified Files
- path — ringkasan

### New Files
- path — ringkasan

### Database Changes
- migrasi/kolom/tabel baru, atau "tidak ada"

### Test Results
- perintah → hasil (lulus/gagal, jumlah test)

### Known Issues
- ...

### Pending Work (untuk sesi berikutnya)
- ...

### Architectural Decisions
- keputusan yang diambil + alasan singkat
```
