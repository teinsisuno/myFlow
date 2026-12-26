package convert

import (
	"context"
	"encoding/json"
	"strings"

	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/architecture"
)

// pointerSpec adalah objek pointer dari output AI (dipakai semua schema convert_*).
type pointerSpec struct {
	Path      string `json:"path"`
	LineStart int    `json:"lineStart"`
	LineEnd   int    `json:"lineEnd"`
	Symbol    string `json:"symbol"`
	Note      string `json:"note"`
	EntityKey string `json:"entityKey"`
}

type ideaOutput struct {
	WhatToBuild        string        `json:"whatToBuild"`
	Problem            string        `json:"problem"`
	Solution           string        `json:"solution"`
	ExpectedOutcome    string        `json:"expectedOutcome"`
	Description        string        `json:"description"`
	TargetUsers        string        `json:"targetUsers"`
	BusinessObjectives string        `json:"businessObjectives"`
	Scope              string        `json:"scope"`
	OutOfScope         string        `json:"outOfScope"`
	Constraints        string        `json:"constraints"`
	Assumptions        string        `json:"assumptions"`
	Risks              string        `json:"risks"`
	Pointers           []pointerSpec `json:"pointers"`
}

type archDecisionItem struct {
	Key          string   `json:"key"`
	Code         string   `json:"code"`
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	Rationale    string   `json:"rationale"`
	Alternatives []string `json:"alternatives"`
}

type decisionsOutput struct {
	Decisions []archDecisionItem `json:"decisions"`
	Pointers  []pointerSpec      `json:"pointers"`
}

type archEntryItem struct {
	Path        string `json:"path"`
	Type        string `json:"type"`
	Description string `json:"description"`
}

type archModuleItem struct {
	Key            string   `json:"key"`
	Name           string   `json:"name"`
	Folder         string   `json:"folder"`
	Responsibility string   `json:"responsibility"`
	Description    string   `json:"description"`
	DependsOn      []string `json:"dependsOn"`
}

type structureOutput struct {
	Summary  string           `json:"summary"`
	Entries  []archEntryItem  `json:"entries"`
	Modules  []archModuleItem `json:"modules"`
	Pointers []pointerSpec    `json:"pointers"`
}

type dbDiagramOutput struct {
	Title    string        `json:"title"`
	Source   string        `json:"source"`
	Notes    string        `json:"notes"`
	Pointers []pointerSpec `json:"pointers"`
}

type designTokenItem struct {
	Category string `json:"category"`
	TokenKey string `json:"tokenKey"`
	Value    string `json:"value"`
	Notes    string `json:"notes"`
}

type designComponentItem struct {
	Name         string `json:"name"`
	Category     string `json:"category"`
	Variant      string `json:"variant"`
	Description  string `json:"description"`
	HTMLTemplate string `json:"htmlTemplate"`
	CSS          string `json:"css"`
}

type designOutput struct {
	Tokens     []designTokenItem     `json:"tokens"`
	Components []designComponentItem `json:"components"`
	Pointers   []pointerSpec         `json:"pointers"`
}

type uiuxPageItem struct {
	Name        string        `json:"name"`
	Route       string        `json:"route"`
	Description string        `json:"description"`
	Pointers    []pointerSpec `json:"pointers"`
}

type uiuxOutput struct {
	Pages    []uiuxPageItem `json:"pages"`
	Pointers []pointerSpec  `json:"pointers"`
}

type backendEndpointItem struct {
	Method      string        `json:"method"`
	Route       string        `json:"route"`
	Summary     string        `json:"summary"`
	Description string        `json:"description"`
	Pointers    []pointerSpec `json:"pointers"`
}

type backendColumnItem struct {
	Name     string `json:"name"`
	DataType string `json:"dataType"`
	Nullable bool   `json:"nullable"`
	Notes    string `json:"notes"`
}

