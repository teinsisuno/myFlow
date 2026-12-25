package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"myflow/internal/apperr"
	"myflow/internal/config"
	"myflow/internal/db"
)

type fakeReset struct{ calls int }

func (f *fakeReset) Logout(context.Context) error { f.calls++; return nil }

type testEnv struct {
	t      *testing.T
	root   string
	paths  config.Paths
	db     *db.DB
	svc    *Service
	reset  *fakeReset
	now    time.Time
	unprot func([]byte) ([]byte, error)
}

func newEnv(t *testing.T) *testEnv {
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
	if _, err := database.Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })
	env := &testEnv{t: t, root: root, paths: paths, db: database, reset: &fakeReset{}, now: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)}
	env.unprot = func(b []byte) ([]byte, error) { return b, nil }
	env.svc = New(Deps{
		DB: database, Paths: paths, Auth: env.reset, AppVersion: "1.2.3",
		Now: func() time.Time { return env.now }, Unprotect: func(b []byte) ([]byte, error) { return env.unprot(b) },
	})
	return env
}

func (e *testEnv) insertProject(id, name string) {
	e.t.Helper()
	now := db.NowUTC()
	if _, err := e.db.ExecContext(context.Background(), `
		INSERT INTO projects(id, name, description, status, created_at, updated_at)
		VALUES (?, ?, '', 'active', ?, ?)`, id, name, now, now); err != nil {
		e.t.Fatalf("insert project: %v", err)
	}
}

func (e *testEnv) countProjects() int {
	e.t.Helper()
	var n int
	if err := e.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM projects WHERE deleted_at IS NULL`).Scan(&n); err != nil {
		e.t.Fatalf("count projects: %v", err)
	}
	return n
}

func (e *testEnv) tick() {
	e.now = e.now.Add(time.Second)
}

func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error nil, want %s", code)
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("error bukan apperr: %T %v", err, err)
	}
	if ae.Code != code {
		t.Fatalf("code = %q, want %q (%s)", ae.Code, code, ae.Message)
	}
}

func TestCreateBackupListAndManifest(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	env.insertProject("p1", "Proyek Satu")

	item, err := env.svc.CreateBackup(ctx, KindManual)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	if !regexp.MustCompile(`^myflow-\d{8}-\d{6}\.db$`).MatchString(item.File) {
		t.Fatalf("nama file = %q", item.File)
	}
	if item.Kind != KindManual || item.AppVersion != "1.2.3" || item.SchemaVersion != 15 || item.ProjectCount != 1 {
		t.Fatalf("item = %+v", item)
	}
	if item.SizeBytes <= 0 || len(item.SHA256) != 64 {
		t.Fatalf("size/sha tidak valid: %+v", item)
	}
	full := filepath.Join(env.paths.BackupsDir, item.File)
	if _, err := os.Stat(full); err != nil {
		t.Fatalf("file backup tidak ada: %v", err)
	}
	// VACUUM INTO valid: buka read-only & cek data.
	conn, err := db.OpenReadOnly(full)
	if err != nil {
		t.Fatalf("OpenReadOnly: %v", err)
	}
	var got int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects`).Scan(&got); err != nil || got != 1 {
		t.Fatalf("projects di backup = %d, %v", got, err)
	}
	_ = conn.Close()

	// manifest.json memuat item.
	raw, err := os.ReadFile(filepath.Join(env.paths.BackupsDir, "manifest.json"))
	if err != nil {
		t.Fatalf("baca manifest: %v", err)
	}
	var m manifestFileData
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	if m.Version != 1 || len(m.Backups) != 1 || m.Backups[0].File != item.File || m.Backups[0].SHA256 != item.SHA256 {
		t.Fatalf("manifest = %+v", m)
	}
	list, err := env.svc.ListBackups(ctx)
	if err != nil || len(list) != 1 || list[0].File != item.File {
		t.Fatalf("ListBackups = %+v, %v", list, err)
	}
	// Audit backup.create tercatat.
	var n int
	if err := env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE action = 'backup.create'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit backup.create = %d, %v", n, err)
	}
	// Kind tidak valid ditolak.
	_, err = env.svc.CreateBackup(ctx, "lain")
	requireCode(t, err, apperr.CodeValInvalid)
}

