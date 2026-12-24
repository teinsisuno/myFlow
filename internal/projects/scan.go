package projects

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

// maxIndexFileSize adalah ukuran maksimum file yang diindeks (2 MiB).
const maxIndexFileSize = 2 * 1024 * 1024

// ScanResult merangkum hasil pemindaian folder workspace ke file_index.
type ScanResult struct {
	Files   int `json:"files"`
	Changed int `json:"changed"`
	Added   int `json:"added"`
	Removed int `json:"removed"`
}

type scannedFile struct {
	sha256   string
	size     int64
	language string
}

// ScanFolder memindai folder workspace aktif proyek, memperbarui file_index,
// dan mengembalikan ringkasan perubahan eksternal (PRD §8.3).
func (s *Service) ScanFolder(ctx context.Context, projectID string) (ScanResult, error) {
	if _, err := s.loadProject(ctx, projectID, false); err != nil {
		return ScanResult{}, err
	}
	folder, err := s.getActiveFolder(ctx, projectID)
	if err != nil {
		return ScanResult{}, err
	}
	if folder == nil {
		return ScanResult{}, apperr.New(apperr.CodeFSInvalidPath, "Proyek belum memiliki folder workspace.").
			WithDetail("field", "folder")
	}
	info, err := os.Stat(folder.Path)
	if err != nil || !info.IsDir() {
		return ScanResult{}, apperr.New(apperr.CodeFSInvalidPath, "Folder workspace tidak ditemukan di disk.").
			WithDetail("field", "folder")
	}

	root := filepath.Clean(folder.Path)
	found := make(map[string]scannedFile)
	walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			// Satu entri yang tidak dapat dibaca (ACL/locked) tidak boleh menggagalkan
			// seluruh scan; lewati entri tsb dan lanjutkan.
			s.logWarn("lewati entri folder yang tidak dapat dibaca", "path", path, "error", err.Error())
			return nil
		}
		if path == root {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			s.logWarn("lewati path relatif tidak valid", "path", path, "error", err.Error())
			return nil
		}
		relSlash := filepath.ToSlash(rel)

		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "node_modules" || name == "dist" {
				return filepath.SkipDir
			}
			if relSlash == "build/bin" || strings.HasSuffix(relSlash, "/build/bin") {
				return filepath.SkipDir
			}
			// Jangan pernah menelusuri tautan/reparse point yang keluar workspace.
			resolved, err := resolveRealPath(path)
			if err != nil || !sameOrInside(root, resolved) {
				return filepath.SkipDir
			}
			return nil
		}

		if !d.Type().IsRegular() {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			s.logWarn("lewati file tanpa metadata", "path", path, "error", err.Error())
			return nil
		}
		if fi.Size() > maxIndexFileSize {
			return nil
		}
		resolved, err := resolveRealPath(path)
		if err != nil || !sameOrInside(root, resolved) {
			return nil
		}
		sum, err := hashFile(path)
		if err != nil {
			s.logWarn("lewati file yang tidak dapat dibaca", "path", path, "error", err.Error())
			return nil
		}
		found[relSlash] = scannedFile{sha256: sum, size: fi.Size(), language: detectLanguage(relSlash)}
		return nil
	})
	if walkErr != nil {
		return ScanResult{}, apperr.Wrap(apperr.CodeFSIO, "Gagal memindai folder workspace.", walkErr)
	}

	existing := make(map[string]string)
	rows, err := s.db.QueryContext(ctx, `SELECT rel_path, sha256 FROM file_index WHERE project_id = ?`, projectID)
	if err != nil {
		return ScanResult{}, db.MapError(err)
	}
	for rows.Next() {
		var rel, sha string
		if err := rows.Scan(&rel, &sha); err != nil {
			_ = rows.Close()
			return ScanResult{}, db.MapError(err)
		}
		existing[rel] = sha
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return ScanResult{}, db.MapError(err)
	}
	_ = rows.Close()

	var changed, added, removed int
	now := db.NowUTC()
	txErr := s.db.WithTx(ctx, func(tx *sql.Tx) error {
		for rel, file := range found {
			oldSha, ok := existing[rel]
			switch {
			case !ok:
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at)
					VALUES (?, ?, ?, ?, ?, ?, ?)`,
					db.NewID(), projectID, rel, file.sha256, file.size, file.language, now); err != nil {
					return db.MapError(err)
				}
				added++
			case oldSha != file.sha256:
				if _, err := tx.ExecContext(ctx, `
					UPDATE file_index SET sha256 = ?, size_bytes = ?, language = ?, indexed_at = ?
					WHERE project_id = ? AND rel_path = ?`,
					file.sha256, file.size, file.language, now, projectID, rel); err != nil {
					return db.MapError(err)
				}
				changed++
			}
		}
		for rel := range existing {
			if _, ok := found[rel]; ok {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				`DELETE FROM file_index WHERE project_id = ? AND rel_path = ?`, projectID, rel); err != nil {
				return db.MapError(err)
			}
			removed++
		}
		return nil
	})
	if txErr != nil {
		return ScanResult{}, txErr
	}
	return ScanResult{Files: len(found), Changed: changed, Added: added, Removed: removed}, nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

var languageByExt = map[string]string{
	".ts": "typescript", ".tsx": "typescript", ".js": "javascript", ".jsx": "javascript",
	".mjs": "javascript", ".cjs": "javascript", ".vue": "vue", ".go": "go", ".py": "python",
	".css": "css", ".scss": "scss", ".html": "html", ".htm": "html", ".json": "json",
	".md": "markdown", ".sql": "sql", ".yml": "yaml", ".yaml": "yaml", ".xml": "xml",
	".cs": "csharp", ".java": "java", ".rs": "rust", ".php": "php", ".rb": "ruby",
	".sh": "shell", ".ps1": "powershell", ".txt": "text",
}

func detectLanguage(relPath string) string {
	ext := strings.ToLower(filepath.Ext(relPath))
	if lang, ok := languageByExt[ext]; ok {
		return lang
	}
	return ""
}
