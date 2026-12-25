package gitx

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func TestSecurityValidatePathRejectsTraversalAndMagic(t *testing.T) {
	bad := []string{
		"", "   ",
		"../x", `..\x`, "a/../../x", "a/../..",
		"/abs/path", `\abs\path`, `C:/Windows/win.ini`, `c:\temp\x`, "a:b",
		`\\?\C:\x`, "//server/share/x",
		"-p", "--option", "--upload-pack=evil",
		".git", ".git/config", ".GIT/config", ".Git/hooks/pre-commit", "src/.git/config",
		"a/.GIT/hooks/x", ":(glob)*", ":(top)secret.txt", ":!keep",
		"a\x00b", "a\nb", "a\rb", "a\tb", "file.", "CON", "nul.txt",
	}
	for _, raw := range bad {
		if got, err := validateRelPath(raw); err == nil {
			t.Errorf("validateRelPath(%q) harus ditolak, dapat %q", raw, got)
		}
	}
	good := []string{"a.txt", "src/app.ts", "dir/sub/file name.txt", "docs/readme.md"}
	for _, raw := range good {
		if _, err := validateRelPath(raw); err != nil {
			t.Errorf("validateRelPath(%q) harus valid: %v", raw, err)
		}
	}
}

func TestSecurityGitPathInjectionRejectedAtService(t *testing.T) {
	env := newGitEnv(t, false)
	ctx := context.Background()
	if _, err := env.svc.Init(ctx, env.project); err != nil {
		t.Fatalf("Init: %v", err)
	}
	writeFile(t, env.dir, "a.txt", "a\n")
	writeFile(t, env.dir, "b.txt", "b\n")
	gitRun(t, env.dir, "add", ".")
	configureIdentity(t, env.dir)
	gitRun(t, env.dir, "commit", "-m", "awal")

	badPaths := [][]string{
		{"../x"}, {`..\x`}, {"/abs"}, {"C:/Windows/win.ini"}, {`.git/config`},
		{".GIT/config"}, {"src/.git/x"}, {":(glob)*"}, {"--option"}, {"-p"},
		{"a.txt\x00b"}, {"a\nb"}, {"a/../../x"}, {`\\?\C:\x`},
	}
	for _, paths := range badPaths {
		if _, err := env.svc.Stage(ctx, env.project, paths); err == nil {
			t.Errorf("Stage(%q) harus ditolak", paths)
		} else {
			requireGitCode(t, err, apperr.CodeValInvalid)
		}
		if _, err := env.svc.Unstage(ctx, env.project, paths); err == nil {
			t.Errorf("Unstage(%q) harus ditolak", paths)
		} else {
			requireGitCode(t, err, apperr.CodeValInvalid)
		}
	}

	// Wildcard harus literal (GIT_LITERAL_PATHSPECS=1): '*.txt' tidak boleh
	// men-stage a.txt/b.txt di luar path yang diminta.
	if _, err := env.svc.Stage(ctx, env.project, []string{"*.txt"}); err == nil {
		t.Errorf("Stage wildcard '*.txt' tidak boleh berhasil tanpa file literal")
	}
	st, err := env.svc.Status(ctx, env.project)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(st.Staged) != 0 {
		t.Fatalf("wildcard men-stage file: %+v", st.Staged)
	}

	// Path jahat lewat Diff juga ditolak.
	for _, p := range []string{"../x", ".GIT/config", "C:/x", `\\?\x`, ":magic"} {
		if _, err := env.svc.Diff(ctx, env.project, "", false, p); err == nil {
			t.Errorf("Diff path %q harus ditolak", p)
		} else {
			requireGitCode(t, err, apperr.CodeValInvalid)
		}
	}

	// Pastikan .git tidak berubah (config & hook tetap asli).
	if _, err := os.Stat(filepath.Join(env.dir, ".git", "config")); err != nil {
		t.Fatalf(".git/config hilang: %v", err)
	}
}

