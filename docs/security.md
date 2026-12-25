# Keamanan MyFlow — Model Ancaman & Kontrol

Dokumen ini merangkum model ancaman, kontrol keamanan yang diterapkan, serta cara memverifikasinya (PRD §7, §13, §18 AC-014, sesi 19).

## 1. Aset yang Dilindungi

| Aset | Lokasi | Sensitivitas |
|---|---|---|
| Password akun lokal | `users.password_hash` (argon2id PHC, tidak pernah plaintext) | tinggi |
| Token sesi | `config/session.bin` (DPAPI current-user) + hash SHA-256 di `user_sessions` | tinggi |
| API key provider AI | `ai_providers.api_key_enc` (blob DPAPI) | tinggi |
| Token MCP & Local API | hash di DB/app_settings, token asli di `config/mcp_tokens/*.bin` / `config/localapi_tokens/*.bin` (DPAPI) | tinggi |
| Data proyek & spesifikasi | SQLite `data/myflow.db` + `backups/` | sedang–tinggi |
| Source code workspace pengguna | folder proyek terhubung | tinggi |
| Audit log | `audit_logs` (tidak memuat nilai rahasia) | sedang |

## 2. Model Ancaman & Trust Boundary

1. **Aplikasi desktop single-user lokal** — tidak ada server jaringan; MCP & Local API opt-in dan hanya bind `127.0.0.1`.
2. **Renderer (WebView2) semi-terpercaya**: seluruh akses ke OS/DB melewati binding Wails `*App`; binding non-publik wajib sesi. Renderer tidak pernah menerima token sesi, API key, atau token MCP/Local API asli.
3. **Konten tidak tepercaya**: HTML halaman UI/UX & komponen Design System, respons AI, isi file proyek, argumen tool MCP, dan hasil import. Semua diperlakukan sebagai data, bukan instruksi.
4. **Agent/LLM**: output planner tidak tepercaya — setiap tool call melewati Permission Engine (default deny), path divalidasi ulang, perintah terminal tanpa shell & binary allowlist.
5. **Klien lokal lain di mesin yang sama**: hanya bisa mengakses MCP/Local API dengan bearer token; token asli hanya ditampilkan sekali. Origin asing ditolak (tanpa CORS wildcard).
6. **File berbahaya**: backup/export yang diimpor/direstore bisa rusak atau berisi key rahasia/tabel asing — divalidasi ketat sebelum menyentuh DB.

Di luar lingkup: penyerang dengan hak admin/akses penuh ke akun Windows pengguna (bisa membaca memori proses, DPAPI user, atau mengubah biner). Signing sertifikat & distribusi publik dikelola pengguna.

## 3. Kontrol per Area

### 3.1 Autentikasi & Sesi (`internal/auth`, `internal/secure`)
- Password **argon2id** (time=3, memory=64 MiB, threads=4, keyLen=32, salt 16 byte, PHC); pesan error login seragam (anti-enumerasi username) + perbandingan constant-time.
- Sesi: token acak 32 byte; DB hanya menyimpan SHA-256. Token aktif dienkripsi **DPAPI** di `config/session.bin`, tidak pernah dikirim ke renderer. Idle default 8 jam, absolut 7 hari (konfigurabel via `auth.idle_minutes`/`auth.absolute_days`, bukan lewat binding preferensi).
- **Rate limit login**: 5 gagal dalam 15 menit → kunci 60 detik; 10 gagal → kunci 15 menit (`MF-AUTH-429`).
- Restore sesi saat startup: token yang dipalsukan, dicabut, kedaluwarsa, atau file rusak ditolak dan file dihapus. Replay token yang sudah logout ditolak.
- Semua binding non-publik memakai `protected*` → `runBinding(requireAuth=true)` → `auth.RequireAuth` → `MF-AUTH-401` sebelum logic apapun berjalan. Hanya 4 binding publik: `AuthStatus`, `AuthSetup`, `AuthLogin`, `AuthLogout`.

