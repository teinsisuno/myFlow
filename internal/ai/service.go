// Package ai mengelola konfigurasi provider & model AI (ai_providers, ai_models)
// serta pengujian koneksi. API key dienkripsi DPAPI lewat internal/secure dan
// tidak pernah dikembalikan ke renderer, log, maupun audit — PRD §5.4, §13.3,
// AC-008.
package ai

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"myflow/internal/ai/providers"
	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/secure"
)

// Setting & default yang mengikuti PRD §5.2/§5.4.
const (
	SettingDefaultModelID   = "ai.default_model_id"
	DefaultContextBudget    = 16000
	DefaultMaxOutputTokens  = 4096
	maxNameLen              = 120
	maxBaseURLLen           = 500
	maxAPIKeyLen            = 4096
	maxModelIDLen           = 200
	maxDisplayNameLen       = 200
	maxExtraJSONLen         = 20000
	maxCostJSONLen          = 20000
	maxContextBudget        = 2_000_000
	maxModelOutputTokens    = 1_000_000
	defaultTestHealthOKMsg  = "Koneksi berhasil."
	defaultTestHealthFail   = "Koneksi gagal."
	actionProviderCreate    = "ai.provider.create"
	actionProviderUpdate    = "ai.provider.update"
	actionProviderDelete    = "ai.provider.delete"
	actionProviderClearKey  = "ai.provider.clear_key"
	actionProviderTest      = "ai.provider.test"
	actionModelCreate       = "ai.model.create"
	actionModelUpdate       = "ai.model.update"
	actionModelDelete       = "ai.model.delete"
	actionProjectDefaultSet = "ai.project_default_model.set"
)

// Service mengelola konfigurasi provider AI dan model.
type Service struct {
	db        *db.DB
	logger    *slog.Logger
	protect   func([]byte) ([]byte, error)
	unprotect func([]byte) ([]byte, error)
}

// New membuat Service konfigurasi AI dengan DPAPI sebagai lapisan rahasia.
func New(database *db.DB, logger *slog.Logger) *Service {
	return &Service{
		db:        database,
		logger:    logger,
		protect:   secure.Protect,
		unprotect: secure.Unprotect,
	}
}

// Health adalah status hasil terakhir pengujian koneksi provider.
type Health struct {
	OK        bool   `json:"ok"`
	Message   string `json:"message"`
	LatencyMs int64  `json:"latencyMs"`
	TestedAt  string `json:"testedAt"`
}

// Provider adalah representasi aman ai_providers untuk renderer (tanpa API key).
type Provider struct {
	ID           string         `json:"id"`
	Kind         string         `json:"kind"`
	Name         string         `json:"name"`
	BaseURL      string         `json:"baseUrl"`
	HasKey       bool           `json:"hasKey"`
	Extra        map[string]any `json:"extra"`
	Health       Health         `json:"health"`
	LastTestedAt string         `json:"lastTestedAt"`
	CreatedAt    string         `json:"createdAt"`
	UpdatedAt    string         `json:"updatedAt"`
}

// ProviderInput adalah input tambah/ubah provider. APIKey hanya satu arah:
// dikirim renderer ke backend, dienkripsi, lalu tidak pernah dikembalikan.
type ProviderInput struct {
	Kind     string         `json:"kind"`
	Name     string         `json:"name"`
	BaseURL  string         `json:"baseUrl"`
	APIKey   string         `json:"apiKey"`
	ClearKey bool           `json:"clearKey"`
	Extra    map[string]any `json:"extra"`
}

// TestResult adalah hasil jujur TestProvider (ok, latency, pesan/kode error).
type TestResult struct {
	OK        bool   `json:"ok"`
	Code      string `json:"code"`
	LatencyMs int64  `json:"latencyMs"`
	Message   string `json:"message"`
	TestedAt  string `json:"testedAt"`
}

// Model adalah representasi ai_models.
type Model struct {
	ID                 string         `json:"id"`
	ProviderID         string         `json:"providerId"`
	ModelID            string         `json:"modelId"`
	DisplayName        string         `json:"displayName"`
	ContextBudget      int            `json:"contextBudget"`
	MaxOutputTokens    int            `json:"maxOutputTokens"`
	SupportsJSONSchema bool           `json:"supportsJsonSchema"`
	Cost               map[string]any `json:"cost"`
	CreatedAt          string         `json:"createdAt"`
	UpdatedAt          string         `json:"updatedAt"`
}

