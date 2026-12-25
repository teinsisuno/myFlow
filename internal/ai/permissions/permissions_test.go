package permissions

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
)

func newTestEngine(t *testing.T) (*Engine, *db.DB, string) {
	t.Helper()
	d := dbtest.OpenTemp(t)
	now := db.NowUTC()
	projectID := "proj-1"
	if _, err := d.ExecContext(context.Background(),
		`INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES (?, 'Proyek', '', 'active', ?, ?)`,
		projectID, now, now); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	e := New(d, nil)
	return e, d, projectID
}

func requireCode(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error nil, want %s", want)
	}
	ae := apperr.From(err)
	if ae.Code != want {
		t.Fatalf("code = %q, want %q (message: %q)", ae.Code, want, ae.Message)
	}
}

func decisionCode(d Decision) string {
	if d.Error == nil {
		return ""
	}
	return d.Error.Code
}

func action(projectID, actionType, target string) Action {
	return Action{Type: actionType, ProjectID: projectID, Target: target}
}

func waitApprovalEvent(t *testing.T, ch <-chan string) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case ev := <-ch:
			if ev == "approval:new" {
				return
			}
		case <-deadline:
			t.Fatal("tidak ada event approval:new")
		}
	}
}

func TestClassifyMatrixAndAllowlist(t *testing.T) {
	e, _, projectID := newTestEngine(t)
	ctx := context.Background()

	static := []struct {
		typ   string
		level Level
		known bool
	}{
		{"fs.read", L1_READ, true},
		{"fs.list", L1_READ, true},
		{"git.status", L1_READ, true},
		{"git.diff", L1_READ, true},
		{"fs.write", L2_WRITE, true},
		{"git.commit", L2_WRITE, true},
		{"fs.delete", L4_PROTECTED, true},
		{"db.schema_change", L4_PROTECTED, true},
		{"decision.unlock", L4_PROTECTED, true},
		{"git.history", L4_PROTECTED, true},
		{"backup.restore", L4_PROTECTED, true},
		{"integration.enable", L4_PROTECTED, true},
		{"mcp.enable", L4_PROTECTED, true},
		{"localapi.enable", L4_PROTECTED, true},
		{"aksi.aneh", L4_PROTECTED, false},
	}
	for _, tc := range static {
		cls, err := e.Classify(ctx, action(projectID, tc.typ, ""))
		if err != nil {
			t.Fatalf("Classify(%s): %v", tc.typ, err)
		}
		if cls.Known != tc.known || (tc.known && cls.Level != tc.level) {
			t.Errorf("Classify(%s) = known=%v level=%v, want known=%v level=%v",
				tc.typ, cls.Known, cls.Level, tc.known, tc.level)
		}
	}

	if _, err := e.SetAllowlist(ctx, projectID, []string{"npm test:*", "go test ./...", "go test ./... --foo"}); err != nil {
		t.Fatalf("SetAllowlist: %v", err)
	}
	commandCases := []struct {
		cmd         string
		wantLevel   Level
		allowlisted bool
		safe        bool
	}{
		{"npm test", L3_EXECUTE, true, true},
		{"npm test -- --run", L3_EXECUTE, true, true},
		{"npm test:unit", L3_EXECUTE, true, true},
		{"go test ./...", L3_EXECUTE, true, true},
		{"go test ./... --foo", L3_EXECUTE, true, true},
		{"go test ./... --bar", L4_PROTECTED, false, true},
		{"npm testing", L4_PROTECTED, false, true},
		{"npm test && rm -rf /", L4_PROTECTED, false, false},
		{"npm test; rm -rf /", L4_PROTECTED, false, false},
		{"npm test | cat", L4_PROTECTED, false, false},
		{"npm test > out.txt", L4_PROTECTED, false, false},
		{"npm test $(whoami)", L4_PROTECTED, false, false},
		{"npm test `whoami`", L4_PROTECTED, false, false},
		{"npm test\nrm -rf /", L4_PROTECTED, false, false},
		{"", L4_PROTECTED, false, false},
	}
	for _, tc := range commandCases {
		cls, err := e.Classify(ctx, action(projectID, "terminal.exec", tc.cmd))
		if err != nil {
			t.Fatalf("Classify(command %q): %v", tc.cmd, err)
		}
		if !cls.Known || cls.Level != tc.wantLevel || cls.Allowlisted != tc.allowlisted {
			t.Errorf("Classify(%q) = level %v allowlisted=%v, want %v/%v",
				tc.cmd, cls.Level, cls.Allowlisted, tc.wantLevel, tc.allowlisted)
		}
		if cls.SafeCommand != tc.safe {
			t.Errorf("Classify(%q) safe=%v, want %v", tc.cmd, cls.SafeCommand, tc.safe)
		}
	}

	// Command juga dibaca dari params.command bila Target kosong.
	cls, err := e.Classify(ctx, Action{Type: "terminal.exec", ProjectID: projectID, Params: map[string]any{"command": "npm test -- --watch"}})
	if err != nil || cls.Level != L3_EXECUTE {
		t.Fatalf("params.command = %+v, %v; want L3", cls, err)
	}
}

