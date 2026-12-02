package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var skipDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true,
	"node_modules": true, "vendor": true, "bower_components": true,
	"__pycache__": true, ".venv": true, "venv": true, "env": true,
	"site-packages": true, "dist-packages": true, "__pypackages__": true,
	".mypy_cache": true, ".pytest_cache": true, ".ruff_cache": true, ".tox": true, ".nox": true,
	"target": true, "dist": true, "build": true, "out": true,
	".next": true, ".nuxt": true, ".svelte-kit": true, ".turbo": true, ".parcel-cache": true,
	".idea": true, ".vscode": true, ".gradle": true,
	"bin": true, "obj": true, "Pods": true, "DerivedData": true,
	"coverage": true, ".terraform": true, ".serverless": true,
	"third_party": true, "thirdparty": true, "3rdparty": true, "external": true,
	"extern": true, "deps": true, "vendored": true,
	".codewiki": true, ".zread": true, ".agents": true, ".codewhale": true,
	"docs": true, "doc": true,
}

var langByExt = map[string]string{
	".go": "Go", ".py": "Python", ".ts": "TypeScript", ".tsx": "TypeScript",
	".js": "JavaScript", ".jsx": "JavaScript", ".mjs": "JavaScript", ".cjs": "JavaScript",
	".rs": "Rust", ".java": "Java", ".kt": "Kotlin", ".scala": "Scala",
	".rb": "Ruby", ".php": "PHP", ".cs": "C#", ".fs": "F#",
	".c": "C", ".h": "C", ".cc": "C++", ".cpp": "C++", ".hpp": "C++",
	".swift": "Swift", ".m": "Objective-C", ".mm": "Objective-C",
	".sh": "Shell", ".bash": "Shell", ".ps1": "PowerShell",
	".sql": "SQL", ".proto": "Protobuf", ".graphql": "GraphQL", ".gql": "GraphQL",
	".vue": "Vue", ".svelte": "Svelte", ".dart": "Dart", ".ex": "Elixir", ".exs": "Elixir",
	".lua": "Lua", ".zig": "Zig", ".nim": "Nim", ".clj": "Clojure",
}

var otherExt = map[string]string{
	".sql": "SQL", ".md": "Markdown", ".yaml": "YAML", ".yml": "YAML",
	".toml": "TOML", ".json": "JSON", ".env": "Dotenv", ".ini": "INI",
	".xml": "XML", ".conf": "Config", ".tf": "Terraform",
}

var manifestNames = map[string]string{
	"go.mod": "Go", "go.sum": "Go",
	"requirements.txt": "Python", "requirements-dev.txt": "Python",
	"pyproject.toml": "TOML", "setup.py": "Python", "setup.cfg": "INI",
	"pipfile": "TOML", "poetry.lock": "TOML",
	"package.json": "JSON", "package-lock.json": "JSON",
	"pnpm-lock.yaml": "YAML", "yarn.lock": "Config", "tsconfig.json": "JSON",
	"cargo.toml": "TOML", "cargo.lock": "TOML",
	"pom.xml": "XML", "build.gradle": "Config", "build.gradle.kts": "Config",
	"composer.json": "JSON", "gemfile": "Config", "gemfile.lock": "Config",
	"docker-compose.yml": "YAML", "docker-compose.yaml": "YAML",
	"makefile": "Config", "procfile": "Config",
}

func detectLang(path string) (string, bool) {
	base := filepath.Base(path)
	low := strings.ToLower(base)
	if l, ok := manifestNames[low]; ok {
		return l, true
	}

	switch low {
	case ".env", ".env.example", ".env.local", ".env.sample", ".env.template":
		return "Dotenv", true
	}
	if strings.HasPrefix(low, "dockerfile.") {
		return "Config", true
	}
	ext := strings.ToLower(filepath.Ext(path))
	if l, ok := langByExt[ext]; ok {
		return l, true
	}
	if l, ok := otherExt[ext]; ok {
		return l, true
	}
	return "", false
}

func isCodeLang(l string) bool {
	switch l {
	case "SQL", "Markdown", "YAML", "TOML", "JSON", "Dotenv", "INI", "XML", "Config", "Terraform", "Shell", "PowerShell":
		return false
	}
	return true
}

func isManifest(path string) bool {
	switch strings.ToLower(filepath.Base(path)) {
	case "go.mod", "package.json", "requirements.txt", "requirements-dev.txt",
		"pyproject.toml", "cargo.toml", "pom.xml":
		return true
	}
	return false
}

