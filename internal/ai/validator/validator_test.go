package validator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"myflow/internal/ai/providers"
	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
)

func execExec(t *testing.T, d *db.DB, q string, args ...any) {
	t.Helper()
	if _, err := d.ExecContext(context.Background(), q, args...); err != nil {
		t.Fatalf("exec %q: %v", q, err)
	}
}

func seedProject(t *testing.T, d *db.DB) string {
	t.Helper()
	now := db.NowUTC()
	const id = "proj-a"
	execExec(t, d, `INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES (?, 'Proyek A', '', 'active', ?, ?)`, id, now, now)
	return id
}

func TestValidateSchemaAndMalformedJSON(t *testing.T) {
	ctx := context.Background()

	// Valid.
	res, err := Validate(ctx, "requirement_draft", `{"requirements":[{"title":"Login","description":"Pengguna bisa masuk","kind":"functional"}]}`, ExtraChecks{})
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if !res.Valid || len(res.Errors) != 0 {
		t.Fatalf("res = %+v", res)
	}
	data, _ := res.Data.(map[string]any)
	if reqs, _ := data["requirements"].([]any); len(reqs) != 1 {
		t.Errorf("Data = %+v", res.Data)
	}

	// Field wajib hilang.
	res, err = Validate(ctx, "requirement_draft", `{"requirements":[{"description":"x","kind":"functional"}]}`, ExtraChecks{})
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if res.Valid || len(res.Errors) == 0 {
		t.Fatalf("harus invalid: %+v", res)
	}
	if !strings.Contains(strings.Join(res.Errors, "\n"), "title") {
		t.Errorf("errors tidak menyebut title: %v", res.Errors)
	}

	// Enum salah.
	res, _ = Validate(ctx, "requirement_draft", `{"requirements":[{"title":"T","description":"d","kind":"aneh"}]}`, ExtraChecks{})
	if res.Valid {
		t.Fatal("enum salah harus invalid")
	}

	// JSON rusak.
	res, err = Validate(ctx, "requirement_draft", `{"requirements":`, ExtraChecks{})
	if err != nil {
		t.Fatalf("malformed JSON harus menghasilkan Valid=false, bukan error: %v", err)
	}
	if res.Valid || len(res.Errors) == 0 {
		t.Fatalf("JSON rusak harus invalid: %+v", res)
	}

	// Data tambahan setelah objek JSON valid (termasuk teks non-JSON) ditolak.
	for _, raw := range []string{
		`{"requirements":[]} tambahan`,
		`{"requirements":[]}{"x":1}`,
	} {
		res, err = Validate(ctx, "requirement_draft", raw, ExtraChecks{})
		if err != nil {
			t.Fatalf("trailing data harus Valid=false, bukan error: %v", err)
		}
		if res.Valid {
			t.Errorf("data setelah JSON harus ditolak: %s", raw)
		}
	}

	// Schema asing → error.
	if _, err := Validate(ctx, "tidak_ada", `{}`, ExtraChecks{}); err == nil {
		t.Fatal("schema asing harus error")
	} else {
		ae := apperr.From(err)
		if ae.Code != apperr.CodeValInvalid {
			t.Errorf("code = %q", ae.Code)
		}
	}
}

