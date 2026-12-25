package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"myflow/internal/ai"
	aicontext "myflow/internal/ai/context"
	"myflow/internal/ai/permissions"
	"myflow/internal/ai/tasks"
	"myflow/internal/apperr"
	"myflow/internal/architecture"
	"myflow/internal/backend"
	"myflow/internal/config"
	"myflow/internal/db"
	"myflow/internal/design"
	"myflow/internal/idea"
	"myflow/internal/logging"
	"myflow/internal/mcp"
	"myflow/internal/projects"
	"myflow/internal/uiux"
	"myflow/internal/version"
)

// runMCPCLI menjalankan MCP server mode stdio:
//
//	myflow.exe mcp --stdio --project <id> [--token <token> | --token-file <path>]
//
// Token juga dapat diberikan lewat environment MYFLOW_MCP_TOKEN. Stdout hanya
// berisi pesan JSON-RPC; seluruh log masuk ke file log / stderr.
func runMCPCLI(args []string) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	stdio := fs.Bool("stdio", false, "jalankan transport stdio")
	projectID := fs.String("project", "", "ID proyek")
	token := fs.String("token", "", "token MCP (tidak disarankan — terlihat di process list)")
	tokenFile := fs.String("token-file", "", "path file berisi token MCP")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !*stdio {
		fmt.Fprintln(os.Stderr, "Gunakan: myflow mcp --stdio --project <id> [--token <token> | --token-file <path>]")
		return 2
	}
	tokenValue := strings.TrimSpace(*token)
	if tokenValue == "" {
		tokenValue = strings.TrimSpace(os.Getenv("MYFLOW_MCP_TOKEN"))
	}
	if tokenValue == "" && strings.TrimSpace(*tokenFile) != "" {
		raw, err := os.ReadFile(*tokenFile)
		if err != nil {
			fmt.Fprintln(os.Stderr, "mcp: gagal membaca --token-file:", err.Error())
			return 1
		}
		tokenValue = strings.TrimSpace(string(raw))
	}
	if tokenValue == "" {
		fmt.Fprintln(os.Stderr, "mcp: token wajib diisi (--token, --token-file, atau env MYFLOW_MCP_TOKEN).")
		return 2
	}

	cfg, err := config.Resolve()
	if err != nil {
		fmt.Fprintln(os.Stderr, "mcp: gagal menentukan lokasi data:", err.Error())
		return 1
	}
	if _, err := os.Stat(cfg.DBPath); err != nil {
		fmt.Fprintln(os.Stderr, "mcp: database MyFlow belum ada. Jalankan aplikasi MyFlow terlebih dahulu.")
		return 1
	}
	if err := cfg.EnsureDirs(); err != nil {
		fmt.Fprintln(os.Stderr, "mcp: gagal menyiapkan folder data:", err.Error())
		return 1
	}
	database, err := db.Open(cfg.DBPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mcp:", apperr.From(err).Message)
		return 1
	}
	defer database.Close()

	ctx := context.Background()
	if _, err := database.Migrate(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "mcp:", apperr.From(err).Message)
		return 1
	}
	logger, logCloser, err := logging.New(logging.Options{
		FilePath: cfg.LogFile, Level: slog.LevelInfo, AlsoStderr: false,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "mcp: gagal menyiapkan logging:", err.Error())
		return 1
	}
	defer logCloser.Close()

	projSvc := projects.New(database, cfg, logger)
	ideaSvc := idea.New(database, logger)
	archSvc := architecture.New(database, logger)
	designSvc := design.New(database, logger)
	uiuxSvc := uiux.New(database, logger)
	backendSvc := backend.New(database, logger)
	aiSvc := ai.New(database, logger)
	compilerSvc := aicontext.New(database, logger)
	permsSvc := permissions.New(database, logger)
	tasksSvc := tasks.New(database, logger, compilerSvc, aiSvc)
	tasksSvc.SetPermissions(permsSvc)

	mcpSvc, err := mcp.NewService(mcp.Deps{
		DB: database, Logger: logger, Projects: projSvc, Idea: ideaSvc,
		Architecture: archSvc, Design: designSvc, UIUX: uiuxSvc, Backend: backendSvc,
		Compiler: compilerSvc, Tasks: tasksSvc,
		TokenDir: filepath.Join(cfg.ConfigDir, "mcp_tokens"),
		Version:  version.Version,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "mcp:", apperr.From(err).Message)
		return 1
	}
	if err := mcpSvc.RunStdio(ctx, *projectID, tokenValue, os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "mcp:", apperr.From(err).Message)
		return 1
	}
	return 0
}
