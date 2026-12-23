package appmeta

import (
	"context"
	"path/filepath"
	"testing"

	"myflow/internal/config"
	"myflow/internal/db"
)

func newTestService(t *testing.T) (*Service, func()) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "MyFlow")
	paths := config.FromRoot(root)
	if err := paths.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	database, err := db.Open(paths.DBPath)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	ctx := context.Background()
	if _, err := database.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	svc := New(database, paths, nil)
	return svc, func() { _ = database.Close() }
}

func TestInfoAndHealth(t *testing.T) {
	svc, cleanup := newTestService(t)
	defer cleanup()
	ctx := context.Background()

	info, err := svc.Info(ctx)
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if info.Name != AppName || !info.DBOk || info.SchemaVersion < 1 {
		t.Fatalf("Info tidak lengkap: %+v", info)
	}
	if info.DataDir == "" || info.DBPath == "" || info.LogsDir == "" {
		t.Fatalf("path kosong: %+v", info)
	}

	health := svc.Health(ctx)
	if health.Status != "ok" || !health.DBOk || health.SchemaVersion != info.SchemaVersion {
		t.Fatalf("Health tidak sehat: %+v", health)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	svc, cleanup := newTestService(t)
	defer cleanup()
	ctx := context.Background()

	// Key tidak ada → string kosong tanpa error.
	got, err := svc.GetSetting(ctx, "ui.locale")
	if err != nil || got != "" {
		t.Fatalf("GetSetting kosong = %q, %v", got, err)
	}

	if err := svc.SetSetting(ctx, "ui.locale", "id"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	got, err = svc.GetSetting(ctx, "ui.locale")
	if err != nil || got != "id" {
		t.Fatalf("GetSetting = %q, %v", got, err)
	}

	// Upsert dengan nilai unicode & tanda kutip.
	value := `teks "kutip" — ünïcode`
	if err := svc.SetSetting(ctx, "ui.locale", value); err != nil {
		t.Fatalf("SetSetting upsert: %v", err)
	}
	got, err = svc.GetSetting(ctx, "ui.locale")
	if err != nil || got != value {
		t.Fatalf("GetSetting upsert = %q, %v", got, err)
	}

	if err := svc.SetSetting(ctx, "  ", "x"); err == nil {
		t.Fatal("key kosong harus ditolak")
	}
	if _, err := svc.GetSetting(ctx, ""); err == nil {
		t.Fatal("GetSetting key kosong harus ditolak")
	}
}
