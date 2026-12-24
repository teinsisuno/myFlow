package uiux

import (
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/knowledge"
)

const htmlTwoIDs = `<!doctype html><html><head><title>T</title></head><body>
<main data-myflow-id="toko-main-01"><h1>Judul</h1><p class="intro text-lg">Halo <b>dunia</b></p><button data-myflow-id="toko-btn-01" class="btn btn-primary" data-mf-tailwind="px-4 py-2">Simpan</button></main>
</body></html>`

func saveHTML(t *testing.T, env *testEnv, projectID, pageID, html string, opts SaveOptions) SaveResult {
	t.Helper()
	res, err := env.svc.SavePageVersion(env.ctx, projectID, pageID, html, "", opts)
	if err != nil {
		t.Fatalf("SavePageVersion: %v", err)
	}
	return res
}

func TestSavePageVersionReconcilesNodes(t *testing.T) {
	env := newTestEnv(t)
	idx := &recordingIndexer{}
	env.svc.SetIndexer(idx)
	projectID := env.createProject(t, "Toko Online")
	page := env.createPage(t, projectID, "Daftar Produk", "/produk")

	res, err := env.svc.SavePageVersion(env.ctx, projectID, page.ID, htmlTwoIDs, "Tambah konten", SaveOptions{})
	if err != nil {
		t.Fatalf("SavePageVersion: %v", err)
	}
	if res.Version != 2 || res.Page.Version != 2 {
		t.Fatalf("versi setelah simpan = %d / %d, want 2", res.Version, res.Page.Version)
	}
	if res.Page.HTML != res.HTML {
		t.Errorf("page.HTML tidak sama dengan hasil")
	}
	wantAssigned := []string{"page-h1-01", "page-p-01", "page-b-01"}
	if len(res.AssignedKeys) != len(wantAssigned) {
		t.Fatalf("assignedKeys = %v, want %v", res.AssignedKeys, wantAssigned)
	}
	for i, k := range wantAssigned {
		if res.AssignedKeys[i] != k {
			t.Errorf("assignedKeys[%d] = %q, want %q", i, res.AssignedKeys[i], k)
		}
	}
	// Key sistem disuntikkan ke HTML hasil simpan (dan tersimpan di DB).
	for _, key := range append(wantAssigned, "toko-main-01", "toko-btn-01") {
		if !strings.Contains(res.HTML, `data-myflow-id="`+key+`"`) {
			t.Errorf("HTML hasil tidak memuat key %s", key)
		}
	}
	stored, err := env.svc.GetPage(env.ctx, projectID, page.ID)
	if err != nil {
		t.Fatalf("GetPage: %v", err)
	}
	if stored.Page.HTML != res.HTML {
		t.Errorf("HTML tersimpan tidak sama dengan hasil simpan")
	}

	nodes := stored.Nodes
	if len(nodes) != 5 {
		t.Fatalf("jumlah node = %d, want 5: %+v", len(nodes), nodes)
	}
	byKey := map[string]Node{}
	for _, n := range nodes {
		byKey[n.NodeKey] = n
	}
	// Explicit key dipertahankan; parent terdekat ber-ID (termasuk ID sistem).
	checks := []struct {
		key, tag, label, parentKey, classes, tailwind string
	}{
		{"toko-main-01", "main", "", "", "", ""},
		{"page-h1-01", "h1", "Judul", "toko-main-01", "", ""},
		{"page-p-01", "p", "Halo", "toko-main-01", "intro text-lg", "text-lg"},
		{"page-b-01", "b", "dunia", "page-p-01", "", ""},
		{"toko-btn-01", "button", "Simpan", "toko-main-01", "btn btn-primary", "px-4 py-2"},
	}
	for _, c := range checks {
		n, ok := byKey[c.key]
		if !ok {
			t.Errorf("node %s tidak ada", c.key)
			continue
		}
		if n.Tag != c.tag || n.Label != c.label || n.ParentKey != c.parentKey || n.Classes != c.classes || n.TailwindClasses != c.tailwind {
			t.Errorf("node %s = {tag:%q label:%q parent:%q classes:%q tailwind:%q}, want %+v",
				c.key, n.Tag, n.Label, n.ParentKey, n.Classes, n.TailwindClasses, c)
		}
		if n.ProjectID != projectID || n.PageID != page.ID {
			t.Errorf("node %s proyek/page salah: %+v", c.key, n)
		}
		if n.SpecJSON != "{}" {
			t.Errorf("spec baru %s = %q, want {}", c.key, n.SpecJSON)
		}
	}
	// Node baru mendapat posisi indeks dokumen.
	if got := byKey["toko-main-01"].PositionJSON; got != `{"index":0}` {
		t.Errorf("position main = %q", got)
	}
	if got := byKey["toko-btn-01"].PositionJSON; got != `{"index":4}` {
		t.Errorf("position button = %q", got)
	}

	// Relasi parent_child dibentuk sesuai parent.
	rels := env.pageRelations(t, page.ID)
	wantRels := map[string]bool{
		"toko-main-01>page-h1-01":  true,
		"toko-main-01>page-p-01":   true,
		"toko-main-01>toko-btn-01": true,
		"page-p-01>page-b-01":      true,
	}
	if len(rels) != len(wantRels) {
		t.Fatalf("relasi parent_child = %v, want %v", rels, wantRels)
	}
	for _, r := range rels {
		if !wantRels[r] {
			t.Errorf("relasi tak terduga: %s", r)
		}
	}

	// Versi 2 menyimpan snapshot html + nodes + note.
	versions, err := env.svc.ListVersions(env.ctx, projectID, page.ID)
	if err != nil || len(versions) != 2 {
		t.Fatalf("ListVersions = %d, %v", len(versions), err)
	}
	if versions[0].Version != 2 || versions[0].Note != "Tambah konten" || versions[0].HTML != res.HTML {
		t.Errorf("versi terbaru tidak sesuai: %+v", versions[0])
	}
	if len(versions[0].Nodes) != 5 {
		t.Errorf("snapshot nodes versi 2 = %d, want 5", len(versions[0].Nodes))
	}
	if env.auditCount(t, "ui.page.save") != 1 {
		t.Errorf("audit ui.page.save = %d", env.auditCount(t, "ui.page.save"))
	}
	_, details := env.lastAuditDetails(t, "ui.page.save")
	if details["version"] != float64(2) {
		t.Errorf("audit details version = %v", details["version"])
	}
	// Hook knowledge: page + node baru diperbarui.
	if idx.count(knowledge.EntityUIPage, page.ID) < 2 {
		t.Errorf("hook knowledge page tidak dipanggil saat save: %+v", idx.calls)
	}
	h1 := byKey["page-h1-01"]
	if idx.count(knowledge.EntityUINode, h1.ID) == 0 {
		t.Errorf("hook knowledge node h1 tidak dipanggil: %+v", idx.calls)
	}

	// Simpan ulang: ID lama dipertahankan, posisi & spec tidak tertimpa,
	// node tanpa ID berikutnya mendapat key sistem berikutnya.
	env.insertRaw(t, `UPDATE ui_nodes SET position_json = ?, spec_json = ? WHERE node_key = ?`,
		`{"x":10,"y":20}`, `{"note":"tetap"}`, "toko-main-01")
	html2 := strings.Replace(res.HTML, ">Judul</h1>", ">Judul Baru</h1>", 1)
	html2 = strings.Replace(html2, "</main>", "<span>Info</span></main>", 1)
	res2, err := env.svc.SavePageVersion(env.ctx, projectID, page.ID, html2, "Ubah judul", SaveOptions{})
	if err != nil {
		t.Fatalf("SavePageVersion kedua: %v", err)
	}
	if res2.Version != 3 {
		t.Fatalf("versi kedua = %d, want 3", res2.Version)
	}
	if len(res2.AssignedKeys) != 1 || res2.AssignedKeys[0] != "page-span-01" {
		t.Fatalf("assignedKeys kedua = %v, want [page-span-01]", res2.AssignedKeys)
	}
	after, err := env.svc.GetPage(env.ctx, projectID, page.ID)
	if err != nil {
		t.Fatalf("GetPage setelah simpan kedua: %v", err)
	}
	if len(after.Nodes) != 6 {
		t.Fatalf("jumlah node setelah simpan kedua = %d, want 6", len(after.Nodes))
	}
	for _, n := range after.Nodes {
		if n.NodeKey == "page-h1-01" {
			if n.ID != h1.ID {
				t.Errorf("id node h1 berubah: %s → %s", h1.ID, n.ID)
			}
			if n.Label != "Judul Baru" {
				t.Errorf("label h1 = %q, want Judul Baru", n.Label)
			}
		}
		if n.NodeKey == "toko-main-01" {
			if n.ID != byKey["toko-main-01"].ID {
				t.Errorf("id node main berubah")
			}
			if n.PositionJSON != `{"x":10,"y":20}` || n.SpecJSON != `{"note":"tetap"}` {
				t.Errorf("posisi/spec main tertimpa: %q / %q", n.PositionJSON, n.SpecJSON)
			}
		}
		if n.NodeKey == "page-span-01" && (n.Tag != "span" || n.ParentKey != "toko-main-01" || n.Label != "Info") {
			t.Errorf("node span sistem = %+v", n)
		}
	}
	// Versi lama tetap ada; snapshot versi 3 memuat 6 node.
	versions, err = env.svc.ListVersions(env.ctx, projectID, page.ID)
	if err != nil || len(versions) != 3 {
		t.Fatalf("ListVersions setelah simpan kedua = %d, %v", len(versions), err)
	}
	if versions[0].Version != 3 || len(versions[0].Nodes) != 6 || len(versions[1].Nodes) != 5 || len(versions[2].Nodes) != 0 {
		t.Errorf("snapshot versi salah: v3=%d nodes, v2=%d nodes, v1=%d nodes",
			len(versions[0].Nodes), len(versions[1].Nodes), len(versions[2].Nodes))
	}
}

