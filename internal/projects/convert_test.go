package projects

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestValidateFolderTargetAndSource(t *testing.T) {
	e := newTestEnv(t)
	existing := filepath.Join(t.TempDir(), "ada")
	if err := os.Mkdir(existing, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if _, err := e.svc.ValidateFolderTarget(existing); err == nil {
		t.Fatal("target yang sudah ada harus ditolak")
	} else {
		requireCode(t, err, "MF-FS-400")
	}
	if _, err := e.svc.ValidateFolderTarget(filepath.Dir(t.TempDir()) + string(os.PathSeparator) + ".." + string(os.PathSeparator) + "x"); err == nil {
		t.Fatal("target dengan traversal harus ditolak")
	} else {
		requireCode(t, err, "MF-FS-400")
	}
	newTarget := filepath.Join(t.TempDir(), "baru")
	got, err := e.svc.ValidateFolderTarget(newTarget)
	if err != nil {
		t.Fatalf("ValidateFolderTarget valid: %v", err)
	}
	if got != newTarget {
		t.Fatalf("ValidateFolderTarget = %q, want %q", got, newTarget)
	}

	abs, _, err := e.svc.ValidateFolderSource(existing)
	if err != nil {
		t.Fatalf("ValidateFolderSource valid: %v", err)
	}
	if abs == "" {
		t.Fatal("abs kosong")
	}
	if _, _, err := e.svc.ValidateFolderSource(filepath.Join(t.TempDir(), "tidak-ada")); err == nil {
		t.Fatal("sumber tidak ada harus ditolak")
	} else {
		requireCode(t, err, "MF-FS-400")
	}
}

func TestPathsOverlap(t *testing.T) {
	sep := string(os.PathSeparator)
	cases := []struct {
		a, b string
		want bool
	}{
		{sep + "a" + sep + "b", sep + "a" + sep + "b" + sep + "c", true},
		{sep + "a" + sep + "b" + sep + "c", sep + "a" + sep + "b", true},
		{sep + "a" + sep + "b", sep + "a" + sep + "b", true},
		{sep + "a" + sep + "b", sep + "a" + sep + "bc", false},
	}
	for _, c := range cases {
		if got := PathsOverlap(c.a, c.b); got != c.want {
			t.Errorf("PathsOverlap(%q,%q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestAttachPreparedFolder(t *testing.T) {
	e := newTestEnv(t)
	proj := e.mustCreate(t, ProjectInput{Name: "Convert", FolderMode: "none"})
	dir1 := filepath.Join(t.TempDir(), "satu")
	dir2 := filepath.Join(t.TempDir(), "dua")
	for _, d := range []string{dir1, dir2} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
	}
	f1, err := e.svc.AttachPreparedFolder(e.ctx, proj.Project.ID, dir1)
	if err != nil {
		t.Fatalf("AttachPreparedFolder: %v", err)
	}
	if f1.Kind != "created" || !f1.IsActive {
		t.Fatalf("folder = %+v, want kind created aktif", f1)
	}
	if _, err := e.svc.AttachPreparedFolder(e.ctx, proj.Project.ID, dir2); err != nil {
		t.Fatalf("AttachPreparedFolder 2: %v", err)
	}
	if n := e.countRows(t, "project_folders", "project_id = ? AND is_active = 1", proj.Project.ID); n != 1 {
		t.Fatalf("folder aktif = %d, want 1", n)
	}
	if n := e.auditCount(t, "project.folder.attach"); n != 2 {
		t.Fatalf("audit attach = %d, want 2", n)
	}
	if _, err := e.svc.AttachPreparedFolder(e.ctx, proj.Project.ID, filepath.Join(t.TempDir(), "hilang")); err == nil {
		t.Fatal("folder tidak ada harus ditolak")
	}
}

func TestWriteWorkspaceMarker(t *testing.T) {
	e := newTestEnv(t)
	proj := e.mustCreate(t, ProjectInput{Name: "Marker", FolderMode: "none"})
	dir := filepath.Join(t.TempDir(), "proj")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	err := e.svc.WriteWorkspaceMarker(proj.Project.ID, proj.Project.Name, "blank", dir, map[string]string{"sourceKind": "copy"})
	if err != nil {
		t.Fatalf("WriteWorkspaceMarker: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ".myflow", "project.json"))
	if err != nil {
		t.Fatalf("baca marker: %v", err)
	}
	var meta map[string]string
	if err := json.Unmarshal(raw, &meta); err != nil {
		t.Fatalf("decode marker: %v", err)
	}
	if meta["projectId"] != proj.Project.ID || meta["sourceKind"] != "copy" || meta["createdAt"] == "" {
		t.Fatalf("marker = %#v", meta)
	}

	bad := filepath.Join(t.TempDir(), "bad")
	if err := os.Mkdir(bad, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bad, ".myflow"), []byte("x"), 0o644); err != nil {
		t.Fatalf("write .myflow: %v", err)
	}
	if err := e.svc.WriteWorkspaceMarker(proj.Project.ID, "Bad", "blank", bad, nil); err == nil {
		t.Fatal(".myflow berupa file harus ditolak")
	} else {
		requireCode(t, err, "MF-FS-400")
	}
}
