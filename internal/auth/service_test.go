package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
	"myflow/internal/logging"
	"myflow/internal/secure"
)

// fakeClock memungkinkan test mengendalikan waktu.
type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

type mapSettings map[string]string

func (m mapSettings) GetSetting(_ context.Context, key string) (string, error) {
	return m[key], nil
}

type testEnv struct {
	svc     *Service
	db      *db.DB
	clock   *fakeClock
	file    string
	logFile string
	closer  io.Closer
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	d := dbtest.OpenTemp(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "config", "session.bin")
	logFile := filepath.Join(dir, "logs", "myflow.log")
	logger, closer, err := logging.New(logging.Options{FilePath: logFile, Level: slog.LevelDebug})
	if err != nil {
		t.Fatalf("logging.New: %v", err)
	}
	t.Cleanup(func() { _ = closer.Close() })

	clock := newFakeClock()
	svc := New(d, Options{SessionFile: file, Clock: clock, Logger: logger})
	return &testEnv{svc: svc, db: d, clock: clock, file: file, logFile: logFile, closer: closer}
}

func (e *testEnv) restart(t *testing.T, settings SettingsProvider) *Service {
	t.Helper()
	svc := New(e.db, Options{SessionFile: e.file, Clock: e.clock, Settings: settings})
	if err := svc.RestoreSession(context.Background()); err != nil {
		t.Fatalf("RestoreSession: %v", err)
	}
	return svc
}

func appErrCode(t *testing.T, err error) string {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("error bukan *apperr.Error: %v", err)
	}
	return ae.Code
}

func appErr(t *testing.T, err error) *apperr.Error {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("error bukan *apperr.Error: %v", err)
	}
	return ae
}

func TestStatusNeedsSetupOnFreshDB(t *testing.T) {
	env := newTestEnv(t)
	res, err := env.svc.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !res.NeedsSetup {
		t.Error("NeedsSetup harus true pada DB kosong")
	}
	if res.Authenticated {
		t.Error("Authenticated harus false")
	}
}

func TestSetupValidation(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()

	cases := []struct {
		name, username, password string
	}{
		{"username terlalu pendek", "ab", "rahasia-kuat-123"},
		{"username terlalu panjang", strings.Repeat("a", 33), "rahasia-kuat-123"},
		{"username spasi", "bad name", "rahasia-kuat-123"},
		{"username simbol", "bad@name", "rahasia-kuat-123"},
		{"password terlalu pendek", "tengku", "1234567"},
	}
	for _, tc := range cases {
		_, err := env.svc.Setup(ctx, tc.username, tc.password)
		if err == nil {
			t.Errorf("%s: Setup harus ditolak", tc.name)
			continue
		}
		if code := appErrCode(t, err); code != apperr.CodeValInvalid {
			t.Errorf("%s: code = %q, want %q", tc.name, code, apperr.CodeValInvalid)
		}
	}

	// Tidak ada user yang boleh tersimpan dari percobaan gagal.
	if n := countUsers(t, env.db); n != 0 {
		t.Fatalf("user tersimpan = %d, want 0", n)
	}
}

func countUsers(t *testing.T, d *db.DB) int {
	t.Helper()
	var n int
	if err := d.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
		t.Fatalf("count users: %v", err)
	}
	return n
}

