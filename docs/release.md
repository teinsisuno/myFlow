# Rilis MyFlow v1.0.0 — Build, Signing & Release Gate

Dokumen ini menjelaskan cara membangun rilis Windows, opsi code signing, kompatibilitas platform, deviasi PRD, hasil uji installer, dan **Release Gate checklist** dengan bukti (sesi 19).

## 1. Artefak Rilis

`pwsh -File scripts/build-release.ps1 -Version 1.0.0` menghasilkan:

| Artefak | Isi |
|---|---|
| `build/bin/myflow.exe` | Aplikasi portable x64 (frontend ter-embed, ikon + manifest + metadata versi Windows, `Version/Commit/BuildDate` via ldflags) |
| `build/bin/myflow-amd64-installer.exe` | Installer NSIS (per-machine, `PROGRAMFILES64\MyFlow\MyFlow`), memeriksa/memasang WebView2 Runtime, shortcut Start Menu & Desktop, entri Uninstall Registry, uninstaller |
| `build/bin/SHA256SUMS.txt` | SHA-256 kedua artefak di atas (`<hash>  <nama>`) |

Build memakai `wails build -platform windows/amd64 -clean -nsis -ldflags "-X myflow/internal/version.Version=<v> -X myflow/internal/version.Commit=<sha> -X myflow/internal/version.BuildDate=<UTC ISO>"`. `-clean` menghapus `build/bin` sebelum build. Wails menulis bootstrapper WebView2 (`build/windows/installer/tmp/MicrosoftEdgeWebview2Setup.exe`) dan memakai `build/windows/installer/project.nsi` + `wails_tools.nsh`.

### Prasyarat build rilis

- Go 1.27+, Node 24/npm 11, Wails CLI v2.17.4, C compiler (MinGW/MSYS2), Git.
- **NSIS** (`makensis.exe` di PATH). Mesin pengembangan sesi 19 memakai NSIS 3.10 portable (`nsis-3.10.zip` dari SourceForge, diekstrak ke folder tools dan ditambahkan ke PATH); CI memakai `choco install nsis --no-progress -y` (`C:\Program Files (x86)\NSIS`). Tanpa `makensis`, `wails build -nsis` hanya memberi peringatan dan **tidak** membuat installer; `build-release.ps1` gagal dengan pesan jelas bila installer tidak terbentuk.
- `frontend/node_modules` terpasang (`npm ci`) atau wails build menjalankan `npm install`.

### Matriks kompatibilitas (difinalkan sesi 19, PRD §2.1)

| Item | Minimum / didukung |
|---|---|
| OS | Windows 10 22H2 (build 19045) x64 dan Windows 11 x64. Windows 7/8/8.1, x86/ARM64 tidak didukung. |
| Runtime UI | Microsoft Edge WebView2 Runtime (Evergreen). Diperiksa `main.go` saat start dan oleh installer NSIS; bila tidak ada, aplikasi menampilkan MessageBox berisi penjelasan + tautan `https://go.microsoft.com/fwlink/p/?LinkId=2124703` lalu keluar. Installer memasang bootstrapper otomatis. |
| Perangkat | CPU 64-bit 4 core, RAM 8 GB (referensi PRD §15.1), SSD, ruang disk ±100 MB untuk aplikasi + ruang data proyek/backup. |
| Jaringan | Tidak wajib untuk fitur lokal (offline); hanya provider AI cloud / Git remote yang memakai jaringan. |
| Lain | Tidak ada credential tertanam; tidak ada telemetry. |

### Verifikasi checksum

```powershell
Get-Content .\SHA256SUMS.txt
foreach ($line in Get-Content .\SHA256SUMS.txt) {
  $hash, $name = $line -split '\s+', 2
  $actual = (Get-FileHash -Algorithm SHA256 $name).Hash.ToLower()
  if ($actual -ne $hash) { throw "Checksum tidak cocok: $name" }
}
```

## 2. Code Signing (opsional — sertifikat tidak disertakan)

