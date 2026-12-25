// Package gitx mengintegrasikan Git CLI (`git -C <workspace>`, tanpa shell)
// untuk proyek MyFlow: deteksi/init repo, status, branch, staging, commit,
// diff, log, merge/konflik, revert (wajib approval Permission Engine), tag,
// serta proteksi perubahan pengguna — PRD §7.5, §8.3, §9, AC-010.
package gitx

// FileChange adalah satu perubahan pada status Git (staged/unstaged).
type FileChange struct {
	Path   string `json:"path"`
	Status string `json:"status"`
}

// RepoStatus adalah status repositori workspace proyek.
type RepoStatus struct {
	ProjectID     string       `json:"projectId"`
	WorkspacePath string       `json:"workspacePath"`
	IsNetwork     bool         `json:"isNetwork"`
	IsRepo        bool         `json:"isRepo"`
	Branch        string       `json:"branch"`
	HasCommits    bool         `json:"hasCommits"`
	Clean         bool         `json:"clean"`
	Ahead         int          `json:"ahead"`
	Behind        int          `json:"behind"`
	Staged        []FileChange `json:"staged"`
	Unstaged      []FileChange `json:"unstaged"`
	Untracked     []string     `json:"untracked"`
	Conflicts     []string     `json:"conflicts"`
}

// Branch adalah satu branch lokal repositori.
type Branch struct {
	Name    string `json:"name"`
	Current bool   `json:"current"`
	Commit  string `json:"commit"`
}

// Commit adalah satu commit pada riwayat Git.
type Commit struct {
	Hash      string `json:"hash"`
	ShortHash string `json:"shortHash"`
	Author    string `json:"author"`
	Email     string `json:"email"`
	Date      string `json:"date"`
	Subject   string `json:"subject"`
}

// CommitResult adalah hasil commit yang berhasil dibuat.
type CommitResult struct {
	Hash      string `json:"hash"`
	ShortHash string `json:"shortHash"`
	Branch    string `json:"branch"`
	Subject   string `json:"subject"`
}

// DiffResult adalah output unified diff (dipotong bila melebihi batas).
type DiffResult struct {
	Staged    bool   `json:"staged"`
	Ref       string `json:"ref"`
	Path      string `json:"path"`
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

// RevertResult adalah hasil revert yang sudah disetujui pengguna.
type RevertResult struct {
	RevertedHash string   `json:"revertedHash"`
	NewHead      string   `json:"newHead"`
	Summary      string   `json:"summary"`
	Conflicted   bool     `json:"conflicted"`
	Conflicts    []string `json:"conflicts"`
}

// Tag adalah tag yang dibuat pada repositori.
type Tag struct {
	Name    string `json:"name"`
	Message string `json:"message"`
	Commit  string `json:"commit"`
}

// MergeResult adalah hasil merge; Conflicted=true berarti konflik harus
// diselesaikan manual oleh pengguna (tidak pernah auto-resolve).
type MergeResult struct {
	Branch     string   `json:"branch"`
	Strategy   string   `json:"strategy"`
	Merged     bool     `json:"merged"`
	Conflicted bool     `json:"conflicted"`
	Conflicts  []string `json:"conflicts"`
	Commit     string   `json:"commit"`
}
