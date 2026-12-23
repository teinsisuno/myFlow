package main

import (
	"context"
	"io"
	"log/slog"
	"sync"

	"myflow/internal/apperr"
	"myflow/internal/appmeta"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/logging"
)

// App adalah struct yang di-bind ke Wails. Binding harus tipis: seluruh logic
// berada di paket internal.
type App struct {
	ctx context.Context

	mu       sync.Mutex
	initErr  error
	cfg      config.Paths
	logger   *slog.Logger
	logClose io.Closer
	database *db.DB
	meta     *appmeta.Service
}

// NewApp membuat App baru (belum diinisialisasi).
func NewApp() *App {
	return &App{}
}

// startup dipanggil Wails saat aplikasi mulai.
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if err := a.init(); err != nil {
		a.mu.Lock()
		a.initErr = err
		a.mu.Unlock()
	}
}

// shutdown dipanggil Wails saat aplikasi keluar.
func (a *App) shutdown(_ context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.database != nil {
		_ = a.database.Close()
		a.database = nil
	}
	if a.logClose != nil {
		_ = a.logClose.Close()
		a.logClose = nil
	}
}

func (a *App) init() error {
	cfg, err := config.Resolve()
	if err != nil {
		return apperr.Wrap(apperr.CodeFSIO, "gagal menentukan lokasi data", err)
	}
	if err := cfg.EnsureDirs(); err != nil {
		return apperr.Wrap(apperr.CodeFSIO, "gagal membuat folder data", err)
	}

	logger, closer, err := logging.New(logging.Options{
		FilePath:   cfg.LogFile,
		Level:      slog.LevelInfo,
		AlsoStderr: true,
	})
	if err != nil {
		return apperr.Wrap(apperr.CodeFSIO, "gagal menyiapkan logging", err)
	}

	database, err := db.Open(cfg.DBPath)
	if err != nil {
		_ = closer.Close()
		return err
	}

	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if _, err := database.Migrate(ctx); err != nil {
		_ = database.Close()
		_ = closer.Close()
		return err
	}

	a.mu.Lock()
	a.cfg = cfg
	a.logger = logger
	a.logClose = closer
	a.database = database
	a.meta = appmeta.New(database, cfg, logger)
	a.initErr = nil
	a.mu.Unlock()

	logger.Info("myflow started", "db_path", cfg.DBPath, "dev", false)
	return nil
}

// ready memastikan inisialisasi berhasil dan mengembalikan service utama.
func (a *App) ready() (*appmeta.Service, *slog.Logger, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return nil, nil, apperr.Wrap(apperr.CodeAppInternal, "aplikasi gagal diinisialisasi", a.initErr)
	}
	if a.meta == nil {
		return nil, nil, apperr.New(apperr.CodeAppInternal, "aplikasi belum diinisialisasi")
	}
	return a.meta, a.logger, nil
}

// Health memeriksa kesehatan aplikasi. Binding publik.
func (a *App) Health() (appmeta.HealthResult, error) {
	meta, _, err := a.ready()
	if err != nil {
		return appmeta.HealthResult{}, withCorrelation(err)
	}
	return meta.Health(a.appCtx()), nil
}

// GetAppInfo mengembalikan informasi aplikasi.
func (a *App) GetAppInfo() (appmeta.AppInfo, error) {
	meta, _, err := a.ready()
	if err != nil {
		return appmeta.AppInfo{}, withCorrelation(err)
	}
	info, err := meta.Info(a.appCtx())
	if err != nil {
		return appmeta.AppInfo{}, withCorrelation(err)
	}
	return info, nil
}

// GetSetting membaca nilai setting global.
func (a *App) GetSetting(key string) (string, error) {
	meta, _, err := a.ready()
	if err != nil {
		return "", withCorrelation(err)
	}
	value, err := meta.GetSetting(a.appCtx(), key)
	if err != nil {
		return "", withCorrelation(err)
	}
	return value, nil
}

// SetSetting menyimpan nilai setting global.
func (a *App) SetSetting(key, value string) error {
	meta, _, err := a.ready()
	if err != nil {
		return withCorrelation(err)
	}
	if err := meta.SetSetting(a.appCtx(), key, value); err != nil {
		return withCorrelation(err)
	}
	return nil
}

// appCtx mengembalikan context aplikasi (fallback Background).
func (a *App) appCtx() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

// withCorrelation membungkus error menjadi *apperr.Error dengan correlation_id baru.
func withCorrelation(err error) error {
	if err == nil {
		return nil
	}
	ae := apperr.From(err)
	return ae.WithCorrelation(apperr.NewCorrelationID())
}
