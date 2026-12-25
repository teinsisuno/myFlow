package native

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"myflow/internal/agent"
	"myflow/internal/ai"
	"myflow/internal/ai/providers"
	"myflow/internal/ai/validator"
	"myflow/internal/apperr"
)

// planStep adalah satu langkah pada rencana agent_plan.schema.json.
type planStep struct {
	ID             string         `json:"id"`
	Title          string         `json:"title"`
	Tool           string         `json:"tool"`
	Args           map[string]any `json:"args"`
	Rationale      string         `json:"rationale"`
	ExpectedResult string         `json:"expected_result"`
	Risk           string         `json:"risk"`
}

// planDoc adalah dokumen rencana yang dihasilkan planner LLM.
type planDoc struct {
	Goal  string     `json:"goal"`
	Steps []planStep `json:"steps"`
}

func (r *runner) maxIterations() int {
	n := r.req.MaxIterations
	if n <= 0 {
		n = 20
	}
	if n > 100 {
		n = 100
	}
	return n
}

func numericCost(cost map[string]any, keys ...string) (float64, bool) {
	if cost == nil {
		return 0, false
	}
	for _, key := range keys {
		v, ok := cost[key]
		if !ok {
			continue
		}
		switch n := v.(type) {
		case float64:
			return n, true
		case int:
			return float64(n), true
		case int64:
			return float64(n), true
		case json.Number:
			if f, err := n.Float64(); err == nil {
				return f, true
			}
		}
	}
	return 0, false
}

func costOfUsage(model ai.Model, usage providers.Usage) float64 {
	inRate, okIn := numericCost(model.Cost, "input_per_1m", "input")
	outRate, okOut := numericCost(model.Cost, "output_per_1m", "output")
	if !okIn && !okOut {
		return 0
	}
	cost := float64(usage.PromptTokens)/1e6*inRate + float64(usage.CompletionTokens)/1e6*outRate
	if cost < 0 {
		return 0
	}
	return cost
}

func (r *runner) resolveModel(ctx context.Context) (ai.Model, error) {
	if r.engine.ai == nil {
		return ai.Model{}, apperr.New(apperr.CodeAIConfig, "Layanan AI belum diinisialisasi.")
	}
	modelRowID := strings.TrimSpace(r.req.ModelID)
	providerID := strings.TrimSpace(r.req.ProviderID)
	if modelRowID != "" {
		model, err := r.engine.ai.ModelConfig(ctx, modelRowID)
		if err != nil {
			return ai.Model{}, err
		}
		if providerID != "" && providerID != model.ProviderID {
			return ai.Model{}, apperr.New(apperr.CodeAIConfig, "Provider tidak memiliki model yang dipilih.")
		}
		return model, nil
	}
	def, err := r.engine.ai.GetProjectDefaultModel(ctx, r.req.ProjectID)
	if err != nil {
		return ai.Model{}, err
	}
	if def == nil {
		return ai.Model{}, apperr.New(apperr.CodeAIConfig, "Model default proyek belum diatur. Pilih model default di Settings → AI Providers.")
	}
	if providerID != "" && providerID != def.ProviderID {
		return ai.Model{}, apperr.New(apperr.CodeAIConfig, "Provider tidak memiliki model default proyek.")
	}
	return *def, nil
}

