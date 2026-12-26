package context

import (
	stdctx "context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"myflow/internal/db"
	"myflow/internal/fspath"
)

type gathered struct {
	project            ProjectRef
	task               TaskRef
	language           string
	selection          *Selection
	idea               *IdeaRef
	requirements       []RequirementRef
	lockedDecisions    []DecisionRef
	approvedDecisions  []DecisionRef
	designSystem       *DesignSystem
	uiSpecs            []UISpecification
	bindings           []BindingRef
	bindingsRelated    bool
	validationRules    []ValidationRuleRef
	sourceFiles        []SourceFile
	gitStatus          string
	constraints        []string
	acceptanceCriteria []AcceptanceCriterion
	history            *History
	unknowns           []string
	omitted            []OmittedItem

	pageName     string
	pageRoute    string
	pageNodeKeys []string
}

func (c *Compiler) entityExists(ctx stdctx.Context, table, projectID, id string) (bool, error) {
	var one int
	err := c.db.QueryRowContext(ctx,
		`SELECT 1 FROM `+table+` WHERE id = ? AND project_id = ?`, id, projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, db.MapError(err)
	}
	return true, nil
}

func (c *Compiler) gather(ctx stdctx.Context, req CompileRequest, g *gathered) error {
	if err := c.gatherSelection(ctx, req, g); err != nil {
		return err
	}
	if err := c.gatherUISpecs(ctx, g); err != nil {
		return err
	}
	if err := c.gatherDecisions(ctx, g); err != nil {
		return err
	}
	if err := c.gatherIdeaAndConstraints(ctx, g); err != nil {
		return err
	}
	if err := c.gatherRequirements(ctx, g); err != nil {
		return err
	}
	if err := c.gatherAcceptanceCriteria(ctx, g); err != nil {
		return err
	}
	if err := c.gatherTokens(ctx, g); err != nil {
		return err
	}
	if err := c.gatherBindings(ctx, g); err != nil {
		return err
	}
	if err := c.gatherValidationRules(ctx, g); err != nil {
		return err
	}
	if err := c.gatherSourceFiles(ctx, g); err != nil {
		return err
	}
	if err := c.gatherHistory(ctx, g); err != nil {
		return err
	}
	return nil
}

func (c *Compiler) gatherSelection(ctx stdctx.Context, req CompileRequest, g *gathered) error {
	projectID := g.project.ID
	nodeKey := strings.TrimSpace(req.NodeKey)
	pageReq := strings.TrimSpace(req.PageID)
	var selectedNode *SelectedNode
	var nodePageID string
	if nodeKey != "" {
		var id, pageID, nk, tag, label, parentID, classes, tw, specRaw string
		err := c.db.QueryRowContext(ctx, `
			SELECT id, page_id, node_key, tag, COALESCE(label, ''), COALESCE(parent_id, ''),
			       COALESCE(classes, ''), COALESCE(tailwind_classes, ''), COALESCE(spec_json, '{}')
			FROM ui_nodes WHERE project_id = ? AND node_key = ?`, projectID, nodeKey).
			Scan(&id, &pageID, &nk, &tag, &label, &parentID, &classes, &tw, &specRaw)
		if errors.Is(err, sql.ErrNoRows) {
			g.unknowns = append(g.unknowns, fmt.Sprintf("selection.node_key: node '%s' tidak ditemukan di proyek.", nodeKey))
		} else if err != nil {
			return db.MapError(err)
		} else {
			selectedNode = &SelectedNode{
				ID:              id,
				PageID:          pageID,
				NodeKey:         nk,
				Tag:             tag,
				Label:           label,
				ParentID:        parentID,
				Classes:         classes,
				TailwindClasses: tw,
				Spec:            parseObject(specRaw),
			}
			nodePageID = pageID
		}
	}

	pageID := nodePageID
	if pageReq != "" {
		exists, err := c.entityExists(ctx, "ui_pages", projectID, pageReq)
		if err != nil {
			return err
		}
		if selectedNode != nil {
			if pageReq != nodePageID {
				g.unknowns = append(g.unknowns,
					fmt.Sprintf("selection.page_id: halaman '%s' bukan halaman node terpilih '%s'.", pageReq, nodeKey))
			}
		} else if exists {
			pageID = pageReq
		} else {
			g.unknowns = append(g.unknowns, fmt.Sprintf("selection.page_id: halaman '%s' tidak ditemukan di proyek.", pageReq))
		}
	}
	if pageID != "" {
		exists, err := c.entityExists(ctx, "ui_pages", projectID, pageID)
		if err != nil {
			return err
		}
		if !exists {
			g.unknowns = append(g.unknowns, fmt.Sprintf("selection.page_id: halaman '%s' tidak ditemukan di proyek.", pageID))
			pageID = ""
		}
	}
	if selectedNode == nil && pageID == "" {
		return nil
	}
	sel := &Selection{PageID: pageID}
	if selectedNode != nil {
		sel.Node = selectedNode
		sel.NodeID = selectedNode.ID
		sel.NodeKey = selectedNode.NodeKey
		if pageID != "" {
			selectedNode.PageID = pageID
		}
	}
	g.selection = sel
	return nil
}

