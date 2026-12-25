package gitx

import (
	"context"
	"regexp"
	"strconv"
	"strings"

	"myflow/internal/ai/permissions"
	"myflow/internal/apperr"
	"myflow/internal/audit"
)

var (
	aheadRe  = regexp.MustCompile(`ahead (\d+)`)
	behindRe = regexp.MustCompile(`behind (\d+)`)
)

func emptyStatus(projectID, dir string, network bool) RepoStatus {
	return RepoStatus{
		ProjectID: projectID, WorkspacePath: dir, IsNetwork: network,
		Staged: []FileChange{}, Unstaged: []FileChange{}, Untracked: []string{}, Conflicts: []string{},
		Clean: true,
	}
}

func isUnmerged(x, y byte) bool {
	pair := string([]byte{x, y})
	switch pair {
	case "DD", "AU", "UD", "UA", "DU", "AA", "UU":
		return true
	}
	return false
}

func unquoteGitPath(p string) string {
	if len(p) >= 2 && strings.HasPrefix(p, `"`) && strings.HasSuffix(p, `"`) {
		if unq, err := strconv.Unquote(p); err == nil {
			return unq
		}
		return strings.Trim(p, `"`)
	}
	return p
}

func parsePorcelain(out string) (branch string, ahead, behind int, staged []FileChange, unstaged []FileChange, untracked []string, conflicts []string) {
	staged = []FileChange{}
	unstaged = []FileChange{}
	untracked = []string{}
	conflicts = []string{}
	for _, raw := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		line := strings.TrimRight(raw, "\r")
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "## ") {
			header := strings.TrimPrefix(line, "## ")
			if strings.HasPrefix(header, "No commits yet on ") {
				branch = strings.TrimSpace(strings.TrimPrefix(header, "No commits yet on "))
				continue
			}
			if strings.HasPrefix(header, "Initial commit on ") {
				branch = strings.TrimSpace(strings.TrimPrefix(header, "Initial commit on "))
				continue
			}
			if strings.HasPrefix(header, "HEAD (no branch)") {
				branch = "HEAD"
				continue
			}
			left := header
			if idx := strings.Index(header, "["); idx >= 0 {
				bracket := header[idx:]
				if m := aheadRe.FindStringSubmatch(bracket); len(m) == 2 {
					ahead, _ = strconv.Atoi(m[1])
				}
				if m := behindRe.FindStringSubmatch(bracket); len(m) == 2 {
					behind, _ = strconv.Atoi(m[1])
				}
				left = header[:idx]
			}
			if idx := strings.Index(left, "..."); idx >= 0 {
				left = left[:idx]
			}
			branch = strings.TrimSpace(left)
			continue
		}
		if len(line) < 3 {
			continue
		}
		x, y := line[0], line[1]
		if x == '!' && y == '!' {
			continue
		}
		rest := line[3:]
		p := rest
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			if idx := strings.Index(rest, " -> "); idx >= 0 {
				p = rest[idx+4:]
			}
		}
		p = unquoteGitPath(p)
		if x == '?' && y == '?' {
			untracked = append(untracked, p)
			continue
		}
		if isUnmerged(x, y) {
			conflicts = append(conflicts, p)
			continue
		}
		if x != ' ' && x != '?' {
			staged = append(staged, FileChange{Path: p, Status: string(x)})
		}
		if y != ' ' && y != '?' {
			unstaged = append(unstaged, FileChange{Path: p, Status: string(y)})
		}
	}
	return
}

func (s *Service) hasHead(ctx context.Context, dir string) (bool, error) {
	_, _, code, err := s.runGit(ctx, dir, "rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return false, err
	}
	return code == 0, nil
}

func (s *Service) refExists(ctx context.Context, dir, fullRef string) (bool, error) {
	_, _, code, err := s.runGit(ctx, dir, "show-ref", "--verify", "--quiet", fullRef)
	if err != nil {
		return false, err
	}
	return code == 0, nil
}

func (s *Service) currentBranchOf(ctx context.Context, dir string) string {
	out, _, code, err := s.runGit(ctx, dir, "symbolic-ref", "--short", "-q", "HEAD")
	if err != nil || code != 0 {
		return ""
	}
	return strings.TrimSpace(out)
}

func (s *Service) conflictPaths(ctx context.Context, dir string) ([]string, error) {
	out, err := s.mustGit(ctx, dir, "conflicts", "diff", "--name-only", "--diff-filter=U")
	if err != nil {
		return nil, err
	}
	paths := []string{}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if p := strings.TrimSpace(line); p != "" {
			paths = append(paths, unquoteGitPath(p))
		}
	}
	return paths, nil
}

func statusFileList(st RepoStatus) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(p string) {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, f := range st.Staged {
		add(f.Path)
	}
	for _, f := range st.Unstaged {
		add(f.Path)
	}
	for _, p := range st.Untracked {
		add(p)
	}
	for _, p := range st.Conflicts {
		add(p)
	}
	return out
}

