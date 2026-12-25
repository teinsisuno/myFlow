//go:build !windows

// Package fspath menyediakan resolusi path final yang mengikuti symlink.
package fspath

import "path/filepath"

// ResolveReal mengikuti seluruh symlink pada path yang sudah ada dan
// mengembalikan path final.
func ResolveReal(abs string) (string, error) {
	return filepath.EvalSymlinks(abs)
}
