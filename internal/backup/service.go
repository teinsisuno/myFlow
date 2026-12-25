package backup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/secure"
	"myflow/internal/version"
)

// Deps adalah dependensi service backup.
type Deps struct {
	DB     *db.DB
	Paths  config.Paths
	Logger *slog.Logger
	// Auth dipanggil Logout setelah restore berhasil (login ulang).
	Auth SessionResetter
	// AppVersion dikembalikan ke nil (default version.Version).
	AppVersion string
	// Now dapat diganti di test.
	Now func() time.Time
	// Unprotect dapat diganti di test (default secure.Unprotect).
	Unprotect func([]byte) ([]byte, error)
}

// Service mengelola backup, validasi, restore, dan scheduler auto backup.
type Service struct {
	db         *db.DB
	paths      config.Paths
	logger     *slog.Logger
	auth       SessionResetter
	appVersion string
	now        func() time.Time
	unprotect  func([]byte) ([]byte, error)

	// mu menyerialisasi seluruh operasi backup/restore/manifest.
	mu sync.Mutex

	// State scheduler.
	schedMu sync.Mutex
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	wake    chan struct{}
	started bool
	// intervalOverride hanya untuk test scheduler.
	intervalOverride time.Duration
	// swapHook hanya untuk test: dipanggil setelah file backup disalin ke DB
	// aktif di dalam swap; error memicu rollback.
	swapHook func() error
}

// New membuat Service backup.
func New(deps Deps) *Service {
	appVersion := deps.AppVersion
	if appVersion == "" {
		appVersion = version.Version
	}
	nowFn := deps.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	unprotect := deps.Unprotect
	if unprotect == nil {
		unprotect = secure.Unprotect
	}
	return &Service{
		db:         deps.DB,
		paths:      deps.Paths,
		logger:     deps.Logger,
		auth:       deps.Auth,
		appVersion: appVersion,
		now:        nowFn,
		unprotect:  unprotect,
		wake:       make(chan struct{}, 1),
	}
}

func (s *Service) logWarn(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Warn(msg, args...)
	}
}

func backupErrInvalid(message string) *apperr.Error {
	return apperr.New(apperr.CodeBackupInvalid, message)
}

