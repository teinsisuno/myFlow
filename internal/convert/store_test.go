package convert

import (
	"context"
	"path/filepath"
	"testing"

	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
	"myflow/internal/projects"
)

type storeTestEnv struct {
	t         *testing.T
	d         *db.DB
	svc       *Service
	projSvc   *projects.Service
	paths     config.Paths
	ctx       context.Context
	projectID string
}

func newStoreTestEnv(t *testing.T) *storeTestEnv {
	t.Helper()
	d := dbtest.OpenTemp(t)
	paths := config.FromRoot(filepath.Join(t.TempDir(), "MyFlowData"))
	if err := paths.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	ctx := context.Background()
	projSvc := projects.New(d, paths, nil)
	if err := projSvc.EnsureTemplates(ctx); err != nil {
		t.Fatalf("EnsureTemplates: %v", err)
	}
	detail, err := projSvc.Create(ctx, projects.ProjectInput{Name: "Proyek Store", TemplateKey: "blank", FolderMode: "none"})
	if err != nil {
		t.Fatalf("Create project: %v", err)
	}
	svc := New(Deps{DB: d, Projects: projSvc})
	return &storeTestEnv{
		t: t, d: d, svc: svc, projSvc: projSvc, paths: paths,
		ctx: ctx, projectID: detail.Project.ID,
	}
}

func TestNewConversionCreatesSteps(t *testing.T) {
	env := newStoreTestEnv(t)
	conv, err := env.svc.newConversion(env.ctx, env.projectID, StartInput{
		SourceKind: SourceCopy, Name: "Proyek Store", SourcePath: "C:/lama", TargetPath: "C:/baru",
	}, "C:/lama")
	if err != nil {
		t.Fatalf("newConversion: %v", err)
	}
	if conv.Status != StatusPreparing || conv.SourceKind != SourceCopy || conv.SourceRef != "C:/lama" || conv.TargetPath != "C:/baru" {
		t.Fatalf("conv = %+v", conv)
	}
	if len(conv.Steps) != len(stepOrder) {
		t.Fatalf("langkah = %d, want %d", len(conv.Steps), len(stepOrder))
	}
	for i, step := range conv.Steps {
		if step.Step != stepOrder[i] || step.Position != i {
			t.Errorf("step[%d] = %+v, want %s pos %d", i, step, stepOrder[i], i)
		}
		wantStatus := StepPending
		if i == 0 {
			wantStatus = StepRunning
		}
		if step.Status != wantStatus {
			t.Errorf("step %s status = %q, want %q", step.Step, step.Status, wantStatus)
		}
	}
}

func TestSetStepAndSummary(t *testing.T) {
	env := newStoreTestEnv(t)
	conv, err := env.svc.newConversion(env.ctx, env.projectID, StartInput{SourceKind: SourceExisting}, "C:/src")
	if err != nil {
		t.Fatalf("newConversion: %v", err)
	}
	if err := env.svc.setStep(env.ctx, conv.ID, StepWorkspace, StepDone, map[string]any{"files": 3}, "", ""); err != nil {
		t.Fatalf("setStep: %v", err)
	}
	loaded, err := env.svc.loadConversion(env.ctx, conv.ID)
	if err != nil {
		t.Fatalf("loadConversion: %v", err)
	}
	ws := loaded.Steps[0]
	if ws.Status != StepDone || ws.Summary["files"] != float64(3) || ws.FinishedAt == "" || ws.StartedAt == "" {
		t.Fatalf("workspace step = %+v", ws)
	}
	if ws.ErrorCode != "" {
		t.Errorf("errorCode = %q", ws.ErrorCode)
	}
	// Reset ke pending membersihkan ringkasan & timestamp.
	if err := env.svc.setStep(env.ctx, conv.ID, StepWorkspace, StepPending, nil, "", ""); err != nil {
		t.Fatalf("reset setStep: %v", err)
	}
	loaded, _ = env.svc.loadConversion(env.ctx, conv.ID)
	if ws := loaded.Steps[0]; ws.Status != StepPending || len(ws.Summary) != 0 || ws.StartedAt != "" || ws.FinishedAt != "" {
		t.Fatalf("step setelah reset = %+v", ws)
	}
}

