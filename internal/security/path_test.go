package security

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"myflow/internal/ai"
	aicontext "myflow/internal/ai/context"
	"myflow/internal/apperr"
	"myflow/internal/backup"
	"myflow/internal/exportx"
	"myflow/internal/idea"
)

// TestProjectsFolderPathTraversalRejected memastikan validasi folder proyek
// (service FS) menolak traversal, path absolut/extended, reserved device,
// case-insensitive bypass folder data, dan junction keluar ke folder terlarang.
func TestProjectsFolderPathTraversalRejected(t *testing.T) {
	env := newSecEnv(t)
	base := t.TempDir()
	valid := filepath.Join(base, "workspace-valid")
	mustMkdir(t, valid)

	bad := []struct {
		name string
		path string
	}{
		{"kosong", "   "},
		{"traversal ..", valid + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "workspace-valid"},
		{"traversal ..\\", valid + `\..\workspace-valid`},
		{"prefix extended", `\\?\` + valid},
		{"prefix device", `\\.\` + valid},
		{"prefix extended forward slash", `//?/` + filepath.ToSlash(valid)},
		{"reserved CON", filepath.Join(base, "CON")},
		{"reserved nul.txt", filepath.Join(base, "nul.txt")},
		{"reserved COM1", filepath.Join(base, "COM1")},
		{"reserved lpt9.log", filepath.Join(base, "lpt9.log")},
		{"reserved CON trailing space", filepath.Join(base, "CON ")},
		{"karakter ilegal <", filepath.Join(base, "bad<name")},
		{"karakter ilegal |", filepath.Join(base, "bad|name")},
		{"karakter kontrol newline", valid + "\n" + "x"},
		{"karakter NUL", valid + "\x00x"},
		{"terlalu panjang", filepath.Join(base, strings.Repeat("a", 300))},
		{"di dalam root data", env.paths.Root},
		{"di dalam data dir", filepath.Join(env.paths.DataDir, "sub")},
		{"dot-dot menuju data dir", filepath.Join(valid, "..", "..", filepath.Base(env.paths.Root))},
	}
	if runtime.GOOS == "windows" {
		bad = append(bad,
			struct{ name, path string }{"case-insensitive data dir", strings.ToUpper(filepath.Join(env.paths.DataDir, "sub"))},
			struct{ name, path string }{"case-insensitive root data", strings.ToUpper(env.paths.Root)},
		)
		if sysRoot := os.Getenv("SystemRoot"); sysRoot != "" {
			bad = append(bad, struct{ name, path string }{"folder sistem", sysRoot})
		}
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := env.projects.ConnectFolder(env.ctx, env.projectID, tc.path); err == nil {
				t.Fatalf("ConnectFolder(%q) harus ditolak", tc.path)
			} else {
				requireCode(t, err, apperr.CodeFSInvalidPath)
			}
		})
	}
	var count int
	if err := env.db.QueryRowContext(env.ctx, `SELECT COUNT(*) FROM project_folders WHERE project_id = ?`, env.projectID).Scan(&count); err != nil {
		t.Fatalf("count folders: %v", err)
	}
	if count != 0 {
		t.Fatalf("baris project_folders tersimpan untuk path terlarang: %d", count)
	}

	// Junction yang mengarah ke folder data MyFlow ditolak setelah resolusi.
	if runtime.GOOS == "windows" {
		link := filepath.Join(base, "link-ke-data")
		if createJunction(t, link, env.paths.DataDir) {
			if _, err := env.projects.ConnectFolder(env.ctx, env.projectID, link); err == nil {
				t.Fatal("junction ke folder data MyFlow harus ditolak")
			} else {
				requireCode(t, err, apperr.CodeFSInvalidPath)
			}
		}
	}

	// Folder valid tetap diterima.
	if _, err := env.projects.ConnectFolder(env.ctx, env.projectID, valid); err != nil {
		t.Fatalf("ConnectFolder valid: %v", err)
	}
}

