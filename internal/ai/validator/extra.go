package validator

import (
	"context"
	"database/sql"
	"encoding/json"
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

func (c *checkContext) componentExists(componentKey string) (bool, error) {
	if !c.dbReady() {
		return true, nil
	}
	var one int
	err := c.d.QueryRowContext(c.ctx,
		`SELECT 1 FROM design_components WHERE project_id = ? AND component_key = ?`,
		c.projectID, componentKey).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, db.MapError(err)
	}
	return true, nil
}

func (c *checkContext) endpointRouteExists(method, route string) (bool, error) {
	if !c.dbReady() {
		return false, nil
	}
	var one int
	err := c.d.QueryRowContext(c.ctx,
		`SELECT 1 FROM api_endpoints WHERE project_id = ? AND method = ? AND route = ?`,
		c.projectID, method, route).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, db.MapError(err)
	}
	return true, nil
}

func (c *checkContext) nodeKeyExists(nodeKey string) (bool, error) {
	if !c.dbReady() {
		return true, nil
	}
	var one int
	err := c.d.QueryRowContext(c.ctx,
		`SELECT 1 FROM ui_nodes WHERE project_id = ? AND node_key = ?`, c.projectID, nodeKey).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, db.MapError(err)
	}
	return true, nil
}

func (c *checkContext) loadLockedDecisions() error {
	c.locked = map[string]bool{}
	for _, id := range c.extra.LockedDecisionIDs {
		if id = strings.TrimSpace(id); id != "" {
			c.locked[id] = true
		}
	}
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
	case "ux_suggestion":
		err = c.checkUXSuggestion(data)
	case "binding_draft":
		err = c.checkBindingDraft(data)
	case "error_fix":
		err = c.checkErrorFix(data)
	case "context", "agent_plan":
		// Hanya validasi schema.
	default:
		if strings.HasPrefix(schemaName, "convert_") {
			err = c.checkConvertPointers(data)
		}
	}
	if err != nil {
		return nil, err
	}
	return c.issues, nil
}

