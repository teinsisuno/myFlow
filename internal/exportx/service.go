package exportx

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	aicontext "myflow/internal/ai/context"
	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
	"myflow/internal/version"
)

// Deps adalah dependensi service export/import.
type Deps struct {
	DB         *db.DB
	Logger     *slog.Logger
	Compiler   ContextCompiler
	Indexer    KnowledgeIndexer
	AppVersion string
	Now        func() time.Time
}

// Service mengelola export & import spesifikasi proyek.
type Service struct {
	db         *db.DB
	logger     *slog.Logger
	compiler   ContextCompiler
	indexer    KnowledgeIndexer
	appVersion string
	now        func() time.Time
}

// New membuat Service export/import.
func New(deps Deps) *Service {
	appVersion := deps.AppVersion
	if appVersion == "" {
		appVersion = version.Version
	}
	nowFn := deps.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Service{
		db:         deps.DB,
		logger:     deps.Logger,
		compiler:   deps.Compiler,
		indexer:    deps.Indexer,
		appVersion: appVersion,
		now:        nowFn,
	}
}

func (s *Service) logWarn(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Warn(msg, args...)
	}
}

func invalidExport(field, message string) *apperr.Error {
	return apperr.New(apperr.CodeExportInvalid, message).WithDetail("field", field)
}

// NormalizeFormat memvalidasi & menormalkan format export.
func NormalizeFormat(format string) (string, error) {
	f := strings.ToLower(strings.TrimSpace(format))
	aliases := map[string]string{
		FormatJSON:     FormatJSON,
		FormatMarkdown: FormatMarkdown,
		"md":           FormatMarkdown,
		FormatHTML:     FormatHTML,
		"htm":          FormatHTML,
		FormatZip:      FormatZip,
		FormatSQL:      FormatSQL,
		FormatOpenAPI:  FormatOpenAPI,
		"openapi.json": FormatOpenAPI,
		FormatGit:      FormatGit,
	}
	if v, ok := aliases[f]; ok {
		return v, nil
	}
	return "", apperr.Newf(apperr.CodeValInvalid, "Format export tidak didukung: %q.", format).WithDetail("field", "format")
}

func canonicalSection(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "entire", "entire_project", "all":
		return SectionEntire
	case "design_system", "designsystem", "design":
		return SectionDesign
	case "ui", "ui_ux", "ui/ux", "uiux":
		return SectionUIUX
	case "ai", "ai_context", "aicontext":
		return SectionAIContext
	case "knowledge", "full_project_knowledge", "full_knowledge":
		return SectionKnowledge
	case "requirement", "requirements":
		return SectionRequirements
	case "architecture":
		return SectionArchitecture
	case "backend":
		return SectionBackend
	}
	return ""
}

// NormalizeSections memvalidasi & menormalkan pilihan bagian export.
func NormalizeSections(sections []string) ([]string, error) {
	if len(sections) == 0 {
		return nil, apperr.New(apperr.CodeValInvalid, "Pilih minimal satu bagian untuk diekspor.").WithDetail("field", "sections")
	}
	wantAll := false
	set := map[string]bool{}
	for _, raw := range sections {
		c := canonicalSection(raw)
		if c == "" {
			return nil, apperr.Newf(apperr.CodeValInvalid, "Bagian export tidak dikenal: %q.", raw).WithDetail("field", "sections")
		}
		if c == SectionEntire {
			wantAll = true
			continue
		}
		set[c] = true
	}
	if wantAll {
		set = map[string]bool{}
		for _, sec := range AllSections {
			set[sec] = true
		}
	}
	out := make([]string, 0, len(set))
	for _, sec := range AllSections {
		if set[sec] {
			out = append(out, sec)
		}
	}
	return out, nil
}

// sanitizeSettings membuang key setting yang tampak rahasia dari export.
func sanitizeSettings(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		if isSecretKey(k) {
			continue
		}
		out[k] = v
	}
	return out
}

