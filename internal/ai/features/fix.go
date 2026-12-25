package features

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"myflow/internal/db"
)

// ErrorFixAI menjalankan alur "Perbaiki dengan AI" untuk satu error:
// context report (error + node + spec + binding + source proyek) dikirim ke
// AI lewat Context Compiler → output error_fix tervalidasi disimpan sebagai
// usulan pending. AI tidak pernah mengubah status resolusi error; pengguna
// yang menandai selesai setelah verifikasi.
func (s *Service) ErrorFixAI(ctx context.Context, projectID, errorID string) (*FixResult, error) {
	projectID = strings.TrimSpace(projectID)
	errorID = strings.TrimSpace(errorID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return nil, err
	}
	if errorID == "" {
		return nil, errInvalid("errorId", "Error wajib dipilih.")
	}
	var pageID, nodeKey, taskID, severity, source, message, stackTrace, metaJSON, resolution string
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(page_id, ''), node_key, COALESCE(task_id, ''), severity, source,
		       message, stack_trace, meta_json, resolution_status
		FROM debug_logs WHERE id = ? AND project_id = ?`, errorID, projectID).
		Scan(&pageID, &nodeKey, &taskID, &severity, &source, &message, &stackTrace, &metaJSON, &resolution)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound("Error")
	}
	if err != nil {
		return nil, db.MapError(err)
	}

	var b strings.Builder
	b.WriteString("Analisis error proyek berikut dan usulkan rencana perbaikan yang dapat diverifikasi.\n\n")
	b.WriteString("Error:\n")
	b.WriteString("- id: " + errorID + "\n- severity: " + severity + "\n- source: " + source + "\n- status: " + resolution + "\n")
	b.WriteString("- message: " + message + "\n")
	if stackTrace != "" {
		b.WriteString("- stack trace:\n" + truncateRunes(stackTrace, 6000) + "\n")
	}
	if metaJSON != "" && metaJSON != "{}" {
		b.WriteString("- metadata: " + truncateRunes(metaJSON, 2000) + "\n")
	}
	if pageID != "" {
		b.WriteString("- page_id: " + pageID + "\n")
	}
	if nodeKey != "" {
		b.WriteString("- node_key: " + nodeKey + "\n")
		// Detail node + spec + binding terkait (bila ada).
		var nodeID, tag, label, classes, specJSON string
		nerr := s.db.QueryRowContext(ctx, `
			SELECT id, tag, label, classes, spec_json FROM ui_nodes WHERE project_id = ? AND node_key = ?`,
			projectID, nodeKey).Scan(&nodeID, &tag, &label, &classes, &specJSON)
		if nerr == nil {
			b.WriteString("Node:\n")
			b.WriteString("- tag: " + tag + ", label: " + label + ", classes: " + classes + "\n")
			b.WriteString("- spec_json: " + truncateRunes(specJSON, 3000) + "\n")
			if list, berr := s.backend.ListBindings(ctx, projectID, nodeID); berr == nil && len(list) > 0 {
				b.WriteString("Binding backend terkait node (JSON):\n")
				for i, bind := range list {
					if i >= 5 {
						break
					}
					item := map[string]any{
						"id":                 bind.ID,
						"endpointId":         bind.EndpointID,
						"endpointMethod":     bind.EndpointMethod,
						"endpointRoute":      bind.EndpointRoute,
						"requestSchemaJson":  bind.RequestSchemaJSON,
						"responseSchemaJson": bind.ResponseSchemaJSON,
						"dbMappingJson":      bind.DBMappingJSON,
						"validationJson":     bind.ValidationJSON,
						"errorHandlingJson":  bind.ErrorHandlingJSON,
						"status":             bind.Status,
					}
					b.WriteString("- " + truncateRunes(mustJSON(item), 3000) + "\n")
				}
			}
		}
	}
	if taskID != "" {
		b.WriteString("- task_id: " + taskID + "\n")
	}
	b.WriteString("\nAturan output (schema error_fix):\n")
	b.WriteString("- analysis: analisis penyebab error berdasarkan bukti di atas (jangan mengarang file/baris yang tidak ada di konteks).\n")
	b.WriteString("- root_cause: akar masalah yang paling mungkin.\n")
	b.WriteString("- proposed_changes: array {file, description, diff?} — file relatif terhadap workspace; untuk error kanvas tanpa file sumber, sebut halaman/node terkait.\n")
	b.WriteString("- verification_steps: array langkah verifikasi nyata (test/build/reproduksi) yang harus dijalankan sebelum error ditandai selesai.\n")
	b.WriteString("- Isi error_id, page_id, node_key sesuai data di atas bila ada. JANGAN menyatakan error sudah resolved; keputusan resolved ada pada pengguna setelah verifikasi.")

	gr := func() *GenerationResult {
		return &GenerationResult{Proposals: []Proposal{}, Errors: []string{}}
	}()
	res, err := s.generate(ctx, generateSpec{
		ProjectID:   projectID,
		TaskType:    "debug_error_fix",
		SchemaName:  "error_fix",
		Instruction: "Perbaiki error: " + truncateRunes(strings.TrimSpace(message), 300),
		Prompt:      b.String(),
		NodeKey:     nodeKey,
		PageID:      pageID,
		Language:    s.resolveLanguage(ctx, ""),
	})
	if err != nil {
		return nil, err
	}
	gr = resultFromTask(res)
	out := &FixResult{Result: *gr}
	if !res.OK {
		return out, nil
	}
	data, _ := toMap(res.Data)
	data["error_id"] = errorID
	if pageID != "" {
		data["page_id"] = pageID
	}
	if nodeKey != "" {
		data["node_key"] = nodeKey
	}
	title := "Perbaikan error: " + truncateRunes(strings.TrimSpace(message), 120)
	p, perr := s.createProposal(ctx, projectID, res.TaskID, TypeErrorFix, "error_fix",
		errorID, title, data, res.Raw)
	if perr != nil {
		return nil, perr
	}
	out.Proposal = &p
	out.Result.Proposals = append(out.Result.Proposals, p)
	out.Result.Data = data
	return out, nil
}