func dirtyError(st RepoStatus) *apperr.Error {
	files := statusFileList(st)
	return apperr.New(apperr.CodeGitDirty,
		"Working tree memiliki perubahan pengguna yang belum di-commit. Commit atau simpan dulu perubahan tersebut.").
		WithDetail("field", "workspace").WithDetail("files", files)
}

func (s *Service) statusAt(ctx context.Context, projectID, dir string, network bool) (RepoStatus, error) {
	st := emptyStatus(projectID, dir, network)
	out, err := s.mustGit(ctx, dir, "status", "-c", "core.quotePath=false", "status", "--porcelain=v1", "-b")
	if err != nil {
		return RepoStatus{}, err
	}
	branch, ahead, behind, staged, unstaged, untracked, conflicts := parsePorcelain(out)
	has, err := s.hasHead(ctx, dir)
	if err != nil {
		return RepoStatus{}, err
	}
	if branch == "" {
		branch = s.currentBranchOf(ctx, dir)
	}
	st.IsRepo = true
	st.Branch = branch
	st.HasCommits = has
	st.Ahead = ahead
	st.Behind = behind
	st.Staged = staged
	st.Unstaged = unstaged
	st.Untracked = untracked
	st.Conflicts = conflicts
	st.Clean = len(staged) == 0 && len(unstaged) == 0 && len(untracked) == 0 && len(conflicts) == 0
	// Sinkron cache repositori (best-effort).
	if repoID := s.ensureRepoRow(ctx, projectID, dir, branch); repoID != "" {
		cur := branch
		if cur == "" {
			cur = s.currentBranchOf(ctx, dir)
		}
		// Sinkron cache branch (ringan; satu perintah for-each-ref).
		if branches, berr := s.branchesAt(ctx, dir); berr == nil {
			s.syncBranchesCache(ctx, projectID, repoID, branches)
		}
	}
	return st, nil
}

// Detect memeriksa apakah folder workspace proyek merupakan repositori Git
// (hanya root workspace; tidak menelusuri parent). Bila repo ada, status
// lengkap dikembalikan.
func (s *Service) Detect(ctx context.Context, projectID string) (RepoStatus, error) {
	projectID = strings.TrimSpace(projectID)
	dir, network, err := s.workspace(ctx, projectID)
	if err != nil {
		return RepoStatus{}, err
	}
	st := emptyStatus(projectID, dir, network)
	if !hasGitDir(dir) {
		return st, nil
	}
	return s.statusAt(ctx, projectID, dir, network)
}

// Status mengembalikan status repositori Git workspace proyek.
func (s *Service) Status(ctx context.Context, projectID string) (RepoStatus, error) {
	projectID = strings.TrimSpace(projectID)
	dir, network, err := s.requireRepo(ctx, projectID, false)
	if err != nil {
		return RepoStatus{}, err
	}
	return s.statusAt(ctx, projectID, dir, network)
}

// Init menginisialisasi repositori Git pada folder workspace dengan branch
// awal `main` (hanya folder lokal; network drive read-only ditolak).
func (s *Service) Init(ctx context.Context, projectID string) (RepoStatus, error) {
	projectID = strings.TrimSpace(projectID)
	dir, network, err := s.workspace(ctx, projectID)
	if err != nil {
		return RepoStatus{}, err
	}
	if network {
		return RepoStatus{}, apperr.New(apperr.CodeGitNetworkReadOnly, "Folder workspace berada di network drive (hanya baca).")
	}
	if hasGitDir(dir) {
		return RepoStatus{}, apperr.New(apperr.CodeGitExists, "Folder workspace sudah merupakan repositori Git.").
			WithDetail("field", "workspace")
	}
	if _, err := s.mustGit(ctx, dir, "init", "init", "-b", "main"); err != nil {
		return RepoStatus{}, err
	}
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID: projectID, Action: "git.init", EntityType: "git_repository", EntityID: projectID,
		Details: map[string]any{"path": dir, "branch": "main"},
	}); err != nil {
		s.logWarn("gagal mencatat audit git.init", "error", err.Error())
	}
	return s.statusAt(ctx, projectID, dir, false)
}

func (s *Service) branchesAt(ctx context.Context, dir string) ([]Branch, error) {
	out, err := s.mustGit(ctx, dir, "branches", "for-each-ref",
		"--format=%(refname:short)%00%(HEAD)%00%(objectname)", "refs/heads")
	if err != nil {
		return nil, err
	}
	branches := []Branch{}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\x00")
		if len(parts) < 3 {
			continue
		}
		branches = append(branches, Branch{
			Name: strings.TrimSpace(parts[0]), Current: strings.TrimSpace(parts[1]) == "*",
			Commit: strings.TrimSpace(parts[2]),
		})
	}
	if len(branches) == 0 {
		// Repositori tanpa commit: refs/heads kosong, tampilkan branch simbolik HEAD.
		if cur := s.currentBranchOf(ctx, dir); cur != "" {
			branches = append(branches, Branch{Name: cur, Current: true})
		}
	}
	return branches, nil
}

