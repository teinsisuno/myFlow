package backend

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// Berkas ini berisi validator subset JSON Schema (draft-07/2020-12) untuk
// request/response schema binding, serta pembangkit contoh nilai dari schema
// untuk Mode Mock Response (tanpa jaringan).

const maxSchemaDepth = 32

type schemaIssue struct {
	path    string
	message string
}

func (e *schemaIssue) Error() string {
	return e.path + ": " + e.message
}

func issue(path, message string) *schemaIssue {
	return &schemaIssue{path: path, message: message}
}

var jsonSchemaTypes = map[string]bool{
	"string": true, "number": true, "integer": true, "boolean": true,
	"object": true, "array": true, "null": true,
}

func decodeJSONValue(raw string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, io.ErrUnexpectedEOF
	}
	return value, nil
}

// validateSchemaDefinition memvalidasi & menormalkan definisi JSON Schema
// (subset draft-07/2020-12). Kosong → "{}".
func validateSchemaDefinition(raw, field string, maxLen int) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "{}", nil
	}
	if len(v) > maxLen {
		return "", errInvalidField(field, "Skema terlalu besar.")
	}
	root, err := decodeJSONValue(v)
	if err != nil {
		return "", errInvalidField(field, "Skema JSON tidak valid: JSON tidak dapat dibaca.").
			WithDetail("path", "$")
	}
	if iss := validateSchemaNode(root, "$", 0); iss != nil {
		return "", errInvalidField(field, "Skema JSON tidak valid: "+iss.Error()).
			WithDetail("path", iss.path)
	}
	out, err := json.Marshal(root)
	if err != nil || len(out) > maxLen {
		return "", errInvalidField(field, "Skema terlalu besar.")
	}
	return string(out), nil
}

func validateSchemaNode(node any, path string, depth int) *schemaIssue {
	if depth > maxSchemaDepth {
		return issue(path, "kedalaman skema melebihi batas maksimal 32.")
	}
	switch n := node.(type) {
	case bool:
		return nil
	case map[string]any:
		for key, val := range n {
			if iss := validateSchemaKeyword(key, val, path, depth); iss != nil {
				return iss
			}
		}
		return nil
	default:
		return issue(path, "skema harus berupa objek JSON atau boolean.")
	}
}

func validateSchemaKeyword(key string, val any, path string, depth int) *schemaIssue {
	childPath := path + "." + key
	switch key {
	case "$schema", "$id", "title", "description", "format":
		s, ok := val.(string)
		if !ok {
			return issue(childPath, "harus berupa string.")
		}
		if key == "format" && len(s) > 50 {
			return issue(childPath, "format terlalu panjang (maks 50).")
		}
		return nil
	case "$ref":
		s, ok := val.(string)
		if !ok || !strings.HasPrefix(s, "#") || len(s) > 300 {
			return issue(childPath, "harus berupa referensi internal (diawali '#', maks 300).")
		}
		return nil
	case "default", "const":
		return nil
	case "examples":
		if _, ok := val.([]any); !ok {
			return issue(childPath, "harus berupa array.")
		}
		return nil
	case "type":
		return validateTypeKeyword(val, childPath)
	case "enum":
		arr, ok := val.([]any)
		if !ok || len(arr) == 0 {
			return issue(childPath, "harus berupa array tidak kosong.")
		}
		return nil
	case "properties", "definitions", "$defs":
		props, ok := val.(map[string]any)
		if !ok {
			return issue(childPath, "harus berupa objek berisi skema.")
		}
		for name, sub := range props {
			if strings.TrimSpace(name) == "" {
				return issue(childPath, "nama properti tidak boleh kosong.")
			}
			if iss := validateSchemaNode(sub, childPath+"."+name, depth+1); iss != nil {
				return iss
			}
		}
		return nil
	case "required":
		arr, ok := val.([]any)
		if !ok {
			return issue(childPath, "harus berupa array string.")
		}
		seen := map[string]bool{}
		for _, item := range arr {
			s, ok := item.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return issue(childPath, "setiap item harus string tidak kosong.")
			}
			if seen[s] {
				return issue(childPath, "item duplikat: "+s)
			}
			seen[s] = true
		}
		return nil
	case "items":
		switch v := val.(type) {
		case []any:
			for i, sub := range v {
				if iss := validateSchemaNode(sub, childPath+"["+strconv.Itoa(i)+"]", depth+1); iss != nil {
					return iss
				}
			}
			return nil
		default:
			return validateSchemaNode(val, childPath, depth+1)
		}
	case "additionalProperties":
		switch val.(type) {
		case bool, map[string]any:
			return validateSchemaNode(val, childPath, depth+1)
		default:
			return issue(childPath, "harus berupa boolean atau skema objek.")
		}
	case "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum":
		if _, ok := numberValue(val); !ok {
			return issue(childPath, "harus berupa angka.")
		}
		return nil
	case "multipleOf":
		f, ok := numberValue(val)
		if !ok || f <= 0 {
			return issue(childPath, "harus berupa angka lebih besar dari 0.")
		}
		return nil
	case "minLength", "maxLength", "minItems", "maxItems", "minProperties", "maxProperties":
		if _, ok := nonNegativeInt(val); !ok {
			return issue(childPath, "harus berupa bilangan bulat >= 0.")
		}
		return nil
	case "uniqueItems":
		if _, ok := val.(bool); !ok {
			return issue(childPath, "harus berupa boolean.")
		}
		return nil
	case "pattern":
		s, ok := val.(string)
		if !ok {
			return issue(childPath, "harus berupa string regex.")
		}
		if len(s) > 500 {
			return issue(childPath, "regex terlalu panjang (maks 500).")
		}
		if _, err := regexp.Compile(s); err != nil {
			return issue(childPath, "regex tidak valid.")
		}
		return nil
	case "allOf", "anyOf", "oneOf":
		arr, ok := val.([]any)
		if !ok || len(arr) == 0 {
			return issue(childPath, "harus berupa array skema tidak kosong.")
		}
		for i, sub := range arr {
			if iss := validateSchemaNode(sub, childPath+"["+strconv.Itoa(i)+"]", depth+1); iss != nil {
				return iss
			}
		}
		return nil
	case "not":
		return validateSchemaNode(val, childPath, depth+1)
	default:
		return issue(path, "keyword tidak didukung: "+key)
	}
}

