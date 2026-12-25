package native

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"myflow/internal/apperr"
	"myflow/internal/db"
)

var allowedTerminalBins = map[string]bool{
	"git": true, "go": true, "npm": true, "npx": true, "node": true, "wails": true,
}

const (
	maxCommandLen      = 4000
	maxOutputCapture   = 64 * 1024
	maxTerminalTimeout = 600 * time.Second
)

func errTool(message string) *apperr.Error {
	return apperr.New(apperr.CodeAgentTool, message)
}

// parseCommandLine memecah perintah menjadi argv TANPA shell: whitespace
// memisahkan token, kutip tunggal/ganda mengelompokkan, tidak ada ekspansi
// variabel/substitusi/redirect. Karakter operator shell ditolak tegas.
func parseCommandLine(command string) (bin string, args []string, tokens []string, err error) {
	cmd := strings.TrimSpace(command)
	if cmd == "" {
		return "", nil, nil, errTool("Perintah terminal wajib diisi.")
	}
	if len(cmd) > maxCommandLen {
		return "", nil, nil, errTool("Perintah terminal terlalu panjang (maks 4000 karakter).")
	}
	for _, r := range cmd {
		if r < 0x20 || r == 0x7f {
			return "", nil, nil, errTool("Perintah terminal tidak boleh memuat baris baru atau karakter kontrol.")
		}
	}
	if strings.ContainsAny(cmd, ";&|<>`$") {
		return "", nil, nil, errTool("Perintah terminal memuat operator/substitusi shell yang tidak diizinkan (&&, ;, |, >, <, $, backtick).")
	}
	var cur strings.Builder
	inSingle, inDouble := false, false
	hasToken := false
	flush := func() {
		if hasToken || cur.Len() > 0 {
			tokens = append(tokens, cur.String())
			cur.Reset()
			hasToken = false
		}
	}
	for _, r := range cmd {
		switch {
		case inSingle:
			if r == '\'' {
				inSingle = false
			} else {
				cur.WriteRune(r)
				hasToken = true
			}
		case inDouble:
			if r == '"' {
				inDouble = false
			} else {
				cur.WriteRune(r)
				hasToken = true
			}
		default:
			switch r {
			case ' ', '\t':
				flush()
			case '\'':
				inSingle = true
				hasToken = true
			case '"':
				inDouble = true
				hasToken = true
			default:
				cur.WriteRune(r)
				hasToken = true
			}
		}
	}
	if inSingle || inDouble {
		return "", nil, nil, errTool("Tanda kutip perintah terminal tidak berpasangan.")
	}
	flush()
	if len(tokens) == 0 || strings.TrimSpace(tokens[0]) == "" {
		return "", nil, nil, errTool("Perintah terminal wajib diisi.")
	}
	rawBin := tokens[0]
	if strings.ContainsAny(rawBin, `/\:`) {
		return "", nil, nil, errTool("Program terminal harus berupa nama perintah tanpa path: " + rawBin)
	}
	base := strings.ToLower(rawBin)
	base = strings.TrimSuffix(base, ".exe")
	if !allowedTerminalBins[base] {
		return "", nil, nil, errTool("Program terminal tidak diizinkan untuk agent: " + rawBin + " (hanya git, go, npm, npx, node, wails).")
	}
	return base, tokens[1:], tokens, nil
}

// minimalEnv mengembalikan environment minimal untuk proses anak (tanpa
// variabel rahasia seperti API key/token dari proses induk).
func minimalEnv() []string {
	keep := []string{
		"PATH", "PATHEXT", "SYSTEMROOT", "SYSTEMDRIVE", "WINDIR", "COMSPEC",
		"TEMP", "TMP", "TMPDIR", "HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA",
		"GOROOT", "GOPATH", "GOMODCACHE", "GOFLAGS", "GOCACHE", "NODE_PATH",
		"PROGRAMFILES", "PROGRAMFILES(X86)", "PROGRAMDATA", "USERNAME", "USERDOMAIN",
		"LANG", "LC_ALL",
	}
	env := make([]string, 0, 24)
	for _, k := range keep {
		if v, ok := os.LookupEnv(k); ok && v != "" {
			env = append(env, k+"="+v)
		}
	}
	env = append(env,
		"GIT_TERMINAL_PROMPT=0",
		"GIT_EDITOR=true",
		"GIT_PAGER=cat",
		"GIT_OPTIONAL_LOCKS=0",
		"TERM=dumb",
		"NO_COLOR=1",
	)
	return env
}

