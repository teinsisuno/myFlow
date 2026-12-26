package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"myflow/internal/agent"
	"myflow/internal/agent/native"
	"myflow/internal/agent/opencode"
	"myflow/internal/ai"
	aicontext "myflow/internal/ai/context"
	"myflow/internal/ai/features"
	"myflow/internal/ai/permissions"
	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/appmeta"
	"myflow/internal/architecture"
	"myflow/internal/auth"
	"myflow/internal/backend"
	"myflow/internal/backup"
	"myflow/internal/config"
	"myflow/internal/convert"
	"myflow/internal/db"
	"myflow/internal/debugx"
	"myflow/internal/design"
	"myflow/internal/exportx"
	"myflow/internal/gitx"
	"myflow/internal/idea"
	"myflow/internal/knowledge"
	"myflow/internal/localapi"
	"myflow/internal/logging"
	"myflow/internal/mcp"
	"myflow/internal/projects"
	"myflow/internal/uiux"
	"myflow/internal/version"
	"myflow/internal/versioning"
)

// App adalah struct yang di-bind ke Wails. Binding harus tipis: seluruh logic
// berada di paket internal. Semua binding sensitif melewati requireAuth (PRD §13.2).
type App struct {
	ctx context.Context

	mu           sync.Mutex
	initErr      error
	cfg          config.Paths
	logger       *slog.Logger
	logClose     io.Closer
	database     *db.DB
	meta         *appmeta.Service
	auth         *auth.Service
	projects     *projects.Service
	idea         *idea.Service
	knowledge    *knowledge.Service
	architecture *architecture.Service
	design       *design.Service
	uiux         *uiux.Service
	debugx       *debugx.Service
	backend      *backend.Service
	ai           *ai.Service
	perms        *permissions.Engine
	tasks        *tasks.Manager
	features     *features.Service
	git          *gitx.Service
	versioning   *versioning.Service
	agents       *agent.Coordinator
	mcp          *mcp.Service
	localapi     *localapi.Service
	opencode     *opencode.Engine
	backup       *backup.Service
	exportx      *exportx.Service
	convert      *convert.Service

	// Hook dialog file (dapat diganti di test; default runtime Wails).
	saveDialog func(defaultFilename string, filters []runtime.FileFilter) (string, error)
	openDialog func(title string, filters []runtime.FileFilter) (string, error)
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

// domReady dipanggil Wails setelah aset frontend selesai dimuat dan DOM siap
// (window siap dipakai). Log `app.ready` dipakai untuk mengukur cold start
// (PRD §15.1, sesi 19).
func (a *App) domReady(_ context.Context) {
	a.mu.Lock()
	logger := a.logger
	a.mu.Unlock()
	if logger == nil {
		return
	}
	elapsed := time.Since(processStartedAt)
	logger.Info("app.ready",
		"since_start_ms", elapsed.Milliseconds(),
		"version", version.Version,
	)
}

// shutdown dipanggil Wails saat aplikasi keluar.
func (a *App) shutdown(_ context.Context) {
	a.mu.Lock()
	tasksSvc := a.tasks
	mcpSvc := a.mcp
	localapiSvc := a.localapi
	backupSvc := a.backup
	convertSvc := a.convert
	database := a.database
	logClose := a.logClose
	a.tasks = nil
	a.perms = nil
	a.mcp = nil
	a.localapi = nil
	a.opencode = nil
	a.backup = nil
	a.exportx = nil
	a.convert = nil
	a.database = nil
	a.logClose = nil
	a.mu.Unlock()

	// Hentikan scheduler backup lebih dulu agar tidak ada VACUUM INTO yang
	// berjalan saat DB/komponen lain ditutup.
	if backupSvc != nil {
		backupSvc.Stop()
	}

	// Hentikan server HTTP MCP & Local API lebih dulu agar tidak ada request
	// baru yang menyentuh DB yang akan ditutup (graceful shutdown).
	if mcpSvc != nil || localapiSvc != nil {
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if mcpSvc != nil {
			mcpSvc.Shutdown(sctx)
		}
		if localapiSvc != nil {
			localapiSvc.Shutdown(sctx)
		}
		cancel()
	}
	if convertSvc != nil {
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		convertSvc.Shutdown(sctx)
		cancel()
	}
	if tasksSvc != nil {
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = tasksSvc.Shutdown(sctx)
		cancel()
	}
	if database != nil {
		_ = database.Close()
	}
	if logClose != nil {
		_ = logClose.Close()
	}
}

// emitEvent mengirim event Wails ke UI hanya bila context Wails tersedia
// (runtime.EventsEmit berhenti fatal pada context tanpa event bus, mis. test).
func (a *App) emitEvent(name string, data ...any) {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx == nil || ctx.Value("events") == nil {
		return
	}
	runtime.EventsEmit(ctx, name, data...)
}

func (a *App) init() error {
	initStart := time.Now()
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
	ideaSvc := idea.New(database, logger)
	knowledgeSvc := knowledge.New(database, projSvc, logger)
	ideaSvc.SetIndexer(knowledgeSvc)
	archSvc := architecture.New(database, logger)
	archSvc.SetIndexer(knowledgeSvc)
	designSvc := design.New(database, logger)
	designSvc.SetIndexer(knowledgeSvc)
	uiuxSvc := uiux.New(database, logger)
	uiuxSvc.SetIndexer(knowledgeSvc)
	debugxSvc := debugx.New(database, logger)
	backendSvc := backend.New(database, logger)
	backendSvc.SetIndexer(knowledgeSvc)
	backendSvc.SetDebugSink(debugxSvc)
	aiSvc := ai.New(database, logger)
	compilerSvc := aicontext.New(database, logger)
	permsSvc := permissions.New(database, logger)
	tasksSvc := tasks.New(database, logger, compilerSvc, aiSvc)
	tasksSvc.SetPermissions(permsSvc)
	tasksSvc.SetDebugSink(debugxSvc)
	emit := func(event string, data ...any) { a.emitEvent(event, data...) }
	permsSvc.SetEmitter(emit)
	tasksSvc.SetEmitter(emit)
	featuresSvc := features.New(database, logger, aiSvc, tasksSvc, ideaSvc, archSvc, designSvc, uiuxSvc, backendSvc, debugxSvc)
	featuresSvc.SetEmitter(emit)
	gitSvc := gitx.New(database, logger, projSvc)
	gitSvc.SetPermissions(permsSvc)
	convertSvc := convert.New(convert.Deps{
		DB: database, Logger: logger, Projects: projSvc, Git: gitSvc, Tasks: tasksSvc,
		AIStatus: featuresSvc, Idea: ideaSvc, Arch: archSvc, Design: designSvc,
		UIUX: uiuxSvc, Backend: backendSvc,
	})
	convertSvc.SetEmitter(emit)
	versioningSvc := versioning.New(database, logger)
	versioningSvc.SetPermissions(permsSvc)
	versioningSvc.SetIndexer(knowledgeSvc)
	backupSvc := backup.New(backup.Deps{
		DB: database, Paths: cfg, Logger: logger, Auth: authSvc, AppVersion: version.Version,
	})
	exportSvc := exportx.New(exportx.Deps{
		DB: database, Logger: logger, Compiler: compilerSvc, Indexer: knowledgeSvc, AppVersion: version.Version,
	})
	nativeEngine := native.New(database, logger, aiSvc, permsSvc, gitSvc)
	opencodeEngine := opencode.New(database, logger, permsSvc)
	agentRegistry := agent.NewRegistry()
	agentRegistry.Register(nativeEngine)
	agentRegistry.Register(opencodeEngine)
	coordinatorSvc := agent.NewCoordinator(database, logger, tasksSvc, compilerSvc, agentRegistry, projSvc, aiSvc, gitSvc)
	// MCP server & Local API: nonaktif by default; bila enabled di DB, jalankan
	// listener 127.0.0.1 saat startup (kegagalan bind dicatat, tidak fatal).
	mcpSvc, mcpErr := mcp.NewService(mcp.Deps{
		DB: database, Logger: logger, Projects: projSvc, Idea: ideaSvc,
		Architecture: archSvc, Design: designSvc, UIUX: uiuxSvc, Backend: backendSvc,
		Compiler: compilerSvc, Tasks: tasksSvc,
		TokenDir: filepath.Join(cfg.ConfigDir, "mcp_tokens"),
		Version:  version.Version,
	})
	if mcpErr != nil {
		_ = database.Close()
		_ = closer.Close()
		return mcpErr
	}
	localapiSvc, localErr := localapi.NewService(localapi.Deps{
		DB: database, Logger: logger, MCP: mcpSvc, Version: version.Version,
		TokenDir: filepath.Join(cfg.ConfigDir, "localapi_tokens"),
	})
	if localErr != nil {
		_ = database.Close()
		_ = closer.Close()
		return localErr
	}
	if serr := mcpSvc.Start(ctx); serr != nil {
		logger.Warn("server MCP gagal dijalankan otomatis", "error", serr.Error())
	}
	if serr := localapiSvc.Start(ctx); serr != nil {
		logger.Warn("Local API gagal dijalankan otomatis", "error", serr.Error())
	}
	if n, rerr := tasksSvc.RecoverInterrupted(ctx); rerr != nil {
		logger.Warn("gagal memulihkan task interrupted", "error", rerr.Error())
	} else if n > 0 {
		logger.Info("task interrupted dipulihkan", "count", n)
	}
	if n, cerr := convertSvc.RecoverInterrupted(ctx); cerr != nil {
		logger.Warn("gagal memulihkan konversi interrupted", "error", cerr.Error())
	} else if n > 0 {
		logger.Info("konversi interrupted dipulihkan", "count", n)
	}
	if _, eerr := permsSvc.ExpireStale(ctx); eerr != nil {
		logger.Warn("gagal meng-expire approval kedaluwarsa", "error", eerr.Error())
	}
	// Scheduler auto backup: membersihkan temp tak lengkap, backup saat startup
	// bila auto terakhir > interval, lalu periodik selama aplikasi berjalan.
	backupSvc.Start(ctx)

	a.mu.Lock()
	a.cfg = cfg
	a.logger = logger
	a.logClose = closer
	a.database = database
	a.meta = meta
	a.auth = authSvc
	a.projects = projSvc
	a.idea = ideaSvc
	a.knowledge = knowledgeSvc
	a.architecture = archSvc
	a.design = designSvc
	a.uiux = uiuxSvc
	a.debugx = debugxSvc
	a.backend = backendSvc
	a.ai = aiSvc
	a.perms = permsSvc
	a.tasks = tasksSvc
	a.features = featuresSvc
	a.git = gitSvc
	a.versioning = versioningSvc
	a.agents = coordinatorSvc
	a.mcp = mcpSvc
	a.localapi = localapiSvc
	a.opencode = opencodeEngine
	a.backup = backupSvc
	a.exportx = exportSvc
	a.convert = convertSvc
	a.initErr = nil
	a.mu.Unlock()

	logger.Info("myflow started", "db_path", cfg.DBPath, "init_ms", time.Since(initStart).Milliseconds())
	return nil
}

// services adalah kumpulan dependensi yang tersedia di boundary binding.
type services struct {
	meta         *appmeta.Service
	auth         *auth.Service
	projects     *projects.Service
	idea         *idea.Service
	knowledge    *knowledge.Service
	architecture *architecture.Service
	design       *design.Service
	uiux         *uiux.Service
	debugx       *debugx.Service
	backend      *backend.Service
	ai           *ai.Service
	perms        *permissions.Engine
	tasks        *tasks.Manager
	features     *features.Service
	git          *gitx.Service
	versioning   *versioning.Service
	agents       *agent.Coordinator
	mcp          *mcp.Service
	localapi     *localapi.Service
	opencode     *opencode.Engine
	backup       *backup.Service
	exportx      *exportx.Service
	convert      *convert.Service
	logger       *slog.Logger
}

// appServices memastikan inisialisasi berhasil dan mengembalikan service utama.
func (a *App) appServices() (*services, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "aplikasi gagal diinisialisasi", a.initErr)
	}
	if a.meta == nil || a.auth == nil || a.projects == nil || a.idea == nil ||
		a.knowledge == nil || a.architecture == nil || a.design == nil || a.uiux == nil ||
		a.debugx == nil || a.backend == nil || a.ai == nil || a.perms == nil || a.tasks == nil || a.features == nil ||
		a.git == nil || a.versioning == nil || a.agents == nil ||
		a.mcp == nil || a.localapi == nil || a.opencode == nil ||
		a.backup == nil || a.exportx == nil || a.convert == nil {
		return nil, apperr.New(apperr.CodeAppInternal, "aplikasi belum diinisialisasi")
	}
	return &services{
		meta: a.meta, auth: a.auth, projects: a.projects, idea: a.idea,
		knowledge: a.knowledge, architecture: a.architecture, design: a.design, uiux: a.uiux,
		debugx: a.debugx, backend: a.backend, ai: a.ai, perms: a.perms, tasks: a.tasks,
		features: a.features, git: a.git, versioning: a.versioning, agents: a.agents,
		mcp: a.mcp, localapi: a.localapi, opencode: a.opencode, backup: a.backup,
		exportx: a.exportx, convert: a.convert, logger: a.logger,
	}, nil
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
	return a.runBinding(op, false, func(ctx context.Context, s *services) error {
		return fn(ctx, s.meta, s.auth, s.projects)
	})
}

