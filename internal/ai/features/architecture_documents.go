package features

import (
	"context"
	"encoding/json"
	"strings"

	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/architecture"
)

func architectureRevisionSchema(tab string) (string, error) {
	switch tab {
	case architecture.DocTabDecisions:
		return "architecture_decisions_revision", nil
	case architecture.DocTabStructure:
		return "architecture_structure_revision", nil
	case architecture.DocTabDBDiagram:
		return "architecture_db_diagram_revision", nil
	default:
		return "", errInvalid("tab", "Tab dokumen arsitektur tidak valid.")
	}
}

func architectureDocumentsContext(docs []architecture.Document) map[string]any {
	out := make(map[string]any, len(docs))
	for _, d := range docs {
		var content any
		if err := json.Unmarshal(d.Content, &content); err != nil {
			content = string(d.Content)
		}
		out[d.Tab] = content
	}
	return out
}

func architectureLockedContext(ctx context.Context, s *Service, projectID string) ([]map[string]any, error) {
	locked, err := s.arch.ListDecisions(ctx, projectID, architecture.DecisionLocked)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(locked))
	for _, d := range locked {
		out = append(out, map[string]any{"code": d.DecisionCode, "title": d.Title})
	}
	return out, nil
}

func architectureDiscussionContext(msgs []architecture.Message) []map[string]any {
	out := make([]map[string]any, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, map[string]any{"role": m.Role, "content": m.Content})
	}
	return out
}

func architectureTabMessagesContext(msgs []architecture.DocumentMessage) []map[string]any {
	out := make([]map[string]any, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, map[string]any{"role": m.Role, "content": m.Content})
	}
	return out
}

// syncArchitectureDocuments menjalankan task terstruktur untuk memperbarui
// ketiga draft dokumen dari diskusi utama. Mengembalikan pesan peringatan
// (kosong = sukses); kegagalan tidak menggagalkan ChatSend.
func (s *Service) syncArchitectureDocuments(ctx context.Context, projectID string) string {
	docs, err := s.arch.GetDocuments(ctx, projectID)
	if err != nil {
		return "Gagal memuat dokumen arsitektur: " + err.Error()
	}
	locked, err := architectureLockedContext(ctx, s, projectID)
	if err != nil {
		return "Gagal memuat keputusan terkunci: " + err.Error()
	}
	discussion, err := s.arch.ListMessages(ctx, projectID, "")
	if err != nil {
		return "Gagal memuat riwayat diskusi: " + err.Error()
	}
	baseVersions := make(map[string]int, len(docs))
	baseTokens := make(map[string]string, len(docs))
	for _, d := range docs {
		baseVersions[d.Tab] = d.Version
		baseTokens[d.Tab] = d.RevisionToken()
	}
	payload, err := json.Marshal(map[string]any{
		"documents":        architectureDocumentsContext(docs),
		"locked_decisions": locked,
		"discussion":       architectureDiscussionContext(discussion),
	})
	if err != nil {
		return "Gagal menyusun konteks dokumen arsitektur."
	}
	prompt := "Perbarui ketiga dokumen arsitektur (Keputusan, Struktur Folder & Modul, Diagram DB) berdasarkan diskusi terbaru. " +
		"Kembalikan dokumen LENGKAP untuk ketiga tab. Pertahankan key dan code item yang tidak berubah; " +
		"jangan mengubah atau menghapus item pada locked_decisions; jangan mengarang fakta di luar diskusi/konteks; " +
		"source diagram DB harus Mermaid erDiagram (atau string kosong bila belum ada data). " +
		"Jawab dengan JSON sesuai schema.\n\nData konteks (JSON):\n" + string(payload)
	res, err := s.tasks.RunAssistantTask(ctx, tasks.TaskSpec{
		ProjectID:       projectID,
		Type:            "architecture_document_sync",
		Instruction:     "Sinkronkan dokumen arsitektur dari diskusi terbaru.",
		Prompt:          prompt,
		SchemaName:      "architecture_discussion_sync",
		Language:        s.resolveLanguage(ctx, ""),
		PermissionLevel: 1,
	})
	if err != nil {
		return "Sinkronisasi dokumen arsitektur gagal: " + err.Error()
	}
	if res == nil || !res.OK {
		msgs := []string{"Output AI tidak valid"}
		if res != nil && len(res.Errors) > 0 {
			msgs = res.Errors
		}
		return "Sinkronisasi dokumen arsitektur gagal: " + strings.Join(msgs, "; ")
	}
	data, ok := toMap(res.Data)
	if !ok {
		return "Sinkronisasi dokumen arsitektur gagal: hasil AI tidak dapat dibaca."
	}
	docsMap, ok := toMap(data["documents"])
	if !ok {
		return "Sinkronisasi dokumen arsitektur gagal: field documents tidak ada."
	}
	updates := make(map[string]json.RawMessage, len(docsMap))
	for tab, value := range docsMap {
		raw, err := json.Marshal(value)
		if err != nil {
			return "Sinkronisasi dokumen arsitektur gagal: dokumen " + tab + " tidak valid."
		}
		updates[tab] = raw
	}
	if _, err := s.arch.ApplyDiscussionSync(ctx, projectID, updates, baseVersions, baseTokens); err != nil {
		return "Gagal menyimpan dokumen arsitektur: " + err.Error()
	}
	return ""
}

