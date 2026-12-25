package exportx

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
)

func asString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []byte:
		return string(x)
	case json.Number:
		return x.String()
	case int64:
		return strconv.FormatInt(x, 10)
	case int:
		return strconv.Itoa(x)
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprint(x)
	}
}

func asInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case json.Number:
		i, _ := x.Int64()
		return int(i)
	case string:
		i, _ := strconv.Atoi(x)
		return i
	}
	return 0
}

func rowsOf(p *Payload, section, table string) []map[string]any {
	sec, ok := p.Sections[section]
	if !ok || sec.Tables == nil {
		return nil
	}
	return sec.Tables[table]
}

func mdCell(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", `\|`)
	return s
}

func mdTable(headers []string, rows [][]string) string {
	var b strings.Builder
	b.WriteString("| " + strings.Join(headers, " | ") + " |\n")
	b.WriteString("|" + strings.Repeat(" --- |", len(headers)) + "\n")
	for _, r := range rows {
		cells := make([]string, len(headers))
		for i := range headers {
			if i < len(r) {
				cells[i] = mdCell(r[i])
			}
		}
		b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	b.WriteString("\n")
	return b.String()
}

func mdFence(lang, content string) string {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	return "````" + lang + "\n" + content + "\n````\n\n"
}

func renderMarkdown(p *Payload, sections []string) string {
	var b strings.Builder
	b.WriteString("# " + p.Project.Name + " — Spesifikasi Proyek MyFlow\n\n")
	if strings.TrimSpace(p.Project.Description) != "" {
		b.WriteString(strings.TrimSpace(p.Project.Description) + "\n\n")
	}
	b.WriteString("- **format_version**: " + strconv.Itoa(p.FormatVersion) + "\n")
	b.WriteString("- **app_version**: " + p.AppVersion + "\n")
	b.WriteString("- **exported_at**: " + p.ExportedAt + "\n")
	if p.Project.TemplateKey != "" {
		b.WriteString("- **template**: " + p.Project.TemplateKey + "\n")
	}
	b.WriteString("- **sections**: " + strings.Join(sections, ", ") + "\n\n")
	if len(p.Project.Settings) > 0 {
		b.WriteString("## Project Settings\n\n")
		keys := make([]string, 0, len(p.Project.Settings))
		for k := range p.Project.Settings {
			keys = append(keys, k)
		}
		// urut deterministik
		for i := 0; i < len(keys); i++ {
			for j := i + 1; j < len(keys); j++ {
				if keys[j] < keys[i] {
					keys[i], keys[j] = keys[j], keys[i]
				}
			}
		}
		for _, k := range keys {
			b.WriteString("- `" + k + "`: " + mdCell(p.Project.Settings[k]) + "\n")
		}
		b.WriteString("\n")
	}

	for _, sec := range sections {
		b.WriteString("## " + SectionLabels[sec] + "\n\n")
		switch sec {
		case SectionRequirements:
			renderRequirementsMD(&b, p)
		case SectionArchitecture:
			renderArchitectureMD(&b, p)
		case SectionDesign:
			renderDesignMD(&b, p)
		case SectionUIUX:
			renderUIUXMD(&b, p)
		case SectionBackend:
			renderBackendMD(&b, p)
		case SectionAIContext:
			renderAIContextMD(&b, p)
		case SectionKnowledge:
			renderKnowledgeMD(&b, p)
		}
	}
	return b.String()
}

func renderRequirementsMD(b *strings.Builder, p *Payload) {
	ideas := rowsOf(p, SectionRequirements, "project_ideas")
	b.WriteString("### The Idea\n\n")
	if len(ideas) == 0 {
		b.WriteString("_Belum ada data The Idea._\n\n")
	} else {
		idea := ideas[0]
		fields := []struct{ key, label string }{
			{"what_to_build", "What to build"},
			{"problem", "Problem"},
			{"solution", "Solution"},
			{"expected_outcome", "Expected outcome"},
			{"description", "Description"},
			{"target_users", "Target users"},
			{"business_objectives", "Business objectives"},
			{"scope", "Scope"},
			{"out_of_scope", "Out of scope"},
			{"constraints", "Constraints"},
			{"assumptions", "Assumptions"},
			{"risks", "Risks"},
			{"functional_requirements", "Functional requirements"},
			{"non_functional_requirements", "Non-functional requirements"},
		}
		for _, f := range fields {
			v := strings.TrimSpace(asString(idea[f.key]))
			if v != "" {
				b.WriteString("- **" + f.label + "**: " + mdCell(v) + "\n")
			}
		}
		b.WriteString("\n")
	}

	reqs := rowsOf(p, SectionRequirements, "requirements")
	b.WriteString(fmt.Sprintf("### Requirements (%d)\n\n", len(reqs)))
	if len(reqs) == 0 {
		b.WriteString("_Tidak ada requirement._\n\n")
	} else {
		for _, r := range reqs {
			b.WriteString(fmt.Sprintf("- **%s** — %s · %s · %s · v%d\n",
				mdCell(asString(r["title"])), asString(r["kind"]), asString(r["status"]), asString(r["source"]), asInt(r["version"])))
			if d := strings.TrimSpace(asString(r["description"])); d != "" {
				b.WriteString("  " + mdCell(d) + "\n")
			}
		}
		b.WriteString("\n")
	}

	stories := rowsOf(p, SectionRequirements, "user_stories")
	b.WriteString(fmt.Sprintf("### User Stories (%d)\n\n", len(stories)))
	if len(stories) == 0 {
		b.WriteString("_Tidak ada user story._\n\n")
	} else {
		for _, s := range stories {
			b.WriteString(fmt.Sprintf("- **%s** — Sebagai %s, saya ingin %s, sehingga %s (%s · %s · %s · v%d)\n",
				mdCell(firstNonEmpty(asString(s["title"]), "(tanpa judul)")),
				mdCell(asString(s["as_a"])), mdCell(asString(s["i_want"])), mdCell(asString(s["so_that"])),
				asString(s["priority"]), asString(s["status"]), asString(s["source"]), asInt(s["version"])))
		}
		b.WriteString("\n")
	}

	acs := rowsOf(p, SectionRequirements, "acceptance_criteria")
	b.WriteString(fmt.Sprintf("### Acceptance Criteria (%d)\n\n", len(acs)))
	if len(acs) == 0 {
		b.WriteString("_Tidak ada acceptance criterion._\n\n")
	} else {
		for _, a := range acs {
			b.WriteString(fmt.Sprintf("- **Given** %s **When** %s **Then** %s (%s · %s · v%d)\n",
				mdCell(asString(a["given_text"])), mdCell(asString(a["when_text"])), mdCell(asString(a["then_text"])),
				asString(a["status"]), asString(a["source"]), asInt(a["version"])))
		}
		b.WriteString("\n")
	}
}

func renderArchitectureMD(b *strings.Builder, p *Payload) {
	decisions := rowsOf(p, SectionArchitecture, "architecture_decisions")
	b.WriteString(fmt.Sprintf("### Decisions (%d)\n\n", len(decisions)))
	if len(decisions) == 0 {
		b.WriteString("_Belum ada keputusan arsitektur._\n\n")
	} else {
		for _, d := range decisions {
			b.WriteString(fmt.Sprintf("#### %s — %s [%s]\n\n",
				asString(d["decision_code"]), mdCell(asString(d["title"])), strings.ToUpper(asString(d["status"]))))
			if v := strings.TrimSpace(asString(d["description"])); v != "" {
				b.WriteString(v + "\n\n")
			}
			if v := strings.TrimSpace(asString(d["rationale"])); v != "" {
				b.WriteString("- **Rationale**: " + v + "\n")
			}
			if alts := parseStringArray(asString(d["alternatives_json"])); len(alts) > 0 {
				b.WriteString("- **Alternatives**: " + mdCell(strings.Join(alts, "; ")) + "\n")
			}
			b.WriteString(fmt.Sprintf("- **Version**: v%d\n\n", asInt(d["version"])))
		}
	}

	modules := rowsOf(p, SectionArchitecture, "architecture_modules")
	b.WriteString(fmt.Sprintf("### Modules (%d)\n\n", len(modules)))
	if len(modules) == 0 {
		b.WriteString("_Belum ada modul._\n\n")
	} else {
		for _, m := range modules {
			b.WriteString(fmt.Sprintf("- **%s** — %s\n", mdCell(asString(m["name"])), mdCell(firstNonEmpty(asString(m["description"]), "-"))))
			if resp := strings.TrimSpace(asString(m["responsibility"])); resp != "" {
				b.WriteString("  Tanggung jawab: " + mdCell(resp) + "\n")
			}
			if deps := parseStringArray(asString(m["depends_on_json"])); len(deps) > 0 {
				b.WriteString("  Depends on: " + mdCell(strings.Join(deps, ", ")) + "\n")
			}
		}
		b.WriteString("\n")
	}

	diagrams := rowsOf(p, SectionArchitecture, "architecture_diagrams")
	b.WriteString(fmt.Sprintf("### Diagrams (%d)\n\n", len(diagrams)))
	if len(diagrams) == 0 {
		b.WriteString("_Belum ada diagram._\n\n")
	} else {
		for _, d := range diagrams {
			b.WriteString(fmt.Sprintf("#### %s (%s)\n\n", mdCell(asString(d["title"])), asString(d["kind"])))
			lang := "text"
			if asString(d["kind"]) == "mermaid" {
				lang = "mermaid"
			} else if asString(d["kind"]) == "json" {
				lang = "json"
			}
			b.WriteString(mdFence(lang, asString(d["source"])))
		}
	}

	chats := rowsOf(p, SectionArchitecture, "architecture_chats")
	b.WriteString(fmt.Sprintf("### Discussion Chats (%d)\n\n", len(chats)))
	if len(chats) == 0 {
		b.WriteString("_Tidak ada riwayat diskusi._\n\n")
	} else {
		for _, c := range chats {
			b.WriteString(fmt.Sprintf("- **%s** (%s): %s\n", asString(c["role"]), asString(c["created_at"]), mdCell(asString(c["content"]))))
		}
		b.WriteString("\n")
	}
}

func parseStringArray(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func renderDesignMD(b *strings.Builder, p *Payload) {
	tokens := rowsOf(p, SectionDesign, "design_tokens")
	b.WriteString(fmt.Sprintf("### Design Tokens (%d)\n\n", len(tokens)))
	if len(tokens) == 0 {
		b.WriteString("_Belum ada design token._\n\n")
	} else {
		rows := make([][]string, 0, len(tokens))
		for _, t := range tokens {
			rows = append(rows, []string{asString(t["category"]), asString(t["token_key"]), asString(t["value"]), asString(t["notes"])})
		}
		b.WriteString(mdTable([]string{"Category", "Key", "Value", "Notes"}, rows))
	}

	components := rowsOf(p, SectionDesign, "design_components")
	b.WriteString(fmt.Sprintf("### Components (%d)\n\n", len(components)))
	if len(components) == 0 {
		b.WriteString("_Belum ada komponen._\n\n")
	} else {
		rows := make([][]string, 0, len(components))
		for _, c := range components {
			rows = append(rows, []string{asString(c["component_key"]), asString(c["name"]), asString(c["category"]), fmt.Sprintf("v%d", asInt(c["version"])), asString(c["description"])})
		}
		b.WriteString(mdTable([]string{"Component Key", "Name", "Category", "Version", "Description"}, rows))
	}

	versions := rowsOf(p, SectionDesign, "component_versions")
	b.WriteString(fmt.Sprintf("### Component Versions (%d)\n\n", len(versions)))
	if len(versions) == 0 {
		b.WriteString("_Belum ada riwayat versi komponen._\n\n")
	} else {
		rows := make([][]string, 0, len(versions))
		for _, v := range versions {
			rows = append(rows, []string{asString(v["component_id"]), fmt.Sprintf("v%d", asInt(v["version"])), asString(v["note"]), asString(v["created_at"])})
		}
		b.WriteString(mdTable([]string{"Component ID", "Version", "Note", "Created At"}, rows))
	}
}

func renderUIUXMD(b *strings.Builder, p *Payload) {
	pages := rowsOf(p, SectionUIUX, "ui_pages")
	b.WriteString(fmt.Sprintf("### Pages (%d)\n\n", len(pages)))
	if len(pages) == 0 {
		b.WriteString("_Belum ada halaman._\n\n")
	} else {
		for _, pg := range pages {
			b.WriteString(fmt.Sprintf("#### %s — `%s`\n\n", mdCell(asString(pg["name"])), mdCell(asString(pg["route"]))))
			if d := strings.TrimSpace(asString(pg["description"])); d != "" {
				b.WriteString(d + "\n\n")
			}
			b.WriteString(fmt.Sprintf("- Version: v%d\n\n", asInt(pg["version"])))
			if h := asString(pg["html"]); strings.TrimSpace(h) != "" {
				b.WriteString(mdFence("html", h))
			}
		}
	}

	nodes := rowsOf(p, SectionUIUX, "ui_nodes")
	b.WriteString(fmt.Sprintf("### Nodes (%d)\n\n", len(nodes)))
	if len(nodes) == 0 {
		b.WriteString("_Belum ada node._\n\n")
	} else {
		rows := make([][]string, 0, len(nodes))
		for _, n := range nodes {
			rows = append(rows, []string{asString(n["node_key"]), asString(n["tag"]), asString(n["label"]), asString(n["page_id"]), asString(n["parent_id"])})
		}
		b.WriteString(mdTable([]string{"Node Key", "Tag", "Label", "Page ID", "Parent ID"}, rows))
	}

	states := rowsOf(p, SectionUIUX, "ui_states")
	b.WriteString(fmt.Sprintf("### States (%d)\n\n", len(states)))
	if len(states) == 0 {
		b.WriteString("_Belum ada state._\n\n")
	} else {
		rows := make([][]string, 0, len(states))
		for _, s := range states {
			rows = append(rows, []string{asString(s["node_id"]), asString(s["state"]), asString(s["spec_json"])})
		}
		b.WriteString(mdTable([]string{"Node ID", "State", "Spec"}, rows))
	}

	interactions := rowsOf(p, SectionUIUX, "ui_interactions")
	b.WriteString(fmt.Sprintf("### Interactions (%d)\n\n", len(interactions)))
	if len(interactions) == 0 {
		b.WriteString("_Belum ada interaksi._\n\n")
	} else {
		rows := make([][]string, 0, len(interactions))
		for _, it := range interactions {
			rows = append(rows, []string{asString(it["node_id"]), asString(it["event"]), asString(it["effect_type"]), asString(it["target"]), asString(it["spec_json"])})
		}
		b.WriteString(mdTable([]string{"Node ID", "Event", "Effect", "Target", "Spec"}, rows))
	}

	rels := rowsOf(p, SectionUIUX, "ui_node_relationships")
	b.WriteString(fmt.Sprintf("### Node Relationships (%d)\n\n", len(rels)))
	if len(rels) == 0 {
		b.WriteString("_Belum ada relasi node._\n\n")
	} else {
		rows := make([][]string, 0, len(rels))
		for _, r := range rels {
			rows = append(rows, []string{asString(r["from_node_id"]), asString(r["relation"]), asString(r["to_node_id"])})
		}
		b.WriteString(mdTable([]string{"From", "Relation", "To"}, rows))
	}
}

func renderBackendMD(b *strings.Builder, p *Payload) {
	endpoints := rowsOf(p, SectionBackend, "api_endpoints")
	b.WriteString(fmt.Sprintf("### API Endpoints (%d)\n\n", len(endpoints)))
	if len(endpoints) == 0 {
		b.WriteString("_Belum ada endpoint._\n\n")
	} else {
		rows := make([][]string, 0, len(endpoints))
		for _, e := range endpoints {
			rows = append(rows, []string{asString(e["method"]), asString(e["route"]), asString(e["status"]), asString(e["summary"]), asString(e["description"])})
		}
		b.WriteString(mdTable([]string{"Method", "Route", "Status", "Summary", "Description"}, rows))
	}

	schemas := rowsOf(p, SectionBackend, "database_schemas")
	columns := rowsOf(p, SectionBackend, "database_columns")
	b.WriteString(fmt.Sprintf("### Database Schemas (%d)\n\n", len(schemas)))
	if len(schemas) == 0 {
		b.WriteString("_Belum ada schema database._\n\n")
	} else {
		colsBySchema := map[string][]map[string]any{}
		for _, c := range columns {
			colsBySchema[asString(c["schema_id"])] = append(colsBySchema[asString(c["schema_id"])], c)
		}
		for _, sc := range schemas {
			b.WriteString(fmt.Sprintf("#### %s\n\n", mdCell(asString(sc["table_name"]))))
			if d := strings.TrimSpace(asString(sc["description"])); d != "" {
				b.WriteString(d + "\n\n")
			}
			cols := colsBySchema[asString(sc["id"])]
			if len(cols) == 0 {
				b.WriteString("_Tidak ada kolom._\n\n")
				continue
			}
			rows := make([][]string, 0, len(cols))
			for _, c := range cols {
				nullable := "NO"
				if asInt(c["nullable"]) == 1 {
					nullable = "YES"
				}
				locked := "-"
				if asInt(c["is_locked"]) == 1 {
					locked = "LOCKED"
				}
				rows = append(rows, []string{asString(c["column_name"]), asString(c["data_type"]), nullable, locked, asString(c["notes"])})
			}
			b.WriteString(mdTable([]string{"Column", "Type", "Nullable", "Locked", "Notes"}, rows))
		}
	}

	bindings := rowsOf(p, SectionBackend, "backend_bindings")
	b.WriteString(fmt.Sprintf("### Backend Bindings (%d)\n\n", len(bindings)))
	if len(bindings) == 0 {
		b.WriteString("_Belum ada binding backend._\n\n")
	} else {
		for _, bd := range bindings {
			b.WriteString(fmt.Sprintf("- **Node** `%s` → **Endpoint** `%s` · %s · v%d\n",
				asString(bd["node_id"]), asString(firstNonEmpty(asString(bd["endpoint_id"]), "-")),
				asString(bd["status"]), asInt(bd["version"])))
			if raw := strings.TrimSpace(asString(bd["request_schema_json"])); raw != "" && raw != "{}" {
				b.WriteString("  - Request schema: `" + mdCell(raw) + "`\n")
			}
			if raw := strings.TrimSpace(asString(bd["response_schema_json"])); raw != "" && raw != "{}" {
				b.WriteString("  - Response schema: `" + mdCell(raw) + "`\n")
			}
			if raw := strings.TrimSpace(asString(bd["db_mapping_json"])); raw != "" && raw != "{}" {
				b.WriteString("  - DB mapping: `" + mdCell(raw) + "`\n")
			}
		}
		b.WriteString("\n")
	}

	rules := rowsOf(p, SectionBackend, "validation_rules")
	b.WriteString(fmt.Sprintf("### Validation Rules (%d)\n\n", len(rules)))
	if len(rules) == 0 {
		b.WriteString("_Belum ada aturan validasi._\n\n")
	} else {
		rows := make([][]string, 0, len(rules))
		for _, r := range rules {
			rows = append(rows, []string{asString(r["field"]), asString(r["rule"]), asString(r["value"]), asString(r["message"]), asString(r["binding_id"]), asString(r["endpoint_id"])})
		}
		b.WriteString(mdTable([]string{"Field", "Rule", "Value", "Message", "Binding", "Endpoint"}, rows))
	}

	respSchemas := rowsOf(p, SectionBackend, "response_schemas")
	b.WriteString(fmt.Sprintf("### Response Schemas (%d)\n\n", len(respSchemas)))
	if len(respSchemas) == 0 {
		b.WriteString("_Belum ada response schema._\n\n")
	} else {
		for _, rs := range respSchemas {
			b.WriteString(fmt.Sprintf("- **%s** (endpoint `%s`, binding `%s`)\n", mdCell(asString(rs["name"])), asString(rs["endpoint_id"]), asString(rs["binding_id"])))
			b.WriteString(mdFence("json", asString(rs["schema_json"])))
		}
	}
}

func renderAIContextMD(b *strings.Builder, p *Payload) {
	sec := p.Sections[SectionAIContext]
	configs := rowsOf(p, SectionAIContext, "ai_agent_configs")
	b.WriteString(fmt.Sprintf("### Agent Configs (%d)\n\n", len(configs)))
	if len(configs) == 0 {
		b.WriteString("_Belum ada konfigurasi agent._\n\n")
	} else {
		rows := make([][]string, 0, len(configs))
		for _, c := range configs {
			rows = append(rows, []string{asString(c["engine"]), fmt.Sprintf("L%d", asInt(c["permission_level"])), asString(c["config_json"])})
		}
		b.WriteString(mdTable([]string{"Engine", "Permission Level", "Config"}, rows))
	}
	b.WriteString("### Compiled Context\n\n")
	if len(sec.Context) == 0 {
		b.WriteString("_Konteks AI tidak tersedia pada export ini._\n\n")
		return
	}
	for k, v := range sec.Summary {
		b.WriteString(fmt.Sprintf("- **%s**: %s\n", k, mdCell(asString(v))))
	}
	b.WriteString("\n")
	raw, err := json.MarshalIndent(sec.Context, "", "  ")
	if err == nil {
		b.WriteString(mdFence("json", string(raw)))
	}
}

func renderKnowledgeMD(b *strings.Builder, p *Payload) {
	sec := p.Sections[SectionKnowledge]
	entries := rowsOf(p, SectionKnowledge, "knowledge_index")
	b.WriteString(fmt.Sprintf("### Knowledge Index (%d entri)\n\n", len(entries)))
	if len(entries) == 0 {
		b.WriteString("_Belum ada entri knowledge._\n\n")
		return
	}
	if len(sec.Summary) > 0 {
		if raw, err := json.Marshal(sec.Summary); err == nil {
			b.WriteString("Ringkasan: `" + string(raw) + "`\n\n")
		}
	}
	for _, e := range entries {
		body := strings.TrimSpace(asString(e["body"]))
		if len(body) > 600 {
			body = body[:600] + "…"
		}
		b.WriteString(fmt.Sprintf("- **[%s]** %s", asString(e["entity_type"]), mdCell(asString(e["title"]))))
		if body != "" {
			b.WriteString(" — " + mdCell(body))
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
}

// --- HTML report mandiri ---

const htmlStyle = `:root{color-scheme:light dark}
*{box-sizing:border-box}
body{margin:0;background:#f8fafc;color:#0f172a;font-family:Inter,Segoe UI,Roboto,Arial,sans-serif;line-height:1.55}
main{max-width:960px;margin:0 auto;padding:32px 24px 64px;background:#fff;border-left:1px solid #e2e8f0;border-right:1px solid #e2e8f0;min-height:100vh}
h1{font-size:26px;margin:0 0 12px}
h2{font-size:20px;margin:32px 0 12px;padding-bottom:6px;border-bottom:1px solid #e2e8f0}
h3{font-size:16px;margin:22px 0 8px}
h4{font-size:14px;margin:16px 0 6px}
p{margin:8px 0}
ul{margin:8px 0 8px 20px;padding:0}
li{margin:3px 0}
code{font-family:Consolas,ui-monospace,monospace;font-size:12.5px;background:#f1f5f9;border-radius:4px;padding:1px 4px}
pre{background:#0f172a;color:#f1f5f9;border-radius:8px;padding:12px 14px;overflow:auto;font-size:12.5px;line-height:1.5}
pre code{background:transparent;padding:0;color:inherit}
table{border-collapse:collapse;width:100%;margin:10px 0;font-size:13px}
th,td{border:1px solid #e2e8f0;padding:6px 8px;text-align:left;vertical-align:top}
th{background:#f1f5f9;font-weight:600}
footer{margin-top:40px;color:#64748b;font-size:12px}`

func renderHTML(p *Payload, sections []string) string {
	md := renderMarkdown(p, sections)
	body := markdownToHTML(md)
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"id\">\n<head>\n<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>" + html.EscapeString(p.Project.Name) + " — MyFlow Export</title>\n")
	b.WriteString("<style>\n" + htmlStyle + "\n</style>\n</head>\n<body>\n<main>\n")
	b.WriteString(body)
	b.WriteString("\n<footer>MyFlow export · format_version " + strconv.Itoa(p.FormatVersion) + " · app_version " + html.EscapeString(p.AppVersion) + " · exported_at " + html.EscapeString(p.ExportedAt) + "</footer>\n")
	b.WriteString("</main>\n</body>\n</html>\n")
	return b.String()
}

var htmlBoldRe = regexp.MustCompile(`\*\*([^*]+)\*\*`)

func htmlInline(s string) string {
	esc := html.EscapeString(s)
	return htmlBoldRe.ReplaceAllString(esc, "<strong>$1</strong>")
}

// markdownToHTML mengubah Markdown hasil render internal menjadi HTML aman
// (semua teks di-escape; tidak ada script/gambar eksternal).
func markdownToHTML(md string) string {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var out strings.Builder
	inCode := false
	codeFence := ""
	var codeBuf []string
	var listBuf []string
	var paraBuf []string
	var tableBuf []string

	flushList := func() {
		if len(listBuf) == 0 {
			return
		}
		out.WriteString("<ul>\n")
		for _, item := range listBuf {
			out.WriteString("<li>" + htmlInline(item) + "</li>\n")
		}
		out.WriteString("</ul>\n")
		listBuf = nil
	}
	flushPara := func() {
		if len(paraBuf) == 0 {
			return
		}
		out.WriteString("<p>" + htmlInline(strings.Join(paraBuf, " ")) + "</p>\n")
		paraBuf = nil
	}
	flushTable := func() {
		if len(tableBuf) == 0 {
			return
		}
		out.WriteString("<table>\n")
		rowIdx := 0
		for _, row := range tableBuf {
			row = strings.TrimSpace(row)
			row = strings.TrimPrefix(row, "|")
			row = strings.TrimSuffix(row, "|")
			cells := strings.Split(row, "|")
			allDash := true
			for _, c := range cells {
				if strings.Trim(strings.TrimSpace(c), "-: ") != "" {
					allDash = false
				}
			}
			if allDash {
				continue
			}
			tag := "td"
			if rowIdx == 0 {
				tag = "th"
			}
			rowIdx++
			out.WriteString("<tr>")
			for _, c := range cells {
				cell := strings.ReplaceAll(strings.TrimSpace(c), `\|`, "|")
				out.WriteString("<" + tag + ">" + htmlInline(cell) + "</" + tag + ">")
			}
			out.WriteString("</tr>\n")
		}
		out.WriteString("</table>\n")
		tableBuf = nil
	}
	flushAll := func() {
		flushList()
		flushPara()
		flushTable()
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		// Fenced code block (>= 3 backticks).
		if inCode {
			if strings.HasPrefix(trimmed, codeFence) && strings.Trim(trimmed, "`") == "" {
				out.WriteString("<pre><code>" + html.EscapeString(strings.Join(codeBuf, "\n")) + "</code></pre>\n")
				codeBuf = nil
				inCode = false
				continue
			}
			codeBuf = append(codeBuf, line)
			continue
		}
		if strings.HasPrefix(trimmed, "```") {
			flushAll()
			n := 0
			for n < len(trimmed) && trimmed[n] == '`' {
				n++
			}
			codeFence = strings.Repeat("`", n)
			inCode = true
			codeBuf = nil
			continue
		}
		if trimmed == "" {
			flushAll()
			continue
		}
		if strings.HasPrefix(trimmed, "|") {
			flushList()
			flushPara()
			tableBuf = append(tableBuf, trimmed)
			continue
		}
		flushTable()
		// Heading.
		if strings.HasPrefix(trimmed, "#") {
			level := 0
			for level < len(trimmed) && level < 4 && trimmed[level] == '#' {
				level++
			}
			if level > 0 && level < len(trimmed) && trimmed[level] == ' ' {
				flushList()
				flushPara()
				out.WriteString(fmt.Sprintf("<h%d>%s</h%d>\n", level, htmlInline(strings.TrimSpace(trimmed[level+1:])), level))
				continue
			}
		}
		// Bullet list item (termasuk lanjutan baris berindentasi).
		if strings.HasPrefix(trimmed, "- ") {
			flushPara()
			listBuf = append(listBuf, strings.TrimSpace(trimmed[2:]))
			continue
		}
		if len(listBuf) > 0 && (strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t")) {
			idx := len(listBuf) - 1
			listBuf[idx] += " " + trimmed
			continue
		}
		flushList()
		paraBuf = append(paraBuf, trimmed)
	}
	if inCode && len(codeBuf) > 0 {
		out.WriteString("<pre><code>" + html.EscapeString(strings.Join(codeBuf, "\n")) + "</code></pre>\n")
	}
	flushAll()
	return out.String()
}
