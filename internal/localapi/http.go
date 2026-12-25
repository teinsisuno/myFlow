package localapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/mcp"
)

type statusRecorder struct {
	http.ResponseWriter
	status  int
	errCode string
	wrote   bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if !r.wrote {
		r.status = status
		r.wrote = true
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if !r.wrote {
		r.status = http.StatusOK
		r.wrote = true
	}
	return r.ResponseWriter.Write(b)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func statusForCode(code string) int {
	switch code {
	case apperr.CodeMCPUnauthorized, apperr.CodeAuthUnauthorized:
		return http.StatusUnauthorized
	case apperr.CodeMCPForbidden, apperr.CodePermDenied:
		return http.StatusForbidden
	case apperr.CodeValInvalid, apperr.CodeMCPInvalid, apperr.CodeAICtxBudget:
		return http.StatusBadRequest
	case apperr.CodeDBNotFound, apperr.CodeValNotFound, apperr.CodeAITaskNotFound, apperr.CodeAINotFound:
		return http.StatusNotFound
	case apperr.CodeMCPRateLimited, apperr.CodeAuthRateLimited:
		return http.StatusTooManyRequests
	case apperr.CodeDBConflict, apperr.CodeAITaskState, apperr.CodeMCPReportRequired:
		return http.StatusConflict
	case apperr.CodeDBBusy:
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}

func writeErr(w http.ResponseWriter, err error) {
	ae := apperr.From(err)
	body := map[string]any{"code": ae.Code, "message": ae.Message}
	if len(ae.Details) > 0 {
		body["details"] = ae.Details
	}
	if sr, ok := w.(*statusRecorder); ok {
		sr.errCode = ae.Code
	}
	writeJSON(w, statusForCode(ae.Code), body)
}

func (s *Service) httpHandler(port int) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)
	mux.HandleFunc("GET /api/v1/projects", s.handleProjects)
	mux.HandleFunc("GET /api/v1/projects/{id}/context", s.handleProjectContext)
	mux.HandleFunc("GET /api/v1/tasks/{id}", s.handleTask)
	mux.HandleFunc("/", s.handleNotFound)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.serveHTTP(w, r, port, mux)
	})
}

func (s *Service) serveHTTP(w http.ResponseWriter, r *http.Request, port int, mux *http.ServeMux) {
	// Tolak Origin asing — tanpa CORS wildcard.
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		allowed := origin == fmt.Sprintf("http://127.0.0.1:%d", port) || origin == fmt.Sprintf("http://localhost:%d", port)
		if !allowed {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"code": apperr.CodeMCPForbidden, "message": "Origin tidak dikenal ditolak.",
			})
			return
		}
	}
	rec := &statusRecorder{ResponseWriter: w}
	started := s.now()

	// Autentikasi bearer token untuk semua endpoint.
	token, ok := bearerToken(r.Header.Get("Authorization"))
	if !ok {
		w.Header().Set("WWW-Authenticate", `Bearer realm="myflow-localapi"`)
		writeErr(rec, apperr.New(apperr.CodeMCPUnauthorized,
			"Authorization: Bearer <token> wajib disertakan."))
		s.auditRequest(r, nil, rec, started, "")
		return
	}
	p, err := s.authenticate(r.Context(), token)
	if err != nil {
		ae := apperr.From(err)
		if ae.Code == apperr.CodeMCPUnauthorized {
			w.Header().Set("WWW-Authenticate", `Bearer realm="myflow-localapi"`)
		}
		writeErr(rec, err)
		s.auditRequest(r, nil, rec, started, "")
		return
	}

	// Rate limit per token.
	if allowed, retry := s.limiter.allow(p.TokenID); !allowed {
		secs := int(retry.Seconds())
		if secs < 1 {
			secs = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		writeErr(rec, apperr.Newf(apperr.CodeMCPRateLimited,
			"Rate limit terlampaui (%d request/menit per token). Coba lagi dalam %d detik.",
			s.limiter.limit, secs).WithDetail("retry_after_seconds", secs))
		s.auditRequest(r, p, rec, started, "")
		return
	}

	// Semua endpoint Local API bersifat baca: butuh scope read/read_write.
	if !p.canRead() {
		writeErr(rec, apperr.New(apperr.CodeMCPForbidden, "Scope token tidak mengizinkan akses baca (butuh scope read)."))
		s.auditRequest(r, p, rec, started, "")
		return
	}

	r = r.WithContext(context.WithValue(r.Context(), principalKey{}, p))
	mux.ServeHTTP(rec, r)
	if rec.status == 0 {
		rec.status = http.StatusOK
	}
	s.auditRequest(r, p, rec, started, s.auditProjectFor(r, p))
}

func bearerToken(header string) (string, bool) {
	fields := strings.Fields(strings.TrimSpace(header))
	if len(fields) != 2 || !strings.EqualFold(fields[0], "bearer") {
		return "", false
	}
	token := strings.TrimSpace(fields[1])
	if token == "" {
		return "", false
	}
	return token, true
}

func (s *Service) auditProjectFor(r *http.Request, p *principal) string {
	pid := ""
	if p != nil && p.ProjectID != "" {
		pid = p.ProjectID
	} else if strings.HasPrefix(r.URL.Path, "/api/v1/projects/") {
		if id := r.PathValue("id"); id != "" {
			pid = id
		}
	} else if strings.HasPrefix(r.URL.Path, "/api/v1/tasks/") {
		if id := r.PathValue("id"); id != "" {
			var taskProject string
			if err := s.deps.DB.QueryRowContext(r.Context(),
				`SELECT project_id FROM ai_tasks WHERE id = ?`, id).Scan(&taskProject); err == nil {
				pid = taskProject
			}
		}
	}
	if pid == "" {
		return ""
	}
	var one int
	if err := s.deps.DB.QueryRowContext(r.Context(),
		`SELECT 1 FROM projects WHERE id = ? AND deleted_at IS NULL`, pid).Scan(&one); err != nil {
		return ""
	}
	return pid
}