func TestAllowlistValidationAndGlobalFallback(t *testing.T) {
	e, d, projectID := newTestEngine(t)
	ctx := context.Background()

	badLists := [][]string{
		{""},
		{"   "},
		{"rm -rf /; echo x"},
		{"npm test && rm"},
		{"foo*"},
		{"npm test:* extra"},
		{"line1\nline2"},
		{strings.Repeat("a", 201)},
	}
	for _, list := range badLists {
		if _, err := e.SetAllowlist(ctx, projectID, list); err == nil {
			t.Errorf("SetAllowlist(%q) harus ditolak", list)
		} else {
			requireCode(t, err, apperr.CodeValInvalid)
		}
	}
	tooMany := make([]string, 101)
	for i := range tooMany {
		tooMany[i] = "cmd" + strings.Repeat("x", i%5) + string(rune('a'+i%26)) + ":" + string(rune('a'+(i/26)%26))
	}
	if _, err := e.SetAllowlist(ctx, projectID, tooMany); err == nil {
		t.Error("allowlist > 100 entri harus ditolak")
	}

	normalized, err := e.SetAllowlist(ctx, projectID, []string{"  npm test:*  ", "go test ./...", "npm test:*"})
	if err != nil {
		t.Fatalf("SetAllowlist valid: %v", err)
	}
	if len(normalized) != 2 || normalized[0] != "npm test:*" || normalized[1] != "go test ./..." {
		t.Errorf("normalized = %v", normalized)
	}
	got, err := e.GetAllowlist(ctx, projectID)
	if err != nil || len(got) != 2 {
		t.Fatalf("GetAllowlist = %v, %v", got, err)
	}

	// Proyek lain tanpa setting fallback ke global app_settings.agent.allowlist.
	now := db.NowUTC()
	if _, err := d.ExecContext(ctx, `INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES ('proj-2', 'P2', '', 'active', ?, ?)`, now, now); err != nil {
		t.Fatalf("seed project 2: %v", err)
	}
	globalEncoded, _ := json.Marshal(`["go test ./..."]`)
	if _, err := d.ExecContext(ctx, `INSERT INTO app_settings(key, value_json, updated_at) VALUES ('agent.allowlist', ?, ?)`, string(globalEncoded), now); err != nil {
		t.Fatalf("seed global allowlist: %v", err)
	}
	cls, err := e.Classify(ctx, action("proj-2", "terminal.exec", "go test ./..."))
	if err != nil || cls.Level != L3_EXECUTE {
		t.Fatalf("global fallback classify = %+v, %v", cls, err)
	}
	// Override proyek kosong menonaktifkan fallback global.
	if _, err := e.SetAllowlist(ctx, "proj-2", []string{}); err != nil {
		t.Fatalf("SetAllowlist kosong: %v", err)
	}
	cls, _ = e.Classify(ctx, action("proj-2", "terminal.exec", "go test ./..."))
	if cls.Level != L4_PROTECTED {
		t.Errorf("override proyek kosong harus L4, dapat %v", cls.Level)
	}
}

