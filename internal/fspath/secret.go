package fspath

import "strings"

// IsSecretPath melaporkan path relatif yang tidak boleh dibaca atau dikirim ke
// provider AI: file rahasia (.env, kunci, kredensial) dan isi .git pada
// kedalaman mana pun. Dipakai bersama oleh digest Convert dan Context Compiler
// agar aturannya tidak menyimpang.
func IsSecretPath(relPath string) bool {
	p := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(relPath), `\`, `/`))
	if p == "" {
		return true
	}
	segs := strings.Split(p, "/")
	var base string
	for _, seg := range segs {
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		base = seg
		if seg == ".git" {
			return true
		}
		if seg == ".env" || strings.HasPrefix(seg, ".env.") {
			return true
		}
		if strings.HasPrefix(seg, "id_rsa") || strings.HasPrefix(seg, "id_ed25519") {
			return true
		}
		if strings.Contains(seg, "credential") || strings.Contains(seg, "secret") {
			return true
		}
		switch seg {
		case ".npmrc", ".netrc", ".pypirc":
			return true
		}
	}
	if base == "" {
		return true
	}
	for _, suf := range []string{".pem", ".key", ".p12", ".pfx", ".jks", ".keystore", ".secret"} {
		if strings.HasSuffix(base, suf) {
			return true
		}
	}
	if strings.HasPrefix(base, "service-account") && strings.HasSuffix(base, ".json") {
		return true
	}
	return false
}
