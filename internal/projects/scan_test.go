package projects

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"myflow/internal/apperr"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func sha256Hex(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func TestScanFolderIndexesFilesDetectsChangesAndExclusions(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Scan"}).Project
	ws := env.workspaceDir(t, "ws-scan")
	_ = mkdirAll(ws)

	mainGo := "package main\nfunc main() {}\n"
	writeFile(t, filepath.Join(ws, "src", "main.go"), mainGo)
	writeFile(t, filepath.Join(ws, "web", "index.html"), "<html></html>")
	writeFile(t, filepath.Join(ws, "README.md"), "# Halo")
	// Dikecualikan.
	writeFile(t, filepath.Join(ws, ".git", "config"), "[core]")
	writeFile(t, filepath.Join(ws, "node_modules", "pkg", "index.js"), "module.exports = 1")
	writeFile(t, filepath.Join(ws, "dist", "app.js"), "console.log(1)")
	writeFile(t, filepath.Join(ws, "build", "bin", "app.exe"), "binary")
	// File > 2 MiB dikecualikan.
	big := make([]byte, maxIndexFileSize+1)
	if err := os.WriteFile(filepath.Join(ws, "big.bin"), big, 0o644); err != nil {
		t.Fatalf("write big: %v", err)
	}

	if _, err := env.svc.ConnectFolder(env.ctx, proj.ID, ws); err != nil {
		t.Fatalf("ConnectFolder: %v", err)
	}

	first, err := env.svc.ScanFolder(env.ctx, proj.ID)
	if err != nil {
		t.Fatalf("ScanFolder pertama: %v", err)
	}
	if first.Files != 3 || first.Added != 3 || first.Changed != 0 || first.Removed != 0 {
		t.Fatalf("hasil scan pertama = %+v, want {Files:3 Added:3}", first)
	}
	if n := env.countRows(t, "file_index", "project_id = ?", proj.ID); n != 3 {
		t.Fatalf("baris file_index = %d, want 3", n)
	}
	var sha, lang string
	var size int
	err = env.db.QueryRowContext(env.ctx,
		`SELECT sha256, size_bytes, language FROM file_index WHERE project_id = ? AND rel_path = 'src/main.go'`, proj.ID).
		Scan(&sha, &size, &lang)
	if err != nil {
		t.Fatalf("baca file_index: %v", err)
	}
	if sha != sha256Hex(mainGo) {
		t.Errorf("sha256 = %q, want %q", sha, sha256Hex(mainGo))
	}
	if size != len(mainGo) || lang != "go" {
		t.Errorf("size=%d language=%q", size, lang)
	}
	if n := env.countRows(t, "file_index", "project_id = ? AND rel_path = 'big.bin'", proj.ID); n != 0 {
		t.Error("file > 2 MiB harus dikecualikan")
	}
	for _, excluded := range []string{".git/config", "node_modules/pkg/index.js", "dist/app.js", "build/bin/app.exe"} {
		if n := env.countRows(t, "file_index", "project_id = ? AND rel_path = ?", proj.ID, excluded); n != 0 {
			t.Errorf("path %s harus dikecualikan", excluded)
		}
	}

	// Scan ulang tanpa perubahan.
	second, err := env.svc.ScanFolder(env.ctx, proj.ID)
	if err != nil {
		t.Fatalf("ScanFolder kedua: %v", err)
	}
	if second.Files != 3 || second.Added != 0 || second.Changed != 0 || second.Removed != 0 {
		t.Fatalf("hasil scan kedua = %+v", second)
	}

	// Ubah satu, tambah satu, hapus satu.
	mainGoV2 := "package main\nfunc main() { println(1) }\n"
	writeFile(t, filepath.Join(ws, "src", "main.go"), mainGoV2)
	writeFile(t, filepath.Join(ws, "src", "util.go"), "package main\n")
	if err := os.Remove(filepath.Join(ws, "README.md")); err != nil {
		t.Fatalf("hapus README: %v", err)
	}
	third, err := env.svc.ScanFolder(env.ctx, proj.ID)
	if err != nil {
		t.Fatalf("ScanFolder ketiga: %v", err)
	}
	if third.Files != 3 || third.Added != 1 || third.Changed != 1 || third.Removed != 1 {
		t.Fatalf("hasil scan ketiga = %+v, want {Files:3 Added:1 Changed:1 Removed:1}", third)
	}
	if err := env.db.QueryRowContext(env.ctx,
		`SELECT sha256 FROM file_index WHERE project_id = ? AND rel_path = 'src/main.go'`, proj.ID).Scan(&sha); err != nil {
		t.Fatalf("baca sha baru: %v", err)
	}
	if sha != sha256Hex(mainGoV2) {
		t.Errorf("sha256 tidak diperbarui")
	}
	if n := env.countRows(t, "file_index", "project_id = ? AND rel_path = 'README.md'", proj.ID); n != 0 {
		t.Error("baris README.md harus terhapus")
	}
	if n := env.countRows(t, "file_index", "project_id = ? AND rel_path = 'src/util.go'", proj.ID); n != 1 {
		t.Error("baris src/util.go harus ditambahkan")
	}
}

func TestScanFolderDoesNotFollowLinksOutsideWorkspace(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Link"}).Project
	ws := env.workspaceDir(t, "ws-link")
	outside := env.workspaceDir(t, "outside")
	_ = mkdirAll(ws)
	_ = mkdirAll(outside)
	writeFile(t, filepath.Join(ws, "inside.txt"), "aman")
	writeFile(t, filepath.Join(outside, "rahasia.txt"), "jangan dibaca")

	link := filepath.Join(ws, "tautan")
	created := false
	if err := os.Symlink(outside, link); err == nil {
		created = true
	} else if runtime.GOOS == "windows" {
		cmd := exec.Command("cmd", "/c", "mklink", "/J", link, outside)
		if out, jerr := cmd.CombinedOutput(); jerr == nil {
			created = true
		} else {
			t.Logf("mklink /J gagal: %v (%s)", jerr, out)
		}
	}
	if !created {
		t.Skip("tidak dapat membuat symlink/junction untuk test")
	}
	defer func() { _ = os.Remove(link) }()

	if _, err := env.svc.ConnectFolder(env.ctx, proj.ID, ws); err != nil {
		t.Fatalf("ConnectFolder: %v", err)
	}
	// ConnectFolder me-resolve symlink ws sendiri (bukan junction di dalamnya).
	res, err := env.svc.ScanFolder(env.ctx, proj.ID)
	if err != nil {
		t.Fatalf("ScanFolder: %v", err)
	}
	if res.Files != 1 || res.Added != 1 {
		t.Fatalf("hasil scan = %+v, want hanya inside.txt", res)
	}
	if n := env.countRows(t, "file_index", "project_id = ?", proj.ID); n != 1 {
		t.Errorf("baris file_index = %d, want 1", n)
	}
	if n := env.countRows(t, "file_index", "project_id = ? AND rel_path LIKE '%rahasia%'", proj.ID); n != 0 {
		t.Error("file di luar workspace tidak boleh terindeks")
	}
}

func TestScanFolderIsolatedPerProjectAndMissingDirectory(t *testing.T) {
	env := newTestEnv(t)
	a := env.mustCreate(t, ProjectInput{Name: "A"}).Project
	b := env.mustCreate(t, ProjectInput{Name: "B"}).Project
	wsA := env.workspaceDir(t, "ws-a")
	_ = mkdirAll(wsA)
	writeFile(t, filepath.Join(wsA, "same.txt"), "A")
	if _, err := env.svc.ConnectFolder(env.ctx, a.ID, wsA); err != nil {
		t.Fatalf("Connect A: %v", err)
	}
	if _, err := env.svc.ScanFolder(env.ctx, a.ID); err != nil {
		t.Fatalf("Scan A: %v", err)
	}
	if n := env.countRows(t, "file_index", "project_id = ?", b.ID); n != 0 {
		t.Errorf("file_index proyek B = %d, want 0", n)
	}

	// Folder hilang dari disk → error jelas.
	wsGone := env.workspaceDir(t, "ws-gone")
	_ = mkdirAll(wsGone)
	if _, err := env.svc.ConnectFolder(env.ctx, b.ID, wsGone); err != nil {
		t.Fatalf("Connect B: %v", err)
	}
	if err := os.RemoveAll(wsGone); err != nil {
		t.Fatalf("remove ws: %v", err)
	}
	if _, err := env.svc.ScanFolder(env.ctx, b.ID); err == nil {
		t.Fatal("ScanFolder folder hilang harus gagal")
	} else {
		requireCode(t, err, apperr.CodeFSInvalidPath)
	}
}
