package backend

import (
	"encoding/json"
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/knowledge"
)

func setupBindingProject(t *testing.T, env *testEnv) (projectID, pageID, nodeID string) {
	t.Helper()
	projectID = env.createProject(t, "Toko")
	pageID = env.createPage(t, projectID, "Produk")
	nodeID = env.createNode(t, projectID, pageID, "produk-btn-simpan-01")
	return
}

func TestBindingsCRUDValidationAndLock(t *testing.T) {
	env := newTestEnv(t)
	projectID, pageID, nodeID := setupBindingProject(t, env)
	otherProject := env.createProject(t, "Lain")
	otherPage := env.createPage(t, otherProject, "Lain")
	otherNode := env.createNode(t, otherProject, otherPage, "lain-btn-01")

	// Siapkan skema + endpoint.
	if _, err := env.svc.SaveSchema(env.ctx, projectID, SchemaInput{
		TableName: "products", Columns: []ColumnInput{
			{Name: "id", DataType: "INTEGER", Nullable: false, Locked: true},
			{Name: "name", DataType: "TEXT", Nullable: false},
			{Name: "price", DataType: "NUMERIC", Nullable: true},
		},
	}); err != nil {
		t.Fatalf("SaveSchema: %v", err)
	}
	ep, err := env.svc.CreateEndpoint(env.ctx, projectID, EndpointInput{Method: "POST", Route: "/api/v1/products"})
	if err != nil {
		t.Fatalf("CreateEndpoint: %v", err)
	}
	requestSchema := `{"type":"object","required":["name"],"properties":{"name":{"type":"string","minLength":1},"price":{"type":"number","minimum":0}}}`
	responseSchema := `{"type":"object","properties":{"id":{"type":"integer"},"name":{"type":"string"}}}`
	dbMapping := `{"table":"products","columns":[{"name":"id","type":"INTEGER","nullable":false,"locked":true},{"name":"name","type":"TEXT","nullable":false},{"name":"price","type":"NUMERIC","nullable":true}]}`

	// Buat binding.
	binding, err := env.svc.CreateBinding(env.ctx, projectID, BindingInput{
		NodeID:             nodeID,
		EndpointID:         ep.ID,
		RequestSchemaJSON:  requestSchema,
		ResponseSchemaJSON: responseSchema,
		DBMappingJSON:      dbMapping,
		ValidationJSON:     `[{"field":"name","rule":"required"}]`,
		ErrorHandlingJSON:  `{"errorStatus":422,"message":"Data tidak valid"}`,
	})
	if err != nil {
		t.Fatalf("CreateBinding: %v", err)
	}
	if binding.ID == "" || binding.NodeKey != "produk-btn-simpan-01" || binding.PageID != pageID ||
		binding.PageName != "Produk" || binding.EndpointMethod != "POST" || binding.EndpointRoute != "/api/v1/products" ||
		binding.Status != StatusDraft || binding.Version != 1 {
		t.Fatalf("binding dibuat = %+v", binding)
	}
	if binding.EndpointStatus != StatusDraft || binding.ErrorHandlingJSON != `{"errorStatus":422,"message":"Data tidak valid"}` {
		t.Errorf("field binding = %+v", binding)
	}
	// db mapping dinormalkan dari skema (urutan sesuai input, nilai otoritatif skema).
	var mapping map[string]any
	if err := json.Unmarshal([]byte(binding.DBMappingJSON), &mapping); err != nil || mapping["table"] != "products" {
		t.Errorf("dbMappingJson = %s", binding.DBMappingJSON)
	}
	if !strings.Contains(binding.DBMappingJSON, `"name":"id","type":"INTEGER","nullable":false,"locked":true`) {
		t.Errorf("mapping kolom id tidak sesuai skema: %s", binding.DBMappingJSON)
	}
	if env.auditCount(t, "backend.binding.create") != 1 {
		t.Errorf("audit create = %d", env.auditCount(t, "backend.binding.create"))
	}
	if env.indexer.count(knowledge.EntityBackendBinding, binding.ID) == 0 {
		t.Errorf("hook knowledge binding tidak dipanggil: %+v", env.indexer.calls)
	}

	// Default input minimal (tanpa field opsional).
	second, err := env.svc.CreateBinding(env.ctx, projectID, BindingInput{NodeID: nodeID})
	if err != nil {
		t.Fatalf("CreateBinding minimal: %v", err)
	}
	if second.RequestSchemaJSON != "{}" || second.ResponseSchemaJSON != "{}" ||
		second.DBMappingJSON != "{}" || second.ValidationJSON != "[]" || second.ErrorHandlingJSON != "{}" ||
		second.EndpointID != "" {
		t.Errorf("default binding = %+v", second)
	}

	// List + filter node.
	all, err := env.svc.ListBindings(env.ctx, projectID, "")
	if err != nil || len(all) != 2 {
		t.Fatalf("ListBindings = %d, %v", len(all), err)
	}
	filtered, err := env.svc.ListBindings(env.ctx, projectID, nodeID)
	if err != nil || len(filtered) != 2 {
		t.Fatalf("ListBindings filter = %d, %v", len(filtered), err)
	}
	none, err := env.svc.ListBindings(env.ctx, projectID, "node-tidak-ada")
	if err != nil || len(none) != 0 {
		t.Fatalf("ListBindings node lain = %+v, %v", none, err)
	}
	detail, err := env.svc.GetBinding(env.ctx, projectID, binding.ID)
	if err != nil || detail.Binding.ID != binding.ID || len(detail.ValidationRules) != 0 || len(detail.ResponseSchemas) != 0 {
		t.Fatalf("GetBinding = %+v, %v", detail, err)
	}

	// Validasi referensi & input.
	_, err = env.svc.CreateBinding(env.ctx, projectID, BindingInput{NodeID: ""})
	requireCodeField(t, err, apperr.CodeValInvalid, "nodeId")
	_, err = env.svc.CreateBinding(env.ctx, projectID, BindingInput{NodeID: otherNode})
	requireCodeField(t, err, apperr.CodeValInvalid, "nodeId")
	_, err = env.svc.CreateBinding(env.ctx, projectID, BindingInput{NodeID: nodeID, EndpointID: "tidak-ada"})
	requireCodeField(t, err, apperr.CodeValInvalid, "endpointId")
	_, err = env.svc.CreateBinding(env.ctx, projectID, BindingInput{NodeID: nodeID, ValidationJSON: `{"a":1}`})
	requireCodeField(t, err, apperr.CodeValInvalid, "validationJson")
	_, err = env.svc.CreateBinding(env.ctx, projectID, BindingInput{NodeID: nodeID, ErrorHandlingJSON: `[1]`})
	requireCodeField(t, err, apperr.CodeValInvalid, "errorHandlingJson")
	_, err = env.svc.CreateBinding(env.ctx, projectID, BindingInput{NodeID: nodeID, Status: "archived"})
	requireCodeField(t, err, apperr.CodeValInvalid, "status")

	// Validasi JSON schema request/response (pesan jelas + path).
	schemaBad := []struct {
		name  string
		field string
		in    BindingInput
		path  string
	}{
		{"json rusak", "requestSchemaJson", BindingInput{NodeID: nodeID, RequestSchemaJSON: "{bukan"}, "$"},
		{"tipe tidak dikenal", "requestSchemaJson", BindingInput{NodeID: nodeID, RequestSchemaJSON: `{"type":"bogus"}`}, "$.type"},
		{"required bukan array", "requestSchemaJson", BindingInput{NodeID: nodeID, RequestSchemaJSON: `{"required":"name"}`}, "$.required"},
		{"properti nested invalid", "responseSchemaJson", BindingInput{NodeID: nodeID, ResponseSchemaJSON: `{"type":"object","properties":{"id":{"type":"integer","minimum":"nol"}}}`}, "$.properties.id.minimum"},
		{"keyword tidak didukung", "requestSchemaJson", BindingInput{NodeID: nodeID, RequestSchemaJSON: `{"type":"object","patternProperties":{}}`}, "$"},
		{"array bukan schema", "requestSchemaJson", BindingInput{NodeID: nodeID, RequestSchemaJSON: `[]`}, "$"},
		{"pattern regex invalid", "requestSchemaJson", BindingInput{NodeID: nodeID, RequestSchemaJSON: `{"type":"string","pattern":"["}`}, "$.pattern"},
	}
	for _, tc := range schemaBad {
		_, err := env.svc.CreateBinding(env.ctx, projectID, tc.in)
		if err == nil {
			t.Errorf("%s: harus ditolak", tc.name)
			continue
		}
		ae := requireCodeField(t, err, apperr.CodeValInvalid, tc.field)
		if path, _ := ae.Details["path"].(string); path != tc.path {
			t.Errorf("%s: path = %v, want %s", tc.name, ae.Details["path"], tc.path)
		}
	}
	// Schema valid kompleks (boolean, nested array, enum, format) diterima.
	complexSchema := `{"type":"object","additionalProperties":false,"properties":{"tags":{"type":"array","items":{"type":"string","enum":["a","b"]}},"email":{"type":"string","format":"email","maxLength":100}},"anyOf":[{"required":["email"]},true]}`
	if _, err := env.svc.CreateBinding(env.ctx, projectID, BindingInput{NodeID: nodeID, RequestSchemaJSON: complexSchema}); err != nil {
		t.Fatalf("schema valid kompleks ditolak: %v", err)
	}

	// Validasi database mapping.
	mappingBad := []struct {
		name  string
		raw   string
		field string
	}{
		{"bukan json", "{rusak", "dbMappingJson"},
		{"field asing", `{"table":"products","other":1}`, "dbMappingJson"},
		{"columns tanpa table", `{"columns":[{"name":"id"}]}`, "dbMappingJson"},
		{"tabel tidak ada", `{"table":"orders","columns":[{"name":"id"}]}`, "dbMappingJson"},
		{"kolom tidak ada", `{"table":"products","columns":[{"name":"tidak_ada"}]}`, "dbMappingJson"},
		{"tipe tidak sesuai", `{"table":"products","columns":[{"name":"id","type":"TEXT"}]}`, "dbMappingJson"},
		{"nullable tidak sesuai", `{"table":"products","columns":[{"name":"id","nullable":true}]}`, "dbMappingJson"},
		{"locked tidak sesuai", `{"table":"products","columns":[{"name":"name","locked":true}]}`, "dbMappingJson"},
		{"kolom duplikat", `{"table":"products","columns":[{"name":"id"},{"name":"ID"}]}`, "dbMappingJson"},
	}
	for _, tc := range mappingBad {
		_, err := env.svc.CreateBinding(env.ctx, projectID, BindingInput{NodeID: nodeID, DBMappingJSON: tc.raw})
		if err == nil {
			t.Errorf("%s: harus ditolak", tc.name)
			continue
		}
		requireCodeField(t, err, apperr.CodeValInvalid, tc.field)
	}

	// Update draft → lock status lewat update; versi bertambah; knowledge diperbarui.
	locked, err := env.svc.UpdateBinding(env.ctx, projectID, binding.ID, BindingInput{
		NodeID: nodeID, EndpointID: ep.ID, RequestSchemaJSON: requestSchema,
		ResponseSchemaJSON: responseSchema, DBMappingJSON: `{"table":"products","columns":[{"name":"id"}]}`,
		ErrorHandlingJSON: `{"errorStatus":409}`, Status: "locked",
	})
	if err != nil {
		t.Fatalf("UpdateBinding lock: %v", err)
	}
	if locked.Version != 2 || locked.Status != StatusLocked || locked.EndpointStatus != StatusDraft {
		t.Fatalf("binding locked = %+v", locked)
	}
	if !strings.Contains(locked.DBMappingJSON, `"name":"id"`) || strings.Contains(locked.DBMappingJSON, `"name":"name"`) {
		t.Errorf("mapping update = %s", locked.DBMappingJSON)
	}

	// Binding locked: update & delete ditolak.
	_, err = env.svc.UpdateBinding(env.ctx, projectID, binding.ID, BindingInput{NodeID: nodeID})
	requireCodeField(t, err, apperr.CodeValInvalid, "status")
	if err := env.svc.DeleteBinding(env.ctx, projectID, binding.ID); err == nil {
		t.Fatal("delete binding locked harus ditolak")
	} else {
		requireCodeField(t, err, apperr.CodeValInvalid, "status")
	}

	// Unlock eksplisit → draft + audit.
	unlocked, err := env.svc.UnlockBinding(env.ctx, projectID, binding.ID)
	if err != nil || unlocked.Status != StatusDraft {
		t.Fatalf("UnlockBinding = %+v, %v", unlocked, err)
	}
	if env.auditCount(t, "backend.binding.unlock") != 1 {
		t.Errorf("audit unlock = %d", env.auditCount(t, "backend.binding.unlock"))
	}
	_, details := env.lastAuditDetails(t, "backend.binding.unlock")
	if details["nodeId"] != nodeID || details["endpointId"] != ep.ID {
		t.Errorf("audit unlock details = %+v", details)
	}
	if _, err := env.svc.UnlockBinding(env.ctx, projectID, binding.ID); err != nil {
		t.Fatalf("unlock kedua: %v", err)
	}
	if env.auditCount(t, "backend.binding.unlock") != 1 {
		t.Errorf("unlock no-op menambah audit")
	}

	// Update setelah unlock → hapus endpoint & schema valid; delete draft sukses.
	updated, err := env.svc.UpdateBinding(env.ctx, projectID, binding.ID, BindingInput{NodeID: nodeID})
	if err != nil || updated.Version != 3 || updated.EndpointID != "" {
		t.Fatalf("UpdateBinding setelah unlock = %+v, %v", updated, err)
	}
	if err := env.svc.DeleteBinding(env.ctx, projectID, binding.ID); err != nil {
		t.Fatalf("DeleteBinding draft: %v", err)
	}
	if env.auditCount(t, "backend.binding.delete") != 1 {
		t.Errorf("audit delete = %d", env.auditCount(t, "backend.binding.delete"))
	}
	if n := env.indexer.count(knowledge.EntityBackendBinding, binding.ID); n < 3 {
		t.Errorf("hook knowledge binding diharapkan >=3 (create/update/delete), dapat %d", n)
	}
	if _, err := env.svc.GetBinding(env.ctx, projectID, binding.ID); err == nil {
		t.Fatal("GetBinding setelah delete harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}

	// Isolasi proyek: Get/Update/Delete/Unlock lintas proyek 404; node proyek lain ditolak.
	if _, err := env.svc.GetBinding(env.ctx, otherProject, second.ID); err == nil {
		t.Fatal("GetBinding lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := env.svc.UpdateBinding(env.ctx, otherProject, second.ID, BindingInput{NodeID: otherNode}); err == nil {
		t.Fatal("UpdateBinding lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if err := env.svc.DeleteBinding(env.ctx, otherProject, second.ID); err == nil {
		t.Fatal("DeleteBinding lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := env.svc.UnlockBinding(env.ctx, otherProject, second.ID); err == nil {
		t.Fatal("UnlockBinding lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	// Project soft-deleted ditolak.
	env.insertRaw(t, `UPDATE projects SET deleted_at = ? WHERE id = ?`, "2026-01-01T00:00:00Z", otherProject)
	if _, err := env.svc.ListBindings(env.ctx, otherProject, ""); err == nil {
		t.Fatal("ListBindings proyek soft-deleted harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestValidationAndResponseSchemaCRUD(t *testing.T) {
	env := newTestEnv(t)
	projectID, _, nodeID := setupBindingProject(t, env)
	binding, err := env.svc.CreateBinding(env.ctx, projectID, BindingInput{NodeID: nodeID})
	if err != nil {
		t.Fatalf("CreateBinding: %v", err)
	}
	ep, err := env.svc.CreateEndpoint(env.ctx, projectID, EndpointInput{Method: "GET", Route: "/api/v1/products"})
	if err != nil {
		t.Fatalf("CreateEndpoint: %v", err)
	}

	// Validation rules: validasi & CRUD.
	rule, err := env.svc.SaveValidationRule(env.ctx, projectID, RuleInput{
		BindingID: binding.ID, Field: "name", Rule: "required", Message: "Nama wajib diisi",
	})
	if err != nil || rule.Rule != "required" || rule.BindingID != binding.ID {
		t.Fatalf("SaveValidationRule: %+v, %v", rule, err)
	}
	minRule, err := env.svc.SaveValidationRule(env.ctx, projectID, RuleInput{
		EndpointID: ep.ID, Field: "price", Rule: "min", Value: "0",
	})
	if err != nil || minRule.EndpointID != ep.ID || minRule.Value != "0" {
		t.Fatalf("rule min endpoint: %+v, %v", minRule, err)
	}
	for _, in := range []RuleInput{
		{BindingID: binding.ID, Field: "name", Rule: "bogus"},
		{Field: "name", Rule: "required"},
		{BindingID: binding.ID, Field: "", Rule: "required"},
		{BindingID: binding.ID, Field: "bad field", Rule: "required"},
		{BindingID: binding.ID, Field: "price", Rule: "min", Value: "abc"},
		{BindingID: binding.ID, Field: "price", Rule: "max", Value: ""},
		{BindingID: binding.ID, Field: "code", Rule: "regex", Value: "["},
		{BindingID: binding.ID, Field: "status", Rule: "enum", Value: " , "},
		{BindingID: "tidak-ada", Field: "x", Rule: "required"},
		{EndpointID: "tidak-ada", Field: "x", Rule: "required"},
	} {
		if _, err := env.svc.SaveValidationRule(env.ctx, projectID, in); err == nil {
			t.Errorf("input rule invalid harus ditolak: %+v", in)
		} else {
			requireCode(t, err, apperr.CodeValInvalid)
		}
	}
	// Regex valid & enum valid.
	if _, err := env.svc.SaveValidationRule(env.ctx, projectID, RuleInput{
		BindingID: binding.ID, Field: "sku", Rule: "regex", Value: `^[A-Z0-9-]+$`,
	}); err != nil {
		t.Fatalf("rule regex valid: %v", err)
	}
	if _, err := env.svc.SaveValidationRule(env.ctx, projectID, RuleInput{
		BindingID: binding.ID, Field: "status", Rule: "enum", Value: "draft, approved",
	}); err != nil {
		t.Fatalf("rule enum valid: %v", err)
	}
	list, err := env.svc.ListValidationRules(env.ctx, projectID, binding.ID, "")
	if err != nil || len(list) != 3 {
		t.Fatalf("ListValidationRules binding = %d, %v", len(list), err)
	}
	byEndpoint, err := env.svc.ListValidationRules(env.ctx, projectID, "", ep.ID)
	if err != nil || len(byEndpoint) != 1 || byEndpoint[0].ID != minRule.ID {
		t.Fatalf("ListValidationRules endpoint = %+v, %v", byEndpoint, err)
	}
	allRules, err := env.svc.ListValidationRules(env.ctx, projectID, "", "")
	if err != nil || len(allRules) != 4 {
		t.Fatalf("ListValidationRules semua = %d, %v", len(allRules), err)
	}
	updatedRule, err := env.svc.SaveValidationRule(env.ctx, projectID, RuleInput{
		ID: rule.ID, BindingID: binding.ID, Field: "title", Rule: "string", Message: "Harus teks",
	})
	if err != nil || updatedRule.Field != "title" || updatedRule.Rule != "string" {
		t.Fatalf("update rule = %+v, %v", updatedRule, err)
	}
	if detail, err := env.svc.GetBinding(env.ctx, projectID, binding.ID); err != nil || len(detail.ValidationRules) != 3 {
		t.Errorf("GetBinding rules = %d, %v", len(detail.ValidationRules), err)
	}
	if err := env.svc.DeleteValidationRule(env.ctx, projectID, rule.ID); err != nil {
		t.Fatalf("DeleteValidationRule: %v", err)
	}
	if err := env.svc.DeleteValidationRule(env.ctx, projectID, rule.ID); err == nil {
		t.Fatal("delete rule terhapus harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if env.auditCount(t, "backend.rule.create") != 4 || env.auditCount(t, "backend.rule.update") != 1 ||
		env.auditCount(t, "backend.rule.delete") != 1 {
		t.Errorf("audit rule tidak sesuai: create=%d update=%d delete=%d",
			env.auditCount(t, "backend.rule.create"), env.auditCount(t, "backend.rule.update"), env.auditCount(t, "backend.rule.delete"))
	}

	// Response schemas: validasi & CRUD.
	rs, err := env.svc.SaveResponseSchema(env.ctx, projectID, ResponseSchemaInput{
		BindingID: binding.ID, Name: "ProdukDetail", SchemaJSON: `{"type":"object","properties":{"id":{"type":"integer"}}}`,
	})
	if err != nil || rs.Name != "ProdukDetail" {
		t.Fatalf("SaveResponseSchema: %+v, %v", rs, err)
	}
	rsEndpoint, err := env.svc.SaveResponseSchema(env.ctx, projectID, ResponseSchemaInput{
		EndpointID: ep.ID, Name: "ProdukList", SchemaJSON: `{"type":"array","items":{"type":"object"}}`,
	})
	if err != nil || rsEndpoint.EndpointID != ep.ID {
		t.Fatalf("SaveResponseSchema endpoint: %+v, %v", rsEndpoint, err)
	}
	badResponseSchemas := []ResponseSchemaInput{
		{BindingID: binding.ID, Name: "", SchemaJSON: `{}`},
		{BindingID: binding.ID, Name: "X", SchemaJSON: `{"type":"bogus"}`},
		{Name: "Tanpa target", SchemaJSON: `{}`},
		{BindingID: "tidak-ada", Name: "X", SchemaJSON: `{}`},
	}
	for _, in := range badResponseSchemas {
		if _, err := env.svc.SaveResponseSchema(env.ctx, projectID, in); err == nil {
			t.Errorf("response schema invalid harus ditolak: %+v", in)
		} else {
			requireCode(t, err, apperr.CodeValInvalid)
		}
	}
	rsList, err := env.svc.ListResponseSchemas(env.ctx, projectID, binding.ID, "")
	if err != nil || len(rsList) != 1 || rsList[0].ID != rs.ID {
		t.Fatalf("ListResponseSchemas binding = %+v, %v", rsList, err)
	}
	rsUpdated, err := env.svc.SaveResponseSchema(env.ctx, projectID, ResponseSchemaInput{
		ID: rs.ID, BindingID: binding.ID, Name: "ProdukDetailV2", SchemaJSON: `{"type":"object"}`,
	})
	if err != nil || rsUpdated.Name != "ProdukDetailV2" {
		t.Fatalf("update response schema = %+v, %v", rsUpdated, err)
	}
	if err := env.svc.DeleteResponseSchema(env.ctx, projectID, rs.ID); err != nil {
		t.Fatalf("DeleteResponseSchema: %v", err)
	}
	if detail, err := env.svc.GetBinding(env.ctx, projectID, binding.ID); err != nil || len(detail.ResponseSchemas) != 0 {
		t.Errorf("GetBinding schemas = %d, %v", len(detail.ResponseSchemas), err)
	}
	if env.auditCount(t, "backend.response_schema.create") != 2 ||
		env.auditCount(t, "backend.response_schema.update") != 1 ||
		env.auditCount(t, "backend.response_schema.delete") != 1 {
		t.Errorf("audit response schema tidak sesuai")
	}
	// Isolasi proyek.
	other := env.createProject(t, "Lain")
	if list, err := env.svc.ListValidationRules(env.ctx, other, "", ""); err != nil || len(list) != 0 {
		t.Errorf("isolasi rules: %+v, %v", list, err)
	}
	if list, err := env.svc.ListResponseSchemas(env.ctx, other, "", ""); err != nil || len(list) != 0 {
		t.Errorf("isolasi response schemas: %+v, %v", list, err)
	}
	if err := env.svc.DeleteValidationRule(env.ctx, other, minRule.ID); err == nil {
		t.Fatal("delete rule lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if err := env.svc.DeleteResponseSchema(env.ctx, other, rsEndpoint.ID); err == nil {
		t.Fatal("delete response schema lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}