func (c *Compiler) gatherUISpecs(ctx stdctx.Context, g *gathered) error {
	if g.selection == nil {
		return nil
	}
	projectID := g.project.ID
	pageID := g.selection.PageID
	var selectedNodeID string
	if g.selection.Node != nil {
		selectedNodeID = g.selection.Node.ID
	}
	if pageID != "" {
		var id, name, route, desc, layoutRaw string
		err := c.db.QueryRowContext(ctx,
			`SELECT id, name, route, description, layout_json FROM ui_pages WHERE project_id = ? AND id = ?`,
			projectID, pageID).Scan(&id, &name, &route, &desc, &layoutRaw)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return db.MapError(err)
		}
		if err == nil {
			g.pageName, g.pageRoute = name, route
			g.uiSpecs = append(g.uiSpecs, UISpecification{
				Kind: "page", ID: id, Name: name, Route: route, Description: desc,
				Layout: parseObject(layoutRaw),
			})
		}
		rows, err := c.db.QueryContext(ctx, `
			SELECT id, page_id, node_key, tag, COALESCE(label, ''), COALESCE(parent_id, ''),
			       COALESCE(classes, ''), COALESCE(tailwind_classes, ''), COALESCE(spec_json, '{}')
			FROM ui_nodes WHERE project_id = ? AND page_id = ? ORDER BY node_key ASC`, projectID, pageID)
		if err != nil {
			return db.MapError(err)
		}
		for rows.Next() {
			var id, pid, nk, tag, label, parentID, classes, tw, specRaw string
			if err := rows.Scan(&id, &pid, &nk, &tag, &label, &parentID, &classes, &tw, &specRaw); err != nil {
				rows.Close()
				return db.MapError(err)
			}
			g.pageNodeKeys = append(g.pageNodeKeys, nk)
			if id == selectedNodeID {
				continue
			}
			g.uiSpecs = append(g.uiSpecs, UISpecification{
				Kind: "node", ID: id, PageID: pid, NodeKey: nk, Tag: tag, Label: label,
				ParentID: parentID, Classes: classes, TailwindClasses: tw, Spec: parseObject(specRaw),
			})
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return db.MapError(err)
		}
		rows.Close()

		relRows, err := c.db.QueryContext(ctx, `
			SELECT r.id, r.from_node_id, r.to_node_id, r.relation
			FROM ui_node_relationships r
			JOIN ui_nodes n ON n.id = r.from_node_id AND n.project_id = r.project_id
			JOIN ui_nodes tn ON tn.id = r.to_node_id AND tn.project_id = r.project_id
			WHERE r.project_id = ? AND n.page_id = ?
			ORDER BY r.id ASC`, projectID, pageID)
		if err != nil {
			return db.MapError(err)
		}
		for relRows.Next() {
			var id, from, to, relation string
			if err := relRows.Scan(&id, &from, &to, &relation); err != nil {
				relRows.Close()
				return db.MapError(err)
			}
			g.uiSpecs = append(g.uiSpecs, UISpecification{
				Kind: "relationship", ID: id, FromNodeID: from, ToNodeID: to, Relation: relation,
			})
		}
		if err := relRows.Err(); err != nil {
			relRows.Close()
			return db.MapError(err)
		}
		relRows.Close()

		if err := c.appendNodeInteractionsAndStates(ctx, projectID, pageID, "", g); err != nil {
			return err
		}
		return nil
	}
	// Tanpa halaman tetapi node terpilih: sertakan interaksi & state node saja.
	if selectedNodeID != "" {
		return c.appendNodeInteractionsAndStates(ctx, projectID, "", selectedNodeID, g)
	}
	return nil
}

