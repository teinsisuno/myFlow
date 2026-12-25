// Package db mengelola koneksi SQLite (modernc.org/sqlite, pure Go) dan migrasi.
//
// Koneksi dibungkus *DB yang dapat di-swap secara aman (ReplaceFile) untuk
// restore backup: seluruh service memegang pointer *DB yang sama sehingga
// setelah file database diganti dan koneksi dibuka ulang, service tetap memakai
// handle terbaru tanpa restart aplikasi.
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"myflow/internal/apperr"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// DB membungkus koneksi SQLite dengan helper MyFlow.
type DB struct {
	mu   sync.RWMutex
	conn *sql.DB
	path string
}

// closedDB dipakai untuk menghasilkan error "database is closed" yang rapi
// saat DB sudah ditutup/di-swap.
var closedDB = func() *sql.DB {
	d, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return nil
	}
	_ = d.Ping()
	_ = d.Close()
	return d
}()

func dsnFor(abs string) string {
	escaped := strings.ReplaceAll(abs, "?", "%3F")
	escaped = strings.ReplaceAll(escaped, "#", "%23")
	return "file:" + escaped +
		"?_pragma=foreign_keys(1)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=busy_timeout(5000)" +
		"&_pragma=synchronous(NORMAL)"
}

func openConn(abs string) (*sql.DB, error) {
	sqlDB, err := sql.Open("sqlite", dsnFor(abs))
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeDBError, "gagal membuka database", err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, apperr.Wrap(apperr.CodeDBError, "gagal terhubung ke database", err)
	}
	return sqlDB, nil
}

// Open membuka database SQLite di path dengan pragma wajib:
// foreign_keys=ON, journal_mode=WAL, busy_timeout=5000, synchronous=NORMAL.
// Koneksi dibatasi 1 (single writer) untuk menghindari SQLITE_BUSY.
func Open(path string) (*DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeFSIO, "path database tidak valid", err)
	}
	sqlDB, err := openConn(filepath.ToSlash(abs))
	if err != nil {
		return nil, err
	}
	return &DB{conn: sqlDB, path: filepath.ToSlash(abs)}, nil
}

// OpenReadOnly membuka file SQLite secara read-only (dipakai validasi backup).
// Tidak pernah membuat/mengubah file. immutable=1 memastikan SQLite tidak
// mencoba menulis sidecar -shm/-wal pada file backup.
func OpenReadOnly(path string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeFSInvalidPath, "path database tidak valid", err)
	}
	escaped := strings.ReplaceAll(filepath.ToSlash(abs), "?", "%3F")
	escaped = strings.ReplaceAll(escaped, "#", "%23")
	sqlDB, err := sql.Open("sqlite", "file:"+escaped+"?mode=ro&immutable=1")
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeDBError, "gagal membuka database read-only", err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, apperr.Wrap(apperr.CodeDBError, "gagal membuka database read-only", err)
	}
	return sqlDB, nil
}

// Path mengembalikan path absolut database aktif.
func (d *DB) Path() string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.path
}

func (d *DB) current() *sql.DB {
	d.mu.RLock()
	conn := d.conn
	d.mu.RUnlock()
	if conn != nil {
		return conn
	}
	return closedDB
}

// ExecContext menjalankan query tanpa hasil baris.
func (d *DB) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return d.current().ExecContext(ctx, query, args...)
}

// QueryContext menjalankan query yang mengembalikan baris.
func (d *DB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return d.current().QueryContext(ctx, query, args...)
}

// QueryRowContext menjalankan query satu baris.
func (d *DB) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	return d.current().QueryRowContext(ctx, query, args...)
}

// BeginTx memulai transaksi.
func (d *DB) BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	return d.current().BeginTx(ctx, opts)
}

// Begin memulai transaksi dengan opsi default.
func (d *DB) Begin() (*sql.Tx, error) {
	return d.current().Begin()
}

// Ping memeriksa koneksi.
func (d *DB) Ping() error {
	return d.current().Ping()
}

// PingContext memeriksa koneksi dengan context.
func (d *DB) PingContext(ctx context.Context) error {
	return d.current().PingContext(ctx)
}

// Close menutup koneksi aktif.
func (d *DB) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.conn == nil {
		return nil
	}
	err := d.conn.Close()
	d.conn = nil
	return err
}

