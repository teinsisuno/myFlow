package validator

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"myflow/internal/db/dbtest"
)

func ideaJSON(pointer map[string]any) string {
	doc := map[string]any{
		"whatToBuild": "Aplikasi", "problem": "p", "solution": "s", "expectedOutcome": "e",
		"description": "d", "targetUsers": "u", "businessObjectives": "b", "scope": "sc",
		"outOfScope": "os", "constraints": "c", "assumptions": "a", "risks": "r",
		"pointers": []any{pointer},
	}
	raw, _ := json.Marshal(doc)
	return string(raw)
}

func TestConvertPointersValidation(t *testing.T) {
	ctx := context.Background()
	d := dbtest.OpenTemp(t)
	pid := seedProject(t, d)
	now := "2026-12-26T00:00:00Z"
	execExec(t, d, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at)
		VALUES ('f1', ?, 'src/main.ts', 'h', 10, 'TypeScript', ?)`, pid, now)
	extra := ExtraChecks{DB: d, ProjectID: pid}

	// Valid: file ada di file_index dan baris masuk akal.
	res, err := Validate(ctx, "convert_idea", ideaJSON(map[string]any{
		"path": "src/main.ts", "lineStart": 1, "lineEnd": 3, "symbol": "main", "note": "entry",
	}), extra)
	if err != nil {
		t.Fatalf("Validate valid: %v", err)
	}
	if !res.Valid {
		t.Fatalf("pointer valid harus lolos: %v", res.Errors)
	}

	// Nama file sah dengan spasi, kurung, kurung siku, dan unicode juga lolos.
	special := []string{
		"app/(auth)/login/page.tsx", "docs/User Guide.md", "src/Café.ts", "pages/[id].tsx",
	}
	for i, rel := range special {
		execExec(t, d, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at)
			VALUES (?, ?, ?, 'h', 10, 'TypeScript', ?)`, fmt.Sprintf("fs%d", i), pid, rel, now)
		res, err := Validate(ctx, "convert_idea", ideaJSON(map[string]any{"path": rel, "lineStart": 1}), extra)
		if err != nil {
			t.Fatalf("Validate %s: %v", rel, err)
		}
		if !res.Valid {
			t.Errorf("pointer path sah %q harus lolos: %v", rel, res.Errors)
		}
	}

	cases := map[string]map[string]any{
		"traversal": {"path": "../secret.txt"},
		"absolut":   {"path": "/etc/passwd"},
		"tidak ada": {"path": "src/tidak-ada.ts"},
		"rentang":   {"path": "src/main.ts", "lineStart": 9, "lineEnd": 2},
	}
	for name, pointer := range cases {
		res, err := Validate(ctx, "convert_idea", ideaJSON(pointer), extra)
		if err != nil {
			t.Fatalf("Validate %s: %v", name, err)
		}
		if res.Valid {
			t.Errorf("pointer %s harus ditolak", name)
		}
	}

	// Batas total pointer 300 di luar batas per-array schema.
	var ptrs []any
	for i := 0; i < 301; i++ {
		ptrs = append(ptrs, map[string]any{"path": "src/main.ts", "note": fmt.Sprintf("n%d", i)})
	}
	issues, err := runExtraChecks(ctx, "convert_design", map[string]any{
		"tokens": []any{}, "components": []any{}, "pointers": ptrs,
	}, ExtraChecks{})
	if err != nil {
		t.Fatalf("runExtraChecks: %v", err)
	}
	if len(issues) == 0 || !strings.Contains(strings.Join(issues, "\n"), "300") {
		t.Fatalf("301 pointer harus ditolak, issues=%v", issues)
	}
}