func (c *Compiler) appendNodeInteractionsAndStates(ctx stdctx.Context, projectID, pageID, nodeID string, g *gathered) error {
	var (
		rows *sql.Rows
		err  error
	)
	if pageID != "" {
		rows, err = c.db.QueryContext(ctx, `
			SELECT i.id, i.node_id, i.event, i.effect_type, COALESCE(i.target, ''), COALESCE(i.spec_json, '{}')
			FROM ui_interactions i
			JOIN ui_nodes n ON n.id = i.node_id AND n.project_id = i.project_id
			WHERE i.project_id = ? AND n.page_id = ? ORDER BY i.id ASC`, projectID, pageID)
	} else {
		rows, err = c.db.QueryContext(ctx, `
			SELECT i.id, i.node_id, i.event, i.effect_type, COALESCE(i.target, ''), COALESCE(i.spec_json, '{}')
			FROM ui_interactions i
			WHERE i.project_id = ? AND i.node_id = ? ORDER BY i.id ASC`, projectID, nodeID)
	}
	if err != nil {
		return db.MapError(err)
	}
	for rows.Next() {
		var id, nid, event, effect, target, specRaw string
		if err := rows.Scan(&id, &nid, &event, &effect, &target, &specRaw); err != nil {
			rows.Close()
			return db.MapError(err)
		}
		g.uiSpecs = append(g.uiSpecs, UISpecification{
			Kind: "interaction", ID: id, NodeID: nid, Event: event, EffectType: effect,
			Target: target, Spec: parseObject(specRaw),
		})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return db.MapError(err)
	}
	rows.Close()

	if pageID != "" {
		rows, err = c.db.QueryContext(ctx, `
			SELECT s.id, s.node_id, s.state, COALESCE(s.spec_json, '{}')
			FROM ui_states s
			JOIN ui_nodes n ON n.id = s.node_id AND n.project_id = s.project_id
			WHERE s.project_id = ? AND n.page_id = ? ORDER BY s.id ASC`, projectID, pageID)
	} else {
		rows, err = c.db.QueryContext(ctx, `
			SELECT s.id, s.node_id, s.state, COALESCE(s.spec_json, '{}')
			FROM ui_states s
			WHERE s.project_id = ? AND s.node_id = ? ORDER BY s.id ASC`, projectID, nodeID)
	}
	if err != nil {
		return db.MapError(err)
	}
	for rows.Next() {
		var id, nid, state, specRaw string
		if err := rows.Scan(&id, &nid, &state, &specRaw); err != nil {
			rows.Close()
			return db.MapError(err)
		}
		g.uiSpecs = append(g.uiSpecs, UISpecification{
			Kind: "state", ID: id, NodeID: nid, State: state, Spec: parseObject(specRaw),
		})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return db.MapError(err)
	}
	rows.Close()
	return nil
}

func (c *Compiler) gatherDecisions(ctx stdctx.Context, g *gathered) error {
	rows, err := c.db.QueryContext(ctx, `
		SELECT id, decision_code, title, COALESCE(description, ''), COALESCE(rationale, ''),
		       COALESCE(alternatives_json, '[]'), status, version,
		       COALESCE(approved_at, ''), COALESCE(locked_at, '')
		FROM architecture_decisions
		WHERE project_id = ? AND status IN ('approved', 'locked')
		ORDER BY CASE status WHEN 'locked' THEN 0 ELSE 1 END, decision_code ASC, id ASC`, g.project.ID)
	if err != nil {
		return db.MapError(err)
	}
	defer rows.Close()
	var decisions []DecisionRef
	for rows.Next() {
		var d DecisionRef
		var altsRaw string
		if err := rows.Scan(&d.ID, &d.Code, &d.Title, &d.Description, &d.Rationale, &altsRaw, &d.Status, &d.Version, &d.ApprovedAt, &d.LockedAt); err != nil {
			return db.MapError(err)
		}
		var alts []string
		if json.Unmarshal([]byte(altsRaw), &alts) == nil && len(alts) > 0 {
			d.Alternatives = alts
		}
		d.Locked = d.Status == "locked"
		decisions = append(decisions, d)
	}
	if err := rows.Err(); err != nil {
		return db.MapError(err)
	}
	if len(decisions) == 0 {
		g.unknowns = append(g.unknowns, "architecture: belum ada keputusan arsitektur approved/locked.")
		return nil
	}
	for _, d := range decisions {
		if d.Locked {
			g.lockedDecisions = append(g.lockedDecisions, d)
		} else {
			g.approvedDecisions = append(g.approvedDecisions, d)
		}
	}
	return nil
}