func TestSavePageLostNodeIDRequiresExplicitRemoval(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Form", "/form")
	htmlWithButton := `<main data-myflow-id="app-main-01"><button data-myflow-id="app-btn-01">Simpan</button></main>`
	res := saveHTML(t, env, projectID, page.ID, htmlWithButton, SaveOptions{})
	if res.Version != 2 || len(res.AssignedKeys) != 0 {
		t.Fatalf("simpan awal: version=%d assigned=%v", res.Version, res.AssignedKeys)
	}
	btn := env.nodeByKey(t, projectID, "app-btn-01")
	mainNode := env.nodeByKey(t, projectID, "app-main-01")
	// State & interaksi pada node yang nanti dihapus harus ikut ter-cascade.
	if _, err := env.svc.CreateState(env.ctx, projectID, btn.ID, StateInput{State: "hover", SpecJSON: `{"color":"#fff"}`}); err != nil {
		t.Fatalf("CreateState: %v", err)
	}
	if _, err := env.svc.CreateInteraction(env.ctx, projectID, btn.ID, InteractionInput{Event: "click", EffectType: "navigate", Target: "/sukses"}); err != nil {
		t.Fatalf("CreateInteraction: %v", err)
	}
	if n := env.countRows(t, "ui_node_relationships", "project_id = ?", projectID); n != 1 {
		t.Fatalf("relasi awal = %d, want 1", n)
	}

	// Menghapus ID tombol tanpa izin eksplisit → MF-VAL-NODE_ID_LOST, tanpa perubahan apa pun.
	lostHTML := `<main data-myflow-id="app-main-01"><p>tanpa tombol</p></main>`
	_, err := env.svc.SavePageVersion(env.ctx, projectID, page.ID, lostHTML, "", SaveOptions{})
	ae := requireCode(t, err, CodeNodeIDLost)
	keys, ok := ae.Details["nodeKeys"].([]string)
	if !ok || len(keys) != 1 || keys[0] != "app-btn-01" {
		t.Fatalf("detail nodeKeys = %#v, want [app-btn-01]", ae.Details["nodeKeys"])
	}
	if n := env.countRows(t, "ui_nodes", "page_id = ?", page.ID); n != 2 {
		t.Errorf("node berubah setelah error: %d", n)
	}
	if pageAfter, _ := env.svc.GetPage(env.ctx, projectID, page.ID); pageAfter.Page.Version != 2 {
		t.Errorf("versi berubah setelah error: %d", pageAfter.Page.Version)
	}
	if n := env.countRows(t, "ui_versions", "page_id = ?", page.ID); n != 2 {
		t.Errorf("baris versi bertambah setelah error: %d", n)
	}
	if env.auditCount(t, "ui.page.save") != 1 {
		t.Errorf("audit save bertambah setelah error: %d", env.auditCount(t, "ui.page.save"))
	}

	// AllowRemoveKeys yang tidak mencakup key hilang tetap ditolak.
	_, err = env.svc.SavePageVersion(env.ctx, projectID, page.ID, lostHTML, "", SaveOptions{
		AllowRemoveKeys: []string{"key-lain-01"},
	})
	requireCode(t, err, CodeNodeIDLost)

	// Izin eksplisit → node dihapus beserta state, interaksi, relasi.
	res, err = env.svc.SavePageVersion(env.ctx, projectID, page.ID, lostHTML, "Hapus tombol", SaveOptions{
		AllowRemoveKeys: []string{"app-btn-01"},
	})
	if err != nil {
		t.Fatalf("SavePageVersion dengan AllowRemoveKeys: %v", err)
	}
	if res.Version != 3 {
		t.Errorf("versi setelah hapus = %d, want 3", res.Version)
	}
	if len(res.AssignedKeys) != 1 || res.AssignedKeys[0] != "page-p-01" {
		t.Errorf("assignedKeys = %v, want [page-p-01]", res.AssignedKeys)
	}
	if n := env.countRows(t, "ui_nodes", "id = ?", btn.ID); n != 0 {
		t.Errorf("node tombol masih ada")
	}
	if n := env.countRows(t, "ui_states", "node_id = ?", btn.ID); n != 0 {
		t.Errorf("state node terhapus masih ada: %d", n)
	}
	if n := env.countRows(t, "ui_interactions", "node_id = ?", btn.ID); n != 0 {
		t.Errorf("interaksi node terhapus masih ada: %d", n)
	}
	if n := env.countRows(t, "ui_node_relationships", "to_node_id = ?", btn.ID); n != 0 {
		t.Errorf("relasi node terhapus masih ada: %d", n)
	}
	if rels := env.pageRelations(t, page.ID); len(rels) != 1 || rels[0] != "app-main-01>page-p-01" {
		t.Errorf("relasi setelah hapus tombol = %v, want [app-main-01>page-p-01]", rels)
	}
	if n := env.countRows(t, "ui_nodes", "id = ?", mainNode.ID); n != 1 {
		t.Errorf("node main ikut terhapus")
	}
	_, details := env.lastAuditDetails(t, "ui.page.save")
	removed, ok := details["removedKeys"].([]any)
	if !ok || len(removed) != 1 || removed[0] != "app-btn-01" {
		t.Errorf("audit removedKeys = %#v", details["removedKeys"])
	}

	// Key yang sudah dihapus boleh dipakai kembali (node baru, id baru).
	res, err = env.svc.SavePageVersion(env.ctx, projectID, page.ID,
		`<main data-myflow-id="app-main-01"><button data-myflow-id="app-btn-01">Kembali</button><p data-myflow-id="page-p-01">tetap</p></main>`, "", SaveOptions{})
	if err != nil {
		t.Fatalf("SavePageVersion pakai ulang key: %v", err)
	}
	if res.Version != 4 {
		t.Errorf("versi = %d, want 4", res.Version)
	}
	reused := env.nodeByKey(t, projectID, "app-btn-01")
	if reused.ID == btn.ID {
		t.Errorf("node daur ulang memakai id lama")
	}
}