// ProviderModel adalah satu model yang dilaporkan provider saat pengujian daftar model.
type ProviderModel struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

// ProjectDefaultModel adalah hasil GetProjectDefaultModel untuk binding
// (Set=false berarti proyek belum memilih model default).
type ProjectDefaultModel struct {
	Set   bool  `json:"set"`
	Model Model `json:"model"`
}

// ModelInput adalah input tambah/ubah model.
type ModelInput struct {
	ProviderID         string         `json:"providerId"`
	ModelID            string         `json:"modelId"`
	DisplayName        string         `json:"displayName"`
	ContextBudget      int            `json:"contextBudget"`
	MaxOutputTokens    int            `json:"maxOutputTokens"`
	SupportsJSONSchema bool           `json:"supportsJsonSchema"`
	Cost               map[string]any `json:"cost"`
}

func errNotFound(entity string) *apperr.Error {
	return apperr.New(apperr.CodeDBNotFound, entity+" tidak ditemukan.")
}

func errInvalid(field, message string) *apperr.Error {
	return apperr.New(apperr.CodeValInvalid, message).WithDetail("field", field)
}

func requireText(value, field string, maxLen int) (string, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return "", errInvalid(field, "Isian wajib diisi.")
	}
	if utf8.RuneCountInString(v) > maxLen {
		return "", errInvalid(field, "Isian terlalu panjang.")
	}
	return v, nil
}

func optionalText(value, field string, maxLen int) (string, error) {
	v := strings.TrimSpace(value)
	if utf8.RuneCountInString(v) > maxLen {
		return "", errInvalid(field, "Isian terlalu panjang.")
	}
	return v, nil
}

func normalizeJSONObject(value map[string]any, field string, maxLen int) (string, error) {
	if value == nil {
		return "{}", nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "", errInvalid(field, "Data JSON tidak dapat di-encode.")
	}
	if len(raw) > maxLen {
		return "", errInvalid(field, "Data JSON terlalu besar.")
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return "", errInvalid(field, "Data harus berupa objek JSON.")
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return "", errInvalid(field, "Data JSON tidak dapat di-encode.")
	}
	return string(out), nil
}

