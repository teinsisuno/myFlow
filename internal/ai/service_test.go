package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
	"myflow/internal/secure"
)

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

// fakeCrypto adalah enkripsi reversibel sederhana untuk test lintas-platform.
// Test DPAPI asli ada di TestProviderKeyEncryptedWithDPAPIOnWindows.
func fakeProtect(plain []byte) ([]byte, error) {
	out := make([]byte, len(plain))
	for i, b := range plain {
		out[i] = b ^ 0xA5
	}
	return out, nil
}

func fakeUnprotect(blob []byte) ([]byte, error) {
	return fakeProtect(blob)
}

func newTestService(t *testing.T) (*Service, *db.DB) {
	t.Helper()
	d := dbtest.OpenTemp(t)
	svc := New(d, nil)
	svc.protect = fakeProtect
	svc.unprotect = fakeUnprotect
	return svc, d
}

func TestProviderCRUDEncryptsKeyAndNeverReturnsIt(t *testing.T) {
	svc, d := newTestService(t)
	ctx := context.Background()
	secret := "sk-super-rahasia-123"

	created, err := svc.CreateProvider(ctx, ProviderInput{
		Kind:    "openai",
		Name:    "OpenAI Utama",
		BaseURL: "",
		APIKey:  secret,
		Extra:   map[string]any{"organization": "org-1"},
	})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	if !created.HasKey {
		t.Fatal("HasKey harus true setelah API key diisi")
	}
	if created.Kind != "openai" || created.Name != "OpenAI Utama" {
		t.Errorf("created = %+v", created)
	}
	if created.Extra["organization"] != "org-1" {
		t.Errorf("Extra = %+v", created.Extra)
	}

	// API key terenkripsi (bukan plaintext) dan has_key=1 di DB.
	var enc []byte
	var hasKey int
	if err := d.QueryRowContext(ctx,
		`SELECT api_key_enc, has_key FROM ai_providers WHERE id = ?`, created.ID).Scan(&enc, &hasKey); err != nil {
		t.Fatalf("query provider: %v", err)
	}
	if hasKey != 1 {
		t.Errorf("has_key = %d, want 1", hasKey)
	}
	if len(enc) == 0 || string(enc) == secret || strings.Contains(string(enc), secret) {
		t.Fatalf("api_key_enc tidak terenkripsi dengan benar (%d byte)", len(enc))
	}
	if plain, err := svc.unprotect(enc); err != nil || string(plain) != secret {
		t.Fatalf("hasil unprotect = %q, %v", string(plain), err)
	}

	// Representasi JSON provider tidak pernah memuat key.
	raw, _ := json.Marshal(created)
	if strings.Contains(string(raw), secret) || strings.Contains(strings.ToLower(string(raw)), "apikey") {
		t.Errorf("JSON provider membocorkan key: %s", raw)
	}

	list, err := svc.ListProviders(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListProviders = %v, %v", list, err)
	}
	rawList, _ := json.Marshal(list)
	if strings.Contains(string(rawList), secret) || strings.Contains(string(rawList), "api_key") {
		t.Errorf("ListProviders membocorkan key: %s", rawList)
	}

	// Update tanpa API key mempertahankan key lama.
	updated, err := svc.UpdateProvider(ctx, created.ID, ProviderInput{
		Kind:    "openai",
		Name:    "OpenAI Ganti Nama",
		BaseURL: "https://api.openai.com/v1",
	})
	if err != nil {
		t.Fatalf("UpdateProvider: %v", err)
	}
	if !updated.HasKey || updated.Name != "OpenAI Ganti Nama" {
		t.Errorf("updated = %+v", updated)
	}
	var enc2 []byte
	_ = d.QueryRowContext(ctx, `SELECT api_key_enc FROM ai_providers WHERE id = ?`, created.ID).Scan(&enc2)
	if string(enc2) != string(enc) {
		t.Error("update tanpa API key tidak boleh mengubah api_key_enc")
	}

	// API key baru mengganti.
	updated, err = svc.UpdateProvider(ctx, created.ID, ProviderInput{
		Kind: "openai", Name: "OpenAI Ganti Nama", APIKey: "sk-baru-456",
	})
	if err != nil {
		t.Fatalf("UpdateProvider key baru: %v", err)
	}
	var enc3 []byte
	_ = d.QueryRowContext(ctx, `SELECT api_key_enc FROM ai_providers WHERE id = ?`, created.ID).Scan(&enc3)
	if string(enc3) == string(enc) {
		t.Error("API key baru harus mengganti blob terenkripsi")
	}
	if plain, _ := svc.unprotect(enc3); string(plain) != "sk-baru-456" {
		t.Errorf("key baru tidak tersimpan benar: %q", plain)
	}

	// ClearKey menghapus key.
	cleared, err := svc.ClearProviderKey(ctx, created.ID)
	if err != nil {
		t.Fatalf("ClearProviderKey: %v", err)
	}
	if cleared.HasKey {
		t.Error("HasKey harus false setelah ClearProviderKey")
	}
	var enc4 []byte
	var hasKey4 int
	_ = d.QueryRowContext(ctx, `SELECT api_key_enc, has_key FROM ai_providers WHERE id = ?`, created.ID).Scan(&enc4, &hasKey4)
	if len(enc4) != 0 || hasKey4 != 0 {
		t.Errorf("setelah clear: enc=%d has_key=%d", len(enc4), hasKey4)
	}
	if updated.HasKey == false {
		_ = updated
	}

	// Update dengan APIKey dan ClearKey sekaligus ditolak.
	if _, err := svc.UpdateProvider(ctx, created.ID, ProviderInput{
		Kind: "openai", Name: "OpenAI Ganti Nama", APIKey: "x", ClearKey: true,
	}); err == nil {
		t.Fatal("APIKey + ClearKey bersamaan harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}

	// Audit tercatat, tanpa rahasia.
	var count int
	_ = d.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_logs WHERE action LIKE 'ai.provider.%'`).Scan(&count)
	if count < 4 {
		t.Errorf("audit ai.provider.* = %d, want >= 4", count)
	}
	rows, _ := d.QueryContext(ctx, `SELECT details_json FROM audit_logs WHERE action LIKE 'ai.provider.%'`)
	if rows != nil {
		defer rows.Close()
		for rows.Next() {
			var details string
			_ = rows.Scan(&details)
			if strings.Contains(details, secret) || strings.Contains(details, "sk-baru-456") {
				t.Errorf("audit membocorkan API key: %s", details)
			}
		}
	}

	// Delete.
	if err := svc.DeleteProvider(ctx, created.ID); err != nil {
		t.Fatalf("DeleteProvider: %v", err)
	}
	list, _ = svc.ListProviders(ctx)
	if len(list) != 0 {
		t.Errorf("ListProviders setelah delete = %+v", list)
	}
}

func TestProviderValidation(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	if _, err := svc.CreateProvider(ctx, ProviderInput{Kind: "zhipu", Name: "X"}); err == nil {
		t.Fatal("kind tak dikenal harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAIConfig)
	}
	if _, err := svc.CreateProvider(ctx, ProviderInput{Kind: "openai_compatible", Name: "X"}); err == nil {
		t.Fatal("openai_compatible tanpa base URL harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeAIConfig)
	}
	if _, err := svc.CreateProvider(ctx, ProviderInput{Kind: "ollama", Name: "  "}); err == nil {
		t.Fatal("nama kosong harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}
	if _, err := svc.CreateProvider(ctx, ProviderInput{Kind: "ollama", Name: "Lokal"}); err != nil {
		t.Fatalf("ollama tanpa key harus diizinkan: %v", err)
	}
	if _, err := svc.CreateProvider(ctx, ProviderInput{Kind: "ollama", Name: "Lokal"}); err == nil {
		t.Fatal("nama duplikat per kind harus ditolak")
	}
	if err := svc.DeleteProvider(ctx, "tidak-ada"); err == nil {
		t.Fatal("delete provider tak ada harus error")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestTestProviderPersistsHealthAndHonestResult(t *testing.T) {
	svc, d := newTestService(t)
	ctx := context.Background()
	var mu sync.Mutex
	var fail bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if fail {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":{"message":"invalid api key"}}`)
			return
		}
		if r.URL.Path != "/models" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk-test" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"m-1"}]}`)
	}))
	defer srv.Close()

	prov, err := svc.CreateProvider(ctx, ProviderInput{
		Kind: "openai_compatible", Name: "Mock", BaseURL: srv.URL, APIKey: "sk-test",
	})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}

	res, err := svc.TestProvider(ctx, prov.ID)
	if err != nil {
		t.Fatalf("TestProvider: %v", err)
	}
	if !res.OK || res.LatencyMs < 0 || res.Message == "" {
		t.Errorf("res = %+v", res)
	}

	var healthRaw, lastTested string
	var health any
	if err := d.QueryRowContext(ctx,
		`SELECT health_json, last_tested_at FROM ai_providers WHERE id = ?`, prov.ID).Scan(&healthRaw, &lastTested); err != nil {
		t.Fatalf("query health: %v", err)
	}
	if lastTested == "" {
		t.Error("last_tested_at harus terisi")
	}
	_ = json.Unmarshal([]byte(healthRaw), &health)
	if strings.Contains(healthRaw, "sk-test") {
		t.Errorf("health_json membocorkan key: %s", healthRaw)
	}

	list, _ := svc.ListProviders(ctx)
	if len(list) != 1 || !list[0].Health.OK || list[0].LastTestedAt == "" {
		t.Errorf("provider health tidak tersimpan: %+v", list)
	}

	// Gagal: hasil jujur ok=false dengan kode error, bukan error Go.
	mu.Lock()
	fail = true
	mu.Unlock()
	res, err = svc.TestProvider(ctx, prov.ID)
	if err != nil {
		t.Fatalf("TestProvider gagal harus mengembalikan hasil, bukan error: %v", err)
	}
	if res.OK {
		t.Error("res.OK harus false")
	}
	if res.Code != apperr.CodeAIAuth {
		t.Errorf("res.Code = %q, want %q", res.Code, apperr.CodeAIAuth)
	}
	if res.Message == "" || strings.Contains(res.Message, "sk-test") {
		t.Errorf("res.Message = %q", res.Message)
	}
	_ = d.QueryRowContext(ctx, `SELECT health_json FROM ai_providers WHERE id = ?`, prov.ID).Scan(&healthRaw)
	if !strings.Contains(healthRaw, `"ok":false`) {
		t.Errorf("health_json fail = %s", healthRaw)
	}

	// Model list (server kembali sehat).
	mu.Lock()
	fail = false
	mu.Unlock()
	models, err := svc.ListProviderModels(ctx, prov.ID)
	if err != nil {
		t.Fatalf("ListProviderModels: %v", err)
	}
	if len(models) != 1 || models[0].ID != "m-1" {
		t.Errorf("models = %+v", models)
	}
}

