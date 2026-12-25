package backend

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"myflow/internal/apperr"
	"myflow/internal/debugx"
)

func createTesterBinding(t *testing.T, env *testEnv, projectID, nodeID, responseSchema, errorHandling string) Binding {
	t.Helper()
	b, err := env.svc.CreateBinding(env.ctx, projectID, BindingInput{
		NodeID:             nodeID,
		ResponseSchemaJSON: responseSchema,
		ErrorHandlingJSON:  errorHandling,
	})
	if err != nil {
		t.Fatalf("CreateBinding tester: %v", err)
	}
	return b
}

func TestTestEndpointSuccessAndRecords(t *testing.T) {
	env := newTestEnv(t)
	projectID, _, nodeID := setupBindingProject(t, env)
	binding := createTesterBinding(t, env, projectID, nodeID, `{}`, `{}`)

	var gotMethod, gotToken, gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotToken = r.Header.Get("X-Token")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Custom", "nilai")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	res, err := env.svc.TestEndpoint(env.ctx, projectID, TestRequest{
		Method:    "post",
		URL:       server.URL + "/api/v1/products?secret=1",
		Headers:   map[string]string{"X-Token": "abc"},
		Body:      "halo",
		BindingID: binding.ID,
	})
	if err != nil {
		t.Fatalf("TestEndpoint: %v", err)
	}
	if gotMethod != "POST" || gotToken != "abc" || gotBody != "halo" {
		t.Errorf("permintaan terekam = %q %q %q", gotMethod, gotToken, gotBody)
	}
	if res.Status != http.StatusCreated || res.Body != `{"ok":true}` || res.Mock || res.Truncated {
		t.Fatalf("hasil tester = %+v", res)
	}
	if res.Headers["X-Custom"] != "nilai" || res.Headers["Content-Type"] != "application/json" {
		t.Errorf("header respons = %+v", res.Headers)
	}
	if res.SizeBytes != len(res.Body) || res.DurationMs < 0 {
		t.Errorf("size/duration = %d/%d", res.SizeBytes, res.DurationMs)
	}

	// Tercatat di test_runs & test_results; target tanpa query string.
	var runStatus, target, kind, summaryJSON string
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT status, target, kind, summary_json FROM test_runs WHERE project_id = ? ORDER BY rowid DESC LIMIT 1`,
		projectID).Scan(&runStatus, &target, &kind, &summaryJSON); err != nil {
		t.Fatalf("baca test_runs: %v", err)
	}
	if runStatus != "passed" || kind != "endpoint" || strings.Contains(target, "secret=1") ||
		!strings.Contains(target, "/api/v1/products") {
		t.Errorf("test_run = %q %q %q", runStatus, kind, target)
	}
	if !strings.Contains(summaryJSON, `"status":201`) || !strings.Contains(summaryJSON, binding.ID) {
		t.Errorf("summary test_run = %s", summaryJSON)
	}
	var resultStatus, resultName string
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT status, name FROM test_results WHERE project_id = ? ORDER BY rowid DESC LIMIT 1`, projectID).
		Scan(&resultStatus, &resultName); err != nil {
		t.Fatalf("baca test_results: %v", err)
	}
	if resultStatus != "passed" || resultName != target {
		t.Errorf("test_result = %q %q", resultStatus, resultName)
	}
	if env.auditCount(t, "backend.endpoint.test") != 1 {
		t.Errorf("audit test = %d", env.auditCount(t, "backend.endpoint.test"))
	}
	_, auditDetails := env.lastAuditDetails(t, "backend.endpoint.test")
	if auditDetails["ok"] != true || auditDetails["status"] != float64(201) || auditDetails["bindingId"] != binding.ID ||
		strings.Contains(fmt.Sprint(auditDetails["target"]), "secret=1") {
		t.Errorf("audit details = %+v", auditDetails)
	}
	// Sukses tidak membuat debug log.
	if logs, err := env.debug.ListErrors(env.ctx, projectID, debugx.ErrorFilter{}); err != nil || len(logs) != 0 {
		t.Errorf("sukses tidak boleh membuat debug log: %+v, %v", logs, err)
	}

	// bindingId tidak dikenal → invalid field (tanpa memanggil jaringan).
	_, err = env.svc.TestEndpoint(env.ctx, projectID, TestRequest{Method: "GET", URL: server.URL, BindingID: "tidak-ada"})
	requireCodeField(t, err, apperr.CodeValInvalid, "bindingId")
}