func TestValidateBackupAcceptValidAndRejectCorruptOrNewer(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	env.insertProject("p1", "Proyek Satu")
	item, err := env.svc.CreateBackup(ctx, KindManual)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	backupPath := filepath.Join(env.paths.BackupsDir, item.File)

	v, err := env.svc.ValidateBackup(ctx, backupPath)
	if err != nil {
		t.Fatalf("ValidateBackup valid: %v", err)
	}
	if !v.IntegrityOK || !v.ManifestMatched || v.Kind != KindManual || v.ProjectCount != 1 || v.SchemaVersion != 15 || v.LatestSchemaVersion != 15 {
		t.Fatalf("validation = %+v", v)
	}
	if v.SHA256 != item.SHA256 || v.SizeBytes != item.SizeBytes || v.AppVersion != "1.2.3" {
		t.Fatalf("validation ringkasan = %+v", v)
	}

	// Validasi tidak mengubah file (hash sama).
	before, _, _ := sha256File(backupPath)
	if _, err := env.svc.ValidateBackup(ctx, backupPath); err != nil {
		t.Fatalf("ValidateBackup kedua: %v", err)
	}
	after, _, _ := sha256File(backupPath)
	if before != after {
		t.Fatal("ValidateBackup mengubah file backup")
	}

	// File rusak (byte dirusak di tengah) di luar folder backup.
	rawBytes, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	corrupt := filepath.Join(env.root, "corrupt.db")
	bad := append([]byte(nil), rawBytes...)
	// Rusak satu halaman penuh (4096 byte) di tengah file.
	start := (len(bad) / 2 / 4096) * 4096
	for i := start; i < start+4096 && i < len(bad); i++ {
		bad[i] = 0xFF
	}
	if err := os.WriteFile(corrupt, bad, 0o644); err != nil {
		t.Fatalf("write corrupt: %v", err)
	}
	_, err = env.svc.ValidateBackup(ctx, corrupt)
	requireCode(t, err, apperr.CodeBackupInvalid)

	// File terpotong.
	trunc := filepath.Join(env.root, "trunc.db")
	if err := os.WriteFile(trunc, rawBytes[:len(rawBytes)/2], 0o644); err != nil {
		t.Fatalf("write trunc: %v", err)
	}
	_, err = env.svc.ValidateBackup(ctx, trunc)
	requireCode(t, err, apperr.CodeBackupInvalid)

	// File bukan SQLite.
	notDB := filepath.Join(env.root, "bukan.db")
	if err := os.WriteFile(notDB, []byte("halo dunia bukan database"), 0o644); err != nil {
		t.Fatalf("write notdb: %v", err)
	}
	_, err = env.svc.ValidateBackup(ctx, notDB)
	requireCode(t, err, apperr.CodeBackupInvalid)

	// Versi schema lebih baru dari aplikasi ditolak.
	newer := filepath.Join(env.root, "newer.db")
	if err := os.WriteFile(newer, rawBytes, 0o644); err != nil {
		t.Fatalf("write newer: %v", err)
	}
	conn, err := sql.Open("sqlite", "file:"+filepath.ToSlash(newer))
	if err != nil {
		t.Fatalf("open newer: %v", err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO schema_migrations(version, name, applied_at) VALUES (999, '0999_future.sql', '2026-12-25T00:00:00Z')`); err != nil {
		_ = conn.Close()
		t.Fatalf("insert future version: %v", err)
	}
	_ = conn.Close()
	_, err = env.svc.ValidateBackup(ctx, newer)
	requireCode(t, err, apperr.CodeBackupVersion)

	// Checksum manifest tidak cocok → tolak.
	tampered := filepath.Join(env.paths.BackupsDir, "myflow-20990101-000000.db")
	mod := append([]byte(nil), rawBytes...)
	mod[len(mod)-1] ^= 0xFF
	// Manifest dibaca sebelum file tampered ada di folder.
	m := env.svc.loadManifestLocked()
	if err := os.WriteFile(tampered, mod, 0o644); err != nil {
		t.Fatalf("write tampered: %v", err)
	}
	it := item
	it.File = filepath.Base(tampered)
	it.SHA256 = strings.Repeat("0", 64)
	m.Backups = append(m.Backups, it)
	if err := env.svc.saveManifestLocked(m); err != nil {
		t.Fatalf("save manifest: %v", err)
	}
	_, err = env.svc.ValidateBackup(ctx, tampered)
	requireCode(t, err, apperr.CodeBackupInvalid)
}

func TestRestoreRoundTripAndPreRestore(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	now := db.NowUTC()
	env.insertProject("p1", "Proyek Asli")
	if _, err := env.db.ExecContext(ctx, `
		INSERT INTO requirements(id, project_id, title, description, kind, status, source, version, created_at, updated_at)
		VALUES ('r1', 'p1', 'Requirement Asli', '', 'functional', 'draft', 'user', 1, ?, ?)`, now, now); err != nil {
		t.Fatalf("insert requirement: %v", err)
	}
	env.tick()
	item, err := env.svc.CreateBackup(ctx, KindManual)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	backupPath := filepath.Join(env.paths.BackupsDir, item.File)

	// Ubah data setelah backup.
	if _, err := env.db.ExecContext(ctx, `UPDATE projects SET name = 'Diubah Setelah Backup' WHERE id = 'p1'`); err != nil {
		t.Fatalf("update: %v", err)
	}
	env.insertProject("p2", "Proyek Tambahan")

	// Konfirmasi salah ditolak tanpa mengubah DB.
	_, err = env.svc.RestoreBackup(ctx, backupPath, "salah")
	requireCode(t, err, apperr.CodeBackupConfirm)
	if env.countProjects() != 2 {
		t.Fatal("DB berubah walau konfirmasi salah")
	}

	env.tick()
	res, err := env.svc.RestoreBackup(ctx, backupPath, "1")
	if err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	if !res.ReloginRequired || res.ProjectCount != 1 || res.RestoredFrom != item.File {
		t.Fatalf("result = %+v", res)
	}
	if res.PreRestoreBackup.Kind != KindPreRestore || res.PreRestoreBackup.File == "" {
		t.Fatalf("pre_restore = %+v", res.PreRestoreBackup)
	}
	if env.reset.calls != 1 {
		t.Fatalf("Logout dipanggil %d kali, want 1", env.reset.calls)
	}
	// Data kembali ke kondisi backup.
	var name string
	if err := env.db.QueryRowContext(ctx, `SELECT name FROM projects WHERE id = 'p1'`).Scan(&name); err != nil || name != "Proyek Asli" {
		t.Fatalf("nama proyek = %q, %v", name, err)
	}
	if env.countProjects() != 1 {
		t.Fatalf("jumlah proyek = %d, want 1", env.countProjects())
	}
	var reqTitle string
	if err := env.db.QueryRowContext(ctx, `SELECT title FROM requirements WHERE id = 'r1'`).Scan(&reqTitle); err != nil || reqTitle != "Requirement Asli" {
		t.Fatalf("requirement = %q, %v", reqTitle, err)
	}
	// Pre-restore backup ada di disk + manifest + memuat data sebelum restore.
	list, err := env.svc.ListBackups(ctx)
	if err != nil {
		t.Fatalf("ListBackups: %v", err)
	}
	var hasPre, hasManual bool
	for _, it := range list {
		if it.File == res.PreRestoreBackup.File && it.Kind == KindPreRestore {
			hasPre = true
		}
		if it.File == item.File && it.Kind == KindManual {
			hasManual = true
		}
	}
	if !hasPre || !hasManual {
		t.Fatalf("list setelah restore = %+v", list)
	}
	preConn, err := db.OpenReadOnly(filepath.Join(env.paths.BackupsDir, res.PreRestoreBackup.File))
	if err != nil {
		t.Fatalf("buka pre_restore: %v", err)
	}
	var preName string
	if err := preConn.QueryRowContext(ctx, `SELECT name FROM projects WHERE id = 'p1'`).Scan(&preName); err != nil || preName != "Diubah Setelah Backup" {
		t.Fatalf("pre_restore name = %q, %v", preName, err)
	}
	_ = preConn.Close()
	// Audit backup.restore tercatat di DB hasil restore.
	var n int
	if err := env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE action = 'backup.restore'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit backup.restore = %d, %v", n, err)
	}
	// Restore file database aktif sendiri ditolak.
	_, err = env.svc.RestoreBackup(ctx, env.paths.DBPath, "1")
	requireCode(t, err, apperr.CodeValInvalid)
}

func TestRestoreFailureRollsBackActiveDB(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	env.insertProject("p1", "Proyek Asli")
	env.tick()
	item, err := env.svc.CreateBackup(ctx, KindManual)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	backupPath := filepath.Join(env.paths.BackupsDir, item.File)
	if _, err := env.db.ExecContext(ctx, `UPDATE projects SET name = 'Perubahan Terbaru' WHERE id = 'p1'`); err != nil {
		t.Fatalf("update: %v", err)
	}

	// Paksa kegagalan setelah file backup disalin (sebelum koneksi baru dibuka).
	env.svc.swapHook = func() error { return errors.New("gagal simulasi") }
	env.tick()
	_, err = env.svc.RestoreBackup(ctx, backupPath, "1")
	requireCode(t, err, apperr.CodeBackupRestore)

	// DB aktif harus kembali ke kondisi sebelum restore (perubahan terbaru utuh).
	var name string
	if err := env.db.QueryRowContext(ctx, `SELECT name FROM projects WHERE id = 'p1'`).Scan(&name); err != nil {
		t.Fatalf("query setelah rollback: %v", err)
	}
	if name != "Perubahan Terbaru" {
		t.Fatalf("nama setelah rollback = %q, want Perubahan Terbaru", name)
	}
	// Koneksi tetap bekerja (dibuka ulang).
	if _, err := env.db.ExecContext(ctx, `UPDATE projects SET description = 'masih hidup' WHERE id = 'p1'`); err != nil {
		t.Fatalf("DB tidak dapat dipakai setelah rollback: %v", err)
	}
}

func TestProviderKeyInvalidatedAfterRestore(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	env.insertProject("p1", "Proyek")
	now := db.NowUTC()
	if _, err := env.db.ExecContext(ctx, `
		INSERT INTO ai_providers(id, kind, name, base_url, api_key_enc, has_key, extra_json, health_json, created_at, updated_at)
		VALUES ('prov1', 'openai', 'OpenAI Saya', '', ?, 1, '{}', '{"ok":true}', ?, ?)`,
		[]byte{1, 2, 3, 4}, now, now); err != nil {
		t.Fatalf("insert provider: %v", err)
	}
	env.tick()
	item, err := env.svc.CreateBackup(ctx, KindManual)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	backupPath := filepath.Join(env.paths.BackupsDir, item.File)

	// Unprotect gagal (DPAPI user/mesin berbeda).
	env.unprot = func([]byte) ([]byte, error) { return nil, errors.New("gagal dekripsi") }
	env.tick()
	res, err := env.svc.RestoreBackup(ctx, backupPath, "1")
	if err != nil {
		t.Fatalf("RestoreBackup: %v", err)
	}
	if len(res.ProvidersKeyInvalid) != 1 || res.ProvidersKeyInvalid[0] != "OpenAI Saya" {
		t.Fatalf("ProvidersKeyInvalid = %+v", res.ProvidersKeyInvalid)
	}
	var hasKey int
	var enc []byte
	var health string
	if err := env.db.QueryRowContext(ctx, `SELECT has_key, api_key_enc, health_json FROM ai_providers WHERE id = 'prov1'`).Scan(&hasKey, &enc, &health); err != nil {
		t.Fatalf("query provider: %v", err)
	}
	if hasKey != 0 || len(enc) != 0 || health != "{}" {
		t.Fatalf("provider tidak diinvalidasi: has_key=%d enc=%v health=%s", hasKey, enc, health)
	}
}

func TestAutoRotationKeepsLatestSevenAndNeverDeletesManual(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	env.insertProject("p1", "Proyek")

	manual, err := env.svc.CreateBackup(ctx, KindManual)
	if err != nil {
		t.Fatalf("manual: %v", err)
	}
	env.tick()
	pre, err := env.svc.CreateBackup(ctx, KindPreRestore)
	if err != nil {
		t.Fatalf("pre: %v", err)
	}
	env.tick()
	var autoFiles []string
	for i := 0; i < 10; i++ {
		it, err := env.svc.CreateBackup(ctx, KindAuto)
		if err != nil {
			t.Fatalf("auto %d: %v", i, err)
		}
		autoFiles = append(autoFiles, it.File)
		env.tick()
	}
	list, err := env.svc.ListBackups(ctx)
	if err != nil {
		t.Fatalf("ListBackups: %v", err)
	}
	var autos, manuals, pres int
	seen := map[string]bool{}
	for _, it := range list {
		seen[it.File] = true
		switch it.Kind {
		case KindAuto:
			autos++
		case KindManual:
			manuals++
		case KindPreRestore:
			pres++
		}
	}
	if autos != DefaultRetention || manuals != 1 || pres != 1 {
		t.Fatalf("jumlah setelah rotasi: auto=%d manual=%d pre=%d", autos, manuals, pres)
	}
	if !seen[manual.File] || !seen[pre.File] {
		t.Fatal("backup manual/pre_restore ikut terhapus rotasi")
	}
	// 3 auto terlama sudah hilang dari disk; 7 terbaru ada.
	for i, f := range autoFiles {
		_, err := os.Stat(filepath.Join(env.paths.BackupsDir, f))
		if i < 3 && err == nil {
			t.Fatalf("auto lama %s masih ada", f)
		}
		if i >= 3 && err != nil {
			t.Fatalf("auto terbaru %s hilang: %v", f, err)
		}
	}
	// Settings retensi=3 menjaga 3 auto terbaru.
	env.tick()
	if _, err := env.svc.SettingsSet(ctx, SettingsInput{AutoEnabled: true, IntervalHours: 12, Retention: 3}); err != nil {
		t.Fatalf("SettingsSet: %v", err)
	}
	env.tick()
	if _, err := env.svc.CreateBackup(ctx, KindAuto); err != nil {
		t.Fatalf("auto retention 3: %v", err)
	}
	list, _ = env.svc.ListBackups(ctx)
	autos = 0
	for _, it := range list {
		if it.Kind == KindAuto {
			autos++
		}
	}
	if autos != 3 {
		t.Fatalf("auto setelah retensi 3 = %d", autos)
	}
}

func TestDeleteBackupRequiresConfirm(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	env.insertProject("p1", "Proyek")
	item, err := env.svc.CreateBackup(ctx, KindManual)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	if err := env.svc.DeleteBackup(ctx, item.File, false); err == nil {
		t.Fatal("DeleteBackup tanpa konfirmasi harus gagal")
	} else {
		requireCode(t, err, apperr.CodeBackupConfirm)
	}
	if _, err := os.Stat(filepath.Join(env.paths.BackupsDir, item.File)); err != nil {
		t.Fatal("file terhapus walau tanpa konfirmasi")
	}
	// Path traversal ditolak.
	if err := env.svc.DeleteBackup(ctx, "../myflow.db", true); err == nil {
		t.Fatal("path traversal harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	if err := env.svc.DeleteBackup(ctx, item.File, true); err != nil {
		t.Fatalf("DeleteBackup: %v", err)
	}
	if _, err := os.Stat(filepath.Join(env.paths.BackupsDir, item.File)); !os.IsNotExist(err) {
		t.Fatal("file backup masih ada setelah dihapus")
	}
	list, _ := env.svc.ListBackups(ctx)
	if len(list) != 0 {
		t.Fatalf("list setelah hapus = %+v", list)
	}
	var n int
	if err := env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE action = 'backup.delete'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit backup.delete = %d, %v", n, err)
	}
}

func TestSettingsValidationAndGet(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	st, err := env.svc.SettingsGet(ctx)
	if err != nil {
		t.Fatalf("SettingsGet: %v", err)
	}
	if !st.AutoEnabled || st.IntervalHours != 24 || st.Retention != 7 || st.Folder != env.paths.BackupsDir {
		t.Fatalf("default settings = %+v", st)
	}
	if _, err := env.svc.SettingsSet(ctx, SettingsInput{AutoEnabled: true, IntervalHours: 0, Retention: 7}); err == nil {
		t.Fatal("interval 0 harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	if _, err := env.svc.SettingsSet(ctx, SettingsInput{AutoEnabled: true, IntervalHours: 12, Retention: 200}); err == nil {
		t.Fatal("retensi 200 harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	got, err := env.svc.SettingsSet(ctx, SettingsInput{AutoEnabled: false, IntervalHours: 6, Retention: 5})
	if err != nil {
		t.Fatalf("SettingsSet: %v", err)
	}
	if got.AutoEnabled || got.IntervalHours != 6 || got.Retention != 5 {
		t.Fatalf("settings tersimpan = %+v", got)
	}
}

func TestSchedulerStartupCleanupAutoBackupAndStop(t *testing.T) {
	env := newEnv(t)
	ctx := context.Background()
	env.insertProject("p1", "Proyek")

	// File temp tidak lengkap dibersihkan saat start.
	tmp := filepath.Join(env.paths.BackupsDir, ".tmp-myflow-20260101-000000.db")
	if err := os.WriteFile(tmp, []byte("setengah"), 0o644); err != nil {
		t.Fatalf("write tmp: %v", err)
	}
	if err := os.WriteFile(env.paths.DBPath+".restore.tmp", []byte("x"), 0o644); err != nil {
		t.Fatalf("write restore tmp: %v", err)
	}
	// Backup auto pertama langsung dibuat saat startup (belum ada auto).
	env.svc.now = time.Now
	env.svc.intervalOverride = 40 * time.Millisecond
	env.svc.Start(ctx)
	defer env.svc.Stop()

	deadline := time.Now().Add(3 * time.Second)
	var first Item
	for time.Now().Before(deadline) {
		list, _ := env.svc.ListBackups(ctx)
		for _, it := range list {
			if it.Kind == KindAuto {
				first = it
				break
			}
		}
		if first.File != "" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if first.File == "" {
		t.Fatal("auto backup startup tidak dibuat")
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatal("file backup temp tidak dibersihkan saat start")
	}
	if _, err := os.Stat(env.paths.DBPath + ".restore.tmp"); !os.IsNotExist(err) {
		t.Fatal("file restore temp tidak dibersihkan saat start")
	}
	// Auto backup berikutnya jatuh tempo setelah interval.
	deadline = time.Now().Add(3 * time.Second)
	count := 0
	for time.Now().Before(deadline) {
		list, _ := env.svc.ListBackups(ctx)
		autos := 0
		for _, it := range list {
			if it.Kind == KindAuto {
				autos++
			}
		}
		if autos >= 2 {
			count = autos
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if count < 2 {
		t.Fatal("scheduler tidak membuat auto backup periodik")
	}
	env.svc.Stop()
	// Setelah Stop, jumlah backup tidak bertambah lagi.
	before := len(mustList(t, env))
	time.Sleep(150 * time.Millisecond)
	after := len(mustList(t, env))
	if after != before {
		t.Fatalf("backup bertambah setelah Stop: %d → %d", before, after)
	}
}

func mustList(t *testing.T, env *testEnv) []Item {
	t.Helper()
	list, err := env.svc.ListBackups(context.Background())
	if err != nil {
		t.Fatalf("ListBackups: %v", err)
	}
	return list
}
