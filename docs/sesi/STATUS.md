# Status Pengerjaan Sesi

Legenda: `PENDING` · `IN_PROGRESS` · `DONE` · `BLOCKED`

| # | Sesi | Status | Tanggal | Catatan |
|---|---|---|---|---|
| 01 | `sesi_01_engineering_foundation.md` | DONE | 2026-12-24 | Fondasi Wails v2+Vue 3+TS+Tailwind v4; config/logging/redaksi/apperr; SQLite modernc + migration runner (`0001_init`); `appmeta` + binding Health/GetAppInfo/GetSetting/SetSetting; CI; docs; `scripts/verify.ps1` lulus; `wails build` → `build/bin/myflow.exe`; smoke test OK |
| 02 | `sesi_02_database_schema.md` | DONE | 2026-12-24 | Migrasi 0002–0013 (56 tabel + FTS5 `knowledge_fts` + trigger; semua FK ber-index); `db.WithTx/NewID/MapError`, `dbtest.OpenTemp`; paket `internal/audit`; 49 test Go lulus; docs/database.md diperbarui; verify + smoke OK |
| 03 | `sesi_03_auth_session.md` | DONE | 2026-12-24 | `internal/secure` DPAPI (crypt32); `internal/auth` argon2id PHC + service sesi backend (token DPAPI di `session.bin`, DB hash-only), rate limit 5/60dtk & 10/15mnt, idle 8j absolut 7h konfigurabel; guard binding `public`/`protected` + panic recovery; UI SetupView/LoginView + string id.ts; audit; test Go + 7 Vitest auth lulus |
| 04 | `sesi_04_app_shell.md` | DONE | 2026-12-24 | Router hash + guard auth di setiap navigasi (refresh `AuthStatus`); App Shell (Sidebar 240px, Header 48px, ActivityPanel slide-over 380px); tema dark/light & i18n id/en (vue-i18n) dipersist ke `app_settings` (`ui.theme`, `ui.locale`); `SettingsView` 7 tab (Umum & Tentang berfungsi, sisanya panel info tanpa kontrol palsu); 6 view placeholder berlabel jelas; 130 Vitest (+112) lulus; `verify.ps1` + `wails build` OK; smoke start OK |
| 05 | `sesi_05_projects_dashboard.md` | DONE | 2026-12-24 | `internal/projects` (CRUD proyek, template seed idempoten + CRUD user, validasi folder symlink/junction/network read-only, `ScanFolder` → `file_index`, `DashboardSummary` bobot §4.2, audit); 17 binding terproteksi (+ `ProjectTemplateDelete`); single-instance mutex `Local\MyFlow.SingleInstance` + MessageBox; frontend `stores/project`, ProjectSwitcher/ProjectFormModal/ManageProjectsModal, `DashboardView` nyata, `useAutosave`; 135 Go test (+50), 187 Vitest (+57), Playwright E2E 2 skenario; `verify.ps1` + `wails build` + smoke OK |
| 06 | `sesi_06_idea_requirements.md` | DONE | 2026-12-24 | `internal/idea` (`project_ideas` upsert + status `complete`/`draft` terhitung; `requirements`/`user_stories`/`acceptance_criteria` CRUD, edit → version+1, transisi status tervalidasi + audit, relasi opsional per proyek, isolasi proyek); 15 binding terproteksi (`IdeaGet`/`IdeaSave`, `Requirements*`, `UserStories*`, `AcceptanceCriteria*`); `IdeaView` nyata (grid 2×2 empat field + field tambahan collapsible, autosave 800ms + tombol Simpan + peringatan field wajib + catatan fitur AI belum aktif; tab Requirements/User Stories/Acceptance Criteria dengan badge status/sumber, filter, CRUD, Setujui/Tolak); i18n id/en; 26 Go test baru, 225 Vitest (+38), 4 Playwright E2E (+2); `verify.ps1` + `wails build` OK |
| 07 | `sesi_07_knowledge_architecture.md` | DONE | 2026-12-24 | `internal/knowledge` (`knowledge_index` + FTS5 search/bm25 aman, overview, `RefreshEntity`/`ReindexProject` 11 kategori, `FileIndexRefresh` delegasi `ScanFolder`, `SearchFiles` LIKE ter-escape) + hook indeks dari idea & architecture; `internal/architecture` (chat messages, decision registry `ADR-001` berurutan, transisi `draft→approved→locked`, `UnlockDecision` eksplisit + audit, supersede, compare field-wise, modul, diagram, export Markdown/JSON); 22 binding terproteksi; `ArchitectureView` split 70/30 (chat markdown `markdown-it` `html:false` + DOMPurify, selector AI nonaktif beralasan, tab Decisions/Modules/Diagram/Export, indikator LOCKED mencolok, dialog buka kunci, modal compare); i18n id/en; 29 Go test baru, 261 Vitest (+36), 5 Playwright E2E (+1); `verify.ps1` + `wails build` OK; review fix: token FTS dipecah pada tanda baca (`ADR-001`, `e-commerce`, `src/app.ts` dapat dicari) |
| 08 | `sesi_08_design_system.md` | PENDING | — | — |
| 09 | `sesi_09_ui_pages_canvas.md` | PENDING | — | — |
| 10 | `sesi_10_ui_debug_mode.md` | PENDING | — | — |
| 11 | `sesi_11_backend_wiring.md` | PENDING | — | — |
| 12 | `sesi_12_ai_providers_context.md` | PENDING | — | — |
| 13 | `sesi_13_ai_tasks_permissions.md` | PENDING | — | — |
| 14 | `sesi_14_ai_features.md` | PENDING | — | — |
| 15 | `sesi_15_git_versioning.md` | PENDING | — | — |
| 16 | `sesi_16_native_agent.md` | PENDING | — | — |
| 17 | `sesi_17_mcp_local_api_opencode.md` | PENDING | — | — |
| 18 | `sesi_18_import_export_backup.md` | PENDING | — | — |
| 19 | `sesi_19_production_hardening.md` | PENDING | — | — |