func TestValidateRelationalChecksProjectScoped(t *testing.T) {
	d := dbtest.OpenTemp(t)
	projectID := seedProject(t, d)
	now := db.NowUTC()
	execExec(t, d, `INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES ('proj-b', 'Proyek B', '', 'active', ?, ?)`, now, now)

	execExec(t, d, `INSERT INTO ui_pages(id, project_id, name, route, created_at, updated_at) VALUES ('page-a', ?, 'Produk', '/produk', ?, ?)`, projectID, now, now)
	execExec(t, d, `INSERT INTO ui_pages(id, project_id, name, route, created_at, updated_at) VALUES ('page-b', 'proj-b', 'Lain', '/lain', ?, ?)`, now, now)
	execExec(t, d, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, created_at, updated_at) VALUES ('n-a', ?, 'page-a', 'produk-btn-simpan-01', ?, ?)`, projectID, now, now)
	execExec(t, d, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, created_at, updated_at) VALUES ('n-b', 'proj-b', 'page-b', 'lain-btn-simpan-01', ?, ?)`, now, now)

	extra := ExtraChecks{DB: d, ProjectID: projectID}
	ctx := context.Background()

	// Usulan UX untuk node halaman proyek sendiri valid.
	res, err := Validate(ctx, "ux_suggestion",
		`{"page_id":"page-a","states":[{"node_key":"produk-btn-simpan-01","state":"hover"}],"interactions":[{"node_key":"produk-btn-simpan-01","event":"click","effect_type":"api_call","target":"/api/products"}]}`, extra)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if !res.Valid {
		t.Fatalf("node proyek sendiri harus valid: %v", res.Errors)
	}

	// Halaman proyek lain ditolak.
	res, _ = Validate(ctx, "ux_suggestion", `{"page_id":"page-b","states":[]}`, extra)
	if res.Valid {
		t.Fatal("page_id milik proyek lain harus ditolak")
	}

	// Node proyek lain ditolak.
	res, _ = Validate(ctx, "ux_suggestion", `{"page_id":"page-a","states":[{"node_key":"lain-btn-simpan-01","state":"hover"}]}`, extra)
	if res.Valid {
		t.Fatal("node_key milik proyek lain harus ditolak")
	}
}

