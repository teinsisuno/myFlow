// Package apperr mendefinisikan error envelope standar MyFlow.
//
// Semua error yang dikembalikan binding Wails berbentuk *Error.
// Error() mengembalikan JSON envelope:
//
//	{"code":"MF-AUTH-401","message":"...","details":{},"correlation_id":"..."}
//
// Frontend (frontend/src/lib/api.ts) mem-parse string tersebut.
package apperr

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Kode error dasar. Prefiks domain: MF-AUTH, MF-VAL, MF-DB, MF-FS, MF-AI,
// MF-PERM, MF-GIT, MF-MCP, MF-BKP, MF-APP.
const (
	CodeAppInternal      = "MF-APP-500"
	CodeValInvalid       = "MF-VAL-400"
	CodeValNotFound      = "MF-VAL-404"
	CodeDBError          = "MF-DB-500"
	CodeDBNotFound       = "MF-DB-404"
	CodeDBRequired       = "MF-DB-400"
	CodeDBConflict       = "MF-DB-409"
	CodeDBForeignKey     = "MF-DB-422"
	CodeDBBusy           = "MF-DB-503"
	CodeFSInvalidPath    = "MF-FS-400"
	CodeFSIO             = "MF-FS-500"
	CodeAuthUnauthorized = "MF-AUTH-401"
	CodeAuthSetupNeeded  = "MF-AUTH-428"
	CodeAuthAlreadySetup = "MF-AUTH-409"
	CodeAuthRateLimited  = "MF-AUTH-429"
	CodePermNetwork      = "MF-PERM-NETWORK"

	// Kode domain AI (PRD §5).
	CodeAIAuth            = "MF-AI-401"
	CodeAIRateLimited     = "MF-AI-429"
	CodeAITimeout         = "MF-AI-TIMEOUT"
	CodeAIUpstream        = "MF-AI-UPSTREAM"
	CodeAIInvalidResponse = "MF-AI-INVALID_RESPONSE"
	CodeAIConfig          = "MF-AI-CONFIG"
	CodeAINotFound        = "MF-AI-404"
	CodeAIUnsupported     = "MF-AI-UNSUPPORTED"
	CodeAICtxBudget       = "MF-AI-CTX_BUDGET"
	CodeAIInvalidOutput   = "MF-AI-INVALID_OUTPUT"

	// Kode domain task AI & permission (sesi 13).
	CodeAITaskState         = "MF-AI-TASK_STATE"
	CodeAITaskNotFound      = "MF-AI-TASK_NOT_FOUND"
	CodeAITaskCancelled     = "MF-AI-TASK_CANCELLED"
	CodeAITaskPanic         = "MF-AI-TASK_PANIC"
	CodePermDenied          = "MF-PERM-DENIED"
	CodePermApprovalExpired = "MF-PERM-APPROVAL_EXPIRED"
	CodePermApprovalInvalid = "MF-PERM-APPROVAL_INVALID"

	// Kode domain Native Agent (sesi 16).
	CodeAgentNoWorkspace = "MF-AI-AGENT_NO_WORKSPACE"
	CodeAgentUnavailable = "MF-AI-AGENT_UNAVAILABLE"
	CodeAgentLimit       = "MF-AI-AGENT_LIMIT"
	CodeAgentPath        = "MF-AI-AGENT_PATH"
	CodeAgentTool        = "MF-AI-AGENT_TOOL"

	// Kode domain MCP & Local API (sesi 17).
	CodeMCPForbidden      = "MF-MCP-FORBIDDEN"
	CodeMCPUnauthorized   = "MF-MCP-UNAUTHORIZED"
	CodeMCPRateLimited    = "MF-MCP-RATE_LIMITED"
	CodeMCPInvalid        = "MF-MCP-INVALID_REQUEST"
	CodeMCPToolNotFound   = "MF-MCP-TOOL_NOT_FOUND"
	CodeMCPReportRequired = "MF-MCP-REPORT_REQUIRED"

	// Kode domain Backup & Restore (sesi 18).
	CodeBackupInvalid  = "MF-BKP-INVALID"
	CodeBackupVersion  = "MF-BKP-VERSION"
	CodeBackupConfirm  = "MF-BKP-CONFIRM"
	CodeBackupRestore  = "MF-BKP-RESTORE"
	CodeBackupNotFound = "MF-BKP-NOT_FOUND"

	// Kode domain Import & Export (sesi 18).
	CodeExportInvalid  = "MF-EXP-INVALID"
	CodeExportVersion  = "MF-EXP-VERSION"
	CodeExportConflict = "MF-EXP-CONFLICT"
	CodeExportGit      = "MF-EXP-GIT"

	// Kode domain Git & versioning (sesi 15).
	CodeGitNotInstalled    = "MF-GIT-NOT_INSTALLED"
	CodeGitNoWorkspace     = "MF-GIT-NO_WORKSPACE"
	CodeGitNotRepo         = "MF-GIT-NOT_REPO"
	CodeGitExists          = "MF-GIT-EXISTS"
	CodeGitDirty           = "MF-GIT-DIRTY"
	CodeGitConflicted      = "MF-GIT-CONFLICT"
	CodeGitNothingStaged   = "MF-GIT-NOTHING_STAGED"
	CodeGitConfig          = "MF-GIT-CONFIG"
	CodeGitInvalidRef      = "MF-GIT-INVALID_REF"
	CodeGitNetworkReadOnly = "MF-GIT-NETWORK_READONLY"
	CodeGitNotFound        = "MF-GIT-NOT_FOUND"
	CodeGitTimeout         = "MF-GIT-TIMEOUT"
	CodeGitFailed          = "MF-GIT-FAILED"
)

