package projects

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

// ValidateFolderTarget memvalidasi target folder baru (belum boleh ada) untuk
// clone/salin pada fitur Convert dan mengembalikan path absolut yang sudah
// di-clean. Folder belum dibuat di sini.
func (s *Service) ValidateFolderTarget(rawPath string) (string, error) {
	return s.validateNewFolder(rawPath)
}

// ValidateFolderSource memvalidasi folder existing yang akan disalin atau
// dipakai langsung, mengembalikan path nyata (junction-aware) dan status
// network drive.
func (s *Service) ValidateFolderSource(rawPath string) (string, bool, error) {
	return s.validateExistingFolder(rawPath)
}

// PathsOverlap melaporkan apakah salah satu path berada di dalam yang lain
// (atau sama). Dipakai untuk menolak salin folder rekursif.
func PathsOverlap(a, b string) bool {
	if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		return false
	}
	return sameOrInside(a, b) || sameOrInside(b, a)
}

// AttachPreparedFolder melampirkan folder yang baru disiapkan (hasil clone
// atau salin) sebagai folder aktif proyek dengan kind "created".
func (s *Service) AttachPreparedFolder(ctx context.Context, projectID, rawPath string) (Folder, error) {
	if _, err := s.loadProject(ctx, projectID, false); err != nil {
		return Folder{}, err
	}
	resolved, isNetwork, err := s.validateExistingFolder(rawPath)
	if err != nil {
		return Folder{}, err
	}
	return s.insertActiveFolder(ctx, projectID, resolved, "created", isNetwork)
}

// WriteWorkspaceMarker menulis <target>/.myflow/project.json untuk folder
// yang dibuat MyFlow (hasil clone/salin). Menolak bila .myflow sudah ada
// sebagai file/symlink/junction agar tidak menimpa struktur pengguna.
func (s *Service) WriteWorkspaceMarker(projectID, name, templateKey, target string, extra map[string]string) error {
	if _, err := s.loadProject(context.Background(), projectID, false); err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil || !info.IsDir() {
		return invalidPath("Folder tujuan tidak ditemukan atau bukan folder.")
	}
	metaDir := filepath.Join(target, ".myflow")
	if existing, lerr := os.Lstat(metaDir); lerr == nil {
		if existing.Mode()&os.ModeSymlink != 0 || !existing.IsDir() {
			return invalidPath("Struktur .myflow sudah ada dan bukan folder proyek.")
		}
	} else if !errors.Is(lerr, fs.ErrNotExist) && !os.IsNotExist(lerr) {
		return apperr.Wrap(apperr.CodeFSInvalidPath, "Struktur .myflow tidak dapat diperiksa.", lerr).
			WithDetail("field", "path")
	} else if err := os.Mkdir(metaDir, 0o755); err != nil {
		return apperr.Wrap(apperr.CodeFSIO, "Gagal membuat struktur folder proyek.", err)
	}
	meta := map[string]string{
		"projectId":   projectID,
		"name":        name,
		"templateKey": templateKey,
		"createdAt":   db.NowUTC(),
	}
	for k, v := range extra {
		meta[k] = v
	}
	content, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return apperr.Wrap(apperr.CodeAppInternal, "Gagal menyiapkan metadata folder proyek.", err)
	}
	if err := os.WriteFile(filepath.Join(metaDir, "project.json"), content, 0o644); err != nil {
		return apperr.Wrap(apperr.CodeFSIO, "Gagal menulis metadata folder proyek.", err)
	}
	return nil
}
