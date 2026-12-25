package exportx

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/db"
)

const (
	maxImportBytes    = 128 << 20
	maxZipEntryBytes  = 256 << 20
	maxZipEntries     = 1000
	maxProjectNameLen = 120
	maxProjectDescLen = 2000
	maxSettingKeyLen  = 128
	maxSettingValLen  = 64 * 1024
)

func normalizeKeyToken(key string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(key) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// forbiddenSecretExact adalah nama key (dinormalisasi) yang tidak boleh ada
// dalam file import — termasuk key tersembunyi yang tidak dikenal aplikasi.
var forbiddenSecretExact = map[string]bool{
	"apikey": true, "apikeyenc": true, "secret": true, "password": true, "passwd": true,
	"token": true, "accesstoken": true, "refreshtoken": true, "tokenhash": true,
	"session": true, "sessionbin": true, "sessionhash": true, "sessiontoken": true,
	"authorization": true, "cookie": true, "credential": true, "credentials": true,
	"privatekey": true,
}

// isSecretKey mendeteksi nama key yang tampak seperti rahasia/kredensial.
// "tokens" (daftar design token) dan "design_tokens_seeded" diizinkan.
func isSecretKey(key string) bool {
	n := normalizeKeyToken(key)
	if n == "" {
		return false
	}
	if forbiddenSecretExact[n] {
		return true
	}
	if n == "tokens" || n == "designtokensseeded" {
		return false
	}
	suffixes := []string{"apikey", "apikeyenc", "secret", "secretkey", "password", "passwd", "privatekey", "tokenhash", "tokens", "token", "credential", "credentials"}
	for _, suf := range suffixes {
		if strings.HasSuffix(n, suf) {
			return true
		}
	}
	return false
}

func isKnownSection(sec string) bool {
	for _, s := range AllSections {
		if s == sec {
			return true
		}
	}
	return false
}

func tableAllowedInSection(sec, table string) bool {
	for _, t := range sectionExportTables[sec] {
		if t == table {
			return true
		}
	}
	return false
}

func decodeJSONObjectStrict(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, errors.New("data tambahan setelah JSON tidak diizinkan")
	}
	if obj == nil {
		return nil, errors.New("payload bukan objek JSON")
	}
	return obj, nil
}

func jsonInt(v any) (int, bool) {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return int(i), true
		}
	case float64:
		return int(x), true
	case int:
		return x, true
	}
	return 0, false
}

func jsonString(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

// schemaColumns membaca daftar kolom nyata tabel allowlist untuk validasi import.
func (s *Service) schemaColumns(ctx context.Context, table string) ([]string, error) {
	if !isAllowedTable(table) {
		return nil, invalidExport("table", "Tabel tidak diizinkan.")
	}
	rows, err := s.db.QueryContext(ctx, `PRAGMA table_info(`+quoteIdent(table)+`)`)
	if err != nil {
		return nil, db.MapError(err)
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, db.MapError(err)
		}
		cols = append(cols, name)
	}
	if err := rows.Err(); err != nil {
		return nil, db.MapError(err)
	}
	return cols, nil
}

func isValidCellValue(v any) bool {
	switch v.(type) {
	case nil, string, bool, json.Number, float64:
		return true
	}
	return false
}

type parsedImport struct {
	preview   ImportPreview
	payload   *Payload
	conflicts []Conflict
	warnings  []string
}