type cmdResult struct {
	ExitCode   int
	Stdout     string
	Stderr     string
	DurationMs int64
	TimedOut   bool
}

// runCommand menjalankan proses tanpa shell dengan output dibatasi dan
// di-stream sebagai event task.log. Process tree dihentikan saat ctx selesai
// atau timeout.
func (r *runner) runCommand(ctx context.Context, bin string, args []string, timeout time.Duration, toolTag string) (cmdResult, error) {
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	if timeout > maxTerminalTimeout {
		timeout = maxTerminalTimeout
	}
	cmd := exec.Command(bin, args...)
	cmd.Dir = r.req.WorkspacePath
	cmd.Env = minimalEnv()
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return cmdResult{}, errTool("Gagal menyiapkan stdout perintah: " + err.Error())
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return cmdResult{}, errTool("Gagal menyiapkan stderr perintah: " + err.Error())
	}
	started := time.Now()
	tree, err := startProcessTree(cmd)
	if err != nil {
		return cmdResult{}, errTool("Perintah tidak dapat dijalankan: " + err.Error())
	}
	defer tree.close()

	cmdCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	timedOutFlag := make(chan bool, 1)
	stopWatch := make(chan struct{})
	go func() {
		select {
		case <-cmdCtx.Done():
			timedOutFlag <- ctx.Err() == nil
			tree.kill()
		case <-stopWatch:
			timedOutFlag <- false
		}
	}()

	var outBuf, errBuf strings.Builder
	var bufMu sync.Mutex
	stream := func(streamName string, rd io.Reader) {
		reader := bufio.NewReaderSize(rd, 4096)
		chunk := make([]byte, 2048)
		for {
			n, rerr := reader.Read(chunk)
			if n > 0 {
				text := string(chunk[:n])
				bufMu.Lock()
				if streamName == "stdout" {
					if outBuf.Len() < maxOutputCapture {
						remain := maxOutputCapture - outBuf.Len()
						if len(text) > remain {
							outBuf.WriteString(text[:remain])
						} else {
							outBuf.WriteString(text)
						}
					}
				} else {
					if errBuf.Len() < maxOutputCapture {
						remain := maxOutputCapture - errBuf.Len()
						if len(text) > remain {
							errBuf.WriteString(text[:remain])
						} else {
							errBuf.WriteString(text)
						}
					}
				}
				bufMu.Unlock()
				_ = r.emitStreamLog(toolTag, streamName, text)
			}
			if rerr != nil {
				return
			}
		}
	}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); stream("stdout", stdoutPipe) }()
	go func() { defer wg.Done(); stream("stderr", stderrPipe) }()
	wg.Wait()
	waitErr := cmd.Wait()
	close(stopWatch)
	timedOut := <-timedOutFlag
	duration := time.Since(started)
	res := cmdResult{DurationMs: duration.Milliseconds(), TimedOut: timedOut}
	bufMu.Lock()
	res.Stdout = outBuf.String()
	res.Stderr = errBuf.String()
	bufMu.Unlock()
	if waitErr == nil {
		res.ExitCode = 0
	} else {
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			res.ExitCode = exitErr.ExitCode()
		} else {
			res.ExitCode = -1
		}
	}
	if ctx.Err() != nil {
		return res, apperr.New(apperr.CodeAITaskCancelled, "Task AI dibatalkan.")
	}
	if timedOut {
		return res, errTool("Perintah melewati batas waktu " + timeout.String() + ".")
	}
	return res, nil
}

func (r *runner) emitStreamLog(toolTag, streamName, text string) error {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	return r.emit(agentEvent("task.log", map[string]any{
		"stream": streamName, "tool": toolTag, "message": truncateRunes(text, 2000), "chunk": true,
	}))
}