func TestPolicyValidationAndAudit(t *testing.T) {
	e, d, projectID := newTestEngine(t)
	ctx := context.Background()

	p, err := e.GetPolicy(ctx, projectID)
	if err != nil || p.MaxAutoLevel != L2_WRITE {
		t.Fatalf("policy default = %+v, %v; want L2", p, err)
	}
	for _, bad := range []Level{0, 4, -1, 9} {
		if _, err := e.SetPolicy(ctx, projectID, Policy{MaxAutoLevel: bad}); err == nil {
			t.Errorf("SetPolicy(%d) harus ditolak", bad)
		} else {
			requireCode(t, err, apperr.CodeValInvalid)
		}
	}
	updated, err := e.SetPolicy(ctx, projectID, Policy{MaxAutoLevel: L3_EXECUTE})
	if err != nil || updated.MaxAutoLevel != L3_EXECUTE {
		t.Fatalf("SetPolicy(L3) = %+v, %v", updated, err)
	}
	got, err := e.GetPolicy(ctx, projectID)
	if err != nil || got.MaxAutoLevel != L3_EXECUTE {
		t.Fatalf("GetPolicy = %+v, %v", got, err)
	}
	var raw string
	_ = d.QueryRowContext(ctx, `SELECT value_json FROM project_settings WHERE project_id = ? AND key = ?`, projectID, settingPolicy).Scan(&raw)
	var inner string
	if err := json.Unmarshal([]byte(raw), &inner); err != nil || !strings.Contains(inner, `"maxAutoLevel":3`) {
		t.Errorf("policy tersimpan = %q (inner %q, err %v)", raw, inner, err)
	}
	var auditCount int
	_ = d.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE project_id = ? AND action = 'agent.policy.set'`, projectID).Scan(&auditCount)
	if auditCount != 1 {
		t.Errorf("audit agent.policy.set = %d, want 1", auditCount)
	}
	if _, err := e.GetPolicy(ctx, "tidak-ada"); err == nil {
		t.Error("GetPolicy proyek tak ada harus error")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestAuthorizeAutoAndApprovalFlows(t *testing.T) {
	e, d, projectID := newTestEngine(t)
	ctx := context.Background()

	// L1/L2 default policy L2 → auto allowed.
	for _, typ := range []string{"fs.read", "fs.write"} {
		dec := e.Authorize(ctx, action(projectID, typ, "a.txt"))
		if !dec.Allowed || dec.NeedsApproval || dec.Error != nil {
			t.Errorf("Authorize(%s) = %+v, want auto allowed", typ, dec)
		}
	}
	var approvalRows int
	_ = d.QueryRowContext(ctx, `SELECT COUNT(*) FROM approvals WHERE project_id = ?`, projectID).Scan(&approvalRows)
	if approvalRows != 0 {
		t.Errorf("auto allowed tidak boleh membuat approval: %d", approvalRows)
	}

	// Aksi tidak dikenal → default deny tanpa approval.
	unknown := e.Authorize(ctx, action(projectID, "aksi.aneh", ""))
	if unknown.Allowed || decisionCode(unknown) != apperr.CodePermDenied {
		t.Errorf("unknown action = %+v", unknown)
	}
	_ = d.QueryRowContext(ctx, `SELECT COUNT(*) FROM approvals WHERE project_id = ?`, projectID).Scan(&approvalRows)
	if approvalRows != 0 {
		t.Errorf("default deny tidak boleh membuat approval: %d", approvalRows)
	}

	// L4 → approval; setujui dari goroutine lain.
	events := make(chan string, 16)
	e.SetEmitter(func(event string, _ ...any) {
		select {
		case events <- event:
		default:
		}
	})
	type resultBox struct {
		dec Decision
		err error
	}
	done := make(chan Decision, 1)
	go func() {
		done <- e.Authorize(ctx, action(projectID, "fs.delete", "src/old.ts"))
	}()
	var approvalID string
	waitApprovalEvent(t, events)
	pending, err := e.PendingApprovals(ctx, projectID)
	if err != nil || len(pending) != 1 {
		t.Fatalf("PendingApprovals = %+v, %v", pending, err)
	}
	approvalID = pending[0].ID
	if pending[0].ActionType != "fs.delete" || pending[0].Level != "L4_PROTECTED" || pending[0].Target != "src/old.ts" || pending[0].Status != "pending" {
		t.Errorf("pending = %+v", pending[0])
	}
	decided, err := e.Decide(ctx, approvalID, true, "hapus file lama")
	if err != nil || decided.Status != "approved" || decided.DecidedNote != "hapus file lama" || decided.DecidedAt == "" {
		t.Fatalf("Decide approve = %+v, %v", decided, err)
	}
	approvedDec := <-done
	if !approvedDec.Allowed || !approvedDec.NeedsApproval || approvedDec.ApprovalID != approvalID || approvedDec.Error != nil {
		t.Errorf("Authorize approved = %+v", approvedDec)
	}

	// L3 allowlisted dengan policy default L2 → perlu approval; tolak.
	if _, err := e.SetAllowlist(ctx, projectID, []string{"npm test:*"}); err != nil {
		t.Fatalf("SetAllowlist: %v", err)
	}
	denyDone := make(chan Decision, 1)
	go func() {
		denyDone <- e.Authorize(ctx, action(projectID, "terminal.exec", "npm test -- --run"))
	}()
	waitApprovalEvent(t, events)
	pending, _ = e.PendingApprovals(ctx, projectID)
	if len(pending) != 1 || pending[0].Level != "L3_EXECUTE" || pending[0].Risk != "medium" {
		t.Fatalf("pending terminal = %+v", pending)
	}
	denied, err := e.Decide(ctx, pending[0].ID, false, "belum perlu")
	if err != nil || denied.Status != "denied" {
		t.Fatalf("Decide deny = %+v, %v", denied, err)
	}
	deniedDec := <-denyDone
	if deniedDec.Allowed || decisionCode(deniedDec) != apperr.CodePermDenied || deniedDec.ApprovalID != pending[0].ID {
		t.Errorf("Authorize denied = %+v", deniedDec)
	}
	// Deciding lagi ditolak.
	if _, err := e.Decide(ctx, pending[0].ID, true, ""); err == nil {
		t.Error("Decide ulang harus ditolak")
	} else {
		requireCode(t, err, apperr.CodePermApprovalInvalid)
	}

	// Policy L3 → terminal allowlisted otomatis.
	if _, err := e.SetPolicy(ctx, projectID, Policy{MaxAutoLevel: L3_EXECUTE}); err != nil {
		t.Fatalf("SetPolicy L3: %v", err)
	}
	auto := e.Authorize(ctx, action(projectID, "terminal.exec", "npm test -- --watch"))
	if !auto.Allowed || auto.NeedsApproval || auto.Error != nil {
		t.Errorf("L3 allowlisted policy L3 = %+v, want auto", auto)
	}
	// Terminal tidak allowlist tetap L4 → approval (tidak auto).
	notAllowed := make(chan Decision, 1)
	go func() {
		notAllowed <- e.Authorize(ctx, action(projectID, "terminal.exec", "rm -rf /"))
	}()
	waitApprovalEvent(t, events)
	pending, _ = e.PendingApprovals(ctx, projectID)
	if len(pending) != 1 || pending[0].Level != "L4_PROTECTED" || pending[0].Risk != "high" {
		t.Fatalf("pending non-allowlist = %+v", pending)
	}
	if _, err := e.Decide(ctx, pending[0].ID, false, "berbahaya"); err != nil {
		t.Fatalf("Decide tolak: %v", err)
	}
	<-notAllowed

	// Policy L1 → fs.write perlu approval.
	if _, err := e.SetPolicy(ctx, projectID, Policy{MaxAutoLevel: L1_READ}); err != nil {
		t.Fatalf("SetPolicy L1: %v", err)
	}
	readOK := e.Authorize(ctx, action(projectID, "fs.read", "x"))
	if !readOK.Allowed {
		t.Errorf("fs.read policy L1 harus allowed: %+v", readOK)
	}
	writeDone := make(chan Decision, 1)
	go func() {
		writeDone <- e.Authorize(ctx, action(projectID, "fs.write", "x"))
	}()
	waitApprovalEvent(t, events)
	pending, _ = e.PendingApprovals(ctx, projectID)
	if len(pending) != 1 || pending[0].ActionType != "fs.write" {
		t.Fatalf("pending fs.write = %+v", pending)
	}
	if _, err := e.Decide(ctx, pending[0].ID, true, ""); err != nil {
		t.Fatalf("Decide write: %v", err)
	}
	if wd := <-writeDone; !wd.Allowed {
		t.Errorf("fs.write approved = %+v", wd)
	}

	// Audit tercatat untuk request/approve/deny.
	for _, act := range []string{"approval.request", "approval.approve", "approval.deny"} {
		var n int
		_ = d.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE project_id = ? AND action = ?`, projectID, act).Scan(&n)
		if n < 1 {
			t.Errorf("audit %s = %d, want >=1", act, n)
		}
	}
}

