# Arsitektur MyFlow

Dokumen ini menjelaskan arsitektur implementasi. Sumber kebenaran kebutuhan tetap `docs/petunjuk3.md`.

## 1. Gambaran Besar

```text
┌─────────────────────────────────────────────────────────────┐
│ Wails WebView2 (Windows)                                    │
│                                                             │
│  Vue 3 + TypeScript + Pinia + Tailwind v4                   │
│  frontend/src                                               │
│      │  memanggil binding Wails (async, Promise)            │
│      ▼                                                      │
│  frontend/wailsjs (generated — jangan diedit manual)        │
└──────┼──────────────────────────────────────────────────────┘
       │ IPC Wails (JSON)
┌──────▼──────────────────────────────────────────────────────┐
│ Go backend (module `myflow`)                                │
│                                                             │
│  main.go            entry point Wails, embed frontend/dist  │
│  app.go             App struct: binding tipis + lifecycle   │
│      │                                                      │
│      ▼                                                      │
│  internal/<domain>  service + repository (business logic)   │
│      │                                                      │
│      ▼                                                      │
│  internal/db        SQLite (modernc.org/sqlite) + migrasi   │
└─────────────────────────────────────────────────────────────┘
```

Aturan lengkap ada di PRD §3.2. Ringkasnya:

1. Vue tidak pernah menyentuh SQLite; semua lewat Go.
2. Binding Wails (`app.go`) tipis: validasi parameter, panggil service, normalkan error. Tidak ada business logic di `app.go` atau di komponen Vue.
3. Business logic di paket `internal/<domain>`; akses data di repository layer di atas `internal/db`.
4. Semua error lintas batas memakai `internal/apperr` (error envelope JSON).
5. Rahasia tidak pernah dikirim ke renderer/tidak pernah masuk log.
6. Semua query terfilter `project_id` (isolasi proyek).

## 2. Alur Request

```text
Vue component → store/lib → binding Wails (App.Method)
  → app.go: validasi + correlation id (+ guard auth mulai sesi_03)
    → service internal/<domain>
      → repository → SQLite (transaksi bila multi-tabel)
    ← hasil / *apperr.Error (JSON envelope)
  ← Promise resolve / reject(string JSON)
Vue lib/api.ts: toApiError() → ApiError { code, message, details, correlationId }
```

## 3. Struktur Paket Go

| Paket | Tanggung jawab | Sesi |
|---|---|---|
| `internal/version` | Versi & info build (bisa dioverride ldflags) | 01 |
| `internal/config` | Lokasi data `%LOCALAPPDATA%\MyFlow`, override `MYFLOW_DATA_DIR` | 01 |
| `internal/apperr` | Error envelope & kode error | 01 |
| `internal/logging` | slog JSON, rotasi file, redaksi rahasia | 01 |
| `internal/db` | Koneksi SQLite + pragma + migration runner + migrasi ter-embed | 01+ |
| `internal/appmeta` | Info aplikasi, health, `app_settings` | 01+ |
| `internal/audit` | Audit log (`audit.Log`, `audit.List`) | 02 |
| `internal/secure` | DPAPI secret store | 03 |
| `internal/auth` | Setup, login, sesi, rate limit | 03 |
| `internal/projects` | Proyek, template, folder workspace | 05 |
| `internal/idea` | The Idea, requirements, stories, AC | 06 |
| `internal/knowledge` | Knowledge index + FTS5, file_index | 07 |
| `internal/architecture` | Chat & decision registry | 07 |
| `internal/design` | Design token & komponen | 08 |
| `internal/uiux` | Pages, nodes, rekonsiliasi ID | 09 |
| `internal/debugx` | Debug logs | 10 |
| `internal/backend` | API endpoint, binding, tester | 11 |
| `internal/ai` | Providers, context compiler, validator, tasks, permissions | 12–14 |
| `internal/agent` | ExecutionEngine, Native Agent, OpenCode adapter | 16–17 |
| `internal/gitx` | Integrasi Git CLI | 15 |
| `internal/versioning` | Snapshot & rollback spesifikasi | 15 |
| `internal/backup` | Backup & restore | 18 |
| `internal/exportx` | Import/export | 18 |
| `internal/mcp` | MCP server | 17 |
| `internal/localapi` | HTTP API lokal (opt-in) | 17 |