func TestSavePageRejectsInvalidNodeIDs(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	otherProject := env.createProject(t, "Lain")
	page := env.createPage(t, projectID, "Satu", "/satu")
	page2 := env.createPage(t, projectID, "Dua", "/dua")
	otherPage := env.createPage(t, otherProject, "Lain", "/lain")

	t.Run("duplikat dalam HTML", func(t *testing.T) {
		html := `<div data-myflow-id="dup-01">a</div><span data-myflow-id="dup-01">b</span>`
		_, err := env.svc.SavePageVersion(env.ctx, projectID, page.ID, html, "", SaveOptions{})
		ae := requireCode(t, err, CodeNodeIDDuplicate)
		keys, ok := ae.Details["nodeKeys"].([]string)
		if !ok || len(keys) != 1 || keys[0] != "dup-01" {
			t.Errorf("detail nodeKeys = %#v", ae.Details["nodeKeys"])
		}
	})

	formatCases := []string{
		"Upper-01",
		"single",
		"a--b",
		"a-b-c-d-e-f-g-h",
		"x-" + strings.Repeat("a", 63),
		"-awal-01",
		"akhir-01-",
	}
	for _, key := range formatCases {
		t.Run("format "+key, func(t *testing.T) {
			html := `<div data-myflow-id="` + key + `">x</div>`
			_, err := env.svc.SavePageVersion(env.ctx, projectID, page.ID, html, "", SaveOptions{})
			ae := requireCode(t, err, CodeNodeIDFormat)
			keys, ok := ae.Details["nodeKeys"].([]string)
			if !ok || len(keys) != 1 || keys[0] != key {
				t.Errorf("detail nodeKeys = %#v, want [%s]", ae.Details["nodeKeys"], key)
			}
		})
	}

	// Key yang sama di proyek lain sah (keunikan node_key per proyek).
	if _, err := env.svc.SavePageVersion(env.ctx, otherProject, otherPage.ID, `<div data-myflow-id="shared-key-01">x</div>`, "", SaveOptions{}); err != nil {
		t.Fatalf("proyek lain harus boleh memakai key sama: %v", err)
	}
	if _, err := env.svc.SavePageVersion(env.ctx, projectID, page.ID, `<div data-myflow-id="shared-key-01">x</div>`, "", SaveOptions{}); err != nil {
		t.Fatalf("proyek ini harus boleh memakai key sama dengan proyek lain: %v", err)
	}

	// Key milik halaman lain di proyek yang sama → asing.
	saveHTML(t, env, projectID, page2.ID, `<div data-myflow-id="other-page-key-01">x</div>`, SaveOptions{})
	junk := env.createPage(t, projectID, "Tiga", "/tiga")
	_, err := env.svc.SavePageVersion(env.ctx, projectID, junk.ID, `<div data-myflow-id="other-page-key-01">x</div>`, "", SaveOptions{})
	ae := requireCode(t, err, CodeNodeIDForeign)
	if keys, ok := ae.Details["nodeKeys"].([]string); !ok || len(keys) != 1 || keys[0] != "other-page-key-01" {
		t.Errorf("detail nodeKeys halaman lain = %#v", ae.Details["nodeKeys"])
	}

	// Tidak ada perubahan DB akibat penolakan.
	if n := env.countRows(t, "ui_nodes", "page_id = ?", junk.ID); n != 0 {
		t.Errorf("node halaman bertambah setelah penolakan: %d", n)
	}
	if cur, _ := env.svc.GetPage(env.ctx, projectID, junk.ID); cur.Page.Version != 1 {
		t.Errorf("versi berubah setelah penolakan: %d", cur.Page.Version)
	}
}

