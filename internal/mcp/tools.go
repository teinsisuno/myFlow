package mcp

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"sort"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"myflow/internal/apperr"
)

//go:embed tools/*.schema.json
var toolsFS embed.FS

// Scope tool: read = hanya butuh scope baca; write = butuh scope tulis.
const (
	ScopeRead  = "read"
	ScopeWrite = "write"
)

// ToolSpec adalah satu tool MCP beserta JSON Schema input/output (SSOT di
// internal/mcp/tools/*.schema.json).
type ToolSpec struct {
	Name         string          `json:"name"`
	Scope        string          `json:"-"`
	Description  string          `json:"description"`
	InputSchema  json.RawMessage `json:"inputSchema"`
	OutputSchema json.RawMessage `json:"outputSchema"`

	input  *jsonschema.Schema
	output *jsonschema.Schema
}

// toolManifest adalah bentuk file *.schema.json di folder tools.
type toolManifest struct {
	Name         string          `json:"name"`
	Scope        string          `json:"scope"`
	Description  string          `json:"description"`
	InputSchema  json.RawMessage `json:"inputSchema"`
	OutputSchema json.RawMessage `json:"outputSchema"`
}

func loadToolSpecs() ([]*ToolSpec, error) {
	entries, err := fs.ReadDir(toolsFS, "tools")
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "Daftar tool MCP tidak dapat dibaca", err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".schema.json") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	specs := make([]*ToolSpec, 0, len(names))
	seen := map[string]bool{}
	for _, filename := range names {
		raw, err := toolsFS.ReadFile("tools/" + filename)
		if err != nil {
			return nil, apperr.Wrap(apperr.CodeAppInternal, "Manifest tool MCP tidak dapat dibaca: "+filename, err)
		}
		var m toolManifest
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, apperr.Wrap(apperr.CodeAppInternal, "Manifest tool MCP tidak valid: "+filename, err)
		}
		m.Name = strings.TrimSpace(m.Name)
		m.Scope = strings.ToLower(strings.TrimSpace(m.Scope))
		if m.Name == "" || (m.Scope != ScopeRead && m.Scope != ScopeWrite) {
			return nil, apperr.New(apperr.CodeAppInternal, "Manifest tool MCP tidak lengkap: "+filename)
		}
		if seen[m.Name] {
			return nil, apperr.New(apperr.CodeAppInternal, "Tool MCP duplikat: "+m.Name)
		}
		seen[m.Name] = true
		inSchema, err := compileSchema(filename+".input", m.InputSchema)
		if err != nil {
			return nil, apperr.Wrap(apperr.CodeAppInternal, "Input schema tool MCP tidak valid: "+m.Name, err)
		}
		outSchema, err := compileSchema(filename+".output", m.OutputSchema)
		if err != nil {
			return nil, apperr.Wrap(apperr.CodeAppInternal, "Output schema tool MCP tidak valid: "+m.Name, err)
		}
		specs = append(specs, &ToolSpec{
			Name: m.Name, Scope: m.Scope, Description: m.Description,
			InputSchema: m.InputSchema, OutputSchema: m.OutputSchema,
			input: inSchema, output: outSchema,
		})
	}
	return specs, nil
}

func compileSchema(resource string, raw json.RawMessage) (*jsonschema.Schema, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, apperr.New(apperr.CodeAppInternal, "Schema kosong")
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	compiler := jsonschema.NewCompiler()
	if err := compiler.AddResource(resource, doc); err != nil {
		return nil, err
	}
	return compiler.Compile(resource)
}

func schemaErrors(err error) []string {
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return []string{"$: " + err.Error()}
	}
	out := ve.BasicOutput()
	if out == nil {
		return []string{"$: " + ve.Error()}
	}
	var msgs []string
	var walk func(u jsonschema.OutputUnit)
	walk = func(u jsonschema.OutputUnit) {
		if u.Error != nil {
			loc := u.InstanceLocation
			if loc == "" {
				loc = "$"
			} else {
				loc = "$" + strings.ReplaceAll(loc, "/", ".")
			}
			msgs = append(msgs, loc+": "+u.Error.String())
		}
		for _, child := range u.Errors {
			walk(child)
		}
	}
	walk(*out)
	if len(msgs) == 0 {
		msgs = append(msgs, "$: "+ve.Error())
	}
	return msgs
}

// validateArgs memvalidasi argumen terhadap inputSchema tool.
func (t *ToolSpec) validateArgs(raw json.RawMessage) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		trimmed = []byte("{}")
	}
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(trimmed))
	if err != nil {
		return apperr.New(apperr.CodeValInvalid, "Argumen tool bukan JSON yang valid.").WithDetail("errors", []string{err.Error()})
	}
	if err := t.input.Validate(value); err != nil {
		errs := schemaErrors(err)
		return apperr.New(apperr.CodeValInvalid, "Argumen tool tidak valid terhadap schema: "+errs[0]).
			WithDetail("tool", t.Name).WithDetail("errors", errs)
	}
	return nil
}

// validateOutput memastikan hasil tool sesuai outputSchema (menjaga kontrak).
func (t *ToolSpec) validateOutput(result map[string]any) error {
	raw, err := json.Marshal(result)
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Hasil tool tidak dapat di-encode", err)
	}
	value, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Hasil tool bukan JSON valid", err)
	}
	if err := t.output.Validate(value); err != nil {
		errs := schemaErrors(err)
		return apperr.Wrap(apperr.CodeAppInternal, "Hasil tool melanggar output schema", nil).
			WithDetail("tool", t.Name).WithDetail("errors", errs)
	}
	return nil
}
