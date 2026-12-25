// Package localapi mengimplementasikan Local HTTP API MyFlow yang opt-in:
// hanya 127.0.0.1, bearer token terpisah (DPAPI), scope, rate limit, validasi,
// audit, dan graceful shutdown — PRD §10.3, AC-012, sesi 17. Endpoint membaca
// logika yang sama dengan MCP (internal/mcp), bukan duplikasi.
package localapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/mcp"
	"myflow/internal/secure"
)

const (
	// DefaultPort adalah port default Local API.
	DefaultPort = 34116
	// DefaultRateLimit adalah batas request per token per menit.
	DefaultRateLimit = 60

	tokenPrefix      = "mflapi_"
	tokenRandomBytes = 32
	tokenMask        = "mflapi_••••••••"

	settingEnabled = "localapi.enabled"
	settingPort    = "localapi.port"
	settingTokens  = "localapi.tokens"

	ScopeRead      = "read"
	ScopeWrite     = "write"
	ScopeReadWrite = "read_write"
)

// Deps adalah dependensi Local API.
type Deps struct {
	DB       *db.DB
	Logger   *slog.Logger
	MCP      *mcp.Service
	Version  string
	TokenDir string
	Clock    func() time.Time
	// Opsional (test).
	RateLimit  int
	RateWindow time.Duration
}

// TokenInput adalah input pembuatan token Local API.
type TokenInput struct {
	Label     string `json:"label"`
	Scopes    string `json:"scopes"`
	ProjectID string `json:"projectId"`
}

// TokenView adalah representasi token tanpa rahasia.
type TokenView struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Scopes      string `json:"scopes"`
	ProjectID   string `json:"projectId"`
	ProjectName string `json:"projectName,omitempty"`
	RevokedAt   string `json:"revokedAt"`
	LastUsedAt  string `json:"lastUsedAt"`
	CreatedAt   string `json:"createdAt"`
	TokenMask   string `json:"tokenMask"`
}

// TokenGenerated dikembalikan saat generate: token asli hanya tampil sekali.
type TokenGenerated struct {
	Token string `json:"token"`
	// TokenView disematkan tanpa tag agar field view berada di level atas JSON
	// (selaras dengan model TS hasil generate Wails).
	TokenView
}

// Status adalah status Local API untuk binding/UI.
type Status struct {
	Enabled            bool   `json:"enabled"`
	Running            bool   `json:"running"`
	Host               string `json:"host"`
	Port               int    `json:"port"`
	BaseURL            string `json:"baseUrl"`
	RateLimitPerMinute int    `json:"rateLimitPerMinute"`
	ActiveTokens       int    `json:"activeTokens"`
	LastError          string `json:"lastError,omitempty"`
}

type tokenRecord struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	TokenHash  string `json:"tokenHash"`
	Scopes     string `json:"scopes"`
	ProjectID  string `json:"projectId"`
	RevokedAt  string `json:"revokedAt"`
	LastUsedAt string `json:"lastUsedAt"`
	CreatedAt  string `json:"createdAt"`
}

type principal struct {
	TokenID   string
	Actor     string
	Scopes    string
	ProjectID string
}

// Service mengelola konfigurasi, token, dan HTTP server Local API.
type Service struct {
	deps     Deps
	tokenDir string
	clock    func() time.Time
	limiter  *rateLimiter

	mu        sync.Mutex
	port      int
	srv       *http.Server
	ln        net.Listener
	running   bool
	lastError string
	closed    bool

	tokensMu sync.Mutex
}

