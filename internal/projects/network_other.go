//go:build !windows

package projects

import "strings"

func detectNetworkPath(abs string) bool {
	return strings.HasPrefix(abs, `\\`)
}
