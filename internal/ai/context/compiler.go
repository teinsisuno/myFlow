package context

import (
	stdctx "context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
)

// Compiler menyusun konteks AI dari data proyek nyata.
type Compiler struct {
	db     *db.DB
	logger *slog.Logger

	// Dapat disesuaikan di test.
	maxFileBytes        int
	maxTotalSourceBytes int
	maxSourceFiles      int
	gitStatus           func(ctx stdctx.Context, dir string) (string, error)
}

// New membuat Compiler dengan batas baca file & helper Git default.
func New(database *db.DB, logger *slog.Logger) *Compiler {
	return &Compiler{
		db:                  database,
		logger:              logger,
		maxFileBytes:        maxFileBytesDefault,
		maxTotalSourceBytes: maxTotalSourceBytes,
		maxSourceFiles:      maxSourceFiles,
		gitStatus:           runGitStatus,
	}
}

// Compile mengumpulkan konteks, menerapkan budget/prioritas, memecah pack bila
// perlu, lalu mempersist setiap pack ke context_packs. Pack utama dikembalikan
// dengan metadata Pack untuk semua pack.
func (c *Compiler) Compile(ctx stdctx.Context, req CompileRequest) (*Context, error) {
	projectID := strings.TrimSpace(req.ProjectID)
	if projectID == "" {
		return nil, apperr.New(apperr.CodeValInvalid, "Project ID wajib diisi.").WithDetail("field", "projectId")
	}
	language := strings.TrimSpace(req.Language)
	if language == "" {
		language = DefaultLanguage
	}
	if !validLanguage(language) {
		return nil, apperr.New(apperr.CodeValInvalid, "Bahasa tidak valid (2–16 karakter huruf, angka, '_' atau '-').").
			WithDetail("field", "language")
	}
	if req.MaxTokens < 0 {
		return nil, apperr.New(apperr.CodeValInvalid, "MaxTokens tidak boleh negatif.").WithDetail("field", "maxTokens")
	}
	taskType := strings.TrimSpace(req.TaskType)
	if taskType == "" {
		taskType = "general"
	}

	var projectName, projectDesc string
	err := c.db.QueryRowContext(ctx,
		`SELECT name, description FROM projects WHERE id = ? AND deleted_at IS NULL`, projectID).
		Scan(&projectName, &projectDesc)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
	}
	if err != nil {
		return nil, db.MapError(err)
	}

	maxTokens, err := c.resolveMaxTokens(ctx, projectID, req.MaxTokens)
	if err != nil {
		return nil, err
	}
	progress, err := c.computeProgress(ctx, projectID)
	if err != nil {
		return nil, err
	}

	g := &gathered{
		project: ProjectRef{
			ID:          projectID,
			Name:        projectName,
			Description: strings.TrimSpace(projectDesc),
			Progress:    &Progress{Overall: progress},
		},
		task: TaskRef{
			ID:          strings.TrimSpace(req.TaskID),
			Type:        taskType,
			Instruction: strings.TrimSpace(req.Instruction),
		},
		language: language,
	}
	if err := c.gather(ctx, req, g); err != nil {
		return nil, err
	}

	return c.packAndPersist(ctx, projectID, taskType, g, maxTokens)
}

func validLanguage(lang string) bool {
	if len(lang) < 2 || len(lang) > 16 {
		return false
	}
	for i := 0; i < len(lang); i++ {
		ch := lang[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '-' || ch == '_' {
			continue
		}
		return false
	}
	return true
}

func (c *Compiler) resolveMaxTokens(ctx stdctx.Context, projectID string, requested int) (int, error) {
	if requested > 0 {
		return requested, nil
	}
	var raw string
	err := c.db.QueryRowContext(ctx,
		`SELECT value_json FROM project_settings WHERE project_id = ? AND key = ?`,
		projectID, settingDefaultModel).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, db.MapError(err)
	}
	if err == nil {
		var modelID string
		if json.Unmarshal([]byte(raw), &modelID) == nil && strings.TrimSpace(modelID) != "" {
			var budget int
			berr := c.db.QueryRowContext(ctx,
				`SELECT context_budget FROM ai_models WHERE id = ?`, modelID).Scan(&budget)
			if berr == nil && budget > 0 {
				return budget, nil
			}
			if berr != nil && !errors.Is(berr, sql.ErrNoRows) {
				return 0, db.MapError(berr)
			}
		}
	}
	return DefaultMaxTokens, nil
}

func (c *Compiler) count(ctx stdctx.Context, query string, args ...any) (int, error) {
	var n int
	if err := c.db.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
		return 0, db.MapError(err)
	}
	return n, nil
}

