package context

import (
	stdctx "context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// runGitStatus menjalankan helper minimal `git -C <dir> status --porcelain`
// (integrasi Git penuh ada di sesi_15).
func runGitStatus(ctx stdctx.Context, dir string) (string, error) {
	ctx, cancel := stdctx.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "status", "--porcelain")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// readGitStatusUntukFolder memeriksa apakah folder adalah repositori Git lalu
// membaca statusnya. clean bila tidak ada perubahan.
func (c *Compiler) readGitStatus(ctx stdctx.Context, dir string) (string, bool, error) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", false, nil
		}
		return "", true, err
	}
	fn := c.gitStatus
	if fn == nil {
		fn = runGitStatus
	}
	out, err := fn(ctx, dir)
	if err != nil {
		return "", true, err
	}
	if strings.TrimSpace(out) == "" {
		return "clean", true, nil
	}
	// Hanya buang newline akhir; spasi awal baris porcelain bermakna.
	trimmed := strings.TrimRight(out, "\r\n")
	if len(trimmed) > maxGitStatusLen {
		trimmed = trimmed[:maxGitStatusLen]
	}
	return trimmed, true, nil
}
