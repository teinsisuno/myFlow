package native

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"myflow/internal/apperr"
)

// TestSecurityNormalizeRelPathRejectsBypasses menguji seluruh varian bypass
// path yang harus ditolak agent (traversal, absolut, extended prefix, ADS,
// drive relatif, .git case-variant, reserved device, ekor titik/spasi).
func TestSecurityNormalizeRelPathRejectsBypasses(t *testing.T) {
	bad := []string{
		"", "   ",
		"../x", "..\\x", "a/../../x", "a/./../x", "a/b/../../..",
		"/abs", `\abs`, "C:/x", "C:\\x", "c:relative", "C:",
		`\\?\C:\x`, `\\.\C:\x`, `\\?\UNC\server\share\x`, `//?/C:/x`,
		"file.txt:stream", "dir/file.txt::$DATA", "a/b:c",
		".git", ".git/config", "a/.GIT/x", "a/.Git/config",
		"CON", "con.txt", "NUL", "PRN.log", "AUX", "COM1", "com9.txt", "LPT1", "lpt9.log",
		"dir/CON/x", "file.", "dir./x", "dir /x",
		"a\nb", "a\rb", "a\x00b", "a\tb", "a<b", "a>b", "a\"b", "a|b", "a?b", "a*b",
		".//",
	}
	for _, raw := range bad {
		if got, err := normalizeRelPath(raw); err == nil {
			t.Errorf("normalizeRelPath(%q) harus ditolak, dapat %q", raw, got)
		} else {
			ae := apperr.From(err)
			if ae.Code != apperr.CodeAgentPath {
				t.Errorf("normalizeRelPath(%q) code = %q, want %q", raw, ae.Code, apperr.CodeAgentPath)
			}
		}
	}
	good := []string{"a.txt", "src/app.ts", "dir/sub/file name.txt", ".", "./", ".env", "a..b", "..hidden"}
	for _, raw := range good {
		if _, err := normalizeRelPath(raw); err != nil {
			t.Errorf("normalizeRelPath(%q) harus valid: %v", raw, err)
		}
	}
}

// TestSecurityResolveWorkspacePathJunctionEscape memastikan junction/symlink
// di workspace yang mengarah keluar ditolak untuk read maupun create.
func TestSecurityResolveWorkspacePathJunctionEscape(t *testing.T) {
	base := t.TempDir()
	ws := filepath.Join(base, "ws")
	outside := filepath.Join(base, "outside")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatalf("mkdir ws: %v", err)
	}
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatalf("mkdir outside: %v", err)
	}
	secretFile := filepath.Join(outside, "secret.txt")
	if err := os.WriteFile(secretFile, []byte("RAHASIA_LUAR_WORKSPACE\n"), 0o644); err != nil {
		t.Fatalf("write secret: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws, "ok.txt"), []byte("ok\n"), 0o644); err != nil {
		t.Fatalf("write ok: %v", err)
	}

	link := filepath.Join(ws, "junc")
	created := false
	if runtime.GOOS == "windows" {
		out, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput()
		if err != nil {
			t.Logf("mklink /J gagal (uji junction dilewati): %v %s", err, out)
		} else {
			created = true
		}
	} else if err := os.Symlink(outside, link); err == nil {
		created = true
	}
	if created {
		for _, raw := range []string{"junc/secret.txt", "junc/sub/secret.txt", "junc", "junc/new.txt"} {
			if abs, rel, err := resolveWorkspacePath(ws, raw); err == nil {
				t.Errorf("resolveWorkspacePath(%q) harus ditolak, dapat %q (%q)", raw, abs, rel)
			} else if apperr.From(err).Code != apperr.CodeAgentPath {
				t.Errorf("resolveWorkspacePath(%q) code = %q", raw, apperr.From(err).Code)
			}
		}
		if abs, _, err := resolveForCreate(ws, "junc/baru.txt"); err == nil {
			t.Errorf("resolveForCreate lewat junction harus ditolak, dapat %q", abs)
		}
	}

	// File symlink langsung ke luar (bila didukung OS/hak).
	fileLink := filepath.Join(ws, "link.txt")
	if err := os.Symlink(secretFile, fileLink); err == nil {
		if abs, _, err := resolveWorkspacePath(ws, "link.txt"); err == nil {
			t.Errorf("symlink file ke luar harus ditolak, dapat %q", abs)
		} else if apperr.From(err).Code != apperr.CodeAgentPath {
			t.Errorf("symlink file code = %q", apperr.From(err).Code)
		}
	}

	// Path sah di dalam workspace tetap dapat diresolusi.
	abs, rel, err := resolveWorkspacePath(ws, "ok.txt")
	if err != nil {
		t.Fatalf("resolveWorkspacePath ok.txt: %v", err)
	}
	if rel != "ok.txt" {
		t.Errorf("rel = %q, want ok.txt", rel)
	}
	if !withinRoot(strings.ToLower(filepath.Clean(ws)), strings.ToLower(filepath.Clean(abs))) {
		if !withinRoot(filepath.Clean(ws), filepath.Clean(abs)) {
			t.Errorf("abs %q di luar ws", abs)
		}
	}
	rootAbs, rootRel, err := resolveWorkspacePath(ws, ".")
	if err != nil || rootRel != "." {
		t.Fatalf("resolveWorkspacePath(.) = %q, %q, %v", rootAbs, rootRel, err)
	}
}

