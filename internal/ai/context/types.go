// Package context mengimplementasikan AI Context Compiler MyFlow (PRD §5.2):
// mengumpulkan konteks proyek yang terisolasi, menyusun JSON kanonik ber-hash,
// menerapkan prioritas P0–P4 & budget token, memecah context pack bila perlu,
// dan menyimpan hasilnya ke context_packs.
package context

// Versi & default kontrak konteks.
const (
	ContextVersion       = "1.0"
	DefaultMaxTokens     = 16000
	DefaultLanguage      = "id"
	settingDefaultModel  = "ai.default_model_id"
	maxFileBytesDefault  = 64 * 1024
	maxTotalSourceBytes  = 256 * 1024
	maxSourceFiles       = 20
	maxGitStatusLen      = 4000
	maxChatMessageLen    = 2000
	maxErrorHistoryLen   = 500
	maxTaskInstruction   = 500
	maxChatMessages      = 10
	maxOpenErrors        = 20
	maxRecentTasks       = 10
	maxPacks             = 9
	hashPlaceholderValue = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
)

// CompileRequest adalah input Context Compiler.
type CompileRequest struct {
	ProjectID   string `json:"projectId"`
	TaskType    string `json:"taskType"`
	TaskID      string `json:"taskId,omitempty"`
	Instruction string `json:"instruction"`
	NodeKey     string `json:"nodeKey,omitempty"`
	PageID      string `json:"pageId,omitempty"`
	Language    string `json:"language,omitempty"`
	// MaxTokens kosong/0 berarti: model default proyek → 16000.
	MaxTokens int `json:"maxTokens,omitempty"`
}

// Context adalah JSON konteks kanonik yang dikirim ke AI.
type Context struct {
	ContextVersion     string                `json:"context_version"`
	ContextHash        string                `json:"context_hash,omitempty"`
	Language           string                `json:"language"`
	Project            ProjectRef            `json:"project"`
	Task               TaskRef               `json:"task"`
	Selection          *Selection            `json:"selection,omitempty"`
	Idea               *IdeaRef              `json:"idea,omitempty"`
	Requirements       []RequirementRef      `json:"requirements,omitempty"`
	Architecture       *Architecture         `json:"architecture,omitempty"`
	DesignSystem       *DesignSystem         `json:"design_system,omitempty"`
	UISpecifications   []UISpecification     `json:"ui_specifications,omitempty"`
	BackendBindings    []BindingRef          `json:"backend_bindings,omitempty"`
	ValidationRules    []ValidationRuleRef   `json:"validation_rules,omitempty"`
	SourceContext      *SourceContext        `json:"source_context,omitempty"`
	Constraints        []string              `json:"constraints,omitempty"`
	AcceptanceCriteria []AcceptanceCriterion `json:"acceptance_criteria,omitempty"`
	History            *History              `json:"history,omitempty"`
	Unknowns           []string              `json:"unknowns"`
	Budget             Budget                `json:"budget"`

	// Packs adalah metadata seluruh pack (termasuk pack utama). Tidak ikut JSON.
	Packs []Pack `json:"-"`
}

// Pack merangkum satu context pack yang dipersist.
type Pack struct {
	Index       int
	PackID      string
	ContextHash string
	Tokens      int
	JSON        string
}

// ProjectRef adalah ringkasan proyek.
type ProjectRef struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Progress    *Progress `json:"progress,omitempty"`
}

// Progress adalah Overall Progress deterministik (PRD §4.2).
type Progress struct {
	Overall int `json:"overall"`
}

// TaskRef adalah konteks task saat ini.
type TaskRef struct {
	ID          string `json:"id,omitempty"`
	Type        string `json:"type"`
	Instruction string `json:"instruction,omitempty"`
}

// Selection adalah node/halaman terpilih.
type Selection struct {
	NodeID  string        `json:"node_id,omitempty"`
	NodeKey string        `json:"node_key,omitempty"`
	PageID  string        `json:"page_id,omitempty"`
	Node    *SelectedNode `json:"node,omitempty"`
}

// SelectedNode adalah detail node terpilih (prioritas P1).
type SelectedNode struct {
	ID              string         `json:"id"`
	PageID          string         `json:"page_id,omitempty"`
	NodeKey         string         `json:"node_key"`
	Tag             string         `json:"tag,omitempty"`
	Label           string         `json:"label,omitempty"`
	ParentID        string         `json:"parent_id,omitempty"`
	Classes         string         `json:"classes,omitempty"`
	TailwindClasses string         `json:"tailwind_classes,omitempty"`
	Spec            map[string]any `json:"spec,omitempty"`
}

// IdeaRef adalah ringkasan The Idea proyek.
type IdeaRef struct {
	WhatToBuild     string `json:"what_to_build,omitempty"`
	Problem         string `json:"problem,omitempty"`
	Solution        string `json:"solution,omitempty"`
	ExpectedOutcome string `json:"expected_outcome,omitempty"`
	TargetUsers     string `json:"target_users,omitempty"`
	Scope           string `json:"scope,omitempty"`
	OutOfScope      string `json:"out_of_scope,omitempty"`
	Constraints     string `json:"constraints,omitempty"`
}

// RequirementRef adalah requirement approved.
type RequirementRef struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	Kind        string `json:"kind"`
	Version     int    `json:"version,omitempty"`
}

// Architecture merangkum keputusan arsitektur approved/locked.
type Architecture struct {
	Locked    bool          `json:"locked"`
	Decisions []DecisionRef `json:"decisions"`
}

