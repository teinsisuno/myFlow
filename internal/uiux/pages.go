package uiux

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/knowledge"
)

// FlowTransition adalah satu transisi UX flow halaman:
// {from_node, event, to_page}.
type FlowTransition struct {
	FromNode string `json:"from_node"`
	Event    string `json:"event"`
	ToPage   string `json:"to_page"`
}

// Page adalah satu halaman UI proyek (tabel ui_pages).
type Page struct {
	ID                  string           `json:"id"`
	ProjectID           string           `json:"projectId"`
	Name                string           `json:"name"`
	Route               string           `json:"route"`
	Description         string           `json:"description"`
	LayoutJSON          string           `json:"layoutJson"`
	ResponsiveRulesJSON string           `json:"responsiveRulesJson"`
	UXFlow              []FlowTransition `json:"uxFlow"`
	HTML                string           `json:"html"`
	Version             int              `json:"version"`
	CreatedAt           string           `json:"createdAt"`
	UpdatedAt           string           `json:"updatedAt"`
}

// PageInput adalah input pembuatan/perubahan metadata halaman. HTML halaman
// diubah hanya lewat SavePageVersion (rekonsiliasi node).
type PageInput struct {
	Name                string           `json:"name"`
	Route               string           `json:"route"`
	Description         string           `json:"description"`
	LayoutJSON          string           `json:"layoutJson"`
	ResponsiveRulesJSON string           `json:"responsiveRulesJson"`
	UXFlow              []FlowTransition `json:"uxFlow"`
}