func (s *Service) loadProjectMeta(ctx context.Context, projectID string) (ProjectMeta, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return ProjectMeta{}, apperr.New(apperr.CodeValInvalid, "Project ID wajib diisi.").WithDetail("field", "projectId")
	}
	var meta ProjectMeta
	err := s.db.QueryRowContext(ctx, `
		SELECT p.name, p.description, COALESCE(t.template_key, '')
		FROM projects p
		LEFT JOIN project_templates t ON t.id = p.template_id
		WHERE p.id = ? AND p.deleted_at IS NULL`, projectID).Scan(&meta.Name, &meta.Description, &meta.TemplateKey)
	if errors.Is(err, sql.ErrNoRows) {
		return ProjectMeta{}, apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
	}
	if err != nil {
		return ProjectMeta{}, db.MapError(err)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT key, value_json FROM project_settings WHERE project_id = ? ORDER BY key ASC`, projectID)
	if err != nil {
		return ProjectMeta{}, db.MapError(err)
	}
	defer rows.Close()
	settings := map[string]string{}
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return ProjectMeta{}, db.MapError(err)
		}
		var value string
		if uerr := json.Unmarshal([]byte(raw), &value); uerr != nil {
			value = raw
		}
		settings[key] = value
	}
	if err := rows.Err(); err != nil {
		return ProjectMeta{}, db.MapError(err)
	}
	meta.Settings = sanitizeSettings(settings)
	return meta, nil
}

func isAllowedTable(table string) bool {
	_, ok := SectionOfTable[table]
	return ok
}

// dumpTable membaca seluruh baris proyek dari tabel allowlist secara generik.
func (s *Service) dumpTable(ctx context.Context, table, projectID string) ([]map[string]any, error) {
	if !isAllowedTable(table) {
		return nil, invalidExport("table", "Tabel tidak diizinkan.")
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT * FROM `+table+` WHERE project_id = ? ORDER BY rowid ASC`, projectID)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, db.MapError(err)
	}
	out := []map[string]any{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, db.MapError(err)
		}
		row := make(map[string]any, len(cols))
		for i, c := range cols {
			switch v := vals[i].(type) {
			case []byte:
				row[c] = string(v)
			default:
				row[c] = v
			}
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return out, nil
}

func (s *Service) buildSection(ctx context.Context, projectID, section string) (Section, error) {
	sec := Section{Tables: map[string][]map[string]any{}}
	for _, table := range sectionExportTables[section] {
		rows, err := s.dumpTable(ctx, table, projectID)
		if err != nil {
			return Section{}, err
		}
		sec.Tables[table] = rows
	}
	switch section {
	case SectionAIContext:
		if s.compiler != nil {
			compiled, err := s.compiler.Compile(ctx, aicontext.CompileRequest{
				ProjectID:   projectID,
				TaskType:    "export",
				Instruction: "Project export",
				Language:    "id",
			})
			if err != nil {
				return Section{}, err
			}
			raw, err := json.Marshal(compiled)
			if err != nil {
				return Section{}, apperr.Wrap(apperr.CodeAppInternal, "gagal encode AI context", err)
			}
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.UseNumber()
			var ctxMap map[string]any
			if err := dec.Decode(&ctxMap); err != nil {
				return Section{}, apperr.Wrap(apperr.CodeAppInternal, "gagal decode AI context", err)
			}
			sec.Context = ctxMap
			sec.Summary = map[string]any{
				"context_hash": compiled.ContextHash,
				"used_tokens":  compiled.Budget.UsedTokens,
				"max_tokens":   compiled.Budget.MaxTokens,
				"packs":        compiled.Budget.Packs,
			}
		}
	case SectionKnowledge:
		entries := sec.Tables["knowledge_index"]
		byType := map[string]int{}
		for _, r := range entries {
			byType[asString(r["entity_type"])]++
		}
		sec.Summary = map[string]any{"entries": len(entries), "by_entity_type": byType}
	}
	if len(sec.Tables) == 0 {
		sec.Tables = nil
	}
	return sec, nil
}

