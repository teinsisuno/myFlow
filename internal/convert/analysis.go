package convert

import (
	"context"
	"strings"
	"time"

	"myflow/internal/apperr"
	"myflow/internal/audit"
)

const msgCancelled = "Dibatalkan."

func stepByStep(steps []Step, step string) Step {
	for _, st := range steps {
		if st.Step == step {
			return st
		}
	}
	return Step{}
}

func (s *Service) requireAIConfigured(ctx context.Context, projectID string) error {
	if s.aiStatus == nil {
		return apperr.New(apperr.CodeAIConfig, msgAINotConfigured)
	}
	st, err := s.aiStatus.Status(ctx, projectID)
	if err != nil {
		return err
	}
	if !st.Configured {
		return apperr.New(apperr.CodeAIConfig, msgAINotConfigured)
	}
	return nil
}

// StartAnalysis memulai (atau mengulang) analisis AI untuk seluruh langkah
// kecuali workspace.
func (s *Service) StartAnalysis(ctx context.Context, projectID string) (Conversion, error) {
	projectID = strings.TrimSpace(projectID)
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
	if err := s.requireAIConfigured(ctx, projectID); err != nil {
		return Conversion{}, err
	}
	folder, err := s.projects.GetFolder(ctx, projectID)
	if err != nil {
		return Conversion{}, err
	}
	if folder == nil || stepByStep(latest.Steps, StepWorkspace).Status != StepDone {
		return Conversion{}, errInvalidConvertField("workspace", "Folder workspace proyek belum siap. Tunggu penyiapan workspace selesai.")
	}
	bg := context.Background()
	for _, step := range stepOrder[1:] {
		if err := s.setStep(bg, latest.ID, step, StepPending, nil, "", ""); err != nil {
			return Conversion{}, err
		}
	}
	if err := s.setConversionStatus(bg, latest.ID, StatusAnalyzing); err != nil {
		return Conversion{}, err
	}
	if err := audit.Log(bg, s.db, audit.Entry{
		ProjectID: projectID, Action: "convert.analysis.start",
		EntityType: "project_conversion", EntityID: latest.ID,
	}); err != nil {
		s.logWarn("gagal mencatat audit mulai analisis", "project_id", projectID, "error", err.Error())
	}
	if err := s.startRun(projectID, func(runCtx context.Context) {
		s.runAnalysis(runCtx, projectID, latest.ID)
	}); err != nil {
		return Conversion{}, err
	}
	return s.Get(ctx, projectID)
}

// runAnalysis menjalankan langkah non-workspace yang belum done/skipped secara
// berurutan lalu menetapkan status akhir konversi.
func (s *Service) runAnalysis(ctx context.Context, projectID, conversionID string) {
	bg := context.Background()
	if err := s.setConversionStatus(bg, conversionID, StatusAnalyzing); err != nil {
		s.logWarn("gagal mengatur status analyzing", "project_id", projectID, "error", err.Error())
	}
	if ctx.Err() != nil {
		s.markCancelled(projectID, conversionID)
		return
	}
	for _, step := range stepOrder[1:] {
		if ctx.Err() != nil {
			break
		}
		cur, err := s.loadConversion(bg, conversionID)
		if err != nil {
			s.logWarn("gagal memuat konversi saat analisis", "project_id", projectID, "error", err.Error())
			break
		}
		st := stepByStep(cur.Steps, step)
		if st.Status == StepDone || st.Status == StepSkipped {
			continue
		}
		if step == StepStack {
			s.runStackStep(ctx, projectID, conversionID)
			continue
		}
		s.executeAIStep(ctx, projectID, conversionID, step)
	}
	if ctx.Err() != nil {
		s.markCancelled(projectID, conversionID)
		return
	}
	s.finalizeStatus(bg, projectID, conversionID)
}

// executeAIStep menjalankan satu langkah AI: running → done/failed/cancelled.
func (s *Service) executeAIStep(ctx context.Context, projectID, conversionID, step string) {
	bg := context.Background()
	_ = s.setStep(bg, conversionID, step, StepRunning, nil, "", "")
	s.emitProgress(projectID, conversionID, step, StepRunning, "", "")
	summary, err := s.runAIStep(ctx, projectID, conversionID, step)
	if err != nil {
		if ctx.Err() != nil {
			_ = s.setStep(bg, conversionID, step, StepCancelled, nil, "", msgCancelled)
			s.emitProgress(projectID, conversionID, step, StepCancelled, "", msgCancelled)
			return
		}
		code, msg := apperr.CodeAppInternal, "Analisis langkah gagal."
		if ae := apperr.From(err); ae != nil {
			code, msg = ae.Code, ae.Message
		}
		_ = s.setStep(bg, conversionID, step, StepFailed, nil, code, msg)
		s.auditStep(projectID, conversionID, step, StepFailed)
		s.emitProgress(projectID, conversionID, step, StepFailed, code, msg)
		return
	}
	_ = s.setStep(bg, conversionID, step, StepDone, summary, "", "")
	s.auditStep(projectID, conversionID, step, StepDone)
	s.emitProgress(projectID, conversionID, step, StepDone, "", "")
}

// finalizeStatus menetapkan status akhir konversi dari status langkah AI.
func (s *Service) finalizeStatus(ctx context.Context, projectID, conversionID string) {
	conv, err := s.loadConversion(ctx, conversionID)
	if err != nil {
		return
	}
	done, skipped, failed, pending := 0, 0, 0, 0
	aiSteps := stepOrder[2:]
	for _, step := range aiSteps {
		switch stepByStep(conv.Steps, step).Status {
		case StepDone:
			done++
		case StepSkipped:
			skipped++
		case StepFailed:
			failed++
		default:
			pending++
		}
	}
	status := StatusCompleted
	switch {
	case failed > 0 && done+skipped > 0:
		status = StatusPartial
	case failed > 0:
		status = StatusFailed
	case done == 0 && skipped == len(aiSteps):
		status = StatusReady
	case pending > 0:
		status = StatusPartial
	default:
		status = StatusCompleted
	}
	_ = s.setConversionStatus(ctx, conversionID, status)
	s.emitProgress(projectID, conversionID, "", "", "", "")
}

