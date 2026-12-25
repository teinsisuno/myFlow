// Package permissions mengimplementasikan Permission Engine MyFlow (single
// choke point, default deny) — PRD §7.1, §7.2, §18 AC-011, sesi_13.
package permissions

import (
	"strings"
	"unicode/utf8"

	"myflow/internal/apperr"
)

// Level adalah tingkat izin aksi agent (PRD §7.1).
type Level int

const (
	L1_READ      Level = 1
	L2_WRITE     Level = 2
	L3_EXECUTE   Level = 3
	L4_PROTECTED Level = 4
)

// String mengembalikan label stabil level untuk UI/log/audit.
func (l Level) String() string {
	switch l {
	case L1_READ:
		return "L1_READ"
	case L2_WRITE:
		return "L2_WRITE"
	case L3_EXECUTE:
		return "L3_EXECUTE"
	case L4_PROTECTED:
		return "L4_PROTECTED"
	default:
		return "UNKNOWN"
	}
}

// ValidAutoLevel memeriksa batas max auto level yang boleh dikonfigurasi
// (L1–L3; L4 selalu approval).
func ValidAutoLevel(l Level) bool {
	return l == L1_READ || l == L2_WRITE || l == L3_EXECUTE
}

// Batas allowlist terminal.
const (
	maxAllowlistEntries  = 100
	maxAllowlistEntryLen = 200
)

// forbiddenShellChars adalah karakter operator/substitusi/escape shell yang
// tidak pernah diizinkan dalam perintah allowlist (baik exact maupun prefix).
const forbiddenShellChars = ";&|<>`$(){}%^"

func containsControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// isSafeCommand memeriksa perintah tunggal tanpa operator shell/ekspansi.
func isSafeCommand(command string) bool {
	cmd := strings.TrimSpace(command)
	if cmd == "" || !utf8.ValidString(cmd) || containsControl(cmd) {
		return false
	}
	if strings.ContainsAny(cmd, forbiddenShellChars) {
		return false
	}
	return true
}

// normalizeAllowlist memvalidasi & menormalkan daftar allowlist terminal.
// Format entri: perintah exact atau prefix berakhiran ":*" (mis. "npm test:*").
func normalizeAllowlist(entries []string) ([]string, error) {
	if len(entries) > maxAllowlistEntries {
		return nil, apperr.Newf(apperr.CodeValInvalid, "Allowlist terminal maksimal %d entri.", maxAllowlistEntries).
			WithDetail("field", "allowlist")
	}
	out := make([]string, 0, len(entries))
	seen := map[string]bool{}
	for i, raw := range entries {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			return nil, errAllowlist(i, "Entri allowlist tidak boleh kosong.")
		}
		if utf8.RuneCountInString(entry) > maxAllowlistEntryLen {
			return nil, errAllowlist(i, "Entri allowlist terlalu panjang (maks 200 karakter).")
		}
		if containsControl(entry) {
			return nil, errAllowlist(i, "Entri allowlist tidak boleh memuat baris baru atau karakter kontrol.")
		}
		if strings.Contains(entry, "*") {
			if !strings.HasSuffix(entry, ":*") {
				return nil, errAllowlist(i, "Wildcard hanya didukung sebagai akhiran ':*' (contoh: npm test:*).")
			}
			prefix := strings.TrimSpace(strings.TrimSuffix(entry, ":*"))
			if prefix == "" {
				return nil, errAllowlist(i, "Prefix allowlist tidak boleh kosong.")
			}
			if strings.Contains(prefix, "*") || !isSafeCommand(prefix) {
				return nil, errAllowlist(i, "Prefix allowlist memuat karakter yang tidak diizinkan.")
			}
			entry = prefix + ":*"
		} else if !isSafeCommand(entry) {
			return nil, errAllowlist(i, "Perintah allowlist memuat karakter shell yang tidak diizinkan (&&, ;, |, >, <, $, backtick, dll.).")
		}
		if seen[entry] {
			continue
		}
		seen[entry] = true
		out = append(out, entry)
	}
	return out, nil
}