func TestSavePageAssignsEmptyKeyAndRejectsHugeHTML(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Form", "/form")

	html := `<div data-myflow-id="  "><span data-myflow-id="">x</span></div>`
	res, err := env.svc.SavePageVersion(env.ctx, projectID, page.ID, html, "", SaveOptions{})
	if err != nil {
		t.Fatalf("SavePageVersion: %v", err)
	}
	if len(res.AssignedKeys) != 2 || res.AssignedKeys[0] != "page-div-01" || res.AssignedKeys[1] != "page-span-01" {
		t.Fatalf("assignedKeys = %v", res.AssignedKeys)
	}
	if strings.Contains(res.HTML, `data-myflow-id=""`) || strings.Contains(res.HTML, `data-myflow-id="  "`) {
		t.Errorf("atribut ID kosong tidak diganti: %s", res.HTML)
	}
	if strings.Count(res.HTML, `data-myflow-id="page-div-01"`) != 1 {
		t.Errorf("key div tidak tepat satu: %s", res.HTML)
	}
	span := env.nodeByKey(t, projectID, "page-span-01")
	if span.ParentKey != "page-div-01" {
		t.Errorf("parent span = %q, want page-div-01", span.ParentKey)
	}

	huge := strings.Repeat("a", maxHTMLLen+1)
	_, err = env.svc.SavePageVersion(env.ctx, projectID, page.ID, huge, "", SaveOptions{
		AllowRemoveKeys: []string{"page-div-01", "page-span-01"},
	})
	if err == nil {
		t.Fatal("HTML terlalu besar harus ditolak")
	}
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "html" {
		t.Errorf("detail field = %v, want html", ae.Details["field"])
	}
}

