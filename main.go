package main

import (
	"embed"
	"os"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

// processStartedAt mencatat waktu mulai proses untuk pengukuran cold start
// (`app.ready` di OnDomReady + `scripts/measure-startup.ps1`).
var processStartedAt = time.Now()

func main() {
	// Mode MCP stdio (`myflow.exe mcp --stdio --project <id>`) berjalan tanpa
	// GUI & tanpa single-instance lock.
	if len(os.Args) > 1 && os.Args[1] == "mcp" {
		os.Exit(runMCPCLI(os.Args[2:]))
	}

	// WebView2 Runtime wajib untuk antarmuka; tampilkan pesan instalasi yang
	// jelas sebelum Wails mencoba membuat window (PRD §2.1).
	if !webView2Present() {
		showMissingWebView2Message()
		os.Exit(1)
	}

	release, alreadyRunning := acquireSingleInstance(singleInstanceMutexName)
	if alreadyRunning {
		showAlreadyRunningMessage()
		return
	}
	defer release()

	app := NewApp()

	err := wails.Run(&options.App{
		Title:     "MyFlow",
		Width:     1440,
		Height:    900,
		MinWidth:  1024,
		MinHeight: 640,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 15, G: 23, B: 42, A: 1},
		OnStartup:        app.startup,
		OnDomReady:       app.domReady,
		OnShutdown:       app.shutdown,
		Bind: []interface{}{
			app,
		},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}