// Build menyusun konten export sesuai format tanpa menulis file.
func (s *Service) Build(ctx context.Context, req ExportRequest) (*ExportResult, error) {
	format, err := NormalizeFormat(req.Format)
	if err != nil {
		return nil, err
	}
	sections, err := NormalizeSections(req.Sections)
	if err != nil {
		return nil, err
	}
	meta, err := s.loadProjectMeta(ctx, req.ProjectID)
	if err != nil {
		return nil, err
	}
	now := s.now().UTC()
	payload := &Payload{
		FormatVersion: FormatVersion,
		AppVersion:    s.appVersion,
		ExportedAt:    now.Format(time.RFC3339),
		Project:       meta,
		Sections:      map[string]Section{},
	}
	for _, sec := range sections {
		built, err := s.buildSection(ctx, req.ProjectID, sec)
		if err != nil {
			return nil, err
		}
		payload.Sections[sec] = built
	}

	var data []byte
	switch format {
	case FormatJSON:
		data, err = marshalPayload(payload)
		if err != nil {
			return nil, err
		}
	case FormatMarkdown:
		data = []byte(renderMarkdown(payload, sections))
	case FormatHTML:
		data = []byte(renderHTML(payload, sections))
	case FormatZip:
		data, err = s.buildZip(payload, sections)
		if err != nil {
			return nil, err
		}
	case FormatSQL:
		data, err = s.buildSQL(ctx, req.ProjectID, payload)
		if err != nil {
			return nil, err
		}
	case FormatOpenAPI:
		data, err = s.buildOpenAPI(ctx, req.ProjectID, payload)
		if err != nil {
			return nil, err
		}
	case FormatGit:
		data, err = s.buildGitZip(ctx, req.ProjectID, meta, now)
		if err != nil {
			return nil, err
		}
	}
	fileName := exportFileName(meta.Name, sections, format, now)
	return &ExportResult{
		Data:        data,
		FileName:    fileName,
		Format:      format,
		Sections:    sections,
		ContentType: contentTypeFor(format),
		SizeBytes:   int64(len(data)),
	}, nil
}

func marshalPayload(p *Payload) ([]byte, error) {
	raw, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "gagal encode payload export", err)
	}
	return append(raw, '\n'), nil
}

func contentTypeFor(format string) string {
	switch format {
	case FormatJSON:
		return "application/json"
	case FormatMarkdown:
		return "text/markdown; charset=utf-8"
	case FormatHTML:
		return "text/html; charset=utf-8"
	case FormatZip, FormatGit:
		return "application/zip"
	case FormatSQL:
		return "application/sql; charset=utf-8"
	case FormatOpenAPI:
		return "application/json"
	}
	return "application/octet-stream"
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range s {
		if r <= unicode.MaxASCII {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteByte(' ')
		}
	}
	s = nonSlug.ReplaceAllString(strings.ToLower(b.String()), "-")
	s = strings.Trim(s, "-")
	if len(s) > 40 {
		s = strings.Trim(s[:40], "-")
	}
	if s == "" {
		s = "project"
	}
	return s
}

func extensionFor(format string) string {
	switch format {
	case FormatJSON, FormatOpenAPI:
		return ".json"
	case FormatMarkdown:
		return ".md"
	case FormatHTML:
		return ".html"
	case FormatZip, FormatGit:
		return ".zip"
	case FormatSQL:
		return ".sql"
	}
	return ".bin"
}

func exportFileName(projectName string, sections []string, format string, now time.Time) string {
	label := "project"
	if len(sections) == len(AllSections) {
		label = "entire"
	} else if len(sections) == 1 {
		label = sections[0]
	} else if len(sections) > 1 {
		label = "multiple"
	}
	return fmt.Sprintf("myflow-%s-%s-%s%s", slugify(projectName), label, now.Format("20060102-150405"), extensionFor(format))
}

// WriteExport menulis hasil export secara atomik ke targetPath lalu mencatat
// audit export.project. Mengembalikan path absolut.
func (s *Service) WriteExport(ctx context.Context, projectID string, res *ExportResult, targetPath string) (string, error) {
	if res == nil || len(res.Data) == 0 {
		return "", apperr.New(apperr.CodeAppInternal, "konten export kosong")
	}
	targetPath = strings.TrimSpace(targetPath)
	if targetPath == "" {
		return "", apperr.New(apperr.CodeValInvalid, "Path tujuan wajib diisi.").WithDetail("field", "path")
	}
	abs, err := filepath.Abs(targetPath)
	if err != nil {
		return "", apperr.New(apperr.CodeFSInvalidPath, "Path tujuan tidak valid.").WithDetail("field", "path")
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return "", apperr.Wrap(apperr.CodeFSIO, "gagal menyiapkan folder tujuan", err)
	}
	tmp := abs + ".tmp"
	if err := os.WriteFile(tmp, res.Data, 0o644); err != nil {
		return "", apperr.Wrap(apperr.CodeFSIO, "gagal menulis file export", err)
	}
	if err := os.Rename(tmp, abs); err != nil {
		_ = os.Remove(tmp)
		return "", apperr.Wrap(apperr.CodeFSIO, "gagal menyimpan file export", err)
	}
	sum := sha256.Sum256(res.Data)
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID:  projectID,
		Action:     "export.project",
		EntityType: "project",
		EntityID:   projectID,
		Details: map[string]any{
			"format":     res.Format,
			"sections":   res.Sections,
			"file":       filepath.Base(abs),
			"size_bytes": len(res.Data),
			"sha256":     hex.EncodeToString(sum[:]),
		},
	}); err != nil {
		s.logWarn("gagal menulis audit export.project", "error", err.Error())
	}
	return abs, nil
}

