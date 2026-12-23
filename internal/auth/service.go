// Package auth menangani autentikasi lokal single-user, sesi backend, rate
// limit login, dan penyimpanan token sesi terenkripsi DPAPI.
//
// Aturan keamanan (PRD §13.1–§13.2):
//   - Password di-hash argon2id (format PHC), tidak pernah disimpan/di-log plaintext.
//   - Token sesi acak 32 byte; DB hanya menyimpan SHA-256-nya.
//   - Token aktif tidak pernah dikirim ke renderer; disimpan backend dalam
//     memori + file config\session.bin terenkripsi DPAPI.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/secure"
)

// Default TTL sesi (PRD §13.2).
const (
	DefaultIdleTTL     = 8 * time.Hour
	DefaultAbsoluteTTL = 7 * 24 * time.Hour
)

// Key app_settings untuk konfigurasi sesi.
const (
	SettingIdleMinutes  = "auth.idle_minutes"
	SettingAbsoluteDays = "auth.absolute_days"
)

// Aturan rate limit login (PRD §13.2).
const (
	rateWindow      = 15 * time.Minute
	shortFailures   = 5
	shortLock       = 60 * time.Second
	longFailures    = 10
	longLock        = 15 * time.Minute
	minUsernameLen  = 3
	maxUsernameLen  = 32
	minPasswordLen  = 8
	maxPasswordLen  = 256
	genericLoginMsg = "Username atau password salah"
)

