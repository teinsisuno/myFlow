package gitx

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	"myflow/internal/apperr"
)

const (
	cloneTimeout    = 10 * time.Minute
	maxCloneURLLen  = 2048
	scpLikeRe       = `^[A-Za-z0-9._-]+@[A-Za-z0-9._-]+:.+$`
	driveAbsoluteRe = `^[A-Za-z]:[\\/]`
)

var (
	scpLikeURL = regexp.MustCompile(scpLikeRe)
	driveAbs   = regexp.MustCompile(driveAbsoluteRe)
)

// ValidateCloneURL memvalidasi URL sumber clone sebelum diteruskan ke git.
// Skema berbahaya (ext::, fd::), opsi berawalan '-', whitespace, dan kredensial
// inline (user:pass@) ditolak agar tidak bocor ke DB/log/error.
func ValidateCloneURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errInvalid("gitUrl", "URL repo wajib diisi.")
	}
	if len(trimmed) > maxCloneURLLen {
		return "", errInvalid("gitUrl", "URL repo terlalu panjang.")
	}
	if strings.HasPrefix(trimmed, "-") {
		return "", errInvalid("gitUrl", "URL repo tidak valid.")
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f || unicode.IsSpace(r) {
			return "", errInvalid("gitUrl", "URL repo mengandung karakter yang tidak diizinkan.")
		}
	}

	lower := strings.ToLower(trimmed)
	switch {
	case strings.HasPrefix(lower, "https://"), strings.HasPrefix(lower, "http://"):
		rest := trimmed[strings.Index(trimmed, "://")+3:]
		authority := rest
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			authority = rest[:i]
		}
		if authority == "" || strings.Contains(authority, "@") {
			return "", errInvalid("gitUrl", "URL repo tidak boleh memuat kredensial.")
		}
		return trimmed, nil
	case strings.HasPrefix(lower, "ssh://"), strings.HasPrefix(lower, "git://"):
		rest := trimmed[strings.Index(trimmed, "://")+3:]
		authority := rest
		if i := strings.IndexByte(rest, '/'); i >= 0 {
			authority = rest[:i]
		}
		if authority == "" {
			return "", errInvalid("gitUrl", "URL repo tidak valid.")
		}
		if at := strings.IndexByte(authority, '@'); at >= 0 && strings.Contains(authority[:at], ":") {
			return "", errInvalid("gitUrl", "URL repo tidak boleh memuat kredensial.")
		}
		return trimmed, nil
	case strings.HasPrefix(lower, "file://"):
		if len(trimmed) <= len("file://") {
			return "", errInvalid("gitUrl", "URL repo tidak valid.")
		}
		return trimmed, nil
	}

	if scpLikeURL.MatchString(trimmed) {
		return trimmed, nil
	}
	if filepath.IsAbs(trimmed) || strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "\\\\") || driveAbs.MatchString(trimmed) {
		return trimmed, nil
	}
	return "", errInvalid("gitUrl", "URL repo tidak valid (gunakan https://, ssh://, git@host:path, atau path folder lokal).")
}

// ValidateCloneBranch memvalidasi nama branch opsional untuk clone.
func ValidateCloneBranch(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if _, err := validateRefName(trimmed); err != nil {
		return "", errInvalid("gitBranch", "Nama branch tidak valid.")
	}
	return trimmed, nil
}

// Clone menjalankan `git clone` dari URL tervalidasi ke targetDir yang belum
// ada. Kegagalan/timeout membersihkan target yang mungkin dibuat sebagian.
func (s *Service) Clone(ctx context.Context, repoURL, branch, targetDir string) error {
	url, err := ValidateCloneURL(repoURL)
	if err != nil {
		return err
	}
	br, err := ValidateCloneBranch(branch)
	if err != nil {
		return err
	}
	targetDir = strings.TrimSpace(targetDir)
	if targetDir == "" || !filepath.IsAbs(targetDir) {
		return apperr.New(apperr.CodeFSInvalidPath, "Folder tujuan clone tidak valid.").WithDetail("field", "targetPath")
	}
	targetDir = filepath.Clean(targetDir)
	if _, err := os.Lstat(targetDir); err == nil {
		return errGit(apperr.CodeGitExists, "Folder tujuan sudah ada.")
	} else if !errors.Is(err, fs.ErrNotExist) && !os.IsNotExist(err) {
		return apperr.Wrap(apperr.CodeGitFailed, "Folder tujuan tidak dapat diperiksa.", err)
	}

	args := []string{
		"-c", "protocol.ext.allow=never",
		"-c", "protocol.fd.allow=never",
		"clone", "--quiet",
	}
	if br != "" {
		args = append(args, "--branch", br)
	}
	args = append(args, "--", url, targetDir)

	_, stderr, code, runErr := s.runGitIn(ctx, filepath.Dir(targetDir), cloneTimeout, args...)
	if runErr != nil {
		_ = os.RemoveAll(targetDir)
		if errors.Is(ctx.Err(), context.Canceled) {
			return apperr.New(apperr.CodeGitFailed, "Clone dibatalkan.")
		}
		return runErr
	}
	if code != 0 {
		_ = os.RemoveAll(targetDir)
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = "git clone keluar dengan kode " + itoa(code)
		}
		return errGit(apperr.CodeGitFailed, "Clone gagal: "+truncate(msg, 500))
	}
	return nil
}