func parseJSONObject(raw string) map[string]any {
	out := map[string]any{}
	if strings.TrimSpace(raw) == "" {
		return out
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
}

func scanProvider(scanner interface{ Scan(...any) error }) (Provider, error) {
	var p Provider
	var hasKey int
	var extraRaw, healthRaw, lastTested string
	if err := scanner.Scan(
		&p.ID, &p.Kind, &p.Name, &p.BaseURL, &hasKey, &extraRaw, &healthRaw, &lastTested,
		&p.CreatedAt, &p.UpdatedAt,
	); err != nil {
		return Provider{}, err
	}
	p.HasKey = hasKey == 1
	p.Extra = parseJSONObject(extraRaw)
	p.Health = Health{}
	if strings.TrimSpace(healthRaw) != "" {
		_ = json.Unmarshal([]byte(healthRaw), &p.Health)
	}
	p.LastTestedAt = lastTested
	return p, nil
}

const providerSelect = `
	SELECT id, kind, name, base_url, has_key, extra_json, health_json,
	       COALESCE(last_tested_at, ''), created_at, updated_at
	FROM ai_providers`

func (s *Service) getProvider(ctx context.Context, id string) (Provider, error) {
	row := s.db.QueryRowContext(ctx, providerSelect+` WHERE id = ?`, id)
	p, err := scanProvider(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Provider{}, errNotFound("Provider AI")
	}
	if err != nil {
		return Provider{}, db.MapError(err)
	}
	return p, nil
}

// ListProviders mengembalikan seluruh provider tanpa API key.
func (s *Service) ListProviders(ctx context.Context) ([]Provider, error) {
	rows, err := s.db.QueryContext(ctx, providerSelect+` ORDER BY created_at ASC, name ASC`)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]Provider, 0)
	for rows.Next() {
		p, err := scanProvider(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, p)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

func (s *Service) validateProviderInput(input ProviderInput) (ProviderInput, error) {
	kind := strings.TrimSpace(strings.ToLower(input.Kind))
	name, err := requireText(input.Name, "name", maxNameLen)
	if err != nil {
		return ProviderInput{}, err
	}
	baseURL, err := optionalText(input.BaseURL, "baseUrl", maxBaseURLLen)
	if err != nil {
		return ProviderInput{}, err
	}
	if _, err := providers.New(providers.Config{Kind: kind, BaseURL: baseURL}); err != nil {
		return ProviderInput{}, err
	}
	extra, err := normalizeJSONObject(input.Extra, "extra", maxExtraJSONLen)
	if err != nil {
		return ProviderInput{}, err
	}
	apiKey := strings.TrimSpace(input.APIKey)
	if utf8.RuneCountInString(apiKey) > maxAPIKeyLen {
		return ProviderInput{}, errInvalid("apiKey", "API key terlalu panjang.")
	}
	return ProviderInput{
		Kind:     kind,
		Name:     name,
		BaseURL:  baseURL,
		APIKey:   apiKey,
		ClearKey: input.ClearKey,
		Extra:    parseJSONObject(extra),
	}, nil
}

func (s *Service) ensureProviderNameUnique(ctx context.Context, kind, name, excludeID string) error {
	var id string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM ai_providers WHERE kind = ? AND name = ?`, kind, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return db.MapError(err)
	}
	if id == excludeID {
		return nil
	}
	return errInvalid("name", "Provider dengan jenis dan nama yang sama sudah ada.")
}

func (s *Service) encryptKey(key string) ([]byte, error) {
	if key == "" {
		return nil, nil
	}
	enc, err := s.protect([]byte(key))
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAIConfig, "API key tidak dapat dienkripsi.", err)
	}
	if len(enc) == 0 {
		return nil, apperr.New(apperr.CodeAIConfig, "API key tidak dapat dienkripsi.")
	}
	return enc, nil
}

// CreateProvider menyimpan provider baru; API key dienkripsi DPAPI.
func (s *Service) CreateProvider(ctx context.Context, input ProviderInput) (Provider, error) {
	clean, err := s.validateProviderInput(input)
	if err != nil {
		return Provider{}, err
	}
	if err := s.ensureProviderNameUnique(ctx, clean.Kind, clean.Name, ""); err != nil {
		return Provider{}, err
	}
	var enc []byte
	if clean.APIKey != "" {
		if enc, err = s.encryptKey(clean.APIKey); err != nil {
			return Provider{}, err
		}
	}
	extraRaw, _ := json.Marshal(clean.Extra)
	now := db.NowUTC()
	id := db.NewID()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Provider{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()

	var keyParam any
	hasKey := 0
	if enc != nil {
		keyParam = enc
		hasKey = 1
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ai_providers(id, kind, name, base_url, api_key_enc, has_key, extra_json, health_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '{}', ?, ?)`,
		id, clean.Kind, clean.Name, clean.BaseURL, keyParam, hasKey, string(extraRaw), now, now,
	); err != nil {
		return Provider{}, db.MapError(err)
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		Action: actionProviderCreate, EntityType: "ai_provider", EntityID: id,
		Details: map[string]any{"kind": clean.Kind, "name": clean.Name, "hasKey": hasKey == 1},
	}); err != nil {
		return Provider{}, err
	}
	if err := tx.Commit(); err != nil {
		return Provider{}, db.MapError(err)
	}
	return s.getProvider(ctx, id)
}