// TestSecurityParseCommandLineInjection memastikan parser terminal menolak
// operator/substitusi shell, karakter kontrol, program asing, dan path binary.
func TestSecurityParseCommandLineInjection(t *testing.T) {
	bad := []string{
		"", "   ",
		"go version\nwhoami", "go version\r\nwhoami", "go version\x00",
		"go version && calc", "go version ; calc", "go version | more",
		"go version > out.txt", "go version < in.txt",
		"go version $(whoami)", "go version `whoami`", "go version & calc",
		`go version "belum tutup`, "go version 'belum tutup",
		"cmd /c whoami", "powershell -c whoami", "pwsh -c whoami", "sh -c whoami",
		"C:/Windows/System32/cmd.exe /c whoami", `.\go version`, "go/evil version",
		"./git status", "git; status", "GIT.EXE\nstatus",
		strings.Repeat("a", maxCommandLen+1),
	}
	for _, cmd := range bad {
		if bin, _, _, err := parseCommandLine(cmd); err == nil {
			t.Errorf("parseCommandLine(%q) harus ditolak, dapat bin=%q", cmd, bin)
		} else if apperr.From(err).Code != apperr.CodeAgentTool {
			t.Errorf("parseCommandLine(%q) code = %q", cmd, apperr.From(err).Code)
		}
	}
	good := []struct {
		cmd  string
		bin  string
		args []string
	}{
		{"go version", "go", []string{"version"}},
		{"git status", "git", []string{"status"}},
		{"npm test -- --run", "npm", []string{"test", "--", "--run"}},
		{"npx vitest run", "npx", []string{"vitest", "run"}},
		{"node -v", "node", []string{"-v"}},
		{"wails build", "wails", []string{"build"}},
		{"GIT.EXE status", "git", []string{"status"}},
		{`git commit -m "pesan uji"`, "git", []string{"commit", "-m", "pesan uji"}},
		{`git log --format='%h %s'`, "git", []string{"log", "--format=%h %s"}},
	}
	for _, tc := range good {
		bin, args, _, err := parseCommandLine(tc.cmd)
		if err != nil {
			t.Errorf("parseCommandLine(%q) error: %v", tc.cmd, err)
			continue
		}
		if bin != tc.bin {
			t.Errorf("parseCommandLine(%q) bin = %q, want %q", tc.cmd, bin, tc.bin)
		}
		if strings.Join(args, "\x1f") != strings.Join(tc.args, "\x1f") {
			t.Errorf("parseCommandLine(%q) args = %q, want %q", tc.cmd, args, tc.args)
		}
	}
}
