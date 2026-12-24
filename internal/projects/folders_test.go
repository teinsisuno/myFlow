package projects

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

func TestConnectFolderValidatesPath(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Proyek"}).Project

	validDir := env.workspaceDir(t, "valid")
	if err := mkdirAll(validDir); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	filePath := filepath.Join(validDir, "file.txt")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	insideData := filepath.Join(env.paths.Root, "workspace-inside")
	if err := mkdirAll(insideData); err != nil {
		t.Fatalf("mkdir inside: %v", err)
	}
	insideDataDir := filepath.Join(env.paths.DataDir, "sub")
	if err := mkdirAll(insideDataDir); err != nil {
		t.Fatalf("mkdir datadir: %v", err)
	}

	rawTraversal := validDir + string(os.PathSeparator) + ".." + string(os.PathSeparator) + filepath.Base(validDir)

	cases := []struct {
		name string
		path string
	}{
		{"kosong", "   "},
		{"tidak ada", filepath.Join(t.TempDir(), "tidak-ada")},
		{"bukan folder", filePath},
		{"di dalam root data", insideData},
		{"di dalam data dir", insideDataDir},
		{"data dir itu sendiri", env.paths.Root},
		{"traversal ..", rawTraversal},
		{"nama reserved", filepath.Join(t.TempDir(), "CON")},
	}
	if runtime.GOOS == "windows" {
		cases = append(cases, struct {
			name string
			path string
		}{"root drive", `C:\`})
		if sysRoot := os.Getenv("SystemRoot"); sysRoot != "" {
			if _, err := os.Stat(sysRoot); err == nil {
				cases = append(cases, struct {
					name string
					path string
				}{"system dir", sysRoot})
			}
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := env.svc.ConnectFolder(env.ctx, proj.ID, tc.path)
			ae := requireCode(t, err, apperr.CodeFSInvalidPath)
			if tc.name != "kosong" && ae.Details["field"] != "path" {
				t.Errorf("field = %v, want path", ae.Details["field"])
			}
		})
	}
	if n := env.countRows(t, "project_folders", "project_id = ?", proj.ID); n != 0 {
		t.Fatalf("folder row tersimpan saat validasi gagal: %d", n)
	}

	// Path valid tersimpan absolut & aktif.
	folder, err := env.svc.ConnectFolder(env.ctx, proj.ID, validDir)
	if err != nil {
		t.Fatalf("ConnectFolder valid: %v", err)
	}
	if folder.Kind != "connected" || !folder.IsActive || folder.IsNetwork {
		t.Errorf("folder = %+v", folder)
	}
	abs, _ := filepath.Abs(validDir)
	if !strings.EqualFold(folder.Path, abs) {
		t.Errorf("folder.Path = %q, want %q", folder.Path, abs)
	}
	if env.auditCount(t, "project.folder.attach") != 1 {
		t.Errorf("audit attach = %d", env.auditCount(t, "project.folder.attach"))
	}
	pid, details := env.auditRow(t, "project.folder.attach")
	if pid != proj.ID || !strings.Contains(details, "connected") {
		t.Errorf("audit attach = (%q, %s)", pid, details)
	}

	// Proyek tidak ada.
	if _, err := env.svc.ConnectFolder(env.ctx, "tidak-ada", validDir); err == nil {
		t.Fatal("ConnectFolder proyek tak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestCreateFolderCreatesMinimalStructure(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Proyek Baru", TemplateKey: "web-app"}).Project
	target := filepath.Join(t.TempDir(), "folder-baru")

	folder, err := env.svc.CreateFolder(env.ctx, proj.ID, target)
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	if folder.Kind != "created" || !folder.IsActive || folder.IsNetwork {
		t.Errorf("folder = %+v", folder)
	}
	abs, _ := filepath.Abs(target)
	if !strings.EqualFold(folder.Path, abs) {
		t.Errorf("folder.Path = %q, want %q", folder.Path, abs)
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		t.Fatalf("folder tidak dibuat: %v", err)
	}
	metaBytes, err := os.ReadFile(filepath.Join(target, ".myflow", "project.json"))
	if err != nil {
		t.Fatalf("metadata minimal tidak dibuat: %v", err)
	}
	var meta map[string]string
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		t.Fatalf("metadata bukan JSON: %v", err)
	}
	if meta["projectId"] != proj.ID || meta["name"] != "Proyek Baru" || meta["templateKey"] != "web-app" {
		t.Errorf("metadata = %v", meta)
	}

	// Gagal bila sudah ada / konflik.
	if _, err := env.svc.CreateFolder(env.ctx, proj.ID, target); err == nil {
		t.Fatal("CreateFolder path sudah ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeFSInvalidPath)
	}
	// Gagal bila parent tidak ada.
	if _, err := env.svc.CreateFolder(env.ctx, proj.ID, filepath.Join(t.TempDir(), "tidak-ada", "sub")); err == nil {
		t.Fatal("CreateFolder parent tidak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeFSInvalidPath)
	}
	// Gagal di dalam data root.
	if _, err := env.svc.CreateFolder(env.ctx, proj.ID, filepath.Join(env.paths.Root, "baru")); err == nil {
		t.Fatal("CreateFolder di data root harus gagal")
	} else {
		requireCode(t, err, apperr.CodeFSInvalidPath)
	}
	// Path sudah ada (file) → konflik.
	existingDir := env.workspaceDir(t, "existing")
	if err := mkdirAll(existingDir); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if _, err := env.svc.CreateFolder(env.ctx, proj.ID, existingDir); err == nil {
		t.Fatal("CreateFolder pada folder existing harus gagal")
	} else {
		requireCode(t, err, apperr.CodeFSInvalidPath)
	}
	if _, err := env.svc.CreateFolder(env.ctx, "tidak-ada", filepath.Join(t.TempDir(), "x")); err == nil {
		t.Fatal("CreateFolder proyek tak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestConnectFolderReplacesActiveAndDetach(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Proyek"}).Project
	dir1 := env.workspaceDir(t, "satu")
	dir2 := env.workspaceDir(t, "dua")
	_ = mkdirAll(dir1)
	_ = mkdirAll(dir2)

	first, err := env.svc.ConnectFolder(env.ctx, proj.ID, dir1)
	if err != nil {
		t.Fatalf("Connect dir1: %v", err)
	}
	second, err := env.svc.ConnectFolder(env.ctx, proj.ID, dir2)
	if err != nil {
		t.Fatalf("Connect dir2: %v", err)
	}
	if second.Path == first.Path {
		t.Fatal("folder kedua harus berbeda")
	}
	active, err := env.svc.GetFolder(env.ctx, proj.ID)
	if err != nil {
		t.Fatalf("GetFolder: %v", err)
	}
	if active == nil || active.ID != second.ID {
		t.Fatalf("active folder = %+v, want %s", active, second.ID)
	}
	if n := env.countRows(t, "project_folders", "project_id = ? AND is_active = 1", proj.ID); n != 1 {
		t.Errorf("jumlah folder aktif = %d, want 1", n)
	}
	if n := env.countRows(t, "project_folders", "project_id = ? AND is_active = 0", proj.ID); n != 1 {
		t.Errorf("folder lama tidak dinonaktifkan: %d", n)
	}
	if n := env.auditCount(t, "project.folder.attach"); n != 2 {
		t.Errorf("audit attach = %d, want 2", n)
	}

	if err := env.svc.DetachFolder(env.ctx, proj.ID); err != nil {
		t.Fatalf("DetachFolder: %v", err)
	}
	active, err = env.svc.GetFolder(env.ctx, proj.ID)
	if err != nil || active != nil {
		t.Fatalf("GetFolder setelah detach = %+v, %v", active, err)
	}
	// Detach idempoten; audit hanya sekali.
	if err := env.svc.DetachFolder(env.ctx, proj.ID); err != nil {
		t.Fatalf("DetachFolder kedua: %v", err)
	}
	if n := env.auditCount(t, "project.folder.detach"); n != 1 {
		t.Errorf("audit detach = %d, want 1", n)
	}
	if err := env.svc.DetachFolder(env.ctx, "tidak-ada"); err == nil {
		t.Fatal("DetachFolder proyek tak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestChangeFolderSwitchesToExistingFolder(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Proyek"}).Project
	dir1 := env.workspaceDir(t, "a")
	dir2 := env.workspaceDir(t, "b")
	_ = mkdirAll(dir2)

	if _, err := env.svc.CreateFolder(env.ctx, proj.ID, dir1); err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}
	changed, err := env.svc.ChangeFolder(env.ctx, proj.ID, dir2)
	if err != nil {
		t.Fatalf("ChangeFolder: %v", err)
	}
	if changed.Kind != "connected" {
		t.Errorf("kind = %q, want connected", changed.Kind)
	}
	if _, err := env.svc.ChangeFolder(env.ctx, proj.ID, filepath.Join(t.TempDir(), "hilang")); err == nil {
		t.Fatal("ChangeFolder path tidak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeFSInvalidPath)
	}
}

func TestCreateProjectWithFolderModes(t *testing.T) {
	env := newTestEnv(t)

	newDir := filepath.Join(t.TempDir(), "proyek-baru")
	detail := env.mustCreate(t, ProjectInput{
		Name:       "Dengan Folder Baru",
		FolderMode: "create",
		FolderPath: newDir,
	})
	if detail.Project.Folder == nil || detail.Project.Folder.Kind != "created" {
		t.Fatalf("folder = %+v", detail.Project.Folder)
	}
	if _, err := os.Stat(newDir); err != nil {
		t.Errorf("folder tidak dibuat di disk: %v", err)
	}
	if n := env.countRows(t, "project_folders", "project_id = ? AND is_active = 1", detail.Project.ID); n != 1 {
		t.Errorf("folder row = %d", n)
	}

	existing := env.workspaceDir(t, "existing-connect")
	_ = mkdirAll(existing)
	detail2 := env.mustCreate(t, ProjectInput{
		Name:       "Dengan Folder Ada",
		FolderMode: "connect",
		FolderPath: existing,
	})
	if detail2.Project.Folder == nil || detail2.Project.Folder.Kind != "connected" {
		t.Fatalf("folder connect = %+v", detail2.Project.Folder)
	}

	// Folder gagal → proyek tidak dibuat.
	before := env.countRows(t, "projects", "")
	_, err := env.svc.Create(env.ctx, ProjectInput{
		Name:       "Gagal Folder",
		FolderMode: "create",
		FolderPath: filepath.Join(env.paths.Root, "tidak-boleh"),
	})
	requireCode(t, err, apperr.CodeFSInvalidPath)
	if after := env.countRows(t, "projects", ""); after != before {
		t.Errorf("project bertambah %d padahal folder gagal", after-before)
	}

	// "none" eksplisit = tanpa folder.
	detail3 := env.mustCreate(t, ProjectInput{Name: "Tanpa Folder", FolderMode: "none"})
	if detail3.Project.Folder != nil {
		t.Errorf("folder = %+v, want nil", detail3.Project.Folder)
	}
}

func TestNetworkFolderFlaggedAndCreateRejected(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Proyek"}).Project
	dir := env.workspaceDir(t, "net")
	_ = mkdirAll(dir)

	// Simulasi drive jaringan lewat hook service (UNC asli tidak tersedia di test).
	env.svc.detectNetwork = func(string) bool { return true }
	folder, err := env.svc.ConnectFolder(env.ctx, proj.ID, dir)
	if err != nil {
		t.Fatalf("ConnectFolder network: %v", err)
	}
	if !folder.IsNetwork {
		t.Errorf("folder jaringan harus ditandai isNetwork=true: %+v", folder)
	}
	if _, err := env.svc.CreateFolder(env.ctx, proj.ID, filepath.Join(t.TempDir(), "baru-di-net")); err == nil {
		t.Fatal("CreateFolder di network harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeFSInvalidPath)
	}

	// Deteksi default: UNC dianggap jaringan.
	if !detectNetworkPath(`\\server\share\folder`) {
		t.Error("UNC path harus terdeteksi sebagai jaringan")
	}
}

func TestSymlinkEscapeToDataDirRejected(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Proyek"}).Project
	target := filepath.Join(env.paths.Root, "rahasia")
	if err := mkdirAll(target); err != nil {
		t.Fatalf("mkdir target: %v", err)
	}
	link := filepath.Join(t.TempDir(), "tautan")

	// Symlink butuh hak istimewa di Windows; junction tidak. Keduanya
	// di-resolve oleh filepath.EvalSymlinks.
	if err := os.Symlink(target, link); err != nil {
		if runtime.GOOS != "windows" {
			t.Skipf("symlink tidak tersedia: %v", err)
		}
		cmd := exec.Command("cmd", "/c", "mklink", "/J", link, target)
		if out, jerr := cmd.CombinedOutput(); jerr != nil {
			t.Skipf("symlink/junction tidak dapat dibuat: %v (%s)", jerr, string(out))
		}
	}
	defer func() { _ = os.Remove(link) }()

	if _, err := env.svc.ConnectFolder(env.ctx, proj.ID, link); err == nil {
		t.Fatal("ConnectFolder lewat symlink ke data dir harus ditolak")
	} else {
		requireCode(t, err, apperr.CodeFSInvalidPath)
	}
}

func TestScanFolderMissingFolderFails(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Proyek"}).Project
	if _, err := env.svc.ScanFolder(env.ctx, proj.ID); err == nil {
		t.Fatal("ScanFolder tanpa folder harus gagal")
	} else {
		requireCode(t, err, apperr.CodeFSInvalidPath)
	}
	if _, err := env.svc.ScanFolder(env.ctx, "tidak-ada"); err == nil {
		t.Fatal("ScanFolder proyek tak ada harus gagal")
	} else {
		requireCode(t, err, apperr.CodeDBNotFound)
	}
	_ = db.NewID()
}