func errAllowlist(index int, message string) *apperr.Error {
	return apperr.New(apperr.CodeValInvalid, message).
		WithDetail("field", "allowlist").
		WithDetail("index", index)
}

// matchAllowlist mencocokkan perintah yang sudah aman terhadap allowlist.
func matchAllowlist(command string, entries []string) bool {
	cmd := strings.TrimSpace(command)
	if !isSafeCommand(cmd) {
		return false
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry, ":*") {
			prefix := strings.TrimSuffix(entry, ":*")
			if cmd == prefix || strings.HasPrefix(cmd, prefix+" ") || strings.HasPrefix(cmd, prefix+":") {
				return true
			}
			continue
		}
		if cmd == entry {
			return true
		}
	}
	return false
}

// actionCommand mengambil perintah terminal dari Target atau Params["command"].
// Bila keduanya terisi tetapi berbeda, konsistensi=false (diperlakukan tidak
// aman/allowlisted) agar eksekutor tidak dapat memakai field yang tidak dicek.
func actionCommand(action Action) (command string, consistent bool) {
	target := strings.TrimSpace(action.Target)
	var param string
	if action.Params != nil {
		if s, ok := action.Params["command"].(string); ok {
			param = strings.TrimSpace(s)
		}
	}
	switch {
	case target != "" && param != "" && target != param:
		return target, false
	case target != "":
		return target, true
	default:
		return param, true
	}
}

// Classification adalah hasil klasifikasi satu Action sebelum policy.
type Classification struct {
	Type              string `json:"type"`
	Level             Level  `json:"level"`
	Known             bool   `json:"known"`
	RequiresAllowlist bool   `json:"requiresAllowlist"`
	Allowlisted       bool   `json:"allowlisted"`
	SafeCommand       bool   `json:"safeCommand"`
	Command           string `json:"command,omitempty"`
}

func classifyStatic(actionType string) (level Level, known bool, requiresAllowlist bool) {
	switch actionType {
	case "fs.read", "fs.list", "fs.stat", "git.status", "git.diff", "db.read", "knowledge.read":
		return L1_READ, true, false
	case "fs.write", "fs.append", "fs.mkdir", "doc.write", "git.commit", "git.branch", "git.checkout", "design.write":
		return L2_WRITE, true, false
	case "terminal.exec", "test.run", "lint.run", "build.run":
		return L3_EXECUTE, true, true
	case "fs.delete", "fs.move", "db.schema_change", "db.migrate", "decision.unlock", "git.history",
		"git.push", "git.force_push", "backup.restore", "import.project", "integration.enable",
		"mcp.enable", "localapi.enable", "deployment.config", "deployment.change",
		"migration.destructive", "fs.outside_workspace", "permission.change", "approval.bypass":
		return L4_PROTECTED, true, false
	default:
		return L4_PROTECTED, false, false
	}
}

// classifyAction mengklasifikasikan action dengan allowlist yang berlaku.
// Aksi terminal yang tidak cocok allowlist (atau perintahnya tidak aman)
// diklasifikasikan L4_PROTECTED (wajib approval).
func classifyAction(action Action, allowlist []string) Classification {
	level, known, requiresAllowlist := classifyStatic(strings.TrimSpace(action.Type))
	cls := Classification{
		Type:              action.Type,
		Level:             level,
		Known:             known,
		RequiresAllowlist: requiresAllowlist,
	}
	if !known {
		cls.Level = L4_PROTECTED
		return cls
	}
	if requiresAllowlist {
		cmd, consistent := actionCommand(action)
		cls.Command = cmd
		cls.SafeCommand = consistent && isSafeCommand(cmd)
		cls.Allowlisted = cls.SafeCommand && matchAllowlist(cmd, allowlist)
		if cls.Allowlisted {
			cls.Level = L3_EXECUTE
		} else {
			cls.Level = L4_PROTECTED
		}
	}
	// Pemanggil dapat memaksa approval eksplisit (mis. agent commit Git) lewat
	// Params["require_approval"]=true meskipun level statisnya L2/L3.
	if action.Params != nil {
		if v, ok := action.Params["require_approval"].(bool); ok && v {
			cls.Level = L4_PROTECTED
		}
	}
	return cls
}