func (s *Service) auditRequest(r *http.Request, p *principal, rec *statusRecorder, started time.Time, projectID string) {
	actor := "localapi"
	tokenID := ""
	if p != nil {
		actor = p.Actor
		tokenID = p.TokenID
	}
	details := map[string]any{
		"method":      r.Method,
		"path":        r.URL.Path,
		"token_id":    tokenID,
		"project_id":  projectID,
		"status":      rec.status,
		"duration_ms": s.now().Sub(started).Milliseconds(),
	}
	if rec.errCode != "" {
		details["error_code"] = rec.errCode
	}
	entry := audit.Entry{
		Actor: actor, Action: "localapi.request", EntityType: "local_api",
		Details: details, ProjectID: projectID,
	}
	if err := audit.Log(r.Context(), s.deps.DB, entry); err != nil {
		s.logWarn("gagal mencatat audit request Local API", "path", r.URL.Path, "error", err.Error())
	}
}

// --- Handlers ---

func (s *Service) handleNotFound(w http.ResponseWriter, _ *http.Request) {
	writeErr(w, apperr.New(apperr.CodeValNotFound, "Endpoint Local API tidak dikenal."))
}

func (s *Service) handleHealth(w http.ResponseWriter, _ *http.Request) {
	version := strings.TrimSpace(s.deps.Version)
	if version == "" {
		version = "dev"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "name": "MyFlow", "version": version,
		"time": s.now().Format(time.RFC3339),
	})
}

func (s *Service) handleProjects(w http.ResponseWriter, r *http.Request) {
	projectsList, err := s.deps.MCP.ListProjects(r.Context(), "all")
	if err != nil {
		writeErr(w, err)
		return
	}
	// Project scope token memfilter hasil.
	p, _ := s.principalFromRequest(r)
	out := make([]any, 0, len(projectsList))
	for _, pr := range projectsList {
		if p != nil && p.ProjectID != "" && pr.ID != p.ProjectID {
			continue
		}
		out = append(out, pr)
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": out})
}

// principalFromRequest mengambil principal dari context yang dipasang
// serveHTTP. Bila tidak ada (pemanggilan langsung), kembalikan nil.
func (s *Service) principalFromRequest(r *http.Request) (*principal, bool) {
	p, ok := r.Context().Value(principalKey{}).(*principal)
	return p, ok
}

type principalKey struct{}

func (s *Service) handleProjectContext(w http.ResponseWriter, r *http.Request) {
	p, _ := s.principalFromRequest(r)
	projectID := strings.TrimSpace(r.PathValue("id"))
	if p != nil && p.ProjectID != "" && projectID != p.ProjectID {
		writeErr(w, apperr.New(apperr.CodeMCPForbidden, "Token Local API tidak memiliki akses ke proyek ini."))
		return
	}
	q := r.URL.Query()
	instruction := q.Get("instruction")
	if utf8.RuneCountInString(instruction) > 10000 {
		writeErr(w, errInvalid("instruction", "Instruction terlalu panjang (maks 10000 karakter)."))
		return
	}
	taskType := strings.TrimSpace(q.Get("task_type"))
	if utf8.RuneCountInString(taskType) > 100 {
		writeErr(w, errInvalid("task_type", "task_type terlalu panjang (maks 100 karakter)."))
		return
	}
	nodeKey := strings.TrimSpace(q.Get("node_key"))
	if len(nodeKey) > 64 {
		writeErr(w, errInvalid("node_key", "node_key terlalu panjang (maks 64 karakter)."))
		return
	}
	pageID := strings.TrimSpace(q.Get("page_id"))
	if len(pageID) > 100 {
		writeErr(w, errInvalid("page_id", "page_id terlalu panjang (maks 100 karakter)."))
		return
	}
	language := strings.TrimSpace(q.Get("language"))
	if language != "" && len(language) > 16 {
		writeErr(w, errInvalid("language", "language terlalu panjang (maks 16 karakter)."))
		return
	}
	maxTokens := 0
	if raw := strings.TrimSpace(q.Get("max_tokens")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 256 || n > 200000 {
			writeErr(w, errInvalid("max_tokens", "max_tokens harus bilangan bulat 256–200000."))
			return
		}
		maxTokens = n
	}
	res, err := s.deps.MCP.ProjectContext(r.Context(), projectID, mcp.ProjectContextOptions{
		Instruction: instruction, TaskType: taskType, NodeKey: nodeKey,
		PageID: pageID, Language: language, MaxTokens: maxTokens,
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Service) handleTask(w http.ResponseWriter, r *http.Request) {
	p, _ := s.principalFromRequest(r)
	taskID := strings.TrimSpace(r.PathValue("id"))
	projectID := ""
	if p != nil && p.ProjectID != "" {
		projectID = p.ProjectID
	} else {
		err := s.deps.DB.QueryRowContext(r.Context(),
			`SELECT project_id FROM ai_tasks WHERE id = ?`, taskID).Scan(&projectID)
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, apperr.New(apperr.CodeAITaskNotFound, "Task AI tidak ditemukan."))
			return
		}
		if err != nil {
			writeErr(w, apperr.New(apperr.CodeDBError, "Gagal membaca task AI."))
			return
		}
	}
	res, err := s.deps.MCP.TaskDetail(r.Context(), projectID, taskID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