type backendSchemaItem struct {
	TableName   string              `json:"tableName"`
	Description string              `json:"description"`
	Columns     []backendColumnItem `json:"columns"`
	Pointers    []pointerSpec       `json:"pointers"`
}

type backendOutput struct {
	Endpoints []backendEndpointItem `json:"endpoints"`
	Schemas   []backendSchemaItem   `json:"schemas"`
	Pointers  []pointerSpec         `json:"pointers"`
}

type aiStepConfig struct {
	TaskType    string
	Schema      string
	Instruction string
}

var aiStepConfigs = map[string]aiStepConfig{
	StepIdea: {
		TaskType: "convert_idea", Schema: "convert_idea",
		Instruction: "Analisis kode proyek pada digest lalu susun The Idea: apa yang dibangun, masalah, solusi, hasil yang diharapkan, deskripsi, pengguna sasaran, tujuan bisnis, lingkup, di luar lingkup, batasan, asumsi, dan risiko. Laporkan hanya yang didukung kode; kosongkan field yang tidak dapat disimpulkan. Sertakan pointer path file sumber (relatif terhadap root workspace) yang mendukung, dengan lineStart/lineEnd bila diketahui.",
	},
	StepArchDecisions: {
		TaskType: "convert_arch_decisions", Schema: "convert_arch_decisions",
		Instruction: "Identifikasi keputusan arsitektur yang terlihat di kode (teknologi, pola, batasan, struktur data) menjadi daftar keputusan: key slug unik, code ADR-NNN, title, description, rationale, alternatives. Sertakan pointer file sumber yang relevan.",
	},
	StepArchStructure: {
		TaskType: "convert_arch_structure", Schema: "convert_arch_structure",
		Instruction: "Susun struktur folder & modul proyek dari pohon direktori dan kode: summary, entries (folder/file penting dengan deskripsi), dan modules (key, name, folder, responsibility, description, dependsOn memakai key modul lain). Sertakan pointer file sumber.",
	},
	StepArchDB: {
		TaskType: "convert_arch_db", Schema: "convert_arch_db",
		Instruction: "Susun diagram database Mermaid (source wajib diawali `erDiagram`) dari model/migrasi/skema SQL yang ada di kode, beserta title dan notes. Jangan mengarang tabel yang tidak ada. Sertakan pointer file sumber.",
	},
	StepDesign: {
		TaskType: "convert_design", Schema: "convert_design",
		Instruction: "Ekstrak design token (warna, tipografi, spacing, radius, shadow, breakpoint, layout) dari CSS/theme/tailwind config kode dan daftar komponen UI yang terlihat (name, category sesuai enum schema, variant, description, htmlTemplate, css). Nilai token harus nilai nyata dari kode. Sertakan pointer file sumber.",
	},
	StepUIUX: {
		TaskType: "convert_uiux", Schema: "convert_uiux",
		Instruction: "Daftar halaman UI proyek dari router dan file halaman/template yang ada: name, route (diawali /), description. Jangan mengarang halaman. Sertakan pointer file sumber per halaman.",
	},
	StepBackend: {
		TaskType: "convert_backend", Schema: "convert_backend",
		Instruction: "Daftar endpoint API (method, route dengan parameter :name, summary, description) dan skema tabel database (tableName, description, columns: name, dataType, nullable, notes) dari kode route/handler/model/migrasi. Laporkan hanya yang ada di kode. Sertakan pointer file sumber.",
	},
}

const msgAINotConfigured = "Belum ada provider/model AI yang dikonfigurasi. Atur di Settings lalu jalankan analisis."

func decodeAIOutput(data any, dst any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Output AI tidak dapat dibaca.", err)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return apperr.New(apperr.CodeAIInvalidOutput, "Output AI tidak sesuai kontrak langkah.").WithDetail("error", err.Error())
	}
	return nil
}

