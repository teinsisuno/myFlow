// Package exportx mengimplementasikan export & import spesifikasi proyek
// MyFlow (PRD §17, sesi 18): format json, markdown, html, zip, sql, openapi,
// dan git — tanpa rahasia — serta impor tervalidasi dalam satu transaksi.
package exportx

import (
	"context"

	aicontext "myflow/internal/ai/context"
	"myflow/internal/knowledge"
)

// FormatVersion adalah versi skema payload export JSON/ZIP.
const FormatVersion = 1

// Format export yang didukung.
const (
	FormatJSON     = "json"
	FormatMarkdown = "markdown"
	FormatHTML     = "html"
	FormatZip      = "zip"
	FormatSQL      = "sql"
	FormatOpenAPI  = "openapi"
	FormatGit      = "git"
)

// Section ID yang didukung. "entire" adalah pemilih (selector) yang
// diekspansi menjadi semua section.
const (
	SectionEntire       = "entire"
	SectionRequirements = "requirements"
	SectionArchitecture = "architecture"
	SectionDesign       = "design"
	SectionUIUX         = "uiux"
	SectionBackend      = "backend"
	SectionAIContext    = "ai_context"
	SectionKnowledge    = "knowledge"
)

// AllSections adalah urutan section konkret (tanpa "entire").
var AllSections = []string{
	SectionRequirements,
	SectionArchitecture,
	SectionDesign,
	SectionUIUX,
	SectionBackend,
	SectionAIContext,
	SectionKnowledge,
}

// SectionLabels adalah label human-readable (Markdown/HTML).
var SectionLabels = map[string]string{
	SectionRequirements: "Requirements",
	SectionArchitecture: "Architecture",
	SectionDesign:       "Design System",
	SectionUIUX:         "UI/UX",
	SectionBackend:      "Backend",
	SectionAIContext:    "AI Context",
	SectionKnowledge:    "Full Project Knowledge",
}

// sectionExportTables adalah tabel yang diekspor per section.
var sectionExportTables = map[string][]string{
	SectionRequirements: {"project_ideas", "requirements", "user_stories", "acceptance_criteria"},
	SectionArchitecture: {"architecture_decisions", "architecture_modules", "architecture_diagrams", "architecture_chats"},
	SectionDesign:       {"design_tokens", "design_components", "component_versions"},
	SectionUIUX:         {"ui_pages", "ui_nodes", "ui_node_relationships", "ui_states", "ui_interactions", "ui_versions"},
	SectionBackend:      {"api_endpoints", "database_schemas", "database_columns", "backend_bindings", "validation_rules", "response_schemas"},
	SectionAIContext:    {"ai_agent_configs"},
	SectionKnowledge:    {"knowledge_index"},
}

// SectionOfTable memetakan nama tabel → section.
var SectionOfTable = func() map[string]string {
	m := map[string]string{}
	for sec, tables := range sectionExportTables {
		for _, tb := range tables {
			m[tb] = sec
		}
	}
	return m
}()

// importTableOrder adalah urutan INSERT yang aman FK (parent sebelum child).
// knowledge_index tidak diimpor langsung — dibangun ulang lewat ReindexProject.
var importTableOrder = []string{
	"project_ideas",
	"requirements", "user_stories", "acceptance_criteria",
	"architecture_decisions", "architecture_modules", "architecture_diagrams", "architecture_chats",
	"design_tokens", "design_components", "component_versions",
	"database_schemas", "database_columns", "api_endpoints",
	"ui_pages", "ui_nodes", "ui_node_relationships", "ui_states", "ui_interactions", "ui_versions",
	"backend_bindings", "validation_rules", "response_schemas",
	"ai_agent_configs",
}