## 4. Frontend

```text
frontend/src/
├── main.ts             bootstrap Vue + Pinia + vue-i18n + router
├── App.vue             root: RouterView + layar error fatal (Coba lagi)
├── style.css           token --mf-* (dark default/light) + Tailwind v4 @theme
├── lib/
│   ├── api.ts          ApiError + toApiError() + call()
│   └── format.ts       formatBytes, truncate
├── i18n/               index.ts (vue-i18n), id.ts, en.ts (key identik)
├── router/             index.ts (routes + createAppRouter), guard.ts
├── stores/             auth.ts, ui.ts (tema, locale, panel aktivitas, tab settings)
├── composables/        useLogout.ts
├── components/
│   ├── layout/         AppShell.vue, Sidebar.vue, Header.vue, ActivityPanel.vue
│   └── common/         PageHeader.vue, EmptyState.vue
├── views/              SetupView, LoginView, DashboardView…BackendWiringView, SettingsView
└── generated/          tipe TS hasil generate kontrak (sesi_12+)
```

- `frontend/wailsjs/` di-generate Wails saat build; jangan diedit manual.
- State global di Pinia store; komponen memanggil binding lewat `lib/api.ts`.
- Semua teks UI lewat i18n (mulai sesi_04).

## 5. Data & Direktori

Root data: `%LOCALAPPDATA%\MyFlow` (override: `MYFLOW_DATA_DIR`):

```text
MyFlow/
├── data/myflow.db (+ -wal, -shm)
├── backups/
├── logs/myflow.log (+ .1 … .4, rotasi 5 MB × 5)
└── config/session.bin (token sesi terenkripsi DPAPI — sesi_03)
```

Folder workspace proyek dipilih/dibuat pengguna dan terpisah dari lokasi data MyFlow.

## 6. Toolchain & Build

- Wails v2 (`wails.json`: nama `myflow`, output `build/bin/myflow.exe`).
- `main.go` meng-embed `frontend/dist` (`//go:embed all:frontend/dist`).
- Jendela: 1440×900, minimum 1024×640, background `#0F172A`.
- Lifecycle: `App.startup` menginisialisasi config → logging → DB → migrasi; `App.shutdown` menutup DB dan file log.
- Bila inisialisasi gagal, error disimpan di `App.initErr` dan setiap binding mengembalikan error envelope `MF-APP-500` dengan `correlation_id` (tidak panic).
- Build memerlukan Wails CLI + C compiler (MSYS2 `C:\msys64\ucrt64\bin`); lihat `docs/development.md`.

## 7. Autentikasi & Sesi (sesi 03)

- **DPAPI (`internal/secure`)**: `Protect`/`Unprotect` via `crypt32.dll` (`CryptProtectData`/`CryptUnprotectData`, current-user scope, `CRYPTPROTECT_UI_FORBIDDEN`). Dipakai token sesi; sesi_12 memakainya untuk API key provider dan sesi_17 untuk token MCP/Local API.
- **Password (`internal/auth/password.go`)**: argon2id time=3, memory=64 MiB, threads=4, keyLen=32, salt 16 byte, format PHC (`$argon2id$v=19$m=65536,t=3,p=4$…`). `VerifyPassword` constant-time dan membaca parameter dari hash.
- **Service (`internal/auth/service.go`)**: sesi aktif dikelola backend (memori + state); DB `user_sessions` hanya menyimpan SHA-256 token; token aktif disimpan terenkripsi DPAPI di `config\session.bin`. **Token tidak pernah dikirim ke renderer.**
- **First-run**: `AuthStatus` → `needsSetup`; `AuthSetup` membuat akun + langsung sesi; ditolak `MF-AUTH-409` bila akun sudah ada; validasi username 3–32 `[a-zA-Z0-9_.-]`, password ≥ 8.
- **Login + rate limit**: 5 kegagalan dalam 15 menit → kunci 60 detik; ≥10 kegagalan dalam 15 menit → kunci 15 menit (berbasis `rate_limit_events`: `login_failed`, `login_locked`). Setelah kunci berakhir, satu kegagalan baru langsung mengunci 60 detik lagi hingga ambang 10. Login sukses mereset hitungan kegagalan. Kredensial salah selalu `MF-AUTH-401` "Username atau password salah" (seragam untuk user tidak ada/salah password; user tidak dikenal tetap menjalankan verifikasi dummy untuk menyamakan waktu). Terkunci → `MF-AUTH-429` + detail `retry_after_seconds`.
- **Sesi**: idle default 8 jam (sliding, diperbarui `RequireAuth`), absolut 7 hari; dapat dikonfigurasi lewat `app_settings`: `auth.idle_minutes`, `auth.absolute_days` (dibaca `Configure`).
- **Startup**: `RestoreSession` memvalidasi `session.bin` (DPAPI) → hash token → baris `user_sessions` aktif → expiry; file rusak/tampered/token asing/kedaluwarsa → file dihapus + sesi dicabut.
- **Guard binding (`app.go`)**: `public(...)` untuk `AuthStatus`, `AuthSetup`, `AuthLogin`, `AuthLogout`; `protected(...)` (wajib sesi valid → `MF-AUTH-401`) untuk `Health`, `GetAppInfo`, `GetSetting`, `SetSetting`. Panic di boundary ditangkap `recoverBinding` → `MF-APP-500` + `correlation_id` + stack di log.
- **Audit**: `auth.setup`, `auth.login`, `auth.login_failed`, `auth.logout`, `auth.session_expired` (tanpa password/token).
- **UI autentikasi**: `views/SetupView.vue`, `views/LoginView.vue` (string lewat vue-i18n); `App.vue` meneruskan event `authenticated` ke store + router menuju App Shell (§8).

