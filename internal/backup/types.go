// Package backup mengimplementasikan backup & restore database MyFlow:
// backup manual/otomatis/pre-restore (VACUUM INTO), manifest, rotasi,
// validasi read-only (integrity_check + versi schema), restore aman dengan
// rollback, serta pembersihan file temp saat startup (PRD §11.5, §16,
// AC-013, sesi 18).
package backup

import "context"

// Jenis backup (kind).
const (
	KindManual     = "manual"
	KindAuto       = "auto"
	KindPreRestore = "pre_restore"
)

// Setting keys di app_settings.
const (
	settingAutoEnabled   = "backup.auto_enabled"
	settingIntervalHours = "backup.interval_hours"
	settingRetention     = "backup.retention"

	DefaultIntervalHours = 24
	DefaultRetention     = 7
	MinIntervalHours     = 1
	MaxIntervalHours     = 720
	MinRetention         = 1
	MaxRetention         = 100

	manifestVersion = 1
	manifestFile    = "manifest.json"
)

// Item adalah satu entri backup di manifest.json.
type Item struct {
	File          string `json:"file"`
	Kind          string `json:"kind"`
	CreatedAt     string `json:"createdAt"`
	AppVersion    string `json:"appVersion"`
	SchemaVersion int    `json:"schemaVersion"`
	SHA256        string `json:"sha256"`
	SizeBytes     int64  `json:"sizeBytes"`
	ProjectCount  int    `json:"projectCount"`
}

// manifestFileData adalah bentuk backups/manifest.json.
type manifestFileData struct {
	Version int    `json:"version"`
	Backups []Item `json:"backups"`
}

// Settings adalah pengaturan backup untuk binding/UI.
type Settings struct {
	AutoEnabled   bool   `json:"autoEnabled"`
	IntervalHours int    `json:"intervalHours"`
	Retention     int    `json:"retention"`
	Folder        string `json:"folder"`
	LastAutoAt    string `json:"lastAutoAt"`
}

// SettingsInput adalah perubahan pengaturan backup.
type SettingsInput struct {
	AutoEnabled   bool `json:"autoEnabled"`
	IntervalHours int  `json:"intervalHours"`
	Retention     int  `json:"retention"`
}

// Validation adalah hasil BackupValidate. Validasi tidak pernah mengubah file.
type Validation struct {
	Path                string `json:"path"`
	File                string `json:"file"`
	Kind                string `json:"kind"`
	AppVersion          string `json:"appVersion"`
	SchemaVersion       int    `json:"schemaVersion"`
	LatestSchemaVersion int    `json:"latestSchemaVersion"`
	ProjectCount        int    `json:"projectCount"`
	SizeBytes           int64  `json:"sizeBytes"`
	SHA256              string `json:"sha256"`
	CreatedAt           string `json:"createdAt"`
	ManifestMatched     bool   `json:"manifestMatched"`
	IntegrityOK         bool   `json:"integrityOk"`
}

// RestoreResult adalah hasil restore yang berhasil.
type RestoreResult struct {
	RestoredFrom        string     `json:"restoredFrom"`
	PreRestoreBackup    Item       `json:"preRestoreBackup"`
	Validation          Validation `json:"validation"`
	ProjectCount        int        `json:"projectCount"`
	SchemaVersion       int        `json:"schemaVersion"`
	ProvidersKeyInvalid []string   `json:"providersKeyInvalid"`
	ReloginRequired     bool       `json:"reloginRequired"`
}

// SessionResetter dipenuhi *auth.Service; dipanggil setelah restore agar
// pengguna login ulang (session.bin tidak ikut backup).
type SessionResetter interface {
	Logout(ctx context.Context) error
}
