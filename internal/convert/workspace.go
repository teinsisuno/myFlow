package convert

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/gitx"
	"myflow/internal/projects"
)

// copyWorkspaceFn dapat diganti di test untuk mensimulasikan salin lambat.
var copyWorkspaceFn = copyWorkspace

func wasCancelled(ctx context.Context, err error) bool {
	return (ctx != nil && ctx.Err() != nil) || errors.Is(err, context.Canceled)
}

// markCancelledStep menandai langkah aktif dibatalkan beserta konversi dan audit.
func (s *Service) markCancelledStep(projectID, conversionID, step string) {
	bg := context.Background()
	_ = s.setStep(bg, conversionID, step, StepCancelled, nil, "", msgCancelled)
	_ = s.setConversionStatus(bg, conversionID, StatusCancelled)
	if err := audit.Log(bg, s.db, audit.Entry{
		ProjectID: projectID, Action: "convert.cancel",
		EntityType: "project_conversion", EntityID: conversionID,
		Details: map[string]any{"step": step},
	}); err != nil {
		s.logWarn("gagal mencatat audit pembatalan konversi", "project_id", projectID, "error", err.Error())
	}
	s.emitProgress(projectID, conversionID, step, StepCancelled, "", msgCancelled)
	s.emitProgress(projectID, conversionID, "", "", "", "")
}

func errInvalidConvertField(field, message string) *apperr.Error {
	return apperr.New(apperr.CodeValInvalid, message).WithDetail("field", field)
}

func convertBusyError() *apperr.Error {
	return apperr.New(apperr.CodeValInvalid, "Konversi lain sedang berjalan untuk proyek ini.").
		WithDetail("reason", "busy")
}

// withField mengganti detail field pada error validasi path agar cocok dengan
// nama field form (sourcePath/targetPath).
func withField(err error, field string) error {
	var ae *apperr.Error
	if errors.As(err, &ae) && (ae.Code == apperr.CodeFSInvalidPath || ae.Code == apperr.CodeValInvalid) {
		return ae.WithDetail("field", field)
	}
	return err
}

func (s *Service) activeRun(projectID string) bool {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	_, ok := s.runs[projectID]
	return ok
}

func (s *Service) clearRun(projectID string, h *runHandle) {
	s.runMu.Lock()
	if cur, ok := s.runs[projectID]; ok && cur == h {
		delete(s.runs, projectID)
	}
	s.runMu.Unlock()
}

// startRun menjalankan fn di goroutine dengan context yang bisa dibatalkan
// lewat runs[projectID]. Menolak bila proyek sudah punya run aktif.
func (s *Service) startRun(projectID string, fn func(ctx context.Context)) error {
	s.runMu.Lock()
	if _, ok := s.runs[projectID]; ok {
		s.runMu.Unlock()
		return convertBusyError()
	}
	runCtx, cancel := context.WithCancel(s.baseCtx)
	h := &runHandle{cancel: cancel, done: make(chan struct{})}
	s.runs[projectID] = h
	s.runMu.Unlock()

	go func() {
		defer close(h.done)
		defer s.clearRun(projectID, h)
		defer func() {
			if r := recover(); r != nil {
				s.logWarn("convert run panic", "project_id", projectID, "panic", r)
			}
		}()
		fn(runCtx)
	}()
	return nil
}

