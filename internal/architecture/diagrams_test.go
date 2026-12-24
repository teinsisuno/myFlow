package architecture

import (
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func TestDiagramCRUD(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")

	d1, err := env.svc.CreateDiagram(env.ctx, projectA, DiagramInput{
		Title: "  Alur login  ", Source: "graph TD\n  A-->B",
	})
	if err != nil {
		t.Fatalf("CreateDiagram: %v", err)
	}
	if d1.Title != "Alur login" || d1.Kind != "mermaid" || d1.Source != "graph TD\n  A-->B" {
		t.Errorf("diagram default = %+v", d1)
	}
	d2, err := env.svc.CreateDiagram(env.ctx, projectA, DiagramInput{
		Title: "Skema data", Kind: "json", Source: `{"nodes":[]}`,
	})
	if err != nil || d2.Kind != "json" {
		t.Fatalf("CreateDiagram json = %+v, %v", d2, err)
	}

	list, err := env.svc.ListDiagrams(env.ctx, projectA)
	if err != nil || len(list) != 2 || list[0].ID != d1.ID || list[1].ID != d2.ID {
		t.Fatalf("ListDiagrams = %+v, %v", list, err)
	}

	updated, err := env.svc.UpdateDiagram(env.ctx, projectA, d1.ID, DiagramInput{
		Title: "Alur login v2", Kind: "mermaid", Source: "graph TD\n  A-->C",
	})
	if err != nil || updated.Title != "Alur login v2" || updated.Source != "graph TD\n  A-->C" {
		t.Fatalf("UpdateDiagram = %+v, %v", updated, err)
	}

	// Isolasi proyek.
	_, err = env.svc.UpdateDiagram(env.ctx, projectB, d1.ID, DiagramInput{Title: "Bajak", Source: "x"})
	requireCode(t, err, apperr.CodeDBNotFound)
	err = env.svc.DeleteDiagram(env.ctx, projectB, d1.ID)
	requireCode(t, err, apperr.CodeDBNotFound)
	other, err := env.svc.ListDiagrams(env.ctx, projectB)
	if err != nil || len(other) != 0 {
		t.Errorf("ListDiagrams proyek B = %+v, %v", other, err)
	}

	if err := env.svc.DeleteDiagram(env.ctx, projectA, d1.ID); err != nil {
		t.Fatalf("DeleteDiagram: %v", err)
	}
	err = env.svc.DeleteDiagram(env.ctx, projectA, d1.ID)
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestDiagramValidation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	_, err := env.svc.CreateDiagram(env.ctx, "tidak-ada", DiagramInput{Title: "X", Source: "graph TD"})
	requireCode(t, err, apperr.CodeDBNotFound)

	cases := []struct {
		name  string
		input DiagramInput
		field string
	}{
		{"judul kosong", DiagramInput{Title: "  ", Source: "graph TD"}, "title"},
		{"judul panjang", DiagramInput{Title: strings.Repeat("t", maxDiagramTitleLen+1), Source: "graph TD"}, "title"},
		{"kind asing", DiagramInput{Title: "X", Kind: "svg", Source: "graph TD"}, "kind"},
		{"sumber kosong", DiagramInput{Title: "X", Source: "   "}, "source"},
		{"sumber panjang", DiagramInput{Title: "X", Source: strings.Repeat("s", maxDiagramSourceLen+1)}, "source"},
	}
	for _, c := range cases {
		_, err := env.svc.CreateDiagram(env.ctx, projectID, c.input)
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != c.field {
			t.Errorf("%s: field = %v, want %s", c.name, ae.Details["field"], c.field)
		}
	}
	if n := env.countRows(t, "architecture_diagrams", "project_id = ?", projectID); n != 0 {
		t.Errorf("baris tertulis saat validasi gagal = %d", n)
	}

	created, err := env.svc.CreateDiagram(env.ctx, projectID, DiagramInput{Title: "Valid", Source: "graph TD"})
	if err != nil {
		t.Fatalf("create valid: %v", err)
	}
	_, err = env.svc.UpdateDiagram(env.ctx, projectID, created.ID, DiagramInput{Title: "Valid", Kind: "svg", Source: "x"})
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "kind" {
		t.Errorf("update kind field = %v", ae.Details["field"])
	}
}
