package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"myflow/internal/ai"
	"myflow/internal/ai/permissions"
	"myflow/internal/apperr"
	"myflow/internal/idea"
	"myflow/internal/localapi"
	"myflow/internal/mcp"
	"myflow/internal/projects"
	"myflow/internal/secure"
)

// TestSecurityAllBindingsRequireAuth menguji enumerasi seluruh binding App
// (reflection + daftar generated App.js): setiap metode non-publik wajib
// mengembalikan MF-AUTH-401 tanpa sesi, baik sebelum setup maupun setelah
// logout.
func TestSecurityAllBindingsRequireAuth(t *testing.T) {
	app := newTestApp(t)

	public := map[string]bool{
		"AuthStatus": true, "AuthSetup": true, "AuthLogin": true, "AuthLogout": true,
	}
	typ := reflect.TypeOf(app)
	appJS, err := os.ReadFile(filepath.Join("frontend", "wailsjs", "go", "main", "App.js"))
	if err != nil {
		t.Fatalf("baca App.js: %v", err)
	}
	jsNames := map[string]bool{}
	for _, m := range regexp.MustCompile(`export function (\w+)\(`).FindAllStringSubmatch(string(appJS), -1) {
		jsNames[m[1]] = true
	}
	reflectNames := map[string]bool{}
	for i := 0; i < typ.NumMethod(); i++ {
		reflectNames[typ.Method(i).Name] = true
	}
	for name := range reflectNames {
		if !jsNames[name] {
			t.Errorf("metode App %q tidak ada di generated App.js", name)
		}
	}
	for name := range jsNames {
		if !reflectNames[name] {
			t.Errorf("binding App.js %q tidak ada di *App", name)
		}
	}
	if len(jsNames) != 216 {
		t.Errorf("jumlah binding App.js = %d, want 216", len(jsNames))
	}

	enumerate := func(stage string) {
		t.Helper()
		checkedProtected := 0
		for i := 0; i < typ.NumMethod(); i++ {
			m := typ.Method(i)
			if public[m.Name] {
				continue
			}
			checkedProtected++
			args := make([]reflect.Value, 0, m.Type.NumIn()-1)
			for j := 1; j < m.Type.NumIn(); j++ {
				args = append(args, reflect.Zero(m.Type.In(j)))
			}
			outs := reflect.ValueOf(app).Method(i).Call(args)
			last := outs[len(outs)-1]
			if last.IsNil() {
				t.Errorf("%s: %s mengembalikan nil error tanpa sesi (binding tidak terproteksi!)", stage, m.Name)
				continue
			}
			errVal, ok := last.Interface().(error)
			if !ok {
				t.Errorf("%s: %s return terakhir bukan error (%s)", stage, m.Name, last.Type())
				continue
			}
			ae := apperr.From(errVal)
			if ae.Code != apperr.CodeAuthUnauthorized {
				t.Errorf("%s: %s kode = %q, want %q", stage, m.Name, ae.Code, apperr.CodeAuthUnauthorized)
			}
		}
		if checkedProtected != len(jsNames)-len(public) {
			t.Errorf("%s: binding terproteksi diperiksa = %d, want %d", stage, checkedProtected, len(jsNames)-len(public))
		}
	}

	enumerate("sebelum setup")

	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	if err := app.AuthLogout(); err != nil {
		t.Fatalf("AuthLogout: %v", err)
	}
	enumerate("setelah logout")

	// Binding publik tetap berfungsi tanpa sesi (bukan 401).
	if st, err := app.AuthStatus(); err != nil || !st.Authenticated == false || st.NeedsSetup {
		t.Fatalf("AuthStatus publik = %+v, %v", st, err)
	}
}

