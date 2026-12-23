# Sesi 17 — MCP Server, Local API & OpenCode Adapter

| Field | Nilai |
|---|---|
| Session ID | 17 |
| Phase | Phase 8 — MCP & External Integration |
| Prasyarat | Sesi 16 `DONE` |
| Lingkup | MCP server (HTTP 127.0.0.1 + stdio), tools + permission + audit, Local API, OpenCode adapter (feature flag) |

## Tujuan

External AI agent dapat membaca project knowledge dan mengirim status/laporan melalui MCP dengan autentikasi, scope read/write terpisah, rate limit, dan audit. Local API tersedia opt-in. OpenCode adapter diimplementasikan di belakang feature flag dengan verifikasi kontrak nyata — jujur bila tidak tersedia.

## Baca dulu

- `docs/petunjuk3.md` §5.5 (Mode A), §10, §13.3, §18 AC-012
- `internal/agent` (ExecutionEngine, registry), `internal/secure`, `internal/audit`, `internal/ai/tasks`

## Lingkup Pekerjaan

1. **`internal/mcp`**
   - Konfigurasi (`mcp_servers`, `mcp_permissions` di DB + `app_settings`): **nonaktif by default**; mengaktifkan = protected action (konfirmasi + audit). Port default 34115 (konfigurasi), bind **hanya `127.0.0.1`**.
   - Token: dibuat acak 32 byte, ditampilkan **sekali** ke pengguna saat generate, disimpan DPAPI; verifikasi constant-time via header `Authorization: Bearer <token>`; scope per token (`read`, `write` atau `read+write`, project scope tertentu atau semua).
   - Transport **Streamable HTTP** JSON-RPC 2.0: `initialize`, `notifications/initialized`, `tools/list`, `tools/call`, `ping`; respons JSON (stream opsional); batas ukuran body (1 MB); **tanpa CORS wildcard**; tolak `Origin` yang tidak dikenal; rate limit per token (mis. 60 req/menit → `429`); audit setiap call (tool, token id, project, hasil, durasi — tanpa isi rahasia); graceful shutdown.
   - **Tools** dengan JSON Schema input/output di `internal/mcp/tools/*.schema.json`:
     - read: `myflow.get_project`, `myflow.get_requirements`, `myflow.get_architecture`, `myflow.get_design_tokens`, `myflow.get_ui_spec`, `myflow.get_selected_node` (arg `node_key`), `myflow.get_backend_bindings`, `myflow.get_project_context` (memakai Context Compiler; catat context hash), `myflow.get_task` (arg `task_id`).
     - write: `myflow.update_task_status` (transisi status yang diizinkan dari luar: hanya task yang dibuat untuk integrasi/eksternal; tidak bisa `completed` palsu tanpa laporan), `myflow.submit_change_report` (simpan laporan + changed files + test results ke task, event `ai_task_events`).
     - Scope `read` menolak tool write (`MF-MCP-FORBIDDEN`); project scope memfilter query; validasi argumen terhadap schema; error JSON-RPC rapi.
   - Mode **stdio**: `myflow.exe mcp --stdio --project <id>` (token dari arg/file/env) — logika tool sama.
2. **`internal/localapi`**
   - HTTP API lokal opt-in (default nonaktif), `127.0.0.1` saja, bearer token terpisah (DPAPI), scope, rate limit, validasi, audit, shutdown cleanup. Endpoint minimal: `GET /api/v1/health`, `GET /api/v1/projects`, `GET /api/v1/projects/{id}/context`, `GET /api/v1/tasks/{id}`; selaras dengan MCP (tidak menduplikasi logika).
3. **`internal/agent/opencode`**
   - Feature flag `experimental.opencode.enabled` (default `false`, di Settings → Agent).
   - Langkah pertama: **verifikasi** antarmuka OpenCode yang terpasang di mesin (versi `opencode --version`, dokumentasi/SDK resmi yang tersedia). Implementasi `ExecutionEngine` adapter memakai SDK/CLI resmi yang terverifikasi (mis. sesi server/CLI JSON events), termasuk: session management, prompt submission, streaming output, tool activity, file change reporting, permission handling (map ke `PermissionEngine` MyFlow; tak terpetakan = deny), error reporting, session recovery.
   - Bila kontrak tidak dapat diverifikasi/diuji: `Capabilities().Available=false`, alasan jelas di UI & laporan; **jangan** membuat simulasi. Adapter tetap lulus kompilasi & terdaftar di registry.
   - Bila tersedia: test integrasi terhadap binary OpenCode (skip otomatis bila tidak ada) dengan mock/temp workspace; requirement tetap dikendalikan MyFlow.
4. **Bindings & Settings UI**
   - `McpStatus`, `McpEnable/Disable`, `McpTokenGenerate` (mengembalikan token sekali), `McpPermissionsList/Set`, `LocalApiStatus/Enable/Disable/TokenGenerate`, `OpenCodeStatus/SetEnabled`.
   - Settings → **MCP & Local API**: toggle (konfirmasi untuk enable), port, tampilkan token sekali dengan tombol salin, daftar token/scope/revoke, contoh konfigurasi klien MCP (`{"mcpServers":{"myflow":{"url":"http://127.0.0.1:34115/mcp","headers":{"Authorization":"Bearer ..."}}}}`), rate limit info. Tab Agent menampilkan toggle OpenCode + status ketersediaan.
5. **Test**
   - MCP: initialize/tools list/schema valid; auth missing/wrong token 401; scope read menolak write; project scope isolasi; rate limit; body terlalu besar; origin asing ditolak; audit tercatat; `get_project_context` menghasilkan context ber-hash; `submit_change_report` menambah event & tidak bisa memalsukan completed tanpa laporan.
   - Local API: nonaktif default; token; 127.0.0.1 bind; endpoint.
   - OpenCode: registry & capability jujur; flag off → tidak tersedia.
   - FE: Settings MCP menampilkan token sekali saja lalu tersamar; revoke.

## Acceptance Criteria (AC-012)

- MCP server dapat dijalankan (opt-in, 127.0.0.1, token); external agent membaca project context; permission read/write terpisah; perubahan via MCP tercatat & ter-audit; rate limit bekerja.
- Local API aman & opt-in. OpenCode adapter berstatus jujur (tersedia/unavailable) di belakang feature flag.
- `scripts/verify.ps1` lulus.

## Verifikasi

```
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Ekspos MCP ke jaringan publik (dilarang); auto-install OpenCode.

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