Sertifikat Authenticode **tidak** disimpan di repositori dan tidak termasuk dalam build default; tanpa sertifikat, Windows SmartScreen dapat menampilkan peringatan untuk penerbit tidak dikenal. Build tetap identik secara fungsional.

### Variabel environment / secret

| Nama | Jenis | Keterangan |
|---|---|---|
| `SIGN_CERT` | path file `.pfx` (lokal) | Sertifikat code signing + private key. Wajib ada bila signing diinginkan. |
| `SIGN_CERT_PASSWORD` | rahasia | Password PFX (opsional bila PFX tanpa password). |
| `SIGN_TIMESTAMP_URL` | URL (opsional) | Default `http://timestamp.digicert.com`. |
| `SIGN_CERT_BASE64` | secret GitHub Actions | Isi PFX dalam base64; `release.yml` men-decode ke `%RUNNER_TEMP%\myflow-sign.pfx` dan mengeset `SIGN_CERT` (file dihapus bersama runner). |

### Alur otomatis (`scripts/build-release.ps1`)

1. Bila `SIGN_CERT` diset dan ada: cari `signtool.exe` (PATH atau Windows Kits 10 `bin\*\x64\signtool.exe`); gagal jelas bila tidak ditemukan.
2. `signtool sign /fd SHA256 /tr <timestamp> /td SHA256 /f <pfx> [/p <password>] build\bin\myflow.exe`.
3. Package ulang installer: `makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\myflow.exe project.nsi` di `build\windows\installer` (memakai `wails_tools.nsh` yang telah di-resolve Wails) agar installer memuat exe bertanda tangan.
4. Tandatangani `build\bin\myflow-amd64-installer.exe` dengan `signtool`.
5. Tulis `SHA256SUMS.txt` untuk artefak final.

Contoh lokal (PowerShell):

```powershell
$env:SIGN_CERT = 'C:\sertifikat\myflow-codesign.pfx'
$env:SIGN_CERT_PASSWORD = '<password>'
pwsh -File scripts/build-release.ps1 -Version 1.0.0
```

Verifikasi tanda tangan:

```powershell
Get-AuthenticodeSignature .\build\bin\myflow.exe | Format-List Status,SignerCertificate,TimeStamperCertificate
Get-AuthenticodeSignature .\build\bin\myflow-amd64-installer.exe | Format-List Status,SignerCertificate
# Status harus Valid
```

Catatan: uninstaller (`uninstall.exe`) dibuat saat instalasi oleh NSIS dan tidak ditandatangani oleh skrip ini (dapat ditandatangani via `!uninstfinalize` di `project.nsi` bila diperlukan).

### Konfigurasi CI

Di GitHub: Settings → Secrets and variables → Actions:
- Secrets: `SIGN_CERT_BASE64` (base64 dari PFX), `SIGN_CERT_PASSWORD`.
- Variable (opsional): `SIGN_TIMESTAMP_URL` (default DigiCert).
Tanpa secret tersebut, `release.yml` tetap membangun rilis unsigned dan mencatat pesan "build unsigned".

## 3. Pipeline CI & Rilis

- **`.github/workflows/ci.yml`** — push ke `main` & pull request: setup Go/Node, MinGW, Wails CLI, `npm ci` + Playwright Chromium → `scripts/verify.ps1` (gofmt, contracts sync, Vitest, `npm run build`, `go vet`, `go test ./...` seluruh paket, Playwright E2E, `wails build`) → `scripts/security-check.ps1` (security suite + scan rahasia/Sandbox/CSP artefak build).
- **`.github/workflows/release.yml`** — push tag `v*` (permissions `contents: write`):
  1. setup toolchain + `choco install nsis` + `makensis /VERSION`;
  2. `verify.ps1` → `security-check.ps1` (test gagal = rilis batal);
  3. opsional siapkan `SIGN_CERT` dari secret;
  4. `scripts/build-release.ps1 -Version ${{ github.ref_name }}` (exe + installer + checksum, signing bila ada);
  5. `security-check.ps1 -SkipTests` memindai artefak final (exe, installer, dist);
  6. upload artifact `myflow-windows-amd64` (`myflow.exe`, `myflow-amd64-installer.exe`, `SHA256SUMS.txt`);
  7. `gh release create <tag> ... --verify-tag` menerbitkan GitHub Release dengan ketiga file tersebut.
