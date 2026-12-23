# Sesi 19 — Production Hardening, Installer & Release Gate

| Field | Nilai |
|---|---|
| Session ID | 19 |
| Phase | Phase 9 — Production Hardening (2/2) |
| Prasyarat | Sesi 18 `DONE` |
| Lingkup | Security test suite, performance, installer, signing docs, CI release, dokumentasi final, release gate |

## Tujuan

Menyatakan MyFlow production-ready: audit keamanan & test suite lengkap, target performa diukur, installer Windows terbentuk, pipeline rilis & dokumentasi final, dan semua release gate lolos.

## Baca dulu

- `docs/petunjuk3.md` §2, §13, §14, §15.1, §18 AC-015, AC-016, §19 (Release Gate)
- Seluruh `docs/` dan `docs/sesi/STATUS.md` (semua sesi 01–18 `DONE`)

## Lingkup Pekerjaan

1. **Security test suite** (`internal/security` tests / `scripts/security-check.ps1`):
   - Path traversal (`..`, path absolut, `\\?\`, case-insensitive bypass) & symlink/junction keluar workspace → ditolak di service FS/Git/backup/export.
   - Unauthorized file access & binding tanpa sesi (`MF-AUTH-401` di semua binding non-publik — uji enumerasi daftar binding).
   - Secret leakage: scan log, DB file (teks biasa password/token/api key), file backup, hasil export, bundel frontend/build, `strings` exe untuk pola key → tidak ada.
   - Permission bypass: L4 tanpa approval, approval reuse/hash mismatch/expired, allowlist injection, kanvas iframe tanpa akses Wails (verifikasi sandbox attributes di build), markdown XSS payload.
   - MCP: token salah, scope, rate limit, origin, body besar. SQL injection (uji query berparameter dengan payload). Command injection (argumen aneh ke gitx/terminal). Session abuse (token palsu/kedaluwarsa). CSRF tidak relevan (desktop), tetapi Local API tanpa origin check diuji.
   - Perbaiki semua temuan.
2. **Performance**
   - Tambah ukur/benchmark: cold start (script mengukur waktu sampai window siap — log timestamp startup `app.ready`), navigasi halaman (instrumentasi ringan di dev/test), Context Compiler benchmark (proyek fixture 500 node, target ≤ 1 detik), INSPECT klik (E2E timing), log non-blocking.
   - Dokumentasikan hasil + perangkat referensi di `docs/performance.md`; optimalkan bila tidak memenuhi target.
3. **Installer & build release**
   - `wails build -platform windows/amd64 -clean -nsis` (atau langkah NSIS yang sesuai Wails v2; pastikan NSIS tersedia di mesin/CI) menghasilkan `build/bin/myflow.exe` + installer `.exe`.
   - Info versi di `wails.json`/ldflags (`version` dari sesi_01), ikon & metadata Windows benar.
   - Cek WebView2 runtime di installer; aplikasi menampilkan pesan jelas bila tidak ada.
   - **Signing**: dokumentasikan langkah code signing (sertifikat tidak disertakan; konfigurasi env `SIGN_CERT` opsional di CI) di `docs/release.md`.
   - Uji installer: instal ke path bersih (bila memungkinkan di mesin/CI), jalankan tanpa dev environment, buat akun, buat proyek, backup, uninstall. Catat langkah manual yang tidak bisa otomatis.
4. **CI release pipeline** (`.github/workflows/release.yml`): tag `v*` → test → `wails build -nsis` → artefak rilis + checksum SHA-256; tidak ada secret di artefak. Update `ci.yml` agar menjalankan seluruh suite (Go, Vitest, Playwright, security check).
5. **Dokumentasi final**
   - `README.md` (gambaran, fitur, screenshot/struktur, cara install & build), `docs/user-guide.md` (panduan singkat 6 menu, Settings, backup, MCP, agent permission), `docs/security.md` (model ancaman, kontrol), `docs/release.md`, `docs/performance.md`; pastikan `architecture.md`, `database.md`, `coding-standards.md`, `development.md` mutakhir.
   - Perbarui `docs/petunjuk3.md`? **Jangan ubah PRD**; catat deviasi (bila ada) di `docs/release.md`.
6. **Release gate checklist** (tulis di `docs/release.md` dengan bukti):
   - Critical test gagal? tidak. Migrasi data gagal? tidak. Backup restore gagal? tidak. Permission bypass? tidak ada. Secret leakage? tidak ada. Critical security vulnerability terbuka? tidak ada.
   - Automated test lulus (Go, Vitest, Playwright); build installer sukses; `scripts/verify.ps1` lulus.

## Acceptance Criteria (AC-015, AC-016)

- Installer Windows tersedia; aplikasi berjalan tanpa dev environment; migrasi berjalan; error log tersedia; backup & restore bekerja; automated test lulus; tidak ada credential rahasia di build.
- Security suite & performa terdokumentasi dengan hasil nyata.
- `scripts/verify.ps1` lulus dan release gate checklist lengkap dengan bukti.

## Verifikasi

```
pwsh -File scripts/verify.ps1
pwsh -File scripts/security-check.ps1
```

## Out of Scope

- Publikasi ke internet/release publik (dilakukan pengguna); pembelian sertifikat signing.

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md` (sesi 19 `DONE` → proyek v1.0.0 siap rilis).