func TestSecurityRefNameInjectionRejected(t *testing.T) {
	bad := []string{
		"", "   ",
		"-b", "--orphan", "-", "--upload-pack=evil", "--output=/tmp/x",
		"../evil", "a..b", "a//b", "a/", "a.", "/a", ".hidden", "a/.hidden", "foo.lock",
		"a b", "a;b", "a|b", "a&&b", "$(touch x)", "`touch x`", "a@{0}", "a\\b",
		"a\nb", "a\x00b", "a:b", "a~b", "a^b", "a?b", "a*b", "a[b", strings.Repeat("a", 201),
	}
	for _, name := range bad {
		if got, err := validateRefName(name); err == nil {
			t.Errorf("validateRefName(%q) harus ditolak, dapat %q", name, got)
		}
	}

	env := newGitEnv(t, false)
	ctx := context.Background()
	if _, err := env.svc.Init(ctx, env.project); err != nil {
		t.Fatalf("Init: %v", err)
	}
	writeFile(t, env.dir, "a.txt", "a\n")
	gitRun(t, env.dir, "add", ".")
	configureIdentity(t, env.dir)
	gitRun(t, env.dir, "commit", "-m", "awal")
	refsBefore := gitRun(t, env.dir, "for-each-ref", "--format=%(refname)")

	badServiceRefs := []string{"-b", "--orphan", "../x", "a..b", "a b", "a;b", "$(touch x)", "`touch x`", "a@{0}", "foo.lock", ".hidden"}
	for _, name := range badServiceRefs {
		if _, err := env.svc.CreateBranch(ctx, env.project, name); err == nil {
			t.Errorf("CreateBranch(%q) harus ditolak", name)
		} else {
			requireGitCode(t, err, apperr.CodeValInvalid)
		}
		if _, err := env.svc.CreateTag(ctx, env.project, name, "x"); err == nil {
			t.Errorf("CreateTag(%q) harus ditolak", name)
		} else {
			requireGitCode(t, err, apperr.CodeValInvalid)
		}
		if _, err := env.svc.Checkout(ctx, env.project, name, false); err == nil {
			t.Errorf("Checkout(%q) harus ditolak", name)
		} else {
			requireGitCode(t, err, apperr.CodeValInvalid)
		}
		if _, err := env.svc.Merge(ctx, env.project, name, "default"); err == nil {
			t.Errorf("Merge(%q) harus ditolak", name)
		} else {
			requireGitCode(t, err, apperr.CodeValInvalid)
		}
	}
	refsAfter := gitRun(t, env.dir, "for-each-ref", "--format=%(refname)")
	if refsAfter != refsBefore {
		t.Fatalf("refs berubah setelah percobaan injeksi:\nsebelum: %s\nsesudah: %s", refsBefore, refsAfter)
	}
	if _, err := os.Stat(filepath.Join(env.dir, "x")); err == nil {
		t.Fatal("injeksi shell menciptakan file x di workspace")
	}
}

func TestSecurityRevisionAndCommitMessageInjection(t *testing.T) {
	badRev := []string{"--output=/tmp/x", "--pager", "HEAD;rm -rf .", "..", "a@{u}", "HEAD with space", "-n5", "a\x00b"}
	for _, r := range badRev {
		if _, err := validateRevision(r); err == nil {
			t.Errorf("validateRevision(%q) harus ditolak", r)
		}
	}
	for _, h := range []string{"", "--upload-pack=evil", "zzzz", "abc\x00", strings.Repeat("a", 65), "HEAD"} {
		if _, err := validateCommitHash(h); err == nil {
			t.Errorf("validateCommitHash(%q) harus ditolak", h)
		}
	}

	env := newGitEnv(t, false)
	ctx := context.Background()
	if _, err := env.svc.Init(ctx, env.project); err != nil {
		t.Fatalf("Init: %v", err)
	}
	writeFile(t, env.dir, "a.txt", "a\n")
	gitRun(t, env.dir, "add", ".")
	configureIdentity(t, env.dir)
	gitRun(t, env.dir, "commit", "-m", "awal")

	for _, r := range badRev {
		if _, err := env.svc.Commits(ctx, env.project, 10, r); err == nil {
			t.Errorf("Commits(ref=%q) harus ditolak", r)
		} else {
			requireGitCode(t, err, apperr.CodeValInvalid)
		}
		if _, err := env.svc.Diff(ctx, env.project, r, false, ""); err == nil {
			t.Errorf("Diff(ref=%q) harus ditolak", r)
		} else {
			requireGitCode(t, err, apperr.CodeValInvalid)
		}
	}
	if _, err := env.svc.Revert(ctx, env.project, "--upload-pack=evil"); err == nil {
		t.Error("Revert hash jahat harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeValInvalid)
	}

	// Pesan commit dengan metakarakter shell/NUL: NUL ditolak; metakarakter
	// disimpan literal tanpa eksekusi shell.
	writeFile(t, env.dir, "b.txt", "b\n")
	if _, err := env.svc.Stage(ctx, env.project, []string{"b.txt"}); err != nil {
		t.Fatalf("Stage b.txt: %v", err)
	}
	if _, err := env.svc.Commit(ctx, env.project, "pesan\x00racun"); err == nil {
		t.Error("Commit dengan NUL harus ditolak")
	} else {
		requireGitCode(t, err, apperr.CodeValInvalid)
	}
	injected := `pesan $(touch hacked) && echo x | tee hacked2 ; & backtick ` + "`touch hacked3`" + ` "kutip"`
	if _, err := env.svc.Commit(ctx, env.project, injected); err != nil {
		t.Fatalf("Commit pesan literal: %v", err)
	}
	for _, sideEffect := range []string{"hacked", "hacked2", "hacked3"} {
		if _, err := os.Stat(filepath.Join(env.dir, sideEffect)); err == nil {
			t.Errorf("metakarakter shell dieksekusi: file %s dibuat", sideEffect)
		}
	}
	subject := strings.TrimSpace(gitRun(t, env.dir, "log", "-1", "--format=%s"))
	if subject != injected {
		t.Fatalf("pesan commit termutasi:\n got: %q\nwant: %q", subject, injected)
	}
	_ = exec.ErrNotFound
}