// protected menjalankan binding yang memerlukan sesi valid (auth guard).
func (a *App) protected(op string, fn func(ctx context.Context, meta *appmeta.Service, authSvc *auth.Service, proj *projects.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.meta, s.auth, s.projects)
	})
}

// protectedIdea menjalankan binding The Idea dengan auth guard.
func (a *App) protectedIdea(op string, fn func(ctx context.Context, ideaSvc *idea.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.idea)
	})
}

// protectedKnowledge menjalankan binding knowledge engine dengan auth guard.
func (a *App) protectedKnowledge(op string, fn func(ctx context.Context, svc *knowledge.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.knowledge)
	})
}

// protectedArchitecture menjalankan binding arsitektur dengan auth guard.
func (a *App) protectedArchitecture(op string, fn func(ctx context.Context, svc *architecture.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.architecture)
	})
}

// protectedDesign menjalankan binding design system dengan auth guard.
func (a *App) protectedDesign(op string, fn func(ctx context.Context, svc *design.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.design)
	})
}

// protectedUiUx menjalankan binding UI/UX Design dengan auth guard.
func (a *App) protectedUiUx(op string, fn func(ctx context.Context, svc *uiux.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.uiux)
	})
}

// protectedDebugx menjalankan binding debug logs dengan auth guard.
func (a *App) protectedDebugx(op string, fn func(ctx context.Context, svc *debugx.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.debugx)
	})
}

// protectedBackend menjalankan binding backend wiring dengan auth guard.
func (a *App) protectedBackend(op string, fn func(ctx context.Context, svc *backend.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.backend)
	})
}

// protectedAI menjalankan binding konfigurasi AI dengan auth guard.
func (a *App) protectedAI(op string, fn func(ctx context.Context, svc *ai.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.ai)
	})
}

// protectedTasks menjalankan binding task engine dengan auth guard.
func (a *App) protectedTasks(op string, fn func(ctx context.Context, svc *tasks.Manager) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.tasks)
	})
}

// protectedPermissions menjalankan binding permission engine dengan auth guard.
func (a *App) protectedPermissions(op string, fn func(ctx context.Context, svc *permissions.Engine) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.perms)
	})
}

// protectedFeatures menjalankan binding fitur AI menu 2–5 dengan auth guard.
func (a *App) protectedFeatures(op string, fn func(ctx context.Context, svc *features.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.features)
	})
}

// protectedGit menjalankan binding integrasi Git dengan auth guard.
func (a *App) protectedGit(op string, fn func(ctx context.Context, svc *gitx.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.git)
	})
}

// protectedVersioning menjalankan binding MyFlow Versioning dengan auth guard.
func (a *App) protectedVersioning(op string, fn func(ctx context.Context, svc *versioning.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.versioning)
	})
}

// protectedAgent menjalankan binding Task Coordinator / Coding Agent dengan auth guard.
func (a *App) protectedAgent(op string, fn func(ctx context.Context, svc *agent.Coordinator) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.agents)
	})
}

// protectedMCP menjalankan binding MCP server dengan auth guard.
func (a *App) protectedMCP(op string, fn func(ctx context.Context, svc *mcp.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.mcp)
	})
}

// protectedLocalAPI menjalankan binding Local API dengan auth guard.
func (a *App) protectedLocalAPI(op string, fn func(ctx context.Context, svc *localapi.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.localapi)
	})
}

// protectedOpenCode menjalankan binding OpenCode Adapter dengan auth guard.
func (a *App) protectedOpenCode(op string, fn func(ctx context.Context, svc *opencode.Engine) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.opencode)
	})
}

// protectedBackup menjalankan binding backup & restore dengan auth guard.
func (a *App) protectedBackup(op string, fn func(ctx context.Context, svc *backup.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.backup)
	})
}

// protectedExport menjalankan binding import/export dengan auth guard.
func (a *App) protectedExport(op string, fn func(ctx context.Context, svc *exportx.Service) error) error {
	return a.runBinding(op, true, func(ctx context.Context, s *services) error {
		return fn(ctx, s.exportx)
	})
}

// seedDefaultTokens mengisi token bawaan proyek baru secara best-effort
// (kegagalan dicatat, tidak menggagalkan pembuatan proyek).
func (a *App) seedDefaultTokens(ctx context.Context, projectID string) {
	a.mu.Lock()
	svc := a.design
	logger := a.logger
	a.mu.Unlock()
	if svc == nil {
		return
	}
	if err := svc.EnsureDefaultTokens(ctx, projectID); err != nil && logger != nil {
		logger.Warn("gagal men-seed token default", "project_id", projectID, "error", err.Error())
	}
}

