package features

import (
	"context"
	"encoding/json"
	"strings"

	"myflow/internal/uiux"
)

// UiUxAiGenerate menjalankan aksi AI UI/UX:
//   - generate_page: usulan halaman HTML baru dari deskripsi (ui_page_generation)
//   - modify_page: usulan modifikasi halaman/node dengan ID lama dipertahankan
//     (ui_page_generation; validator menolak ID hilang tanpa izin)
//   - suggest_ux: usulan ui_states / ui_interactions / UX flow (ux_suggestion)
func (s *Service) UiUxAiGenerate(ctx context.Context, projectID string, req UiPageAiRequest) (*GenerationResult, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return nil, err
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	language := s.resolveLanguage(ctx, req.Language)
	switch action {
	case "generate_page":
		desc := strings.TrimSpace(req.Description)
		if desc == "" {
			desc = strings.TrimSpace(req.Instruction)
		}
		if desc == "" {
			return nil, errInvalid("description", "Deskripsi halaman wajib diisi.")
		}
		var b strings.Builder
		b.WriteString("Buat halaman UI baru sesuai deskripsi berikut sebagai satu dokumen HTML lengkap (mulai <!doctype html>):\n")
		b.WriteString(desc)
		if strings.TrimSpace(req.Name) != "" {
			b.WriteString("\nNama halaman yang diinginkan: " + strings.TrimSpace(req.Name))
		}
		if strings.TrimSpace(req.Route) != "" {
			b.WriteString("\nRoute yang diinginkan: " + strings.TrimSpace(req.Route))
		}
		b.WriteString("\n\nAturan: gunakan design token proyek sebagai CSS variable (var(--token-key), mis. var(--color-primary)); ")
		b.WriteString("gunakan komponen design system proyek sebagai acuan; semua gaya inline di <style> (tanpa script eksternal, tanpa resource jaringan); ")
		b.WriteString("beri setiap node interaktif data-myflow-id berformat kebab-case valid (mis. halaman-btn-simpan-01) — ID yang tidak diisi akan ditetapkan sistem; ")
		b.WriteString("isi `name`, `route`, `description`, `html`, `notes` pada output JSON.")
		if strings.TrimSpace(req.Instruction) != "" && strings.TrimSpace(req.Instruction) != desc {
			b.WriteString("\nInstruksi tambahan: " + strings.TrimSpace(req.Instruction))
		}
		res, err := s.generate(ctx, generateSpec{
			ProjectID:   projectID,
			TaskType:    "ui_generate_page",
			SchemaName:  "ui_page_generation",
			Instruction: desc,
			Prompt:      b.String(),
			Language:    language,
		})
		if err != nil {
			return nil, err
		}
		gr := resultFromTask(res)
		if !res.OK {
			return gr, nil
		}
		data, _ := toMap(res.Data)
		title := "Halaman baru"
		if n := strings.TrimSpace(asString(data, "name")); n != "" {
			title = "Halaman " + n
		}
		p, err := s.createProposal(ctx, projectID, res.TaskID, TypeUIPage, "ui_page_generation",
			"new-page", title, data, res.Raw)
		if err != nil {
			return nil, err
		}
		gr.Proposals = append(gr.Proposals, p)
		return gr, nil

	case "modify_page":
		pageID := strings.TrimSpace(req.PageID)
		if pageID == "" {
			return nil, errInvalid("pageId", "Halaman wajib dipilih.")
		}
		detail, err := s.uiux.GetPage(ctx, projectID, pageID)
		if err != nil {
			return nil, err
		}
		instruction := strings.TrimSpace(req.Instruction)
		if instruction == "" {
			instruction = strings.TrimSpace(req.Description)
		}
		if instruction == "" {
			return nil, errInvalid("instruction", "Instruksi perubahan wajib diisi.")
		}
		keys := make([]string, 0, len(detail.Nodes))
		for _, n := range detail.Nodes {
			keys = append(keys, n.NodeKey)
		}
		var b strings.Builder
		b.WriteString("Modifikasi halaman UI berikut sesuai instruksi pengguna.\n")
		b.WriteString("Halaman: " + detail.Page.Name + " (id=" + detail.Page.ID + ", route=" + detail.Page.Route + ", versi=" + itoa(detail.Page.Version) + ")\n")
		b.WriteString("Daftar data-myflow-id yang ada saat ini (WAJIB dipertahankan kecuali memang diminta dihapus): " + strings.Join(keys, ", ") + "\n")
		if nk := strings.TrimSpace(req.NodeKey); nk != "" {
			b.WriteString("Node fokus: " + nk + "\n")
		}
		b.WriteString("Instruksi: " + instruction + "\n\n")
		b.WriteString("Kembalikan dokumen HTML halaman lengkap pada field `html`. Pertahankan semua ID node lama; ")
		b.WriteString("bila ada node yang sengaja dihapus, cantumkan key-nya di `removed_node_keys`. ")
		b.WriteString("Isi `page_id` dengan id halaman ini. Node baru tanpa ID akan diberi ID sistem. ")
		b.WriteString("Gunakan design token proyek (var(--token-key)), tanpa script eksternal/resource jaringan.")
		res, err := s.generate(ctx, generateSpec{
			ProjectID:   projectID,
			TaskType:    "ui_modify_page",
			SchemaName:  "ui_page_generation",
			Instruction: instruction,
			Prompt:      b.String(),
			NodeKey:     strings.TrimSpace(req.NodeKey),
			PageID:      pageID,
			Language:    language,
		})
		if err != nil {
			return nil, err
		}
		gr := resultFromTask(res)
		if !res.OK {
			return gr, nil
		}
		data, _ := toMap(res.Data)
		if strings.TrimSpace(asString(data, "page_id")) == "" {
			data["page_id"] = pageID
		}
		p, err := s.createProposal(ctx, projectID, res.TaskID, TypeUIPage, "ui_page_generation",
			pageID, "Modifikasi halaman "+detail.Page.Name, data, res.Raw)
		if err != nil {
			return nil, err
		}
		gr.Proposals = append(gr.Proposals, p)
		return gr, nil

	case "suggest_ux":
		pageID := strings.TrimSpace(req.PageID)
		if pageID == "" {
			return nil, errInvalid("pageId", "Halaman wajib dipilih.")
		}
		detail, err := s.uiux.GetPage(ctx, projectID, pageID)
		if err != nil {
			return nil, err
		}
		instruction := strings.TrimSpace(req.Instruction)
		if instruction == "" {
			instruction = strings.TrimSpace(req.Description)
		}
		if instruction == "" {
			instruction = "Usulkan UX flow dan state untuk halaman ini."
		}
		keys := make([]string, 0, len(detail.Nodes))
		for _, n := range detail.Nodes {
			keys = append(keys, n.NodeKey+" ("+n.Tag+")")
		}
		var b strings.Builder
		b.WriteString("Usulkan state interaksi, interaksi, dan alur UX untuk halaman \"" + detail.Page.Name + "\" (id=" + detail.Page.ID + ", route=" + detail.Page.Route + ").\n")
		b.WriteString("Node yang ada: " + strings.Join(keys, "; ") + "\n")
		b.WriteString("Instruksi: " + instruction + "\n\n")
		b.WriteString("Kembalikan JSON: page_id (isi id halaman), states ([{node_key, state ∈ default|hover|focus|active|disabled|loading|empty|success|error, spec, notes}]), ")
		b.WriteString("interactions ([{node_key, event (lowercase), effect_type (lowercase snake_case, mis. navigate|api_call|show_modal|validate), target, spec, notes}]), ")
		b.WriteString("flow ([{from_node, event, to_page}] — to_page berisi route atau id halaman tujuan). Hanya gunakan node_key yang ada.")
		res, err := s.generate(ctx, generateSpec{
			ProjectID:   projectID,
			TaskType:    "ui_suggest_ux",
			SchemaName:  "ux_suggestion",
			Instruction: instruction,
			Prompt:      b.String(),
			PageID:      pageID,
			Language:    language,
		})
		if err != nil {
			return nil, err
		}
		gr := resultFromTask(res)
		if !res.OK {
			return gr, nil
		}
		data, _ := toMap(res.Data)
		if strings.TrimSpace(asString(data, "page_id")) == "" {
			data["page_id"] = pageID
		}
		p, err := s.createProposal(ctx, projectID, res.TaskID, TypeUXSuggestion, "ux_suggestion",
			pageID, "Usulan UX "+detail.Page.Name, data, res.Raw)
		if err != nil {
			return nil, err
		}
		gr.Proposals = append(gr.Proposals, p)
		return gr, nil
	default:
		return nil, errInvalid("action", "Aksi AI UI/UX tidak dikenal.")
	}
}