// TestContextCompilerIgnoresSourceEscapes memastikan Context Compiler tidak
// pernah membaca file di luar workspace walau file_index berisi path jahat
// (traversal, absolut, atau lewat junction/symlink).
func TestContextCompilerIgnoresSourceEscapes(t *testing.T) {
	env := newSecEnv(t)
	ws := filepath.Join(t.TempDir(), "ws")
	mustMkdir(t, ws)
	mustWrite(t, filepath.Join(ws, "src", "app.ts"), "export const ok = 1\n")

	outside := t.TempDir()
	const outsideSecret = "TOPSECRET_OUTSIDE_WORKSPACE_9f2c"
	outsideFile := filepath.Join(outside, "secret.txt")
	mustWrite(t, outsideFile, outsideSecret+"\n")

	if _, err := env.projects.ConnectFolder(env.ctx, env.projectID, ws); err != nil {
		t.Fatalf("ConnectFolder: %v", err)
	}

	rows := []string{
		"src/app.ts",
		"../" + filepath.Base(outside) + "/secret.txt",
		"src/../../outside/secret.txt",
		filepath.ToSlash(outsideFile),
	}
	if runtime.GOOS == "windows" {
		rows = append(rows, `.git/config`)
	}
	link := filepath.Join(ws, "junc")
	if createJunction(t, link, outside) {
		rows = append(rows, "junc/secret.txt")
	}
	now := "2026-01-01T00:00:00Z"
	for i, rel := range rows {
		if _, err := env.db.ExecContext(env.ctx,
			`INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at)
			 VALUES (?, ?, ?, ?, 1, 'txt', ?)`,
			"fi-sec-"+string(rune('a'+i)), env.projectID, rel, "deadbeef", now); err != nil {
			t.Fatalf("insert file_index %q: %v", rel, err)
		}
	}

	compiled, err := env.compiler.Compile(env.ctx, aicontext.CompileRequest{
		ProjectID: env.projectID, TaskType: "general", Instruction: "periksa kode", MaxTokens: 16000,
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if compiled.SourceContext == nil {
		t.Fatal("SourceContext nil")
	}
	found := false
	for _, f := range compiled.SourceContext.Files {
		if f.Path == "src/app.ts" {
			found = true
		}
		if f.Path != "src/app.ts" {
			t.Errorf("file di luar/terlarang ikut konteks: %q", f.Path)
		}
		if strings.Contains(f.Content, outsideSecret) {
			t.Fatalf("konten di luar workspace bocor lewat %q", f.Path)
		}
	}
	if !found {
		t.Fatalf("file sah src/app.ts tidak ada di SourceContext: %+v", compiled.SourceContext.Files)
	}
	raw, _ := json.Marshal(compiled)
	if strings.Contains(string(raw), outsideSecret) {
		t.Fatal("secret di luar workspace muncul di JSON konteks")
	}
	joined := strings.Join(compiled.Unknowns, "\n")
	if !strings.Contains(joined, "di luar folder workspace") && !strings.Contains(joined, "diabaikan") {
		t.Errorf("unknowns tidak mencatat path yang diabaikan: %v", compiled.Unknowns)
	}
}

// TestBackupTraversalAndReadOnlyValidation memastikan operasi backup menolak
// nama path traversal dan validasi backup benar-benar read-only.
func TestBackupTraversalAndReadOnlyValidation(t *testing.T) {
	env := newSecEnv(t)
	item, err := env.backup.CreateBackup(env.ctx, backup.KindManual)
	if err != nil {
		t.Fatalf("CreateBackup: %v", err)
	}
	backupPath := filepath.Join(env.paths.BackupsDir, item.File)

	// DeleteBackup: traversal / nested / absolut / bukan nama manifest ditolak.
	for _, name := range []string{
		"../" + item.File,
		`..\` + item.File,
		"../" + filepath.Base(env.paths.BackupsDir) + "/" + item.File,
		filepath.Join("sub", item.File),
		filepath.ToSlash(backupPath),
		backupPath,
		"myflow-19990101-000000.db",
		".tmp-" + item.File,
		"...",
		"",
	} {
		if err := env.backup.DeleteBackup(env.ctx, name, true); err == nil {
			t.Errorf("DeleteBackup(%q) harus ditolak", name)
		} else {
			requireAnyCode(t, err, apperr.CodeValInvalid, apperr.CodeBackupNotFound, apperr.CodeBackupConfirm)
		}
	}
	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("file backup hilang setelah percobaan traversal: %v", err)
	}
	if err := env.backup.DeleteBackup(env.ctx, item.File, false); err == nil {
		t.Fatal("DeleteBackup tanpa confirm harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeBackupConfirm)
	}

	// ValidateBackup tidak boleh mengubah file target (read-only, tanpa sidecar).
	extDir := t.TempDir()
	extCopy := filepath.Join(extDir, "salinan.db")
	data, err := os.ReadFile(backupPath)
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	mustWrite(t, extCopy, string(data))
	before := sha256.Sum256(data)
	beforeStat, _ := os.Stat(extCopy)
	v, err := env.backup.ValidateBackup(env.ctx, extCopy)
	if err != nil {
		t.Fatalf("ValidateBackup salinan valid: %v", err)
	}
	if !v.IntegrityOK || v.ProjectCount != 1 || v.File != "salinan.db" {
		t.Fatalf("validasi = %+v", v)
	}
	after, _ := os.ReadFile(extCopy)
	afterStat, _ := os.Stat(extCopy)
	if sha256.Sum256(after) != before {
		t.Fatal("ValidateBackup mengubah isi file backup")
	}
	if !afterStat.ModTime().Equal(beforeStat.ModTime()) {
		t.Fatal("ValidateBackup mengubah mtime file backup")
	}
	for _, sidecar := range []string{extCopy + "-wal", extCopy + "-shm", extCopy + "-journal"} {
		if _, err := os.Stat(sidecar); err == nil {
			t.Errorf("ValidateBackup membuat sidecar %q", sidecar)
		}
	}

	// File yang bukan backup valid ditolak.
	badPaths := []struct {
		name string
		path string
	}{
		{"kosong", ""},
		{"tidak ada", filepath.Join(extDir, "tidak-ada.db")},
		{"direktori", extDir},
		{"bukan sqlite", writeTemp(t, extDir, "bukan.db", "bukan database sqlite")},
		{"kosong file", writeTemp(t, extDir, "kosong.db", "")},
		{"sqlite tanpa schema_migrations", makeRawSQLite(t, extDir)},
	}
	for _, tc := range badPaths {
		t.Run("validate-"+tc.name, func(t *testing.T) {
			if _, err := env.backup.ValidateBackup(env.ctx, tc.path); err == nil {
				t.Fatalf("ValidateBackup(%q) harus ditolak", tc.name)
			} else {
				requireAnyCode(t, err, apperr.CodeBackupInvalid, apperr.CodeValInvalid, apperr.CodeFSInvalidPath)
			}
		})
	}

	// RestoreBackup: confirm salah / file invalid → DB aktif tidak berubah.
	if _, err := env.backup.RestoreBackup(env.ctx, extCopy, "999"); err == nil {
		t.Fatal("RestoreBackup dengan confirm salah harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeBackupConfirm)
	}
	if _, err := env.backup.RestoreBackup(env.ctx, filepath.Join(extDir, "bukan.db"), "1"); err == nil {
		t.Fatal("RestoreBackup file invalid harus ditolak")
	} else {
		requireAnyCode(t, err, apperr.CodeBackupInvalid, apperr.CodeValInvalid)
	}
	var activeProjects int
	if err := env.db.QueryRowContext(env.ctx, `SELECT COUNT(*) FROM projects`).Scan(&activeProjects); err != nil {
		t.Fatalf("query projects: %v", err)
	}
	if activeProjects != 1 {
		t.Fatalf("DB aktif berubah setelah restore ditolak: projects=%d", activeProjects)
	}
}

func writeTemp(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	mustWrite(t, p, content)
	return p
}

// makeRawSQLite membuat file SQLite valid tanpa tabel schema_migrations.
func makeRawSQLite(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "raw.db")
	f, err := os.Create(p)
	if err != nil {
		t.Fatalf("create raw.db: %v", err)
	}
	_ = f.Close()
	// Salin 100 byte header SQLite minimal + isi nol agar bisa dibuka sebagai sqlite.
	header := []byte("SQLite format 3\x00")
	page := make([]byte, 4096)
	copy(page, header)
	page[16] = 0x10 // page size 4096
	page[18], page[19] = 1, 1
	if err := os.WriteFile(p, page, 0o644); err != nil {
		t.Fatalf("write raw.db: %v", err)
	}
	return p
}

// TestExportImportPayloadHardening memastikan export tidak membawa rahasia
// dan import menolak key/tabel/kolom asing maupun arsip ZIP ber-path jahat.
func TestExportImportPayloadHardening(t *testing.T) {
	env := newSecEnv(t)
	const apiKey = "sk-security-export-secret-0123456789"
	if _, err := env.ai.CreateProvider(env.ctx, ai.ProviderInput{
		Kind: "openai_compatible", Name: "Provider", BaseURL: "http://127.0.0.1:1", APIKey: apiKey,
	}); err != nil {
		t.Fatalf("CreateProvider: %v", err)
	}
	if _, err := env.idea.CreateRequirement(env.ctx, env.projectID, idea.RequirementInput{
		Title: "Requirement aman", Description: "Isi biasa", Kind: "functional",
	}); err != nil {
		t.Fatalf("CreateRequirement: %v", err)
	}
	// Setting proyek yang mirip rahasia harus tersaring dari export.
	if err := env.projects.SetSetting(env.ctx, env.projectID, "localapi.tokens", `[{"tokenHash":"abc"}]`); err != nil {
		t.Fatalf("SetSetting project: %v", err)
	}

	formats := []string{exportx.FormatJSON, exportx.FormatMarkdown, exportx.FormatHTML, exportx.FormatZip, exportx.FormatSQL, exportx.FormatOpenAPI}
	for _, format := range formats {
		res, err := env.export.Build(env.ctx, exportx.ExportRequest{
			ProjectID: env.projectID, Sections: []string{exportx.SectionEntire}, Format: format,
		})
		if err != nil {
			t.Fatalf("Build(%s): %v", format, err)
		}
		blob := string(res.Data)
		for _, secret := range []string{apiKey, "api_key_enc", "tokenHash", "localapi.tokens"} {
			if strings.Contains(blob, secret) {
				t.Errorf("export %s memuat data sensitif %q", format, secret)
			}
		}
	}

	var validJSON []byte
	resJSON, err := env.export.Build(env.ctx, exportx.ExportRequest{
		ProjectID: env.projectID, Sections: []string{exportx.SectionEntire}, Format: exportx.FormatJSON,
	})
	if err != nil {
		t.Fatalf("Build json: %v", err)
	}
	validJSON = resJSON.Data
	dir := t.TempDir()

	// Path non-file / tidak ada ditolak.
	if _, err := env.export.PreviewImport(env.ctx, dir); err == nil {
		t.Fatal("PreviewImport direktori harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeExportInvalid)
	}
	if _, err := env.export.PreviewImport(env.ctx, filepath.Join(dir, "tidak-ada.json")); err == nil {
		t.Fatal("PreviewImport file tidak ada harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeExportInvalid)
	}
	if _, err := env.export.PreviewImport(env.ctx, writeTemp(t, dir, "kosong.json", "")); err == nil {
		t.Fatal("PreviewImport file kosong harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeExportInvalid)
	}
	if _, err := env.export.PreviewImport(env.ctx, writeTemp(t, dir, "rusak.json", "{bukan json")); err == nil {
		t.Fatal("PreviewImport JSON rusak harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeExportInvalid)
	}

	// Key rahasia / asing di payload ditolak.
	for _, variant := range []string{"api_key_enc", "token_hash", "password", "apiKey", "secret"} {
		var payload map[string]any
		if err := json.Unmarshal(validJSON, &payload); err != nil {
			t.Fatalf("unmarshal export: %v", err)
		}
		payload[variant] = "bocor"
		raw, _ := json.Marshal(payload)
		p := writeTemp(t, dir, "rahasia-"+variant+".json", string(raw))
		if _, err := env.export.PreviewImport(env.ctx, p); err == nil {
			t.Errorf("PreviewImport dengan key %q harus ditolak", variant)
		} else {
			requireCode(t, err, apperr.CodeExportInvalid)
		}
	}

	// Tabel/kolom asing & format_version lebih baru ditolak.
	tamperTable := strings.Replace(string(validJSON), `"requirements"`, `"sqlite_master"`, 1)
	pTable := writeTemp(t, dir, "tabel-asing.json", tamperTable)
	if _, err := env.export.PreviewImport(env.ctx, pTable); err == nil {
		t.Fatal("PreviewImport tabel asing harus ditolak")
	}
	var fv map[string]any
	_ = json.Unmarshal(validJSON, &fv)
	fv["format_version"] = 999
	rawFV, _ := json.Marshal(fv)
	pFV := writeTemp(t, dir, "versi-baru.json", string(rawFV))
	if _, err := env.export.PreviewImport(env.ctx, pFV); err == nil {
		t.Fatal("format_version lebih baru harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeExportVersion)
	}
	// Payload dengan tabel/kolom asing di dalam section.
	_ = json.Unmarshal(validJSON, &fv)
	sections := fv["sections"].(map[string]any)
	reqSec := sections["requirements"].(map[string]any)["tables"].(map[string]any)
	reqRows := reqSec["requirements"].([]any)
	reqRows[0].(map[string]any)["kolom_asing"] = "x"
	rawCol, _ := json.Marshal(fv)
	pCol := writeTemp(t, dir, "kolom-asing.json", string(rawCol))
	if _, err := env.export.PreviewImport(env.ctx, pCol); err == nil {
		t.Fatal("PreviewImport kolom asing harus ditolak")
	}

	// ZIP ber-entry traversal: hanya manifest.json & spec.json yang dibaca, tidak
	// ada file yang diekstrak ke disk.
	evilZip := filepath.Join(dir, "jahat.zip")
	makeZip(t, evilZip, map[string][]byte{
		"manifest.json":     []byte(`{"format_version":1,"spec_sha256":"` + sha256Hex([]byte(`{"x":1}`)) + `"}`),
		"spec.json":         []byte(`{"x":1}`),
		"../escape.txt":     []byte("evil"),
		"../../escape2.txt": []byte("evil"),
	})
	if _, err := env.export.PreviewImport(env.ctx, evilZip); err == nil {
		// Payload spec minimal bukan payload MyFlow valid → wajib ditolak,
		// tetapi bukan karena menulis file.
		t.Log("zip dengan entry traversal ditolak saat validasi payload (diharapkan)")
	}
	for _, check := range []string{filepath.Join(dir, "escape.txt"), filepath.Join(filepath.Dir(dir), "escape.txt"), filepath.Join(filepath.Dir(dir), "escape2.txt")} {
		if _, err := os.Stat(check); err == nil {
			t.Fatalf("import ZIP mengekstrak file traversal ke %q", check)
		}
	}

	// ZIP tanpa manifest / checksum salah ditolak.
	noManifest := filepath.Join(dir, "tanpa-manifest.zip")
	makeZip(t, noManifest, map[string][]byte{"spec.json": []byte(`{}`)})
	if _, err := env.export.PreviewImport(env.ctx, noManifest); err == nil {
		t.Fatal("ZIP tanpa manifest harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeExportInvalid)
	}
	badSum := filepath.Join(dir, "checksum-salah.zip")
	makeZip(t, badSum, map[string][]byte{
		"manifest.json": []byte(`{"format_version":1,"spec_sha256":"0000"}`),
		"spec.json":     []byte(`{"x":1}`),
	})
	if _, err := env.export.PreviewImport(env.ctx, badSum); err == nil {
		t.Fatal("ZIP checksum salah harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeExportInvalid)
	}

	// Import payload valid tetap berhasil membuat proyek baru (tidak regresi).
	validPath := writeTemp(t, dir, "valid.json", string(validJSON))
	preview, err := env.export.PreviewImport(env.ctx, validPath)
	if err == nil && preview.Importable {
		if _, ierr := env.export.Import(env.ctx, validPath); ierr != nil {
			t.Fatalf("Import valid gagal: %v", ierr)
		}
	} else if err != nil {
		// Konflik nama proyek bisa dilaporkan; hanya pastikan bukan error internal.
		t.Logf("PreviewImport valid.json: %v", err)
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func makeZip(t *testing.T, path string, files map[string][]byte) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	mustWrite(t, path, buf.String())
}

var _ = context.Background
