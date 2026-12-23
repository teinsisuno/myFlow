// Package dbtest menyediakan helper database sementara untuk test.
package dbtest

import (
	"context"
	"path/filepath"
	"testing"

	"myflow/internal/config"
	"myflow/internal/db"
)

// OpenTemp membuat database SQLite baru di t.TempDir(), menjalankan semua
// migrasi, dan menutupnya otomatis saat test selesai. Tidak pernah menyentuh
// data pengguna.
func OpenTemp(t testing.TB) *db.DB {
	t.Helper()
	paths := config.FromRoot(filepath.Join(t.TempDir(), "MyFlow"))
	if err := paths.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	d, err := db.Open(paths.DBPath)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	if _, err := d.Migrate(context.Background()); err != nil {
		_ = d.Close()
		t.Fatalf("Migrate: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}
