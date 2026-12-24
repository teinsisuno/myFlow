package design

import (
	"errors"
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func TestEnsureDefaultTokensIdempotentAndValid(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	if err := env.svc.EnsureDefaultTokens(env.ctx, projectID); err != nil {
		t.Fatalf("EnsureDefaultTokens: %v", err)
	}
	tokens, err := env.svc.ListTokens(env.ctx, projectID)
	if err != nil {
		t.Fatalf("ListTokens: %v", err)
	}
	if len(tokens) < 10 {
		t.Fatalf("jumlah token default = %d, want >= 10", len(tokens))
	}
	byKey := map[string]Token{}
	for _, tok := range tokens {
		byKey[tok.TokenKey] = tok
		// Semua token default wajib lolos validasi yang sama dengan input pengguna.
		if _, err := validateTokenValue(tok.Category, tok.Value); err != nil {
			t.Errorf("default %s=%q gagal validasi: %v", tok.TokenKey, tok.Value, err)
		}
	}
	for key, want := range map[string]string{
		"color-primary":    "#3b82f6",
		"color-surface":    "#ffffff",
		"color-text":       "#0f172a",
		"color-border":     "#e2e8f0",
		"radius-md":        "8px",
		"spacing-md":       "16px",
		"font-sans":        "Inter, system-ui, sans-serif",
		"shadow-sm":        "0 1px 2px rgba(15, 23, 42, 0.08)",
		"breakpoint-md":    "768px",
		"layout-max-width": "1280px",
	} {
		if got := byKey[key]; got.TokenKey == "" {
			t.Errorf("token default %s tidak ada", key)
		} else if got.Value != want {
			t.Errorf("token default %s = %q, want %q", key, got.Value, want)
		}
	}

	// Idempoten: pemanggilan kedua tidak menambah baris.
	countBefore := len(tokens)
	if err := env.svc.EnsureDefaultTokens(env.ctx, projectID); err != nil {
		t.Fatalf("EnsureDefaultTokens kedua: %v", err)
	}
	again, _ := env.svc.ListTokens(env.ctx, projectID)
	if len(again) != countBefore {
		t.Errorf("jumlah token berubah setelah Ensure kedua: %d → %d", countBefore, len(again))
	}

	// Proyek yang sudah punya token (mis. kustom) tidak di-seed default.
	other := env.createProject(t, "Proyek B")
	if _, err := env.svc.CreateToken(env.ctx, other, TokenInput{Category: CategoryColor, TokenKey: "brand", Value: "#112233"}); err != nil {
		t.Fatalf("create kustom: %v", err)
	}
	if err := env.svc.EnsureDefaultTokens(env.ctx, other); err != nil {
		t.Fatalf("Ensure proyek B: %v", err)
	}
	listB, _ := env.svc.ListTokens(env.ctx, other)
	if len(listB) != 1 || listB[0].TokenKey != "brand" {
		t.Errorf("proyek B tidak boleh di-seed default: %+v", listB)
	}

	err = env.svc.EnsureDefaultTokens(env.ctx, "tidak-ada")
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestTokenCRUDAndAudit(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	created, err := env.svc.CreateToken(env.ctx, projectID, TokenInput{
		Category: " Color ", TokenKey: " brand-primary ", Value: " #3b82f6 ", Notes: "  warna utama  ",
	})
	if err != nil {
		t.Fatalf("CreateToken: %v", err)
	}
	if created.Category != CategoryColor || created.TokenKey != "brand-primary" || created.Value != "#3b82f6" || created.Notes != "warna utama" {
		t.Errorf("created = %+v", created)
	}
	if created.ID == "" || created.CreatedAt == "" || created.UpdatedAt == "" || created.ProjectID != projectID {
		t.Errorf("metadata = %+v", created)
	}
	if env.auditCount(t, "design.token.create") != 1 {
		t.Errorf("audit create = %d, want 1", env.auditCount(t, "design.token.create"))
	}
	pid, details := env.lastAuditDetails(t, "design.token.create")
	if pid != projectID || details["tokenKey"] != "brand-primary" || details["category"] != "color" {
		t.Errorf("audit create = pid %q details %v", pid, details)
	}

	updated, err := env.svc.UpdateToken(env.ctx, projectID, created.ID, TokenInput{
		Category: "color", TokenKey: "brand-secondary", Value: "rgb(59, 130, 246)", Notes: "diperbarui",
	})
	if err != nil {
		t.Fatalf("UpdateToken: %v", err)
	}
	if updated.TokenKey != "brand-secondary" || updated.Value != "rgb(59, 130, 246)" || updated.Notes != "diperbarui" || updated.CreatedAt != created.CreatedAt {
		t.Errorf("updated = %+v", updated)
	}
	if env.auditCount(t, "design.token.update") != 1 {
		t.Errorf("audit update = %d, want 1", env.auditCount(t, "design.token.update"))
	}

	// Duplikat key ditolak saat create maupun rename.
	_, err = env.svc.CreateToken(env.ctx, projectID, TokenInput{Category: CategorySpacing, TokenKey: "brand-secondary", Value: "4px"})
	ae := requireCode(t, err, apperr.CodeDBConflict)
	if ae.Details["field"] != "tokenKey" {
		t.Errorf("field = %v, want tokenKey", ae.Details["field"])
	}
	other, err := env.svc.CreateToken(env.ctx, projectID, TokenInput{Category: CategoryRadius, TokenKey: "radius-sm", Value: "4px"})
	if err != nil {
		t.Fatalf("create radius: %v", err)
	}
	_, err = env.svc.UpdateToken(env.ctx, projectID, other.ID, TokenInput{Category: CategoryRadius, TokenKey: "brand-secondary", Value: "4px"})
	requireCode(t, err, apperr.CodeDBConflict)

	list, err := env.svc.ListTokens(env.ctx, projectID)
	if err != nil || len(list) != 2 {
		t.Fatalf("ListTokens = %+v, %v", list, err)
	}
	// Urut kategori lalu token_key.
	if list[0].Category != CategoryColor || list[1].Category != CategoryRadius {
		t.Errorf("urutan = %s, %s", list[0].Category, list[1].Category)
	}

	if err := env.svc.DeleteToken(env.ctx, projectID, created.ID); err != nil {
		t.Fatalf("DeleteToken: %v", err)
	}
	if env.auditCount(t, "design.token.delete") != 1 {
		t.Errorf("audit delete = %d, want 1", env.auditCount(t, "design.token.delete"))
	}
	err = env.svc.DeleteToken(env.ctx, projectID, created.ID)
	requireCode(t, err, apperr.CodeDBNotFound)
	_, err = env.svc.UpdateToken(env.ctx, projectID, "tidak-ada", TokenInput{Category: CategoryColor, TokenKey: "x", Value: "#fff"})
	requireCode(t, err, apperr.CodeDBNotFound)
}

func TestTokenValidation(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")

	_, err := env.svc.CreateToken(env.ctx, "tidak-ada", TokenInput{Category: CategoryColor, TokenKey: "a", Value: "#fff"})
	requireCode(t, err, apperr.CodeDBNotFound)
	_, err = env.svc.ListTokens(env.ctx, "tidak-ada")
	requireCode(t, err, apperr.CodeDBNotFound)

	// Kategori asing.
	_, err = env.svc.CreateToken(env.ctx, projectID, TokenInput{Category: "warna", TokenKey: "a", Value: "#fff"})
	ae := requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "category" {
		t.Errorf("field = %v, want category", ae.Details["field"])
	}

	// Format token_key.
	for _, key := range []string{"", "Color", "color primary", "-awal", ".awal", "a_b", "a<b", strings.Repeat("a", maxTokenKeyLen+1)} {
		_, err := env.svc.CreateToken(env.ctx, projectID, TokenInput{Category: CategoryColor, TokenKey: key, Value: "#fff"})
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != "tokenKey" {
			t.Errorf("key %q: field = %v, want tokenKey", key, ae.Details["field"])
		}
	}
	for _, key := range []string{"a", "a1", "color.primary", "color-primary", "a.b-c.d9"} {
		if _, err := env.svc.CreateToken(env.ctx, projectID, TokenInput{Category: CategoryColor, TokenKey: key, Value: "#fff"}); err != nil {
			t.Errorf("key valid %q ditolak: %v", key, err)
		}
	}

	// Nilai valid per kategori.
	validValues := map[string][]string{
		CategoryColor:      {"#fff", "#112233", "#11223344", "rgb(59, 130, 246)", "rgba(0, 0, 0, 0.5)", "hsl(220, 90%, 56%)", "hsla(220, 90%, 56%, 0.5)", "var(--mf-primary)"},
		CategoryTypography: {"16px", "1.5rem", "100%", "14pt", "Inter, system-ui, sans-serif", "600"},
		CategorySpacing:    {"0", "4px", "8px 16px", "1rem 2rem"},
		CategoryRadius:     {"8px", "4px 8px", "50%"},
		CategoryShadow:     {"none", "0 1px 2px rgba(0, 0, 0, 0.2)", "inset 0 0 0 1px #e2e8f0"},
		CategoryBreakpoint: {"768px", "48em", "64rem"},
		CategoryLayout:     {"1280px", "12 kolom", "max-width: 1280px"},
	}
	for category, values := range validValues {
		for i, v := range values {
			key := "valid-" + category + "-" + string(rune('a'+i))
			if _, err := env.svc.CreateToken(env.ctx, projectID, TokenInput{Category: category, TokenKey: key, Value: v}); err != nil {
				t.Errorf("nilai valid %s %q ditolak: %v", category, v, err)
			}
		}
	}

	// Nilai tidak valid per kategori.
	invalidValues := []struct {
		category string
		value    string
	}{
		{CategoryColor, "merah"},
		{CategoryColor, "#12"},
		{CategoryColor, "#zzzzzz"},
		{CategoryColor, "rgb(1,2,3) extra"},
		{CategoryColor, "<script>alert(1)</script>"},
		{CategoryColor, "url(javascript:alert(1))"},
		{CategoryTypography, "bold!!"},
		{CategoryTypography, "<script>alert(1)</script>"},
		{CategorySpacing, "12pxx"},
		{CategorySpacing, "12px 13"},
		{CategorySpacing, "12px; color: red"},
		{CategoryRadius, "5"},
		{CategoryRadius, "calc(100% - 1px)"},
		{CategoryShadow, "<script>alert(1)</script>"},
		{CategoryShadow, "url(javascript:alert(1))"},
		{CategoryShadow, strings.Repeat("0 ", 150) + "px"},
		{CategoryBreakpoint, "large"},
		{CategoryBreakpoint, "768"},
		{CategoryLayout, "width:100%;<script>alert(1)</script>"},
		{CategoryLayout, "{}"},
	}
	for i, c := range invalidValues {
		key := "invalid-" + string(rune('a'+i))
		_, err := env.svc.CreateToken(env.ctx, projectID, TokenInput{Category: c.category, TokenKey: key, Value: c.value})
		ae := requireCode(t, err, apperr.CodeValInvalid)
		if ae.Details["field"] != "value" {
			t.Errorf("%s %q: field = %v, want value", c.category, c.value, ae.Details["field"])
		}
	}

	// Nilai kosong & catatan terlalu panjang.
	_, err = env.svc.CreateToken(env.ctx, projectID, TokenInput{Category: CategoryColor, TokenKey: "empty", Value: "   "})
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "value" {
		t.Errorf("field = %v, want value", ae.Details["field"])
	}
	_, err = env.svc.CreateToken(env.ctx, projectID, TokenInput{
		Category: CategoryColor, TokenKey: "notes-long", Value: "#fff", Notes: strings.Repeat("n", maxTokenNotesLen+1),
	})
	ae = requireCode(t, err, apperr.CodeValInvalid)
	if ae.Details["field"] != "notes" {
		t.Errorf("field = %v, want notes", ae.Details["field"])
	}
}

func TestTokenProjectIsolationAndKnowledgeHook(t *testing.T) {
	env := newTestEnv(t)
	projectA := env.createProject(t, "Proyek A")
	projectB := env.createProject(t, "Proyek B")

	rec := &recordingIndexer{}
	env.svc.SetIndexer(rec)
	tok, err := env.svc.CreateToken(env.ctx, projectA, TokenInput{Category: CategoryColor, TokenKey: "brand", Value: "#3b82f6"})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(rec.calls) != 1 || rec.calls[0] != projectA+"|design_token|"+tok.ID {
		t.Errorf("hook create = %v", rec.calls)
	}
	if _, err := env.svc.UpdateToken(env.ctx, projectA, tok.ID, TokenInput{Category: CategoryColor, TokenKey: "brand", Value: "#ef4444"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := env.svc.DeleteToken(env.ctx, projectA, tok.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if len(rec.calls) != 3 {
		t.Errorf("jumlah hook = %d, want 3: %v", len(rec.calls), rec.calls)
	}

	// Kegagalan hook tidak menggagalkan mutasi.
	env.svc.SetIndexer(&recordingIndexer{err: errors.New("indeks sibuk")})
	if _, err := env.svc.CreateToken(env.ctx, projectB, TokenInput{Category: CategoryColor, TokenKey: "brand", Value: "#3b82f6"}); err != nil {
		t.Fatalf("create dengan hook gagal: %v", err)
	}

	// Isolasi proyek.
	env.svc.SetIndexer(nil)
	tokA, err := env.svc.CreateToken(env.ctx, projectA, TokenInput{Category: CategoryColor, TokenKey: "milik-a", Value: "#111111"})
	if err != nil {
		t.Fatalf("create A: %v", err)
	}
	listB, err := env.svc.ListTokens(env.ctx, projectB)
	if err != nil || len(listB) != 1 || listB[0].TokenKey != "brand" {
		t.Fatalf("list B = %+v, %v", listB, err)
	}
	_, err = env.svc.UpdateToken(env.ctx, projectB, tokA.ID, TokenInput{Category: CategoryColor, TokenKey: "bajak", Value: "#222222"})
	requireCode(t, err, apperr.CodeDBNotFound)
	err = env.svc.DeleteToken(env.ctx, projectB, tokA.ID)
	requireCode(t, err, apperr.CodeDBNotFound)
	listA, _ := env.svc.ListTokens(env.ctx, projectA)
	if len(listA) != 1 || listA[0].TokenKey != "milik-a" || listA[0].Value != "#111111" {
		t.Errorf("token A berubah: %+v", listA)
	}
}

func TestDefaultTokensNotReseededAfterUserDeletesAll(t *testing.T) {
	env := newTestEnv(t)
	projectID := env.createProject(t, "Proyek A")
	if err := env.svc.EnsureDefaultTokens(env.ctx, projectID); err != nil {
		t.Fatalf("EnsureDefaultTokens: %v", err)
	}
	list, err := env.svc.ListTokens(env.ctx, projectID)
	if err != nil || len(list) == 0 {
		t.Fatalf("ListTokens awal = %d, %v", len(list), err)
	}
	for _, tok := range list {
		if err := env.svc.DeleteToken(env.ctx, projectID, tok.ID); err != nil {
			t.Fatalf("delete %s: %v", tok.TokenKey, err)
		}
	}
	// Pengguna sengaja mengosongkan token: Ensure tidak boleh men-seed ulang.
	if err := env.svc.EnsureDefaultTokens(env.ctx, projectID); err != nil {
		t.Fatalf("EnsureDefaultTokens setelah kosong: %v", err)
	}
	after, err := env.svc.ListTokens(env.ctx, projectID)
	if err != nil {
		t.Fatalf("ListTokens setelah kosong: %v", err)
	}
	if len(after) != 0 {
		t.Errorf("token default muncul kembali setelah pengguna menghapus semua token: %d", len(after))
	}

	// Proyek lama (belum punya penanda) dengan token kustom: Ensure hanya
	// memasang penanda tanpa men-seed default; setelah kosong pun tidak re-seed.
	legacy := env.createProject(t, "Proyek Lama")
	custom, err := env.svc.CreateToken(env.ctx, legacy, TokenInput{Category: CategoryColor, TokenKey: "brand", Value: "#112233"})
	if err != nil {
		t.Fatalf("create kustom: %v", err)
	}
	if err := env.svc.EnsureDefaultTokens(env.ctx, legacy); err != nil {
		t.Fatalf("Ensure proyek lama: %v", err)
	}
	legacyList, _ := env.svc.ListTokens(env.ctx, legacy)
	if len(legacyList) != 1 || legacyList[0].ID != custom.ID {
		t.Errorf("proyek lama dengan token kustom tidak boleh di-seed: %+v", legacyList)
	}
	if err := env.svc.DeleteToken(env.ctx, legacy, custom.ID); err != nil {
		t.Fatalf("delete kustom: %v", err)
	}
	if err := env.svc.EnsureDefaultTokens(env.ctx, legacy); err != nil {
		t.Fatalf("Ensure proyek lama setelah kosong: %v", err)
	}
	legacyAfter, _ := env.svc.ListTokens(env.ctx, legacy)
	if len(legacyAfter) != 0 {
		t.Errorf("proyek lama di-seed ulang setelah kosong: %d", len(legacyAfter))
	}
}