func TestTestEndpointFailureRecordsDebugLog(t *testing.T) {
	env := newTestEnv(t)
	projectID, pageID, nodeID := setupBindingProject(t, env)
	binding := createTesterBinding(t, env, projectID, nodeID, `{}`, `{}`)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	}))
	defer server.Close()

	res, err := env.svc.TestEndpoint(env.ctx, projectID, TestRequest{
		Method: "GET", URL: server.URL + "/gagal", BindingID: binding.ID,
	})
	if err != nil {
		t.Fatalf("HTTP 500 tetap mengembalikan hasil, error: %v", err)
	}
	if res.Status != http.StatusInternalServerError || res.Body != `{"error":"boom"}` || res.Mock {
		t.Fatalf("hasil = %+v", res)
	}
	var runStatus, resultStatus, message string
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT status FROM test_runs WHERE project_id = ? ORDER BY rowid DESC LIMIT 1`, projectID).Scan(&runStatus); err != nil {
		t.Fatalf("test_runs: %v", err)
	}
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT status, message FROM test_results WHERE project_id = ? ORDER BY rowid DESC LIMIT 1`, projectID).
		Scan(&resultStatus, &message); err != nil {
		t.Fatalf("test_results: %v", err)
	}
	if runStatus != "failed" || resultStatus != "failed" || !strings.Contains(message, "HTTP 500") {
		t.Errorf("status gagal = %q / %q / %q", runStatus, resultStatus, message)
	}

	logs, err := env.debug.ListErrors(env.ctx, projectID, debugx.ErrorFilter{})
	if err != nil || len(logs) != 1 {
		t.Fatalf("debug log = %+v, %v", logs, err)
	}
	log := logs[0]
	if log.Source != debugx.SourceAPI || log.Severity != debugx.SeverityError ||
		log.NodeKey != "produk-btn-simpan-01" || log.PageID != pageID ||
		!strings.Contains(log.Message, "HTTP 500") {
		t.Errorf("debug log = %+v", log)
	}
	if !strings.Contains(log.MetaJSON, binding.ID) || !strings.Contains(log.MetaJSON, `"status":500`) {
		t.Errorf("meta debug log = %s", log.MetaJSON)
	}

	// Tanpa bindingId: hasil 500 tetap dicatat ke test_runs tetapi tanpa debug log api.
	if _, err := env.svc.TestEndpoint(env.ctx, projectID, TestRequest{Method: "GET", URL: server.URL + "/gagal2"}); err != nil {
		t.Fatalf("tanpa binding: %v", err)
	}
	logs, _ = env.debug.ListErrors(env.ctx, projectID, debugx.ErrorFilter{})
	if len(logs) != 1 {
		t.Errorf("tanpa binding tidak boleh menambah debug log: %d", len(logs))
	}
}

func TestTestEndpointAllowlistAndRedirects(t *testing.T) {
	env := newTestEnv(t)
	projectID, _, nodeID := setupBindingProject(t, env)
	binding := createTesterBinding(t, env, projectID, nodeID, `{}`, `{}`)

	var server *httptest.Server
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("ok")) })
	mux.HandleFunc("/final", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("final")) })
	mux.HandleFunc("/redirect-out", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://example.invalid/luar", http.StatusFound)
	})
	mux.HandleFunc("/redirect-in", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/final", http.StatusFound)
	})
	server = httptest.NewServer(mux)
	defer server.Close()

	// Origin di luar allowlist default → MF-PERM-NETWORK sebelum jaringan.
	_, err := env.svc.TestEndpoint(env.ctx, projectID, TestRequest{Method: "GET", URL: "http://example.invalid/api", BindingID: binding.ID})
	ae := requireCode(t, err, apperr.CodePermNetwork)
	if ae.Details["origin"] != "http://example.invalid" {
		t.Errorf("origin detail = %v", ae.Details["origin"])
	}
	if n := env.countRows(t, "test_runs", "project_id = ?", projectID); n != 0 {
		t.Errorf("penolakan allowlist tidak boleh membuat test_run: %d", n)
	}

	// Redirect ke origin di luar allowlist ditolak MF-PERM-NETWORK; tercatat error + debug log.
	_, err = env.svc.TestEndpoint(env.ctx, projectID, TestRequest{Method: "GET", URL: server.URL + "/redirect-out", BindingID: binding.ID})
	requireCode(t, err, apperr.CodePermNetwork)
	if n := env.countRows(t, "test_runs", "project_id = ? AND status = 'error'", projectID); n != 1 {
		t.Errorf("test_run error setelah redirect ditolak = %d", n)
	}
	logs, _ := env.debug.ListErrors(env.ctx, projectID, debugx.ErrorFilter{})
	if len(logs) != 1 || logs[0].Source != debugx.SourceAPI || !strings.Contains(logs[0].Message, "Redirect") {
		t.Errorf("debug log redirect = %+v", logs)
	}

	// Redirect di dalam allowlist diikuti.
	res, err := env.svc.TestEndpoint(env.ctx, projectID, TestRequest{Method: "GET", URL: server.URL + "/redirect-in"})
	if err != nil || res.Status != http.StatusOK || res.Body != "final" {
		t.Fatalf("redirect dalam allowlist = %+v, %v", res, err)
	}

	// Allowlist diubah: localhost tidak diizinkan → ditolak; lalu origin server diizinkan → sukses.
	if _, err := env.svc.ProjectAllowlistUpdate(env.ctx, projectID, []string{"http://example.invalid"}); err != nil {
		t.Fatalf("ProjectAllowlistUpdate: %v", err)
	}
	_, err = env.svc.TestEndpoint(env.ctx, projectID, TestRequest{Method: "GET", URL: server.URL + "/ok"})
	requireCode(t, err, apperr.CodePermNetwork)

	origin := strings.TrimSuffix(server.URL, "/")
	if _, err := env.svc.ProjectAllowlistUpdate(env.ctx, projectID, []string{origin}); err != nil {
		t.Fatalf("ProjectAllowlistUpdate server: %v", err)
	}
	res, err = env.svc.TestEndpoint(env.ctx, projectID, TestRequest{Method: "GET", URL: server.URL + "/ok"})
	if err != nil || res.Status != 200 || res.Body != "ok" {
		t.Fatalf("tester setelah allowlist ditambah = %+v, %v", res, err)
	}
}

