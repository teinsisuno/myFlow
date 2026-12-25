//go:build windows

// Package fspath menyediakan resolusi path final yang mengikuti symlink,
// junction, dan reparse point Windows. filepath.EvalSymlinks tidak selalu
// me-resolve junction pada Go ini; tanpa resolusi ini, junction di dalam
// workspace dapat dipakai lolos dari pemeriksaan "harus di dalam workspace".
package fspath

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// ResolveReal mengikuti seluruh symlink/junction/reparse point pada path yang
// sudah ada dan mengembalikan path final (drive asli, tanpa prefix \\?\).
func ResolveReal(abs string) (string, error) {
	p, err := windows.UTF16PtrFromString(abs)
	if err != nil {
		return "", &os.PathError{Op: "resolve", Path: abs, Err: err}
	}
	h, err := windows.CreateFile(p, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", &os.PathError{Op: "resolve", Path: abs, Err: err}
	}
	defer func() { _ = windows.CloseHandle(h) }()

	buf := make([]uint16, 512)
	for {
		n, gerr := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if gerr != nil {
			return "", &os.PathError{Op: "resolve", Path: abs, Err: gerr}
		}
		if int(n) < len(buf) {
			path := windows.UTF16ToString(buf[:n])
			if strings.HasPrefix(path, `\\?\UNC\`) {
				path = `\\` + path[len(`\\?\UNC\`):]
			} else if strings.HasPrefix(path, `\\?\`) {
				path = path[len(`\\?\`):]
			}
			return filepath.Clean(path), nil
		}
		buf = make([]uint16, n+1)
	}
}