func (s *Service) readImportFile(path string) (format string, rawPayload []byte, err error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", nil, apperr.New(apperr.CodeValInvalid, "Path file import wajib diisi.").WithDetail("field", "path")
	}
	info, serr := os.Stat(path)
	if serr != nil || !info.Mode().IsRegular() {
		return "", nil, apperr.New(apperr.CodeExportInvalid, "File import tidak ditemukan atau bukan file.")
	}
	if info.Size() == 0 {
		return "", nil, apperr.New(apperr.CodeExportInvalid, "File import kosong.")
	}
	if info.Size() > maxImportBytes {
		return "", nil, apperr.New(apperr.CodeExportInvalid, "File import terlalu besar (maksimal 128 MB).")
	}
	data, rerr := os.ReadFile(path)
	if rerr != nil {
		return "", nil, apperr.Wrap(apperr.CodeFSIO, "gagal membaca file import", rerr)
	}
	isZip := bytes.HasPrefix(data, []byte("PK\x03\x04")) || strings.EqualFold(filepath.Ext(path), ".zip")
	if !isZip {
		return FormatJSON, data, nil
	}
	zr, zerr := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if zerr != nil {
		return "", nil, apperr.New(apperr.CodeExportInvalid, "Arsip ZIP rusak atau tidak valid.")
	}
	if len(zr.File) > maxZipEntries {
		return "", nil, apperr.New(apperr.CodeExportInvalid, "Arsip ZIP memuat terlalu banyak file.")
	}
	var manifestBytes, specBytes []byte
	total := int64(0)
	for _, f := range zr.File {
		if f.FileInfo().IsDir() || (f.Name != "manifest.json" && f.Name != "spec.json") {
			continue
		}
		if f.UncompressedSize64 > uint64(maxZipEntryBytes) {
			return "", nil, apperr.New(apperr.CodeExportInvalid, "Ukuran entri ZIP terlalu besar.")
		}
		rc, oerr := f.Open()
		if oerr != nil {
			return "", nil, apperr.New(apperr.CodeExportInvalid, "Gagal membaca entri ZIP.")
		}
		buf, lerr := io.ReadAll(io.LimitReader(rc, maxZipEntryBytes+1))
		_ = rc.Close()
		if lerr != nil || len(buf) > maxZipEntryBytes {
			return "", nil, apperr.New(apperr.CodeExportInvalid, "Gagal membaca entri ZIP.")
		}
		total += int64(len(buf))
		if total > maxZipEntryBytes {
			return "", nil, apperr.New(apperr.CodeExportInvalid, "Arsip ZIP terlalu besar setelah diekstrak.")
		}
		switch f.Name {
		case "manifest.json":
			manifestBytes = buf
		case "spec.json":
			specBytes = buf
		}
	}
	if manifestBytes == nil || specBytes == nil {
		return "", nil, apperr.New(apperr.CodeExportInvalid, "Arsip ZIP tidak memuat manifest.json dan spec.json MyFlow.")
	}
	manifest, merr := decodeJSONObjectStrict(manifestBytes)
	if merr != nil {
		return "", nil, apperr.New(apperr.CodeExportInvalid, "manifest.json ZIP tidak valid.")
	}
	mfv, ok := jsonInt(manifest["format_version"])
	if !ok || mfv <= 0 {
		return "", nil, apperr.New(apperr.CodeExportInvalid, "manifest.json tidak memiliki format_version yang valid.")
	}
	if mfv > FormatVersion {
		return "", nil, apperr.Newf(apperr.CodeExportVersion, "format_version %d lebih baru dari yang didukung aplikasi (%d).", mfv, FormatVersion).
			WithDetail("format_version", mfv).WithDetail("supported_format_version", FormatVersion)
	}
	if mfv != FormatVersion {
		return "", nil, apperr.Newf(apperr.CodeExportVersion, "format_version %d tidak didukung.", mfv).
			WithDetail("format_version", mfv).WithDetail("supported_format_version", FormatVersion)
	}
	if expect, ok := manifest["spec_sha256"].(string); ok && expect != "" {
		if sha256Hex(specBytes) != expect {
			return "", nil, apperr.New(apperr.CodeExportInvalid, "Checksum spec.json tidak cocok dengan manifest ZIP.")
		}
	}
	return FormatZip, specBytes, nil
}

