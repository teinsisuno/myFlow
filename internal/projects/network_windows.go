//go:build windows

package projects

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func detectNetworkPath(abs string) bool {
	if strings.HasPrefix(abs, `\\`) && !strings.HasPrefix(abs, `\\?\`) && !strings.HasPrefix(abs, `\\.\`) {
		return true
	}
	vol := filepath.VolumeName(abs)
	if len(vol) == 2 && vol[1] == ':' {
		p, err := windows.UTF16PtrFromString(vol + `\`)
		if err == nil {
			return windows.GetDriveType(p) == windows.DRIVE_REMOTE
		}
	}
	return false
}
