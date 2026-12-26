package convert

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"myflow/internal/ai/features"
	"myflow/internal/apperr"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/db/dbtest"
	"myflow/internal/gitx"
	"myflow/internal/projects"
)

type fakeAIStatus struct {
	configured bool
}

func (f *fakeAIStatus) Status(_ context.Context, projectID string) (features.Status, error) {
	return features.Status{ProjectID: projectID, Configured: f.configured}, nil
}

type wsTestEnv struct {
	t       *testing.T
	d       *db.DB
	svc     *Service
	projSvc *projects.Service
	ctx     context.Context
	ai      *fakeAIStatus
}

func newWSTestEnv(t *testing.T) *wsTestEnv {
	t.Helper()
	d := dbtest.OpenTemp(t)
	paths := config.FromRoot(filepath.Join(t.TempDir(), "MyFlowData"))
	if err := paths.EnsureDirs(); err != nil {
		t.Fatalf("EnsureDirs: %v", err)
	}
	ctx := context.Background()
	projSvc := projects.New(d, paths, nil)
	if err := projSvc.EnsureTemplates(ctx); err != nil {
		t.Fatalf("EnsureTemplates: %v", err)
	}
	gitSvc := gitx.New(d, nil, projSvc)
	ai := &fakeAIStatus{}
	svc := New(Deps{DB: d, Projects: projSvc, Git: gitSvc, AIStatus: ai})
	return &wsTestEnv{t: t, d: d, svc: svc, projSvc: projSvc, ctx: ctx, ai: ai}
}

func waitFor(t *testing.T, desc string, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timeout menunggu: %s", desc)
}

func (e *wsTestEnv) waitStatus(projectID, status string) Conversion {
	e.t.Helper()
	var conv Conversion
	waitFor(e.t, "status konversi "+status, func() bool {
		c, err := e.svc.Get(e.ctx, projectID)
		if err != nil {
			return false
		}
		conv = c
		return c.Status == status
	})
	return conv
}

func (e *wsTestEnv) writeFile(dir, rel, content string) {
	e.t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		e.t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		e.t.Fatalf("write %s: %v", rel, err)
	}
}

func requireAppCode(t *testing.T, err error, want string) *apperr.Error {
	t.Helper()
	if err == nil {
		t.Fatalf("error nil, want %s", want)
	}
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("error bukan *apperr.Error: %T %v", err, err)
	}
	if ae.Code != want {
		t.Fatalf("code = %q, want %q (message: %s)", ae.Code, want, ae.Message)
	}
	return ae
}

func TestStartExistingFolder(t *testing.T) {
	e := newWSTestEnv(t)
	src := filepath.Join(t.TempDir(), "lama")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	e.writeFile(src, "a.txt", "halo")

	res, err := e.svc.Start(e.ctx, StartInput{SourceKind: SourceExisting, Name: "Proyek Lama", SourcePath: src})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if res.Project.Name != "Proyek Lama" || len(res.Conversion.Steps) != len(stepOrder) {
		t.Fatalf("res = %+v", res)
	}
	conv := e.waitStatus(res.Project.ID, StatusReady)
	if conv.Steps[0].Status != StepDone || conv.Steps[1].Status != StepDone {
		t.Fatalf("workspace/stack tidak done: %+v", conv.Steps[:2])
	}
	for _, st := range conv.Steps[2:] {
		if st.Status != StepSkipped || st.ErrorCode != apperr.CodeAIConfig {
			t.Errorf("step %s = %+v, want skipped MF-AI-CONFIG", st.Step, st)
		}
	}
	folder, err := e.projSvc.GetFolder(e.ctx, res.Project.ID)
	if err != nil || folder == nil || folder.Kind != "connected" {
		t.Fatalf("folder = %+v, err=%v", folder, err)
	}
	if _, err := os.Stat(filepath.Join(src, ".myflow")); !os.IsNotExist(err) {
		t.Fatalf("folder existing tidak boleh diberi .myflow: %v", err)
	}
	ptrs, err := e.svc.PointersList(e.ctx, res.Project.ID, "")
	if err != nil || ptrs == nil || len(ptrs) != 0 {
		t.Fatalf("PointersList = %#v, err=%v", ptrs, err)
	}
	if _, err := e.svc.Get(e.ctx, "proyek-tidak-ada"); err == nil {
		t.Fatal("Get proyek tanpa konversi harus error")
	} else {
		requireAppCode(t, err, apperr.CodeDBNotFound)
	}
}

