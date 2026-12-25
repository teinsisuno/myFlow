// Package versioning mengimplementasikan MyFlow Versioning (PRD §9.3, AC-013):
// snapshot JSON entitas spesifikasi proyek ke project_snapshots, daftar/lihat
// snapshot, diff antar snapshot ke version_changes, dan restore (protected
// action via Permission Engine) dengan snapshot pre-restore otomatis.
package versioning

// Snapshot adalah metadata satu snapshot proyek. SnapshotJSON hanya diisi
// pada GetSnapshot (ListSnapshots tidak mengirim payload penuh).
type Snapshot struct {
	ID           string         `json:"id"`
	ProjectID    string         `json:"projectId"`
	Note         string         `json:"note"`
	Author       string         `json:"author"`
	AppVersion   string         `json:"appVersion"`
	Hash         string         `json:"hash"`
	CreatedAt    string         `json:"createdAt"`
	Counts       map[string]int `json:"counts"`
	SnapshotJSON string         `json:"snapshotJson,omitempty"`
}

// Change adalah satu perubahan entitas antara dua snapshot.
type Change struct {
	EntityType string   `json:"entityType"`
	EntityID   string   `json:"entityId"`
	ChangeType string   `json:"changeType"`
	Summary    string   `json:"summary"`
	Fields     []string `json:"fields"`
}

// SnapshotDiff adalah hasil perbandingan dua snapshot (tersimpan juga di
// version_changes untuk pasangan from→to tersebut).
type SnapshotDiff struct {
	ProjectID      string   `json:"projectId"`
	FromSnapshotID string   `json:"fromSnapshotId"`
	ToSnapshotID   string   `json:"toSnapshotId"`
	FromHash       string   `json:"fromHash"`
	ToHash         string   `json:"toHash"`
	Changes        []Change `json:"changes"`
	Added          int      `json:"added"`
	Removed        int      `json:"removed"`
	Changed        int      `json:"changed"`
	CreatedAt      string   `json:"createdAt"`
}

// RestoreResult adalah hasil restore snapshot: snapshot pre-restore yang
// dibuat otomatis + jumlah entitas yang dipulihkan per tabel.
type RestoreResult struct {
	RestoredSnapshotID string         `json:"restoredSnapshotId"`
	PreRestoreSnapshot Snapshot       `json:"preRestoreSnapshot"`
	Counts             map[string]int `json:"counts"`
	RestoredAt         string         `json:"restoredAt"`
}