func TestSetupCreatesUserSessionAndHashes(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	const password = "RahasiaSekali123!"

	res, err := env.svc.Setup(ctx, "  tengku  ", password)
	if err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if res.NeedsSetup || !res.Authenticated || res.Username != "tengku" {
		t.Fatalf("StatusResult tidak sesuai: %+v", res)
	}

	// Password tersimpan sebagai hash argon2id, bukan plaintext.
	var hash string
	if err := env.db.QueryRowContext(ctx, `SELECT password_hash FROM users WHERE username = 'tengku'`).Scan(&hash); err != nil {
		t.Fatalf("query user: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=4$") || strings.Contains(hash, password) {
		t.Errorf("password_hash tidak aman: %q", hash)
	}
	if ok, err := VerifyPassword(hash, password); err != nil || !ok {
		t.Errorf("hash tidak memverifikasi password: %v, %v", ok, err)
	}

	// Token sesi: DB hanya menyimpan SHA-256; file sesi DPAPI tidak memuat token.
	env.svc.mu.Lock()
	token := env.svc.active.token
	env.svc.mu.Unlock()
	if len(token) < 64 {
		t.Fatalf("token terlalu pendek: %d karakter", len(token))
	}
	var tokenHash string
	if err := env.db.QueryRowContext(ctx, `SELECT token_hash FROM user_sessions`).Scan(&tokenHash); err != nil {
		t.Fatalf("query session: %v", err)
	}
	sum := sha256.Sum256([]byte(token))
	if tokenHash != hex.EncodeToString(sum[:]) {
		t.Error("token_hash di DB harus SHA-256 dari token aktif")
	}
	if tokenHash == token {
		t.Error("token plaintext tidak boleh tersimpan di DB")
	}

	fileBytes, err := os.ReadFile(env.file)
	if err != nil {
		t.Fatalf("file sesi tidak ada: %v", err)
	}
	if strings.Contains(string(fileBytes), token) {
		t.Error("file sesi tidak boleh memuat token plaintext")
	}
	if _, err := secure.Unprotect(fileBytes); err != nil {
		t.Errorf("file sesi harus terenkripsi DPAPI: %v", err)
	}

	// Audit log mencatat setup.
	var auditCount int
	if err := env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE action = 'auth.setup' AND actor = 'tengku'`).Scan(&auditCount); err != nil {
		t.Fatalf("query audit: %v", err)
	}
	if auditCount != 1 {
		t.Errorf("audit auth.setup = %d, want 1", auditCount)
	}

	status, err := env.svc.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.NeedsSetup || !status.Authenticated || status.Username != "tengku" {
		t.Errorf("Status setelah setup: %+v", status)
	}
}

func TestSetupTwiceRejected(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	if _, err := env.svc.Setup(ctx, "tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("Setup pertama: %v", err)
	}
	_, err := env.svc.Setup(ctx, "lainnya", "rahasia-kuat-123")
	if err == nil || appErrCode(t, err) != apperr.CodeAuthAlreadySetup {
		t.Fatalf("Setup kedua = %v, want %q", err, apperr.CodeAuthAlreadySetup)
	}
}

func TestRequireAuthWithoutSession(t *testing.T) {
	env := newTestEnv(t)
	err := env.svc.RequireAuth(context.Background())
	if err == nil || appErrCode(t, err) != apperr.CodeAuthUnauthorized {
		t.Fatalf("RequireAuth = %v, want %q", err, apperr.CodeAuthUnauthorized)
	}
}

func TestLoginWrongCredentialsUniformError(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	if _, err := env.svc.Setup(ctx, "tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if err := env.svc.Logout(ctx); err != nil {
		t.Fatalf("Logout: %v", err)
	}

	_, errWrongPass := env.svc.Login(ctx, "tengku", "password-salah")
	_, errUnknownUser := env.svc.Login(ctx, "tidak-ada", "password-salah")

	for name, err := range map[string]error{"password salah": errWrongPass, "user tidak ada": errUnknownUser} {
		if err == nil {
			t.Fatalf("%s: Login harus gagal", name)
		}
		ae := appErr(t, err)
		if ae.Code != apperr.CodeAuthUnauthorized {
			t.Errorf("%s: code = %q, want %q", name, ae.Code, apperr.CodeAuthUnauthorized)
		}
		if ae.Message != "Username atau password salah" {
			t.Errorf("%s: pesan tidak seragam: %q", name, ae.Message)
		}
	}

	var failedAudits int
	if err := env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE action = 'auth.login_failed'`).Scan(&failedAudits); err != nil {
		t.Fatalf("query audit: %v", err)
	}
	if failedAudits != 2 {
		t.Errorf("audit login_failed = %d, want 2", failedAudits)
	}
}

