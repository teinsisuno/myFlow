package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"runtime/debug"
	"sync"

	"myflow/internal/apperr"
	"myflow/internal/appmeta"
	"myflow/internal/auth"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/logging"
	"myflow/internal/projects"
)

// App adalah struct yang di-bind ke Wails. Binding harus tipis: seluruh logic
// berada di paket internal. Semua binding sensitif melewati requireAuth (PRD §13.2).
type App struct {
	ctx context.Context

	mu       sync.Mutex
	initErr  error
	cfg      config.Paths
	logger   *slog.Logger
	logClose io.Closer
	database *db.DB
	meta     *appmeta.Service
	auth     *auth.Service
	projects *projects.Service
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

	ctx := a.appCtx()
	if _, err := database.Migrate(ctx); err != nil {
		_ = database.Close()
		_ = closer.Close()
		return err
	}

	meta := appmeta.New(database, cfg, logger)
	authSvc := auth.New(database, auth.Options{
		SessionFile: cfg.SessionFile,
		Logger:      logger,
		Settings:    meta,
	})
	if err := authSvc.Configure(ctx); err != nil {
		logger.Warn("gagal membaca konfigurasi sesi", "error", err.Error())
	}
	if err := authSvc.RestoreSession(ctx); err != nil {
		logger.Warn("gagal memulihkan sesi", "error", err.Error())
	}

	projSvc := projects.New(database, cfg, logger)
	if err := projSvc.EnsureTemplates(ctx); err != nil {
		_ = database.Close()
		_ = closer.Close()
		return err
	}

	a.mu.Lock()
	a.cfg = cfg
	a.logger = logger
	a.logClose = closer
	a.database = database
	a.meta = meta
	a.auth = authSvc
	a.projects = projSvc
	a.initErr = nil
	a.mu.Unlock()

	logger.Info("myflow started", "db_path", cfg.DBPath)
	return nil
}

// services memastikan inisialisasi berhasil dan mengembalikan service utama.
func (a *App) services() (*appmeta.Service, *auth.Service, *projects.Service, *slog.Logger, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return nil, nil, nil, nil, apperr.Wrap(apperr.CodeAppInternal, "aplikasi gagal diinisialisasi", a.initErr)
	}
	if a.meta == nil || a.auth == nil || a.projects == nil {
		return nil, nil, nil, nil, apperr.New(apperr.CodeAppInternal, "aplikasi belum diinisialisasi")
	}
	return a.meta, a.auth, a.projects, a.logger, nil
}

// recoverBinding mengubah panic di boundary binding menjadi error envelope
// MF-APP-500 dan mencatatnya ke log (PRD §14.4).
func (a *App) recoverBinding(err *error, op string) {
	r := recover()
	if r == nil {
		return
	}
	id := apperr.NewCorrelationID()
	*err = apperr.New(apperr.CodeAppInternal, "Terjadi kesalahan internal").WithCorrelation(id)
	a.mu.Lock()
	logger := a.logger
	a.mu.Unlock()
	if logger != nil {
		logger.Error("panic di binding", "op", op, "correlation_id", id, "panic", fmt.Sprint(r), "stack", string(debug.Stack()))
	}
}

// public menjalankan binding publik (tidak memerlukan sesi).
func (a *App) public(op string, fn func(ctx context.Context, meta *appmeta.Service, authSvc *auth.Service, proj *projects.Service) error) error {
	return a.runBinding(op, false, fn)
}

// protected menjalankan binding yang memerlukan sesi valid (auth guard).
func (a *App) protected(op string, fn func(ctx context.Context, meta *appmeta.Service, authSvc *auth.Service, proj *projects.Service) error) error {
	return a.runBinding(op, true, fn)
}

// runBinding adalah satu-satunya boundary binding: panic recovery, auth guard
// (bila protected), dan pencatatan error dengan correlation_id (PRD §14.4).
func (a *App) runBinding(op string, requireAuth bool, fn func(ctx context.Context, meta *appmeta.Service, authSvc *auth.Service, proj *projects.Service) error) (err error) {
	defer a.recoverBinding(&err, op)

	meta, authSvc, proj, logger, serr := a.services()
	if serr != nil {
		return a.failBinding(serr, op, logger)
	}
	ctx := a.appCtx()
	if requireAuth {
		if aerr := authSvc.RequireAuth(ctx); aerr != nil {
			return a.failBinding(aerr, op, logger)
		}
	}
	if ferr := fn(ctx, meta, authSvc, proj); ferr != nil {
		return a.failBinding(ferr, op, logger)
	}
	return nil
}