// NewService membuat Service Local API (nonaktif by default).
func NewService(deps Deps) (*Service, error) {
	if deps.DB == nil {
		return nil, apperr.New(apperr.CodeAppInternal, "Database Local API belum diinisialisasi.")
	}
	if deps.MCP == nil {
		return nil, apperr.New(apperr.CodeAppInternal, "Service MCP (logika bersama) belum diinisialisasi.")
	}
	clock := deps.Clock
	if clock == nil {
		clock = time.Now
	}
	limit := deps.RateLimit
	if limit <= 0 {
		limit = DefaultRateLimit
	}
	s := &Service{
		deps:     deps,
		tokenDir: deps.TokenDir,
		clock:    clock,
		limiter:  newRateLimiter(limit, deps.RateWindow, clock),
	}
	if _, _, err := s.ensureSettings(context.Background()); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Service) now() time.Time {
	if s.clock != nil {
		return s.clock().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) logWarn(msg string, args ...any) {
	if s.deps.Logger != nil {
		s.deps.Logger.Warn(msg, args...)
	}
}

func (s *Service) logError(msg string, args ...any) {
	if s.deps.Logger != nil {
		s.deps.Logger.Error(msg, args...)
	}
}

func errInvalid(field, message string) *apperr.Error {
	return apperr.New(apperr.CodeValInvalid, message).WithDetail("field", field)
}

// --- Settings (app_settings string JSON, sama seperti appmeta) ---

func (s *Service) getSetting(ctx context.Context, key string) (string, error) {
	var raw string
	err := s.deps.DB.QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = ?`, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", db.MapError(err)
	}
	var value string
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return "", apperr.Wrap(apperr.CodeDBError, "Nilai setting Local API tidak valid", err)
	}
	return value, nil
}

func (s *Service) setSetting(ctx context.Context, key, value string) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Nilai setting Local API tidak dapat di-encode", err)
	}
	_, err = s.deps.DB.ExecContext(ctx, `
		INSERT INTO app_settings(key, value_json, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
		key, string(encoded), s.now().Format(time.RFC3339))
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

// ensureSettings membaca/menulis default Local API (nonaktif, port 34116).
func (s *Service) ensureSettings(ctx context.Context) (enabled bool, port int, err error) {
	rawEnabled, err := s.getSetting(ctx, settingEnabled)
	if err != nil {
		return false, 0, err
	}
	rawPort, err := s.getSetting(ctx, settingPort)
	if err != nil {
		return false, 0, err
	}
	enabled = rawEnabled == "true"
	port = DefaultPort
	if strings.TrimSpace(rawPort) != "" {
		var parsed int
		if _, perr := fmt.Sscanf(strings.TrimSpace(rawPort), "%d", &parsed); perr == nil && validPort(parsed) {
			port = parsed
		}
	}
	// Tulis cermin bila belum ada / tidak valid.
	if rawEnabled != "true" && rawEnabled != "false" {
		if err := s.setSetting(ctx, settingEnabled, "false"); err != nil {
			return false, 0, err
		}
	}
	if strings.TrimSpace(rawPort) != fmt.Sprintf("%d", port) {
		if err := s.setSetting(ctx, settingPort, fmt.Sprintf("%d", port)); err != nil {
			return false, 0, err
		}
	}
	s.mu.Lock()
	s.port = port
	s.mu.Unlock()
	return enabled, port, nil
}

func validPort(port int) bool {
	return port >= 1024 && port <= 65535
}

func normalizeScopes(raw string) (string, error) {
	scopes := strings.ToLower(strings.TrimSpace(raw))
	if scopes == "" {
		scopes = ScopeRead
	}
	switch scopes {
	case ScopeRead, ScopeWrite, ScopeReadWrite:
		return scopes, nil
	default:
		return "", errInvalid("scopes", "Scope token harus read, write, atau read_write.")
	}
}

func (s *Service) validateProjectScope(ctx context.Context, projectID string) (string, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return "", nil
	}
	var one int
	err := s.deps.DB.QueryRowContext(ctx,
		`SELECT 1 FROM projects WHERE id = ? AND deleted_at IS NULL`, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return "", apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
	}
	if err != nil {
		return "", db.MapError(err)
	}
	return projectID, nil
}

// --- Status & lifecycle ---

// Status mengembalikan status Local API.
func (s *Service) Status(ctx context.Context) (Status, error) {
	enabled, port, err := s.ensureSettings(ctx)
	if err != nil {
		return Status{}, err
	}
	s.mu.Lock()
	running := s.running
	lastErr := s.lastError
	curPort := s.port
	s.mu.Unlock()
	if curPort == 0 {
		curPort = port
	}
	tokens, err := s.loadTokens(ctx)
	if err != nil {
		return Status{}, err
	}
	active := 0
	for _, t := range tokens {
		if t.RevokedAt == "" {
			active++
		}
	}
	return Status{
		Enabled:            enabled,
		Running:            running,
		Host:               "127.0.0.1",
		Port:               curPort,
		BaseURL:            fmt.Sprintf("http://127.0.0.1:%d", curPort),
		RateLimitPerMinute: s.limiter.limit,
		ActiveTokens:       active,
		LastError:          lastErr,
	}, nil
}

// Start menjalankan server bila enabled (dipanggil saat aplikasi start).
func (s *Service) Start(ctx context.Context) error {
	enabled, port, err := s.ensureSettings(ctx)
	if err != nil {
		return err
	}
	if !enabled {
		return nil
	}
	if err := s.startServer(port); err != nil {
		s.mu.Lock()
		s.lastError = err.Error()
		s.mu.Unlock()
		return err
	}
	return nil
}

// Enable mengaktifkan Local API (protected action: konfirmasi UI + audit).
func (s *Service) Enable(ctx context.Context, port int) (Status, error) {
	enabled, curPort, err := s.ensureSettings(ctx)
	if err != nil {
		return Status{}, err
	}
	if port <= 0 {
		port = curPort
	}
	if !validPort(port) {
		return Status{}, errInvalid("port", "Port Local API harus antara 1024 dan 65535.")
	}
	if enabled {
		s.mu.Lock()
		running := s.running
		cur := s.port
		s.mu.Unlock()
		if running && cur == port {
			return s.Status(ctx)
		}
	}
	s.stopServer(ctx)
	if err := s.setSetting(ctx, settingPort, fmt.Sprintf("%d", port)); err != nil {
		return Status{}, err
	}
	if err := s.setSetting(ctx, settingEnabled, "true"); err != nil {
		return Status{}, err
	}
	s.mu.Lock()
	s.port = port
	s.lastError = ""
	s.mu.Unlock()
	if err := s.startServer(port); err != nil {
		_ = s.setSetting(ctx, settingEnabled, "false")
		s.mu.Lock()
		s.lastError = err.Error()
		s.mu.Unlock()
		return Status{}, err
	}
	if err := audit.Log(ctx, s.deps.DB, audit.Entry{
		Action: "localapi.enable", EntityType: "local_api",
		Details: map[string]any{"host": "127.0.0.1", "port": port},
	}); err != nil {
		s.logWarn("gagal mencatat audit localapi.enable", "error", err.Error())
	}
	return s.Status(ctx)
}

// Disable menonaktifkan Local API dan menghentikan listener.
func (s *Service) Disable(ctx context.Context) (Status, error) {
	s.stopServer(ctx)
	if err := s.setSetting(ctx, settingEnabled, "false"); err != nil {
		return Status{}, err
	}
	if err := audit.Log(ctx, s.deps.DB, audit.Entry{
		Action: "localapi.disable", EntityType: "local_api",
	}); err != nil {
		s.logWarn("gagal mencatat audit localapi.disable", "error", err.Error())
	}
	return s.Status(ctx)
}

// SetPort mengubah port Local API (hanya saat nonaktif).
func (s *Service) SetPort(ctx context.Context, port int) (Status, error) {
	enabled, _, err := s.ensureSettings(ctx)
	if err != nil {
		return Status{}, err
	}
	if !validPort(port) {
		return Status{}, errInvalid("port", "Port Local API harus antara 1024 dan 65535.")
	}
	if enabled {
		return Status{}, apperr.New(apperr.CodeMCPInvalid, "Nonaktifkan Local API sebelum mengubah port.").
			WithDetail("field", "port")
	}
	if err := s.setSetting(ctx, settingPort, fmt.Sprintf("%d", port)); err != nil {
		return Status{}, err
	}
	s.mu.Lock()
	s.port = port
	s.mu.Unlock()
	if err := audit.Log(ctx, s.deps.DB, audit.Entry{
		Action: "localapi.port.set", EntityType: "local_api",
		Details: map[string]any{"port": port},
	}); err != nil {
		s.logWarn("gagal mencatat audit localapi.port.set", "error", err.Error())
	}
	return s.Status(ctx)
}

// Shutdown menghentikan listener tanpa mengubah konfigurasi enabled.
func (s *Service) Shutdown(ctx context.Context) {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.stopServer(ctx)
}

func (s *Service) startServer(port int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return apperr.New(apperr.CodeMCPInvalid, "Local API sudah dihentikan.")
	}
	if s.running {
		return nil
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return apperr.Wrap(apperr.CodeMCPInvalid, fmt.Sprintf("Local API gagal bind ke %s.", addr), err)
	}
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); !ok || !tcpAddr.IP.IsLoopback() {
		_ = ln.Close()
		return apperr.New(apperr.CodeMCPInvalid, "Local API hanya boleh bind ke 127.0.0.1.")
	}
	srv := &http.Server{
		Handler:           s.httpHandler(port),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	s.srv = srv
	s.ln = ln
	s.running = true
	s.port = port
	go func() {
		err := srv.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.logError("Local API berhenti tak terduga", "error", err.Error())
			s.mu.Lock()
			if s.srv == srv {
				s.running = false
				s.lastError = err.Error()
			}
			s.mu.Unlock()
		}
	}()
	return nil
}

