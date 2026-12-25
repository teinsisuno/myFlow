package features

import (
	"context"
	"strings"

	"myflow/internal/design"
)

// DesignAiPatch meminta AI mengusulkan patch token/komponen dari instruksi
// pengguna. Output tervalidasi (termasuk larangan mengubah component_key)
// disimpan sebagai usulan pending; data resmi hanya berubah saat disetujui.
func (s *Service) DesignAiPatch(ctx context.Context, projectID string, req DesignAiRequest) (*GenerationResult, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return nil, err
	}
	instruction := strings.TrimSpace(req.Instruction)
	prompt := "Usulkan perubahan Design System sesuai instruksi pengguna pada konteks proyek. " +
		"Isi `patches` untuk design token (action create/update/delete, token_key, category, value, notes; untuk update/delete token_key harus sudah ada) " +
		"dan/atau `components` untuk komponen yang sudah ada (action: update; component_key WAJIB sama dan TIDAK BOLEH diubah; " +
		"jangan isi new_component_key; field yang boleh diubah: name, category, description, html_template, css, tailwind_classes, spec {dimensions, states, events, accessibility}, note). " +
		"Jangan membuat komponen baru atau mengubah component_key. Nilai token harus valid untuk kategorinya (color: hex/rgb/rgba/hsl/var(--token); spacing/radius/breakpoint: panjang px/rem/em; typography: font stack/length; shadow/layout: aman)."
	res, err := s.generate(ctx, generateSpec{
		ProjectID:   projectID,
		TaskType:    "design_system_patch",
		SchemaName:  "design_tokens_patch",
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
	title := "Perubahan Design System"
	if len(asMapSlice(data["patches"])) == 0 && len(asMapSlice(data["components"])) == 0 {
		title = "Perubahan Design System (kosong)"
	}
	p, err := s.createProposal(ctx, projectID, res.TaskID, TypeDesignPatch, "design_tokens_patch",
		"design-system", title, data, res.Raw)
	if err != nil {
		return nil, err
	}
	gr.Proposals = append(gr.Proposals, p)
	return gr, nil
}

type tokenPlan struct {
	action   string
	key      string
	existing design.Token
	hasCur   bool
	input    design.TokenInput
}

type componentPlan struct {
	key      string
	existing design.Component
	input    design.ComponentUpdateInput
}

// applyDesignPatch menerapkan patch token/komponen yang sudah divalidasi.
// Seluruh input dicek dulu (termasuk validasi nilai token & field komponen)
// sebelum satu pun perubahan ditulis agar patch invalid tidak meninggalkan
// perubahan sebagian. Update komponen membuat versi baru; component_key stabil.
func (s *Service) applyDesignPatch(ctx context.Context, projectID string, payload map[string]any) (string, map[string]any, error) {
	tokenList, err := s.design.ListTokens(ctx, projectID)
	if err != nil {
		return "", nil, err
	}
	tokensByKey := map[string]design.Token{}
	for _, t := range tokenList {
		tokensByKey[t.TokenKey] = t
	}
	compList, err := s.design.ListComponents(ctx, projectID)
	if err != nil {
		return "", nil, err
	}
	compsByKey := map[string]design.Component{}
	for _, c := range compList {
		compsByKey[c.ComponentKey] = c
	}

	var tokenPlans []tokenPlan
	plannedCreate := map[string]bool{}
	for i, patch := range asMapSlice(payload["patches"]) {
		action := strings.ToLower(strings.TrimSpace(asString(patch, "action")))
		key := strings.TrimSpace(asString(patch, "token_key"))
		existing, hasCur := tokensByKey[key]
		if plannedCreate[key] {
			return "", nil, errInvalid("patches", "token_key duplikat dalam patch: "+key)
		}
		var input design.TokenInput
		switch action {
		case "create":
			if hasCur {
				return "", nil, errInvalid("patches", "token_key sudah ada di proyek ini: "+key)
			}
			input = design.TokenInput{
				Category: asString(patch, "category"),
				TokenKey: key,
				Value:    asString(patch, "value"),
				Notes:    asString(patch, "notes"),
			}
			plannedCreate[key] = true
		case "update":
			if !hasCur {
				return "", nil, errInvalid("patches", "token tidak ditemukan: "+key)
			}
			input = design.TokenInput{
				Category: existing.Category,
				TokenKey: existing.TokenKey,
				Value:    existing.Value,
				Notes:    existing.Notes,
			}
			if v := asString(patch, "category"); v != "" {
				input.Category = v
			}
			if v, ok := patch["value"].(string); ok {
				input.Value = v
			}
			if v, ok := patch["notes"].(string); ok {
				input.Notes = v
			}
		case "delete":
			if !hasCur {
				return "", nil, errInvalid("patches", "token tidak ditemukan: "+key)
			}
			input = design.TokenInput{Category: existing.Category, TokenKey: existing.TokenKey, Value: existing.Value}
		default:
			return "", nil, errInvalid("patches", "Aksi patch token tidak dikenal pada item "+itoa(i)+".")
		}
		if action == "create" || action == "update" {
			if _, verr := design.ValidateTokenInput(input); verr != nil {
				return "", nil, verr
			}
		}
		tokenPlans = append(tokenPlans, tokenPlan{action: action, key: key, existing: existing, hasCur: hasCur, input: input})
	}

	var compPlans []componentPlan
	for i, patch := range asMapSlice(payload["components"]) {
		if action := strings.ToLower(strings.TrimSpace(asString(patch, "action"))); action != "" && action != "update" {
			return "", nil, errInvalid("components", "AI hanya boleh mengusulkan update komponen pada item "+itoa(i)+".")
		}
		key := strings.TrimSpace(asString(patch, "component_key"))
		if newKey := strings.TrimSpace(asString(patch, "new_component_key")); newKey != "" && newKey != key {
			return "", nil, errInvalid("components", "component_key tidak boleh diubah: "+key)
		}
		existing, ok := compsByKey[key]
		if !ok {
			return "", nil, errInvalid("components", "komponen tidak ditemukan: "+key)
		}
		input := design.ComponentUpdateInput{
			Name:            existing.Name,
			Category:        existing.Category,
			Description:     existing.Description,
			HTMLTemplate:    existing.HTMLTemplate,
			CSS:             existing.CSS,
			TailwindClasses: existing.TailwindClasses,
			Spec:            existing.Spec,
			Note:            "Diperbarui dari usulan AI",
		}
		if v, ok := patch["name"].(string); ok && strings.TrimSpace(v) != "" {
			input.Name = v
		}
		if v, ok := patch["category"].(string); ok && strings.TrimSpace(v) != "" {
			input.Category = v
		}
		if v, ok := patch["description"].(string); ok {
			input.Description = v
		}
		if v, ok := patch["html_template"].(string); ok {
			input.HTMLTemplate = v
		}
		if v, ok := patch["css"].(string); ok {
			input.CSS = v
		}
		if v, ok := patch["tailwind_classes"].(string); ok {
			input.TailwindClasses = v
		}
		if v, ok := patch["note"].(string); ok && strings.TrimSpace(v) != "" {
			input.Note = v
		}
		if specPatch, ok := patch["spec"].(map[string]any); ok {
			spec := input.Spec
			if v, ok := specPatch["dimensions"].(string); ok {
				spec.Dimensions = v
			}
			if v, ok := specPatch["accessibility"].(string); ok {
				spec.Accessibility = v
			}
			if v, ok := specPatch["states"].([]any); ok {
				spec.States = asStringSlice(v)
			}
			if v, ok := specPatch["events"].([]any); ok {
				spec.Events = asStringSlice(v)
			}
			input.Spec = spec
		}
		if verr := design.ValidateComponentUpdateInput(input); verr != nil {
			return "", nil, verr
		}
		compPlans = append(compPlans, componentPlan{key: key, existing: existing, input: input})
	}
	if len(tokenPlans) == 0 && len(compPlans) == 0 {
		return "", nil, errInvalid("patches", "Usulan tidak memuat perubahan token maupun komponen.")
	}

	// Semua item valid → terapkan.
	revision := s.nextDesignRevision(ctx, projectID)
	appliedTokens := 0
	for _, plan := range tokenPlans {
		switch plan.action {
		case "create":
			if _, err := s.design.CreateToken(ctx, projectID, plan.input); err != nil {
				return "", nil, err
			}
		case "update":
			if _, err := s.design.UpdateToken(ctx, projectID, plan.existing.ID, plan.input); err != nil {
				return "", nil, err
			}
		case "delete":
			if err := s.design.DeleteToken(ctx, projectID, plan.existing.ID); err != nil {
				return "", nil, err
			}
		}
		appliedTokens++
	}
	updatedComps := 0
	versions := []string{}
	for _, plan := range compPlans {
		out, err := s.design.UpdateComponent(ctx, projectID, plan.existing.ID, plan.input)
		if err != nil {
			return "", nil, err
		}
		if out.Version != plan.existing.Version {
			updatedComps++
			versions = append(versions, plan.key+" v"+itoa(out.Version))
		}
	}
	summary := "Revisi Design System #" + itoa(revision) + " diterapkan: " +
		itoa(appliedTokens) + " token, " + itoa(updatedComps) + " komponen versi baru"
	if len(versions) > 0 {
		summary += " (" + strings.Join(versions, ", ") + ")"
	}
	summary += "."
	updated := map[string]any{}
	for k, v := range payload {
		updated[k] = v
	}
	updated["revision"] = revision
	return summary, updated, nil
}

func (s *Service) nextDesignRevision(ctx context.Context, projectID string) int {
	var n int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM ai_proposals WHERE project_id = ? AND proposal_type = ? AND status = ?`,
		projectID, TypeDesignPatch, ProposalApproved).Scan(&n); err != nil {
		s.logWarn("gagal menghitung revisi design system", "error", err.Error())
	}
	return n + 1
}