// computeProgress menghitung Overall Progress deterministik sesuai bobot
// PRD §4.2 (sama dengan projects.DashboardSummary).
func (c *Compiler) computeProgress(ctx stdctx.Context, projectID string) (int, error) {
	ideaOK := false
	var what, problem, solution, outcome string
	err := c.db.QueryRowContext(ctx,
		`SELECT what_to_build, problem, solution, expected_outcome FROM project_ideas WHERE project_id = ?`,
		projectID).Scan(&what, &problem, &solution, &outcome)
	if err == nil {
		ideaOK = strings.TrimSpace(what) != "" && strings.TrimSpace(problem) != "" &&
			strings.TrimSpace(solution) != "" && strings.TrimSpace(outcome) != ""
	} else if !errors.Is(err, sql.ErrNoRows) {
		return 0, db.MapError(err)
	}
	approvedReq, err := c.count(ctx, `SELECT COUNT(*) FROM requirements WHERE project_id = ? AND status = 'approved'`, projectID)
	if err != nil {
		return 0, err
	}
	lockedDec, err := c.count(ctx, `SELECT COUNT(*) FROM architecture_decisions WHERE project_id = ? AND status = 'locked'`, projectID)
	if err != nil {
		return 0, err
	}
	tokens, err := c.count(ctx, `SELECT COUNT(*) FROM design_tokens WHERE project_id = ?`, projectID)
	if err != nil {
		return 0, err
	}
	components, err := c.count(ctx, `SELECT COUNT(*) FROM design_components WHERE project_id = ?`, projectID)
	if err != nil {
		return 0, err
	}
	pages, err := c.count(ctx, `SELECT COUNT(*) FROM ui_pages WHERE project_id = ?`, projectID)
	if err != nil {
		return 0, err
	}
	missingNodes, err := c.count(ctx, `SELECT COUNT(*) FROM ui_nodes WHERE project_id = ? AND (node_key IS NULL OR TRIM(node_key) = '')`, projectID)
	if err != nil {
		return 0, err
	}
	connected, err := c.count(ctx, `SELECT COUNT(*) FROM backend_bindings WHERE project_id = ? AND node_id IS NOT NULL`, projectID)
	if err != nil {
		return 0, err
	}
	completedTasks, err := c.count(ctx, `SELECT COUNT(*) FROM ai_tasks WHERE project_id = ? AND status = 'completed'`, projectID)
	if err != nil {
		return 0, err
	}
	gitRepos, err := c.count(ctx, `SELECT COUNT(*) FROM git_repositories WHERE project_id = ?`, projectID)
	if err != nil {
		return 0, err
	}
	gitCommits, err := c.count(ctx, `SELECT COUNT(*) FROM git_commits WHERE project_id = ?`, projectID)
	if err != nil {
		return 0, err
	}
	total := 0
	if ideaOK {
		total += 10
	}
	if approvedReq >= 1 {
		total += 10
	}
	if lockedDec >= 1 {
		total += 10
	}
	if tokens >= 1 && components >= 1 {
		total += 10
	}
	if pages >= 1 && missingNodes == 0 {
		total += 20
	}
	if connected >= 1 {
		total += 15
	}
	if completedTasks >= 1 {
		total += 15
	}
	if gitRepos >= 1 && gitCommits >= 1 {
		total += 10
	}
	return total, nil
}

// --- Context assembly, budget & packs ---

type unit struct {
	section string
	item    string
	apply   func(c *Context)
}

func (g *gathered) baseContext(maxTokens int) Context {
	var architecture *Architecture
	if len(g.lockedDecisions) > 0 {
		architecture = &Architecture{Locked: true, Decisions: cloneSlice(g.lockedDecisions)}
	}
	c := Context{
		ContextVersion:     ContextVersion,
		Language:           g.language,
		Project:            g.project,
		Task:               g.task,
		Selection:          cloneSelection(g.selection),
		Architecture:       architecture,
		Constraints:        cloneStrings(g.constraints),
		AcceptanceCriteria: cloneSlice(g.acceptanceCriteria),
		ValidationRules:    cloneSlice(g.validationRules),
		Unknowns:           nonNilStrings(g.unknowns),
		Budget: Budget{
			MaxTokens: maxTokens,
			Packs:     1,
			Omitted:   nonNilOmitted(g.omitted),
		},
	}
	if g.bindingsRelated && len(g.bindings) > 0 {
		c.BackendBindings = cloneBindings(g.bindings)
	}
	return c
}