func TestApprovalExpiryAndCancel(t *testing.T) {
	e, d, projectID := newTestEngine(t)
	ctx := context.Background()
	e.approvalTTL = 40 * time.Millisecond

	decCh := make(chan Decision, 1)
	go func() {
		decCh <- e.Authorize(ctx, action(projectID, "fs.delete", "x"))
	}()
	var dec Decision
	select {
	case dec = <-decCh:
	case <-time.After(2 * time.Second):
		t.Fatal("Authorize tidak selesai saat expiry")
	}
	if dec.Allowed || decisionCode(dec) != apperr.CodePermApprovalExpired || dec.ApprovalID == "" {
		t.Errorf("expired decision = %+v", dec)
	}
	var status string
	_ = d.QueryRowContext(ctx, `SELECT status FROM approvals WHERE id = ?`, dec.ApprovalID).Scan(&status)
	if status != "expired" {
		t.Errorf("status approval = %q, want expired", status)
	}
	var auditN int
	_ = d.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE project_id = ? AND action = 'approval.expire'`, projectID).Scan(&auditN)
	if auditN != 1 {
		t.Errorf("audit approval.expire = %d, want 1", auditN)
	}
	// Decide pada approval expired ditolak.
	if _, err := e.Decide(ctx, dec.ApprovalID, true, ""); err == nil {
		t.Error("Decide approval expired harus gagal")
	} else {
		requireCode(t, err, apperr.CodePermApprovalExpired)
	}

	// Context cancel saat menunggu → approval pending di-expire.
	e.approvalTTL = 15 * time.Minute
	cctx, cancel := context.WithCancel(ctx)
	cancelCh := make(chan Decision, 1)
	go func() {
		cancelCh <- e.Authorize(cctx, action(projectID, "fs.delete", "y"))
	}()
	time.Sleep(40 * time.Millisecond)
	cancel()
	select {
	case dec = <-cancelCh:
	case <-time.After(2 * time.Second):
		t.Fatal("Authorize tidak kembali setelah ctx cancel")
	}
	if dec.Allowed {
		t.Errorf("canceled approval tidak boleh allowed: %+v", dec)
	}
	pending, _ := e.PendingApprovals(ctx, projectID)
	if len(pending) != 0 {
		t.Errorf("pending setelah cancel = %+v, want kosong", pending)
	}
}

func TestExpireStaleAndDecideExpired(t *testing.T) {
	e, d, projectID := newTestEngine(t)
	ctx := context.Background()
	now := time.Now().UTC()
	past := now.Add(-time.Minute).Format(time.RFC3339)
	future := now.Add(time.Minute).Format(time.RFC3339)
	if _, err := d.ExecContext(ctx, `
		INSERT INTO approvals(id, project_id, action_type, action_hash, payload_json, risk, status, requested_at, expires_at)
		VALUES ('ap-old', ?, 'fs.delete', 'h', '{}', 'high', 'pending', ?, ?)`,
		projectID, past, past); err != nil {
		t.Fatalf("seed old approval: %v", err)
	}
	if _, err := d.ExecContext(ctx, `
		INSERT INTO approvals(id, project_id, action_type, action_hash, payload_json, risk, status, requested_at, expires_at)
		VALUES ('ap-future', ?, 'fs.delete', 'h', '{}', 'high', 'pending', ?, ?)`,
		projectID, now.Format(time.RFC3339), future); err != nil {
		t.Fatalf("seed future approval: %v", err)
	}
	n, err := e.ExpireStale(ctx)
	if err != nil || n != 1 {
		t.Fatalf("ExpireStale = %d, %v; want 1", n, err)
	}
	n, _ = e.ExpireStale(ctx)
	if n != 0 {
		t.Errorf("ExpireStale kedua = %d, want 0", n)
	}
	if _, err := e.Decide(ctx, "ap-old", true, ""); err == nil {
		t.Error("Decide approval kedaluwarsa harus error")
	} else {
		requireCode(t, err, apperr.CodePermApprovalExpired)
	}
	if _, err := e.Decide(ctx, "tidak-ada", true, ""); err == nil {
		t.Error("Decide ID tak ada harus error")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestCheckApprovedHashExpiryAndSingleUse(t *testing.T) {
	e, d, projectID := newTestEngine(t)
	ctx := context.Background()

	orig := action(projectID, "fs.delete", "src/old.ts")
	decCh := make(chan Decision, 1)
	go func() { decCh <- e.Authorize(ctx, orig) }()
	var pending []Approval
	for i := 0; i < 100 && len(pending) == 0; i++ {
		time.Sleep(5 * time.Millisecond)
		pending, _ = e.PendingApprovals(ctx, projectID)
	}
	if len(pending) != 1 {
		t.Fatalf("pending = %+v", pending)
	}
	if _, err := e.Decide(ctx, pending[0].ID, true, "ok"); err != nil {
		t.Fatalf("Decide approve: %v", err)
	}
	dec := <-decCh
	if !dec.Allowed || dec.ApprovalID == "" {
		t.Fatalf("decision = %+v", dec)
	}

	approvedAction := orig
	approvedAction.ApprovalID = dec.ApprovalID

	// Hash berbeda dengan approval yang sama → tidak valid, tidak menghabiskan approval.
	wrong := approvedAction
	wrong.Target = "src/lain.ts"
	if ok, err := e.CheckApproved(ctx, wrong); err != nil || ok {
		t.Errorf("CheckApproved hash beda = %v, %v; want false,nil", ok, err)
	}
	// Approval belum dipakai → valid sekali.
	if ok, err := e.CheckApproved(ctx, approvedAction); err != nil || !ok {
		t.Fatalf("CheckApproved pertama = %v, %v; want true", ok, err)
	}
	// Pemakaian kedua ditolak (sekali pakai), termasuk setelah reload engine baru (durable audit).
	if ok, _ := e.CheckApproved(ctx, approvedAction); ok {
		t.Error("CheckApproved kedua harus false (sekali pakai)")
	}
	e2 := New(d, nil)
	if ok, _ := e2.CheckApproved(ctx, approvedAction); ok {
		t.Error("CheckApproved setelah engine baru harus tetap false (persisten)")
	}
	var usedN int
	_ = d.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE project_id = ? AND action = 'approval.used' AND entity_id = ?`, projectID, dec.ApprovalID).Scan(&usedN)
	if usedN != 1 {
		t.Errorf("audit approval.used = %d, want 1", usedN)
	}

	// Approve lalu kedaluwarsa → CheckApproved false.
	expCh := make(chan Decision, 1)
	go func() { expCh <- e.Authorize(ctx, action(projectID, "backup.restore", "x")) }()
	for i := 0; i < 100; i++ {
		p, _ := e.PendingApprovals(ctx, projectID)
		if len(p) == 1 {
			if _, err := e.Decide(ctx, p[0].ID, true, ""); err != nil {
				t.Fatalf("Decide restore: %v", err)
			}
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	expDec := <-expCh
	expAction := action(projectID, "backup.restore", "x")
	expAction.ApprovalID = expDec.ApprovalID
	// Paksa expires_at lewat langsung di DB.
	past := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	if _, err := d.ExecContext(ctx, `UPDATE approvals SET expires_at = ? WHERE id = ?`, past, expDec.ApprovalID); err != nil {
		t.Fatalf("update expires_at: %v", err)
	}
	if ok, err := e.CheckApproved(ctx, expAction); err != nil || ok {
		t.Errorf("CheckApproved expired = %v, %v; want false", ok, err)
	}
	// Approval ditolak → CheckApproved false.
	denCh := make(chan Decision, 1)
	go func() { denCh <- e.Authorize(ctx, action(projectID, "git.history", "x")) }()
	for i := 0; i < 100; i++ {
		p, _ := e.PendingApprovals(ctx, projectID)
		if len(p) == 1 {
			if _, err := e.Decide(ctx, p[0].ID, false, ""); err != nil {
				t.Fatalf("Decide deny: %v", err)
			}
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	denDec := <-denCh
	denAction := action(projectID, "git.history", "x")
	denAction.ApprovalID = denDec.ApprovalID
	if ok, _ := e.CheckApproved(ctx, denAction); ok {
		t.Error("CheckApproved untuk approval denied harus false")
	}
}

func TestApprovalListScopingAndProjectValidation(t *testing.T) {
	e, d, projectID := newTestEngine(t)
	ctx := context.Background()
	now := db.NowUTC()
	if _, err := d.ExecContext(ctx, `INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES ('proj-lain', 'Lain', '', 'active', ?, ?)`, now, now); err != nil {
		t.Fatalf("seed project lain: %v", err)
	}
	if _, err := d.ExecContext(ctx, `
		INSERT INTO approvals(id, project_id, action_type, action_hash, payload_json, risk, status, requested_at, expires_at)
		VALUES ('ap-1', ?, 'fs.delete', 'h1', '{}', 'high', 'pending', ?, ?),
		       ('ap-2', 'proj-lain', 'fs.delete', 'h2', '{}', 'high', 'pending', ?, ?)`,
		projectID, now, now, now, now); err != nil {
		t.Fatalf("seed approvals: %v", err)
	}
	list, err := e.ListApprovals(ctx, projectID, ApprovalFilter{Status: "pending", Limit: 10})
	if err != nil || len(list) != 1 || list[0].ID != "ap-1" {
		t.Fatalf("ListApprovals = %+v, %v", list, err)
	}
	dec := e.Authorize(ctx, Action{Type: "fs.read", ProjectID: "proj-tidak-ada"})
	if dec.Allowed || dec.Error == nil {
		t.Errorf("project tidak ada harus error: %+v", dec)
	}
	dec = e.Authorize(ctx, Action{Type: "", ProjectID: projectID})
	if dec.Allowed || dec.Error == nil {
		t.Errorf("action type kosong harus error: %+v", dec)
	}
}

func TestWaitersCleanedAndEmitterPanicSafe(t *testing.T) {
	e, _, projectID := newTestEngine(t)
	ctx := context.Background()
	e.approvalTTL = 30 * time.Millisecond
	e.SetEmitter(func(string, ...any) { panic("emitter boom") })
	dec := e.Authorize(ctx, action(projectID, "fs.delete", "x"))
	if dec.Error == nil || decisionCode(dec) != apperr.CodePermApprovalExpired {
		t.Errorf("emitter panic tidak boleh merusak Authorize: %+v", dec)
	}
	e.mu.Lock()
	waiters := len(e.waiters)
	e.mu.Unlock()
	if waiters != 0 {
		t.Errorf("waiters tersisa %d, want 0", waiters)
	}
}

func TestDecideInProjectScoping(t *testing.T) {
	e, d, projectID := newTestEngine(t)
	ctx := context.Background()
	now := db.NowUTC()
	if _, err := d.ExecContext(ctx, `INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES ('proj-2', 'P2', '', 'active', ?, ?)`, now, now); err != nil {
		t.Fatal(err)
	}
	future := time.Now().UTC().Add(10 * time.Minute).Format(time.RFC3339)
	if _, err := d.ExecContext(ctx, `
		INSERT INTO approvals(id, project_id, action_type, action_hash, payload_json, risk, status, requested_at, expires_at)
		VALUES ('ap-p1', ?, 'fs.delete', 'h', '{}', 'high', 'pending', ?, ?)`,
		projectID, now, future); err != nil {
		t.Fatal(err)
	}
	if _, err := e.DecideInProject(ctx, "proj-2", "ap-p1", true, ""); err == nil {
		t.Fatal("approval proyek lain tidak boleh diputuskan dari proyek berbeda")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := e.DecideInProject(ctx, "", "ap-p1", true, ""); err == nil {
		t.Fatal("projectID kosong harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := e.DecideInProject(ctx, projectID, "tidak-ada", true, ""); err == nil {
		t.Fatal("approval tidak ada harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	got, err := e.DecideInProject(ctx, projectID, "ap-p1", true, "ok")
	if err != nil || got.Status != StatusApproved {
		t.Fatalf("DecideInProject proyek benar = %+v, %v", got, err)
	}
}

func TestCommandMismatchExcludePendingAndExpiredDecideEvent(t *testing.T) {
	e, d, projectID := newTestEngine(t)
	ctx := context.Background()
	if _, err := e.SetAllowlist(ctx, projectID, []string{"npm test:*"}); err != nil {
		t.Fatalf("SetAllowlist: %v", err)
	}
	// Target aman tetapi params.command berbeda → tidak boleh allowlisted.
	cls, err := e.Classify(ctx, Action{
		Type: "terminal.exec", ProjectID: projectID, Target: "npm test",
		Params: map[string]any{"command": "rm -rf /"},
	})
	if err != nil {
		t.Fatalf("Classify mismatch: %v", err)
	}
	if cls.Level != L4_PROTECTED || cls.Allowlisted || cls.SafeCommand {
		t.Errorf("command mismatch harus L4 tidak allowlisted: %+v", cls)
	}
	// Bila keduanya sama, tetap allowlisted.
	cls, _ = e.Classify(ctx, Action{
		Type: "terminal.exec", ProjectID: projectID, Target: "npm test",
		Params: map[string]any{"command": "npm test"},
	})
	if cls.Level != L3_EXECUTE || !cls.Allowlisted {
		t.Errorf("command sama harus L3 allowlisted: %+v", cls)
	}

	// ExcludePending tidak memasukkan approval pending.
	now := time.Now().UTC()
	future := now.Add(10 * time.Minute).Format(time.RFC3339)
	past := now.Add(-time.Minute).Format(time.RFC3339)
	for _, row := range []struct{ id, status, exp string }{
		{"ap-pending", "pending", future},
		{"ap-approved", "approved", future},
		{"ap-expired", "pending", past},
	} {
		if _, err := d.ExecContext(ctx, `
			INSERT INTO approvals(id, project_id, action_type, action_hash, payload_json, risk, status, requested_at, expires_at)
			VALUES (?, ?, 'fs.delete', 'h', '{}', 'high', ?, ?, ?)`,
			row.id, projectID, row.status, now.Format(time.RFC3339), row.exp); err != nil {
			t.Fatalf("seed %s: %v", row.id, err)
		}
	}
	history, err := e.ListApprovals(ctx, projectID, ApprovalFilter{ExcludePending: true, Limit: 50})
	if err != nil {
		t.Fatalf("ListApprovals exclude pending: %v", err)
	}
	if len(history) != 1 || history[0].ID != "ap-approved" {
		t.Errorf("history exclude pending = %+v, want hanya ap-approved", history)
	}

	// Decide pada approval yang kedaluwarsa mengirim event approval:update.
	events := make(chan string, 8)
	e.SetEmitter(func(event string, _ ...any) {
		select {
		case events <- event:
		default:
		}
	})
	if _, err := e.Decide(ctx, "ap-expired", true, ""); err == nil {
		t.Fatal("Decide approval expired harus error")
	} else {
		requireCode(t, err, apperr.CodePermApprovalExpired)
	}
	seenUpdate := false
	for len(events) > 0 {
		if <-events == "approval:update" {
			seenUpdate = true
		}
	}
	if !seenUpdate {
		t.Error("Decide approval expired harus memancarkan approval:update")
	}
	var status string
	_ = d.QueryRowContext(ctx, `SELECT status FROM approvals WHERE id = 'ap-expired'`).Scan(&status)
	if status != StatusExpired {
		t.Errorf("status ap-expired = %q, want expired", status)
	}
}

func TestRequireApprovalParamForcesL4(t *testing.T) {
	e, _, projectID := newTestEngine(t)
	ctx := context.Background()
	if _, err := e.SetPolicy(ctx, projectID, Policy{MaxAutoLevel: L3_EXECUTE}); err != nil {
		t.Fatalf("SetPolicy: %v", err)
	}
	act := Action{
		Type: "git.commit", ProjectID: projectID, Target: "pesan",
		Params: map[string]any{"message": "pesan", "require_approval": true},
	}
	cls, err := e.Classify(ctx, act)
	if err != nil || cls.Level != L4_PROTECTED {
		t.Fatalf("Classify = %+v, %v; want L4", cls, err)
	}
	done := make(chan Decision, 1)
	go func() { done <- e.Authorize(ctx, act) }()
	var pending []Approval
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		pending, err = e.PendingApprovals(ctx, projectID)
		if err == nil && len(pending) == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(pending) != 1 || pending[0].ActionType != "git.commit" || pending[0].Level != "L4_PROTECTED" {
		t.Fatalf("pending = %+v", pending)
	}
	if _, err := e.DecideInProject(ctx, projectID, pending[0].ID, true, "ok"); err != nil {
		t.Fatalf("DecideInProject: %v", err)
	}
	dec := <-done
	if !dec.Allowed || dec.ApprovalID != pending[0].ID {
		t.Fatalf("decision = %+v", dec)
	}
}
