package native

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/fspath"
)

const (
	maxReadFileBytes   = 512 * 1024
	maxWriteFileBytes  = 512 * 1024
	maxListEntries     = 500
	maxSearchMatches   = 100
	maxSearchFileBytes = 512 * 1024
)

var agentErrCodes = []string{
	apperr.CodeAgentPath, apperr.CodeAgentTool, apperr.CodeAgentLimit,
	apperr.CodeAgentNoWorkspace, apperr.CodeAgentUnavailable,
}

func errPath(message string) *apperr.Error {
	return apperr.New(apperr.CodeAgentPath, message).WithDetail("field", "path")
}

func reservedDeviceName(base string) bool {
	switch base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) {
		c := base[3]
		return c >= '1' && c <= '9'
	}
	return false
}

// normalizeRelPath memvalidasi path relatif workspace (tanpa traversal,
// absolut, drive/ADS, karakter ilegal Windows, nama perangkat dicadangkan,
// atau .git). "." mengizinkan root workspace (untuk list/search).
func normalizeRelPath(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errPath("Path wajib diisi.")
	}
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return "", errPath("Path memuat karakter tidak valid.")
		}
	}
	s = strings.ReplaceAll(s, "\\", "/")
	if strings.HasPrefix(s, "/") || strings.Contains(s, ":") {
		return "", errPath("Path harus relatif terhadap folder workspace.")
	}
	if s == "." || s == "./" {
		return ".", nil
	}
	parts := strings.Split(s, "/")
	out := make([]string, 0, len(parts))
	for _, seg := range parts {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", errPath("Path tidak boleh keluar dari folder workspace.")
		}
		if strings.EqualFold(seg, ".git") {
			return "", errPath("Akses ke .git melalui agent tidak diizinkan.")
		}
		if strings.ContainsAny(seg, "<>\"|?*") {
			return "", errPath("Path memuat karakter yang tidak diizinkan.")
		}
		if strings.HasSuffix(seg, " ") || strings.HasSuffix(seg, ".") {
			return "", errPath("Segmen path tidak valid (akhiran titik/spasi).")
		}
		base := seg
		if idx := strings.IndexByte(base, '.'); idx >= 0 {
			base = base[:idx]
		}
		if reservedDeviceName(strings.ToUpper(base)) {
			return "", errPath("Nama path perangkat Windows dicadangkan: " + seg)
		}
		out = append(out, seg)
	}
	if len(out) == 0 {
		return "", errPath("Path tidak valid.")
	}
	return strings.Join(out, "/"), nil
}

func hasGitSegment(relSlash string) bool {
	for _, seg := range strings.Split(relSlash, "/") {
		if strings.EqualFold(seg, ".git") {
			return true
		}
	}
	return false
}

func withinRoot(rootReal, target string) bool {
	r, t := rootReal, target
	if runtime.GOOS == "windows" {
		r = strings.ToLower(r)
		t = strings.ToLower(t)
	}
	rel, err := filepath.Rel(r, t)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolveExistingTarget menyelesaikan symlink pada leluhur terdekat yang ada
// (atau target itu sendiri) lalu menggabungkan sisa segmen yang belum ada.
func resolveExistingTarget(path string) (string, error) {
	cur := filepath.Clean(path)
	var tail []string
	for {
		if _, err := os.Lstat(cur); err == nil {
			// fspath.ResolveReal mengikuti junction/reparse point Windows yang
			// tidak di-resolve filepath.EvalSymlinks.
			real, rerr := fspath.ResolveReal(cur)
			if rerr != nil {
				return "", errPath("Path tidak dapat diresolusi (symlink rusak/loop?).")
			}
			for i := len(tail) - 1; i >= 0; i-- {
				real = filepath.Join(real, tail[i])
			}
			return filepath.Clean(real), nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", errPath("Path tidak dapat diakses.")
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", errPath("Path tidak valid.")
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

// resolveWorkspacePath memvalidasi & meresolusi path relatif terhadap root
// workspace; menolak path keluar workspace (termasuk lewat symlink/junction).
func resolveWorkspacePath(workspace, rawRel string) (abs string, relSlash string, err error) {
	cleaned, err := normalizeRelPath(rawRel)
	if err != nil {
		return "", "", err
	}
	rootClean := filepath.Clean(workspace)
	rootReal, rerr := fspath.ResolveReal(rootClean)
	if rerr != nil {
		rootReal = rootClean
	}
	target := rootReal
	if cleaned != "." {
		target = filepath.Join(rootReal, filepath.FromSlash(cleaned))
	}
	resolved, err := resolveExistingTarget(target)
	if err != nil {
		return "", "", err
	}
	if !withinRoot(rootReal, resolved) {
		return "", "", errPath("Path berada di luar folder workspace.")
	}
	relTo, rerr := filepath.Rel(rootReal, resolved)
	if rerr != nil {
		return "", "", errPath("Path tidak valid.")
	}
	relSlash = filepath.ToSlash(relTo)
	if relSlash == "" {
		relSlash = "."
	}
	if hasGitSegment(relSlash) {
		return "", "", errPath("Akses ke .git melalui agent tidak diizinkan.")
	}
	return resolved, relSlash, nil
}

// resolveForCreate seperti resolveWorkspacePath tetapi memastikan setiap
// leluhur yang sudah ada tidak berupa file (agar MkdirAll/WriteFile aman).
func resolveForCreate(workspace, rawRel string) (string, string, error) {
	cleaned, err := normalizeRelPath(rawRel)
	if err != nil {
		return "", "", err
	}
	if cleaned == "." {
		return "", "", errPath("Path file wajib diisi.")
	}
	abs, rel, err := resolveWorkspacePath(workspace, cleaned)
	if err != nil {
		return "", "", err
	}
	return abs, rel, nil
}
