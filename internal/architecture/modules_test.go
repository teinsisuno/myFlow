package architecture

import (
	"fmt"
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func TestModuleCRUD(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")

	core, err := env.svc.CreateModule(env.ctx, projectA, ModuleInput{
		Name: "  Core  ", Description: "Modul inti", Responsibility: "Utilitas bersama",
		DependsOn: []string{"Config", " Config ", "", "Logger"},
	})
	if err != nil {
		t.Fatalf("CreateModule: %v", err)
	}
	if core.Name != "Core" || core.Description != "Modul inti" || core.Responsibility != "Utilitas bersama" {
		t.Errorf("module = %+v", core)
	}
	if len(core.DependsOn) != 2 || core.DependsOn[0] != "Config" || core.DependsOn[1] != "Logger" {
		t.Errorf("dependsOn = %#v, want trim+dedupe", core.DependsOn)
	}
	if core.ID == "" || core.CreatedAt == "" || core.UpdatedAt == "" {
		t.Errorf("metadata = %+v", core)
	}

	if _, err := env.svc.CreateModule(env.ctx, projectA, ModuleInput{Name: "Auth"}); err != nil {
		t.Fatalf("create Auth: %v", err)
	}
	list, err := env.svc.ListModules(env.ctx, projectA)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListModules = %+v, %v", list, err)
	}
	if list[0].Name != "Auth" || list[1].Name != "Core" {
		t.Errorf("urutan = %s, %s; want Auth, Core", list[0].Name, list[1].Name)
	}

	// Nama ganda dalam proyek yang sama ditolak; proyek lain boleh nama sama.
	_, err = env.svc.CreateModule(env.ctx, projectA, ModuleInput{Name: "Auth"})
	ae := requireCode(t, err, apperr.CodeDBConflict)
	if ae.Details["field"] != "name" {
		t.Errorf("field = %v, want name", ae.Details["field"])
	}
	if _, err := env.svc.CreateModule(env.ctx, projectB, ModuleInput{Name: "Auth"}); err != nil {
		t.Fatalf("create Auth di proyek B: %v", err)
	}

	updated, err := env.svc.UpdateModule(env.ctx, projectA, core.ID, ModuleInput{
		Name: "Core Service", Description: "Diperbarui", Responsibility: "Layanan inti",
		DependsOn: []string{"Logger"},
	})
	if err != nil {
		t.Fatalf("UpdateModule: %v", err)
	}
	if updated.Name != "Core Service" || updated.Description != "Diperbarui" || len(updated.DependsOn) != 1 {
		t.Errorf("updated = %+v", updated)
	}

	// Ubah nama menjadi bentrok dengan modul lain.
	_, err = env.svc.UpdateModule(env.ctx, projectA, core.ID, ModuleInput{Name: "Auth"})
	requireCode(t, err, apperr.CodeDBConflict)
	// Ganti nama sendiri (tidak berubah) tetap boleh.
	if got, err := env.svc.UpdateModule(env.ctx, projectA, core.ID, ModuleInput{Name: "Core Service"}); err != nil || got.Name != "Core Service" {
		t.Errorf("update nama sendiri = %+v, %v", got, err)
	}

	// Isolasi proyek.
	_, err = env.svc.UpdateModule(env.ctx, projectB, core.ID, ModuleInput{Name: "Bajak"})
	requireCode(t, err, apperr.CodeDBNotFound)
	err = env.svc.DeleteModule(env.ctx, projectB, core.ID)
	requireCode(t, err, apperr.CodeDBNotFound)

	if err := env.svc.DeleteModule(env.ctx, projectA, core.ID); err != nil {
		t.Fatalf("DeleteModule: %v", err)
	}
	err = env.svc.DeleteModule(env.ctx, projectA, core.ID)
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestModuleValidation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	_, err := env.svc.CreateModule(env.ctx, "tidak-ada", ModuleInput{Name: "X"})
	requireCode(t, err, apperr.CodeDBNotFound)

	cases := []struct {
		name  string
		input ModuleInput
		field string
	}{
		{"nama kosong", ModuleInput{Name: "   "}, "name"},
		{"nama panjang", ModuleInput{Name: strings.Repeat("n", maxModuleNameLen+1)}, "name"},
		{"deskripsi panjang", ModuleInput{Name: "X", Description: strings.Repeat("d", maxModuleTextLen+1)}, "description"},
		{"tanggung jawab panjang", ModuleInput{Name: "X", Responsibility: strings.Repeat("r", maxModuleTextLen+1)}, "responsibility"},
		{"dependsOn terlalu banyak", ModuleInput{Name: "X", DependsOn: tooManyDeps()}, "dependsOn"},
		{"dependsOn terlalu panjang", ModuleInput{Name: "X", DependsOn: []string{strings.Repeat("a", maxDependsOnNameLen+1)}}, "dependsOn"},
	}
	for _, c := range cases {
		_, err := env.svc.CreateModule(env.ctx, projectID, c.input)
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != c.field {
			t.Errorf("%s: field = %v, want %s", c.name, ae.Details["field"], c.field)
		}
	}

	_, err = env.svc.ListModules(env.ctx, "tidak-ada")
	requireCode(t, err, apperr.CodeDBNotFound)
}

func tooManyDeps() []string {
	deps := make([]string, maxDependsOn+1)
	for i := range deps {
		deps[i] = fmt.Sprintf("dep-%d", i)
	}
	return deps
}