func (c *Compiler) gatherIdeaAndConstraints(ctx stdctx.Context, g *gathered) error {
	var what, problem, solution, outcome, desc, targetUsers, scope, outOfScope, constraints string
	err := c.db.QueryRowContext(ctx, `
		SELECT COALESCE(what_to_build, ''), COALESCE(problem, ''), COALESCE(solution, ''),
		       COALESCE(expected_outcome, ''), COALESCE(description, ''), COALESCE(target_users, ''),
		       COALESCE(scope, ''), COALESCE(out_of_scope, ''), COALESCE(constraints, '')
		FROM project_ideas WHERE project_id = ?`, g.project.ID).
		Scan(&what, &problem, &solution, &outcome, &desc, &targetUsers, &scope, &outOfScope, &constraints)
	if errors.Is(err, sql.ErrNoRows) {
		g.unknowns = append(g.unknowns, "idea: data The Idea belum diisi.")
	} else if err != nil {
		return db.MapError(err)
	} else {
		idea := &IdeaRef{
			WhatToBuild:     strings.TrimSpace(what),
			Problem:         strings.TrimSpace(problem),
			Solution:        strings.TrimSpace(solution),
			ExpectedOutcome: strings.TrimSpace(outcome),
			TargetUsers:     strings.TrimSpace(targetUsers),
			Scope:           strings.TrimSpace(scope),
			OutOfScope:      strings.TrimSpace(outOfScope),
			Constraints:     strings.TrimSpace(constraints),
		}
		if idea.WhatToBuild != "" || idea.Problem != "" || idea.Solution != "" || idea.ExpectedOutcome != "" ||
			idea.TargetUsers != "" || idea.Scope != "" || idea.OutOfScope != "" || idea.Constraints != "" {
			g.idea = idea
		} else {
			g.unknowns = append(g.unknowns, "idea: data The Idea masih kosong.")
		}
	}

	seen := map[string]bool{}
	addConstraint := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			return
		}
		seen[s] = true
		g.constraints = append(g.constraints, s)
	}
	for _, line := range strings.Split(strings.ReplaceAll(constraints, "\r\n", "\n"), "\n") {
		addConstraint(line)
	}
	rows, err := c.db.QueryContext(ctx, `
		SELECT title, COALESCE(description, '') FROM requirements
		WHERE project_id = ? AND status = 'approved' AND kind = 'constraint'
		ORDER BY created_at ASC, id ASC`, g.project.ID)
	if err != nil {
		return db.MapError(err)
	}
	for rows.Next() {
		var title, description string
		if err := rows.Scan(&title, &description); err != nil {
			rows.Close()
			return db.MapError(err)
		}
		title = strings.TrimSpace(title)
		description = strings.TrimSpace(description)
		if title != "" && description != "" {
			addConstraint(title + ": " + description)
		} else {
			addConstraint(title)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return db.MapError(err)
	}
	rows.Close()
	return nil
}

func (c *Compiler) gatherRequirements(ctx stdctx.Context, g *gathered) error {
	rows, err := c.db.QueryContext(ctx, `
		SELECT id, title, COALESCE(description, ''), kind, version
		FROM requirements WHERE project_id = ? AND status = 'approved'
		ORDER BY created_at ASC, id ASC`, g.project.ID)
	if err != nil {
		return db.MapError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var r RequirementRef
		if err := rows.Scan(&r.ID, &r.Title, &r.Description, &r.Kind, &r.Version); err != nil {
			return db.MapError(err)
		}
		g.requirements = append(g.requirements, r)
	}
	if err := rows.Err(); err != nil {
		return db.MapError(err)
	}
	if len(g.requirements) == 0 {
		g.unknowns = append(g.unknowns, "requirements: belum ada requirement berstatus approved.")
	}
	return nil
}