func TestLoginSuccessAndLogout(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	if _, err := env.svc.Setup(ctx, "tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if err := env.svc.Logout(ctx); err != nil {
		t.Fatalf("Logout: %v", err)
	}

	status, err := env.svc.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.NeedsSetup || status.Authenticated {
		t.Fatalf("Status setelah logout: %+v", status)
	}
	if _, err := os.Stat(env.file); !os.IsNotExist(err) {
		t.Errorf("file sesi harus dihapus saat logout (err=%v)", err)
	}
	var revoked int
	if err := env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_sessions WHERE revoked_at IS NOT NULL`).Scan(&revoked); err != nil {
		t.Fatalf("query sessions: %v", err)
	}
	if revoked != 1 {
		t.Errorf("sesi revoked = %d, want 1", revoked)
	}

	if err := env.svc.RequireAuth(ctx); err == nil {
		t.Fatal("RequireAuth harus gagal setelah logout")
	}

	res, err := env.svc.Login(ctx, "tengku", "rahasia-kuat-123")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if !res.Authenticated || res.Username != "tengku" {
		t.Errorf("hasil login: %+v", res)
	}
	if err := env.svc.RequireAuth(ctx); err != nil {
		t.Errorf("RequireAuth setelah login: %v", err)
	}
	if _, err := os.Stat(env.file); err != nil {
		t.Errorf("file sesi harus dibuat lagi setelah login: %v", err)
	}
}

func TestRateLimitLockAfterFiveFailures(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	if _, err := env.svc.Setup(ctx, "tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if err := env.svc.Logout(ctx); err != nil {
		t.Fatalf("Logout: %v", err)
	}

	for i := 0; i < 5; i++ {
		if _, err := env.svc.Login(ctx, "tengku", "tebakan-salah"); err == nil {
			t.Fatalf("percobaan gagal #%d seharusnya error", i+1)
		}
	}

	// Percobaan ke-6 (walau password benar) harus terkunci 60 detik.
	_, err := env.svc.Login(ctx, "tengku", "rahasia-kuat-123")
	if err == nil || appErrCode(t, err) != apperr.CodeAuthRateLimited {
		t.Fatalf("percobaan ke-6 = %v, want %q", err, apperr.CodeAuthRateLimited)
	}
	ae := appErr(t, err)
	retry, _ := ae.Details["retry_after_seconds"].(int)
	if retry < 1 || retry > 60 {
		t.Errorf("retry_after_seconds = %v, want 1..60", ae.Details["retry_after_seconds"])
	}

	env.clock.Advance(30 * time.Second)
	_, err = env.svc.Login(ctx, "tengku", "rahasia-kuat-123")
	if err == nil || appErrCode(t, err) != apperr.CodeAuthRateLimited {
		t.Fatalf("setelah 30 dtk masih harus terkunci: %v", err)
	}
	if retry := appErr(t, err).Details["retry_after_seconds"].(int); retry > 30 {
		t.Errorf("retry_after_seconds setelah 30 dtk = %d, want <= 30", retry)
	}

	env.clock.Advance(31 * time.Second) // total 61 dtk
	res, err := env.svc.Login(ctx, "tengku", "rahasia-kuat-123")
	if err != nil {
		t.Fatalf("setelah kunci berakhir login harus sukses: %v", err)
	}
	if !res.Authenticated {
		t.Error("Authenticated harus true")
	}

	// Login sukses mereset hitungan kegagalan.
	var failures int
	if err := env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM rate_limit_events WHERE username = 'tengku' AND event_type = 'login_failed'`).Scan(&failures); err != nil {
		t.Fatalf("query rate limit: %v", err)
	}
	if failures != 0 {
		t.Errorf("login_failed setelah login sukses = %d, want 0", failures)
	}
}

func TestTenFailuresLockFifteenMinutes(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	if _, err := env.svc.Setup(ctx, "tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if err := env.svc.Logout(ctx); err != nil {
		t.Fatalf("Logout: %v", err)
	}

	// Setelah 5 kegagalan pertama, tiap percobaan berikut hanya bisa dilakukan
	// setelah kunci 60 detik berakhir; satu kegagalan baru langsung mengunci 60
	// detik lagi hingga total 10 kegagalan dalam jendela 15 menit.
	for i := 0; i < 5; i++ {
		_, err := env.svc.Login(ctx, "tengku", "salah")
		if err == nil || appErrCode(t, err) != apperr.CodeAuthUnauthorized {
			t.Fatalf("kegagalan pertama #%d = %v, want %q", i+1, err, apperr.CodeAuthUnauthorized)
		}
	}
	for i := 0; i < 5; i++ {
		env.clock.Advance(61 * time.Second)
		_, err := env.svc.Login(ctx, "tengku", "salah")
		if err == nil || appErrCode(t, err) != apperr.CodeAuthUnauthorized {
			t.Fatalf("kegagalan lanjutan #%d = %v, want %q", i+1, err, apperr.CodeAuthUnauthorized)
		}
	}

	_, err := env.svc.Login(ctx, "tengku", "rahasia-kuat-123")
	if err == nil || appErrCode(t, err) != apperr.CodeAuthRateLimited {
		t.Fatalf("setelah 10 kegagalan harus terkunci: %v", err)
	}
	retry := appErr(t, err).Details["retry_after_seconds"].(int)
	if retry < 800 || retry > 900 {
		t.Errorf("retry_after_seconds = %d, want ~900 (15 menit)", retry)
	}

	env.clock.Advance(901 * time.Second)
	if _, err := env.svc.Login(ctx, "tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("setelah kunci 15 menit berakhir harus bisa login: %v", err)
	}
}