func (s *Service) stopServer(ctx context.Context) {
	s.mu.Lock()
	srv := s.srv
	ln := s.ln
	wasRunning := s.running
	s.srv = nil
	s.ln = nil
	s.running = false
	s.mu.Unlock()
	if srv == nil && !wasRunning {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if srv != nil {
		if err := srv.Shutdown(sctx); err != nil {
			_ = srv.Close()
		}
	}
	if ln != nil {
		_ = ln.Close()
	}
}

// --- Token (app_settings JSON + DPAPI file) ---

func tokenHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Service) tokenFilePath(id string) string {
	return filepath.Join(s.tokenDir, id+".bin")
}

func (s *Service) storeEncryptedToken(id, token string) error {
	if strings.TrimSpace(s.tokenDir) == "" {
		return apperr.New(apperr.CodeAppInternal, "Folder token Local API belum dikonfigurasi.")
	}
	if err := os.MkdirAll(s.tokenDir, 0o700); err != nil {
		return apperr.Wrap(apperr.CodeFSIO, "Gagal membuat folder token Local API", err)
	}
	blob, err := secure.Protect([]byte(token))
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Token Local API gagal dienkripsi DPAPI", err)
	}
	if err := os.WriteFile(s.tokenFilePath(id), blob, 0o600); err != nil {
		return apperr.Wrap(apperr.CodeFSIO, "Token Local API gagal disimpan terenkripsi", err)
	}
	return nil
}

