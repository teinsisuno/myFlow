package gitx

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"myflow/internal/ai/permissions"
	"myflow/internal/apperr"
	"myflow/internal/db"
	"myflow/internal/projects"
)

const (
	gitTimeout        = 30 * time.Second
	maxCommitMessage  = 5000
	maxCommitSubject  = 300
	maxTagMessage     = 2000
	maxDiffBytes      = 512 * 1024
	maxCommitsDefault = 50
	maxCommitsLimit   = 500
	maxPathLen        = 500
	maxRefLen         = 200
)

var (
	refNameRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)
	hashRe     = regexp.MustCompile(`^[0-9a-fA-F]{4,64}$`)
	taskIDRe   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,80}$`)
	revisionRe = regexp.MustCompile(`^(HEAD([~^][0-9]*)?|[0-9a-fA-F]{4,64}|[A-Za-z0-9][A-Za-z0-9._/-]{0,199})$`)
)

// Service membungkus seluruh operasi Git CLI untuk proyek.
type Service struct {
	db       *db.DB
	logger   *slog.Logger
	projects *projects.Service
	perms    *permissions.Engine
}

// New membuat Service Git.
func New(database *db.DB, logger *slog.Logger, projSvc *projects.Service) *Service {
	return &Service{db: database, logger: logger, projects: projSvc}
}

// SetPermissions memasang Permission Engine (wajib untuk aksi protected
// seperti revert riwayat Git).
func (s *Service) SetPermissions(perms *permissions.Engine) {
	s.perms = perms
}

func (s *Service) logWarn(msg string, args ...any) {
	if s.logger != nil {
		s.logger.Warn(msg, args...)
	}
}

func errInvalid(field, message string) *apperr.Error {
	return apperr.New(apperr.CodeValInvalid, message).WithDetail("field", field)
}

func errGit(code, message string) *apperr.Error {
	return apperr.New(code, message)
}

// workspace mengembalikan folder workspace aktif proyek.
func (s *Service) workspace(ctx context.Context, projectID string) (string, bool, error) {
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return "", false, apperr.New(apperr.CodeDBNotFound, "Proyek tidak ditemukan.")
	}
	folder, err := s.projects.GetFolder(ctx, projectID)
	if err != nil {
		return "", false, err
	}
	if folder == nil || strings.TrimSpace(folder.Path) == "" {
		return "", false, errGit(apperr.CodeGitNoWorkspace, "Folder workspace proyek belum dihubungkan.")
	}
	return folder.Path, folder.IsNetwork, nil
}

func hasGitDir(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil && info != nil
}

// requireRepoPastikan memastikan workspace ada dan merupakan repositori Git.
func (s *Service) requireRepo(ctx context.Context, projectID string, write bool) (string, bool, error) {
	dir, network, err := s.workspace(ctx, projectID)
	if err != nil {
		return "", false, err
	}
	if write && network {
		return "", false, errGit(apperr.CodeGitNetworkReadOnly, "Folder workspace berada di network drive (hanya baca).")
	}
	if !hasGitDir(dir) {
		return "", false, errGit(apperr.CodeGitNotRepo, "Folder workspace belum merupakan repositori Git.")
	}
	return dir, network, nil
}

// runGit menjalankan `git -C <dir> <args...>` tanpa shell, dengan timeout dan
// lingkungan aman (tanpa prompt interaktif). err hanya untuk kegagalan yang
// bukan exit code Git (binary hilang, timeout).
func (s *Service) runGit(ctx context.Context, dir string, args ...string) (stdout, stderr string, exitCode int, err error) {
	return s.runGitIn(ctx, dir, gitTimeout, args...)
}

// runGitIn menjalankan git dengan batas waktu eksplisit (dipakai operasi
// jaringan seperti clone). dir dipakai untuk `-C <dir>`.
func (s *Service) runGitIn(ctx context.Context, dir string, timeout time.Duration, args ...string) (stdout, stderr string, exitCode int, err error) {
	if timeout <= 0 {
		timeout = gitTimeout
	}
	if deadline, ok := ctx.Deadline(); ok {
		if d := time.Until(deadline); d > 0 && d < timeout {
			timeout = d
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	fullArgs := make([]string, 0, len(args)+2)
	fullArgs = append(fullArgs, "-C", dir)
	fullArgs = append(fullArgs, args...)
	cmd := exec.CommandContext(runCtx, "git", fullArgs...)
	cmd.Env = append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_EDITOR=true",
		"GIT_MERGE_AUTOEDIT=no",
		"GIT_PAGER=cat",
		"GIT_LITERAL_PATHSPECS=1",
		"LC_ALL=C",
		"LANG=C",
	)
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	runErr := cmd.Run()
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return "", "", -1, errGit(apperr.CodeGitTimeout, "Perintah Git melewati batas waktu.")
	}
	if runErr == nil {
		return outBuf.String(), errBuf.String(), 0, nil
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		return outBuf.String(), errBuf.String(), exitErr.ExitCode(), nil
	}
	if errors.Is(runErr, exec.ErrNotFound) || errors.Is(runErr, os.ErrNotExist) {
		return "", "", -1, errGit(apperr.CodeGitNotInstalled, "Git CLI tidak ditemukan di PATH.")
	}
	return "", "", -1, apperr.Wrap(apperr.CodeGitFailed, "Perintah Git gagal dijalankan.", runErr)
}

// mustGit menjalankan git dan mengubah exit code bukan nol menjadi error
// terstruktur MF-GIT-FAILED dengan pesan stderr yang dipendekkan.
func (s *Service) mustGit(ctx context.Context, dir, op string, args ...string) (string, error) {
	stdout, stderr, code, err := s.runGit(ctx, dir, args...)
	if err != nil {
		return "", err
	}
	if code != 0 {
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = strings.TrimSpace(stdout)
		}
		if msg == "" {
			msg = "Git keluar dengan kode " + itoa(code) + "."
		}
		return "", apperr.Newf(apperr.CodeGitFailed, "Operasi Git gagal (%s): %s", op, truncate(msg, 500)).
			WithDetail("exitCode", code)
	}
	return stdout, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

func truncate(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	// potong aman pada batas rune
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

func truncateRunes(s string, max int) string {
	if max <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(r[:max-1]) + "…"
}

// validateRefName memvalidasi nama branch/tag sebelum dipakai sebagai argumen
// Git (menolak awalan '-', traversal, dan karakter yang ditolak check-ref-format).
func validateRefName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		return "", errInvalid("name", "Nama branch wajib diisi.")
	}
	if len(n) > maxRefLen || !refNameRe.MatchString(n) {
		return "", errInvalid("name",
			"Nama branch tidak valid (huruf, angka, titik, garis bawah, garis miring, atau strip; maks 200 karakter; tidak diawali '-'/'/').")
	}
	if strings.Contains(n, "..") || strings.Contains(n, "//") || strings.Contains(n, "@{") ||
		strings.HasSuffix(n, "/") || strings.HasSuffix(n, ".") {
		return "", errInvalid("name", "Nama branch tidak valid.")
	}
	for _, seg := range strings.Split(n, "/") {
		if seg == "" || strings.HasPrefix(seg, ".") || strings.HasSuffix(seg, ".lock") {
			return "", errInvalid("name", "Nama branch tidak valid.")
		}
	}
	return n, nil
}

// validateRevision memvalidasi revisi untuk log/diff (HEAD, hash, atau nama ref).
func validateRevision(ref string) (string, error) {
	r := strings.TrimSpace(ref)
	if r == "" {
		return "", nil
	}
	if len(r) > maxRefLen || !revisionRe.MatchString(r) || strings.Contains(r, "..") || strings.HasPrefix(r, "-") {
		return "", errInvalid("ref", "Referensi Git tidak valid.")
	}
	return r, nil
}

func validateCommitHash(hash string) (string, error) {
	h := strings.TrimSpace(hash)
	if h == "" || !hashRe.MatchString(h) {
		return "", errInvalid("commitHash", "Hash commit tidak valid.")
	}
	return h, nil
}

// validateRelPath memvalidasi path relatif workspace untuk dirujuk ke Git
// (dipakai setelah `--` dengan GIT_LITERAL_PATHSPECS=1; traversal & .git ditolak).
func validateRelPath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", errInvalid("path", "Path wajib diisi.")
	}
	if len(p) > maxPathLen {
		return "", errInvalid("path", "Path terlalu panjang.")
	}
	if strings.ContainsRune(p, 0) || strings.ContainsAny(p, "\\:") {
		return "", errInvalid("path", "Path tidak valid.")
	}
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "-") {
		return "", errInvalid("path", "Path harus relatif terhadap workspace.")
	}
	clean := filepath.ToSlash(filepath.Clean(p))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errInvalid("path", "Path di luar workspace atau pada .git ditolak.")
	}
	if strings.Contains(clean, "/../") || strings.HasSuffix(clean, "/..") {
		return "", errInvalid("path", "Path tidak boleh keluar dari workspace.")
	}
	for _, r := range clean {
		if r < 0x20 || r == 0x7f {
			return "", errInvalid("path", "Path tidak valid.")
		}
	}
	// Pemeriksaan .git harus case-insensitive: di Windows `.GIT/config` menunjuk
	// folder git yang sama dengan `.git/config`.
	for _, seg := range strings.Split(clean, "/") {
		if seg == ".." || seg == "" || strings.EqualFold(seg, ".git") {
			return "", errInvalid("path", "Path di luar workspace atau pada .git ditolak.")
		}
		if strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") || isReservedWindowsDeviceName(seg) {
			return "", errInvalid("path", "Segmen path tidak valid atau memakai nama perangkat Windows dicadangkan.")
		}
	}
	return clean, nil
}

// isReservedWindowsDeviceName melaporkan apakah segmen path adalah nama
// perangkat Windows yang dicadangkan (CON, PRN, AUX, NUL, COM1–9, LPT1–9),
// termasuk dengan ekstensi (CON.txt) dan spasi/titik di ekor.
func isReservedWindowsDeviceName(seg string) bool {
	name := strings.ToUpper(strings.TrimRight(strings.TrimSpace(seg), " "))
	if idx := strings.IndexByte(name, '.'); idx >= 0 {
		name = name[:idx]
	}
	name = strings.TrimRight(name, " ")
	switch name {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	if len(name) == 4 && (strings.HasPrefix(name, "COM") || strings.HasPrefix(name, "LPT")) {
		c := name[3]
		return c >= '1' && c <= '9'
	}
	return false
}

func validateTaskID(taskID string) (string, error) {
	id := strings.TrimSpace(taskID)
	if id == "" || !taskIDRe.MatchString(id) || strings.Contains(id, "..") {
		return "", errInvalid("taskId", "Task ID tidak valid untuk nama branch.")
	}
	return id, nil
}

// --- Cache metadata Git (git_repositories, git_branches, git_commits) ---

func (s *Service) now() string { return db.NowUTC() }

// ensureRepoRow meng-upsert baris git_repositories untuk workspace dan
// memperbarui current_branch bila diberikan. Best-effort: kegagalan cache
// dicatat ke log tanpa menggagalkan operasi Git.
func (s *Service) ensureRepoRow(ctx context.Context, projectID, dir, branch string) string {
	if s.db == nil {
		return ""
	}
	now := s.now()
	var id string
	err := s.db.QueryRowContext(ctx,
		`SELECT id FROM git_repositories WHERE project_id = ? AND path = ?`, projectID, dir).Scan(&id)
	if err == nil {
		if _, e := s.db.ExecContext(ctx,
			`UPDATE git_repositories SET current_branch = COALESCE(NULLIF(?, ''), current_branch), last_synced_at = ?, updated_at = ?
			 WHERE id = ? AND project_id = ?`, branch, now, now, id, projectID); e != nil {
			s.logWarn("gagal memperbarui cache repositori Git", "error", e.Error())
		}
		return id
	}
	if !errors.Is(err, sql.ErrNoRows) {
		s.logWarn("gagal membaca cache repositori Git", "error", err.Error())
		return ""
	}
	id = db.NewID()
	if _, e := s.db.ExecContext(ctx, `
		INSERT INTO git_repositories(id, project_id, path, current_branch, last_synced_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, id, projectID, dir, branch, now, now, now); e != nil {
		s.logWarn("gagal menambah cache repositori Git", "error", e.Error())
		return ""
	}
	return id
}