// Start memvalidasi input, membuat proyek MyFlow + konversi, lalu menjalankan
// penyiapan workspace di latar belakang. Mengembalikan segera setelah baris
// proyek + konversi terbentuk.
func (s *Service) Start(ctx context.Context, input StartInput) (StartResult, error) {
	kind := strings.ToLower(strings.TrimSpace(input.SourceKind))
	if !validSourceKind(kind) {
		return StartResult{}, errInvalidConvertField("sourceKind", "Sumber workspace tidak valid.")
	}
	input.SourceKind = kind
	input.Name = strings.TrimSpace(input.Name)
	input.Description = strings.TrimSpace(input.Description)
	input.GitURL = strings.TrimSpace(input.GitURL)
	input.GitBranch = strings.TrimSpace(input.GitBranch)
	input.SourcePath = strings.TrimSpace(input.SourcePath)
	input.TargetPath = strings.TrimSpace(input.TargetPath)

	var sourceRef string
	var detail projects.ProjectDetail
	var err error

	switch kind {
	case SourceClone:
		url, verr := gitx.ValidateCloneURL(input.GitURL)
		if verr != nil {
			return StartResult{}, verr
		}
		branch, berr := gitx.ValidateCloneBranch(input.GitBranch)
		if berr != nil {
			return StartResult{}, berr
		}
		target, terr := s.projects.ValidateFolderTarget(input.TargetPath)
		if terr != nil {
			return StartResult{}, withField(terr, "targetPath")
		}
		input.GitURL, input.GitBranch, input.TargetPath = url, branch, target
		sourceRef = url
		detail, err = s.projects.Create(ctx, projects.ProjectInput{
			Name: input.Name, Description: input.Description, TemplateKey: "blank", FolderMode: "none",
		})
		if err != nil {
			return StartResult{}, err
		}
	case SourceCopy:
		src, _, serr := s.projects.ValidateFolderSource(input.SourcePath)
		if serr != nil {
			return StartResult{}, withField(serr, "sourcePath")
		}
		target, terr := s.projects.ValidateFolderTarget(input.TargetPath)
		if terr != nil {
			return StartResult{}, withField(terr, "targetPath")
		}
		if projects.PathsOverlap(src, target) {
			return StartResult{}, errInvalidConvertField("targetPath",
				"Folder tujuan tidak boleh berada di dalam folder sumber atau sebaliknya.")
		}
		input.SourcePath, input.TargetPath = src, target
		sourceRef = src
		detail, err = s.projects.Create(ctx, projects.ProjectInput{
			Name: input.Name, Description: input.Description, TemplateKey: "blank", FolderMode: "none",
		})
		if err != nil {
			return StartResult{}, err
		}
	case SourceExisting:
		src, _, serr := s.projects.ValidateFolderSource(input.SourcePath)
		if serr != nil {
			return StartResult{}, withField(serr, "sourcePath")
		}
		input.SourcePath = src
		sourceRef = src
		detail, err = s.projects.Create(ctx, projects.ProjectInput{
			Name: input.Name, Description: input.Description, TemplateKey: "blank",
			FolderMode: "connect", FolderPath: src,
		})
		if err != nil {
			return StartResult{}, err
		}
	}

	projectID := detail.Project.ID
	s.copyDefaultModel(ctx, projectID)

	conv, err := s.newConversion(ctx, projectID, input, sourceRef)
	if err != nil {
		return StartResult{}, err
	}
	if err := s.startRun(projectID, func(runCtx context.Context) {
		s.runWorkspace(runCtx, projectID, conv.ID, input)
	}); err != nil {
		return StartResult{}, err
	}
	return StartResult{Project: detail.Project, Conversion: conv}, nil
}

// copyDefaultModel menyalin setting model default AI dari proyek lain yang
// sudah memilikinya agar proyek baru hasil Convert bisa langsung dianalisis
// tanpa mengatur ulang model di Settings.
func (s *Service) copyDefaultModel(ctx context.Context, projectID string) {
	const key = "ai.default_model_id"
	if existing, err := s.projects.GetSetting(ctx, projectID, key); err == nil && strings.TrimSpace(existing) != "" {
		return
	}
	var raw string
	err := s.db.QueryRowContext(ctx, `
		SELECT value_json FROM project_settings
		WHERE key = ? AND project_id <> ?
		ORDER BY updated_at DESC LIMIT 1`, key, projectID).Scan(&raw)
	if err != nil {
		return
	}
	var modelID string
	if json.Unmarshal([]byte(raw), &modelID) != nil || strings.TrimSpace(modelID) == "" {
		return
	}
	if err := s.projects.SetSetting(ctx, projectID, key, strings.TrimSpace(modelID)); err != nil {
		s.logWarn("gagal menyalin model default AI ke proyek convert", "project_id", projectID, "error", err.Error())
	}
}

// auditStep mencatat audit selesai/gagalnya satu langkah konversi.
func (s *Service) auditStep(projectID, conversionID, step, status string) {
	action := "convert.step.done"
	if status != StepDone && status != StepSkipped {
		action = "convert.step.failed"
	}
	if err := audit.Log(context.Background(), s.db, audit.Entry{
		ProjectID:  projectID,
		Action:     action,
		EntityType: "project_conversion",
		EntityID:   conversionID,
		Details:    map[string]any{"step": step, "status": status},
	}); err != nil {
		s.logWarn("gagal mencatat audit langkah convert", "project_id", projectID, "step", step, "error", err.Error())
	}
}

