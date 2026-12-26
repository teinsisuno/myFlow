package architecture

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"
)

var documentKeyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

func isValidDocumentTab(tab string) bool {
	switch tab {
	case DocTabDecisions, DocTabStructure, DocTabDBDiagram:
		return true
	}
	return false
}

func decodeDocumentJSON(raw json.RawMessage, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errInvalidField("content", "Konten dokumen harus berupa objek JSON.")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errInvalidField("content", "Konten dokumen tidak valid: "+err.Error())
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errInvalidField("content", "Konten dokumen memuat data tambahan.")
	}
	return nil
}

func normalizeStringList(values []string, dropEmpty bool) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, raw := range values {
		v := strings.TrimSpace(raw)
		if v == "" {
			if dropEmpty {
				continue
			}
		}
		if seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func validateDocumentKey(field, key string) error {
	if key == "" {
		return errInvalidField(field, "Key tidak boleh kosong.")
	}
	if !documentKeyPattern.MatchString(key) {
		return errInvalidField(field, "Key harus slug huruf kecil/angka/tanda hubung (maks 64 karakter).")
	}
	return nil
}

func normalizeRelativePath(field, raw string) (string, error) {
	p := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	p = strings.TrimSuffix(p, "/")
	if p == "" {
		return "", errInvalidField(field, "Path tidak boleh kosong.")
	}
	if strings.HasPrefix(p, "/") || strings.Contains(p, ":") {
		return "", errInvalidField(field, "Path harus relatif.")
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", errInvalidField(field, "Path tidak boleh memuat segmen kosong, '.', atau '..'.")
		}
	}
	return p, nil
}

func normalizeDecisionsDoc(doc *DecisionsDoc) error {
	if doc.Decisions == nil {
		doc.Decisions = []DecisionDocItem{}
	}
	seenKeys := map[string]bool{}
	for i := range doc.Decisions {
		it := &doc.Decisions[i]
		it.Key = strings.TrimSpace(it.Key)
		it.Code = strings.TrimSpace(it.Code)
		it.Title = strings.TrimSpace(it.Title)
		it.Description = strings.TrimSpace(it.Description)
		it.Rationale = strings.TrimSpace(it.Rationale)
		it.Alternatives = normalizeStringList(it.Alternatives, true)
		if err := validateDocumentKey("decisions.key", it.Key); err != nil {
			return err
		}
		if seenKeys[it.Key] {
			return errInvalidField("decisions.key", "Key keputusan duplikat: "+it.Key)
		}
		seenKeys[it.Key] = true
		if it.Title == "" {
			return errInvalidField("decisions.title", "Judul keputusan wajib diisi.")
		}
	}
	return nil
}

func normalizeStructureDoc(doc *StructureDoc) error {
	doc.Summary = strings.TrimSpace(doc.Summary)
	if doc.Entries == nil {
		doc.Entries = []FolderEntry{}
	}
	if doc.Modules == nil {
		doc.Modules = []StructureModule{}
	}
	seenPaths := map[string]bool{}
	for i := range doc.Entries {
		e := &doc.Entries[i]
		p, err := normalizeRelativePath("entries.path", e.Path)
		if err != nil {
			return err
		}
		e.Path = p
		if seenPaths[e.Path] {
			return errInvalidField("entries.path", "Path duplikat: "+e.Path)
		}
		seenPaths[e.Path] = true
		e.Type = strings.ToLower(strings.TrimSpace(e.Type))
		if e.Type != "folder" && e.Type != "file" {
			return errInvalidField("entries.type", "Tipe entri harus folder atau file.")
		}
		e.Description = strings.TrimSpace(e.Description)
	}

	seenKeys := map[string]bool{}
	seenNames := map[string]bool{}
	for i := range doc.Modules {
		m := &doc.Modules[i]
		m.Key = strings.TrimSpace(m.Key)
		m.Name = strings.TrimSpace(m.Name)
		m.Folder = strings.TrimSpace(strings.ReplaceAll(m.Folder, "\\", "/"))
		m.Folder = strings.TrimSuffix(m.Folder, "/")
		m.Responsibility = strings.TrimSpace(m.Responsibility)
		m.Description = strings.TrimSpace(m.Description)
		m.DependsOn = normalizeStringList(m.DependsOn, true)
		if err := validateDocumentKey("modules.key", m.Key); err != nil {
			return err
		}
		if seenKeys[m.Key] {
			return errInvalidField("modules.key", "Key modul duplikat: "+m.Key)
		}
		seenKeys[m.Key] = true
		if m.Name == "" {
			return errInvalidField("modules.name", "Nama modul wajib diisi.")
		}
		lowerName := strings.ToLower(m.Name)
		if seenNames[lowerName] {
			return errInvalidField("modules.name", "Nama modul duplikat: "+m.Name)
		}
		seenNames[lowerName] = true
		if m.Folder != "" {
			if _, err := normalizeRelativePath("modules.folder", m.Folder); err != nil {
				return err
			}
		}
	}

	namesByLower := make(map[string]string, len(doc.Modules))
	namesByKeyLower := make(map[string]string, len(doc.Modules))
	for _, m := range doc.Modules {
		namesByLower[strings.ToLower(m.Name)] = m.Name
		namesByKeyLower[strings.ToLower(m.Key)] = m.Name
	}
	for i := range doc.Modules {
		m := &doc.Modules[i]
		if len(m.DependsOn) == 0 {
			continue
		}
		canonical := make([]string, 0, len(m.DependsOn))
		seen := make(map[string]bool, len(m.DependsOn))
		for _, dep := range m.DependsOn {
			lower := strings.ToLower(dep)
			actual, ok := namesByLower[lower]
			if !ok {
				actual, ok = namesByKeyLower[lower]
			}
			if !ok {
				return errInvalidField("modules.dependsOn", "Modul dependensi tidak ditemukan: "+dep)
			}
			if actual == m.Name {
				return errInvalidField("modules.dependsOn", "Modul tidak boleh bergantung pada dirinya sendiri: "+m.Name)
			}
			if seen[actual] {
				continue
			}
			seen[actual] = true
			canonical = append(canonical, actual)
		}
		m.DependsOn = canonical
	}
	return nil
}

