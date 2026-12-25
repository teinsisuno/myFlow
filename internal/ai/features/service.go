package features

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"unicode/utf8"

	"myflow/internal/ai"
	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/architecture"
	"myflow/internal/backend"
	"myflow/internal/db"
	"myflow/internal/debugx"
	"myflow/internal/design"
	"myflow/internal/idea"
	"myflow/internal/uiux"
)

// Emitter meneruskan event ke UI (dipakai streaming balasan chat).
type Emitter func(event string, data ...any)

// Service mengintegrasikan fitur AI di menu 2–5, AI fix workflow, dan usulan
// (ai_proposals). Semua panggilan AI lewat Task Manager (engine assistant)
// sehingga tercatat di Activity Panel dan usage tersimpan.
type Service struct {
	db      *db.DB
	logger  *slog.Logger
	ai      *ai.Service
	tasks   *tasks.Manager
	idea    *idea.Service
	arch    *architecture.Service
	design  *design.Service
	uiux    *uiux.Service
	backend *backend.Service
	debugx  *debugx.Service

	mu   sync.Mutex
	emit Emitter
}

// New membuat Service fitur AI.
func New(
	database *db.DB,
	logger *slog.Logger,
	aiSvc *ai.Service,
	tasksMgr *tasks.Manager,
	ideaSvc *idea.Service,
	archSvc *architecture.Service,
	designSvc *design.Service,
	uiuxSvc *uiux.Service,
	backendSvc *backend.Service,
	debugxSvc *debugx.Service,
) *Service {
	return &Service{
		db: database, logger: logger, ai: aiSvc, tasks: tasksMgr,
		idea: ideaSvc, arch: archSvc, design: designSvc, uiux: uiuxSvc,
		backend: backendSvc, debugx: debugxSvc,
	}
}

// SetEmitter memasang callback event UI (opsional).
func (s *Service) SetEmitter(emit Emitter) {
	s.mu.Lock()
	s.emit = emit
	s.mu.Unlock()
}

func (s *Service) emitEvent(event string, data ...any) {
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	if emit == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil && s.logger != nil {
			s.logger.Warn("emitter fitur AI panic", "event", event, "panic", r)
		}
	}()
	emit(event, data...)
}

func (s *Service) logWarn(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Warn(msg, args...)
	}
}

func errInvalid(field, message string) *apperr.Error {
	return apperr.New(apperr.CodeValInvalid, message).WithDetail("field", field)
}

func errNotFound(entity string) *apperr.Error {
	return apperr.New(apperr.CodeDBNotFound, entity+" tidak ditemukan.")
}

func (s *Service) ensureProject(ctx context.Context, projectID string) error {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return errNotFound("Proyek")
	}
	var one int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM projects WHERE id = ? AND deleted_at IS NULL`, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound("Proyek")
	}
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

// Status memeriksa kesiapan AI proyek: provider, model, model default, dan
// versi design system (jumlah patch design yang disetujui).
func (s *Service) Status(ctx context.Context, projectID string) (Status, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return Status{}, err
	}
	st := Status{ProjectID: projectID}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_providers`).Scan(&st.ProviderCount); err != nil {
		return Status{}, db.MapError(err)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM ai_models`).Scan(&st.ModelCount); err != nil {
		return Status{}, db.MapError(err)
	}
	def, err := s.ai.GetProjectDefaultModel(ctx, projectID)
	if err != nil {
		return Status{}, err
	}
	if def != nil {
		st.DefaultModel = def
		_ = s.db.QueryRowContext(ctx,
			`SELECT name FROM ai_providers WHERE id = ?`, def.ProviderID).Scan(&st.DefaultProviderName)
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM ai_proposals WHERE project_id = ? AND proposal_type = ? AND status = ?`,
		projectID, TypeDesignPatch, ProposalApproved).Scan(&st.DesignVersion); err != nil {
		return Status{}, db.MapError(err)
	}
	switch {
	case st.ProviderCount == 0:
		st.Reason = ReasonNoProvider
	case st.ModelCount == 0:
		st.Reason = ReasonNoModel
	case st.DefaultModel == nil:
		st.Reason = ReasonNoDefaultModel
	default:
		st.Configured = true
	}
	return st, nil
}

