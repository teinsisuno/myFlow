// Package schemas memuat kontrak JSON Schema 2020-12 untuk seluruh output AI
// terstruktur MyFlow (SSOT kontrak AI, PRD §5). File *.schema.json di-embed ke
// binary dan juga dipakai scripts/gen-contracts.mjs untuk menghasilkan tipe TS.
package schemas

import (
	"embed"
	"io/fs"
	"sort"
	"strings"

	"myflow/internal/apperr"
)

//go:embed *.schema.json
var files embed.FS

// Names mengembalikan nama schema tanpa ekstensi, terurut menaik.
func Names() []string {
	entries, err := fs.ReadDir(files, ".")
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".schema.json") {
			continue
		}
		names = append(names, strings.TrimSuffix(e.Name(), ".schema.json"))
	}
	sort.Strings(names)
	return names
}

// Get mengembalikan isi JSON Schema untuk nama tertentu (dengan atau tanpa
// akhiran .schema.json). Nama di luar daftar kontrak ditolak.
func Get(name string) ([]byte, error) {
	base := strings.TrimSuffix(strings.TrimSpace(name), ".schema.json")
	if base == "" || strings.ContainsAny(base, "/\\.") {
		return nil, apperr.Newf(apperr.CodeValInvalid, "Schema AI tidak dikenal: %s", name).
			WithDetail("schema", name)
	}
	exists := false
	for _, n := range Names() {
		if n == base {
			exists = true
			break
		}
	}
	if !exists {
		return nil, apperr.Newf(apperr.CodeValInvalid, "Schema AI tidak dikenal: %s", name).
			WithDetail("schema", name)
	}
	raw, err := files.ReadFile(base + ".schema.json")
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeValInvalid, "Schema AI tidak dapat dibaca", err).
			WithDetail("schema", name)
	}
	return raw, nil
}