func TestListProviderModelsUnsupportedIsHonest(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	prov, err := svc.CreateProvider(ctx, ProviderInput{Kind: "anthropic", Name: "Claude", APIKey: "k"})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	if _, err := svc.ListProviderModels(ctx, prov.ID); err == nil {
		t.Fatal("anthropic tanpa ModelLister harus mengembalikan error jujur")
	} else {
		requireCode(t, err, apperr.CodeAIUnsupported)
	}
}

func TestModelCRUDDefaultsAndProjectDefault(t *testing.T) {
	svc, d := newTestService(t)
	ctx := context.Background()
	prov, err := svc.CreateProvider(ctx, ProviderInput{Kind: "ollama", Name: "Lokal"})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}

	m, err := svc.CreateModel(ctx, ModelInput{ProviderID: prov.ID, ModelID: "llama3:8b"})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	if m.ContextBudget != DefaultContextBudget || m.MaxOutputTokens != DefaultMaxOutputTokens {
		t.Errorf("default model = %+v", m)
	}
	if m.DisplayName != "llama3:8b" {
		t.Errorf("DisplayName = %q", m.DisplayName)
	}
	if m.SupportsJSONSchema {
		t.Error("SupportsJSONSchema default harus false")
	}

	if _, err := svc.CreateModel(ctx, ModelInput{ProviderID: prov.ID, ModelID: "llama3:8b"}); err == nil {
		t.Fatal("model_id duplikat per provider harus ditolak")
	}
	if _, err := svc.CreateModel(ctx, ModelInput{ProviderID: "tidak-ada", ModelID: "x"}); err == nil {
		t.Fatal("provider tidak ada harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	if _, err := svc.CreateModel(ctx, ModelInput{ProviderID: prov.ID, ModelID: "  "}); err == nil {
		t.Fatal("model_id kosong harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeValInvalid)
	}

	updated, err := svc.UpdateModel(ctx, m.ID, ModelInput{
		ProviderID: prov.ID, ModelID: "llama3:8b", DisplayName: "Llama 3 8B",
		ContextBudget: 32000, MaxOutputTokens: 2048, SupportsJSONSchema: true,
		Cost: map[string]any{"input": 0.1},
	})
	if err != nil {
		t.Fatalf("UpdateModel: %v", err)
	}
	if updated.ContextBudget != 32000 || !updated.SupportsJSONSchema || updated.DisplayName != "Llama 3 8B" {
		t.Errorf("updated = %+v", updated)
	}
	if updated.Cost["input"] != 0.1 {
		t.Errorf("Cost = %+v", updated.Cost)
	}

	list, err := svc.ListModels(ctx, "")
	if err != nil || len(list) != 1 {
		t.Fatalf("ListModels = %v, %v", list, err)
	}
	listByProv, err := svc.ListModels(ctx, prov.ID)
	if err != nil || len(listByProv) != 1 {
		t.Fatalf("ListModels(provider) = %v, %v", listByProv, err)
	}

	// Proyek + default model.
	now := db.NowUTC()
	if _, err := d.ExecContext(ctx,
		`INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES (?, ?, '', 'active', ?, ?)`,
		"proj-1", "Proyek AI", now, now); err != nil {
		t.Fatalf("insert project: %v", err)
	}
	if def, err := svc.GetProjectDefaultModel(ctx, "proj-1"); err != nil || def != nil {
		t.Fatalf("default awal = %+v, %v; want nil", def, err)
	}
	if err := svc.SetProjectDefaultModel(ctx, "proj-1", m.ID); err != nil {
		t.Fatalf("SetProjectDefaultModel: %v", err)
	}
	def, err := svc.GetProjectDefaultModel(ctx, "proj-1")
	if err != nil || def == nil || def.ID != m.ID {
		t.Fatalf("default = %+v, %v", def, err)
	}
	var rawValue string
	_ = d.QueryRowContext(ctx,
		`SELECT value_json FROM project_settings WHERE project_id = ? AND key = ?`, "proj-1", SettingDefaultModelID).Scan(&rawValue)
	if !strings.Contains(rawValue, m.ID) {
		t.Errorf("project_settings value = %s", rawValue)
	}
	if err := svc.SetProjectDefaultModel(ctx, "proj-1", "model-tidak-ada"); err == nil {
		t.Fatal("model tidak ada harus ditolak")
	}
	if err := svc.SetProjectDefaultModel(ctx, "proj-1", ""); err != nil {
		t.Fatalf("clear default: %v", err)
	}
	if def, _ := svc.GetProjectDefaultModel(ctx, "proj-1"); def != nil {
		t.Errorf("default setelah clear = %+v, want nil", def)
	}

	if err := svc.DeleteModel(ctx, m.ID); err != nil {
		t.Fatalf("DeleteModel: %v", err)
	}
	if list, _ := svc.ListModels(ctx, ""); len(list) != 0 {
		t.Errorf("ListModels setelah delete = %+v", list)
	}
}

func TestProviderKeyEncryptedWithDPAPIOnWindows(t *testing.T) {
	if os.Getenv("MYFLOW_SKIP_DPAPI") != "" {
		t.Skip("MYFLOW_SKIP_DPAPI diset")
	}
	d := dbtest.OpenTemp(t)
	svc := New(d, nil) // memakai secure.Protect/Unprotect asli (DPAPI di Windows)
	ctx := context.Background()
	prov, err := svc.CreateProvider(ctx, ProviderInput{
		Kind: "openai", Name: "DPAPI", APIKey: "sk-dpapi-test",
	})
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "dpapi") {
			t.Skipf("DPAPI tidak tersedia di lingkungan ini: %v", err)
		}
		t.Fatalf("CreateProvider: %v", err)
	}
	var enc []byte
	_ = d.QueryRowContext(ctx, `SELECT api_key_enc FROM ai_providers WHERE id = ?`, prov.ID).Scan(&enc)
	if len(enc) == 0 || string(enc) == "sk-dpapi-test" {
		t.Fatalf("api_key_enc bukan blob DPAPI")
	}
	plain, err := secure.Unprotect(enc)
	if err != nil {
		t.Fatalf("secure.Unprotect: %v", err)
	}
	if string(plain) != "sk-dpapi-test" {
		t.Errorf("plain = %q", plain)
	}
}

