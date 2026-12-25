package security

import (
	"strings"
	"testing"

	aicontext "myflow/internal/ai/context"
	"myflow/internal/apperr"
	"myflow/internal/idea"
	"myflow/internal/knowledge"
	"myflow/internal/projects"
)

// TestSQLInjectionPayloadsParameterized memastikan payload SQL klasik tidak
// dieksekusi di query pencarian, daftar, maupun penyimpanan entitas — semua
// tetap diperlakukan sebagai data.
func TestSQLInjectionPayloadsParameterized(t *testing.T) {
	env := newSecEnv(t)
	other, err := env.projects.Create(env.ctx, projects.ProjectInput{Name: "Proyek Lain"})
	if err != nil {
		t.Fatalf("create proyek lain: %v", err)
	}

	payloads := []string{
		`' OR 1=1 --`,
		`' OR '1'='1`,
		`"; DROP TABLE projects; --`,
		`'); DELETE FROM requirements; --`,
		`' UNION SELECT id, name, description, status, created_at, updated_at FROM projects --`,
		`%' OR 1=1 --`,
		"_' OR 1=1 --",
		`\" OR 1=1 --`,
	}

	// Simpan requirement dengan judul berisi payload SQL: harus tersimpan
	// literal dan tidak merusak skema.
	for i, p := range payloads {
		req, err := env.idea.CreateRequirement(env.ctx, env.projectID, idea.RequirementInput{
			Title: p, Description: p, Kind: "functional",
		})
		if err != nil {
			t.Fatalf("CreateRequirement(%d) payload %q: %v", i, p, err)
		}
		if req.Title != p {
			t.Fatalf("judul termutasi: %q != %q", req.Title, p)
		}
	}
	// Entitas proyek lain yang tidak boleh bocor.
	secretOther := "RAHASIA_PROYEK_LAIN_5c1b"
	if _, err := env.idea.CreateRequirement(env.ctx, other.Project.ID, idea.RequirementInput{
		Title: secretOther, Description: secretOther, Kind: "functional",
	}); err != nil {
		t.Fatalf("create requirement proyek lain: %v", err)
	}
	if err := env.knowledge.IndexEntity(env.ctx, env.projectID, knowledge.EntityRequirement, "r1", "Otorisasi", "pengguna login"); err != nil {
		t.Fatalf("IndexEntity p1: %v", err)
	}
	if err := env.knowledge.IndexEntity(env.ctx, other.Project.ID, knowledge.EntityRequirement, "r2", secretOther, secretOther); err != nil {
		t.Fatalf("IndexEntity p2: %v", err)
	}

	// Search dengan payload SQL & token FTS berbahaya tidak boleh error dan
	// tidak boleh mengembalikan data proyek lain.
	ftsQueries := append([]string{}, payloads...)
	ftsQueries = append(ftsQueries,
		`NEAR(login pengguna)`, `"tanda kutip belum tutup`, `*`, `-`, `AND OR NOT`, `login OR 1=1`,
		`login) OR (1=1`, `^login`, `col:value`, `()`,
	)
	for _, q := range ftsQueries {
		hits, err := env.knowledge.Search(env.ctx, env.projectID, q, 50)
		if err != nil {
			t.Errorf("Search(%q) error: %v", q, err)
			continue
		}
		for _, h := range hits {
			if strings.Contains(h.Title, secretOther) || strings.Contains(h.Body, secretOther) {
				t.Fatalf("Search(%q) mengembalikan data proyek lain: %+v", q, h)
			}
		}
	}

	// SearchFiles dengan wildcard LIKE harus ter-escape.
	for _, q := range []string{"%", "_", `\`, `' OR 1=1 --`, `%_\\`} {
		entries, err := env.knowledge.SearchFiles(env.ctx, env.projectID, q, 50)
		if err != nil {
			t.Fatalf("SearchFiles(%q): %v", q, err)
		}
		if len(entries) != 0 {
			t.Errorf("SearchFiles(%q) harus kosong (LIKE ter-escape): %+v", q, entries)
		}
	}

	// ProjectsList status: validasi enumerasi, bukan interpolasi SQL.
	if _, err := env.projects.List(env.ctx, `' OR 1=1 --`); err == nil {
		t.Fatal("ProjectsList status asing harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}

	// Compiler dengan projectID payload → tidak ditemukan, bukan error SQL.
	if _, err := env.compiler.Compile(env.ctx, aicontext.CompileRequest{
		ProjectID: `' OR 1=1 --`, TaskType: "general", Instruction: "x",
	}); err == nil {
		t.Fatal("Compile projectID payload harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}

	// Skema tetap utuh: tabel inti masih ada & data masih bisa dibaca.
	for _, table := range []string{"projects", "requirements", "knowledge_index", "knowledge_fts", "audit_logs"} {
		var n int
		if err := env.db.QueryRowContext(env.ctx, `SELECT COUNT(*) FROM `+table).Scan(&n); err != nil {
			t.Fatalf("tabel %s hilang/rusak setelah payload SQL: %v", table, err)
		}
	}
	if list, err := env.projects.List(env.ctx, "all"); err != nil || len(list) != 2 {
		t.Fatalf("projects setelah payload SQL = %d, %v (want 2)", len(list), err)
	}
	if list, err := env.idea.RequirementsList(env.ctx, env.projectID, "", ""); err != nil || len(list) != len(payloads) {
		t.Fatalf("requirements setelah payload SQL = %d, %v (want %d)", len(list), err, len(payloads))
	}
}
