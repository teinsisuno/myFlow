package backend

import (
	"encoding/json"
	"testing"

	"myflow/internal/apperr"
)

func TestValidateSchemaDefinitionAndExample(t *testing.T) {
	valid := []string{
		"",
		"true",
		"{}",
		`{"type":"string","maxLength":10,"pattern":"^[a-z]+$"}`,
		`{"type":["string","null"],"format":"email"}`,
		`{"type":"object","required":["id"],"properties":{"id":{"type":"integer","minimum":1},"tags":{"type":"array","items":{"type":"string"}}},"additionalProperties":false}`,
		`{"oneOf":[{"type":"string"},{"type":"number","multipleOf":2}]}`,
		`{"$schema":"https://json-schema.org/draft/2020-12/schema","$defs":{"x":{"type":"string"}},"type":"object","properties":{"x":{"$ref":"#/$defs/x"}}}`,
	}
	for _, raw := range valid {
		if _, err := validateSchemaDefinition(raw, "schema", maxJSONLen); err != nil {
			t.Errorf("schema valid ditolak: %s → %v", raw, err)
		}
	}
	invalid := []string{
		`{rusak`,
		`[]`,
		`"teks"`,
		`{"type":"bogus"}`,
		`{"type":[]}`,
		`{"type":["string","string"]}`,
		`{"required":["a","a"]}`,
		`{"required":[1]}`,
		`{"properties":{"a":{"type":"unknown"}}}`,
		`{"items":[{"type":"string"},{"type":"nope"}]}`,
		`{"minimum":"1"}`,
		`{"minLength":-1}`,
		`{"multipleOf":0}`,
		`{"uniqueItems":"ya"}`,
		`{"allOf":[]}`,
		`{"unknownKeyword":true}`,
		`{"enum":[]}`,
		`{"pattern":"["}`,
		`{} trailing`,
	}
	for _, raw := range invalid {
		if _, err := validateSchemaDefinition(raw, "schema", maxJSONLen); err == nil {
			t.Errorf("schema invalid harus ditolak: %s", raw)
		} else {
			ae := requireCode(t, err, apperr.CodeValInvalid)
			if ae.Details["field"] != "schema" || ae.Details["path"] == nil {
				t.Errorf("detail error %s = %+v", raw, ae.Details)
			}
		}
	}
	// Normalisasi kosong → "{}" & string schema boolean dipertahankan.
	if out, _ := validateSchemaDefinition("", "schema", maxJSONLen); out != "{}" {
		t.Errorf("schema kosong = %q", out)
	}
	if out, _ := validateSchemaDefinition(" true ", "schema", maxJSONLen); out != "true" {
		t.Errorf("schema boolean = %q", out)
	}

	// Contoh dari schema (dibandingkan sebagai JSON terekam angka).
	examples := []struct {
		schema string
		want   string
	}{
		{`{"type":"object","properties":{"a":{"type":"string"},"b":{"type":"integer"},"c":{"type":"boolean"}}}`, `{"a":"","b":0,"c":true}`},
		{`{"type":"string","enum":["x","y"]}`, `"x"`},
		{`{"const":42}`, `42`},
		{`{"type":"array","items":{"type":"string"}}`, `[""]`},
		{`{"anyOf":[{"type":"boolean"},{"type":"string"}]}`, `true`},
		{`{"type":"object","properties":{"email":{"type":"string","format":"email"}}}`, `{"email":"user@example.com"}`},
		{`{"type":"number","minimum":10}`, `10`},
		{`{"type":[ "null","string" ]}`, `""`},
		{`true`, `{}`},
	}
	for _, ex := range examples {
		got := exampleFromSchemaJSON(ex.schema)
		if !jsonEqual(t, got, ex.want) {
			t.Errorf("contoh %s = %s, want %s", ex.schema, got, ex.want)
		}
	}
	if exampleFromSchemaJSON("") != "{}" || exampleFromSchemaJSON("rusak") != "{}" {
		t.Errorf("example fallback gagal")
	}
}

func jsonEqual(t *testing.T, a, b string) bool {
	t.Helper()
	var va, vb any
	if err := json.Unmarshal([]byte(a), &va); err != nil {
		t.Fatalf("json a invalid: %v (%s)", err, a)
	}
	if err := json.Unmarshal([]byte(b), &vb); err != nil {
		t.Fatalf("json b invalid: %v (%s)", err, b)
	}
	na, _ := json.Marshal(va)
	nb, _ := json.Marshal(vb)
	return string(na) == string(nb)
}
