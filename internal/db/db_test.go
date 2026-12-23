package db

import (
	"context"
	"path/filepath"
	"testing"
)

func openTemp(t *testing.T) *DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "myflow.db")
	d, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func TestOpenSetsPragmas(t *testing.T) {
	d := openTemp(t)
	ctx := context.Background()

	var journal string
	if err := d.QueryRowContext(ctx, `PRAGMA journal_mode`).Scan(&journal); err != nil {
		t.Fatalf("pragma journal_mode: %v", err)
	}
	if journal != "wal" {
		t.Errorf("journal_mode = %q, want wal", journal)
	}

	var fk int
	if err := d.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fk); err != nil {
		t.Fatalf("pragma foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Errorf("foreign_keys = %d, want 1", fk)
	}

	var busy int
	if err := d.QueryRowContext(ctx, `PRAGMA busy_timeout`).Scan(&busy); err != nil {
		t.Fatalf("pragma busy_timeout: %v", err)
	}
	if busy != 5000 {
		t.Errorf("busy_timeout = %d, want 5000", busy)
	}
}

func TestMigrateFromEmptyIsIdempotent(t *testing.T) {
	d := openTemp(t)
	ctx := context.Background()

	expected, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations: %v", err)
	}
	wantApplied := len(expected)
	wantVersion := expected[len(expected)-1].version

	applied, err := d.Migrate(ctx)
	if err != nil {
		t.Fatalf("Migrate pertama: %v", err)
	}
	if applied != wantApplied {
		t.Fatalf("applied = %d, want %d", applied, wantApplied)
	}

	applied, err = d.Migrate(ctx)
	if err != nil {
		t.Fatalf("Migrate kedua: %v", err)
	}
	if applied != 0 {
		t.Fatalf("applied kedua = %d, want 0", applied)
	}

	v, err := d.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if v != wantVersion {
		t.Fatalf("SchemaVersion = %d, want %d", v, wantVersion)
	}
}

func TestMigrateCreatesAppSettings(t *testing.T) {
	d := openTemp(t)
	ctx := context.Background()
	if _, err := d.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	if _, err := d.ExecContext(ctx,
		`INSERT INTO app_settings(key, value_json, updated_at) VALUES (?, ?, ?)`,
		"ui.locale", `"id"`, NowUTC(),
	); err != nil {
		t.Fatalf("insert app_settings: %v", err)
	}
	var value string
	if err := d.QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = 'ui.locale'`).Scan(&value); err != nil {
		t.Fatalf("select app_settings: %v", err)
	}
	if value != `"id"` {
		t.Errorf("value_json = %q", value)
	}
}

func TestLoadMigrationsValid(t *testing.T) {
	ms, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations: %v", err)
	}
	if len(ms) == 0 {
		t.Fatal("tidak ada migrasi ter-embed")
	}
	for i := 1; i < len(ms); i++ {
		if ms[i].version <= ms[i-1].version {
			t.Fatalf("migrasi tidak terurut: %d setelah %d", ms[i].version, ms[i-1].version)
		}
	}
}

func TestSchemaVersionEmpty(t *testing.T) {
	d := openTemp(t)
	ctx := context.Background()
	// Tabel schema_migrations belum dibuat: SchemaVersion mengembalikan error,
	// jadi buat tabelnya dulu seperti yang dilakukan Migrate.
	if _, err := d.ExecContext(ctx, `CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	v, err := d.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("SchemaVersion: %v", err)
	}
	if v != 0 {
		t.Fatalf("SchemaVersion = %d, want 0", v)
	}
}
