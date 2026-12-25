package features

import (
	"context"
	"strings"

	"myflow/internal/idea"
)

const (
	IdeaActionAnalyze        = "analyze"
	IdeaActionRefine         = "refine_requirement"
	IdeaActionMissing        = "detect_missing"
	IdeaActionStories        = "generate_stories"
	IdeaActionCriteria       = "generate_criteria"
	IdeaActionDocument       = "generate_document"
	ideaInsightDefaultTitle  = "Temuan AI The Idea"
	ideaInsightTitleAnalyze  = "Analisis Ide"
	ideaInsightTitleMissing  = "Kebutuhan yang Hilang"
	ideaInsightTitleDocument = "Dokumen Requirement"
	ideaInsightTitleRefine   = "Penyempurnaan Requirement"
	ideaInsightTitleStories  = "User Stories"
	ideaInsightTitleCriteria = "Acceptance Criteria"
)

// IdeaAiGenerate menjalankan aksi AI di The Idea:
// analyze, refine_requirement, detect_missing, generate_stories,
// generate_criteria, generate_document.
//
// Output tervalidasi (requirement_draft) dipersist sebagai draft resmi
// ber-source ai: requirements/user_stories/acceptance_criteria selalu
// berstatus draft (tidak pernah auto-approved); missing/risks/document
// disimpan sebagai usulan idea_insight untuk panel "Usulan AI". Output invalid
// tidak menghasilkan draft/usulan dan dikembalikan apa adanya (raw + errors).
func (s *Service) IdeaAiGenerate(ctx context.Context, projectID string, req IdeaAiRequest) (*GenerationResult, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return nil, err
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	extraInstruction := strings.TrimSpace(req.Instruction)
	if len([]rune(extraInstruction)) > maxInstructionLen {
		return nil, errInvalid("instruction", "Instruksi terlalu panjang (maks 8000 karakter).")
	}

	var taskType, instruction, prompt, insightTitle, sourceRef string
	switch action {
	case IdeaActionAnalyze:
		taskType = "idea_analyze"
		instruction = extraInstruction
		if instruction == "" {
			instruction = "Analisis gagasan proyek."
		}
		insightTitle = ideaInsightTitleAnalyze
		prompt = "Analisis gagasan (The Idea) proyek pada konteks. Hasilkan `requirements` (kind functional/nonfunctional/constraint/assumption/risk/scope, title + description + priority) yang tersirat dari gagasan, `missing` (kebutuhan/informasi penting yang belum jelas: area, description, suggestion), dan `risks` (title, description, mitigation) bila ada. Jangan mengarang fakta yang tidak didukung gagasan/konteks; bila tidak ada, kirim array kosong."
	case IdeaActionRefine:
		taskType = "idea_refine_requirement"
		instruction = extraInstruction
		if instruction == "" {
			instruction = "Sempurnakan requirement yang dipilih."
		}
		insightTitle = ideaInsightTitleRefine
		reqID := strings.TrimSpace(req.RequirementID)
		if reqID != "" {
			list, err := s.idea.RequirementsList(ctx, projectID, "", "")
			if err != nil {
				return nil, err
			}
			var target *idea.Requirement
			for i := range list {
				if list[i].ID == reqID {
					target = &list[i]
					break
				}
			}
			if target == nil {
				return nil, errNotFound("Requirement")
			}
			prompt = "Sempurnakan requirement berikut agar lebih jelas, terukur, dan dapat diuji. " +
				"Kembalikan `requirements` berisi satu versi perbaikan (title, description, kind sesuai, priority).\n\n" +
				"Requirement saat ini:\n- title: " + target.Title + "\n- kind: " + target.Kind + "\n- description: " + target.Description
		} else {
			prompt = "Sempurnakan requirement proyek (gagasan + requirements yang ada di konteks) agar lebih jelas, terukur, dan dapat diuji. Kembalikan `requirements` berisi versi perbaikan (title, description, kind, priority)."
		}
	case IdeaActionMissing:
		taskType = "idea_detect_missing"
		instruction = extraInstruction
		if instruction == "" {
			instruction = "Deteksi kebutuhan yang hilang."
		}
		insightTitle = ideaInsightTitleMissing
		prompt = "Bandingkan gagasan, requirements, user stories, dan acceptance criteria proyek di konteks. Identifikasi kebutuhan, aturan, atau informasi penting yang HILANG. Isi `missing` (area, description, suggestion) dan `risks` (title, description, mitigation) bila relevan. Jangan membuat requirement; biarkan `requirements` kosong."
	case IdeaActionStories:
		taskType = "idea_generate_stories"
		instruction = extraInstruction
		if instruction == "" {
			instruction = "Buat user stories dari requirement."
		}
		insightTitle = ideaInsightTitleStories
		prompt = "Buat user stories yang bernilai bagi pengguna berdasarkan gagasan dan requirements proyek di konteks. Isi `user_stories` ([{title, as_a, i_want, so_that, priority ∈ low|medium|high|critical}]) dalam bahasa pengguna. Jangan mengarang requirement baru di `requirements`."
	case IdeaActionCriteria:
		taskType = "idea_generate_criteria"
		instruction = extraInstruction
		if instruction == "" {
			instruction = "Buat acceptance criteria."
		}
		insightTitle = ideaInsightTitleCriteria
		prompt = "Buat acceptance criteria Given/When/Then yang dapat diuji untuk requirement dan user story proyek di konteks. Isi `acceptance_criteria` ([{given, when, then}]). Biarkan array lain kosong."
	case IdeaActionDocument:
		taskType = "idea_generate_document"
		instruction = extraInstruction
		if instruction == "" {
			instruction = "Susun dokumen requirement."
		}
		insightTitle = ideaInsightTitleDocument
		prompt = "Susun dokumen requirement lengkap dalam format Markdown pada field `document` berdasarkan gagasan, requirements, user stories, acceptance criteria, dan keputusan arsitektur yang approved/locked di konteks. Struktur: ringkasan, tujuan, ruang lingkup, requirement fungsional & non-fungsional, user stories, acceptance criteria, batasan, asumsi, risiko. Tulis dalam bahasa pengguna. Jangan menambahkan draft ke arrays."
	default:
		return nil, errInvalid("action", "Aksi AI The Idea tidak dikenal.")
	}
	if action != IdeaActionRefine && extraInstruction != "" {
		prompt += "\n\nInstruksi tambahan pengguna: " + extraInstruction
	} else if action == IdeaActionRefine && extraInstruction != "" {
		prompt += "\n\nInstruksi tambahan pengguna: " + extraInstruction
	}
	if sourceRef == "" {
		sourceRef = action
	}

	res, err := s.generate(ctx, generateSpec{
		ProjectID:   projectID,
		TaskType:    taskType,
		SchemaName:  "requirement_draft",
		Instruction: instruction,
		Prompt:      prompt,
		Language:    s.resolveLanguage(ctx, req.Language),
	})
	if err != nil {
		return nil, err
	}
	gr := resultFromTask(res)
	if !res.OK {
		return gr, nil
	}
	data, _ := toMap(res.Data)

	// Requirements → draft resmi source ai (tidak pernah auto-approved).
	for _, item := range asMapSlice(data["requirements"]) {
		if _, err := s.idea.CreateRequirement(ctx, projectID, idea.RequirementInput{
			Title:       asString(item, "title"),
			Description: asString(item, "description"),
			Kind:        asString(item, "kind"),
			Source:      "ai",
		}); err != nil {
			return nil, err
		}
	}
	// User stories → draft source ai.
	for _, item := range asMapSlice(data["user_stories"]) {
		if _, err := s.idea.CreateUserStory(ctx, projectID, idea.UserStoryInput{
			Title:    asString(item, "title"),
			AsA:      asString(item, "as_a"),
			IWant:    asString(item, "i_want"),
			SoThat:   asString(item, "so_that"),
			Priority: asString(item, "priority"),
			Source:   "ai",
		}); err != nil {
			return nil, err
		}
	}
	// Acceptance criteria → draft source ai.
	for _, item := range asMapSlice(data["acceptance_criteria"]) {
		if _, err := s.idea.CreateAcceptanceCriterion(ctx, projectID, idea.AcceptanceCriterionInput{
			Given:  asString(item, "given"),
			When:   asString(item, "when"),
			Then:   asString(item, "then"),
			Source: "ai",
		}); err != nil {
			return nil, err
		}
	}

	missing := asMapSlice(data["missing"])
	risks := asMapSlice(data["risks"])
	document := asString(data, "document")
	hasInsight := len(missing) > 0 || len(risks) > 0 || strings.TrimSpace(document) != ""
	if action == IdeaActionMissing || action == IdeaActionAnalyze || action == IdeaActionDocument {
		// Temuan selalu disimpan sebagai usulan (walau kosong) agar pengguna
		// melihat hasil aksi AI tersebut di panel Usulan AI.
		hasInsight = true
	}
	if hasInsight {
		payload := map[string]any{
			"action":   action,
			"missing":  toAnySlice(missing),
			"risks":    toAnySlice(risks),
			"document": document,
		}
		title := insightTitle
		if title == "" {
			title = ideaInsightDefaultTitle
		}
		docNote := ""
		if strings.TrimSpace(document) != "" {
			docNote = " (markdown, " + itoa(len([]rune(document))) + " karakter)"
		}
		p, err := s.createProposal(ctx, projectID, res.TaskID, TypeIdeaInsight, "requirement_draft",
			sourceRef, title+docNote, payload, res.Raw)
		if err != nil {
			return nil, err
		}
		gr.Proposals = append(gr.Proposals, p)
	}
	return gr, nil
}

func toAnySlice(items []map[string]any) []any {
	out := make([]any, 0, len(items))
	for _, it := range items {
		out = append(out, it)
	}
	return out
}
