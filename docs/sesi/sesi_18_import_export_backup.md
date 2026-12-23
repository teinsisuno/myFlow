# Sesi 18 — Import/Export & Backup/Restore

| Field | Nilai |
|---|---|
| Session ID | 18 |
| Phase | Phase 9 — Production Readiness (1/2) |
| Prasyarat | Sesi 17 `DONE` |
| Lingkup | Export/import semua format, backup manual/otomatis, restore tervalidasi, crash recovery backup |

## Tujuan

Pengguna dapat mengekspor dan mengimpor spesifikasi proyek dalam format yang didukung PRD, serta backup dan restore database berjalan aman dengan validasi dan konfirmasi.

## Baca dulu

- `docs/petunjuk3.md` §11.5, §16, §17, §18 AC-013, AC-016
- `internal/versioning` (snapshot), `internal/audit`, `internal/config`, `docs/database.md`

## Lingkup Pekerjaan

1. **`internal/exportx`**
   - **Export** proyek (pilihan bagian: Entire Project, Requirements, Architecture, Design System, UI/UX, Backend, AI Context, Full Project Knowledge) ke format:
     - `json` — payload terstruktur dengan `{format_version, app_version, exported_at, project, sections{...}}`; **tanpa rahasia** (API key/token/session tidak pernah ikut).
     - `markdown` — dokumen human-readable per bagian (requirement, keputusan + status, token, halaman/node, binding, dsb.).
     - `html` — laporan mandiri (CSS inline, isi di-escape; tanpa script eksternal).
     - `zip` — paket spesifikasi (manifest.json + file per bagian + struktur folder).
     - `sql` — dokumentasi schema database proyek (DDL dokumentasi, bukan dump data sensitif).
     - `openapi` — kontrak API dari `api_endpoints` + `backend_bindings` (openapi 3.0 JSON).
     - `git` — arsip riwayat source code: bukan dump `.git`; gunakan `git archive`/bundle ke file dalam zip saat diminta (opsional, tandai).
   - Semua hasil export memiliki `version` & `timestamp`; nama file menyertakan slug proyek + timestamp; simpan via `runtime.SaveFileDialog`.
   - Binding `ExportProject(projectID, sections[], format)` → path hasil; audit log.
   - **Import** `ImportProject(zipOrJsonPath)`: validasi schema & `format_version`; transaksi penuh (rollback bila gagal); ID internal baru/dipetakan agar tidak bentrok; konflik `node_key`/route/decision_code dilaporkan; proyek hasil impor berstatus aktif; audit log. Tolak file berisi kunci asing/rahasia yang tidak dikenal.
2. **`internal/backup`**
   - `CreateBackup(kind: manual|auto|pre_restore)`: `VACUUM INTO` ke `backups\myflow-YYYYMMDD-HHMMSS.db` (temp lalu rename atomik), tulis/perbarui `backups\manifest.json` (daftar backup: file, timestamp, app_version, schema_version, sha256, size, kind).
   - **Auto backup**: saat startup bila auto terakhir > 24 jam; scheduler periodik 24 jam selama app berjalan (goroutine + graceful stop); rotasi simpan 7 auto terbaru. Jangan pernah menghapus backup manual/pre_restore otomatis.
   - `ListBackups`, `DeleteBackup` (konfirmasi).
   - `ValidateBackup(path)`: buka read-only → `PRAGMA integrity_check` = `ok` → cek `schema_migrations` (versi ≤ versi aplikasi; > → tolak) → hitung ringkasan (jumlah proyek, waktu) → hasil. Tidak mengubah apa pun.
   - `RestoreBackup(path, confirm)`: wajib validasi sukses → `CreateBackup("pre_restore")` DB aktif → tutup koneksi DB (service `db.Reopen` yang aman; semua service memakai handle yang bisa di-swap atau aplikasi meminta restart — pilih mekanisme yang paling andal & teruji, dokumentasikan) → ganti file DB (+ hapus `-wal`/`-shm` lama) → buka + `Migrate` → verifikasi `integrity_check` pasca-restore → audit log. Bila langkah mana pun gagal → pulihkan file DB aktif dari pre_restore backup.
   - Jangan menimpa DB aktif sebelum validasi & backup aktif berhasil.
   - Backup **tidak** memuat rahasia (kolom `api_key_enc` — DPAPI terikat user, nilainya tetap tidak berguna di mesin lain; saat restore, `ai_providers.key` dianggap tidak valid bila gagal didekripsi → `has_key=false` + minta isi ulang; `session.bin` tidak ikut backup → login ulang).
   - Crash recovery: bersihkan file backup temp yang tidak lengkap saat startup.
3. **Bindings**: `ExportProject`, `ImportProject`, `BackupsList`, `BackupCreate`, `BackupDelete`, `BackupValidate`, `BackupRestore`, `BackupSettingsGet/Set` (auto on/off, jadwal, retensi).
4. **Frontend**
   - Settings → **Backup & Restore**: daftar backup (manual/auto/pre_restore, waktu, ukuran), tombol Backup Sekarang, restore (pilih file → Validate → preview ringkasan → konfirmasi ketik nama proyek/jumlah proyek → restore dengan progress & hasil), hapus, toggle auto backup; tampilkan lokasi folder backup.
   - Settings → **Import/Export**: pilih bagian (checkbox) + format → Export (dialog simpan); Import (dialog buka → preview isi → konfirmasi → hasil/laporan konflik).
   - i18n; state loading/empty/error/progress.
5. **Test**
   - Export tiap format menghasilkan output valid (JSON parse & schema, zip berisi manifest, OpenAPI valid struktur, markdown/html memuat data & **tidak** memuat secret — uji dengan provider ber-key).
   - Import round-trip export → proyek baru setara; file rusak/versi tidak dikenal → error & rollback tanpa perubahan DB.
   - Backup: `VACUUM INTO` valid; `ValidateBackup` menolak file korup (byte rusak) & versi lebih baru; restore mengembalikan data ke kondisi backup (ubah data → restore → data kembali), pre_restore dibuat, kegagalan restore mengembalikan DB aktif; rotasi auto 7; manifest konsisten; audit log.
   - FE: dialog restore (validate dulu, konfirmasi), export format selection.

## Acceptance Criteria (AC-013, AC-016 bagian backup)

- Snapshot/versi (sesi_15) + backup/restore bekerja: backup valid; restore ditolak bila `integrity_check` gagal; data tidak rusak setelah restore.
- Export/import semua format bekerja; tidak ada rahasia dalam export/backup.
- `scripts/verify.ps1` lulus.

## Verifikasi

```
pwsh -File scripts/verify.ps1
```

## Out of Scope

- Installer & signing (sesi_19); ekspor `git` penuh untuk remote.

## Laporan

Format `docs/sesi/README.md`; update `docs/sesi/STATUS.md`.