// runBinding adalah satu-satunya boundary binding: panic recovery, auth guard
// (bila protected), dan pencatatan error dengan correlation_id (PRD §14.4).
func (a *App) runBinding(op string, requireAuth bool, fn func(ctx context.Context, s *services) error) (err error) {
	defer a.recoverBinding(&err, op)

	s, serr := a.appServices()
	if serr != nil {
		return a.failBinding(serr, op, nil)
	}
	ctx := a.appCtx()
	if requireAuth {
		if aerr := s.auth.RequireAuth(ctx); aerr != nil {
			return a.failBinding(aerr, op, s.logger)
		}
	}
	if ferr := fn(ctx, s); ferr != nil {
		return a.failBinding(ferr, op, s.logger)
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

// allowedPreferenceKeys adalah daftar key app_settings yang boleh dibaca/ditulis
// lewat binding GetSetting/SetSetting. Key internal (mis. localapi.tokens,
// mcp.enabled, backup.*, agent.allowlist) hanya boleh diakses lewat binding
// domainnya masing-masing yang memvalidasi & mencatat audit (hardening sesi 19).
var allowedPreferenceKeys = map[string]bool{
	"ui.theme":           true,
	"ui.locale":          true,
	"ui.last_project_id": true,
}

func validatePreferenceKey(key string) error {
	if strings.TrimSpace(key) == "" {
		return apperr.New(apperr.CodeValInvalid, "key setting wajib diisi").WithDetail("field", "key")
	}
	if !allowedPreferenceKeys[key] {
		return apperr.New(apperr.CodeValInvalid, "Key setting tidak diizinkan.").WithDetail("field", "key")
	}
	return nil
}

// GetSetting membaca nilai preferensi UI yang diizinkan.
func (a *App) GetSetting(key string) (value string, err error) {
	err = a.protected("GetSetting", func(ctx context.Context, meta *appmeta.Service, _ *auth.Service, _ *projects.Service) error {
		if verr := validatePreferenceKey(key); verr != nil {
			return verr
		}
		var e error
		value, e = meta.GetSetting(ctx, key)
		return e
	})
	return value, err
}

// SetSetting menyimpan nilai preferensi UI yang diizinkan.
func (a *App) SetSetting(key, value string) (err error) {
	return a.protected("SetSetting", func(ctx context.Context, meta *appmeta.Service, _ *auth.Service, _ *projects.Service) error {
		if verr := validatePreferenceKey(key); verr != nil {
			return verr
		}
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

// ProjectCreate membuat proyek baru (opsional dengan folder workspace) dan
// men-seed design token bawaan proyek.
func (a *App) ProjectCreate(input projects.ProjectInput) (res projects.ProjectDetail, err error) {
	err = a.protected("ProjectCreate", func(ctx context.Context, _ *appmeta.Service, _ *auth.Service, proj *projects.Service) error {
		var e error
		res, e = proj.Create(ctx, input)
		if e == nil {
			a.seedDefaultTokens(ctx, res.Project.ID)
		}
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

// --- Binding The Idea, requirements, user stories & acceptance criteria (semua terproteksi) ---

// IdeaGet mengembalikan isi The Idea proyek (draft kosong bila belum disimpan).
func (a *App) IdeaGet(projectID string) (res idea.Idea, err error) {
	err = a.protectedIdea("IdeaGet", func(ctx context.Context, svc *idea.Service) error {
		var e error
		res, e = svc.GetIdea(ctx, projectID)
		return e
	})
	return res, err
}

// IdeaSave menyimpan (upsert) empat field wajib dan field tambahan The Idea.
func (a *App) IdeaSave(projectID string, input idea.IdeaInput) (res idea.Idea, err error) {
	err = a.protectedIdea("IdeaSave", func(ctx context.Context, svc *idea.Service) error {
		var e error
		res, e = svc.SaveIdea(ctx, projectID, input)
		return e
	})
	return res, err
}

// RequirementsList mengembalikan requirement proyek dengan filter status/kind.
func (a *App) RequirementsList(projectID, status, kind string) (res []idea.Requirement, err error) {
	err = a.protectedIdea("RequirementsList", func(ctx context.Context, svc *idea.Service) error {
		var e error
		res, e = svc.RequirementsList(ctx, projectID, status, kind)
		return e
	})
	return res, err
}

// RequirementsCreate membuat requirement berstatus draft (termasuk draft AI).
func (a *App) RequirementsCreate(projectID string, input idea.RequirementInput) (res idea.Requirement, err error) {
	err = a.protectedIdea("RequirementsCreate", func(ctx context.Context, svc *idea.Service) error {
		var e error
		res, e = svc.CreateRequirement(ctx, projectID, input)
		return e
	})
	return res, err
}

// RequirementsUpdate mengubah konten requirement dan menaikkan versinya.
func (a *App) RequirementsUpdate(projectID, id string, input idea.RequirementUpdateInput) (res idea.Requirement, err error) {
	err = a.protectedIdea("RequirementsUpdate", func(ctx context.Context, svc *idea.Service) error {
		var e error
		res, e = svc.UpdateRequirement(ctx, projectID, id, input)
		return e
	})
	return res, err
}

// RequirementsSetStatus menjalankan transisi status requirement yang tervalidasi.
func (a *App) RequirementsSetStatus(projectID, id, status string) (res idea.Requirement, err error) {
	err = a.protectedIdea("RequirementsSetStatus", func(ctx context.Context, svc *idea.Service) error {
		var e error
		res, e = svc.SetRequirementStatus(ctx, projectID, id, status)
		return e
	})
	return res, err
}

// RequirementsDelete menghapus requirement dari proyek.
func (a *App) RequirementsDelete(projectID, id string) (err error) {
	return a.protectedIdea("RequirementsDelete", func(ctx context.Context, svc *idea.Service) error {
		return svc.DeleteRequirement(ctx, projectID, id)
	})
}

// UserStoriesList mengembalikan seluruh user story proyek.
func (a *App) UserStoriesList(projectID string) (res []idea.UserStory, err error) {
	err = a.protectedIdea("UserStoriesList", func(ctx context.Context, svc *idea.Service) error {
		var e error
		res, e = svc.UserStoriesList(ctx, projectID)
		return e
	})
	return res, err
}

// UserStoriesCreate membuat user story berstatus draft.
func (a *App) UserStoriesCreate(projectID string, input idea.UserStoryInput) (res idea.UserStory, err error) {
	err = a.protectedIdea("UserStoriesCreate", func(ctx context.Context, svc *idea.Service) error {
		var e error
		res, e = svc.CreateUserStory(ctx, projectID, input)
		return e
	})
	return res, err
}

// UserStoriesUpdate mengubah konten dan/atau status user story.
func (a *App) UserStoriesUpdate(projectID, id string, input idea.UserStoryUpdateInput) (res idea.UserStory, err error) {
	err = a.protectedIdea("UserStoriesUpdate", func(ctx context.Context, svc *idea.Service) error {
		var e error
		res, e = svc.UpdateUserStory(ctx, projectID, id, input)
		return e
	})
	return res, err
}

// UserStoriesDelete menghapus user story dari proyek.
func (a *App) UserStoriesDelete(projectID, id string) (err error) {
	return a.protectedIdea("UserStoriesDelete", func(ctx context.Context, svc *idea.Service) error {
		return svc.DeleteUserStory(ctx, projectID, id)
	})
}

// AcceptanceCriteriaList mengembalikan seluruh acceptance criteria proyek.
func (a *App) AcceptanceCriteriaList(projectID string) (res []idea.AcceptanceCriterion, err error) {
	err = a.protectedIdea("AcceptanceCriteriaList", func(ctx context.Context, svc *idea.Service) error {
		var e error
		res, e = svc.AcceptanceCriteriaList(ctx, projectID)
		return e
	})
	return res, err
}

// AcceptanceCriteriaCreate membuat acceptance criteria berstatus draft.
func (a *App) AcceptanceCriteriaCreate(projectID string, input idea.AcceptanceCriterionInput) (res idea.AcceptanceCriterion, err error) {
	err = a.protectedIdea("AcceptanceCriteriaCreate", func(ctx context.Context, svc *idea.Service) error {
		var e error
		res, e = svc.CreateAcceptanceCriterion(ctx, projectID, input)
		return e
	})
	return res, err
}

// AcceptanceCriteriaUpdate mengubah konten, relasi, dan/atau status acceptance criteria.
func (a *App) AcceptanceCriteriaUpdate(projectID, id string, input idea.AcceptanceCriterionUpdateInput) (res idea.AcceptanceCriterion, err error) {
	err = a.protectedIdea("AcceptanceCriteriaUpdate", func(ctx context.Context, svc *idea.Service) error {
		var e error
		res, e = svc.UpdateAcceptanceCriterion(ctx, projectID, id, input)
		return e
	})
	return res, err
}

// AcceptanceCriteriaDelete menghapus acceptance criteria dari proyek.
func (a *App) AcceptanceCriteriaDelete(projectID, id string) (err error) {
	return a.protectedIdea("AcceptanceCriteriaDelete", func(ctx context.Context, svc *idea.Service) error {
		return svc.DeleteAcceptanceCriterion(ctx, projectID, id)
	})
}

// --- Binding knowledge engine (semua terproteksi) ---

// KnowledgeOverview merangkum jumlah entitas terindeks per kategori proyek.
func (a *App) KnowledgeOverview(projectID string) (res knowledge.Overview, err error) {
	err = a.protectedKnowledge("KnowledgeOverview", func(ctx context.Context, svc *knowledge.Service) error {
		var e error
		res, e = svc.Overview(ctx, projectID)
		return e
	})
	return res, err
}

// KnowledgeSearch mencari knowledge_index proyek memakai FTS5 (bm25).
func (a *App) KnowledgeSearch(projectID, query string, limit int) (res []knowledge.SearchHit, err error) {
	err = a.protectedKnowledge("KnowledgeSearch", func(ctx context.Context, svc *knowledge.Service) error {
		var e error
		res, e = svc.Search(ctx, projectID, query, limit)
		return e
	})
	return res, err
}

// KnowledgeReindex membangun ulang knowledge_index proyek dari tabel sumber.
func (a *App) KnowledgeReindex(projectID string) (res knowledge.ReindexResult, err error) {
	err = a.protectedKnowledge("KnowledgeReindex", func(ctx context.Context, svc *knowledge.Service) error {
		var e error
		res, e = svc.ReindexProject(ctx, projectID)
		return e
	})
	return res, err
}

// FileIndexRefresh memindai folder workspace proyek ke file_index (aturan ScanFolder).
func (a *App) FileIndexRefresh(projectID string) (res projects.ScanResult, err error) {
	err = a.protectedKnowledge("FileIndexRefresh", func(ctx context.Context, svc *knowledge.Service) error {
		var e error
		res, e = svc.RefreshFileIndex(ctx, projectID)
		return e
	})
	return res, err
}

// --- Binding arsitektur (semua terproteksi) ---

// ArchitectureMessagesList mengembalikan riwayat diskusi arsitektur proyek.
func (a *App) ArchitectureMessagesList(projectID, sessionID string) (res []architecture.Message, err error) {
	err = a.protectedArchitecture("ArchitectureMessagesList", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.ListMessages(ctx, projectID, sessionID)
		return e
	})
	return res, err
}

// ArchitectureMessageAppend menyimpan satu pesan diskusi arsitektur.
func (a *App) ArchitectureMessageAppend(projectID, role, content string, meta map[string]any) (res architecture.Message, err error) {
	err = a.protectedArchitecture("ArchitectureMessageAppend", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.AppendMessage(ctx, projectID, role, content, meta)
		return e
	})
	return res, err
}

// DecisionsList mengembalikan keputusan arsitektur proyek (filter status opsional).
func (a *App) DecisionsList(projectID, status string) (res []architecture.Decision, err error) {
	err = a.protectedArchitecture("DecisionsList", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.ListDecisions(ctx, projectID, status)
		return e
	})
	return res, err
}

// DecisionsCreate membuat keputusan arsitektur draft dengan kode ADR berurutan.
func (a *App) DecisionsCreate(projectID string, input architecture.DecisionInput) (res architecture.Decision, err error) {
	err = a.protectedArchitecture("DecisionsCreate", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.CreateDecision(ctx, projectID, input)
		return e
	})
	return res, err
}

// DecisionsUpdate mengubah konten keputusan non-locked (version+1).
func (a *App) DecisionsUpdate(projectID, id string, input architecture.DecisionUpdateInput) (res architecture.Decision, err error) {
	err = a.protectedArchitecture("DecisionsUpdate", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.UpdateDecision(ctx, projectID, id, input)
		return e
	})
	return res, err
}

// DecisionsSetStatus menjalankan transisi status keputusan (approve/lock/supersede).
func (a *App) DecisionsSetStatus(projectID, id, status string) (res architecture.Decision, err error) {
	err = a.protectedArchitecture("DecisionsSetStatus", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.SetDecisionStatus(ctx, projectID, id, status)
		return e
	})
	return res, err
}

// DecisionsUnlock membuka keputusan locked → approved secara eksplisit (diaudit).
func (a *App) DecisionsUnlock(projectID, id string) (res architecture.Decision, err error) {
	err = a.protectedArchitecture("DecisionsUnlock", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.UnlockDecision(ctx, projectID, id)
		return e
	})
	return res, err
}

// DecisionsCompare membandingkan 2–5 keputusan secara field-wise.
func (a *App) DecisionsCompare(projectID string, ids []string) (res architecture.DecisionComparison, err error) {
	err = a.protectedArchitecture("DecisionsCompare", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.CompareDecisions(ctx, projectID, ids)
		return e
	})
	return res, err
}

// DecisionsDelete menghapus keputusan non-locked.
func (a *App) DecisionsDelete(projectID, id string) (err error) {
	return a.protectedArchitecture("DecisionsDelete", func(ctx context.Context, svc *architecture.Service) error {
		return svc.DeleteDecision(ctx, projectID, id)
	})
}

// ArchitectureExport mengekspor arsitektur proyek ke Markdown atau JSON.
func (a *App) ArchitectureExport(projectID, format string) (res architecture.ExportResult, err error) {
	err = a.protectedArchitecture("ArchitectureExport", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.ExportArchitecture(ctx, projectID, format)
		return e
	})
	return res, err
}

// ArchitectureExportSave mengekspor arsitektur lalu menyimpannya ke file lewat
// dialog simpan. Mengembalikan path ("" bila dibatalkan).
func (a *App) ArchitectureExportSave(projectID, format string) (res string, err error) {
	err = a.protectedArchitecture("ArchitectureExportSave", func(ctx context.Context, svc *architecture.Service) error {
		out, e := svc.ExportArchitecture(ctx, projectID, format)
		if e != nil {
			return e
		}
		filters := []runtime.FileFilter{{DisplayName: "Export Arsitektur", Pattern: "*" + filepath.Ext(out.Filename)}}
		target, e := a.saveFileDialog("Simpan Export Arsitektur", out.Filename, filters)
		if e != nil {
			return e
		}
		if strings.TrimSpace(target) == "" {
			res = ""
			return nil
		}
		if e := os.WriteFile(target, []byte(out.Content), 0o600); e != nil {
			return apperr.Wrap(apperr.CodeExportInvalid, "Gagal menulis file export arsitektur.", e)
		}
		res = target
		return nil
	})
	return res, err
}

// ArchitectureDocumentsGet mengembalikan ketiga dokumen arsitektur proyek.
func (a *App) ArchitectureDocumentsGet(projectID string) (res []architecture.Document, err error) {
	err = a.protectedArchitecture("ArchitectureDocumentsGet", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.GetDocuments(ctx, projectID)
		return e
	})
	return res, err
}

// ArchitectureDocumentMessagesList mengembalikan chat revisi satu tab dokumen.
func (a *App) ArchitectureDocumentMessagesList(projectID, tab string) (res []architecture.DocumentMessage, err error) {
	err = a.protectedArchitecture("ArchitectureDocumentMessagesList", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.ListDocumentMessages(ctx, projectID, tab)
		return e
	})
	return res, err
}

// ArchitectureDocumentApprove memfinalkan dokumen (Setuju) dan menyinkronkan
// ke tabel arsitektur.
func (a *App) ArchitectureDocumentApprove(projectID, tab string) (res architecture.Document, err error) {
	err = a.protectedArchitecture("ArchitectureDocumentApprove", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.ApproveDocument(ctx, projectID, tab)
		return e
	})
	return res, err
}

// ArchitectureReset mengulang Diskusi Arsitektur dari nol untuk proyek.
func (a *App) ArchitectureReset(projectID string) (err error) {
	return a.protectedArchitecture("ArchitectureReset", func(ctx context.Context, svc *architecture.Service) error {
		return svc.ResetArchitecture(ctx, projectID)
	})
}

// ArchitectureDocumentRevise menjalankan chat revisi AI untuk satu tab dokumen.
func (a *App) ArchitectureDocumentRevise(projectID, tab, message string) (res architecture.RevisionResult, err error) {
	err = a.protectedFeatures("ArchitectureDocumentRevise", func(ctx context.Context, svc *features.Service) error {
		out, e := svc.ReviseArchitectureDocument(ctx, projectID, tab, message)
		if e != nil {
			return e
		}
		if out == nil {
			return apperr.New(apperr.CodeAppInternal, "Revisi dokumen tidak menghasilkan apa pun.")
		}
		res = *out
		return nil
	})
	return res, err
}

// ArchitectureModulesList mengembalikan modul arsitektur proyek.
func (a *App) ArchitectureModulesList(projectID string) (res []architecture.Module, err error) {
	err = a.protectedArchitecture("ArchitectureModulesList", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.ListModules(ctx, projectID)
		return e
	})
	return res, err
}

// ArchitectureModuleCreate menambah modul arsitektur.
func (a *App) ArchitectureModuleCreate(projectID string, input architecture.ModuleInput) (res architecture.Module, err error) {
	err = a.protectedArchitecture("ArchitectureModuleCreate", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.CreateModule(ctx, projectID, input)
		return e
	})
	return res, err
}

// ArchitectureModuleUpdate mengubah modul arsitektur.
func (a *App) ArchitectureModuleUpdate(projectID, id string, input architecture.ModuleInput) (res architecture.Module, err error) {
	err = a.protectedArchitecture("ArchitectureModuleUpdate", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.UpdateModule(ctx, projectID, id, input)
		return e
	})
	return res, err
}