var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,32}$`)

// Clock dapat diganti di test untuk mengendalikan waktu.
type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// SettingsProvider membaca app_settings (dipenuhi oleh appmeta.Service).
type SettingsProvider interface {
	GetSetting(ctx context.Context, key string) (string, error)
}

// StatusResult adalah status autentikasi untuk frontend.
type StatusResult struct {
	NeedsSetup    bool   `json:"needsSetup"`
	Authenticated bool   `json:"authenticated"`
	Username      string `json:"username"`
}

// Options mengatur pembuatan Service.
type Options struct {
	SessionFile string
	Clock       Clock
	IdleTTL     time.Duration
	AbsoluteTTL time.Duration
	Logger      *slog.Logger
	Settings    SettingsProvider
}

// activeSession adalah sesi yang aktif di memori backend.
type activeSession struct {
	ID             string
	UserID         string
	Username       string
	token          string // plaintext hanya di memori backend; tidak pernah keluar
	createdAt      time.Time
	absoluteExpire time.Time
	lastSeen       time.Time
}

// Service mengelola autentikasi lokal dan sesi.
type Service struct {
	db          *db.DB
	logger      *slog.Logger
	clock       Clock
	settings    SettingsProvider
	sessionFile string

	mu          sync.Mutex
	idleTTL     time.Duration
	absoluteTTL time.Duration
	active      *activeSession
	dummyHash   string
}

// New membuat Service dengan default TTL idle 8 jam dan absolut 7 hari.
func New(database *db.DB, opts Options) *Service {
	clock := opts.Clock
	if clock == nil {
		clock = realClock{}
	}
	idle := opts.IdleTTL
	if idle <= 0 {
		idle = DefaultIdleTTL
	}
	absolute := opts.AbsoluteTTL
	if absolute <= 0 {
		absolute = DefaultAbsoluteTTL
	}
	return &Service{
		db:          database,
		logger:      opts.Logger,
		clock:       clock,
		settings:    opts.Settings,
		sessionFile: opts.SessionFile,
		idleTTL:     idle,
		absoluteTTL: absolute,
	}
}

// IdleTTL mengembalikan masa idle sesi saat ini.
func (s *Service) IdleTTL() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.idleTTL
}

// AbsoluteTTL mengembalikan masa berlaku absolut sesi saat ini.
func (s *Service) AbsoluteTTL() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.absoluteTTL
}

// Configure membaca app_settings auth.idle_minutes dan auth.absolute_days.
// Nilai kosong/tidak valid diabaikan (default dipertahankan).
func (s *Service) Configure(ctx context.Context) error {
	if s.settings == nil {
		return nil
	}
	if raw, err := s.settings.GetSetting(ctx, SettingIdleMinutes); err == nil {
		if n, perr := strconv.Atoi(strings.TrimSpace(raw)); perr == nil && n > 0 {
			s.mu.Lock()
			s.idleTTL = time.Duration(n) * time.Minute
			s.mu.Unlock()
		}
	}
	if raw, err := s.settings.GetSetting(ctx, SettingAbsoluteDays); err == nil {
		if n, perr := strconv.Atoi(strings.TrimSpace(raw)); perr == nil && n > 0 {
			s.mu.Lock()
			s.absoluteTTL = time.Duration(n) * 24 * time.Hour
			s.mu.Unlock()
		}
	}
	return nil
}

// Status mengembalikan apakah setup masih diperlukan dan apakah sesi aktif valid.
func (s *Service) Status(ctx context.Context) (StatusResult, error) {
	var users int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&users); err != nil {
		return StatusResult{}, db.MapError(err)
	}
	res := StatusResult{NeedsSetup: users == 0}
	if res.NeedsSetup {
		return res, nil
	}
	if username, ok := s.peekSession(ctx); ok {
		res.Authenticated = true
		res.Username = username
	}
	return res, nil
}

// Setup membuat akun lokal pertama dan langsung membuat sesi.
// Ditolak bila akun sudah ada.
func (s *Service) Setup(ctx context.Context, username, password string) (StatusResult, error) {
	username = strings.TrimSpace(username)
	if err := validateUsername(username); err != nil {
		return StatusResult{}, err
	}
	if err := validatePassword(password); err != nil {
		return StatusResult{}, err
	}

	var existing int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&existing); err != nil {
		return StatusResult{}, db.MapError(err)
	}
	if existing > 0 {
		return StatusResult{}, apperr.New(apperr.CodeAuthAlreadySetup, "Akun sudah dibuat. Silakan login.")
	}

	hash, err := HashPassword(password)
	if err != nil {
		return StatusResult{}, apperr.Wrap(apperr.CodeAppInternal, "gagal memproses password", err)
	}
	token, tokenHash, err := newSessionToken()
	if err != nil {
		return StatusResult{}, apperr.Wrap(apperr.CodeAppInternal, "gagal membuat token sesi", err)
	}

	now := s.clock.Now().UTC()
	userID := db.NewID()
	sessionID := db.NewID()
	absoluteExpire := now.Add(s.AbsoluteTTL())

	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO users(id, username, password_hash, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
			userID, username, hash, formatTime(now), formatTime(now)); err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO user_sessions(id, user_id, token_hash, created_at, expires_at, last_seen_at) VALUES (?, ?, ?, ?, ?, ?)`,
			sessionID, userID, tokenHash, formatTime(now), formatTime(absoluteExpire), formatTime(now)); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{Actor: username, Action: "auth.setup", EntityType: "user", EntityID: userID})
	})
	if err != nil {
		// Tangani race: akun mungkin baru saja dibuat oleh proses lain.
		var n int
		if e := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&n); e == nil && n > 0 {
			return StatusResult{}, apperr.New(apperr.CodeAuthAlreadySetup, "Akun sudah dibuat. Silakan login.")
		}
		return StatusResult{}, err
	}

	if werr := s.writeSessionFile(token); werr != nil {
		s.logError("gagal menulis file sesi", werr)
	}
	s.mu.Lock()
	s.active = &activeSession{
		ID:             sessionID,
		UserID:         userID,
		Username:       username,
		token:          token,
		createdAt:      now,
		absoluteExpire: absoluteExpire,
		lastSeen:       now,
	}
	s.mu.Unlock()

	return StatusResult{NeedsSetup: false, Authenticated: true, Username: username}, nil
}