func TestTestEndpointTimeoutAndSizeLimit(t *testing.T) {
	env := newTestEnv(t)
	projectID, _, nodeID := setupBindingProject(t, env)
	binding := createTesterBinding(t, env, projectID, nodeID, `{}`, `{}`)

	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(150 * time.Millisecond)
		_, _ = w.Write([]byte("lambat"))
	}))
	defer slow.Close()
	env.svc.requestTimeout = 40 * time.Millisecond
	_, err := env.svc.TestEndpoint(env.ctx, projectID, TestRequest{Method: "GET", URL: slow.URL, BindingID: binding.ID})
	if err == nil {
		t.Fatal("timeout harus mengembalikan error")
	}
	ae := requireCode(t, err, apperr.CodeAppInternal)
	if !strings.Contains(ae.Message, "batas waktu") {
		t.Errorf("pesan timeout = %q", ae.Message)
	}
	if n := env.countRows(t, "test_runs", "project_id = ? AND status = 'error'", projectID); n != 1 {
		t.Errorf("test_run timeout = %d", n)
	}
	logs, _ := env.debug.ListErrors(env.ctx, projectID, debugx.ErrorFilter{})
	if len(logs) != 1 || !strings.Contains(logs[0].Message, "batas waktu") {
		t.Errorf("debug log timeout = %+v", logs)
	}

	// Batas ukuran respons: dipotong & truncated=true.
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(strings.Repeat("x", 200)))
	}))
	defer big.Close()
	env.svc.requestTimeout = defaultTimeout
	env.svc.maxResponseBytes = 32
	res, err := env.svc.TestEndpoint(env.ctx, projectID, TestRequest{Method: "GET", URL: big.URL})
	if err != nil {
		t.Fatalf("TestEndpoint batas ukuran: %v", err)
	}
	if res.Status != 200 || res.SizeBytes != 32 || len(res.Body) != 32 || !res.Truncated {
		t.Errorf("hasil batas ukuran = status %d size %d len %d truncated %v",
			res.Status, res.SizeBytes, len(res.Body), res.Truncated)
	}

	// Validasi input request (tanpa menambah test_runs).
	before := env.countRows(t, "test_runs", "project_id = ?", projectID)
	manyHeaders := map[string]string{}
	for i := 0; i < maxHeaderCount+1; i++ {
		manyHeaders[fmt.Sprintf("X-H%d", i)] = "v"
	}
	cases := []struct {
		req   TestRequest
		field string
	}{
		{TestRequest{Method: "TRACE", URL: big.URL}, "method"},
		{TestRequest{Method: "GET", URL: "ftp://127.0.0.1/x"}, "url"},
		{TestRequest{Method: "GET", URL: "http://user:pass@127.0.0.1/x"}, "url"},
		{TestRequest{Method: "GET", URL: "bukan-url"}, "url"},
		{TestRequest{Method: "GET", URL: big.URL, Headers: map[string]string{"Bad Header": "x"}}, "headers"},
		{TestRequest{Method: "GET", URL: big.URL, Headers: map[string]string{"X-A": "a\r\nb"}}, "headers"},
		{TestRequest{Method: "GET", URL: big.URL, Headers: manyHeaders}, "headers"},
		{TestRequest{Method: "GET", URL: big.URL, Body: strings.Repeat("b", maxRequestBodyLen+1)}, "body"},
	}
	for _, tc := range cases {
		_, err := env.svc.TestEndpoint(env.ctx, projectID, tc.req)
		if err == nil {
			t.Errorf("request invalid harus ditolak: %+v", tc.req)
			continue
		}
		requireCodeField(t, err, apperr.CodeValInvalid, tc.field)
	}
	if after := env.countRows(t, "test_runs", "project_id = ?", projectID); after != before {
		t.Errorf("request invalid tidak boleh membuat test_run (%d → %d)", before, after)
	}
}

