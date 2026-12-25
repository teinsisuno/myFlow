# Coding Standards — MyFlow

## Go

- **Format**: `gofmt` wajib; `go vet ./...` bersih.
- **Error**: semua error yang menyeberang ke frontend adalah `*apperr.Error` (`internal/apperr`). Bungkus error library dengan `apperr.Wrap(code, pesanManusiawi, cause)`; jangan bocorkan `err.Error()` mentah ke pengguna. Pesan error untuk pengguna dalam Bahasa Indonesia (lihat i18n menyusul).
- **Kode error**: prefiks domain (`MF-AUTH-*`, `MF-VAL-*`, `MF-DB-*`, `MF-FS-*`, `MF-AI-*`, `MF-PERM-*`, `MF-GIT-*`, `MF-MCP-*`, `MF-BKP-*`, `MF-APP-*`).
- **Correlation ID**: binding membungkus error dengan `apperr.NewCorrelationID()`; sertakan di log.
- **Panic**: tidak boleh panic di jalur request; gunakan recover di boundary binding dan goroutine task.
- **Logging**: pakai `internal/logging` (slog). **Jangan pernah** mencatat password, token, API key, cookie, isi header Authorization, atau data rahasia lain — walaupun handler meredaksi key sensitif, jangan andalkan itu untuk data di dalam string bebas.
- **Context**: fungsi I/O menerima `ctx context.Context` sebagai parameter pertama.
- **Database**: query berparameter (`?`), selalu filter `project_id`, transaksi untuk penulisan multi-tabel, tutup `rows`.
- **Penamaan**: paket lowercase satu kata (`appmeta`, `uiux`, `gitx`); file `snake_case` hanya untuk migrasi (`0001_init.sql`).
- **Binding Wails**: metode di `*App` tipis; signature `(arg) (Result, error)`. Tidak ada tipe generic di signature binding.
- **Test**: `_test.go` di paket yang sama (white-box) untuk helper, atau `_test` package untuk API publik; gunakan `t.TempDir()`, jangan menyentuh folder data pengguna.
- **Keamanan (sesi 19)**: path workspace wajib lewat validasi yang ada (`projects`, `agent/native.resolveWorkspacePath`, `gitx.validateRelPath`, `ai/context.safeRelPath`) dan resolusi nyata memakai `internal/fspath.ResolveReal` (junction-aware di Windows) — jangan pakai `filepath.EvalSymlinks` untuk containment. Binding publik hanya 4 metode auth; binding baru wajib lewat `a.protected*`. Jangan menambah key `app_settings` internal ke whitelist `GetSetting`/`SetSetting`. Test keamanan baru masuk `internal/security/` atau `*_security_test.go` di paket terkait, dan artefak build diperiksa `scripts/security-check.ps1`.

## TypeScript / Vue

- **Strict TS**: `strict: true`, `noUnusedLocals`, `noUnusedParameters`.
- **Komponen**: `<script setup lang="ts">`; komposisi API; tidak ada business logic kompleks di komponen/Vue (harus di Go). Logic presentasi/state UI di komponen/store.
- **Store**: Pinia; semua panggilan backend lewat binding yang dibungkus `call()` di `lib/api.ts`; error ditampilkan sebagai `ApiError.message` (dengan kode bila relevan).
- **Penamaan file**: komponen PascalCase (`AppShell.vue`), utilitas camelCase (`format.ts`), test `*.spec.ts`.
- **Styling**: Tailwind CSS v4 + token `--mf-*` / kelas `bg-mf-*`, `text-mf-*`, `border-mf-*`. Jangan hardcode hex warna di komponen.
- **i18n** (mulai sesi_04): semua string UI lewat `vue-i18n`; default `id`, tersedia `en`.
- **Ikon**: Boxicons (`bx bx-*`), dengan `aria-hidden="true"` untuk ikon dekoratif dan `aria-label` untuk tombol ikon.
- **Aksesibilitas**: `:focus-visible` terlihat, kontras teks memadai, state hover/focus/active/disabled/loading/error/empty.
- **Keamanan**: jangan render HTML/ Markdown tanpa sanitasi; kanvas hanya di iframe sandbox melalui `canvasBridge`.
- **Komentar**: jelaskan "mengapa", bukan "apa".

## Commit

- Pesan jelas: `<area>: <ringkasan>` contoh `foundation: scaffold wails, logging, db migration runner`.
- Sertakan atribusi sesuai kebijakan repo. Jangan commit `node_modules`, `dist`, `build/bin`, file DB lokal, log, atau rahasia.