func TestIdleExpiryRevokesSession(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	if _, err := env.svc.Setup(ctx, "tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("Setup: %v", err)
	}

	env.clock.Advance(8*time.Hour + time.Minute)
	if err := env.svc.RequireAuth(ctx); err == nil || appErrCode(t, err) != apperr.CodeAuthUnauthorized {
		t.Fatalf("RequireAuth setelah idle 8j1m = %v, want %q", err, apperr.CodeAuthUnauthorized)
	}
	status, err := env.svc.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Authenticated {
		t.Error("Status harus tidak terautentikasi setelah idle expiry")
	}
	if _, err := os.Stat(env.file); !os.IsNotExist(err) {
		t.Errorf("file sesi harus dihapus setelah idle expiry (err=%v)", err)
	}
	var revoked int
	if err := env.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_sessions WHERE revoked_at IS NOT NULL`).Scan(&revoked); err != nil {
		t.Fatalf("query sessions: %v", err)
	}
	if revoked != 1 {
		t.Errorf("sesi revoked = %d, want 1", revoked)
	}
}

func TestSlidingIdleKeepsSessionAliveUntilAbsoluteExpiry(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	if _, err := env.svc.Setup(ctx, "tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("Setup: %v", err)
	}

	// Aktivitas tiap 7 jam (< idle 8 jam) menjaga sesi tetap hidup.
	// 23 × 7 jam = 161 jam.
	for i := 0; i < 23; i++ {
		env.clock.Advance(7 * time.Hour)
		if err := env.svc.RequireAuth(ctx); err != nil {
			t.Fatalf("RequireAuth pada pemeriksaan ke-%d: %v", i+1, err)
		}
	}
	// Lewati batas absolut 7 hari = 168 jam (161 + 7 jam 1 menit).
	env.clock.Advance(7*time.Hour + time.Minute)
	if err := env.svc.RequireAuth(ctx); err == nil || appErrCode(t, err) != apperr.CodeAuthUnauthorized {
		t.Fatalf("RequireAuth melewati batas absolut = %v, want %q", err, apperr.CodeAuthUnauthorized)
	}
}

func TestConfigureReadsTTLFromSettings(t *testing.T) {
	d := dbtest.OpenTemp(t)
	dir := t.TempDir()
	clock := newFakeClock()
	settings := mapSettings{"auth.idle_minutes": "1", "auth.absolute_days": "1"}
	svc := New(d, Options{SessionFile: filepath.Join(dir, "session.bin"), Clock: clock, Settings: settings})
	if err := svc.Configure(context.Background()); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if svc.IdleTTL() != time.Minute || svc.AbsoluteTTL() != 24*time.Hour {
		t.Fatalf("TTL = %v / %v, want 1m / 24h", svc.IdleTTL(), svc.AbsoluteTTL())
	}

	ctx := context.Background()
	if _, err := svc.Setup(ctx, "tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	clock.Advance(61 * time.Second)
	if err := svc.RequireAuth(ctx); err == nil {
		t.Fatal("sesi dengan idle 1 menit harus kedaluwarsa setelah 61 detik")
	}
}

func TestConfigureIgnoresInvalidSettings(t *testing.T) {
	d := dbtest.OpenTemp(t)
	clock := newFakeClock()
	settings := mapSettings{"auth.idle_minutes": "abc", "auth.absolute_days": "-3"}
	svc := New(d, Options{SessionFile: filepath.Join(t.TempDir(), "session.bin"), Clock: clock, Settings: settings})
	if err := svc.Configure(context.Background()); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	if svc.IdleTTL() != 8*time.Hour || svc.AbsoluteTTL() != 7*24*time.Hour {
		t.Fatalf("TTL default berubah karena setting invalid: %v / %v", svc.IdleTTL(), svc.AbsoluteTTL())
	}
}

func TestRestoreSessionSuccess(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	if _, err := env.svc.Setup(ctx, "tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("Setup: %v", err)
	}

	restored := env.restart(t, nil)
	status, err := restored.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !status.Authenticated || status.Username != "tengku" {
		t.Fatalf("sesi tidak dipulihkan: %+v", status)
	}
	if err := restored.RequireAuth(ctx); err != nil {
		t.Fatalf("RequireAuth setelah restore: %v", err)
	}
}

func TestRestoreSessionMissingFile(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.svc.Setup(context.Background(), "tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if err := os.Remove(env.file); err != nil {
		t.Fatalf("remove: %v", err)
	}
	restored := env.restart(t, nil)
	status, err := restored.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Authenticated {
		t.Fatal("tanpa file sesi tidak boleh terautentikasi")
	}
}

func TestRestoreSessionCorruptOrTamperedFileIsDeleted(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(blob []byte) []byte
	}{
		{"sampah", func([]byte) []byte { return []byte("bukan-data-dpapi") }},
		{"diubah", func(blob []byte) []byte {
			out := append([]byte(nil), blob...)
			out[len(out)-1] ^= 0xff
			return out
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTestEnv(t)
			if _, err := env.svc.Setup(context.Background(), "tengku", "rahasia-kuat-123"); err != nil {
				t.Fatalf("Setup: %v", err)
			}
			blob, err := os.ReadFile(env.file)
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			if err := os.WriteFile(env.file, tc.mutate(blob), 0o600); err != nil {
				t.Fatalf("write: %v", err)
			}

			restored := env.restart(t, nil)
			status, err := restored.Status(context.Background())
			if err != nil {
				t.Fatalf("Status: %v", err)
			}
			if status.Authenticated {
				t.Fatal("file sesi rusak tidak boleh diterima")
			}
			if _, err := os.Stat(env.file); !os.IsNotExist(err) {
				t.Errorf("file sesi rusak harus dihapus (err=%v)", err)
			}
		})
	}
}

func TestRestoreSessionUnknownTokenIsDeleted(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.svc.Setup(context.Background(), "tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if err := env.svc.Logout(context.Background()); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	blob, err := secure.Protect([]byte("token-yang-tidak-dikenal-sama-sekali"))
	if err != nil {
		t.Fatalf("Protect: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(env.file), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(env.file, blob, 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	restored := env.restart(t, nil)
	status, err := restored.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Authenticated {
		t.Fatal("token asing tidak boleh diterima")
	}
	if _, err := os.Stat(env.file); !os.IsNotExist(err) {
		t.Errorf("file sesi dengan token asing harus dihapus (err=%v)", err)
	}
}

func TestRestoreSessionExpiredRevokes(t *testing.T) {
	env := newTestEnv(t)
	if _, err := env.svc.Setup(context.Background(), "tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	env.clock.Advance(9 * time.Hour)

	restored := env.restart(t, nil)
	status, err := restored.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Authenticated {
		t.Fatal("sesi kedaluwarsa tidak boleh dipulihkan")
	}
	if _, err := os.Stat(env.file); !os.IsNotExist(err) {
		t.Errorf("file sesi kedaluwarsa harus dihapus (err=%v)", err)
	}
	var revoked int
	if err := env.db.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM user_sessions WHERE revoked_at IS NOT NULL`).Scan(&revoked); err != nil {
		t.Fatalf("query sessions: %v", err)
	}
	if revoked != 1 {
		t.Errorf("sesi revoked = %d, want 1", revoked)
	}
}

