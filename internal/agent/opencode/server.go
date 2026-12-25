package opencode

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"myflow/internal/apperr"
)

const (
	serverReadyTimeout = 20 * time.Second
	maxLogLineLen      = 500
)

var (
	reListening = regexp.MustCompile(`server listening on (http://\S+)`)
	rePassword  = regexp.MustCompile(`server password (\S+)`)
)

// ocServer adalah proses `opencode serve` privat untuk satu task.
type ocServer struct {
	baseURL  string
	password string
	port     int
	proc     *processTree

	exitCh   chan error
	stopOnce sync.Once
}

func (s *ocServer) exitedChan() <-chan error {
	if s == nil {
		return nil
	}
	return s.exitCh
}

func (s *ocServer) stop() {
	if s == nil {
		return
	}
	s.stopOnce.Do(func() {
		if s.proc != nil {
			s.proc.kill()
			s.proc.close()
		}
	})
}

// freeLoopbackPort memilih port kosong di 127.0.0.1 untuk server privat.
func freeLoopbackPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("alamat listener bukan TCP")
	}
	return addr.Port, nil
}

// launchOpenCodeServer menjalankan `opencode serve --hostname 127.0.0.1
// --port <acak>` di folder workspace, lalu menunggu baris "server listening
// on <url>" dan "server password <pw>" di stdout (kontrak terverifikasi
// OpenCode v2.0.16).
func launchOpenCodeServer(ctx context.Context, workspace string, logger *slog.Logger) (*ocServer, error) {
	bin, err := exec.LookPath("opencode")
	if err != nil {
		return nil, apperr.New(apperr.CodeAgentUnavailable, "Binary OpenCode tidak ditemukan di PATH.")
	}
	port, err := freeLoopbackPort()
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAgentUnavailable, "Port lokal untuk server OpenCode tidak tersedia", err)
	}
	cmd := exec.Command(bin, "serve", "--hostname", "127.0.0.1", "--port", strconv.Itoa(port))
	cmd.Dir = workspace
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAgentUnavailable, "Stdout OpenCode tidak dapat dibaca", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAgentUnavailable, "Stderr OpenCode tidak dapat dibaca", err)
	}
	proc, err := startProcessTree(cmd)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeAgentUnavailable, "Server OpenCode gagal dijalankan", err)
	}
	srv := &ocServer{port: port, proc: proc, exitCh: make(chan error, 1)}

	type readyInfo struct {
		baseURL  string
		password string
	}
	readyCh := make(chan readyInfo, 1)
	var readyOnce sync.Once

	scanLines := func(r interface{ Read([]byte) (int, error) }, onLine func(string)) {
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			onLine(sc.Text())
		}
	}

	var outMu sync.Mutex
	baseURL, password := "", ""
	checkReady := func() {
		outMu.Lock()
		ok := baseURL != "" && password != ""
		info := readyInfo{baseURL: baseURL, password: password}
		outMu.Unlock()
		if ok {
			readyOnce.Do(func() { readyCh <- info })
		}
	}
	go func() {
		scanLines(stdout, func(line string) {
			line = strings.TrimSpace(line)
			if line == "" {
				return
			}
			if m := reListening.FindStringSubmatch(line); m != nil {
				outMu.Lock()
				baseURL = m[1]
				outMu.Unlock()
				checkReady()
				return
			}
			if m := rePassword.FindStringSubmatch(line); m != nil {
				outMu.Lock()
				password = m[1]
				outMu.Unlock()
				checkReady()
				return
			}
			if logger != nil {
				logger.Debug("opencode serve stdout", "line", truncate(line, maxLogLineLen))
			}
		})
	}()
	go func() {
		scanLines(stderr, func(line string) {
			line = strings.TrimSpace(line)
			if line == "" || logger == nil {
				return
			}
			logger.Debug("opencode serve stderr", "line", redactLine(line))
		})
	}()
	go func() {
		err := cmd.Wait()
		srv.exitCh <- err
		close(srv.exitCh)
	}()

	timer := time.NewTimer(serverReadyTimeout)
	defer timer.Stop()
	select {
	case info := <-readyCh:
		srv.baseURL = info.baseURL
		srv.password = info.password
		return srv, nil
	case err := <-srv.exitCh:
		srv.stop()
		return nil, apperr.Newf(apperr.CodeAgentUnavailable,
			"Server OpenCode berhenti sebelum siap (kode keluar: %s).", exitDesc(err))
	case <-ctx.Done():
		srv.stop()
		return nil, apperr.New(apperr.CodeAITaskCancelled, "Task AI dibatalkan saat menjalankan server OpenCode.")
	case <-timer.C:
		srv.stop()
		return nil, apperr.New(apperr.CodeAgentUnavailable, "Server OpenCode tidak siap dalam batas waktu.")
	}
}

func exitDesc(err error) string {
	if err == nil {
		return "0"
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return strconv.Itoa(ee.ExitCode())
	}
	return "tidak diketahui"
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	if max <= 1 {
		return "…"
	}
	return s[:max-1] + "…"
}

// redactLine menyamarkan baris yang mungkin memuat rahasia di log.
func redactLine(line string) string {
	lower := strings.ToLower(line)
	if strings.Contains(lower, "password") || strings.Contains(lower, "authorization") || strings.Contains(lower, "bearer") {
		return "[REDACTED]"
	}
	return truncate(line, maxLogLineLen)
}
