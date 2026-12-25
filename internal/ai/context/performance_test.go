package context

import (
	stdctx "context"
	"fmt"
	"testing"
	"time"

	"myflow/internal/db"
	"myflow/internal/db/dbtest"
)

// seedPerformanceProject membuat fixture proyek tipikal: 5 halaman × 100 node
// = 500 node, 20 requirement approved, 20 design token, dan 10 endpoint/binding.
func seedPerformanceProject(t testing.TB, d *db.DB) string {
	t.Helper()
	now := db.NowUTC()
	pid := "proj-perf-500"
	seedBaseProject(t, d, pid, "Proyek Performa 500 Node", "", now)
	tx, err := d.Begin()
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = tx.Rollback() }()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := tx.ExecContext(stdctx.Background(), q, args...); e != nil {
			t.Fatalf("exec %q: %v", q, e)
		}
	}
	for i := 0; i < 20; i++ {
		exec(`INSERT INTO requirements(id, project_id, title, description, kind, status, source, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'functional', 'approved', 'user', 1, ?, ?)`,
			fmt.Sprintf("perf-req-%02d", i), pid,
			fmt.Sprintf("Requirement %02d", i), fmt.Sprintf("Deskripsi requirement %02d untuk katalog produk", i), now, now)
	}
	for i := 0; i < 20; i++ {
		exec(`INSERT INTO design_tokens(id, project_id, category, token_key, value, notes, created_at, updated_at)
			VALUES (?, ?, 'color', ?, ?, '', ?, ?)`,
			fmt.Sprintf("perf-tok-%02d", i), pid, fmt.Sprintf("color-token-%02d", i), fmt.Sprintf("#%02X%02X%02X", i*10, i*8, i*6), now, now)
	}
	for p := 0; p < 5; p++ {
		pageID := fmt.Sprintf("perf-page-%d", p)
		exec(`INSERT INTO ui_pages(id, project_id, name, route, description, layout_json, html, created_at, updated_at)
			VALUES (?, ?, ?, ?, 'Halaman performa', '{}', '<main></main>', ?, ?)`,
			pageID, pid, fmt.Sprintf("Halaman %d", p), fmt.Sprintf("/halaman-%d", p), now, now)
		rootID := ""
		for n := 0; n < 100; n++ {
			nodeID := fmt.Sprintf("perf-node-%d-%03d", p, n)
			parent := "NULL"
			if rootID != "" {
				parent = "'" + rootID + "'"
			} else {
				rootID = nodeID
			}
			exec(`INSERT INTO ui_nodes(id, project_id, page_id, node_key, tag, label, parent_id, classes, tailwind_classes, spec_json, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, `+parent+`, 'mf-node', 'p-2', '{}', ?, ?)`,
				nodeID, pid, pageID, fmt.Sprintf("page-%d-node-%03d", p, n), "div", fmt.Sprintf("Node %d-%03d", p, n), now, now)
		}
		exec(`INSERT INTO api_endpoints(id, project_id, method, route, summary, status, version, created_at, updated_at)
			VALUES (?, ?, 'GET', ?, ?, 'draft', 1, ?, ?)`,
			fmt.Sprintf("perf-ep-%d", p), pid, fmt.Sprintf("/api/v1/halaman-%d", p), fmt.Sprintf("Endpoint %d", p), now, now)
		exec(`INSERT INTO backend_bindings(id, project_id, node_id, endpoint_id, request_schema_json, response_schema_json, db_mapping_json, validation_json, error_handling_json, status, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, '{"type":"object"}', '{"type":"object"}', '{}', '[]', '{}', 'draft', 1, ?, ?)`,
			fmt.Sprintf("perf-bind-%d", p), pid, fmt.Sprintf("perf-node-%d-050", p), fmt.Sprintf("perf-ep-%d", p), now, now)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("commit: %v", err)
	}
	return pid
}

func perfCompileRequest(pid string) CompileRequest {
	return CompileRequest{
		ProjectID:   pid,
		TaskType:    "general",
		Instruction: "Perbarui halaman katalog produk berdasarkan requirement terbaru",
		PageID:      "perf-page-0",
		NodeKey:     "page-0-node-050",
		Language:    "id",
		MaxTokens:   16000,
	}
}

// TestContextCompile500NodesPerformance mengukur target PRD §15.1/AC-015:
// kompilasi konteks proyek tipikal 500 node harus <= 1 detik di perangkat
// referensi (lihat docs/performance.md).
func TestContextCompile500NodesPerformance(t *testing.T) {
	d := dbtest.OpenTemp(t)
	pid := seedPerformanceProject(t, d)
	c := New(d, nil)
	req := perfCompileRequest(pid)

	// Warm-up (mengisi cache halaman SQLite & FTS).
	if _, err := c.Compile(stdctx.Background(), req); err != nil {
		t.Fatalf("Compile warm-up: %v", err)
	}

	const runs = 3
	var times []time.Duration
	for i := 0; i < runs; i++ {
		start := time.Now()
		compiled, err := c.Compile(stdctx.Background(), req)
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("Compile run %d: %v", i, err)
		}
		if compiled == nil || compiled.ContextHash == "" {
			t.Fatalf("Compile run %d menghasilkan konteks kosong", i)
		}
		times = append(times, elapsed)
		t.Logf("compile 500 node run %d: %v (packs=%d)", i+1, elapsed, len(compiled.Packs))
	}
	best := times[0]
	for _, d := range times[1:] {
		if d < best {
			best = d
		}
	}
	if best > time.Second {
		t.Fatalf("compile 500 node tercepat %v melebihi target 1 detik", best)
	}
}

// BenchmarkContextCompile500Nodes mengukur Biaya kompilasi konteks fixture 500 node.
func BenchmarkContextCompile500Nodes(b *testing.B) {
	d := dbtest.OpenTemp(b)
	pid := seedPerformanceProject(b, d)
	c := New(d, nil)
	req := perfCompileRequest(pid)
	if _, err := c.Compile(stdctx.Background(), req); err != nil {
		b.Fatalf("warm-up: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := c.Compile(stdctx.Background(), req); err != nil {
			b.Fatalf("Compile: %v", err)
		}
	}
}