// Branches mengembalikan daftar branch lokal repositori (dan menyegarkan cache).
func (s *Service) Branches(ctx context.Context, projectID string) ([]Branch, error) {
	projectID = strings.TrimSpace(projectID)
	dir, _, err := s.requireRepo(ctx, projectID, false)
	if err != nil {
		return nil, err
	}
	branches, err := s.branchesAt(ctx, dir)
	if err != nil {
		return nil, err
	}
	cur := s.currentBranchOf(ctx, dir)
	if repoID := s.ensureRepoRow(ctx, projectID, dir, cur); repoID != "" {
		s.syncBranchesCache(ctx, projectID, repoID, branches)
	}
	return branches, nil
}

// CreateBranch membuat branch lokal baru di commit HEAD tanpa berpindah branch.
func (s *Service) CreateBranch(ctx context.Context, projectID, name string) (Branch, error) {
	projectID = strings.TrimSpace(projectID)
	n, err := validateRefName(name)
	if err != nil {
		return Branch{}, err
	}
	dir, _, err := s.requireRepo(ctx, projectID, true)
	if err != nil {
		return Branch{}, err
	}
	if _, _, code, rerr := s.runGit(ctx, dir, "check-ref-format", "refs/heads/"+n); rerr != nil {
		return Branch{}, rerr
	} else if code != 0 {
		return Branch{}, errInvalid("name", "Nama branch ditolak oleh Git (check-ref-format).")
	}
	exists, err := s.refExists(ctx, dir, "refs/heads/"+n)
	if err != nil {
		return Branch{}, err
	}
	if exists {
		return Branch{}, apperr.New(apperr.CodeGitExists, "Branch sudah ada: "+n).WithDetail("field", "name")
	}
	has, err := s.hasHead(ctx, dir)
	if err != nil {
		return Branch{}, err
	}
	if !has {
		return Branch{}, apperr.New(apperr.CodeGitFailed, "Branch baru memerlukan minimal satu commit di repositori.")
	}
	if _, err := s.mustGit(ctx, dir, "branch.create", "branch", n); err != nil {
		return Branch{}, err
	}
	head, err := s.mustGit(ctx, dir, "rev-parse", "rev-parse", "HEAD")
	if err != nil {
		return Branch{}, err
	}
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID: projectID, Action: "git.branch.create", EntityType: "git_branch", EntityID: n,
		Details: map[string]any{"name": n, "commit": strings.TrimSpace(head)},
	}); err != nil {
		s.logWarn("gagal mencatat audit git.branch.create", "error", err.Error())
	}
	if repoID := s.ensureRepoRow(ctx, projectID, dir, s.currentBranchOf(ctx, dir)); repoID != "" {
		if branches, berr := s.branchesAt(ctx, dir); berr == nil {
			s.syncBranchesCache(ctx, projectID, repoID, branches)
		}
	}
	return Branch{Name: n, Current: false, Commit: strings.TrimSpace(head)}, nil
}

// Checkout berpindah branch. Working tree kotor ditolak (MF-GIT-DIRTY) kecuali
// force eksplisit; bahkan dengan force, perintah tidak memakai `-f` sehingga
// Git sendiri menolak bila perubahan pengguna akan tertimpa (tidak ada
// perubahan pengguna yang dihapus).
func (s *Service) Checkout(ctx context.Context, projectID, name string, force bool) (RepoStatus, error) {
	projectID = strings.TrimSpace(projectID)
	n, err := validateRefName(name)
	if err != nil {
		return RepoStatus{}, err
	}
	dir, network, err := s.requireRepo(ctx, projectID, true)
	if err != nil {
		return RepoStatus{}, err
	}
	exists, err := s.refExists(ctx, dir, "refs/heads/"+n)
	if err != nil {
		return RepoStatus{}, err
	}
	if !exists {
		return RepoStatus{}, apperr.New(apperr.CodeGitNotFound, "Branch tidak ditemukan: "+n).WithDetail("field", "name")
	}
	cur := s.currentBranchOf(ctx, dir)
	if cur == n {
		return s.statusAt(ctx, projectID, dir, network)
	}
	if !force {
		st, serr := s.statusAt(ctx, projectID, dir, network)
		if serr != nil {
			return RepoStatus{}, serr
		}
		if !st.Clean {
			return RepoStatus{}, dirtyError(st)
		}
	}
	if _, err := s.mustGit(ctx, dir, "checkout", "checkout", n); err != nil {
		return RepoStatus{}, err
	}
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID: projectID, Action: "git.checkout", EntityType: "git_branch", EntityID: n,
		Details: map[string]any{"from": cur, "to": n, "force": force},
	}); err != nil {
		s.logWarn("gagal mencatat audit git.checkout", "error", err.Error())
	}
	return s.statusAt(ctx, projectID, dir, network)
}

