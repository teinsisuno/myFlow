package knowledge

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

// reindexEntityTypes adalah urutan tetap kategori yang dibangun ulang
// ReindexProject dari tabel sumber masing-masing.
var reindexEntityTypes = []string{
	EntityIdea,
	EntityRequirement,
	EntityUserStory,
	EntityAcceptanceCriterion,
	EntityDecision,
	EntityDesignToken,
	EntityDesignComponent,
	EntityUIPage,
	EntityUINode,
	EntityBackendBinding,
	EntityAITask,
}

var knownEntityTypes = func() map[string]bool {
	m := make(map[string]bool, len(reindexEntityTypes))
	for _, t := range reindexEntityTypes {
		m[t] = true
	}
	return m
}()

type document struct {
	entityID string
	title    string
	body     string
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func kv(label, value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	return label + ":\n" + value
}

func joinBlocks(blocks ...string) string {
	out := make([]string, 0, len(blocks))
	for _, b := range blocks {
		if strings.TrimSpace(b) != "" {
			out = append(out, b)
		}
	}
	return strings.Join(out, "\n\n")
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func truncateRunes(value string, max int) string {
	runes := []rune(strings.TrimSpace(value))
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max]) + "…"
}

func formatAlternatives(raw string) string {
	var alts []string
	if err := json.Unmarshal([]byte(raw), &alts); err != nil {
		return ""
	}
	lines := make([]string, 0, len(alts))
	for _, a := range alts {
		if s := strings.TrimSpace(a); s != "" {
			lines = append(lines, "- "+s)
		}
	}
	return strings.Join(lines, "\n")
}

func filterByID(query string, args []any, column, entityID string) (string, []any) {
	if entityID != "" {
		query += ` AND ` + column + ` = ?`
		args = append(args, entityID)
	}
	return query, args
}

// loadDocs membaca baris sumber untuk satu entityType (semua bila entityID
// kosong) dan menyusun dokumen judul+isi yang konsisten untuk indeks & reindex.
func loadDocs(ctx context.Context, q queryer, projectID, entityType, entityID string) ([]document, error) {
	switch entityType {
	case EntityIdea:
		return loadIdeaDocs(ctx, q, projectID, entityID)
	case EntityRequirement:
		return loadRequirementDocs(ctx, q, projectID, entityID)
	case EntityUserStory:
		return loadUserStoryDocs(ctx, q, projectID, entityID)
	case EntityAcceptanceCriterion:
		return loadCriterionDocs(ctx, q, projectID, entityID)
	case EntityDecision:
		return loadDecisionDocs(ctx, q, projectID, entityID)
	case EntityDesignToken:
		return loadDesignTokenDocs(ctx, q, projectID, entityID)
	case EntityDesignComponent:
		return loadDesignComponentDocs(ctx, q, projectID, entityID)
	case EntityUIPage:
		return loadUIPageDocs(ctx, q, projectID, entityID)
	case EntityUINode:
		return loadUINodeDocs(ctx, q, projectID, entityID)
	case EntityBackendBinding:
		return loadBackendBindingDocs(ctx, q, projectID, entityID)
	case EntityAITask:
		return loadAITaskDocs(ctx, q, projectID, entityID)
	default:
		return nil, apperr.New(apperr.CodeValInvalid, "Jenis entitas tidak dikenal.").WithDetail("field", "entityType")
	}
}

