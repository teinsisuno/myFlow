//go:build !windows

package projects

import "path/filepath"

func resolveRealPath(abs string) (string, error) {
	return filepath.EvalSymlinks(abs)
}
