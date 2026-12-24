package design

import (
	"errors"
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func validComponentInput() ComponentInput {
	return ComponentInput{
		Name:            "Primary Button",
		Category:        "button",
		Variant:         "primary",
		Description:     "Tombol aksi utama",
		HTMLTemplate:    `<button type="button" class="my-btn">Simpan</button>`,
		CSS:             `.my-btn{color:#fff}`,
		TailwindClasses: "px-4 py-2",
		Spec: ComponentSpec{
			Dimensions:    "min-height 36px",
			States:        []string{"default", "hover", "focus"},
			Events:        []string{"click"},
			Accessibility: "Label teks jelas",
		},
		Note: "Versi awal",
	}
}

func TestComponentCreateKeySequenceAndVersion1(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")

	rec := &recordingIndexer{}
	env.svc.SetIndexer(rec)

	in := validComponentInput()
	in.Name = "  Primary Button  "
	in.Spec.States = []string{" default ", "hover", "hover", ""}
	comp, err := env.svc.CreateComponent(env.ctx, projectA, in)
	if err != nil {
		t.Fatalf("CreateComponent: %v", err)
	}
	if comp.ComponentKey != "ds-button-primary-001" {
		t.Errorf("ComponentKey = %q, want ds-button-primary-001", comp.ComponentKey)
	}
	if comp.Version != 1 || comp.Name != "Primary Button" || comp.Category != "button" {
		t.Errorf("component = %+v", comp)
	}
	if len(comp.Spec.States) != 2 || comp.Spec.States[0] != "default" || comp.Spec.States[1] != "hover" {
		t.Errorf("spec.states = %#v, want trim+dedupe", comp.Spec.States)
	}
	if comp.Spec.Events == nil || comp.CreatedAt == "" || comp.UpdatedAt == "" || comp.ID == "" {
		t.Errorf("metadata/spec = %+v", comp)
	}
	if len(rec.calls) != 1 || rec.calls[0] != projectA+"|design_component|"+comp.ID {
		t.Errorf("hook = %v", rec.calls)
	}
	if env.auditCount(t, "design.component.create") != 1 {
		t.Errorf("audit create = %d, want 1", env.auditCount(t, "design.component.create"))
	}
	pid, details := env.lastAuditDetails(t, "design.component.create")
	if pid != projectA || details["componentKey"] != "ds-button-primary-001" {
		t.Errorf("audit create = pid %q details %v", pid, details)
	}
	versions, err := env.svc.ListComponentVersions(env.ctx, projectA, comp.ID)
	if err != nil || len(versions) != 1 {
		t.Fatalf("versions = %+v, %v", versions, err)
	}
	if versions[0].Version != 1 || versions[0].Note != "Versi awal" || versions[0].Author != "user" {
		t.Errorf("version 1 = %+v", versions[0])
	}
	if versions[0].Snapshot.HTMLTemplate != in.HTMLTemplate || versions[0].Snapshot.ComponentKey != "ds-button-primary-001" {
		t.Errorf("snapshot v1 = %+v", versions[0].Snapshot)
	}

	// Nomor urut per kategori+variant.
	second, err := env.svc.CreateComponent(env.ctx, projectA, ComponentInput{
		Name: "Primary Button Lain", Category: "button", Variant: "primary", HTMLTemplate: "<button>B</button>",
	})
	if err != nil || second.ComponentKey != "ds-button-primary-002" {
		t.Fatalf("second = %+v, %v", second, err)
	}
	// Tanpa variant → slug dari nama.
	third, err := env.svc.CreateComponent(env.ctx, projectA, ComponentInput{
		Name: "Tombol Simpan", Category: "button", HTMLTemplate: "<button>C</button>",
	})
	if err != nil || third.ComponentKey != "ds-button-tombol-simpan-001" {
		t.Fatalf("third = %+v, %v", third, err)
	}
	card, err := env.svc.CreateComponent(env.ctx, projectA, ComponentInput{
		Name: "Kartu Info", Category: "card", HTMLTemplate: "<div>kartu</div>",
	})
	if err != nil || card.ComponentKey != "ds-card-kartu-info-001" {
		t.Fatalf("card = %+v, %v", card, err)
	}
	// Proyek lain mulai dari 001 lagi.
	other, err := env.svc.CreateComponent(env.ctx, projectB, validComponentInput())
	if err != nil || other.ComponentKey != "ds-button-primary-001" {
		t.Fatalf("project B = %+v, %v", other, err)
	}

	list, err := env.svc.ListComponents(env.ctx, projectA)
	if err != nil || len(list) != 4 {
		t.Fatalf("ListComponents = %d, %v", len(list), err)
	}
	if list[0].Category != "button" || list[len(list)-1].Category != "card" {
		t.Errorf("urutan kategori = %s … %s", list[0].Category, list[len(list)-1].Category)
	}
}

func TestComponentValidation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	_, err := env.svc.CreateComponent(env.ctx, "tidak-ada", validComponentInput())
	requireCode(t, err, apperr.CodeDBNotFound)

	cases := []struct {
		name   string
		mutate func(*ComponentInput)
		field  string
	}{
		{"kategori asing", func(in *ComponentInput) { in.Category = "widget" }, "category"},
		{"nama kosong", func(in *ComponentInput) { in.Name = "   " }, "name"},
		{"nama panjang", func(in *ComponentInput) { in.Name = strings.Repeat("n", maxComponentNameLen+1) }, "name"},
		{"deskripsi panjang", func(in *ComponentInput) { in.Description = strings.Repeat("d", maxComponentDescLen+1) }, "description"},
		{"html kosong", func(in *ComponentInput) { in.HTMLTemplate = "  " }, "htmlTemplate"},
		{"html panjang", func(in *ComponentInput) { in.HTMLTemplate = strings.Repeat("h", maxTemplateLen+1) }, "htmlTemplate"},
		{"css panjang", func(in *ComponentInput) { in.CSS = strings.Repeat("c", maxCSSTextLen+1) }, "css"},
		{"tailwind panjang", func(in *ComponentInput) { in.TailwindClasses = strings.Repeat("t", maxTailwindLen+1) }, "tailwindClasses"},
		{"catatan panjang", func(in *ComponentInput) { in.Note = strings.Repeat("x", maxVersionNoteLen+1) }, "note"},
		{"dimensi panjang", func(in *ComponentInput) { in.Spec.Dimensions = strings.Repeat("s", maxSpecDimensionLen+1) }, "spec.dimensions"},
		{"aksesibilitas panjang", func(in *ComponentInput) { in.Spec.Accessibility = strings.Repeat("a", maxSpecAccessLen+1) }, "spec.accessibility"},
		{"states terlalu banyak", func(in *ComponentInput) {
			in.Spec.States = make([]string, maxSpecListItems+1)
			for i := range in.Spec.States {
				in.Spec.States[i] = "state-" + string(rune('a'+i))
			}
		}, "spec.states"},
		{"events item panjang", func(in *ComponentInput) { in.Spec.Events = []string{strings.Repeat("e", maxSpecItemLen+1)} }, "spec.events"},
	}
	for _, c := range cases {
		in := validComponentInput()
		c.mutate(&in)
		_, err := env.svc.CreateComponent(env.ctx, projectID, in)
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != c.field {
			t.Errorf("%s: field = %v, want %s", c.name, ae.Details["field"], c.field)
		}
	}
	if n := env.countRows(t, "design_components", "project_id = ?", projectID); n != 0 {
		t.Errorf("baris tertulis saat validasi gagal = %d", n)
	}

	// Variant aneh disanitasi menjadi slug aman.
	comp, err := env.svc.CreateComponent(env.ctx, projectID, ComponentInput{
		Name: "X", Category: "card", Variant: "  Primary Big!!  ", HTMLTemplate: "<div>x</div>",
	})
	if err != nil {
		t.Fatalf("create variant aneh: %v", err)
	}
	if comp.ComponentKey != "ds-card-primary-big-001" {
		t.Errorf("key = %q, want ds-card-primary-big-001", comp.ComponentKey)
	}
}