// failBinding membungkus error dengan correlation_id baru dan mencatatnya ke
// log sehingga ID di envelope dapat ditelusuri (message adalah pesan pengguna,
// tidak pernah berisi rahasia).
func (a *App) failBinding(err error, op string, logger *slog.Logger) error {
	id := apperr.NewCorrelationID()
	ae := apperr.From(err).WithCorrelation(id)
	if logger != nil {
		logger.Warn("binding error", "op", op, "code", ae.Code, "message", ae.Message, "correlation_id", id)
	}
	return ae
}

// --- Binding publik: autentikasi ---

// AuthStatus mengembalikan status setup/autentikasi. Publik.
func (a *App) AuthStatus() (res auth.StatusResult, err error) {
	err = a.public("AuthStatus", func(ctx context.Context, _ *appmeta.Service, authSvc *auth.Service, _ *projects.Service) error {
		var e error
		res, e = authSvc.Status(ctx)
		return e
	})
	return res, err
}

// AuthSetup membuat akun lokal pertama dan langsung login. Publik (hanya saat belum ada akun).
func (a *App) AuthSetup(username, password string) (res auth.StatusResult, err error) {
	err = a.public("AuthSetup", func(ctx context.Context, _ *appmeta.Service, authSvc *auth.Service, _ *projects.Service) error {
		var e error
		res, e = authSvc.Setup(ctx, username, password)
		return e
	})
	return res, err
}

// AuthLogin memverifikasi kredensial dan membuat sesi. Publik.
func (a *App) AuthLogin(username, password string) (res auth.StatusResult, err error) {
	err = a.public("AuthLogin", func(ctx context.Context, _ *appmeta.Service, authSvc *auth.Service, _ *projects.Service) error {
		var e error
		res, e = authSvc.Login(ctx, username, password)
		return e
	})
	return res, err
}

// AuthLogout mengakhiri sesi aktif. Publik (idempoten).
func (a *App) AuthLogout() (err error) {
	return a.public("AuthLogout", func(ctx context.Context, _ *appmeta.Service, authSvc *auth.Service, _ *projects.Service) error {
		return authSvc.Logout(ctx)
	})
}

// --- Binding terproteksi (wajib sesi valid) ---

// Health memeriksa kesehatan aplikasi.
func (a *App) Health() (res appmeta.HealthResult, err error) {
	err = a.protected("Health", func(ctx context.Context, meta *appmeta.Service, _ *auth.Service, _ *projects.Service) error {
		res = meta.Health(ctx)
		return nil
	})
	return res, err
}

// GetAppInfo mengembalikan informasi aplikasi.
func (a *App) GetAppInfo() (info appmeta.AppInfo, err error) {
	err = a.protected("GetAppInfo", func(ctx context.Context, meta *appmeta.Service, _ *auth.Service, _ *projects.Service) error {
		var e error
		info, e = meta.Info(ctx)
		return e
	})
	return info, err
}

// GetSetting membaca nilai setting global.
func (a *App) GetSetting(key string) (value string, err error) {
	err = a.protected("GetSetting", func(ctx context.Context, meta *appmeta.Service, _ *auth.Service, _ *projects.Service) error {
		var e error
		value, e = meta.GetSetting(ctx, key)
		return e
	})
	return value, err
}

// SetSetting menyimpan nilai setting global.
func (a *App) SetSetting(key, value string) (err error) {
	return a.protected("SetSetting", func(ctx context.Context, meta *appmeta.Service, _ *auth.Service, _ *projects.Service) error {
		return meta.SetSetting(ctx, key, value)
	})
}

// --- Binding proyek (semua terproteksi) ---

// ProjectsList mengembalikan proyek non-deleted (status: "", "all", "active", "archived").
func (a *App) ProjectsList(status string) (res []projects.Project, err error) {
	err = a.protected("ProjectsList", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		var e error
		res, e = proj.List(ctx, status)
		return e
	})
	return res, err
}

// ProjectGet mengembalikan detail proyek (metadata, folder aktif, settings).
func (a *App) ProjectGet(id string) (res projects.ProjectDetail, err error) {
	err = a.protected("ProjectGet", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		var e error
		res, e = proj.Get(ctx, id)
		return e
	})
	return res, err
}