// UpdateProvider mengubah provider. APIKey kosong mempertahankan key lama;
// ClearKey menghapus key tersimpan; APIKey baru mengganti blob terenkripsi.
func (s *Service) UpdateProvider(ctx context.Context, id string, input ProviderInput) (Provider, error) {
	existing, err := s.getProvider(ctx, id)
	if err != nil {
		return Provider{}, err
	}
	if strings.TrimSpace(input.APIKey) != "" && input.ClearKey {
		return Provider{}, errInvalid("apiKey", "Isi API key baru atau kosongkan key tersimpan, tidak keduanya.")
	}
	clean, err := s.validateProviderInput(input)
	if err != nil {
		return Provider{}, err
	}
	if err := s.ensureProviderNameUnique(ctx, clean.Kind, clean.Name, id); err != nil {
		return Provider{}, err
	}
	extraRaw, _ := json.Marshal(clean.Extra)
	now := db.NowUTC()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Provider{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()

	hasKeyChange := -1
	var enc []byte
	if clean.APIKey != "" {
		if enc, err = s.encryptKey(clean.APIKey); err != nil {
			return Provider{}, err
		}
		hasKeyChange = 1
	} else if clean.ClearKey {
		hasKeyChange = 0
	}

	switch hasKeyChange {
	case 1:
		_, err = tx.ExecContext(ctx, `
			UPDATE ai_providers SET kind = ?, name = ?, base_url = ?, extra_json = ?,
			       api_key_enc = ?, has_key = 1, updated_at = ? WHERE id = ?`,
			clean.Kind, clean.Name, clean.BaseURL, string(extraRaw), enc, now, id)
	case 0:
		_, err = tx.ExecContext(ctx, `
			UPDATE ai_providers SET kind = ?, name = ?, base_url = ?, extra_json = ?,
			       api_key_enc = NULL, has_key = 0, updated_at = ? WHERE id = ?`,
			clean.Kind, clean.Name, clean.BaseURL, string(extraRaw), now, id)
	default:
		_, err = tx.ExecContext(ctx, `
			UPDATE ai_providers SET kind = ?, name = ?, base_url = ?, extra_json = ?, updated_at = ? WHERE id = ?`,
			clean.Kind, clean.Name, clean.BaseURL, string(extraRaw), now, id)
	}
	if err != nil {
		return Provider{}, db.MapError(err)
	}
	resetHealth := clean.Kind != existing.Kind || clean.BaseURL != existing.BaseURL || hasKeyChange != -1
	if resetHealth {
		// Konfigurasi koneksi/kredensial berubah: hasil test lama tidak berlaku.
		if _, err := tx.ExecContext(ctx,
			`UPDATE ai_providers SET health_json = '{}', last_tested_at = NULL WHERE id = ?`, id); err != nil {
			return Provider{}, db.MapError(err)
		}
	}
	details := map[string]any{
		"kind": clean.Kind, "name": clean.Name,
		"keyChanged": hasKeyChange != -1, "healthReset": resetHealth,
	}
	if hasKeyChange == 0 {
		details["keyCleared"] = true
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		Action: actionProviderUpdate, EntityType: "ai_provider", EntityID: id, Details: details,
	}); err != nil {
		return Provider{}, err
	}
	if err := tx.Commit(); err != nil {
		return Provider{}, db.MapError(err)
	}
	return s.getProvider(ctx, id)
}

// DeleteProvider menghapus provider (model ikut terhapus via cascade) dan
// membersihkan referensi model default proyek yang menunjuk model provider ini.
func (s *Service) DeleteProvider(ctx context.Context, id string) error {
	existing, err := s.getProvider(ctx, id)
	if err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM ai_models WHERE provider_id = ?`, id)
	if err != nil {
		return db.MapError(err)
	}
	var modelIDs []string
	for rows.Next() {
		var mid string
		if err := rows.Scan(&mid); err != nil {
			rows.Close()
			return db.MapError(err)
		}
		modelIDs = append(modelIDs, mid)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return db.MapError(err)
	}
	rows.Close()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM ai_providers WHERE id = ?`, id); err != nil {
		return db.MapError(err)
	}
	for _, mid := range modelIDs {
		encoded, _ := json.Marshal(mid)
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM project_settings WHERE key = ? AND value_json = ?`,
			SettingDefaultModelID, string(encoded)); err != nil {
			return db.MapError(err)
		}
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		Action: actionProviderDelete, EntityType: "ai_provider", EntityID: id,
		Details: map[string]any{"kind": existing.Kind, "name": existing.Name},
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return db.MapError(err)
	}
	return nil
}

// ClearProviderKey menghapus API key tersimpan secara eksplisit.
func (s *Service) ClearProviderKey(ctx context.Context, id string) (Provider, error) {
	existing, err := s.getProvider(ctx, id)
	if err != nil {
		return Provider{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Provider{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		UPDATE ai_providers SET api_key_enc = NULL, has_key = 0, health_json = '{}',
		       last_tested_at = NULL, updated_at = ? WHERE id = ?`,
		db.NowUTC(), id); err != nil {
		return Provider{}, db.MapError(err)
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		Action: actionProviderClearKey, EntityType: "ai_provider", EntityID: id,
		Details: map[string]any{"kind": existing.Kind, "name": existing.Name},
	}); err != nil {
		return Provider{}, err
	}
	if err := tx.Commit(); err != nil {
		return Provider{}, db.MapError(err)
	}
	return s.getProvider(ctx, id)
}