// Login memverifikasi kredensial dengan rate limit dan membuat sesi baru.
func (s *Service) Login(ctx context.Context, username, password string) (StatusResult, error) {
	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return StatusResult{}, apperr.New(apperr.CodeAuthUnauthorized, genericLoginMsg)
	}

	locked, retryAfter, err := s.checkRateLimit(ctx, username)
	if err != nil {
		return StatusResult{}, err
	}
	if locked {
		return StatusResult{}, rateLimitedError(retryAfter)
	}

	var userID, storedHash string
	err = s.db.QueryRowContext(ctx,
		`SELECT id, password_hash FROM users WHERE username = ?`, username).Scan(&userID, &storedHash)

	verified := false
	switch {
	case errors.Is(err, sql.ErrNoRows):
		// Samakan biaya waktu dengan verifikasi nyata agar username tidak dapat ditebak dari timing.
		_, _ = VerifyPassword(s.dummyPasswordHash(), password)
	case err != nil:
		return StatusResult{}, db.MapError(err)
	default:
		ok, verr := VerifyPassword(storedHash, password)
		if verr != nil {
			s.logError("hash password tidak valid", verr)
		}
		verified = verr == nil && ok
	}

	if !verified {
		s.recordFailure(ctx, username)
		if aerr := audit.Log(ctx, s.db, audit.Entry{Actor: username, Action: "auth.login_failed"}); aerr != nil {
			s.logError("gagal menulis audit login gagal", aerr)
		}
		return StatusResult{}, apperr.New(apperr.CodeAuthUnauthorized, genericLoginMsg)
	}

	// Login sukses mereset hitungan kegagalan.
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM rate_limit_events WHERE username = ? AND event_type = 'login_failed'`, username); err != nil {
		s.logError("gagal mereset rate limit", err)
	}

	token, tokenHash, err := newSessionToken()
	if err != nil {
		return StatusResult{}, apperr.Wrap(apperr.CodeAppInternal, "gagal membuat token sesi", err)
	}
	now := s.clock.Now().UTC()
	sessionID := db.NewID()
	absoluteExpire := now.Add(s.AbsoluteTTL())

	// Batalkan sesi aktif sebelumnya bila ada (login ulang).
	s.mu.Lock()
	prev := s.active
	s.active = nil
	s.mu.Unlock()
	if prev != nil {
		if _, err := s.db.ExecContext(ctx,
			`UPDATE user_sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, formatTime(now), prev.ID); err != nil {
			s.logError("gagal mencabut sesi sebelumnya", err)
		}
	}

	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO user_sessions(id, user_id, token_hash, created_at, expires_at, last_seen_at) VALUES (?, ?, ?, ?, ?, ?)`,
			sessionID, userID, tokenHash, formatTime(now), formatTime(absoluteExpire), formatTime(now)); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{Actor: username, Action: "auth.login", EntityType: "user_session", EntityID: sessionID})
	})
	if err != nil {
		return StatusResult{}, err
	}

	if werr := s.writeSessionFile(token); werr != nil {
		s.logError("gagal menulis file sesi", werr)
	}
	s.mu.Lock()
	s.active = &activeSession{
		ID:             sessionID,
		UserID:         userID,
		Username:       username,
		token:          token,
		createdAt:      now,
		absoluteExpire: absoluteExpire,
		lastSeen:       now,
	}
	s.mu.Unlock()

	return StatusResult{NeedsSetup: false, Authenticated: true, Username: username}, nil
}

// Logout mencabut sesi aktif, menghapus file sesi, dan membersihkan state memori.
// Idempoten: aman dipanggil walau tidak ada sesi aktif.
func (s *Service) Logout(ctx context.Context) error {
	s.mu.Lock()
	act := s.active
	s.active = nil
	s.mu.Unlock()

	s.removeSessionFile()
	if act == nil {
		return nil
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE user_sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`,
		formatTime(s.clock.Now().UTC()), act.ID); err != nil {
		return db.MapError(err)
	}
	if aerr := audit.Log(ctx, s.db, audit.Entry{Actor: act.Username, Action: "auth.logout", EntityType: "user_session", EntityID: act.ID}); aerr != nil {
		s.logError("gagal menulis audit logout", aerr)
	}
	return nil
}

// RequireAuth memastikan ada sesi valid; memperbarui last_seen_at (sliding idle).
// Mengembalikan MF-AUTH-401 bila tidak ada sesi/kedaluwarsa.
func (s *Service) RequireAuth(ctx context.Context) error {
	s.mu.Lock()
	act := s.active
	if act == nil {
		s.mu.Unlock()
		return errUnauthorized()
	}
	now := s.clock.Now().UTC()
	if reason := s.expiredLocked(act, now); reason != "" {
		s.active = nil
		s.mu.Unlock()
		s.revokeAndCleanup(ctx, act.ID, "auth.session_expired", reason)
		return errUnauthorized()
	}
	act.lastSeen = now
	sessionID := act.ID
	s.mu.Unlock()

	if _, err := s.db.ExecContext(ctx,
		`UPDATE user_sessions SET last_seen_at = ? WHERE id = ? AND revoked_at IS NULL`,
		formatTime(now), sessionID); err != nil {
		s.logError("gagal memperbarui last_seen_at", err)
	}
	return nil
}