// ProposalPreviewHTML mengembalikan dokumen preview sandbox untuk usulan
// ui_page_generation (HTML usulan + token proyek) sebelum disetujui.
func (s *Service) ProposalPreviewHTML(ctx context.Context, projectID, proposalID string) (string, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return "", err
	}
	p, err := s.getProposal(ctx, projectID, strings.TrimSpace(proposalID))
	if err != nil {
		return "", err
	}
	if p.Type != TypeUIPage {
		return "", errInvalid("type", "Usulan ini tidak memiliki preview halaman.")
	}
	html := asString(p.Payload, "html")
	if strings.TrimSpace(html) == "" {
		return "", errInvalid("html", "Usulan tidak memuat HTML.")
	}
	return s.uiux.PreviewSourceHTML(ctx, projectID, html, "preview")
}

// applyUIPage menerapkan usulan halaman: bila page_id kosong, buat halaman
// baru (metadata) lalu simpan HTML; bila ada, simpan versi baru lewat rekonsiliasi
// §6 (SavePageVersion). ID lama yang hilang tanpa removed_node_keys ditolak
// MF-VAL-NODE_ID_LOST dan usulan tetap pending; key baru ditetapkan sistem.
func (s *Service) applyUIPage(ctx context.Context, projectID string, payload map[string]any) (string, map[string]any, error) {
	html := asString(payload, "html")
	if strings.TrimSpace(html) == "" {
		return "", nil, errInvalid("html", "HTML usulan wajib diisi.")
	}
	removed := asStringSlice(payload["removed_node_keys"])
	pageID := strings.TrimSpace(asString(payload, "page_id"))
	name := strings.TrimSpace(asString(payload, "name"))
	route := strings.TrimSpace(asString(payload, "route"))
	description := asString(payload, "description")
	updated := map[string]any{}
	for k, v := range payload {
		updated[k] = v
	}
	var saveRes uiux.SaveResult
	var pageName string
	if pageID == "" {
		if name == "" {
			return "", nil, errInvalid("name", "Nama halaman wajib diisi untuk generate halaman baru.")
		}
		created, err := s.uiux.CreatePage(ctx, projectID, uiux.PageInput{
			Name: name, Route: route, Description: description,
		})
		if err != nil {
			return "", nil, err
		}
		pageID = created.ID
		pageName = created.Name
		res, err := s.uiux.SavePageVersion(ctx, projectID, pageID, html, "Dibuat dari usulan AI", uiux.SaveOptions{})
		if err != nil {
			// Halaman baru yang gagal disimpan HTML-nya dihapus lagi agar tidak
			// meninggalkan halaman berisi starter HTML.
			if delErr := s.uiux.DeletePage(ctx, projectID, pageID); delErr != nil {
				s.logWarn("gagal menghapus halaman baru setelah simpan HTML gagal", "page_id", pageID, "error", delErr.Error())
			}
			return "", nil, err
		}
		saveRes = res
	} else {
		detail, err := s.uiux.GetPage(ctx, projectID, pageID)
		if err != nil {
			return "", nil, err
		}
		pageName = detail.Page.Name
		res, err := s.uiux.SavePageVersion(ctx, projectID, pageID, html, "Diperbarui dari usulan AI",
			uiux.SaveOptions{AllowRemoveKeys: removed})
		if err != nil {
			return "", nil, err
		}
		saveRes = res
	}
	updated["page_id"] = pageID
	updated["version"] = saveRes.Version
	summary := "Halaman '" + pageName + "' disimpan sebagai versi " + itoa(saveRes.Version)
	if len(saveRes.AssignedKeys) > 0 {
		summary += " (key sistem baru: " + strings.Join(saveRes.AssignedKeys, ", ") + ")"
	}
	summary += "."
	return summary, updated, nil
}

