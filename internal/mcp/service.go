// Package mcp mengimplementasikan MyFlow MCP Server: tools baca/tulis project
// knowledge dengan autentikasi token, scope read/write terpisah, project
// scope, rate limit, audit, transport Streamable HTTP (127.0.0.1) dan stdio —
// PRD §10.1, §13.3, AC-012, sesi 17.
package mcp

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

	aicontext "myflow/internal/ai/context"
	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/architecture"
	"myflow/internal/audit"
	"myflow/internal/backend"
	"myflow/internal/db"
	"myflow/internal/design"
	"myflow/internal/idea"
	"myflow/internal/projects"
	"myflow/internal/secure"
	"myflow/internal/uiux"
)

const (
	// DefaultPort adalah port default MCP HTTP server (PRD §10.1).
	DefaultPort = 34115
	// DefaultRateLimit adalah batas request per token per menit.
	DefaultRateLimit = 60
	// MaxBodyBytes adalah batas ukuran body request MCP (1 MB).
	MaxBodyBytes = 1 << 20

	serverRowName    = "local"
	tokenPrefix      = "mfmcp_"
	tokenRandomBytes = 32
	tokenMask        = "mfmcp_••••••••"

	settingEnabled = "mcp.enabled"
	settingPort    = "mcp.port"

	// Scope token (CHECK mcp_permissions.scopes).
	ScopeTokenRead      = "read"
	ScopeTokenWrite     = "write"
	ScopeTokenReadWrite = "read_write"

	actionMCPToolCall = "mcp.tool.call"
)

// Deps adalah dependensi service MCP.
type Deps struct {
	DB           *db.DB
	Logger       *slog.Logger
	Projects     *projects.Service
	Idea         *idea.Service
	Architecture *architecture.Service
	Design       *design.Service
	UIUX         *uiux.Service
	Backend      *backend.Service
	Compiler     *aicontext.Compiler
	Tasks        *tasks.Manager
	// TokenDir adalah folder tempat token disimpan terenkripsi DPAPI
	// (config/mcp_tokens).
	TokenDir string
	// Version adalah versi aplikasi untuk serverInfo MCP.
	Version string
	// Opsional (test): Clock, RateLimit, RateWindow.
	Clock      func() time.Time
	RateLimit  int
	RateWindow time.Duration
}

// Status adalah status server MCP untuk binding/UI.
type Status struct {
	Enabled            bool   `json:"enabled"`
	Running            bool   `json:"running"`
	Host               string `json:"host"`
	Port               int    `json:"port"`
	URL                string `json:"url"`
	RateLimitPerMinute int    `json:"rateLimitPerMinute"`
	ActiveTokens       int    `json:"activeTokens"`
	LastError          string `json:"lastError,omitempty"`
}

// TokenInput adalah input pembuatan token MCP (ditampilkan sekali).
type TokenInput struct {
	Label     string `json:"label"`
	Scopes    string `json:"scopes"`
	ProjectID string `json:"projectId"`
}

// TokenGenerated adalah hasil generate token: token asli hanya dikembalikan
// di sini dan tidak pernah disimpan plaintext di DB atau ditampilkan ulang.
type TokenGenerated struct {
	Token      string         `json:"token"`
	Permission PermissionView `json:"permission"`
}

// PermissionView adalah representasi token MCP tanpa rahasia.
type PermissionView struct {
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

// PermissionUpdate adalah input ubah izin/label token MCP.
type PermissionUpdate struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Scopes    string `json:"scopes"`
	ProjectID string `json:"projectId"`
}

type principal struct {
	TokenID   string
	Actor     string
	Label     string
	Scopes    string
	ProjectID string // "" = semua proyek
}

// Service mengelola konfigurasi, token, HTTP server, dan dispatch tool MCP.
type Service struct {
	deps     Deps
	tokenDir string

	clock   func() time.Time
	limiter *rateLimiter

	tools       []*ToolSpec
	toolsByName map[string]*ToolSpec

	mu        sync.Mutex
	serverID  string
	port      int
	srv       *http.Server
	ln        net.Listener
	running   bool
	lastError string
	closed    bool
}