func pointerRows(entityType, entityID string, specs []pointerSpec) []pointerRow {
	out := make([]pointerRow, 0, len(specs))
	for _, p := range specs {
		if strings.TrimSpace(p.Path) == "" {
			continue
		}
		out = append(out, pointerRow{
			EntityType: entityType, EntityID: entityID, RelPath: p.Path,
			LineStart: p.LineStart, LineEnd: p.LineEnd, Symbol: p.Symbol, Note: p.Note,
		})
	}
	return out
}

// buildAIPrompt menggabungkan instruksi langkah, ringkasan langkah sebelumnya,
// dan digest kode. Digest tidak pernah disimpan ke DB atau log.
func (s *Service) buildAIPrompt(ctx context.Context, projectID, conversionID, step string) (string, error) {
	cfg, ok := aiStepConfigs[step]
	if !ok {
		return "", apperr.New(apperr.CodeAppInternal, "Langkah AI tidak dikenal.")
	}
	digest, _, err := s.buildDigest(ctx, projectID, step)
	if err != nil {
		return "", err
	}
	conv, err := s.loadConversion(ctx, conversionID)
	if err != nil {
		return "", err
	}
	prior := map[string]any{}
	for _, st := range conv.Steps {
		if st.Position < stepPosition(step) && st.Status == StepDone && len(st.Summary) > 0 {
			prior[st.Step] = st.Summary
		}
	}
	priorRaw, _ := json.Marshal(prior)
	var b strings.Builder
	b.WriteString(cfg.Instruction)
	b.WriteString("\n\nJawab dalam bahasa Indonesia. Jangan mengarang file, simbol, atau fakta yang tidak ada di kode.\n\n")
	b.WriteString("Ringkasan langkah sebelumnya (JSON):\n")
	b.Write(priorRaw)
	b.WriteString("\n\nDigest kode proyek (file terpilih):\n")
	b.WriteString(digest)
	return b.String(), nil
}

func stepPosition(step string) int {
	for i, s := range stepOrder {
		if s == step {
			return i
		}
	}
	return -1
}

// runAIStep memanggil AI untuk satu langkah, menerapkan hasilnya, dan
// mengembalikan ringkasan langkah. Error dari AI/validasi dikembalikan apa
// adanya (status langkah diurus pemanggil).
func (s *Service) runAIStep(ctx context.Context, projectID, conversionID, step string) (map[string]any, error) {
	cfg, ok := aiStepConfigs[step]
	if !ok {
		return nil, apperr.New(apperr.CodeAppInternal, "Langkah AI tidak dikenal.")
	}
	if s.tasks == nil {
		return nil, apperr.New(apperr.CodeAIConfig, msgAINotConfigured)
	}
	prompt, err := s.buildAIPrompt(ctx, projectID, conversionID, step)
	if err != nil {
		return nil, err
	}
	res, err := s.tasks.RunAssistantTask(ctx, tasks.TaskSpec{
		ProjectID:       projectID,
		Type:            cfg.TaskType,
		SchemaName:      cfg.Schema,
		Instruction:     cfg.Instruction,
		Prompt:          prompt,
		Language:        "id",
		PermissionLevel: 1,
	})
	if err != nil {
		return nil, err
	}
	if res == nil || !res.OK || res.Data == nil {
		return nil, apperr.New(apperr.CodeAIInvalidOutput, "Output AI tidak valid.")
	}
	dataMap, ok := res.Data.(map[string]any)
	if !ok {
		return nil, apperr.New(apperr.CodeAIInvalidOutput, "Output AI harus berupa objek JSON.")
	}
	return s.applyStep(ctx, projectID, conversionID, step, dataMap)
}

// applyResult adalah hasil penerapan satu langkah ke tabel domain.
type applyResult struct {
	Summary    map[string]any
	Module     string
	EntityType string
	EntityID   string // non-empty → replaceEntityPointers; kosong → replacePointers(module)
	Pointers   []pointerRow
}