func TestSystemAssignedKeysUniqueAcrossProject(t *testing.T) {
	env := newTestEnv(t)
	p1 := env.createProject(t, "P1")
	p2 := env.createProject(t, "P2")
	page1 := env.createPage(t, p1, "Satu", "/satu")
	page2 := env.createPage(t, p1, "Dua", "/dua")
	page3 := env.createPage(t, p1, "Tiga", "/tiga")
	page4 := env.createPage(t, p1, "Empat", "/empat")
	other := env.createPage(t, p2, "Lain", "/lain")

	r1 := saveHTML(t, env, p1, page1.ID, `<div><span>x</span></div>`, SaveOptions{})
	if len(r1.AssignedKeys) != 2 || r1.AssignedKeys[0] != "page-div-01" || r1.AssignedKeys[1] != "page-span-01" {
		t.Fatalf("page1 assigned = %v", r1.AssignedKeys)
	}
	r2 := saveHTML(t, env, p1, page2.ID, `<div>y</div>`, SaveOptions{})
	if len(r2.AssignedKeys) != 1 || r2.AssignedKeys[0] != "page-div-02" {
		t.Fatalf("page2 assigned = %v, want [page-div-02]", r2.AssignedKeys)
	}
	// Proyek lain punya penomoran sendiri.
	ro := saveHTML(t, env, p2, other.ID, `<div>z</div>`, SaveOptions{})
	if len(ro.AssignedKeys) != 1 || ro.AssignedKeys[0] != "page-div-01" {
		t.Fatalf("proyek lain assigned = %v, want [page-div-01]", ro.AssignedKeys)
	}
	// Key eksplisit yang mirip prefix sistem ikut dihindari.
	saveHTML(t, env, p1, page3.ID, `<p data-myflow-id="page-div-03">x</p>`, SaveOptions{})
	r4 := saveHTML(t, env, p1, page4.ID, `<div>q</div>`, SaveOptions{})
	if len(r4.AssignedKeys) != 1 || r4.AssignedKeys[0] != "page-div-04" {
		t.Fatalf("page4 assigned = %v, want [page-div-04]", r4.AssignedKeys)
	}
	// Semua key sistem memenuhi format §6 dan unik per proyek.
	rows, err := env.db.QueryContext(env.ctx, `SELECT node_key FROM ui_nodes WHERE project_id = ?`, p1)
	if err != nil {
		t.Fatalf("query keys: %v", err)
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if seen[k] {
			t.Errorf("key duplikat %s", k)
		}
		seen[k] = true
		if len(k) > 64 || !nodeKeyRe.MatchString(k) {
			t.Errorf("key tidak memenuhi format §6: %q", k)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows.Err: %v", err)
	}
}

func TestNodeRelationshipsMaintainedOnReparent(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Halaman", "/halaman")

	html1 := `<section data-myflow-id="pg-sec-01"><div data-myflow-id="pg-a-01">A</div><div data-myflow-id="pg-b-01">B</div></section>`
	saveHTML(t, env, projectID, page.ID, html1, SaveOptions{})
	sec := env.nodeByKey(t, projectID, "pg-sec-01")
	a := env.nodeByKey(t, projectID, "pg-a-01")
	b := env.nodeByKey(t, projectID, "pg-b-01")
	if got := env.pageRelations(t, page.ID); len(got) != 2 || !hasString(got, "pg-sec-01>pg-a-01") || !hasString(got, "pg-sec-01>pg-b-01") {
		t.Fatalf("relasi awal = %v", got)
	}

	// B dipindahkan menjadi anak A (ID tetap; relasi lama diganti).
	html2 := `<section data-myflow-id="pg-sec-01"><div data-myflow-id="pg-a-01"><div data-myflow-id="pg-b-01">B</div></div></section>`
	saveHTML(t, env, projectID, page.ID, html2, SaveOptions{})
	got := env.pageRelations(t, page.ID)
	if len(got) != 2 || !hasString(got, "pg-sec-01>pg-a-01") || !hasString(got, "pg-a-01>pg-b-01") {
		t.Fatalf("relasi setelah reparent = %v", got)
	}
	if secNow := env.nodeByKey(t, projectID, "pg-sec-01"); secNow.ID != sec.ID {
		t.Errorf("id sec berubah")
	}
	if aNow := env.nodeByKey(t, projectID, "pg-a-01"); aNow.ID != a.ID || aNow.ParentKey != "pg-sec-01" {
		t.Errorf("node a berubah: %+v", aNow)
	}
	if bNow := env.nodeByKey(t, projectID, "pg-b-01"); bNow.ID != b.ID || bNow.ParentKey != "pg-a-01" {
		t.Errorf("node b tidak reparent: %+v", bNow)
	}

	// B menjadi root: tidak ada relasi parent_child yang tersisa untuk B.
	html3 := `<section data-myflow-id="pg-sec-01"><div data-myflow-id="pg-a-01">A</div></section><div data-myflow-id="pg-b-01">B</div>`
	saveHTML(t, env, projectID, page.ID, html3, SaveOptions{})
	got = env.pageRelations(t, page.ID)
	if len(got) != 1 || got[0] != "pg-sec-01>pg-a-01" {
		t.Fatalf("relasi setelah b jadi root = %v", got)
	}
	if bNow := env.nodeByKey(t, projectID, "pg-b-01"); bNow.ParentID != "" || bNow.ID != b.ID {
		t.Errorf("node b root = %+v", bNow)
	}
	// UiNodeRelations(child) melaporkan relasi masuk & keluar.
	rels, err := env.svc.ListNodeRelations(env.ctx, a.ID)
	if err != nil {
		t.Fatalf("ListNodeRelations: %v", err)
	}
	if len(rels) != 1 || rels[0].Relation != RelationParentChild || rels[0].FromNodeKey != "pg-sec-01" ||
		rels[0].ToNodeKey != "pg-a-01" || rels[0].Direction != "in" {
		t.Errorf("relasi node a = %+v", rels)
	}
	rels, err = env.svc.ListNodeRelations(env.ctx, sec.ID)
	if err != nil || len(rels) != 1 || rels[0].Direction != "out" || rels[0].ToNodeKey != "pg-a-01" {
		t.Errorf("relasi node sec = %+v, %v", rels, err)
	}
}

func TestRestorePageVersionCreatesNewVersion(t *testing.T) {
	env := newTestEnv(t)
	idx := &recordingIndexer{}
	env.svc.SetIndexer(idx)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Halaman", "/halaman")

	htmlA := `<main data-myflow-id="rp-main-01"><button data-myflow-id="rp-btn-a-01">A</button></main>`
	resV2 := saveHTML(t, env, projectID, page.ID, htmlA, SaveOptions{})
	aBefore := env.nodeByKey(t, projectID, "rp-btn-a-01")
	mainBefore := env.nodeByKey(t, projectID, "rp-main-01")
	env.insertRaw(t, `UPDATE ui_nodes SET spec_json = ?, position_json = ? WHERE node_key = ?`,
		`{"tone":"primary"}`, `{"x":5}`, "rp-btn-a-01")
	// Simpan ulang HTML yang sama sebagai versi 3 agar snapshot memuat spec/posisi di atas.
	saveHTML(t, env, projectID, page.ID, resV2.HTML, SaveOptions{})

	htmlB := `<main data-myflow-id="rp-main-01"><button data-myflow-id="rp-btn-c-01">C</button></main>`
	saveHTML(t, env, projectID, page.ID, htmlB, SaveOptions{AllowRemoveKeys: []string{"rp-btn-a-01"}})
	cNode := env.nodeByKey(t, projectID, "rp-btn-c-01")
	if _, err := env.svc.CreateInteraction(env.ctx, projectID, cNode.ID, InteractionInput{Event: "click", EffectType: "show_modal"}); err != nil {
		t.Fatalf("CreateInteraction pada C: %v", err)
	}
	if _, err := env.svc.CreateState(env.ctx, projectID, mainBefore.ID, StateInput{State: "default"}); err != nil {
		t.Fatalf("CreateState pada main: %v", err)
	}

	// Pulihkan versi 3 → versi baru 5; riwayat tidak dihapus.
	res, err := env.svc.RestorePageVersion(env.ctx, projectID, page.ID, 3, "")
	if err != nil {
		t.Fatalf("RestorePageVersion: %v", err)
	}
	if res.Version != 5 || res.Page.Version != 5 {
		t.Fatalf("versi setelah restore = %d / %d, want 5", res.Version, res.Page.Version)
	}
	if res.HTML != resV2.HTML {
		t.Errorf("HTML hasil restore tidak sama dengan versi 3 (HTML A)")
	}
	if len(res.AssignedKeys) != 0 {
		t.Errorf("assignedKeys restore = %v, want kosong", res.AssignedKeys)
	}
	versions, err := env.svc.ListVersions(env.ctx, projectID, page.ID)
	if err != nil || len(versions) != 5 {
		t.Fatalf("ListVersions setelah restore = %d, %v", len(versions), err)
	}
	if versions[0].Version != 5 || versions[0].Note != "Dipulihkan dari versi 3" || versions[0].Author != "user" {
		t.Errorf("versi 5 = %+v", versions[0])
	}
	for i, wantVer := range []int{5, 4, 3, 2, 1} {
		if versions[i].Version != wantVer {
			t.Errorf("urutan riwayat[%d] = %d, want %d", i, versions[i].Version, wantVer)
		}
	}
	// Node: A kembali (id baru karena node lama sudah dihapus), C hilang.
	detail, err := env.svc.GetPage(env.ctx, projectID, page.ID)
	if err != nil {
		t.Fatalf("GetPage: %v", err)
	}
	if len(detail.Nodes) != 2 {
		t.Fatalf("node setelah restore = %d, want 2", len(detail.Nodes))
	}
	byKey := map[string]Node{}
	for _, n := range detail.Nodes {
		byKey[n.NodeKey] = n
	}
	aAfter, ok := byKey["rp-btn-a-01"]
	if !ok {
		t.Fatal("node rp-btn-a-01 tidak kembali")
	}
	if aAfter.ID == aBefore.ID {
		t.Errorf("node A harus dibuat ulang dengan id baru setelah dihapus")
	}
	if aAfter.Label != "A" || aAfter.ParentKey != "rp-main-01" {
		t.Errorf("node A hasil restore = %+v", aAfter)
	}
	// Spec & posisi dari snapshot versi 3 ikut dipulihkan.
	if aAfter.SpecJSON != `{"tone":"primary"}` || aAfter.PositionJSON != `{"x":5}` {
		t.Errorf("spec/posisi A hasil restore = %q / %q", aAfter.SpecJSON, aAfter.PositionJSON)
	}
	if mainAfter := byKey["rp-main-01"]; mainAfter.ID != mainBefore.ID {
		t.Errorf("node main harus mempertahankan id lama")
	}
	if n := env.countRows(t, "ui_nodes", "id = ?", cNode.ID); n != 0 {
		t.Errorf("node C masih ada setelah restore")
	}
	if n := env.countRows(t, "ui_interactions", "node_id = ?", cNode.ID); n != 0 {
		t.Errorf("interaksi node C tidak ter-cascade")
	}
	if n := env.countRows(t, "ui_states", "node_id = ?", mainBefore.ID); n != 1 {
		t.Errorf("state node main hilang setelah restore")
	}
	if env.auditCount(t, "ui.page.restore") != 1 {
		t.Errorf("audit ui.page.restore = %d", env.auditCount(t, "ui.page.restore"))
	}
	_, details := env.lastAuditDetails(t, "ui.page.restore")
	if details["fromVersion"] != float64(3) || details["version"] != float64(5) {
		t.Errorf("audit restore details = %+v", details)
	}
	if idx.count(knowledge.EntityUIPage, page.ID) == 0 {
		t.Errorf("hook knowledge page tidak dipanggil saat restore: %+v", idx.calls)
	}

	// Spesifikasi node yang berubah setelah snapshot dikembalikan ke snapshot.
	env.insertRaw(t, `UPDATE ui_nodes SET spec_json = ? WHERE node_key = ?`, `{"tone":"danger"}`, "rp-btn-a-01")
	res, err = env.svc.RestorePageVersion(env.ctx, projectID, page.ID, 3, "Kembalikan desain awal")
	if err != nil {
		t.Fatalf("RestorePageVersion kedua: %v", err)
	}
	if res.Version != 6 {
		t.Errorf("versi restore kedua = %d, want 6", res.Version)
	}
	versions, _ = env.svc.ListVersions(env.ctx, projectID, page.ID)
	if len(versions) != 6 || versions[0].Note != "Kembalikan desain awal" {
		t.Errorf("versi 6 tidak tersimpan: %+v", versions[0])
	}
	if aRestored := env.nodeByKey(t, projectID, "rp-btn-a-01"); aRestored.SpecJSON != `{"tone":"primary"}` {
		t.Errorf("spec A restore kedua = %q, want snapshot versi 3", aRestored.SpecJSON)
	}

	// Versi tidak ada → 404, tanpa perubahan.
	if _, err := env.svc.RestorePageVersion(env.ctx, projectID, page.ID, 99, ""); err == nil {
		t.Fatal("restore versi tidak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if cur, _ := env.svc.GetPage(env.ctx, projectID, page.ID); cur.Page.Version != 6 {
		t.Errorf("versi berubah setelah restore gagal: %d", cur.Page.Version)
	}
}