// ArchitectureModuleDelete menghapus modul arsitektur.
func (a *App) ArchitectureModuleDelete(projectID, id string) (err error) {
	return a.protectedArchitecture("ArchitectureModuleDelete", func(ctx context.Context, svc *architecture.Service) error {
		return svc.DeleteModule(ctx, projectID, id)
	})
}

// ArchitectureDiagramsList mengembalikan diagram arsitektur proyek.
func (a *App) ArchitectureDiagramsList(projectID string) (res []architecture.Diagram, err error) {
	err = a.protectedArchitecture("ArchitectureDiagramsList", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.ListDiagrams(ctx, projectID)
		return e
	})
	return res, err
}

// ArchitectureDiagramCreate menyimpan diagram arsitektur baru.
func (a *App) ArchitectureDiagramCreate(projectID string, input architecture.DiagramInput) (res architecture.Diagram, err error) {
	err = a.protectedArchitecture("ArchitectureDiagramCreate", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.CreateDiagram(ctx, projectID, input)
		return e
	})
	return res, err
}

// ArchitectureDiagramUpdate mengubah diagram arsitektur.
func (a *App) ArchitectureDiagramUpdate(projectID, id string, input architecture.DiagramInput) (res architecture.Diagram, err error) {
	err = a.protectedArchitecture("ArchitectureDiagramUpdate", func(ctx context.Context, svc *architecture.Service) error {
		var e error
		res, e = svc.UpdateDiagram(ctx, projectID, id, input)
		return e
	})
	return res, err
}

// ArchitectureDiagramDelete menghapus diagram arsitektur.
func (a *App) ArchitectureDiagramDelete(projectID, id string) (err error) {
	return a.protectedArchitecture("ArchitectureDiagramDelete", func(ctx context.Context, svc *architecture.Service) error {
		return svc.DeleteDiagram(ctx, projectID, id)
	})
}

// --- Binding Design System (semua terproteksi) ---

// DesignTokensList mengembalikan token proyek; token bawaan di-seed bila belum ada.
func (a *App) DesignTokensList(projectID string) (res []design.Token, err error) {
	err = a.protectedDesign("DesignTokensList", func(ctx context.Context, svc *design.Service) error {
		if e := svc.EnsureDefaultTokens(ctx, projectID); e != nil {
			return e
		}
		var e error
		res, e = svc.ListTokens(ctx, projectID)
		return e
	})
	return res, err
}

// DesignTokensCreate menambah design token proyek.
func (a *App) DesignTokensCreate(projectID string, input design.TokenInput) (res design.Token, err error) {
	err = a.protectedDesign("DesignTokensCreate", func(ctx context.Context, svc *design.Service) error {
		var e error
		res, e = svc.CreateToken(ctx, projectID, input)
		return e
	})
	return res, err
}

// DesignTokensUpdate mengubah design token proyek.
func (a *App) DesignTokensUpdate(projectID, id string, input design.TokenInput) (res design.Token, err error) {
	err = a.protectedDesign("DesignTokensUpdate", func(ctx context.Context, svc *design.Service) error {
		var e error
		res, e = svc.UpdateToken(ctx, projectID, id, input)
		return e
	})
	return res, err
}

// DesignTokensDelete menghapus design token proyek.
func (a *App) DesignTokensDelete(projectID, id string) (err error) {
	return a.protectedDesign("DesignTokensDelete", func(ctx context.Context, svc *design.Service) error {
		return svc.DeleteToken(ctx, projectID, id)
	})
}

// DesignBuiltinsList mengembalikan katalog komponen bawaan untuk UI.
func (a *App) DesignBuiltinsList(projectID string) (res []design.Builtin, err error) {
	err = a.protectedDesign("DesignBuiltinsList", func(ctx context.Context, svc *design.Service) error {
		var e error
		res, e = svc.ListBuiltins(ctx, projectID)
		return e
	})
	return res, err
}

// DesignComponentsList mengembalikan komponen design system proyek.
func (a *App) DesignComponentsList(projectID string) (res []design.Component, err error) {
	err = a.protectedDesign("DesignComponentsList", func(ctx context.Context, svc *design.Service) error {
		var e error
		res, e = svc.ListComponents(ctx, projectID)
		return e
	})
	return res, err
}

// DesignComponentsCreate membuat komponen proyek baru (component_key ditetapkan backend).
func (a *App) DesignComponentsCreate(projectID string, input design.ComponentInput) (res design.Component, err error) {
	err = a.protectedDesign("DesignComponentsCreate", func(ctx context.Context, svc *design.Service) error {
		var e error
		res, e = svc.CreateComponent(ctx, projectID, input)
		return e
	})
	return res, err
}

// DesignComponentsUpdate mengubah komponen dan membuat versi baru.
func (a *App) DesignComponentsUpdate(projectID, id string, input design.ComponentUpdateInput) (res design.Component, err error) {
	err = a.protectedDesign("DesignComponentsUpdate", func(ctx context.Context, svc *design.Service) error {
		var e error
		res, e = svc.UpdateComponent(ctx, projectID, id, input)
		return e
	})
	return res, err
}

// DesignComponentsDelete menghapus komponen proyek beserta versinya.
func (a *App) DesignComponentsDelete(projectID, id string) (err error) {
	return a.protectedDesign("DesignComponentsDelete", func(ctx context.Context, svc *design.Service) error {
		return svc.DeleteComponent(ctx, projectID, id)
	})
}

// DesignComponentsCloneBuiltin menyalin komponen bawaan menjadi komponen proyek.
func (a *App) DesignComponentsCloneBuiltin(projectID, builtinKey string) (res design.Component, err error) {
	err = a.protectedDesign("DesignComponentsCloneBuiltin", func(ctx context.Context, svc *design.Service) error {
		var e error
		res, e = svc.CloneBuiltin(ctx, projectID, builtinKey)
		return e
	})
	return res, err
}

// DesignComponentVersionsList mengembalikan riwayat versi komponen (terbaru dulu).
func (a *App) DesignComponentVersionsList(projectID, componentID string) (res []design.ComponentVersion, err error) {
	err = a.protectedDesign("DesignComponentVersionsList", func(ctx context.Context, svc *design.Service) error {
		var e error
		res, e = svc.ListComponentVersions(ctx, projectID, componentID)
		return e
	})
	return res, err
}

// DesignComponentVersionsRestore membuat versi baru dari snapshot versi lama.
func (a *App) DesignComponentVersionsRestore(projectID, componentID string, version int) (res design.Component, err error) {
	err = a.protectedDesign("DesignComponentVersionsRestore", func(ctx context.Context, svc *design.Service) error {
		var e error
		res, e = svc.RestoreComponentVersion(ctx, projectID, componentID, version)
		return e
	})
	return res, err
}

// DesignPreviewHtml mengembalikan dokumen HTML galeri Design System (siap srcdoc).
func (a *App) DesignPreviewHtml(projectID string) (res string, err error) {
	err = a.protectedDesign("DesignPreviewHtml", func(ctx context.Context, svc *design.Service) error {
		var e error
		res, e = svc.PreviewHTML(ctx, projectID, "")
		return e
	})
	return res, err
}

// DesignPreviewHtmlFor mengembalikan preview yang hanya memuat komponen tertentu.
func (a *App) DesignPreviewHtmlFor(projectID, componentKey string) (res string, err error) {
	err = a.protectedDesign("DesignPreviewHtmlFor", func(ctx context.Context, svc *design.Service) error {
		var e error
		res, e = svc.PreviewHTML(ctx, projectID, componentKey)
		return e
	})
	return res, err
}

// --- Binding UI/UX Design (semua terproteksi) ---

// UiPagesList mengembalikan halaman UI proyek.
func (a *App) UiPagesList(projectID string) (res []uiux.Page, err error) {
	err = a.protectedUiUx("UiPagesList", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.ListPages(ctx, projectID)
		return e
	})
	return res, err
}

// UiPagesCreate membuat halaman baru dengan starter HTML kosong.
func (a *App) UiPagesCreate(projectID string, input uiux.PageInput) (res uiux.Page, err error) {
	err = a.protectedUiUx("UiPagesCreate", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.CreatePage(ctx, projectID, input)
		return e
	})
	return res, err
}

// UiPagesUpdate mengubah metadata halaman (nama, route, deskripsi, layout, UX flow).
func (a *App) UiPagesUpdate(projectID, id string, input uiux.PageInput) (res uiux.Page, err error) {
	err = a.protectedUiUx("UiPagesUpdate", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.UpdatePage(ctx, projectID, id, input)
		return e
	})
	return res, err
}

// UiPagesDelete menghapus halaman beserta node & versinya.
func (a *App) UiPagesDelete(projectID, id string) (err error) {
	return a.protectedUiUx("UiPagesDelete", func(ctx context.Context, svc *uiux.Service) error {
		return svc.DeletePage(ctx, projectID, id)
	})
}

// UiPageGet mengembalikan halaman lengkap: HTML terbaru, node, state, interaksi.
func (a *App) UiPageGet(projectID, id string) (res uiux.PageDetail, err error) {
	err = a.protectedUiUx("UiPageGet", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.GetPage(ctx, projectID, id)
		return e
	})
	return res, err
}

// UiPageSave menyimpan HTML halaman sebagai versi baru dan merekonsiliasi node.
func (a *App) UiPageSave(projectID, id, html, note string, allowRemoveKeys []string) (res uiux.SaveResult, err error) {
	err = a.protectedUiUx("UiPageSave", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.SavePageVersion(ctx, projectID, id, html, note, uiux.SaveOptions{AllowRemoveKeys: allowRemoveKeys})
		return e
	})
	return res, err
}

// UiPageVersionsList mengembalikan riwayat versi halaman (terbaru dulu).
func (a *App) UiPageVersionsList(projectID, pageID string) (res []uiux.Version, err error) {
	err = a.protectedUiUx("UiPageVersionsList", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.ListVersions(ctx, projectID, pageID)
		return e
	})
	return res, err
}

// UiPageVersionsRestore membuat versi baru dari snapshot versi lama.
func (a *App) UiPageVersionsRestore(projectID, pageID string, version int, note string) (res uiux.SaveResult, err error) {
	err = a.protectedUiUx("UiPageVersionsRestore", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.RestorePageVersion(ctx, projectID, pageID, version, note)
		return e
	})
	return res, err
}

// UiPagePreviewHtml mengembalikan dokumen kanvas sandbox (mode preview|inspect).
func (a *App) UiPagePreviewHtml(projectID, pageID, mode string) (res string, err error) {
	err = a.protectedUiUx("UiPagePreviewHtml", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.PreviewHTML(ctx, projectID, pageID, mode)
		return e
	})
	return res, err
}

// UiNodeStatesList mengembalikan definisi state sebuah node.
func (a *App) UiNodeStatesList(projectID, nodeID string) (res []uiux.NodeState, err error) {
	err = a.protectedUiUx("UiNodeStatesList", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.ListStates(ctx, projectID, nodeID)
		return e
	})
	return res, err
}

// UiNodeStatesCreate menambah definisi state node.
func (a *App) UiNodeStatesCreate(projectID, nodeID string, input uiux.StateInput) (res uiux.NodeState, err error) {
	err = a.protectedUiUx("UiNodeStatesCreate", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.CreateState(ctx, projectID, nodeID, input)
		return e
	})
	return res, err
}

// UiNodeStatesUpdate mengubah definisi state node.
func (a *App) UiNodeStatesUpdate(projectID, nodeID, id string, input uiux.StateInput) (res uiux.NodeState, err error) {
	err = a.protectedUiUx("UiNodeStatesUpdate", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.UpdateState(ctx, projectID, nodeID, id, input)
		return e
	})
	return res, err
}

// UiNodeStatesDelete menghapus definisi state node.
func (a *App) UiNodeStatesDelete(projectID, nodeID, id string) (err error) {
	return a.protectedUiUx("UiNodeStatesDelete", func(ctx context.Context, svc *uiux.Service) error {
		return svc.DeleteState(ctx, projectID, nodeID, id)
	})
}

// UiNodeInteractionsList mengembalikan interaksi sebuah node.
func (a *App) UiNodeInteractionsList(projectID, nodeID string) (res []uiux.Interaction, err error) {
	err = a.protectedUiUx("UiNodeInteractionsList", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.ListInteractions(ctx, projectID, nodeID)
		return e
	})
	return res, err
}