func TestReplacePointersPerModuleAndEntity(t *testing.T) {
	env := newStoreTestEnv(t)
	conv, err := env.svc.newConversion(env.ctx, env.projectID, StartInput{SourceKind: SourceExisting}, "C:/src")
	if err != nil {
		t.Fatalf("newConversion: %v", err)
	}
	ptrs := func(entityID string, paths ...string) []pointerRow {
		out := make([]pointerRow, 0, len(paths))
		for _, p := range paths {
			out = append(out, pointerRow{EntityType: "design_token", EntityID: entityID, RelPath: p, LineStart: 1, Symbol: "s", Note: "n"})
		}
		return out
	}
	if err := env.svc.replacePointers(env.ctx, env.projectID, conv.ID, ModuleDesign, ptrs("t1", "a.css", "b.css")); err != nil {
		t.Fatalf("replacePointers: %v", err)
	}
	if err := env.svc.replacePointers(env.ctx, env.projectID, conv.ID, ModuleUIUX, ptrs("p1", "page.vue")); err != nil {
		t.Fatalf("replacePointers uiux: %v", err)
	}
	// Panggil ulang modul design → diganti (1 pointer), uiux tetap.
	if err := env.svc.replacePointers(env.ctx, env.projectID, conv.ID, ModuleDesign, ptrs("t1", "a.css", "a.css")); err != nil {
		t.Fatalf("replacePointers 2: %v", err)
	}
	design, err := env.svc.listPointers(env.ctx, env.projectID, ModuleDesign)
	if err != nil {
		t.Fatalf("listPointers: %v", err)
	}
	if len(design) != 1 || design[0].RelPath != "a.css" {
		t.Fatalf("design pointers = %+v", design)
	}
	all, _ := env.svc.listPointers(env.ctx, env.projectID, "")
	if len(all) != 2 {
		t.Fatalf("total pointer = %d, want 2", len(all))
	}
	counts, err := env.svc.pointerCounts(env.ctx, env.projectID, conv.ID)
	if err != nil {
		t.Fatalf("pointerCounts: %v", err)
	}
	if counts[ModuleDesign] != 1 || counts[ModuleUIUX] != 1 {
		t.Fatalf("counts = %+v", counts)
	}

	// Per entity: entity A dan B pada modul architecture tidak saling menimpa.
	archPtr := func(entityID, path string) []pointerRow {
		return []pointerRow{{EntityType: "architecture_document", EntityID: entityID, RelPath: path}}
	}
	if err := env.svc.replaceEntityPointers(env.ctx, env.projectID, conv.ID, ModuleArchitecture, "architecture_document", "doc-a", archPtr("doc-a", "a.go")); err != nil {
		t.Fatalf("replaceEntityPointers A: %v", err)
	}
	if err := env.svc.replaceEntityPointers(env.ctx, env.projectID, conv.ID, ModuleArchitecture, "architecture_document", "doc-b", archPtr("doc-b", "b.go")); err != nil {
		t.Fatalf("replaceEntityPointers B: %v", err)
	}
	if err := env.svc.replaceEntityPointers(env.ctx, env.projectID, conv.ID, ModuleArchitecture, "architecture_document", "doc-a", archPtr("doc-a", "c.go")); err != nil {
		t.Fatalf("replaceEntityPointers A2: %v", err)
	}
	archPtrs, _ := env.svc.listPointers(env.ctx, env.projectID, ModuleArchitecture)
	if len(archPtrs) != 2 {
		t.Fatalf("architecture pointers = %+v", archPtrs)
	}
	paths := map[string]bool{}
	for _, p := range archPtrs {
		paths[p.RelPath] = true
	}
	if !paths["c.go"] || !paths["b.go"] || paths["a.go"] {
		t.Fatalf("paths setelah ganti per entity = %v", paths)
	}
}

func TestSetConversionStatus(t *testing.T) {
	env := newStoreTestEnv(t)
	conv, err := env.svc.newConversion(env.ctx, env.projectID, StartInput{SourceKind: SourceExisting}, "C:/src")
	if err != nil {
		t.Fatalf("newConversion: %v", err)
	}
	if err := env.svc.setConversionStatus(env.ctx, conv.ID, StatusAnalyzing); err != nil {
		t.Fatalf("setConversionStatus analyzing: %v", err)
	}
	loaded, _ := env.svc.loadConversion(env.ctx, conv.ID)
	if loaded.Status != StatusAnalyzing || loaded.FinishedAt != "" {
		t.Fatalf("loaded = %+v", loaded)
	}
	if err := env.svc.setConversionStatus(env.ctx, conv.ID, StatusCompleted); err != nil {
		t.Fatalf("setConversionStatus completed: %v", err)
	}
	loaded, _ = env.svc.loadConversion(env.ctx, conv.ID)
	if loaded.Status != StatusCompleted || loaded.FinishedAt == "" {
		t.Fatalf("loaded selesai = %+v", loaded)
	}
	latest, err := env.svc.loadLatestConversion(env.ctx, env.projectID)
	if err != nil || latest == nil || latest.ID != conv.ID {
		t.Fatalf("loadLatestConversion = %+v, %v", latest, err)
	}
	none, err := env.svc.loadLatestConversion(env.ctx, "proyek-lain")
	if err != nil || none != nil {
		t.Fatalf("loadLatestConversion proyek lain = %+v, %v", none, err)
	}
}
