package schemas

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func TestNamesCompleteAndSorted(t *testing.T) {
	want := []string{
		"agent_plan", "binding_draft", "context", "decision_extraction",
		"design_tokens_patch", "error_fix", "requirement_draft", "ui_page_generation",
		"ux_suggestion",
	}
	got := Names()
	if len(got) != len(want) {
		t.Fatalf("Names() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Names()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestEveryContractCompilesAs202012(t *testing.T) {
	for _, name := range Names() {
		raw, err := Get(name)
		if err != nil {
			t.Fatalf("Get(%s): %v", name, err)
		}
		if !json.Valid(raw) {
			t.Fatalf("%s bukan JSON valid", name)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatalf("%s decode: %v", name, err)
		}
		if got, _ := doc["$schema"].(string); !strings.Contains(got, "2020-12") {
			t.Errorf("%s $schema = %q, harus draft 2020-12", name, got)
		}
		c := jsonschema.NewCompiler()
		if err := c.AddResource(name+".json", doc); err != nil {
			t.Fatalf("%s AddResource: %v", name, err)
		}
		if _, err := c.Compile(name + ".json"); err != nil {
			t.Fatalf("%s tidak dapat dikompilasi: %v", name, err)
		}
	}
}

func TestGetAcceptsExtensionAndRejectsUnknown(t *testing.T) {
	a, err := Get("context")
	if err != nil {
		t.Fatalf("Get(context): %v", err)
	}
	b, err := Get("context.schema.json")
	if err != nil {
		t.Fatalf("Get(context.schema.json): %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("Get dengan/tanpa ekstensi harus mengembalikan isi sama")
	}
	if _, err := Get("../context"); err == nil {
		t.Fatal("Get harus menolak nama schema asing")
	}
	if _, err := Get("tidak_ada"); err == nil {
		t.Fatal("Get harus menolak schema tidak dikenal")
	}
	if !sort.StringsAreSorted(Names()) {
		t.Fatal("Names() harus terurut")
	}
}

func TestContextSchemaValidatesMinimalAndRejectsExtra(t *testing.T) {
	sch := compile(t, "context")
	valid := map[string]any{
		"context_version": "1.0",
		"context_hash":    "sha256:" + strings.Repeat("a", 64),
		"language":        "id",
		"project":         map[string]any{"id": "p1", "name": "Proyek"},
		"task":            map[string]any{"type": "general"},
		"unknowns":        []any{},
		"budget": map[string]any{
			"max_tokens": 16000, "used_tokens": 10, "packs": 1, "omitted": []any{},
		},
	}
	if err := sch.Validate(valid); err != nil {
		t.Fatalf("contoh minimal harus valid: %v", err)
	}
	valid["extra_field"] = true
	if err := sch.Validate(valid); err == nil {
		t.Fatal("additionalProperties:false harus menolak field asing")
	}
}

func compile(t *testing.T, name string) *jsonschema.Schema {
	t.Helper()
	raw, err := Get(name)
	if err != nil {
		t.Fatalf("Get(%s): %v", name, err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("UnmarshalJSON: %v", err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(name+".schema.json", doc); err != nil {
		t.Fatalf("AddResource: %v", err)
	}
	sch, err := c.Compile(name + ".schema.json")
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	return sch
}
