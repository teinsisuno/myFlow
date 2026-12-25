package features

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"myflow/internal/backend"
	"myflow/internal/db"
)

var validBindingRules = map[string]bool{
	"required": true, "string": true, "numeric": true, "integer": true,
	"min": true, "max": true, "regex": true, "enum": true,
}

func jsonArrayString(v any) string {
	if v == nil {
		return "[]"
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return "[]"
	}
	var arr []any
	if json.Unmarshal(raw, &arr) != nil || arr == nil {
		return "[]"
	}
	out, err := json.Marshal(arr)
	if err != nil {
		return "[]"
	}
	return string(out)
}

// BindingAiDraft mengusulkan binding backend (binding_draft) dari node UI
// terpilih + konteks halaman/proyek. Hasil tervalidasi disimpan sebagai usulan
// pending; endpoint/binding baru berstatus draft dan tidak pernah mengubah
// binding/route/kolom locked.
func (s *Service) BindingAiDraft(ctx context.Context, projectID string, req BindingAiRequest) (*GenerationResult, error) {
	projectID = strings.TrimSpace(projectID)
	if err := s.ensureProject(ctx, projectID); err != nil {
		return nil, err
	}
	nodeID := strings.TrimSpace(req.NodeID)
	if nodeID == "" {
		return nil, errInvalid("nodeId", "Node wajib dipilih.")
	}
	var pageID, nodeKey, tag, label, classes string
	err := s.db.QueryRowContext(ctx, `
		SELECT page_id, node_key, tag, label, classes FROM ui_nodes WHERE id = ? AND project_id = ?`,
		nodeID, projectID).Scan(&pageID, &nodeKey, &tag, &label, &classes)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound("Node")
	}
	if err != nil {
		return nil, db.MapError(err)
	}
	instruction := strings.TrimSpace(req.Instruction)
	if instruction == "" {
		instruction = "Usulkan binding backend untuk node " + nodeKey + "."
	}
	var b strings.Builder
	b.WriteString("Usulkan binding backend untuk node UI berikut:\n")
	b.WriteString("- node_key: " + nodeKey + "\n- tag: " + tag + "\n- label: " + label + "\n- classes: " + classes + "\n")
	b.WriteString("- Instruksi: " + instruction + "\n\n")
	b.WriteString("Aturan output (schema binding_draft):\n")
	b.WriteString("- Isi `node_key` dengan key node di atas. Bila endpoint yang cocok sudah ada di konteks proyek, isi `endpoint_id`; bila perlu endpoint baru, isi `endpoint` {method (GET|POST|PUT|PATCH|DELETE), route diawali '/', summary, description}.\n")
	b.WriteString("- `binding.request_schema` dan `binding.response_schema` berupa subset JSON Schema (object).\n")
	b.WriteString("- `binding.db_mapping` = {table, columns:[{name, type, nullable, locked}]} HANYA memakai tabel & kolom yang ada di skema database proyek; jangan mengubah kolom locked.\n")
	b.WriteString("- `binding.validation` = array {field, rule ∈ required|string|numeric|integer|min|max|regex|enum, value?, message?}.\n")
	b.WriteString("- `binding.error_handling` = objek (mis. {status/errorStatus, message, body}).\n")
	b.WriteString("- Jangan mengubah binding/endpoint/route/kolom yang locked. Usulan akan disimpan sebagai binding draft untuk disetujui pengguna.")
	res, err := s.generate(ctx, generateSpec{
		ProjectID:   projectID,
		TaskType:    "backend_binding_draft",
		SchemaName:  "binding_draft",
		Instruction: instruction,
		Prompt:      b.String(),
		NodeKey:     nodeKey,
		PageID:      pageID,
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
	p, err := s.createProposal(ctx, projectID, res.TaskID, TypeBinding, "binding_draft",
		nodeID, "Binding AI: "+nodeKey, data, res.Raw)
	if err != nil {
		return nil, err
	}
	gr.Proposals = append(gr.Proposals, p)
	return gr, nil
}

// applyBinding menerapkan usulan binding: membuat endpoint draft baru bila
// diusulkan (endpoint locked tidak pernah disentuh karena selalu membuat baru),
// lalu menyimpan binding berstatus draft sesuai field yang disetujui ditambah
// aturan validasinya.
func (s *Service) applyBinding(ctx context.Context, projectID string, payload map[string]any) (string, map[string]any, error) {
	nodeKey := strings.TrimSpace(asString(payload, "node_key"))
	var nodeID string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM ui_nodes WHERE project_id = ? AND node_key = ?`, projectID, nodeKey).Scan(&nodeID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, errInvalid("node_key", "Node tidak ditemukan di proyek ini.")
	}
	if err != nil {
		return "", nil, db.MapError(err)
	}
	binding := asMap(payload["binding"])
	if binding == nil {
		binding = map[string]any{}
	}
	rules := asMapSlice(binding["validation"])
	for i, r := range rules {
		field := strings.TrimSpace(asString(r, "field"))
		rule := strings.ToLower(strings.TrimSpace(asString(r, "rule")))
		if field == "" {
			return "", nil, errInvalid("binding.validation", "Field aturan validasi wajib diisi (item "+itoa(i)+").")
		}
		if !validBindingRules[rule] {
			return "", nil, errInvalid("binding.validation", "Rule aturan validasi tidak valid (item "+itoa(i)+"): "+rule)
		}
	}

	endpointID := strings.TrimSpace(asString(payload, "endpoint_id"))
	endpointMap := asMap(payload["endpoint"])
	createdEndpoint := false
	var endpointMethod, endpointRoute string
	if endpointID != "" {
		err := s.db.QueryRowContext(ctx,
			`SELECT method, route FROM api_endpoints WHERE id = ? AND project_id = ?`, endpointID, projectID).
			Scan(&endpointMethod, &endpointRoute)
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil, errInvalid("endpoint_id", "Endpoint tidak ditemukan di proyek ini.")
		}
		if err != nil {
			return "", nil, db.MapError(err)
		}
	} else {
		if endpointMap == nil {
			return "", nil, errInvalid("endpoint_id", "endpoint_id atau endpoint usulan wajib diisi.")
		}
		ep, err := s.backend.CreateEndpoint(ctx, projectID, backend.EndpointInput{
			Method:      strings.ToUpper(strings.TrimSpace(asString(endpointMap, "method"))),
			Route:       strings.TrimSpace(asString(endpointMap, "route")),
			Summary:     strings.TrimSpace(asString(endpointMap, "summary")),
			Description: asString(endpointMap, "description"),
			Status:      backend.StatusDraft,
		})
		if err != nil {
			return "", nil, err
		}
		endpointID = ep.ID
		endpointMethod = ep.Method
		endpointRoute = ep.Route
		createdEndpoint = true
	}

	input := backend.BindingInput{
		NodeID:             nodeID,
		EndpointID:         endpointID,
		RequestSchemaJSON:  specJSONString(binding["request_schema"]),
		ResponseSchemaJSON: specJSONString(binding["response_schema"]),
		DBMappingJSON:      specJSONString(binding["db_mapping"]),
		ValidationJSON:     jsonArrayString(rules),
		ErrorHandlingJSON:  specJSONString(binding["error_handling"]),
		Status:             backend.StatusDraft,
	}
	created, err := s.backend.CreateBinding(ctx, projectID, input)
	if err != nil {
		if createdEndpoint {
			if delErr := s.backend.DeleteEndpoint(ctx, projectID, endpointID); delErr != nil {
				s.logWarn("gagal menghapus endpoint draft setelah binding gagal", "endpoint_id", endpointID, "error", delErr.Error())
			}
		}
		return "", nil, err
	}
	for _, r := range rules {
		if _, err := s.backend.SaveValidationRule(ctx, projectID, backend.RuleInput{
			BindingID: created.ID,
			Field:     strings.TrimSpace(asString(r, "field")),
			Rule:      strings.ToLower(strings.TrimSpace(asString(r, "rule"))),
			Value:     asString(r, "value"),
			Message:   asString(r, "message"),
		}); err != nil {
			if delErr := s.backend.DeleteBinding(ctx, projectID, created.ID); delErr != nil {
				s.logWarn("gagal menghapus binding draft setelah aturan gagal", "binding_id", created.ID, "error", delErr.Error())
			}
			if createdEndpoint {
				_ = s.backend.DeleteEndpoint(ctx, projectID, endpointID)
			}
			return "", nil, err
		}
	}
	updated := map[string]any{}
	for k, v := range payload {
		updated[k] = v
	}
	updated["endpoint_id"] = endpointID
	updated["binding_id"] = created.ID
	summary := "Binding draft " + created.ID + " dibuat untuk node " + nodeKey + " ke " +
		endpointMethod + " " + endpointRoute + " (+" + itoa(len(rules)) + " aturan validasi)."
	return summary, updated, nil
}