func TestMockOutcome(t *testing.T) {
	env := newTestEnv(t)
	projectID, _, nodeID := setupBindingProject(t, env)
	responseSchema := `{"type":"object","properties":{"id":{"type":"integer"},"name":{"type":"string"},"tags":{"type":"array","items":{"type":"string"}},"active":{"type":"boolean"},"price":{"type":"number","minimum":10}},"required":["id"]}`
	errorHandling := `{"errorStatus":422,"message":"Validasi gagal","body":{"errors":["name wajib"]}}`
	binding := createTesterBinding(t, env, projectID, nodeID, responseSchema, errorHandling)

	success, err := env.svc.MockOutcome(env.ctx, binding.ID, "SUCCESS")
	if err != nil {
		t.Fatalf("MockOutcome success: %v", err)
	}
	if !success.Mock || success.Status != 200 || success.DurationMs != 0 || success.Headers["Content-Type"] != "application/json" {
		t.Fatalf("mock success = %+v", success)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(success.Body), &payload); err != nil {
		t.Fatalf("body mock success bukan JSON: %v (%q)", err, success.Body)
	}
	if payload["id"] != float64(0) || payload["name"] != "" || payload["active"] != true || payload["price"] != float64(10) {
		t.Errorf("contoh dari schema = %v", payload)
	}
	if tags, ok := payload["tags"].([]any); !ok || len(tags) != 1 || tags[0] != "" {
		t.Errorf("contoh array = %v", payload["tags"])
	}
	if success.SizeBytes != len(success.Body) {
		t.Errorf("size mock = %d, want %d", success.SizeBytes, len(success.Body))
	}

	failure, err := env.svc.MockOutcome(env.ctx, binding.ID, "error")
	if err != nil {
		t.Fatalf("MockOutcome error: %v", err)
	}
	if !failure.Mock || failure.Status != 422 || failure.Body != `{"errors":["name wajib"]}` {
		t.Fatalf("mock error = %+v", failure)
	}

	// Default error handling: status 500 body {"error": message}.
	plain := createTesterBinding(t, env, projectID, nodeID, `{}`, `{}`)
	plainErr, err := env.svc.MockOutcome(env.ctx, plain.ID, "error")
	if err != nil || plainErr.Status != 500 || !strings.Contains(plainErr.Body, "Terjadi kesalahan pada server.") || !plainErr.Mock {
		t.Fatalf("mock error default = %+v, %v", plainErr, err)
	}
	plainOK, err := env.svc.MockOutcome(env.ctx, plain.ID, "success")
	if err != nil || plainOK.Status != 200 || plainOK.Body != "{}" || !plainOK.Mock {
		t.Fatalf("mock success schema kosong = %+v, %v", plainOK, err)
	}

	// Validasi skenario, binding tidak ada, proyek soft-deleted.
	if _, err := env.svc.MockOutcome(env.ctx, binding.ID, "lain"); err == nil {
		t.Fatal("scenario invalid harus ditolak")
	} else {
		requireCodeField(t, err, apperr.CodeValInvalid, "scenario")
	}
	if _, err := env.svc.MockOutcome(env.ctx, "tidak-ada", "success"); err == nil {
		t.Fatal("binding tidak ada harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	env.insertRaw(t, `UPDATE projects SET deleted_at = ? WHERE id = ?`, "2026-01-01T00:00:00Z", projectID)
	if _, err := env.svc.MockOutcome(env.ctx, binding.ID, "success"); err == nil {
		t.Fatal("proyek soft-deleted harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestAllowlistGetUpdateAndAudit(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Toko")

	def, err := env.svc.GetAllowlist(env.ctx, projectID)
	if err != nil || len(def) != 2 || def[0] != "http://localhost" || def[1] != "http://127.0.0.1" {
		t.Fatalf("allowlist default = %v, %v", def, err)
	}
	updated, err := env.svc.ProjectAllowlistUpdate(env.ctx, projectID, []string{
		"HTTP://LocalHost:8080/", "http://127.0.0.1", "http://localhost:8080", "https://api.example.com",
	})
	if err != nil {
		t.Fatalf("ProjectAllowlistUpdate: %v", err)
	}
	want := []string{"http://localhost:8080", "http://127.0.0.1", "https://api.example.com"}
	if len(updated) != len(want) {
		t.Fatalf("allowlist update = %v, want %v", updated, want)
	}
	for i := range want {
		if updated[i] != want[i] {
			t.Errorf("allowlist[%d] = %q, want %q", i, updated[i], want[i])
		}
	}
	got, err := env.svc.GetAllowlist(env.ctx, projectID)
	if err != nil || len(got) != len(want) || got[2] != "https://api.example.com" {
		t.Fatalf("GetAllowlist setelah update = %v, %v", got, err)
	}
	if env.auditCount(t, "backend.allowlist.update") != 1 {
		t.Errorf("audit allowlist = %d", env.auditCount(t, "backend.allowlist.update"))
	}
	_, details := env.lastAuditDetails(t, "backend.allowlist.update")
	if details["count"] != float64(3) {
		t.Errorf("audit details = %+v", details)
	}
	// Nilai tersimpan sebagai string JSON (kompatibel getSettings proyek).
	var rawValue string
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT value_json FROM project_settings WHERE project_id = ? AND key = ?`, projectID, SettingAllowlist).
		Scan(&rawValue); err != nil {
		t.Fatalf("baca setting: %v", err)
	}
	var encoded string
	if err := json.Unmarshal([]byte(rawValue), &encoded); err != nil {
		t.Fatalf("value_json harus string JSON: %v (%s)", err, rawValue)
	}
	var parsed []string
	if err := json.Unmarshal([]byte(encoded), &parsed); err != nil || len(parsed) != 3 {
		t.Errorf("nilai setting allowlist = %s", rawValue)
	}

	// Validasi entri.
	badLists := [][]string{
		{""},
		{"ftp://localhost"},
		{"http://localhost/path"},
		{"http://*.localhost"},
		{"http://user:pass@localhost"},
		{"http://localhost?x=1"},
		{"bukan-url"},
	}
	for _, list := range badLists {
		if _, err := env.svc.ProjectAllowlistUpdate(env.ctx, projectID, list); err == nil {
			t.Errorf("allowlist invalid harus ditolak: %v", list)
		} else {
			requireCodeField(t, err, apperr.CodeValInvalid, "allowlist")
		}
	}
	tooMany := make([]string, maxAllowlistEntries+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("http://127.0.0.1:%d", 8000+i)
	}
	if _, err := env.svc.ProjectAllowlistUpdate(env.ctx, projectID, tooMany); err == nil {
		t.Fatal("allowlist > 50 harus ditolak")
	} else {
		requireCodeField(t, err, apperr.CodeValInvalid, "allowlist")
	}
	// Allowlist lama tidak berubah setelah penolakan.
	got, _ = env.svc.GetAllowlist(env.ctx, projectID)
	if len(got) != 3 {
		t.Errorf("allowlist berubah setelah input invalid: %v", got)
	}
}

func TestSaveBindingErrorDirect(t *testing.T) {
	env := newTestEnv(t)
	projectID, pageID, nodeID := setupBindingProject(t, env)
	binding := createTesterBinding(t, env, projectID, nodeID, `{}`, `{}`)

	log, err := env.svc.SaveBindingError(env.ctx, projectID, binding.ID, "Endpoint timeout", `{"target":"http://127.0.0.1/x"}`)
	if err != nil {
		t.Fatalf("SaveBindingError: %v", err)
	}
	if log.Source != debugx.SourceAPI || log.NodeKey != "produk-btn-simpan-01" || log.PageID != pageID || log.Message != "Endpoint timeout" {
		t.Errorf("debug log = %+v", log)
	}
	if _, err := env.svc.SaveBindingError(env.ctx, projectID, "tidak-ada", "x", "{}"); err == nil {
		t.Fatal("binding tidak ada harus 404")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	noSink := New(env.db, nil)
	if _, err := noSink.SaveBindingError(env.ctx, projectID, binding.ID, "x", "{}"); err == nil {
		t.Fatal("tanpa debug sink harus error")
	} else {
		requireCode(t, err, apperr.CodeAppInternal)
	}
}
