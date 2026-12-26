package features

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"unicode/utf8"

	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/architecture"
	"myflow/internal/audit"
	"myflow/internal/db"
)

// resolveLanguage membaca bahasa pengguna dari app_settings.ui.locale (id/en),
// fallback ke permintaan atau default "id".
func (s *Service) resolveLanguage(ctx context.Context, requested string) string {
	lang := strings.ToLower(strings.TrimSpace(requested))
	if lang != "id" && lang != "en" {
		lang = ""
	}
	if lang == "" {
		var raw string
		if err := s.db.QueryRowContext(ctx,
			`SELECT value_json FROM app_settings WHERE key = 'ui.locale'`).Scan(&raw); err == nil {
			v := strings.Trim(strings.TrimSpace(raw), `"`)
			if v == "id" || v == "en" {
				lang = v
			}
		}
	}
	if lang == "" {
		lang = defaultLanguage
	}
	return lang
}

// ChatSend menyimpan pesan pengguna, menjalankan task assistant streaming
// dengan konteks proyek, lalu menyimpan balasan (markdown) sebagai pesan
// assistant di architecture_chats. Delta streaming di-emit sebagai event
// `ai:stream` {projectId, taskId, delta}.
func (s *Service) ChatSend(ctx context.Context, projectID, content string) (*ChatResult, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return nil, err
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return nil, errInvalid("content", "Pesan wajib diisi.")
	}
	if utf8.RuneCountInString(content) > maxChatContentLen {
		return nil, errInvalid("content", "Pesan terlalu panjang (maks 20000 karakter).")
	}
	if err := s.requireConfigured(ctx, projectID); err != nil {
		return nil, err
	}
	userMsg, err := s.arch.AppendMessage(ctx, projectID, "user", content, map[string]any{})
	if err != nil {
		return nil, err
	}
	language := s.resolveLanguage(ctx, "")
	res, err := s.tasks.RunAssistantChat(ctx, tasks.TaskSpec{
		ProjectID:       projectID,
		Type:            "architecture_chat",
		Instruction:     content,
		Language:        language,
		PermissionLevel: 1,
	}, func(taskID, delta string) {
		s.emitEvent("ai:stream", map[string]any{
			"projectId": projectID,
			"taskId":    taskID,
			"delta":     delta,
		})
	})
	if err != nil {
		return nil, err
	}
	data, _ := toMap(res.Data)
	reply := strings.TrimSpace(asString(data, "content"))
	if reply == "" {
		return nil, apperr.New(apperr.CodeAIInvalidResponse, "Balasan AI kosong.")
	}
	assistantMsg, err := s.arch.AppendMessage(ctx, projectID, "assistant", reply, map[string]any{
		"taskId": res.TaskID,
	})
	if err != nil {
		return nil, err
	}
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID:  projectID,
		Action:     actionChatSend,
		EntityType: "architecture_chat",
		EntityID:   assistantMsg.ID,
		Details: map[string]any{
			"taskId": res.TaskID,
			"chars":  utf8.RuneCountInString(reply),
		},
	}); err != nil {
		s.logWarn("gagal mencatat audit chat AI", "error", err.Error())
	}
	syncWarning := s.syncArchitectureDocuments(ctx, projectID)
	return &ChatResult{
		TaskID:           res.TaskID,
		UserMessage:      userMsg,
		AssistantMessage: assistantMsg,
		Usage:            res.Usage,
		DocsSyncError:    syncWarning,
	}, nil
}

func (s *Service) messageContent(ctx context.Context, projectID, messageID string) (string, error) {
	var content string
	err := s.db.QueryRowContext(ctx,
		`SELECT content FROM architecture_chats WHERE id = ? AND project_id = ?`, messageID, projectID).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errNotFound("Pesan arsitektur")
	}
	if err != nil {
		return "", db.MapError(err)
	}
	return content, nil
}