func parseLog(out string) []Commit {
	commits := []Commit{}
	for _, rec := range strings.Split(out, "\x1e") {
		rec = strings.Trim(rec, "\r\n")
		if rec == "" {
			continue
		}
		fields := strings.Split(rec, "\x1f")
		if len(fields) < 6 {
			continue
		}
		commits = append(commits, Commit{
			Hash: fields[0], ShortHash: fields[1], Author: fields[2], Email: fields[3],
			Date: fields[4], Subject: fields[5],
		})
	}
	return commits
}

// Commits mengembalikan riwayat commit (terbaru dulu) dan menyegarkan cache
// git_commits. Repositori tanpa commit mengembalikan daftar kosong.
func (s *Service) Commits(ctx context.Context, projectID string, limit int, ref string) ([]Commit, error) {
	projectID = strings.TrimSpace(projectID)
	dir, _, err := s.requireRepo(ctx, projectID, false)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = maxCommitsDefault
	}
	if limit > maxCommitsLimit {
		limit = maxCommitsLimit
	}
	r, err := validateRevision(ref)
	if err != nil {
		return nil, err
	}
	has, err := s.hasHead(ctx, dir)
	if err != nil {
		return nil, err
	}
	if !has {
		return []Commit{}, nil
	}
	args := []string{"log", "--format=%H%x1f%h%x1f%an%x1f%ae%x1f%aI%x1f%s%x1e", "-n", itoa(limit)}
	if r != "" {
		args = append(args, r)
	}
	args = append(args, "--")
	out, err := s.mustGit(ctx, dir, "log", args...)
	if err != nil {
		return nil, err
	}
	commits := parseLog(out)
	cur := s.currentBranchOf(ctx, dir)
	branch := cur
	if r != "" && r != "HEAD" && !hashRe.MatchString(r) {
		branch = r
	}
	if repoID := s.ensureRepoRow(ctx, projectID, dir, cur); repoID != "" {
		s.syncCommitsCache(ctx, projectID, repoID, branch, commits)
	}
	return commits, nil
}

// Diff mengembalikan unified diff (working tree vs index, atau staged vs HEAD,
// opsional dibatasi satu path). Teks dipotong pada 512 KiB dengan penanda.
func (s *Service) Diff(ctx context.Context, projectID, ref string, staged bool, path string) (DiffResult, error) {
	projectID = strings.TrimSpace(projectID)
	dir, _, err := s.requireRepo(ctx, projectID, false)
	if err != nil {
		return DiffResult{}, err
	}
	r, err := validateRevision(ref)
	if err != nil {
		return DiffResult{}, err
	}
	p := ""
	if strings.TrimSpace(path) != "" {
		p, err = validateRelPath(path)
		if err != nil {
			return DiffResult{}, err
		}
	}
	args := []string{"-c", "core.quotePath=false", "diff", "--no-color"}
	if staged {
		args = append(args, "--staged")
	}
	if r != "" {
		args = append(args, r)
	}
	if p != "" {
		args = append(args, "--", p)
	}
	stdout, stderr, code, err := s.runGit(ctx, dir, args...)
	if err != nil {
		return DiffResult{}, err
	}
	if code != 0 {
		return DiffResult{}, apperr.Newf(apperr.CodeGitFailed, "Operasi Git gagal (diff): %s", truncate(strings.TrimSpace(stderr), 500))
	}
	res := DiffResult{Staged: staged, Ref: r, Path: p, Text: stdout}
	if len(stdout) > maxDiffBytes {
		res.Text = strings.ToValidUTF8(stdout[:maxDiffBytes], "")
		res.Truncated = true
	}
	return res, nil
}

func (s *Service) validatePathsList(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, errInvalid("paths", "Pilih minimal satu file.")
	}
	seen := map[string]bool{}
	clean := make([]string, 0, len(paths))
	for _, raw := range paths {
		p, err := validateRelPath(raw)
		if err != nil {
			return nil, err
		}
		if !seen[p] {
			seen[p] = true
			clean = append(clean, p)
		}
	}
	if len(clean) > 500 {
		return nil, errInvalid("paths", "Terlalu banyak path sekaligus (maks 500).")
	}
	return clean, nil
}

// Stage menambahkan path (relatif workspace) ke index Git.
func (s *Service) Stage(ctx context.Context, projectID string, paths []string) (RepoStatus, error) {
	projectID = strings.TrimSpace(projectID)
	clean, err := s.validatePathsList(paths)
	if err != nil {
		return RepoStatus{}, err
	}
	dir, network, err := s.requireRepo(ctx, projectID, true)
	if err != nil {
		return RepoStatus{}, err
	}
	args := append([]string{"add", "--"}, clean...)
	if _, err := s.mustGit(ctx, dir, "stage", args...); err != nil {
		return RepoStatus{}, err
	}
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID: projectID, Action: "git.stage", EntityType: "git_index", EntityID: projectID,
		Details: map[string]any{"paths": clean},
	}); err != nil {
		s.logWarn("gagal mencatat audit git.stage", "error", err.Error())
	}
	return s.statusAt(ctx, projectID, dir, network)
}

