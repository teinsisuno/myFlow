// Package version menyimpan informasi versi aplikasi MyFlow.
package version

import "runtime"

// Nilai berikut dapat di-override saat build melalui -ldflags:
//
//	-X myflow/internal/version.Version=x.y.z
//	-X myflow/internal/version.Commit=abc1234
//	-X myflow/internal/version.BuildDate=2026-01-02T15:04:05Z
var (
	Version   = "0.1.0-dev"
	Commit    = "unknown"
	BuildDate = "unknown"
)

// Info adalah ringkasan build yang aman dikirim ke frontend.
type Info struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	BuildDate string `json:"buildDate"`
	GoVersion string `json:"goVersion"`
}

// Get mengembalikan informasi build saat ini.
func Get() Info {
	return Info{
		Version:   Version,
		Commit:    Commit,
		BuildDate: BuildDate,
		GoVersion: runtime.Version(),
	}
}

// IsDevBuild bernilai true untuk build pengembangan (versi berakhiran "-dev").
func IsDevBuild() bool {
	return len(Version) >= 4 && Version[len(Version)-4:] == "-dev"
}