func TestProviderChangeResetsHealthAndDeleteClearsProjectDefault(t *testing.T) {
	svc, d := newTestService(t)
	ctx := context.Background()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"m-1"}]}`)
	}))
	defer srv.Close()

	prov, err := svc.CreateProvider(ctx, ProviderInput{
		Kind: "openai_compatible", Name: "Mock", BaseURL: srv.URL, APIKey: "sk-1",
	})
	if err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	if res, err := svc.TestProvider(ctx, prov.ID); err != nil || !res.OK {
		t.Fatalf("TestProvider: %+v, %v", res, err)
	}
	var healthRaw string
	var lastTested sql.NullString
	_ = d.QueryRowContext(ctx, `SELECT health_json, last_tested_at FROM ai_providers WHERE id = ?`, prov.ID).Scan(&healthRaw, &lastTested)
	if !strings.Contains(healthRaw, `"ok":true`) || !lastTested.Valid {
		t.Fatalf("health awal = %s, last=%v", healthRaw, lastTested)
	}

	// Rename saja tidak mereset hasil test.
	renamed, err := svc.UpdateProvider(ctx, prov.ID, ProviderInput{
		Kind: "openai_compatible", Name: "Mock Baru", BaseURL: srv.URL,
	})
	if err != nil || !renamed.Health.OK || renamed.LastTestedAt == "" {
		t.Fatalf("rename tidak boleh mereset health: %+v, %v", renamed, err)
	}

	// Ganti base URL mereset health & last_tested_at.
	updated, err := svc.UpdateProvider(ctx, prov.ID, ProviderInput{
		Kind: "openai_compatible", Name: "Mock Baru", BaseURL: srv.URL + "/v2",
	})
	if err != nil {
		t.Fatalf("UpdateProvider base URL: %v", err)
	}
	if updated.Health.OK || updated.LastTestedAt != "" {
		t.Errorf("health harus reset setelah base URL berubah: %+v", updated)
	}
	_ = d.QueryRowContext(ctx, `SELECT health_json, last_tested_at FROM ai_providers WHERE id = ?`, prov.ID).Scan(&healthRaw, &lastTested)
	if healthRaw != "{}" || lastTested.Valid {
		t.Errorf("DB health setelah update = %s, last=%v; want {}, NULL", healthRaw, lastTested)
	}

	// Test ulang lalu ClearKey juga mereset health.
	// Ganti kembali base URL ke server mock yang valid.
	if _, err := svc.UpdateProvider(ctx, prov.ID, ProviderInput{
		Kind: "openai_compatible", Name: "Mock Baru", BaseURL: srv.URL,
	}); err != nil {
		t.Fatalf("UpdateProvider restore URL: %v", err)
	}
	if res, err := svc.TestProvider(ctx, prov.ID); err != nil || !res.OK {
		t.Fatalf("TestProvider ulang: %+v, %v", res, err)
	}
	cleared, err := svc.ClearProviderKey(ctx, prov.ID)
	if err != nil {
		t.Fatalf("ClearProviderKey: %v", err)
	}
	if cleared.Health.OK || cleared.LastTestedAt != "" {
		t.Errorf("health harus reset setelah ClearKey: %+v", cleared)
	}

	// Default model proyek yang menunjuk model provider ikut dibersihkan saat provider dihapus.
	m, err := svc.CreateModel(ctx, ModelInput{ProviderID: prov.ID, ModelID: "m-1"})
	if err != nil {
		t.Fatalf("CreateModel: %v", err)
	}
	now := db.NowUTC()
	if _, err := d.ExecContext(ctx,
		`INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES (?, ?, '', 'active', ?, ?)`,
		"proj-del", "Proyek Del", now, now); err != nil {
		t.Fatalf("insert project: %v", err)
	}
	if err := svc.SetProjectDefaultModel(ctx, "proj-del", m.ID); err != nil {
		t.Fatalf("SetProjectDefaultModel: %v", err)
	}
	if err := svc.DeleteProvider(ctx, prov.ID); err != nil {
		t.Fatalf("DeleteProvider: %v", err)
	}
	var n int
	if err := d.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM project_settings WHERE project_id = ? AND key = ?`, "proj-del", SettingDefaultModelID).Scan(&n); err != nil {
		t.Fatalf("query project_settings: %v", err)
	}
	if n != 0 {
		t.Errorf("project_settings default model tersisa setelah DeleteProvider: %d", n)
	}
	if def, err := svc.GetProjectDefaultModel(ctx, "proj-del"); err != nil || def != nil {
		t.Errorf("default model setelah provider dihapus = %+v, %v; want nil", def, err)
	}
}