// Unstage mengeluarkan path dari index tanpa menyentuh isi working tree.
func (s *Service) Unstage(ctx context.Context, projectID string, paths []string) (RepoStatus, error) {
	projectID = strings.TrimSpace(projectID)
	clean, err := s.validatePathsList(paths)
	if err != nil {
		return RepoStatus{}, err
	}
	dir, network, err := s.requireRepo(ctx, projectID, true)
	if err != nil {
		return RepoStatus{}, err
	}
	has, err := s.hasHead(ctx, dir)
	if err != nil {
		return RepoStatus{}, err
	}
	var gitErr error
	if has {
		args := append([]string{"reset", "-q", "HEAD", "--"}, clean...)
		_, gitErr = s.mustGit(ctx, dir, "unstage", args...)
	} else {
		args := append([]string{"rm", "--cached", "-q", "--"}, clean...)
		_, gitErr = s.mustGit(ctx, dir, "unstage", args...)
	}
	if gitErr != nil {
		return RepoStatus{}, gitErr
	}
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID: projectID, Action: "git.unstage", EntityType: "git_index", EntityID: projectID,
		Details: map[string]any{"paths": clean},
	}); err != nil {
		s.logWarn("gagal mencatat audit git.unstage", "error", err.Error())
	}
	return s.statusAt(ctx, projectID, dir, network)
}

func (s *Service) gitConfigValue(ctx context.Context, dir, key string) (string, error) {
	stdout, _, code, err := s.runGit(ctx, dir, "config", "--get", key)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", nil
	}
	return strings.TrimSpace(stdout), nil
}

// Commit membuat commit dari perubahan yang sudah di-stage. Pesan wajib;
// identitas Git (user.name & user.email) harus sudah dikonfigurasi pengguna —
// kegagalan identitas dikembalikan jelas sebagai MF-GIT-CONFIG.
func (s *Service) Commit(ctx context.Context, projectID, message string) (CommitResult, error) {
	projectID = strings.TrimSpace(projectID)
	msg := strings.TrimSpace(message)
	if msg == "" {
		return CommitResult{}, errInvalid("message", "Pesan commit wajib diisi.")
	}
	if strings.ContainsRune(msg, 0) {
		return CommitResult{}, errInvalid("message", "Pesan commit memuat karakter tidak valid.")
	}
	if len([]rune(msg)) > maxCommitMessage {
		return CommitResult{}, errInvalid("message", "Pesan commit terlalu panjang (maks 5000 karakter).")
	}
	dir, network, err := s.requireRepo(ctx, projectID, true)
	if err != nil {
		return CommitResult{}, err
	}
	name, err := s.gitConfigValue(ctx, dir, "user.name")
	if err != nil {
		return CommitResult{}, err
	}
	email, err := s.gitConfigValue(ctx, dir, "user.email")
	if err != nil {
		return CommitResult{}, err
	}
	if name == "" || email == "" {
		return CommitResult{}, apperr.New(apperr.CodeGitConfig,
			"Identitas Git belum diatur. Setel user.name dan user.email lewat git config sebelum commit.").
			WithDetail("field", "identity")
	}
	st, err := s.statusAt(ctx, projectID, dir, network)
	if err != nil {
		return CommitResult{}, err
	}
	if len(st.Staged) == 0 {
		return CommitResult{}, apperr.New(apperr.CodeGitNothingStaged,
			"Tidak ada perubahan yang di-stage untuk di-commit.")
	}
	if _, err := s.mustGit(ctx, dir, "commit", "commit", "-m", msg); err != nil {
		return CommitResult{}, err
	}
	head, err := s.mustGit(ctx, dir, "rev-parse", "rev-parse", "HEAD")
	if err != nil {
		return CommitResult{}, err
	}
	short, err := s.mustGit(ctx, dir, "rev-parse", "rev-parse", "--short", "HEAD")
	if err != nil {
		return CommitResult{}, err
	}
	subject := msg
	if idx := strings.IndexAny(subject, "\r\n"); idx >= 0 {
		subject = subject[:idx]
	}
	subject = truncateRunes(strings.TrimSpace(subject), maxCommitSubject)
	headHash := strings.TrimSpace(head)
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID: projectID, Action: "git.commit", EntityType: "git_commit", EntityID: headHash,
		Details: map[string]any{
			"branch": st.Branch, "subject": subject, "files": len(st.Staged), "hash": headHash,
		},
	}); err != nil {
		s.logWarn("gagal mencatat audit git.commit", "error", err.Error())
	}
	// Segarkan cache commit (best-effort).
	if _, cerr := s.Commits(ctx, projectID, 20, ""); cerr != nil {
		s.logWarn("gagal menyegarkan cache commit Git", "error", cerr.Error())
	}
	return CommitResult{
		Hash: headHash, ShortHash: strings.TrimSpace(short), Branch: st.Branch, Subject: subject,
	}, nil
}

