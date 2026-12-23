// Package appmeta menyediakan informasi aplikasi dan pengaturan global (app_settings).
package appmeta

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"runtime"
	"strings"
	"time"

	"myflow/internal/apperr"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/version"
)

// AppName adalah nama produk.
const AppName = "MyFlow"

// Service memberi akses ke info aplikasi dan app_settings.
type Service struct {
	db     *db.DB
	paths  config.Paths
	logger *slog.Logger
}

// New membuat Service.
func New(database *db.DB, paths config.Paths, logger *slog.Logger) *Service {
	return &Service{db: database, paths: paths, logger: logger}
}

// AppInfo adalah informasi aplikasi untuk frontend.
type AppInfo struct {
	Name          string `json:"name"`
	Version       string `json:"version"`
	Platform      string `json:"platform"`
	DataDir       string `json:"dataDir"`
	DBPath        string `json:"dbPath"`
	LogsDir       string `json:"logsDir"`
	SchemaVersion int    `json:"schemaVersion"`
	DBOk          bool   `json:"dbOk"`
}

// HealthResult adalah hasil pemeriksaan kesehatan aplikasi.
type HealthResult struct {
	Status        string `json:"status"`
	Version       string `json:"version"`
	DBOk          bool   `json:"dbOk"`
	SchemaVersion int    `json:"schemaVersion"`
	Platform      string `json:"platform"`
	Time          string `json:"time"`
}

// Info mengembalikan informasi aplikasi aktual.
func (s *Service) Info(ctx context.Context) (AppInfo, error) {
	info := AppInfo{
		Name:     AppName,
		Version:  version.Version,
		Platform: runtime.GOOS + "/" + runtime.GOARCH,
		DataDir:  s.paths.DataDir,
		DBPath:   s.paths.DBPath,
		LogsDir:  s.paths.LogsDir,
	}
	if err := s.db.PingContext(ctx); err != nil {
		return info, apperr.Wrap(apperr.CodeDBError, "database tidak dapat dihubungi", err)
	}
	info.DBOk = true
	v, err := s.db.SchemaVersion(ctx)
	if err != nil {
		return info, apperr.Wrap(apperr.CodeDBError, "gagal membaca versi schema", err)
	}
	info.SchemaVersion = v
	return info, nil
}

// Health memeriksa kesehatan database.
func (s *Service) Health(ctx context.Context) HealthResult {
	res := HealthResult{
		Status:   "ok",
		Version:  version.Version,
		Platform: runtime.GOOS + "/" + runtime.GOARCH,
		Time:     time.Now().UTC().Format(time.RFC3339),
	}
	if err := s.db.PingContext(ctx); err != nil {
		res.Status = "degraded"
		return res
	}
	res.DBOk = true
	if v, err := s.db.SchemaVersion(ctx); err == nil {
		res.SchemaVersion = v
	}
	return res
}

// GetSetting membaca setting string. Mengembalikan "" bila key tidak ada.
func (s *Service) GetSetting(ctx context.Context, key string) (string, error) {
	if strings.TrimSpace(key) == "" {
		return "", apperr.New(apperr.CodeValInvalid, "key setting wajib diisi")
	}
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value_json FROM app_settings WHERE key = ?`, key).Scan(&raw)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", apperr.Wrap(apperr.CodeDBError, "gagal membaca setting", err)
	}
	var value string
	if err := json.Unmarshal([]byte(raw), &value); err != nil {
		return "", apperr.Wrap(apperr.CodeDBError, "nilai setting tidak valid", err)
	}
	return value, nil
}

// SetSetting menyimpan setting string (upsert). Nilai disimpan sebagai JSON string.
func (s *Service) SetSetting(ctx context.Context, key, value string) error {
	if strings.TrimSpace(key) == "" {
		return apperr.New(apperr.CodeValInvalid, "key setting wajib diisi")
	}
	if len(key) > 128 {
		return apperr.New(apperr.CodeValInvalid, "key setting terlalu panjang")
	}
	if len(value) > 64*1024 {
		return apperr.New(apperr.CodeValInvalid, "nilai setting terlalu panjang")
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return apperr.Wrap(apperr.CodeValInvalid, "nilai setting tidak dapat di-encode", err)
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO app_settings(key, value_json, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
		key, string(encoded), db.NowUTC(),
	)
	if err != nil {
		return apperr.Wrap(apperr.CodeDBError, "gagal menyimpan setting", err)
	}
	return nil
}