- Tidak ada secret di artefak (diverifikasi scan pola key/token/credential pada exe, installer, dan bundle frontend; secret signing hanya dibaca dari environment/secret dan tidak dibundel).

## 4. Uji Installer (2026-12-26, build v1.0.0)

Lingkungan: Windows 10 Pro 19045 x64, proses PowerShell tidak elevated (`WindowsPrincipal.IsInRole(Administrator) = False`; UAC aktif), installer `build/bin/myflow-amd64-installer.exe` hasil `scripts/build-release.ps1 -Version 1.0.0` (commit `9cdc500`).

### Terotomatisasi — LULUS

| Langkah | Perintah / metode | Hasil |
|---|---|---|
| Silent install ke path bersih | `myflow-amd64-installer.exe /S /D=C:\Users\TENGKU\AppData\Local\Temp\MyFlowInstallTest` | Exit 0; folder berisi `myflow.exe` (25.614.336 byte) + `uninstall.exe` (61.743 byte) |
| Metadata exe terpasang | `[Diagnostics.FileVersionInfo]::GetVersionInfo` | `ProductVersion 1.0.0`, `FileDescription MyFlow`, `CompanyName MyFlow` |
| Jalankan tanpa dev environment | `MYFLOW_DATA_DIR=<temp> <installed>\myflow.exe` (tanpa Go/Node/Wails/Vite) | Proses hidup; log `myflow started` (DB dimigrasi) + `app.ready` (`since_start_ms 1181 ms`, `version 1.0.0`); `data\myflow.db` terbentuk; proses dihentikan |
| Uninstall senyap | `uninstall.exe /S` | Exit 0; folder instalasi terhapus; tidak ada sisa entri Registry Uninstall `MyFlow`, shortcut Desktop/Start Menu `MyFlow.lnk` |
| Data root bersih (tanpa mengotori `%LOCALAPPDATA%\MyFlow` pengguna) | `MYFLOW_DATA_DIR` sementara | LULUS; folder sementara dihapus setelah uji |

### Langkah manual GUI (tidak dapat diotomatisasi di sesi non-interaktif)

Jalankan installer secara interaktif di mesin Windows bersih (tanpa toolchain dev) lalu:

1. Install lewat wizard (Welcome → Directory → Install → Finish); pastikan shortcut muncul dan WebView2 sudah terpasang/dipasang otomatis.
2. Buka MyFlow → layar **Setup Akun** → buat akun (username + password ≥ 8) → masuk ke Dashboard.
3. **Buat Proyek Baru** (nama + template) → proyek tampil di Project Switcher & Dashboard.
4. Isi **The Idea** (autosave "Tersimpan"), buat requirement → reload/kembali masuk memastikan data persisten.
5. Settings → **Backup & Restore** → **Backup Sekarang** → daftar menampilkan file & manifest; **Validasi** backup; (opsional) uji **Pulihkan** dengan konfirmasi jumlah proyek → wajib login ulang.
6. Tutup aplikasi → **Uninstall MyFlow** dari Settings Windows / `uninstall.exe` → folder instalasi & shortcut hilang.
7. Catat hasil di laporan pengujian rilis; fungsi yang sama juga dicakup otomatis oleh `go test` (auth/setup/login, project create, idea, backup/restore) via binding.

## 5. Release Gate Checklist (PRD §18/§19)

Status: **LULUS** (2026-12-26). Bukti di bawah berasal dari eksekusi nyata di sesi 19.

