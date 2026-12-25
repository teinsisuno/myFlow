package backend

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/debugx"
)

const (
	maxAllowlistEntries = 50
	maxURLRequestLen    = 2000
	maxTestTargetLen    = 500
	allowlistSettingKey = SettingAllowlist
)

var (
	defaultAllowlist    = []string{"http://localhost", "http://127.0.0.1"}
	errRedirectDenied   = errors.New("redirect ke origin di luar allowlist")
	errTooManyRedirects = errors.New("terlalu banyak redirect")
)

type allowEntry struct {
	scheme string
	host   string
	port   string
	raw    string
}

func parseAllowEntry(value string) (allowEntry, error) {
	raw := strings.TrimSpace(value)
	if raw == "" {
		return allowEntry{}, errors.New("entri kosong")
	}
	if len(raw) > 300 {
		return allowEntry{}, errors.New("entri terlalu panjang")
	}
	if strings.ContainsAny(raw, "* \t\r\n") {
		return allowEntry{}, errors.New("wildcard/spasi tidak diizinkan; tulis origin lengkap")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return allowEntry{}, errors.New("URL tidak valid")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return allowEntry{}, errors.New("skema harus http atau https")
	}
	if u.User != nil || u.Hostname() == "" {
		return allowEntry{}, errors.New("host wajib diisi tanpa kredensial pengguna")
	}
	if u.Path != "" && u.Path != "/" {
		return allowEntry{}, errors.New("harus berupa origin tanpa path")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return allowEntry{}, errors.New("harus berupa origin tanpa query/fragment")
	}
	port := u.Port()
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return allowEntry{}, errors.New("port tidak valid")
		}
	}
	host := strings.ToLower(u.Hostname())
	displayHost := host
	if strings.Contains(host, ":") {
		displayHost = "[" + host + "]"
	}
	norm := scheme + "://" + displayHost
	if port != "" {
		norm += ":" + port
	}
	return allowEntry{scheme: scheme, host: host, port: port, raw: norm}, nil
}

func parseAllowlist(entries []string) ([]allowEntry, error) {
	out := make([]allowEntry, 0, len(entries))
	for _, e := range entries {
		parsed, err := parseAllowEntry(e)
		if err != nil {
			return nil, err
		}
		out = append(out, parsed)
	}
	return out, nil
}

func defaultAllowEntries() []allowEntry {
	out := make([]allowEntry, 0, len(defaultAllowlist))
	for _, e := range defaultAllowlist {
		if parsed, err := parseAllowEntry(e); err == nil {
			out = append(out, parsed)
		}
	}
	return out
}

// loadAllowlist membaca project_settings.endpoint_test_allowlist. Nilai
// disimpan sebagai string JSON array (konvensi project_settings) atau array
// JSON langsung; bila belum ada → default localhost.
func loadAllowlist(ctx context.Context, q rowQuerier, projectID string) ([]allowEntry, []string, error) {
	var raw string
	err := q.QueryRowContext(ctx,
		`SELECT value_json FROM project_settings WHERE project_id = ? AND key = ?`,
		projectID, allowlistSettingKey).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		entries := defaultAllowEntries()
		raws := make([]string, 0, len(entries))
		for _, e := range entries {
			raws = append(raws, e.raw)
		}
		return entries, raws, nil
	}
	if err != nil {
		return nil, nil, db.MapError(err)
	}
	var list []string
	if uerr := json.Unmarshal([]byte(raw), &list); uerr != nil {
		var encoded string
		if uerr2 := json.Unmarshal([]byte(raw), &encoded); uerr2 == nil {
			_ = json.Unmarshal([]byte(encoded), &list)
		}
	}
	if list == nil {
		// Setting rusak: kembali ke default yang aman (hanya localhost).
		entries := defaultAllowEntries()
		raws := make([]string, 0, len(entries))
		for _, e := range entries {
			raws = append(raws, e.raw)
		}
		return entries, raws, nil
	}
	entries := make([]allowEntry, 0, len(list))
	raws := make([]string, 0, len(list))
	for _, item := range list {
		parsed, perr := parseAllowEntry(item)
		if perr != nil {
			continue
		}
		entries = append(entries, parsed)
		raws = append(raws, parsed.raw)
	}
	return entries, raws, nil
}

func urlAllowed(u *url.URL, entries []allowEntry) bool {
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	for _, e := range entries {
		if e.scheme != scheme || e.host != host {
			continue
		}
		if e.port == "" || e.port == port {
			return true
		}
	}
	return false
}