// --- ZIP paket spesifikasi ---

type zipManifestFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type zipManifest struct {
	FormatVersion int               `json:"format_version"`
	AppVersion    string            `json:"app_version"`
	ExportedAt    string            `json:"exported_at"`
	Format        string            `json:"format"`
	Project       string            `json:"project"`
	Sections      []string          `json:"sections"`
	SpecSHA256    string            `json:"spec_sha256"`
	Files         []zipManifestFile `json:"files"`
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (s *Service) buildZip(payload *Payload, sections []string) ([]byte, error) {
	specBytes, err := marshalPayload(payload)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := []zipManifestFile{}

	add := func(path string, data []byte) error {
		w, err := zw.Create(path)
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
		files = append(files, zipManifestFile{Path: path, SHA256: sha256Hex(data), Size: int64(len(data))})
		return nil
	}
	if err := add("spec.json", specBytes); err != nil {
		return nil, apperr.Wrap(apperr.CodeFSIO, "gagal membangun arsip ZIP", err)
	}
	for _, sec := range sections {
		part := &Payload{
			FormatVersion: payload.FormatVersion,
			AppVersion:    payload.AppVersion,
			ExportedAt:    payload.ExportedAt,
			Project:       payload.Project,
			Sections:      map[string]Section{sec: payload.Sections[sec]},
		}
		secJSON, err := marshalPayload(part)
		if err != nil {
			return nil, err
		}
		if err := add("sections/"+sec+".json", secJSON); err != nil {
			return nil, apperr.Wrap(apperr.CodeFSIO, "gagal membangun arsip ZIP", err)
		}
		if err := add("sections/"+sec+".md", []byte(renderMarkdown(part, []string{sec}))); err != nil {
			return nil, apperr.Wrap(apperr.CodeFSIO, "gagal membangun arsip ZIP", err)
		}
	}
	if err := add("README.md", []byte(renderMarkdown(payload, sections))); err != nil {
		return nil, apperr.Wrap(apperr.CodeFSIO, "gagal membangun arsip ZIP", err)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	manifest := zipManifest{
		FormatVersion: payload.FormatVersion,
		AppVersion:    payload.AppVersion,
		ExportedAt:    payload.ExportedAt,
		Format:        FormatZip,
		Project:       payload.Project.Name,
		Sections:      sections,
		SpecSHA256:    sha256Hex(specBytes),
		Files:         files,
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "gagal encode manifest ZIP", err)
	}
	if err := add("manifest.json", append(manifestBytes, '\n')); err != nil {
		return nil, apperr.Wrap(apperr.CodeFSIO, "gagal membangun arsip ZIP", err)
	}
	if err := zw.Close(); err != nil {
		return nil, apperr.Wrap(apperr.CodeFSIO, "gagal menutup arsip ZIP", err)
	}
	return buf.Bytes(), nil
}

// --- SQL: dokumentasi schema database proyek ---

func (s *Service) buildSQL(ctx context.Context, projectID string, payload *Payload) ([]byte, error) {
	var schemas, columns []map[string]any
	if sec, ok := payload.Sections[SectionBackend]; ok && sec.Tables != nil {
		schemas = sec.Tables["database_schemas"]
		columns = sec.Tables["database_columns"]
	} else {
		var err error
		if schemas, err = s.dumpTable(ctx, "database_schemas", projectID); err != nil {
			return nil, err
		}
		if columns, err = s.dumpTable(ctx, "database_columns", projectID); err != nil {
			return nil, err
		}
	}
	var b strings.Builder
	b.WriteString("-- MyFlow database schema documentation\n")
	b.WriteString("-- Project: " + oneLine(payload.Project.Name) + "\n")
	b.WriteString(fmt.Sprintf("-- format_version: %d\n", payload.FormatVersion))
	b.WriteString("-- app_version: " + oneLine(payload.AppVersion) + "\n")
	b.WriteString("-- exported_at: " + oneLine(payload.ExportedAt) + "\n")
	b.WriteString("-- CATATAN: dokumen ini hanya DDL dokumentasi schema proyek, bukan dump data.\n\n")
	if len(schemas) == 0 {
		b.WriteString("-- (belum ada schema database pada proyek ini)\n")
		return []byte(b.String()), nil
	}
	colsBySchema := map[string][]map[string]any{}
	for _, c := range columns {
		id := asString(c["schema_id"])
		colsBySchema[id] = append(colsBySchema[id], c)
	}
	for _, sc := range schemas {
		table := asString(sc["table_name"])
		desc := strings.TrimSpace(asString(sc["description"]))
		if desc != "" {
			b.WriteString("-- " + strings.ReplaceAll(desc, "\n", " ") + "\n")
		}
		b.WriteString("CREATE TABLE " + quoteIdent(table) + " (\n")
		cols := colsBySchema[asString(sc["id"])]
		lines := make([]string, 0, len(cols))
		for _, c := range cols {
			line := "  " + quoteIdent(asString(c["column_name"])) + " " + sanitizeSQLType(asString(c["data_type"]))
			if asInt(c["nullable"]) == 0 {
				line += " NOT NULL"
			}
			notes := strings.TrimSpace(asString(c["notes"]))
			if asInt(c["is_locked"]) == 1 {
				notes = strings.TrimSpace("locked " + notes)
			}
			if notes != "" {
				line += " -- " + strings.ReplaceAll(notes, "\n", " ")
			}
			lines = append(lines, line)
		}
		b.WriteString(strings.Join(lines, ",\n"))
		b.WriteString("\n);\n\n")
	}
	return []byte(b.String()), nil
}

func quoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

var sqlTypeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_ ]*(\([0-9, ]+\))?$`)

func sanitizeSQLType(t string) string {
	t = strings.TrimSpace(t)
	if t == "" || !sqlTypeRe.MatchString(t) || len(t) > 64 {
		return "TEXT"
	}
	return t
}

func oneLine(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}

// --- OpenAPI 3.0 JSON dari api_endpoints + backend_bindings ---

func parseJSONObject(raw string) map[string]any {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "{}" || raw == "null" {
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return nil
	}
	return obj
}

func openAPIPath(route string) string {
	route = strings.TrimSpace(route)
	if route == "" {
		return "/"
	}
	if !strings.HasPrefix(route, "/") {
		route = "/" + route
	}
	parts := strings.Split(route, "/")
	for i, p := range parts {
		if strings.HasPrefix(p, ":") && len(p) > 1 {
			parts[i] = "{" + p[1:] + "}"
		} else if strings.HasPrefix(p, "{") && strings.HasSuffix(p, "}") && len(p) > 2 {
			parts[i] = p
		}
	}
	return strings.Join(parts, "/")
}

var nonOpID = regexp.MustCompile(`[^a-zA-Z0-9]+`)

func (s *Service) buildOpenAPI(ctx context.Context, projectID string, payload *Payload) ([]byte, error) {
	var endpoints, bindings []map[string]any
	if sec, ok := payload.Sections[SectionBackend]; ok && sec.Tables != nil {
		endpoints = sec.Tables["api_endpoints"]
		bindings = sec.Tables["backend_bindings"]
	} else {
		var err error
		if endpoints, err = s.dumpTable(ctx, "api_endpoints", projectID); err != nil {
			return nil, err
		}
		if bindings, err = s.dumpTable(ctx, "backend_bindings", projectID); err != nil {
			return nil, err
		}
	}
	// Tabel backend bisa berada di section yang tidak diekspor; ambil terpisah
	// bila section Backend tidak ada di payload? di atas sudah ditangani.
	byEndpoint := map[string][]map[string]any{}
	for _, b := range bindings {
		eid := asString(b["endpoint_id"])
		if eid != "" {
			byEndpoint[eid] = append(byEndpoint[eid], b)
		}
	}

	sort.SliceStable(endpoints, func(i, j int) bool {
		ri, rj := asString(endpoints[i]["route"]), asString(endpoints[j]["route"])
		if ri != rj {
			return ri < rj
		}
		return asString(endpoints[i]["method"]) < asString(endpoints[j]["method"])
	})

	paths := map[string]any{}
	usedOpIDs := map[string]int{}
	bindingRefs := make([]map[string]any, 0, len(bindings))
	for _, b := range bindings {
		bindingRefs = append(bindingRefs, map[string]any{
			"node_id":     asString(b["node_id"]),
			"endpoint_id": asString(b["endpoint_id"]),
			"status":      asString(b["status"]),
		})
	}
	for _, ep := range endpoints {
		method := strings.ToLower(strings.TrimSpace(asString(ep["method"])))
		if method == "" {
			continue
		}
		p := openAPIPath(asString(ep["route"]))
		op := map[string]any{
			"operationId": "",
			"summary":     firstNonEmpty(asString(ep["summary"]), strings.ToUpper(method)+" "+p),
		}
		if d := strings.TrimSpace(asString(ep["description"])); d != "" {
			op["description"] = d
		}
		if st := asString(ep["status"]); st != "" {
			op["x-myflow-status"] = st
		}
		baseID := method + "_" + strings.Trim(nonOpID.ReplaceAllString(p, "_"), "_")
		if usedOpIDs[baseID] > 0 {
			usedOpIDs[baseID]++
			baseID = fmt.Sprintf("%s_%d", baseID, usedOpIDs[baseID]+1)
		}
		usedOpIDs[baseID]++
		op["operationId"] = baseID

		var reqSchema, respSchema map[string]any
		for _, b := range byEndpoint[asString(ep["id"])] {
			if reqSchema == nil {
				reqSchema = parseJSONObject(asString(b["request_schema_json"]))
			}
			if respSchema == nil {
				respSchema = parseJSONObject(asString(b["response_schema_json"]))
			}
		}
		if reqSchema != nil {
			op["requestBody"] = map[string]any{
				"required": true,
				"content": map[string]any{
					"application/json": map[string]any{"schema": reqSchema},
				},
			}
		}
		okResp := map[string]any{"description": "OK"}
		if respSchema != nil {
			okResp["content"] = map[string]any{
				"application/json": map[string]any{"schema": respSchema},
			}
		}
		op["responses"] = map[string]any{"200": okResp}

		pathItem, _ := paths[p].(map[string]any)
		if pathItem == nil {
			pathItem = map[string]any{}
			paths[p] = pathItem
		}
		pathItem[method] = op
	}

	doc := map[string]any{
		"openapi": "3.0.3",
		"info": map[string]any{
			"title":       payload.Project.Name + " API",
			"version":     payload.AppVersion,
			"description": strings.TrimSpace(payload.Project.Description),
		},
		"paths": paths,
		"components": map[string]any{
			"schemas": map[string]any{},
		},
		"x-myflow-export": map[string]any{
			"format_version": payload.FormatVersion,
			"exported_at":    payload.ExportedAt,
			"project":        payload.Project.Name,
			"bindings":       bindingRefs,
		},
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "gagal encode OpenAPI", err)
	}
	return append(raw, '\n'), nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// --- Git: arsip source code (git archive) dalam ZIP ---

func (s *Service) gitWorkspace(ctx context.Context, projectID string) (string, error) {
	var dir string
	err := s.db.QueryRowContext(ctx,
		`SELECT path FROM project_folders WHERE project_id = ? AND is_active = 1 LIMIT 1`, projectID).Scan(&dir)
	if errors.Is(err, sql.ErrNoRows) || strings.TrimSpace(dir) == "" {
		return "", apperr.New(apperr.CodeExportGit, "Folder workspace proyek belum dihubungkan; export Git tidak tersedia.")
	}
	if err != nil {
		return "", db.MapError(err)
	}
	if _, serr := os.Stat(filepath.Join(dir, ".git")); serr != nil {
		return "", apperr.New(apperr.CodeExportGit, "Folder workspace belum merupakan repositori Git.")
	}
	return dir, nil
}

func runGitCapture(ctx context.Context, dir string, args ...string) ([]byte, string, error) {
	runCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	full := append([]string{"-C", dir}, args...)
	cmd := exec.CommandContext(runCtx, "git", full...)
	cmd.Env = append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0", "GIT_EDITOR=true", "GIT_PAGER=cat", "LC_ALL=C", "LANG=C")
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	err := cmd.Run()
	if err != nil {
		return nil, errBuf.String(), err
	}
	return out.Bytes(), errBuf.String(), nil
}

type gitCommit struct {
	Hash    string `json:"hash"`
	Author  string `json:"author"`
	Date    string `json:"date"`
	Subject string `json:"subject"`
}

func (s *Service) buildGitZip(ctx context.Context, projectID string, meta ProjectMeta, now time.Time) ([]byte, error) {
	dir, err := s.gitWorkspace(ctx, projectID)
	if err != nil {
		return nil, err
	}
	if _, _, herr := runGitCapture(ctx, dir, "rev-parse", "--verify", "HEAD"); herr != nil {
		return nil, apperr.New(apperr.CodeExportGit, "Repositori Git belum memiliki commit untuk diarsipkan.")
	}
	logOut, _, lerr := runGitCapture(ctx, dir, "log", "-n", "200", "--format=%H%x1f%an%x1f%aI%x1f%s")
	commits := []gitCommit{}
	if lerr == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(logOut)), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			parts := strings.SplitN(line, "\x1f", 4)
			if len(parts) == 4 {
				commits = append(commits, gitCommit{Hash: parts[0], Author: parts[1], Date: parts[2], Subject: parts[3]})
			}
		}
	}
	commitsBytes, err := json.MarshalIndent(commits, "", "  ")
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAppInternal, "gagal encode riwayat Git", err)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeEntry := func(path string, data []byte) error {
		w, err := zw.Create(path)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	manifest := map[string]any{
		"format_version": FormatVersion,
		"app_version":    s.appVersion,
		"exported_at":    now.Format(time.RFC3339),
		"format":         FormatGit,
		"project":        meta.Name,
		"git_archive":    true,
		"note":           "Arsip source code via git archive (HEAD) + log commit; bukan dump folder .git.",
		"head":           "",
		"commits":        len(commits),
	}
	if head, _, herr := runGitCapture(ctx, dir, "rev-parse", "HEAD"); herr == nil {
		manifest["head"] = strings.TrimSpace(string(head))
	}
	manifestBytes, _ := json.MarshalIndent(manifest, "", "  ")
	if err := writeEntry("manifest.json", append(manifestBytes, '\n')); err != nil {
		return nil, apperr.Wrap(apperr.CodeFSIO, "gagal membangun arsip Git", err)
	}
	readme := fmt.Sprintf("# %s — Git Archive\n\n- format_version: %d\n- app_version: %s\n- exported_at: %s\n- commits: %d\n\n`git/archive.zip` adalah hasil `git archive HEAD`; `git/commits.json` berisi riwayat commit terbaru.\n",
		meta.Name, FormatVersion, s.appVersion, now.Format(time.RFC3339), len(commits))
	if err := writeEntry("README.md", []byte(readme)); err != nil {
		return nil, apperr.Wrap(apperr.CodeFSIO, "gagal membangun arsip Git", err)
	}
	if err := writeEntry("git/commits.json", append(commitsBytes, '\n')); err != nil {
		return nil, apperr.Wrap(apperr.CodeFSIO, "gagal membangun arsip Git", err)
	}

	entry, err := zw.Create("git/archive.zip")
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeFSIO, "gagal membangun arsip Git", err)
	}
	runCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, "git", "-C", dir, "archive", "--format=zip", "HEAD")
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C", "LANG=C")
	cmd.Stdout = entry
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return nil, apperr.Newf(apperr.CodeExportGit, "git archive gagal: %s", strings.TrimSpace(errBuf.String())).
			WithDetail("error", err.Error())
	}
	if err := zw.Close(); err != nil {
		return nil, apperr.Wrap(apperr.CodeFSIO, "gagal menutup arsip Git", err)
	}
	return buf.Bytes(), nil
}