// Revert membatalkan satu commit melalui `git revert --no-edit <hash>`.
// Aksi riwayat Git adalah protected action (L4): wajib disetujui pengguna
// lewat Permission Engine sebelum perintah dijalankan; approval dipakai sekali.
func (s *Service) Revert(ctx context.Context, projectID, commitHash string) (RevertResult, error) {
	projectID = strings.TrimSpace(projectID)
	h, err := validateCommitHash(commitHash)
	if err != nil {
		return RevertResult{}, err
	}
	dir, network, err := s.requireRepo(ctx, projectID, true)
	if err != nil {
		return RevertResult{}, err
	}
	if _, _, code, cerr := s.runGit(ctx, dir, "cat-file", "-e", h+"^{commit}"); cerr != nil {
		return RevertResult{}, cerr
	} else if code != 0 {
		return RevertResult{}, apperr.New(apperr.CodeGitNotFound, "Commit tidak ditemukan: "+h).WithDetail("field", "commitHash")
	}
	action := permissions.Action{
		Type: "git.history", ProjectID: projectID, Target: h,
		Params: map[string]any{"op": "revert", "commit": h},
	}
	if err := s.authorizeProtected(ctx, action); err != nil {
		return RevertResult{}, err
	}
	// Periksa ulang setelah menunggu approval: working tree harus bersih dan
	// commit masih ada agar revert tidak menimpa perubahan pengguna.
	st, err := s.statusAt(ctx, projectID, dir, network)
	if err != nil {
		return RevertResult{}, err
	}
	if !st.Clean {
		return RevertResult{}, dirtyError(st)
	}
	if _, _, code, cerr := s.runGit(ctx, dir, "cat-file", "-e", h+"^{commit}"); cerr != nil {
		return RevertResult{}, cerr
	} else if code != 0 {
		return RevertResult{}, apperr.New(apperr.CodeGitNotFound, "Commit tidak ditemukan: "+h).WithDetail("field", "commitHash")
	}
	stdout, stderr, code, err := s.runGit(ctx, dir, "-c", "core.editor=true", "revert", "--no-edit", h)
	if err != nil {
		return RevertResult{}, err
	}
	if code != 0 {
		conflicts, cerr := s.conflictPaths(ctx, dir)
		if cerr == nil && len(conflicts) > 0 {
			if aerr := audit.Log(ctx, s.db, audit.Entry{
				ProjectID: projectID, Action: "git.revert", EntityType: "git_commit", EntityID: h,
				Details: map[string]any{"conflicted": true, "conflicts": conflicts},
			}); aerr != nil {
				s.logWarn("gagal mencatat audit git.revert", "error", aerr.Error())
			}
			return RevertResult{RevertedHash: h, Conflicted: true, Conflicts: conflicts}, nil
		}
		return RevertResult{}, apperr.Newf(apperr.CodeGitFailed, "Operasi Git gagal (revert): %s", truncate(strings.TrimSpace(stderr), 500))
	}
	head, err := s.mustGit(ctx, dir, "rev-parse", "rev-parse", "HEAD")
	if err != nil {
		return RevertResult{}, err
	}
	newHead := strings.TrimSpace(head)
	summary := strings.TrimSpace(stdout)
	if idx := strings.IndexAny(summary, "\r\n"); idx >= 0 {
		summary = summary[:idx]
	}
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID: projectID, Action: "git.revert", EntityType: "git_commit", EntityID: newHead,
		Details: map[string]any{"reverted": h, "newHead": newHead, "conflicted": false},
	}); err != nil {
		s.logWarn("gagal mencatat audit git.revert", "error", err.Error())
	}
	if _, cerr := s.Commits(ctx, projectID, 20, ""); cerr != nil {
		s.logWarn("gagal menyegarkan cache commit Git", "error", cerr.Error())
	}
	return RevertResult{RevertedHash: h, NewHead: newHead, Summary: truncate(summary, 500)}, nil
}