| Kriteria gate | Status | Bukti |
|---|---|---|
| Critical test gagal? | **Tidak** | `pwsh -File scripts/verify.ps1` lulus penuh: gofmt bersih, contracts sync, Vitest 509/509 lulus (64 file spec), `go vet` bersih, `go test ./...` semua paket lulus, Playwright E2E 28/28 lulus (15 spec), `wails build` sukses (log `verify-*.log`). |
| Migrasi data gagal? | **Tidak** | `go test ./internal/db` lulus (migrasi dari kosong + idempotent, invariants skema); startup bersih exe terpasang menjalankan migrasi (`myflow started`, `app.ready`); DB siap tanpa error log. Tidak ada migrasi baru di sesi 19. |
| Backup restore gagal? | **Tidak** | `go test ./internal/backup` + `internal/security.TestBackupTraversalAndReadOnlyValidation` + `TestBackupExportBindingsFlow` lulus (VACUUM INTO, validasi read-only, restore round-trip + pre_restore + rollback kegagalan + login ulang); scheduler backup shutdown race diperbaiki. |
| Permission bypass? | **Tidak ada** | `TestSecurityPermissionEngineBypassResistance` (default deny, L4 approval, sekali pakai, hash mismatch, expiry, injeksi allowlist, `require_approval`, max auto L4 ditolak), `TestSecurityAllBindingsRequireAuth` (206 binding non-publik → `MF-AUTH-401` sebelum setup & setelah logout), `TestSecurityPreferencesWhitelist` (key setting internal tidak dapat ditulis/dibaca via binding preferensi). Perbaikan sesi 19 menutup bypass junction fs agent, `.GIT` case-variant git, setting internal. |
| Secret leakage? | **Tidak ada** | `TestSecuritySecretLeakageEndToEnd` memindai seluruh file root data (DB, log, backup, config DPAPI, manifest) + 6 hasil export untuk password, API key provider, token MCP, token Local API → 0 temuan; `scripts/security-check.ps1` memindai exe, installer, `frontend/dist` → 0 pola rahasia; tidak ada file credential ter-track git; audit/representasi UI tidak memuat rahasia. |
| Critical security vulnerability terbuka? | **Tidak ada** | Security suite lulus (path traversal/junction, binding tanpa sesi, SQL injection parameterized, command injection git/terminal, MCP/Local API auth/scope/rate/origin/body, XSS Markdown, spoofing bridge, sandbox iframe + CSP preview UI/UX & Design). 5 temuan audit diperbaiki & diuji (lihat `docs/security.md` §5). |
| Automated test lulus (Go, Vitest, Playwright) | **Ya** | Go: semua paket lulus (417 fungsi Test + subtest); Vitest: 509/509 (64 file); Playwright E2E: 28/28 (15 spec) (termasuk `performance.spec.ts`: navigasi ≤300 ms, INSPECT ≤100 ms). |
| Build installer sukses | **Ya** | `scripts/build-release.ps1 -Version 1.0.0` → `build/bin/myflow.exe` (metadata 1.0.0/MyFlow), `build/bin/myflow-amd64-installer.exe`, `build/bin/SHA256SUMS.txt`; uji install/run/uninstall otomatis §4 lulus. |
| `scripts/verify.ps1` lulus | **Ya** | lihat atas — exit 0, "SEMUA VERIFIKASI LULUS". |
| `scripts/security-check.ps1` lulus | **Ya** | exit 0, "SECURITY CHECK LULUS" (security suite Go + Vitest + scan artefak). |
| Instalasi tanpa dev environment, migrasi, error log, backup/restore | **Ya** | Installed exe standalone: log `myflow started` + `app.ready` + DB terbentuk (§4); error log tersedia (`logs/myflow.log` rotasi 5 MB × 5, rahasia teredaksi); backup/restore diuji otomatis via binding/service; langkah GUI manual tercatat §4. |
| Tidak ada credential rahasia di build | **Ya** | scan `security-check.ps1` atas exe, installer, dist; tidak ada sertifikat/secret di repo; `.gitignore` mengecualikan `*.pem`, `*.key`, `.env`, `*.db`, `build/bin/`. |
| Dokumentasi lengkap | **Ya** | `README.md`, `docs/user-guide.md`, `docs/security.md`, `docs/release.md`, `docs/performance.md`, `docs/architecture.md`, `docs/database.md`, `docs/development.md`, `docs/coding-standards.md` mutakhir; `docs/petunjuk3.md` (PRD) tidak diubah. |