func validKind(kind string) bool {
	return kind == KindManual || kind == KindAuto || kind == KindPreRestore
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func sha256File(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

func sqliteQuotePath(path string) string {
	return "'" + strings.ReplaceAll(filepath.ToSlash(path), "'", "''") + "'"
}

func projectCountDB(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (int, error) {
	var n int
	if err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM projects WHERE deleted_at IS NULL`).Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

func (s *Service) manifestPath() string {
	return filepath.Join(s.paths.BackupsDir, manifestFile)
}

func (s *Service) loadManifestLocked() manifestFileData {
	m := manifestFileData{Version: manifestVersion, Backups: []Item{}}
	raw, err := os.ReadFile(s.manifestPath())
	if err == nil {
		if uerr := json.Unmarshal(raw, &m); uerr != nil {
			s.logWarn("manifest backup rusak; dibangun ulang dari isi folder", "error", uerr.Error())
			m = manifestFileData{Version: manifestVersion, Backups: []Item{}}
		}
	}
	if m.Version == 0 {
		m.Version = manifestVersion
	}

	// Rekonsiliasi dengan file di disk: buang entri tanpa file, tambahkan file
	// backup yang belum tercatat (mis. crash setelah rename sebelum manifest).
	known := make(map[string]bool, len(m.Backups))
	kept := make([]Item, 0, len(m.Backups))
	for _, it := range m.Backups {
		if it.File == "" || !fileExists(filepath.Join(s.paths.BackupsDir, it.File)) {
			continue
		}
		if known[it.File] {
			continue
		}
		known[it.File] = true
		if it.SHA256 == "" {
			sum, size, herr := sha256File(filepath.Join(s.paths.BackupsDir, it.File))
			if herr == nil {
				it.SHA256 = sum
				if it.SizeBytes == 0 {
					it.SizeBytes = size
				}
			}
		}
		kept = append(kept, it)
	}
	entries, derr := os.ReadDir(s.paths.BackupsDir)
	if derr == nil {
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || known[name] || !isBackupFileName(name) {
				continue
			}
			full := filepath.Join(s.paths.BackupsDir, name)
			sum, size, herr := sha256File(full)
			if herr != nil {
				continue
			}
			created := ""
			if info, serr := e.Info(); serr == nil {
				created = info.ModTime().UTC().Format(time.RFC3339)
			}
			kept = append(kept, Item{
				File:      name,
				Kind:      KindManual, // konservatif: tidak pernah dihapus rotasi otomatis
				CreatedAt: created,
				SHA256:    sum,
				SizeBytes: size,
			})
		}
	}
	sort.SliceStable(kept, func(i, j int) bool {
		if kept[i].CreatedAt != kept[j].CreatedAt {
			return kept[i].CreatedAt > kept[j].CreatedAt
		}
		return kept[i].File > kept[j].File
	})
	m.Backups = kept
	return m
}

func isBackupFileName(name string) bool {
	return strings.HasPrefix(name, "myflow-") && strings.HasSuffix(name, ".db")
}

func (s *Service) saveManifestLocked(m manifestFileData) error {
	if err := os.MkdirAll(s.paths.BackupsDir, 0o755); err != nil {
		return apperr.Wrap(apperr.CodeFSIO, "gagal membuat folder backup", err)
	}
	m.Version = manifestVersion
	if m.Backups == nil {
		m.Backups = []Item{}
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "gagal encode manifest", err)
	}
	tmp := filepath.Join(s.paths.BackupsDir, ".tmp-manifest.json")
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return apperr.Wrap(apperr.CodeFSIO, "gagal menulis manifest backup", err)
	}
	if err := os.Rename(tmp, s.manifestPath()); err != nil {
		_ = os.Remove(tmp)
		return apperr.Wrap(apperr.CodeFSIO, "gagal menyimpan manifest backup", err)
	}
	return nil
}

// cleanupTemps menghapus file backup temp yang tidak lengkap (crash recovery).
func (s *Service) cleanupTemps() {
	entries, err := os.ReadDir(s.paths.BackupsDir)
	if err == nil {
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() {
				continue
			}
			if strings.HasPrefix(name, ".tmp-") || strings.HasSuffix(name, ".tmp") {
				_ = os.Remove(filepath.Join(s.paths.BackupsDir, name))
			}
		}
	}
	if s.paths.DBPath != "" {
		_ = os.Remove(s.paths.DBPath + ".restore.tmp")
	}
}

// Start membersihkan file temp dan menjalankan scheduler auto backup
// (pemeriksaan saat startup + periodik selama aplikasi berjalan).
func (s *Service) Start(ctx context.Context) {
	s.schedMu.Lock()
	if s.started {
		s.schedMu.Unlock()
		return
	}
	s.cleanupTemps()
	runCtx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.started = true
	s.wg.Add(1)
	s.schedMu.Unlock()
	go s.loop(runCtx)
}

// Stop menghentikan scheduler dengan rapi dan menunggu goroutine selesai.
func (s *Service) Stop() {
	s.schedMu.Lock()
	if !s.started {
		s.schedMu.Unlock()
		return
	}
	cancel := s.cancel
	s.cancel = nil
	s.started = false
	s.schedMu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.wg.Wait()
}

func (s *Service) notifySettingsChanged() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) loop(ctx context.Context) {
	defer s.wg.Done()
	timer := time.NewTimer(s.nextDelay())
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(s.nextDelay())
		case <-timer.C:
			s.runAuto(ctx)
			timer.Reset(s.nextDelay())
		}
	}
}

func (s *Service) interval() time.Duration {
	if s.intervalOverride > 0 {
		return s.intervalOverride
	}
	settings, err := s.SettingsGet(context.Background())
	if err != nil {
		return DefaultIntervalHours * time.Hour
	}
	return time.Duration(settings.IntervalHours) * time.Hour
}

// nextDelay menghitung waktu sampai backup otomatis berikutnya jatuh tempo.
func (s *Service) nextDelay() time.Duration {
	settings, err := s.SettingsGet(context.Background())
	if err != nil || !settings.AutoEnabled {
		return time.Hour
	}
	iv := s.interval()
	if settings.LastAutoAt == "" {
		return 0
	}
	last, perr := time.Parse(time.RFC3339, settings.LastAutoAt)
	if perr != nil {
		return 0
	}
	delay := last.Add(iv).Sub(s.now())
	if delay < 0 {
		return 0
	}
	return delay
}

func (s *Service) runAuto(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	settings, err := s.SettingsGet(ctx)
	if err != nil || !settings.AutoEnabled {
		return
	}
	iv := s.interval()
	if settings.LastAutoAt != "" {
		if last, perr := time.Parse(time.RFC3339, settings.LastAutoAt); perr == nil {
			if s.now().Sub(last) < iv {
				return
			}
		}
	}
	// Jalankan VACUUM INTO dengan context yang tidak ikut dibatalkan saat
	// shutdown: driver SQLite dapat mengembalikan error lebih awal sementara
	// operasi masih memegang koneksi, sehingga file DB tertahan melewati Close.
	// Stop() menunggu goroutine ini selesai, jadi shutdown tetap graceful.
	workCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if _, err := s.CreateBackup(workCtx, KindAuto); err != nil {
		s.logWarn("auto backup gagal", "error", err.Error())
	}
}

// CreateBackup membuat backup baru (manual|auto|pre_restore) dengan
// VACUUM INTO ke file temp lalu rename atomik ke
// backups\myflow-YYYYMMDD-HHMMSS.db dan memperbarui manifest.json.
func (s *Service) CreateBackup(ctx context.Context, kind string) (Item, error) {
	kind = strings.TrimSpace(kind)
	if !validKind(kind) {
		return Item{}, apperr.New(apperr.CodeValInvalid, "Jenis backup tidak valid.").WithDetail("field", "kind")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.createLocked(ctx, kind)
}

func (s *Service) createLocked(ctx context.Context, kind string) (Item, error) {
	if err := os.MkdirAll(s.paths.BackupsDir, 0o755); err != nil {
		return Item{}, apperr.Wrap(apperr.CodeFSIO, "gagal membuat folder backup", err)
	}
	now := s.now().UTC()
	stamp := now.Format("20060102-150405")
	name := "myflow-" + stamp + ".db"
	for i := 2; fileExists(filepath.Join(s.paths.BackupsDir, name)); i++ {
		name = fmt.Sprintf("myflow-%s-%d.db", stamp, i)
	}
	finalPath := filepath.Join(s.paths.BackupsDir, name)
	tmpPath := filepath.Join(s.paths.BackupsDir, ".tmp-"+name)
	_ = os.Remove(tmpPath)

	// VACUUM INTO menghasilkan salinan konsisten DB yang sedang terbuka (WAL).
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO `+sqliteQuotePath(tmpPath)); err != nil {
		_ = os.Remove(tmpPath)
		return Item{}, db.MapError(err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if !fileExists(tmpPath) {
		return Item{}, apperr.New(apperr.CodeFSIO, "backup temp tidak terbentuk")
	}
	sum, size, err := sha256File(tmpPath)
	if err != nil {
		return Item{}, apperr.Wrap(apperr.CodeFSIO, "gagal menghitung checksum backup", err)
	}
	// Manifest dibaca sebelum file final ada di disk agar rekonsiliasi folder
	// tidak menganggap file baru ini sebagai backup tanpa catatan.
	m := s.loadManifestLocked()
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return Item{}, apperr.Wrap(apperr.CodeFSIO, "gagal menyimpan file backup", err)
	}
	cleanup = false

	schemaVersion, _ := s.db.SchemaVersion(ctx)
	projCount, _ := projectCountDB(ctx, s.db)
	item := Item{
		File:          name,
		Kind:          kind,
		CreatedAt:     now.Format(time.RFC3339),
		AppVersion:    s.appVersion,
		SchemaVersion: schemaVersion,
		SHA256:        sum,
		SizeBytes:     size,
		ProjectCount:  projCount,
	}
	m.Backups = append(m.Backups, item)
	sort.SliceStable(m.Backups, func(i, j int) bool {
		if m.Backups[i].CreatedAt != m.Backups[j].CreatedAt {
			return m.Backups[i].CreatedAt > m.Backups[j].CreatedAt
		}
		return m.Backups[i].File > m.Backups[j].File
	})
	if kind == KindAuto {
		m.Backups = s.rotateLocked(m.Backups)
	}
	if err := s.saveManifestLocked(m); err != nil {
		return Item{}, err
	}
	if err := audit.Log(ctx, s.db, audit.Entry{
		Action:     "backup.create",
		EntityType: "backup",
		EntityID:   name,
		Details: map[string]any{
			"kind":           kind,
			"file":           name,
			"size_bytes":     size,
			"sha256":         sum,
			"project_count":  projCount,
			"schema_version": schemaVersion,
		},
	}); err != nil {
		s.logWarn("gagal menulis audit backup.create", "error", err.Error())
	}
	return item, nil
}

// rotateLocked menjaga hanya `retention` backup auto terbaru; backup manual
// dan pre_restore tidak pernah dihapus otomatis.
func (s *Service) rotateLocked(items []Item) []Item {
	retention, err := s.readRetention(context.Background())
	if err != nil || retention < MinRetention {
		retention = DefaultRetention
	}
	autosSeen := 0
	out := make([]Item, 0, len(items))
	for _, it := range items { // sudah urut terbaru lebih dulu
		if it.Kind == KindAuto {
			autosSeen++
			if autosSeen > retention {
				_ = os.Remove(filepath.Join(s.paths.BackupsDir, it.File))
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

// ListBackups mengembalikan daftar backup terbaru lebih dulu (dari manifest,
// direkonsiliasi dengan file di disk).
func (s *Service) ListBackups(ctx context.Context) ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.loadManifestLocked()
	if m.Backups == nil {
		return []Item{}, nil
	}
	return m.Backups, nil
}

// DeleteBackup menghapus satu file backup (wajib confirm=true). Backup manual
// tidak dibatasi; pengguna yang memutuskan menghapus.
func (s *Service) DeleteBackup(ctx context.Context, fileName string, confirm bool) error {
	if !confirm {
		return apperr.New(apperr.CodeBackupConfirm, "Penghapusan backup memerlukan konfirmasi.")
	}
	fileName = strings.TrimSpace(fileName)
	if fileName == "" || filepath.Base(fileName) != fileName || !isBackupFileName(fileName) {
		return apperr.New(apperr.CodeValInvalid, "Nama file backup tidak valid.").WithDetail("field", "file")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.loadManifestLocked()
	idx := -1
	for i, it := range m.Backups {
		if it.File == fileName {
			idx = i
			break
		}
	}
	if idx < 0 {
		return apperr.New(apperr.CodeBackupNotFound, "Backup tidak ditemukan.")
	}
	item := m.Backups[idx]
	full := filepath.Join(s.paths.BackupsDir, fileName)
	if err := os.Remove(full); err != nil && !errors.Is(err, os.ErrNotExist) {
		return apperr.Wrap(apperr.CodeFSIO, "gagal menghapus file backup", err)
	}
	m.Backups = append(m.Backups[:idx], m.Backups[idx+1:]...)
	if err := s.saveManifestLocked(m); err != nil {
		return err
	}
	if err := audit.Log(ctx, s.db, audit.Entry{
		Action:     "backup.delete",
		EntityType: "backup",
		EntityID:   fileName,
		Details:    map[string]any{"file": fileName, "kind": item.Kind},
	}); err != nil {
		s.logWarn("gagal menulis audit backup.delete", "error", err.Error())
	}
	return nil
}

// ValidateBackup memeriksa file backup tanpa mengubah apa pun: buka read-only,
// integrity_check = ok, schema_migrations <= versi aplikasi, ringkasan proyek.
func (s *Service) ValidateBackup(ctx context.Context, path string) (Validation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.validateLocked(ctx, path)
}

func readOnlyIntegrity(ctx context.Context, conn *sql.DB) error {
	rows, err := conn.QueryContext(ctx, `PRAGMA integrity_check`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var results []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return err
		}
		results = append(results, line)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(results) == 0 {
		return errors.New("integrity_check tanpa hasil")
	}
	if len(results) == 1 && results[0] == "ok" {
		return nil
	}
	return fmt.Errorf("integrity_check: %s", strings.Join(results, "; "))
}

func (s *Service) validateLocked(ctx context.Context, path string) (Validation, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return Validation{}, apperr.New(apperr.CodeValInvalid, "Path backup wajib diisi.").WithDetail("field", "path")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return Validation{}, apperr.New(apperr.CodeFSInvalidPath, "Path backup tidak valid.").WithDetail("field", "path")
	}
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() {
		return Validation{}, backupErrInvalid("File backup tidak ditemukan atau bukan file.")
	}
	if info.Size() == 0 {
		return Validation{}, backupErrInvalid("File backup kosong atau rusak.")
	}

	conn, err := db.OpenReadOnly(abs)
	if err != nil {
		return Validation{}, backupErrInvalid("File bukan database MyFlow yang valid atau rusak.")
	}
	defer conn.Close()

	if err := conn.PingContext(ctx); err != nil {
		return Validation{}, backupErrInvalid("File backup rusak dan tidak dapat dibuka.")
	}
	if err := readOnlyIntegrity(ctx, conn); err != nil {
		return Validation{}, backupErrInvalid("integrity_check gagal: file backup rusak.").WithDetail("reason", err.Error())
	}
	var version int
	if err := conn.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&version); err != nil {
		return Validation{}, backupErrInvalid("File bukan backup database MyFlow (schema_migrations tidak ditemukan).")
	}
	if version <= 0 {
		return Validation{}, backupErrInvalid("File backup tidak memiliki versi schema.")
	}
	latest, err := db.LatestSchemaVersion()
	if err != nil {
		return Validation{}, apperr.Wrap(apperr.CodeAppInternal, "gagal membaca versi schema aplikasi", err)
	}
	if version > latest {
		return Validation{}, apperr.Newf(apperr.CodeBackupVersion,
			"Versi schema backup (%d) lebih baru dari aplikasi (%d); perbarui aplikasi terlebih dahulu.", version, latest).
			WithDetail("backup_schema_version", version).WithDetail("latest_schema_version", latest)
	}
	projCount, err := projectCountDB(ctx, conn)
	if err != nil {
		return Validation{}, backupErrInvalid("File backup tidak memiliki tabel projects yang valid.")
	}
	if err := conn.Close(); err != nil {
		return Validation{}, apperr.Wrap(apperr.CodeFSIO, "gagal menutup file backup", err)
	}

	sum, size, err := sha256File(abs)
	if err != nil {
		return Validation{}, apperr.Wrap(apperr.CodeFSIO, "gagal membaca file backup", err)
	}

	v := Validation{
		Path:                abs,
		File:                filepath.Base(abs),
		AppVersion:          "",
		SchemaVersion:       version,
		LatestSchemaVersion: latest,
		ProjectCount:        projCount,
		SizeBytes:           size,
		SHA256:              sum,
		CreatedAt:           info.ModTime().UTC().Format(time.RFC3339),
		IntegrityOK:         true,
	}

	// Cocokkan dengan manifest bila file berada di folder backup resmi.
	if strings.EqualFold(filepath.Clean(filepath.Dir(abs)), filepath.Clean(s.paths.BackupsDir)) {
		m := s.loadManifestLocked()
		for _, it := range m.Backups {
			if it.File == filepath.Base(abs) {
				v.ManifestMatched = true
				v.Kind = it.Kind
				v.AppVersion = it.AppVersion
				if it.CreatedAt != "" {
					v.CreatedAt = it.CreatedAt
				}
				if it.SHA256 != "" && it.SHA256 != sum {
					return Validation{}, backupErrInvalid("Checksum file backup tidak cocok dengan manifest; file mungkin korup atau berubah.").
						WithDetail("expected_sha256", it.SHA256).WithDetail("actual_sha256", sum)
				}
				break
			}
		}
	}
	return v, nil
}

func removeSQLiteSidecars(dbPath string) {
	_ = os.Remove(dbPath + "-wal")
	_ = os.Remove(dbPath + "-shm")
}

// copyFileAtomic menyalin src ke dst melalui file temp di folder yang sama,
// fsync, lalu rename (retry singkat untuk kunci file Windows).
func copyFileAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".restore.tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	var renameErr error
	for i := 0; i < 80; i++ {
		renameErr = os.Rename(tmp, dst)
		if renameErr == nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	_ = os.Remove(tmp)
	return renameErr
}

// RestoreBackup memulihkan database dari file backup: validasi wajib sukses →
// backup pre_restore DB aktif → tutup koneksi → ganti file DB (+ hapus
// -wal/-shm lama) → buka + Migrate + integrity_check → audit log; bila langkah
// mana pun gagal, DB aktif dipulihkan dari backup pre_restore.
func (s *Service) RestoreBackup(ctx context.Context, path, confirm string) (RestoreResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	v, err := s.validateLocked(ctx, path)
	if err != nil {
		return RestoreResult{}, err
	}
	if strings.TrimSpace(confirm) != strconv.Itoa(v.ProjectCount) {
		return RestoreResult{}, apperr.Newf(apperr.CodeBackupConfirm,
			"Konfirmasi tidak cocok. Ketik jumlah proyek pada backup (%d) untuk melanjutkan.", v.ProjectCount).
			WithDetail("field", "confirm")
	}
	activeAbs, _ := filepath.Abs(s.paths.DBPath)
	backupAbs, _ := filepath.Abs(v.Path)
	if strings.EqualFold(filepath.Clean(activeAbs), filepath.Clean(backupAbs)) {
		return RestoreResult{}, apperr.New(apperr.CodeValInvalid, "File yang dipilih adalah database aktif, bukan file backup.")
	}
	var running int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM ai_tasks WHERE status IN ('running', 'waiting_approval')`).Scan(&running); err != nil {
		return RestoreResult{}, db.MapError(err)
	}
	if running > 0 {
		return RestoreResult{}, apperr.New(apperr.CodeBackupRestore,
			"Ada task AI yang sedang berjalan. Batalkan atau tunggu task selesai sebelum restore.")
	}

	// 1) Backup DB aktif ke pre_restore (wajib berhasil sebelum file disentuh).
	pre, err := s.createLocked(ctx, KindPreRestore)
	if err != nil {
		return RestoreResult{}, apperr.Wrap(apperr.CodeBackupRestore, "Gagal membuat backup pengaman sebelum restore; database aktif tidak diubah.", err)
	}
	prePath := filepath.Join(s.paths.BackupsDir, pre.File)

	// 2) Ganti file DB di bawah kunci eksklusif db.DB.
	swap := func() error {
		removeSQLiteSidecars(s.paths.DBPath)
		if err := copyFileAtomic(backupAbs, s.paths.DBPath); err != nil {
			return err
		}
		if s.swapHook != nil {
			return s.swapHook()
		}
		return nil
	}
	rollback := func() error {
		removeSQLiteSidecars(s.paths.DBPath)
		return copyFileAtomic(prePath, s.paths.DBPath)
	}
	if err := s.db.ReplaceFile(ctx, swap, rollback); err != nil {
		wrapped := apperr.Wrap(apperr.CodeBackupRestore, "Restore gagal; database aktif dipulihkan dari backup pre_restore.", err)
		_ = audit.Log(ctx, s.db, audit.Entry{
			Action:     "backup.restore.failed",
			EntityType: "backup",
			EntityID:   v.File,
			Details:    map[string]any{"reason": apperr.From(err).Message, "pre_restore": pre.File},
		})
		return RestoreResult{}, wrapped
	}

	// 3) Validasi ulang kunci API provider (DPAPI terikat user/mesin).
	invalidKeys, kerr := s.invalidateProviderKeys(ctx)
	if kerr != nil {
		s.logWarn("gagal memeriksa kunci provider setelah restore", "error", kerr.Error())
	}
	projCount, _ := projectCountDB(ctx, s.db)
	schemaVer, _ := s.db.SchemaVersion(ctx)

	// 4) Audit di database hasil restore.
	if aerr := audit.Log(ctx, s.db, audit.Entry{
		Action:     "backup.restore",
		EntityType: "backup",
		EntityID:   v.File,
		Details: map[string]any{
			"file":                   v.File,
			"pre_restore":            pre.File,
			"schema_version":         schemaVer,
			"project_count":          projCount,
			"invalid_provider_keys":  len(invalidKeys),
			"logs_after_backup_gone": true,
		},
	}); aerr != nil {
		s.logWarn("gagal menulis audit backup.restore", "error", aerr.Error())
	}

	// 5) Wajib login ulang: session.bin tidak ikut backup.
	if s.auth != nil {
		if lerr := s.auth.Logout(ctx); lerr != nil {
			s.logWarn("gagal mengakhiri sesi setelah restore", "error", lerr.Error())
		}
	}

	v.Path = ""
	return RestoreResult{
		RestoredFrom:        v.File,
		PreRestoreBackup:    pre,
		Validation:          v,
		ProjectCount:        projCount,
		SchemaVersion:       schemaVer,
		ProvidersKeyInvalid: invalidKeys,
		ReloginRequired:     true,
	}, nil
}

// invalidateProviderKeys menandai provider yang kunci API-nya tidak dapat
// didekripsi (DPAPI user/mesin berbeda) menjadi has_key=0 agar pengguna
// diminta mengisi ulang kunci.
func (s *Service) invalidateProviderKeys(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, COALESCE(has_key, 0), api_key_enc FROM ai_providers`)
	if err != nil {
		return nil, err
	}
	type prov struct {
		id     string
		name   string
		hasKey int
		enc    []byte
	}
	var list []prov
	for rows.Next() {
		var p prov
		if err := rows.Scan(&p.id, &p.name, &p.hasKey, &p.enc); err != nil {
			_ = rows.Close()
			return nil, err
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, err
	}
	_ = rows.Close()

	invalid := []string{}
	now := db.NowUTC()
	for _, p := range list {
		if p.hasKey == 0 && len(p.enc) == 0 {
			continue
		}
		if len(p.enc) > 0 {
			if _, uerr := s.unprotect(p.enc); uerr == nil {
				continue
			}
		}
		if _, err := s.db.ExecContext(ctx, `
			UPDATE ai_providers
			SET has_key = 0, api_key_enc = NULL, health_json = '{}', last_tested_at = NULL, updated_at = ?
			WHERE id = ?`, now, p.id); err != nil {
			return invalid, err
		}
		label := p.name
		if label == "" {
			label = p.id
		}
		invalid = append(invalid, label)
	}
	return invalid, nil
}

func (s *Service) getAppSetting(ctx context.Context, key string) (string, error) {
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", db.MapError(err)
	}
	var value string
	if uerr := json.Unmarshal([]byte(raw), &value); uerr != nil {
		return "", nil
	}
	return value, nil
}

func (s *Service) readSettings(ctx context.Context) (Settings, error) {
	settings := Settings{
		AutoEnabled:   true,
		IntervalHours: DefaultIntervalHours,
		Retention:     DefaultRetention,
		Folder:        s.paths.BackupsDir,
	}
	if raw, err := s.getAppSetting(ctx, settingAutoEnabled); err == nil && raw != "" {
		settings.AutoEnabled = raw == "1" || strings.EqualFold(raw, "true")
	}
	if raw, err := s.getAppSetting(ctx, settingIntervalHours); err == nil && raw != "" {
		if n, perr := strconv.Atoi(raw); perr == nil {
			settings.IntervalHours = n
		}
	}
	if raw, err := s.getAppSetting(ctx, settingRetention); err == nil && raw != "" {
		if n, perr := strconv.Atoi(raw); perr == nil {
			settings.Retention = n
		}
	}
	if settings.IntervalHours < MinIntervalHours {
		settings.IntervalHours = DefaultIntervalHours
	}
	if settings.Retention < MinRetention {
		settings.Retention = DefaultRetention
	}
	return settings, nil
}

func (s *Service) readRetention(ctx context.Context) (int, error) {
	st, err := s.readSettings(ctx)
	if err != nil {
		return DefaultRetention, err
	}
	return st.Retention, nil
}

// SettingsGet mengembalikan pengaturan backup (auto on/off, jadwal, retensi).
func (s *Service) SettingsGet(ctx context.Context) (Settings, error) {
	st, err := s.readSettings(ctx)
	if err != nil {
		return Settings{}, err
	}
	s.mu.Lock()
	m := s.loadManifestLocked()
	s.mu.Unlock()
	for _, it := range m.Backups { // terbaru lebih dulu
		if it.Kind == KindAuto {
			st.LastAutoAt = it.CreatedAt
			break
		}
	}
	return st, nil
}

// SettingsSet menyimpan pengaturan backup dan menjadwalkan ulang scheduler.
func (s *Service) SettingsSet(ctx context.Context, input SettingsInput) (Settings, error) {
	if input.IntervalHours < MinIntervalHours || input.IntervalHours > MaxIntervalHours {
		return Settings{}, apperr.Newf(apperr.CodeValInvalid,
			"Interval backup harus antara %d dan %d jam.", MinIntervalHours, MaxIntervalHours).
			WithDetail("field", "intervalHours")
	}
	if input.Retention < MinRetention || input.Retention > MaxRetention {
		return Settings{}, apperr.Newf(apperr.CodeValInvalid,
			"Retensi backup harus antara %d dan %d.", MinRetention, MaxRetention).
			WithDetail("field", "retention")
	}
	autoVal := "0"
	if input.AutoEnabled {
		autoVal = "1"
	}
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		now := db.NowUTC()
		upsert := func(key, value string) error {
			encoded, jerr := json.Marshal(value)
			if jerr != nil {
				return jerr
			}
			_, eerr := tx.ExecContext(ctx, `
				INSERT INTO app_settings(key, value_json, updated_at) VALUES (?, ?, ?)
				ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
				key, string(encoded), now)
			return eerr
		}
		if e := upsert(settingAutoEnabled, autoVal); e != nil {
			return e
		}
		if e := upsert(settingIntervalHours, strconv.Itoa(input.IntervalHours)); e != nil {
			return e
		}
		if e := upsert(settingRetention, strconv.Itoa(input.Retention)); e != nil {
			return e
		}
		return audit.Log(ctx, tx, audit.Entry{
			Action:     "backup.settings.update",
			EntityType: "backup_settings",
			Details: map[string]any{
				"auto_enabled":   input.AutoEnabled,
				"interval_hours": input.IntervalHours,
				"retention":      input.Retention,
			},
		})
	})
	if err != nil {
		return Settings{}, db.MapError(err)
	}
	s.notifySettingsChanged()
	return s.SettingsGet(ctx)
}