func normalizeDBDiagramDoc(doc *DBDiagramDoc) error {
	doc.Title = strings.TrimSpace(doc.Title)
	doc.Source = strings.TrimSpace(doc.Source)
	doc.Notes = strings.TrimSpace(doc.Notes)
	if doc.Title == "" {
		return errInvalidField("title", "Judul diagram wajib diisi.")
	}
	if doc.Source != "" && !strings.HasPrefix(doc.Source, "erDiagram") {
		return errInvalidField("source", "Sumber diagram harus Mermaid erDiagram.")
	}
	return nil
}

// normalizeDocumentContent memvalidasi bentuk konten dan mengembalikan JSON
// kanonik (urutan field tetap, array tidak null, string ter-trim).
func normalizeDocumentContent(tab string, raw json.RawMessage) ([]byte, error) {
	switch tab {
	case DocTabDecisions:
		var doc DecisionsDoc
		if err := decodeDocumentJSON(raw, &doc); err != nil {
			return nil, err
		}
		if err := normalizeDecisionsDoc(&doc); err != nil {
			return nil, err
		}
		return json.Marshal(doc)
	case DocTabStructure:
		var doc StructureDoc
		if err := decodeDocumentJSON(raw, &doc); err != nil {
			return nil, err
		}
		if err := normalizeStructureDoc(&doc); err != nil {
			return nil, err
		}
		return json.Marshal(doc)
	case DocTabDBDiagram:
		var doc DBDiagramDoc
		if err := decodeDocumentJSON(raw, &doc); err != nil {
			return nil, err
		}
		if err := normalizeDBDiagramDoc(&doc); err != nil {
			return nil, err
		}
		return json.Marshal(doc)
	default:
		return nil, errInvalidField("tab", "Tab dokumen tidak valid.")
	}
}

// validateDocumentNotEmpty memastikan dokumen memenuhi syarat minimal saat
// difinalkan (Setuju). Dipanggil dengan konten kanonik hasil normalize.
func validateDocumentNotEmpty(tab string, canonical []byte) error {
	switch tab {
	case DocTabDecisions:
		var doc DecisionsDoc
		if err := json.Unmarshal(canonical, &doc); err != nil {
			return errInvalidField("content", "Konten dokumen tidak valid.")
		}
		if len(doc.Decisions) == 0 {
			return errInvalidField("decisions", "Dokumen keputusan belum berisi keputusan.")
		}
		return nil
	case DocTabStructure:
		var doc StructureDoc
		if err := json.Unmarshal(canonical, &doc); err != nil {
			return errInvalidField("content", "Konten dokumen tidak valid.")
		}
		if len(doc.Entries) == 0 {
			return errInvalidField("entries", "Struktur folder belum berisi entri.")
		}
		if len(doc.Modules) == 0 {
			return errInvalidField("modules", "Struktur belum berisi modul.")
		}
		return nil
	case DocTabDBDiagram:
		var doc DBDiagramDoc
		if err := json.Unmarshal(canonical, &doc); err != nil {
			return errInvalidField("content", "Konten dokumen tidak valid.")
		}
		if doc.Title == "" || doc.Source == "" {
			return errInvalidField("source", "Diagram DB belum berisi judul dan source erDiagram.")
		}
		return nil
	default:
		return errInvalidField("tab", "Tab dokumen tidak valid.")
	}
}