// Error adalah error terstruktur MyFlow.
type Error struct {
	Code          string         `json:"code"`
	Message       string         `json:"message"`
	Details       map[string]any `json:"details,omitempty"`
	CorrelationID string         `json:"correlation_id,omitempty"`
	cause         error
}

// New membuat error baru.
func New(code, message string) *Error {
	return &Error{Code: code, Message: message}
}

// Newf membuat error baru dengan format message.
func Newf(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Wrap membungkus cause dengan error envelope.
func Wrap(code, message string, cause error) *Error {
	return &Error{Code: code, Message: message, cause: cause}
}

// Error mengembalikan JSON envelope (dipakai Wails sebagai string error di JS).
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	b, err := json.Marshal(e)
	if err != nil {
		return fmt.Sprintf(`{"code":%q,"message":%q}`, e.Code, e.Message)
	}
	return string(b)
}

// Unwrap mengembalikan error penyebab.
func (e *Error) Unwrap() error { return e.cause }

// WithCorrelation mengembalikan salinan dengan correlation_id terisi.
func (e *Error) WithCorrelation(id string) *Error {
	if e == nil {
		return nil
	}
	cp := *e
	cp.CorrelationID = id
	return &cp
}

// WithDetail mengembalikan salinan dengan detail tambahan.
func (e *Error) WithDetail(key string, value any) *Error {
	if e == nil {
		return nil
	}
	cp := *e
	cp.Details = make(map[string]any, len(e.Details)+1)
	for k, v := range e.Details {
		cp.Details[k] = v
	}
	cp.Details[key] = value
	return &cp
}

// Is memungkinkan errors.Is membandingkan kode error.
func (e *Error) Is(target error) bool {
	var other *Error
	if errors.As(target, &other) {
		return e.Code == other.Code
	}
	return false
}

// From memastikan error menjadi *Error. Error asing dibungkus MF-APP-500.
func From(err error) *Error {
	if err == nil {
		return nil
	}
	var ae *Error
	if errors.As(err, &ae) {
		return ae
	}
	return Wrap(CodeAppInternal, "Terjadi kesalahan internal", err)
}

// NewCorrelationID membuat ID korelasi acak 16 byte (hex 32 karakter).
func NewCorrelationID() string {
	return randomHex(16)
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := randRead(b); err != nil {
		return strings.Repeat("0", n*2)
	}
	const hexdigits = "0123456789abcdef"
	var sb strings.Builder
	sb.Grow(n * 2)
	for _, c := range b {
		sb.WriteByte(hexdigits[c>>4])
		sb.WriteByte(hexdigits[c&0x0f])
	}
	return sb.String()
}