func (c *Compiler) gatherAcceptanceCriteria(ctx stdctx.Context, g *gathered) error {
	rows, err := c.db.QueryContext(ctx, `
		SELECT id, COALESCE(requirement_id, ''), COALESCE(story_id, ''),
		       COALESCE(given_text, ''), COALESCE(when_text, ''), COALESCE(then_text, '')
		FROM acceptance_criteria WHERE project_id = ? AND status = 'approved'
		ORDER BY created_at ASC, id ASC`, g.project.ID)
	if err != nil {
		return db.MapError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var ac AcceptanceCriterion
		if err := rows.Scan(&ac.ID, &ac.RequirementID, &ac.StoryID, &ac.Given, &ac.When, &ac.Then); err != nil {
			return db.MapError(err)
		}
		g.acceptanceCriteria = append(g.acceptanceCriteria, ac)
	}
	if err := rows.Err(); err != nil {
		return db.MapError(err)
	}
	if len(g.acceptanceCriteria) == 0 {
		g.unknowns = append(g.unknowns, "acceptance_criteria: belum ada acceptance criterion approved.")
	}
	return nil
}

func (c *Compiler) gatherTokens(ctx stdctx.Context, g *gathered) error {
	rows, err := c.db.QueryContext(ctx, `
		SELECT id, category, token_key, value, COALESCE(notes, '')
		FROM design_tokens WHERE project_id = ? ORDER BY category ASC, token_key ASC`, g.project.ID)
	if err != nil {
		return db.MapError(err)
	}
	defer rows.Close()
	var tokens []TokenRef
	for rows.Next() {
		var t TokenRef
		if err := rows.Scan(&t.ID, &t.Category, &t.Key, &t.Value, &t.Notes); err != nil {
			return db.MapError(err)
		}
		tokens = append(tokens, t)
	}
	if err := rows.Err(); err != nil {
		return db.MapError(err)
	}
	if len(tokens) == 0 {
		g.unknowns = append(g.unknowns, "design_system: belum ada design token.")
		return nil
	}
	g.designSystem = &DesignSystem{Tokens: tokens}
	return nil
}

func parseObject(raw string) map[string]any {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(raw), &obj); err != nil || len(obj) == 0 {
		return nil
	}
	return obj
}

func parseArray(raw string) []any {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var arr []any
	if err := json.Unmarshal([]byte(raw), &arr); err != nil || len(arr) == 0 {
		return nil
	}
	return arr
}

func (c *Compiler) gatherBindings(ctx stdctx.Context, g *gathered) error {
	related := g.selection != nil
	pageID := ""
	nodeID := ""
	if g.selection != nil {
		pageID = g.selection.PageID
		if g.selection.Node != nil {
			nodeID = g.selection.Node.ID
		}
	}
	var (
		rows *sql.Rows
		err  error
	)
	if related {
		rows, err = c.db.QueryContext(ctx, `
			SELECT b.id, b.node_id, COALESCE(n.node_key, ''), COALESCE(e.id, ''),
			       COALESCE(e.method, ''), COALESCE(e.route, ''), b.status,
			       COALESCE(b.request_schema_json, '{}'), COALESCE(b.response_schema_json, '{}'),
			       COALESCE(b.db_mapping_json, '{}'), COALESCE(b.validation_json, '[]'),
			       COALESCE(b.error_handling_json, '{}')
			FROM backend_bindings b
			JOIN ui_nodes n ON n.id = b.node_id AND n.project_id = b.project_id
			LEFT JOIN api_endpoints e ON e.id = b.endpoint_id AND e.project_id = b.project_id
			WHERE b.project_id = ? AND (n.page_id = ? OR b.node_id = ?)
			ORDER BY b.id ASC`, g.project.ID, pageID, nodeID)
	} else {
		rows, err = c.db.QueryContext(ctx, `
			SELECT b.id, b.node_id, COALESCE(n.node_key, ''), COALESCE(e.id, ''),
			       COALESCE(e.method, ''), COALESCE(e.route, ''), b.status,
			       COALESCE(b.request_schema_json, '{}'), COALESCE(b.response_schema_json, '{}'),
			       COALESCE(b.db_mapping_json, '{}'), COALESCE(b.validation_json, '[]'),
			       COALESCE(b.error_handling_json, '{}')
			FROM backend_bindings b
			LEFT JOIN ui_nodes n ON n.id = b.node_id AND n.project_id = b.project_id
			LEFT JOIN api_endpoints e ON e.id = b.endpoint_id AND e.project_id = b.project_id
			WHERE b.project_id = ?
			ORDER BY b.id ASC`, g.project.ID)
	}
	if err != nil {
		return db.MapError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var b BindingRef
		var reqRaw, respRaw, dbRaw, valRaw, errRaw string
		if err := rows.Scan(&b.ID, &b.NodeID, &b.NodeKey, &b.EndpointID, &b.Method, &b.Route, &b.Status,
			&reqRaw, &respRaw, &dbRaw, &valRaw, &errRaw); err != nil {
			return db.MapError(err)
		}
		b.Locked = b.Status == "locked"
		b.RequestSchema = parseObject(reqRaw)
		b.ResponseSchema = parseObject(respRaw)
		b.DBMapping = parseObject(dbRaw)
		b.Validation = parseArray(valRaw)
		b.ErrorHandling = parseObject(errRaw)
		g.bindings = append(g.bindings, b)
	}
	if err := rows.Err(); err != nil {
		return db.MapError(err)
	}
	g.bindingsRelated = related
	if related && len(g.bindings) == 0 {
		g.unknowns = append(g.unknowns, "backend_bindings: belum ada binding backend terkait node/halaman terpilih.")
	}
	return nil
}