// UiNodeInteractionsCreate menambah interaksi node.
func (a *App) UiNodeInteractionsCreate(projectID, nodeID string, input uiux.InteractionInput) (res uiux.Interaction, err error) {
	err = a.protectedUiUx("UiNodeInteractionsCreate", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.CreateInteraction(ctx, projectID, nodeID, input)
		return e
	})
	return res, err
}

// UiNodeInteractionsUpdate mengubah interaksi node.
func (a *App) UiNodeInteractionsUpdate(projectID, nodeID, id string, input uiux.InteractionInput) (res uiux.Interaction, err error) {
	err = a.protectedUiUx("UiNodeInteractionsUpdate", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.UpdateInteraction(ctx, projectID, nodeID, id, input)
		return e
	})
	return res, err
}

// UiNodeInteractionsDelete menghapus interaksi node.
func (a *App) UiNodeInteractionsDelete(projectID, nodeID, id string) (err error) {
	return a.protectedUiUx("UiNodeInteractionsDelete", func(ctx context.Context, svc *uiux.Service) error {
		return svc.DeleteInteraction(ctx, projectID, nodeID, id)
	})
}

// UiNodeRelations mengembalikan relasi antarnode untuk sebuah node.
func (a *App) UiNodeRelations(nodeID string) (res []uiux.NodeRelation, err error) {
	err = a.protectedUiUx("UiNodeRelations", func(ctx context.Context, svc *uiux.Service) error {
		var e error
		res, e = svc.ListNodeRelations(ctx, nodeID)
		return e
	})
	return res, err
}

// --- Binding Debug Logs (semua terproteksi) ---

// DebugErrorsList mengembalikan log error proyek dengan filter status/severity/halaman/node.
func (a *App) DebugErrorsList(projectID string, filter debugx.ErrorFilter) (res []debugx.DebugLog, err error) {
	err = a.protectedDebugx("DebugErrorsList", func(ctx context.Context, svc *debugx.Service) error {
		var e error
		res, e = svc.ListErrors(ctx, projectID, filter)
		return e
	})
	return res, err
}

// DebugErrorSave mencatat error ke debug_logs (dedupe error open identik dalam satu jam).
func (a *App) DebugErrorSave(projectID string, input debugx.ErrorInput) (res debugx.DebugLog, err error) {
	err = a.protectedDebugx("DebugErrorSave", func(ctx context.Context, svc *debugx.Service) error {
		var e error
		res, e = svc.SaveError(ctx, projectID, input)
		return e
	})
	return res, err
}

// DebugErrorResolve mengubah status resolusi error lewat aksi eksplisit pengguna.
func (a *App) DebugErrorResolve(projectID, id, status string) (res debugx.DebugLog, err error) {
	err = a.protectedDebugx("DebugErrorResolve", func(ctx context.Context, svc *debugx.Service) error {
		var e error
		res, e = svc.SetResolution(ctx, projectID, id, status)
		return e
	})
	return res, err
}

// --- Binding Backend Wiring (semua terproteksi) ---

// ApiEndpointsList mengembalikan endpoint API proyek.
func (a *App) ApiEndpointsList(projectID string) (res []backend.Endpoint, err error) {
	err = a.protectedBackend("ApiEndpointsList", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.ListEndpoints(ctx, projectID)
		return e
	})
	return res, err
}

// ApiEndpointsCreate membuat endpoint API proyek.
func (a *App) ApiEndpointsCreate(projectID string, input backend.EndpointInput) (res backend.Endpoint, err error) {
	err = a.protectedBackend("ApiEndpointsCreate", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.CreateEndpoint(ctx, projectID, input)
		return e
	})
	return res, err
}

// ApiEndpointsUpdate mengubah endpoint draft; endpoint locked ditolak.
func (a *App) ApiEndpointsUpdate(projectID, id string, input backend.EndpointInput) (res backend.Endpoint, err error) {
	err = a.protectedBackend("ApiEndpointsUpdate", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.UpdateEndpoint(ctx, projectID, id, input)
		return e
	})
	return res, err
}

// ApiEndpointsDelete menghapus endpoint draft.
func (a *App) ApiEndpointsDelete(projectID, id string) (err error) {
	return a.protectedBackend("ApiEndpointsDelete", func(ctx context.Context, svc *backend.Service) error {
		return svc.DeleteEndpoint(ctx, projectID, id)
	})
}

// ApiEndpointsUnlock membuka kunci endpoint secara eksplisit.
func (a *App) ApiEndpointsUnlock(projectID, id string) (res backend.Endpoint, err error) {
	err = a.protectedBackend("ApiEndpointsUnlock", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.UnlockEndpoint(ctx, projectID, id)
		return e
	})
	return res, err
}

// BackendBindingsList mengembalikan binding backend proyek (filter nodeID opsional).
func (a *App) BackendBindingsList(projectID, nodeID string) (res []backend.Binding, err error) {
	err = a.protectedBackend("BackendBindingsList", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.ListBindings(ctx, projectID, nodeID)
		return e
	})
	return res, err
}

// BackendBindingsCreate membuat binding backend untuk node UI.
func (a *App) BackendBindingsCreate(projectID string, input backend.BindingInput) (res backend.Binding, err error) {
	err = a.protectedBackend("BackendBindingsCreate", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.CreateBinding(ctx, projectID, input)
		return e
	})
	return res, err
}

// BackendBindingsUpdate mengubah binding draft; binding locked ditolak.
func (a *App) BackendBindingsUpdate(projectID, id string, input backend.BindingInput) (res backend.Binding, err error) {
	err = a.protectedBackend("BackendBindingsUpdate", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.UpdateBinding(ctx, projectID, id, input)
		return e
	})
	return res, err
}

// BackendBindingsDelete menghapus binding draft.
func (a *App) BackendBindingsDelete(projectID, id string) (err error) {
	return a.protectedBackend("BackendBindingsDelete", func(ctx context.Context, svc *backend.Service) error {
		return svc.DeleteBinding(ctx, projectID, id)
	})
}

// BackendBindingsUnlock membuka kunci binding secara eksplisit.
func (a *App) BackendBindingsUnlock(projectID, id string) (res backend.Binding, err error) {
	err = a.protectedBackend("BackendBindingsUnlock", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.UnlockBinding(ctx, projectID, id)
		return e
	})
	return res, err
}

// BackendBindingGet mengembalikan binding lengkap beserta aturan validasi & response schema.
func (a *App) BackendBindingGet(projectID, id string) (res backend.BindingDetail, err error) {
	err = a.protectedBackend("BackendBindingGet", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.GetBinding(ctx, projectID, id)
		return e
	})
	return res, err
}

// DatabaseSchemaList mengembalikan skema database proyek beserta kolomnya.
func (a *App) DatabaseSchemaList(projectID string) (res []backend.Schema, err error) {
	err = a.protectedBackend("DatabaseSchemaList", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.ListSchemas(ctx, projectID)
		return e
	})
	return res, err
}

// DatabaseSchemaSave membuat atau mengubah skema database proyek.
func (a *App) DatabaseSchemaSave(projectID string, input backend.SchemaInput) (res backend.Schema, err error) {
	err = a.protectedBackend("DatabaseSchemaSave", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.SaveSchema(ctx, projectID, input)
		return e
	})
	return res, err
}

// DatabaseSchemaDelete menghapus skema database yang tidak direferensikan binding.
func (a *App) DatabaseSchemaDelete(projectID, id string) (err error) {
	return a.protectedBackend("DatabaseSchemaDelete", func(ctx context.Context, svc *backend.Service) error {
		return svc.DeleteSchema(ctx, projectID, id)
	})
}

// ValidationRulesList mengembalikan aturan validasi proyek (filter binding/endpoint opsional).
func (a *App) ValidationRulesList(projectID, bindingID, endpointID string) (res []backend.ValidationRule, err error) {
	err = a.protectedBackend("ValidationRulesList", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.ListValidationRules(ctx, projectID, bindingID, endpointID)
		return e
	})
	return res, err
}

// ValidationRulesSave membuat atau mengubah aturan validasi.
func (a *App) ValidationRulesSave(projectID string, input backend.RuleInput) (res backend.ValidationRule, err error) {
	err = a.protectedBackend("ValidationRulesSave", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.SaveValidationRule(ctx, projectID, input)
		return e
	})
	return res, err
}

// ValidationRulesDelete menghapus aturan validasi.
func (a *App) ValidationRulesDelete(projectID, id string) (err error) {
	return a.protectedBackend("ValidationRulesDelete", func(ctx context.Context, svc *backend.Service) error {
		return svc.DeleteValidationRule(ctx, projectID, id)
	})
}

// ResponseSchemasList mengembalikan response schema proyek (filter opional).
func (a *App) ResponseSchemasList(projectID, bindingID, endpointID string) (res []backend.ResponseSchema, err error) {
	err = a.protectedBackend("ResponseSchemasList", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.ListResponseSchemas(ctx, projectID, bindingID, endpointID)
		return e
	})
	return res, err
}

// ResponseSchemasSave membuat atau mengubah response schema.
func (a *App) ResponseSchemasSave(projectID string, input backend.ResponseSchemaInput) (res backend.ResponseSchema, err error) {
	err = a.protectedBackend("ResponseSchemasSave", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.SaveResponseSchema(ctx, projectID, input)
		return e
	})
	return res, err
}

// ResponseSchemasDelete menghapus response schema.
func (a *App) ResponseSchemasDelete(projectID, id string) (err error) {
	return a.protectedBackend("ResponseSchemasDelete", func(ctx context.Context, svc *backend.Service) error {
		return svc.DeleteResponseSchema(ctx, projectID, id)
	})
}

// EndpointTest menguji endpoint HTTP nyata hanya ke origin di allowlist proyek.
func (a *App) EndpointTest(projectID string, request backend.TestRequest) (res backend.TestResult, err error) {
	err = a.protectedBackend("EndpointTest", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.TestEndpoint(ctx, projectID, request)
		return e
	})
	return res, err
}

// EndpointMockOutcome mengembalikan respons tiruan (mock: true) tanpa jaringan.
func (a *App) EndpointMockOutcome(bindingID, scenario string) (res backend.TestResult, err error) {
	err = a.protectedBackend("EndpointMockOutcome", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.MockOutcome(ctx, bindingID, scenario)
		return e
	})
	return res, err
}

// ProjectAllowlistGet mengembalikan allowlist efektif endpoint tester proyek.
func (a *App) ProjectAllowlistGet(projectID string) (res []string, err error) {
	err = a.protectedBackend("ProjectAllowlistGet", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.GetAllowlist(ctx, projectID)
		return e
	})
	return res, err
}

// ProjectAllowlistUpdate mengganti allowlist endpoint tester proyek.
func (a *App) ProjectAllowlistUpdate(projectID string, allowlist []string) (res []string, err error) {
	err = a.protectedBackend("ProjectAllowlistUpdate", func(ctx context.Context, svc *backend.Service) error {
		var e error
		res, e = svc.ProjectAllowlistUpdate(ctx, projectID, allowlist)
		return e
	})
	return res, err
}

// --- Binding AI providers & models (sesi 12) ---

// AIProvidersList mengembalikan provider AI (tanpa API key).
func (a *App) AIProvidersList() (res []ai.Provider, err error) {
	err = a.protectedAI("AIProvidersList", func(ctx context.Context, svc *ai.Service) error {
		var e error
		res, e = svc.ListProviders(ctx)
		return e
	})
	return res, err
}

// AIProviderCreate menambah provider AI; API key dienkripsi DPAPI.
func (a *App) AIProviderCreate(input ai.ProviderInput) (res ai.Provider, err error) {
	err = a.protectedAI("AIProviderCreate", func(ctx context.Context, svc *ai.Service) error {
		var e error
		res, e = svc.CreateProvider(ctx, input)
		return e
	})
	return res, err
}

// AIProviderUpdate mengubah provider AI (API key kosong = pertahankan).
func (a *App) AIProviderUpdate(id string, input ai.ProviderInput) (res ai.Provider, err error) {
	err = a.protectedAI("AIProviderUpdate", func(ctx context.Context, svc *ai.Service) error {
		var e error
		res, e = svc.UpdateProvider(ctx, id, input)
		return e
	})
	return res, err
}