// ReviseArchitectureDocument menjalankan chat revisi per tab dokumen:
// simpan pesan user → minta AI mengembalikan dokumen lengkap → validasi →
// terapkan dengan aturan versi (final berubah → draft vN+1).
func (s *Service) ReviseArchitectureDocument(ctx context.Context, projectID, tab, message string) (*architecture.RevisionResult, error) {
	if err := s.ensureProject(ctx, projectID); err != nil {
		return nil, err
	}
	if err := s.requireConfigured(ctx, projectID); err != nil {
		return nil, err
	}
	doc, userMsg, err := s.arch.StartDocumentRevision(ctx, projectID, tab, message)
	if err != nil {
		return nil, err
	}
	schemaName, err := architectureRevisionSchema(tab)
	if err != nil {
		return nil, err
	}
	docs, err := s.arch.GetDocuments(ctx, projectID)
	if err != nil {
		return nil, err
	}
	locked, err := architectureLockedContext(ctx, s, projectID)
	if err != nil {
		return nil, err
	}
	tabMsgs, err := s.arch.ListDocumentMessages(ctx, projectID, tab)
	if err != nil {
		return nil, err
	}
	var currentContent any
	if err := json.Unmarshal(doc.Content, &currentContent); err != nil {
		currentContent = string(doc.Content)
	}
	payload, err := json.Marshal(map[string]any{
		"current_document": currentContent,
		"documents":        architectureDocumentsContext(docs),
		"locked_decisions": locked,
		"tab_messages":     architectureTabMessagesContext(tabMsgs),
	})
	if err != nil {
		return nil, apperr.New(apperr.CodeAppInternal, "Gagal menyusun konteks revisi dokumen.")
	}
	prompt := "Revisi dokumen arsitektur tab " + tab + " berdasarkan permintaan terbaru user. " +
		"Kembalikan dokumen LENGKAP tab ini di field document (semua item, bukan hanya yang berubah), " +
		"pertahankan key dan code item yang tidak berubah, jangan mengubah atau menghapus item pada locked_decisions, " +
		"dan untuk Diagram DB source harus Mermaid erDiagram. Jelaskan perubahan singkat di field reply. " +
		"Jawab dengan JSON sesuai schema.\n\nData konteks (JSON):\n" + string(payload)
	res, err := s.tasks.RunAssistantTask(ctx, tasks.TaskSpec{
		ProjectID:       projectID,
		Type:            "architecture_document_revision",
		Instruction:     strings.TrimSpace(message),
		Prompt:          prompt,
		SchemaName:      schemaName,
		Language:        s.resolveLanguage(ctx, ""),
		PermissionLevel: 1,
	})
	if err != nil {
		return nil, err
	}
	if res == nil || !res.OK {
		attempts := 0
		var errs []string
		if res != nil {
			attempts = res.Attempts
			errs = res.Errors
		}
		return nil, apperr.Newf(apperr.CodeAIInvalidOutput,
			"Revisi dokumen AI tidak valid setelah %d percobaan.", attempts).
			WithDetail("errors", errs)
	}
	data, ok := toMap(res.Data)
	if !ok {
		return nil, apperr.New(apperr.CodeAIInvalidOutput, "Hasil revisi AI tidak dapat dibaca.")
	}
	reply := strings.TrimSpace(asString(data, "reply"))
	documentMap, ok := toMap(data["document"])
	if !ok {
		return nil, apperr.New(apperr.CodeAIInvalidOutput, "Hasil revisi AI tidak memuat dokumen.")
	}
	rawDoc, err := json.Marshal(documentMap)
	if err != nil {
		return nil, apperr.New(apperr.CodeAIInvalidOutput, "Dokumen revisi AI tidak dapat dibaca.")
	}
	updated, assistantMsg, err := s.arch.ApplyDocumentRevision(ctx, projectID, tab, doc.Version, doc.RevisionToken(), reply, rawDoc, res.TaskID)
	if err != nil {
		return nil, err
	}
	return &architecture.RevisionResult{
		Document:         updated,
		UserMessage:      userMsg,
		AssistantMessage: assistantMsg,
		TaskID:           res.TaskID,
	}, nil
}