func originOf(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	out := strings.ToLower(u.Scheme) + "://" + host
	if p := u.Port(); p != "" {
		out += ":" + p
	}
	return out
}

// GetAllowlist mengembalikan allowlist efektif endpoint tester proyek.
func (s *Service) GetAllowlist(ctx context.Context, projectID string) ([]string, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	_, raws, err := loadAllowlist(ctx, s.db, projectID)
	if err != nil {
		return nil, err
	}
	return raws, nil
}

// ProjectAllowlistUpdate mengganti allowlist endpoint tester proyek. Entri
// harus berupa origin http/https tanpa path/query/wildcard; default localhost
// hanya berlaku selama setting belum pernah disimpan.
func (s *Service) ProjectAllowlistUpdate(ctx context.Context, projectID string, allowlist []string) ([]string, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	if len(allowlist) > maxAllowlistEntries {
		return nil, errInvalidField("allowlist", "Allowlist maksimal 50 entri.")
	}
	seen := map[string]bool{}
	raws := make([]string, 0, len(allowlist))
	entries := make([]allowEntry, 0, len(allowlist))
	for i, item := range allowlist {
		parsed, err := parseAllowEntry(item)
		if err != nil {
			return nil, errInvalidField("allowlist",
				fmt.Sprintf("Entri allowlist #%d tidak valid: %s.", i+1, err.Error())).
				WithDetail("index", i)
		}
		if seen[parsed.raw] {
			continue
		}
		seen[parsed.raw] = true
		entries = append(entries, parsed)
		raws = append(raws, parsed.raw)
	}
	arrJSON, err := json.Marshal(raws)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "allowlist gagal disusun", err)
	}
	// project_settings menyimpan string JSON (getSettings membaca string).
	valueJSON, err := json.Marshal(string(arrJSON))
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "allowlist gagal disusun", err)
	}
	now := db.NowUTC()
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO project_settings(id, project_id, key, value_json, updated_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(project_id, key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
			db.NewID(), projectID, allowlistSettingKey, string(valueJSON), now); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "backend.allowlist.update",
			EntityType: "project_setting",
			EntityID:   projectID,
			Details:    map[string]any{"allowlist": raws, "count": len(raws)},
		})
	})
	if err != nil {
		return nil, err
	}
	return raws, nil
}

// TestRequest adalah input Endpoint Tester.
type TestRequest struct {
	Method    string            `json:"method"`
	URL       string            `json:"url"`
	Headers   map[string]string `json:"headers"`
	Body      string            `json:"body"`
	BindingID string            `json:"bindingId"`
}