### 3.2 Penyimpanan Rahasia
- API key provider dienkripsi `secure.Protect` (DPAPI current-user) sebelum masuk DB; hanya `hasKey` yang dikembalikan; key tidak pernah muncul di error/log/audit.
- Token MCP/Local API: 32 byte acak, prefix `mfmcp_`/`mflapi_`; hanya hash SHA-256 yang disimpan di DB/app_settings; token asli di DPAPI file; tampil sekali ke UI (representasi UI hanya `••••••••`).
- Log: `internal/logging` meredaksi atribut yang namanya mengandung `password`, `passwd`, `secret`, `token`, `api_key`, `authorization`, `cookie`, `credential` (termasuk group nest) menjadi `[REDACTED]`.
- Binding `GetSetting`/`SetSetting` **dibatasi** ke preferensi UI (`ui.theme`, `ui.locale`, `ui.last_project_id`) agar renderer tidak dapat menulis/membaca setting internal (mis. `localapi.tokens`, `localapi.enabled`, `mcp.enabled`, `agent.allowlist`, `backup.*`) yang bypass validasi/approval/audit.
- Backup memuat salinan DB (rahasia tetap terenkripsi DPAPI; file `session.bin` dan token files tidak ikut). Export memakai allowlist tabel & menyanitasi `project.settings` sehingga tidak pernah memuat rahasia.

### 3.3 Validasi Path Workspace (`internal/projects`, `internal/fspath`, `internal/agent/native`, `internal/gitx`, `internal/backup`, `internal/ai/context`)
- Folder proyek: menolak traversal `..`, prefix `\\?\`/`\\.\`/`//?/`, reserved device names Windows (`CON`, `NUL`, `COM1`… termasuk case-variant & ekstensi), karakter ilegal/kontrol, path > 260, root drive, folder sistem, dan folder data MyFlow (perbandingan case-insensitive di Windows).
- Resolusi nyata mengikuti **symlink, junction, dan reparse point Windows** (`internal/fspath.ResolveReal` memakai `GetFinalPathNameByHandle`) — `filepath.EvalSymlinks` tidak me-resolve junction di Go ini sehingga sebelumnya bisa menjadi bypass.
- Agent FS (`fs.read/list/search/write/delete`): path relatif wajib, tanpa `..`, absolut/drive, ADS (`:`, `::$DATA`), `.git` (case-insensitive), reserved names, ekor titik/spasi; target akhir wajib berada di dalam root workspace setelah resolusi junction/symlink (read maupun create).
- Git (`internal/gitx`): path relatif tanpa traversal/absolut/`.git` (case-insensitive)/reserved names; semua argumen memakai `--` + `GIT_LITERAL_PATHSPECS=1` (wildcard tidak diekspansi); nama branch/tag/revisi/hash divalidasi regex ketat (menolak awalan `-`, `..`, spasi, `@{`, `.lock`, karakter shell) sebelum menjadi argumen `git`; `git` dijalankan `exec` tanpa shell dengan timeout & `GIT_TERMINAL_PROMPT=0`.
- Context Compiler: hanya membaca `file_index` proyek yang lolos `safeRelPath`, bukan symlink, habit/folder induk ter-resolve tetap di dalam folder workspace; path jahat dicatat di `unknowns` dan diabaikan.
- Backup: nama file hapus wajib `filepath.Base` + manifest + `confirm=true`; validasi restore membaca file read-only (`mode=ro&immutable=1`, tanpa sidecar `-wal`/`-shm`); restore menghitung ulang checksum manifest.
- Import export: ZIP hanya membaca `manifest.json` + `spec.json` (tanpa ekstraksi ke disk), batas ukuran file 128 MB, entri ZIP 256 MB, maks 1000 entri, checksum `spec_sha256`, `format_version` wajib; key/tabel/kolom rahasia atau asing ditolak.

