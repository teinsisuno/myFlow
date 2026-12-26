package architecture

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"myflow/internal/db"
)

func (s *Service) listLegacyDiagrams(ctx context.Context, projectID string) ([]Diagram, error) {
	rows, err := s.db.QueryContext(ctx,
		diagramSelect+` WHERE project_id = ? AND doc_key = '' ORDER BY created_at ASC, rowid ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	list := make([]Diagram, 0)
	for rows.Next() {
		d, err := scanDiagram(rows)
		if err != nil {
			return nil, db.MapError(err)
		}
		list = append(list, d)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return list, nil
}

func exportDocumentByTab(docs []ExportDocument, tab string) *ExportDocument {
	for i := range docs {
		if docs[i].Tab == tab {
			return &docs[i]
		}
	}
	return nil
}

func writeDocumentHeader(b *strings.Builder, title string, doc *ExportDocument) {
	fmt.Fprintf(b, "### %s\n\n", title)
	status := DocStatusDraft
	version := 1
	var approvedAt string
	var content json.RawMessage
	if doc != nil {
		status = doc.Status
		version = doc.Version
		approvedAt = doc.ApprovedAt
		content = doc.Content
	}
	fmt.Fprintf(b, "- **Status**: **%s**\n", strings.ToUpper(status))
	fmt.Fprintf(b, "- **Versi**: %d\n", version)
	if approvedAt != "" {
		fmt.Fprintf(b, "- **Disetujui**: %s\n", approvedAt)
	}
	b.WriteString("\n")
	_ = content
}

func renderDecisionsDocMarkdown(b *strings.Builder, content json.RawMessage) {
	var doc DecisionsDoc
	if err := json.Unmarshal(content, &doc); err != nil {
		b.WriteString("_Konten dokumen keputusan tidak dapat dibaca._\n\n")
		return
	}
	if len(doc.Decisions) == 0 {
		b.WriteString("_Belum ada keputusan arsitektur._\n\n")
		return
	}
	for _, it := range doc.Decisions {
		label := it.Code
		if strings.TrimSpace(label) == "" {
			label = it.Key
		}
		fmt.Fprintf(b, "#### %s — %s\n\n", label, it.Title)
		fmt.Fprintf(b, "- **Key**: `%s`\n", it.Key)
		if strings.TrimSpace(it.Code) != "" {
			fmt.Fprintf(b, "- **Kode**: %s\n", it.Code)
		}
		b.WriteString("\n")
		fmt.Fprintf(b, "**Deskripsi**\n\n%s\n\n", orDash(it.Description))
		fmt.Fprintf(b, "**Rasional**\n\n%s\n\n", orDash(it.Rationale))
		b.WriteString("**Alternatif**\n\n")
		if len(it.Alternatives) == 0 {
			b.WriteString("- -\n\n")
		} else {
			for _, a := range it.Alternatives {
				fmt.Fprintf(b, "- %s\n", a)
			}
			b.WriteString("\n")
		}
	}
}

func renderStructureDocMarkdown(b *strings.Builder, content json.RawMessage) {
	var doc StructureDoc
	if err := json.Unmarshal(content, &doc); err != nil {
		b.WriteString("_Konten dokumen struktur tidak dapat dibaca._\n\n")
		return
	}
	if len(doc.Entries) == 0 {
		b.WriteString("_Belum ada entri folder._\n\n")
	} else {
		b.WriteString("**Struktur Folder**\n\n")
		for _, e := range doc.Entries {
			fmt.Fprintf(b, "- `%s` (%s)", e.Path, e.Type)
			if strings.TrimSpace(e.Description) != "" {
				fmt.Fprintf(b, " — %s", e.Description)
			}
			b.WriteString("\n")
		}
		b.WriteString("\n")
	}
	if len(doc.Modules) == 0 {
		b.WriteString("_Belum ada modul._\n\n")
		return
	}
	b.WriteString("**Modul**\n\n")
	for _, m := range doc.Modules {
		fmt.Fprintf(b, "#### %s (key: %s)\n\n", m.Name, m.Key)
		if strings.TrimSpace(m.Folder) != "" {
			fmt.Fprintf(b, "- **Folder**: `%s`\n", m.Folder)
		}
		fmt.Fprintf(b, "- **Tanggung jawab**: %s\n", orDash(m.Responsibility))
		fmt.Fprintf(b, "- **Deskripsi**: %s\n", orDash(m.Description))
		deps := "-"
		if len(m.DependsOn) > 0 {
			deps = strings.Join(m.DependsOn, ", ")
		}
		fmt.Fprintf(b, "- **Bergantung pada**: %s\n\n", deps)
	}
}

func renderDBDiagramDocMarkdown(b *strings.Builder, content json.RawMessage) {
	var doc DBDiagramDoc
	if err := json.Unmarshal(content, &doc); err != nil {
		b.WriteString("_Konten diagram database tidak dapat dibaca._\n\n")
		return
	}
	if strings.TrimSpace(doc.Source) == "" {
		b.WriteString("_Belum ada diagram database._\n\n")
		return
	}
	fmt.Fprintf(b, "- **Judul**: %s\n", orDash(doc.Title))
	if strings.TrimSpace(doc.Notes) != "" {
		fmt.Fprintf(b, "- **Catatan**: %s\n", doc.Notes)
	}
	b.WriteString("\n")
	fmt.Fprintf(b, "~~~mermaid\n%s\n~~~\n\n", doc.Source)
}

func renderArchitectureMarkdown(d ExportData) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# Arsitektur Proyek — %s\n\n", d.Project.Name)
	fmt.Fprintf(&b, "- **Project ID**: %s\n", d.Project.ID)
	fmt.Fprintf(&b, "- **Deskripsi**: %s\n", orDash(d.Project.Description))
	fmt.Fprintf(&b, "- **Diekspor**: %s\n\n", d.ExportedAt)

	b.WriteString("## Technology Stack\n\n")
	if d.Stack != "" {
		b.WriteString(d.Stack + "\n\n")
	} else {
		b.WriteString("_Belum ada catatan stack._\n\n")
	}

	b.WriteString("## Dokumen Arsitektur\n\n")
	var decDoc, stDoc, dbDoc *ExportDocument
	if d.ArchitectureDocuments != nil {
		decDoc = exportDocumentByTab(d.ArchitectureDocuments, DocTabDecisions)
		stDoc = exportDocumentByTab(d.ArchitectureDocuments, DocTabStructure)
		dbDoc = exportDocumentByTab(d.ArchitectureDocuments, DocTabDBDiagram)
	}

	writeDocumentHeader(&b, "Keputusan", decDoc)
	if decDoc != nil {
		renderDecisionsDocMarkdown(&b, decDoc.Content)
	} else {
		b.WriteString("_Belum ada keputusan arsitektur._\n\n")
	}
	writeDocumentHeader(&b, "Struktur Folder & Modul", stDoc)
	if stDoc != nil {
		renderStructureDocMarkdown(&b, stDoc.Content)
	} else {
		b.WriteString("_Belum ada entri folder._\n\n_Belum ada modul._\n\n")
	}
	writeDocumentHeader(&b, "Diagram DB", dbDoc)
	if dbDoc != nil {
		renderDBDiagramDocMarkdown(&b, dbDoc.Content)
	} else {
		b.WriteString("_Belum ada diagram database._\n\n")
	}

	if len(d.LegacyDiagrams) > 0 {
		b.WriteString("## Diagram Lain\n\n")
		for _, dg := range d.LegacyDiagrams {
			fmt.Fprintf(&b, "### %s (%s)\n\n", dg.Title, dg.Kind)
			fmt.Fprintf(&b, "~~~%s\n%s\n~~~\n\n", dg.Kind, dg.Source)
		}
	}

	b.WriteString("## Struktur Folder\n\n")
	if d.Folder.Path == "" && len(d.Folder.Files) == 0 {
		b.WriteString("_Belum ada folder workspace._\n\n")
	} else {
		fmt.Fprintf(&b, "- **Folder workspace**: %s\n\n", orDash(d.Folder.Path))
		for _, f := range d.Folder.Files {
			if f.Language != "" {
				fmt.Fprintf(&b, "- `%s` (%s)\n", f.RelPath, f.Language)
			} else {
				fmt.Fprintf(&b, "- `%s`\n", f.RelPath)
			}
		}
		b.WriteString("\n")
	}

	b.WriteString("## Database Schema\n\n")
	if len(d.DatabaseSchemas) == 0 {
		b.WriteString("_Belum ada skema database._\n\n")
	}
	for _, sch := range d.DatabaseSchemas {
		fmt.Fprintf(&b, "### %s\n\n", sch.TableName)
		if sch.Description != "" {
			b.WriteString(sch.Description + "\n\n")
		}
		b.WriteString("| Kolom | Tipe | Nullable | Locked | Catatan |\n|---|---|---|---|---|\n")
		for _, c := range sch.Columns {
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n",
				c.Name, c.DataType, yaTidak(c.Nullable), yaTidak(c.Locked), orDash(c.Notes))
		}
		b.WriteString("\n")
	}

	b.WriteString("## API\n\n")
	if len(d.APIEndpoints) == 0 {
		b.WriteString("_Belum ada endpoint API._\n\n")
	}
	for _, ep := range d.APIEndpoints {
		fmt.Fprintf(&b, "### %s %s\n\n", ep.Method, ep.Route)
		fmt.Fprintf(&b, "- **Status**: %s\n\n", ep.Status)
		if ep.Summary != "" {
			b.WriteString(ep.Summary + "\n\n")
		}
		if ep.Description != "" {
			b.WriteString(ep.Description + "\n\n")
		}
	}

	return strings.TrimRight(b.String(), "\n") + "\n"
}