func (g *gathered) units() []unit {
	var us []unit
	if len(g.approvedDecisions) > 0 {
		approved := cloneSlice(g.approvedDecisions)
		us = append(us, unit{
			section: "architecture",
			item:    "approved_decisions",
			apply: func(c *Context) {
				if c.Architecture == nil {
					c.Architecture = &Architecture{Locked: false, Decisions: cloneSlice(approved)}
					return
				}
				merged := make([]DecisionRef, 0, len(c.Architecture.Decisions)+len(approved))
				merged = append(merged, cloneSlice(c.Architecture.Decisions)...)
				merged = append(merged, cloneSlice(approved)...)
				c.Architecture = &Architecture{Locked: c.Architecture.Locked, Decisions: merged}
			},
		})
	}
	if len(g.requirements) > 0 {
		reqs := cloneSlice(g.requirements)
		us = append(us, unit{
			section: "requirements",
			apply:   func(c *Context) { c.Requirements = cloneSlice(reqs) },
		})
	}
	if g.idea != nil {
		idea := *g.idea
		us = append(us, unit{
			section: "idea",
			apply:   func(c *Context) { cp := idea; c.Idea = &cp },
		})
	}
	if g.designSystem != nil && len(g.designSystem.Tokens) > 0 {
		ds := cloneDesignSystem(g.designSystem)
		us = append(us, unit{
			section: "design_system.tokens",
			apply:   func(c *Context) { c.DesignSystem = cloneDesignSystem(ds) },
		})
	}
	if len(g.uiSpecs) > 0 {
		specs := cloneSlice(g.uiSpecs)
		us = append(us, unit{
			section: "ui_specifications",
			apply:   func(c *Context) { c.UISpecifications = cloneSlice(specs) },
		})
	}
	if !g.bindingsRelated && len(g.bindings) > 0 {
		bindings := cloneBindings(g.bindings)
		us = append(us, unit{
			section: "backend_bindings",
			apply:   func(c *Context) { c.BackendBindings = cloneBindings(bindings) },
		})
	}
	if g.gitStatus != "" {
		status := g.gitStatus
		us = append(us, unit{
			section: "source_context.git_status",
			apply: func(c *Context) {
				sc := SourceContext{}
				if c.SourceContext != nil {
					sc = *c.SourceContext
					sc.Files = append([]SourceFile(nil), c.SourceContext.Files...)
				}
				sc.GitStatus = status
				c.SourceContext = &sc
			},
		})
	}
	for i := range g.sourceFiles {
		file := g.sourceFiles[i]
		us = append(us, unit{
			section: "source_context.files",
			item:    file.Path,
			apply: func(c *Context) {
				sc := SourceContext{}
				if c.SourceContext != nil {
					sc = *c.SourceContext
					sc.Files = append([]SourceFile(nil), c.SourceContext.Files...)
				}
				sc.Files = append(sc.Files, file)
				c.SourceContext = &sc
			},
		})
	}
	if g.history != nil {
		if len(g.history.ChatMessages) > 0 {
			msgs := cloneSlice(g.history.ChatMessages)
			us = append(us, unit{
				section: "history", item: "chat_messages",
				apply: func(c *Context) {
					h := History{}
					if c.History != nil {
						h = *c.History
					}
					h.ChatMessages = cloneSlice(msgs)
					c.History = &h
				},
			})
		}
		if len(g.history.OpenErrors) > 0 {
			errs := cloneSlice(g.history.OpenErrors)
			us = append(us, unit{
				section: "history", item: "open_errors",
				apply: func(c *Context) {
					h := History{}
					if c.History != nil {
						h = *c.History
					}
					h.OpenErrors = cloneSlice(errs)
					c.History = &h
				},
			})
		}
		if len(g.history.RecentTasks) > 0 {
			tasks := cloneSlice(g.history.RecentTasks)
			us = append(us, unit{
				section: "history", item: "recent_tasks",
				apply: func(c *Context) {
					h := History{}
					if c.History != nil {
						h = *c.History
					}
					h.RecentTasks = cloneSlice(tasks)
					c.History = &h
				},
			})
		}
	}
	return us
}

func errBudget(maxTokens, required int) *apperr.Error {
	return apperr.New(apperr.CodeAICtxBudget,
		"Konteks wajib (prioritas P0/P1) melebihi budget token. Persempit task atau naikkan context_budget model.").
		WithDetail("max_tokens", maxTokens).
		WithDetail("required_tokens", required)
}

func measureProbe(c *Context) int {
	probe := *c
	probe.ContextHash = hashPlaceholderValue
	probe.Packs = nil
	raw, err := CanonicalJSON(&probe)
	if err != nil {
		return c.Budget.UsedTokens
	}
	return EstimateTokens(raw)
}

