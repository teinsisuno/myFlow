package architecture

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"myflow/internal/db"
)

// ExportResult adalah hasil ExportArchitecture: format, nama file saran, konten.
type ExportResult struct {
	Format   string `json:"format"`
	Filename string `json:"filename"`
	Content  string `json:"content"`
}

// ExportProject adalah metadata proyek dalam export.
type ExportProject struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// ExportFile adalah satu file terindeks dalam export.
type ExportFile struct {
	RelPath  string `json:"relPath"`
	Language string `json:"language"`
}

// ExportFolder adalah folder workspace + file terindeks.
type ExportFolder struct {
	Path  string       `json:"path"`
	Files []ExportFile `json:"files"`
}

// ExportColumn adalah satu kolom database dalam export.
type ExportColumn struct {
	Name     string `json:"name"`
	DataType string `json:"dataType"`
	Nullable bool   `json:"nullable"`
	Locked   bool   `json:"locked"`
	Notes    string `json:"notes"`
}

// ExportSchema adalah satu tabel database dalam export.
type ExportSchema struct {
	TableName   string         `json:"tableName"`
	Description string         `json:"description"`
	Columns     []ExportColumn `json:"columns"`
}

// ExportEndpoint adalah satu endpoint API dalam export.
type ExportEndpoint struct {
	Method      string `json:"method"`
	Route       string `json:"route"`
	Summary     string `json:"summary"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

// ExportDocument adalah dokumen arsitektur (draft/final) dalam export.
type ExportDocument struct {
	Tab        string          `json:"tab"`
	Version    int             `json:"version"`
	Status     string          `json:"status"`
	ApprovedAt string          `json:"approvedAt"`
	Content    json.RawMessage `json:"content"`
}

// ExportData adalah struktur JSON export arsitektur.
type ExportData struct {
	ExportedAt            string           `json:"exportedAt"`
	Project               ExportProject    `json:"project"`
	Stack                 string           `json:"stack"`
	Decisions             []Decision       `json:"decisions"`
	Modules               []Module         `json:"modules"`
	Folder                ExportFolder     `json:"folder"`
	DatabaseSchemas       []ExportSchema   `json:"databaseSchemas"`
	APIEndpoints          []ExportEndpoint `json:"apiEndpoints"`
	Diagrams              []Diagram        `json:"diagrams"`
	ArchitectureDocuments []ExportDocument `json:"architectureDocuments"`
	LegacyDiagrams        []Diagram        `json:"-"`
}

// ExportArchitecture mengekspor arsitektur proyek ke Markdown atau JSON.
func (s *Service) ExportArchitecture(ctx context.Context, projectID, format string) (ExportResult, error) {
	if err := ensureProject(ctx, s.db, projectID); err != nil {
		return ExportResult{}, err
	}
	format = strings.ToLower(strings.TrimSpace(format))
	if format != "markdown" && format != "json" {
		return ExportResult{}, errInvalidField("format", "Format export harus markdown atau json.")
	}

	var proj ExportProject
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, description FROM projects WHERE id = ? AND deleted_at IS NULL`, projectID).
		Scan(&proj.ID, &proj.Name, &proj.Description)
	if errors.Is(err, sql.ErrNoRows) {
		return ExportResult{}, errProjectNotFound()
	}
	if err != nil {
		return ExportResult{}, db.MapError(err)
	}

	data := ExportData{
		ExportedAt:      db.NowUTC(),
		Project:         proj,
		Decisions:       make([]Decision, 0),
		Modules:         make([]Module, 0),
		Folder:          ExportFolder{Path: "", Files: make([]ExportFile, 0)},
		DatabaseSchemas: make([]ExportSchema, 0),
		APIEndpoints:    make([]ExportEndpoint, 0),
		Diagrams:        make([]Diagram, 0),
	}

	if data.Stack, err = s.exportStack(ctx, projectID); err != nil {
		return ExportResult{}, err
	}
	if data.Decisions, err = s.ListDecisions(ctx, projectID, ""); err != nil {
		return ExportResult{}, err
	}
	if data.Modules, err = s.ListModules(ctx, projectID); err != nil {
		return ExportResult{}, err
	}
	if data.Folder, err = s.exportFolder(ctx, projectID); err != nil {
		return ExportResult{}, err
	}
	if data.DatabaseSchemas, err = s.exportSchemas(ctx, projectID); err != nil {
		return ExportResult{}, err
	}
	if data.APIEndpoints, err = s.exportEndpoints(ctx, projectID); err != nil {
		return ExportResult{}, err
	}
	if data.Diagrams, err = s.ListDiagrams(ctx, projectID); err != nil {
		return ExportResult{}, err
	}
	if data.LegacyDiagrams, err = s.listLegacyDiagrams(ctx, projectID); err != nil {
		return ExportResult{}, err
	}
	docs, err := s.GetDocuments(ctx, projectID)
	if err != nil {
		return ExportResult{}, err
	}
	data.ArchitectureDocuments = make([]ExportDocument, 0, len(docs))
	for _, d := range docs {
		data.ArchitectureDocuments = append(data.ArchitectureDocuments, ExportDocument{
			Tab: d.Tab, Version: d.Version, Status: d.Status, ApprovedAt: d.ApprovedAt, Content: d.Content,
		})
	}

	slug := slugify(proj.Name)
	if format == "json" {
		raw, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			return ExportResult{}, errInvalidField("format", "Export JSON gagal disusun.")
		}
		return ExportResult{Format: "json", Filename: "arsitektur-" + slug + ".json", Content: string(raw) + "\n"}, nil
	}
	return ExportResult{Format: "markdown", Filename: "arsitektur-" + slug + ".md", Content: renderArchitectureMarkdown(data)}, nil
}