// Node adalah satu node UI terdaftar (tabel ui_nodes) dengan node_key stabil.
type Node struct {
	ID                 string `json:"id"`
	ProjectID          string `json:"projectId"`
	PageID             string `json:"pageId"`
	NodeKey            string `json:"nodeKey"`
	Tag                string `json:"tag"`
	Label              string `json:"label"`
	ParentID           string `json:"parentId"`
	ParentKey          string `json:"parentKey"`
	Classes            string `json:"classes"`
	TailwindClasses    string `json:"tailwindClasses"`
	PositionJSON       string `json:"positionJson"`
	SpecJSON           string `json:"specJson"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
	LastChangedVersion int    `json:"lastChangedVersion"`
}

// NodeSnapshot adalah satu baris nodes_json pada ui_versions.
type NodeSnapshot struct {
	NodeKey         string `json:"nodeKey"`
	Tag             string `json:"tag"`
	Label           string `json:"label"`
	ParentKey       string `json:"parentKey"`
	Classes         string `json:"classes"`
	TailwindClasses string `json:"tailwindClasses"`
	PositionJSON    string `json:"positionJson"`
	SpecJSON        string `json:"specJson"`
}

// NodeState adalah definisi satu state node (tabel ui_states).
type NodeState struct {
	ID        string `json:"id"`
	ProjectID string `json:"projectId"`
	NodeID    string `json:"nodeId"`
	State     string `json:"state"`
	SpecJSON  string `json:"specJson"`
	CreatedAt string `json:"createdAt"`
	UpdatedAt string `json:"updatedAt"`
}

// StateInput adalah input pembuatan/perubahan state node.
type StateInput struct {
	State    string `json:"state"`
	SpecJSON string `json:"specJson"`
}

// Interaction adalah definisi satu interaksi node (tabel ui_interactions).
type Interaction struct {
	ID         string `json:"id"`
	ProjectID  string `json:"projectId"`
	NodeID     string `json:"nodeId"`
	Event      string `json:"event"`
	EffectType string `json:"effectType"`
	Target     string `json:"target"`
	SpecJSON   string `json:"specJson"`
	CreatedAt  string `json:"createdAt"`
	UpdatedAt  string `json:"updatedAt"`
}

// InteractionInput adalah input pembuatan/perubahan interaksi node.
type InteractionInput struct {
	Event      string `json:"event"`
	EffectType string `json:"effectType"`
	Target     string `json:"target"`
	SpecJSON   string `json:"specJson"`
}

// NodeRelation adalah satu baris ui_node_relationships dilihat dari satu
// node (direction "out" bila node adalah from_node, "in" bila to_node).
type NodeRelation struct {
	ID          string `json:"id"`
	Relation    string `json:"relation"`
	FromNodeID  string `json:"fromNodeId"`
	FromNodeKey string `json:"fromNodeKey"`
	ToNodeID    string `json:"toNodeId"`
	ToNodeKey   string `json:"toNodeKey"`
	Direction   string `json:"direction"`
}

// Version adalah satu snapshot versi halaman (tabel ui_versions).
type Version struct {
	ID        string         `json:"id"`
	ProjectID string         `json:"projectId"`
	PageID    string         `json:"pageId"`
	Version   int            `json:"version"`
	HTML      string         `json:"html"`
	Nodes     []NodeSnapshot `json:"nodes"`
	Note      string         `json:"note"`
	Author    string         `json:"author"`
	CreatedAt string         `json:"createdAt"`
}

// PageDetail adalah isi lengkap halaman untuk kanvas & Inspector.
type PageDetail struct {
	Page         Page          `json:"page"`
	Nodes        []Node        `json:"nodes"`
	States       []NodeState   `json:"states"`
	Interactions []Interaction `json:"interactions"`
}

// SaveOptions mengatur penyimpanan halaman. AllowRemoveKeys menyebut node_key
// lama yang boleh dihapus walau menghilang dari HTML (penghapusan eksplisit).
type SaveOptions struct {
	AllowRemoveKeys []string `json:"allowRemoveKeys"`
}

// SaveResult adalah hasil SavePageVersion/RestorePageVersion.
type SaveResult struct {
	Page         Page     `json:"page"`
	Version      int      `json:"version"`
	HTML         string   `json:"html"`
	AssignedKeys []string `json:"assignedKeys"`
}

const pageSelect = `
	SELECT id, project_id, name, route, description, layout_json, ux_flow_json,
	       responsive_rules_json, html, version, created_at, updated_at
	FROM ui_pages`

type scanner interface {
	Scan(dest ...any) error
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func scanPage(row scanner) (Page, error) {
	var p Page
	var flowJSON string
	err := row.Scan(&p.ID, &p.ProjectID, &p.Name, &p.Route, &p.Description,
		&p.LayoutJSON, &flowJSON, &p.ResponsiveRulesJSON, &p.HTML, &p.Version,
		&p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return Page{}, err
	}
	p.UXFlow = make([]FlowTransition, 0)
	if strings.TrimSpace(flowJSON) != "" {
		_ = json.Unmarshal([]byte(flowJSON), &p.UXFlow)
		if p.UXFlow == nil {
			p.UXFlow = make([]FlowTransition, 0)
		}
	}
	if strings.TrimSpace(p.LayoutJSON) == "" {
		p.LayoutJSON = "{}"
	}
	if strings.TrimSpace(p.ResponsiveRulesJSON) == "" {
		p.ResponsiveRulesJSON = "{}"
	}
	return p, nil
}

func getPageRow(ctx context.Context, q rowQuerier, projectID, pageID string) (Page, error) {
	p, err := scanPage(q.QueryRowContext(ctx, pageSelect+` WHERE id = ? AND project_id = ?`, pageID, projectID))
	if errors.Is(err, sql.ErrNoRows) {
		return Page{}, errNotFound("Halaman")
	}
	if err != nil {
		return Page{}, db.MapError(err)
	}
	return p, nil
}

func normalizePageInput(input PageInput) (PageInput, error) {
	var out PageInput
	var err error
	if out.Name, err = requireField(input.Name, "name", maxPageNameLen); err != nil {
		return PageInput{}, err
	}
	if out.Route, err = trimField(input.Route, "route", maxPageRouteLen); err != nil {
		return PageInput{}, err
	}
	if out.Route != "" && !pageRouteRe.MatchString(out.Route) {
		return PageInput{}, errInvalidField("route", "Route hanya boleh berisi huruf, angka, /, _, -, ., {, }, dan :.")
	}
	if out.Description, err = trimField(input.Description, "description", maxPageDescLen); err != nil {
		return PageInput{}, err
	}
	if out.LayoutJSON, err = normalizeJSONObject(input.LayoutJSON, "layoutJson", maxPageJSONLen); err != nil {
		return PageInput{}, err
	}
	if out.ResponsiveRulesJSON, err = normalizeJSONObject(input.ResponsiveRulesJSON, "responsiveRulesJson", maxPageJSONLen); err != nil {
		return PageInput{}, err
	}
	out.UXFlow = make([]FlowTransition, 0, len(input.UXFlow))
	if len(input.UXFlow) > maxUXFlowLen {
		return PageInput{}, errInvalidField("uxFlow", "Terlalu banyak transisi UX flow.")
	}
	for i, tr := range input.UXFlow {
		fromNode := strings.TrimSpace(tr.FromNode)
		if len(fromNode) > maxNodeKeyLen || !nodeKeyRe.MatchString(fromNode) {
			return PageInput{}, errInvalidField("uxFlow", "from_node harus node_key valid (format §6).").WithDetail("index", i)
		}
		ev := strings.ToLower(strings.TrimSpace(tr.Event))
		if len(ev) > maxFlowEventLen || !eventRe.MatchString(ev) {
			return PageInput{}, errInvalidField("uxFlow", "event tidak valid.").WithDetail("index", i)
		}
		toPage := strings.TrimSpace(tr.ToPage)
		if len(toPage) > maxFlowToPageLen || !toPageRe.MatchString(toPage) {
			return PageInput{}, errInvalidField("uxFlow", "to_page tidak valid.").WithDetail("index", i)
		}
		out.UXFlow = append(out.UXFlow, FlowTransition{FromNode: fromNode, Event: ev, ToPage: toPage})
	}
	return out, nil
}

func marshalFlow(flow []FlowTransition) string {
	if flow == nil {
		flow = []FlowTransition{}
	}
	raw, err := json.Marshal(flow)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

// starterHTML adalah HTML kosong valid dengan layout dasar untuk halaman baru.
// Body sengaja kosong sehingga belum ada node terdaftar.
func starterHTML(name string) string {
	title := html.EscapeString(truncateRunes(strings.TrimSpace(name), maxStarterTitleLen))
	return `<!doctype html>
<html lang="id">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>` + title + `</title>
<style>
*,*::before,*::after{box-sizing:border-box}
html,body{height:100%}
body{margin:0;padding:24px;font-family:var(--font-sans,system-ui,sans-serif);font-size:14px;color:var(--color-text,#0f172a);background:var(--color-background,#f8fafc)}
main{max-width:960px;margin:0 auto}
</style>
</head>
<body>
</body>
</html>
`
}

func checkRouteUnique(ctx context.Context, q rowQuerier, projectID, route, excludeID string) error {
	if route == "" {
		return nil
	}
	var one int
	qerr := q.QueryRowContext(ctx,
		`SELECT 1 FROM ui_pages WHERE project_id = ? AND route = ? AND id <> ?`, projectID, route, excludeID).Scan(&one)
	if qerr == nil {
		return apperr.New(apperr.CodeDBConflict, "Route sudah digunakan di proyek ini.").WithDetail("field", "route")
	}
	if !errors.Is(qerr, sql.ErrNoRows) {
		return db.MapError(qerr)
	}
	return nil
}

// ListPages mengembalikan halaman proyek urut waktu dibuat.
func (s *Service) ListPages(ctx context.Context, projectID string) ([]Page, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, pageSelect+` WHERE project_id = ? ORDER BY created_at ASC, name ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]Page, 0)
	for rows.Next() {
		p, err := scanPage(rows)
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

// CreatePage membuat halaman baru dengan starter HTML kosong sebagai versi 1.
func (s *Service) CreatePage(ctx context.Context, projectID string, input PageInput) (Page, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Page{}, err
	}
	in, err := normalizePageInput(input)
	if err != nil {
		return Page{}, err
	}
	id := db.NewID()
	now := db.NowUTC()
	starter := starterHTML(in.Name)
	var created Page
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := checkRouteUnique(ctx, tx, projectID, in.Route, ""); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ui_pages(id, project_id, name, route, description, layout_json,
				ux_flow_json, responsive_rules_json, html, version, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			id, projectID, in.Name, in.Route, in.Description, in.LayoutJSON,
			marshalFlow(in.UXFlow), in.ResponsiveRulesJSON, starter, now, now); err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ui_versions(id, project_id, page_id, version, html, nodes_json, note, author, created_at)
			VALUES (?, ?, ?, 1, ?, '[]', ?, 'user', ?)`,
			db.NewID(), projectID, id, starter, defaultVersionNote, now); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "ui.page.create",
			EntityType: "ui_page",
			EntityID:   id,
			Details:    map[string]any{"name": in.Name, "route": in.Route},
		}); err != nil {
			return err
		}
		created = Page{
			ID: id, ProjectID: projectID, Name: in.Name, Route: in.Route,
			Description: in.Description, LayoutJSON: in.LayoutJSON,
			ResponsiveRulesJSON: in.ResponsiveRulesJSON, UXFlow: in.UXFlow,
			HTML: starter, Version: 1, CreatedAt: now, UpdatedAt: now,
		}
		return nil
	})
	if err != nil {
		return Page{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityUIPage, id)
	return created, nil
}

// UpdatePage mengubah metadata halaman (nama, route, deskripsi, layout,
// responsive rules, UX flow) tanpa membuat versi HTML baru.
func (s *Service) UpdatePage(ctx context.Context, projectID, pageID string, input PageInput) (Page, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return Page{}, err
	}
	in, err := normalizePageInput(input)
	if err != nil {
		return Page{}, err
	}
	var updated Page
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := getPageRow(ctx, tx, projectID, pageID)
		if err != nil {
			return err
		}
		if err := checkRouteUnique(ctx, tx, projectID, in.Route, pageID); err != nil {
			return err
		}
		now := db.NowUTC()
		if _, err := tx.ExecContext(ctx, `
			UPDATE ui_pages SET name = ?, route = ?, description = ?, layout_json = ?,
				ux_flow_json = ?, responsive_rules_json = ?, updated_at = ?
			WHERE id = ? AND project_id = ?`,
			in.Name, in.Route, in.Description, in.LayoutJSON, marshalFlow(in.UXFlow),
			in.ResponsiveRulesJSON, now, pageID, projectID); err != nil {
			return db.MapError(err)
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "ui.page.update",
			EntityType: "ui_page",
			EntityID:   pageID,
			Details:    map[string]any{"name": in.Name, "route": in.Route},
		}); err != nil {
			return err
		}
		updated = cur
		updated.Name = in.Name
		updated.Route = in.Route
		updated.Description = in.Description
		updated.LayoutJSON = in.LayoutJSON
		updated.ResponsiveRulesJSON = in.ResponsiveRulesJSON
		updated.UXFlow = in.UXFlow
		updated.UpdatedAt = now
		return nil
	})
	if err != nil {
		return Page{}, err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityUIPage, pageID)
	return updated, nil
}

// DeletePage menghapus halaman beserta node, versi, state, dan interaksinya.
func (s *Service) DeletePage(ctx context.Context, projectID, pageID string) error {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return err
	}
	var nodeIDs []string
	err := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		cur, err := getPageRow(ctx, tx, projectID, pageID)
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx,
			`SELECT id FROM ui_nodes WHERE project_id = ? AND page_id = ?`, projectID, pageID)
		if err != nil {
			return db.MapError(err)
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return db.MapError(err)
			}
			nodeIDs = append(nodeIDs, id)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return db.MapError(err)
		}
		_ = rows.Close()
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM ui_pages WHERE id = ? AND project_id = ?`, pageID, projectID); err != nil {
			return db.MapError(err)
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "ui.page.delete",
			EntityType: "ui_page",
			EntityID:   pageID,
			Details:    map[string]any{"name": cur.Name, "route": cur.Route},
		})
	})
	if err != nil {
		return err
	}
	s.refreshKnowledge(ctx, projectID, knowledge.EntityUIPage, pageID)
	for _, id := range nodeIDs {
		s.refreshKnowledge(ctx, projectID, knowledge.EntityUINode, id)
	}
	return nil
}