// CreateTag membuat tag (annotated bila message diisi) pada HEAD.
func (s *Service) CreateTag(ctx context.Context, projectID, name, message string) (Tag, error) {
	projectID = strings.TrimSpace(projectID)
	n, err := validateRefName(name)
	if err != nil {
		return Tag{}, err
	}
	msg := strings.TrimSpace(message)
	if len([]rune(msg)) > maxTagMessage {
		return Tag{}, errInvalid("message", "Pesan tag terlalu panjang (maks 2000 karakter).")
	}
	if strings.ContainsRune(msg, 0) {
		return Tag{}, errInvalid("message", "Pesan tag memuat karakter tidak valid.")
	}
	dir, _, err := s.requireRepo(ctx, projectID, true)
	if err != nil {
		return Tag{}, err
	}
	if _, _, code, cerr := s.runGit(ctx, dir, "check-ref-format", "refs/tags/"+n); cerr != nil {
		return Tag{}, cerr
	} else if code != 0 {
		return Tag{}, errInvalid("name", "Nama tag ditolak oleh Git (check-ref-format).")
	}
	exists, err := s.refExists(ctx, dir, "refs/tags/"+n)
	if err != nil {
		return Tag{}, err
	}
	if exists {
		return Tag{}, apperr.New(apperr.CodeGitExists, "Tag sudah ada: "+n).WithDetail("field", "name")
	}
	has, err := s.hasHead(ctx, dir)
	if err != nil {
		return Tag{}, err
	}
	if !has {
		return Tag{}, apperr.New(apperr.CodeGitFailed, "Tag memerlukan minimal satu commit di repositori.")
	}
	if msg != "" {
		if _, err := s.mustGit(ctx, dir, "tag", "tag", "-a", n, "-m", msg); err != nil {
			return Tag{}, err
		}
	} else {
		if _, err := s.mustGit(ctx, dir, "tag", "tag", n); err != nil {
			return Tag{}, err
		}
	}
	head, err := s.mustGit(ctx, dir, "rev-parse", "rev-parse", "HEAD")
	if err != nil {
		return Tag{}, err
	}
	commit := strings.TrimSpace(head)
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID: projectID, Action: "git.tag.create", EntityType: "git_tag", EntityID: n,
		Details: map[string]any{"name": n, "commit": commit, "message": truncate(msg, 200)},
	}); err != nil {
		s.logWarn("gagal mencatat audit git.tag.create", "error", err.Error())
	}
	return Tag{Name: n, Message: msg, Commit: commit}, nil
}

func normalizeStrategy(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "default", "no_ff", "no-ff", "ff_only", "ff-only":
	default:
		return "", errInvalid("strategy", "Strategi merge harus default, no_ff, atau ff_only.")
	}
	switch s {
	case "", "default":
		return "default", nil
	case "no_ff", "no-ff":
		return "no_ff", nil
	default:
		return "ff_only", nil
	}
}

// Merge menggabungkan branch lain ke branch aktif. Working tree kotor ditolak.
// Konflik tidak pernah auto-resolve: hasil memuat Conflicted=true dan daftar
// file konflik; pengguna menyelesaikan manual.
func (s *Service) Merge(ctx context.Context, projectID, branch, strategy string) (MergeResult, error) {
	projectID = strings.TrimSpace(projectID)
	b, err := validateRefName(branch)
	if err != nil {
		return MergeResult{}, err
	}
	strat, err := normalizeStrategy(strategy)
	if err != nil {
		return MergeResult{}, err
	}
	dir, network, err := s.requireRepo(ctx, projectID, true)
	if err != nil {
		return MergeResult{}, err
	}
	exists, err := s.refExists(ctx, dir, "refs/heads/"+b)
	if err != nil {
		return MergeResult{}, err
	}
	if !exists {
		return MergeResult{}, apperr.New(apperr.CodeGitNotFound, "Branch tidak ditemukan: "+b).WithDetail("field", "branch")
	}
	cur := s.currentBranchOf(ctx, dir)
	if cur == b {
		return MergeResult{}, errInvalid("branch", "Tidak dapat menggabungkan branch ke dirinya sendiri.")
	}
	st, err := s.statusAt(ctx, projectID, dir, network)
	if err != nil {
		return MergeResult{}, err
	}
	if !st.Clean {
		return MergeResult{}, dirtyError(st)
	}
	args := []string{"-c", "core.editor=true", "merge", "--no-edit"}
	switch strat {
	case "no_ff":
		args = append(args, "--no-ff")
	case "ff_only":
		args = append(args, "--ff-only")
	}
	args = append(args, b)
	_, stderr, code, rerr := s.runGit(ctx, dir, args...)
	if rerr != nil {
		return MergeResult{}, rerr
	}
	if code != 0 {
		conflicts, cerr := s.conflictPaths(ctx, dir)
		if cerr != nil {
			return MergeResult{}, cerr
		}
		if len(conflicts) > 0 {
			if aerr := audit.Log(ctx, s.db, audit.Entry{
				ProjectID: projectID, Action: "git.merge", EntityType: "git_branch", EntityID: b,
				Details: map[string]any{"branch": b, "strategy": strat, "conflicted": true, "conflicts": conflicts},
			}); aerr != nil {
				s.logWarn("gagal mencatat audit git.merge", "error", aerr.Error())
			}
			return MergeResult{Branch: b, Strategy: strat, Merged: false, Conflicted: true, Conflicts: conflicts}, nil
		}
		return MergeResult{}, apperr.Newf(apperr.CodeGitFailed, "Operasi Git gagal (merge): %s", truncate(strings.TrimSpace(stderr), 500))
	}
	head, err := s.mustGit(ctx, dir, "rev-parse", "rev-parse", "HEAD")
	if err != nil {
		return MergeResult{}, err
	}
	commit := strings.TrimSpace(head)
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID: projectID, Action: "git.merge", EntityType: "git_branch", EntityID: b,
		Details: map[string]any{"branch": b, "strategy": strat, "merged": true, "commit": commit},
	}); err != nil {
		s.logWarn("gagal mencatat audit git.merge", "error", err.Error())
	}
	if _, cerr := s.Commits(ctx, projectID, 20, ""); cerr != nil {
		s.logWarn("gagal menyegarkan cache commit Git", "error", cerr.Error())
	}
	return MergeResult{Branch: b, Strategy: strat, Merged: true, Commit: commit, Conflicts: []string{}}, nil
}