func TestOpenCodeProviderServiceModelsAndTest(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	const key = "oc-service-key-123"
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":{"message":"Invalid credential"}}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"object":"list","data":[
			{"id":"kimi-k3","name":"Kimi K3","type":"chat","recommended_api":"chat-completions","api":{"chat-completions":{"base_url":%q}}},
			{"id":"text-embedding-3-small","type":"embedding","recommended_api":"embeddings","api":{"embeddings":{"base_url":%q}}}
		]}`, srv.URL+"/openai/v1", srv.URL+"/openai/v1")
	}))
	defer srv.Close()

	created, err := svc.CreateProvider(ctx, ProviderInput{
		Kind: "opencode", Name: "OpenCode Console", BaseURL: srv.URL, APIKey: key,
	})
	if err != nil {
		t.Fatalf("CreateProvider opencode: %v", err)
	}
	if created.Kind != "opencode" || !created.HasKey || created.BaseURL != srv.URL {
		t.Fatalf("created = %+v", created)
	}
	res, err := svc.TestProvider(ctx, created.ID)
	if err != nil {
		t.Fatalf("TestProvider: %v", err)
	}
	if !res.OK {
		t.Fatalf("TestProvider hasil = %+v, want OK", res)
	}
	models, err := svc.ListProviderModels(ctx, created.ID)
	if err != nil {
		t.Fatalf("ListProviderModels: %v", err)
	}
	if len(models) != 1 || models[0].ID != "kimi-k3" || models[0].Name != "Kimi K3" {
		t.Fatalf("models = %+v", models)
	}
	// Kind opencode tanpa key tetap boleh dibuat (key dapat diisi belakangan),
	// tetapi TestProvider menolak dengan pesan jelas.
	noKey, err := svc.CreateProvider(ctx, ProviderInput{Kind: "opencode", Name: "OpenCode Tanpa Key", BaseURL: srv.URL})
	if err != nil {
		t.Fatalf("CreateProvider tanpa key: %v", err)
	}
	res, err = svc.TestProvider(ctx, noKey.ID)
	if err != nil {
		t.Fatalf("TestProvider tanpa key: %v", err)
	}
	if res.OK || res.Code != apperr.CodeAIConfig {
		t.Fatalf("TestProvider tanpa key = %+v, want OK=false MF-AI-CONFIG", res)
	}
}
