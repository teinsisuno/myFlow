package convert

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"unicode/utf8"

	"myflow/internal/fspath"
)

const (
	maxDigestFiles      = 40
	maxDigestFileBytes  = 8 * 1024
	maxDigestTotalBytes = 100 * 1024
	maxDigestReadBytes  = 256 * 1024
	maxTreeDepth        = 4
	maxTreeLines        = 400
)

type digestStats struct {
	Files     int
	Bytes     int
	Truncated int
}

type digestFileRow struct {
	rel      string
	size     int64
	language string
}

var lockfileNames = map[string]bool{
	"package-lock.json": true, "yarn.lock": true, "pnpm-lock.yaml": true,
	"go.sum": true, "poetry.lock": true, "cargo.lock": true,
}

// isDeniedSecretPath melaporkan path yang tidak boleh dibaca/dikirim ke AI:
// file rahasia (.env, kunci, kredensial) dan seluruh isi .git.
func isDeniedSecretPath(relPath string) bool {
	p := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(relPath), `\`, `/`))
	if p == "" {
		return true
	}
	segs := strings.Split(p, "/")
	if segs[0] == ".git" {
		return true
	}
	base := segs[len(segs)-1]
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return true
	}
	for _, suf := range []string{".pem", ".key", ".p12", ".pfx", ".jks", ".keystore", ".secret"} {
		if strings.HasSuffix(base, suf) {
			return true
		}
	}
	if strings.HasPrefix(base, "id_rsa") || strings.HasPrefix(base, "id_ed25519") {
		return true
	}
	if strings.Contains(base, "credential") || strings.Contains(base, "secret") {
		return true
	}
	switch base {
	case ".npmrc", ".netrc", ".pypirc":
		return true
	}
	if strings.HasPrefix(base, "service-account") && strings.HasSuffix(base, ".json") {
		return true
	}
	return false
}

func hasSkipDirSegment(rel string) bool {
	for _, seg := range strings.Split(rel, "/") {
		if skipCopyDir(seg) {
			return true
		}
	}
	return false
}

func isLockfile(rel string) bool {
	return lockfileNames[strings.ToLower(pathBase(rel))]
}

// buildDigest menyusun ringkasan kode (pohon direktori + isi file terpilih)
// untuk langkah AI, tanpa file rahasia/lockfile/binary, dibatasi jumlah &
// ukurannya.
func (s *Service) buildDigest(ctx context.Context, projectID, step string) (string, digestStats, error) {
	var stats digestStats
	folder, err := s.projects.GetFolder(ctx, projectID)
	if err != nil || folder == nil {
		return "", stats, err
	}
	root := folder.Path
	realRoot, rerr := fspath.ResolveReal(root)
	if rerr != nil {
		realRoot = filepath.Clean(root)
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT rel_path, size_bytes, language FROM file_index
		WHERE project_id = ? ORDER BY rel_path ASC`, projectID)
	if err != nil {
		return "", stats, err
	}
	var all []digestFileRow
	for rows.Next() {
		var f digestFileRow
		var rawRel string
		if err := rows.Scan(&rawRel, &f.size, &f.language); err != nil {
			rows.Close()
			return "", stats, err
		}
		f.rel = strings.ReplaceAll(rawRel, `\`, `/`)
		all = append(all, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", stats, err
	}

	var treeRows []digestFileRow
	for _, f := range all {
		if isDeniedSecretPath(f.rel) || hasSkipDirSegment(f.rel) || isLockfile(f.rel) {
			continue
		}
		treeRows = append(treeRows, f)
	}

	var b strings.Builder
	writeTree(&b, treeRows)
	b.WriteString("\n")

	type candidate struct {
		rel   string
		score int
	}
	var cands []candidate
	for _, f := range all {
		if isDeniedSecretPath(f.rel) || hasSkipDirSegment(f.rel) || isLockfile(f.rel) || f.size > maxDigestReadBytes {
			continue
		}
		if score, ok := digestCandidateScore(step, f.rel, f.language); ok {
			cands = append(cands, candidate{rel: f.rel, score: score})
		}
	}
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		return cands[i].rel < cands[j].rel
	})

	for _, c := range cands {
		if stats.Files >= maxDigestFiles || b.Len() >= maxDigestTotalBytes {
			break
		}
		content, ok := readDigestFile(root, realRoot, c.rel)
		if !ok {
			continue
		}
		truncated := false
		if len(content) > maxDigestFileBytes {
			content = trimToRuneBoundary(content, maxDigestFileBytes)
			truncated = true
		}
		var block strings.Builder
		block.WriteString("--- ")
		block.WriteString(c.rel)
		block.WriteString(" ---\n")
		block.WriteString(content)
		if truncated {
			block.WriteString("\n…[dipotong]")
		}
		block.WriteString("\n\n")
		if b.Len()+block.Len() > maxDigestTotalBytes {
			break
		}
		b.WriteString(block.String())
		stats.Files++
		if truncated {
			stats.Truncated++
		}
	}
	stats.Bytes = b.Len()
	return b.String(), stats, nil
}

func trimToRuneBoundary(s string, max int) string {
	if len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}

func writeTree(b *strings.Builder, files []digestFileRow) {
	b.WriteString("# Pohon direktori (maks 4 level)\n")
	seen := map[string]bool{}
	lines := 0
	for _, f := range files {
		segs := strings.Split(f.rel, "/")
		for depth := 0; depth < len(segs) && depth < maxTreeDepth; depth++ {
			if depth == len(segs)-1 {
				key := strings.Join(segs[:depth+1], "/")
				if seen[key] {
					break
				}
				seen[key] = true
				if lines >= maxTreeLines {
					return
				}
				b.WriteString(strings.Repeat("  ", depth) + segs[depth] + "\n")
				lines++
				break
			}
			dirKey := strings.Join(segs[:depth+1], "/") + "/"
			if seen[dirKey] {
				continue
			}
			seen[dirKey] = true
			if lines >= maxTreeLines {
				return
			}
			b.WriteString(strings.Repeat("  ", depth) + segs[depth] + "/\n")
			lines++
		}
	}
}

// readDigestFile membaca file rel dari workspace dengan pemeriksaan
// containment nyata (junction-aware), menolak symlink/non-regular/binary.
func readDigestFile(root, realRoot, rel string) (string, bool) {
	full := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Lstat(full)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return "", false
	}
	if info.Size() > maxDigestReadBytes {
		return "", false
	}
	real, err := fspath.ResolveReal(full)
	if err != nil || !pathInside(realRoot, real) {
		return "", false
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return "", false
	}
	if len(raw) > maxDigestReadBytes || !utf8.Valid(raw) || strings.IndexByte(string(raw), 0) >= 0 {
		return "", false
	}
	return string(raw), true
}

func pathInside(parent, child string) bool {
	if runtime.GOOS == "windows" {
		parent = strings.ToLower(filepath.Clean(parent))
		child = strings.ToLower(filepath.Clean(child))
	} else {
		parent = filepath.Clean(parent)
		child = filepath.Clean(child)
	}
	if child == parent {
		return true
	}
	if !strings.HasSuffix(parent, string(os.PathSeparator)) {
		parent += string(os.PathSeparator)
	}
	return strings.HasPrefix(child, parent)
}

func digestCandidateScore(step, rel, language string) (int, bool) {
	base := strings.ToLower(pathBase(rel))
	lowerRel := strings.ToLower(rel)
	depth := strings.Count(rel, "/")
	isManifest := manifestNames[base]
	isEntry := false
	for _, e := range stackEntryCandidates {
		if rel == e {
			isEntry = true
			break
		}
	}
	lang := strings.ToLower(strings.TrimSpace(language))
	_ = lang

	switch step {
	case StepIdea:
		switch {
		case strings.HasPrefix(base, "readme"):
			return 100, true
		case strings.HasPrefix(lowerRel, "docs/") && depth <= 1 && (base == "readme.md" || strings.HasSuffix(base, ".md")):
			return 80, true
		case isManifest:
			return 70, true
		case isEntry:
			return 60, true
		}
		return 0, false
	case StepArchDecisions, StepArchStructure, StepArchDB:
		switch {
		case isManifest:
			return 100, true
		case isEntry:
			return 90, true
		case base == "dockerfile" || base == "makefile" || strings.HasPrefix(base, "docker-compose"):
			return 80, true
		case (strings.HasSuffix(base, ".config.ts") || strings.HasSuffix(base, ".config.js") ||
			strings.HasPrefix(base, "tsconfig") || strings.HasPrefix(base, "vite.config") ||
			strings.HasPrefix(base, "next.config") || strings.HasPrefix(base, "webpack.config")) && depth <= 2:
			return 70, true
		case depth == 0 && strings.HasSuffix(base, ".json"):
			return 50, true
		case (strings.HasPrefix(base, "main.") || strings.HasPrefix(base, "index.") || strings.HasPrefix(base, "app.") || strings.HasPrefix(base, "server.")) && depth <= 2:
			return 60, true
		}
		return 0, false
	case StepDesign:
		switch {
		case base == "tailwind.config.js" || base == "tailwind.config.ts" || base == "tailwind.config.cjs":
			return 100, true
		case strings.HasSuffix(base, ".css") || strings.HasSuffix(base, ".scss") || strings.HasSuffix(base, ".sass") ||
			strings.HasSuffix(base, ".less") || strings.HasSuffix(base, ".styl"):
			score := 80
			if strings.Contains(lowerRel, "token") || strings.Contains(lowerRel, "theme") || strings.Contains(lowerRel, "variable") || strings.Contains(lowerRel, "style") {
				score = 95
			}
			return score, true
		case strings.Contains(base, "token") || strings.Contains(base, "theme") || strings.Contains(base, "design"):
			return 90, true
		}
		return 0, false
	case StepUIUX:
		switch {
		case strings.HasPrefix(lowerRel, "src/router") || strings.Contains(lowerRel, "/router/") || strings.Contains(lowerRel, "/routes/") || base == "routes.ts" || base == "routes.js" || base == "router.ts" || base == "router.js":
			return 100, true
		case strings.Contains(lowerRel, "/views/") || strings.Contains(lowerRel, "/pages/") || strings.Contains(lowerRel, "/templates/") || strings.Contains(lowerRel, "/components/"):
			return 80, true
		case strings.HasSuffix(base, ".vue") || strings.HasSuffix(base, ".jsx") || strings.HasSuffix(base, ".tsx") ||
			strings.HasSuffix(base, ".svelte") || strings.HasSuffix(base, ".astro") || strings.HasSuffix(base, ".blade.php") ||
			strings.HasSuffix(base, ".html"):
			return 70, true
		}
		return 0, false
	case StepBackend:
		switch {
		case strings.Contains(lowerRel, "/routes/") || strings.Contains(lowerRel, "/controllers/") ||
			strings.Contains(lowerRel, "/handlers/") || strings.Contains(lowerRel, "/api/") ||
			strings.Contains(lowerRel, "/models/") || strings.Contains(lowerRel, "/migrations/") ||
			strings.Contains(lowerRel, "/schemas/") || strings.Contains(lowerRel, "/services/") ||
			strings.Contains(lowerRel, "/middleware/") || strings.HasPrefix(lowerRel, "migrations/"):
			return 90, true
		case strings.HasSuffix(base, ".sql") || base == "schema.prisma" || base == "models.py" || base == "urls.py":
			return 100, true
		case base == "routes.go" || base == "router.go" || base == "routes.ts" || base == "routes.js" ||
			base == "server.go" || base == "server.ts" || base == "server.js" || base == "app.py" || isEntry:
			return 85, true
		}
		return 0, false
	}
	return 0, false
}
