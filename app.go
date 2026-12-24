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
	"myflow/internal/architecture"
	"myflow/internal/auth"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/idea"
	"myflow/internal/knowledge"
	"myflow/internal/logging"
	"myflow/internal/projects"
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
	ideaSvc := idea.New(database, logger)
	knowledgeSvc := knowledge.New(database, projSvc, logger)
	ideaSvc.SetIndexer(knowledgeSvc)
	archSvc := architecture.New(database, logger)
	archSvc.SetIndexer(knowledgeSvc)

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
	a.initErr = nil
	a.mu.Unlock()

	logger.Info("myflow started", "db_path", cfg.DBPath)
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
	logger       *slog.Logger
}

// appServices memastikan inisialisasi berhasil dan mengembalikan service utama.
func (a *App) appServices() (*services, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.initErr != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "aplikasi gagal diinisialisasi", a.initErr)
	}
	if a.meta == nil || a.auth == nil || a.projects == nil || a.idea == nil || a.knowledge == nil || a.architecture == nil {
		return nil, apperr.New(apperr.CodeAppInternal, "aplikasi belum diinisialisasi")
	}
	return &services{
		meta: a.meta, auth: a.auth, projects: a.projects, idea: a.idea,
		knowledge: a.knowledge, architecture: a.architecture, logger: a.logger,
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

// appCtx mengembalikan context aplikasi (fallback Background).
func (a *App) appCtx() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}