func (s *Service) loadProviderForCall(ctx context.Context, id string) (Provider, []byte, error) {
	var p Provider
	var hasKey int
	var extraRaw, healthRaw, lastTested string
	var enc []byte
	err := s.db.QueryRowContext(ctx, `
		SELECT id, kind, name, base_url, has_key, api_key_enc, extra_json, health_json,
		       COALESCE(last_tested_at, ''), created_at, updated_at
		FROM ai_providers WHERE id = ?`, id).Scan(
		&p.ID, &p.Kind, &p.Name, &p.BaseURL, &hasKey, &enc, &extraRaw, &healthRaw, &lastTested,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Provider{}, nil, errNotFound("Provider AI")
	}
	if err != nil {
		return Provider{}, nil, db.MapError(err)
	}
	p.HasKey = hasKey == 1
	p.Extra = parseJSONObject(extraRaw)
	p.LastTestedAt = lastTested
	if strings.TrimSpace(healthRaw) != "" {
		_ = json.Unmarshal([]byte(healthRaw), &p.Health)
	}
	return p, enc, nil
}

func (s *Service) buildProvider(p Provider, enc []byte) (providers.Provider, error) {
	var apiKey string
	if len(enc) > 0 {
		plain, err := s.unprotect(enc)
		if err != nil {
			return nil, apperr.Wrap(apperr.CodeAIConfig, "API key provider tidak dapat didekripsi.", err)
		}
		apiKey = string(plain)
	}
	return providers.New(providers.Config{
		ID:      p.ID,
		Kind:    p.Kind,
		BaseURL: p.BaseURL,
		APIKey:  apiKey,
	})
}