// AIProviderDelete menghapus provider AI.
func (a *App) AIProviderDelete(id string) (err error) {
	return a.protectedAI("AIProviderDelete", func(ctx context.Context, svc *ai.Service) error {
		return svc.DeleteProvider(ctx, id)
	})
}

// AIProviderClearKey menghapus API key tersimpan.
func (a *App) AIProviderClearKey(id string) (res ai.Provider, err error) {
	err = a.protectedAI("AIProviderClearKey", func(ctx context.Context, svc *ai.Service) error {
		var e error
		res, e = svc.ClearProviderKey(ctx, id)
		return e
	})
	return res, err
}

// AIProviderTest menguji koneksi provider & menyimpan health.
func (a *App) AIProviderTest(id string) (res ai.TestResult, err error) {
	err = a.protectedAI("AIProviderTest", func(ctx context.Context, svc *ai.Service) error {
		var e error
		res, e = svc.TestProvider(ctx, id)
		return e
	})
	return res, err
}

// AIProviderModels mengambil daftar model dari provider (bila didukung).
func (a *App) AIProviderModels(id string) (res []ai.ProviderModel, err error) {
	err = a.protectedAI("AIProviderModels", func(ctx context.Context, svc *ai.Service) error {
		var e error
		res, e = svc.ListProviderModels(ctx, id)
		return e
	})
	return res, err
}

// AIModelsList mengembalikan model AI (semua atau per provider).
func (a *App) AIModelsList(providerID string) (res []ai.Model, err error) {
	err = a.protectedAI("AIModelsList", func(ctx context.Context, svc *ai.Service) error {
		var e error
		res, e = svc.ListModels(ctx, providerID)
		return e
	})
	return res, err
}

// AIModelCreate menambah model AI.
func (a *App) AIModelCreate(input ai.ModelInput) (res ai.Model, err error) {
	err = a.protectedAI("AIModelCreate", func(ctx context.Context, svc *ai.Service) error {
		var e error
		res, e = svc.CreateModel(ctx, input)
		return e
	})
	return res, err
}

// AIModelUpdate mengubah model AI.
func (a *App) AIModelUpdate(id string, input ai.ModelInput) (res ai.Model, err error) {
	err = a.protectedAI("AIModelUpdate", func(ctx context.Context, svc *ai.Service) error {
		var e error
		res, e = svc.UpdateModel(ctx, id, input)
		return e
	})
	return res, err
}

// AIModelDelete menghapus model AI.
func (a *App) AIModelDelete(id string) (err error) {
	return a.protectedAI("AIModelDelete", func(ctx context.Context, svc *ai.Service) error {
		return svc.DeleteModel(ctx, id)
	})
}

// AIProjectDefaultModelGet mengembalikan model default proyek.
func (a *App) AIProjectDefaultModelGet(projectID string) (res ai.ProjectDefaultModel, err error) {
	err = a.protectedAI("AIProjectDefaultModelGet", func(ctx context.Context, svc *ai.Service) error {
		m, e := svc.GetProjectDefaultModel(ctx, projectID)
		if e != nil {
			return e
		}
		if m != nil {
			res = ai.ProjectDefaultModel{Set: true, Model: *m}
		}
		return nil
	})
	return res, err
}

// AIProjectDefaultModelSet menetapkan model default proyek (string kosong = hapus).
func (a *App) AIProjectDefaultModelSet(projectID, modelID string) (err error) {
	return a.protectedAI("AIProjectDefaultModelSet", func(ctx context.Context, svc *ai.Service) error {
		return svc.SetProjectDefaultModel(ctx, projectID, modelID)
	})
}

// --- Binding task engine, permission & approval (sesi 13) ---

// TasksList mengembalikan daftar task proyek (terbaru lebih dulu).
func (a *App) TasksList(projectID string, filter tasks.TaskFilter) (res []tasks.Task, err error) {
	err = a.protectedTasks("TasksList", func(ctx context.Context, svc *tasks.Manager) error {
		var e error
		res, e = svc.ListTasks(ctx, projectID, filter)
		return e
	})
	return res, err
}

// TaskGet mengembalikan detail task (events, changed files, approvals).
func (a *App) TaskGet(projectID, taskID string) (res tasks.TaskDetail, err error) {
	err = a.protectedTasks("TaskGet", func(ctx context.Context, svc *tasks.Manager) error {
		var e error
		res, e = svc.GetTask(ctx, projectID, taskID)
		return e
	})
	return res, err
}

// TaskCancel membatalkan task queued/running/waiting_approval.
func (a *App) TaskCancel(projectID, taskID string) (res tasks.Task, err error) {
	err = a.protectedTasks("TaskCancel", func(ctx context.Context, svc *tasks.Manager) error {
		var e error
		res, e = svc.CancelTask(ctx, projectID, taskID)
		return e
	})
	return res, err
}

// ApprovalsPendingList mengembalikan approval pending proyek.
func (a *App) ApprovalsPendingList(projectID string) (res []permissions.Approval, err error) {
	err = a.protectedPermissions("ApprovalsPendingList", func(ctx context.Context, svc *permissions.Engine) error {
		var e error
		res, e = svc.PendingApprovals(ctx, projectID)
		return e
	})
	return res, err
}

// ApprovalDecide menyetujui/menolak approval pending milik proyek (sekali pakai,
// tercatat di audit). Approval proyek lain ditolak MF-DB-404.
func (a *App) ApprovalDecide(projectID, approvalID string, approve bool, note string) (res permissions.Approval, err error) {
	err = a.protectedPermissions("ApprovalDecide", func(ctx context.Context, svc *permissions.Engine) error {
		var e error
		res, e = svc.DecideInProject(ctx, projectID, approvalID, approve, note)
		return e
	})
	return res, err
}

// ApprovalsHistoryList mengembalikan riwayat approval proyek.
func (a *App) ApprovalsHistoryList(projectID string, filter permissions.ApprovalFilter) (res []permissions.Approval, err error) {
	err = a.protectedPermissions("ApprovalsHistoryList", func(ctx context.Context, svc *permissions.Engine) error {
		var e error
		res, e = svc.ListApprovals(ctx, projectID, filter)
		return e
	})
	return res, err
}

// AgentPolicyGet membaca policy izin proyek (max auto level).
func (a *App) AgentPolicyGet(projectID string) (res permissions.Policy, err error) {
	err = a.protectedPermissions("AgentPolicyGet", func(ctx context.Context, svc *permissions.Engine) error {
		var e error
		res, e = svc.GetPolicy(ctx, projectID)
		return e
	})
	return res, err
}

// AgentPolicySet menyimpan policy izin proyek.
func (a *App) AgentPolicySet(projectID string, policy permissions.Policy) (res permissions.Policy, err error) {
	err = a.protectedPermissions("AgentPolicySet", func(ctx context.Context, svc *permissions.Engine) error {
		var e error
		res, e = svc.SetPolicy(ctx, projectID, policy)
		return e
	})
	return res, err
}

// TerminalAllowlistGet membaca allowlist terminal efektif proyek.
func (a *App) TerminalAllowlistGet(projectID string) (res []string, err error) {
	err = a.protectedPermissions("TerminalAllowlistGet", func(ctx context.Context, svc *permissions.Engine) error {
		var e error
		res, e = svc.GetAllowlist(ctx, projectID)
		return e
	})
	return res, err
}

// TerminalAllowlistSet menyimpan allowlist terminal proyek (exact / prefix `:*`).
func (a *App) TerminalAllowlistSet(projectID string, allowlist []string) (res []string, err error) {
	err = a.protectedPermissions("TerminalAllowlistSet", func(ctx context.Context, svc *permissions.Engine) error {
		var e error
		res, e = svc.SetAllowlist(ctx, projectID, allowlist)
		return e
	})
	return res, err
}

// AiUsageSummary merangkum pemakaian token & biaya proyek.
func (a *App) AiUsageSummary(projectID string) (res tasks.UsageSummary, err error) {
	err = a.protectedTasks("AiUsageSummary", func(ctx context.Context, svc *tasks.Manager) error {
		var e error
		res, e = svc.UsageSummary(ctx, projectID)
		return e
	})
	return res, err
}

// --- Binding fitur AI di menu 2–5 & AI Fix Workflow (sesi 14) ---

// AiFeaturesStatus mengembalikan kesiapan AI proyek (provider/model/default,
// versi design system) untuk state tombol AI di UI.
func (a *App) AiFeaturesStatus(projectID string) (res features.Status, err error) {
	err = a.protectedFeatures("AiFeaturesStatus", func(ctx context.Context, svc *features.Service) error {
		var e error
		res, e = svc.Status(ctx, projectID)
		return e
	})
	return res, err
}

// AiProposalsList mengembalikan usulan AI proyek (dengan preview/diff).
func (a *App) AiProposalsList(projectID string, filter features.ProposalFilter) (res []features.Proposal, err error) {
	err = a.protectedFeatures("AiProposalsList", func(ctx context.Context, svc *features.Service) error {
		var e error
		res, e = svc.ListProposals(ctx, projectID, filter)
		return e
	})
	return res, err
}

// AiProposalGet mengembalikan satu usulan AI beserta preview.
func (a *App) AiProposalGet(projectID, id string) (res features.Proposal, err error) {
	err = a.protectedFeatures("AiProposalGet", func(ctx context.Context, svc *features.Service) error {
		var e error
		res, e = svc.GetProposal(ctx, projectID, id)
		return e
	})
	return res, err
}

// AiProposalApprove menyetujui usulan AI (opsional payload hasil edit) dan
// menerapkannya ke data resmi setelah validasi ulang.
func (a *App) AiProposalApprove(projectID, id string, edited map[string]any, note string) (res features.Proposal, err error) {
	err = a.protectedFeatures("AiProposalApprove", func(ctx context.Context, svc *features.Service) error {
		var e error
		res, e = svc.ApproveProposal(ctx, projectID, id, edited, note)
		return e
	})
	return res, err
}

// AiProposalReject menolak usulan AI tanpa mengubah data resmi.
func (a *App) AiProposalReject(projectID, id, note string) (res features.Proposal, err error) {
	err = a.protectedFeatures("AiProposalReject", func(ctx context.Context, svc *features.Service) error {
		var e error
		res, e = svc.RejectProposal(ctx, projectID, id, note)
		return e
	})
	return res, err
}

// AiProposalPreviewHtml mengembalikan dokumen preview sandbox untuk usulan
// halaman UI sebelum disetujui.
func (a *App) AiProposalPreviewHtml(projectID, id string) (res string, err error) {
	err = a.protectedFeatures("AiProposalPreviewHtml", func(ctx context.Context, svc *features.Service) error {
		var e error
		res, e = svc.ProposalPreviewHTML(ctx, projectID, id)
		return e
	})
	return res, err
}

// IdeaAiGenerate menjalankan aksi AI The Idea (analyze/refine/missing/stories/
// criteria/document); draft selalu berstatus draft source ai.
func (a *App) IdeaAiGenerate(projectID string, request features.IdeaAiRequest) (res features.GenerationResult, err error) {
	err = a.protectedFeatures("IdeaAiGenerate", func(ctx context.Context, svc *features.Service) error {
		out, e := svc.IdeaAiGenerate(ctx, projectID, request)
		if e != nil {
			return e
		}
		if out != nil {
			res = *out
		}
		return nil
	})
	return res, err
}

// ArchitectureChatSend mengirim pesan chat, membalas lewat AI streaming, dan
// menyimpan pesan pengguna + balasan assistant ke architecture_chats.
func (a *App) ArchitectureChatSend(projectID, content string) (res features.ChatResult, err error) {
	err = a.protectedFeatures("ArchitectureChatSend", func(ctx context.Context, svc *features.Service) error {
		out, e := svc.ChatSend(ctx, projectID, content)
		if e != nil {
			return e
		}
		if out != nil {
			res = *out
		}
		return nil
	})
	return res, err
}