// ReplaceFile menutup koneksi DB secara eksklusif, menjalankan swap untuk
// mengganti file database, lalu membuka + memigrasi + memeriksa integritas
// koneksi baru. Bila swap, membuka, migrasi, atau integrity_check gagal,
// rollback dijalankan dan koneksi ke file lama dibuka kembali.
//
// Selama proses, operasi DB dari goroutine lain menunggu (RWMutex) sehingga
// tidak ada query yang melihat file setengah terganti.
func (d *DB) ReplaceFile(ctx context.Context, swap func() error, rollback func() error) error {
	d.mu.Lock()
	defer d.mu.Unlock()

	old := d.conn
	d.conn = nil
	if old != nil {
		_ = old.Close()
	}

	fail := func(cause error) error {
		var rbErr error
		if rollback != nil {
			rbErr = rollback()
		}
		nc, oerr := openConn(d.path)
		if oerr == nil {
			nd := &DB{conn: nc, path: d.path}
			if _, merr := nd.Migrate(ctx); merr != nil {
				_ = nc.Close()
				oerr = merr
			} else {
				d.conn = nc
			}
		}
		if oerr != nil {
			if rbErr != nil {
				return apperr.Wrap(apperr.CodeDBError, "restore gagal dan database lama gagal dibuka kembali", fmt.Errorf("%v; rollback: %v; reopen: %v", cause, rbErr, oerr))
			}
			return apperr.Wrap(apperr.CodeDBError, "restore gagal dan database lama gagal dibuka kembali", fmt.Errorf("%v; reopen: %v", cause, oerr))
		}
		return cause
	}

	if err := swap(); err != nil {
		return fail(err)
	}
	nc, err := openConn(d.path)
	if err != nil {
		return fail(err)
	}
	nd := &DB{conn: nc, path: d.path}
	if _, err := nd.Migrate(ctx); err != nil {
		_ = nc.Close()
		return fail(err)
	}
	if err := nd.IntegrityCheck(ctx); err != nil {
		_ = nc.Close()
		return fail(err)
	}
	d.conn = nc
	return nil
}

// IntegrityCheck menjalankan PRAGMA integrity_check dan gagal bila hasilnya
// bukan "ok".
func (d *DB) IntegrityCheck(ctx context.Context) error {
	rows, err := d.QueryContext(ctx, `PRAGMA integrity_check`)
	if err != nil {
		return apperr.Wrap(apperr.CodeDBError, "gagal memeriksa integritas database", err)
	}
	defer rows.Close()
	var results []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return apperr.Wrap(apperr.CodeDBError, "gagal membaca hasil integrity_check", err)
		}
		results = append(results, line)
	}
	if err := rows.Err(); err != nil {
		return apperr.Wrap(apperr.CodeDBError, "gagal membaca hasil integrity_check", err)
	}
	if len(results) == 0 || (len(results) == 1 && results[0] == "ok") {
		if len(results) == 0 {
			return apperr.New(apperr.CodeDBError, "integrity_check tidak mengembalikan hasil")
		}
		return nil
	}
	return apperr.New(apperr.CodeDBError, "integrity_check gagal: "+strings.Join(results, "; "))
}

// migration adalah satu file migrasi bernomor.
type migration struct {
	version int
	name    string
	sql     string
}

func loadMigrations() ([]migration, error) {
	entries, err := fs.ReadDir(migrationsFS, "migrations")
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)

	seen := map[int]string{}
	migrations := make([]migration, 0, len(names))
	for _, name := range names {
		if len(name) < 4 {
			return nil, fmt.Errorf("nama migrasi tidak valid: %s", name)
		}
		v, err := strconv.Atoi(name[:4])
		if err != nil {
			return nil, fmt.Errorf("migrasi %s harus diawali 4 digit nomor: %w", name, err)
		}
		if prev, dup := seen[v]; dup {
			return nil, fmt.Errorf("versi migrasi ganda %d: %s dan %s", v, prev, name)
		}
		seen[v] = name
		content, err := migrationsFS.ReadFile("migrations/" + name)
		if err != nil {
			return nil, err
		}
		migrations = append(migrations, migration{version: v, name: name, sql: string(content)})
	}
	return migrations, nil
}

// LatestSchemaVersion mengembalikan versi migrasi tertinggi yang dikenal
// binary aplikasi (dipakai validasi backup: versi backup > ini ditolak).
func LatestSchemaVersion() (int, error) {
	ms, err := loadMigrations()
	if err != nil {
		return 0, err
	}
	if len(ms) == 0 {
		return 0, nil
	}
	return ms[len(ms)-1].version, nil
}

// foreignKeysOffMarker menandai migrasi yang perlu menjalankan DDL dengan
// foreign_keys sementara dimatikan (mis. rebuild tabel yang direferensikan
// dengan ON DELETE CASCADE). Lihat applyMigration.
const foreignKeysOffMarker = "-- myflow:foreign_keys=off"

