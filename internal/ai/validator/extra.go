package validator

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"myflow/internal/db"
)

var (
	nodeKeyRe       = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+){1,6}$`)
	nodeKeyAttrRe   = regexp.MustCompile(`(?i)data-myflow-id\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	allowedEntities = map[string]bool{
		"requirements":           true,
		"user_stories":           true,
		"architecture_decisions": true,
		"design_tokens":          true,
		"api_endpoints":          true,
		"ui_nodes":               true,
		"ui_pages":               true,
		"debug_logs":             true,
		"database_schemas":       true,
		"backend_bindings":       true,
	}
)

type checkContext struct {
	ctx       context.Context
	d         *db.DB
	projectID string
	extra     ExtraChecks
	locked    map[string]bool
	issues    []string
}

func (c *checkContext) add(path, message string) {
	c.issues = append(c.issues, path+": "+message)
}

func (c *checkContext) dbReady() bool {
	return c.d != nil && strings.TrimSpace(c.projectID) != ""
}

func (c *checkContext) entityExists(table, id string) (bool, error) {
	if !allowedEntities[table] {
		return false, fmt.Errorf("tabel referensi tidak diizinkan: %s", table)
	}
	if !c.dbReady() || strings.TrimSpace(id) == "" {
		return true, nil
	}
	var one int
	err := c.d.QueryRowContext(c.ctx,
		`SELECT 1 FROM `+table+` WHERE id = ? AND project_id = ?`, id, c.projectID).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, db.MapError(err)
	}
	return true, nil
}

func (c *checkContext) tokenExists(tokenKey string) (bool, error) {
	if !c.dbReady() {
		return false, nil
	}
	var one int
	err := c.d.QueryRowContext(c.ctx,
		`SELECT 1 FROM design_tokens WHERE project_id = ? AND token_key = ?`, c.projectID, tokenKey).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, db.MapError(err)
	}
	return true, nil
}

func (c *checkContext) loadLockedDecisions() error {
	if c.extra.LockedDecisionIDs != nil {
		c.locked = map[string]bool{}
		for _, id := range c.extra.LockedDecisionIDs {
			c.locked[strings.TrimSpace(id)] = true
		}
		return nil
	}
	c.locked = map[string]bool{}
	if !c.dbReady() {
		return nil
	}
	rows, err := c.d.QueryContext(c.ctx,
		`SELECT id FROM architecture_decisions WHERE project_id = ? AND status = 'locked'`, c.projectID)
	if err != nil {
		return db.MapError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return db.MapError(err)
		}
		c.locked[id] = true
	}
	if err := rows.Err(); err != nil {
		return db.MapError(err)
	}
	return nil
}

func runExtraChecks(ctx context.Context, schemaName string, data map[string]any, extra ExtraChecks) ([]string, error) {
	c := &checkContext{ctx: ctx, d: extra.DB, projectID: strings.TrimSpace(extra.ProjectID), extra: extra}
	if err := c.loadLockedDecisions(); err != nil {
		return nil, err
	}
	var err error
	switch schemaName {
	case "requirement_draft":
		err = c.checkRequirementDraft(data)
	case "decision_extraction":
		err = c.checkDecisionExtraction(data)
	case "design_tokens_patch":
		err = c.checkDesignTokensPatch(data)
	case "ui_page_generation":
		err = c.checkUIPageGeneration(data)
	case "binding_draft":
		err = c.checkBindingDraft(data)
	case "error_fix":
		err = c.checkErrorFix(data)
	case "context", "agent_plan":
		// Hanya validasi schema.
	}
	if err != nil {
		return nil, err
	}
	return c.issues, nil
}

func (c *checkContext) checkRequirementDraft(data map[string]any) error {
	if id, _ := data["requirement_id"].(string); strings.TrimSpace(id) != "" {
		ok, err := c.entityExists("requirements", id)
		if err != nil {
			return err
		}
		if !ok {
			c.add("requirement_id", "requirement tidak ditemukan di proyek ini.")
		}
	}
	return nil
}

func (c *checkContext) checkDecisionExtraction(data map[string]any) error {
	list, _ := data["decisions"].([]any)
	for i, raw := range list {
		m, _ := raw.(map[string]any)
		action, _ := m["action"].(string)
		if action == "" {
			action = "create"
		}
		target, _ := m["target_decision_id"].(string)
		target = strings.TrimSpace(target)
		path := fmt.Sprintf("decisions[%d].target_decision_id", i)
		if (action == "update" || action == "supersede") && target == "" {
			c.add(path, "target_decision_id wajib untuk action "+action+".")
			continue
		}
		if target == "" {
			continue
		}
		ok, err := c.entityExists("architecture_decisions", target)
		if err != nil {
			return err
		}
		if !ok {
			c.add(path, "keputusan arsitektur tidak ditemukan di proyek ini.")
			continue
		}
		if c.locked[target] && (action == "update" || action == "supersede") {
			c.add(path, fmt.Sprintf("keputusan locked (%s) tidak boleh diubah tanpa unlock.", target))
		}
	}
	return nil
}

