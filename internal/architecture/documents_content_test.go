package architecture

import (
	"encoding/json"
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func TestNormalizeDocumentContentDecisions(t *testing.T) {
	raw := json.RawMessage(`{
		"decisions": [
			{
				"key": "  sqlite  ",
				"code": " ADR-001 ",
				"title": "  Pakai SQLite ",
				"description": " Database lokal ",
				"rationale": " Ringan ",
				"alternatives": [" PostgreSQL ", "", "MySQL"]
			}
		]
	}`)
	got, err := normalizeDocumentContent(DocTabDecisions, raw)
	if err != nil {
		t.Fatalf("normalize decisions: %v", err)
	}
	want := `{"decisions":[{"key":"sqlite","code":"ADR-001","title":"Pakai SQLite","description":"Database lokal","rationale":"Ringan","alternatives":["PostgreSQL","MySQL"]}]}`
	if string(got) != want {
		t.Errorf("canonical = %s\nwant = %s", got, want)
	}
	if err := validateDocumentNotEmpty(DocTabDecisions, got); err != nil {
		t.Errorf("validate not empty: %v", err)
	}

	empty, err := normalizeDocumentContent(DocTabDecisions, json.RawMessage(`{"decisions":[]}`))
	if err != nil {
		t.Fatalf("normalize empty: %v", err)
	}
	if err := validateDocumentNotEmpty(DocTabDecisions, empty); err == nil {
		t.Fatal("decisions kosong harus ditolak saat approve")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
}

func TestNormalizeDocumentContentDecisionsValidation(t *testing.T) {
	cases := map[string]string{
		"key duplikat": `{"decisions":[
			{"key":"sqlite","title":"A","description":"","rationale":"","alternatives":[]},
			{"key":"sqlite","title":"B","description":"","rationale":"","alternatives":[]}
		]}`,
		"key invalid":  `{"decisions":[{"key":"Invalid_Key","title":"A","description":"","rationale":"","alternatives":[]}]}`,
		"key kosong":   `{"decisions":[{"key":"","title":"A","description":"","rationale":"","alternatives":[]}]}`,
		"field asing":  `{"decisions":[],"extra":1}`,
		"bukan objek":  `[{"decisions":[]}]`,
		"title kosong": `{"decisions":[{"key":"sqlite","title":" ","description":"","rationale":"","alternatives":[]}]}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := normalizeDocumentContent(DocTabDecisions, json.RawMessage(raw))
			if err == nil {
				t.Fatalf("harus invalid: %s", raw)
			}
			requireCode(t, err, apperr.CodeValInvalid)
		})
	}
}

func TestNormalizeDocumentContentStructure(t *testing.T) {
	valid := `{
		"summary": " Struktur ",
		"entries": [
			{"path": " internal/auth ", "type": "folder", "description": " Auth "},
			{"path": "internal/auth/login.go", "type": "file", "description": " Login "}
		],
		"modules": [
			{"key": "auth", "name": "Auth", "folder": "internal/auth", "responsibility": "Login", "description": "", "dependsOn": []},
			{"key": "user", "name": "User", "folder": "internal/user", "responsibility": "Profil", "description": "", "dependsOn": ["Auth"]}
		]
	}`
	got, err := normalizeDocumentContent(DocTabStructure, json.RawMessage(valid))
	if err != nil {
		t.Fatalf("normalize structure: %v", err)
	}
	if err := validateDocumentNotEmpty(DocTabStructure, got); err != nil {
		t.Fatalf("validate not empty: %v", err)
	}

	bad := map[string]string{
		"path absolut":       `{"summary":"","entries":[{"path":"/abs","type":"folder","description":""}],"modules":[{"key":"a","name":"A","folder":"","responsibility":"","description":"","dependsOn":[]}]}`,
		"path dotdot":        `{"summary":"","entries":[{"path":"../x","type":"folder","description":""}],"modules":[{"key":"a","name":"A","folder":"","responsibility":"","description":"","dependsOn":[]}]}`,
		"path dotdot tengah": `{"summary":"","entries":[{"path":"a/../b","type":"folder","description":""}],"modules":[{"key":"a","name":"A","folder":"","responsibility":"","description":"","dependsOn":[]}]}`,
		"path duplikat":      `{"summary":"","entries":[{"path":"a","type":"folder","description":""},{"path":" a ","type":"folder","description":""}],"modules":[{"key":"a","name":"A","folder":"","responsibility":"","description":"","dependsOn":[]}]}`,
		"type invalid":       `{"summary":"","entries":[{"path":"a","type":"symlink","description":""}],"modules":[{"key":"a","name":"A","folder":"","responsibility":"","description":"","dependsOn":[]}]}`,
		"key modul dup":      `{"summary":"","entries":[{"path":"a","type":"folder","description":""}],"modules":[{"key":"a","name":"A","folder":"","responsibility":"","description":"","dependsOn":[]},{"key":"a","name":"B","folder":"","responsibility":"","description":"","dependsOn":[]}]}`,
		"nama modul kosong":  `{"summary":"","entries":[{"path":"a","type":"folder","description":""}],"modules":[{"key":"a","name":" ","folder":"","responsibility":"","description":"","dependsOn":[]}]}`,
		"nama modul dup ci":  `{"summary":"","entries":[{"path":"a","type":"folder","description":""}],"modules":[{"key":"a","name":"Auth","folder":"","responsibility":"","description":"","dependsOn":[]},{"key":"b","name":"auth","folder":"","responsibility":"","description":"","dependsOn":[]}]}`,
		"depends tidak ada":  `{"summary":"","entries":[{"path":"a","type":"folder","description":""}],"modules":[{"key":"a","name":"A","folder":"","responsibility":"","description":"","dependsOn":["Hilang"]}]}`,
		"depends diri":       `{"summary":"","entries":[{"path":"a","type":"folder","description":""}],"modules":[{"key":"a","name":"A","folder":"","responsibility":"","description":"","dependsOn":["A"]}]}`,
		"field asing":        `{"summary":"","entries":[],"modules":[],"extra":1}`,
	}
	for name, raw := range bad {
		t.Run(name, func(t *testing.T) {
			_, err := normalizeDocumentContent(DocTabStructure, json.RawMessage(raw))
			if err == nil {
				t.Fatalf("harus invalid: %s", raw)
			}
			requireCode(t, err, apperr.CodeValInvalid)
		})
	}

	// Approve butuh minimal 1 entri folder dan 1 modul.
	noEntries := `{"summary":"","entries":[],"modules":[{"key":"a","name":"A","folder":"","responsibility":"","description":"","dependsOn":[]}]}`
	got, err = normalizeDocumentContent(DocTabStructure, json.RawMessage(noEntries))
	if err != nil {
		t.Fatalf("normalize tanpa entries: %v", err)
	}
	if err := validateDocumentNotEmpty(DocTabStructure, got); err == nil {
		t.Fatal("structure tanpa entries harus ditolak saat approve")
	}
	noModules := `{"summary":"","entries":[{"path":"a","type":"folder","description":""}],"modules":[]}`
	got, err = normalizeDocumentContent(DocTabStructure, json.RawMessage(noModules))
	if err != nil {
		t.Fatalf("normalize tanpa modules: %v", err)
	}
	if err := validateDocumentNotEmpty(DocTabStructure, got); err == nil {
		t.Fatal("structure tanpa modules harus ditolak saat approve")
	}
}

func TestNormalizeDocumentContentDBDiagram(t *testing.T) {
	valid := `{"title":" ERD ","source":" erDiagram\n  USER ||--o{ ORDER : places","notes":" Catatan "}`
	got, err := normalizeDocumentContent(DocTabDBDiagram, json.RawMessage(valid))
	if err != nil {
		t.Fatalf("normalize db_diagram: %v", err)
	}
	var doc DBDiagramDoc
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("unmarshal canonical: %v", err)
	}
	if doc.Title != "ERD" || !strings.HasPrefix(doc.Source, "erDiagram") || doc.Notes != "Catatan" {
		t.Errorf("doc = %+v", doc)
	}
	if err := validateDocumentNotEmpty(DocTabDBDiagram, got); err != nil {
		t.Fatalf("validate not empty: %v", err)
	}

	bad := map[string]string{
		"source bukan erDiagram": `{"title":"ERD","source":"flowchart TD\n A-->B","notes":""}`,
		"title kosong":           `{"title":" ","source":"erDiagram","notes":""}`,
		"field asing":            `{"title":"ERD","source":"erDiagram","notes":"","extra":1}`,
	}
	for name, raw := range bad {
		t.Run(name, func(t *testing.T) {
			_, err := normalizeDocumentContent(DocTabDBDiagram, json.RawMessage(raw))
			if err == nil {
				t.Fatalf("harus invalid: %s", raw)
			}
			requireCode(t, err, apperr.CodeValInvalid)
		})
	}

	empty := `{"title":"Diagram Database","source":"","notes":""}`
	got, err = normalizeDocumentContent(DocTabDBDiagram, json.RawMessage(empty))
	if err != nil {
		t.Fatalf("draft db_diagram kosong harus valid secara bentuk: %v", err)
	}
	if err := validateDocumentNotEmpty(DocTabDBDiagram, got); err == nil {
		t.Fatal("db_diagram kosong harus ditolak saat approve")
	}
}

func TestNormalizeDocumentContentRejectsUnknownTab(t *testing.T) {
	_, err := normalizeDocumentContent("bogus", json.RawMessage(`{}`))
	requireCode(t, err, apperr.CodeValInvalid)
}

func TestNormalizeStructureDependsOnCaseInsensitive(t *testing.T) {
	raw := `{"summary":"","entries":[{"path":"internal","type":"folder","description":""}],"modules":[
		{"key":"core","name":"Core","folder":"internal/core","responsibility":"Inti","description":"","dependsOn":[]},
		{"key":"auth","name":"Auth","folder":"internal/auth","responsibility":"Auth","description":"","dependsOn":["core"]}
	]}`
	got, err := normalizeDocumentContent(DocTabStructure, json.RawMessage(raw))
	if err != nil {
		t.Fatalf("dependensi beda case harus diterima: %v", err)
	}
	var doc StructureDoc
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(doc.Modules) != 2 || len(doc.Modules[1].DependsOn) != 1 || doc.Modules[1].DependsOn[0] != "Core" {
		t.Errorf("dependsOn harus dikanonikkan ke nama modul: %+v", doc.Modules)
	}

	self := `{"summary":"","entries":[{"path":"a","type":"folder","description":""}],"modules":[
		{"key":"auth","name":"Auth","folder":"","responsibility":"","description":"","dependsOn":["auth"]}
	]}`
	if _, err := normalizeDocumentContent(DocTabStructure, json.RawMessage(self)); err == nil {
		t.Fatal("dependensi diri sendiri beda case harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
}

func TestNormalizeStructureDependsOnModuleKey(t *testing.T) {
	raw := `{"summary":"","entries":[{"path":"internal/app","type":"folder","description":""}],"modules":[
		{"key":"app-domain","name":"App Domain","folder":"internal/app","responsibility":"Domain","description":"","dependsOn":[]},
		{"key":"app-http","name":"App HTTP","folder":"internal/http","responsibility":"HTTP","description":"","dependsOn":["app-domain"]}
	]}`
	got, err := normalizeDocumentContent(DocTabStructure, json.RawMessage(raw))
	if err != nil {
		t.Fatalf("dependsOn memakai key modul harus diterima: %v", err)
	}
	var doc StructureDoc
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(doc.Modules) != 2 || len(doc.Modules[1].DependsOn) != 1 || doc.Modules[1].DependsOn[0] != "App Domain" {
		t.Errorf("dependsOn key harus dikanonikkan ke nama modul: %+v", doc.Modules)
	}
}