// TestProvider menguji koneksi provider secara nyata, menyimpan health &
// last_tested_at, dan mengembalikan hasil jujur (kegagalan koneksi bukan error
// Go, melainkan hasil OK=false beserta kode & pesan).
func (s *Service) TestProvider(ctx context.Context, providerID string) (TestResult, error) {
	p, enc, err := s.loadProviderForCall(ctx, providerID)
	if err != nil {
		return TestResult{}, err
	}
	provider, err := s.buildProvider(p, enc)
	if err != nil {
		return TestResult{}, err
	}

	start := time.Now()
	testErr := provider.TestConnection(ctx)
	latency := time.Since(start).Milliseconds()
	if latency < 0 {
		latency = 0
	}
	now := db.NowUTC()

	result := TestResult{OK: true, LatencyMs: latency, Message: defaultTestHealthOKMsg, TestedAt: now}
	if testErr != nil {
		ae := apperr.From(testErr)
		result.OK = false
		result.Code = ae.Code
		result.Message = ae.Message
		if strings.TrimSpace(result.Message) == "" {
			result.Message = defaultTestHealthFail
		}
	}
	health := Health{OK: result.OK, Message: result.Message, LatencyMs: latency, TestedAt: now}
	healthRaw, _ := json.Marshal(health)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TestResult{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		UPDATE ai_providers SET health_json = ?, last_tested_at = ?, updated_at = ? WHERE id = ?`,
		string(healthRaw), now, now, providerID); err != nil {
		return TestResult{}, db.MapError(err)
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		Action: actionProviderTest, EntityType: "ai_provider", EntityID: providerID,
		Details: map[string]any{"ok": result.OK, "latencyMs": latency, "code": result.Code},
	}); err != nil {
		return TestResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return TestResult{}, db.MapError(err)
	}
	return result, nil
}

// ListProviderModels mengambil daftar model dari provider yang mendukung
// ModelLister (openai_compat & ollama). Provider tanpa dukungan → error jujur
// MF-AI-UNSUPPORTED.
func (s *Service) ListProviderModels(ctx context.Context, providerID string) ([]ProviderModel, error) {
	p, enc, err := s.loadProviderForCall(ctx, providerID)
	if err != nil {
		return nil, err
	}
	provider, err := s.buildProvider(p, enc)
	if err != nil {
		return nil, err
	}
	lister, ok := provider.(providers.ModelLister)
	if !ok {
		return nil, apperr.New(apperr.CodeAIUnsupported, "Provider ini tidak menyediakan daftar model.")
	}
	models, err := lister.ListModels(ctx)
	if err != nil {
		return nil, apperr.From(err)
	}
	out := make([]ProviderModel, 0, len(models))
	for _, m := range models {
		out = append(out, ProviderModel{ID: m.ID, Name: m.Name})
	}
	return out, nil
}

// --- Models ---

const modelSelect = `
	SELECT id, provider_id, model_id, display_name, context_budget, max_output_tokens,
	       supports_json_schema, cost_json, created_at, updated_at
	FROM ai_models`

func scanModel(scanner interface{ Scan(...any) error }) (Model, error) {
	var m Model
	var supports int
	var costRaw string
	if err := scanner.Scan(
		&m.ID, &m.ProviderID, &m.ModelID, &m.DisplayName, &m.ContextBudget, &m.MaxOutputTokens,
		&supports, &costRaw, &m.CreatedAt, &m.UpdatedAt,
	); err != nil {
		return Model{}, err
	}
	m.SupportsJSONSchema = supports == 1
	m.Cost = parseJSONObject(costRaw)
	return m, nil
}

func (s *Service) getModel(ctx context.Context, id string) (Model, error) {
	m, err := scanModel(s.db.QueryRowContext(ctx, modelSelect+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Model{}, errNotFound("Model AI")
	}
	if err != nil {
		return Model{}, db.MapError(err)
	}
	return m, nil
}

func (s *Service) providerExists(ctx context.Context, id string) error {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM ai_providers WHERE id = ?`, id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound("Provider AI")
	}
	return db.MapError(err)
}