func loadIdeaDocs(ctx context.Context, q queryer, projectID, entityID string) ([]document, error) {
	query, args := filterByID(`
		SELECT id, what_to_build, problem, solution, expected_outcome, description,
		       target_users, business_objectives, scope, out_of_scope, constraints,
		       assumptions, risks, functional_requirements, non_functional_requirements
		FROM project_ideas WHERE project_id = ?`, []any{projectID}, "id", entityID)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	var docs []document
	for rows.Next() {
		var id, what, problem, solution, outcome, desc, users, objectives, scope, outOfScope string
		var constraints, assumptions, risks, functional, nonFunctional string
		if err := rows.Scan(&id, &what, &problem, &solution, &outcome, &desc, &users, &objectives,
			&scope, &outOfScope, &constraints, &assumptions, &risks, &functional, &nonFunctional); err != nil {
			return nil, db.MapError(err)
		}
		docs = append(docs, document{
			entityID: id,
			title:    firstNonEmpty(what, "Project Idea"),
			body: joinBlocks(
				kv("What to build", what),
				kv("Problem", problem),
				kv("Solution", solution),
				kv("Expected outcome", outcome),
				kv("Description", desc),
				kv("Target users", users),
				kv("Business objectives", objectives),
				kv("Scope", scope),
				kv("Out of scope", outOfScope),
				kv("Constraints", constraints),
				kv("Assumptions", assumptions),
				kv("Risks", risks),
				kv("Functional requirements", functional),
				kv("Non-functional requirements", nonFunctional),
			),
		})
	}
	return docs, rows.Err()
}

func loadRequirementDocs(ctx context.Context, q queryer, projectID, entityID string) ([]document, error) {
	query, args := filterByID(`
		SELECT id, title, description, kind, status, source
		FROM requirements WHERE project_id = ?`, []any{projectID}, "id", entityID)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	var docs []document
	for rows.Next() {
		var id, title, desc, kind, status, source string
		if err := rows.Scan(&id, &title, &desc, &kind, &status, &source); err != nil {
			return nil, db.MapError(err)
		}
		docs = append(docs, document{
			entityID: id,
			title:    title,
			body: joinBlocks(
				kv("Description", desc),
				kv("Kind", kind),
				kv("Status", status),
				kv("Source", source),
			),
		})
	}
	return docs, rows.Err()
}

func loadUserStoryDocs(ctx context.Context, q queryer, projectID, entityID string) ([]document, error) {
	query, args := filterByID(`
		SELECT id, title, as_a, i_want, so_that, priority, status, source
		FROM user_stories WHERE project_id = ?`, []any{projectID}, "id", entityID)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	var docs []document
	for rows.Next() {
		var id, title, asA, iWant, soThat, priority, status, source string
		if err := rows.Scan(&id, &title, &asA, &iWant, &soThat, &priority, &status, &source); err != nil {
			return nil, db.MapError(err)
		}
		summary := fmt.Sprintf("As a %s, I want %s, so that %s.", asA, iWant, soThat)
		docs = append(docs, document{
			entityID: id,
			title:    firstNonEmpty(title, fmt.Sprintf("As a %s, I want %s", asA, iWant), "User story"),
			body: joinBlocks(
				kv("Story", summary),
				kv("Priority", priority),
				kv("Status", status),
				kv("Source", source),
			),
		})
	}
	return docs, rows.Err()
}

func loadCriterionDocs(ctx context.Context, q queryer, projectID, entityID string) ([]document, error) {
	query, args := filterByID(`
		SELECT id, given_text, when_text, then_text, status, source
		FROM acceptance_criteria WHERE project_id = ?`, []any{projectID}, "id", entityID)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	var docs []document
	for rows.Next() {
		var id, given, when, then, status, source string
		if err := rows.Scan(&id, &given, &when, &then, &status, &source); err != nil {
			return nil, db.MapError(err)
		}
		docs = append(docs, document{
			entityID: id,
			title:    firstNonEmpty(then, given, "Acceptance criterion"),
			body: joinBlocks(
				kv("Given", given),
				kv("When", when),
				kv("Then", then),
				kv("Status", status),
				kv("Source", source),
			),
		})
	}
	return docs, rows.Err()
}