func (s *Service) syncBranchesCache(ctx context.Context, projectID, repoID string, branches []Branch) {
	if s.db == nil || repoID == "" {
		return
	}
	names := make([]string, 0, len(branches))
	for _, b := range branches {
		names = append(names, b.Name)
	}
	if len(names) == 0 {
		if _, err := s.db.ExecContext(ctx, `DELETE FROM git_branches WHERE repo_id = ? AND project_id = ?`, repoID, projectID); err != nil {
			s.logWarn("gagal membersihkan cache branch Git", "error", err.Error())
		}
		return
	}
	// Hapus branch yang sudah tidak ada di repo, lalu upsert yang ada.
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(names)), ",")
	args := []any{repoID, projectID}
	for _, n := range names {
		args = append(args, n)
	}
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM git_branches WHERE repo_id = ? AND project_id = ? AND name NOT IN (`+placeholders+`)`, args...); err != nil {
		s.logWarn("gagal membersihkan cache branch Git", "error", err.Error())
	}
	now := s.now()
	for _, b := range branches {
		cur := 0
		if b.Current {
			cur = 1
		}
		var id string
		err := s.db.QueryRowContext(ctx,
			`SELECT id FROM git_branches WHERE repo_id = ? AND name = ?`, repoID, b.Name).Scan(&id)
		if err == nil {
			if _, e := s.db.ExecContext(ctx,
				`UPDATE git_branches SET is_current = ?, project_id = ? WHERE id = ?`, cur, projectID, id); e != nil {
				s.logWarn("gagal memperbarui cache branch Git", "error", e.Error())
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			s.logWarn("gagal membaca cache branch Git", "error", err.Error())
			continue
		}
		if _, e := s.db.ExecContext(ctx, `
			INSERT INTO git_branches(id, project_id, repo_id, name, is_current, created_at)
			VALUES (?, ?, ?, ?, ?, ?)`, db.NewID(), projectID, repoID, b.Name, cur, now); e != nil {
			s.logWarn("gagal menambah cache branch Git", "error", e.Error())
		}
	}
}

func (s *Service) syncCommitsCache(ctx context.Context, projectID, repoID, branch string, commits []Commit) {
	if s.db == nil || repoID == "" {
		return
	}
	now := s.now()
	for _, c := range commits {
		if c.Hash == "" {
			continue
		}
		var id string
		err := s.db.QueryRowContext(ctx,
			`SELECT id FROM git_commits WHERE repo_id = ? AND commit_hash = ?`, repoID, c.Hash).Scan(&id)
		if err == nil {
			if _, e := s.db.ExecContext(ctx,
				`UPDATE git_commits SET branch = COALESCE(NULLIF(?, ''), branch), author = ?, message = ?, committed_at = ?
				 WHERE id = ?`, branch, c.Author, truncateRunes(c.Subject, maxCommitSubject), c.Date, id); e != nil {
				s.logWarn("gagal memperbarui cache commit Git", "error", e.Error())
			}
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			s.logWarn("gagal membaca cache commit Git", "error", err.Error())
			continue
		}
		if _, e := s.db.ExecContext(ctx, `
			INSERT INTO git_commits(id, project_id, repo_id, commit_hash, branch, author, message, committed_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			db.NewID(), projectID, repoID, c.Hash, branch, c.Author, truncateRunes(c.Subject, maxCommitSubject), c.Date, now); e != nil {
			s.logWarn("gagal menambah cache commit Git", "error", e.Error())
		}
	}
}

// authorizeProtected menjalankan aksi lewat Permission Engine (wajib approval)
// lalu mengonsumsi approval sekali pakai dengan CheckApproved.
func (s *Service) authorizeProtected(ctx context.Context, action permissions.Action) error {
	if s.perms == nil {
		return apperr.New(apperr.CodePermDenied, "Permission Engine belum diinisialisasi.")
	}
	decision := s.perms.Authorize(ctx, action)
	if !decision.Allowed {
		if decision.Error != nil {
			return decision.Error
		}
		return apperr.New(apperr.CodePermDenied, "Aksi tidak diizinkan.")
	}
	if decision.ApprovalID != "" {
		action.ApprovalID = decision.ApprovalID
		ok, err := s.perms.CheckApproved(ctx, action)
		if err != nil {
			return err
		}
		if !ok {
			return apperr.New(apperr.CodePermApprovalInvalid, "Approval tidak valid atau sudah dipakai.")
		}
	}
	return nil
}
