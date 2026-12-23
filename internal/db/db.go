// Package db mengelola koneksi SQLite (modernc.org/sqlite, pure Go) dan migrasi.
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
	"time"

	_ "modernc.org/sqlite"

	"myflow/internal/apperr"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// DB membungkus *sql.DB dengan helper MyFlow.
type DB struct {
	*sql.DB
}

// Open membuka database SQLite di path dengan pragma wajib:
// foreign_keys=ON, journal_mode=WAL, busy_timeout=5000, synchronous=NORMAL.
// Koneksi dibatasi 1 (single writer) untuk menghindari SQLITE_BUSY.
func Open(path string) (*DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeFSIO, "path database tidak valid", err)
	}
	dsn := "file:" + filepath.ToSlash(abs) +
		"?_pragma=foreign_keys(1)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=busy_timeout(5000)" +
		"&_pragma=synchronous(NORMAL)"

	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeDBError, "gagal membuka database", err)
	}
	sqlDB.SetMaxOpenConns(1)

	if err := sqlDB.Ping(); err != nil {
		_ = sqlDB.Close()
		return nil, apperr.Wrap(apperr.CodeDBError, "gagal terhubung ke database", err)
	}
	return &DB{DB: sqlDB}, nil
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

		tx, err := d.BeginTx(ctx, nil)
		if err != nil {
			return applied, apperr.Wrap(apperr.CodeDBError, "gagal memulai transaksi migrasi", err)
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			_ = tx.Rollback()
			return applied, apperr.Wrap(apperr.CodeDBError, fmt.Sprintf("migrasi %s gagal", m.name), err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations(version, name, applied_at) VALUES (?, ?, ?)`,
			m.version, m.name, NowUTC(),
		); err != nil {
			_ = tx.Rollback()
			return applied, apperr.Wrap(apperr.CodeDBError, "gagal mencatat migrasi", err)
		}
		if err := tx.Commit(); err != nil {
			return applied, apperr.Wrap(apperr.CodeDBError, "gagal commit migrasi", err)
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