func TestValidateDecisionLockedConstraint(t *testing.T) {
	d := dbtest.OpenTemp(t)
	projectID := seedProject(t, d)
	now := db.NowUTC()
	execExec(t, d, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, status, created_at, updated_at)
		VALUES ('dec-locked', ?, 'ADR-001', 'SQLite', 'locked', ?, ?)`, projectID, now, now)
	execExec(t, d, `INSERT INTO architecture_decisions(id, project_id, decision_code, title, status, created_at, updated_at)
		VALUES ('dec-draft', ?, 'ADR-002', 'REST', 'draft', ?, ?)`, projectID, now, now)

	extra := ExtraChecks{DB: d, ProjectID: projectID}
	ctx := context.Background()
	lockedEdit := `{"decisions":[{"title":"Ganti DB","description":"Pakai Postgres","rationale":"x","action":"update","target_decision_id":"dec-locked"}]}`
	res, err := Validate(ctx, "decision_extraction", lockedEdit, extra)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if res.Valid {
		t.Fatal("update keputusan locked harus ditolak")
	}
	if !strings.Contains(strings.Join(res.Errors, " "), "locked") {
		t.Errorf("errors harus menyebut locked: %v", res.Errors)
	}

	// ClearKey-style slice kosong non-nil tidak boleh mematikan pemeriksaan DB.
	res, _ = Validate(ctx, "decision_extraction", lockedEdit, ExtraChecks{
		DB: d, ProjectID: projectID, LockedDecisionIDs: []string{},
	})
	if res.Valid {
		t.Fatal("LockedDecisionIDs kosong non-nil tidak boleh meloloskan edit keputusan locked")
	}

	// Update target draft boleh.
	draftEdit := `{"decisions":[{"title":"REST","description":"REST API","rationale":"sederhana","action":"update","target_decision_id":"dec-draft"}]}`
	res, _ = Validate(ctx, "decision_extraction", draftEdit, extra)
	if !res.Valid {
		t.Fatalf("update draft harus valid: %v", res.Errors)
	}

	// Target tidak ada.
	res, _ = Validate(ctx, "decision_extraction",
		`{"decisions":[{"title":"X","description":"Y","rationale":"Z","action":"supersede","target_decision_id":"tidak-ada"}]}`, extra)
	if res.Valid {
		t.Fatal("target tidak ada harus ditolak")
	}

	// Update tanpa target.
	res, _ = Validate(ctx, "decision_extraction",
		`{"decisions":[{"title":"X","description":"Y","rationale":"Z","action":"update"}]}`, extra)
	if res.Valid {
		t.Fatal("update tanpa target harus ditolak")
	}

	// Tambah create boleh.
	res, _ = Validate(ctx, "decision_extraction",
		`{"decisions":[{"title":"Baru","description":"Y","rationale":"Z","action":"create"}]}`, extra)
	if !res.Valid {
		t.Fatalf("create harus valid: %v", res.Errors)
	}

	// Status selain draft (approved/locked) ditolak.
	res, _ = Validate(ctx, "decision_extraction",
		`{"decisions":[{"title":"Baru","description":"Y","rationale":"Z","action":"create","status":"approved"}]}`, extra)
	if res.Valid {
		t.Fatal("status approved dari AI harus ditolak")
	}

	// Diagram mermaid usulan boleh.
	res, _ = Validate(ctx, "decision_extraction",
		`{"decisions":[],"diagrams":[{"title":"Alur","kind":"mermaid","source":"flowchart TD\nA-->B"}]}`, extra)
	if !res.Valid {
		t.Fatalf("diagram mermaid harus valid: %v", res.Errors)
	}
}

func TestValidateDesignTokensPatch(t *testing.T) {
	d := dbtest.OpenTemp(t)
	projectID := seedProject(t, d)
	now := db.NowUTC()
	execExec(t, d, `INSERT INTO design_tokens(id, project_id, category, token_key, value, created_at, updated_at)
		VALUES ('tok-1', ?, 'color', 'color-primary', '#3B82F6', ?, ?)`, projectID, now, now)
	extra := ExtraChecks{DB: d, ProjectID: projectID}
	ctx := context.Background()

	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"update token ada", `{"patches":[{"action":"update","token_key":"color-primary","value":"#111111"}]}`, true},
		{"update token tidak ada", `{"patches":[{"action":"update","token_key":"color-missing","value":"#111111"}]}`, false},
		{"delete token ada", `{"patches":[{"action":"delete","token_key":"color-primary"}]}`, true},
		{"create duplikat", `{"patches":[{"action":"create","token_key":"color-primary","category":"color","value":"#fff"}]}`, false},
		{"create tanpa category", `{"patches":[{"action":"create","token_key":"color-baru","value":"#fff"}]}`, false},
		{"create valid", `{"patches":[{"action":"create","token_key":"color-baru","category":"color","value":"#fff"}]}`, true},
	}
	execExec(t, d, `INSERT INTO design_components(id, project_id, component_key, name, category, created_at, updated_at)
		VALUES ('comp-1', ?, 'ds-button-primary-001', 'Button Primary', 'button', ?, ?)`, projectID, now, now)
	type patchCase struct {
		name string
		raw  string
		want bool
	}
	all := append([]patchCase{}, func() []patchCase {
		out := make([]patchCase, 0, len(cases))
		for _, tc := range cases {
			out = append(out, patchCase{tc.name, tc.raw, tc.want})
		}
		return out
	}()...)
	all = append(all,
		patchCase{"update komponen ada", `{"components":[{"component_key":"ds-button-primary-001","css":".x{color:red}"}]}`, true},
		patchCase{"update komponen tidak ada", `{"components":[{"component_key":"ds-button-missing-001","css":".x{}"}]}`, false},
		patchCase{"ubah component_key ditolak", `{"components":[{"component_key":"ds-button-primary-001","new_component_key":"ds-button-primary-002"}]}`, false},
		patchCase{"create komponen ditolak", `{"components":[{"action":"create","component_key":"ds-card-baru-001"}]}`, false},
	)
	for _, tc := range all {
		res, err := Validate(ctx, "design_tokens_patch", tc.raw, extra)
		if err != nil {
			t.Fatalf("%s: Validate error %v", tc.name, err)
		}
		if res.Valid != tc.want {
			t.Errorf("%s: valid = %v, want %v (errors %v)", tc.name, res.Valid, tc.want, res.Errors)
		}
	}
}

func TestValidateUIPageGenerationNodeKeys(t *testing.T) {
	d := dbtest.OpenTemp(t)
	projectID := seedProject(t, d)
	now := db.NowUTC()
	execExec(t, d, `INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES ('proj-b', 'Proyek B', '', 'active', ?, ?)`, now, now)
	execExec(t, d, `INSERT INTO ui_pages(id, project_id, name, route, created_at, updated_at) VALUES ('page-1', ?, 'Produk', '/produk', ?, ?)`, projectID, now, now)
	execExec(t, d, `INSERT INTO ui_pages(id, project_id, name, route, created_at, updated_at) VALUES ('page-2', ?, 'Keranjang', '/keranjang', ?, ?)`, projectID, now, now)
	execExec(t, d, `INSERT INTO ui_pages(id, project_id, name, route, created_at, updated_at) VALUES ('page-b', 'proj-b', 'Lain', '/lain', ?, ?)`, now, now)
	execExec(t, d, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, created_at, updated_at) VALUES ('n1', ?, 'page-1', 'produk-btn-simpan-01', ?, ?)`, projectID, now, now)
	execExec(t, d, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, created_at, updated_at) VALUES ('n2', ?, 'page-1', 'produk-input-nama-01', ?, ?)`, projectID, now, now)
	execExec(t, d, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, created_at, updated_at) VALUES ('n3', ?, 'page-2', 'keranjang-btn-beli-01', ?, ?)`, projectID, now, now)
	execExec(t, d, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, created_at, updated_at) VALUES ('n4', 'proj-b', 'page-b', 'produk-btn-simpan-01', ?, ?)`, now, now)

	extra := ExtraChecks{DB: d, ProjectID: projectID}
	ctx := context.Background()

	keepBoth := `<main data-myflow-id="produk-main-01"><button data-myflow-id="produk-btn-simpan-01">Simpan</button><input data-myflow-id="produk-input-nama-01"></main>`
	res, err := Validate(ctx, "ui_page_generation", fmt.Sprintf(`{"page_id":"page-1","html":%q}`, keepBoth), extra)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if !res.Valid {
		t.Fatalf("ID lama dipertahankan harus valid: %v", res.Errors)
	}

	// ID lama hilang tanpa izin.
	dropOne := `<main><button data-myflow-id="produk-btn-simpan-01">Simpan</button></main>`
	res, _ = Validate(ctx, "ui_page_generation", fmt.Sprintf(`{"page_id":"page-1","html":%q}`, dropOne), extra)
	if res.Valid {
		t.Fatal("ID node hilang tanpa removed_node_keys harus ditolak")
	}
	if !strings.Contains(strings.Join(res.Errors, " "), "produk-input-nama-01") {
		t.Errorf("errors harus menyebut key hilang: %v", res.Errors)
	}

	// Dengan removed_node_keys eksplisit → valid.
	res, _ = Validate(ctx, "ui_page_generation",
		fmt.Sprintf(`{"page_id":"page-1","html":%q,"removed_node_keys":["produk-input-nama-01"]}`, dropOne), extra)
	if !res.Valid {
		t.Fatalf("hapus eksplisit harus valid: %v", res.Errors)
	}

	// PageNodeKeys kosong non-nil tidak boleh mematikan pemeriksaan DB.
	res, _ = Validate(ctx, "ui_page_generation", fmt.Sprintf(`{"page_id":"page-1","html":%q}`, dropOne), ExtraChecks{
		DB: d, ProjectID: projectID, PageNodeKeys: []string{},
	})
	if res.Valid {
		t.Fatal("PageNodeKeys kosong non-nil tidak boleh meloloskan ID node hilang")
	}

	// Format salah.
	bad := `<button data-myflow-id="Bad_Key">x</button>`
	res, _ = Validate(ctx, "ui_page_generation",
		`{"page_id":"page-1","html":`+fmt.Sprintf("%q", bad)+`,"removed_node_keys":["produk-btn-simpan-01","produk-input-nama-01"]}`, extra)
	if res.Valid {
		t.Fatal("format node_key salah harus ditolak")
	}

	// Duplikat dalam HTML.
	dup := `<button data-myflow-id="produk-btn-simpan-01">a</button><button data-myflow-id="produk-btn-simpan-01">b</button><input data-myflow-id="produk-input-nama-01">`
	res, _ = Validate(ctx, "ui_page_generation", fmt.Sprintf(`{"page_id":"page-1","html":%q}`, dup), extra)
	if res.Valid {
		t.Fatal("node_key duplikat harus ditolak")
	}

	// Key baru sudah dipakai halaman lain di proyek sama.
	collide := `<button data-myflow-id="produk-btn-simpan-01">a</button><input data-myflow-id="produk-input-nama-01"><i data-myflow-id="keranjang-btn-beli-01"></i>`
	res, _ = Validate(ctx, "ui_page_generation", fmt.Sprintf(`{"page_id":"page-1","html":%q}`, collide), extra)
	if res.Valid {
		t.Fatal("node_key milik halaman lain di proyek sama harus ditolak")
	}

	// Key sama dipakai proyek lain bukan konflik; key baru valid.
	fresh := `<main data-myflow-id="produk-main-01"><button data-myflow-id="produk-btn-simpan-01">a</button><input data-myflow-id="produk-input-nama-01"></main>`
	res, _ = Validate(ctx, "ui_page_generation", fmt.Sprintf(`{"page_id":"page-1","html":%q}`, fresh), extra)
	if !res.Valid {
		t.Fatalf("key page sendiri harus tetap valid: %v", res.Errors)
	}

	// Halaman proyek lain tidak boleh diregenerasi lewat proyek ini.
	res, err = Validate(ctx, "ui_page_generation", fmt.Sprintf(`{"page_id":"page-b","html":%q}`, fresh), extra)
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if res.Valid {
		t.Fatal("page_id milik proyek lain harus ditolak")
	}
}

func TestValidateBindingDraftAndErrorFix(t *testing.T) {
	d := dbtest.OpenTemp(t)
	projectID := seedProject(t, d)
	now := db.NowUTC()
	execExec(t, d, `INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES ('proj-b', 'Proyek B', '', 'active', ?, ?)`, now, now)
	execExec(t, d, `INSERT INTO api_endpoints(id, project_id, method, route, status, version, created_at, updated_at)
		VALUES ('ep-1', ?, 'POST', '/api/products', 'draft', 1, ?, ?)`, projectID, now, now)
	execExec(t, d, `INSERT INTO api_endpoints(id, project_id, method, route, status, version, created_at, updated_at)
		VALUES ('ep-b', 'proj-b', 'POST', '/api/x', 'draft', 1, ?, ?)`, now, now)
	execExec(t, d, `INSERT INTO ui_pages(id, project_id, name, route, created_at, updated_at)
		VALUES ('page-1', ?, 'Produk', '/produk', ?, ?)`, projectID, now, now)
	execExec(t, d, `INSERT INTO ui_nodes(id, project_id, page_id, node_key, created_at, updated_at)
		VALUES ('n1', ?, 'page-1', 'produk-btn-simpan-01', ?, ?)`, projectID, now, now)
	execExec(t, d, `INSERT INTO database_schemas(id, project_id, table_name, created_at, updated_at)
		VALUES ('db-1', ?, 'products', ?, ?)`, projectID, now, now)
	execExec(t, d, `INSERT INTO debug_logs(id, project_id, message, created_at, updated_at)
		VALUES ('err-1', ?, 'boom', ?, ?)`, projectID, now, now)
	extra := ExtraChecks{DB: d, ProjectID: projectID}
	ctx := context.Background()

	okBinding := `{"node_key":"produk-btn-simpan-01","endpoint_id":"ep-1","binding":{"db_mapping":{"tables":["products"]},"validation":[{"field":"name","rule":"required"}]}}`
	res, err := Validate(ctx, "binding_draft", okBinding, extra)
	if err != nil || !res.Valid {
		t.Fatalf("binding valid harus lulus: %v %v", res, err)
	}
	badEndpoint := `{"node_key":"produk-btn-simpan-01","endpoint_id":"ep-b","binding":{}}`
	res, _ = Validate(ctx, "binding_draft", badEndpoint, extra)
	if res.Valid {
		t.Fatal("endpoint proyek lain harus ditolak")
	}
	badNode := `{"node_key":"tidak-ada-01","endpoint_id":"ep-1","binding":{}}`
	res, _ = Validate(ctx, "binding_draft", badNode, extra)
	if res.Valid {
		t.Fatal("node_key tidak ada harus ditolak")
	}
	badTable := `{"node_key":"produk-btn-simpan-01","endpoint_id":"ep-1","binding":{"db_mapping":{"tables":["orders"]}}}`
	res, _ = Validate(ctx, "binding_draft", badTable, extra)
	if res.Valid {
		t.Fatal("tabel database yang tidak ada harus ditolak")
	}

	// Usulan endpoint baru (method+route) boleh, yang duplikat ditolak.
	newEndpoint := `{"node_key":"produk-btn-simpan-01","endpoint":{"method":"POST","route":"/api/orders","summary":"Buat pesanan"},"binding":{"validation":[{"field":"name","rule":"required"}]}}`
	res, err = Validate(ctx, "binding_draft", newEndpoint, extra)
	if err != nil || !res.Valid {
		t.Fatalf("endpoint usulan baru harus lulus: %v %v", res, err)
	}
	dupEndpoint := `{"node_key":"produk-btn-simpan-01","endpoint":{"method":"POST","route":"/api/products"},"binding":{}}`
	res, _ = Validate(ctx, "binding_draft", dupEndpoint, extra)
	if res.Valid {
		t.Fatal("endpoint method+route duplikat harus ditolak")
	}
	noEndpoint := `{"node_key":"produk-btn-simpan-01","binding":{}}`
	res, _ = Validate(ctx, "binding_draft", noEndpoint, extra)
	if res.Valid {
		t.Fatal("tanpa endpoint_id maupun endpoint harus ditolak")
	}

	okFix := `{"error_id":"err-1","node_key":"produk-btn-simpan-01","analysis":"Handler salah","root_cause":"Nilai null","proposed_changes":[{"file":"src/handler.ts","description":"Tambahkan guard"}],"verification_steps":["go test ./..."]}`
	res, err = Validate(ctx, "error_fix", okFix, extra)
	if err != nil || !res.Valid {
		t.Fatalf("error_fix valid harus lulus: %v %v", res, err)
	}
	badFix := `{"error_id":"err-999","analysis":"x","root_cause":"y","proposed_changes":[],"verification_steps":[]}`
	res, _ = Validate(ctx, "error_fix", badFix, extra)
	if res.Valid {
		t.Fatal("error_id tidak ada harus ditolak")
	}
}

// --- GenerateStructured ---

type mockProviderServer struct {
	mu      sync.Mutex
	replies []string
	bodies  []map[string]any
	hits    int
	status  int
}

func (m *mockProviderServer) handler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		m.mu.Lock()
		m.hits++
		m.bodies = append(m.bodies, body)
		status := m.status
		var reply string
		if len(m.replies) > 0 {
			reply = m.replies[0]
			if len(m.replies) > 1 {
				m.replies = m.replies[1:]
			}
		}
		m.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			fmt.Fprint(w, `{"error":{"message":"auth gagal"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunk, _ := json.Marshal(map[string]any{
			"model": "m-test",
			"choices": []any{map[string]any{
				"delta":         map[string]any{"content": reply},
				"finish_reason": "stop",
			}},
		})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", chunk)
	}
}