// DecisionRef adalah satu keputusan arsitektur.
type DecisionRef struct {
	ID           string   `json:"id"`
	Code         string   `json:"code"`
	Title        string   `json:"title"`
	Description  string   `json:"description,omitempty"`
	Rationale    string   `json:"rationale,omitempty"`
	Alternatives []string `json:"alternatives,omitempty"`
	Status       string   `json:"status"`
	Locked       bool     `json:"locked"`
	Version      int      `json:"version,omitempty"`
	ApprovedAt   string   `json:"approved_at,omitempty"`
	LockedAt     string   `json:"locked_at,omitempty"`
}

// DesignSystem adalah token proyek.
type DesignSystem struct {
	Tokens []TokenRef `json:"tokens"`
}

// TokenRef adalah satu design token.
type TokenRef struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Key      string `json:"key"`
	Value    string `json:"value"`
	Notes    string `json:"notes,omitempty"`
}

// UISpecification adalah halaman/node/relasi/interaksi/state UI.
type UISpecification struct {
	Kind            string         `json:"kind"`
	ID              string         `json:"id,omitempty"`
	PageID          string         `json:"page_id,omitempty"`
	NodeID          string         `json:"node_id,omitempty"`
	NodeKey         string         `json:"node_key,omitempty"`
	Name            string         `json:"name,omitempty"`
	Route           string         `json:"route,omitempty"`
	Description     string         `json:"description,omitempty"`
	Layout          map[string]any `json:"layout,omitempty"`
	Tag             string         `json:"tag,omitempty"`
	Label           string         `json:"label,omitempty"`
	ParentID        string         `json:"parent_id,omitempty"`
	Classes         string         `json:"classes,omitempty"`
	TailwindClasses string         `json:"tailwind_classes,omitempty"`
	Spec            map[string]any `json:"spec,omitempty"`
	FromNodeID      string         `json:"from_node_id,omitempty"`
	ToNodeID        string         `json:"to_node_id,omitempty"`
	Relation        string         `json:"relation,omitempty"`
	Event           string         `json:"event,omitempty"`
	EffectType      string         `json:"effect_type,omitempty"`
	Target          string         `json:"target,omitempty"`
	State           string         `json:"state,omitempty"`
}

// BindingRef adalah backend binding terkait.
type BindingRef struct {
	ID             string         `json:"id"`
	NodeID         string         `json:"node_id"`
	NodeKey        string         `json:"node_key,omitempty"`
	EndpointID     string         `json:"endpoint_id,omitempty"`
	Method         string         `json:"method,omitempty"`
	Route          string         `json:"route,omitempty"`
	Status         string         `json:"status"`
	Locked         bool           `json:"locked"`
	RequestSchema  map[string]any `json:"request_schema,omitempty"`
	ResponseSchema map[string]any `json:"response_schema,omitempty"`
	DBMapping      map[string]any `json:"db_mapping,omitempty"`
	Validation     []any          `json:"validation,omitempty"`
	ErrorHandling  map[string]any `json:"error_handling,omitempty"`
}

// ValidationRuleRef adalah aturan validasi backend (P0).
type ValidationRuleRef struct {
	ID         string `json:"id"`
	BindingID  string `json:"binding_id,omitempty"`
	EndpointID string `json:"endpoint_id,omitempty"`
	Field      string `json:"field"`
	Rule       string `json:"rule"`
	Value      string `json:"value,omitempty"`
	Message    string `json:"message,omitempty"`
}

// AcceptanceCriterion adalah acceptance criterion approved (P0).
type AcceptanceCriterion struct {
	ID            string `json:"id,omitempty"`
	RequirementID string `json:"requirement_id,omitempty"`
	StoryID       string `json:"story_id,omitempty"`
	Given         string `json:"given"`
	When          string `json:"when"`
	Then          string `json:"then"`
}

// SourceContext adalah file sumber & status Git workspace.
type SourceContext struct {
	Files     []SourceFile `json:"files,omitempty"`
	GitStatus string       `json:"git_status,omitempty"`
}

// SourceFile adalah isi file relevan yang dibatasi ukurannya.
type SourceFile struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	Content   string `json:"content"`
	Truncated bool   `json:"truncated,omitempty"`
}

// History adalah riwayat/ringkasan lain (P4).
type History struct {
	ChatMessages []ChatMessage    `json:"chat_messages,omitempty"`
	OpenErrors   []ErrorRef       `json:"open_errors,omitempty"`
	RecentTasks  []HistoryTaskRef `json:"recent_tasks,omitempty"`
}

// ChatMessage adalah pesan chat arsitektur terbaru.
type ChatMessage struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	CreatedAt string `json:"created_at,omitempty"`
}

// ErrorRef adalah debug log open terbaru.
type ErrorRef struct {
	ID        string `json:"id,omitempty"`
	Severity  string `json:"severity,omitempty"`
	Source    string `json:"source,omitempty"`
	NodeKey   string `json:"node_key,omitempty"`
	Message   string `json:"message"`
	CreatedAt string `json:"created_at,omitempty"`
}

// HistoryTaskRef adalah task AI terbaru.
type HistoryTaskRef struct {
	ID          string `json:"id,omitempty"`
	TaskType    string `json:"task_type,omitempty"`
	Status      string `json:"status"`
	Instruction string `json:"instruction,omitempty"`
	CreatedAt   string `json:"created_at,omitempty"`
}

// Budget merangkum penggunaan token & pack.
type Budget struct {
	MaxTokens  int           `json:"max_tokens"`
	UsedTokens int           `json:"used_tokens"`
	Packs      int           `json:"packs"`
	Omitted    []OmittedItem `json:"omitted"`
}

// OmittedItem mencatat bagian yang tidak dikirim karena budget/ukuran.
type OmittedItem struct {
	Section string `json:"section"`
	Reason  string `json:"reason"`
	Item    string `json:"item,omitempty"`
}