// ArchitectureAiGenerate menghasilkan usulan keputusan arsitektur
// (action=extract_decisions) atau usulan diagram mermaid
// (action=generate_diagram). AI tidak pernah membuat/mengubah keputusan
// locked dan usulan selalu menjadi draft sampai pengguna menyetujui.
func (s *Service) ArchitectureAiGenerate(ctx context.Context, projectID string, req ArchitectureAiRequest) (*GenerationResult, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return nil, err
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	var taskType, instruction, prompt string
	switch action {
	case "", "extract_decisions":
		taskType = "architecture_extract_decisions"
		instruction = strings.TrimSpace(req.Instruction)
		if instruction == "" {
			instruction = "Ekstrak keputusan arsitektur dari diskusi proyek."
		}
		prompt = "Dari diskusi arsitektur dan konteks proyek, identifikasi keputusan arsitektur yang telah atau perlu diambil. " +
			"Isi arrays `decisions` (title, description, rationale, alternatives) untuk keputusan yang belum ada, " +
			"atau gunakan action update/supersede dengan target_decision_id hanya untuk keputusan yang BELUM locked. " +
			"Jangan mengarang keputusan yang tidak didukung diskusi/konteks. Bila tidak ada, kirim decisions kosong."
	case "generate_diagram":
		taskType = "architecture_generate_diagram"
		instruction = strings.TrimSpace(req.Instruction)
		if instruction == "" {
			instruction = "Buat diagram arsitektur mermaid dari konteks proyek."
		}
		prompt = "Susun diagram arsitektur Mermaid (flowchart/sequenceDiagram dsb.) yang merangkum komponen, modul, dan aliran data proyek. " +
			"Isi `diagrams` ([{title, kind: \"mermaid\", source}]) dan biarkan `decisions` kosong. source mermaid harus sintaks valid."
	default:
		return nil, errInvalid("action", "Aksi AI arsitektur tidak dikenal.")
	}
	if extra := strings.TrimSpace(req.Instruction); extra != "" && extra != instruction {
		prompt += "\n\nInstruksi tambahan pengguna: " + extra
	}
	sourceRef := "architecture"
	if msgID := strings.TrimSpace(req.MessageID); msgID != "" {
		content, err := s.messageContent(ctx, projectID, msgID)
		if err != nil {
			return nil, err
		}
		sourceRef = msgID
		prompt = "Pesan diskusi yang dianalisis:\n<<<\n" + content + "\n>>>\n\n" + prompt
	}
	res, err := s.generate(ctx, generateSpec{
		ProjectID:   projectID,
		TaskType:    taskType,
		SchemaName:  "decision_extraction",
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
	if action == "generate_diagram" {
		for _, item := range asMapSlice(data["diagrams"]) {
			p, err := s.createProposal(ctx, projectID, res.TaskID, TypeDiagram, "decision_extraction",
				sourceRef, asString(item, "title"), item, res.Raw)
			if err != nil {
				return nil, err
			}
			gr.Proposals = append(gr.Proposals, p)
		}
		return gr, nil
	}
	for _, item := range asMapSlice(data["decisions"]) {
		p, err := s.createProposal(ctx, projectID, res.TaskID, TypeDecision, "decision_extraction",
			sourceRef, asString(item, "title"), item, res.Raw)
		if err != nil {
			return nil, err
		}
		gr.Proposals = append(gr.Proposals, p)
	}
	for _, item := range asMapSlice(data["diagrams"]) {
		p, err := s.createProposal(ctx, projectID, res.TaskID, TypeDiagram, "decision_extraction",
			sourceRef, asString(item, "title"), item, res.Raw)
		if err != nil {
			return nil, err
		}
		gr.Proposals = append(gr.Proposals, p)
	}
	return gr, nil
}

// applyDecision menerapkan usulan keputusan: create → keputusan draft baru;
// update → konten keputusan non-locked (versi naik); supersede → status
// superseded. Target locked selalu ditolak validator & service.
func (s *Service) applyDecision(ctx context.Context, projectID string, payload map[string]any) (string, map[string]any, error) {
	title := strings.TrimSpace(asString(payload, "title"))
	description := asString(payload, "description")
	rationale := asString(payload, "rationale")
	alternatives := asStringSlice(payload["alternatives"])
	action := strings.ToLower(strings.TrimSpace(asString(payload, "action")))
	if action == "" {
		action = "create"
	}
	target := strings.TrimSpace(asString(payload, "target_decision_id"))
	switch action {
	case "create":
		d, err := s.arch.CreateDecision(ctx, projectID, architecture.DecisionInput{
			Title: title, Description: description, Rationale: rationale, Alternatives: alternatives,
		})
		if err != nil {
			return "", nil, err
		}
		return "Keputusan draft " + d.DecisionCode + " dibuat: " + d.Title,
			map[string]any{"decision_id": d.ID, "decision_code": d.DecisionCode}, nil
	case "update":
		d, err := s.arch.UpdateDecision(ctx, projectID, target, architecture.DecisionUpdateInput{
			Title: title, Description: description, Rationale: rationale, Alternatives: alternatives,
		})
		if err != nil {
			return "", nil, err
		}
		return "Keputusan " + d.DecisionCode + " diperbarui (status " + d.Status + ", versi " + itoa(d.Version) + ").",
			map[string]any{"decision_id": d.ID, "decision_code": d.DecisionCode, "version": d.Version}, nil
	case "supersede":
		d, err := s.arch.SetDecisionStatus(ctx, projectID, target, architecture.DecisionSuperseded)
		if err != nil {
			return "", nil, err
		}
		return "Keputusan " + d.DecisionCode + " ditandai superseded.",
			map[string]any{"decision_id": d.ID, "decision_code": d.DecisionCode}, nil
	default:
		return "", nil, errInvalid("action", "Aksi keputusan tidak dikenal.")
	}
}

// applyDiagram menyimpan diagram usulan (mermaid/json) sebagai data resmi.
// Source hanya ditampilkan sebagai teks; tidak pernah dieksekusi.
func (s *Service) applyDiagram(ctx context.Context, projectID string, payload map[string]any) (string, map[string]any, error) {
	title := strings.TrimSpace(asString(payload, "title"))
	kind := strings.ToLower(strings.TrimSpace(asString(payload, "kind")))
	if kind == "" {
		kind = "mermaid"
	}
	source := asString(payload, "source")
	d, err := s.arch.CreateDiagram(ctx, projectID, architecture.DiagramInput{
		Title: title, Kind: kind, Source: source,
	})
	if err != nil {
		return "", nil, err
	}
	return "Diagram '" + d.Title + "' (" + d.Kind + ") disimpan.", map[string]any{"diagram_id": d.ID}, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