// validatePayloadMap memvalidasi struktur payload mentah secara ketat:
// key asing/rahasia ditolak, tabel/kolom harus dikenal, tipe nilai benar,
// konflik keunikan dilaporkan.
func (s *Service) validatePayloadMap(ctx context.Context, raw map[string]any) (*Payload, []Conflict, []string, error) {
	allowedTop := map[string]bool{"format_version": true, "app_version": true, "exported_at": true, "project": true, "sections": true}
	for k := range raw {
		if isSecretKey(k) {
			return nil, nil, nil, apperr.New(apperr.CodeExportInvalid, "File memuat kunci rahasia yang tidak dikenal: "+k).WithDetail("field", k)
		}
		if !allowedTop[k] {
			return nil, nil, nil, invalidExport(k, "Kunci asing tidak dikenal pada payload: "+k)
		}
	}
	fvRaw, ok := raw["format_version"]
	if !ok {
		return nil, nil, nil, invalidExport("format_version", "format_version wajib ada.")
	}
	fv, ok := jsonInt(fvRaw)
	if !ok || fv <= 0 {
		return nil, nil, nil, invalidExport("format_version", "format_version tidak valid.")
	}
	if fv > FormatVersion {
		return nil, nil, nil, apperr.Newf(apperr.CodeExportVersion, "format_version %d lebih baru dari yang didukung aplikasi (%d).", fv, FormatVersion).
			WithDetail("format_version", fv).WithDetail("supported_format_version", FormatVersion)
	}
	if fv != FormatVersion {
		return nil, nil, nil, apperr.Newf(apperr.CodeExportVersion, "format_version %d tidak didukung.", fv).
			WithDetail("format_version", fv).WithDetail("supported_format_version", FormatVersion)
	}

	p := &Payload{FormatVersion: fv, Sections: map[string]Section{}}
	if v, exists := raw["app_version"]; exists {
		str, ok := jsonString(v)
		if !ok {
			return nil, nil, nil, invalidExport("app_version", "app_version harus string.")
		}
		p.AppVersion = str
	}
	if v, exists := raw["exported_at"]; exists {
		str, ok := jsonString(v)
		if !ok {
			return nil, nil, nil, invalidExport("exported_at", "exported_at harus string.")
		}
		p.ExportedAt = str
	}

	// project
	projRaw, ok := raw["project"].(map[string]any)
	if !ok {
		return nil, nil, nil, invalidExport("project", "Objek project wajib ada.")
	}
	allowedProj := map[string]bool{"name": true, "description": true, "template_key": true, "settings": true}
	for k := range projRaw {
		if isSecretKey(k) {
			return nil, nil, nil, apperr.New(apperr.CodeExportInvalid, "File memuat kunci rahasia yang tidak dikenal: "+k).WithDetail("field", k)
		}
		if !allowedProj[k] {
			return nil, nil, nil, invalidExport("project."+k, "Kunci asing tidak dikenal pada project: "+k)
		}
	}
	name, ok := jsonString(projRaw["name"])
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return nil, nil, nil, invalidExport("project.name", "Nama proyek wajib ada dan berupa string.")
	}
	if len([]rune(name)) > maxProjectNameLen {
		return nil, nil, nil, invalidExport("project.name", "Nama proyek terlalu panjang.")
	}
	p.Project.Name = name
	if v, exists := projRaw["description"]; exists && v != nil {
		str, ok := jsonString(v)
		if !ok {
			return nil, nil, nil, invalidExport("project.description", "Deskripsi proyek harus string.")
		}
		if len([]rune(str)) > maxProjectDescLen {
			return nil, nil, nil, invalidExport("project.description", "Deskripsi proyek terlalu panjang.")
		}
		p.Project.Description = str
	}
	if v, exists := projRaw["template_key"]; exists && v != nil {
		str, ok := jsonString(v)
		if !ok {
			return nil, nil, nil, invalidExport("project.template_key", "template_key harus string.")
		}
		p.Project.TemplateKey = strings.TrimSpace(str)
	}
	if v, exists := projRaw["settings"]; exists && v != nil {
		sm, ok := v.(map[string]any)
		if !ok {
			return nil, nil, nil, invalidExport("project.settings", "settings harus objek.")
		}
		settings := map[string]string{}
		for k, val := range sm {
			if isSecretKey(k) {
				return nil, nil, nil, apperr.New(apperr.CodeExportInvalid, "File memuat kunci rahasia pada settings: "+k).WithDetail("field", "project.settings."+k)
			}
			if len(k) > maxSettingKeyLen {
				return nil, nil, nil, invalidExport("project.settings", "Key setting terlalu panjang.")
			}
			str, ok := jsonString(val)
			if !ok {
				return nil, nil, nil, invalidExport("project.settings."+k, "Nilai setting harus string.")
			}
			if len(str) > maxSettingValLen {
				return nil, nil, nil, invalidExport("project.settings."+k, "Nilai setting terlalu panjang.")
			}
			settings[k] = str
		}
		p.Project.Settings = settings
	}

	// sections
	sectionsRaw, ok := raw["sections"].(map[string]any)
	if !ok {
		return nil, nil, nil, invalidExport("sections", "Objek sections wajib ada.")
	}
	colCache := map[string]map[string]bool{}
	columnsOf := func(table string) (map[string]bool, error) {
		if cols, ok := colCache[table]; ok {
			return cols, nil
		}
		cols, err := s.schemaColumns(ctx, table)
		if err != nil {
			return nil, err
		}
		set := make(map[string]bool, len(cols))
		for _, c := range cols {
			set[c] = true
		}
		colCache[table] = set
		return set, nil
	}

	for secName, secVal := range sectionsRaw {
		if !isKnownSection(secName) {
			return nil, nil, nil, invalidExport("sections."+secName, "Bagian export tidak dikenal: "+secName)
		}
		secMap, ok := secVal.(map[string]any)
		if !ok {
			return nil, nil, nil, invalidExport("sections."+secName, "Section harus berupa objek.")
		}
		allowedSec := map[string]bool{"tables": true, "context": true, "summary": true}
		for k := range secMap {
			if !allowedSec[k] {
				return nil, nil, nil, invalidExport("sections."+secName+"."+k, "Kunci asing tidak dikenal pada section: "+k)
			}
		}
		sec := Section{}
		if tablesRaw, exists := secMap["tables"]; exists && tablesRaw != nil {
			tablesMap, ok := tablesRaw.(map[string]any)
			if !ok {
				return nil, nil, nil, invalidExport("sections."+secName+".tables", "tables harus objek.")
			}
			sec.Tables = map[string][]map[string]any{}
			for table, rowsRaw := range tablesMap {
				if !tableAllowedInSection(secName, table) {
					return nil, nil, nil, invalidExport("sections."+secName+".tables."+table, "Tabel tidak dikenal pada bagian "+secName+": "+table)
				}
				allowedCols, err := columnsOf(table)
				if err != nil {
					return nil, nil, nil, err
				}
				rowsAny, ok := rowsRaw.([]any)
				if !ok {
					return nil, nil, nil, invalidExport("sections."+secName+".tables."+table, "Daftar baris tidak valid.")
				}
				rows := make([]map[string]any, 0, len(rowsAny))
				for i, rAny := range rowsAny {
					rowMap, ok := rAny.(map[string]any)
					if !ok {
						return nil, nil, nil, invalidExport("sections."+secName+".tables."+table, "Baris harus berupa objek.")
					}
					row := make(map[string]any, len(rowMap))
					for col, val := range rowMap {
						if isSecretKey(col) {
							return nil, nil, nil, apperr.New(apperr.CodeExportInvalid, "File memuat kolom rahasia yang tidak dikenal: "+col).WithDetail("field", "sections."+secName+".tables."+table+"."+col)
						}
						if !allowedCols[col] {
							return nil, nil, nil, invalidExport("sections."+secName+".tables."+table+"."+col, "Kolom asing tidak dikenal pada tabel "+table+": "+col)
						}
						if !isValidCellValue(val) {
							return nil, nil, nil, invalidExport("sections."+secName+".tables."+table, "Nilai sel harus primitif (baris "+string(rune('0'+i%10))+").")
						}
						row[col] = val
					}
					rows = append(rows, row)
				}
				sec.Tables[table] = rows
			}
		}
		if ctxRaw, exists := secMap["context"]; exists && ctxRaw != nil {
			cm, ok := ctxRaw.(map[string]any)
			if !ok {
				return nil, nil, nil, invalidExport("sections."+secName+".context", "context harus objek.")
			}
			sec.Context = cm
		}
		if sumRaw, exists := secMap["summary"]; exists && sumRaw != nil {
			sm, ok := sumRaw.(map[string]any)
			if !ok {
				return nil, nil, nil, invalidExport("sections."+secName+".summary", "summary harus objek.")
			}
			sec.Summary = sm
		}
		p.Sections[secName] = sec
	}

	// --- Konflik & referensi ---
	conflicts := []Conflict{}
	seenID := map[string]string{} // old id -> table
	idByTable := map[string]map[string]bool{}
	checkDup := func(entity, table, col string, skipEmpty bool) {
		seen := map[string]bool{}
		for _, row := range rowsOf(p, SectionOfTable[table], table) {
			val := asString(row[col])
			if val == "" && skipEmpty {
				continue
			}
			if seen[val] {
				conflicts = append(conflicts, Conflict{Entity: entity, Value: val, Reason: "nilai ganda dalam file import (" + table + "." + col + ")"})
				continue
			}
			seen[val] = true
		}
	}
	for _, table := range importTableOrder {
		secName := SectionOfTable[table]
		rows := rowsOf(p, secName, table)
		if len(rows) == 0 {
			continue
		}
		idByTable[table] = map[string]bool{}
		for _, row := range rows {
			id := asString(row["id"])
			if id == "" {
				return nil, nil, nil, invalidExport("sections."+secName+".tables."+table, "Baris tabel "+table+" tidak memiliki id.")
			}
			if prev, dup := seenID[id]; dup {
				conflicts = append(conflicts, Conflict{Entity: "id", Value: id, Reason: "ID ganda antara " + prev + " dan " + table})
				continue
			}
			seenID[id] = table
			idByTable[table][id] = true
		}
	}
	for _, table := range []string{"project_ideas"} {
		if rows := rowsOf(p, SectionOfTable[table], table); len(rows) > 1 {
			conflicts = append(conflicts, Conflict{Entity: "project_ideas", Value: asString(rows[1]["id"]), Reason: "hanya boleh satu baris project_ideas per proyek"})
		}
	}
	checkDup("node_key", "ui_nodes", "node_key", true)
	checkDup("route", "ui_pages", "route", true)
	checkDup("decision_code", "architecture_decisions", "decision_code", true)
	checkDup("token_key", "design_tokens", "token_key", true)
	checkDup("component_key", "design_components", "component_key", true)
	checkDup("module_name", "architecture_modules", "name", true)
	checkDup("table_name", "database_schemas", "table_name", true)
	checkDup("engine", "ai_agent_configs", "engine", true)

	// Referensi FK harus menunjuk ID yang ada di file.
	for _, table := range importTableOrder {
		refs := fkRefs[table]
		if len(refs) == 0 {
			continue
		}
		rows := rowsOf(p, SectionOfTable[table], table)
		cols := make([]string, 0, len(refs))
		for col := range refs {
			cols = append(cols, col)
		}
		for _, row := range rows {
			for _, col := range cols {
				val := asString(row[col])
				if val == "" {
					continue
				}
				if !idByTable[refs[col]][val] {
					conflicts = append(conflicts, Conflict{Entity: "reference", Value: col + "=" + val, Reason: "referensi tidak ditemukan pada " + refs[col]})
				}
			}
		}
	}

	warnings := []string{}
	if _, ok := p.Sections[SectionKnowledge]; ok {
		warnings = append(warnings, "knowledge_index tidak diimpor langsung; indeks pengetahuan dibangun ulang dari entitas yang diimpor.")
	}
	if sec, ok := p.Sections[SectionAIContext]; ok && len(sec.Context) > 0 {
		warnings = append(warnings, "Konteks AI hasil kompilasi tidak diimpor karena bersifat turunan.")
	}
	return p, conflicts, warnings, nil
}