// GetPage mengembalikan halaman lengkap: metadata + HTML terbaru, node
// terdaftar, state, dan interaksi seluruh node halaman.
func (s *Service) GetPage(ctx context.Context, projectID, pageID string) (PageDetail, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return PageDetail{}, err
	}
	page, err := getPageRow(ctx, s.db, projectID, pageID)
	if err != nil {
		return PageDetail{}, err
	}
	nodes, err := s.listPageNodes(ctx, projectID, pageID)
	if err != nil {
		return PageDetail{}, err
	}
	lastChanged, err := loadLastChangedVersions(ctx, s.db, projectID, pageID)
	if err != nil {
		return PageDetail{}, err
	}
	for i := range nodes {
		nodes[i].LastChangedVersion = lastChanged[nodes[i].NodeKey]
	}
	states, err := s.listPageStates(ctx, projectID, pageID)
	if err != nil {
		return PageDetail{}, err
	}
	interactions, err := s.listPageInteractions(ctx, projectID, pageID)
	if err != nil {
		return PageDetail{}, err
	}
	return PageDetail{Page: page, Nodes: nodes, States: states, Interactions: interactions}, nil
}

func (s *Service) listPageNodes(ctx context.Context, projectID, pageID string) ([]Node, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT n.id, n.project_id, n.page_id, n.node_key, n.tag, n.label,
		       COALESCE(n.parent_id, ''), COALESCE(p.node_key, ''),
		       n.classes, n.tailwind_classes, n.position_json, n.spec_json,
		       n.created_at, n.updated_at
		FROM ui_nodes n
		LEFT JOIN ui_nodes p ON p.id = n.parent_id
		WHERE n.project_id = ? AND n.page_id = ?
		ORDER BY n.rowid ASC`, projectID, pageID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]Node, 0)
	for rows.Next() {
		var n Node
		if err := rows.Scan(&n.ID, &n.ProjectID, &n.PageID, &n.NodeKey, &n.Tag, &n.Label,
			&n.ParentID, &n.ParentKey, &n.Classes, &n.TailwindClasses, &n.PositionJSON,
			&n.SpecJSON, &n.CreatedAt, &n.UpdatedAt); err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, n)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

func (s *Service) listPageStates(ctx context.Context, projectID, pageID string) ([]NodeState, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.id, s.project_id, s.node_id, s.state, s.spec_json, s.created_at, s.updated_at
		FROM ui_states s JOIN ui_nodes n ON n.id = s.node_id
		WHERE s.project_id = ? AND n.page_id = ?
		ORDER BY s.created_at ASC, s.rowid ASC`, projectID, pageID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]NodeState, 0)
	for rows.Next() {
		var st NodeState
		if err := rows.Scan(&st.ID, &st.ProjectID, &st.NodeID, &st.State, &st.SpecJSON, &st.CreatedAt, &st.UpdatedAt); err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, st)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