func (s *Service) ensureModelUnique(ctx context.Context, providerID, modelID, excludeID string) error {
	var id string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM ai_models WHERE provider_id = ? AND model_id = ?`, providerID, modelID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return db.MapError(err)
	}
	if id == excludeID {
		return nil
	}
	return errInvalid("modelId", "Model dengan ID yang sama sudah ada pada provider ini.")
}

func normalizeModelInput(input ModelInput) (ModelInput, error) {
	providerID, err := requireText(input.ProviderID, "providerId", 128)
	if err != nil {
		return ModelInput{}, err
	}
	modelID, err := requireText(input.ModelID, "modelId", maxModelIDLen)
	if err != nil {
		return ModelInput{}, err
	}
	displayName, err := optionalText(input.DisplayName, "displayName", maxDisplayNameLen)
	if err != nil {
		return ModelInput{}, err
	}
	if displayName == "" {
		displayName = modelID
	}
	contextBudget := input.ContextBudget
	if contextBudget == 0 {
		contextBudget = DefaultContextBudget
	}
	if contextBudget < 0 || contextBudget > maxContextBudget {
		return ModelInput{}, errInvalid("contextBudget", "Context budget harus di antara 1 dan 2.000.000.")
	}
	maxOutput := input.MaxOutputTokens
	if maxOutput == 0 {
		maxOutput = DefaultMaxOutputTokens
	}
	if maxOutput < 0 || maxOutput > maxModelOutputTokens {
		return ModelInput{}, errInvalid("maxOutputTokens", "Max output tokens harus di antara 1 dan 1.000.000.")
	}
	cost, err := normalizeJSONObject(input.Cost, "cost", maxCostJSONLen)
	if err != nil {
		return ModelInput{}, err
	}
	return ModelInput{
		ProviderID:         providerID,
		ModelID:            modelID,
		DisplayName:        displayName,
		ContextBudget:      contextBudget,
		MaxOutputTokens:    maxOutput,
		SupportsJSONSchema: input.SupportsJSONSchema,
		Cost:               parseJSONObject(cost),
	}, nil
}

// ListModels mengembalikan model; providerID kosong berarti seluruh provider.
func (s *Service) ListModels(ctx context.Context, providerID string) ([]Model, error) {
	providerID = strings.TrimSpace(providerID)
	var (
		rows *sql.Rows
		err  error
	)
	if providerID == "" {
		rows, err = s.db.QueryContext(ctx, modelSelect+` ORDER BY created_at ASC, model_id ASC`)
	} else {
		rows, err = s.db.QueryContext(ctx, modelSelect+` WHERE provider_id = ? ORDER BY created_at ASC, model_id ASC`, providerID)
	}
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]Model, 0)
	for rows.Next() {
		m, err := scanModel(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, m)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// CreateModel menambah model untuk provider.
func (s *Service) CreateModel(ctx context.Context, input ModelInput) (Model, error) {
	clean, err := normalizeModelInput(input)
	if err != nil {
		return Model{}, err
	}
	if err := s.providerExists(ctx, clean.ProviderID); err != nil {
		return Model{}, err
	}
	if err := s.ensureModelUnique(ctx, clean.ProviderID, clean.ModelID, ""); err != nil {
		return Model{}, err
	}
	costRaw, _ := json.Marshal(clean.Cost)
	now := db.NowUTC()
	id := db.NewID()
	supports := 0
	if clean.SupportsJSONSchema {
		supports = 1
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Model{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ai_models(id, provider_id, model_id, display_name, context_budget, max_output_tokens,
		                      supports_json_schema, cost_json, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, clean.ProviderID, clean.ModelID, clean.DisplayName, clean.ContextBudget, clean.MaxOutputTokens,
		supports, string(costRaw), now, now,
	); err != nil {
		return Model{}, db.MapError(err)
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		Action: actionModelCreate, EntityType: "ai_model", EntityID: id,
		Details: map[string]any{
			"providerId": clean.ProviderID, "modelId": clean.ModelID,
			"contextBudget": clean.ContextBudget, "maxOutputTokens": clean.MaxOutputTokens,
			"supportsJsonSchema": clean.SupportsJSONSchema,
		},
	}); err != nil {
		return Model{}, err
	}
	if err := tx.Commit(); err != nil {
		return Model{}, db.MapError(err)
	}
	return s.getModel(ctx, id)
}

// UpdateModel mengubah model.
func (s *Service) UpdateModel(ctx context.Context, id string, input ModelInput) (Model, error) {
	existing, err := s.getModel(ctx, id)
	if err != nil {
		return Model{}, err
	}
	if strings.TrimSpace(input.ProviderID) == "" {
		input.ProviderID = existing.ProviderID
	}
	clean, err := normalizeModelInput(input)
	if err != nil {
		return Model{}, err
	}
	if err := s.providerExists(ctx, clean.ProviderID); err != nil {
		return Model{}, err
	}
	if err := s.ensureModelUnique(ctx, clean.ProviderID, clean.ModelID, id); err != nil {
		return Model{}, err
	}
	costRaw, _ := json.Marshal(clean.Cost)
	supports := 0
	if clean.SupportsJSONSchema {
		supports = 1
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Model{}, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
		UPDATE ai_models SET provider_id = ?, model_id = ?, display_name = ?, context_budget = ?,
		       max_output_tokens = ?, supports_json_schema = ?, cost_json = ?, updated_at = ?
		WHERE id = ?`,
		clean.ProviderID, clean.ModelID, clean.DisplayName, clean.ContextBudget, clean.MaxOutputTokens,
		supports, string(costRaw), db.NowUTC(), id,
	); err != nil {
		return Model{}, db.MapError(err)
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		Action: actionModelUpdate, EntityType: "ai_model", EntityID: id,
		Details: map[string]any{
			"providerId": clean.ProviderID, "modelId": clean.ModelID,
			"contextBudget": clean.ContextBudget, "maxOutputTokens": clean.MaxOutputTokens,
			"supportsJsonSchema": clean.SupportsJSONSchema,
		},
	}); err != nil {
		return Model{}, err
	}
	if err := tx.Commit(); err != nil {
		return Model{}, db.MapError(err)
	}
	return s.getModel(ctx, id)
}