// runWorkspace adalah badan goroutine penyiapan workspace: clone/salin (atau
// pakai folder existing), marker, attach, scan, deteksi stack, lalu memicu
// analisis bila AI terkonfigurasi.
func (s *Service) runWorkspace(ctx context.Context, projectID, conversionID string, input StartInput) {
	bg := context.Background()
	emit := func(step, status, code, msg string) {
		s.emitProgress(projectID, conversionID, step, status, code, msg)
	}
	fail := func(step string, err error) {
		if wasCancelled(ctx, err) {
			s.markCancelledStep(projectID, conversionID, step)
			return
		}
		ae := apperr.From(err)
		code, msg := apperr.CodeAppInternal, "Terjadi kesalahan internal."
		if ae != nil {
			code, msg = ae.Code, ae.Message
		}
		_ = s.setStep(bg, conversionID, step, StepFailed, nil, code, msg)
		_ = s.setConversionStatus(bg, conversionID, StatusFailed)
		s.auditStep(projectID, conversionID, step, StepFailed)
		emit(step, StepFailed, code, msg)
	}
	step := StepWorkspace
	emit(step, StepRunning, "", "")

	var target string
	switch input.SourceKind {
	case SourceClone, SourceCopy:
		target = input.TargetPath
		if _, statErr := os.Lstat(target); statErr == nil {
			// Sisa percobaan sebelumnya: pakai ulang bila marker milik proyek
			// ini, selain itu hapus (path tadinya dipilih sebagai folder baru).
			if !markerBelongsToProject(target, projectID) {
				if rerr := os.RemoveAll(target); rerr != nil {
					fail(step, apperr.Wrap(apperr.CodeFSIO, "Sisa folder tujuan tidak dapat dibersihkan.", rerr))
					return
				}
			}
		}
		if _, statErr := os.Lstat(target); os.IsNotExist(statErr) {
			var err error
			if input.SourceKind == SourceClone {
				err = s.git.Clone(ctx, input.GitURL, input.GitBranch, target)
			} else {
				_, err = copyWorkspaceFn(ctx, input.SourcePath, target)
			}
			if err != nil {
				fail(step, err)
				return
			}
		}
		if err := s.projects.WriteWorkspaceMarker(projectID, input.Name, "blank", target, map[string]string{
			"sourceKind": input.SourceKind,
			"sourceRef":  input.SourceRefForMarker(),
		}); err != nil {
			_ = os.RemoveAll(target)
			fail(step, err)
			return
		}
		if _, err := s.projects.AttachPreparedFolder(bg, projectID, target); err != nil {
			_ = os.RemoveAll(target)
			fail(step, err)
			return
		}
	}

	scan, err := s.projects.ScanFolder(bg, projectID)
	if err != nil {
		if input.SourceKind != SourceExisting {
			_ = s.projects.DetachFolder(bg, projectID)
			_ = os.RemoveAll(target)
		}
		fail(step, err)
		return
	}
	if ctx.Err() != nil {
		if input.SourceKind != SourceExisting {
			_ = s.projects.DetachFolder(bg, projectID)
			_ = os.RemoveAll(target)
		}
		s.markCancelledStep(projectID, conversionID, step)
		return
	}
	summary := map[string]any{
		"files": scan.Files, "added": scan.Added, "changed": scan.Changed, "removed": scan.Removed,
	}
	_ = s.setStep(bg, conversionID, step, StepDone, summary, "", "")
	s.auditStep(projectID, conversionID, step, StepDone)
	emit(step, StepDone, "", "")

	if !s.runStackStep(bg, projectID, conversionID) {
		return
	}
	s.afterWorkspace(ctx, projectID, conversionID)
}

// SourceRefForMarker mengembalikan referensi sumber untuk ditulis ke marker
// .myflow/project.json (URL clone atau path sumber).
func (in StartInput) SourceRefForMarker() string {
	if in.SourceKind == SourceClone {
		return in.GitURL
	}
	return in.SourcePath
}

func markerBelongsToProject(target, projectID string) bool {
	raw, err := os.ReadFile(filepath.Join(target, ".myflow", "project.json"))
	if err != nil {
		return false
	}
	var meta map[string]string
	if json.Unmarshal(raw, &meta) != nil {
		return false
	}
	return meta["projectId"] == projectID
}

