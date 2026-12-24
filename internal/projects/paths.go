package projects

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"myflow/internal/apperr"
)

const maxWorkspacePathLen = 260

// Nama perangkat Windows yang dicadangkan (PRD §7.5).
var reservedDeviceNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

func invalidPath(message string) *apperr.Error {
	return apperr.New(apperr.CodeFSInvalidPath, message).WithDetail("field", "path")
}

func splitPathParts(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool { return r == '\\' || r == '/' })
}

func isReservedDeviceName(part string) bool {
	p := strings.TrimSuffix(strings.TrimSpace(part), ":")
	if p == "" || p == "." {
		return false
	}
	base := p
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	base = strings.ToUpper(strings.TrimRight(base, " "))
	return reservedDeviceNames[base]
}

// validateRawPath memeriksa input mentah (traversal, reserved name, karakter
// ilegal, panjang) lalu mengembalikan path absolut yang sudah di-clean.
func validateRawPath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", invalidPath("Path folder wajib diisi.")
	}
	for _, r := range trimmed {
		if r < 0x20 {
			return "", invalidPath("Path folder mengandung karakter yang tidak diizinkan.")
		}
	}
	if strings.HasPrefix(trimmed, `\\?\`) || strings.HasPrefix(trimmed, `\\.\`) {
		return "", invalidPath("Prefix perangkat path tidak didukung.")
	}
	if strings.ContainsAny(trimmed, `<>"|?*`) {
		return "", invalidPath("Path folder mengandung karakter yang tidak diizinkan.")
	}
	for _, part := range splitPathParts(trimmed) {
		if part == ".." {
			return "", invalidPath("Path folder tidak boleh mengandung '..'.")
		}
		if isReservedDeviceName(part) {
			return "", invalidPath("Path folder memakai nama perangkat yang dicadangkan Windows.")
		}
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", apperr.Wrap(apperr.CodeFSInvalidPath, "Path folder tidak valid.", err).WithDetail("field", "path")
	}
	abs = filepath.Clean(abs)
	if len(abs) > maxWorkspacePathLen {
		return "", invalidPath("Path folder terlalu panjang.")
	}
	return abs, nil
}

func normPath(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		p = strings.ToLower(p)
	}
	return p
}

// sameOrInside melaporkan apakah child sama dengan parent atau berada di dalamnya
// (perbandingan case-insensitive di Windows).
func sameOrInside(parent, child string) bool {
	if strings.TrimSpace(parent) == "" || strings.TrimSpace(child) == "" {
		return false
	}
	parent = normPath(parent)
	child = normPath(child)
	if child == parent {
		return true
	}
	prefix := strings.TrimRight(parent, `\/`) + string(os.PathSeparator)
	return strings.HasPrefix(child, prefix)
}

func systemDirs() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	var out []string
	for _, name := range []string{"SystemRoot", "windir", "ProgramFiles", "ProgramFiles(x86)", "ProgramData"} {
		v := strings.TrimSpace(os.Getenv(name))
		if v == "" {
			continue
		}
		if abs, err := filepath.Abs(v); err == nil {
			out = append(out, abs)
		}
	}
	return out
}

// validateResolvedTarget memeriksa path yang sudah absolut & ter-resolve symlink.
func (s *Service) validateResolvedTarget(abs string, isNetwork, creating bool) error {
	abs = filepath.Clean(abs)
	vol := filepath.VolumeName(abs)
	trimmed := strings.TrimRight(abs, `\/`)
	if trimmed == "" || (vol != "" && strings.EqualFold(trimmed, strings.TrimRight(vol, `\/`))) {
		return invalidPath("Root drive tidak dapat dipakai sebagai folder proyek.")
	}
	if s.paths.Root != "" {
		if sameOrInside(s.paths.Root, abs) || sameOrInside(abs, s.paths.Root) {
			return invalidPath("Folder tidak boleh berada di dalam atau berisi folder data MyFlow.")
		}
	}
	for _, dir := range systemDirs() {
		if sameOrInside(dir, abs) {
			return invalidPath("Folder sistem tidak diizinkan sebagai folder proyek.")
		}
	}
	if creating && isNetwork {
		return invalidPath("Membuat folder baru di network drive tidak diizinkan.")
	}
	return nil
}

// validateExistingFolder memvalidasi folder yang sudah ada (ConnectFolder/ChangeFolder).
func (s *Service) validateExistingFolder(raw string) (string, bool, error) {
	abs, err := validateRawPath(raw)
	if err != nil {
		return "", false, err
	}
	resolved, err := resolveRealPath(abs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || os.IsNotExist(err) {
			return "", false, invalidPath("Folder tidak ditemukan.")
		}
		return "", false, apperr.Wrap(apperr.CodeFSInvalidPath, "Path folder tidak dapat diakses.", err).
			WithDetail("field", "path")
	}
	resolved = filepath.Clean(resolved)
	info, err := os.Stat(resolved)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || os.IsNotExist(err) {
			return "", false, invalidPath("Folder tidak ditemukan.")
		}
		return "", false, apperr.Wrap(apperr.CodeFSInvalidPath, "Path folder tidak dapat diakses.", err).
			WithDetail("field", "path")
	}
	if !info.IsDir() {
		return "", false, invalidPath("Path bukan folder.")
	}
	isNetwork := s.detectNetwork(resolved)
	if err := s.validateResolvedTarget(resolved, isNetwork, false); err != nil {
		return "", false, err
	}
	return resolved, isNetwork, nil
}

// validateNewFolder memvalidasi target folder baru dan mengembalikan path absolut
// yang sudah resolve parent-nya. Folder belum dibuat di sini.
func (s *Service) validateNewFolder(raw string) (string, error) {
	abs, err := validateRawPath(raw)
	if err != nil {
		return "", err
	}
	base := filepath.Base(abs)
	if base == "" || base == "." || base == ".." || base == string(os.PathSeparator) {
		return "", invalidPath("Nama folder baru tidak valid.")
	}
	parent := filepath.Dir(abs)
	resolvedParent, err := resolveRealPath(parent)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || os.IsNotExist(err) {
			return "", invalidPath("Folder induk tidak ditemukan.")
		}
		return "", apperr.Wrap(apperr.CodeFSInvalidPath, "Folder induk tidak dapat diakses.", err).
			WithDetail("field", "path")
	}
	parentInfo, err := os.Stat(resolvedParent)
	if err != nil || !parentInfo.IsDir() {
		return "", invalidPath("Folder induk bukan folder.")
	}
	target := filepath.Join(resolvedParent, base)
	if len(target) > maxWorkspacePathLen {
		return "", invalidPath("Path folder terlalu panjang.")
	}
	if _, err := os.Lstat(target); err == nil {
		return "", invalidPath("Folder sudah ada di path tersebut.")
	} else if !errors.Is(err, fs.ErrNotExist) && !os.IsNotExist(err) {
		return "", apperr.Wrap(apperr.CodeFSInvalidPath, "Path folder tidak dapat diperiksa.", err).
			WithDetail("field", "path")
	}
	isNetwork := s.detectNetwork(resolvedParent) || s.detectNetwork(target)
	if err := s.validateResolvedTarget(target, isNetwork, true); err != nil {
		return "", err
	}
	return target, nil
}