func newMock(t *testing.T, replies ...string) (*mockProviderServer, providers.Provider, *httptest.Server) {
	t.Helper()
	m := &mockProviderServer{replies: append([]string{}, replies...)}
	srv := httptest.NewServer(m.handler(t))
	t.Cleanup(srv.Close)
	p, err := providers.New(providers.Config{
		ID: "p1", Kind: "openai_compatible", BaseURL: srv.URL, APIKey: "sk-test",
		Timeout: 2 * time.Second, RetryBaseDelay: time.Millisecond,
	})
	if err != nil {
		t.Fatalf("providers.New: %v", err)
	}
	return m, p, srv
}

func TestGenerateStructuredSuccess(t *testing.T) {
	m, p, _ := newMock(t, `{"requirements":[{"title":"Login","description":"Masuk akun","kind":"functional"}]}`)
	res, err := GenerateStructured(context.Background(), p, "m-test", "Buat requirement login", "requirement_draft", Options{
		SupportsJSONSchema: true, MaxTokens: 256,
	})
	if err != nil {
		t.Fatalf("GenerateStructured: %v", err)
	}
	if !res.OK || res.Attempts != 1 || len(res.Errors) != 0 {
		t.Fatalf("res = %+v", res)
	}
	data, _ := res.Data.(map[string]any)
	if reqs, _ := data["requirements"].([]any); len(reqs) != 1 {
		t.Errorf("Data = %+v", res.Data)
	}
	if res.Raw == "" {
		t.Error("Raw harus berisi output mentah AI")
	}
	if m.hits != 1 {
		t.Errorf("hits = %d, want 1", m.hits)
	}
	body := m.bodies[0]
	rf, _ := body["response_format"].(map[string]any)
	if rf["type"] != "json_schema" {
		t.Errorf("response_format = %v", body["response_format"])
	}
	js, _ := rf["json_schema"].(map[string]any)
	if js["name"] != "requirement_draft" {
		t.Errorf("json_schema = %v", js)
	}
}