// markCancelled menandai langkah yang masih running sebagai cancelled dan
// konversi menjadi cancelled.
func (s *Service) markCancelled(projectID, conversionID string) {
	bg := context.Background()
	if conv, err := s.loadConversion(bg, conversionID); err == nil {
		for _, st := range conv.Steps {
			if st.Status == StepRunning {
				_ = s.setStep(bg, conversionID, st.Step, StepCancelled, nil, "", msgCancelled)
				s.emitProgress(projectID, conversionID, st.Step, StepCancelled, "", msgCancelled)
			}
		}
	}
	_ = s.setConversionStatus(bg, conversionID, StatusCancelled)
	s.emitProgress(projectID, conversionID, "", "", "", "")
}

// retryAnalysisStep mengulang satu langkah non-workspace (stack atau AI) di
// latar belakang tanpa mengulang workspace.
func (s *Service) retryAnalysisStep(ctx context.Context, projectID string, latest *Conversion, step string) (Conversion, error) {
	if step != StepStack {
		if _, ok := aiStepConfigs[step]; !ok {
			return Conversion{}, errInvalidConvertField("step", "Langkah konversi tidak valid.")
		}
		if err := s.requireAIConfigured(ctx, projectID); err != nil {
			return Conversion{}, err
		}
	}
	folder, err := s.projects.GetFolder(ctx, projectID)
	if err != nil {
		return Conversion{}, err
	}
	if folder == nil || stepByStep(latest.Steps, StepWorkspace).Status != StepDone {
		return Conversion{}, errInvalidConvertField("workspace", "Folder workspace proyek belum siap. Selesaikan langkah workspace terlebih dahulu.")
	}
	bg := context.Background()
	if err := s.setStep(bg, latest.ID, step, StepRunning, nil, "", ""); err != nil {
		return Conversion{}, err
	}
	_ = s.setConversionStatus(bg, latest.ID, StatusAnalyzing)
	s.emitProgress(projectID, latest.ID, step, StepRunning, "", "")
	if err := s.startRun(projectID, func(runCtx context.Context) {
		if step == StepStack {
			if !s.runStackStep(runCtx, projectID, latest.ID) {
				return
			}
		} else {
			s.executeAIStep(runCtx, projectID, latest.ID, step)
		}
		if runCtx.Err() != nil {
			s.markCancelled(projectID, latest.ID)
			return
		}
		s.finalizeStatus(context.Background(), projectID, latest.ID)
	}); err != nil {
		return Conversion{}, err
	}
	return s.Get(ctx, projectID)
}

// Cancel membatalkan run aktif proyek (idempoten bila tidak ada run).
func (s *Service) Cancel(ctx context.Context, projectID string) (Conversion, error) {
	projectID = strings.TrimSpace(projectID)
	latest, err := s.loadLatestConversion(ctx, projectID)
	if err != nil {
		return Conversion{}, err
	}
	if latest == nil {
		return Conversion{}, errConversionNotFound()
	}
	s.runMu.Lock()
	h := s.runs[projectID]
	s.runMu.Unlock()
	if h == nil {
		return s.Get(ctx, projectID)
	}
	h.cancel()
	select {
	case <-h.done:
	case <-time.After(3 * time.Second):
	}
	// Hanya tandai cancelled bila konversi belum selesai secara alami.
	cur, err := s.loadConversion(context.Background(), latest.ID)
	if err == nil && (cur.Status == StatusPreparing || cur.Status == StatusAnalyzing) {
		s.markCancelled(projectID, latest.ID)
		_ = audit.Log(context.Background(), s.db, audit.Entry{
			ProjectID: projectID, Action: "convert.cancel",
			EntityType: "project_conversion", EntityID: latest.ID,
		})
	}
	return s.Get(ctx, projectID)
}

// RecoverInterrupted menandai konversi yang terhenti saat aplikasi ditutup
// (preparing/analyzing) sebagai failed agar bisa diulang.
func (s *Service) RecoverInterrupted(ctx context.Context) (int, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, project_id FROM project_conversions WHERE status IN ('preparing', 'analyzing')`)
	if err != nil {
		return 0, err
	}
	type row struct{ id, projectID string }
	var pending []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.projectID); err != nil {
			rows.Close()
			return 0, err
		}
		pending = append(pending, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	changed := 0
	for _, r := range pending {
		conv, err := s.loadConversion(ctx, r.id)
		if err != nil {
			continue
		}
		for _, st := range conv.Steps {
			if st.Status == StepRunning {
				_ = s.setStep(ctx, r.id, st.Step, StepFailed, nil, apperr.CodeAITaskPanic, "Terdhenti karena aplikasi ditutup.")
			}
		}
		if err := s.setConversionStatus(ctx, r.id, StatusFailed); err == nil {
			changed++
		}
	}
	return changed, nil
}

// Shutdown membatalkan semua run latar belakang dan menunggu selesai.
func (s *Service) Shutdown(ctx context.Context) {
	s.baseCancel()
	s.runMu.Lock()
	handles := make([]*runHandle, 0, len(s.runs))
	for _, h := range s.runs {
		handles = append(handles, h)
	}
	s.runMu.Unlock()
	for _, h := range handles {
		select {
		case <-h.done:
		case <-ctx.Done():
			return
		}
	}
}
