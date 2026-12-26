package convert

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"myflow/internal/projects"
)

func projectInputConnect(name, dir string) projects.ProjectInput {
	return projects.ProjectInput{Name: name, TemplateKey: "blank", FolderMode: "connect", FolderPath: dir}
}

func TestIsDeniedSecretPath(t *testing.T) {
	denied := []string{
		".env", "app/.env.local", "keys/server.pem", "deploy.key", "aws/credentials",
		"config/secrets.json", ".git/config", "mycredential.txt", ".npmrc",
		"certs/a.p12", "certs/a.pfx", "store.jks", "id_rsa", "home/.ssh/id_ed25519",
		"service-account-prod.json", "api.secret", "secrets/routes.ts",
		"credentials/main.go", "sub/.git/config", "app/secrets/nested/deep.ts",
	}
	for _, p := range denied {
		if !isDeniedSecretPath(p) {
			t.Errorf("isDeniedSecretPath(%q) = false, want true", p)
		}
	}
	allowed := []string{"src/main.ts", "README.md", "go.mod", "env.example", "src/env.ts"}
	for _, p := range allowed {
		if isDeniedSecretPath(p) {
			t.Errorf("isDeniedSecretPath(%q) = true, want false", p)
		}
	}
}

func TestBuildDigestExcludesSecretsAndLockfiles(t *testing.T) {
	e := newWSTestEnv(t)
	dir := filepath.Join(t.TempDir(), "repo")
	e.writeFile(dir, "src/main.ts", `console.log("ok")`)
	e.writeFile(dir, ".env", "SECRET=topsecret")
	e.writeFile(dir, "keys/server.pem", "PRIVATE KEY DATA")
	e.writeFile(dir, "package-lock.json", `{"lockfileVersion":3}`)
	e.writeFile(dir, "package.json", `{"name":"contoh"}`)
	e.writeFile(dir, "secrets/README.md", "RAHASIA_SEKRET")
	e.writeFile(dir, "credentials/package.json", `{"marker":"RAHASIA_KREDENSIAL"}`)

	detail, err := e.projSvc.Create(e.ctx, projectInputConnect("Digest", dir))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := e.projSvc.ScanFolder(e.ctx, detail.Project.ID); err != nil {
		t.Fatalf("ScanFolder: %v", err)
	}
	// Pastikan file sensitif benar-benar terindeks (uji denylist, bukan kebetulan scan).
	var indexed int
	if err := e.d.QueryRowContext(e.ctx,
		`SELECT COUNT(*) FROM file_index WHERE project_id = ? AND rel_path IN ('.env','keys/server.pem','package-lock.json','secrets/README.md','credentials/package.json')`,
		detail.Project.ID).Scan(&indexed); err != nil || indexed != 5 {
		t.Fatalf("file_index sensitif = %d, err=%v; want 5", indexed, err)
	}
	// Simulasikan entri file_index lama untuk node_modules (biasanya dilewati scan).
	now := "2026-12-26T00:00:00Z"
	if _, err := e.d.ExecContext(e.ctx, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at)
		VALUES ('fake-nm', ?, 'node_modules/x.js', 'h', 10, 'JavaScript', ?)`, detail.Project.ID, now); err != nil {
		t.Fatalf("insert fake node_modules: %v", err)
	}

	digest, stats, err := e.svc.buildDigest(e.ctx, detail.Project.ID, StepIdea)
	if err != nil {
		t.Fatalf("buildDigest: %v", err)
	}
	if !strings.Contains(digest, "src/main.ts") || !strings.Contains(digest, `console.log("ok")`) {
		t.Fatalf("digest tidak memuat src/main.ts:\n%s", digest)
	}
	for _, forbidden := range []string{"topsecret", "server.pem", "PRIVATE KEY", "package-lock", "node_modules", ".env"} {
		if strings.Contains(digest, forbidden) {
			t.Errorf("digest memuat %q yang terlarang:\n%s", forbidden, digest)
		}
	}
	if strings.Contains(digest, "RAHASIA_SEKRET") || strings.Contains(digest, "RAHASIA_KREDENSIAL") ||
		strings.Contains(digest, "secrets/README.md") || strings.Contains(digest, "credentials/package.json") {
		t.Fatalf("digest memuat file di direktori rahasia:\n%s", digest)
	}
	if stats.Files != 2 {
		t.Fatalf("stats.Files = %d, want 2 (src/main.ts + package.json)", stats.Files)
	}
}

func TestBuildDigestTruncatesLargeFile(t *testing.T) {
	e := newWSTestEnv(t)
	dir := filepath.Join(t.TempDir(), "repo")
	big := strings.Repeat("a", 40*1024) + "MARKER_AKHIR"
	e.writeFile(dir, "src/theme.css", big)
	detail, err := e.projSvc.Create(e.ctx, projectInputConnect("Besar", dir))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := e.projSvc.ScanFolder(e.ctx, detail.Project.ID); err != nil {
		t.Fatalf("ScanFolder: %v", err)
	}
	digest, stats, err := e.svc.buildDigest(e.ctx, detail.Project.ID, StepDesign)
	if err != nil {
		t.Fatalf("buildDigest: %v", err)
	}
	if !strings.Contains(digest, "src/theme.css") {
		t.Fatalf("digest tidak memuat theme.css:\n%s", digest[:200])
	}
	if strings.Contains(digest, "MARKER_AKHIR") {
		t.Fatal("file besar tidak dipotong")
	}
	if !strings.Contains(digest, "…[dipotong]") {
		t.Fatal("penanda potong tidak ada")
	}
	if stats.Truncated != 1 {
		t.Fatalf("stats.Truncated = %d, want 1", stats.Truncated)
	}
	if len(digest) > maxDigestTotalBytes+4096 {
		t.Fatalf("digest terlalu besar: %d", len(digest))
	}
}

func TestBuildDigestSkipsSymlinkFromIndex(t *testing.T) {
	e := newWSTestEnv(t)
	root := t.TempDir()
	dir := filepath.Join(root, "repo")
	e.writeFile(dir, "src/main.ts", `console.log("ok")`)
	outside := filepath.Join(root, "rahasia.ts")
	if err := os.WriteFile(outside, []byte("ISI_RAHASIA"), 0o644); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "leak.ts")); err != nil {
		t.Skipf("symlink tidak didukung: %v", err)
	}
	detail, err := e.projSvc.Create(e.ctx, projectInputConnect("Symlink", dir))
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := e.projSvc.ScanFolder(e.ctx, detail.Project.ID); err != nil {
		t.Fatalf("ScanFolder: %v", err)
	}
	// Entri index basi yang menunjuk symlink.
	if _, err := e.d.ExecContext(e.ctx, `INSERT INTO file_index(id, project_id, rel_path, sha256, size_bytes, language, indexed_at)
		VALUES ('fake-link', ?, 'leak.ts', 'h', 10, 'TypeScript', ?)`, detail.Project.ID, "2026-12-26T00:00:00Z"); err != nil {
		t.Fatalf("insert fake link: %v", err)
	}
	digest, _, err := e.svc.buildDigest(e.ctx, detail.Project.ID, StepIdea)
	if err != nil {
		t.Fatalf("buildDigest: %v", err)
	}
	if strings.Contains(digest, "ISI_RAHASIA") || strings.Contains(digest, "leak.ts") {
		t.Fatalf("symlink ikut masuk digest:\n%s", digest)
	}
}
