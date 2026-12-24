package uiux

import (
	"encoding/json"
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func TestNodeStatesCRUD(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Tombol", "/tombol")
	res := saveHTML(t, env, projectID, page.ID,
		`<main data-myflow-id="st-main-01"><button data-myflow-id="st-btn-01">Simpan</button></main>`, SaveOptions{})
	node := env.nodeByKey(t, projectID, "st-btn-01")
	main := env.nodeByKey(t, projectID, "st-main-01")
	_ = res

	// Create dengan spec JSON dinormalisasi; kosong menjadi {}.
	created, err := env.svc.CreateState(env.ctx, projectID, node.ID, StateInput{
		State:    " default ",
		SpecJSON: `{"color": "#fff", "weight": 600}`,
	})
	if err != nil {
		t.Fatalf("CreateState: %v", err)
	}
	if created.ID == "" || created.NodeID != node.ID || created.ProjectID != projectID || created.State != "default" {
		t.Fatalf("state dibuat = %+v", created)
	}
	if created.SpecJSON != `{"color":"#fff","weight":600}` {
		t.Errorf("spec dinormalisasi = %s", created.SpecJSON)
	}
	empty, err := env.svc.CreateState(env.ctx, projectID, node.ID, StateInput{State: "hover"})
	if err != nil {
		t.Fatalf("CreateState spec kosong: %v", err)
	}
	if empty.SpecJSON != "{}" {
		t.Errorf("spec kosong = %q, want {}", empty.SpecJSON)
	}
	if env.auditCount(t, "ui.state.create") != 2 {
		t.Errorf("audit ui.state.create = %d", env.auditCount(t, "ui.state.create"))
	}
	_, details := env.lastAuditDetails(t, "ui.state.create")
	if details["nodeKey"] != "st-btn-01" || details["state"] != "hover" {
		t.Errorf("audit details = %+v", details)
	}

	// List terfilter node, urut dibuat.
	list, err := env.svc.ListStates(env.ctx, projectID, node.ID)
	if err != nil || len(list) != 2 || list[0].State != "default" || list[1].State != "hover" {
		t.Fatalf("ListStates = %+v, %v", list, err)
	}

	// Duplikat state pada node yang sama → konflik.
	_, err = env.svc.CreateState(env.ctx, projectID, node.ID, StateInput{State: "default"})
	ae := requireCode(t, err, apperr.CodeDBConflict)
	if ae.Details["field"] != "state" {
		t.Errorf("detail field duplikat = %v", ae.Details["field"])
	}

	// State invalid, spec invalid, node proyek lain / node tidak ada.
	badStates := []string{"pressed", "", "HOVER!"}
	for _, s := range badStates {
		_, err := env.svc.CreateState(env.ctx, projectID, node.ID, StateInput{State: s})
		if err == nil {
			t.Errorf("state %q harus ditolak", s)
			continue
		}
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != "state" {
			t.Errorf("state %q detail field = %v", s, ae.Details["field"])
		}
	}
	badSpecs := []string{"bukan json", "[1,2]", "null", `"teks"`, `{"x":"` + strings.Repeat("y", maxSpecLen) + `"}`}
	for _, spec := range badSpecs {
		_, err := env.svc.CreateState(env.ctx, projectID, node.ID, StateInput{State: "focus", SpecJSON: spec})
		if err == nil {
			t.Errorf("spec %q harus ditolak", spec)
			continue
		}
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != "specJson" {
			t.Errorf("spec %q detail field = %v", spec, ae.Details["field"])
		}
	}
	if _, err := env.svc.CreateState(env.ctx, projectID, "tidak-ada", StateInput{State: "focus"}); err == nil {
		t.Fatal("CreateState node tidak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	otherProject := env.createProject(t, "Lain")
	if _, err := env.svc.CreateState(env.ctx, otherProject, node.ID, StateInput{State: "focus"}); err == nil {
		t.Fatal("CreateState lintas proyek harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := env.svc.ListStates(env.ctx, otherProject, node.ID); err == nil {
		t.Fatal("ListStates lintas proyek harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}

	// Update: ganti state & spec; konflik dengan state lain ditolak; node lain ditolak.
	updated, err := env.svc.UpdateState(env.ctx, projectID, node.ID, created.ID, StateInput{
		State: "focus", SpecJSON: `{"outline":"2px solid"}`,
	})
	if err != nil {
		t.Fatalf("UpdateState: %v", err)
	}
	if updated.State != "focus" || updated.SpecJSON != `{"outline":"2px solid"}` {
		t.Errorf("state update = %+v", updated)
	}
	if env.auditCount(t, "ui.state.update") != 1 {
		t.Errorf("audit ui.state.update = %d", env.auditCount(t, "ui.state.update"))
	}
	_, err = env.svc.UpdateState(env.ctx, projectID, node.ID, created.ID, StateInput{State: "hover"})
	if err == nil {
		t.Fatal("UpdateState ke state yang sudah ada harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeDBConflict)
	}
	if _, err := env.svc.UpdateState(env.ctx, projectID, main.ID, created.ID, StateInput{State: "focus"}); err == nil {
		t.Fatal("UpdateState node salah harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}

	// Delete: id salah / node lain ditolak, lalu sukses.
	if err := env.svc.DeleteState(env.ctx, projectID, main.ID, created.ID); err == nil {
		t.Fatal("DeleteState node salah harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if err := env.svc.DeleteState(env.ctx, projectID, node.ID, created.ID); err != nil {
		t.Fatalf("DeleteState: %v", err)
	}
	if env.auditCount(t, "ui.state.delete") != 1 {
		t.Errorf("audit ui.state.delete = %d", env.auditCount(t, "ui.state.delete"))
	}
	list, err = env.svc.ListStates(env.ctx, projectID, node.ID)
	if err != nil || len(list) != 1 || list[0].State != "hover" {
		t.Fatalf("ListStates setelah delete = %+v, %v", list, err)
	}
	if err := env.svc.DeleteState(env.ctx, projectID, node.ID, created.ID); err == nil {
		t.Fatal("DeleteState id terhapus harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestNodeInteractionsCRUD(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Tombol", "/tombol")
	saveHTML(t, env, projectID, page.ID,
		`<main data-myflow-id="ix-main-01"><button data-myflow-id="ix-btn-01">Simpan</button></main>`, SaveOptions{})
	node := env.nodeByKey(t, projectID, "ix-btn-01")

	created, err := env.svc.CreateInteraction(env.ctx, projectID, node.ID, InteractionInput{
		Event:      "Click",
		EffectType: "NAVIGATE",
		Target:     "/produk",
		SpecJSON:   `{"method":"push"}`,
	})
	if err != nil {
		t.Fatalf("CreateInteraction: %v", err)
	}
	if created.Event != "click" || created.EffectType != "navigate" || created.Target != "/produk" ||
		created.SpecJSON != `{"method":"push"}` || created.NodeID != node.ID {
		t.Errorf("interaksi dibuat = %+v", created)
	}
	second, err := env.svc.CreateInteraction(env.ctx, projectID, node.ID, InteractionInput{
		Event: "submit", EffectType: "api_call",
	})
	if err != nil {
		t.Fatalf("CreateInteraction api_call: %v", err)
	}
	if second.SpecJSON != "{}" || second.Target != "" {
		t.Errorf("interaksi kedua = %+v", second)
	}
	if env.auditCount(t, "ui.interaction.create") != 2 {
		t.Errorf("audit ui.interaction.create = %d", env.auditCount(t, "ui.interaction.create"))
	}
	_, details := env.lastAuditDetails(t, "ui.interaction.create")
	if details["nodeKey"] != "ix-btn-01" || details["event"] != "submit" || details["effectType"] != "api_call" {
		t.Errorf("audit details = %+v", details)
	}

	// Validasi event, effect_type, target, spec.
	bad := []struct {
		input InteractionInput
		field string
	}{
		{InteractionInput{Event: "", EffectType: "navigate"}, "event"},
		{InteractionInput{Event: "1klik", EffectType: "navigate"}, "event"},
		{InteractionInput{Event: "klik sekali", EffectType: "navigate"}, "event"},
		{InteractionInput{Event: "click", EffectType: ""}, "effectType"},
		{InteractionInput{Event: "click", EffectType: "api-call"}, "effectType"},
		{InteractionInput{Event: "click", EffectType: "navigate", Target: strings.Repeat("t", maxInteractionTargetLen+1)}, "target"},
		{InteractionInput{Event: "click", EffectType: "navigate", SpecJSON: "rusak"}, "specJson"},
		{InteractionInput{Event: "click", EffectType: "navigate", SpecJSON: "[1]"}, "specJson"},
	}
	for _, tc := range bad {
		_, err := env.svc.CreateInteraction(env.ctx, projectID, node.ID, tc.input)
		if err == nil {
			t.Errorf("input %+v harus ditolak", tc.input)
			continue
		}
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != tc.field {
			t.Errorf("input %+v detail field = %v, want %s", tc.input, ae.Details["field"], tc.field)
		}
	}

	list, err := env.svc.ListInteractions(env.ctx, projectID, node.ID)
	if err != nil || len(list) != 2 || list[0].ID != created.ID || list[1].ID != second.ID {
		t.Fatalf("ListInteractions = %+v, %v", list, err)
	}
	otherProject := env.createProject(t, "Lain")
	if _, err := env.svc.CreateInteraction(env.ctx, otherProject, node.ID, InteractionInput{Event: "click", EffectType: "navigate"}); err == nil {
		t.Fatal("CreateInteraction lintas proyek harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}

	updated, err := env.svc.UpdateInteraction(env.ctx, projectID, node.ID, created.ID, InteractionInput{
		Event: "change", EffectType: "validate", Target: "#form-produk", SpecJSON: `{"rule":"required"}`,
	})
	if err != nil {
		t.Fatalf("UpdateInteraction: %v", err)
	}
	if updated.Event != "change" || updated.EffectType != "validate" || updated.Target != "#form-produk" {
		t.Errorf("interaksi update = %+v", updated)
	}
	if env.auditCount(t, "ui.interaction.update") != 1 {
		t.Errorf("audit ui.interaction.update = %d", env.auditCount(t, "ui.interaction.update"))
	}
	if _, err := env.svc.UpdateInteraction(env.ctx, projectID, "node-lain", created.ID, InteractionInput{Event: "click", EffectType: "navigate"}); err == nil {
		t.Fatal("UpdateInteraction node salah harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if err := env.svc.DeleteInteraction(env.ctx, projectID, "node-lain", created.ID); err == nil {
		t.Fatal("DeleteInteraction node salah harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if err := env.svc.DeleteInteraction(env.ctx, projectID, node.ID, created.ID); err != nil {
		t.Fatalf("DeleteInteraction: %v", err)
	}
	if env.auditCount(t, "ui.interaction.delete") != 1 {
		t.Errorf("audit ui.interaction.delete = %d", env.auditCount(t, "ui.interaction.delete"))
	}
	list, err = env.svc.ListInteractions(env.ctx, projectID, node.ID)
	if err != nil || len(list) != 1 || list[0].ID != second.ID {
		t.Fatalf("ListInteractions setelah delete = %+v, %v", list, err)
	}
	if err := env.svc.DeleteInteraction(env.ctx, projectID, node.ID, created.ID); err == nil {
		t.Fatal("DeleteInteraction id terhapus harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestNodeRelationsList(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	page := env.createPage(t, projectID, "Form", "/form")
	saveHTML(t, env, projectID, page.ID,
		`<form data-myflow-id="rel-form-01"><button data-myflow-id="rel-btn-01">Kirim</button></form>`, SaveOptions{})
	form := env.nodeByKey(t, projectID, "rel-form-01")
	btn := env.nodeByKey(t, projectID, "rel-btn-01")

	// Tambahkan relasi triggers manual (bukan parent_child).
	env.insertRaw(t, `INSERT INTO ui_node_relationships(id, project_id, from_node_id, to_node_id, relation, created_at)
		VALUES (?, ?, ?, ?, 'triggers', ?)`, "rel-trigger-1", projectID, btn.ID, form.ID, "2026-01-01T00:00:00Z")

	rels, err := env.svc.ListNodeRelations(env.ctx, btn.ID)
	if err != nil {
		t.Fatalf("ListNodeRelations: %v", err)
	}
	if len(rels) != 2 {
		t.Fatalf("relasi tombol = %d, want 2: %+v", len(rels), rels)
	}
	byRel := map[string]NodeRelation{}
	for _, r := range rels {
		byRel[r.Relation+"-"+r.Direction] = r
	}
	pc, ok := byRel["parent_child-in"]
	if !ok || pc.FromNodeKey != "rel-form-01" || pc.ToNodeKey != "rel-btn-01" || pc.FromNodeID != form.ID || pc.ToNodeID != btn.ID {
		t.Errorf("relasi parent_child masuk = %+v (semua: %+v)", pc, rels)
	}
	tr, ok := byRel["triggers-out"]
	if !ok || tr.FromNodeKey != "rel-btn-01" || tr.ToNodeKey != "rel-form-01" || tr.ID != "rel-trigger-1" {
		t.Errorf("relasi triggers keluar = %+v (semua: %+v)", tr, rels)
	}

	// Node tidak ada → 404.
	if _, err := env.svc.ListNodeRelations(env.ctx, "tidak-ada"); err == nil {
		t.Fatal("ListNodeRelations node tidak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestPageUXFlowJSONShape(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")
	p := env.createPage(t, projectID, "Alur", "/alur")
	updated, err := env.svc.UpdatePage(env.ctx, projectID, p.ID, PageInput{
		Name: "Alur", Route: "/alur",
		UXFlow: []FlowTransition{{FromNode: "alur-btn-01", Event: "click", ToPage: "/tujuan"}},
	})
	if err != nil {
		t.Fatalf("UpdatePage: %v", err)
	}
	var raw string
	if err := env.db.QueryRowContext(env.ctx, `SELECT ux_flow_json FROM ui_pages WHERE id = ?`, p.ID).Scan(&raw); err != nil {
		t.Fatalf("baca ux_flow_json: %v", err)
	}
	var decoded []map[string]any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		t.Fatalf("ux_flow_json tidak valid: %v (%s)", err, raw)
	}
	if len(decoded) != 1 || decoded[0]["from_node"] != "alur-btn-01" || decoded[0]["event"] != "click" || decoded[0]["to_page"] != "/tujuan" {
		t.Errorf("bentuk JSON ux_flow_json = %s", raw)
	}
	if len(updated.UXFlow) != 1 || updated.UXFlow[0].ToPage != "/tujuan" {
		t.Errorf("UXFlow hasil = %+v", updated.UXFlow)
	}
}
