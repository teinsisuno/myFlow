package validator

import (
	"context"
	"strings"

	"myflow/internal/ai/providers"
	"myflow/internal/ai/schemas"
	"myflow/internal/apperr"
)

const (
	defaultMaxRetries = 2
	hardMaxRetries    = 2
	defaultLanguage   = "id"
)

// Options mengatur GenerateStructured.
type Options struct {
	SupportsJSONSchema bool
	MaxTokens          int
	Temperature        *float64
	Language           string
	// MaxRetries: 0 = default 2; negatif = tanpa retry; dibatasi maksimal 2.
	MaxRetries int
	Extra      ExtraChecks
	// SessionID diteruskan ke ChatRequest.SessionID (identitas percakapan
	// stabil untuk provider yang mendukungnya, mis. OpenCode).
	SessionID string
}

// GenerateResult adalah hasil upaya terstruktur. OK=false berarti tidak ada
// Data yang boleh dipakai; Errors memuat semua kegagalan validasi.
type GenerateResult struct {
	OK       bool            `json:"ok"`
	Data     any             `json:"data,omitempty"`
	Raw      string          `json:"raw"`
	Attempts int             `json:"attempts"`
	Errors   []string        `json:"errors"`
	Usage    providers.Usage `json:"usage"`
}

// GenerateStructured meminta output JSON terstruktur dari provider, memvalidasi
// terhadap schemaName + aturan referensial, dan bila gagal mengirim pesan
// perbaikan ke AI untuk retry maksimal 2×. Fungsi ini murni (tidak pernah
// mempersist apa pun) dan tidak pernah mengembalikan data invalid sebagai OK.
func GenerateStructured(
	ctx context.Context,
	provider providers.Provider,
	model string,
	prompt string,
	schemaName string,
	opts Options,
) (*GenerateResult, error) {
	if provider == nil {
		return nil, apperr.New(apperr.CodeAIConfig, "Provider AI belum dikonfigurasi.")
	}
	name := normalizeSchemaName(schemaName)
	schemaRaw, err := schemas.Get(name)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(model) == "" {
		return nil, apperr.New(apperr.CodeAIConfig, "Model AI wajib dipilih.")
	}
	maxRetries := opts.MaxRetries
	if maxRetries == 0 {
		maxRetries = defaultMaxRetries
	}
	if maxRetries < 0 {
		maxRetries = 0
	}
	if maxRetries > hardMaxRetries {
		maxRetries = hardMaxRetries
	}
	language := strings.TrimSpace(opts.Language)
	if language == "" {
		language = defaultLanguage
	}

	system := "Anda adalah asisten AI MyFlow. Balas HANYA dengan satu objek JSON valid " +
		"yang sesuai JSON Schema berikut, tanpa teks lain dan tanpa blok kode markdown:\n" +
		string(schemaRaw) + "\nJelaskan konten dalam bahasa " + language + "."
	messages := []providers.Message{{Role: "user", Content: prompt}}

	req := providers.ChatRequest{
		Model:       model,
		System:      system,
		Messages:    messages,
		MaxTokens:   opts.MaxTokens,
		Temperature: opts.Temperature,
		JSONSchema: &providers.JSONSchemaSpec{
			Name:   name,
			Schema: schemaRaw,
			Strict: true,
		},
		SupportsJSONSchema: opts.SupportsJSONSchema,
		SessionID:          opts.SessionID,
	}

	result := &GenerateResult{Errors: []string{}}
	maxAttempts := maxRetries + 1
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		res, err := provider.ChatStream(ctx, req, func(providers.Chunk) error { return nil })
		if err != nil {
			return nil, apperr.From(err)
		}
		result.Attempts = attempt
		result.Raw = res.Text
		result.Usage = res.Usage

		candidate := extractJSONText(res.Text)
		validation, err := Validate(ctx, name, candidate, opts.Extra)
		if err != nil {
			return nil, err
		}
		if validation.Valid {
			result.OK = true
			result.Data = validation.Data
			return result, nil
		}

		result.Errors = append(result.Errors, validation.Errors...)
		if attempt == maxAttempts {
			break
		}
		// Sertakan output invalid & pesan validator pada percobaan berikutnya.
		messages = append(messages,
			providers.Message{Role: "assistant", Content: res.Text},
			providers.Message{
				Role: "user",
				Content: "Output JSON sebelumnya tidak valid: " +
					strings.Join(validation.Errors, "; ") +
					". Perbaiki kesalahan tersebut dan kirim ulang HANYA JSON valid sesuai schema.",
			},
		)
		req.Messages = messages
	}
	result.OK = false
	result.Data = nil
	return result, nil
}

// extractJSONText membersihkan pembungkus blok kode markdown yang umum dari
// model; tetap membiarkan validator menilai isi JSON-nya.
func extractJSONText(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx >= 0 {
			s = s[idx+1:]
		} else {
			s = strings.TrimPrefix(s, "```")
		}
		s = strings.TrimSpace(s)
		s = strings.TrimSuffix(s, "```")
		s = strings.TrimSpace(s)
	}
	if len(s) > 0 && s[0] != '{' && s[0] != '[' {
		start := strings.IndexAny(s, "{[")
		end := strings.LastIndexAny(s, "}]")
		if start >= 0 && end > start {
			s = s[start : end+1]
		}
	}
	return s
}
