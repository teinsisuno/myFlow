package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveUsesEnvOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(EnvDataDir, dir)

	p, err := Resolve()
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	abs, _ := filepath.Abs(dir)
	if p.Root != abs {
		t.Fatalf("Root = %q, want %q", p.Root, abs)
	}
	if p.DBPath != filepath.Join(abs, "data", "myflow.db") {
		t.Errorf("DBPath = %q", p.DBPath)
	}
	if p.LogsDir != filepath.Join(abs, "logs") {
		t.Errorf("LogsDir = %q", p.LogsDir)
	}
	if p.SessionFile != filepath.Join(abs, "config", "session.bin") {
		t.Errorf("SessionFile = %q", p.SessionFile)
	}
}

func TestResolveDefaultContainsAppName(t *testing.T) {
	t.Setenv(EnvDataDir, "")

	p, err := Resolve()
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if filepath.Base(p.Root) != "MyFlow" {
		t.Fatalf("Root base = %q, want MyFlow", filepath.Base(p.Root))
	}
	if filepath.Base(p.LogsDir) != "logs" || filepath.Base(p.BackupsDir) != "backups" {
		t.Errorf("unexpected dirs: %+v", p)
	}
}

func TestEnsureDirsCreatesAll(t *testing.T) {
	root := filepath.Join(t.TempDir(), "MyFlow")
	p := FromRoot(root)
	if err := p.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	for _, dir := range []string{p.Root, p.DataDir, p.BackupsDir, p.LogsDir, p.ConfigDir} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Errorf("direktori %s tidak ada: %v", dir, err)
			continue
		}
		if !info.IsDir() {
			t.Errorf("%s bukan direktori", dir)
		}
	}
}