func buildPlannerPrompt(req agent.TaskRequest, maxIter int) string {
	var b strings.Builder
	b.WriteString("Anda adalah Native Coding Agent MyFlow. Susun rencana langkah yang konkret untuk menyelesaikan instruksi pengguna di folder workspace proyek.\n\n")
	b.WriteString("Instruksi pengguna:\n" + req.Instruction + "\n\n")
	netStatus := "tidak (boleh menulis)"
	if req.WorkspaceIsNetwork {
		netStatus = "ya (hanya baca; jangan menulis/menghapus/menjalankan perintah)"
	}
	b.WriteString("Workspace: " + req.WorkspacePath + " — read-only network drive: " + netStatus + "\n")
	b.WriteString(fmt.Sprintf("Batas langkah: %d\n\n", maxIter))
	b.WriteString("Konteks proyek (JSON):\n" + req.ContextJSON + "\n\n")
	b.WriteString("Tool yang tersedia (isi field \"tool\" dan \"args\"):\n")
	b.WriteString("- fs.read      args {\"path\":\"<rel>\"} — baca file teks (maks 512 KB, bernomor baris).\n")
	b.WriteString("- fs.list      args {\"path\":\"<rel dir opsional>\"} — daftar file (tanpa .git/node_modules).\n")
	b.WriteString("- fs.search    args {\"query\":\"<teks>\",\"path\":\"<rel dir opsional>\"} — cari teks di file proyek.\n")
	b.WriteString("- fs.write     args {\"path\":\"<rel>\",\"content\":\"<isi file lengkap>\"} — buat/perbarui file (L2).\n")
	b.WriteString("- fs.delete    args {\"path\":\"<rel>\"} — hapus file (L4, butuh approval pengguna).\n")
	b.WriteString("- terminal.exec args {\"command\":\"<program> <argumen>\"} — jalankan git/go/npm/npx/node/wails TANPA shell; operator shell (&&, ;, |, >, <, $, backtick) dilarang keras; butuh allowlist atau approval.\n")
	b.WriteString("- test.run     args {} — deteksi & jalankan test proyek (go test ./..., npm test, npx vitest run).\n")
	b.WriteString("- git.status   args {} — status repositori Git workspace.\n")
	b.WriteString("- git.diff     args {\"path\":\"<rel opsional>\"} — diff perubahan working tree.\n")
	b.WriteString("- git.commit   args {\"message\":\"<pesan>\",\"paths\":[\"<rel>\", ...]} — commit file yang diubah agent (L4, butuh approval; paths opsional, default semua file yang diubah agent).\n\n")
	b.WriteString("Aturan:\n")
	b.WriteString("1. Balas HANYA satu objek JSON valid sesuai schema agent_plan: {goal, steps:[{id,title,tool,args,rationale,expected_result,risk}]}.\n")
	b.WriteString("2. Semua path relatif terhadap workspace; jangan memakai path absolut, \"..\", atau .git.\n")
	b.WriteString("3. Langkah dieksekusi berurutan; buat langkah yang spesifik dan dapat diverifikasi. Maksimal " + fmt.Sprint(maxIter) + " langkah.\n")
	b.WriteString("4. Baca dulu (fs.read/fs.list/fs.search) sebelum menulis bila perlu; fs.write menulis isi file LENGKAP.\n")
	b.WriteString("5. Aksi L4 (hapus file, perintah di luar allowlist, commit) akan meminta approval pengguna; jangan merencanakan aksi destruktif yang tidak diminta.\n")
	b.WriteString("6. Jangan mengarang hasil; hanya gunakan informasi dari konteks proyek dan hasil baca tool.\n")
	return b.String()
}

// makePlan memanggil LLM (GenerateStructured) untuk menghasilkan rencana
// agent_plan yang tervalidasi (retry maks 2× oleh validator).
func (r *runner) makePlan(ctx context.Context) (*planDoc, error) {
	model, err := r.resolveModel(ctx)
	if err != nil {
		return nil, err
	}
	provider, err := r.engine.ai.RuntimeProvider(ctx, model.ProviderID)
	if err != nil {
		return nil, err
	}
	language := strings.TrimSpace(r.req.Language)
	if language == "" {
		language = "id"
	}
	prompt := buildPlannerPrompt(r.req, r.maxIterations())
	res, gerr := validator.GenerateStructured(ctx, provider, model.ModelID, prompt, "agent_plan", validator.Options{
		SupportsJSONSchema: model.SupportsJSONSchema,
		MaxTokens:          model.MaxOutputTokens,
		Language:           language,
		SessionID:          "myflow-task-" + r.req.TaskID,
	})
	if res != nil {
		cost := costOfUsage(model, res.Usage)
		_ = r.emit(agentEvent("usage", map[string]any{
			"providerId":       model.ProviderID,
			"modelId":          model.ModelID,
			"model":            model.ModelID,
			"promptTokens":     res.Usage.PromptTokens,
			"completionTokens": res.Usage.CompletionTokens,
			"totalTokens":      res.Usage.TotalTokens,
			"cost":             cost,
			"attempts":         res.Attempts,
		}))
	}
	if gerr != nil {
		return nil, gerr
	}
	if !res.OK {
		return nil, apperr.Newf(apperr.CodeAIInvalidOutput, "Rencana agent tidak valid setelah %d percobaan.", res.Attempts).
			WithDetail("attempts", res.Attempts).WithDetail("errors", res.Errors)
	}
	raw, merr := json.Marshal(res.Data)
	if merr != nil {
		return nil, errTool("Rencana agent tidak dapat dibaca.")
	}
	var plan planDoc
	if uerr := json.Unmarshal(raw, &plan); uerr != nil {
		return nil, errTool("Rencana agent tidak dapat dibaca.")
	}
	if strings.TrimSpace(plan.Goal) == "" || len(plan.Steps) == 0 {
		return nil, errTool("Rencana agent kosong.")
	}
	return &plan, nil
}