func (s *Service) listPageInteractions(ctx context.Context, projectID, pageID string) ([]Interaction, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, i.project_id, i.node_id, i.event, i.effect_type, i.target, i.spec_json, i.created_at, i.updated_at
		FROM ui_interactions i JOIN ui_nodes n ON n.id = i.node_id
		WHERE i.project_id = ? AND n.page_id = ?
		ORDER BY i.created_at ASC, i.rowid ASC`, projectID, pageID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]Interaction, 0)
	for rows.Next() {
		var ix Interaction
		if err := rows.Scan(&ix.ID, &ix.ProjectID, &ix.NodeID, &ix.Event, &ix.EffectType, &ix.Target,
			&ix.SpecJSON, &ix.CreatedAt, &ix.UpdatedAt); err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, ix)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

func snapshotSignature(sn NodeSnapshot) string {
	return strings.Join([]string{sn.Tag, sn.Label, sn.ParentKey, sn.Classes, sn.TailwindClasses, sn.PositionJSON, sn.SpecJSON}, "\x00")
}

// loadLastChangedVersions menentukan versi terakhir sebuah node_key berubah
// (pertama muncul / isinya berbeda dari snapshot sebelumnya).
func loadLastChangedVersions(ctx context.Context, q queryer, projectID, pageID string) (map[string]int, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT version, nodes_json FROM ui_versions
		WHERE project_id = ? AND page_id = ? ORDER BY version ASC`, projectID, pageID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	prev := map[string]string{}
	last := map[string]int{}
	for rows.Next() {
		var version int
		var raw string
		if err := rows.Scan(&version, &raw); err != nil {
			return nil, db.MapError(err)
		}
		var snaps []NodeSnapshot
		if err := json.Unmarshal([]byte(raw), &snaps); err != nil {
			continue
		}
		present := make(map[string]bool, len(snaps))
		for _, sn := range snaps {
			present[sn.NodeKey] = true
			sig := snapshotSignature(sn)
			if prev[sn.NodeKey] != sig {
				last[sn.NodeKey] = version
				prev[sn.NodeKey] = sig
			}
		}
		// Node yang hilang di versi ini tidak boleh membawa signature lama ke
		// versi berikutnya, agar penambahan ulang terhitung perubahan baru.
		for k := range prev {
			if !present[k] {
				delete(prev, k)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return last, nil
}

// --- Rekonsiliasi node registry & versi halaman ---

type nodeRow struct {
	id              string
	nodeKey         string
	tag             string
	label           string
	parentID        string
	classes         string
	tailwindClasses string
	positionJSON    string
	specJSON        string
}

// findForeignNodeKeys mengembalikan key (sesuai urutan keys) yang sudah
// dimiliki node halaman lain di proyek yang sama. Keunikan node_key adalah per
// proyek (§6), sehingga key yang sama di proyek berbeda tetap sah dan tidak
// dianggap asing.
func findForeignNodeKeys(ctx context.Context, q queryer, keys []string, projectID, pageID string) ([]string, error) {
	foreign := map[string]bool{}
	const chunkSize = 400
	for start := 0; start < len(keys); start += chunkSize {
		end := min(start+chunkSize, len(keys))
		chunk := keys[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(chunk)), ",")
		args := make([]any, len(chunk))
		for i, k := range chunk {
			args[i] = k
		}
		rows, err := q.QueryContext(ctx,
			`SELECT node_key, project_id, page_id FROM ui_nodes WHERE node_key IN (`+placeholders+`)`, args...)
		if err != nil {
			return nil, db.MapError(err)
		}
		for rows.Next() {
			var key, ownerProject, ownerPage string
			if err := rows.Scan(&key, &ownerProject, &ownerPage); err != nil {
				_ = rows.Close()
				return nil, db.MapError(err)
			}
			if ownerProject == projectID && ownerPage != pageID {
				foreign[key] = true
			}
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, db.MapError(err)
		}
		_ = rows.Close()
	}
	out := make([]string, 0)
	seen := map[string]bool{}
	for _, k := range keys {
		if foreign[k] && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out, nil
}

func loadCurrentPageNodes(ctx context.Context, q queryer, projectID, pageID string) (map[string]nodeRow, []string, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, node_key, tag, label, COALESCE(parent_id, ''), classes, tailwind_classes,
		       position_json, spec_json
		FROM ui_nodes WHERE project_id = ? AND page_id = ? ORDER BY rowid ASC`, projectID, pageID)
	if err != nil {
		return nil, nil, db.MapError(err)
	}
	defer rows.Close()
	out := map[string]nodeRow{}
	order := make([]string, 0)
	for rows.Next() {
		var r nodeRow
		if err := rows.Scan(&r.id, &r.nodeKey, &r.tag, &r.label, &r.parentID, &r.classes,
			&r.tailwindClasses, &r.positionJSON, &r.specJSON); err != nil {
			return nil, nil, db.MapError(err)
		}
		out[r.nodeKey] = r
		order = append(order, r.nodeKey)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, db.MapError(err)
	}
	return out, order, nil
}

func loadProjectNodeKeys(ctx context.Context, q queryer, projectID string) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT node_key FROM ui_nodes WHERE project_id = ?`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	used := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, db.MapError(err)
		}
		used[k] = true
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return used, nil
}

// sanitizeTagKey membentuk potongan tag untuk key sistem (huruf kecil alnum).
func sanitizeTagKey(tag string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(tag) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return "el"
	}
	if len(out) > 16 {
		out = out[:16]
	}
	return out
}

type keyAllocator struct {
	used   map[string]bool
	maxNum map[string]int
}

func newKeyAllocator(used map[string]bool) *keyAllocator {
	return &keyAllocator{used: used, maxNum: map[string]int{}}
}

// next menghasilkan key "page-<tag>-<nn>" unik dalam proyek (menghindari key
// yang sudah ada maupun key eksplisit pada HTML ini).
func (a *keyAllocator) next(tag string) string {
	prefix := "page-" + sanitizeTagKey(tag) + "-"
	if _, ok := a.maxNum[prefix]; !ok {
		maxN := 0
		for k := range a.used {
			if !strings.HasPrefix(k, prefix) {
				continue
			}
			suffix := k[len(prefix):]
			if n, err := strconv.Atoi(suffix); err == nil && n > maxN {
				maxN = n
			}
		}
		a.maxNum[prefix] = maxN
	}
	for {
		a.maxNum[prefix]++
		key := fmt.Sprintf("%s%02d", prefix, a.maxNum[prefix])
		if len(key) > maxNodeKeyLen {
			key = key[:maxNodeKeyLen]
		}
		if a.used[key] || !nodeKeyRe.MatchString(key) {
			continue
		}
		a.used[key] = true
		return key
	}
}

type docNode struct {
	key             string
	tag             string
	label           string
	parentKey       string
	classes         string
	tailwindClasses string
	index           int
}

// validateNodeKeys memeriksa format & duplikat seluruh data-myflow-id eksplisit
// dalam HTML (termasuk yang berada di dalam <svg>/<template>/<noscript>).
func validateNodeKeys(keys []string) error {
	invalid := make([]string, 0)
	seenInvalid := map[string]bool{}
	for _, k := range keys {
		if k == "" {
			continue
		}
		if len(k) > maxNodeKeyLen || !nodeKeyRe.MatchString(k) {
			if !seenInvalid[k] {
				seenInvalid[k] = true
				invalid = append(invalid, k)
			}
		}
	}
	if len(invalid) > 0 {
		return apperr.New(CodeNodeIDFormat,
			"Format data-myflow-id tidak valid (gunakan huruf kecil, angka, strip; 2–7 segmen; maks 64 karakter).").
			WithDetail("nodeKeys", invalid)
	}
	seen := map[string]bool{}
	dups := make([]string, 0)
	seenDup := map[string]bool{}
	for _, k := range keys {
		if k == "" {
			continue
		}
		if seen[k] && !seenDup[k] {
			seenDup[k] = true
			dups = append(dups, k)
		}
		seen[k] = true
	}
	if len(dups) > 0 {
		return apperr.New(CodeNodeIDDuplicate,
			"data-myflow-id duplikat dalam satu halaman.").WithDetail("nodeKeys", dups)
	}
	return nil
}

// SavePageVersion menyimpan HTML halaman sebagai versi baru sambil
// merekonsiliasi registry node:
//   - key lama yang hilang ditolak (MF-VAL-NODE_ID_LOST) kecuali disebut di
//     AllowRemoveKeys (node dihapus);
//   - key baru wajib format valid, unik, dan milik proyek/halaman ini;
//   - elemen tanpa data-myflow-id diberi key sistem page-<tag>-<nn> yang
//     disuntikkan ke HTML hasil simpan dan dilaporkan di assignedKeys;
//   - node lama diperbarui (tag/label/classes/parent) tanpa menimpa posisi/spec.
func (s *Service) SavePageVersion(ctx context.Context, projectID, pageID, htmlSrc, note string, opts SaveOptions) (SaveResult, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return SaveResult{}, err
	}
	allowed := make(map[string]bool, len(opts.AllowRemoveKeys))
	for _, k := range opts.AllowRemoveKeys {
		if t := strings.TrimSpace(k); t != "" {
			allowed[t] = true
		}
	}
	return s.savePage(ctx, projectID, pageID, htmlSrc, note, saveOptions{
		allowRemoveKeys: allowed,
		auditAction:     "ui.page.save",
	})
}

