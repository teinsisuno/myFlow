package debugx

import (
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func TestSaveErrorDefaultsAndDedupe(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	pageID := env.createPage(t, projectID, "Daftar Produk")
	env.createNode(t, projectID, pageID, "produk-btn-01")

	first, err := env.svc.SaveError(env.ctx, projectID, ErrorInput{
		PageID:     pageID,
		NodeKey:    "produk-btn-01",
		Message:    "  TypeError: simpan bukan fungsi  ",
		StackTrace: "at onclick (about:srcdoc:3:1)",
		MetaJSON:   `{"line": 3, "file": "produk.html"}`,
	})
	if err != nil {
		t.Fatalf("SaveError: %v", err)
	}
	if first.ID == "" || first.ProjectID != projectID || first.PageID != pageID || first.NodeKey != "produk-btn-01" {
		t.Fatalf("error disimpan = %+v", first)
	}
	if first.Severity != SeverityError || first.Source != SourceCanvas || first.ResolutionStatus != StatusOpen {
		t.Errorf("default severity/source/status = %q/%q/%q", first.Severity, first.Source, first.ResolutionStatus)
	}
	if first.Message != "TypeError: simpan bukan fungsi" || first.Occurrences != 1 || first.ResolvedAt != "" {
		t.Errorf("pesan/occurrences/resolvedAt = %q/%d/%q", first.Message, first.Occurrences, first.ResolvedAt)
	}
	if first.MetaJSON != `{"file":"produk.html","line":3}` {
		t.Errorf("metaJson dinormalisasi = %s", first.MetaJSON)
	}
	if env.countRows(t, "debug_logs", "project_id = ?", projectID) != 1 {
		t.Fatalf("jumlah baris awal != 1")
	}

	// Error sama dalam satu jam (message+node+page+severity+source) → kejadian berulang pada baris sama.
	second, err := env.svc.SaveError(env.ctx, projectID, ErrorInput{
		PageID:  pageID,
		NodeKey: "produk-btn-01",
		Message: "TypeError: simpan bukan fungsi",
	})
	if err != nil {
		t.Fatalf("SaveError kedua: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("dedupe harus memakai baris sama: %q != %q", second.ID, first.ID)
	}
	if second.Occurrences != 2 {
		t.Errorf("occurrences = %d, want 2", second.Occurrences)
	}
	if second.StackTrace != first.StackTrace || second.MetaJSON != first.MetaJSON {
		t.Errorf("stack/meta lama harus dipertahankan saat kiriman baru kosong: %q / %q", second.StackTrace, second.MetaJSON)
	}
	if env.countRows(t, "debug_logs", "project_id = ?", projectID) != 1 {
		t.Errorf("dedupe harus tetap 1 baris")
	}

	// Pesan berbeda / node berbeda / severity berbeda → baris baru.
	third, err := env.svc.SaveError(env.ctx, projectID, ErrorInput{
		PageID: pageID, NodeKey: "produk-btn-01", Message: "Error lain",
	})
	if err != nil || third.ID == first.ID || third.Occurrences != 1 {
		t.Fatalf("pesan berbeda harus baris baru: %+v, %v", third, err)
	}
	fourth, err := env.svc.SaveError(env.ctx, projectID, ErrorInput{
		PageID: pageID, Severity: SeverityWarning, Source: SourceBackend, Message: "Peringatan",
	})
	if err != nil || fourth.Severity != SeverityWarning || fourth.Source != SourceBackend {
		t.Fatalf("warning/backend = %+v, %v", fourth, err)
	}
	noNode, err := env.svc.SaveError(env.ctx, projectID, ErrorInput{Message: "Tanpa node"})
	if err != nil || noNode.NodeKey != "" || noNode.PageID != "" {
		t.Fatalf("error tanpa node/page = %+v, %v", noNode, err)
	}
	// Error tanpa node tidak didedupe dengan error ber-node.
	noNode2, err := env.svc.SaveError(env.ctx, projectID, ErrorInput{Message: "Tanpa node"})
	if err != nil || noNode2.ID != noNode.ID || noNode2.Occurrences != 2 {
		t.Fatalf("dedupe tanpa node = %+v, %v", noNode2, err)
	}

	// Dedupe hanya untuk status open: setelah resolved, error yang sama membuat baris baru.
	if _, err := env.svc.SetResolution(env.ctx, projectID, first.ID, StatusResolved); err != nil {
		t.Fatalf("SetResolution: %v", err)
	}
	reopenedNew, err := env.svc.SaveError(env.ctx, projectID, ErrorInput{
		PageID: pageID, NodeKey: "produk-btn-01", Message: "TypeError: simpan bukan fungsi",
	})
	if err != nil {
		t.Fatalf("SaveError setelah resolve: %v", err)
	}
	if reopenedNew.ID == first.ID {
		t.Errorf("error resolved tidak boleh menerima dedupe kejadian baru")
	}
	if reopenedNew.ResolutionStatus != StatusOpen || reopenedNew.Occurrences != 1 {
		t.Errorf("baris baru = %+v", reopenedNew)
	}
}

func TestSaveErrorValidationAndIsolation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	otherProject := env.createProject(t, "Lain")
	pageID := env.createPage(t, projectID, "Produk")
	otherPage := env.createPage(t, otherProject, "Lain")
	env.createNode(t, projectID, pageID, "toko-btn-01")
	env.createNode(t, otherProject, otherPage, "lain-btn-01")
	task := env.createTask(t, projectID)
	otherTask := env.createTask(t, otherProject)

	cases := []struct {
		name  string
		input ErrorInput
		field string
	}{
		{"pesan kosong", ErrorInput{Message: "  "}, "message"},
		{"pesan terlalu panjang", ErrorInput{Message: strings.Repeat("x", maxMessageLen+1)}, "message"},
		{"stack terlalu panjang", ErrorInput{Message: "a", StackTrace: strings.Repeat("s", maxStackLen+1)}, "stackTrace"},
		{"severity invalid", ErrorInput{Message: "a", Severity: "fatal"}, "severity"},
		{"source invalid", ErrorInput{Message: "a", Source: "console"}, "source"},
		{"meta bukan json", ErrorInput{Message: "a", MetaJSON: "rusak"}, "metaJson"},
		{"meta array", ErrorInput{Message: "a", MetaJSON: "[1]"}, "metaJson"},
		{"meta terlalu panjang", ErrorInput{Message: "a", MetaJSON: `{"x":"` + strings.Repeat("y", maxMetaLen) + `"}`}, "metaJson"},
		{"page bukan milik proyek", ErrorInput{Message: "a", PageID: otherPage}, "pageId"},
		{"page tidak ada", ErrorInput{Message: "a", PageID: "tidak-ada"}, "pageId"},
		{"node bukan milik proyek", ErrorInput{Message: "a", NodeKey: "lain-btn-01"}, "nodeKey"},
		{"node tidak ada", ErrorInput{Message: "a", NodeKey: "tidak-ada-01"}, "nodeKey"},
		{"task bukan milik proyek", ErrorInput{Message: "a", TaskID: otherTask}, "taskId"},
		{"task tidak ada", ErrorInput{Message: "a", TaskID: "tidak-ada"}, "taskId"},
	}
	for _, tc := range cases {
		_, err := env.svc.SaveError(env.ctx, projectID, tc.input)
		if err == nil {
			t.Errorf("%s: harus ditolak", tc.name)
			continue
		}
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != tc.field {
			t.Errorf("%s: field = %v, want %s", tc.name, ae.Details["field"], tc.field)
		}
	}
	if n := env.countRows(t, "debug_logs", ""); n != 0 {
		t.Errorf("tidak boleh ada baris tersimpan dari input invalid: %d", n)
	}

	// Proyek tidak ada/soft-deleted, dan node milik proyek lain via proyek lain.
	if _, err := env.svc.SaveError(env.ctx, "tidak-ada", ErrorInput{Message: "a"}); err == nil {
		t.Fatal("proyek tidak ada harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	env.insertRaw(t, `UPDATE projects SET deleted_at = ? WHERE id = ?`, "2026-01-01T00:00:00Z", otherProject)
	if _, err := env.svc.SaveError(env.ctx, otherProject, ErrorInput{Message: "a"}); err == nil {
		t.Fatal("proyek soft-deleted harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}

	// Input valid dengan task proyek sendiri tersimpan.
	saved, err := env.svc.SaveError(env.ctx, projectID, ErrorInput{
		PageID: pageID, NodeKey: "toko-btn-01", TaskID: task, Message: "Error valid", Source: SourceAI,
	})
	if err != nil {
		t.Fatalf("SaveError valid: %v", err)
	}
	if saved.TaskID != task || saved.Source != SourceAI {
		t.Errorf("saved = %+v", saved)
	}
	// ListErrors proyek lain tidak melihat error proyek ini.
	env.createProject(t, "Baru") // pastikan proyek kedua aktif? gunakan otherProject yang soft-deleted → 404
	if _, err := env.svc.ListErrors(env.ctx, otherProject, ErrorFilter{}); err == nil {
		t.Fatal("ListErrors proyek soft-deleted harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	third := env.createProject(t, "Ketiga")
	list, err := env.svc.ListErrors(env.ctx, third, ErrorFilter{})
	if err != nil || len(list) != 0 {
		t.Fatalf("isolasi proyek: ListErrors = %+v, %v", list, err)
	}
}

func TestListErrorsFilters(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page1 := env.createPage(t, projectID, "Satu")
	page2 := env.createPage(t, projectID, "Dua")
	env.createNode(t, projectID, page1, "satu-btn-01")
	env.createNode(t, projectID, page2, "dua-btn-01")

	e1, err := env.svc.SaveError(env.ctx, projectID, ErrorInput{PageID: page1, NodeKey: "satu-btn-01", Message: "Error satu"})
	if err != nil {
		t.Fatalf("e1: %v", err)
	}
	e2, err := env.svc.SaveError(env.ctx, projectID, ErrorInput{PageID: page2, NodeKey: "dua-btn-01", Severity: SeverityWarning, Message: "Warning dua"})
	if err != nil {
		t.Fatalf("e2: %v", err)
	}
	e3, err := env.svc.SaveError(env.ctx, projectID, ErrorInput{Severity: SeverityInfo, Source: SourceAPI, Message: "Info api"})
	if err != nil {
		t.Fatalf("e3: %v", err)
	}
	if _, err := env.svc.SetResolution(env.ctx, projectID, e1.ID, StatusResolved); err != nil {
		t.Fatalf("resolve e1: %v", err)
	}

	// Tetapkan waktu terbaru berbeda agar urutan dapat diuji deterministik.
	env.insertRaw(t, `UPDATE debug_logs SET updated_at = '2026-01-01T00:00:01Z' WHERE id = ?`, e1.ID)
	env.insertRaw(t, `UPDATE debug_logs SET updated_at = '2026-01-01T00:00:02Z' WHERE id = ?`, e2.ID)
	env.insertRaw(t, `UPDATE debug_logs SET updated_at = '2026-01-01T00:00:03Z' WHERE id = ?`, e3.ID)
	all, err := env.svc.ListErrors(env.ctx, projectID, ErrorFilter{})
	if err != nil || len(all) != 3 {
		t.Fatalf("ListErrors semua = %d, %v", len(all), err)
	}
	// Terbaru dulu berdasarkan updated_at.
	if all[0].ID != e3.ID || all[1].ID != e2.ID || all[2].ID != e1.ID {
		t.Errorf("urutan terbaru dulu salah: %s, %s, %s", all[0].Message, all[1].Message, all[2].Message)
	}

	check := func(name string, filter ErrorFilter, wantIDs ...string) {
		t.Helper()
		list, err := env.svc.ListErrors(env.ctx, projectID, filter)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := make([]string, 0, len(list))
		for _, l := range list {
			got = append(got, l.ID)
		}
		if len(got) != len(wantIDs) {
			t.Fatalf("%s: id = %v, want %v", name, got, wantIDs)
		}
		for _, id := range wantIDs {
			if !hasString(got, id) {
				t.Errorf("%s: id %s tidak ada di %v", name, id, got)
			}
		}
	}
	check("status open", ErrorFilter{Status: StatusOpen}, e2.ID, e3.ID)
	check("status resolved", ErrorFilter{Status: StatusResolved}, e1.ID)
	check("severity warning", ErrorFilter{Severity: SeverityWarning}, e2.ID)
	check("page", ErrorFilter{PageID: page2}, e2.ID)
	check("node", ErrorFilter{NodeKey: "satu-btn-01"}, e1.ID)
	check("kombinasi", ErrorFilter{Status: StatusOpen, PageID: page1})
	check("kombinasi cocok", ErrorFilter{Status: StatusOpen, Severity: SeverityInfo, NodeKey: ""}, e3.ID)

	// Filter invalid ditolak.
	if _, err := env.svc.ListErrors(env.ctx, projectID, ErrorFilter{Status: "selesai"}); err == nil {
		t.Fatal("status filter invalid harus ditolak")
	} else {
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != "status" {
			t.Errorf("field = %v", ae.Details["field"])
		}
	}
	if _, err := env.svc.ListErrors(env.ctx, projectID, ErrorFilter{Severity: "fatal"}); err == nil {
		t.Fatal("severity filter invalid harus ditolak")
	} else {
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != "severity" {
			t.Errorf("field = %v", ae.Details["field"])
		}
	}
}

func TestSetResolutionExplicitAndAudited(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	otherProject := env.createProject(t, "Lain")
	pageID := env.createPage(t, projectID, "Produk")
	env.createNode(t, projectID, pageID, "toko-btn-01")

	saved, err := env.svc.SaveError(env.ctx, projectID, ErrorInput{
		PageID: pageID, NodeKey: "toko-btn-01", Message: "Error tombol",
	})
	if err != nil {
		t.Fatalf("SaveError: %v", err)
	}
	if saved.ResolutionStatus != StatusOpen {
		t.Fatalf("error baru harus open, dapat %q", saved.ResolutionStatus)
	}

	resolved, err := env.svc.SetResolution(env.ctx, projectID, saved.ID, StatusResolved)
	if err != nil {
		t.Fatalf("SetResolution resolved: %v", err)
	}
	if resolved.ResolutionStatus != StatusResolved || resolved.ResolvedAt == "" || resolved.UpdatedAt == "" {
		t.Errorf("resolved = %+v", resolved)
	}
	if env.auditCount(t, "debug.error.status") != 1 {
		t.Fatalf("audit status = %d, want 1", env.auditCount(t, "debug.error.status"))
	}
	auditPID, details := env.lastAuditDetails(t, "debug.error.status")
	if auditPID != projectID || details["from"] != StatusOpen || details["to"] != StatusResolved || details["nodeKey"] != "toko-btn-01" {
		t.Errorf("audit details = %s %+v", auditPID, details)
	}

	// Resolve ke status yang sama tidak menambah audit & mempertahankan resolved_at.
	again, err := env.svc.SetResolution(env.ctx, projectID, saved.ID, " RESOLVED ")
	if err != nil {
		t.Fatalf("SetResolution sama: %v", err)
	}
	if again.ResolutionStatus != StatusResolved || again.ResolvedAt != resolved.ResolvedAt {
		t.Errorf("status sama mengubah resolvedAt: %+v", again)
	}
	if env.auditCount(t, "debug.error.status") != 1 {
		t.Errorf("status sama tidak boleh menambah audit: %d", env.auditCount(t, "debug.error.status"))
	}

	ignored, err := env.svc.SetResolution(env.ctx, projectID, saved.ID, StatusIgnored)
	if err != nil || ignored.ResolutionStatus != StatusIgnored || ignored.ResolvedAt == "" {
		t.Fatalf("SetResolution ignored = %+v, %v", ignored, err)
	}
	if env.auditCount(t, "debug.error.status") != 2 {
		t.Errorf("audit ignored = %d, want 2", env.auditCount(t, "debug.error.status"))
	}
	reopened, err := env.svc.SetResolution(env.ctx, projectID, saved.ID, StatusOpen)
	if err != nil || reopened.ResolutionStatus != StatusOpen || reopened.ResolvedAt != "" {
		t.Fatalf("SetResolution open lagi = %+v, %v", reopened, err)
	}
	if env.auditCount(t, "debug.error.status") != 3 {
		t.Errorf("audit reopen = %d, want 3", env.auditCount(t, "debug.error.status"))
	}
	_, details = env.lastAuditDetails(t, "debug.error.status")
	if details["from"] != StatusIgnored || details["to"] != StatusOpen {
		t.Errorf("audit reopen details = %+v", details)
	}

	// Validasi status, id tidak ada, dan isolasi proyek.
	if _, err := env.svc.SetResolution(env.ctx, projectID, saved.ID, "ditutup"); err == nil {
		t.Fatal("status invalid harus ditolak")
	} else {
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != "status" {
			t.Errorf("field = %v", ae.Details["field"])
		}
	}
	if _, err := env.svc.SetResolution(env.ctx, projectID, "tidak-ada", StatusResolved); err == nil {
		t.Fatal("id tidak ada harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := env.svc.SetResolution(env.ctx, otherProject, saved.ID, StatusResolved); err == nil {
		t.Fatal("resolve lintas proyek harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	// Status tidak berubah setelah percobaan ditolak.
	after, err := env.svc.ListErrors(env.ctx, projectID, ErrorFilter{Status: StatusOpen})
	if err != nil || len(after) != 1 || after[0].ResolutionStatus != StatusOpen {
		t.Errorf("status berubah setelah penolakan: %+v, %v", after, err)
	}
}