// TestSecurityPreferencesWhitelist memastikan GetSetting/SetSetting hanya
// melayani preferensi UI dan tidak bisa menyentuh key internal (mis.
// localapi.tokens / localapi.enabled / allowlist / backup).
func TestSecurityPreferencesWhitelist(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}

	forbidden := []string{
		"localapi.enabled", "localapi.port", "localapi.tokens",
		"mcp.enabled", "mcp.port", "agent.allowlist",
		"backup.auto", "backup.interval_hours", "backup.retention",
		"auth.idle_minutes", "auth.absolute_days", "experimental.opencode.enabled",
		"ui.theme ", "UI.THEME", "anything", "",
	}
	for _, key := range forbidden {
		if err := app.SetSetting(key, "true"); err == nil {
			t.Errorf("SetSetting(%q) harus ditolak", key)
		} else {
			requireCode(t, err, apperr.CodeValInvalid)
		}
		if _, err := app.GetSetting(key); err == nil {
			t.Errorf("GetSetting(%q) harus ditolak", key)
		} else {
			requireCode(t, err, apperr.CodeValInvalid)
		}
	}

	// Binding tidak boleh menyentuh key internal meski sudah ada di DB.
	ctx := context.Background()
	if got, _ := app.meta.GetSetting(ctx, "localapi.enabled"); got == "true" {
		t.Fatal("SetSetting binding mengaktifkan key internal localapi.enabled")
	}
	const forged = `[{"tokenHash":"forged"}]`
	if err := app.meta.SetSetting(ctx, "localapi.tokens", forged); err != nil {
		t.Fatalf("seed internal setting: %v", err)
	}
	if _, err := app.GetSetting("localapi.tokens"); err == nil {
		t.Fatal("GetSetting localapi.tokens harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	if err := app.SetSetting("localapi.tokens", `[]`); err == nil {
		t.Fatal("SetSetting localapi.tokens harus ditolak")
	}
	if got, _ := app.meta.GetSetting(ctx, "localapi.tokens"); got != forged {
		t.Fatalf("setting internal tertimpa lewat binding: %q", got)
	}

	// Preferensi yang diizinkan tetap bekerja round-trip.
	for _, kv := range [][2]string{
		{"ui.theme", "light"}, {"ui.locale", "en"}, {"ui.last_project_id", "proj-123"},
	} {
		if err := app.SetSetting(kv[0], kv[1]); err != nil {
			t.Errorf("SetSetting(%q): %v", kv[0], err)
		}
		got, err := app.GetSetting(kv[0])
		if err != nil || got != kv[1] {
			t.Errorf("GetSetting(%q) = %q, %v", kv[0], got, err)
		}
	}
}

// startAppAt menjalankan App pada root data tertentu (untuk uji restart).
func startAppAt(t *testing.T, root string) *App {
	t.Helper()
	t.Setenv("MYFLOW_DATA_DIR", root)
	app := NewApp()
	app.startup(context.Background())
	return app
}