// runStackStep menjalankan deteksi stack deterministik; mengembalikan false
// bila langkah gagal (konversi sudah ditandai failed).
func (s *Service) runStackStep(ctx context.Context, projectID, conversionID string) bool {
	step := StepStack
	emit := func(status, code, msg string) {
		s.emitProgress(projectID, conversionID, step, status, code, msg)
	}
	_ = s.setStep(ctx, conversionID, step, StepRunning, nil, "", "")
	emit(StepRunning, "", "")
	if ctx.Err() != nil {
		s.markCancelledStep(projectID, conversionID, step)
		return false
	}
	summary, err := s.detectStack(ctx, projectID)
	if err != nil {
		if wasCancelled(ctx, err) {
			s.markCancelledStep(projectID, conversionID, step)
			return false
		}
		ae := apperr.From(err)
		code, msg := apperr.CodeAppInternal, "Gagal mendeteksi stack proyek."
		if ae != nil {
			code, msg = ae.Code, ae.Message
		}
		_ = s.setStep(context.Background(), conversionID, step, StepFailed, nil, code, msg)
		_ = s.setConversionStatus(context.Background(), conversionID, StatusFailed)
		s.auditStep(projectID, conversionID, step, StepFailed)
		emit(StepFailed, code, msg)
		return false
	}
	if ctx.Err() != nil {
		s.markCancelledStep(projectID, conversionID, step)
		return false
	}
	_ = s.setStep(ctx, conversionID, step, StepDone, summary, "", "")
	s.auditStep(projectID, conversionID, step, StepDone)
	emit(StepDone, "", "")
	return true
}

// afterWorkspace memicu analisis AI bila terkonfigurasi; bila belum, langkah
// AI ditandai skipped (MF-AI-CONFIG) dan konversi siap dianalisis nanti.
func (s *Service) afterWorkspace(ctx context.Context, projectID, conversionID string) {
	configured := false
	if s.aiStatus != nil {
		if st, err := s.aiStatus.Status(ctx, projectID); err == nil {
			configured = st.Configured
		}
	}
	if configured {
		s.runAnalysis(ctx, projectID, conversionID)
		return
	}
	const msg = "Belum ada provider/model AI yang dikonfigurasi. Atur di Settings lalu jalankan analisis."
	for _, step := range stepOrder[2:] {
		_ = s.setStep(context.Background(), conversionID, step, StepSkipped, nil, apperr.CodeAIConfig, msg)
		s.emitProgress(projectID, conversionID, step, StepSkipped, apperr.CodeAIConfig, msg)
	}
	_ = s.setConversionStatus(context.Background(), conversionID, StatusReady)
	s.emitProgress(projectID, conversionID, "", "", "", "")
}

// rescanWorkspace menjalankan ulang scan + stack + analisis untuk proyek yang
// folder aktifnya sudah ada (dipakai retry workspace).
func (s *Service) rescanWorkspace(ctx context.Context, projectID, conversionID string) {
	bg := context.Background()
	step := StepWorkspace
	s.emitProgress(projectID, conversionID, step, StepRunning, "", "")
	_ = s.setStep(bg, conversionID, step, StepRunning, nil, "", "")
	scan, err := s.projects.ScanFolder(bg, projectID)
	if err != nil {
		if wasCancelled(ctx, err) {
			s.markCancelledStep(projectID, conversionID, step)
			return
		}
		ae := apperr.From(err)
		code, msg := apperr.CodeAppInternal, "Gagal memindai folder workspace."
		if ae != nil {
			code, msg = ae.Code, ae.Message
		}
		_ = s.setStep(bg, conversionID, step, StepFailed, nil, code, msg)
		_ = s.setConversionStatus(bg, conversionID, StatusFailed)
		s.auditStep(projectID, conversionID, step, StepFailed)
		s.emitProgress(projectID, conversionID, step, StepFailed, code, msg)
		return
	}
	if ctx.Err() != nil {
		s.markCancelledStep(projectID, conversionID, step)
		return
	}
	summary := map[string]any{
		"files": scan.Files, "added": scan.Added, "changed": scan.Changed, "removed": scan.Removed,
	}
	_ = s.setStep(bg, conversionID, step, StepDone, summary, "", "")
	s.auditStep(projectID, conversionID, step, StepDone)
	s.emitProgress(projectID, conversionID, step, StepDone, "", "")
	if !s.runStackStep(bg, projectID, conversionID) {
		return
	}
	s.afterWorkspace(ctx, projectID, conversionID)
}

