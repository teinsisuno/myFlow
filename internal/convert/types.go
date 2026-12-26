// Package convert mengelola fitur Convert proyek lama ke MyFlow: menyiapkan
// workspace (clone/salin/pakai folder ada), analisis kode oleh AI, dan
// pointer sumber untuk tiap artefak.
package convert

import (
	"context"
	"log/slog"
	"sync"

	"myflow/internal/ai/features"
	"myflow/internal/ai/tasks"
	"myflow/internal/architecture"
	"myflow/internal/backend"
	"myflow/internal/db"
	"myflow/internal/design"
	"myflow/internal/gitx"
	"myflow/internal/idea"
	"myflow/internal/projects"
	"myflow/internal/uiux"
)

// Sumber workspace.
const (
	SourceClone    = "clone"
	SourceCopy     = "copy"
	SourceExisting = "existing"
)

// Status konversi.
const (
	StatusPreparing = "preparing"
	StatusReady     = "ready"
	StatusAnalyzing = "analyzing"
	StatusCompleted = "completed"
	StatusPartial   = "partial"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

// Langkah konversi (urutan tetap).
const (
	StepWorkspace     = "workspace"
	StepStack         = "stack"
	StepIdea          = "idea"
	StepArchDecisions = "arch_decisions"
	StepArchStructure = "arch_structure"
	StepArchDB        = "arch_db"
	StepDesign        = "design"
	StepUIUX          = "uiux"
	StepBackend       = "backend"
)

// Status langkah.
const (
	StepPending   = "pending"
	StepRunning   = "running"
	StepDone      = "done"
	StepFailed    = "failed"
	StepSkipped   = "skipped"
	StepCancelled = "cancelled"
)

// Modul pointer.
const (
	ModuleIdea         = "idea"
	ModuleArchitecture = "architecture"
	ModuleDesign       = "design"
	ModuleUIUX         = "uiux"
	ModuleBackend      = "backend"
)

// EventProgress adalah nama event Wails untuk perubahan status konversi.
const EventProgress = "convert:progress"

// stepOrder adalah urutan tetap seluruh langkah konversi.
var stepOrder = []string{
	StepWorkspace, StepStack, StepIdea,
	StepArchDecisions, StepArchStructure, StepArchDB,
	StepDesign, StepUIUX, StepBackend,
}

// StartInput adalah input binding ConvertStart.
type StartInput struct {
	SourceKind  string `json:"sourceKind"`
	Name        string `json:"name"`
	Description string `json:"description"`
	GitURL      string `json:"gitUrl"`
	GitBranch   string `json:"gitBranch"`
	SourcePath  string `json:"sourcePath"`
	TargetPath  string `json:"targetPath"`
}

// StartResult dikembalikan ConvertStart: proyek baru + konversi yang baru
// dibuat (pekerjaan berat berjalan di latar belakang).
type StartResult struct {
	Project    projects.Project `json:"project"`
	Conversion Conversion       `json:"conversion"`
}

// Conversion adalah satu upaya Convert beserta langkah-langkahnya.
type Conversion struct {
	ID            string         `json:"id"`
	ProjectID     string         `json:"projectId"`
	SourceKind    string         `json:"sourceKind"`
	SourceRef     string         `json:"sourceRef"`
	SourceBranch  string         `json:"sourceBranch"`
	TargetPath    string         `json:"targetPath"`
	Status        string         `json:"status"`
	StartedAt     string         `json:"startedAt"`
	FinishedAt    string         `json:"finishedAt"`
	CreatedAt     string         `json:"createdAt"`
	UpdatedAt     string         `json:"updatedAt"`
	Steps         []Step         `json:"steps"`
	PointerCounts map[string]int `json:"pointerCounts"`
}

// Step adalah satu langkah konversi.
type Step struct {
	ID           string         `json:"id"`
	Step         string         `json:"step"`
	Position     int            `json:"position"`
	Status       string         `json:"status"`
	Summary      map[string]any `json:"summary,omitempty"`
	ErrorCode    string         `json:"errorCode"`
	ErrorMessage string         `json:"errorMessage"`
	StartedAt    string         `json:"startedAt"`
	FinishedAt   string         `json:"finishedAt"`
}

// Pointer adalah satu tautan hasil analisis ke file sumber workspace.
type Pointer struct {
	ID         string `json:"id"`
	Module     string `json:"module"`
	EntityType string `json:"entityType"`
	EntityID   string `json:"entityId"`
	RelPath    string `json:"relPath"`
	LineStart  int    `json:"lineStart"`
	LineEnd    int    `json:"lineEnd"`
	Symbol     string `json:"symbol"`
	Note       string `json:"note"`
}

// pointerRow adalah pointer yang belum tersimpan (dipakai lapisan apply).
type pointerRow struct {
	EntityType string
	EntityID   string
	RelPath    string
	LineStart  int
	LineEnd    int
	Symbol     string
	Note       string
}

// ProgressEvent adalah payload event convert:progress.
type ProgressEvent struct {
	ProjectID        string `json:"projectId"`
	ConversionID     string `json:"conversionId"`
	ConversionStatus string `json:"conversionStatus"`
	Step             string `json:"step"`
	StepStatus       string `json:"stepStatus"`
	ErrorCode        string `json:"errorCode,omitempty"`
	ErrorMessage     string `json:"errorMessage,omitempty"`
}

// Emitter meneruskan event ke UI (Wails EventsEmit di app).
type Emitter func(event string, data ...any)

// AIStatus memeriksa kesiapan AI proyek (dipenuhi *features.Service).
type AIStatus interface {
	Status(ctx context.Context, projectID string) (features.Status, error)
}

// Deps adalah dependensi Service convert.
type Deps struct {
	DB       *db.DB
	Logger   *slog.Logger
	Projects *projects.Service
	Git      *gitx.Service
	Tasks    *tasks.Manager
	AIStatus AIStatus
	Idea     *idea.Service
	Arch     *architecture.Service
	Design   *design.Service
	UIUX     *uiux.Service
	Backend  *backend.Service
}

// runHandle melacak run latar belakang per proyek.
type runHandle struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// Service mengelola konversi proyek (workspace, analisis AI, pointer).
type Service struct {
	db       *db.DB
	logger   *slog.Logger
	projects *projects.Service
	git      *gitx.Service
	tasks    *tasks.Manager
	aiStatus AIStatus
	idea     *idea.Service
	arch     *architecture.Service
	design   *design.Service
	uiux     *uiux.Service
	backend  *backend.Service

	emitMu sync.Mutex
	emit   Emitter

	runMu      sync.Mutex
	runs       map[string]*runHandle
	baseCtx    context.Context
	baseCancel context.CancelFunc
}

// New membuat Service convert dan context dasar untuk run latar belakang.
func New(deps Deps) *Service {
	baseCtx, baseCancel := context.WithCancel(context.Background())
	return &Service{
		db: deps.DB, logger: deps.Logger, projects: deps.Projects, git: deps.Git,
		tasks: deps.Tasks, aiStatus: deps.AIStatus, idea: deps.Idea, arch: deps.Arch,
		design: deps.Design, uiux: deps.UIUX, backend: deps.Backend,
		runs: map[string]*runHandle{}, baseCtx: baseCtx, baseCancel: baseCancel,
	}
}

// SetEmitter memasang callback event UI (opsional).
func (s *Service) SetEmitter(emit Emitter) {
	s.emitMu.Lock()
	s.emit = emit
	s.emitMu.Unlock()
}

func (s *Service) logWarn(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Warn(msg, args...)
	}
}

func (s *Service) emitProgress(projectID, conversionID, step, stepStatus, errCode, errMsg string) {
	s.emitMu.Lock()
	emit := s.emit
	s.emitMu.Unlock()
	if emit == nil {
		return
	}
	convStatus := ""
	if c, err := s.loadConversion(context.Background(), conversionID); err == nil {
		convStatus = c.Status
	}
	payload := ProgressEvent{
		ProjectID: projectID, ConversionID: conversionID,
		ConversionStatus: convStatus, Step: step, StepStatus: stepStatus,
		ErrorCode: errCode, ErrorMessage: errMsg,
	}
	defer func() {
		if r := recover(); r != nil {
			s.logWarn("emitter convert panic", "event", EventProgress, "panic", r)
		}
	}()
	emit(EventProgress, payload)
}