// detectTestCommand mendeteksi perintah test proyek di workspace.
// Urutan: go.mod → go test ./...; package.json scripts.test → npm test;
// vitest terdeteksi → npx vitest run.
func detectTestCommand(workspace string) (command, kind string, err error) {
	if info, statErr := os.Stat(filepath.Join(workspace, "go.mod")); statErr == nil && !info.IsDir() {
		return "go test ./...", "unit", nil
	}
	pkgPath := filepath.Join(workspace, "package.json")
	if raw, rerr := os.ReadFile(pkgPath); rerr == nil {
		var pkg struct {
			Scripts      map[string]string `json:"scripts"`
			Dependencies map[string]string `json:"dependencies"`
			DevDeps      map[string]string `json:"devDependencies"`
		}
		if json.Unmarshal(raw, &pkg) == nil {
			if strings.TrimSpace(pkg.Scripts["test"]) != "" {
				return "npm test", "unit", nil
			}
			if _, ok := pkg.DevDeps["vitest"]; ok {
				return "npx vitest run", "unit", nil
			}
			if _, ok := pkg.Dependencies["vitest"]; ok {
				return "npx vitest run", "unit", nil
			}
		}
		for _, name := range []string{"vitest.config.ts", "vitest.config.js", "vitest.config.mjs", "vite.config.ts", "vite.config.js"} {
			if _, serr := os.Stat(filepath.Join(workspace, name)); serr == nil {
				return "npx vitest run", "unit", nil
			}
		}
	}
	return "", "", errTool("Perintah test proyek tidak terdeteksi (butuh go.mod atau package.json dengan scripts.test/vitest).")
}

// recordTestRun menyimpan hasil test ke test_runs/test_results dan
// mengembalikan ringkasan hasil untuk event test.result.
func (r *runner) recordTestRun(ctx context.Context, command, kind string, res cmdResult, passed bool, errText string) (map[string]any, error) {
	status := "passed"
	if errText != "" && res.ExitCode == 0 {
		status = "error"
	} else if !passed {
		status = "failed"
	}
	now := db.NowUTC()
	durationMs := res.DurationMs
	runID := db.NewID()
	message := strings.TrimSpace(res.Stderr)
	if message == "" {
		message = strings.TrimSpace(res.Stdout)
	}
	if message == "" && errText != "" {
		message = errText
	}
	message = tailRunes(message, 1500)
	summary := map[string]any{
		"command": command, "exitCode": res.ExitCode, "passed": passed,
		"timedOut": res.TimedOut, "durationMs": durationMs,
	}
	summaryJSON, _ := json.Marshal(summary)
	detailsJSON, _ := json.Marshal(map[string]any{"tool": "test.run", "command": command, "exitCode": res.ExitCode})
	if r.engine.db != nil {
		startedAt := now
		if res.DurationMs > 0 {
			startedAt = time.Now().Add(-time.Duration(res.DurationMs) * time.Millisecond).UTC().Format(time.RFC3339)
		}
		if _, derr := r.engine.db.ExecContext(ctx, `
			INSERT INTO test_runs(id, project_id, task_id, kind, target, status, started_at, finished_at, duration_ms, summary_json)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			runID, r.req.ProjectID, r.req.TaskID, kind, truncateRunes(command, 300), status,
			startedAt, now, durationMs, string(summaryJSON)); derr != nil {
			r.logWarn("gagal menyimpan test_runs", "error", derr.Error())
		} else if _, derr := r.engine.db.ExecContext(ctx, `
			INSERT INTO test_results(id, project_id, run_id, name, status, message, duration_ms, details_json)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			db.NewID(), r.req.ProjectID, runID, truncateRunes(command, 200), status,
			message, durationMs, string(detailsJSON)); derr != nil {
			r.logWarn("gagal menyimpan test_results", "error", derr.Error())
		}
	}
	result := map[string]any{
		"name": command, "status": status, "message": message, "durationMs": durationMs,
		"runId": runID, "exitCode": res.ExitCode, "command": command,
	}
	if errText != "" {
		result["error"] = errText
	}
	return result, nil
}

func tailRunes(s string, max int) string {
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
	return "…" + string(r[len(r)-(max-1):])
}