func loadDecisionDocs(ctx context.Context, q queryer, projectID, entityID string) ([]document, error) {
	query, args := filterByID(`
		SELECT id, decision_code, title, description, rationale, alternatives_json, status, version
		FROM architecture_decisions WHERE project_id = ?`, []any{projectID}, "id", entityID)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	var docs []document
	for rows.Next() {
		var id, code, title, desc, rationale, altsJSON, status string
		var version int
		if err := rows.Scan(&id, &code, &title, &desc, &rationale, &altsJSON, &status, &version); err != nil {
			return nil, db.MapError(err)
		}
		docs = append(docs, document{
			entityID: id,
			title:    firstNonEmpty(code+": "+title, code, "Decision"),
			body: joinBlocks(
				kv("Title", title),
				kv("Description", desc),
				kv("Rationale", rationale),
				kv("Alternatives", formatAlternatives(altsJSON)),
				kv("Status", status),
				kv("Version", strconv.Itoa(version)),
			),
		})
	}
	return docs, rows.Err()
}

func loadDesignTokenDocs(ctx context.Context, q queryer, projectID, entityID string) ([]document, error) {
	query, args := filterByID(`
		SELECT id, token_key, category, value, notes
		FROM design_tokens WHERE project_id = ?`, []any{projectID}, "id", entityID)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	var docs []document
	for rows.Next() {
		var id, key, category, value, notes string
		if err := rows.Scan(&id, &key, &category, &value, &notes); err != nil {
			return nil, db.MapError(err)
		}
		docs = append(docs, document{
			entityID: id,
			title:    key,
			body: joinBlocks(
				kv("Category", category),
				kv("Value", value),
				kv("Notes", notes),
			),
		})
	}
	return docs, rows.Err()
}

func loadDesignComponentDocs(ctx context.Context, q queryer, projectID, entityID string) ([]document, error) {
	query, args := filterByID(`
		SELECT id, component_key, name, category, description
		FROM design_components WHERE project_id = ?`, []any{projectID}, "id", entityID)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	var docs []document
	for rows.Next() {
		var id, key, name, category, desc string
		if err := rows.Scan(&id, &key, &name, &category, &desc); err != nil {
			return nil, db.MapError(err)
		}
		docs = append(docs, document{
			entityID: id,
			title:    firstNonEmpty(key+" — "+name, name, key, "Design component"),
			body: joinBlocks(
				kv("Name", name),
				kv("Key", key),
				kv("Category", category),
				kv("Description", desc),
			),
		})
	}
	return docs, rows.Err()
}

func loadUIPageDocs(ctx context.Context, q queryer, projectID, entityID string) ([]document, error) {
	query, args := filterByID(`
		SELECT id, name, route, description
		FROM ui_pages WHERE project_id = ?`, []any{projectID}, "id", entityID)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	var docs []document
	for rows.Next() {
		var id, name, route, desc string
		if err := rows.Scan(&id, &name, &route, &desc); err != nil {
			return nil, db.MapError(err)
		}
		docs = append(docs, document{
			entityID: id,
			title:    firstNonEmpty(name, route, "UI page"),
			body: joinBlocks(
				kv("Route", route),
				kv("Description", desc),
			),
		})
	}
	return docs, rows.Err()
}

func loadUINodeDocs(ctx context.Context, q queryer, projectID, entityID string) ([]document, error) {
	query, args := filterByID(`
		SELECT id, node_key, tag, label, classes, tailwind_classes
		FROM ui_nodes WHERE project_id = ?`, []any{projectID}, "id", entityID)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	var docs []document
	for rows.Next() {
		var id, key, tag, label, classes, tailwind string
		if err := rows.Scan(&id, &key, &tag, &label, &classes, &tailwind); err != nil {
			return nil, db.MapError(err)
		}
		docs = append(docs, document{
			entityID: id,
			title:    firstNonEmpty(label, key, "UI node"),
			body: joinBlocks(
				kv("Node key", key),
				kv("Tag", tag),
				kv("Label", label),
				kv("Classes", classes),
				kv("Tailwind classes", tailwind),
			),
		})
	}
	return docs, rows.Err()
}