// RestoreSession memulihkan sesi dari config\session.bin saat startup.
// File yang rusak, token asing, atau sesi kedaluwarsa dihapus dan sesi dicabut.
// Tidak pernah mengembalikan error untuk file yang tidak valid — sesi tidak
// terautentikasi adalah kondisi normal.
func (s *Service) RestoreSession(ctx context.Context) error {
	if s.sessionFile == "" {
		return nil
	}
	if _, err := os.Stat(s.sessionFile); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		s.logWarn("file sesi tidak dapat diakses", "error", err.Error())
		return nil
	}

	token, err := s.readSessionFile()
	if err != nil || strings.TrimSpace(token) == "" {
		s.logWarn("file sesi tidak valid; dihapus")
		s.removeSessionFile()
		return nil
	}

	var sessionID, userID, username, expiresAt, lastSeenAt string
	err = s.db.QueryRowContext(ctx, `
		SELECT s.id, s.user_id, u.username, s.expires_at, s.last_seen_at
		FROM user_sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.revoked_at IS NULL`,
		hashToken(token)).Scan(&sessionID, &userID, &username, &expiresAt, &lastSeenAt)
	if errors.Is(err, sql.ErrNoRows) {
		s.removeSessionFile()
		return nil
	}
	if err != nil {
		return db.MapError(err)
	}

	absoluteExpire, err1 := time.Parse(time.RFC3339, expiresAt)
	lastSeen, err2 := time.Parse(time.RFC3339, lastSeenAt)
	if err1 != nil || err2 != nil {
		s.revokeAndCleanup(ctx, sessionID, "auth.session_expired", "invalid timestamp")
		return nil
	}

	now := s.clock.Now().UTC()
	act := &activeSession{
		ID:             sessionID,
		UserID:         userID,
		Username:       username,
		token:          token,
		absoluteExpire: absoluteExpire,
		lastSeen:       lastSeen,
	}

	s.mu.Lock()
	reason := s.expiredLocked(act, now)
	if reason == "" {
		act.createdAt = now
		act.lastSeen = now
		s.active = act
	}
	s.mu.Unlock()

	if reason != "" {
		s.revokeAndCleanup(ctx, sessionID, "auth.session_expired", reason)
		return nil
	}
	if _, err := s.db.ExecContext(ctx,
		`UPDATE user_sessions SET last_seen_at = ? WHERE id = ? AND revoked_at IS NULL`,
		formatTime(now), sessionID); err != nil {
		s.logError("gagal memperbarui last_seen_at saat restore", err)
	}
	return nil
}

// --- Internal helpers ---

func errUnauthorized() *apperr.Error {
	return apperr.New(apperr.CodeAuthUnauthorized, "Sesi tidak valid atau telah berakhir. Silakan login kembali.")
}

func rateLimitedError(retryAfter int) *apperr.Error {
	if retryAfter < 1 {
		retryAfter = 1
	}
	return apperr.Newf(apperr.CodeAuthRateLimited, "Terlalu banyak percobaan login. Coba lagi dalam %d detik.", retryAfter).
		WithDetail("retry_after_seconds", retryAfter)
}

func validateUsername(username string) error {
	if !usernamePattern.MatchString(username) || len(username) < minUsernameLen || len(username) > maxUsernameLen {
		return apperr.New(apperr.CodeValInvalid,
			"Username harus 3–32 karakter dan hanya boleh berisi huruf, angka, titik, garis bawah, atau strip.").
			WithDetail("field", "username")
	}
	return nil
}

