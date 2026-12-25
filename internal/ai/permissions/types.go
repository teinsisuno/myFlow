package permissions

import "myflow/internal/apperr"

// Status approval (CHECK approvals.status).
const (
	StatusPending  = "pending"
	StatusApproved = "approved"
	StatusDenied   = "denied"
	StatusExpired  = "expired"
)

// Risk (CHECK approvals.risk).
const (
	RiskLow    = "low"
	RiskMedium = "medium"
	RiskHigh   = "high"
)

// Setting keys.
const (
	settingPolicy    = "agent_policy"
	settingAllowlist = "terminal_allowlist"
	globalAllowlist  = "agent.allowlist"
)

// Aksi audit.
const (
	actionApprovalRequest = "approval.request"
	actionApprovalApprove = "approval.approve"
	actionApprovalDeny    = "approval.deny"
	actionApprovalExpire  = "approval.expire"
	actionApprovalUsed    = "approval.used"
	actionPolicySet       = "agent.policy.set"
	actionAllowlistSet    = "agent.allowlist.set"
)

// Action adalah satu tindakan yang akan diotorisasi sebelum dieksekusi.
type Action struct {
	Type      string         `json:"type"`
	ProjectID string         `json:"projectId"`
	TaskID    string         `json:"taskId,omitempty"`
	Target    string         `json:"target,omitempty"`
	Params    map[string]any `json:"params,omitempty"`
	// ApprovalID adalah bukti approval untuk CheckApproved; tidak ikut hash aksi.
	ApprovalID string `json:"approvalId,omitempty"`
}

// Decision adalah hasil otorisasi Permission Engine.
type Decision struct {
	Allowed       bool          `json:"allowed"`
	NeedsApproval bool          `json:"needsApproval"`
	ApprovalID    string        `json:"approvalId,omitempty"`
	Reason        string        `json:"reason"`
	Error         *apperr.Error `json:"error,omitempty"`
}

// Policy adalah kebijakan izin per proyek (project_settings.agent_policy).
type Policy struct {
	MaxAutoLevel Level `json:"maxAutoLevel"`
}

// Approval adalah representasi approvals untuk UI/binding.
type Approval struct {
	ID          string `json:"id"`
	ProjectID   string `json:"projectId"`
	TaskID      string `json:"taskId"`
	ActionType  string `json:"actionType"`
	ActionHash  string `json:"actionHash"`
	Action      Action `json:"action"`
	Target      string `json:"target"`
	Level       string `json:"level"`
	Risk        string `json:"risk"`
	Status      string `json:"status"`
	RequestedAt string `json:"requestedAt"`
	DecidedAt   string `json:"decidedAt"`
	DecidedNote string `json:"decidedNote"`
	ExpiresAt   string `json:"expiresAt"`
}

// ApprovalFilter membatasi daftar approval riwayat.
type ApprovalFilter struct {
	Status         string `json:"status"`
	Limit          int    `json:"limit"`
	ExcludePending bool   `json:"excludePending,omitempty"`
}