func validateTypeKeyword(val any, path string) *schemaIssue {
	switch v := val.(type) {
	case string:
		if !jsonSchemaTypes[v] {
			return issue(path, "tipe tidak dikenal: "+v)
		}
		return nil
	case []any:
		if len(v) == 0 {
			return issue(path, "array tipe tidak boleh kosong.")
		}
		seen := map[string]bool{}
		for _, item := range v {
			s, ok := item.(string)
			if !ok || !jsonSchemaTypes[s] {
				return issue(path, "array tipe harus berisi tipe JSON yang valid.")
			}
			if seen[s] {
				return issue(path, "tipe duplikat: "+s)
			}
			seen[s] = true
		}
		return nil
	default:
		return issue(path, "harus berupa string atau array tipe.")
	}
}

func numberValue(val any) (float64, bool) {
	switch n := val.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64:
		return n, true
	case int:
		return float64(n), true
	default:
		return 0, false
	}
}

func nonNegativeInt(val any) (int64, bool) {
	switch n := val.(type) {
	case json.Number:
		s := n.String()
		if strings.ContainsAny(s, ".eE") {
			return 0, false
		}
		i, err := strconv.ParseInt(s, 10, 64)
		if err != nil || i < 0 {
			return 0, false
		}
		return i, true
	case float64:
		if n < 0 || n != float64(int64(n)) {
			return 0, false
		}
		return int64(n), true
	case int:
		if n < 0 {
			return 0, false
		}
		return int64(n), true
	default:
		return 0, false
	}
}

// schemaTypes mengembalikan daftar tipe dari keyword "type".
func schemaTypes(schema map[string]any) []string {
	switch t := schema["type"].(type) {
	case string:
		return []string{t}
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// schemaExample membangkitkan contoh nilai JSON dari skema (untuk MockOutcome).
func schemaExample(root any) any {
	switch n := root.(type) {
	case bool:
		return map[string]any{}
	case map[string]any:
		if v, ok := n["const"]; ok {
			return v
		}
		if en, ok := n["enum"].([]any); ok && len(en) > 0 {
			return en[0]
		}
		if v, ok := n["default"]; ok {
			return v
		}
		for _, comb := range []string{"allOf"} {
			if arr, ok := n[comb].([]any); ok && len(arr) > 0 {
				merged := map[string]any{}
				allObjects := true
				for _, sub := range arr {
					ex := schemaExample(sub)
					m, ok := ex.(map[string]any)
					if !ok {
						allObjects = false
						break
					}
					for k, v := range m {
						merged[k] = v
					}
				}
				if allObjects {
					return merged
				}
				return schemaExample(arr[0])
			}
		}
		for _, comb := range []string{"anyOf", "oneOf"} {
			if arr, ok := n[comb].([]any); ok && len(arr) > 0 {
				return schemaExample(arr[0])
			}
		}
		typ := "object"
		types := schemaTypes(n)
		if len(types) > 0 {
			typ = types[0]
			for _, t := range types {
				if t != "null" {
					typ = t
					break
				}
			}
		} else if _, hasProps := n["properties"]; !hasProps {
			if _, hasItems := n["items"]; hasItems {
				typ = "array"
			} else if len(types) == 0 {
				if _, hasMin := n["minimum"]; hasMin {
					typ = "number"
				} else if _, hasLen := n["minLength"]; hasLen {
					typ = "string"
				}
			}
		}
		switch typ {
		case "object":
			out := map[string]any{}
			if props, ok := n["properties"].(map[string]any); ok {
				for name, sub := range props {
					out[name] = schemaExample(sub)
				}
			}
			return out
		case "array":
			switch items := n["items"].(type) {
			case map[string]any, bool:
				return []any{schemaExample(items)}
			case []any:
				if len(items) > 0 {
					return []any{schemaExample(items[0])}
				}
			}
			return []any{}
		case "string":
			switch n["format"] {
			case "email":
				return "user@example.com"
			case "date":
				return "2026-01-01"
			case "date-time":
				return "2026-01-01T00:00:00Z"
			case "uri":
				return "https://example.com"
			}
			return ""
		case "number":
			if v, ok := n["minimum"]; ok {
				if f, ok := numberValue(v); ok {
					return f
				}
			}
			return 0
		case "integer":
			if v, ok := n["minimum"]; ok {
				if f, ok := numberValue(v); ok {
					return int64(f)
				}
			}
			return 0
		case "boolean":
			return true
		case "null":
			return nil
		default:
			return map[string]any{}
		}
	default:
		return map[string]any{}
	}
}

// exampleFromSchemaJSON menghasilkan contoh JSON (string) dari definisi skema
// yang sudah tervalidasi. Skema kosong/tak dapat dibaca → "{}".
func exampleFromSchemaJSON(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "{}"
	}
	root, err := decodeJSONValue(raw)
	if err != nil {
		return "{}"
	}
	out, err := json.Marshal(schemaExample(root))
	if err != nil || len(bytes.TrimSpace(out)) == 0 {
		return "{}"
	}
	return string(out)
}