func TestGenerateStructuredFallbackPromptWhenNoSchemaSupport(t *testing.T) {
	m, p, _ := newMock(t, "```json\n{\"requirements\":[{\"title\":\"Login\",\"description\":\"D\",\"kind\":\"functional\"}]}\n```")
	res, err := GenerateStructured(context.Background(), p, "m-test", "Buat requirement", "requirement_draft", Options{
		SupportsJSONSchema: false,
	})
	if err != nil {
		t.Fatalf("GenerateStructured: %v", err)
	}
	if !res.OK {
		t.Fatalf("res = %+v", res)
	}
	if _, ok := m.bodies[0]["response_format"]; ok {
		t.Error("response_format tidak boleh dikirim bila model tidak mendukung")
	}
	msgs, _ := m.bodies[0]["messages"].([]any)
	first, _ := msgs[0].(map[string]any)
	system, _ := first["content"].(string)
	if !strings.Contains(system, `"requirements"`) || !strings.Contains(system, "JSON Schema") {
		t.Errorf("fallback prompt harus memuat schema: %s", system)
	}
}

func TestGenerateStructuredRetriesInvalidThenSucceeds(t *testing.T) {
	m, p, _ := newMock(t,
		`{"title":"Login"}`,
		`{"requirements":[{"title":"Login","description":"Masuk","kind":"functional"}]}`,
	)
	res, err := GenerateStructured(context.Background(), p, "m-test", "Buat requirement", "requirement_draft", Options{})
	if err != nil {
		t.Fatalf("GenerateStructured: %v", err)
	}
	if !res.OK {
		t.Fatalf("harus sukses pada percobaan kedua: %+v", res)
	}
	if res.Attempts != 2 {
		t.Errorf("Attempts = %d, want 2", res.Attempts)
	}
	if len(res.Errors) == 0 {
		t.Error("Errors harus mencatat kesalahan percobaan pertama")
	}
	if m.hits != 2 {
		t.Errorf("hits = %d, want 2", m.hits)
	}
	msgs, _ := m.bodies[1]["messages"].([]any)
	if len(msgs) < 3 {
		t.Fatalf("percobaan kedua harus menyertakan umpan balik validator, messages=%d", len(msgs))
	}
	last, _ := msgs[len(msgs)-1].(map[string]any)
	content, _ := last["content"].(string)
	if last["role"] != "user" || !strings.Contains(content, "tidak valid") {
		t.Errorf("pesan perbaikan = %+v", last)
	}
}