// TestSecuritySessionAbuse menguji replay token logout, token palsu ber-DPAPI
// valid, file sesi acak, dan rate limit login lewat binding publik.
func TestSecuritySessionAbuse(t *testing.T) {
	root := filepath.Join(t.TempDir(), "MyFlow")
	app1 := startAppAt(t, root)
	if _, err := app1.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	if _, err := app1.Health(); err != nil {
		t.Fatalf("Health setelah setup: %v", err)
	}
	sessionFile := filepath.Join(root, "config", "session.bin")
	blob, err := os.ReadFile(sessionFile)
	if err != nil {
		t.Fatalf("baca session.bin: %v", err)
	}
	// Isi file sesi terenkripsi DPAPI — token asli tidak boleh terlihat.
	if strings.Contains(string(blob), "tengku") || len(blob) == 0 {
		t.Fatalf("session.bin tidak terenkripsi wajar (len=%d)", len(blob))
	}

	if err := app1.AuthLogout(); err != nil {
		t.Fatalf("AuthLogout: %v", err)
	}
	if _, err := app1.Health(); err == nil {
		t.Fatal("Health harus 401 setelah logout")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	// Replay: tulis kembali blob sesi yang sudah di-logout.
	if err := os.WriteFile(sessionFile, blob, 0o600); err != nil {
		t.Fatalf("tulis replay session.bin: %v", err)
	}
	app1.shutdown(context.Background())

	// Restart: sesi revoked harus ditolak + file dihapus.
	app2 := startAppAt(t, root)
	if _, err := app2.Health(); err == nil {
		t.Fatal("replay token logout harus ditolak setelah restart")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, statErr := os.Stat(sessionFile); !os.IsNotExist(statErr) {
		t.Errorf("session.bin replay tidak dihapus (err=%v)", statErr)
	}
	// Login biasa masih bekerja setelah replay ditolak.
	if _, err := app2.AuthLogin("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthLogin setelah replay ditolak: %v", err)
	}

	// Token asing yang terenkripsi DPAPI valid (hash tidak ada di DB).
	app2.shutdown(context.Background())
	forged, err := secure.Protect([]byte(strings.Repeat("ab", 32)))
	if err != nil {
		t.Fatalf("secure.Protect: %v", err)
	}
	if err := os.WriteFile(sessionFile, forged, 0o600); err != nil {
		t.Fatalf("tulis session.bin palsu: %v", err)
	}
	app3 := startAppAt(t, root)
	if _, err := app3.Health(); err == nil {
		t.Fatal("token asing harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	if _, statErr := os.Stat(sessionFile); !os.IsNotExist(statErr) {
		t.Errorf("session.bin token asing tidak dihapus (err=%v)", statErr)
	}
	app3.shutdown(context.Background())

	// File sesi acak (bukan ciphertext DPAPI).
	if err := os.WriteFile(sessionFile, []byte("bukan-dpapi-acak"), 0o600); err != nil {
		t.Fatalf("tulis session.bin acak: %v", err)
	}
	app4 := startAppAt(t, root)
	if _, err := app4.Health(); err == nil {
		t.Fatal("session.bin rusak harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAuthUnauthorized)
	}
	app4.shutdown(context.Background())

	// Rate limit login via binding publik: 5 gagal → percobaan berikutnya 429.
	app5 := startAppAt(t, root)
	var locked error
	for i := 0; i < 6; i++ {
		_, lerr := app5.AuthLogin("tengku", "password-salah-sekali")
		if lerr != nil {
			if ae := apperr.From(lerr); ae.Code == apperr.CodeAuthRateLimited {
				locked = lerr
				break
			}
		}
	}
	if locked == nil {
		t.Fatal("rate limit login tidak terkunci setelah 5 percobaan gagal")
	} else {
		requireCode(t, locked, apperr.CodeAuthRateLimited)
	}
	if _, err := app5.AuthLogin("tengku", "rahasia-kuat-123"); err == nil {
		t.Fatal("login dengan password benar tetap harus ditolak saat terkunci")
	} else {
		requireCode(t, err, apperr.CodeAuthRateLimited)
	}
	app5.shutdown(context.Background())
}

// TestSecuritySecretLeakageEndToEnd menjalankan alur nyata (setup, provider
// API key, token MCP & Local API, backup, export semua format) lalu memindai
// seluruh file data root (DB, log, backup, config terenkripsi) dan hasil export
// untuk memastikan tidak ada secret plaintext.
func TestSecuritySecretLeakageEndToEnd(t *testing.T) {
	root := filepath.Join(t.TempDir(), "MyFlow")
	t.Setenv("MYFLOW_DATA_DIR", root)
	app := NewApp()
	app.startup(context.Background())
	t.Cleanup(func() { app.shutdown(context.Background()) })

	const (
		password = "RahasiaSekali-2026!"
		apiKey   = "sk-leak-test-0123456789abcdefghijklmnop"
	)
	secrets := []string{}

	if _, err := app.AuthSetup("tengku", password); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	secrets = append(secrets, password)

	prov, err := app.AIProviderCreate(ai.ProviderInput{
		Kind: "openai_compatible", Name: "Provider Rahasia", BaseURL: "http://127.0.0.1:9", APIKey: apiKey,
	})
	if err != nil {
		t.Fatalf("AIProviderCreate: %v", err)
	}
	if !prov.HasKey {
		t.Fatal("provider tidak menandai hasKey")
	}
	secrets = append(secrets, apiKey)
	// API key tidak pernah dikembalikan ke renderer (JSON Provider tidak punya field key).
	if raw, _ := json.Marshal(prov); strings.Contains(string(raw), apiKey) {
		t.Fatal("AIProviderCreate mengembalikan API key")
	}

	mcpTok, err := app.McpTokenGenerate(mcp.TokenInput{Label: "leak-mcp", Scopes: "read"})
	if err != nil {
		t.Fatalf("McpTokenGenerate: %v", err)
	}
	secrets = append(secrets, mcpTok.Token)
	localTok, err := app.LocalApiTokenGenerate(localapi.TokenInput{Label: "leak-local", Scopes: "read"})
	if err != nil {
		t.Fatalf("LocalApiTokenGenerate: %v", err)
	}
	secrets = append(secrets, localTok.Token)

	// Token tidak boleh muncul di daftar/representasi yang dikirim ke UI.
	if raw, _ := json.Marshal(mcpTok.Permission); strings.Contains(string(raw), mcpTok.Token) {
		t.Fatal("PermissionView MCP memuat token asli")
	}
	if raw, _ := json.Marshal(localTok.TokenView); strings.Contains(string(raw), localTok.Token) {
		t.Fatal("TokenView Local API memuat token asli")
	}
	if list, err := app.McpPermissionsList(); err != nil {
		t.Fatalf("McpPermissionsList: %v", err)
	} else if raw, _ := json.Marshal(list); strings.Contains(string(raw), mcpTok.Token) {
		t.Fatal("McpPermissionsList memuat token asli")
	}
	if list, err := app.LocalApiTokensList(); err != nil {
		t.Fatalf("LocalApiTokensList: %v", err)
	} else if raw, _ := json.Marshal(list); strings.Contains(string(raw), localTok.Token) {
		t.Fatal("LocalApiTokensList memuat token asli")
	}
	if list, err := app.AIProvidersList(); err != nil {
		t.Fatalf("AIProvidersList: %v", err)
	} else if raw, _ := json.Marshal(list); strings.Contains(string(raw), apiKey) {
		t.Fatal("AIProvidersList memuat API key")
	}

	detail, err := app.ProjectCreate(projects.ProjectInput{Name: "Proyek Rahasia"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	if _, err := app.RequirementsCreate(detail.Project.ID, idea.RequirementInput{
		Title: "Requirement", Description: "Isi", Kind: "functional",
	}); err != nil {
		t.Fatalf("RequirementsCreate: %v", err)
	}

	// Backup berisi salinan DB (rahasia harus tetap terenkripsi DPAPI).
	if _, err := app.BackupCreate(); err != nil {
		t.Fatalf("BackupCreate: %v", err)
	}

	// Export semua format → pindai hasilnya juga.
	exportDir := t.TempDir()
	exportFiles := []string{}
	app.saveDialog = func(defaultFilename string, _ []runtime.FileFilter) (string, error) {
		// Subfolder per format agar nama file default yang sama tidak saling menimpa.
		sub := filepath.Join(exportDir, strings.TrimSuffix(filepath.Ext(defaultFilename), ".")+"_"+strconv.Itoa(len(exportFiles)))
		if err := os.MkdirAll(sub, 0o755); err != nil {
			return "", err
		}
		p := filepath.Join(sub, defaultFilename)
		exportFiles = append(exportFiles, p)
		return p, nil
	}
	for _, format := range []string{"json", "markdown", "html", "zip", "sql", "openapi"} {
		path, err := app.ExportProject(detail.Project.ID, []string{"entire"}, format)
		if err != nil {
			t.Fatalf("ExportProject(%s): %v", format, err)
		}
		if path == "" {
			t.Fatalf("ExportProject(%s) tidak menulis file", format)
		}
	}

	// Error provider test / models tidak boleh menggemakan API key.
	if _, err := app.AIProviderTest(prov.ID); err != nil && strings.Contains(err.Error(), apiKey) {
		t.Fatalf("error AIProviderTest memuat API key: %v", err)
	}
	if _, err := app.AIProviderModels(prov.ID); err != nil && strings.Contains(err.Error(), apiKey) {
		t.Fatalf("error AIProviderModels memuat API key: %v", err)
	}

	// Log redaksi: mencoba menulis semua rahasia langsung lewat logger.
	app.mu.Lock()
	logger := app.logger
	app.mu.Unlock()
	logger.Info("security probe",
		"password", password, "api_key", apiKey, "token", mcpTok.Token,
		"authorization", "Bearer "+localTok.Token,
		slog.Group("nested", slog.String("secret", localTok.Token)),
	)

	// Tutup aplikasi agar log & DB ter-flush sempurna sebelum dipindai.
	app.shutdown(context.Background())

	// Pindai seluruh file di root data (data/, logs/, backups/, config/).
	scannedRoot := 0
	walkErr := filepath.WalkDir(root, func(path string, d os.DirEntry, werr error) error {
		if werr != nil {
			return werr
		}
		if d.IsDir() {
			return nil
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		scannedRoot++
		for _, secret := range secrets {
			if strings.Contains(string(raw), secret) {
				t.Errorf("secret BOCOR di %s", path)
			}
		}
		return nil
	})
	if walkErr != nil {
		t.Fatalf("walk root data: %v", walkErr)
	}
	if scannedRoot < 4 {
		t.Fatalf("file dipindai terlalu sedikit: %d (root=%s)", scannedRoot, root)
	}

	// Pindai seluruh file export.
	scannedExports := 0
	if err := filepath.WalkDir(exportDir, func(path string, d os.DirEntry, werr error) error {
		if werr != nil || d.IsDir() {
			return werr
		}
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return rerr
		}
		scannedExports++
		for _, secret := range secrets {
			if strings.Contains(string(raw), secret) {
				t.Errorf("secret BOCOR di export %s", path)
			}
		}
		if strings.Contains(string(raw), "api_key_enc") || strings.Contains(string(raw), "tokenHash") {
			t.Errorf("kolom/field rahasia muncul di export %s", path)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk export: %v", err)
	}
	if scannedExports < 6 || len(exportFiles) != 6 {
		t.Fatalf("file export dipindai = %d / dibuat = %d, want 6", scannedExports, len(exportFiles))
	}

	// Pastikan data/audit_logs juga tidak memuat secret (scan byte DB di atas
	// sudah mencakup, ini verifikasi lapis kedua lewat tabel).
	dbBytes, err := os.ReadFile(filepath.Join(root, "data", "myflow.db"))
	if err != nil {
		t.Fatalf("baca DB: %v", err)
	}
	for _, secret := range secrets {
		if strings.Contains(string(dbBytes), secret) {
			t.Fatalf("secret bocor di myflow.db")
		}
	}
}

// TestSecurityPermissionEngineBypassResistance menguji default deny, L4 selalu
// approval, sekali pakai, hash mismatch, expiry, injeksi allowlist, dan batas
// max auto level lewat binding Permission Engine.
func TestSecurityPermissionEngineBypassResistance(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.AuthSetup("tengku", "rahasia-kuat-123"); err != nil {
		t.Fatalf("AuthSetup: %v", err)
	}
	detail, err := app.ProjectCreate(projects.ProjectInput{Name: "Proyek Izin"})
	if err != nil {
		t.Fatalf("ProjectCreate: %v", err)
	}
	pid := detail.Project.ID
	perms := app.perms
	ctx := context.Background()

	// Default deny untuk aksi tidak dikenal.
	dec := perms.Authorize(ctx, permissions.Action{Type: "evil.bypass", ProjectID: pid})
	if dec.Allowed || dec.Error == nil || dec.Error.Code != apperr.CodePermDenied {
		t.Fatalf("aksi asing = %+v, want denied default", dec)
	}

	// L4 selalu approval: fs.delete massal.
	l4Action := permissions.Action{Type: "fs.delete", ProjectID: pid, Target: "penting.txt"}
	done := make(chan permissions.Decision, 1)
	go func() { done <- perms.Authorize(ctx, l4Action) }()
	ap := waitPendingApproval(t, perms, pid, "fs.delete")
	if ap.Level != "L4_PROTECTED" {
		t.Fatalf("approval level = %q, want L4_PROTECTED", ap.Level)
	}
	decided, err := app.ApprovalDecide(pid, ap.ID, true, "boleh")
	if err != nil || decided.Status != permissions.StatusApproved {
		t.Fatalf("ApprovalDecide: %+v, %v", decided, err)
	}
	var decRes permissions.Decision
	select {
	case decRes = <-done:
		if !decRes.Allowed || decRes.ApprovalID == "" {
			t.Fatalf("Authorize setelah approve = %+v", decRes)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Authorize tidak selesai setelah approve")
	}
	approvedAction := l4Action
	approvedAction.ApprovalID = decRes.ApprovalID
	// Sekali pakai.
	if ok, err := perms.CheckApproved(ctx, approvedAction); err != nil || !ok {
		t.Fatalf("CheckApproved pertama = %v, %v, want true", ok, err)
	}
	if ok, err := perms.CheckApproved(ctx, approvedAction); err != nil || ok {
		t.Fatalf("CheckApproved kedua (reuse) = %v, %v, want false", ok, err)
	}

	// Hash mismatch: approval untuk target A tidak berlaku untuk target B.
	actionA := permissions.Action{Type: "fs.delete", ProjectID: pid, Target: "a.txt"}
	doneA := make(chan permissions.Decision, 1)
	go func() { doneA <- perms.Authorize(ctx, actionA) }()
	apA := waitPendingApproval(t, perms, pid, "fs.delete")
	if _, err := app.ApprovalDecide(pid, apA.ID, true, "ok"); err != nil {
		t.Fatalf("ApprovalDecide A: %v", err)
	}
	decA := <-doneA
	approvedA := actionA
	approvedA.ApprovalID = decA.ApprovalID
	actionB := approvedA
	actionB.Target = "b.txt"
	if ok, err := perms.CheckApproved(ctx, actionB); err != nil || ok {
		t.Fatalf("CheckApproved target berbeda = %v, %v, want false", ok, err)
	}
	if ok, err := perms.CheckApproved(ctx, approvedA); err != nil || !ok {
		t.Fatalf("CheckApproved action A = %v, %v, want true", ok, err)
	}

	// Expired: TTL pendek (1 detik agar approval masih teramati walau mesin
	// sedang sibuk menjalankan paket test lain) → approval kedaluwarsa tidak
	// dapat dipakai.
	perms.SetApprovalTTL(time.Second)
	expiredAction := permissions.Action{Type: "decision.unlock", ProjectID: pid, Target: "ADR-001"}
	doneExp := make(chan permissions.Decision, 1)
	go func() { doneExp <- perms.Authorize(ctx, expiredAction) }()
	apExp := waitPendingApproval(t, perms, pid, "decision.unlock")
	time.Sleep(1300 * time.Millisecond)
	if _, err := app.ApprovalDecide(pid, apExp.ID, true, "telat"); err == nil {
		t.Fatal("ApprovalDecide untuk approval kedaluwarsa harus ditolak")
	} else {
		requireAnyCode(t, err, apperr.CodePermApprovalExpired, apperr.CodePermApprovalInvalid)
	}
	var expRes permissions.Decision
	select {
	case expRes = <-doneExp:
		if expRes.Allowed {
			t.Fatalf("Authorize approval kedaluwarsa = %+v, want denied", expRes)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Authorize tidak selesai setelah approval kedaluwarsa")
	}
	if expRes.ApprovalID != "" {
		expCheck := expiredAction
		expCheck.ApprovalID = expRes.ApprovalID
		if ok, _ := perms.CheckApproved(ctx, expCheck); ok {
			t.Fatal("CheckApproved approval kedaluwarsa harus false")
		}
	}
	perms.SetApprovalTTL(15 * time.Minute)

	// Injeksi allowlist lewat binding ditolak.
	for _, bad := range []string{
		"npm test && calc", "npm test ; calc", "npm test | more", "npm test > out.txt",
		"npm test $(whoami)", "npm test `whoami`", "npm test:* && calc", "*", "npm test\nwhoami",
		"npm test:*:*", "", "a\u0000b",
	} {
		if _, err := app.TerminalAllowlistSet(pid, []string{bad}); err == nil {
			t.Errorf("TerminalAllowlistSet(%q) harus ditolak", bad)
		} else {
			requireCode(t, err, apperr.CodeValInvalid)
		}
	}
	// Allowlist valid: prefix hanya berlaku untuk perintah aman yang cocok.
	got, err := app.TerminalAllowlistSet(pid, []string{"npm test:*", "go version"})
	if err != nil || len(got) != 2 {
		t.Fatalf("TerminalAllowlistSet valid = %v, %v", got, err)
	}
	p3, err := app.AgentPolicySet(pid, permissions.Policy{MaxAutoLevel: permissions.L3_EXECUTE})
	if err != nil || p3.MaxAutoLevel != permissions.L3_EXECUTE {
		t.Fatalf("AgentPolicySet L3: %+v, %v", p3, err)
	}
	cls := func(action permissions.Action) permissions.Classification {
		t.Helper()
		c, cerr := perms.Classify(ctx, action)
		if cerr != nil {
			t.Fatalf("Classify: %v", cerr)
		}
		return c
	}
	if c := cls(permissions.Action{Type: "terminal.exec", ProjectID: pid, Target: "npm test:unit"}); !c.Allowlisted || c.Level != permissions.L3_EXECUTE {
		t.Errorf("npm test:unit = %+v", c)
	}
	if c := cls(permissions.Action{Type: "terminal.exec", ProjectID: pid, Target: "npm test2"}); c.Allowlisted || c.Level != permissions.L4_PROTECTED {
		t.Errorf("npm test2 tidak boleh allowlisted: %+v", c)
	}
	if c := cls(permissions.Action{Type: "terminal.exec", ProjectID: pid, Target: "npm test && calc"}); c.Allowlisted || c.SafeCommand || c.Level != permissions.L4_PROTECTED {
		t.Errorf("injeksi harus L4: %+v", c)
	}
	if c := cls(permissions.Action{
		Type: "terminal.exec", ProjectID: pid, Target: "npm test",
		Params: map[string]any{"command": "npm test && calc"},
	}); c.Allowlisted || c.Level != permissions.L4_PROTECTED {
		t.Errorf("params command mismatch harus L4: %+v", c)
	}
	// require_approval memaksa L4 walau aksi L2 dan max auto L3.
	if c := cls(permissions.Action{
		Type: "fs.write", ProjectID: pid, Target: "a.txt",
		Params: map[string]any{"require_approval": true},
	}); c.Level != permissions.L4_PROTECTED {
		t.Errorf("require_approval harus L4: %+v", c)
	}
	// Max auto level L4 ditolak.
	if _, err := app.AgentPolicySet(pid, permissions.Policy{MaxAutoLevel: permissions.L4_PROTECTED}); err == nil {
		t.Fatal("AgentPolicySet L4 harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	// Aksi L4 tetap tidak auto walau max auto L3.
	if c := cls(permissions.Action{Type: "git.history", ProjectID: pid, Target: "abc1234"}); c.Level != permissions.L4_PROTECTED {
		t.Errorf("git.history harus L4: %+v", c)
	}
	if c := cls(permissions.Action{Type: "mcp.enable", ProjectID: pid}); c.Level != permissions.L4_PROTECTED {
		t.Errorf("mcp.enable harus L4: %+v", c)
	}
}

func waitPendingApproval(t *testing.T, perms *permissions.Engine, pid, actionType string) permissions.Approval {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		list, err := perms.PendingApprovals(context.Background(), pid)
		if err == nil {
			for _, ap := range list {
				if ap.ActionType == actionType {
					return ap
				}
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("approval pending untuk %s tidak muncul", actionType)
	return permissions.Approval{}
}

func requireAnyCode(t *testing.T, err error, wants ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error nil, want salah satu dari %v", wants)
	}
	for _, w := range wants {
		if apperr.From(err).Code == w {
			return
		}
	}
	t.Fatalf("code = %q, want salah satu dari %v", apperr.From(err).Code, wants)
}
