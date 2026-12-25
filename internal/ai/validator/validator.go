// Package validator memvalidasi output AI terstruktur terhadap JSON Schema
// kontrak (internal/ai/schemas) ditambah aturan referensial proyek (entitas
// ada di proyek yang sama, keputusan locked tidak dilanggar, aturan node_key
// §6) — PRD §5.3, AC-009.
package validator

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"myflow/internal/ai/schemas"
	"myflow/internal/apperr"
	"myflow/internal/db"
)

// ExtraChecks adalah aturan referensial tambahan di luar JSON Schema. Semua
// field opsional; bila DB+ProjectID diisi, pemeriksaan entitas & node_key
// membaca data proyek yang sebenarnya.
type ExtraChecks struct {
	DB        *db.DB
	ProjectID string

	// PageNodeKeys adalah node_key lama tambahan pada halaman yang diregenerasi
	// (ui_page_generation). Bila DB+ProjectID tersedia, daftar selalu digabung
	// dengan ui_nodes dari DB sehingga slice kosong tidak mematikan pemeriksaan.
	PageNodeKeys []string
	// AllowedRemovedNodeKeys adalah key lama yang boleh dihapus tanpa perlu
	// disebut di removed_node_keys.
	AllowedRemovedNodeKeys []string
	// LockedDecisionIDs adalah ID keputusan locked tambahan. Bila DB+ProjectID
	// tersedia, daftar selalu digabung dengan architecture_decisions status
	// locked dari DB sehingga slice kosong tidak mematikan pemeriksaan.
	LockedDecisionIDs []string
}

// Result adalah hasil validasi; Data hanya terisi bila Valid true.
type Result struct {
	Valid  bool     `json:"valid"`
	Errors []string `json:"errors"`
	Data   any      `json:"data,omitempty"`
}

var (
	schemaMu    sync.Mutex
	schemaCache = map[string]*jsonschema.Schema{}
)

func normalizeSchemaName(name string) string {
	return strings.TrimSuffix(strings.TrimSpace(name), ".schema.json")
}

func compiledSchema(name string) (*jsonschema.Schema, error) {
	schemaMu.Lock()
	defer schemaMu.Unlock()
	if sch, ok := schemaCache[name]; ok {
		return sch, nil
	}
	raw, err := schemas.Get(name)
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "Schema AI internal tidak dapat dibaca", err)
	}
	compiler := jsonschema.NewCompiler()
	resource := name + ".schema.json"
	if err := compiler.AddResource(resource, doc); err != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "Schema AI internal tidak dapat didaftarkan", err)
	}
	sch, err := compiler.Compile(resource)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "Schema AI internal tidak dapat dikompilasi", err)
	}
	schemaCache[name] = sch
	return sch, nil
}

func decodeJSON(raw string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	// Hanya whitespace yang boleh tersisa setelah satu nilai JSON. Decode
	// kedua harus mengembalikan io.EOF; nilai tambahan maupun teks rusak
	// setelah JSON ditolak.
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, errors.New("terdapat data tambahan atau teks tidak valid setelah JSON")
	}
	return v, nil
}

// Validate memvalidasi rawJSON terhadap schemaName (JSON Schema 2020-12) dan
// extraChecks referensial. Output invalid menghasilkan Result{Valid:false}
// dengan daftar Errors; error Go hanya untuk schema tidak dikenal atau
// kegagalan internal/DB.
func Validate(ctx context.Context, schemaName, rawJSON string, extra ExtraChecks) (*Result, error) {
	name := normalizeSchemaName(schemaName)
	sch, err := compiledSchema(name)
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(rawJSON)
	if trimmed == "" {
		return &Result{Valid: false, Errors: []string{"$: JSON kosong."}}, nil
	}
	value, err := decodeJSON(trimmed)
	if err != nil {
		return &Result{Valid: false, Errors: []string{"$: JSON tidak valid: " + trimForMessage(err.Error())}}, nil
	}
	if err := sch.Validate(value); err != nil {
		return &Result{Valid: false, Errors: flattenValidationErrors(err)}, nil
	}
	data, ok := value.(map[string]any)
	if !ok {
		return &Result{Valid: false, Errors: []string{"$: output harus berupa objek JSON."}}, nil
	}
	issues, err := runExtraChecks(ctx, name, data, extra)
	if err != nil {
		return nil, err
	}
	if len(issues) > 0 {
		return &Result{Valid: false, Errors: issues}, nil
	}
	return &Result{Valid: true, Errors: []string{}, Data: value}, nil
}

func trimForMessage(s string) string {
	s = strings.TrimSpace(strings.Join(strings.Fields(s), " "))
	if len(s) > 300 {
		return s[:300] + "…"
	}
	return s
}

func flattenValidationErrors(err error) []string {
	var ve *jsonschema.ValidationError
	if !errors.As(err, &ve) {
		return []string{"$: " + trimForMessage(err.Error())}
	}
	out := ve.BasicOutput()
	if out == nil {
		return []string{"$: " + trimForMessage(ve.Error())}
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
			msgs = append(msgs, loc+": "+trimForMessage(u.Error.String()))
		}
		for _, child := range u.Errors {
			walk(child)
		}
	}
	walk(*out)
	if len(msgs) == 0 {
		msgs = []string{"$: " + trimForMessage(ve.Error())}
	}
	return msgs
}
