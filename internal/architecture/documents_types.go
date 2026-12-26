package architecture

import (
	"encoding/json"
	"strconv"
)

// Konstanta tab dan status dokumen arsitektur (tabel architecture_documents).
const (
	DocTabDecisions = "decisions"
	DocTabStructure = "structure"
	DocTabDBDiagram = "db_diagram"

	DocStatusDraft = "draft"
	DocStatusFinal = "final"
)

// Document adalah satu dokumen arsitektur per tab milik proyek.
type Document struct {
	ID          string          `json:"id"`
	ProjectID   string          `json:"projectId"`
	Tab         string          `json:"tab"`
	Version     int             `json:"version"`
	Status      string          `json:"status"`
	Content     json.RawMessage `json:"content"`
	CreatedAt   string          `json:"createdAt"`
	UpdatedAt   string          `json:"updatedAt"`
	ApprovedAt  string          `json:"approvedAt"`
	RevisionSeq int             `json:"-"`
}

// RevisionToken mengidentifikasi status dokumen untuk optimistic concurrency:
// gabungan ID (berubah setelah reset) dan revision_seq (naik tiap mutasi).
func (d Document) RevisionToken() string {
	return d.ID + ":" + strconv.Itoa(d.RevisionSeq)
}

// DocumentMessage adalah satu pesan chat revisi pada tab dokumen.
type DocumentMessage struct {
	ID         string         `json:"id"`
	DocumentID string         `json:"documentId"`
	Role       string         `json:"role"`
	Content    string         `json:"content"`
	Meta       map[string]any `json:"meta"`
	CreatedAt  string         `json:"createdAt"`
}

// RevisionResult adalah hasil satu permintaan revisi dokumen lewat chat AI.
type RevisionResult struct {
	Document         Document        `json:"document"`
	UserMessage      DocumentMessage `json:"userMessage"`
	AssistantMessage DocumentMessage `json:"assistantMessage"`
	TaskID           string          `json:"taskId"`
}

// DecisionsDoc adalah konten dokumen tab Keputusan.
type DecisionsDoc struct {
	Decisions []DecisionDocItem `json:"decisions"`
}

// DecisionDocItem adalah satu keputusan dalam dokumen Keputusan.
type DecisionDocItem struct {
	Key          string   `json:"key"`
	Code         string   `json:"code,omitempty"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Rationale    string   `json:"rationale"`
	Alternatives []string `json:"alternatives"`
}

// StructureDoc adalah konten dokumen tab Struktur Folder & Modul.
type StructureDoc struct {
	Summary string            `json:"summary"`
	Entries []FolderEntry     `json:"entries"`
	Modules []StructureModule `json:"modules"`
}

// FolderEntry adalah satu folder/file dalam struktur folder proyek.
type FolderEntry struct {
	Path        string `json:"path"`
	Type        string `json:"type"`
	Description string `json:"description"`
}

// StructureModule adalah satu modul arsitektur dalam dokumen struktur.
type StructureModule struct {
	Key            string   `json:"key"`
	Name           string   `json:"name"`
	Folder         string   `json:"folder"`
	Responsibility string   `json:"responsibility"`
	Description    string   `json:"description"`
	DependsOn      []string `json:"dependsOn"`
}

// DBDiagramDoc adalah konten dokumen tab Diagram DB.
type DBDiagramDoc struct {
	Title  string `json:"title"`
	Source string `json:"source"`
	Notes  string `json:"notes"`
}