func (c *Compiler) gatherValidationRules(ctx stdctx.Context, g *gathered) error {
	bindingIDs := map[string]bool{}
	endpointIDs := map[string]bool{}
	for _, b := range g.bindings {
		if b.ID != "" {
			bindingIDs[b.ID] = true
		}
		if b.EndpointID != "" {
			endpointIDs[b.EndpointID] = true
		}
	}
	filter := len(g.bindings) > 0
	rows, err := c.db.QueryContext(ctx, `
		SELECT id, COALESCE(binding_id, ''), COALESCE(endpoint_id, ''), field, rule,
		       COALESCE(value, ''), COALESCE(message, '')
		FROM validation_rules WHERE project_id = ? ORDER BY created_at ASC, id ASC`, g.project.ID)
	if err != nil {
		return db.MapError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var r ValidationRuleRef
		if err := rows.Scan(&r.ID, &r.BindingID, &r.EndpointID, &r.Field, &r.Rule, &r.Value, &r.Message); err != nil {
			return db.MapError(err)
		}
		if filter && !bindingIDs[r.BindingID] && !endpointIDs[r.EndpointID] {
			continue
		}
		g.validationRules = append(g.validationRules, r)
	}
	return rows.Err()
}

func relevanceTokens(pageName, route string, nodeKeys []string, selectedNodeKey string) map[string]bool {
	tokens := map[string]bool{}
	addParts := func(text string) {
		lower := strings.ToLower(text)
		var b strings.Builder
		flush := func() {
			if b.Len() >= 3 {
				tokens[b.String()] = true
			}
			b.Reset()
		}
		for _, r := range lower {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				b.WriteRune(r)
			} else {
				flush()
			}
		}
		flush()
	}
	addParts(pageName)
	addParts(route)
	for _, k := range nodeKeys {
		addParts(k)
	}
	if selectedNodeKey != "" {
		addParts(selectedNodeKey)
	}
	return tokens
}