func TestGenerateStructuredRejectsTrailingCommentaryAndRetries(t *testing.T) {
	m, p, _ := newMock(t,
		`{"requirements":[{"title":"Login","description":"Masuk","kind":"functional"}]} catatan tambahan`,
		`{"requirements":[{"title":"Login","description":"Masuk","kind":"functional"}]}`,
	)
	res, err := GenerateStructured(context.Background(), p, "m-test", "Buat requirement", "requirement_draft", Options{})
	if err != nil {
		t.Fatalf("GenerateStructured: %v", err)
	}
	if !res.OK || res.Attempts != 2 {
		t.Fatalf("output dengan teks setelah JSON harus di-retry lalu valid: %+v", res)
	}
	if m.hits != 2 {
		t.Errorf("hits = %d, want 2", m.hits)
	}
}

func TestGenerateStructuredNeverReturnsInvalidAfterMaxRetries(t *testing.T) {
	m, p, _ := newMock(t, `{"title":""}`, `{"title":""}`, `{"title":""}`, `{"title":"tidak dipakai"}`)
	res, err := GenerateStructured(context.Background(), p, "m-test", "Buat requirement", "requirement_draft", Options{})
	if err != nil {
		t.Fatalf("GenerateStructured: %v", err)
	}
	if res.OK {
		t.Fatal("output invalid tidak pernah boleh dianggap valid")
	}
	if res.Data != nil {
		t.Errorf("Data harus nil saat gagal: %+v", res.Data)
	}
	if res.Attempts != 3 {
		t.Errorf("Attempts = %d, want 3 (1 + retry maks 2)", res.Attempts)
	}
	if len(res.Errors) < 3 {
		t.Errorf("Errors = %v", res.Errors)
	}
	if m.hits != 3 {
		t.Errorf("hits = %d, want 3", m.hits)
	}
	raw, _ := json.Marshal(res)
	if !strings.Contains(string(raw), `"ok":false`) {
		t.Errorf("marshal = %s", raw)
	}
}