// applyStep menerapkan output AI satu langkah ke service domain dan
// menyimpan pointer.
func (s *Service) applyStep(ctx context.Context, projectID, conversionID, step string, data map[string]any) (map[string]any, error) {
	var res applyResult
	var err error
	switch step {
	case StepIdea:
		var out ideaOutput
		if err = decodeAIOutput(data, &out); err != nil {
			return nil, err
		}
		res, err = s.applyIdea(ctx, projectID, out)
	case StepArchDecisions:
		var out decisionsOutput
		if err = decodeAIOutput(data, &out); err != nil {
			return nil, err
		}
		res, err = s.applyArchDecisions(ctx, projectID, out)
	case StepArchStructure:
		var out structureOutput
		if err = decodeAIOutput(data, &out); err != nil {
			return nil, err
		}
		res, err = s.applyArchStructure(ctx, projectID, out)
	case StepArchDB:
		var out dbDiagramOutput
		if err = decodeAIOutput(data, &out); err != nil {
			return nil, err
		}
		res, err = s.applyArchDB(ctx, projectID, out)
	case StepDesign:
		var out designOutput
		if err = decodeAIOutput(data, &out); err != nil {
			return nil, err
		}
		res, err = s.applyDesign(ctx, projectID, out)
	case StepUIUX:
		var out uiuxOutput
		if err = decodeAIOutput(data, &out); err != nil {
			return nil, err
		}
		res, err = s.applyUIUX(ctx, projectID, out)
	case StepBackend:
		var out backendOutput
		if err = decodeAIOutput(data, &out); err != nil {
			return nil, err
		}
		res, err = s.applyBackend(ctx, projectID, out)
	default:
		return nil, apperr.New(apperr.CodeAppInternal, "Penerapan langkah "+step+" belum tersedia.")
	}
	if err != nil {
		return nil, err
	}
	if res.EntityID != "" {
		if err := s.replaceEntityPointers(ctx, projectID, conversionID, res.Module, res.EntityType, res.EntityID, res.Pointers); err != nil {
			return nil, err
		}
	} else if res.Module != "" {
		if err := s.replacePointers(ctx, projectID, conversionID, res.Module, res.Pointers); err != nil {
			return nil, err
		}
	}
	return res.Summary, nil
}

// archDecisionContent memetakan item AI ke tipe konten dokumen keputusan.
func toDecisionsDoc(out decisionsOutput) architecture.DecisionsDoc {
	doc := architecture.DecisionsDoc{Decisions: make([]architecture.DecisionDocItem, 0, len(out.Decisions))}
	for _, d := range out.Decisions {
		alts := d.Alternatives
		if alts == nil {
			alts = []string{}
		}
		doc.Decisions = append(doc.Decisions, architecture.DecisionDocItem{
			Key: d.Key, Code: d.Code, Title: d.Title, Description: d.Description,
			Rationale: d.Rationale, Alternatives: alts,
		})
	}
	return doc
}

func toStructureDoc(out structureOutput) architecture.StructureDoc {
	doc := architecture.StructureDoc{
		Summary: out.Summary,
		Entries: make([]architecture.FolderEntry, 0, len(out.Entries)),
		Modules: make([]architecture.StructureModule, 0, len(out.Modules)),
	}
	for _, e := range out.Entries {
		doc.Entries = append(doc.Entries, architecture.FolderEntry{Path: e.Path, Type: e.Type, Description: e.Description})
	}
	for _, m := range out.Modules {
		deps := m.DependsOn
		if deps == nil {
			deps = []string{}
		}
		doc.Modules = append(doc.Modules, architecture.StructureModule{
			Key: m.Key, Name: m.Name, Folder: m.Folder, Responsibility: m.Responsibility,
			Description: m.Description, DependsOn: deps,
		})
	}
	return doc
}

func toDBDiagramDoc(out dbDiagramOutput) architecture.DBDiagramDoc {
	return architecture.DBDiagramDoc{Title: out.Title, Source: out.Source, Notes: out.Notes}
}