func (s *Service) loadTokens(ctx context.Context) ([]tokenRecord, error) {
	s.tokensMu.Lock()
	defer s.tokensMu.Unlock()
	return s.loadTokensLocked(ctx)
}

func (s *Service) loadTokensLocked(ctx context.Context) ([]tokenRecord, error) {
	raw, err := s.getSetting(ctx, settingTokens)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(raw) == "" {
		return []tokenRecord{}, nil
	}
	var list []tokenRecord
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil, apperr.Wrap(apperr.CodeDBError, "Data token Local API rusak", err)
	}
	if list == nil {
		list = []tokenRecord{}
	}
	return list, nil
}

func (s *Service) saveTokensLocked(ctx context.Context, list []tokenRecord) error {
	raw, err := json.Marshal(list)
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Data token Local API tidak dapat di-encode", err)
	}
	return s.setSetting(ctx, settingTokens, string(raw))
}

func (s *Service) tokenView(ctx context.Context, rec tokenRecord) TokenView {
	v := TokenView{
		ID: rec.ID, Label: rec.Label, Scopes: rec.Scopes, ProjectID: rec.ProjectID,
		RevokedAt: rec.RevokedAt, LastUsedAt: rec.LastUsedAt, CreatedAt: rec.CreatedAt,
		TokenMask: tokenMask,
	}
	if rec.ProjectID != "" {
		var name string
		if err := s.deps.DB.QueryRowContext(ctx,
			`SELECT name FROM projects WHERE id = ?`, rec.ProjectID).Scan(&name); err == nil {
			v.ProjectName = name
		}
	}
	return v
}

