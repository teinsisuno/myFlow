# MyFlow — Instruksi Agent

Workspace ini membangun **MyFlow**, aplikasi desktop Windows (Wails v2 + Go + Vue 3 + TypeScript + SQLite) sesuai PRD.

## Wajib dibaca di awal setiap sesi

1. `docs/petunjuk3.md` — PRD v1.1.0, satu-satunya sumber kebenaran. (`petunjuk1.md` dan `petunjuk2.md` sudah tidak berlaku.)
2. `docs/sesi/README.md` — aturan pengerjaan sesi & format laporan.
3. `docs/sesi/STATUS.md` — sesi yang sudah selesai.
4. File sesi yang diminta pengguna: `docs/sesi/sesi_NN_*.md`.
5. `docs/architecture.md`, `docs/coding-standards.md`, `docs/database.md`, `docs/development.md` bila sudah ada.

## Aturan utama

- Kerjakan **hanya** lingkup sesi yang diminta; sesi berikutnya menunggu perintah pengguna.
- Jangan mengubah `docs/petunjuk3.md` atau file sesi tanpa persetujuan pengguna.
- Tidak ada fitur palsu (tombol mati, data dummy yang tampak asli, simulasi sukses).
- Semua perubahan wajib diverifikasi: `go vet ./...`, `go test ./...`, `npm test`, `npm run build`, `wails build` (lihat `docs/development.md` / `scripts/verify.ps1`).
- Setelah selesai: perbarui `docs/sesi/STATUS.md`, tulis laporan sesuai `docs/sesi/README.md`, commit dengan pesan jelas.
- Bila menemukan ambiguitas yang memengaruhi database, arsitektur, keamanan, kontrak API, atau alur pengguna: berhenti dan tanya pengguna.

## Toolchain lokal (mesin pengembangan)

- Go di PATH; Wails CLI di `%USERPROFILE%\go\bin` (v2.17.4+).
- C compiler (bila diperlukan Wails): `C:\msys64\ucrt64\bin`.
- Node/npm di PATH. WebView2 Runtime terpasang.
- Script `scripts/verify.ps1` sudah menambahkan folder toolchain tersebut ke PATH.