func buildPreview(sourcePath, format, fileName string, p *Payload, conflicts []Conflict, warnings []string) ImportPreview {
	counts := map[string]int{}
	tableCounts := map[string]int{}
	importedSecs := []string{}
	for _, sec := range AllSections {
		s, ok := p.Sections[sec]
		if !ok {
			continue
		}
		importedSecs = append(importedSecs, sec)
		total := 0
		for table, rows := range s.Tables {
			tableCounts[table] = len(rows)
			total += len(rows)
		}
		counts[sec] = total
	}
	if counts == nil {
		counts = map[string]int{}
	}
	if warnings == nil {
		warnings = []string{}
	}
	if conflicts == nil {
		conflicts = []Conflict{}
	}
	return ImportPreview{
		SourcePath:    sourcePath,
		FileName:      fileName,
		Format:        format,
		FormatVersion: p.FormatVersion,
		AppVersion:    p.AppVersion,
		ExportedAt:    p.ExportedAt,
		Project:       p.Project,
		Sections:      importedSecs,
		Counts:        counts,
		TableCounts:   tableCounts,
		Warnings:      warnings,
		Conflicts:     conflicts,
		Importable:    len(conflicts) == 0,
	}
}

func (s *Service) parseImport(ctx context.Context, sourcePath string) (*parsedImport, error) {
	abs, err := filepath.Abs(strings.TrimSpace(sourcePath))
	if err != nil {
		return nil, apperr.New(apperr.CodeFSInvalidPath, "Path file import tidak valid.").WithDetail("field", "path")
	}
	format, raw, err := s.readImportFile(abs)
	if err != nil {
		return nil, err
	}
	rawMap, derr := decodeJSONObjectStrict(raw)
	if derr != nil {
		return nil, apperr.New(apperr.CodeExportInvalid, "File JSON tidak valid atau rusak: "+derr.Error())
	}
	payload, conflicts, warnings, verr := s.validatePayloadMap(ctx, rawMap)
	if verr != nil {
		return nil, verr
	}
	preview := buildPreview(abs, format, filepath.Base(abs), payload, conflicts, warnings)
	return &parsedImport{preview: preview, payload: payload, conflicts: conflicts, warnings: warnings}, nil
}

