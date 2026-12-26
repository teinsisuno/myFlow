package convert

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Manifest yang dibaca untuk deteksi stack (deterministik, tanpa AI).
var manifestNames = map[string]bool{
	"package.json": true, "go.mod": true, "composer.json": true, "requirements.txt": true,
	"pyproject.toml": true, "Cargo.toml": true, "pubspec.yaml": true, "Gemfile": true,
	"pom.xml": true, "build.gradle": true, "build.gradle.kts": true,
}

var stackEntryCandidates = []string{
	"main.go", "src/main.ts", "src/main.tsx", "src/main.js", "src/index.ts", "src/index.js",
	"server.ts", "server.js", "app.py", "main.py", "manage.py", "public/index.php",
	"index.php", "artisan", "cmd/main.go",
}

var stackPackageManagers = []struct {
	file string
	name string
}{
	{"package-lock.json", "npm"}, {"pnpm-lock.yaml", "pnpm"}, {"yarn.lock", "yarn"},
	{"bun.lockb", "bun"}, {"go.mod", "go modules"}, {"composer.lock", "composer"},
	{"requirements.txt", "pip"}, {"pyproject.toml", "pip"}, {"poetry.lock", "poetry"},
	{"Cargo.lock", "cargo"}, {"pubspec.lock", "pub"}, {"pom.xml", "maven"},
	{"build.gradle", "gradle"}, {"build.gradle.kts", "gradle"},
}