func TestComponentUpdateVersioningAndKeyStable(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	comp, err := env.svc.CreateComponent(env.ctx, projectID, validComponentInput())
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// Update konten + ganti kategori: component_key tetap stabil.
	upd, err := env.svc.UpdateComponent(env.ctx, projectID, comp.ID, ComponentUpdateInput{
		Name: "Primary Button v2", Category: "form", Description: "Diperbarui",
		HTMLTemplate: `<button class="my-btn v2">Simpan v2</button>`, CSS: ".v2{}", TailwindClasses: "px-6",
		Spec: ComponentSpec{Dimensions: "40px", States: []string{"default"}, Events: []string{"click", "keydown"}, Accessibility: "label v2"},
		Note: "Ubah gaya",
	})
	if err != nil {
		t.Fatalf("UpdateComponent: %v", err)
	}
	if upd.Version != 2 || upd.ComponentKey != "ds-button-primary-001" {
		t.Errorf("updated = version %d key %q", upd.Version, upd.ComponentKey)
	}
	if upd.Name != "Primary Button v2" || upd.Category != "form" || upd.TailwindClasses != "px-6" ||
		upd.Spec.Dimensions != "40px" || len(upd.Spec.Events) != 2 {
		t.Errorf("updated fields = %+v", upd)
	}
	if env.auditCount(t, "design.component.update") != 1 {
		t.Errorf("audit update = %d, want 1", env.auditCount(t, "design.component.update"))
	}
	_, details := env.lastAuditDetails(t, "design.component.update")
	if details["componentKey"] != "ds-button-primary-001" || details["version"] != float64(2) {
		t.Errorf("audit update details = %v", details)
	}

	versions, err := env.svc.ListComponentVersions(env.ctx, projectID, comp.ID)
	if err != nil || len(versions) != 2 {
		t.Fatalf("versions = %d, %v", len(versions), err)
	}
	if versions[0].Version != 2 || versions[0].Note != "Ubah gaya" || versions[0].Snapshot.Name != "Primary Button v2" {
		t.Errorf("version terbaru = %+v", versions[0])
	}
	if versions[1].Version != 1 || versions[1].Snapshot.Name != "Primary Button" ||
		versions[1].Snapshot.HTMLTemplate != validComponentInput().HTMLTemplate {
		t.Errorf("version 1 berubah: %+v", versions[1])
	}

	// Update tanpa perubahan: tidak membuat versi/audit baru.
	same, err := env.svc.UpdateComponent(env.ctx, projectID, comp.ID, ComponentUpdateInput{
		Name: "Primary Button v2", Category: "form", Description: "Diperbarui",
		HTMLTemplate: `<button class="my-btn v2">Simpan v2</button>`, CSS: ".v2{}", TailwindClasses: "px-6",
		Spec: ComponentSpec{Dimensions: "40px", States: []string{"default"}, Events: []string{"click", "keydown"}, Accessibility: "label v2"},
		Note: "no-op",
	})
	if err != nil {
		t.Fatalf("update no-op: %v", err)
	}
	if same.Version != 2 {
		t.Errorf("no-op menaikkan versi: %d", same.Version)
	}
	if n := env.countRows(t, "component_versions", "component_id = ?", comp.ID); n != 2 {
		t.Errorf("versi bertambah pada no-op: %d", n)
	}
	if env.auditCount(t, "design.component.update") != 1 {
		t.Errorf("audit bertambah pada no-op")
	}

	_, err = env.svc.UpdateComponent(env.ctx, projectID, "tidak-ada", ComponentUpdateInput{Name: "X", Category: "button", HTMLTemplate: "<b>x</b>"})
	requireCode(t, err, apperr.CodeDBNotFound)

	// Kegagalan hook tidak menggagalkan mutasi.
	env.svc.SetIndexer(&recordingIndexer{err: errors.New("indeks sibuk")})
	if _, err := env.svc.UpdateComponent(env.ctx, projectID, comp.ID, ComponentUpdateInput{
		Name: "Tetap v3", Category: "form", HTMLTemplate: "<b>v3</b>",
	}); err != nil {
		t.Fatalf("update dengan hook gagal: %v", err)
	}
}