func applyUsedTokensFixedPoint(c *Context) {
	used := c.Budget.UsedTokens
	for i := 0; i < 20; i++ {
		c.Budget.UsedTokens = used
		next := measureProbe(c)
		if next == used {
			break
		}
		used = next
	}
	c.Budget.UsedTokens = used
	for i := 0; i < 20; i++ {
		next := measureProbe(c)
		if next == used {
			return
		}
		used = next
		c.Budget.UsedTokens = used
	}
}

func finalizeBudget(c *Context, maxTokens, packsCount int, omitted []OmittedItem) {
	c.ContextHash = ""
	c.Packs = nil
	c.Budget.MaxTokens = maxTokens
	c.Budget.Packs = packsCount
	c.Budget.Omitted = nonNilOmitted(omitted)
	applyUsedTokensFixedPoint(c)
}

func measureCandidate(c *Context, maxTokens int, omitted []OmittedItem) int {
	probe := cloneContext(*c)
	finalizeBudget(&probe, maxTokens, 1, omitted)
	return probe.Budget.UsedTokens
}

func distributeUnits(base Context, units []unit, disabled map[int]bool, maxTokens int, baseOmitted []OmittedItem) ([]Context, [][]int, []OmittedItem) {
	remaining := make([]int, 0, len(units))
	for i := range units {
		if !disabled[i] {
			remaining = append(remaining, i)
		}
	}
	var packs []Context
	var packUnits [][]int
	for len(packs) < maxPacks {
		pack := cloneContext(base)
		accepted := 0
		var acceptedIdx []int
		next := make([]int, 0, len(remaining))
		for _, idx := range remaining {
			cand := cloneContext(pack)
			units[idx].apply(&cand)
			if measureCandidate(&cand, maxTokens, baseOmitted) <= maxTokens {
				pack = cand
				accepted++
				acceptedIdx = append(acceptedIdx, idx)
			} else {
				next = append(next, idx)
			}
		}
		if len(packs) == 0 || accepted > 0 {
			packs = append(packs, pack)
			packUnits = append(packUnits, acceptedIdx)
		}
		remaining = next
		if len(remaining) == 0 || accepted == 0 {
			break
		}
	}
	var omitted []OmittedItem
	for i := range units {
		if disabled[i] || containsInt(remaining, i) {
			omitted = append(omitted, OmittedItem{Section: units[i].section, Reason: "budget", Item: units[i].item})
		}
	}
	return packs, packUnits, omitted
}

func containsInt(list []int, target int) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func mergeOmitted(groups ...[]OmittedItem) []OmittedItem {
	out := make([]OmittedItem, 0)
	for _, g := range groups {
		out = append(out, g...)
	}
	return out
}

func (c *Compiler) packAndPersist(ctx stdctx.Context, projectID, taskType string, g *gathered, maxTokens int) (*Context, error) {
	base := g.baseContext(maxTokens)
	baseOmitted := nonNilOmitted(g.omitted)

	// Pemeriksaan P0/P1: konteks wajib harus muat sendiri.
	coreProbe := cloneContext(base)
	finalizeBudget(&coreProbe, maxTokens, 1, baseOmitted)
	if coreProbe.Budget.UsedTokens > maxTokens {
		return nil, errBudget(maxTokens, coreProbe.Budget.UsedTokens)
	}

	units := g.units()
	disabled := map[int]bool{}
	var packs []Context
	var finalOmitted []OmittedItem
	for attempt := 0; attempt <= len(units)+1; attempt++ {
		built, packUnits, budgetOmitted := distributeUnits(base, units, disabled, maxTokens, baseOmitted)
		combined := mergeOmitted(baseOmitted, budgetOmitted)
		overflowPack := -1
		for i := range built {
			finalizeBudget(&built[i], maxTokens, len(built), combined)
			if built[i].Budget.UsedTokens > maxTokens {
				overflowPack = i
			}
		}
		packs = built
		finalOmitted = combined
		if overflowPack == -1 {
			break
		}
		idxs := packUnits[overflowPack]
		if len(idxs) == 0 {
			return nil, errBudget(maxTokens, built[overflowPack].Budget.UsedTokens)
		}
		disabled[idxs[len(idxs)-1]] = true
	}
	if len(packs) == 0 {
		return nil, errBudget(maxTokens, coreProbe.Budget.UsedTokens)
	}
	finalOmitted = nonNilOmitted(finalOmitted)
	for i := range packs {
		packs[i].Budget.Omitted = nonNilOmitted(finalOmitted)
		h, err := HashCanonical(&packs[i])
		if err != nil {
			return nil, err
		}
		packs[i].ContextHash = h
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().UTC().Format(time.RFC3339)
	refs := make([]Pack, 0, len(packs))
	for i := range packs {
		raw, err := CanonicalJSON(&packs[i])
		if err != nil {
			return nil, err
		}
		packID := db.NewID()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO context_packs(id, project_id, task_type, context_hash, context_json, tokens, packs, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			packID, projectID, taskType, packs[i].ContextHash, raw, packs[i].Budget.UsedTokens, len(packs), now,
		); err != nil {
			return nil, db.MapError(err)
		}
		refs = append(refs, Pack{
			Index:       i + 1,
			PackID:      packID,
			ContextHash: packs[i].ContextHash,
			Tokens:      packs[i].Budget.UsedTokens,
			JSON:        raw,
		})
	}
	if err := audit.Log(ctx, tx, audit.Entry{
		ProjectID:  projectID,
		Action:     "ai.context.compile",
		EntityType: "context_pack",
		EntityID:   refs[0].PackID,
		Details: map[string]any{
			"task_type": taskType,
			"packs":     len(packs),
			"tokens":    packs[0].Budget.UsedTokens,
			"hash":      packs[0].ContextHash,
		},
	}); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, db.MapError(err)
	}
	result := cloneContext(packs[0])
	result.ContextHash = packs[0].ContextHash
	result.Packs = refs
	return &result, nil
}