// ProjectCreate membuat proyek baru (opsional dengan folder workspace).
func (a *App) ProjectCreate(input projects.ProjectInput) (res projects.ProjectDetail, err error) {
	err = a.protected("ProjectCreate", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		var e error
		res, e = proj.Create(ctx, input)
		return e
	})
	return res, err
}

// ProjectUpdate mengubah nama & deskripsi proyek.
func (a *App) ProjectUpdate(id string, input projects.ProjectUpdateInput) (res projects.Project, err error) {
	err = a.protected("ProjectUpdate", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		var e error
		res, e = proj.Update(ctx, id, input)
		return e
	})
	return res, err
}

// ProjectArchive mengarsipkan proyek.
func (a *App) ProjectArchive(id string) (err error) {
	return a.protected("ProjectArchive", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		return proj.Archive(ctx, id)
	})
}

// ProjectRestore memulihkan proyek dari arsip/soft delete.
func (a *App) ProjectRestore(id string) (err error) {
	return a.protected("ProjectRestore", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		return proj.Restore(ctx, id)
	})
}

// ProjectDelete melakukan soft delete proyek.
func (a *App) ProjectDelete(id string) (err error) {
	return a.protected("ProjectDelete", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		return proj.SoftDelete(ctx, id)
	})
}

// ProjectPurge menghapus permanen proyek + seluruh anak (wajib konfirmasi nama).
func (a *App) ProjectPurge(id, confirmName string) (err error) {
	return a.protected("ProjectPurge", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		return proj.Purge(ctx, id, confirmName)
	})
}

// ProjectDuplicate menggandakan proyek (metadata & settings, tanpa folder).
func (a *App) ProjectDuplicate(id string) (res projects.Project, err error) {
	err = a.protected("ProjectDuplicate", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		var e error
		res, e = proj.Duplicate(ctx, id)
		return e
	})
	return res, err
}

// ProjectsTemplates mengembalikan seluruh template proyek.
func (a *App) ProjectsTemplates() (res []projects.Template, err error) {
	err = a.protected("ProjectsTemplates", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		var e error
		res, e = proj.Templates(ctx)
		return e
	})
	return res, err
}

// ProjectTemplateSave menyimpan template pengguna (opsional dari proyek).
func (a *App) ProjectTemplateSave(input projects.TemplateInput) (res projects.Template, err error) {
	err = a.protected("ProjectTemplateSave", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		var e error
		res, e = proj.SaveTemplate(ctx, input)
		return e
	})
	return res, err
}

// ProjectTemplateDelete menghapus template pengguna.
func (a *App) ProjectTemplateDelete(id string) (err error) {
	return a.protected("ProjectTemplateDelete", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		return proj.DeleteTemplate(ctx, id)
	})
}

// ProjectFolderConnect menghubungkan folder existing sebagai folder aktif proyek.
func (a *App) ProjectFolderConnect(projectID, path string) (res projects.Folder, err error) {
	err = a.protected("ProjectFolderConnect", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		var e error
		res, e = proj.ConnectFolder(ctx, projectID, path)
		return e
	})
	return res, err
}

// ProjectFolderCreate membuat folder baru + struktur minimal sebagai folder aktif proyek.
func (a *App) ProjectFolderCreate(projectID, path string) (res projects.Folder, err error) {
	err = a.protected("ProjectFolderCreate", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		var e error
		res, e = proj.CreateFolder(ctx, projectID, path)
		return e
	})
	return res, err
}

// ProjectFolderDetach melepas folder aktif proyek.
func (a *App) ProjectFolderDetach(projectID string) (err error) {
	return a.protected("ProjectFolderDetach", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		return proj.DetachFolder(ctx, projectID)
	})
}

// ProjectFolderScan memindai folder workspace ke file_index dan mengembalikan ringkasan perubahan.
func (a *App) ProjectFolderScan(projectID string) (res projects.ScanResult, err error) {
	err = a.protected("ProjectFolderScan", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		var e error
		res, e = proj.ScanFolder(ctx, projectID)
		return e
	})
	return res, err
}

// DashboardSummary menghitung widget dashboard dari data nyata proyek.
func (a *App) DashboardSummary(projectID string) (res projects.DashboardSummary, err error) {
	err = a.protected("DashboardSummary", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		var e error
		res, e = proj.DashboardSummary(ctx, projectID)
		return e
	})
	return res, err
}

// appCtx mengembalikan context aplikasi (fallback Background).
func (a *App) appCtx() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}