// detectStack membaca file_index + manifest untuk merangkum bahasa, framework,
// package manager, entry point, dan database. Tidak pernah memanggil AI.
func (s *Service) detectStack(ctx context.Context, projectID string) (map[string]any, error) {
	type langRow struct {
		name  string
		files int
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT language, COUNT(*) FROM file_index
		WHERE project_id = ? AND language <> '' GROUP BY language`, projectID)
	if err != nil {
		return nil, err
	}
	var langs []langRow
	totalFiles := 0
	for rows.Next() {
		var l langRow
		if err := rows.Scan(&l.name, &l.files); err != nil {
			rows.Close()
			return nil, err
		}
		langs = append(langs, l)
		totalFiles += l.files
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(langs, func(i, j int) bool {
		if langs[i].files != langs[j].files {
			return langs[i].files > langs[j].files
		}
		return langs[i].name < langs[j].name
	})
	languageList := make([]map[string]any, 0, len(langs))
	for _, l := range langs {
		languageList = append(languageList, map[string]any{"name": l.name, "files": l.files})
	}

	pathSet := map[string]bool{}
	prows, err := s.db.QueryContext(ctx, `SELECT rel_path FROM file_index WHERE project_id = ?`, projectID)
	if err != nil {
		return nil, err
	}
	for prows.Next() {
		var rel string
		if err := prows.Scan(&rel); err != nil {
			prows.Close()
			return nil, err
		}
		pathSet[strings.ReplaceAll(rel, `\`, `/`)] = true
	}
	prows.Close()
	if err := prows.Err(); err != nil {
		return nil, err
	}

	folder, err := s.projects.GetFolder(ctx, projectID)
	if err != nil {
		return nil, err
	}
	frameworks := map[string]bool{}
	databases := map[string]bool{}
	managers := map[string]bool{}
	entryFiles := []string{}

	if folder != nil {
		root := folder.Path
		for cand := range pathSet {
			base := pathBase(cand)
			if manifestNames[base] {
				detectFromManifest(root, cand, base, frameworks, databases)
			}
		}
		for _, pm := range stackPackageManagers {
			for rel := range pathSet {
				if pathBase(rel) == pm.file {
					managers[pm.name] = true
					break
				}
			}
		}
		for _, cand := range stackEntryCandidates {
			if pathSet[cand] {
				entryFiles = append(entryFiles, cand)
				if len(entryFiles) >= 10 {
					break
				}
			}
		}
	}

	return map[string]any{
		"languages":       languageList,
		"frameworks":      sortedKeys(frameworks),
		"packageManagers": sortedKeys(managers),
		"databases":       sortedKeys(databases),
		"entryFiles":      entryFiles,
		"fileCount":       totalFiles,
	}, nil
}

func pathBase(rel string) string {
	if i := strings.LastIndexByte(rel, '/'); i >= 0 {
		return rel[i+1:]
	}
	return rel
}

func detectFromManifest(root, rel, base string, frameworks, databases map[string]bool) {
	raw := readManifestText(root, rel, 512*1024)
	if raw == "" {
		return
	}
	switch base {
	case "package.json":
		var pkg struct {
			Dependencies    map[string]string `json:"dependencies"`
			DevDependencies map[string]string `json:"devDependencies"`
		}
		if json.Unmarshal([]byte(raw), &pkg) != nil {
			return
		}
		deps := map[string]bool{}
		for k := range pkg.Dependencies {
			deps[k] = true
		}
		for k := range pkg.DevDependencies {
			deps[k] = true
		}
		jsFrameworks := map[string]string{
			"react": "React", "vue": "Vue", "next": "Next.js", "nuxt": "Nuxt",
			"svelte": "Svelte", "@angular/core": "Angular", "vite": "Vite",
			"express": "Express", "fastify": "Fastify", "@nestjs/core": "NestJS",
			"tailwindcss": "Tailwind CSS", "astro": "Astro", "electron": "Electron",
		}
		for dep, name := range jsFrameworks {
			if deps[dep] {
				frameworks[name] = true
			}
		}
		if deps["prisma"] || deps["@prisma/client"] {
			frameworks["Prisma"] = true
			databases["Prisma"] = true
		}
		if deps["sqlite3"] || deps["better-sqlite3"] || deps["sql.js"] {
			databases["SQLite"] = true
		}
		if deps["pg"] || deps["postgres"] {
			databases["PostgreSQL"] = true
		}
		if deps["mysql2"] || deps["mysql"] {
			databases["MySQL"] = true
		}
		if deps["mongoose"] || deps["mongodb"] {
			databases["MongoDB"] = true
		}
		if deps["drizzle-orm"] {
			frameworks["Drizzle ORM"] = true
		}
	case "go.mod":
		goFrameworks := map[string]string{
			"github.com/gin-gonic/gin": "Gin", "github.com/labstack/echo": "Echo",
			"github.com/gofiber/fiber": "Fiber", "github.com/go-chi/chi": "chi",
			"gorm.io/gorm": "GORM", "github.com/wailsapp/wails": "Wails",
			"github.com/jackc/pgx": "pgx", "github.com/jmoiron/sqlx": "sqlx",
		}
		for mod, name := range goFrameworks {
			if strings.Contains(raw, mod) {
				frameworks[name] = true
			}
		}
		if strings.Contains(raw, "modernc.org/sqlite") || strings.Contains(raw, "github.com/mattn/go-sqlite3") {
			databases["SQLite"] = true
		}
	case "composer.json":
		lower := strings.ToLower(raw)
		if strings.Contains(lower, "laravel/framework") {
			frameworks["Laravel"] = true
		}
		if strings.Contains(lower, "symfony/") {
			frameworks["Symfony"] = true
		}
	case "requirements.txt", "pyproject.toml":
		lower := strings.ToLower(raw)
		for _, fw := range []struct{ needle, name string }{
			{"django", "Django"}, {"flask", "Flask"}, {"fastapi", "FastAPI"},
		} {
			if strings.Contains(lower, fw.needle) {
				frameworks[fw.name] = true
			}
		}
	case "Cargo.toml":
		for _, fw := range []struct{ needle, name string }{
			{"actix-web", "Actix"}, {"axum", "Axum"}, {"rocket", "Rocket"},
		} {
			if strings.Contains(raw, fw.needle) {
				frameworks[fw.name] = true
			}
		}
	case "pubspec.yaml":
		if strings.Contains(raw, "flutter") {
			frameworks["Flutter"] = true
		}
	case "pom.xml", "build.gradle", "build.gradle.kts":
		if strings.Contains(strings.ToLower(raw), "spring-boot") {
			frameworks["Spring Boot"] = true
		}
	}
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func readManifestText(root, rel string, maxBytes int64) string {
	full := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxBytes {
		return ""
	}
	raw, err := os.ReadFile(full)
	if err != nil {
		return ""
	}
	return string(raw)
}