func loadBackendBindingDocs(ctx context.Context, q queryer, projectID, entityID string) ([]document, error) {
	query, args := filterByID(`
		SELECT b.id, b.status, COALESCE(e.method, ''), COALESCE(e.route, ''), COALESCE(n.node_key, '')
		FROM backend_bindings b
		LEFT JOIN api_endpoints e ON e.id = b.endpoint_id
		LEFT JOIN ui_nodes n ON n.id = b.node_id
		WHERE b.project_id = ?`, []any{projectID}, "b.id", entityID)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	var docs []document
	for rows.Next() {
		var id, status, method, route, nodeKey string
		if err := rows.Scan(&id, &status, &method, &route, &nodeKey); err != nil {
			return nil, db.MapError(err)
		}
		endpoint := strings.TrimSpace(method + " " + route)
		docs = append(docs, document{
			entityID: id,
			title:    firstNonEmpty(endpoint, "Backend binding "+id),
			body: joinBlocks(
				kv("Endpoint", endpoint),
				kv("Node key", nodeKey),
				kv("Status", status),
			),
		})
	}
	return docs, rows.Err()
}

func loadAITaskDocs(ctx context.Context, q queryer, projectID, entityID string) ([]document, error) {
	query, args := filterByID(`
		SELECT id, task_type, engine, status, instruction, final_summary
		FROM ai_tasks WHERE project_id = ?`, []any{projectID}, "id", entityID)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	var docs []document
	for rows.Next() {
		var id, taskType, engine, status, instruction, finalSummary string
		if err := rows.Scan(&id, &taskType, &engine, &status, &instruction, &finalSummary); err != nil {
			return nil, db.MapError(err)
		}
		docs = append(docs, document{
			entityID: id,
			title:    firstNonEmpty(truncateRunes(instruction, 80), taskType, "AI task"),
			body: joinBlocks(
				kv("Instruction", instruction),
				kv("Final summary", finalSummary),
				kv("Task type", taskType),
				kv("Engine", engine),
				kv("Status", status),
			),
		})
	}
	return docs, rows.Err()
}

// RefreshEntity membaca ulang satu entitas dari tabel sumbernya lalu
// meng-upsert (atau menghapus bila sudah tidak ada) knowledge_index. Dipanggil
// hook service domain setelah data berubah.
func (s *Service) RefreshEntity(ctx context.Context, projectID, entityType, entityID string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	entityType = strings.TrimSpace(entityType)
	entityID = strings.TrimSpace(entityID)
	if !knownEntityTypes[entityType] {
		return apperr.New(apperr.CodeValInvalid, "Jenis entitas tidak dikenal.").WithDetail("field", "entityType")
	}
	if entityID == "" {
		return apperr.New(apperr.CodeValInvalid, "ID entitas wajib diisi.").WithDetail("field", "entityID")
	}
	docs, err := loadDocs(ctx, s.db, projectID, entityType, entityID)
	if err != nil {
		return err
	}
	if len(docs) == 0 {
		return s.RemoveEntity(ctx, projectID, entityType, entityID)
	}
	return s.IndexEntity(ctx, projectID, entityType, entityID, docs[0].title, docs[0].body)
}

// ReindexProject membangun ulang seluruh knowledge_index proyek dari tabel
// sumbernya dalam satu transaksi.
func (s *Service) ReindexProject(ctx context.Context, projectID string) (ReindexResult, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return ReindexResult{}, err
	}
	now := db.NowUTC()
	counts := make(map[string]int, len(reindexEntityTypes))
	total := 0
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM knowledge_index WHERE project_id = ?`, projectID); err != nil {
			return db.MapError(err)
		}
		for _, entityType := range reindexEntityTypes {
			docs, err := loadDocs(ctx, tx, projectID, entityType, "")
			if err != nil {
				return err
			}
			counts[entityType] = len(docs)
			for _, doc := range docs {
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO knowledge_index(id, project_id, entity_type, entity_id, title, body, updated_at)
					VALUES (?, ?, ?, ?, ?, ?, ?)`,
					db.NewID(), projectID, entityType, doc.entityID, doc.title, doc.body, now); err != nil {
					return db.MapError(err)
				}
				total++
			}
		}
		return nil
	})
	if err != nil {
		return ReindexResult{}, err
	}
	return ReindexResult{Total: total, Counts: counts}, nil
}
