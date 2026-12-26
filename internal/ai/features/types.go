// Package features mengintegrasikan AI ke menu The Idea, Architecture, Design
// System, UI/UX, Backend Wiring dan AI Fix Workflow (PRD §4.3–§4.7, §14.3).
// Setiap output AI tervalidasi disimpan sebagai usulan (tabel ai_proposals)
// dan hanya diterapkan ke data resmi setelah pengguna menyetujui; output
// invalid tidak pernah ditawarkan untuk disetujui.
package features

import (
	"myflow/internal/ai"
	"myflow/internal/ai/providers"
	"myflow/internal/architecture"
)

// Status usulan (CHECK ai_proposals.status).
const (
	ProposalPending  = "pending"
	ProposalApproved = "approved"
	ProposalRejected = "rejected"
)

// Jenis usulan (ai_proposals.proposal_type).
const (
	TypeIdeaInsight  = "idea_insight"
	TypeDecision     = "decision"
	TypeDiagram      = "architecture_diagram"
	TypeDesignPatch  = "design_tokens_patch"
	TypeUIPage       = "ui_page_generation"
	TypeUXSuggestion = "ux_suggestion"
	TypeBinding      = "binding_draft"
	TypeErrorFix     = "error_fix"
)

// Alasan AI belum siap dipakai (Status.Reason).
const (
	ReasonNoProvider      = "no_provider"
	ReasonNoModel         = "no_model"
	ReasonNoDefaultModel  = "no_default_model"
	actionProposalCreate  = "ai.proposal.create"
	actionProposalApprove = "ai.proposal.approve"
	actionProposalReject  = "ai.proposal.reject"
	actionChatSend        = "ai.chat.send"
	defaultLanguage       = "id"
	defaultProposalLimit  = 100
	maxProposalLimit      = 500
	maxProposalTitleLen   = 200
	maxProposalNoteLen    = 1000
	maxInstructionLen     = 8000
	maxChatContentLen     = 20000
)

// Status adalah ketersediaan AI untuk proyek (tombol AI aktif bila
// Configured=true; UI menampilkan state + tautan Settings bila belum).
type Status struct {
	ProjectID     string    `json:"projectId"`
	Configured    bool      `json:"configured"`
	Reason        string    `json:"reason"`
	ProviderCount int       `json:"providerCount"`
	ModelCount    int       `json:"modelCount"`
	DefaultModel  *ai.Model `json:"defaultModel,omitempty"`
	// DefaultProviderName = nama provider model default proyek (untuk UI).
	DefaultProviderName string `json:"defaultProviderName,omitempty"`
	// DesignVersion = jumlah patch design system AI yang sudah disetujui
	// (versi hasil perubahan yang diterapkan dari usulan AI).
	DesignVersion int `json:"designVersion"`
}

// Proposal adalah satu usulan AI (ai_proposals). Preview dihitung saat list
// (diff sebelum/sesudah untuk patch, HTML untuk halaman) dan tidak dipersist.
type Proposal struct {
	ID             string         `json:"id"`
	ProjectID      string         `json:"projectId"`
	TaskID         string         `json:"taskId"`
	Type           string         `json:"type"`
	SchemaName     string         `json:"schemaName"`
	SourceRef      string         `json:"sourceRef"`
	Title          string         `json:"title"`
	Payload        map[string]any `json:"payload"`
	Raw            string         `json:"raw,omitempty"`
	Status         string         `json:"status"`
	CreatedAt      string         `json:"createdAt"`
	DecidedAt      string         `json:"decidedAt"`
	DecidedNote    string         `json:"decidedNote"`
	AppliedSummary string         `json:"appliedSummary"`
	Preview        any            `json:"preview,omitempty"`
}

// ProposalFilter membatasi ListProposals (field kosong = tanpa filter).
type ProposalFilter struct {
	Status string `json:"status"`
	Type   string `json:"type"`
	Limit  int    `json:"limit"`
}

// GenerationResult adalah hasil satu pemanggilan AI terstruktur. Valid=false
// berarti output tidak lolos validator (tidak ada usulan; Raw + Errors
// ditampilkan apa adanya untuk pemeriksaan manual).
type GenerationResult struct {
	TaskID    string         `json:"taskId"`
	Valid     bool           `json:"valid"`
	Raw       string         `json:"raw"`
	Errors    []string       `json:"errors"`
	Attempts  int            `json:"attempts"`
	Proposals []Proposal     `json:"proposals"`
	Data      map[string]any `json:"data,omitempty"`
}