// checkConvertPointers memvalidasi seluruh objek `pointers` pada output
// schema convert_*: path relatif aman yang benar-benar ada di file_index
// proyek, rentang baris masuk akal, dan total pointer dibatasi.
func (c *checkContext) checkConvertPointers(data map[string]any) error {
	const maxConvertPointers = 300
	total := 0
	var walk func(path string, v any) error
	walk = func(path string, v any) error {
		switch t := v.(type) {
		case map[string]any:
			for k, val := range t {
				child := path + "." + k
				if path == "" {
					child = k
				}
				if k == "pointers" {
					list, ok := val.([]any)
					if !ok {
						continue
					}
					for i, item := range list {
						loc := fmt.Sprintf("%s[%d]", child, i)
						total++
						if total > maxConvertPointers {
							c.add(loc, "jumlah pointer melebihi batas 300")
							continue
						}
						m, ok := item.(map[string]any)
						if !ok {
							c.add(loc, "pointer harus berupa objek")
							continue
						}
						if err := c.checkConvertPointer(loc, m); err != nil {
							return err
						}
					}
					continue
				}
				if err := walk(child, val); err != nil {
					return err
				}
			}
		case []any:
			for i, item := range t {
				if err := walk(fmt.Sprintf("%s[%d]", path, i), item); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk("", data)
}

func (c *checkContext) checkConvertPointer(loc string, p map[string]any) error {
	rel, _ := p["path"].(string)
	if !validPointerRelPath(rel) {
		c.add(loc+".path", "path pointer harus relatif tanpa segmen kosong, '.' atau '..'")
		return nil
	}
	if hasDotGitSegment(rel) {
		c.add(loc+".path", "pointer tidak boleh menunjuk isi .git")
		return nil
	}
	start, okStart := jsonNumberInt(p["lineStart"])
	end, okEnd := jsonNumberInt(p["lineEnd"])
	if !okStart || !okEnd || start < 0 || end < 0 {
		c.add(loc+".lineStart", "nomor baris pointer tidak valid")
		return nil
	}
	if end > 0 && end < start {
		c.add(loc+".lineEnd", "lineEnd harus >= lineStart")
		return nil
	}
	if s, _ := p["symbol"].(string); len(s) > maxConvertPointerTextLen {
		c.add(loc+".symbol", "symbol terlalu panjang")
	}
	if s, _ := p["note"].(string); len(s) > maxConvertPointerTextLen {
		c.add(loc+".note", "catatan pointer terlalu panjang")
	}
	if !c.dbReady() {
		return nil
	}
	var one int
	err := c.d.QueryRowContext(c.ctx,
		`SELECT 1 FROM file_index WHERE project_id = ? AND rel_path = ?`, c.projectID, rel).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		c.add(loc+".path", "file pointer tidak ada di indeks file proyek: "+rel)
		return nil
	}
	if err != nil {
		return db.MapError(err)
	}
	return nil
}

const (
	maxConvertPointerPathLen = 500
	maxConvertPointerTextLen = 200
)

// validPointerRelPath memeriksa struktur path relatif pointer secara aman
// tanpa membatasi karakter nama file yang sah (spasi, kurung, unicode, dll.).
// Path hanya dibandingkan dengan file_index, tidak pernah dipakai untuk akses
// filesystem. Aturan: relatif (tanpa '/' awal, '\' atau ':'), tanpa karakter
// kontrol, tiap segmen tidak kosong/'.'/'..', panjang <= 500.
func validPointerRelPath(rel string) bool {
	if rel == "" || len(rel) > maxConvertPointerPathLen || strings.HasPrefix(rel, "/") {
		return false
	}
	if strings.ContainsAny(rel, "\\:") {
		return false
	}
	for _, r := range rel {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func hasDotGitSegment(rel string) bool {
	for _, seg := range strings.Split(rel, "/") {
		if strings.EqualFold(seg, ".git") {
			return true
		}
	}
	return false
}

// jsonNumberInt membaca angka JSON (json.Number/int/float64) menjadi int;
// nilai absen/tidak valid → (0, false).
func jsonNumberInt(v any) (int, bool) {
	switch n := v.(type) {
	case json.Number:
		i, err := n.Int64()
		if err != nil {
			f, ferr := n.Float64()
			if ferr != nil || f != float64(int(f)) {
				return 0, false
			}
			return int(f), true
		}
		return int(i), true
	case int:
		return n, true
	case float64:
		if n != float64(int(n)) {
			return 0, false
		}
		return int(n), true
	case nil:
		return 0, true
	default:
		return 0, false
	}
}

// checkRequirementDraft: output The Idea (requirements/user_stories/
// acceptance_criteria/missing/risks/document) tidak merujuk entitas DB secara
// langsung; validasi bentuk ditangani JSON Schema dan penyimpanan draft
// dilakukan fitur (bukan validator).
func (c *checkContext) checkRequirementDraft(_ map[string]any) error {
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
		if status, _ := m["status"].(string); status != "" && status != "draft" {
			c.add(fmt.Sprintf("decisions[%d].status", i),
				"keputusan hasil AI harus berstatus draft; AI tidak boleh membuat/mengubah keputusan approved atau locked.")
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
	components, _ := data["components"].([]any)
	for i, raw := range components {
		m, _ := raw.(map[string]any)
		key, _ := m["component_key"].(string)
		key = strings.TrimSpace(key)
		if newKey, _ := m["new_component_key"].(string); strings.TrimSpace(newKey) != "" &&
			strings.TrimSpace(newKey) != key {
			c.add(fmt.Sprintf("components[%d].new_component_key", i),
				"component_key tidak boleh diubah AI; ID komponen stabil.")
		}
		if action, _ := m["action"].(string); action != "" && action != "update" {
			c.add(fmt.Sprintf("components[%d].action", i),
				"AI hanya boleh mengusulkan update komponen; key komponen baru ditetapkan sistem.")
		}
		if c.dbReady() && key != "" {
			ok, err := c.componentExists(key)
			if err != nil {
				return err
			}
			if !ok {
				c.add(fmt.Sprintf("components[%d].component_key", i), "komponen tidak ditemukan di proyek ini.")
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
	seen := map[string]bool{}
	var keys []string
	add := func(k string) {
		k = strings.TrimSpace(k)
		if k == "" || seen[k] {
			return
		}
		seen[k] = true
		keys = append(keys, k)
	}
	for _, k := range c.extra.PageNodeKeys {
		add(k)
	}
	if !c.dbReady() || pageID == "" {
		return keys, nil
	}
	rows, err := c.d.QueryContext(c.ctx,
		`SELECT node_key FROM ui_nodes WHERE project_id = ? AND page_id = ? ORDER BY node_key ASC`,
		c.projectID, pageID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, db.MapError(err)
		}
		add(k)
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
		ok, err := c.nodeKeyExists(nodeKey)
		if err != nil {
			return err
		}
		if !ok {
			c.add("node_key", "node tidak ditemukan di proyek ini.")
		}
	}
	endpointID, _ := data["endpoint_id"].(string)
	endpointID = strings.TrimSpace(endpointID)
	endpoint, _ := data["endpoint"].(map[string]any)
	if endpointID == "" && endpoint == nil {
		c.add("endpoint_id", "endpoint_id atau endpoint usulan wajib diisi.")
	}
	if endpointID != "" {
		ok, err := c.entityExists("api_endpoints", endpointID)
		if err != nil {
			return err
		}
		if !ok {
			c.add("endpoint_id", "endpoint tidak ditemukan di proyek ini.")
		}
	}
	if endpoint != nil {
		method, _ := endpoint["method"].(string)
		route, _ := endpoint["route"].(string)
		if method != "" && route != "" && c.dbReady() {
			exists, err := c.endpointRouteExists(strings.ToUpper(method), route)
			if err != nil {
				return err
			}
			if exists {
				c.add("endpoint.route", "endpoint dengan method dan route tersebut sudah ada di proyek ini.")
			}
		}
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

func (c *checkContext) checkUXSuggestion(data map[string]any) error {
	pageID, _ := data["page_id"].(string)
	pageID = strings.TrimSpace(pageID)
	pageNodes := map[string]bool{}
	pageExists := false
	if pageID != "" {
		ok, err := c.entityExists("ui_pages", pageID)
		if err != nil {
			return err
		}
		if !ok {
			c.add("page_id", "halaman tidak ditemukan di proyek ini.")
		} else {
			pageExists = true
			if c.dbReady() {
				rows, err := c.d.QueryContext(c.ctx,
					`SELECT node_key FROM ui_nodes WHERE project_id = ? AND page_id = ?`, c.projectID, pageID)
				if err != nil {
					return db.MapError(err)
				}
				for rows.Next() {
					var k string
					if err := rows.Scan(&k); err != nil {
						rows.Close()
						return db.MapError(err)
					}
					pageNodes[k] = true
				}
				if err := rows.Err(); err != nil {
					rows.Close()
					return db.MapError(err)
				}
				rows.Close()
			}
		}
	}
	checkNode := func(field, nodeKey string) error {
		if !validNodeKey(nodeKey) {
			c.add(field, "format node_key tidak valid.")
			return nil
		}
		if pageExists && c.dbReady() {
			if !pageNodes[nodeKey] {
				c.add(field, "node tidak ditemukan di halaman ini: "+nodeKey)
			}
			return nil
		}
		if c.dbReady() {
			ok, err := c.nodeKeyExists(nodeKey)
			if err != nil {
				return err
			}
			if !ok {
				c.add(field, "node tidak ditemukan di proyek ini.")
			}
		}
		return nil
	}
	if states, ok := data["states"].([]any); ok {
		for i, raw := range states {
			m, _ := raw.(map[string]any)
			key, _ := m["node_key"].(string)
			key = strings.TrimSpace(key)
			if err := checkNode(fmt.Sprintf("states[%d].node_key", i), key); err != nil {
				return err
			}
		}
	}
	if interactions, ok := data["interactions"].([]any); ok {
		for i, raw := range interactions {
			m, _ := raw.(map[string]any)
			key, _ := m["node_key"].(string)
			key = strings.TrimSpace(key)
			if err := checkNode(fmt.Sprintf("interactions[%d].node_key", i), key); err != nil {
				return err
			}
		}
	}
	if flow, ok := data["flow"].([]any); ok {
		for i, raw := range flow {
			m, _ := raw.(map[string]any)
			key, _ := m["from_node"].(string)
			key = strings.TrimSpace(key)
			if err := checkNode(fmt.Sprintf("flow[%d].from_node", i), key); err != nil {
				return err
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
			ok, err := c.nodeKeyExists(nodeKey)
			if err != nil {
				return err
			}
			if !ok {
				c.add("node_key", "node tidak ditemukan di proyek ini.")
			}
		}
	}
	return nil
}