// GenerateToken membuat token acak 32 byte (hash di app_settings, token
// terenkripsi DPAPI di config), lalu mengembalikan token asli SATU KALI.
func (s *Service) GenerateToken(ctx context.Context, input TokenInput) (TokenGenerated, error) {
	label := strings.TrimSpace(input.Label)
	if utf8.RuneCountInString(label) > 100 {
		return TokenGenerated{}, errInvalid("label", "Label token terlalu panjang (maks 100 karakter).")
	}
	if label == "" {
		label = "Token Local API"
	}
	scopes, err := normalizeScopes(input.Scopes)
	if err != nil {
		return TokenGenerated{}, err
	}
	projectID, err := s.validateProjectScope(ctx, input.ProjectID)
	if err != nil {
		return TokenGenerated{}, err
	}
	raw := make([]byte, tokenRandomBytes)
	if _, err := rand.Read(raw); err != nil {
		return TokenGenerated{}, apperr.Wrap(apperr.CodeAppInternal, "Token Local API gagal dibuat", err)
	}
	token := tokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	rec := tokenRecord{
		ID: db.NewID(), Label: label, TokenHash: tokenHash(token), Scopes: scopes,
		ProjectID: projectID, CreatedAt: s.now().Format(time.RFC3339),
	}
	if err := s.storeEncryptedToken(rec.ID, token); err != nil {
		return TokenGenerated{}, err
	}
	s.tokensMu.Lock()
	list, err := s.loadTokensLocked(ctx)
	if err != nil {
		s.tokensMu.Unlock()
		_ = os.Remove(s.tokenFilePath(rec.ID))
		return TokenGenerated{}, err
	}
	list = append(list, rec)
	if err := s.saveTokensLocked(ctx, list); err != nil {
		s.tokensMu.Unlock()
		_ = os.Remove(s.tokenFilePath(rec.ID))
		return TokenGenerated{}, err
	}
	s.tokensMu.Unlock()
	if err := audit.Log(ctx, s.deps.DB, audit.Entry{
		Action: "localapi.token.generate", EntityType: "local_api_token", EntityID: rec.ID,
		Details: map[string]any{"scopes": scopes, "project_id": projectID, "label": label},
	}); err != nil {
		s.logWarn("gagal mencatat audit localapi.token.generate", "error", err.Error())
	}
	view := s.tokenView(ctx, rec)
	return TokenGenerated{Token: token, TokenView: view}, nil
}

// ListTokens mengembalikan daftar token Local API tanpa rahasia.
func (s *Service) ListTokens(ctx context.Context) ([]TokenView, error) {
	list, err := s.loadTokens(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]TokenView, 0, len(list))
	for _, rec := range list {
		out = append(out, s.tokenView(ctx, rec))
	}
	return out, nil
}

// RevokeToken mencabut token (revokedAt diisi, file DPAPI dihapus).
func (s *Service) RevokeToken(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errInvalid("id", "ID token wajib diisi.")
	}
	s.tokensMu.Lock()
	list, err := s.loadTokensLocked(ctx)
	if err != nil {
		s.tokensMu.Unlock()
		return err
	}
	found := false
	now := s.now().Format(time.RFC3339)
	for i := range list {
		if list[i].ID == id {
			found = true
			if list[i].RevokedAt == "" {
				list[i].RevokedAt = now
			}
			break
		}
	}
	if !found {
		s.tokensMu.Unlock()
		return apperr.New(apperr.CodeDBNotFound, "Token Local API tidak ditemukan.")
	}
	if err := s.saveTokensLocked(ctx, list); err != nil {
		s.tokensMu.Unlock()
		return err
	}
	s.tokensMu.Unlock()
	_ = os.Remove(s.tokenFilePath(id))
	if err := audit.Log(ctx, s.deps.DB, audit.Entry{
		Action: "localapi.token.revoke", EntityType: "local_api_token", EntityID: id,
	}); err != nil {
		s.logWarn("gagal mencatat audit localapi.token.revoke", "error", err.Error())
	}
	return nil
}

// authenticate memverifikasi bearer token constant-time terhadap hash tersimpan.
func (s *Service) authenticate(ctx context.Context, rawToken string) (*principal, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, apperr.New(apperr.CodeMCPUnauthorized, "Token Local API wajib disertakan (Authorization: Bearer <token>).")
	}
	hash := tokenHash(rawToken)
	s.tokensMu.Lock()
	defer s.tokensMu.Unlock()
	list, err := s.loadTokensLocked(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if subtle.ConstantTimeCompare([]byte(hash), []byte(list[i].TokenHash)) != 1 {
			continue
		}
		if list[i].RevokedAt != "" {
			return nil, apperr.New(apperr.CodeMCPUnauthorized, "Token Local API sudah dicabut.")
		}
		now := s.now().Format(time.RFC3339)
		if list[i].LastUsedAt != now {
			list[i].LastUsedAt = now
			if serr := s.saveTokensLocked(ctx, list); serr != nil {
				s.logWarn("gagal memperbarui last_used_at token Local API", "token_id", list[i].ID, "error", serr.Error())
			}
		}
		return &principal{
			TokenID: list[i].ID, Actor: "localapi:" + list[i].ID,
			Scopes: list[i].Scopes, ProjectID: list[i].ProjectID,
		}, nil
	}
	return nil, apperr.New(apperr.CodeMCPUnauthorized, "Token Local API tidak valid.")
}

func (p *principal) canRead() bool {
	if p == nil {
		return false
	}
	return p.Scopes == ScopeRead || p.Scopes == ScopeReadWrite
}