// Conflicts mengembalikan daftar path yang sedang konflik (unmerged).
func (s *Service) Conflicts(ctx context.Context, projectID string) ([]string, error) {
	projectID = strings.TrimSpace(projectID)
	dir, _, err := s.requireRepo(ctx, projectID, false)
	if err != nil {
		return nil, err
	}
	return s.conflictPaths(ctx, dir)
}

// AheadBehind menghitung commit lokal yang belum di upstream (ahead) dan
// commit upstream yang belum ditarik (behind). Tanpa upstream → 0, 0.
func (s *Service) AheadBehind(ctx context.Context, projectID string) (int, int, error) {
	projectID = strings.TrimSpace(projectID)
	dir, _, err := s.requireRepo(ctx, projectID, false)
	if err != nil {
		return 0, 0, err
	}
	stdout, _, code, rerr := s.runGit(ctx, dir, "rev-list", "--left-right", "--count", "@{upstream}...HEAD")
	if rerr != nil {
		return 0, 0, rerr
	}
	if code != 0 {
		return 0, 0, nil // tanpa upstream
	}
	fields := strings.Fields(strings.TrimSpace(stdout))
	if len(fields) < 2 {
		return 0, 0, nil
	}
	behind, _ := strconv.Atoi(fields[0])
	ahead, _ := strconv.Atoi(fields[1])
	return ahead, behind, nil
}

// EnsureCleanForAgent memastikan repositori siap untuk perubahan agent:
// repo ada dan tidak ada perubahan pengguna yang belum di-commit.
func (s *Service) EnsureCleanForAgent(ctx context.Context, projectID, taskID string) error {
	projectID = strings.TrimSpace(projectID)
	if _, err := validateTaskID(taskID); err != nil {
		return err
	}
	dir, network, err := s.requireRepo(ctx, projectID, false)
	if err != nil {
		return err
	}
	st, err := s.statusAt(ctx, projectID, dir, network)
	if err != nil {
		return err
	}
	if !st.Clean {
		return dirtyError(st)
	}
	return nil
}

// CreateTaskBranch membuat dan berpindah ke branch `myflow/task-{taskID}`
// hanya dari working tree bersih (proteksi perubahan pengguna). Dipakai alur
// Coding Agent (sesi 16).
func (s *Service) CreateTaskBranch(ctx context.Context, projectID, taskID string) (Branch, error) {
	projectID = strings.TrimSpace(projectID)
	id, err := validateTaskID(taskID)
	if err != nil {
		return Branch{}, err
	}
	branchName := "myflow/task-" + id
	if _, err := validateRefName(branchName); err != nil {
		return Branch{}, errInvalid("taskId", "Task ID menghasilkan nama branch yang tidak valid.")
	}
	dir, _, err := s.requireRepo(ctx, projectID, true)
	if err != nil {
		return Branch{}, err
	}
	if err := s.EnsureCleanForAgent(ctx, projectID, taskID); err != nil {
		return Branch{}, err
	}
	exists, err := s.refExists(ctx, dir, "refs/heads/"+branchName)
	if err != nil {
		return Branch{}, err
	}
	if exists {
		return Branch{}, apperr.New(apperr.CodeGitExists, "Branch task sudah ada: "+branchName).WithDetail("field", "taskId")
	}
	has, err := s.hasHead(ctx, dir)
	if err != nil {
		return Branch{}, err
	}
	if !has {
		return Branch{}, apperr.New(apperr.CodeGitFailed, "Branch task memerlukan minimal satu commit di repositori.")
	}
	if _, err := s.mustGit(ctx, dir, "task_branch", "checkout", "-b", branchName); err != nil {
		return Branch{}, err
	}
	head, err := s.mustGit(ctx, dir, "rev-parse", "rev-parse", "HEAD")
	if err != nil {
		return Branch{}, err
	}
	if err := audit.Log(ctx, s.db, audit.Entry{
		ProjectID: projectID, Action: "git.task_branch", EntityType: "git_branch", EntityID: branchName,
		Details: map[string]any{"taskId": id, "branch": branchName, "commit": strings.TrimSpace(head)},
	}); err != nil {
		s.logWarn("gagal mencatat audit git.task_branch", "error", err.Error())
	}
	if repoID := s.ensureRepoRow(ctx, projectID, dir, branchName); repoID != "" {
		if branches, berr := s.branchesAt(ctx, dir); berr == nil {
			s.syncBranchesCache(ctx, projectID, repoID, branches)
		}
	}
	return Branch{Name: branchName, Current: true, Commit: strings.TrimSpace(head)}, nil
}