type saveOptions struct {
	allowRemoveKeys map[string]bool
	restoreNodes    []NodeSnapshot // non-nil = mode restore versi
	auditAction     string
	auditExtra      map[string]any
}

func (s *Service) savePage(ctx context.Context, projectID, pageID, htmlSrc, note string, opts saveOptions) (SaveResult, error) {
	if len(htmlSrc) > maxHTMLLen {
		return SaveResult{}, errInvalidField("html", "HTML terlalu besar (maksimal 512 KiB).")
	}
	note, err := trimField(note, "note", maxNoteLen)
	if err != nil {
		return SaveResult{}, err
	}
	allKeys := scanNodeKeyAttrs(htmlSrc)
	if err := validateNodeKeys(allKeys); err != nil {
		return SaveResult{}, err
	}
	elements := scanElements(htmlSrc)
	explicitKeys := make([]string, 0, len(elements))
	for _, el := range elements {
		if el.Key != "" {
			explicitKeys = append(explicitKeys, el.Key)
		}
	}

	var result SaveResult
	var changedIDs, removedIDs []string
	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		changedIDs = nil
		removedIDs = nil
		page, err := getPageRow(ctx, tx, projectID, pageID)
		if err != nil {
			return err
		}

		// Key eksplisit milik halaman lain di proyek yang sama = asing
		// (key yang sama di proyek lain sah karena keunikan per proyek).
		if len(allKeys) > 0 {
			foreign, err := findForeignNodeKeys(ctx, tx, allKeys, projectID, pageID)
			if err != nil {
				return err
			}
			if len(foreign) > 0 {
				return apperr.New(CodeNodeIDForeign,
					"data-myflow-id sudah dimiliki node halaman lain di proyek ini.").WithDetail("nodeKeys", foreign)
			}
		}

		current, currentOrder, err := loadCurrentPageNodes(ctx, tx, projectID, pageID)
		if err != nil {
			return err
		}
		explicitSet := make(map[string]bool, len(explicitKeys))
		for _, k := range explicitKeys {
			explicitSet[k] = true
		}
		lost := make([]string, 0)
		for _, k := range currentOrder {
			if !explicitSet[k] {
				lost = append(lost, k)
			}
		}
		removeKeys := make([]string, 0)
		if opts.restoreNodes == nil {
			unallowed := make([]string, 0)
			for _, k := range lost {
				if opts.allowRemoveKeys[k] {
					removeKeys = append(removeKeys, k)
				} else {
					unallowed = append(unallowed, k)
				}
			}
			if len(unallowed) > 0 {
				return apperr.New(CodeNodeIDLost,
					"ID node hilang dari HTML tanpa izin penghapusan eksplisit.").WithDetail("nodeKeys", unallowed)
			}
		} else {
			removeKeys = append(removeKeys, lost...)
		}

		// Alokasi key sistem untuk elemen tanpa data-myflow-id.
		used, err := loadProjectNodeKeys(ctx, tx, projectID)
		if err != nil {
			return err
		}
		for _, k := range allKeys {
			used[k] = true
		}
		alloc := newKeyAllocator(used)
		newKeys := make(map[int]string, len(elements))
		assigned := make([]string, 0)
		for i, el := range elements {
			if el.Key != "" {
				continue
			}
			key := alloc.next(el.Tag)
			newKeys[i] = key
			assigned = append(assigned, key)
		}
		finalHTML := rewriteHTMLElements(htmlSrc, elements, newKeys)

		docNodes := make([]docNode, 0, len(elements))
		for i, el := range elements {
			key := el.Key
			if key == "" {
				key = newKeys[i]
			}
			parentKey := ""
			if el.Parent >= 0 && el.Parent < len(elements) {
				parentKey = elements[el.Parent].Key
				if parentKey == "" {
					parentKey = newKeys[el.Parent]
				}
			}
			docNodes = append(docNodes, docNode{
				key: key, tag: el.Tag, label: el.Label, parentKey: parentKey,
				classes: el.Classes, tailwindClasses: el.TailwindClasses, index: i,
			})
		}

		now := db.NowUTC()
		// Hapus node yang diizinkan hilang beserta state/interaksi/relasinya (FK CASCADE).
		for _, key := range removeKeys {
			cur, ok := current[key]
			if !ok {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`DELETE FROM ui_nodes WHERE id = ? AND project_id = ?`, cur.id, projectID); err != nil {
				return db.MapError(err)
			}
			removedIDs = append(removedIDs, cur.id)
			delete(current, key)
		}

		keyToID := make(map[string]string, len(docNodes))
		parentIDOf := make(map[string]string, len(docNodes))
		nodesByKey := make(map[string]nodeRow, len(docNodes))
		for _, dn := range docNodes {
			parentID := ""
			if dn.parentKey != "" {
				parentID = keyToID[dn.parentKey]
			}
			parentIDOf[dn.key] = parentID
			if cur, ok := current[dn.key]; ok {
				keyToID[dn.key] = cur.id
				if cur.tag != dn.tag || cur.label != dn.label || cur.classes != dn.classes ||
					cur.tailwindClasses != dn.tailwindClasses || cur.parentID != parentID {
					if _, err := tx.ExecContext(ctx, `
						UPDATE ui_nodes SET tag = ?, label = ?, parent_id = ?, classes = ?,
							tailwind_classes = ?, updated_at = ?
						WHERE id = ? AND project_id = ?`,
						dn.tag, dn.label, nullableString(parentID), dn.classes, dn.tailwindClasses,
						now, cur.id, projectID); err != nil {
						return db.MapError(err)
					}
					cur.tag = dn.tag
					cur.label = dn.label
					cur.classes = dn.classes
					cur.tailwindClasses = dn.tailwindClasses
					cur.parentID = parentID
					changedIDs = append(changedIDs, cur.id)
				}
				nodesByKey[dn.key] = cur
				continue
			}
			id := db.NewID()
			positionJSON := fmt.Sprintf(`{"index":%d}`, dn.index)
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO ui_nodes(id, project_id, page_id, node_key, tag, label, parent_id,
					classes, tailwind_classes, position_json, spec_json, created_at, updated_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '{}', ?, ?)`,
				id, projectID, pageID, dn.key, dn.tag, dn.label, nullableString(parentID),
				dn.classes, dn.tailwindClasses, positionJSON, now, now); err != nil {
				return db.MapError(err)
			}
			keyToID[dn.key] = id
			row := nodeRow{
				id: id, nodeKey: dn.key, tag: dn.tag, label: dn.label, parentID: parentID,
				classes: dn.classes, tailwindClasses: dn.tailwindClasses,
				positionJSON: positionJSON, specJSON: "{}",
			}
			nodesByKey[dn.key] = row
			changedIDs = append(changedIDs, id)
		}

		// Mode restore: posisi & spec dari snapshot versi lama dipulihkan.
		if opts.restoreNodes != nil {
			restoreByKey := make(map[string]NodeSnapshot, len(opts.restoreNodes))
			for _, sn := range opts.restoreNodes {
				restoreByKey[sn.NodeKey] = sn
			}
			for _, dn := range docNodes {
				sn, ok := restoreByKey[dn.key]
				if !ok {
					continue
				}
				row := nodesByKey[dn.key]
				if strings.TrimSpace(sn.PositionJSON) == "" {
					sn.PositionJSON = "{}"
				}
				if strings.TrimSpace(sn.SpecJSON) == "" {
					sn.SpecJSON = "{}"
				}
				if row.positionJSON != sn.PositionJSON || row.specJSON != sn.SpecJSON {
					if _, err := tx.ExecContext(ctx, `
						UPDATE ui_nodes SET position_json = ?, spec_json = ?, updated_at = ?
						WHERE id = ? AND project_id = ?`,
						sn.PositionJSON, sn.SpecJSON, now, row.id, projectID); err != nil {
						return db.MapError(err)
					}
					row.positionJSON = sn.PositionJSON
					row.specJSON = sn.SpecJSON
					nodesByKey[dn.key] = row
					changedIDs = append(changedIDs, row.id)
				}
			}
		}

		// Relasi parent_child mengikuti parent_id terbaru tiap node halaman.
		for _, dn := range docNodes {
			id := keyToID[dn.key]
			parentID := parentIDOf[dn.key]
			if parentID != "" {
				if _, err := tx.ExecContext(ctx, `
					DELETE FROM ui_node_relationships
					WHERE project_id = ? AND to_node_id = ? AND relation = ? AND from_node_id <> ?`,
					projectID, id, RelationParentChild, parentID); err != nil {
					return db.MapError(err)
				}
				if _, err := tx.ExecContext(ctx, `
					INSERT OR IGNORE INTO ui_node_relationships(id, project_id, from_node_id, to_node_id, relation, created_at)
					VALUES (?, ?, ?, ?, ?, ?)`,
					db.NewID(), projectID, parentID, id, RelationParentChild, now); err != nil {
					return db.MapError(err)
				}
			} else {
				if _, err := tx.ExecContext(ctx, `
					DELETE FROM ui_node_relationships
					WHERE project_id = ? AND to_node_id = ? AND relation = ?`,
					projectID, id, RelationParentChild); err != nil {
					return db.MapError(err)
				}
			}
		}

		// Snapshot nodes untuk ui_versions.
		snaps := make([]NodeSnapshot, 0, len(docNodes))
		for _, dn := range docNodes {
			row := nodesByKey[dn.key]
			snaps = append(snaps, NodeSnapshot{
				NodeKey: dn.key, Tag: dn.tag, Label: dn.label, ParentKey: dn.parentKey,
				Classes: dn.classes, TailwindClasses: dn.tailwindClasses,
				PositionJSON: row.positionJSON, SpecJSON: row.specJSON,
			})
		}
		nodesJSON, err := json.Marshal(snaps)
		if err != nil {
			return apperr.Wrap(apperr.CodeAppInternal, "snapshot node gagal disusun", err)
		}

		newVersion := page.Version + 1
		if _, err := tx.ExecContext(ctx, `
			UPDATE ui_pages SET html = ?, version = ?, updated_at = ? WHERE id = ? AND project_id = ?`,
			finalHTML, newVersion, now, pageID, projectID); err != nil {
			return db.MapError(err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO ui_versions(id, project_id, page_id, version, html, nodes_json, note, author, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 'user', ?)`,
			db.NewID(), projectID, pageID, newVersion, finalHTML, string(nodesJSON), note, now); err != nil {
			return db.MapError(err)
		}

		action := opts.auditAction
		if action == "" {
			action = "ui.page.save"
		}
		details := map[string]any{
			"version":      newVersion,
			"nodeCount":    len(docNodes),
			"assignedKeys": assigned,
			"removedKeys":  removeKeys,
		}
		for k, v := range opts.auditExtra {
			details[k] = v
		}
		if err := audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     action,
			EntityType: "ui_page",
			EntityID:   pageID,
			Details:    details,
		}); err != nil {
			return err
		}

		updatedPage := page
		updatedPage.HTML = finalHTML
		updatedPage.Version = newVersion
		updatedPage.UpdatedAt = now
		result = SaveResult{Page: updatedPage, Version: newVersion, HTML: finalHTML, AssignedKeys: assigned}
		return nil
	})
	if err != nil {
		return SaveResult{}, err
	}

	s.refreshKnowledge(ctx, projectID, knowledge.EntityUIPage, pageID)
	seen := map[string]bool{}
	for _, id := range changedIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		s.refreshKnowledge(ctx, projectID, knowledge.EntityUINode, id)
	}
	for _, id := range removedIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		s.refreshKnowledge(ctx, projectID, knowledge.EntityUINode, id)
	}
	return result, nil
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// ListVersions mengembalikan riwayat versi halaman (terbaru dulu) beserta
// snapshot HTML & node-nya.
func (s *Service) ListVersions(ctx context.Context, projectID, pageID string) ([]Version, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return nil, err
	}
	if _, err := getPageRow(ctx, s.db, projectID, pageID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, project_id, page_id, version, html, nodes_json, note, author, created_at
		FROM ui_versions WHERE project_id = ? AND page_id = ? ORDER BY version DESC`, projectID, pageID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]Version, 0)
	for rows.Next() {
		var v Version
		var nodesJSON string
		if err := rows.Scan(&v.ID, &v.ProjectID, &v.PageID, &v.Version, &v.HTML, &nodesJSON,
			&v.Note, &v.Author, &v.CreatedAt); err != nil {
			return nil, db.MapError(err)
		}
		v.Nodes = make([]NodeSnapshot, 0)
		if strings.TrimSpace(nodesJSON) != "" {
			_ = json.Unmarshal([]byte(nodesJSON), &v.Nodes)
			if v.Nodes == nil {
				v.Nodes = make([]NodeSnapshot, 0)
			}
		}
		list = append(list, v)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

// RestorePageVersion membuat versi baru dari snapshot HTML+node versi lama
// (riwayat tidak dihapus). Node yang tidak ada di versi lama dihapus karena
// restorasi adalah tindakan eksplisit pengguna.
func (s *Service) RestorePageVersion(ctx context.Context, projectID, pageID string, version int, note string) (SaveResult, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return SaveResult{}, err
	}
	if version < 1 {
		return SaveResult{}, errInvalidField("version", "Versi tidak valid.")
	}
	if _, err := getPageRow(ctx, s.db, projectID, pageID); err != nil {
		return SaveResult{}, err
	}
	var snapHTML, snapNodesJSON string
	err := s.db.QueryRowContext(ctx, `
		SELECT html, nodes_json FROM ui_versions
		WHERE project_id = ? AND page_id = ? AND version = ?`, projectID, pageID, version).
		Scan(&snapHTML, &snapNodesJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return SaveResult{}, errNotFound("Versi halaman")
	}
	if err != nil {
		return SaveResult{}, db.MapError(err)
	}
	snaps := make([]NodeSnapshot, 0)
	if strings.TrimSpace(snapNodesJSON) != "" {
		if err := json.Unmarshal([]byte(snapNodesJSON), &snaps); err != nil {
			return SaveResult{}, apperr.Wrap(apperr.CodeDBError, "snapshot versi halaman tidak valid", err)
		}
	}
	if strings.TrimSpace(note) == "" {
		note = restoreNotePrefix + strconv.Itoa(version)
	}
	return s.savePage(ctx, projectID, pageID, snapHTML, note, saveOptions{
		restoreNodes: snaps,
		auditAction:  "ui.page.restore",
		auditExtra:   map[string]any{"fromVersion": version},
	})
}