func specJSONString(v any) string {
	if v == nil {
		return "{}"
	}
	raw, err := json.Marshal(v)
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return "{}"
	}
	var obj map[string]any
	if json.Unmarshal(raw, &obj) != nil || obj == nil {
		return "{}"
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return "{}"
	}
	return string(out)
}

// applyUXSuggestion menerapkan usulan state/interaksi/flow: state yang belum
// ada dibuat (yang sudah ada diperbarui), interaksi ditambahkan, transisi flow
// digabung tanpa duplikat.
func (s *Service) applyUXSuggestion(ctx context.Context, projectID string, payload map[string]any) (string, map[string]any, error) {
	pageID := strings.TrimSpace(asString(payload, "page_id"))
	detail, err := s.uiux.GetPage(ctx, projectID, pageID)
	if err != nil {
		return "", nil, err
	}
	nodeIDs := map[string]string{}
	pageKeys := map[string]bool{}
	for _, n := range detail.Nodes {
		nodeIDs[n.NodeKey] = n.ID
		pageKeys[n.NodeKey] = true
	}
	stateByNodeState := map[string]uiux.NodeState{}
	for _, st := range detail.States {
		stateByNodeState[st.NodeID+"|"+st.State] = st
	}
	type statePlan struct {
		nodeID string
		state  string
		spec   string
		update string // id state lama bila update
	}
	var statePlans []statePlan
	for i, raw := range asMapSlice(payload["states"]) {
		nodeKey := strings.TrimSpace(asString(raw, "node_key"))
		nodeID, ok := nodeIDs[nodeKey]
		if !ok {
			return "", nil, errInvalid("states", "node tidak ditemukan di halaman (item "+itoa(i)+"): "+nodeKey)
		}
		state := strings.ToLower(strings.TrimSpace(asString(raw, "state")))
		key := nodeID + "|" + state
		existing, hasExisting := stateByNodeState[key]
		plan := statePlan{nodeID: nodeID, state: state, spec: specJSONString(raw["spec"])}
		if hasExisting {
			plan.update = existing.ID
		}
		statePlans = append(statePlans, plan)
	}
	type interactionPlan struct {
		nodeID string
		input  uiux.InteractionInput
	}
	var interactionPlans []interactionPlan
	for i, raw := range asMapSlice(payload["interactions"]) {
		nodeKey := strings.TrimSpace(asString(raw, "node_key"))
		nodeID, ok := nodeIDs[nodeKey]
		if !ok {
			return "", nil, errInvalid("interactions", "node tidak ditemukan di halaman (item "+itoa(i)+"): "+nodeKey)
		}
		interactionPlans = append(interactionPlans, interactionPlan{
			nodeID: nodeID,
			input: uiux.InteractionInput{
				Event:      strings.ToLower(strings.TrimSpace(asString(raw, "event"))),
				EffectType: strings.ToLower(strings.TrimSpace(asString(raw, "effect_type"))),
				Target:     strings.TrimSpace(asString(raw, "target")),
				SpecJSON:   specJSONString(raw["spec"]),
			},
		})
	}
	mergedFlow := make([]uiux.FlowTransition, 0, len(detail.Page.UXFlow))
	seenFlow := map[string]bool{}
	for _, tr := range detail.Page.UXFlow {
		mergedFlow = append(mergedFlow, tr)
		seenFlow[tr.FromNode+"|"+tr.Event+"|"+tr.ToPage] = true
	}
	addedFlow := 0
	for i, raw := range asMapSlice(payload["flow"]) {
		from := strings.TrimSpace(asString(raw, "from_node"))
		if !pageKeys[from] {
			return "", nil, errInvalid("flow", "from_node tidak ditemukan di halaman (item "+itoa(i)+"): "+from)
		}
		tr := uiux.FlowTransition{
			FromNode: from,
			Event:    strings.ToLower(strings.TrimSpace(asString(raw, "event"))),
			ToPage:   strings.TrimSpace(asString(raw, "to_page")),
		}
		sig := tr.FromNode + "|" + tr.Event + "|" + tr.ToPage
		if seenFlow[sig] {
			continue
		}
		seenFlow[sig] = true
		mergedFlow = append(mergedFlow, tr)
		addedFlow++
	}

	// Semua referensi valid → terapkan.
	statesChanged := 0
	for _, plan := range statePlans {
		input := uiux.StateInput{State: plan.state, SpecJSON: plan.spec}
		if plan.update != "" {
			if _, err := s.uiux.UpdateState(ctx, projectID, plan.nodeID, plan.update, input); err != nil {
				return "", nil, err
			}
		} else {
			if _, err := s.uiux.CreateState(ctx, projectID, plan.nodeID, input); err != nil {
				return "", nil, err
			}
		}
		statesChanged++
	}
	for _, plan := range interactionPlans {
		if _, err := s.uiux.CreateInteraction(ctx, projectID, plan.nodeID, plan.input); err != nil {
			return "", nil, err
		}
	}
	if addedFlow > 0 {
		if _, err := s.uiux.UpdatePage(ctx, projectID, pageID, uiux.PageInput{
			Name:                detail.Page.Name,
			Route:               detail.Page.Route,
			Description:         detail.Page.Description,
			LayoutJSON:          detail.Page.LayoutJSON,
			ResponsiveRulesJSON: detail.Page.ResponsiveRulesJSON,
			UXFlow:              mergedFlow,
		}); err != nil {
			return "", nil, err
		}
	}
	summary := "Usulan UX diterapkan: " + itoa(statesChanged) + " state, " +
		itoa(len(interactionPlans)) + " interaksi, " + itoa(addedFlow) + " transisi alur."
	return summary, nil, nil
}
