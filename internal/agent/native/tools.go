package native

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"myflow/internal/agent"
	"myflow/internal/ai/permissions"
	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/audit"
)

func agentEvent(eventType string, payload map[string]any) agent.Event {
	return agent.Event{Type: eventType, Payload: payload}
}

func (r *runner) logWarn(msg string, args ...any) {
	if r.engine != nil && r.engine.logger != nil {
		r.engine.logger.Warn(msg, args...)
	}
}

func (r *runner) addChanged(rel string) {
	if r.changedSet == nil {
		r.changedSet = map[string]bool{}
	}
	if !r.changedSet[rel] {
		r.changedSet[rel] = true
		r.changed = append(r.changed, rel)
		sort.Strings(r.changed)
	}
}

func argStringRaw(args map[string]any, key string) (string, bool) {
	if args == nil {
		return "", false
	}
	v, ok := args[key]
	if !ok || v == nil {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func argString(args map[string]any, key string) string {
	s, _ := argStringRaw(args, key)
	return strings.TrimSpace(s)
}

func argInt(args map[string]any, key string) (int, bool) {
	if args == nil {
		return 0, false
	}
	v, ok := args[key]
	if !ok || v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case int64:
		return int(n), true
	}
	return 0, false
}

func argStringSlice(args map[string]any, key string) []string {
	if args == nil {
		return nil
	}
	list, ok := args[key].([]any)
	if !ok {
		if list2, ok2 := args[key].([]string); ok2 {
			return append([]string{}, list2...)
		}
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func truncateText(s string, max int) string {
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

func tailText(s string, max int) string {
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

func decisionError(dec permissions.Decision) error {
	if dec.Error != nil {
		return dec.Error
	}
	reason := strings.TrimSpace(dec.Reason)
	if reason == "" {
		reason = "Aksi ditolak oleh pengguna."
	}
	return apperr.New(apperr.CodePermDenied, reason)
}

func (r *runner) requireWritableWorkspace() error {
	if r.req.WorkspaceIsNetwork {
		return errTool("Folder workspace berada di network drive (hanya baca); operasi tulis/eksekusi ditolak.")
	}
	return nil
}

// authorizeAction adalah satu-satunya pintu izin untuk semua tool agent:
// Permission Engine (default deny), batas level task, dan approval pengguna
// untuk aksi L4 / di luar allowlist. Saat menunggu approval, status task
// diubah ke waiting_approval dan event approval.request dikirim.
func (r *runner) authorizeAction(ctx context.Context, action permissions.Action) (level string, approved bool, err error) {
	perms := r.engine.perms
	if perms == nil {
		return "", false, apperr.New(apperr.CodePermDenied, "Permission Engine belum diinisialisasi.")
	}
	action.ProjectID = r.req.ProjectID
	action.TaskID = r.req.TaskID
	cls, err := perms.Classify(ctx, action)
	if err != nil {
		return "", false, err
	}
	levelStr := cls.Level.String()
	if !cls.Known {
		return levelStr, false, apperr.Newf(apperr.CodePermDenied, "Aksi tidak diizinkan: %s (default deny).", action.Type).
			WithDetail("action_type", action.Type)
	}
	// Batas izin task: aksi non-protected tidak boleh melebihi level task.
	// Aksi L4 selalu menuju approval pengguna (persetujuan eksplisit).
	if cls.Level != permissions.L4_PROTECTED && int(cls.Level) > r.req.PermissionLevel {
		return levelStr, false, apperr.Newf(apperr.CodePermDenied,
			"Aksi %s (level %s) melebihi izin task L%d.", action.Type, levelStr, r.req.PermissionLevel).
			WithDetail("action_type", action.Type)
	}
	policy, err := perms.GetPolicy(ctx, action.ProjectID)
	if err != nil {
		return levelStr, false, err
	}
	needsApproval := false
	switch cls.Level {
	case permissions.L4_PROTECTED:
		needsApproval = true
	case permissions.L3_EXECUTE:
		needsApproval = !(cls.Allowlisted && policy.MaxAutoLevel >= permissions.L3_EXECUTE)
	default:
		needsApproval = policy.MaxAutoLevel < cls.Level
	}
	if !needsApproval {
		dec := perms.Authorize(ctx, action)
		if !dec.Allowed {
			return levelStr, false, decisionError(dec)
		}
		return levelStr, false, nil
	}

	if err := r.emit(agentEvent("task.status", map[string]any{"status": tasks.StatusWaitingApproval})); err != nil {
		return levelStr, true, err
	}
	decCh := make(chan permissions.Decision, 1)
	go func() { decCh <- perms.Authorize(ctx, action) }()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	emittedApproval := ""
	var dec permissions.Decision
	decided := false
	for !decided {
		select {
		case dec = <-decCh:
			decided = true
		case <-ticker.C:
			if emittedApproval == "" {
				if list, lerr := perms.PendingApprovals(ctx, action.ProjectID); lerr == nil {
					for _, ap := range list {
						if ap.TaskID == action.TaskID && ap.ActionType == action.Type && ap.Target == action.Target {
							emittedApproval = ap.ID
							_ = r.emit(agentEvent("approval.request", map[string]any{
								"approvalId": ap.ID, "actionType": ap.ActionType, "target": ap.Target,
								"level": ap.Level, "risk": ap.Risk, "expiresAt": ap.ExpiresAt,
								"tool": action.Type,
							}))
							break
						}
					}
				}
			}
		case <-ctx.Done():
			select {
			case dec = <-decCh:
				decided = true
			case <-time.After(2 * time.Second):
				return levelStr, true, apperr.New(apperr.CodeAITaskCancelled, "Task AI dibatalkan.")
			}
		}
	}
	if !dec.Allowed {
		return levelStr, true, decisionError(dec)
	}
	if dec.ApprovalID != "" {
		action.ApprovalID = dec.ApprovalID
		ok, cerr := perms.CheckApproved(ctx, action)
		if cerr != nil {
			return levelStr, true, cerr
		}
		if !ok {
			return levelStr, true, apperr.New(apperr.CodePermApprovalInvalid, "Approval tidak valid atau sudah dipakai.")
		}
	}
	if err := r.emit(agentEvent("task.status", map[string]any{"status": tasks.StatusRunning})); err != nil {
		return levelStr, true, err
	}
	return levelStr, true, nil
}

func (r *runner) auditTool(ctx context.Context, out map[string]any, errorCode string) {
	if r.engine == nil || r.engine.db == nil {
		return
	}
	details := map[string]any{
		"task_id": r.req.TaskID,
		"tool":    out["tool"],
		"target":  truncateText(fmt.Sprint(out["target"]), 300),
		"level":   out["level"],
		"status":  out["status"],
	}
	if v, ok := out["approved"].(bool); ok {
		details["approved"] = v
	}
	if cmd, ok := out["command"].(string); ok && cmd != "" {
		details["command"] = truncateText(cmd, 300)
	}
	if errorCode != "" {
		details["error_code"] = errorCode
	}
	actx := ctx
	var cancel context.CancelFunc
	if ctx.Err() != nil {
		actx, cancel = context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
	}
	if err := audit.Log(actx, r.engine.db, audit.Entry{
		ProjectID: r.req.ProjectID, Action: "agent.tool", EntityType: "ai_task", EntityID: r.req.TaskID,
		Details: details,
	}); err != nil {
		r.logWarn("gagal mencatat audit tool agent", "task_id", r.req.TaskID, "tool", out["tool"], "error", err.Error())
	}
}

// executeStep menjalankan satu langkah rencana, memancarkan event
// tool.activity, dan mencatat audit agent.tool baik berhasil maupun gagal.
func (r *runner) executeStep(ctx context.Context, stepNo int, step planStep) error {
	tool := strings.ToLower(strings.TrimSpace(step.Tool))
	out := map[string]any{"stepId": step.ID, "step": stepNo, "title": step.Title, "tool": tool}
	var err error
	switch tool {
	case "fs.read":
		err = r.toolRead(ctx, step, out)
	case "fs.list":
		err = r.toolList(ctx, step, out)
	case "fs.search":
		err = r.toolSearch(ctx, step, out)
	case "fs.write":
		err = r.toolWrite(ctx, step, out)
	case "fs.delete":
		err = r.toolDelete(ctx, step, out)
	case "terminal.exec":
		err = r.toolTerminal(ctx, step, out)
	case "test.run":
		err = r.toolTestRun(ctx, step, out)
	case "git.status":
		err = r.toolGitStatus(ctx, step, out)
	case "git.diff":
		err = r.toolGitDiff(ctx, step, out)
	case "git.commit":
		err = r.toolGitCommit(ctx, step, out)
	default:
		err = errTool("Tool agent tidak dikenal: " + step.Tool)
	}
	if err != nil {
		ae := apperr.From(err)
		out["status"] = "failed"
		if ae.Code == apperr.CodePermDenied || ae.Code == apperr.CodePermApprovalExpired || ae.Code == apperr.CodePermApprovalInvalid {
			out["status"] = "denied"
		}
		out["error"] = ae.Message
		out["errorCode"] = ae.Code
		_ = r.emit(agentEvent("tool.activity", out))
		r.auditTool(ctx, out, ae.Code)
		return err
	}
	out["status"] = "ok"
	if _, ok := out["level"]; !ok {
		out["level"] = ""
	}
	_ = r.emit(agentEvent("tool.activity", out))
	r.auditTool(ctx, out, "")
	return nil
}

func (r *runner) toolRead(ctx context.Context, step planStep, out map[string]any) error {
	relRaw := argString(step.Args, "path")
	out["target"] = relRaw
	abs, rel, err := resolveWorkspacePath(r.req.WorkspacePath, relRaw)
	if err != nil {
		return err
	}
	if rel == "." {
		return errPath("Path file wajib diisi.")
	}
	out["target"] = rel
	info, serr := os.Stat(abs)
	if serr != nil {
		if errors.Is(serr, os.ErrNotExist) {
			return errTool("File tidak ditemukan: " + rel)
		}
		return errTool("File tidak dapat diakses: " + rel)
	}
	if info.IsDir() {
		return errTool("Path adalah direktori, bukan file: " + rel)
	}
	if info.Size() > maxReadFileBytes {
		return errTool("Ukuran file melebihi batas 512 KB: " + rel)
	}
	level, approved, err := r.authorizeAction(ctx, permissions.Action{
		Type: "fs.read", Target: rel, Params: map[string]any{"path": rel},
	})
	out["level"] = level
	out["approved"] = approved
	if err != nil {
		return err
	}
	data, rerr := os.ReadFile(abs)
	if rerr != nil {
		return errTool("File tidak dapat dibaca: " + rel)
	}
	lines := splitLines(string(data))
	var sb strings.Builder
	for i, line := range lines {
		fmt.Fprintf(&sb, "%6d\t%s\n", i+1, line)
	}
	out["bytes"] = len(data)
	out["lines"] = len(lines)
	out["output"] = truncateText(sb.String(), 4000)
	return nil
}

var errStopWalk = errors.New("stop walk")

func (r *runner) toolList(ctx context.Context, step planStep, out map[string]any) error {
	relRaw := argString(step.Args, "path")
	if relRaw == "" {
		relRaw = "."
	}
	out["target"] = relRaw
	abs, rel, err := resolveWorkspacePath(r.req.WorkspacePath, relRaw)
	if err != nil {
		return err
	}
	out["target"] = rel
	info, serr := os.Stat(abs)
	if serr != nil || !info.IsDir() {
		return errTool("Direktori tidak ditemukan: " + rel)
	}
	level, approved, err := r.authorizeAction(ctx, permissions.Action{
		Type: "fs.list", Target: rel, Params: map[string]any{"path": rel},
	})
	out["level"] = level
	out["approved"] = approved
	if err != nil {
		return err
	}
	rootAbs, _, rerr := resolveWorkspacePath(r.req.WorkspacePath, ".")
	if rerr != nil {
		rootAbs = r.req.WorkspacePath
	}
	entries := make([]string, 0, 64)
	walkErr := filepath.WalkDir(abs, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return nil
		}
		if path == abs {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if name == ".git" || name == "node_modules" {
				return filepath.SkipDir
			}
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		relPath, rrel := filepath.Rel(rootAbs, path)
		if rrel != nil {
			return nil
		}
		relPath = filepath.ToSlash(relPath)
		if hasGitSegment(relPath) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			relPath += "/"
		}
		entries = append(entries, relPath)
		if len(entries) >= maxListEntries {
			return errStopWalk
		}
		return nil
	})
	if walkErr != nil && !errors.Is(walkErr, errStopWalk) {
		return errTool("Gagal membaca daftar file.")
	}
	out["count"] = len(entries)
	out["truncated"] = len(entries) >= maxListEntries
	out["output"] = truncateText(strings.Join(entries, "\n"), 4000)
	return nil
}

func (r *runner) toolSearch(ctx context.Context, step planStep, out map[string]any) error {
	query := argString(step.Args, "query")
	if query == "" {
		return errTool("Arg query wajib diisi untuk fs.search.")
	}
	relRaw := argString(step.Args, "path")
	if relRaw == "" {
		relRaw = "."
	}
	out["target"] = relRaw
	abs, rel, err := resolveWorkspacePath(r.req.WorkspacePath, relRaw)
	if err != nil {
		return err
	}
	out["target"] = rel
	info, serr := os.Stat(abs)
	if serr != nil || !info.IsDir() {
		return errTool("Direktori tidak ditemukan: " + rel)
	}
	level, approved, err := r.authorizeAction(ctx, permissions.Action{
		Type: "fs.list", Target: rel, Params: map[string]any{"query": query, "path": rel},
	})
	out["level"] = level
	out["approved"] = approved
	if err != nil {
		return err
	}
	rootAbs, _, rerr := resolveWorkspacePath(r.req.WorkspacePath, ".")
	if rerr != nil {
		rootAbs = r.req.WorkspacePath
	}
	lowerQuery := strings.ToLower(query)
	matches := make([]string, 0, 16)
	walkErr := filepath.WalkDir(abs, func(path string, d fs.DirEntry, werr error) error {
		if werr != nil {
			return nil
		}
		if path == abs {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if name == ".git" || name == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		relPath, rrel := filepath.Rel(rootAbs, path)
		if rrel != nil {
			return nil
		}
		relPath = filepath.ToSlash(relPath)
		if hasGitSegment(relPath) {
			return nil
		}
		if len(matches) >= maxSearchMatches {
			return errStopWalk
		}
		finfo, ierr := d.Info()
		if ierr != nil || finfo.Size() > maxSearchFileBytes {
			return nil
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		if strings.IndexByte(string(data), 0) >= 0 {
			return nil
		}
		for i, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
			if strings.Contains(strings.ToLower(line), lowerQuery) {
				matches = append(matches, fmt.Sprintf("%s:%d: %s", relPath, i+1, truncateText(strings.TrimSpace(line), 200)))
				if len(matches) >= maxSearchMatches {
					return errStopWalk
				}
			}
		}
		return nil
	})
	if walkErr != nil && !errors.Is(walkErr, errStopWalk) {
		return errTool("Gagal mencari teks di workspace.")
	}
	out["matches"] = len(matches)
	out["truncated"] = len(matches) >= maxSearchMatches
	out["output"] = truncateText(strings.Join(matches, "\n"), 4000)
	return nil
}

func (r *runner) toolWrite(ctx context.Context, step planStep, out map[string]any) error {
	relRaw := argString(step.Args, "path")
	out["target"] = relRaw
	if err := r.requireWritableWorkspace(); err != nil {
		return err
	}
	content, ok := argStringRaw(step.Args, "content")
	if !ok {
		return errTool("Arg content (string) wajib diisi untuk fs.write.")
	}
	if len(content) > maxWriteFileBytes {
		return errTool("Konten melebihi batas 512 KB.")
	}
	abs, rel, err := resolveForCreate(r.req.WorkspacePath, relRaw)
	if err != nil {
		return err
	}
	out["target"] = rel
	oldContent := ""
	existed := false
	if info, serr := os.Stat(abs); serr == nil {
		if info.IsDir() {
			return errTool("Path adalah direktori, bukan file: " + rel)
		}
		if info.Size() > maxWriteFileBytes {
			return errTool("File lama melebihi batas 512 KB: " + rel)
		}
		raw, rerr := os.ReadFile(abs)
		if rerr != nil {
			return errTool("File lama tidak dapat dibaca: " + rel)
		}
		oldContent = string(raw)
		existed = true
	} else if !errors.Is(serr, os.ErrNotExist) {
		return errTool("File tidak dapat diakses: " + rel)
	}
	operation := "create"
	if existed {
		operation = "update"
	}
	digestBytes := sha256.Sum256([]byte(content))
	digest := hex.EncodeToString(digestBytes[:])
	level, approved, err := r.authorizeAction(ctx, permissions.Action{
		Type: "fs.write", Target: rel,
		Params: map[string]any{"path": rel, "operation": operation, "bytes": len(content), "sha256": digest},
	})
	out["level"] = level
	out["approved"] = approved
	if err != nil {
		return err
	}
	if parent := filepath.Dir(abs); parent != "" && parent != "." {
		if merr := os.MkdirAll(parent, 0o755); merr != nil {
			return errTool("Gagal membuat direktori induk untuk: " + rel)
		}
	}
	if werr := os.WriteFile(abs, []byte(content), 0o644); werr != nil {
		return errTool("Gagal menulis file: " + rel)
	}
	out["operation"] = operation
	out["bytes"] = len(content)
	if existed && oldContent == content {
		out["unchanged"] = true
		out["added"] = 0
		out["removed"] = 0
		return nil
	}
	diff, added, removed := makeUnifiedDiff(rel, oldContent, content)
	out["added"] = added
	out["removed"] = removed
	out["diff"] = diff
	r.addChanged(rel)
	if eerr := r.emit(agentEvent("file.change", map[string]any{
		"path": rel, "change": operation, "diff": diff, "added": added, "removed": removed, "tool": "fs.write",
	})); eerr != nil {
		return eerr
	}
	return nil
}

func (r *runner) toolDelete(ctx context.Context, step planStep, out map[string]any) error {
	relRaw := argString(step.Args, "path")
	out["target"] = relRaw
	if err := r.requireWritableWorkspace(); err != nil {
		return err
	}
	abs, rel, err := resolveWorkspacePath(r.req.WorkspacePath, relRaw)
	if err != nil {
		return err
	}
	if rel == "." {
		return errPath("Path file wajib diisi.")
	}
	out["target"] = rel
	info, serr := os.Stat(abs)
	if serr != nil {
		if errors.Is(serr, os.ErrNotExist) {
			return errTool("File tidak ditemukan: " + rel)
		}
		return errTool("File tidak dapat diakses: " + rel)
	}
	if info.IsDir() {
		return errTool("Hanya file yang dapat dihapus agent (bukan direktori): " + rel)
	}
	oldContent := ""
	if info.Size() <= maxReadFileBytes {
		if raw, rerr := os.ReadFile(abs); rerr == nil {
			oldContent = string(raw)
		}
	}
	hash := sha256.New()
	if f, ferr := os.Open(abs); ferr == nil {
		_, _ = io.Copy(hash, f)
		_ = f.Close()
	}
	digest := hex.EncodeToString(hash.Sum(nil))
	level, approved, err := r.authorizeAction(ctx, permissions.Action{
		Type: "fs.delete", Target: rel,
		Params: map[string]any{"path": rel, "sha256": digest, "size": info.Size()},
	})
	out["level"] = level
	out["approved"] = approved
	if err != nil {
		return err
	}
	if rerr := os.Remove(abs); rerr != nil {
		return errTool("Gagal menghapus file: " + rel)
	}
	diff, _, removed := makeUnifiedDiff(rel, oldContent, "")
	if info.Size() > maxReadFileBytes {
		diff = fmt.Sprintf("--- a/%s\n+++ /dev/null\n… file dihapus (%d byte)\n", rel, info.Size())
	}
	out["diff"] = diff
	out["removed"] = removed
	r.addChanged(rel)
	if eerr := r.emit(agentEvent("file.change", map[string]any{
		"path": rel, "change": "deleted", "diff": diff, "added": 0, "removed": removed, "tool": "fs.delete",
	})); eerr != nil {
		return eerr
	}
	return nil
}

func (r *runner) toolTerminal(ctx context.Context, step planStep, out map[string]any) error {
	command := argString(step.Args, "command")
	out["target"] = command
	out["command"] = command
	if err := r.requireWritableWorkspace(); err != nil {
		return err
	}
	bin, argv, _, err := parseCommandLine(command)
	if err != nil {
		return err
	}
	timeout := 120 * time.Second
	if secs, ok := argInt(step.Args, "timeout_seconds"); ok {
		if secs < 1 || secs > 600 {
			return errTool("timeout_seconds harus 1–600.")
		}
		timeout = time.Duration(secs) * time.Second
	}
	level, approved, err := r.authorizeAction(ctx, permissions.Action{
		Type: "terminal.exec", Target: command,
		Params: map[string]any{"command": command, "program": bin},
	})
	out["level"] = level
	out["approved"] = approved
	if err != nil {
		return err
	}
	res, runErr := r.runCommand(ctx, bin, argv, timeout, "terminal.exec")
	out["exitCode"] = res.ExitCode
	out["durationMs"] = res.DurationMs
	out["timedOut"] = res.TimedOut
	out["stdout"] = truncateText(res.Stdout, 2000)
	out["stderr"] = truncateText(res.Stderr, 2000)
	if runErr != nil {
		return runErr
	}
	if res.ExitCode != 0 {
		return errTool(fmt.Sprintf("Perintah keluar dengan kode %d: %s", res.ExitCode, command))
	}
	return nil
}

func (r *runner) toolTestRun(ctx context.Context, step planStep, out map[string]any) error {
	if err := r.requireWritableWorkspace(); err != nil {
		return err
	}
	command, kind, err := detectTestCommand(r.req.WorkspacePath)
	if err != nil {
		return err
	}
	out["target"] = command
	out["command"] = command
	out["kind"] = kind
	bin, argv, _, perr := parseCommandLine(command)
	if perr != nil {
		return perr
	}
	level, approved, err := r.authorizeAction(ctx, permissions.Action{
		Type: "test.run", Target: command,
		Params: map[string]any{"command": command, "kind": kind},
	})
	out["level"] = level
	out["approved"] = approved
	if err != nil {
		return err
	}
	res, runErr := r.runCommand(ctx, bin, argv, 300*time.Second, "test.run")
	passed := runErr == nil && res.ExitCode == 0
	errText := ""
	if runErr != nil {
		errText = apperr.From(runErr).Message
	} else if res.ExitCode != 0 {
		errText = fmt.Sprintf("Perintah test keluar dengan kode %d.", res.ExitCode)
	}
	result, rerr := r.recordTestRun(ctx, command, kind, res, passed, errText)
	if rerr != nil {
		r.logWarn("gagal mencatat hasil test", "error", rerr.Error())
	}
	r.testResults = append(r.testResults, result)
	_ = r.emit(agentEvent("test.result", map[string]any{"results": []map[string]any{result}}))
	out["exitCode"] = res.ExitCode
	out["durationMs"] = res.DurationMs
	out["passed"] = passed
	out["stdout"] = truncateText(res.Stdout, 2000)
	out["stderr"] = truncateText(res.Stderr, 2000)
	if runErr != nil {
		return runErr
	}
	if !passed {
		return errTool(errText)
	}
	return nil
}

func (r *runner) toolGitStatus(ctx context.Context, step planStep, out map[string]any) error {
	out["target"] = "status"
	if r.engine.git == nil {
		return errTool("Layanan Git tidak tersedia.")
	}
	level, approved, err := r.authorizeAction(ctx, permissions.Action{
		Type: "git.status", Target: "status", Params: map[string]any{"op": "status"},
	})
	out["level"] = level
	out["approved"] = approved
	if err != nil {
		return err
	}
	st, serr := r.engine.git.Status(ctx, r.req.ProjectID)
	if serr != nil {
		return serr
	}
	out["branch"] = st.Branch
	out["clean"] = st.Clean
	out["staged"] = len(st.Staged)
	out["unstaged"] = len(st.Unstaged)
	out["untracked"] = len(st.Untracked)
	out["conflicts"] = len(st.Conflicts)
	out["output"] = fmt.Sprintf("branch=%s clean=%v staged=%d unstaged=%d untracked=%d conflicts=%d",
		st.Branch, st.Clean, len(st.Staged), len(st.Unstaged), len(st.Untracked), len(st.Conflicts))
	return nil
}

func (r *runner) toolGitDiff(ctx context.Context, step planStep, out map[string]any) error {
	if r.engine.git == nil {
		return errTool("Layanan Git tidak tersedia.")
	}
	relRaw := argString(step.Args, "path")
	path := ""
	if relRaw != "" {
		norm, nerr := normalizeRelPath(relRaw)
		if nerr != nil {
			return nerr
		}
		if norm == "." {
			return errPath("Path file wajib diisi.")
		}
		path = norm
	}
	target := path
	if target == "" {
		target = "working-tree"
	}
	out["target"] = target
	level, approved, err := r.authorizeAction(ctx, permissions.Action{
		Type: "git.diff", Target: target, Params: map[string]any{"path": path},
	})
	out["level"] = level
	out["approved"] = approved
	if err != nil {
		return err
	}
	res, derr := r.engine.git.Diff(ctx, r.req.ProjectID, "", false, path)
	if derr != nil {
		return derr
	}
	out["truncated"] = res.Truncated
	out["output"] = truncateText(res.Text, 4000)
	return nil
}

func (r *runner) toolGitCommit(ctx context.Context, step planStep, out map[string]any) error {
	if r.engine.git == nil {
		return errTool("Layanan Git tidak tersedia.")
	}
	if err := r.requireWritableWorkspace(); err != nil {
		return err
	}
	message := argString(step.Args, "message")
	out["target"] = truncateText(message, 120)
	if message == "" {
		return errTool("Arg message wajib diisi untuk git.commit.")
	}
	requested := argStringSlice(step.Args, "paths")
	files := make([]string, 0, len(r.changed))
	if len(requested) > 0 {
		for _, raw := range requested {
			norm, nerr := normalizeRelPath(raw)
			if nerr != nil {
				return nerr
			}
			if norm == "." || !r.changedSet[norm] {
				return errTool("Agent hanya boleh meng-commit file yang diubahnya pada task ini: " + raw)
			}
			if !containsString(files, norm) {
				files = append(files, norm)
			}
		}
	} else {
		files = append(files, r.changed...)
	}
	sort.Strings(files)
	if len(files) == 0 {
		return errTool("Tidak ada file yang diubah agent untuk di-commit.")
	}
	out["files"] = append([]string{}, files...)
	level, approved, err := r.authorizeAction(ctx, permissions.Action{
		Type: "git.commit", Target: truncateText(message, 120),
		Params: map[string]any{
			"message": message, "files": files, "op": "commit", "require_approval": true,
		},
	})
	out["level"] = level
	out["approved"] = approved
	if err != nil {
		return err
	}
	if _, serr := r.engine.git.Stage(ctx, r.req.ProjectID, files); serr != nil {
		return serr
	}
	res, cerr := r.engine.git.Commit(ctx, r.req.ProjectID, message)
	if cerr != nil {
		return cerr
	}
	r.commits = append(r.commits, res.Hash)
	out["commitHash"] = res.Hash
	out["shortHash"] = res.ShortHash
	out["branch"] = res.Branch
	out["output"] = "Commit dibuat: " + res.ShortHash + " (" + res.Branch + ")"
	return nil
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