func TestComponentDeleteAndIsolation(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")

	rec := &recordingIndexer{}
	env.svc.SetIndexer(rec)
	comp, err := env.svc.CreateComponent(env.ctx, projectA, validComponentInput())
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	listB, err := env.svc.ListComponents(env.ctx, projectB)
	if err != nil || len(listB) != 0 {
		t.Fatalf("list B = %+v, %v", listB, err)
	}
	_, err = env.svc.UpdateComponent(env.ctx, projectB, comp.ID, ComponentUpdateInput{Name: "Bajak", Category: "button", HTMLTemplate: "<b>x</b>"})
	requireCode(t, err, apperr.CodeDBNotFound)
	_, err = env.svc.ListComponentVersions(env.ctx, projectB, comp.ID)
	requireCode(t, err, apperr.CodeDBNotFound)
	_, err = env.svc.RestoreComponentVersion(env.ctx, projectB, comp.ID, 1)
	requireCode(t, err, apperr.CodeDBNotFound)
	err = env.svc.DeleteComponent(env.ctx, projectB, comp.ID)
	requireCode(t, err, apperr.CodeDBNotFound)

	if err := env.svc.DeleteComponent(env.ctx, projectA, comp.ID); err != nil {
		t.Fatalf("DeleteComponent: %v", err)
	}
	if n := env.countRows(t, "component_versions", "component_id = ?", comp.ID); n != 0 {
		t.Errorf("component_versions tidak ter-cascade: %d", n)
	}
	if env.auditCount(t, "design.component.delete") != 1 {
		t.Errorf("audit delete = %d, want 1", env.auditCount(t, "design.component.delete"))
	}
	lastCall := rec.calls[len(rec.calls)-1]
	if lastCall != projectA+"|design_component|"+comp.ID {
		t.Errorf("hook delete = %q", lastCall)
	}
	err = env.svc.DeleteComponent(env.ctx, projectA, comp.ID)
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestComponentVersionsRestore(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	rec := &recordingIndexer{}
	env.svc.SetIndexer(rec)

	comp, err := env.svc.CreateComponent(env.ctx, projectID, validComponentInput())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := env.svc.UpdateComponent(env.ctx, projectID, comp.ID, ComponentUpdateInput{
		Name: "Nama V2", Category: "button", HTMLTemplate: "<button>V2</button>",
		Spec: ComponentSpec{States: []string{"hover"}}, Note: "v2",
	}); err != nil {
		t.Fatalf("update v2: %v", err)
	}
	if _, err := env.svc.UpdateComponent(env.ctx, projectID, comp.ID, ComponentUpdateInput{
		Name: "Nama V3", Category: "button", HTMLTemplate: "<button>V3</button>", Note: "v3",
	}); err != nil {
		t.Fatalf("update v3: %v", err)
	}

	restored, err := env.svc.RestoreComponentVersion(env.ctx, projectID, comp.ID, 1)
	if err != nil {
		t.Fatalf("RestoreComponentVersion: %v", err)
	}
	if restored.Version != 4 || restored.ComponentKey != "ds-button-primary-001" {
		t.Errorf("restored = version %d key %q", restored.Version, restored.ComponentKey)
	}
	if restored.Name != "Primary Button" || restored.HTMLTemplate != validComponentInput().HTMLTemplate ||
		restored.Description != validComponentInput().Description || restored.Spec.Dimensions != validComponentInput().Spec.Dimensions {
		t.Errorf("konten hasil restore = %+v", restored)
	}
	if env.auditCount(t, "design.component.restore") != 1 {
		t.Errorf("audit restore = %d, want 1", env.auditCount(t, "design.component.restore"))
	}
	_, details := env.lastAuditDetails(t, "design.component.restore")
	if details["componentKey"] != "ds-button-primary-001" || details["fromVersion"] != float64(1) || details["version"] != float64(4) {
		t.Errorf("audit restore details = %v", details)
	}
	list, err := env.svc.ListComponentVersions(env.ctx, projectID, comp.ID)
	if err != nil || len(list) != 4 {
		t.Fatalf("versions = %d, %v", len(list), err)
	}
	if list[0].Version != 4 || !strings.Contains(list[0].Note, "versi 1") || list[0].Snapshot.HTMLTemplate != validComponentInput().HTMLTemplate {
		t.Errorf("versi restore terbaru = %+v", list[0])
	}
	if rec.calls[len(rec.calls)-1] != projectID+"|design_component|"+comp.ID {
		t.Errorf("hook restore tidak dipanggil: %v", rec.calls)
	}

	_, err = env.svc.RestoreComponentVersion(env.ctx, projectID, comp.ID, 99)
	requireCode(t, err, apperr.CodeDBNotFound)
	_, err = env.svc.RestoreComponentVersion(env.ctx, projectID, comp.ID, 0)
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "version" {
		t.Errorf("field = %v, want version", ae.Details["field"])
	}
	_, err = env.svc.RestoreComponentVersion(env.ctx, projectID, "tidak-ada", 1)
	requireCode(t, err, apperr.CodeDBNotFound)
}