// DeleteModel menghapus model dan membersihkan referensi default proyek.
func (s *Service) DeleteModel(ctx context.Context, id string) error {
	existing, err := s.getModel(ctx, id)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM ai_models WHERE id = ?`, id); err != nil {
		return db.MapError(err)
	}
	encoded, _ := json.Marshal(id)
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM project_settings WHERE key = ? AND value_json = ?`,
		SettingDefaultModelID, string(encoded)); err != nil {
		return db.MapError(err)
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		Action: actionModelDelete, EntityType: "ai_model", EntityID: id,
		Details: map[string]any{"providerId": existing.ProviderID, "modelId": existing.ModelID},
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return db.MapError(err)
	}
	return nil
}

// --- Default model per proyek (project_settings) ---

func (s *Service) ensureProject(ctx context.Context, projectID string) error {
	if strings.TrimSpace(projectID) == "" {
		return errNotFound("Proyek")
	}
	var one int
	err := s.db.QueryRowContext(ctx,
		`SELECT 1 FROM projects WHERE id = ? AND deleted_at IS NULL`, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return errNotFound("Proyek")
	}
	return db.MapError(err)
}

// GetProjectDefaultModel mengembalikan model default proyek (nil bila belum
// diatur atau referensinya sudah tidak ada).
func (s *Service) GetProjectDefaultModel(ctx context.Context, projectID string) (*Model, error) {
	if err := s.ensureProject(ctx, projectID); err != nil {
		return nil, err
	}
	var raw string
	err := s.db.QueryRowContext(ctx,
		`SELECT value_json FROM project_settings WHERE project_id = ? AND key = ?`,
		projectID, SettingDefaultModelID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, db.MapError(err)
	}
	var modelID string
	if err := json.Unmarshal([]byte(raw), &modelID); err != nil || strings.TrimSpace(modelID) == "" {
		return nil, nil
	}
	m, err := s.getModel(ctx, modelID)
	if err != nil {
		var ae *apperr.Error
		if errors.As(err, &ae) && ae.Code == apperr.CodeDBNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &m, nil
}

// SetProjectDefaultModel menetapkan model default proyek; modelID kosong
// menghapus pilihan default.
func (s *Service) SetProjectDefaultModel(ctx context.Context, projectID, modelID string) error {
	if err := s.ensureProject(ctx, projectID); err != nil {
		return err
	}
	modelID = strings.TrimSpace(modelID)
	if modelID != "" {
		if _, err := s.getModel(ctx, modelID); err != nil {
			return err
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	now := db.NowUTC()
	details := map[string]any{"modelId": modelID}
	if modelID == "" {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM project_settings WHERE project_id = ? AND key = ?`,
			projectID, SettingDefaultModelID); err != nil {
			return db.MapError(err)
		}
	} else {
		encoded, _ := json.Marshal(modelID)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO project_settings(id, project_id, key, value_json, updated_at)
			VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(project_id, key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
			db.NewID(), projectID, SettingDefaultModelID, string(encoded), now,
		); err != nil {
			return db.MapError(err)
		}
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		ProjectID: projectID, Action: actionProjectDefaultSet, EntityType: "project", EntityID: projectID, Details: details,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return db.MapError(err)
	}
	return nil
}

// RuntimeProvider membangun adapter provider dengan API key didekripsi hanya
// di memori (dipakai Task Engine/RunAssistantTask; key tidak pernah dikembalikan).
func (s *Service) RuntimeProvider(ctx context.Context, providerID string) (providers.Provider, error) {
	p, enc, err := s.loadProviderForCall(ctx, providerID)
	if err != nil {
		return nil, err
	}
	return s.buildProvider(p, enc)
}

// ModelConfig mengambil konfigurasi model berdasarkan ai_models.id.
func (s *Service) ModelConfig(ctx context.Context, modelID string) (Model, error) {
	return s.getModel(ctx, modelID)
}