func validatePassword(password string) error {
	n := utf8.RuneCountInString(password)
	if n < minPasswordLen {
		return apperr.Newf(apperr.CodeValInvalid, "Password minimal %d karakter.", minPasswordLen).
			WithDetail("field", "password")
	}
	if n > maxPasswordLen {
		return apperr.Newf(apperr.CodeValInvalid, "Password maksimal %d karakter.", maxPasswordLen).
			WithDetail("field", "password")
	}
	return nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func newSessionToken() (token, tokenHash string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", err
	}
	token = hex.EncodeToString(raw)
	return token, hashToken(token), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// expiredLocked memeriksa kedaluwarsa; pemanggil wajib memegang s.mu.
func (s *Service) expiredLocked(act *activeSession, now time.Time) string {
	if !now.Before(act.absoluteExpire) {
		return "absolute"
	}
	if !now.Before(act.lastSeen.Add(s.idleTTL)) {
		return "idle"
	}
	return ""
}

// peekSession memeriksa sesi aktif tanpa memperbarui last_seen_at.
func (s *Service) peekSession(ctx context.Context) (string, bool) {
	s.mu.Lock()
	act := s.active
	if act == nil {
		s.mu.Unlock()
		return "", false
	}
	now := s.clock.Now().UTC()
	if reason := s.expiredLocked(act, now); reason != "" {
		s.active = nil
		s.mu.Unlock()
		s.revokeAndCleanup(ctx, act.ID, "auth.session_expired", reason)
		return "", false
	}
	username := act.Username
	s.mu.Unlock()
	return username, true
}

func (s *Service) revokeAndCleanup(ctx context.Context, sessionID, action, reason string) {
	if sessionID != "" {
		if _, err := s.db.ExecContext(ctx,
			`UPDATE user_sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`,
			formatTime(s.clock.Now().UTC()), sessionID); err != nil {
			s.logError("gagal mencabut sesi", err)
		}
		if aerr := audit.Log(ctx, s.db, audit.Entry{
			Action: action, EntityType: "user_session", EntityID: sessionID,
			Details: map[string]any{"reason": reason},
		}); aerr != nil {
			s.logError("gagal menulis audit sesi", aerr)
		}
	}
	s.removeSessionFile()
}

func (s *Service) checkRateLimit(ctx context.Context, username string) (bool, int, error) {
	now := s.clock.Now().UTC()
	since := formatTime(now.Add(-rateWindow))
	rows, err := s.db.QueryContext(ctx, `
		SELECT created_at FROM rate_limit_events
		WHERE username = ? AND event_type = 'login_failed' AND created_at > ?
		ORDER BY created_at ASC`, username, since)
	if err != nil {
		return false, 0, db.MapError(err)
	}
	defer rows.Close()

	var times []time.Time
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return false, 0, db.MapError(err)
		}
		if t, perr := time.Parse(time.RFC3339, raw); perr == nil {
			times = append(times, t)
		}
	}
	if err := rows.Err(); err != nil {
		return false, 0, db.MapError(err)
	}

	count := len(times)
	if count < shortFailures {
		return false, 0, nil
	}
	lockDur := shortLock
	if count >= longFailures {
		lockDur = longLock
	}
	until := times[count-1].Add(lockDur)
	if now.Before(until) {
		retry := int(math.Ceil(until.Sub(now).Seconds()))
		if retry < 1 {
			retry = 1
		}
		return true, retry, nil
	}
	return false, 0, nil
}

func (s *Service) recordFailure(ctx context.Context, username string) {
	now := s.clock.Now().UTC()
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO rate_limit_events(id, username, event_type, created_at) VALUES (?, ?, 'login_failed', ?)`,
		db.NewID(), username, formatTime(now)); err != nil {
		s.logError("gagal mencatat kegagalan login", err)
		return
	}
	// Tandai event login_locked saat ambang tercapai (untuk observabilitas).
	since := formatTime(now.Add(-rateWindow))
	var count int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM rate_limit_events
		WHERE username = ? AND event_type = 'login_failed' AND created_at > ?`, username, since).Scan(&count); err != nil {
		return
	}
	if count == shortFailures || count == longFailures {
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO rate_limit_events(id, username, event_type, created_at) VALUES (?, ?, 'login_locked', ?)`,
			db.NewID(), username, formatTime(now)); err != nil {
			s.logError("gagal mencatat login_locked", err)
		}
	}
}

// dummyPasswordHash menghasilkan hash dummy untuk menyamakan waktu verifikasi
// saat username tidak ditemukan.
func (s *Service) dummyPasswordHash() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.dummyHash == "" {
		if h, err := HashPassword("myflow-timing-equalizer-not-a-real-password"); err == nil {
			s.dummyHash = h
		}
	}
	return s.dummyHash
}

func (s *Service) writeSessionFile(token string) error {
	if s.sessionFile == "" {
		return nil
	}
	blob, err := secure.Protect([]byte(token))
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.sessionFile), 0o700); err != nil {
		return err
	}
	tmp := s.sessionFile + ".tmp"
	if err := os.WriteFile(tmp, blob, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.sessionFile)
}

func (s *Service) readSessionFile() (string, error) {
	blob, err := os.ReadFile(s.sessionFile)
	if err != nil {
		return "", err
	}
	plain, err := secure.Unprotect(blob)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func (s *Service) removeSessionFile() {
	if s.sessionFile == "" {
		return
	}
	if err := os.Remove(s.sessionFile); err != nil && !os.IsNotExist(err) {
		s.logError("gagal menghapus file sesi", err)
	}
}

func (s *Service) logError(msg string, err error) {
	if s.logger != nil {
		s.logger.Error(msg, "error", err.Error())
	}
}

func (s *Service) logWarn(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Warn(msg, args...)
	}
}