// --- Clone helpers (mencegah mutasi tidak sengaja terhadap base pack) ---

func cloneSlice[T any](s []T) []T {
	if s == nil {
		return nil
	}
	out := make([]T, len(s))
	copy(out, s)
	return out
}

func cloneStrings(s []string) []string {
	if s == nil {
		return nil
	}
	out := make([]string, len(s))
	copy(out, s)
	return out
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return cloneStrings(s)
}

func nonNilOmitted(s []OmittedItem) []OmittedItem {
	if s == nil {
		return []OmittedItem{}
	}
	return cloneSlice(s)
}

func cloneSelection(s *Selection) *Selection {
	if s == nil {
		return nil
	}
	out := *s
	if s.Node != nil {
		n := *s.Node
		out.Node = &n
	}
	return &out
}

func cloneIdea(s *IdeaRef) *IdeaRef {
	if s == nil {
		return nil
	}
	out := *s
	return &out
}

func cloneArchitecture(a *Architecture) *Architecture {
	if a == nil {
		return nil
	}
	out := *a
	out.Decisions = cloneSlice(a.Decisions)
	for i := range out.Decisions {
		out.Decisions[i].Alternatives = cloneStrings(out.Decisions[i].Alternatives)
	}
	return &out
}

func cloneDesignSystem(ds *DesignSystem) *DesignSystem {
	if ds == nil {
		return nil
	}
	out := *ds
	out.Tokens = cloneSlice(ds.Tokens)
	return &out
}

func cloneBindings(b []BindingRef) []BindingRef {
	return cloneSlice(b)
}

func cloneSourceContext(sc *SourceContext) *SourceContext {
	if sc == nil {
		return nil
	}
	out := *sc
	out.Files = cloneSlice(sc.Files)
	return &out
}

func cloneHistory(h *History) *History {
	if h == nil {
		return nil
	}
	out := *h
	out.ChatMessages = cloneSlice(h.ChatMessages)
	out.OpenErrors = cloneSlice(h.OpenErrors)
	out.RecentTasks = cloneSlice(h.RecentTasks)
	return &out
}

func cloneContext(c Context) Context {
	out := c
	out.Packs = nil
	out.Selection = cloneSelection(c.Selection)
	out.Idea = cloneIdea(c.Idea)
	out.Requirements = cloneSlice(c.Requirements)
	out.Architecture = cloneArchitecture(c.Architecture)
	out.DesignSystem = cloneDesignSystem(c.DesignSystem)
	out.UISpecifications = cloneSlice(c.UISpecifications)
	out.BackendBindings = cloneBindings(c.BackendBindings)
	out.ValidationRules = cloneSlice(c.ValidationRules)
	out.SourceContext = cloneSourceContext(c.SourceContext)
	out.Constraints = cloneStrings(c.Constraints)
	out.AcceptanceCriteria = cloneSlice(c.AcceptanceCriteria)
	out.History = cloneHistory(c.History)
	out.Unknowns = nonNilStrings(c.Unknowns)
	out.Budget.Omitted = nonNilOmitted(c.Budget.Omitted)
	return out
}