// requireConfigured menolak aksi AI dengan error terstruktur MF-AI-CONFIG
// (bukan error mentah provider) bila proyek belum siap memakai AI.
func (s *Service) requireConfigured(ctx context.Context, projectID string) error {
	st, err := s.Status(ctx, projectID)
	if err != nil {
		return err
	}
	if st.Configured {
		return nil
	}
	msg := "Belum ada provider AI terkonfigurasi. Tambahkan provider di Settings."
	switch st.Reason {
	case ReasonNoModel:
		msg = "Belum ada model AI terkonfigurasi. Tambahkan model di Settings."
	case ReasonNoDefaultModel:
		msg = "Model default proyek belum diatur. Pilih model default di Settings."
	}
	return apperr.New(apperr.CodeAIConfig, msg).WithDetail("reason", st.Reason)
}

// generateSpec adalah parameter satu pemanggilan AI terstruktur.
type generateSpec struct {
	ProjectID   string
	TaskType    string
	SchemaName  string
	Instruction string
	Prompt      string
	NodeKey     string
	PageID      string
	Language    string
	MaxTokens   int
}

// generate menjalankan task assistant terstruktur (Context Compiler →
// GenerateStructured → validasi) lewat Task Manager.
func (s *Service) generate(ctx context.Context, spec generateSpec) (*tasks.AssistantResult, error) {
	if err := s.requireConfigured(ctx, spec.ProjectID); err != nil {
		return nil, err
	}
	instruction := strings.TrimSpace(spec.Instruction)
	if instruction == "" {
		return nil, errInvalid("instruction", "Instruksi wajib diisi.")
	}
	if utf8.RuneCountInString(instruction) > maxInstructionLen {
		return nil, errInvalid("instruction", "Instruksi terlalu panjang (maks 8000 karakter).")
	}
	lang := strings.ToLower(strings.TrimSpace(spec.Language))
	if lang != "id" && lang != "en" {
		lang = defaultLanguage
	}
	return s.tasks.RunAssistantTask(ctx, tasks.TaskSpec{
		ProjectID:       spec.ProjectID,
		Type:            spec.TaskType,
		SchemaName:      spec.SchemaName,
		Instruction:     instruction,
		Prompt:          spec.Prompt,
		NodeKey:         strings.TrimSpace(spec.NodeKey),
		PageID:          strings.TrimSpace(spec.PageID),
		Language:        lang,
		MaxTokens:       spec.MaxTokens,
		PermissionLevel: 1,
	})
}

// resultFromTask membentuk GenerationResult dari hasil task. Proposals diisi
// pemanggil setelah usulan tersimpan.
func resultFromTask(res *tasks.AssistantResult) *GenerationResult {
	gr := &GenerationResult{
		TaskID:    res.TaskID,
		Valid:     res.OK,
		Raw:       res.Raw,
		Errors:    res.Errors,
		Attempts:  res.Attempts,
		Proposals: []Proposal{},
	}
	if gr.Errors == nil {
		gr.Errors = []string{}
	}
	if res.OK && res.Data != nil {
		if m, ok := toMap(res.Data); ok {
			gr.Data = m
		}
	}
	return gr
}

// --- Konversi & pembacaan nilai map JSON ---

// toMap mengubah nilai apa pun menjadi map[string]any lewat JSON (membersihkan
// json.Number dan tipe turunan).
func toMap(v any) (map[string]any, bool) {
	if v == nil {
		return nil, false
	}
	if m, ok := v.(map[string]any); ok {
		return m, true
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, false
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return nil, false
	}
	return out, true
}

func toMapSlice(v any) []map[string]any {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		if m, ok := toMap(item); ok {
			out = append(out, m)
		}
	}
	return out
}

func asString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func asStringSlice(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return []string{}
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func asMap(v any) map[string]any {
	m, _ := toMap(v)
	return m
}

func asMapSlice(v any) []map[string]any {
	return toMapSlice(v)
}

func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string([]rune(s)[:max-1]) + "…"
}

func normalizeNote(note string) string {
	return truncateRunes(strings.TrimSpace(note), maxProposalNoteLen)
}
