package gitx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"myflow/internal/apperr"
)

func TestValidateCloneURL(t *testing.T) {
	valid := []string{
		"https://github.com/a/b.git",
		"git@github.com:a/b.git",
		"ssh://git@host/x.git",
		`D:\repos\a`,
		"/tmp/a",
		"file:///D:/repos/a",
	}
	for _, raw := range valid {
		if _, err := ValidateCloneURL(raw); err != nil {
			t.Errorf("ValidateCloneURL(%q) harus valid, dapat: %v", raw, err)
		}
	}
	invalid := []string{
		"ext::sh -c whoami",
		"fd::x",
		"-u helper",
		"https://user:pass@host/a.git",
		"https://token@host/a.git",
		"javascript:alert(1)",
		"",
		"https://example.com/" + strings.Repeat("a", 2100),
		"https://example.com/a b",
		"https://example.com/a\nb",
	}
	for _, raw := range invalid {
		_, err := ValidateCloneURL(raw)
		if err == nil {
			t.Errorf("ValidateCloneURL(%q) harus ditolak", raw)
			continue
		}
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Code != apperr.CodeValInvalid || ae.Details["field"] != "gitUrl" {
			t.Errorf("ValidateCloneURL(%q) error = %v, want MF-VAL-400 field gitUrl", raw, err)
		}
	}
}

func TestValidateCloneBranch(t *testing.T) {
	for _, raw := range []string{"", "main", "feature/x-1"} {
		if _, err := ValidateCloneBranch(raw); err != nil {
			t.Errorf("ValidateCloneBranch(%q) harus valid: %v", raw, err)
		}
	}
	for _, raw := range []string{"-bad", "a..b", "a/", "a b"} {
		_, err := ValidateCloneBranch(raw)
		if err == nil {
			t.Errorf("ValidateCloneBranch(%q) harus ditolak", raw)
			continue
		}
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Code != apperr.CodeValInvalid || ae.Details["field"] != "gitBranch" {
			t.Errorf("ValidateCloneBranch(%q) error = %v, want MF-VAL-400 field gitBranch", raw, err)
		}
	}
}

func TestCloneLocalBareRepo(t *testing.T) {
	requireGit(t)
	env := newGitEnv(t, false)
	root := t.TempDir()
	src := filepath.Join(root, "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatalf("mkdir src: %v", err)
	}
	gitRun(t, src, "init", "--quiet")
	configureIdentity(t, src)
	writeFile(t, src, "hello.txt", "halo dari repo sumber")
	gitRun(t, src, "add", ".")
	gitRun(t, src, "commit", "--quiet", "-m", "awal")
	bare := filepath.Join(root, "bare.git")
	gitRun(t, root, "clone", "--quiet", "--bare", src, bare)

	target := filepath.Join(root, "hasil")
	if err := env.svc.Clone(context.Background(), bare, "", target); err != nil {
		t.Fatalf("Clone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, ".git")); err != nil {
		t.Fatalf(".git tidak ada: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(target, "hello.txt"))
	if err != nil || string(got) != "halo dari repo sumber" {
		t.Fatalf("isi hello.txt = %q, err=%v", got, err)
	}

	// Target sudah ada → error MF-GIT-* dan tidak menimpa.
	if err := env.svc.Clone(context.Background(), bare, "", target); err == nil {
		t.Fatal("target sudah ada harus ditolak")
	}

	// Branch tidak ada → error dan target tidak tertinggal.
	missing := filepath.Join(root, "tidak-ada")
	if err := env.svc.Clone(context.Background(), bare, "branch-tidak-ada", missing); err == nil {
		t.Fatal("branch tidak ada harus ditolak")
	}
	if _, err := os.Lstat(missing); !os.IsNotExist(err) {
		t.Fatalf("target gagal harus dibersihkan, stat err=%v", err)
	}

	// URL jahat ditolak sebelum git dijalankan.
	bad := filepath.Join(root, "jahat")
	if err := env.svc.Clone(context.Background(), "ext::sh -c whoami", "", bad); err == nil {
		t.Fatal("URL ext:: harus ditolak")
	}
	if _, err := os.Lstat(bad); !os.IsNotExist(err) {
		t.Fatalf("target tidak boleh dibuat untuk URL jahat")
	}
}