func TestStartCopyFolder(t *testing.T) {
	e := newWSTestEnv(t)
	src := filepath.Join(t.TempDir(), "sumber")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	e.writeFile(src, "a.txt", "halo salin")
	e.writeFile(src, "node_modules/x.js", "module.exports=1")
	e.writeFile(src, ".git/HEAD", "ref: refs/heads/main\n")
	dst := filepath.Join(t.TempDir(), "salinan")

	res, err := e.svc.Start(e.ctx, StartInput{SourceKind: SourceCopy, Name: "Salinan", SourcePath: src, TargetPath: dst})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	e.waitStatus(res.Project.ID, StatusReady)

	if _, err := os.Stat(filepath.Join(dst, "a.txt")); err != nil {
		t.Fatalf("a.txt tidak tersalin: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, ".git", "HEAD")); err != nil {
		t.Fatalf(".git tidak tersalin: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "node_modules")); !os.IsNotExist(err) {
		t.Fatalf("node_modules harus dilewati: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, ".myflow", "project.json")); err != nil {
		t.Fatalf("marker .myflow tidak ada: %v", err)
	}
	folder, err := e.projSvc.GetFolder(e.ctx, res.Project.ID)
	if err != nil || folder == nil || folder.Kind != "created" {
		t.Fatalf("folder = %+v, err=%v", folder, err)
	}
	var n int
	if err := e.d.QueryRowContext(e.ctx, `SELECT COUNT(*) FROM file_index WHERE project_id = ? AND rel_path = 'a.txt'`, res.Project.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("file_index a.txt = %d, err=%v", n, err)
	}
}

func TestStartRejectsOverlapAndBadTarget(t *testing.T) {
	e := newWSTestEnv(t)
	src := filepath.Join(t.TempDir(), "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	overlapTarget := filepath.Join(src, "sub")
	if _, err := e.svc.Start(e.ctx, StartInput{SourceKind: SourceCopy, Name: "X", SourcePath: src, TargetPath: overlapTarget}); err == nil {
		t.Fatal("target di dalam sumber harus ditolak")
	} else {
		requireAppCode(t, err, apperr.CodeValInvalid)
	}

	existingTarget := filepath.Join(t.TempDir(), "ada")
	if err := os.Mkdir(existingTarget, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if _, err := e.svc.Start(e.ctx, StartInput{SourceKind: SourceCopy, Name: "Y", SourcePath: src, TargetPath: existingTarget}); err == nil {
		t.Fatal("target sudah ada harus ditolak")
	} else {
		requireAppCode(t, err, apperr.CodeFSInvalidPath)
	}

	if _, err := e.svc.Start(e.ctx, StartInput{SourceKind: SourceClone, Name: "Z", GitURL: "ext::sh -c whoami", TargetPath: filepath.Join(t.TempDir(), "c")}); err == nil {
		t.Fatal("URL ext:: harus ditolak")
	} else {
		requireAppCode(t, err, apperr.CodeValInvalid)
	}
	if _, err := e.svc.Start(e.ctx, StartInput{SourceKind: SourceExisting, Name: "", SourcePath: src}); err == nil {
		t.Fatal("nama kosong harus ditolak")
	} else {
		requireAppCode(t, err, apperr.CodeValInvalid)
	}
	var projects int
	if err := e.d.QueryRowContext(e.ctx, `SELECT COUNT(*) FROM projects`).Scan(&projects); err != nil || projects != 0 {
		t.Fatalf("proyek dibuat untuk input invalid: %d, err=%v", projects, err)
	}
}

func TestCopyWorkspaceSkipsAndCancel(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	write := func(rel, content string) {
		full := filepath.Join(src, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	write("a.txt", "halo")
	write("dist/bundle.js", "x")
	write("nested/node_modules/y.js", "y")
	write("nested/keep.txt", "k")
	outside := filepath.Join(root, "rahasia.txt")
	if err := os.WriteFile(outside, []byte("rahasia"), 0o644); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	symlinkOK := os.Symlink(outside, filepath.Join(src, "link.txt")) == nil

	dst := filepath.Join(root, "dst")
	sum, err := copyWorkspace(context.Background(), src, dst)
	if err != nil {
		t.Fatalf("copyWorkspace: %v", err)
	}
	if sum.Files != 2 {
		t.Fatalf("Files = %d, want 2 (a.txt, nested/keep.txt)", sum.Files)
	}
	if _, err := os.Stat(filepath.Join(dst, "dist")); !os.IsNotExist(err) {
		t.Fatalf("dist harus dilewati: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "nested", "node_modules")); !os.IsNotExist(err) {
		t.Fatalf("node_modules nested harus dilewati: %v", err)
	}
	if symlinkOK {
		if sum.SkippedSymlinks != 1 {
			t.Fatalf("SkippedSymlinks = %d, want 1", sum.SkippedSymlinks)
		}
		if _, err := os.Lstat(filepath.Join(dst, "link.txt")); !os.IsNotExist(err) {
			t.Fatalf("symlink harus dilewati: %v", err)
		}
	}

	// Context sudah dibatalkan → gagal dan target tidak tertinggal.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	dst2 := filepath.Join(root, "dst2")
	if _, err := copyWorkspace(ctx, src, dst2); err == nil {
		t.Fatal("copyWorkspace dengan ctx batal harus error")
	}
	if _, err := os.Stat(dst2); !os.IsNotExist(err) {
		t.Fatalf("target gagal harus dibersihkan: %v", err)
	}
}

func TestRetryWorkspaceAfterCopyFailure(t *testing.T) {
	e := newWSTestEnv(t)
	src := filepath.Join(t.TempDir(), "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	e.writeFile(src, "a.txt", "isi")
	detail, err := e.projSvc.Create(e.ctx, projects.ProjectInput{Name: "Retry", TemplateKey: "blank", FolderMode: "none"})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	conv, err := e.svc.newConversion(e.ctx, detail.Project.ID, StartInput{
		SourceKind: SourceCopy, Name: "Retry", SourcePath: src, TargetPath: "",
	}, src)
	if err != nil {
		t.Fatalf("newConversion: %v", err)
	}
	if err := e.svc.setStep(e.ctx, conv.ID, StepWorkspace, StepFailed, nil, apperr.CodeFSIO, "gagal"); err != nil {
		t.Fatalf("setStep: %v", err)
	}
	if err := e.svc.setConversionStatus(e.ctx, conv.ID, StatusFailed); err != nil {
		t.Fatalf("setConversionStatus: %v", err)
	}

	// target_path kosong → validasi gagal.
	if _, err := e.svc.RetryStep(e.ctx, detail.Project.ID, StepWorkspace); err == nil {
		t.Fatal("retry dengan target kosong harus gagal")
	} else {
		requireAppCode(t, err, apperr.CodeFSInvalidPath)
	}

	target := filepath.Join(t.TempDir(), "tujuan")
	if _, err := e.d.ExecContext(e.ctx,
		`UPDATE project_conversions SET target_path = ? WHERE id = ?`, target, conv.ID); err != nil {
		t.Fatalf("update target: %v", err)
	}
	if _, err := e.svc.RetryStep(e.ctx, detail.Project.ID, StepWorkspace); err != nil {
		t.Fatalf("RetryStep: %v", err)
	}
	e.waitStatus(detail.Project.ID, StatusReady)
	if _, err := os.Stat(filepath.Join(target, "a.txt")); err != nil {
		t.Fatalf("hasil retry tidak tersalin: %v", err)
	}
}

func TestStackDetect(t *testing.T) {
	e := newWSTestEnv(t)
	dir := filepath.Join(t.TempDir(), "repo")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	e.writeFile(dir, "go.mod", "module contoh\n\ngo 1.27\n\nrequire github.com/gin-gonic/gin v1.9.0\n")
	e.writeFile(dir, "main.go", "package main\nfunc main(){}\n")
	e.writeFile(dir, "web/package.json", `{"dependencies":{"vue":"^3.5.0"},"devDependencies":{"vite":"^8.0.0","typescript":"^6.0.0"}}`)
	detail, err := e.projSvc.Create(e.ctx, projects.ProjectInput{Name: "Stack", TemplateKey: "blank", FolderMode: "connect", FolderPath: dir})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := e.projSvc.ScanFolder(e.ctx, detail.Project.ID); err != nil {
		t.Fatalf("ScanFolder: %v", err)
	}
	summary, err := e.svc.detectStack(e.ctx, detail.Project.ID)
	if err != nil {
		t.Fatalf("detectStack: %v", err)
	}
	frameworks, _ := summary["frameworks"].([]string)
	joined := strings.Join(frameworks, ",")
	if !strings.Contains(joined, "Gin") || !strings.Contains(joined, "Vue") {
		t.Fatalf("frameworks = %v", frameworks)
	}
	entries, _ := summary["entryFiles"].([]string)
	if len(entries) == 0 || entries[0] != "main.go" {
		t.Fatalf("entryFiles = %v", entries)
	}
	if n, _ := summary["fileCount"].(int); n == 0 {
		t.Fatalf("fileCount = %v", summary["fileCount"])
	}
}

func TestStartCopiesDefaultModelFromOtherProject(t *testing.T) {
	e := newWSTestEnv(t)
	other, err := e.projSvc.Create(e.ctx, projects.ProjectInput{Name: "Lain", TemplateKey: "blank", FolderMode: "none"})
	if err != nil {
		t.Fatalf("Create other: %v", err)
	}
	if err := e.projSvc.SetSetting(e.ctx, other.Project.ID, "ai.default_model_id", "model-123"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	src := filepath.Join(t.TempDir(), "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	res, err := e.svc.Start(e.ctx, StartInput{SourceKind: SourceExisting, Name: "Baru", SourcePath: src})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	got, err := e.projSvc.GetSetting(e.ctx, res.Project.ID, "ai.default_model_id")
	if err != nil || got != "model-123" {
		t.Fatalf("default model = %q, err=%v; want model-123", got, err)
	}
	e.waitStatus(res.Project.ID, StatusReady)
}

func TestCancelDuringWorkspaceCopy(t *testing.T) {
	e := newWSTestEnv(t)
	src := filepath.Join(t.TempDir(), "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	e.writeFile(src, "a.txt", "isi")
	dst := filepath.Join(t.TempDir(), "dst")

	started := make(chan struct{})
	orig := copyWorkspaceFn
	copyWorkspaceFn = func(ctx context.Context, _, _ string) (copySummary, error) {
		close(started)
		<-ctx.Done()
		return copySummary{}, apperr.New(apperr.CodeFSIO, "Penyalinan folder dibatalkan.")
	}
	t.Cleanup(func() { copyWorkspaceFn = orig })

	res, err := e.svc.Start(e.ctx, StartInput{SourceKind: SourceCopy, Name: "Batal", SourcePath: src, TargetPath: dst})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	<-started
	conv, err := e.svc.Cancel(e.ctx, res.Project.ID)
	if err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if conv.Status != StatusCancelled {
		t.Fatalf("status setelah cancel = %q, want cancelled", conv.Status)
	}
	ws := stepByStep(conv.Steps, StepWorkspace)
	if ws.Status != StepCancelled {
		t.Fatalf("workspace step = %+v, want cancelled", ws)
	}
	if n := e.countAudit("convert.cancel"); n != 1 {
		t.Fatalf("audit convert.cancel = %d, want 1", n)
	}
}

func (e *wsTestEnv) countAudit(action string) int {
	e.t.Helper()
	var n int
	if err := e.d.QueryRowContext(e.ctx, `SELECT COUNT(*) FROM audit_logs WHERE action = ?`, action).Scan(&n); err != nil {
		e.t.Fatalf("count audit: %v", err)
	}
	return n
}