func (c *checkContext) checkDesignTokensPatch(data map[string]any) error {
	patches, _ := data["patches"].([]any)
	for i, raw := range patches {
		m, _ := raw.(map[string]any)
		action, _ := m["action"].(string)
		key, _ := m["token_key"].(string)
		key = strings.TrimSpace(key)
		path := fmt.Sprintf("patches[%d].token_key", i)
		if c.dbReady() && key != "" {
			exists, err := c.tokenExists(key)
			if err != nil {
				return err
			}
			switch action {
			case "create":
				if exists {
					c.add(path, "token_key sudah ada di proyek ini.")
				}
				if _, ok := m["category"].(string); !ok {
					c.add(fmt.Sprintf("patches[%d].category", i), "category wajib untuk action create.")
				}
				if _, ok := m["value"].(string); !ok {
					c.add(fmt.Sprintf("patches[%d].value", i), "value wajib untuk action create.")
				}
			case "update", "delete":
				if !exists {
					c.add(path, "token tidak ditemukan di proyek ini.")
				}
			}
		}
	}
	return nil
}

func validNodeKey(key string) bool {
	return len(key) <= 64 && nodeKeyRe.MatchString(key)
}

func extractNodeKeys(html string) ([]string, []string) {
	matches := nodeKeyAttrRe.FindAllStringSubmatch(html, -1)
	seen := map[string]bool{}
	var keys []string
	var duplicates []string
	for _, m := range matches {
		key := m[1]
		if key == "" {
			key = m[2]
		}
		if seen[key] {
			duplicates = append(duplicates, key)
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	return keys, duplicates
}

func stringSet(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" {
			set[v] = true
		}
	}
	return set
}