// NewService membuat Service, memuat manifest tools, dan memastikan baris
// mcp_servers(name='local') ada (nonaktif by default).
func NewService(deps Deps) (*Service, error) {
	if deps.DB == nil {
		return nil, apperr.New(apperr.CodeAppInternal, "Database MCP belum diinisialisasi.")
	}
	clock := deps.Clock
	if clock == nil {
		clock = time.Now
	}
	limit := deps.RateLimit
	if limit <= 0 {
		limit = DefaultRateLimit
	}
	specs, err := loadToolSpecs()
	if err != nil {
		return nil, err
	}
	byName := make(map[string]*ToolSpec, len(specs))
	for _, sp := range specs {
		byName[sp.Name] = sp
	}
	s := &Service{
		deps:        deps,
		tokenDir:    deps.TokenDir,
		clock:       clock,
		limiter:     newRateLimiter(limit, deps.RateWindow, clock),
		tools:       specs,
		toolsByName: byName,
	}
	if _, _, _, err := s.ensureServerRow(context.Background()); err != nil {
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

// --- Konfigurasi server (mcp_servers + app_settings) ---

// ensureServerRow memastikan baris mcp_servers(name='local') ada dan
// menyinkronkan cermin app_settings (mcp.enabled, mcp.port).
func (s *Service) ensureServerRow(ctx context.Context) (id string, port int, enabled bool, err error) {
	now := s.now().Format(time.RFC3339)
	var enabledInt int
	err = s.deps.DB.QueryRowContext(ctx,
		`SELECT id, port, enabled FROM mcp_servers WHERE name = ?`, serverRowName).
		Scan(&id, &port, &enabledInt)
	if errors.Is(err, sql.ErrNoRows) {
		id = db.NewID()
		port = DefaultPort
		enabledInt = 0
		if _, err := s.deps.DB.ExecContext(ctx, `
			INSERT INTO mcp_servers(id, name, transport, host, port, enabled, created_at, updated_at)
			VALUES (?, ?, 'http', '127.0.0.1', ?, 0, ?, ?)`,
			id, serverRowName, port, now, now); err != nil {
			return "", 0, false, db.MapError(err)
		}
	} else if err != nil {
		return "", 0, false, db.MapError(err)
	}
	enabled = enabledInt == 1
	s.mu.Lock()
	s.serverID = id
	s.port = port
	s.mu.Unlock()
	if err := s.setAppSetting(ctx, settingEnabled, boolSetting(enabled)); err != nil {
		return "", 0, false, err
	}
	if err := s.setAppSetting(ctx, settingPort, fmt.Sprintf("%d", port)); err != nil {
		return "", 0, false, err
	}
	return id, port, enabled, nil
}

func boolSetting(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func (s *Service) setAppSetting(ctx context.Context, key, value string) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Nilai setting MCP tidak dapat di-encode", err)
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

func validPort(port int) bool {
	// Hindari port well-known; pengguna bebas memilih 1024–65535.
	return port >= 1024 && port <= 65535
}

func normalizeScopes(raw string) (string, error) {
	scopes := strings.ToLower(strings.TrimSpace(raw))
	if scopes == "" {
		scopes = ScopeTokenRead
	}
	switch scopes {
	case ScopeTokenRead, ScopeTokenWrite, ScopeTokenReadWrite:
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

// Status mengembalikan status server MCP.
func (s *Service) Status(ctx context.Context) (Status, error) {
	_, port, enabled, err := s.ensureServerRow(ctx)
	if err != nil {
		return Status{}, err
	}
	var active int
	if err := s.deps.DB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM mcp_permissions WHERE revoked_at IS NULL`).Scan(&active); err != nil {
		return Status{}, db.MapError(err)
	}
	s.mu.Lock()
	running := s.running
	lastErr := s.lastError
	curPort := s.port
	s.mu.Unlock()
	if curPort == 0 {
		curPort = port
	}
	return Status{
		Enabled:            enabled,
		Running:            running,
		Host:               "127.0.0.1",
		Port:               curPort,
		URL:                fmt.Sprintf("http://127.0.0.1:%d/mcp", curPort),
		RateLimitPerMinute: s.limiter.limit,
		ActiveTokens:       active,
		LastError:          lastErr,
	}, nil
}

// Start menjalankan server HTTP bila dikonfigurasi enabled (dipanggil saat
// aplikasi start).
func (s *Service) Start(ctx context.Context) error {
	_, port, enabled, err := s.ensureServerRow(ctx)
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

// Enable mengaktifkan MCP server (protected action: konfirmasi UI + audit).
// port <= 0 memakai port terkonfigurasi.
func (s *Service) Enable(ctx context.Context, port int) (Status, error) {
	id, curPort, enabled, err := s.ensureServerRow(ctx)
	if err != nil {
		return Status{}, err
	}
	if port <= 0 {
		port = curPort
	}
	if !validPort(port) {
		return Status{}, errInvalid("port", "Port MCP harus antara 1024 dan 65535.")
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
	// Bila sedang berjalan di port lain, hentikan dulu.
	s.stopServer(ctx)

	now := s.now().Format(time.RFC3339)
	if _, err := s.deps.DB.ExecContext(ctx,
		`UPDATE mcp_servers SET enabled = 1, port = ?, updated_at = ? WHERE id = ?`, port, now, id); err != nil {
		return Status{}, db.MapError(err)
	}
	if err := s.setAppSetting(ctx, settingEnabled, "true"); err != nil {
		return Status{}, err
	}
	if err := s.setAppSetting(ctx, settingPort, fmt.Sprintf("%d", port)); err != nil {
		return Status{}, err
	}
	s.mu.Lock()
	s.port = port
	s.lastError = ""
	s.mu.Unlock()
	if err := s.startServer(port); err != nil {
		// Rollback status enabled agar tidak mengklaim aktif saat gagal bind.
		_, _ = s.deps.DB.ExecContext(ctx,
			`UPDATE mcp_servers SET enabled = 0, updated_at = ? WHERE id = ?`, now, id)
		_ = s.setAppSetting(ctx, settingEnabled, "false")
		s.mu.Lock()
		s.lastError = err.Error()
		s.mu.Unlock()
		return Status{}, err
	}
	if err := audit.Log(ctx, s.deps.DB, audit.Entry{
		Action: "mcp.enable", EntityType: "mcp_server", EntityID: id,
		Details: map[string]any{"host": "127.0.0.1", "port": port},
	}); err != nil {
		s.logWarn("gagal mencatat audit mcp.enable", "error", err.Error())
	}
	return s.Status(ctx)
}

// Disable menonaktifkan MCP server dan menghentikan listener dengan rapi.
func (s *Service) Disable(ctx context.Context) (Status, error) {
	id, _, _, err := s.ensureServerRow(ctx)
	if err != nil {
		return Status{}, err
	}
	s.stopServer(ctx)
	now := s.now().Format(time.RFC3339)
	if _, err := s.deps.DB.ExecContext(ctx,
		`UPDATE mcp_servers SET enabled = 0, updated_at = ? WHERE id = ?`, now, id); err != nil {
		return Status{}, db.MapError(err)
	}
	if err := s.setAppSetting(ctx, settingEnabled, "false"); err != nil {
		return Status{}, err
	}
	if err := audit.Log(ctx, s.deps.DB, audit.Entry{
		Action: "mcp.disable", EntityType: "mcp_server", EntityID: id,
	}); err != nil {
		s.logWarn("gagal mencatat audit mcp.disable", "error", err.Error())
	}
	return s.Status(ctx)
}

// SetPort mengubah port MCP (hanya saat server nonaktif).
func (s *Service) SetPort(ctx context.Context, port int) (Status, error) {
	_, _, enabled, err := s.ensureServerRow(ctx)
	if err != nil {
		return Status{}, err
	}
	if !validPort(port) {
		return Status{}, errInvalid("port", "Port MCP harus antara 1024 dan 65535.")
	}
	if enabled {
		return Status{}, apperr.New(apperr.CodeMCPInvalid, "Nonaktifkan server MCP sebelum mengubah port.").
			WithDetail("field", "port")
	}
	id, _, _, _ := s.ensureServerRow(ctx)
	now := s.now().Format(time.RFC3339)
	if _, err := s.deps.DB.ExecContext(ctx,
		`UPDATE mcp_servers SET port = ?, updated_at = ? WHERE id = ?`, port, now, id); err != nil {
		return Status{}, db.MapError(err)
	}
	if err := s.setAppSetting(ctx, settingPort, fmt.Sprintf("%d", port)); err != nil {
		return Status{}, err
	}
	s.mu.Lock()
	s.port = port
	s.mu.Unlock()
	if err := audit.Log(ctx, s.deps.DB, audit.Entry{
		Action: "mcp.port.set", EntityType: "mcp_server", EntityID: id,
		Details: map[string]any{"port": port},
	}); err != nil {
		s.logWarn("gagal mencatat audit mcp.port.set", "error", err.Error())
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
		return apperr.New(apperr.CodeMCPInvalid, "Server MCP sudah dihentikan.")
	}
	if s.running {
		return nil
	}
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return apperr.Wrap(apperr.CodeMCPInvalid, fmt.Sprintf("Server MCP gagal bind ke %s.", addr), err)
	}
	// Pastikan listener benar-benar hanya loopback.
	if tcpAddr, ok := ln.Addr().(*net.TCPAddr); !ok || !tcpAddr.IP.IsLoopback() {
		_ = ln.Close()
		return apperr.New(apperr.CodeMCPInvalid, "Server MCP hanya boleh bind ke 127.0.0.1.")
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
			s.logError("server MCP berhenti tak terduga", "error", err.Error())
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

// --- Token & permission ---

func (s *Service) requireServerID(ctx context.Context) (string, error) {
	id, _, _, err := s.ensureServerRow(ctx)
	if err != nil {
		return "", err
	}
	return id, nil
}

func tokenHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Service) tokenFilePath(id string) string {
	return filepath.Join(s.tokenDir, id+".bin")
}

// storeEncryptedToken menyimpan token terenkripsi DPAPI di luar DB.
func (s *Service) storeEncryptedToken(id, token string) error {
	if strings.TrimSpace(s.tokenDir) == "" {
		return apperr.New(apperr.CodeAppInternal, "Folder token MCP belum dikonfigurasi.")
	}
	if err := os.MkdirAll(s.tokenDir, 0o700); err != nil {
		return apperr.Wrap(apperr.CodeFSIO, "Gagal membuat folder token MCP", err)
	}
	blob, err := secure.Protect([]byte(token))
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Token MCP gagal dienkripsi DPAPI", err)
	}
	if err := os.WriteFile(s.tokenFilePath(id), blob, 0o600); err != nil {
		return apperr.Wrap(apperr.CodeFSIO, "Token MCP gagal disimpan terenkripsi", err)
	}
	return nil
}

// GenerateToken membuat token acak 32 byte, menyimpan hash di DB dan token
// terenkripsi DPAPI di config, lalu mengembalikan token asli SATU KALI.
func (s *Service) GenerateToken(ctx context.Context, input TokenInput) (TokenGenerated, error) {
	serverID, err := s.requireServerID(ctx)
	if err != nil {
		return TokenGenerated{}, err
	}
	label := strings.TrimSpace(input.Label)
	if utf8.RuneCountInString(label) > 100 {
		return TokenGenerated{}, errInvalid("label", "Label token terlalu panjang (maks 100 karakter).")
	}
	if label == "" {
		label = "Token MCP"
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
		return TokenGenerated{}, apperr.Wrap(apperr.CodeAppInternal, "Token MCP gagal dibuat", err)
	}
	token := tokenPrefix + base64.RawURLEncoding.EncodeToString(raw)
	hash := tokenHash(token)
	id := db.NewID()
	now := s.now().Format(time.RFC3339)

	if err := s.storeEncryptedToken(id, token); err != nil {
		return TokenGenerated{}, err
	}
	var projectArg any
	if projectID != "" {
		projectArg = projectID
	}
	if _, err := s.deps.DB.ExecContext(ctx, `
		INSERT INTO mcp_permissions(id, server_id, token_hash, label, scopes, project_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, serverID, hash, label, scopes, projectArg, now); err != nil {
		_ = os.Remove(s.tokenFilePath(id))
		return TokenGenerated{}, db.MapError(err)
	}
	if err := audit.Log(ctx, s.deps.DB, audit.Entry{
		Action: "mcp.token.generate", EntityType: "mcp_permission", EntityID: id,
		Details: map[string]any{"scopes": scopes, "project_id": projectID, "label": label},
	}); err != nil {
		s.logWarn("gagal mencatat audit mcp.token.generate", "error", err.Error())
	}
	view, err := s.getPermissionView(ctx, id)
	if err != nil {
		return TokenGenerated{}, err
	}
	return TokenGenerated{Token: token, Permission: view}, nil
}

// ListPermissions mengembalikan daftar token MCP tanpa rahasia.
func (s *Service) ListPermissions(ctx context.Context) ([]PermissionView, error) {
	rows, err := s.deps.DB.QueryContext(ctx, `
		SELECT p.id, p.label, p.scopes, COALESCE(p.project_id, ''), COALESCE(pr.name, ''),
		       COALESCE(p.revoked_at, ''), COALESCE(p.last_used_at, ''), p.created_at
		FROM mcp_permissions p
		LEFT JOIN projects pr ON pr.id = p.project_id
		ORDER BY p.created_at DESC, p.id DESC`)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	out := make([]PermissionView, 0)
	for rows.Next() {
		var v PermissionView
		if err := rows.Scan(&v.ID, &v.Label, &v.Scopes, &v.ProjectID, &v.ProjectName,
			&v.RevokedAt, &v.LastUsedAt, &v.CreatedAt); err != nil {
			return nil, db.MapError(err)
		}
		v.TokenMask = tokenMask
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return out, nil
}

func (s *Service) getPermissionView(ctx context.Context, id string) (PermissionView, error) {
	var v PermissionView
	err := s.deps.DB.QueryRowContext(ctx, `
		SELECT p.id, p.label, p.scopes, COALESCE(p.project_id, ''), COALESCE(pr.name, ''),
		       COALESCE(p.revoked_at, ''), COALESCE(p.last_used_at, ''), p.created_at
		FROM mcp_permissions p
		LEFT JOIN projects pr ON pr.id = p.project_id
		WHERE p.id = ?`, id).
		Scan(&v.ID, &v.Label, &v.Scopes, &v.ProjectID, &v.ProjectName, &v.RevokedAt, &v.LastUsedAt, &v.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return PermissionView{}, apperr.New(apperr.CodeDBNotFound, "Token MCP tidak ditemukan.")
	}
	if err != nil {
		return PermissionView{}, db.MapError(err)
	}
	v.TokenMask = tokenMask
	return v, nil
}

// SetPermission mengubah label/scope/project scope sebuah token.
func (s *Service) SetPermission(ctx context.Context, upd PermissionUpdate) (PermissionView, error) {
	id := strings.TrimSpace(upd.ID)
	if id == "" {
		return PermissionView{}, errInvalid("id", "ID token wajib diisi.")
	}
	if _, err := s.getPermissionView(ctx, id); err != nil {
		return PermissionView{}, err
	}
	label := strings.TrimSpace(upd.Label)
	if utf8.RuneCountInString(label) > 100 {
		return PermissionView{}, errInvalid("label", "Label token terlalu panjang (maks 100 karakter).")
	}
	if label == "" {
		label = "Token MCP"
	}
	scopes, err := normalizeScopes(upd.Scopes)
	if err != nil {
		return PermissionView{}, err
	}
	projectID, err := s.validateProjectScope(ctx, upd.ProjectID)
	if err != nil {
		return PermissionView{}, err
	}
	var projectArg any
	if projectID != "" {
		projectArg = projectID
	}
	if _, err := s.deps.DB.ExecContext(ctx, `
		UPDATE mcp_permissions SET label = ?, scopes = ?, project_id = ? WHERE id = ?`,
		label, scopes, projectArg, id); err != nil {
		return PermissionView{}, db.MapError(err)
	}
	if err := audit.Log(ctx, s.deps.DB, audit.Entry{
		Action: "mcp.permissions.set", EntityType: "mcp_permission", EntityID: id,
		Details: map[string]any{"scopes": scopes, "project_id": projectID, "label": label},
	}); err != nil {
		s.logWarn("gagal mencatat audit mcp.permissions.set", "error", err.Error())
	}
	return s.getPermissionView(ctx, id)
}

// RevokeToken mencabut token (revoked_at diisi, file DPAPI dihapus).
func (s *Service) RevokeToken(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errInvalid("id", "ID token wajib diisi.")
	}
	var revokedAt string
	err := s.deps.DB.QueryRowContext(ctx,
		`SELECT COALESCE(revoked_at, '') FROM mcp_permissions WHERE id = ?`, id).Scan(&revokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return apperr.New(apperr.CodeDBNotFound, "Token MCP tidak ditemukan.")
	}
	if err != nil {
		return db.MapError(err)
	}
	if revokedAt != "" {
		return nil
	}
	now := s.now().Format(time.RFC3339)
	if _, err := s.deps.DB.ExecContext(ctx,
		`UPDATE mcp_permissions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`, now, id); err != nil {
		return db.MapError(err)
	}
	_ = os.Remove(s.tokenFilePath(id))
	if err := audit.Log(ctx, s.deps.DB, audit.Entry{
		Action: "mcp.token.revoke", EntityType: "mcp_permission", EntityID: id,
	}); err != nil {
		s.logWarn("gagal mencatat audit mcp.token.revoke", "error", err.Error())
	}
	return nil
}

// authenticate memverifikasi bearer token constant-time terhadap hash DB.
func (s *Service) authenticate(ctx context.Context, rawToken string) (*principal, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, apperr.New(apperr.CodeMCPUnauthorized, "Token MCP wajib disertakan (Authorization: Bearer <token>).")
	}
	serverID, err := s.requireServerID(ctx)
	if err != nil {
		return nil, err
	}
	hash := tokenHash(rawToken)
	var (
		p          principal
		storedHash string
		revokedAt  string
	)
	err = s.deps.DB.QueryRowContext(ctx, `
		SELECT id, token_hash, label, scopes, COALESCE(project_id, ''), COALESCE(revoked_at, '')
		FROM mcp_permissions WHERE token_hash = ? AND server_id = ?`, hash, serverID).
		Scan(&p.TokenID, &storedHash, &p.Label, &p.Scopes, &p.ProjectID, &revokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.New(apperr.CodeMCPUnauthorized, "Token MCP tidak valid.")
	}
	if err != nil {
		return nil, db.MapError(err)
	}
	if subtle.ConstantTimeCompare([]byte(hash), []byte(storedHash)) != 1 {
		return nil, apperr.New(apperr.CodeMCPUnauthorized, "Token MCP tidak valid.")
	}
	if revokedAt != "" {
		return nil, apperr.New(apperr.CodeMCPUnauthorized, "Token MCP sudah dicabut.")
	}
	p.Actor = "mcp:" + p.TokenID
	now := s.now().Format(time.RFC3339)
	if _, err := s.deps.DB.ExecContext(ctx,
		`UPDATE mcp_permissions SET last_used_at = ? WHERE id = ?`, now, p.TokenID); err != nil {
		s.logWarn("gagal memperbarui last_used_at token MCP", "token_id", p.TokenID, "error", err.Error())
	}
	return &p, nil
}

func (p *principal) canUse(scope string) bool {
	if p == nil {
		return false
	}
	switch p.Scopes {
	case ScopeTokenReadWrite:
		return scope == ScopeRead || scope == ScopeWrite
	case ScopeTokenRead:
		return scope == ScopeRead
	case ScopeTokenWrite:
		return scope == ScopeWrite
	}
	return false
}

// authorizeProject menentukan project efektif dan menerapkan project scope token.
func (s *Service) authorizeProject(p *principal, argProjectID string) (string, error) {
	pid := strings.TrimSpace(argProjectID)
	if p.ProjectID != "" {
		if pid != "" && pid != p.ProjectID {
			return "", apperr.New(apperr.CodeMCPForbidden, "Token MCP tidak memiliki akses ke proyek ini.").
				WithDetail("project_id", pid)
		}
		return p.ProjectID, nil
	}
	if pid == "" {
		return "", errInvalid("project_id", "project_id wajib diisi untuk token yang berlaku semua proyek.")
	}
	return pid, nil
}

// rateLimitKey mengembalikan key rate limit per token.
func rateLimitKey(p *principal) string {
	if p == nil {
		return ""
	}
	return p.TokenID
}
