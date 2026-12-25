package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"myflow/internal/apperr"
)

// RunStdio menjalankan MCP server mode stdio (newline-delimited JSON-RPC 2.0):
// `myflow.exe mcp --stdio --project <id>`. Logika autentikasi, rate limit,
// validasi, tool, dan audit sama dengan transport HTTP; stdout hanya berisi
// pesan protokol.
func (s *Service) RunStdio(ctx context.Context, projectID, token string, in io.Reader, out io.Writer, errOut io.Writer) error {
	if ctx == nil {
		ctx = context.Background()
	}
	serverID, _, _, err := s.ensureServerRow(ctx)
	if err != nil {
		return err
	}
	// Mode stdio juga menghormati konfigurasi nonaktif by default.
	var enabled int
	if err := s.deps.DB.QueryRowContext(ctx,
		`SELECT enabled FROM mcp_servers WHERE id = ?`, serverID).Scan(&enabled); err != nil {
		return apperr.New(apperr.CodeMCPInvalid, "Konfigurasi server MCP tidak dapat dibaca.")
	}
	if enabled != 1 {
		return apperr.New(apperr.CodeMCPInvalid,
			"Server MCP nonaktif. Aktifkan dulu di Settings → MCP & Local API (protected action).")
	}
	p, err := s.authenticate(ctx, token)
	if err != nil {
		return err
	}
	projectID = strings.TrimSpace(projectID)
	if projectID == "" {
		return apperr.New(apperr.CodeValInvalid, "Argumen --project <id> wajib diisi untuk mode stdio.").
			WithDetail("field", "project")
	}
	if p.ProjectID != "" && p.ProjectID != projectID {
		return apperr.New(apperr.CodeMCPForbidden, "Token MCP tidak memiliki akses ke proyek yang diminta.")
	}
	if _, err := s.validateProjectScope(ctx, projectID); err != nil {
		return err
	}
	// Mode stdio selalu terikat pada satu proyek (--project).
	p.ProjectID = projectID

	writeResp := func(resp *rpcResponse) {
		if resp == nil {
			return
		}
		b, merr := json.Marshal(resp)
		if merr != nil {
			return
		}
		_, _ = out.Write(append(b, '\n'))
	}

	reader := bufio.NewReaderSize(in, 64*1024)
	for {
		line, readErr := readLineLimited(reader, MaxBodyBytes)
		if len(bytes.TrimSpace(line)) > 0 {
			if allowed, _ := s.limiter.allow(rateLimitKey(p)); !allowed {
				writeResp(newRPCError(messageID(line), -32000,
					fmt.Sprintf("Rate limit terlampaui (%d request/menit per token).", s.limiter.limit),
					map[string]any{"code": apperr.CodeMCPRateLimited}))
			} else if resp := s.handleRawMessage(ctx, p, line); resp != nil {
				_, _ = out.Write(append(resp, '\n'))
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			if errors.Is(readErr, errLineTooLong) {
				writeResp(newRPCError(nil, rpcInvalidRequest, "Pesan melebihi batas 1 MiB.",
					map[string]any{"code": apperr.CodeMCPInvalid}))
				if errOut != nil {
					_, _ = fmt.Fprintln(errOut, "mcp: pesan terlalu besar dilewati")
				}
				continue
			}
			return readErr
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
}

var errLineTooLong = errors.New("mcp: baris melebihi batas ukuran")

func readLineLimited(r *bufio.Reader, max int) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := r.ReadSlice('\n')
		buf = append(buf, chunk...)
		if len(buf) > max {
			for errors.Is(err, bufio.ErrBufferFull) {
				_, err = r.ReadSlice('\n')
			}
			return nil, errLineTooLong
		}
		if err == nil {
			return buf, nil
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if len(buf) > 0 {
			return buf, err
		}
		return nil, err
	}
}

func messageID(line []byte) json.RawMessage {
	var probe struct {
		ID json.RawMessage `json:"id"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(line), &probe); err != nil {
		return nil
	}
	return probe.ID
}