// PreviewImport memvalidasi file import dan mengembalikan ringkasan tanpa
// mengubah database.
func (s *Service) PreviewImport(ctx context.Context, sourcePath string) (ImportPreview, error) {
	parsed, err := s.parseImport(ctx, sourcePath)
	if err != nil {
		return ImportPreview{}, err
	}
	return parsed.preview, nil
}

func numberToValue(v any) any {
	if n, ok := v.(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			return i
		}
		if f, err := n.Float64(); err == nil {
			return f
		}
		return n.String()
	}
	return v
}

// Import membuat proyek baru dari file export dalam satu transaksi penuh
// (rollback bila gagal), memetakan ID internal baru, melaporkan konflik, dan
// menandai proyek hasil impor aktif.
func (s *Service) Import(ctx context.Context, sourcePath string) (ImportResult, error) {
	parsed, err := s.parseImport(ctx, sourcePath)
	if err != nil {
		return ImportResult{}, err
	}
	if len(parsed.conflicts) > 0 {
		return ImportResult{}, apperr.New(apperr.CodeExportConflict,
			"File import memiliki konflik keunikan; impor dibatalkan tanpa perubahan.").
			WithDetail("conflicts", parsed.conflicts)
	}
	p := parsed.payload
	projectID := db.NewID()
	now := db.NowUTC()

	// Peta ID lama → ID baru (global, dipakai untuk remap PK & FK).
	idMap := map[string]map[string]string{}
	for _, table := range importTableOrder {
		rows := rowsOf(p, SectionOfTable[table], table)
		if len(rows) == 0 {
			continue
		}
		idMap[table] = make(map[string]string, len(rows))
		for _, row := range rows {
			idMap[table][asString(row["id"])] = db.NewID()
		}
	}

	tableCounts := map[string]int{}
	secCounts := map[string]int{}
	tableCols := map[string][]string{}
	for _, table := range importTableOrder {
		rows := rowsOf(p, SectionOfTable[table], table)
		if len(rows) > 0 {
			tableCounts[table] = len(rows)
			secCounts[SectionOfTable[table]] += len(rows)
			// Kolom dibaca di luar transaksi: DB memakai satu koneksi, query
			// lewat pool di dalam tx akan menunggu koneksi yang sedang dipakai tx.
			cols, cerr := s.schemaColumns(ctx, table)
			if cerr != nil {
				return ImportResult{}, cerr
			}
			tableCols[table] = cols
		}
	}

	err = s.db.WithTx(ctx, func(tx *sql.Tx) error {
		var templateID any
		if p.Project.TemplateKey != "" {
			var tid string
			err := tx.QueryRowContext(ctx, `SELECT id FROM project_templates WHERE template_key = ?`, p.Project.TemplateKey).Scan(&tid)
			if err == nil {
				templateID = tid
			} else if !errors.Is(err, sql.ErrNoRows) {
				return db.MapError(err)
			}
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO projects(id, name, description, status, template_id, created_at, updated_at)
			VALUES (?, ?, ?, 'active', ?, ?, ?)`,
			projectID, p.Project.Name, p.Project.Description, templateID, now, now); err != nil {
			return db.MapError(err)
		}
		// project_settings
		settingKeys := make([]string, 0, len(p.Project.Settings))
		for k := range p.Project.Settings {
			settingKeys = append(settingKeys, k)
		}
		for i := 0; i < len(settingKeys); i++ {
			for j := i + 1; j < len(settingKeys); j++ {
				if settingKeys[j] < settingKeys[i] {
					settingKeys[i], settingKeys[j] = settingKeys[j], settingKeys[i]
				}
			}
		}
		for _, k := range settingKeys {
			encoded, jerr := json.Marshal(p.Project.Settings[k])
			if jerr != nil {
				return apperr.Wrap(apperr.CodeAppInternal, "gagal encode setting proyek", jerr)
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO project_settings(id, project_id, key, value_json, updated_at) VALUES (?, ?, ?, ?, ?)`,
				db.NewID(), projectID, k, string(encoded), now); err != nil {
				return db.MapError(err)
			}
		}

		// Insert entitas sesuai urutan FK.
		for _, table := range importTableOrder {
			rows := rowsOf(p, SectionOfTable[table], table)
			if len(rows) == 0 {
				continue
			}
			cols := tableCols[table]
			refs := fkRefs[table]
			for _, row := range rows {
				insertCols := make([]string, 0, len(cols))
				args := make([]any, 0, len(cols))
				for _, col := range cols {
					rawVal, present := row[col]
					if !present {
						continue
					}
					val := numberToValue(rawVal)
					switch {
					case col == "id":
						oldID := asString(val)
						newID, ok := idMap[table][oldID]
						if !ok {
							return invalidExport("sections."+SectionOfTable[table]+".tables."+table, "ID baris tidak diketahui pada tabel "+table)
						}
						val = newID
					case col == "project_id":
						val = projectID
					default:
						if refTable, isFK := refs[col]; isFK {
							oldRef := asString(val)
							if oldRef != "" {
								mapped, ok := idMap[refTable][oldRef]
								if !ok {
									return invalidExport("sections."+SectionOfTable[table]+".tables."+table,
										"Referensi "+col+" tidak ditemukan pada "+refTable)
								}
								val = mapped
							}
						}
					}
					insertCols = append(insertCols, quoteIdent(col))
					args = append(args, val)
				}
				if len(insertCols) == 0 {
					continue
				}
				placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(insertCols)), ", ")
				query := "INSERT INTO " + quoteIdent(table) + " (" + strings.Join(insertCols, ", ") + ") VALUES (" + placeholders + ")"
				if _, err := tx.ExecContext(ctx, query, args...); err != nil {
					return db.MapError(err)
				}
			}
		}

		importedSections := make([]string, 0, len(p.Sections))
		for _, sec := range AllSections {
			if _, ok := p.Sections[sec]; ok {
				importedSections = append(importedSections, sec)
			}
		}
		return audit.Log(ctx, tx, audit.Entry{
			ProjectID:  projectID,
			Action:     "project.import",
			EntityType: "project",
			EntityID:   projectID,
			Details: map[string]any{
				"name":           p.Project.Name,
				"source_file":    parsed.preview.FileName,
				"format":         parsed.preview.Format,
				"format_version": p.FormatVersion,
				"sections":       importedSections,
				"counts":         secCounts,
			},
		})
	})
	if err != nil {
		return ImportResult{}, err
	}

	reindexed := false
	if s.indexer != nil {
		if _, rerr := s.indexer.ReindexProject(ctx, projectID); rerr != nil {
			s.logWarn("gagal membangun ulang knowledge index setelah import", "project_id", projectID, "error", rerr.Error())
		} else {
			reindexed = true
		}
	}
	sections := make([]string, 0, len(p.Sections))
	for _, sec := range AllSections {
		if _, ok := p.Sections[sec]; ok {
			sections = append(sections, sec)
		}
	}
	warnings := parsed.warnings
	if warnings == nil {
		warnings = []string{}
	}
	return ImportResult{
		ProjectID:   projectID,
		ProjectName: p.Project.Name,
		Status:      "active",
		Sections:    sections,
		Counts:      secCounts,
		Warnings:    warnings,
		Reindexed:   reindexed,
	}, nil
}