func TestNoSecretsInDBOrLogs(t *testing.T) {
	env := newTestEnv(t)
	ctx := context.Background()
	const password = "RahasiaSekali123!"

	if _, err := env.svc.Setup(ctx, "tengku", password); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	env.svc.mu.Lock()
	token := env.svc.active.token
	env.svc.mu.Unlock()

	if err := env.svc.Logout(ctx); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	_, _ = env.svc.Login(ctx, "tengku", password+"salah")
	if _, err := env.svc.Login(ctx, "tengku", password); err != nil {
		t.Fatalf("Login: %v", err)
	}

	// Log file: tutup logger agar antrean async ter-flush sebelum dipindai.
	if err := env.closer.Close(); err != nil {
		t.Fatalf("tutup logger: %v", err)
	}
	logBytes, err := os.ReadFile(env.logFile)
	if err == nil {
		logText := string(logBytes)
		if strings.Contains(logText, password) {
			t.Error("password bocor ke file log")
		}
		if strings.Contains(logText, token) {
			t.Error("token sesi bocor ke file log")
		}
	}

	// DB: pastikan tidak ada password/token plaintext di tabel yang terlibat.
	tables := []string{"users", "user_sessions", "rate_limit_events", "audit_logs"}
	for _, table := range tables {
		rows, err := env.db.QueryContext(ctx, `SELECT * FROM `+table)
		if err != nil {
			t.Fatalf("select %s: %v", table, err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatalf("scan %s: %v", table, err)
			}
			for _, v := range vals {
				var s string
				switch tv := v.(type) {
				case string:
					s = tv
				case []byte:
					s = string(tv)
				}
				if strings.Contains(s, password) || (token != "" && strings.Contains(s, token)) {
					t.Errorf("rahasia plaintext ditemukan di tabel %s", table)
				}
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatalf("rows %s: %v", table, err)
		}
		_ = rows.Close()
	}
}