// Get mengembalikan konversi terbaru proyek beserta langkah & jumlah pointer.
func (s *Service) Get(ctx context.Context, projectID string) (Conversion, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return Conversion{}, errConversionNotFound()
	}
	if _, err := s.projects.Get(ctx, projectID); err != nil {
		return Conversion{}, err
	}
	latest, err := s.loadLatestConversion(ctx, projectID)
	if err != nil {
		return Conversion{}, err
	}
	if latest == nil {
		return Conversion{}, errConversionNotFound()
	}
	return *latest, nil
}

// PointersList mengembalikan pointer hasil analisis proyek (module kosong =
// semua modul).
func (s *Service) PointersList(ctx context.Context, projectID, module string) ([]Pointer, error) {
	projectID = strings.TrimSpace(projectID)
	module = strings.ToLower(strings.TrimSpace(module))
	if module != "" && !validModule(module) {
		return nil, errInvalidConvertField("module", "Modul pointer tidak valid.")
	}
	if _, err := s.projects.Get(ctx, projectID); err != nil {
		return nil, err
	}
	return s.listPointers(ctx, projectID, module)
}

// RetryStep mengulang satu langkah konversi. Task ini menangani langkah
// workspace (langkah AI ditambahkan di task analisis).
func (s *Service) RetryStep(ctx context.Context, projectID, step string) (Conversion, error) {
	projectID = strings.TrimSpace(projectID)
	step = strings.TrimSpace(step)
	if !validStep(step) {
		return Conversion{}, errInvalidConvertField("step", "Langkah konversi tidak valid.")
	}
	latest, err := s.loadLatestConversion(ctx, projectID)
	if err != nil {
		return Conversion{}, err
	}
	if latest == nil {
		return Conversion{}, errConversionNotFound()
	}
	if s.activeRun(projectID) {
		return Conversion{}, convertBusyError()
	}
	if step != StepWorkspace {
		return s.retryAnalysisStep(ctx, projectID, latest, step)
	}
	folder, err := s.projects.GetFolder(ctx, projectID)
	if err != nil {
		return Conversion{}, err
	}
	if folder != nil {
		_ = s.setConversionStatus(ctx, latest.ID, StatusPreparing)
		return s.finishRetryLaunch(ctx, projectID, latest.ID, func(runCtx context.Context) {
			s.rescanWorkspace(runCtx, projectID, latest.ID)
		})
	}
	if latest.SourceKind == SourceExisting {
		return Conversion{}, errInvalidConvertField("workspace", "Folder workspace tidak ditemukan; buat proyek baru atau hubungkan folder.")
	}
	projDetail, err := s.projects.Get(ctx, projectID)
	if err != nil {
		return Conversion{}, err
	}
	input := StartInput{
		SourceKind: latest.SourceKind,
		Name:       projDetail.Project.Name,
		GitURL:     latest.SourceRef,
		GitBranch:  latest.SourceBranch,
		SourcePath: latest.SourceRef,
		TargetPath: latest.TargetPath,
	}
	if latest.SourceKind == SourceClone {
		if _, err := gitx.ValidateCloneURL(input.GitURL); err != nil {
			return Conversion{}, err
		}
	} else if input.SourcePath == "" {
		return Conversion{}, errInvalidConvertField("sourcePath", "Path folder sumber tidak tercatat.")
	} else if _, _, err := s.projects.ValidateFolderSource(input.SourcePath); err != nil {
		return Conversion{}, withField(err, "sourcePath")
	}
	target, err := s.projects.ValidateFolderTarget(input.TargetPath)
	if err != nil {
		return Conversion{}, withField(err, "targetPath")
	}
	if input.SourceKind == SourceCopy && projects.PathsOverlap(input.SourcePath, target) {
		return Conversion{}, errInvalidConvertField("targetPath",
			"Folder tujuan tidak boleh berada di dalam folder sumber atau sebaliknya.")
	}
	input.TargetPath = target
	_ = s.setConversionStatus(ctx, latest.ID, StatusPreparing)
	_ = s.setStep(ctx, latest.ID, StepWorkspace, StepRunning, nil, "", "")
	s.emitProgress(projectID, latest.ID, StepWorkspace, StepRunning, "", "")
	return s.finishRetryLaunch(ctx, projectID, latest.ID, func(runCtx context.Context) {
		s.runWorkspace(runCtx, projectID, latest.ID, input)
	})
}

func (s *Service) finishRetryLaunch(ctx context.Context, projectID, conversionID string, fn func(ctx context.Context)) (Conversion, error) {
	if err := s.startRun(projectID, fn); err != nil {
		return Conversion{}, err
	}
	return s.Get(ctx, projectID)
}