### 3.4 Permission Engine & Agent (`internal/ai/permissions`, `internal/agent/native`, `internal/gitx`, `internal/versioning`)
- Satu choke point `permissions.Engine.Authorize` (default deny untuk aksi tak dikenal).
- Matriks level L1–L4: `fs.delete`, `git.history`, `backup.restore`, `mcp.enable`, `decision.unlock`, dll. selalu **L4 (wajib approval)**; `MaxAutoLevel` hanya boleh L1–L3.
- Allowlist terminal: entri exact/prefix `:*`; menolak karakter shell `;&|<>`$(){}%^`, kontrol, newline, wildcard selain akhiran `:*`; perintah kandidat dicek `isSafeCommand`; mismatch `Target` vs `Params["command"]` dipaksa L4; `Params["require_approval"]=true` memaksa L4.
- Approval: hash kanonik action (JCS), TTL 15 menit, **sekali pakai** (audit `approval.used` persisten + memori), hash mismatch → tidak berlaku, approval kedaluwarsa/ditolak → `CheckApproved` false; `DecideInProject` memastikan approval milik proyek yang diminta.
- Tool terminal native: parser argv tanpa shell, hanya binary `git/go/npm/npx/node/wails`, menolak path binary, operator/substitusi shell, karakter kontrol; env minimal tanpa rahasia; timeout; kill process tree (Job Object Windows).
- Agent tidak dapat melakukan aksi di atas permission level task-nya.

### 3.5 Sandbox Kanvas & Sanitasi Konten
- `frontend/src/components/canvas/SandboxFrame.vue`: `<iframe sandbox="allow-scripts">` **tanpa** `allow-same-origin` (origin `null`, tidak punya akses ke `window.go`/Wails runtime/API parent) dan tanpa izin longgar lain (`allow-forms`, `allow-popups`, `allow-top-navigation`, …).
- Bridge `postMessage`: parent memverifikasi `event.source === iframe.contentWindow`, `origin === "null"`, `source === "myflow-canvas"`, dan tipe yang dikenal (`ready/inspect/console/error/navigate/resize/runtime-error`); payload disaring (batas panjang, koordinat finite, skema `javascript:/data:/vbscript:` ditolak, karakter kontrol dibuang).
- Dokumen preview UI/UX & Design System membawa **CSP ketat** (keduanya kini seragam): `default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; img-src data:; connect-src 'none'; form-action 'none'; base-uri 'none'; frame-src 'none'; object-src 'none'; font-src 'none'` — memblokir network, frame, form, dan base-uri. `<base>` dan `<meta http-equiv>` milik halaman pengguna dibuang; doctype ganda diabaikan. Mode DEBUG tidak menyertakan bridge preview/inspect.
- Markdown AI: `markdown-it` dengan `html: false` + `DOMPurify.sanitize`; seluruh `v-html` di frontend memakai `renderMarkdown(...)`.
- Export HTML: seluruh konten di-escape, tanpa `<script>`.

### 3.6 MCP Server & Local API (`internal/mcp`, `internal/localapi`)
- Nonaktif default; bind hanya `127.0.0.1`; token Bearer wajib untuk semua endpoint & tool.
- Perbandingan token constant-time terhadap hash; token dicabut ditolak; scope terpisah `read`/`write`/`read_write`; project scope (`MF-MCP-FORBIDDEN` untuk proyek lain / tool di luar scope).
- HTTP MCP: hanya `POST /mcp` (405/404/415 untuk lainnya); `Origin` asing → 403 tanpa header CORS wildcard; origin loopback diizinkan; body > 1 MB → 413; rate limit per token (default 60/menit) → 429 + `Retry-After`, terisolasi antar token; timeout server; graceful shutdown.
- Local API: seluruh endpoint baca; scope read wajib; Origin asing → 403; tanpa header `Origin` tetap wajib bearer token (tidak ada celah CSRF); rate limit per token; project scope membatasi daftar/context/task.
- Audit `mcp.tool.call` / `localapi.request` untuk setiap panggilan (tanpa token).
- Mode stdio (`myflow.exe mcp --stdio`) memakai token yang sama (env/`--token-file`/`--token`).

### 3.7 Injeksi & Input
- Semua query SQL memakai placeholder parameter (`?`), termasuk FTS5 (`MATCH ?`) dan LIKE (wildcard `%`/`_`/`\` di-escape di `SearchFiles`); nama tabel/kolom dinamis hanya dari allowlist konstanta (`exportx`, `import`).
- Command injection: tidak ada pemanggilan shell (`exec.CommandContext` dengan argv array) untuk git, terminal native, dan git archive export; argumen divalidasi dan dipisah `--`.
- Nilai output AI divalidasi JSON Schema + aturan referensial sebelum dipakai/dipersist.

## 4. Verifikasi & Bukti (sesi 19)

- **Go security suite**: `internal/security/` (path traversal proyek/context/backup/export, injeksi SQL, kontrol HTTP MCP/Local API, CSP & sanitasi preview kanvas/design, invarian statis sandbox/v-html), `internal/agent/native/security_test.go` (bypass path & injeksi terminal), `internal/gitx/security_test.go` (path/ref/revisi/pesan commit), serta root `app_security_test.go` (`TestSecurity*`: enumerasi 210 binding via reflection + generated `App.js`, replay/token palsu sesi, rate limit login, pemindaian kebocoran rahasia end-to-end di DB/log/backup/config/export, resistansi bypass Permission Engine, whitelist setting preferensi).
- **Frontend**: `frontend/src/lib/security.spec.ts` (20+ payload XSS Markdown, spoofing bridge) dan `internal/security/static_test.go` (SandboxFrame, iframe, v-html, `allow-same-origin`, `markdown.ts`).
- **`scripts/security-check.ps1`**: menjalankan security test suite Go + Vitest security, memindai `build/bin/*.exe` (myflow + installer) dan `frontend/dist` terhadap pola private key/API key/token literal/credential fixture, memastikan CSP ketat ada di exe, `allow-scripts` ada dan `allow-same-origin` tidak ada di bundle, serta tidak ada file credential ter-track git.
- Hasil nyata tercatat di [`docs/release.md`](docs/release.md) (release gate checklist).

## 5. Temuan Hardening yang Diperbaiki di Sesi 19

| Temuan | Dampak | Perbaikan |
|---|---|---|
| `filepath.EvalSymlinks` tidak me-resolve junction Windows pada validasi path agent `fs.*` | Junction di workspace dapat dipakai `fs.write`/create ke folder luar workspace | `internal/fspath.ResolveReal` (junction-aware) dipakai native FS & Context Compiler; diuji dengan `mklink /J` |
| `gitx.validateRelPath` memeriksa `.git` case-sensitive & env `GIT_LITERAL_PATHSPECS=1` belum terpasang | Di Windows `.GIT/config` menunjuk folder git yang sama; wildcard pathspec dapat memperluas path | Pemeriksaan `.git` case-insensitive, reserved name/ekor titik-spasi ditolak, `GIT_LITERAL_PATHSPECS=1` di env git |
| Binding `GetSetting`/`SetSetting` menerima key internal apa pun | Renderer dapat menulis `localapi.tokens` (forging hash token), mengubah `mcp.enabled`/`backup.*`/`agent.allowlist` tanpa validasi/approval/audit | Whitelist key preferensi UI (`ui.theme`, `ui.locale`, `ui.last_project_id`); key lain ditolak `MF-VAL-400` |
| Preview Design System CSP belum memuat `frame-src/object-src/font-src 'none'` | Perlindungan lebih lemah dari kanvas UI/UX | CSP disamakan ketat dengan UI/UX |
| `runAuto` backup memakai context scheduler yang dibatalkan saat shutdown | VACUUM INTO yang dibatalkan dapat menahan handle DB melewati `Close` (test flaky/gagal cleanup) | Operasi backup memakai context timeout sendiri (tidak dibatalkan shutdown); `Stop()` tetap menunggu selesai |

## 6. Risiko Residual & Catatan

- **Code signing** belum disertakan (sertifikat tidak ada di repo); installer/exe unsigned menampilkan peringatan SmartScreen. Langkah signing didokumentasikan di [`docs/release.md`](docs/release.md).
- MCP/Local API memerlukan token; pengguna yang membagikan token memberi akses baca (dan tulis task MCP) sesuai scope — cabut token bila tidak dipakai.
- DPAPI mengikat rahasia ke akun Windows pengguna; backup yang dipindah ke akun/mesin lain tidak dapat mendekripsi API key (dideteksi & di-reset saat restore).
- OpenCode adapter berada di balik feature flag default off dan bergantung pada binary/versi eksternal (`v2.0.16` terverifikasi); kontrak yang tidak terpetakan ke Permission Engine ditolak.