// IdeaAiRequest adalah input aksi AI di The Idea.
type IdeaAiRequest struct {
	// Action: analyze | refine_requirement | detect_missing |
	// generate_stories | generate_criteria | generate_document.
	Action        string `json:"action"`
	Instruction   string `json:"instruction"`
	RequirementID string `json:"requirementId"`
	Language      string `json:"language"`
}

// ArchitectureAiRequest adalah input aksi AI di Architecture.
type ArchitectureAiRequest struct {
	// Action: extract_decisions | generate_diagram.
	Action      string `json:"action"`
	MessageID   string `json:"messageId"`
	Instruction string `json:"instruction"`
	Language    string `json:"language"`
}

// ChatResult adalah hasil satu pesan Architecture yang dibalas AI.
type ChatResult struct {
	TaskID           string               `json:"taskId"`
	UserMessage      architecture.Message `json:"userMessage"`
	AssistantMessage architecture.Message `json:"assistantMessage"`
	Usage            providers.Usage      `json:"usage"`
	// DocsSyncError berisi peringatan bila sinkronisasi dokumen arsitektur
	// otomatis gagal; chat tetap tersimpan dan sukses.
	DocsSyncError string `json:"docsSyncError,omitempty"`
}

// DesignAiRequest adalah input instruksi perubahan Design System.
type DesignAiRequest struct {
	Instruction string `json:"instruction"`
	Language    string `json:"language"`
}

// UiPageAiRequest adalah input aksi AI di UI/UX.
type UiPageAiRequest struct {
	// Action: generate_page | modify_page | suggest_ux.
	Action      string `json:"action"`
	PageID      string `json:"pageId"`
	NodeKey     string `json:"nodeKey"`
	Description string `json:"description"`
	Name        string `json:"name"`
	Route       string `json:"route"`
	Instruction string `json:"instruction"`
	Language    string `json:"language"`
}

// BindingAiRequest adalah input usulan binding backend untuk node terpilih.
type BindingAiRequest struct {
	NodeID      string `json:"nodeId"`
	Instruction string `json:"instruction"`
	Language    string `json:"language"`
}

// DesignTokenPreview adalah satu baris diff token pada preview patch.
type DesignTokenPreview struct {
	Action   string         `json:"action"`
	TokenKey string         `json:"tokenKey"`
	Before   map[string]any `json:"before,omitempty"`
	After    map[string]any `json:"after,omitempty"`
	Valid    bool           `json:"valid"`
	Note     string         `json:"note,omitempty"`
}

// DesignComponentPreview adalah satu baris diff komponen pada preview patch.
type DesignComponentPreview struct {
	ComponentKey string         `json:"componentKey"`
	Before       map[string]any `json:"before,omitempty"`
	After        map[string]any `json:"after,omitempty"`
	VersionAfter int            `json:"versionAfter"`
	Changed      []string       `json:"changed"`
	Valid        bool           `json:"valid"`
	Note         string         `json:"note,omitempty"`
}

// DesignPatchPreview adalah preview diff satu usulan design_tokens_patch.
type DesignPatchPreview struct {
	Tokens     []DesignTokenPreview     `json:"tokens"`
	Components []DesignComponentPreview `json:"components"`
}

// UIPagePreview adalah preview metadata satu usulan ui_page_generation.
type UIPagePreview struct {
	PageID          string   `json:"pageId"`
	IsNewPage       bool     `json:"isNewPage"`
	PageName        string   `json:"pageName"`
	Route           string   `json:"route"`
	HTML            string   `json:"html"`
	RemovedNodeKeys []string `json:"removedNodeKeys"`
	Notes           string   `json:"notes"`
	CurrentVersion  int      `json:"currentVersion"`
	LostNodeKeys    []string `json:"lostNodeKeys"`
}

// FixResult adalah hasil AI Fix Workflow untuk satu error.
type FixResult struct {
	Result   GenerationResult `json:"result"`
	Proposal *Proposal        `json:"proposal,omitempty"`
}
