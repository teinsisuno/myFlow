//go:build windows

package projects

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestScanFolderSkipsLockedFileInsteadOfFailing(t *testing.T) {
	env := newTestEnv(t)
	proj := env.mustCreate(t, ProjectInput{Name: "Lock"}).Project
	ws := env.workspaceDir(t, "ws-lock")
	_ = mkdirAll(ws)
	writeFile(t, filepath.Join(ws, "ok.txt"), "aman")
	lockedPath := filepath.Join(ws, "locked.txt")
	writeFile(t, lockedPath, "terkunci")

	p, err := windows.UTF16PtrFromString(lockedPath)
	if err != nil {
		t.Fatalf("UTF16PtrFromString: %v", err)
	}
	// Handle eksklusif (share mode 0) → file tidak dapat dibaca oleh scanner.
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Skipf("tidak dapat mengunci file untuk test: %v", err)
	}
	defer func() { _ = windows.CloseHandle(h) }()

	if _, err := env.svc.ConnectFolder(env.ctx, proj.ID, ws); err != nil {
		t.Fatalf("ConnectFolder: %v", err)
	}
	res, err := env.svc.ScanFolder(env.ctx, proj.ID)
	if err != nil {
		t.Fatalf("ScanFolder harus melewati file terkunci, bukan gagal: %v", err)
	}
	if res.Files != 1 || res.Added != 1 {
		t.Fatalf("hasil scan = %+v, want hanya ok.txt", res)
	}
	if n := env.countRows(t, "file_index", "project_id = ? AND rel_path = 'ok.txt'", proj.ID); n != 1 {
		t.Error("ok.txt harus terindeks")
	}
	if n := env.countRows(t, "file_index", "project_id = ? AND rel_path = 'locked.txt'", proj.ID); n != 0 {
		t.Error("file terkunci tidak boleh terindeks")
	}
}