// isSecretSourcePath melaporkan path file rahasia yang tidak boleh dikirim ke
// provider AI (aturan sama dengan denylist digest fitur Convert).
func isSecretSourcePath(relPath string) bool {
	p := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(relPath), `\`, `/`))
	if p == "" {
		return true
	}
	segs := strings.Split(p, "/")
	if segs[0] == ".git" {
		return true
	}
	base := segs[len(segs)-1]
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return true
	}
	for _, suf := range []string{".pem", ".key", ".p12", ".pfx", ".jks", ".keystore", ".secret"} {
		if strings.HasSuffix(base, suf) {
			return true
		}
	}
	if strings.HasPrefix(base, "id_rsa") || strings.HasPrefix(base, "id_ed25519") {
		return true
	}
	if strings.Contains(base, "credential") || strings.Contains(base, "secret") {
		return true
	}
	switch base {
	case ".npmrc", ".netrc", ".pypirc":
		return true
	}
	if strings.HasPrefix(base, "service-account") && strings.HasSuffix(base, ".json") {
		return true
	}
	return false
}

func safeRelPath(rel string) (string, bool) {
	cleaned := filepath.Clean(filepath.FromSlash(strings.TrimSpace(rel)))
	if cleaned == "" || cleaned == "." {
		return "", false
	}
	if filepath.IsAbs(cleaned) {
		return "", false
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return "", false
	}
	return cleaned, true
}

func (c *Compiler) gatherSourceFiles(ctx stdctx.Context, g *gathered) error {
	var folder string
	err := c.db.QueryRowContext(ctx,
		`SELECT path FROM project_folders WHERE project_id = ? AND is_active = 1 LIMIT 1`, g.project.ID).Scan(&folder)
	if errors.Is(err, sql.ErrNoRows) {
		g.unknowns = append(g.unknowns, "source_context: folder workspace proyek belum terhubung.")
		return nil
	}
	if err != nil {
		return db.MapError(err)
	}

	gitStatus, hasGit, gerr := c.readGitStatus(ctx, folder)
	if gerr != nil {
		g.unknowns = append(g.unknowns, "source_context.git_status: gagal membaca status Git.")
	} else if !hasGit {
		g.unknowns = append(g.unknowns, "source_context.git_status: folder proyek bukan repositori Git.")
	} else {
		g.gitStatus = gitStatus
	}

	rows, err := c.db.QueryContext(ctx,
		`SELECT rel_path FROM file_index WHERE project_id = ? ORDER BY rel_path ASC`, g.project.ID)
	if err != nil {
		return db.MapError(err)
	}
	var relPaths []string
	for rows.Next() {
		var rel string
		if err := rows.Scan(&rel); err != nil {
			rows.Close()
			return db.MapError(err)
		}
		relPaths = append(relPaths, rel)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return db.MapError(err)
	}
	rows.Close()
	if len(relPaths) == 0 {
		g.unknowns = append(g.unknowns, "source_context: belum ada file terindeks.")
		return nil
	}

	var selectedNodeKey string
	if g.selection != nil && g.selection.Node != nil {
		selectedNodeKey = g.selection.Node.NodeKey
	}
	tokens := relevanceTokens(g.pageName, g.pageRoute, g.pageNodeKeys, selectedNodeKey)
	maxFileBytes := c.maxFileBytes
	if maxFileBytes <= 0 {
		maxFileBytes = maxFileBytesDefault
	}
	maxTotal := c.maxTotalSourceBytes
	if maxTotal <= 0 {
		maxTotal = maxTotalSourceBytes
	}
	maxFiles := c.maxSourceFiles
	if maxFiles <= 0 {
		maxFiles = maxSourceFiles
	}
	usedTotal := 0
	resolvedFolder, rerr := fspath.ResolveReal(folder)
	if rerr != nil {
		g.unknowns = append(g.unknowns, "source_context: folder workspace tidak dapat diresolusi.")
		return nil
	}

	for _, rel := range relPaths {
		cleaned, safe := safeRelPath(rel)
		if !safe {
			g.unknowns = append(g.unknowns, "source_context: path file di luar folder workspace diabaikan: "+rel)
			continue
		}
		// File rahasia (.env, kunci, kredensial, isi .git) tidak pernah boleh
		// masuk prompt AI — dilewati diam-diam tanpa menyebut path di konteks.
		if isSecretSourcePath(rel) {
			continue
		}
		if len(tokens) > 0 {
			lower := strings.ToLower(filepath.ToSlash(rel))
			matched := false
			for tok := range tokens {
				if strings.Contains(lower, tok) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		if len(g.sourceFiles) >= maxFiles {
			g.omitted = append(g.omitted, OmittedItem{Section: "source_context.files", Reason: "size_limit", Item: rel})
			continue
		}
		full := filepath.Join(folder, cleaned)
		info, lerr := os.Lstat(full)
		if lerr != nil {
			g.unknowns = append(g.unknowns, "source_context: file tidak dapat dibaca: "+rel)
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			g.unknowns = append(g.unknowns, "source_context: file dilewati (bukan file biasa): "+rel)
			continue
		}
		// Resolusi symlink/junction pada komponen induk juga: target akhir wajib
		// berada di dalam folder workspace yang sudah diresolusi.
		resolvedFull, evalErr := fspath.ResolveReal(full)
		if evalErr != nil {
			g.unknowns = append(g.unknowns, "source_context: path file di luar folder workspace diabaikan (tidak dapat diresolusi): "+rel)
			continue
		}
		relToRoot, relErr := filepath.Rel(resolvedFolder, resolvedFull)
		if relErr != nil || relToRoot == "." || relToRoot == ".." ||
			strings.HasPrefix(relToRoot, ".."+string(filepath.Separator)) || filepath.IsAbs(relToRoot) {
			g.unknowns = append(g.unknowns, "source_context: path file di luar folder workspace diabaikan: "+rel)
			continue
		}
		targetInfo, statErr := os.Stat(resolvedFull)
		if statErr != nil || !targetInfo.Mode().IsRegular() {
			g.unknowns = append(g.unknowns, "source_context: file dilewati (bukan file biasa): "+rel)
			continue
		}
		f, oerr := os.Open(resolvedFull)
		if oerr != nil {
			g.unknowns = append(g.unknowns, "source_context: file tidak dapat dibaca: "+rel)
			continue
		}
		data, rerr := io.ReadAll(io.LimitReader(f, int64(maxFileBytes)+1))
		_ = f.Close()
		if rerr != nil {
			g.unknowns = append(g.unknowns, "source_context: file tidak dapat dibaca: "+rel)
			continue
		}
		truncated := len(data) > maxFileBytes
		if truncated {
			data = data[:maxFileBytes]
		}
		if !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
			g.unknowns = append(g.unknowns, "source_context: file dilewati (bukan teks UTF-8): "+rel)
			continue
		}
		if len(data) > maxTotal-usedTotal {
			g.omitted = append(g.omitted, OmittedItem{Section: "source_context.files", Reason: "size_limit", Item: rel})
			continue
		}
		sum := sha256.Sum256(data)
		g.sourceFiles = append(g.sourceFiles, SourceFile{
			Path:      filepath.ToSlash(rel),
			SHA256:    hex.EncodeToString(sum[:]),
			Content:   string(data),
			Truncated: truncated,
		})
		usedTotal += len(data)
	}
	return nil
}

func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max]) + "…"
}

func (c *Compiler) gatherHistory(ctx stdctx.Context, g *gathered) error {
	h := &History{}

	rows, err := c.db.QueryContext(ctx, `
		SELECT role, content, created_at FROM architecture_chats
		WHERE project_id = ? ORDER BY created_at DESC, id DESC LIMIT ?`, g.project.ID, maxChatMessages)
	if err != nil {
		return db.MapError(err)
	}
	var chats []ChatMessage
	for rows.Next() {
		var m ChatMessage
		if err := rows.Scan(&m.Role, &m.Content, &m.CreatedAt); err != nil {
			rows.Close()
			return db.MapError(err)
		}
		m.Content = truncateRunes(m.Content, maxChatMessageLen)
		chats = append(chats, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return db.MapError(err)
	}
	rows.Close()
	for i, j := 0, len(chats)-1; i < j; i, j = i+1, j-1 {
		chats[i], chats[j] = chats[j], chats[i]
	}
	if len(chats) > 0 {
		h.ChatMessages = chats
	}

	errRows, err := c.db.QueryContext(ctx, `
		SELECT id, severity, source, COALESCE(node_key, ''), message, created_at
		FROM debug_logs WHERE project_id = ? AND resolution_status = 'open'
		ORDER BY created_at DESC, id DESC LIMIT ?`, g.project.ID, maxOpenErrors)
	if err != nil {
		return db.MapError(err)
	}
	for errRows.Next() {
		var e ErrorRef
		if err := errRows.Scan(&e.ID, &e.Severity, &e.Source, &e.NodeKey, &e.Message, &e.CreatedAt); err != nil {
			errRows.Close()
			return db.MapError(err)
		}
		e.Message = truncateRunes(e.Message, maxErrorHistoryLen)
		h.OpenErrors = append(h.OpenErrors, e)
	}
	if err := errRows.Err(); err != nil {
		errRows.Close()
		return db.MapError(err)
	}
	errRows.Close()

	taskRows, err := c.db.QueryContext(ctx, `
		SELECT id, task_type, status, COALESCE(instruction, ''), created_at
		FROM ai_tasks WHERE project_id = ?
		ORDER BY created_at DESC, id DESC LIMIT ?`, g.project.ID, maxRecentTasks)
	if err != nil {
		return db.MapError(err)
	}
	for taskRows.Next() {
		var t HistoryTaskRef
		if err := taskRows.Scan(&t.ID, &t.TaskType, &t.Status, &t.Instruction, &t.CreatedAt); err != nil {
			taskRows.Close()
			return db.MapError(err)
		}
		t.Instruction = truncateRunes(t.Instruction, maxTaskInstruction)
		h.RecentTasks = append(h.RecentTasks, t)
	}
	if err := taskRows.Err(); err != nil {
		taskRows.Close()
		return db.MapError(err)
	}
	taskRows.Close()

	if len(h.ChatMessages) > 0 || len(h.OpenErrors) > 0 || len(h.RecentTasks) > 0 {
		g.history = h
	}
	return nil
}