// ArchitectureAiGenerate menghasilkan usulan keputusan atau diagram arsitektur.
func (a *App) ArchitectureAiGenerate(projectID string, request features.ArchitectureAiRequest) (res features.GenerationResult, err error) {
	err = a.protectedFeatures("ArchitectureAiGenerate", func(ctx context.Context, svc *features.Service) error {
		out, e := svc.ArchitectureAiGenerate(ctx, projectID, request)
		if e != nil {
			return e
		}
		if out != nil {
			res = *out
		}
		return nil
	})
	return res, err
}

// DesignAiPatch meminta usulan patch token/komponen Design System.
func (a *App) DesignAiPatch(projectID string, request features.DesignAiRequest) (res features.GenerationResult, err error) {
	err = a.protectedFeatures("DesignAiPatch", func(ctx context.Context, svc *features.Service) error {
		out, e := svc.DesignAiPatch(ctx, projectID, request)
		if e != nil {
			return e
		}
		if out != nil {
			res = *out
		}
		return nil
	})
	return res, err
}

// UiUxAiGenerate menjalankan aksi AI UI/UX (generate/modify page, suggest UX).
func (a *App) UiUxAiGenerate(projectID string, request features.UiPageAiRequest) (res features.GenerationResult, err error) {
	err = a.protectedFeatures("UiUxAiGenerate", func(ctx context.Context, svc *features.Service) error {
		out, e := svc.UiUxAiGenerate(ctx, projectID, request)
		if e != nil {
			return e
		}
		if out != nil {
			res = *out
		}
		return nil
	})
	return res, err
}

// BackendAiBindingDraft meminta usulan binding backend untuk node terpilih.
func (a *App) BackendAiBindingDraft(projectID string, request features.BindingAiRequest) (res features.GenerationResult, err error) {
	err = a.protectedFeatures("BackendAiBindingDraft", func(ctx context.Context, svc *features.Service) error {
		out, e := svc.BindingAiDraft(ctx, projectID, request)
		if e != nil {
			return e
		}
		if out != nil {
			res = *out
		}
		return nil
	})
	return res, err
}

// DebugAiFix menjalankan AI Fix Workflow untuk satu error (tidak pernah
// auto-resolve error).
func (a *App) DebugAiFix(projectID, errorID string) (res features.FixResult, err error) {
	err = a.protectedFeatures("DebugAiFix", func(ctx context.Context, svc *features.Service) error {
		out, e := svc.ErrorFixAI(ctx, projectID, errorID)
		if e != nil {
			return e
		}
		if out != nil {
			res = *out
		}
		return nil
	})
	return res, err
}

// --- Binding Git integration & MyFlow Versioning (sesi 15) ---

// GitDetect memeriksa apakah folder workspace proyek merupakan repositori Git.
func (a *App) GitDetect(projectID string) (res gitx.RepoStatus, err error) {
	err = a.protectedGit("GitDetect", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.Detect(ctx, projectID)
		return e
	})
	return res, err
}

// GitInit menginisialisasi repositori Git (branch main) di folder workspace.
func (a *App) GitInit(projectID string) (res gitx.RepoStatus, err error) {
	err = a.protectedGit("GitInit", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.Init(ctx, projectID)
		return e
	})
	return res, err
}

// GitStatus mengembalikan status repositori workspace proyek.
func (a *App) GitStatus(projectID string) (res gitx.RepoStatus, err error) {
	err = a.protectedGit("GitStatus", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.Status(ctx, projectID)
		return e
	})
	return res, err
}

// GitBranches mengembalikan daftar branch lokal repositori.
func (a *App) GitBranches(projectID string) (res []gitx.Branch, err error) {
	err = a.protectedGit("GitBranches", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.Branches(ctx, projectID)
		return e
	})
	return res, err
}

// GitBranchCreate membuat branch lokal baru.
func (a *App) GitBranchCreate(projectID, name string) (res gitx.Branch, err error) {
	err = a.protectedGit("GitBranchCreate", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.CreateBranch(ctx, projectID, name)
		return e
	})
	return res, err
}

// GitCheckout berpindah branch (menolak working tree kotor kecuali force).
func (a *App) GitCheckout(projectID, name string, force bool) (res gitx.RepoStatus, err error) {
	err = a.protectedGit("GitCheckout", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.Checkout(ctx, projectID, name, force)
		return e
	})
	return res, err
}

// GitCommits mengembalikan riwayat commit repositori.
func (a *App) GitCommits(projectID string, limit int, ref string) (res []gitx.Commit, err error) {
	err = a.protectedGit("GitCommits", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.Commits(ctx, projectID, limit, ref)
		return e
	})
	return res, err
}

// GitDiff mengembalikan unified diff (opsional staged dan satu path).
func (a *App) GitDiff(projectID, ref string, staged bool, path string) (res gitx.DiffResult, err error) {
	err = a.protectedGit("GitDiff", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.Diff(ctx, projectID, ref, staged, path)
		return e
	})
	return res, err
}

// GitStage menambahkan path ke index Git.
func (a *App) GitStage(projectID string, paths []string) (res gitx.RepoStatus, err error) {
	err = a.protectedGit("GitStage", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.Stage(ctx, projectID, paths)
		return e
	})
	return res, err
}

// GitUnstage mengeluarkan path dari index Git tanpa menyentuh file.
func (a *App) GitUnstage(projectID string, paths []string) (res gitx.RepoStatus, err error) {
	err = a.protectedGit("GitUnstage", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.Unstage(ctx, projectID, paths)
		return e
	})
	return res, err
}

// GitCommit membuat commit dari perubahan yang sudah di-stage.
func (a *App) GitCommit(projectID, message string) (res gitx.CommitResult, err error) {
	err = a.protectedGit("GitCommit", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.Commit(ctx, projectID, message)
		return e
	})
	return res, err
}

// GitRevert membatalkan satu commit (protected action lewat approval engine).
func (a *App) GitRevert(projectID, commitHash string) (res gitx.RevertResult, err error) {
	err = a.protectedGit("GitRevert", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.Revert(ctx, projectID, commitHash)
		return e
	})
	return res, err
}

// GitTagCreate membuat tag pada HEAD.
func (a *App) GitTagCreate(projectID, name, message string) (res gitx.Tag, err error) {
	err = a.protectedGit("GitTagCreate", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.CreateTag(ctx, projectID, name, message)
		return e
	})
	return res, err
}

// GitMerge menggabungkan branch lain ke branch aktif (konflik dikembalikan).
func (a *App) GitMerge(projectID, branch, strategy string) (res gitx.MergeResult, err error) {
	err = a.protectedGit("GitMerge", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.Merge(ctx, projectID, branch, strategy)
		return e
	})
	return res, err
}

// GitConflicts mengembalikan daftar file konflik (unmerged).
func (a *App) GitConflicts(projectID string) (res []string, err error) {
	err = a.protectedGit("GitConflicts", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.Conflicts(ctx, projectID)
		return e
	})
	return res, err
}

// SnapshotsList mengembalikan daftar snapshot proyek (terbaru dulu).
func (a *App) SnapshotsList(projectID string, limit int) (res []versioning.Snapshot, err error) {
	err = a.protectedVersioning("SnapshotsList", func(ctx context.Context, svc *versioning.Service) error {
		var e error
		res, e = svc.ListSnapshots(ctx, projectID, limit)
		return e
	})
	return res, err
}

// SnapshotCreate membuat snapshot JSON entitas spesifikasi proyek.
func (a *App) SnapshotCreate(projectID, note string) (res versioning.Snapshot, err error) {
	err = a.protectedVersioning("SnapshotCreate", func(ctx context.Context, svc *versioning.Service) error {
		var e error
		res, e = svc.CreateSnapshot(ctx, projectID, note)
		return e
	})
	return res, err
}

// SnapshotGet mengembalikan metadata + payload JSON satu snapshot.
func (a *App) SnapshotGet(projectID, id string) (res versioning.Snapshot, err error) {
	err = a.protectedVersioning("SnapshotGet", func(ctx context.Context, svc *versioning.Service) error {
		var e error
		res, e = svc.GetSnapshot(ctx, projectID, id)
		return e
	})
	return res, err
}

// SnapshotDiff membandingkan dua snapshot proyek.
func (a *App) SnapshotDiff(projectID, fromID, toID string) (res versioning.SnapshotDiff, err error) {
	err = a.protectedVersioning("SnapshotDiff", func(ctx context.Context, svc *versioning.Service) error {
		var e error
		res, e = svc.DiffSnapshots(ctx, projectID, fromID, toID)
		return e
	})
	return res, err
}

// SnapshotRestore memulihkan proyek ke snapshot (protected action lewat approval).
func (a *App) SnapshotRestore(projectID, id string) (res versioning.RestoreResult, err error) {
	err = a.protectedVersioning("SnapshotRestore", func(ctx context.Context, svc *versioning.Service) error {
		var e error
		res, e = svc.RestoreSnapshot(ctx, projectID, id)
		return e
	})
	return res, err
}

// --- Binding Native Agent & Task Coordinator (sesi 16) ---

// AgentEnginesList mengembalikan engine agent terdaftar beserta capabilities jujur.
func (a *App) AgentEnginesList() (res []agent.Capabilities, err error) {
	err = a.protectedAgent("AgentEnginesList", func(ctx context.Context, svc *agent.Coordinator) error {
		res = svc.Engines()
		return nil
	})
	return res, err
}

// AgentTaskStart membuat task agent queued dan menjalankannya secara asynchronous.
func (a *App) AgentTaskStart(projectID string, input agent.AgentTaskInput) (res tasks.Task, err error) {
	err = a.protectedAgent("AgentTaskStart", func(ctx context.Context, svc *agent.Coordinator) error {
		var e error
		res, e = svc.StartAgentTask(ctx, projectID, input)
		return e
	})
	return res, err
}

// AgentTaskEvents mengembalikan event task agent dengan seq > afterSeq.
func (a *App) AgentTaskEvents(projectID, taskID string, afterSeq int) (res []tasks.TaskEvent, err error) {
	err = a.protectedAgent("AgentTaskEvents", func(ctx context.Context, svc *agent.Coordinator) error {
		var e error
		res, e = svc.TaskEvents(ctx, projectID, taskID, afterSeq)
		return e
	})
	return res, err
}

// GitTaskBranchCreate membuat & berpindah ke branch myflow/task-{taskID} dari working tree bersih.
func (a *App) GitTaskBranchCreate(projectID, taskID string) (res gitx.Branch, err error) {
	err = a.protectedGit("GitTaskBranchCreate", func(ctx context.Context, svc *gitx.Service) error {
		var e error
		res, e = svc.CreateTaskBranch(ctx, projectID, taskID)
		return e
	})
	return res, err
}

// --- Binding MCP Server, Local API & OpenCode Adapter (sesi 17) ---

// McpStatus mengembalikan status server MCP (opt-in, 127.0.0.1:port).
func (a *App) McpStatus() (res mcp.Status, err error) {
	err = a.protectedMCP("McpStatus", func(ctx context.Context, svc *mcp.Service) error {
		var e error
		res, e = svc.Status(ctx)
		return e
	})
	return res, err
}

// McpEnable mengaktifkan MCP server (protected action: konfirmasi UI + audit).
// port <= 0 memakai port terkonfigurasi.
func (a *App) McpEnable(port int) (res mcp.Status, err error) {
	err = a.protectedMCP("McpEnable", func(ctx context.Context, svc *mcp.Service) error {
		var e error
		res, e = svc.Enable(ctx, port)
		return e
	})
	return res, err
}

// McpDisable menonaktifkan MCP server.
func (a *App) McpDisable() (res mcp.Status, err error) {
	err = a.protectedMCP("McpDisable", func(ctx context.Context, svc *mcp.Service) error {
		var e error
		res, e = svc.Disable(ctx)
		return e
	})
	return res, err
}

// McpSetPort mengubah port MCP (saat server nonaktif).
func (a *App) McpSetPort(port int) (res mcp.Status, err error) {
	err = a.protectedMCP("McpSetPort", func(ctx context.Context, svc *mcp.Service) error {
		var e error
		res, e = svc.SetPort(ctx, port)
		return e
	})
	return res, err
}

