// Package config menentukan lokasi data MyFlow.
//
// Root data default: %LOCALAPPDATA%\MyFlow (via os.UserCacheDir()).
// Dapat dioverride dengan environment variable MYFLOW_DATA_DIR (untuk dev/test).
package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// EnvDataDir adalah nama environment variable untuk meng-override root data.
const EnvDataDir = "MYFLOW_DATA_DIR"

// Paths berisi seluruh lokasi yang dipakai aplikasi.
type Paths struct {
	Root        string `json:"root"`
	DataDir     string `json:"dataDir"`
	DBPath      string `json:"dbPath"`
	BackupsDir  string `json:"backupsDir"`
	LogsDir     string `json:"logsDir"`
	ConfigDir   string `json:"configDir"`
	SessionFile string `json:"sessionFile"`
	LogFile     string `json:"logFile"`
}

// Resolve menghitung lokasi data tanpa membuat folder.
func Resolve() (Paths, error) {
	if override := os.Getenv(EnvDataDir); override != "" {
		abs, err := filepath.Abs(override)
		if err != nil {
			return Paths{}, fmt.Errorf("resolve %s: %w", EnvDataDir, err)
		}
		return FromRoot(abs), nil
	}

	base, err := os.UserCacheDir()
	if err != nil {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil {
			return Paths{}, fmt.Errorf("tidak dapat menentukan direktori data: %v / %w", err, homeErr)
		}
		base = filepath.Join(home, "AppData", "Local")
	}
	return FromRoot(filepath.Join(base, "MyFlow")), nil
}

// FromRoot membentuk Paths dari root data tertentu (dipakai juga oleh test).
func FromRoot(root string) Paths {
	return Paths{
		Root:        root,
		DataDir:     filepath.Join(root, "data"),
		DBPath:      filepath.Join(root, "data", "myflow.db"),
		BackupsDir:  filepath.Join(root, "backups"),
		LogsDir:     filepath.Join(root, "logs"),
		ConfigDir:   filepath.Join(root, "config"),
		SessionFile: filepath.Join(root, "config", "session.bin"),
		LogFile:     filepath.Join(root, "logs", "myflow.log"),
	}
}

// EnsureDirs membuat seluruh folder data yang diperlukan.
func (p Paths) EnsureDirs() error {
	dirs := []string{p.Root, p.DataDir, p.BackupsDir, p.LogsDir, p.ConfigDir}
	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("membuat direktori %s: %w", dir, err)
		}
	}
	return nil
}
