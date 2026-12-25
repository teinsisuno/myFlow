package gitx

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"myflow/internal/ai/permissions"
	"myflow/internal/apperr"
	"myflow/internal/audit"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
	"myflow/internal/projects"
)

type gitEnv struct {
	t       *testing.T
	d       *db.DB
	svc     *Service
	perms   *permissions.Engine
	project string
	dir     string
}

func requireGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git tidak tersedia di PATH")
	}
}

func newGitEnv(t *testing.T, network bool) *gitEnv {
	t.Helper()
	requireGit(t)
	// Isolasi identitas/config Git dari konfigurasi global mesin pengembang.
	emptyCfg := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(emptyCfg, nil, 0o644); err != nil {
		t.Fatalf("tulis gitconfig kosong: %v", err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", emptyCfg)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	d := dbtest.OpenTemp(t)
	dir := t.TempDir()
	pid := "proj-git"
	now := db.NowUTC()
	ctx := context.Background()
	if _, err := d.ExecContext(ctx,
		`INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES (?, 'Proyek Git', '', 'active', ?, ?)`,
		pid, now, now); err != nil {
		t.Fatalf("seed project: %v", err)
	}
	net := 0
	if network {
		net = 1
	}
	if _, err := d.ExecContext(ctx, `
		INSERT INTO project_folders(id, project_id, path, kind, is_active, is_network, created_at, updated_at)
		VALUES ('folder-git', ?, ?, 'connected', 1, ?, ?, ?)`, pid, dir, net, now, now); err != nil {
		t.Fatalf("seed folder: %v", err)
	}
	projSvc := projects.New(d, config.FromRoot(t.TempDir()), nil)
	perms := permissions.New(d, nil)
	svc := New(d, nil, projSvc)
	svc.SetPermissions(perms)
	return &gitEnv{t: t, d: d, svc: svc, perms: perms, project: pid, dir: dir}
}

func gitRun(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_AUTHOR_NAME=Tester", "GIT_AUTHOR_EMAIL=tester@example.com",
		"GIT_COMMITTER_NAME=Tester", "GIT_COMMITTER_EMAIL=tester@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func configureIdentity(t *testing.T, dir string) {
	t.Helper()
	gitRun(t, dir, "config", "user.name", "Tester")
	gitRun(t, dir, "config", "user.email", "tester@example.com")
}

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

func readFile(t *testing.T, dir, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return string(raw)
}

func requireGitCode(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil {
		t.Fatalf("error nil, want %s", code)
	}
	ae := apperr.From(err)
	if ae.Code != code {
		t.Fatalf("code = %q, want %q (message: %q)", ae.Code, code, ae.Message)
	}
}

func decideNextApproval(t *testing.T, perms *permissions.Engine, projectID string, approve bool, note string) permissions.Approval {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		list, err := perms.PendingApprovals(context.Background(), projectID)
		if err == nil && len(list) > 0 {
			decided, err := perms.DecideInProject(context.Background(), projectID, list[0].ID, approve, note)
			if err != nil {
				t.Fatalf("DecideInProject: %v", err)
			}
			return decided
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("approval tidak muncul")
	return permissions.Approval{}
}

func TestDetectInitStatusAndCache(t *testing.T) {
	e := newGitEnv(t, false)
	ctx := context.Background()

	st, err := e.svc.Detect(ctx, e.project)
	if err != nil {
		t.Fatalf("Detect: %v", err)
	}
	if st.IsRepo || !st.Clean || st.WorkspacePath == "" {
		t.Fatalf("Detect sebelum init = %+v", st)
	}
	if _, err := e.svc.Status(ctx, e.project); err == nil {
		t.Fatal("Status bukan repo harus error")
	} else {
		requireGitCode(t, err, apperr.CodeGitNotRepo)
	}

	initSt, err := e.svc.Init(ctx, e.project)
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	if !initSt.IsRepo || initSt.Branch != "main" || initSt.HasCommits || !initSt.Clean {
		t.Fatalf("Init status = %+v", initSt)
	}
	if _, err := os.Stat(filepath.Join(e.dir, ".git")); err != nil {
		t.Fatalf("folder .git tidak dibuat: %v", err)
	}
	// Init ulang ditolak.
	if _, err := e.svc.Init(ctx, e.project); err == nil {
		t.Fatal("Init ulang harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeGitExists)
	}

	det, err := e.svc.Detect(ctx, e.project)
	if err != nil || !det.IsRepo || det.Branch != "main" {
		t.Fatalf("Detect setelah init = %+v, %v", det, err)
	}
	// Cache metadata tersinkron.
	var path, branch string
	if err := e.d.QueryRowContext(ctx,
		`SELECT path, current_branch FROM git_repositories WHERE project_id = ?`, e.project).Scan(&path, &branch); err != nil {
		t.Fatalf("cache git_repositories: %v", err)
	}
	if path != e.dir || branch != "main" {
		t.Fatalf("cache repo = %q %q", path, branch)
	}
	var bc int
	if err := e.d.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM git_branches WHERE project_id = ? AND name = 'main' AND is_current = 1`, e.project).Scan(&bc); err != nil || bc != 1 {
		t.Fatalf("cache git_branches main = %d, %v", bc, err)
	}

	// Proyek tanpa folder workspace → error terstruktur.
	now := db.NowUTC()
	if _, err := e.d.ExecContext(ctx,
		`INSERT INTO projects(id, name, description, status, created_at, updated_at) VALUES ('proj-nofolder', 'Tanpa Folder', '', 'active', ?, ?)`,
		now, now); err != nil {
		t.Fatalf("seed project nofolder: %v", err)
	}
	if _, err := e.svc.Detect(ctx, "proj-nofolder"); err == nil {
		t.Fatal("Detect tanpa folder harus error")
	} else {
		requireGitCode(t, err, apperr.CodeGitNoWorkspace)
	}
}

func TestStageCommitUnstageDiffAndLog(t *testing.T) {
	e := newGitEnv(t, false)
	ctx := context.Background()
	if _, err := e.svc.Init(ctx, e.project); err != nil {
		t.Fatalf("Init: %v", err)
	}
	configureIdentity(t, e.dir)
	writeFile(t, e.dir, "a.txt", "hello\n")
	writeFile(t, e.dir, "dir/b.txt", "dunia\n")

	st, err := e.svc.Status(ctx, e.project)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Clean || len(st.Untracked) != 2 {
		t.Fatalf("status dirty awal = %+v", st)
	}
	// Stage + commit tanpa identitas? identitas sudah diset; tanpa stage dulu ditolak.
	if _, err := e.svc.Commit(ctx, e.project, "belum ada staged"); err == nil {
		t.Fatal("Commit tanpa staged harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeGitNothingStaged)
	}
	st, err = e.svc.Stage(ctx, e.project, []string{"a.txt", "dir/b.txt"})
	if err != nil {
		t.Fatalf("Stage: %v", err)
	}
	if len(st.Staged) != 2 || len(st.Untracked) != 0 {
		t.Fatalf("status setelah stage = %+v", st)
	}
	// Unstage sebelum ada commit (unborn HEAD) memakai rm --cached.
	st, err = e.svc.Unstage(ctx, e.project, []string{"a.txt"})
	if err != nil {
		t.Fatalf("Unstage unborn: %v", err)
	}
	if len(st.Staged) != 1 || len(st.Untracked) != 1 || st.Untracked[0] != "a.txt" {
		t.Fatalf("status setelah unstage = %+v", st)
	}
	if _, err := e.svc.Stage(ctx, e.project, []string{"a.txt"}); err != nil {
		t.Fatalf("Stage ulang: %v", err)
	}
	if _, err := e.svc.Commit(ctx, e.project, "  "); err == nil {
		t.Fatal("commit message kosong harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeValInvalid)
	}
	// Pesan berisi karakter shell tidak dieksekusi (argumen array, tanpa shell).
	res, err := e.svc.Commit(ctx, e.project, "Initial commit; touch evil.txt && echo pwned")
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	if len(res.Hash) != 40 || res.Branch != "main" || !strings.HasPrefix(res.Subject, "Initial commit") {
		t.Fatalf("CommitResult = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "evil.txt")); !os.IsNotExist(err) {
		t.Fatal("pesan commit dieksekusi sebagai shell (evil.txt terbentuk)")
	}
	st, err = e.svc.Status(ctx, e.project)
	if err != nil || !st.Clean || !st.HasCommits {
		t.Fatalf("status setelah commit = %+v, %v", st, err)
	}

	// Log + cache commit.
	commits, err := e.svc.Commits(ctx, e.project, 10, "")
	if err != nil || len(commits) != 1 || commits[0].Hash != res.Hash || commits[0].Author != "Tester" {
		t.Fatalf("Commits = %+v, %v", commits, err)
	}
	var cached int
	if err := e.d.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM git_commits WHERE project_id = ? AND commit_hash = ?`, e.project, res.Hash).Scan(&cached); err != nil || cached != 1 {
		t.Fatalf("cache git_commits = %d, %v", cached, err)
	}
	if _, err := e.svc.Commits(ctx, e.project, 10, "--upload-pack=evil"); err == nil {
		t.Fatal("ref injeksi harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeValInvalid)
	}

	// Diff working tree + staged + path.
	writeFile(t, e.dir, "a.txt", "hello world\n")
	diff, err := e.svc.Diff(ctx, e.project, "", false, "a.txt")
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if !strings.Contains(diff.Text, "-hello") || !strings.Contains(diff.Text, "+hello world") || diff.Truncated {
		t.Fatalf("diff = %q", diff.Text)
	}
	stagedDiff, err := e.svc.Diff(ctx, e.project, "HEAD", true, "a.txt")
	if err != nil || strings.TrimSpace(stagedDiff.Text) != "" {
		t.Fatalf("diff staged sebelum stage harus kosong: %q, %v", stagedDiff.Text, err)
	}
	if _, err := e.svc.Diff(ctx, e.project, "", false, "../keluar.txt"); err == nil {
		t.Fatal("path traversal diff harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeValInvalid)
	}

	// Commit kedua; staged diff terhadap HEAD menampilkan perubahan.
	if _, err := e.svc.Stage(ctx, e.project, []string{"a.txt"}); err != nil {
		t.Fatalf("Stage diff: %v", err)
	}
	diffStaged, err := e.svc.Diff(ctx, e.project, "HEAD", true, "a.txt")
	if err != nil || !strings.Contains(diffStaged.Text, "+hello world") {
		t.Fatalf("diff staged = %q, %v", diffStaged.Text, err)
	}
	// Unstage setelah ada HEAD memakai reset (aman, tidak menyentuh file).
	st, err = e.svc.Unstage(ctx, e.project, []string{"a.txt"})
	if err != nil {
		t.Fatalf("Unstage setelah HEAD: %v", err)
	}
	if len(st.Staged) != 0 || len(st.Unstaged) != 1 {
		t.Fatalf("status unstage pasca-HEAD = %+v", st)
	}
	if got := readFile(t, e.dir, "a.txt"); got != "hello world\n" {
		t.Fatalf("unstage mengubah isi file: %q", got)
	}

	// Tanpa identitas Git → error jelas MF-GIT-CONFIG.
	gitRun(t, e.dir, "config", "--unset", "user.name")
	if _, err := e.svc.Stage(ctx, e.project, []string{"a.txt"}); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	if _, err := e.svc.Commit(ctx, e.project, "tanpa identitas"); err == nil {
		t.Fatal("commit tanpa identitas harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeGitConfig)
	}
	// Argumen injeksi ditolak sebelum menyentuh git.
	badPaths := [][]string{{"--upload-pack=evil"}, {"../luar.txt"}, {".git/config"}, {"C:/Windows/system.ini"}, {"-x"}}
	for _, paths := range badPaths {
		if _, err := e.svc.Stage(ctx, e.project, paths); err == nil {
			t.Errorf("Stage %v harus ditolak", paths)
		} else {
			requireGitCode(t, err, apperr.CodeValInvalid)
		}
	}
}

func TestBranchesCheckoutDirtyAndTaskBranch(t *testing.T) {
	e := newGitEnv(t, false)
	ctx := context.Background()
	if _, err := e.svc.Init(ctx, e.project); err != nil {
		t.Fatalf("Init: %v", err)
	}
	configureIdentity(t, e.dir)
	writeFile(t, e.dir, "base.txt", "base\n")
	if _, err := e.svc.Stage(ctx, e.project, []string{"base.txt"}); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	if _, err := e.svc.Commit(ctx, e.project, "base"); err != nil {
		t.Fatalf("Commit: %v", err)
	}

	br, err := e.svc.CreateBranch(ctx, e.project, "fitur/a")
	if err != nil || br.Name != "fitur/a" || br.Current || br.Commit == "" {
		t.Fatalf("CreateBranch = %+v, %v", br, err)
	}
	branches, err := e.svc.Branches(ctx, e.project)
	if err != nil || len(branches) != 2 {
		t.Fatalf("Branches = %+v, %v", branches, err)
	}
	// Branch tidak valid / injeksi ditolak.
	for _, name := range []string{"-x", "a b", "a..b", "x.lock", "HEAD~1", "a:b", "a; rm -rf", "/awal", "a//b", ""} {
		if _, err := e.svc.CreateBranch(ctx, e.project, name); err == nil {
			t.Errorf("CreateBranch(%q) harus ditolak", name)
		} else {
			requireGitCode(t, err, apperr.CodeValInvalid)
		}
	}
	if _, err := e.svc.CreateBranch(ctx, e.project, "fitur/a"); err == nil {
		t.Fatal("branch duplikat harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeGitExists)
	}

	// Perubahan pengguna belum di-commit melindungi checkout.
	writeFile(t, e.dir, "base.txt", "perubahan pengguna\n")
	if _, err := e.svc.Checkout(ctx, e.project, "fitur/a", false); err == nil {
		t.Fatal("checkout dengan working tree kotor harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeGitDirty)
		ae := apperr.From(err)
		files, _ := ae.Details["files"].([]string)
		if len(files) == 0 || files[0] != "base.txt" {
			t.Fatalf("detail files = %+v", ae.Details)
		}
	}
	if cur := e.svc.currentBranchOf(ctx, e.dir); cur != "main" {
		t.Fatalf("branch berubah setelah checkout ditolak: %q", cur)
	}
	if got := readFile(t, e.dir, "base.txt"); got != "perubahan pengguna\n" {
		t.Fatalf("perubahan pengguna hilang: %q", got)
	}
	// Force eksplisit tidak memakai `-f`: perubahan pengguna tetap utuh.
	st, err := e.svc.Checkout(ctx, e.project, "fitur/a", true)
	if err != nil {
		t.Fatalf("Checkout force: %v", err)
	}
	if st.Branch != "fitur/a" || st.Clean {
		t.Fatalf("status checkout = %+v", st)
	}
	if got := readFile(t, e.dir, "base.txt"); got != "perubahan pengguna\n" {
		t.Fatalf("checkout force menghapus perubahan pengguna: %q", got)
	}
	if _, err := e.svc.Checkout(ctx, e.project, "tidak-ada", false); err == nil {
		t.Fatal("checkout branch tidak ada harus error")
	} else {
		requireGitCode(t, err, apperr.CodeGitNotFound)
	}

	// Proteksi agent: dirty → tolak; bersih → branch myflow/task-{id}.
	if err := e.svc.EnsureCleanForAgent(ctx, e.project, "abc123"); err == nil {
		t.Fatal("EnsureCleanForAgent dengan dirty harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeGitDirty)
	}
	if _, err := e.svc.CreateTaskBranch(ctx, e.project, "abc123"); err == nil {
		t.Fatal("CreateTaskBranch dengan dirty harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeGitDirty)
	}
	if _, err := e.svc.CreateTaskBranch(ctx, e.project, "bad/id"); err == nil {
		t.Fatal("taskID dengan slash harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeValInvalid)
	}
	gitRun(t, e.dir, "checkout", "--", "base.txt")
	if cur := e.svc.currentBranchOf(ctx, e.dir); cur != "main" {
		// checkout -- path tidak pindah branch; pastikan kita kembali ke main dulu.
		t.Logf("current branch = %q", cur)
	}
	// Pastikan checkout ke main (sudah bersih).
	if _, err := e.svc.Checkout(ctx, e.project, "main", false); err != nil {
		t.Fatalf("checkout main: %v", err)
	}
	if err := e.svc.EnsureCleanForAgent(ctx, e.project, "abc123"); err != nil {
		t.Fatalf("EnsureCleanForAgent bersih: %v", err)
	}
	tb, err := e.svc.CreateTaskBranch(ctx, e.project, "abc123")
	if err != nil {
		t.Fatalf("CreateTaskBranch: %v", err)
	}
	if tb.Name != "myflow/task-abc123" || !tb.Current {
		t.Fatalf("task branch = %+v", tb)
	}
	if cur := e.svc.currentBranchOf(ctx, e.dir); cur != "myflow/task-abc123" {
		t.Fatalf("current branch setelah task branch = %q", cur)
	}
	records, _ := audit.List(ctx, e.d, audit.Filter{ProjectID: e.project, Action: "git.task_branch"})
	if len(records) != 1 {
		t.Fatalf("audit git.task_branch = %+v", records)
	}
}

func TestMergeConflictTagAndRevertThroughApproval(t *testing.T) {
	e := newGitEnv(t, false)
	ctx := context.Background()
	if _, err := e.svc.Init(ctx, e.project); err != nil {
		t.Fatalf("Init: %v", err)
	}
	configureIdentity(t, e.dir)
	writeFile(t, e.dir, "base.txt", "base\n")
	if _, err := e.svc.Stage(ctx, e.project, []string{"base.txt"}); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	base, err := e.svc.Commit(ctx, e.project, "base")
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}

	// Branch fitur mengubah base.txt; main mengubah base.txt → konflik.
	if _, err := e.svc.CreateBranch(ctx, e.project, "fitur"); err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	if _, err := e.svc.Checkout(ctx, e.project, "fitur", false); err != nil {
		t.Fatalf("Checkout fitur: %v", err)
	}
	writeFile(t, e.dir, "base.txt", "fitur\n")
	if _, err := e.svc.Stage(ctx, e.project, []string{"base.txt"}); err != nil {
		t.Fatalf("Stage fitur: %v", err)
	}
	if _, err := e.svc.Commit(ctx, e.project, "ubah di fitur"); err != nil {
		t.Fatalf("Commit fitur: %v", err)
	}
	if _, err := e.svc.Checkout(ctx, e.project, "main", false); err != nil {
		t.Fatalf("Checkout main: %v", err)
	}
	writeFile(t, e.dir, "base.txt", "main\n")
	if _, err := e.svc.Stage(ctx, e.project, []string{"base.txt"}); err != nil {
		t.Fatalf("Stage main: %v", err)
	}
	if _, err := e.svc.Commit(ctx, e.project, "ubah di main"); err != nil {
		t.Fatalf("Commit main: %v", err)
	}
	// Merge dengan working tree kotor ditolak.
	writeFile(t, e.dir, "dirty.txt", "x\n")
	if _, err := e.svc.Merge(ctx, e.project, "fitur", "default"); err == nil {
		t.Fatal("merge dirty harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeGitDirty)
	}
	if err := os.Remove(filepath.Join(e.dir, "dirty.txt")); err != nil {
		t.Fatalf("remove dirty: %v", err)
	}
	mr, err := e.svc.Merge(ctx, e.project, "fitur", "default")
	if err != nil {
		t.Fatalf("Merge conflict: %v", err)
	}
	if !mr.Conflicted || mr.Merged || len(mr.Conflicts) != 1 || mr.Conflicts[0] != "base.txt" {
		t.Fatalf("merge result = %+v", mr)
	}
	conflicts, err := e.svc.Conflicts(ctx, e.project)
	if err != nil || len(conflicts) != 1 || conflicts[0] != "base.txt" {
		t.Fatalf("Conflicts = %+v, %v", conflicts, err)
	}
	// Tidak pernah auto-resolve: file memuat marker konflik.
	if got := readFile(t, e.dir, "base.txt"); !strings.Contains(got, "<<<<<<<") {
		t.Fatalf("konflik tidak tampil di file: %q", got)
	}
	// Bersihkan state konflik untuk test berikutnya (di luar aplikasi).
	gitRun(t, e.dir, "merge", "--abort")
	if _, err := e.svc.Merge(ctx, e.project, "main", "default"); err == nil {
		t.Fatal("merge branch sendiri harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeValInvalid)
	}

	// Tag.
	tag, err := e.svc.CreateTag(ctx, e.project, "v1.0", "rilis pertama")
	if err != nil || tag.Name != "v1.0" || tag.Commit == "" {
		t.Fatalf("CreateTag = %+v, %v", tag, err)
	}
	if _, err := e.svc.CreateTag(ctx, e.project, "v1.0", ""); err == nil {
		t.Fatal("tag duplikat harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeGitExists)
	}
	for _, name := range []string{"-x", "a..b", "a b", "a;b"} {
		if _, err := e.svc.CreateTag(ctx, e.project, name, ""); err == nil {
			t.Errorf("CreateTag(%q) harus ditolak", name)
		} else {
			requireGitCode(t, err, apperr.CodeValInvalid)
		}
	}

	// Revert commit yang menambah file b.txt → wajib approval (git.history).
	writeFile(t, e.dir, "b.txt", "file b\n")
	if _, err := e.svc.Stage(ctx, e.project, []string{"b.txt"}); err != nil {
		t.Fatalf("Stage b: %v", err)
	}
	addCommit, err := e.svc.Commit(ctx, e.project, "tambah b")
	if err != nil {
		t.Fatalf("Commit b: %v", err)
	}
	// Ditolak pengguna → error MF-PERM-DENIED, HEAD tidak berubah.
	deniedCh := make(chan error, 1)
	go func() {
		_, rerr := e.svc.Revert(ctx, e.project, addCommit.Hash)
		deniedCh <- rerr
	}()
	decideNextApproval(t, e.perms, e.project, false, "jangan revert")
	if rerr := <-deniedCh; rerr == nil {
		t.Fatal("revert yang ditolak harus error")
	} else {
		requireGitCode(t, rerr, apperr.CodePermDenied)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "b.txt")); err != nil {
		t.Fatalf("file b.txt hilang padahal revert ditolak: %v", err)
	}
	// Disetujui → revert dijalankan sekali dan approval tercatat used.
	resCh := make(chan struct {
		res RevertResult
		err error
	}, 1)
	go func() {
		res, rerr := e.svc.Revert(ctx, e.project, addCommit.Hash)
		resCh <- struct {
			res RevertResult
			err error
		}{res, rerr}
	}()
	approved := decideNextApproval(t, e.perms, e.project, true, "boleh")
	if approved.ActionType != "git.history" || approved.Level != "L4_PROTECTED" {
		t.Fatalf("approval = %+v", approved)
	}
	out := <-resCh
	if out.err != nil {
		t.Fatalf("Revert approved: %v", out.err)
	}
	if out.res.Conflicted || out.res.NewHead == "" || out.res.NewHead == addCommit.Hash {
		t.Fatalf("revert result = %+v", out.res)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "b.txt")); !os.IsNotExist(err) {
		t.Fatal("file b.txt masih ada setelah revert")
	}
	used, _ := audit.List(ctx, e.d, audit.Filter{ProjectID: e.project, Action: "approval.used"})
	if len(used) != 1 {
		t.Fatalf("approval.used = %+v", used)
	}
	reverts, _ := audit.List(ctx, e.d, audit.Filter{ProjectID: e.project, Action: "git.revert"})
	if len(reverts) != 1 {
		t.Fatalf("audit git.revert = %+v", reverts)
	}
	_ = base

	// Revert commit tidak ada → error NotFound sebelum approval.
	if _, err := e.svc.Revert(ctx, e.project, "0123456789abcdef0123456789abcdef01234567"); err == nil {
		t.Fatal("revert commit tidak ada harus error")
	} else {
		requireGitCode(t, err, apperr.CodeGitNotFound)
	}
}

func TestNetworkWorkspaceReadOnly(t *testing.T) {
	e := newGitEnv(t, true)
	ctx := context.Background()
	if _, err := e.svc.Init(ctx, e.project); err == nil {
		t.Fatal("Init di network drive harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeGitNetworkReadOnly)
	}
	// Baca tetap diizinkan (bukan repo → Detect mengembalikan IsRepo=false).
	st, err := e.svc.Detect(ctx, e.project)
	if err != nil || st.IsRepo || !st.IsNetwork {
		t.Fatalf("Detect network = %+v, %v", st, err)
	}
}