func (s *Service) exportStack(ctx context.Context, projectID string) (string, error) {
	var raw string
	err := s.db.QueryRowContext(ctx,
		`SELECT value_json FROM project_settings WHERE project_id = ? AND key = 'initial_stack'`, projectID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", db.MapError(err)
	}
	var stack string
	if err := json.Unmarshal([]byte(raw), &stack); err != nil {
		return "", nil
	}
	return strings.TrimSpace(stack), nil
}

func (s *Service) exportFolder(ctx context.Context, projectID string) (ExportFolder, error) {
	folder := ExportFolder{Path: "", Files: make([]ExportFile, 0)}
	err := s.db.QueryRowContext(ctx,
		`SELECT path FROM project_folders WHERE project_id = ? AND is_active = 1 LIMIT 1`, projectID).Scan(&folder.Path)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return ExportFolder{}, db.MapError(err)
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT rel_path, language FROM file_index WHERE project_id = ?
		 ORDER BY rel_path COLLATE NOCASE ASC, rel_path ASC`, projectID)
	if err != nil {
		return ExportFolder{}, db.MapError(err)
	}
	defer rows.Close()
	for rows.Next() {
		var f ExportFile
		if err := rows.Scan(&f.RelPath, &f.Language); err != nil {
			return ExportFolder{}, db.MapError(err)
		}
		folder.Files = append(folder.Files, f)
	}
	if err := rows.Err(); err != nil {
		return ExportFolder{}, db.MapError(err)
	}
	return folder, nil
}

func (s *Service) exportSchemas(ctx context.Context, projectID string) ([]ExportSchema, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.id, s.table_name, s.description, c.column_name, c.data_type, c.nullable, c.is_locked, c.notes
		FROM database_schemas s
		LEFT JOIN database_columns c ON c.schema_id = s.id
		WHERE s.project_id = ?
		ORDER BY s.table_name COLLATE NOCASE ASC, s.table_name ASC, c.position ASC, c.column_name ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	schemas := make([]ExportSchema, 0)
	lastID := ""
	for rows.Next() {
		var schemaID, tableName, tableDesc string
		var colName, colType, colNotes sql.NullString
		var nullable, locked sql.NullInt64
		if err := rows.Scan(&schemaID, &tableName, &tableDesc, &colName, &colType, &nullable, &locked, &colNotes); err != nil {
			return nil, db.MapError(err)
		}
		if schemaID != lastID {
			schemas = append(schemas, ExportSchema{TableName: tableName, Description: tableDesc, Columns: make([]ExportColumn, 0)})
			lastID = schemaID
		}
		if colName.Valid {
			cur := &schemas[len(schemas)-1]
			cur.Columns = append(cur.Columns, ExportColumn{
				Name:     colName.String,
				DataType: colType.String,
				Nullable: nullable.Int64 == 1,
				Locked:   locked.Int64 == 1,
				Notes:    colNotes.String,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return schemas, nil
}

func (s *Service) exportEndpoints(ctx context.Context, projectID string) ([]ExportEndpoint, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT method, route, summary, description, status
		FROM api_endpoints WHERE project_id = ?
		ORDER BY route COLLATE NOCASE ASC, route ASC, method ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()

	endpoints := make([]ExportEndpoint, 0)
	for rows.Next() {
		var ep ExportEndpoint
		if err := rows.Scan(&ep.Method, &ep.Route, &ep.Summary, &ep.Description, &ep.Status); err != nil {
			return nil, db.MapError(err)
		}
		endpoints = append(endpoints, ep)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return endpoints, nil
}

func orDash(value string) string {
	if strings.TrimSpace(value) == "" {
		return "-"
	}
	return value
}

func yaTidak(v bool) string {
	if v {
		return "ya"
	}
	return "tidak"
}

func slugify(name string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case !lastDash && b.Len() > 0:
			b.WriteByte('-')
			lastDash = true
		}
	}
	slug := strings.Trim(b.String(), "-")
	if slug == "" {
		slug = "proyek"
	}
	runes := []rune(slug)
	if len(runes) > 50 {
		slug = strings.Trim(string(runes[:50]), "-")
	}
	return slug
}

func renderArchitectureMarkdownLegacy(d ExportData) string {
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

	b.WriteString("## Keputusan Arsitektur\n\n")
	if len(d.Decisions) == 0 {
		b.WriteString("_Belum ada keputusan arsitektur._\n\n")
	}
	for _, dec := range d.Decisions {
		fmt.Fprintf(&b, "### %s — %s\n\n", dec.DecisionCode, dec.Title)
		fmt.Fprintf(&b, "- **Status**: **%s**\n", strings.ToUpper(dec.Status))
		fmt.Fprintf(&b, "- **Versi**: %d\n", dec.Version)
		fmt.Fprintf(&b, "- **Dibuat**: %s\n", dec.CreatedAt)
		if dec.ApprovedAt != "" {
			fmt.Fprintf(&b, "- **Disetujui**: %s\n", dec.ApprovedAt)
		}
		if dec.LockedAt != "" {
			fmt.Fprintf(&b, "- **Dikunci**: %s\n", dec.LockedAt)
		}
		fmt.Fprintf(&b, "\n**Deskripsi**\n\n%s\n\n", orDash(dec.Description))
		fmt.Fprintf(&b, "**Rasional**\n\n%s\n\n", orDash(dec.Rationale))
		b.WriteString("**Alternatif**\n\n")
		if len(dec.Alternatives) == 0 {
			b.WriteString("- -\n\n")
		} else {
			for _, a := range dec.Alternatives {
				fmt.Fprintf(&b, "- %s\n", a)
			}
			b.WriteString("\n")
		}
	}

	b.WriteString("## Modul\n\n")
	if len(d.Modules) == 0 {
		b.WriteString("_Belum ada modul._\n\n")
	}
	for _, m := range d.Modules {
		fmt.Fprintf(&b, "### %s\n\n", m.Name)
		fmt.Fprintf(&b, "- **Tanggung jawab**: %s\n", orDash(m.Responsibility))
		fmt.Fprintf(&b, "- **Deskripsi**: %s\n", orDash(m.Description))
		deps := "-"
		if len(m.DependsOn) > 0 {
			deps = strings.Join(m.DependsOn, ", ")
		}
		fmt.Fprintf(&b, "- **Bergantung pada**: %s\n\n", deps)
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

	b.WriteString("## Diagram\n\n")
	if len(d.Diagrams) == 0 {
		b.WriteString("_Belum ada diagram._\n\n")
	}
	for _, dg := range d.Diagrams {
		fmt.Fprintf(&b, "### %s (%s)\n\n", dg.Title, dg.Kind)
		fmt.Fprintf(&b, "~~~%s\n%s\n~~~\n\n", dg.Kind, dg.Source)
	}

	return strings.TrimRight(b.String(), "\n") + "\n"
}