// McpTokenGenerate membuat token MCP acak 32 byte; token asli dikembalikan
// SATU KALI lalu hanya tersimpan sebagai hash DB + DPAPI.
func (a *App) McpTokenGenerate(input mcp.TokenInput) (res mcp.TokenGenerated, err error) {
	err = a.protectedMCP("McpTokenGenerate", func(ctx context.Context, svc *mcp.Service) error {
		var e error
		res, e = svc.GenerateToken(ctx, input)
		return e
	})
	return res, err
}

// McpPermissionsList mengembalikan daftar token/scope MCP (tanpa rahasia).
func (a *App) McpPermissionsList() (res []mcp.PermissionView, err error) {
	err = a.protectedMCP("McpPermissionsList", func(ctx context.Context, svc *mcp.Service) error {
		var e error
		res, e = svc.ListPermissions(ctx)
		return e
	})
	return res, err
}

// McpPermissionsSet mengubah label, scope, dan project scope token MCP.
func (a *App) McpPermissionsSet(input mcp.PermissionUpdate) (res mcp.PermissionView, err error) {
	err = a.protectedMCP("McpPermissionsSet", func(ctx context.Context, svc *mcp.Service) error {
		var e error
		res, e = svc.SetPermission(ctx, input)
		return e
	})
	return res, err
}

// McpTokenRevoke mencabut token MCP.
func (a *App) McpTokenRevoke(id string) (err error) {
	return a.protectedMCP("McpTokenRevoke", func(ctx context.Context, svc *mcp.Service) error {
		return svc.RevokeToken(ctx, id)
	})
}

// LocalApiStatus mengembalikan status Local API (opt-in, 127.0.0.1).
func (a *App) LocalApiStatus() (res localapi.Status, err error) {
	err = a.protectedLocalAPI("LocalApiStatus", func(ctx context.Context, svc *localapi.Service) error {
		var e error
		res, e = svc.Status(ctx)
		return e
	})
	return res, err
}

// LocalApiEnable mengaktifkan Local API (protected action: konfirmasi UI + audit).
func (a *App) LocalApiEnable(port int) (res localapi.Status, err error) {
	err = a.protectedLocalAPI("LocalApiEnable", func(ctx context.Context, svc *localapi.Service) error {
		var e error
		res, e = svc.Enable(ctx, port)
		return e
	})
	return res, err
}

// LocalApiDisable menonaktifkan Local API.
func (a *App) LocalApiDisable() (res localapi.Status, err error) {
	err = a.protectedLocalAPI("LocalApiDisable", func(ctx context.Context, svc *localapi.Service) error {
		var e error
		res, e = svc.Disable(ctx)
		return e
	})
	return res, err
}

// LocalApiSetPort mengubah port Local API (saat nonaktif).
func (a *App) LocalApiSetPort(port int) (res localapi.Status, err error) {
	err = a.protectedLocalAPI("LocalApiSetPort", func(ctx context.Context, svc *localapi.Service) error {
		var e error
		res, e = svc.SetPort(ctx, port)
		return e
	})
	return res, err
}

// LocalApiTokenGenerate membuat token Local API (ditampilkan sekali).
func (a *App) LocalApiTokenGenerate(input localapi.TokenInput) (res localapi.TokenGenerated, err error) {
	err = a.protectedLocalAPI("LocalApiTokenGenerate", func(ctx context.Context, svc *localapi.Service) error {
		var e error
		res, e = svc.GenerateToken(ctx, input)
		return e
	})
	return res, err
}

// LocalApiTokensList mengembalikan daftar token Local API (tanpa rahasia).
func (a *App) LocalApiTokensList() (res []localapi.TokenView, err error) {
	err = a.protectedLocalAPI("LocalApiTokensList", func(ctx context.Context, svc *localapi.Service) error {
		var e error
		res, e = svc.ListTokens(ctx)
		return e
	})
	return res, err
}

// LocalApiTokenRevoke mencabut token Local API.
func (a *App) LocalApiTokenRevoke(id string) (err error) {
	return a.protectedLocalAPI("LocalApiTokenRevoke", func(ctx context.Context, svc *localapi.Service) error {
		return svc.RevokeToken(ctx, id)
	})
}

// OpenCodeStatus mengembalikan status ketersediaan OpenCode Adapter secara jujur.
func (a *App) OpenCodeStatus() (res opencode.Status, err error) {
	err = a.protectedOpenCode("OpenCodeStatus", func(ctx context.Context, svc *opencode.Engine) error {
		var e error
		res, e = svc.Status(ctx)
		return e
	})
	return res, err
}

// OpenCodeSetEnabled mengubah feature flag experimental.opencode.enabled.
func (a *App) OpenCodeSetEnabled(enabled bool) (res opencode.Status, err error) {
	err = a.protectedOpenCode("OpenCodeSetEnabled", func(ctx context.Context, svc *opencode.Engine) error {
		var e error
		res, e = svc.SetEnabled(ctx, enabled)
		return e
	})
	return res, err
}

// --- Binding Backup & Restore (sesi 18) ---

// saveFileDialog membuka dialog simpan file (dapat diganti hook test).
func (a *App) saveFileDialog(title, defaultFilename string, filters []runtime.FileFilter) (string, error) {
	if a.saveDialog != nil {
		return a.saveDialog(defaultFilename, filters)
	}
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx == nil || ctx.Value("events") == nil {
		return "", apperr.New(apperr.CodeAppInternal, "Dialog file hanya tersedia pada aplikasi desktop.")
	}
	return runtime.SaveFileDialog(ctx, runtime.SaveDialogOptions{
		Title:                title,
		DefaultFilename:      defaultFilename,
		Filters:              filters,
		CanCreateDirectories: true,
	})
}

// openFileDialog membuka dialog pilih file (dapat diganti hook test).
func (a *App) openFileDialog(title string, filters []runtime.FileFilter) (string, error) {
	if a.openDialog != nil {
		return a.openDialog(title, filters)
	}
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx == nil || ctx.Value("events") == nil {
		return "", apperr.New(apperr.CodeAppInternal, "Dialog file hanya tersedia pada aplikasi desktop.")
	}
	return runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{
		Title:   title,
		Filters: filters,
	})
}

var dbFileFilters = []runtime.FileFilter{{DisplayName: "Database MyFlow (*.db)", Pattern: "*.db"}}
var importFileFilters = []runtime.FileFilter{{DisplayName: "Export MyFlow (*.json, *.zip)", Pattern: "*.json;*.zip"}}

// ExportProject mengekspor bagian proyek ke format terpilih, meminta lokasi
// simpan melalui dialog, lalu menulis file. Mengembalikan path hasil ("" bila
// pengguna membatalkan dialog).
func (a *App) ExportProject(projectID string, sections []string, format string) (res string, err error) {
	err = a.protectedExport("ExportProject", func(ctx context.Context, svc *exportx.Service) error {
		built, e := svc.Build(ctx, exportx.ExportRequest{ProjectID: projectID, Sections: sections, Format: format})
		if e != nil {
			return e
		}
		ext := filepath.Ext(built.FileName)
		filters := []runtime.FileFilter{{DisplayName: "Export", Pattern: "*" + ext}}
		target, e := a.saveFileDialog("Simpan Export Proyek", built.FileName, filters)
		if e != nil {
			return e
		}
		if strings.TrimSpace(target) == "" {
			res = ""
			return nil
		}
		p, e := svc.WriteExport(ctx, projectID, built, target)
		if e != nil {
			return e
		}
		res = p
		return nil
	})
	return res, err
}

// ImportProjectPreview memvalidasi file export (JSON/ZIP) tanpa mengubah DB.
// Bila sourcePath kosong, dialog pilih file dibuka lebih dulu.
func (a *App) ImportProjectPreview(sourcePath string) (res exportx.ImportPreview, err error) {
	err = a.protectedExport("ImportProjectPreview", func(ctx context.Context, svc *exportx.Service) error {
		path := strings.TrimSpace(sourcePath)
		if path == "" {
			picked, e := a.openFileDialog("Pilih File Export untuk Diimpor", importFileFilters)
			if e != nil {
				return e
			}
			if strings.TrimSpace(picked) == "" {
				return nil // dibatalkan
			}
			path = picked
		}
		p, e := svc.PreviewImport(ctx, path)
		if e != nil {
			return e
		}
		res = p
		return nil
	})
	return res, err
}

// ImportProject mengimpor file export menjadi proyek baru aktif dalam satu
// transaksi (rollback bila gagal). Bila sourcePath kosong, dialog dibuka.
func (a *App) ImportProject(sourcePath string) (res exportx.ImportResult, err error) {
	err = a.protectedExport("ImportProject", func(ctx context.Context, svc *exportx.Service) error {
		path := strings.TrimSpace(sourcePath)
		if path == "" {
			picked, e := a.openFileDialog("Pilih File Export untuk Diimpor", importFileFilters)
			if e != nil {
				return e
			}
			if strings.TrimSpace(picked) == "" {
				return nil
			}
			path = picked
		}
		r, e := svc.Import(ctx, path)
		if e != nil {
			return e
		}
		res = r
		return nil
	})
	return res, err
}

// BackupsList mengembalikan daftar backup dari manifest (terbaru lebih dulu).
func (a *App) BackupsList() (res []backup.Item, err error) {
	err = a.protectedBackup("BackupsList", func(ctx context.Context, svc *backup.Service) error {
		list, e := svc.ListBackups(ctx)
		if e != nil {
			return e
		}
		res = list
		return nil
	})
	return res, err
}

// BackupCreate membuat backup manual sekarang.
func (a *App) BackupCreate() (res backup.Item, err error) {
	err = a.protectedBackup("BackupCreate", func(ctx context.Context, svc *backup.Service) error {
		item, e := svc.CreateBackup(ctx, backup.KindManual)
		if e != nil {
			return e
		}
		res = item
		return nil
	})
	return res, err
}

// BackupDelete menghapus satu file backup (wajib confirm=true).
func (a *App) BackupDelete(fileName string, confirm bool) (err error) {
	return a.protectedBackup("BackupDelete", func(ctx context.Context, svc *backup.Service) error {
		return svc.DeleteBackup(ctx, fileName, confirm)
	})
}

// BackupPickFile membuka dialog pilih file backup (.db) untuk divalidasi/direstore.
func (a *App) BackupPickFile() (res string, err error) {
	err = a.protectedBackup("BackupPickFile", func(ctx context.Context, _ *backup.Service) error {
		picked, e := a.openFileDialog("Pilih File Backup", dbFileFilters)
		if e != nil {
			return e
		}
		res = picked
		return nil
	})
	return res, err
}

// BackupValidate memvalidasi file backup read-only (integrity_check, versi
// schema, ringkasan proyek) tanpa mengubah apa pun.
func (a *App) BackupValidate(path string) (res backup.Validation, err error) {
	err = a.protectedBackup("BackupValidate", func(ctx context.Context, svc *backup.Service) error {
		v, e := svc.ValidateBackup(ctx, path)
		if e != nil {
			return e
		}
		res = v
		return nil
	})
	return res, err
}

// BackupRestore memulihkan database dari file backup. confirm wajib berisi
// jumlah proyek backup. Setelah sukses sesi berakhir (wajib login ulang).
func (a *App) BackupRestore(path, confirm string) (res backup.RestoreResult, err error) {
	err = a.protectedBackup("BackupRestore", func(ctx context.Context, svc *backup.Service) error {
		r, e := svc.RestoreBackup(ctx, path, confirm)
		if e != nil {
			return e
		}
		res = r
		return nil
	})
	return res, err
}

// BackupSettingsGet mengembalikan pengaturan auto backup.
func (a *App) BackupSettingsGet() (res backup.Settings, err error) {
	err = a.protectedBackup("BackupSettingsGet", func(ctx context.Context, svc *backup.Service) error {
		st, e := svc.SettingsGet(ctx)
		if e != nil {
			return e
		}
		res = st
		return nil
	})
	return res, err
}

// BackupSettingsSet menyimpan pengaturan auto backup (on/off, jadwal, retensi).
func (a *App) BackupSettingsSet(input backup.SettingsInput) (res backup.Settings, err error) {
	err = a.protectedBackup("BackupSettingsSet", func(ctx context.Context, svc *backup.Service) error {
		st, e := svc.SettingsSet(ctx, input)
		if e != nil {
			return e
		}
		res = st
		return nil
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
