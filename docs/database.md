# Database MyFlow

Sumber kebenaran skema lengkap: `docs/petunjuk3.md` §11. Dokumen ini menjelaskan implementasi dan aturan operasionalnya.

## 1. Lokasi & Koneksi

- File DB: `%LOCALAPPDATA%\MyFlow\data\myflow.db` (override `MYFLOW_DATA_DIR`).
- Driver: `modernc.org/sqlite` (pure Go, tanpa CGO).
- Pragma setiap koneksi (`internal/db.Open`):
  - `foreign_keys = ON`
  - `journal_mode = WAL`
  - `busy_timeout = 5000`
  - `synchronous = NORMAL`
- `MaxOpenConns(1)` — SQLite satu penulis; hindari `SQLITE_BUSY`.
- Timestamp: UTC ISO 8601 (`2026-01-02T15:04:05Z`, `db.NowUTC()`). ID: UUID v4 (`db.NewID()` — mulai sesi_02).

## 2. Migrasi

- File SQL bernomor 4 digit di `internal/db/migrations/NNNN_nama.sql`, di-embed ke binary.
- Runner (`DB.Migrate`) membuat tabel `schema_migrations(version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL)`, lalu menjalankan setiap migrasi yang belum diterapkan **dalam satu transaksi** per file.
- Migrasi harus **additive & idempotent-friendly**: jangan menghapus kolom/tabel yang sudah dipakai; perubahan destruktif butuh migrasi baru yang disetujui (protected action, PRD §7.1).
- Menambah migrasi: buat `0002_*.sql` dst, tambahkan test yang memverifikasi tabel/constraint baru. Jangan mengubah file migrasi yang sudah dirilis.
- Saat startup (`App.startup`), `Migrate` dijalankan otomatis.
- Migrasi saat ini:
  - `0001_init.sql` — `app_settings(key, value_json, updated_at)`.

## 3. Prinsip Query

- Selalu parameterized (`?`), jangan interpolasi string.
- Selalu filter `project_id` untuk entitas milik proyek (isolasi proyek — PRD §3.2, §11.1).
- Penulisan multi-tabel dalam transaksi (`WithTx` mulai sesi_02).
- Soft delete hanya untuk `projects` (`deleted_at`); entitas anak memakai `ON DELETE CASCADE` saat project di-purge. Detail deletion semantics per tabel: PRD §11.4.

## 4. Backup

- Backup memakai `VACUUM INTO` (bukan menyalin file saat DB terbuka). Implementasi di sesi_18 (`internal/backup`).
- Restore hanya saat startup/DB tertutup setelah `PRAGMA integrity_check` = `ok`.
- Kolom terenkripsi DPAPI (API key) dan rahasia tidak pernah diekspor polos.

## 5. Pengujian

- `internal/db` test membuka DB sementara di `t.TempDir()` lalu `Migrate`; tidak pernah menyentuh DB pengguna.
- Test wajib untuk setiap migrasi baru: dari kosong → versi terbaru, idempotent (jalan dua kali), constraint/FK/cascade/index yang penting.
