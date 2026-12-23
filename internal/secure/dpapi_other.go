//go:build !windows

package secure

import "errors"

var errUnsupported = errors.New("secure: DPAPI hanya tersedia di Windows")

// Protect tidak didukung di luar Windows.
func Protect([]byte) ([]byte, error) { return nil, errUnsupported }

// Unprotect tidak didukung di luar Windows.
func Unprotect([]byte) ([]byte, error) { return nil, errUnsupported }