func walkRepo(root string) ([]FileFact, []string, error) {
	var files []FileFact
	var skipped []string
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, nil, err
	}

	if list, ok := gitTrackedFiles(abs); ok {
		for _, rel := range list {
			if shouldSkipPath(rel) {
				skipped = append(skipped, rel)
				continue
			}
			ff, ok := readFileFact(abs, rel)
			if !ok {
				continue
			}
			files = append(files, ff)
		}
		sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
		return files, skipped, nil
	}

	err = filepath.WalkDir(abs, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			skipped = append(skipped, p)
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != abs && (skipDirs[name] || strings.HasPrefix(name, ".") && name != ".env.example") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, rerr := filepath.Rel(abs, p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if shouldSkipPath(rel) {
			skipped = append(skipped, rel)
			return nil
		}
		ff, ok := readFileFact(abs, rel)
		if !ok {
			return nil
		}
		files = append(files, ff)
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, skipped, err
}

func gitTrackedFiles(root string) ([]string, bool) {
	out, err := gitOut(root, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return nil, false
	}
	var list []string
	for _, p := range strings.Split(out, "\x00") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		list = append(list, filepath.ToSlash(p))
	}
	if len(list) == 0 {
		return nil, false
	}
	return list, true
}

func shouldSkipPath(rel string) bool {
	segs := strings.Split(rel, "/")
	for i, s := range segs {
		if i == len(segs)-1 {
			break
		}
		if skipDirs[s] {
			return true
		}
		if strings.HasPrefix(s, ".") && s != ".env.example" {
			return true
		}
	}
	return isVendoredFile(segs[len(segs)-1])
}

func isVendoredFile(name string) bool {
	low := strings.ToLower(name)
	for _, suf := range []string{
		".min.js", ".min.css", ".bundle.js", ".chunk.js",
		"_pb2.py", "_pb2_grpc.py", ".pb.go", ".pb.gw.go",
		".g.dart", ".freezed.dart", ".generated.ts", ".generated.go",
	} {
		if strings.HasSuffix(low, suf) {
			return true
		}
	}
	return false
}

func readFileFact(abs, rel string) (FileFact, bool) {
	lang, ok := detectLang(rel)
	if !ok {
		return FileFact{}, false
	}
	full := filepath.Join(abs, filepath.FromSlash(rel))
	info, err := os.Stat(full)
	if err != nil || !info.Mode().IsRegular() {
		return FileFact{}, false
	}
	if info.Size() > 2<<20 {
		return FileFact{}, false
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return FileFact{}, false
	}
	sum := sha256.Sum256(data)
	lines, code := countLines(data, lang)
	return FileFact{
		Path:      rel,
		Language:  lang,
		Lines:     lines,
		CodeLines: code,
		Bytes:     info.Size(),
		SHA:       hex.EncodeToString(sum[:])[:16],
	}, true
}

func countLines(data []byte, lang string) (int, int) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if text == "" {
		return 0, 0
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	total := len(lines)
	code := 0
	inBlock := false
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		if inBlock {
			if idx := strings.Index(t, "*/"); idx >= 0 {
				inBlock = false
				if strings.TrimSpace(t[idx+2:]) != "" {
					code++
				}
			}
			continue
		}

		if strings.HasPrefix(t, "/*") {
			if !strings.Contains(t[2:], "*/") {
				inBlock = true
			}
			continue
		}
		if strings.HasPrefix(t, `"""`) || strings.HasPrefix(t, `'''`) {
			q := t[:3]
			if !strings.Contains(t[3:], q) {
				inBlock = true
			}
			continue
		}
		if strings.HasPrefix(t, "//") || strings.HasPrefix(t, "#") && lang != "C" && lang != "C++" {
			continue
		}
		code++
	}
	return total, code
}

func langStats(files []FileFact) []LangStat {
	agg := map[string]*LangStat{}
	for _, f := range files {
		s, ok := agg[f.Language]
		if !ok {
			s = &LangStat{Language: f.Language}
			agg[f.Language] = s
		}
		s.Files++
		s.Lines += f.Lines
		s.Code += f.CodeLines
	}
	out := make([]LangStat, 0, len(agg))
	for _, s := range agg {
		out = append(out, *s)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Code != out[j].Code {
			return out[i].Code > out[j].Code
		}
		return out[i].Language < out[j].Language
	})
	return out
}