// fkRefs memetakan kolom FK → tabel referensi untuk remap ID saat import.
var fkRefs = map[string]map[string]string{
	"user_stories":          {"requirement_id": "requirements"},
	"acceptance_criteria":   {"requirement_id": "requirements", "story_id": "user_stories"},
	"component_versions":    {"component_id": "design_components"},
	"database_columns":      {"schema_id": "database_schemas"},
	"ui_nodes":              {"page_id": "ui_pages", "parent_id": "ui_nodes"},
	"ui_node_relationships": {"from_node_id": "ui_nodes", "to_node_id": "ui_nodes"},
	"ui_states":             {"node_id": "ui_nodes"},
	"ui_interactions":       {"node_id": "ui_nodes"},
	"ui_versions":           {"page_id": "ui_pages"},
	"backend_bindings":      {"node_id": "ui_nodes", "endpoint_id": "api_endpoints"},
	"validation_rules":      {"binding_id": "backend_bindings", "endpoint_id": "api_endpoints"},
	"response_schemas":      {"endpoint_id": "api_endpoints", "binding_id": "backend_bindings"},
}

// ProjectMeta adalah metadata proyek dalam payload export.
type ProjectMeta struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	TemplateKey string            `json:"template_key,omitempty"`
	Settings    map[string]string `json:"settings,omitempty"`
}

// Section adalah isi satu bagian export.
type Section struct {
	Tables  map[string][]map[string]any `json:"tables,omitempty"`
	Context map[string]any              `json:"context,omitempty"`
	Summary map[string]any              `json:"summary,omitempty"`
}

// Payload adalah format JSON standar MyFlow export/import.
type Payload struct {
	FormatVersion int                `json:"format_version"`
	AppVersion    string             `json:"app_version"`
	ExportedAt    string             `json:"exported_at"`
	Project       ProjectMeta        `json:"project"`
	Sections      map[string]Section `json:"sections"`
}

// ExportRequest adalah permintaan export.
type ExportRequest struct {
	ProjectID string   `json:"projectId"`
	Sections  []string `json:"sections"`
	Format    string   `json:"format"`
}

// ExportResult adalah hasil Build export (konten siap disimpan).
type ExportResult struct {
	Data        []byte   `json:"-"`
	FileName    string   `json:"fileName"`
	Format      string   `json:"format"`
	Sections    []string `json:"sections"`
	ContentType string   `json:"contentType"`
	SizeBytes   int64    `json:"sizeBytes"`
}

// Conflict adalah konflik keunikan yang ditemukan saat validasi import.
type Conflict struct {
	Entity string `json:"entity"`
	Value  string `json:"value"`
	Reason string `json:"reason"`
}

// ImportPreview adalah ringkasan file import tanpa perubahan DB.
type ImportPreview struct {
	SourcePath    string         `json:"sourcePath"`
	FileName      string         `json:"fileName"`
	Format        string         `json:"format"`
	FormatVersion int            `json:"formatVersion"`
	AppVersion    string         `json:"appVersion"`
	ExportedAt    string         `json:"exportedAt"`
	Project       ProjectMeta    `json:"project"`
	Sections      []string       `json:"sections"`
	Counts        map[string]int `json:"counts"`
	TableCounts   map[string]int `json:"tableCounts,omitempty"`
	Warnings      []string       `json:"warnings"`
	Conflicts     []Conflict     `json:"conflicts"`
	Importable    bool           `json:"importable"`
}

// ImportResult adalah hasil import yang berhasil.
type ImportResult struct {
	ProjectID   string         `json:"projectId"`
	ProjectName string         `json:"projectName"`
	Status      string         `json:"status"`
	Sections    []string       `json:"sections"`
	Counts      map[string]int `json:"counts"`
	Warnings    []string       `json:"warnings"`
	Reindexed   bool           `json:"reindexed"`
}

// ContextCompiler dipenuhi *aicontext.Compiler.
type ContextCompiler interface {
	Compile(ctx context.Context, req aicontext.CompileRequest) (*aicontext.Context, error)
}

// KnowledgeIndexer dipenuhi *knowledge.Service.
type KnowledgeIndexer interface {
	ReindexProject(ctx context.Context, projectID string) (knowledge.ReindexResult, error)
}
