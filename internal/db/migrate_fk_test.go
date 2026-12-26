package db

import (
	"context"
	"path/filepath"
	"testing"
)

// TestMigration0015PreservesProviderDataAndEnablesOpenCodeKind menguji
// migrasi rebuild ai_providers: baris provider + model anak (FK ON DELETE
// CASCADE) tetap utuh setelah DROP/rename tabel, kind 'opencode' diterima,
// kind asing tetap ditolak, dan FK tetap ditegakkan setelah migrasi.
func TestMigration0015PreservesProviderDataAndEnablesOpenCodeKind(t *testing.T) {
	ctx := context.Background()
	d, err := Open(filepath.Join(t.TempDir(), "mig.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer d.Close()

	// Terapkan migrasi 1–14 secara manual (seperti versi aplikasi sebelumnya).
	if _, err := d.ExecContext(ctx, `CREATE TABLE schema_migrations (
		version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL)`); err != nil {
		t.Fatalf("schema_migrations: %v", err)
	}
	migrations, err := loadMigrations()
	if err != nil {
		t.Fatalf("loadMigrations: %v", err)
	}
	applied14 := 0
	for _, m := range migrations {
		if m.version > 14 {
			continue
		}
		if _, err := d.ExecContext(ctx, m.sql); err != nil {
			t.Fatalf("migrasi %s: %v", m.name, err)
		}
		if _, err := d.ExecContext(ctx,
			`INSERT INTO schema_migrations(version, name, applied_at) VALUES (?, ?, ?)`, m.version, m.name, NowUTC()); err != nil {
			t.Fatalf("catat migrasi %s: %v", m.name, err)
		}
		applied14++
	}
	if applied14 != 14 {
		t.Fatalf("migrasi 1–14 = %d, want 14", applied14)
	}

	now := NowUTC()
	if _, err := d.ExecContext(ctx, `INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES ('p1','Proyek','','active',?,?)`, now, now); err != nil {
		t.Fatalf("insert project: %v", err)
	}
	if _, err := d.ExecContext(ctx, `INSERT INTO ai_providers(id, kind, name, base_url, has_key, created_at, updated_at) VALUES ('prov-lama','openai','OpenAI Lama','https://api.openai.com/v1',1,?,?)`, now, now); err != nil {
		t.Fatalf("insert provider lama: %v", err)
	}
	if _, err := d.ExecContext(ctx, `INSERT INTO ai_models(id, provider_id, model_id, display_name, context_budget, max_output_tokens, supports_json_schema, cost_json, created_at, updated_at) VALUES ('model-lama','prov-lama','gpt-x','GPT X',128000,4096,1,'{}',?,?)`, now, now); err != nil {
		t.Fatalf("insert model lama: %v", err)
	}

	// Migrate melanjutkan dari 14 → 15 (rebuild dengan foreign_keys off), 16, dan 17.
	applied, err := d.Migrate(ctx)
	if err != nil {
		t.Fatalf("Migrate 15–17: %v", err)
	}
	if applied != 3 {
		t.Fatalf("migrasi diterapkan = %d, want 3", applied)
	}
	var fkEnabled int
	if err := d.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&fkEnabled); err != nil || fkEnabled != 1 {
		t.Fatalf("foreign_keys setelah migrasi = %d, err=%v; want 1", fkEnabled, err)
	}

	// Data provider & model anak tetap ada.
	var providerName, modelName string
	if err := d.QueryRowContext(ctx, `SELECT name, base_url FROM ai_providers WHERE id = 'prov-lama'`).Scan(&providerName, new(string)); err != nil || providerName != "OpenAI Lama" {
		t.Fatalf("provider lama hilang/berubah: %q, %v", providerName, err)
	}
	if err := d.QueryRowContext(ctx, `SELECT display_name FROM ai_models WHERE id = 'model-lama' AND provider_id = 'prov-lama'`).Scan(&modelName); err != nil || modelName != "GPT X" {
		t.Fatalf("model lama hilang/berubah: %q, %v", modelName, err)
	}

	// Kind 'opencode' diterima; kind asing tetap ditolak.
	if _, err := d.ExecContext(ctx, `INSERT INTO ai_providers(id, kind, name, base_url, created_at, updated_at) VALUES ('prov-oc','opencode','OpenCode','https://opencode.ai/inference',?,?)`, now, now); err != nil {
		t.Fatalf("insert kind opencode ditolak: %v", err)
	}
	if _, err := d.ExecContext(ctx, `INSERT INTO ai_providers(id, kind, name, created_at, updated_at) VALUES ('prov-x','kind_asing','X',?,?)`, now, now); err == nil {
		t.Fatal("kind asing harus tetap ditolak CHECK constraint")
	}

	// FK tetap ditegakkan: provider asing ditolak, hapus provider → cascade model.
	if _, err := d.ExecContext(ctx, `INSERT INTO ai_models(id, provider_id, model_id, display_name, context_budget, max_output_tokens, supports_json_schema, cost_json, created_at, updated_at) VALUES ('m2','tidak-ada','x','x',1,1,0,'{}',?,?)`, now, now); err == nil {
		t.Fatal("FK harus menolak provider_id yang tidak ada")
	}
	if _, err := d.ExecContext(ctx, `DELETE FROM ai_providers WHERE id = 'prov-lama'`); err != nil {
		t.Fatalf("delete provider: %v", err)
	}
	var childCount int
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_models WHERE provider_id = 'prov-lama'`).Scan(&childCount); err != nil || childCount != 0 {
		t.Fatalf("cascade model anak gagal: count=%d err=%v", childCount, err)
	}
	var violations int
	if err := d.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&violations); err != nil || violations != 0 {
		t.Fatalf("foreign_key_check = %d, %v", violations, err)
	}
}
