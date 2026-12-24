package projects

import (
	"fmt"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

func (e *testEnv) insertIdea(t *testing.T, projectID, what, problem, solution, outcome string) {
	t.Helper()
	e.insertRaw(t, `INSERT INTO project_ideas(id, project_id, what_to_build, problem, solution, expected_outcome, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		db.NewID(), projectID, what, problem, solution, outcome, db.NowUTC(), db.NowUTC())
}

func (e *testEnv) insertRequirement(t *testing.T, projectID, status string) {
	t.Helper()
	e.insertRaw(t, `INSERT INTO requirements(id, project_id, title, kind, status, source, version, created_at, updated_at)
		VALUES (?, ?, 'Req', 'functional', ?, 'user', 1, ?, ?)`,
		db.NewID(), projectID, status, db.NowUTC(), db.NowUTC())
}

func (e *testEnv) insertDecision(t *testing.T, projectID, code, status string) {
	t.Helper()
	e.insertRaw(t, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, status, version, created_at, updated_at)
		VALUES (?, ?, ?, 'Keputusan', ?, 1, ?, ?)`,
		db.NewID(), projectID, code, status, db.NowUTC(), db.NowUTC())
}

func (e *testEnv) insertToken(t *testing.T, projectID, key string) {
	t.Helper()
	e.insertRaw(t, `INSERT INTO design_tokens(id, project_id, category, token_key, value, created_at, updated_at)
		VALUES (?, ?, 'color', ?, '#fff', ?, ?)`, db.NewID(), projectID, key, db.NowUTC(), db.NowUTC())
}

func (e *testEnv) insertComponent(t *testing.T, projectID, key string) {
	t.Helper()
	e.insertRaw(t, `INSERT INTO design_components(id, project_id, component_key, name, category, version, created_at, updated_at)
		VALUES (?, ?, ?, 'Tombol', 'button', 1, ?, ?)`, db.NewID(), projectID, key, db.NowUTC(), db.NowUTC())
}

func (e *testEnv) insertPage(t *testing.T, projectID, name string) string {
	t.Helper()
	id := db.NewID()
	e.insertRaw(t, `INSERT INTO ui_pages(id, project_id, name, route, version, created_at, updated_at)
		VALUES (?, ?, ?, '', 1, ?, ?)`, id, projectID, name, db.NowUTC(), db.NowUTC())
	return id
}

func (e *testEnv) insertNode(t *testing.T, projectID, pageID, nodeKey string) string {
	t.Helper()
	id := db.NewID()
	e.insertRaw(t, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, id, projectID, pageID, nodeKey, db.NowUTC(), db.NowUTC())
	return id
}

func (e *testEnv) insertEndpoint(t *testing.T, projectID, method, route string) string {
	t.Helper()
	id := db.NewID()
	e.insertRaw(t, `INSERT INTO api_endpoints(id, project_id, method, route, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, id, projectID, method, route, db.NowUTC(), db.NowUTC())
	return id
}

func (e *testEnv) insertBinding(t *testing.T, projectID, nodeID string, endpointID string) {
	t.Helper()
	var ep any
	if endpointID != "" {
		ep = endpointID
	}
	e.insertRaw(t, `INSERT INTO backend_bindings(id, project_id, node_id, endpoint_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`, db.NewID(), projectID, nodeID, ep, db.NowUTC(), db.NowUTC())
}

func (e *testEnv) insertTask(t *testing.T, projectID, status string) {
	t.Helper()
	e.insertRaw(t, `INSERT INTO ai_tasks(id, project_id, status, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		db.NewID(), projectID, status, db.NowUTC(), db.NowUTC())
}

func (e *testEnv) insertGitRepo(t *testing.T, projectID string) string {
	t.Helper()
	id := db.NewID()
	e.insertRaw(t, `INSERT INTO git_repositories(id, project_id, path, created_at, updated_at) VALUES (?, ?, 'C:/repo', ?, ?)`,
		id, projectID, db.NowUTC(), db.NowUTC())
	return id
}

func (e *testEnv) insertCommit(t *testing.T, projectID, repoID, hash string) {
	t.Helper()
	e.insertRaw(t, `INSERT INTO git_commits(id, project_id, repo_id, commit_hash, committed_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`, db.NewID(), projectID, repoID, hash, db.NowUTC(), db.NowUTC())
}

func (e *testEnv) insertDebug(t *testing.T, projectID, status string) {
	t.Helper()
	e.insertRaw(t, `INSERT INTO debug_logs(id, project_id, message, resolution_status, created_at, updated_at)
		VALUES (?, ?, 'error', ?, ?, ?)`, db.NewID(), projectID, status, db.NowUTC(), db.NowUTC())
}

func checklistByKey(t *testing.T, items []ProgressItem) map[string]ProgressItem {
	t.Helper()
	m := make(map[string]ProgressItem, len(items))
	for _, it := range items {
		m[it.Key] = it
	}
	return m
}

func TestDashboardSummaryEmptyProject(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Kosong"}).Project

	sum, err := env.svc.DashboardSummary(env.ctx, proj.ID)
	if err != nil {
		t.Fatalf("DashboardSummary: %v", err)
	}
	if sum.ActiveProjects != 1 {
		t.Errorf("ActiveProjects = %d, want 1", sum.ActiveProjects)
	}
	if sum.OverallProgress != 0 {
		t.Errorf("OverallProgress = %d, want 0", sum.OverallProgress)
	}
	if len(sum.Checklist) != 8 {
		t.Fatalf("len(Checklist) = %d, want 8", len(sum.Checklist))
	}
	wantOrder := []struct {
		key    string
		weight int
	}{
		{"idea", 10}, {"requirements", 10}, {"architecture", 10}, {"designSystem", 10},
		{"uiux", 20}, {"backend", 15}, {"aiTasks", 15}, {"git", 10},
	}
	totalWeight := 0
	for i, want := range wantOrder {
		item := sum.Checklist[i]
		totalWeight += want.weight
		if item.Key != want.key || item.Weight != want.weight {
			t.Errorf("checklist[%d] = %+v, want key=%s weight=%d", i, item, want.key, want.weight)
		}
		if item.Achieved {
			t.Errorf("checklist[%d] (%s) harus belum tercapai", i, item.Key)
		}
	}
	if totalWeight != 100 {
		t.Fatalf("total bobot = %d, want 100", totalWeight)
	}
	if sum.Architecture.Decisions != 0 || sum.DesignSystem.Tokens != 0 || sum.UIUX.Pages != 0 ||
		sum.Backend.Bindings != 0 || sum.AI.Tasks != 0 || sum.Git.Repositories != 0 || sum.OpenIssues != 0 {
		t.Errorf("widget tidak nol untuk proyek kosong: %+v", sum)
	}
	// Aktivitas berisi audit project.create yang nyata.
	if len(sum.RecentActivities) != 1 || sum.RecentActivities[0].Action != "project.create" {
		t.Errorf("RecentActivities = %+v, want project.create", sum.RecentActivities)
	}
}

func TestDashboardProgressIncrementsDeterministically(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Progres"}).Project
	activeSecond := env.mustCreate(t, ProjectInput{Name: "Kedua"}).Project
	archived := env.mustCreate(t, ProjectInput{Name: "Arsip"}).Project
	deleted := env.mustCreate(t, ProjectInput{Name: "Hapus"}).Project
	if err := env.svc.Archive(env.ctx, archived.ID); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if err := env.svc.SoftDelete(env.ctx, deleted.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}

	check := func(step string, wantOverall int, wantAchieved map[string]bool) {
		t.Helper()
		sum, err := env.svc.DashboardSummary(env.ctx, proj.ID)
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		if sum.OverallProgress != wantOverall {
			t.Errorf("%s: OverallProgress = %d, want %d", step, sum.OverallProgress, wantOverall)
		}
		byKey := checklistByKey(t, sum.Checklist)
		for key, want := range wantAchieved {
			if byKey[key].Achieved != want {
				t.Errorf("%s: checklist %s achieved=%v, want %v", step, key, byKey[key].Achieved, want)
			}
		}
		if sum.ActiveProjects != 2 {
			t.Errorf("%s: ActiveProjects = %d, want 2 (arsip & terhapus tidak dihitung)", step, sum.ActiveProjects)
		}
	}

	check("awal", 0, nil)

	// 1. Idea lengkap (4 field terisi) → +10.
	env.insertIdea(t, proj.ID, "Toko", "Manual", "Online", "Penjualan naik")
	check("idea", 10, map[string]bool{"idea": true})

	// 2. Requirements resmi ≥1 → +10.
	env.insertRequirement(t, proj.ID, "draft")
	check("requirement draft", 10, map[string]bool{"requirements": false})
	env.insertRequirement(t, proj.ID, "approved")
	check("requirement approved", 20, map[string]bool{"requirements": true})

	// 3. Architecture decision locked ≥1 → +10.
	env.insertDecision(t, proj.ID, "ADR-001", "approved")
	check("decision approved", 20, map[string]bool{"architecture": false})
	env.insertDecision(t, proj.ID, "ADR-002", "locked")
	check("decision locked", 30, map[string]bool{"architecture": true})

	// 4. Design tokens ≥1 & komponen ≥1 → +10.
	env.insertToken(t, proj.ID, "color-primary")
	check("token saja", 30, map[string]bool{"designSystem": false})
	env.insertComponent(t, proj.ID, "ds-button-primary-001")
	check("token+komponen", 40, map[string]bool{"designSystem": true})

	// 5. UI pages ≥1 & semua node ber-ID → +20.
	pageID := env.insertPage(t, proj.ID, "Beranda")
	check("page tanpa node", 60, map[string]bool{"uiux": true})
	nodeID := env.insertNode(t, proj.ID, pageID, "btn-primary")
	check("page+node valid", 60, map[string]bool{"uiux": true})

	// 6. Backend binding ≥1 terhubung ke node → +15.
	endpointID := env.insertEndpoint(t, proj.ID, "POST", "/api/products")
	env.insertBinding(t, proj.ID, nodeID, endpointID)
	check("binding", 75, map[string]bool{"backend": true})

	// 7. AI task completed ≥1 → +15.
	env.insertTask(t, proj.ID, "running")
	check("task running", 75, map[string]bool{"aiTasks": false})
	env.insertTask(t, proj.ID, "completed")
	check("task completed", 90, map[string]bool{"aiTasks": true})

	// 8. Git repo + commit → +10.
	repoID := env.insertGitRepo(t, proj.ID)
	check("repo tanpa commit", 90, map[string]bool{"git": false})
	env.insertCommit(t, proj.ID, repoID, "abc123")
	check("repo+commit", 100, map[string]bool{"git": true})

	sum, err := env.svc.DashboardSummary(env.ctx, proj.ID)
	if err != nil {
		t.Fatalf("summary akhir: %v", err)
	}
	// Nilai widget aktual.
	if sum.Architecture.Decisions != 2 || sum.Architecture.Locked != 1 {
		t.Errorf("architecture widget = %+v", sum.Architecture)
	}
	if sum.DesignSystem.Tokens != 1 || sum.DesignSystem.Components != 1 {
		t.Errorf("design widget = %+v", sum.DesignSystem)
	}
	if sum.UIUX.Pages != 1 || sum.UIUX.Nodes != 1 || sum.UIUX.MissingNodeKeys != 0 {
		t.Errorf("uiux widget = %+v", sum.UIUX)
	}
	if sum.Backend.Endpoints != 1 || sum.Backend.Bindings != 1 || sum.Backend.ConnectedBindings != 1 {
		t.Errorf("backend widget = %+v", sum.Backend)
	}
	if sum.AI.Tasks != 2 || sum.AI.Completed != 1 || sum.AI.Running != 1 {
		t.Errorf("ai widget = %+v", sum.AI)
	}
	if sum.Git.Repositories != 1 || sum.Git.Commits != 1 {
		t.Errorf("git widget = %+v", sum.Git)
	}

	// Proyek kedua (tanpa data) tetap 0 — isolasi data antarproyek.
	sumB, err := env.svc.DashboardSummary(env.ctx, activeSecond.ID)
	if err != nil {
		t.Fatalf("summary proyek kedua: %v", err)
	}
	if sumB.OverallProgress != 0 || sumB.AI.Tasks != 0 || sumB.Git.Commits != 0 || sumB.UIUX.Pages != 0 {
		t.Errorf("data proyek lain bocor ke dashboard B: %+v", sumB)
	}
}

func TestDashboardChecklistNegativeCases(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Negatif"}).Project

	// Idea ada tapi salah satu field kosong → tidak lengkap.
	env.insertIdea(t, proj.ID, "Isi", "Isi", "  ", "Isi")
	// Requirements hanya draft.
	env.insertRequirement(t, proj.ID, "draft")
	// Decision draft.
	env.insertDecision(t, proj.ID, "ADR-001", "draft")
	// Token tanpa komponen.
	env.insertToken(t, proj.ID, "color-primary")
	// Page dengan node tanpa node_key → UIUX tidak tercapai.
	pageID := env.insertPage(t, proj.ID, "Beranda")
	env.insertNode(t, proj.ID, pageID, "")
	// AI task failed (bukan completed).
	env.insertTask(t, proj.ID, "failed")
	// Git repo tanpa commit.
	env.insertGitRepo(t, proj.ID)

	sum, err := env.svc.DashboardSummary(env.ctx, proj.ID)
	if err != nil {
		t.Fatalf("DashboardSummary: %v", err)
	}
	if sum.OverallProgress != 0 {
		t.Errorf("OverallProgress = %d, want 0 untuk semua checklist negatif", sum.OverallProgress)
	}
	if sum.UIUX.Pages != 1 || sum.UIUX.Nodes != 1 || sum.UIUX.MissingNodeKeys != 1 {
		t.Errorf("uiux widget = %+v", sum.UIUX)
	}
	if sum.Architecture.Decisions != 1 || sum.Architecture.Locked != 0 {
		t.Errorf("architecture widget = %+v", sum.Architecture)
	}
}

func TestDashboardOpenIssuesActivitiesIsolationAndNotFound(t *testing.T) {
	env := newTestEnv(t)
	a := env.mustCreate(t, ProjectInput{Name: "A"}).Project
	b := env.mustCreate(t, ProjectInput{Name: "B"}).Project

	env.insertDebug(t, a.ID, "open")
	env.insertDebug(t, a.ID, "open")
	env.insertDebug(t, a.ID, "resolved")
	env.insertDebug(t, a.ID, "ignored")
	env.insertDebug(t, b.ID, "open")

	// Tambah 12 aktivitas audit untuk A dengan waktu menaik (detik 1..12).
	for i := 1; i <= 12; i++ {
		ts := fmt.Sprintf("2099-01-01T00:00:%02dZ", i)
		env.insertRaw(t, `INSERT INTO audit_logs(id, project_id, actor, action, entity_type, entity_id, details_json, created_at)
			VALUES (?, ?, 'user', ?, 'project', ?, '{}', ?)`, db.NewID(), a.ID, "activity."+string(rune('a'+i-1)), a.ID, ts)
	}
	env.insertRaw(t, `INSERT INTO audit_logs(id, project_id, actor, action, entity_type, entity_id, details_json, created_at)
		VALUES (?, ?, 'user', 'activity.other', 'project', ?, '{}', '2026-12-24T10:01:00Z')`, db.NewID(), b.ID, b.ID)

	sumA, err := env.svc.DashboardSummary(env.ctx, a.ID)
	if err != nil {
		t.Fatalf("summary A: %v", err)
	}
	if sumA.OpenIssues != 2 {
		t.Errorf("OpenIssues A = %d, want 2", sumA.OpenIssues)
	}
	if len(sumA.RecentActivities) != 10 {
		t.Fatalf("RecentActivities = %d, want 10 (limit)", len(sumA.RecentActivities))
	}
	if sumA.RecentActivities[0].Action != "activity.l" {
		t.Errorf("aktivitas terbaru = %q, want activity.l", sumA.RecentActivities[0].Action)
	}
	for _, act := range sumA.RecentActivities {
		if act.Action == "activity.other" {
			t.Error("aktivitas proyek B bocor ke A")
		}
	}

	sumB, err := env.svc.DashboardSummary(env.ctx, b.ID)
	if err != nil {
		t.Fatalf("summary B: %v", err)
	}
	if sumB.OpenIssues != 1 {
		t.Errorf("OpenIssues B = %d, want 1", sumB.OpenIssues)
	}
	for _, act := range sumB.RecentActivities {
		if act.Action != "activity.other" && act.Action != "project.create" {
			t.Errorf("aktivitas proyek A bocor ke B: %s", act.Action)
		}
	}

	if _, err := env.svc.DashboardSummary(env.ctx, "tidak-ada"); err == nil {
		t.Fatal("DashboardSummary proyek tak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if err := env.svc.SoftDelete(env.ctx, a.ID); err != nil {
		t.Fatalf("SoftDelete: %v", err)
	}
	if _, err := env.svc.DashboardSummary(env.ctx, a.ID); err == nil {
		t.Fatal("DashboardSummary proyek soft-deleted harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}
