# Sesi 11 — Backend Wiring

| Field | Nilai |
|---|---|
| Session ID | 11 |
| Phase | Phase 4 — Backend Engineering |
| Prasyarat | Sesi 10 `DONE` |
| Lingkup | API registry, backend bindings, validasi, response schema, endpoint tester, error mapping |

## Tujuan

Menu **Backend Wiring** berfungsi: node UI dapat dihubungkan ke endpoint API, tabel database, payload, aturan validasi, dan skema respons; binding dapat dikunci; endpoint tester bekerja hanya ke target yang diizinkan; error terkait binding tercatat di `debug_logs`.

## Baca dulu

- `docs/petunjuk3.md` §4.7, §6, §7.2, §18 AC-007
- `internal/uiux`, `internal/debugx`, `SandboxFrame.vue`

## Lingkup Pekerjaan

1. **`internal/backend`**
   - **API endpoints** (`api_endpoints`): CRUD `{method: GET|POST|PUT|PATCH|DELETE, route (/...), summary, description, auth_rules_json, status: draft|locked}`; route+method unik per proyek; validasi format route.
   - **Bindings** (`backend_bindings`): CRUD `{node_id (FK ui_nodes milik proyek), endpoint_id (FK api_endpoints), request_schema_json, response_schema_json, db_mapping_json {table, columns:[{name,type,nullable,locked}]}, validation_json, error_handling_json, status: draft|locked}`. Satu node boleh banyak binding. Validasi JSON Schema (draft-07/2020-12 subset) untuk request/response; error validasi jelas.
   - **Lock**: binding/node_key/route/kolom yang `locked` tidak dapat diubah lewat `Update`; perubahan wajib lewat `UnlockBinding`/`UnlockEndpoint` eksplisit (binding terkunci saja; audit log). Status endpoint lock juga melindungi method/route.
   - **Database mapping**: `database_schemas` & `database_columns` (nama tabel, kolom, tipe, nullable, locked) CRUD ringan; validasi kolom yang direferensikan binding ada di skema.
   - **Validation rules & response schemas**: `validation_rules` CRUD (field, rule: required|string|numeric|integer|min|max|regex|enum, value, message) terkait binding/endpoint; `response_schemas` CRUD.
   - **Endpoint Tester** `TestEndpoint(projectID, request{method, url, headers, body, binding_id?})`:
     - Izinkan **hanya** origin di allowlist proyek (`project_settings.endpoint_test_allowlist`, default `["http://localhost","http://127.0.0.1"]`, dapat ditambah pengguna lewat Settings dengan peringatan; `https` ke host lain wajib ditambah eksplisit; tolok penolakan `MF-PERM-NETWORK`).
     - Timeout 10 detik; tidak mengikuti redirect ke origin di luar allowlist; batasi ukuran respons (1 MB); kembalikan `{status, headers, body, duration_ms, size_bytes}`; simpan ke `test_runs`/`test_results`; audit log.
     - Mode **Mock Response**: `MockOutcome(bindingID, scenario: success|error)` mengembalikan response sesuai schema/error_handling tanpa jaringan — berlabel jelas `mock: true`.
   - `SaveBindingError` via debugx (source `api`).
2. **Bindings**: `ApiEndpointsList/Create/Update/Delete/Unlock`, `BackendBindingsList/Create/Update/Delete/Unlock`, `BackendBindingGet`, `DatabaseSchemaList/Save`, `ValidationRulesList/Save`, `ResponseSchemasList/Save`, `EndpointTest`, `EndpointMockOutcome`, `ProjectAllowlistUpdate`.
3. **Frontend — `views/BackendWiringView.vue`**
   - Kanvas halaman (reuse komponen dari sesi_09/10: `SandboxFrame`, mode INSPECT/DEBUG, pilih halaman, breakpoint). Klik node di INSPECT → **`SpecDrawer.vue`** slide-over kanan 380px:
     - Node ID (read-only, monospace), nama/label node.
     - Endpoint: pilih endpoint existing atau buat baru (method, route), status lock.
     - Database mapping: pilih tabel + kolom (dengan penanda `locked`), atau tambah skema.
     - Request payload (JSON, contoh dari schema) & Response schema; Validation rules; Error handling; Auth rules.
     - Status binding Draft/Locked + tombol Kunci/Buka Kunci (dengan konfirmasi).
     - **Tester**: method+URL terisi dari endpoint, tombol "Test Endpoint" → panel hasil (status, durasi, body terformat, error), tombol "Mock Success"/"Mock Error" berlabel mock.
   - Node tanpa halaman: daftar node dari semua halaman agar tetap bisa dihubungkan.
   - Error dari tester ditawarkan "Simpan ke Debug Log" / otomatis tercatat sebagai debug log source `api` dengan node_key.
   - i18n penuh.
4. **Test**
   - Go: CRUD + validasi; lock menolak update; unlock audit; allowlist menolak host lain; tester ke `httptest.Server` di 127.0.0.1 (sukses, error 500, timeout, redirect lintas host ditolak); mock outcome; skema kolom tervalidasi.
   - FE: SpecDrawer render binding & validasi JSON; state lock read-only; hasil tester.
   - E2E: buka backend wiring → inspect node → buat endpoint (mock bridge) → simpan binding → lock → percobaan edit ditolak → test endpoint (mock httptest) menampilkan status.

## Acceptance Criteria (AC-007)

- Node terhubung ke endpoint & database mapping; request/response schema tervalidasi; endpoint tester bekerja pada target diizinkan dan menolak yang lain; perubahan locked binding butuh unlock eksplisit + tercatat.
- `scripts/verify.ps1` (+ E2E) lulus.

## Verifikasi

```
npm --prefix frontend run test:e2e
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Export OpenAPI (sesi_18); AI mengisi binding otomatis (sesi_14).

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