func TestGenerateStructuredProviderErrorPropagates(t *testing.T) {
	m, p, _ := newMock(t, "")
	m.status = 401
	res, err := GenerateStructured(context.Background(), p, "m-test", "x", "requirement_draft", Options{})
	if err == nil {
		t.Fatal("error provider harus dikembalikan")
	}
	if res != nil {
		t.Errorf("res harus nil saat error provider: %+v", res)
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != apperr.CodeAIAuth {
		t.Errorf("err = %v, want MF-AI-401", err)
	}
	if m.hits != 1 {
		t.Errorf("hits = %d, want 1", m.hits)
	}
}

func TestGenerateStructuredPerformsNoPersistence(t *testing.T) {
	d := dbtest.OpenTemp(t)
	projectID := seedProject(t, d)
	_, p, _ := newMock(t, `{"requirements":[{"title":"Login","description":"D","kind":"functional"}]}`)
	res, err := GenerateStructured(context.Background(), p, "m-test", "Buat requirement", "requirement_draft", Options{
		Extra: ExtraChecks{DB: d, ProjectID: projectID},
	})
	if err != nil || !res.OK {
		t.Fatalf("GenerateStructured = %+v, %v", res, err)
	}
	for _, table := range []string{"requirements", "architecture_decisions", "ai_tasks", "ai_task_events", "context_packs", "design_tokens", "debug_logs", "ai_proposals"} {
		var n int
		if err := d.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM `+table).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if n != 0 {
			t.Errorf("streaming/validasi tidak boleh mempersist: %s = %d baris", table, n)
		}
	}
}
