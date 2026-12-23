# Sesi 01 — Engineering Foundation

| Field | Nilai |
|---|---|
| Session ID | 01 |
| Phase | Phase 0 — Engineering Foundation |
| Prasyarat | Tidak ada (sesi pertama) |
| Lingkup | Fondasi repo, build, logging, error, database bootstrap, CI, dokumentasi |

## Tujuan

Menyiapkan fondasi proyek MyFlow yang dapat di-build, diuji, dan dijalankan (dev & release) di Windows dengan Wails v2 + Go + Vue 3 + TypeScript + Vite + Tailwind CSS v4 + SQLite, lengkap dengan logging, error envelope, lokasi data, migration runner, CI, dan dokumen arsitektur.

## Baca dulu

- `docs/petunjuk3.md` §0, §3, §11.1, §11.2, §13.4, §14.4, §19, §21
- `docs/sesi/README.md`

## Lingkup Pekerjaan

1. **Toolchain & repo**
   - Verifikasi `go`, `node`, `npm`, `git`, `wails` (di `%USERPROFILE%\go\bin`), WebView2, dan C compiler (`C:\msys64\ucrt64\bin` bila perlu). Catat hasilnya di `docs/development.md`.
   - `git init` di root repo (bila belum), `.gitignore` (node_modules, dist, build/bin, *.db/*.db-wal/*.db-shm, logs, .env, coverage), `README.md` singkat.
2. **Scaffold Wails v2 + Vue 3 TS**
   - `wails.json`: `name: myflow`, `outputfilename: myflow`, `frontend:install: npm install`, `frontend:build: npm run build`, `frontend:dev:watcher: npm run dev`, `frontend:dev:serverUrl: auto`, info produk MyFlow 0.1.0.
   - Aset `build/` (appicon + manifest Windows) dari template resmi Wails, disesuaikan nama MyFlow.
   - `main.go`: `//go:embed all:frontend/dist`, opsi Wails (Title "MyFlow", 1440×900, MinWidth 1024, MinHeight 640, BackgroundColour `#0F172A`), `OnStartup`/`OnShutdown`, `Bind`.
   - Frontend deps: `vue`, `vue-router`, `pinia`, `vue-i18n`, `boxicons`, `@fontsource/inter`, `zod`; dev: `vite`, `@vitejs/plugin-vue`, `typescript`, `vue-tsc`, `tailwindcss`, `@tailwindcss/vite`, `vitest`, `@vue/test-utils`, `jsdom`. TypeScript strict. Vite port 5173 strict.
   - `frontend/src/style.css`: token warna & layout PRD §12.2 (CSS variables `--mf-*`, dark default, `:root[data-theme="light"]`), `@import "tailwindcss";`, `@theme` Tailwind v4, font Inter (bundled, bukan CDN), ikon Boxicons (npm), scrollbar 5px.
3. **Go — paket fondasi** (module `myflow`)
   - `internal/version`: versi aplikasi (`0.1.0-dev`, bisa di-override ldflags) + info build.
   - `internal/config`: `Paths{Root, DataDir, DBPath, BackupsDir, LogsDir, ConfigDir}`; root = `%LOCALAPPDATA%\MyFlow` atau env `MYFLOW_DATA_DIR`; `Resolve()` + `EnsureDirs()`.
   - `internal/apperr`: `Error{Code, Message, Details, CorrelationID}` (mengimplementasikan `error`, `Error()` = JSON envelope), kode error dasar (`MF-APP-*`, `MF-VAL-*`, `MF-DB-*`, `MF-FS-*`, `MF-AUTH-*`), helper `New`, `Wrap`, `WithCorrelation`, `NewCorrelationID()` (UUID/random hex).
   - `internal/logging`: `slog` JSON writer; `New(opts)` menghasilkan logger ke file rotasi (`logs/myflow.log`, 5 MB × 5) dan opsional stderr (dev); **redaksi wajib** untuk key yang mengandung `password`, `passwd`, `secret`, `token`, `api_key`, `authorization`, `cookie`, `credential` → `[REDACTED]` (termasuk di dalam group); helper `WithCorrelation`.
   - `internal/db`: `Open(path)` memakai `modernc.org/sqlite` dengan pragma `foreign_keys=ON`, `journal_mode=WAL`, `busy_timeout=5000`, `synchronous=NORMAL`; `MaxOpenConns(1)` (satu penulis). `Migrate(ctx, db)` membaca `//go:embed migrations/*.sql` berurutan, tiap file dalam transaksi, mencatat ke `schema_migrations(version INTEGER PRIMARY KEY, name TEXT, applied_at TEXT)`; idempotent. Migrasi `0001_init.sql`: tabel `app_settings(key TEXT PRIMARY KEY, value_json TEXT NOT NULL, updated_at TEXT NOT NULL)`.
   - `internal/appmeta`: `Service` untuk `Info(ctx)` (`AppInfo`: name, version, platform, dataDir, dbPath, logsDir, schemaVersion, dbOK) dan `GetSetting`/`SetSetting`.
4. **Bindings & smoke UI**
   - `app.go`: `App` dengan field `ctx, cfg, logger, db, meta`; lifecycle `Startup`/`Shutdown` (Shutdown menutup DB dengan rapi); binding publik: `Health(ctx) (HealthResult, error)`, `GetAppInfo(ctx) (AppInfo, error)`, `GetSetting(ctx, key)`, `SetSetting(ctx, key, value)`.
   - `App.vue` (bootstrap sementara, akan diganti di sesi_04): menampilkan nama, versi, status DB, schema version, lokasi data, tombol "Uji IPC" memanggil `Health` — pakai token warna, Inter, Boxicons. Tidak ada tombol tanpa fungsi.
5. **Script & CI**
   - `scripts/verify.ps1`: tambahkan `%USERPROFILE%\go\bin` dan `C:\msys64\ucrt64\bin` ke PATH bila ada; jalankan `gofmt -l .` (gagal bila ada output), `go vet ./...`, `go test ./...`, `npm ci` (bila perlu), `npm run test:unit -- --run`, `npm run build`, `wails build`. Mode `-SkipBuild` opsional.
   - `.github/workflows/ci.yml`: windows-latest; setup Go (dari `go.mod`) & Node 22; `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.4`; pastikan ada C compiler (mingw); `go vet`, `go test ./...`, `npm ci`, `npm test`, `wails build`.
6. **Dokumentasi**
   - `docs/architecture.md` (gambaran arsitektur, alur request FE→binding→service→repo→SQLite, struktur folder, aturan arsitektur §3.2).
   - `docs/coding-standards.md` (Go: error envelope, konteks, no panic, logging tanpa rahasia; Vue/TS: strict, komposisi, Pinia, i18n sejak sesi_04, tidak ada business logic di komponen; penamaan).
   - `docs/database.md` (prinsip §11.1, lokasi, migration policy, cara menambah migrasi).
   - `docs/development.md` (prasyarat, perintah dev/verify/build, env `MYFLOW_DATA_DIR`, catatan gcc).
7. **Test**
   - Go: `config` (override env & default path), `apperr` (JSON envelope + correlation), `logging` (redaksi key sensitif & rotasi), `db` (migrasi dari kosong, idempotent, tabel `app_settings` ada, pragma WAL/FK aktif, `GetSetting/SetSetting` round-trip).
   - Frontend: minimal satu spec Vitest lulus (helper/format atau komponen).

## Acceptance Criteria

- `wails build` sukses menghasilkan `build/bin/myflow.exe`; `wails doctor` tidak menunjukkan masalah kritis.
- `go vet ./...`, `go test ./...`, `gofmt -l .` bersih; `npm run build` dan test FE lulus.
- `scripts/verify.ps1` lulus end-to-end.
- Tidak ada kredensial/secret di kode maupun build.
- Dokumentasi pada poin 6 tersedia dan akurat.

## Verifikasi

```
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Skema tabel domain (sesi_02), auth (sesi_03), router/shell/i18n (sesi_04).
- `wailsjs` yang di-generate jangan diedit manual.

## Laporan

Gunakan format `docs/sesi/README.md`, lalu ubah baris sesi 01 di `docs/sesi/STATUS.md` menjadi `DONE` dengan tanggal dan catatan singkat.