// checkForeignKeysTx memverifikasi PRAGMA foreign_key_check tidak menemukan
// pelanggaran sebelum migrasi di-commit.
func checkForeignKeysTx(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	violations := 0
	for rows.Next() {
		violations++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if violations > 0 {
		return fmt.Errorf("foreign_key_check menemukan %d pelanggaran setelah migrasi", violations)
	}
	return nil
}

// applyMigration menjalankan satu migrasi dalam transaksi. Untuk migrasi
// bertanda foreign_keys=off, PRAGMA tersebut dimatikan di luar transaksi
// (SQLite tidak mengizinkan perubahannya di dalam transaksi), pelanggaran FK
// diperiksa sebelum commit, lalu FK selalu diaktifkan kembali.
func applyMigration(ctx context.Context, d *DB, m migration) (err error) {
	fkOff := strings.Contains(m.sql, foreignKeysOffMarker)
	if fkOff {
		if _, err := d.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
			return apperr.Wrap(apperr.CodeDBError, "gagal menonaktifkan foreign_keys sementara", err)
		}
		defer func() {
			if _, e := d.ExecContext(ctx, `PRAGMA foreign_keys = ON`); e != nil && err == nil {
				err = apperr.Wrap(apperr.CodeDBError, "gagal mengaktifkan kembali foreign_keys setelah migrasi", e)
			}
		}()
	}

	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return apperr.Wrap(apperr.CodeDBError, "gagal memulai transaksi migrasi", err)
	}
	if _, err := tx.ExecContext(ctx, m.sql); err != nil {
		_ = tx.Rollback()
		return apperr.Wrap(apperr.CodeDBError, fmt.Sprintf("migrasi %s gagal", m.name), err)
	}
	if fkOff {
		if err := checkForeignKeysTx(ctx, tx); err != nil {
			_ = tx.Rollback()
			return apperr.Wrap(apperr.CodeDBError, fmt.Sprintf("migrasi %s merusak integritas referensial", m.name), err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO schema_migrations(version, name, applied_at) VALUES (?, ?, ?)`,
		m.version, m.name, NowUTC(),
	); err != nil {
		_ = tx.Rollback()
		return apperr.Wrap(apperr.CodeDBError, "gagal mencatat migrasi", err)
	}
	if err := tx.Commit(); err != nil {
		return apperr.Wrap(apperr.CodeDBError, "gagal commit migrasi", err)
	}
	return nil
}

// Migrate menjalankan semua migrasi yang belum diterapkan secara berurutan.
// Setiap migrasi berjalan dalam satu transaksi dan dicatat di schema_migrations.
// Mengembalikan jumlah migrasi yang baru diterapkan.
func (d *DB) Migrate(ctx context.Context) (int, error) {
	_, err := d.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			name       TEXT NOT NULL,
			applied_at TEXT NOT NULL
		)`)
	if err != nil {
		return 0, apperr.Wrap(apperr.CodeDBError, "gagal menyiapkan tabel schema_migrations", err)
	}

	migrations, err := loadMigrations()
	if err != nil {
		return 0, apperr.Wrap(apperr.CodeDBError, "gagal membaca daftar migrasi", err)
	}

	applied := 0
	for _, m := range migrations {
		var exists int
		err := d.QueryRowContext(ctx, `SELECT 1 FROM schema_migrations WHERE version = ?`, m.version).Scan(&exists)
		if err == nil {
			continue // sudah diterapkan
		}
		if err != sql.ErrNoRows {
			return applied, apperr.Wrap(apperr.CodeDBError, "gagal memeriksa status migrasi", err)
		}

		// Migrasi berjalan dalam satu transaksi dan dicatat di schema_migrations.
		// applyMigration menangani migrasi dengan foreign_keys sementara off.
		if err := applyMigration(ctx, d, m); err != nil {
			return applied, err
		}
		applied++
	}
	return applied, nil
}

// SchemaVersion mengembalikan versi migrasi tertinggi yang sudah diterapkan (0 bila belum ada).
func (d *DB) SchemaVersion(ctx context.Context) (int, error) {
	var v sql.NullInt64
	err := d.QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&v)
	if err != nil {
		return 0, err
	}
	if !v.Valid {
		return 0, nil
	}
	return int(v.Int64), nil
}

// NowUTC mengembalikan waktu sekarang dalam format UTC ISO 8601.
func NowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// Ensure interface terpenuhi.
var _ interface {
	Close() error
} = (*DB)(nil)