### Perintah verifikasi akhir

```powershell
pwsh -File scripts/verify.ps1          # exit 0 — SEMUA VERIFIKASI LULUS
pwsh -File scripts/security-check.ps1  # exit 0 — SECURITY CHECK LULUS
```

## 6. Deviasi & Catatan terhadap PRD

- **PRD tidak diubah** (`docs/petunjuk3.md` tetap v1.1.0). Tidak ada deviasi kontrak (tabel, binding, event, kode error, format ID) yang ditemukan.
- **Matriks kompatibilitas & versi minimum** (PRD §2.1 meminta difinalkan pada sesi hardening): dirinci di §1 di atas — Windows 10 22H2 build 19045 x64 / Windows 11 x64, WebView2 Evergreen.
- **Code signing** tidak disertakan karena di luar lingkup (PRD Out of Scope: pembelian sertifikat signing); pipeline & langkah didokumentasikan §2. Build default unsigned.
- **Installer lokal**: uji penuh otomatis (install/run/uninstall) dilakukan pada installer per-machine default tanpa hak admin (silent mode berhasil); wizard interaktif & alur akun/proyek/backup GUI tetap menjadi checklist manual §4 karena sesi berjalan non-interaktif. Fungsi backend yang sama diuji otomatis lewat `go test`.
- **NSIS** tidak terpasang default di mesin pengembangan; sesi 19 memakai NSIS 3.10 portable (folder tools di PATH) dan CI memakai paket Chocolatey `nsis`. Wails CLI v2.17.4 tetap versi yang dipakai.
- **`ops`**: `docs/info.json` 4-part version metadata fix adalah perbaikan realisasi (bukan deviasi PRD) agar metadata Windows exe terisi.
- **OpenCode adapter** tetap di belakang feature flag default nonaktif sesuai PRD.
- **Update manual**: v1 tidak menyediakan auto-update (PRD §2.4 Non-Goals); pengguna memasang versi baru dengan installer.
- **Test performa** diukur pada perangkat referensi (Intel i5-4590, 4 core, 16 GB, SSD, Windows 10 19045) dan dicatat di `docs/performance.md`; hasil jauh di bawah target PRD §15.1.

## 7. Troubleshooting Rilis

| Gejala | Penyebab / solusi |
|---|---|
| `wails build -nsis` hanya "Warning: Cannot create installer: makensis not found" | `makensis.exe` tidak di PATH. Pasang NSIS (`choco install nsis -y`) atau tambahkan folder NSIS portable ke PATH, lalu jalankan ulang `scripts/build-release.ps1`. |
| `signtool.exe tidak ditemukan` | Pasang Windows SDK Signing Tools atau jalankan di mesin yang memiliki `signtool.exe` di PATH; atau hapus `SIGN_CERT` untuk build unsigned. |
| Metadata versi exe kosong | Pastikan `build/windows/info.json` memakai `fixed.file_version`/`fixed.product_version` 4-part (mis. `1.0.0.0`) dan string `FileVersion`/`ProductVersion`. |
| Aplikasi menampilkan pesan WebView2 | Pasang Edge WebView2 Runtime Evergreen (tautan di pesan) atau jalankan installer MyFlow yang memasangnya. |
| Installer gagal memasang di mesin tanpa admin | Installer default `machine` scope memerlukan hak admin (UAC). Jalankan sebagai admin, atau build installer user-scope: `wails build -platform windows/amd64 -nsis -installscope user`. |