func (c *checkContext) pageNodeKeys(pageID string) ([]string, error) {
	if c.extra.PageNodeKeys != nil {
		out := make([]string, 0, len(c.extra.PageNodeKeys))
		out = append(out, c.extra.PageNodeKeys...)
		return out, nil
	}
	if !c.dbReady() || pageID == "" {
		return nil, nil
	}
	rows, err := c.d.QueryContext(c.ctx,
		`SELECT node_key FROM ui_nodes WHERE project_id = ? AND page_id = ? ORDER BY node_key ASC`,
		c.projectID, pageID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, db.MapError(err)
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return keys, nil
}

func (c *checkContext) nodeKeyUsedElsewhere(key, pageID string) (bool, error) {
	if !c.dbReady() {
		return false, nil
	}
	var one int
	var err error
	if pageID == "" {
		err = c.d.QueryRowContext(c.ctx,
			`SELECT 1 FROM ui_nodes WHERE project_id = ? AND node_key = ? LIMIT 1`, c.projectID, key).Scan(&one)
	} else {
		err = c.d.QueryRowContext(c.ctx,
			`SELECT 1 FROM ui_nodes WHERE project_id = ? AND node_key = ? AND page_id <> ? LIMIT 1`,
			c.projectID, key, pageID).Scan(&one)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, db.MapError(err)
	}
	return true, nil
}

func (c *checkContext) checkUIPageGeneration(data map[string]any) error {
	pageID, _ := data["page_id"].(string)
	pageID = strings.TrimSpace(pageID)
	if pageID != "" {
		ok, err := c.entityExists("ui_pages", pageID)
		if err != nil {
			return err
		}
		if !ok {
			c.add("page_id", "halaman tidak ditemukan di proyek ini.")
		}
	}

	html, _ := data["html"].(string)
	keys, dups := extractNodeKeys(html)
	for _, d := range dups {
		c.add("html", "node_key duplikat dalam HTML: "+d)
	}
	htmlKeys := map[string]bool{}
	for _, k := range keys {
		htmlKeys[k] = true
		if !validNodeKey(k) {
			c.add("html", "format node_key tidak valid (harus ^[a-z0-9]+(-[a-z0-9]+){1,6}$, maks 64 karakter): "+k)
		}
	}

	existing, err := c.pageNodeKeys(pageID)
	if err != nil {
		return err
	}
	existingSet := stringSet(existing)
	removed := map[string]bool{}
	for _, k := range c.extra.AllowedRemovedNodeKeys {
		if strings.TrimSpace(k) != "" {
			removed[strings.TrimSpace(k)] = true
		}
	}
	if rawRemoved, ok := data["removed_node_keys"].([]any); ok {
		for i, r := range rawRemoved {
			key, _ := r.(string)
			removed[strings.TrimSpace(key)] = true
			if _, exists := existingSet[key]; !exists {
				c.add(fmt.Sprintf("removed_node_keys[%d]", i), "node_key tidak ada di halaman: "+key)
			}
			if htmlKeys[key] {
				c.add(fmt.Sprintf("removed_node_keys[%d]", i), "node_key ditandai dihapus tetapi masih ada di HTML: "+key)
			}
		}
	}
	for _, ex := range existing {
		if !htmlKeys[ex] && !removed[ex] {
			c.add("html", "ID node hilang tanpa perintah eksplisit (removed_node_keys): "+ex)
		}
	}

	if c.dbReady() {
		for _, k := range keys {
			if existingSet[k] || !validNodeKey(k) {
				continue
			}
			used, err := c.nodeKeyUsedElsewhere(k, pageID)
			if err != nil {
				return err
			}
			if used {
				c.add("html", "node_key sudah dipakai di halaman lain di proyek ini: "+k)
			}
		}
	}
	return nil
}

func extractTableNames(dbMapping map[string]any) []string {
	seen := map[string]bool{}
	var out []string
	add := func(v any) {
		var name string
		switch t := v.(type) {
		case string:
			name = strings.TrimSpace(t)
		case map[string]any:
			if s, ok := t["table"].(string); ok {
				name = strings.TrimSpace(s)
			} else if s, ok := t["name"].(string); ok {
				name = strings.TrimSpace(s)
			}
		}
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	if raw, ok := dbMapping["table"]; ok {
		add(raw)
	}
	if list, ok := dbMapping["tables"].([]any); ok {
		for _, item := range list {
			add(item)
		}
	}
	return out
}

func (c *checkContext) checkBindingDraft(data map[string]any) error {
	nodeKey, _ := data["node_key"].(string)
	if !validNodeKey(nodeKey) {
		c.add("node_key", "format node_key tidak valid.")
	} else if c.dbReady() {
		var one int
		err := c.d.QueryRowContext(c.ctx,
			`SELECT 1 FROM ui_nodes WHERE project_id = ? AND node_key = ?`, c.projectID, nodeKey).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			c.add("node_key", "node tidak ditemukan di proyek ini.")
		} else if err != nil {
			return db.MapError(err)
		}
	}
	endpointID, _ := data["endpoint_id"].(string)
	ok, err := c.entityExists("api_endpoints", endpointID)
	if err != nil {
		return err
	}
	if !ok {
		c.add("endpoint_id", "endpoint tidak ditemukan di proyek ini.")
	}
	binding, _ := data["binding"].(map[string]any)
	dbMapping, _ := binding["db_mapping"].(map[string]any)
	if len(dbMapping) > 0 && c.dbReady() {
		for _, table := range extractTableNames(dbMapping) {
			var one int
			err := c.d.QueryRowContext(c.ctx,
				`SELECT 1 FROM database_schemas WHERE project_id = ? AND table_name = ?`, c.projectID, table).Scan(&one)
			if errors.Is(err, sql.ErrNoRows) {
				c.add("binding.db_mapping", "tabel database tidak ditemukan di proyek ini: "+table)
			} else if err != nil {
				return db.MapError(err)
			}
		}
	}
	return nil
}

func (c *checkContext) checkErrorFix(data map[string]any) error {
	if errorID, _ := data["error_id"].(string); strings.TrimSpace(errorID) != "" {
		ok, err := c.entityExists("debug_logs", errorID)
		if err != nil {
			return err
		}
		if !ok {
			c.add("error_id", "debug log tidak ditemukan di proyek ini.")
		}
	}
	if pageID, _ := data["page_id"].(string); strings.TrimSpace(pageID) != "" {
		ok, err := c.entityExists("ui_pages", pageID)
		if err != nil {
			return err
		}
		if !ok {
			c.add("page_id", "halaman tidak ditemukan di proyek ini.")
		}
	}
	if nodeKey, _ := data["node_key"].(string); strings.TrimSpace(nodeKey) != "" {
		if !validNodeKey(nodeKey) {
			c.add("node_key", "format node_key tidak valid.")
		} else if c.dbReady() {
			var one int
			err := c.d.QueryRowContext(c.ctx,
				`SELECT 1 FROM ui_nodes WHERE project_id = ? AND node_key = ?`, c.projectID, nodeKey).Scan(&one)
			if errors.Is(err, sql.ErrNoRows) {
				c.add("node_key", "node tidak ditemukan di proyek ini.")
			} else if err != nil {
				return db.MapError(err)
			}
		}
	}
	return nil
}