## 8. App Shell, Routing, Tema & i18n (sesi 04)

- **Router (`src/router/index.ts`)**: hash history (Wails menyajikan aset statis). `/setup` dan `/login` di luar shell; route aplikasi bersarang di bawah `AppShell`: `/dashboard`, `/idea`, `/architecture`, `/design-system`, `/ui-ux`, `/backend-wiring`, `/settings`; `/` → `/dashboard`; catch-all → `/`. `meta.titleKey` menentukan judul halaman di Header. `/settings` menerima `?tab=umum|ai|agent|mcp|backup|io|tentang` (nilai asing jatuh ke `umum`).
- **Guard (`src/router/guard.ts`)**: `beforeEach` memanggil `auth.refresh()` (binding `AuthStatus`) pada setiap navigasi sehingga sesi kedaluwarsa terdeteksi. Belum setup → `/setup`; belum login → `/login`; sudah login tidak boleh ke `/setup`/`/login` → `/dashboard`. Bila `AuthStatus` gagal, navigasi dihentikan dan `App.vue` menampilkan layar error + tombol Coba lagi.
- **Store**: `stores/auth.ts` (needsSetup, authenticated, username, refresh/setup/login/logout, fatalError); `stores/ui.ts` (theme, locale, activityPanelOpen, settingsTab, activityCount untuk badge Activity — diisi data nyata mulai sesi_13).
- **Tema & bahasa**: `ui.theme` (`dark|light`) dan `ui.locale` (`id|en`) dipersist ke `app_settings` lewat `GetSetting`/`SetSetting` (terproteksi auth), dimuat `AppShell.onMounted`. Perubahan langsung diterapkan (`data-theme`, `document.documentElement.lang`, locale vue-i18n); bila persist gagal pilihan dikembalikan dan `prefsError` ditampilkan.
- **i18n**: `vue-i18n` composition mode; `id.ts` default, `en.ts`; paritas key diuji Vitest. Semua string UI lewat katalog (tidak ada teks hardcode di template).
- **App Shell**: Sidebar 240px (brand, slot `project-switcher` dengan status kosong sampai sesi_05, 6 menu bernomor + ikon Boxicons, footer user + Logout), Header 48px (judul halaman, tombol Activity + badge, Settings, toggle tema, menu pengguna), `ActivityPanel` slide-over 380px (tab Task/Approval dengan empty state jujur sampai data nyata sesi_13).
- **Views**: `DashboardView`…`BackendWiringView` masih placeholder berlabel jelas (`PageHeader` + `EmptyState`, tanpa tombol mati) sampai sesi masing-masing. `SettingsView`: tab Umum (bahasa & tema) dan Tentang (`GetAppInfo`: aplikasi, versi, platform, path data/DB/log, status DB, versi schema) berfungsi; tab lain panel info tanpa kontrol palsu.
