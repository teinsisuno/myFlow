package convert

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"myflow/internal/apperr"
)

const (
	// Batas salin folder (spec §4.3).
	maxCopyTotalBytes = int64(4) << 30
	maxCopyEntries    = 200000
)

// copySkipDirs adalah direktori dependensi/build yang tidak disalin (spec §4.3).
// .git tetap disalin agar riwayat Git ikut pindah.
var copySkipDirs = map[string]bool{
	"node_modules": true, ".venv": true, "venv": true, "vendor": true,
	"dist": true, "build": true, ".next": true, ".nuxt": true, ".svelte-kit": true,
	".turbo": true, ".cache": true, ".parcel-cache": true, "coverage": true,
	"__pycache__": true, "target": true, ".gradle": true, ".idea": true, ".vscode": true,
}

func skipCopyDir(name string) bool {
	return copySkipDirs[strings.ToLower(strings.TrimSpace(name))]
}

type copySummary struct {
	Files           int
	Bytes           int64
	SkippedSymlinks int
}

// copyWorkspace menyalin folder src ke dst (yang belum ada). Symlink/junction
// tidak diikuti, direktori dependensi/build dilewati, dan kegagalan/batal
// membersihkan dst.
func copyWorkspace(ctx context.Context, src, dst string) (copySummary, error) {
	var sum copySummary
	src = filepath.Clean(src)
	dst = filepath.Clean(dst)
	if err := os.Mkdir(dst, 0o755); err != nil {
		return sum, apperr.Wrap(apperr.CodeFSIO, "Folder tujuan tidak dapat dibuat.", err)
	}
	cleanup := func() { _ = os.RemoveAll(dst) }
	entries := 0

	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		rel, rerr := filepath.Rel(src, path)
		if rerr != nil {
			return rerr
		}
		if rel == "." {
			return nil
		}
		entries++
		if entries > maxCopyEntries {
			return apperr.New(apperr.CodeValInvalid, "Folder sumber terlalu banyak berisi file (maks 200.000 entri).").
				WithDetail("field", "sourcePath")
		}
		targetPath := filepath.Join(dst, rel)
		if d.Type()&os.ModeSymlink != 0 {
			sum.SkippedSymlinks++
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if skipCopyDir(d.Name()) {
				return filepath.SkipDir
			}
			if err := os.MkdirAll(targetPath, 0o755); err != nil {
				return err
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, ierr := d.Info()
		if ierr != nil {
			return ierr
		}
		if sum.Bytes+info.Size() > maxCopyTotalBytes {
			return apperr.New(apperr.CodeValInvalid, "Ukuran folder sumber melebihi batas 4 GiB.").
				WithDetail("field", "sourcePath")
		}
		if err := copyFileContents(ctx, path, targetPath, info.Mode().Perm()); err != nil {
			return err
		}
		sum.Files++
		sum.Bytes += info.Size()
		return nil
	})
	if err != nil {
		cleanup()
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return copySummary{}, apperr.New(apperr.CodeFSIO, "Penyalinan folder dibatalkan.")
		}
		var ae *apperr.Error
		if errors.As(err, &ae) {
			return copySummary{}, ae
		}
		return copySummary{}, apperr.Wrap(apperr.CodeFSIO, "Gagal menyalin folder sumber.", err)
	}
	return sum, nil
}

func copyFileContents(ctx context.Context, src, dst string, perm fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	buf := make([]byte, 64*1024)
	for {
		if cerr := ctx.Err(); cerr != nil {
			_ = out.Close()
			return cerr
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				_ = out.Close()
				return werr
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = out.Close()
			return rerr
		}
	}
	return out.Close()
}