// TestResult adalah hasil pengujian endpoint (nyata atau mock).
type TestResult struct {
	Status     int               `json:"status"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
	DurationMs int64             `json:"durationMs"`
	SizeBytes  int               `json:"sizeBytes"`
	Truncated  bool              `json:"truncated"`
	Mock       bool              `json:"mock"`
}

func validHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			continue
		}
		switch c {
		case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
			continue
		default:
			return false
		}
	}
	return true
}

func normalizeTestHeaders(headers map[string]string) (map[string]string, error) {
	if len(headers) > maxHeaderCount {
		return nil, errInvalidField("headers", "Terlalu banyak header (maksimal 50).")
	}
	out := make(map[string]string, len(headers))
	for name, value := range headers {
		n := strings.TrimSpace(name)
		if n == "" {
			return nil, errInvalidField("headers", "Nama header tidak boleh kosong.")
		}
		if len(n) > maxHeaderNameLen || !validHeaderName(n) {
			return nil, errInvalidField("headers", "Nama header tidak valid: "+trimTo(n, 100)).WithDetail("header", n)
		}
		if len(value) > maxHeaderValueLen || strings.ContainsAny(value, "\r\n") {
			return nil, errInvalidField("headers", "Nilai header tidak valid: "+n).WithDetail("header", n)
		}
		out[n] = value
	}
	return out, nil
}

func parseTargetURL(raw string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errInvalidField("url", "URL wajib diisi.")
	}
	if len(raw) > maxURLRequestLen {
		return nil, errInvalidField("url", "URL terlalu panjang.")
	}
	if strings.ContainsAny(raw, " \t\r\n") {
		return nil, errInvalidField("url", "URL tidak boleh mengandung spasi atau karakter kontrol.")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, errInvalidField("url", "URL tidak valid.")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, errInvalidField("url", "URL harus memakai http atau https.")
	}
	u.Scheme = scheme
	if u.Hostname() == "" {
		return nil, errInvalidField("url", "Host URL wajib diisi.")
	}
	if u.User != nil {
		return nil, errInvalidField("url", "URL tidak boleh memuat kredensial pengguna.")
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return nil, errInvalidField("url", "Port URL tidak valid.")
		}
	}
	u.Fragment = ""
	return u, nil
}

func redactedTarget(method string, u *url.URL) string {
	base := originOf(u) + u.EscapedPath()
	if base == "" {
		base = originOf(u)
	}
	return trimTo(method+" "+base, maxTestTargetLen)
}

func networkDenied(origin string) *apperr.Error {
	return apperr.New(apperr.CodePermNetwork,
		"Target tidak diizinkan allowlist endpoint tester. Tambahkan origin tersebut secara eksplisit di allowlist proyek.").
		WithDetail("origin", origin)
}

// TestEndpoint menguji endpoint HTTP nyata hanya ke origin di allowlist proyek.
// Timeout 10 detik, redirect ke luar allowlist ditolak, respons dibatasi 1 MB.
// Setiap pemanggilan dicatat ke test_runs/test_results + audit_logs; kegagalan
// yang terkait binding dicatat ke debug_logs (source api, node_key binding).
func (s *Service) TestEndpoint(ctx context.Context, projectID string, req TestRequest) (TestResult, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return TestResult{}, err
	}
	method := strings.ToUpper(strings.TrimSpace(req.Method))
	if !validMethods[method] {
		return TestResult{}, errInvalidField("method", "Method harus GET, POST, PUT, PATCH, atau DELETE.")
	}
	targetURL, err := parseTargetURL(req.URL)
	if err != nil {
		return TestResult{}, err
	}
	headers, err := normalizeTestHeaders(req.Headers)
	if err != nil {
		return TestResult{}, err
	}
	if len(req.Body) > maxRequestBodyLen {
		return TestResult{}, errInvalidField("body", "Body permintaan terlalu besar (maksimal 1 MB).")
	}
	bindingID := strings.TrimSpace(req.BindingID)
	var binding *Binding
	if bindingID != "" {
		b, berr := getBindingRow(ctx, s.db, projectID, bindingID)
		if berr != nil {
			if ae, ok := berr.(*apperr.Error); ok && ae.Code == apperr.CodeDBNotFound {
				return TestResult{}, errInvalidField("bindingId", "Binding tidak ditemukan di proyek.")
			}
			return TestResult{}, berr
		}
		binding = &b
	}
	entries, _, err := loadAllowlist(ctx, s.db, projectID)
	if err != nil {
		return TestResult{}, err
	}
	if !urlAllowed(targetURL, entries) {
		return TestResult{}, networkDenied(originOf(targetURL))
	}

	timeout := s.requestTimeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	limit := s.maxResponseBytes
	if limit <= 0 {
		limit = maxResponseBytes
	}
	client := &http.Client{
		Timeout: timeout,
		CheckRedirect: func(next *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errTooManyRedirects
			}
			if !urlAllowed(next.URL, entries) {
				return errRedirectDenied
			}
			return nil
		},
	}
	var bodyReader io.Reader
	if req.Body != "" {
		bodyReader = strings.NewReader(req.Body)
	}
	httpReq, err := http.NewRequestWithContext(ctx, method, targetURL.String(), bodyReader)
	if err != nil {
		return TestResult{}, errInvalidField("url", "Permintaan tidak dapat disusun.")
	}
	for name, value := range headers {
		if strings.EqualFold(name, "Host") {
			httpReq.Host = value
			continue
		}
		httpReq.Header.Set(name, value)
	}
	target := redactedTarget(method, targetURL)
	start := time.Now()
	startedAt := db.NowUTC()

	failCall := func(status string, message string, details map[string]any) error {
		duration := time.Since(start).Milliseconds()
		if err := s.recordTestRun(ctx, projectID, target, bindingID, status, message, duration, startedAt, details); err != nil {
			return err
		}
		auditDetails := map[string]any{
			"method": method, "target": target, "ok": false, "error": message,
			"bindingId": bindingID, "mock": false,
		}
		if err := audit.Log(ctx, s.db, audit.Entry{
			ProjectID: projectID, Action: "backend.endpoint.test", EntityType: "api_endpoint",
			EntityID: bindingID, Details: auditDetails,
		}); err != nil && s.logger != nil {
			s.logger.Warn("gagal mencatat audit endpoint tester", "error", err.Error())
		}
		if binding != nil {
			meta := map[string]any{
				"method": method, "target": target, "bindingId": binding.ID, "mock": false,
			}
			for k, v := range details {
				meta[k] = v
			}
			metaJSON, _ := json.Marshal(meta)
			_, _ = s.SaveBindingError(ctx, projectID, binding.ID, message, string(metaJSON))
		}
		return nil
	}

	resp, doErr := client.Do(httpReq)
	if doErr != nil {
		message := "Permintaan endpoint gagal terhubung ke target."
		code := apperr.CodeAppInternal
		var netErr net.Error
		switch {
		case errors.Is(doErr, errRedirectDenied):
			message = "Redirect ke origin di luar allowlist endpoint tester ditolak."
			code = apperr.CodePermNetwork
		case errors.Is(doErr, errTooManyRedirects):
			message = "Terlalu banyak redirect (maksimal 5)."
		case os.IsTimeout(doErr) || (errors.As(doErr, &netErr) && netErr.Timeout()):
			message = fmt.Sprintf("Permintaan endpoint melebihi batas waktu %d detik.", int(timeout.Seconds()))
		}
		if rerr := failCall("error", message, map[string]any{
			"origin": originOf(targetURL), "timeoutMs": timeout.Milliseconds(),
		}); rerr != nil {
			return TestResult{}, rerr
		}
		return TestResult{}, apperr.Wrap(code, message, doErr)
	}
	defer resp.Body.Close()

	raw, readErr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if readErr != nil {
		message := "Gagal membaca respons endpoint."
		if rerr := failCall("error", message, map[string]any{"status": resp.StatusCode}); rerr != nil {
			return TestResult{}, rerr
		}
		return TestResult{}, apperr.Wrap(apperr.CodeAppInternal, message, readErr)
	}
	truncated := false
	if int64(len(raw)) > limit {
		raw = raw[:limit]
		truncated = true
	}
	durationMs := time.Since(start).Milliseconds()
	outHeaders := make(map[string]string, len(resp.Header))
	keys := make([]string, 0, len(resp.Header))
	for k := range resp.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		outHeaders[k] = strings.Join(resp.Header.Values(k), ", ")
	}
	result := TestResult{
		Status:     resp.StatusCode,
		Headers:    outHeaders,
		Body:       string(raw),
		DurationMs: durationMs,
		SizeBytes:  len(raw),
		Truncated:  truncated,
		Mock:       false,
	}
	ok := resp.StatusCode >= 200 && resp.StatusCode < 400
	runStatus := "passed"
	runMessage := ""
	if !ok {
		runStatus = "failed"
		runMessage = fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	if err := s.recordTestRun(ctx, projectID, target, bindingID, runStatus, runMessage, durationMs, startedAt,
		map[string]any{
			"status": result.Status, "sizeBytes": result.SizeBytes,
			"truncated": result.Truncated, "mock": false,
		}); err != nil {
		return TestResult{}, err
	}
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID: projectID, Action: "backend.endpoint.test", EntityType: "api_endpoint",
		EntityID: bindingID,
		Details: map[string]any{
			"method": method, "target": target, "ok": ok, "status": result.Status,
			"durationMs": durationMs, "sizeBytes": result.SizeBytes,
			"bindingId": bindingID, "mock": false,
		},
	}); err != nil && s.logger != nil {
		s.logger.Warn("gagal mencatat audit endpoint tester", "error", err.Error())
	}
	if !ok && binding != nil {
		message := fmt.Sprintf("HTTP %d dari %s", resp.StatusCode, target)
		metaJSON, _ := json.Marshal(map[string]any{
			"method": method, "target": target, "status": resp.StatusCode,
			"durationMs": durationMs, "sizeBytes": result.SizeBytes,
			"bindingId": binding.ID, "mock": false,
		})
		_, _ = s.SaveBindingError(ctx, projectID, binding.ID, message, string(metaJSON))
	}
	return result, nil
}

// recordTestRun menyimpan satu pemanggilan endpoint tester ke test_runs dan
// test_results. Details tidak memuat header/body (mencegah kebocoran rahasia).
func (s *Service) recordTestRun(ctx context.Context, projectID, target, bindingID, status, message string,
	durationMs int64, startedAt string, details map[string]any) error {
	finishedAt := db.NowUTC()
	summary := map[string]any{
		"target": target, "status": status, "durationMs": durationMs,
		"bindingId": bindingID, "mock": false,
	}
	for k, v := range details {
		summary[k] = v
	}
	summaryJSON, _ := json.Marshal(summary)
	detailsJSON, _ := json.Marshal(details)
	runID := db.NewID()
	return s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO test_runs(id, project_id, kind, target, status, started_at, finished_at,
				duration_ms, summary_json)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			runID, projectID, testRunKindEndpoint, target, status, startedAt, finishedAt,
			durationMs, string(summaryJSON)); err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO test_results(id, project_id, run_id, name, status, message, duration_ms, details_json)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			db.NewID(), projectID, runID, target, status, message, durationMs, string(detailsJSON)); err != nil {
			return db.MapError(err)
		}
		return nil
	})
}

// SaveBindingError mencatat error endpoint tester terkait binding ke
// debug_logs lewat debugx (source api, node_key & page dari node binding).
func (s *Service) SaveBindingError(ctx context.Context, projectID, bindingID, message, metaJSON string) (debugx.DebugLog, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return debugx.DebugLog{}, err
	}
	if s.debug == nil {
		return debugx.DebugLog{}, apperr.New(apperr.CodeAppInternal, "Penyimpanan debug_logs tidak tersedia.")
	}
	binding, err := getBindingRow(ctx, s.db, projectID, strings.TrimSpace(bindingID))
	if err != nil {
		return debugx.DebugLog{}, err
	}
	message = strings.TrimSpace(message)
	if message == "" {
		message = "Error endpoint tester."
	}
	if strings.TrimSpace(metaJSON) == "" {
		metaJSON = "{}"
	}
	return s.debug.SaveError(ctx, projectID, debugx.ErrorInput{
		PageID:   binding.PageID,
		NodeKey:  binding.NodeKey,
		Severity: debugx.SeverityError,
		Source:   debugx.SourceAPI,
		Message:  message,
		MetaJSON: metaJSON,
	})
}

// MockOutcome menghasilkan respons tiruan untuk binding tanpa jaringan
// (success: contoh dari response_schema_json; error: dari error_handling_json).
// Hasil selalu berlabel mock:true.
func (s *Service) MockOutcome(ctx context.Context, bindingID, scenario string) (TestResult, error) {
	id := strings.TrimSpace(bindingID)
	if id == "" {
		return TestResult{}, errInvalidField("bindingId", "Binding wajib diisi.")
	}
	scenario = strings.ToLower(strings.TrimSpace(scenario))
	if scenario != "success" && scenario != "error" {
		return TestResult{}, errInvalidField("scenario", "Skenario harus success atau error.")
	}
	binding, err := scanBinding(s.db.QueryRowContext(ctx, bindingSelect+` WHERE b.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return TestResult{}, errNotFound("Binding backend")
	}
	if err != nil {
		return TestResult{}, db.MapError(err)
	}
	if err := ensureProject(ctx, s.db, binding.ProjectID); err != nil {
		return TestResult{}, err
	}
	headers := map[string]string{"Content-Type": "application/json"}
	if scenario == "success" {
		body := exampleFromSchemaJSON(binding.ResponseSchemaJSON)
		return TestResult{
			Status: http.StatusOK, Headers: headers, Body: body,
			DurationMs: 0, SizeBytes: len(body), Truncated: false, Mock: true,
		}, nil
	}
	status := http.StatusInternalServerError
	message := "Terjadi kesalahan pada server."
	var bodyValue any
	if parsed, perr := decodeJSONValue(binding.ErrorHandlingJSON); perr == nil {
		if obj, ok := parsed.(map[string]any); ok {
			for _, key := range []string{"errorStatus", "status"} {
				if v, has := obj[key]; has {
					if f, ok := numberValue(v); ok {
						n := int(f)
						if n >= 400 && n <= 599 {
							status = n
							break
						}
					}
				}
			}
			for _, key := range []string{"message", "errorMessage"} {
				if s, ok := obj[key].(string); ok && strings.TrimSpace(s) != "" {
					message = strings.TrimSpace(s)
					break
				}
			}
			for _, key := range []string{"body", "errorBody"} {
				if v, has := obj[key]; has {
					bodyValue = v
					break
				}
			}
		}
	}
	if bodyValue == nil {
		bodyValue = map[string]any{"error": message}
	}
	bodyRaw, err := json.Marshal(bodyValue)
	if err != nil {
		bodyRaw = []byte(`{"error":"Terjadi kesalahan pada server."}`)
	}
	body := string(bodyRaw)
	return TestResult{
		Status: status, Headers: headers, Body: body,
		DurationMs: 0, SizeBytes: len(body), Truncated: false, Mock: true,
	}, nil
}
