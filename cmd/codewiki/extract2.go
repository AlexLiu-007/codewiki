package main

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type routeRule struct {
	re      *regexp.Regexp
	method  int
	pathAt  int
	handler int
	method0 string
	frame   string
}

var routeRules = []routeRule{

	{re: regexp.MustCompile(`HandleFunc\(\s*"([^"]+)"\s*,\s*(?:handle\w+|[A-Za-z_]\w*)`), pathAt: 1, handler: 2, method0: "ANY", frame: "net/http"},
	{re: regexp.MustCompile(`HandleFunc\(\s*"([^"]+)"`), pathAt: 1, method0: "ANY", frame: "net/http"},
	{re: regexp.MustCompile(`\.(GET|POST|PUT|PATCH|DELETE)\(\s*"([^"]+)"\s*,\s*(\w+)`), method: 1, pathAt: 2, handler: 3, frame: "http-router"},

	{re: regexp.MustCompile(`@\w*\.route\(\s*["']([^"']+)["'](?:.*methods\s*=\s*\[([^\]]+)\])?`), pathAt: 1, method: 2, frame: "flask"},
	{re: regexp.MustCompile(`@\w*\.(get|post|put|patch|delete)\(\s*["']([^"']+)["']`), method: 1, pathAt: 2, frame: "fastapi"},

	{re: regexp.MustCompile(`\b(?:app|router|server)\.(get|post|put|patch|delete|all)\(\s*['"]([^'"]+)['"]`), method: 1, pathAt: 2, frame: "express"},

	{re: regexp.MustCompile(`@(Get|Post|Put|Patch|Delete)Mapping\(\s*(?:value\s*=\s*)?["']([^"']+)["']`), method: 1, pathAt: 2, frame: "spring"},
	{re: regexp.MustCompile(`@RequestMapping\(\s*(?:value\s*=\s*)?["']([^"']+)["']`), pathAt: 1, method0: "ANY", frame: "spring"},

	{re: regexp.MustCompile(`\.route\(\s*"([^"]+)"\s*,\s*(?:get|post|put|delete|patch)\(`), pathAt: 1, method0: "ANY", frame: "axum"},
	{re: regexp.MustCompile(`#\[(get|post|put|delete|patch)\(\s*"([^"]+)"`), method: 1, pathAt: 2, frame: "actix"},
}

var reFuncDefAfter = regexp.MustCompile(`^\s*(?:async\s+)?def\s+(\w+)`)

func extractRoutes(file FileFact, src []byte, module string) []Route {
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var out []Route
	for i, ln := range lines {
		for _, r := range routeRules {
			m := r.re.FindStringSubmatch(ln)
			if m == nil {
				continue
			}
			method := r.method0
			if r.method > 0 && r.method < len(m) && m[r.method] != "" {
				method = strings.ToUpper(strings.TrimSpace(m[r.method]))
			}
			p := ""
			if r.pathAt < len(m) {
				p = m[r.pathAt]
			}
			if p == "" || !strings.HasPrefix(p, "/") {
				continue
			}
			handler := ""
			if r.handler > 0 && r.handler < len(m) {
				handler = m[r.handler]
			}

			if handler == "func" || handler == "function" || handler == "async" {
				handler = ""
			}

			if handler == "" {
				for j := i + 1; j < len(lines) && j <= i+3; j++ {
					if hm := reFuncDefAfter.FindStringSubmatch(lines[j]); hm != nil {
						handler = hm[1]
						break
					}
				}
			}

			methods := []string{method}
			if r.frame == "flask" && r.method > 0 && r.method < len(m) && m[r.method] != "" {
				methods = nil
				for _, part := range strings.Split(m[r.method], ",") {
					v := strings.ToUpper(strings.Trim(strings.TrimSpace(part), `"'`))
					if v != "" {
						methods = append(methods, v)
					}
				}
			}
			for _, mm := range methods {

				if mm == "ANY" && file.Language == "Go" {
					if inferred := refineMethod(lines, i); inferred != "" {
						mm = inferred
					}
				}
				out = append(out, Route{
					Method: mm, Path: normalizePath(p), Framework: r.frame,
					Handler: handler, File: file.Path, Line: i + 1, Module: module,
				})
			}
			break
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Method < out[j].Method
	})
	return out
}

func refineMethod(lines []string, lineIdx int) string {
	if lineIdx < 0 || lineIdx >= len(lines) {
		return ""
	}

	endLine := findBraceEnd(lines, lineIdx)
	end := endLine - 1
	if end > lineIdx+120 {
		end = lineIdx + 120
	}
	if end > len(lines) {
		end = len(lines)
	}
	if end <= lineIdx {
		return ""
	}
	body := strings.Join(lines[lineIdx:end], "\n")
	var found []string
	for _, mm := range []struct {
		re   *regexp.Regexp
		name string
	}{
		{regexp.MustCompile(`Method(?:Get|GET)`), "GET"},
		{regexp.MustCompile(`Method(?:Post|POST)`), "POST"},
		{regexp.MustCompile(`Method(?:Put|PUT)`), "PUT"},
		{regexp.MustCompile(`Method(?:Patch|PATCH)`), "PATCH"},
		{regexp.MustCompile(`Method(?:Delete|DELETE)`), "DELETE"},
	} {
		if mm.re.MatchString(body) {
			found = append(found, mm.name)
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	return ""
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func normalizePath(p string) string {
	p = strings.ReplaceAll(p, "<int:", "{")
	p = strings.ReplaceAll(p, "<", "{")
	p = strings.ReplaceAll(p, ">", "}")
	p = regexp.MustCompile(`:(\w+)`).ReplaceAllString(p, "{$1}")
	return p
}

var configRules = []struct {
	re   *regexp.Regexp
	src  string
	name int
	def  int
}{
	{regexp.MustCompile(`os\.Getenv\(\s*"([A-Za-z_][A-Za-z0-9_]*)"\s*\)`), "env", 1, 0},
	{regexp.MustCompile(`os\.LookupEnv\(\s*"([A-Za-z_][A-Za-z0-9_]*)"\s*\)`), "env", 1, 0},
	{regexp.MustCompile(`os\.environ\.get\(\s*["']([A-Za-z_][A-Za-z0-9_]*)["']\s*,\s*["']([^"']*)["']`), "env", 1, 2},
	{regexp.MustCompile(`os\.environ\[\s*["']([A-Za-z_][A-Za-z0-9_]*)["']\s*\]`), "env", 1, 0},
	{regexp.MustCompile(`os\.getenv\(\s*["']([A-Za-z_][A-Za-z0-9_]*)["']`), "env", 1, 0},
	{regexp.MustCompile(`process\.env\.([A-Za-z_][A-Za-z0-9_]*)`), "env", 1, 0},
	{regexp.MustCompile(`process\.env\[\s*['"]([A-Za-z_][A-Za-z0-9_]*)['"]\s*\]`), "env", 1, 0},
	{regexp.MustCompile(`std::env::var\(\s*"([A-Za-z_][A-Za-z0-9_]*)"`), "env", 1, 0},
	{regexp.MustCompile(`\$ENV\{['"]?([A-Za-z_][A-Za-z0-9_]*)`), "env", 1, 0},
	{regexp.MustCompile(`(?:getenv|env)\(\s*['"]([A-Za-z_][A-Za-z0-9_]*)['"]`), "env", 1, 0},
}

var reDotenvLine = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$`)
var reK8sEnv = regexp.MustCompile(`^\s*-\s*name:\s*([A-Za-z_][A-Za-z0-9_]*)\s*$`)

func extractConfig(file FileFact, src []byte, module string) []ConfigItem {
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var out []ConfigItem
	seen := map[string]bool{}

	if file.Language == "Dotenv" {
		for i, ln := range lines {
			if m := reDotenvLine.FindStringSubmatch(ln); m != nil {
				name := m[1]
				if seen[name] {
					continue
				}
				seen[name] = true
				out = append(out, ConfigItem{
					Name: name, Source: "envfile", File: file.Path, Line: i + 1,
					Default: redact(strings.TrimSpace(m[2])), Module: module,
				})
			}
		}
		return out
	}

	if isCodeLang(file.Language) {
		for i, ln := range lines {
			for _, r := range configRules {
				m := r.re.FindStringSubmatch(ln)
				if m == nil {
					continue
				}
				name := m[r.name]
				if seen[name] {
					continue
				}
				seen[name] = true
				item := ConfigItem{Name: name, Source: r.src, File: file.Path, Line: i + 1, Module: module}
				if r.def > 0 && r.def < len(m) {
					item.Default = m[r.def]
				}
				out = append(out, item)
				break
			}
		}
	}

	if file.Language == "YAML" {
		for i, ln := range lines {
			if m := reK8sEnv.FindStringSubmatch(ln); m != nil {
				name := m[1]
				if seen[name] {
					continue
				}
				seen[name] = true
				out = append(out, ConfigItem{Name: name, Source: "k8s", File: file.Path, Line: i + 1, Module: module})
			}
		}
	}
	return out
}

func extractSQLTables(file FileFact, lines []string, module string) []Table {
	var out []Table
	for i, ln := range lines {
		if m := reCreateTable.FindStringSubmatch(ln); m != nil {
			t := Table{Name: m[1], Source: "sql", File: file.Path, Line: i + 1, Module: module}

			for j := i + 1; j < len(lines) && j < i+200; j++ {
				l := lines[j]
				if strings.Contains(l, ");") || strings.HasPrefix(strings.TrimSpace(l), ")") {
					break
				}
				if cm := reSQLCol.FindStringSubmatch(l); cm != nil {
					col := cm[1]
					switch strings.ToUpper(col) {
					case "PRIMARY", "FOREIGN", "UNIQUE", "CONSTRAINT", "CHECK", "INDEX", "KEY", "CREATE", "ALTER":
					default:
						t.Columns = append(t.Columns, col)
					}
				}
			}
			out = append(out, t)
			continue
		}
		if m := reAlterTable.FindStringSubmatch(ln); m != nil {
			out = append(out, Table{Name: m[1], Source: "sql-alter", File: file.Path, Line: i + 1, Module: module})
		}
	}
	return out
}

func redact(v string) string {
	low := strings.ToLower(v)
	for _, hint := range []string{"secret", "password", "passwd", "token", "api_key", "apikey", "private", "credential"} {
		if strings.Contains(low, hint) {
			return "<redacted>"
		}
	}
	if len(v) > 40 && !strings.Contains(v, "://") {
		return "<redacted>"
	}
	return v
}

var reCreateTable = regexp.MustCompile(`(?i)CREATE\s+TABLE\s+(?:IF\s+NOT\s+EXISTS\s+)?["` + "`" + `\[]?([\w.]+)`)
var reAlterTable = regexp.MustCompile(`(?i)ALTER\s+TABLE\s+["` + "`" + `\[]?([\w.]+)`)
var rePyTable = regexp.MustCompile(`__tablename__\s*=\s*["']([\w]+)["']`)
var reSQLAlchemyCol = regexp.MustCompile(`^\s*(\w+)\s*=\s*(?:db\.)?Column\(`)
var rePrismaModel = regexp.MustCompile(`^\s*model\s+(\w+)\s*\{`)
var reGoStructTagTable = regexp.MustCompile("`[^`]*?(?:gorm|db):\"[^\"]*\"")

var reSQLCol = regexp.MustCompile(`(?i)^\s*["` + "`" + `]?(\w+)["` + "`" + `]?\s+(?:SERIAL|BIGSERIAL|INT|INTEGER|BIGINT|SMALLINT|VARCHAR|CHAR|TEXT|BOOLEAN|BOOL|TIMESTAMP|TIMESTAMPTZ|DATE|TIME|NUMERIC|DECIMAL|REAL|DOUBLE|JSONB?|UUID|BYTEA|BLOB)`)
var rePrismaField = regexp.MustCompile(`^\s*(\w+)\s+(?:String|Int|BigInt|Boolean|DateTime|Float|Decimal|Json|Bytes)`)

func extractTables(file FileFact, src []byte, module string) []Table {
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var out []Table

	switch {
	case file.Language == "SQL":
		out = append(out, extractSQLTables(file, lines, module)...)
	case file.Language == "Python":
		for i, ln := range lines {
			if m := rePyTable.FindStringSubmatch(ln); m != nil {
				t := Table{Name: m[1], Source: "orm", File: file.Path, Line: i + 1, Module: module}

				for j := i + 1; j < len(lines) && j < i+120; j++ {
					if strings.TrimSpace(lines[j]) == "" {
						continue
					}
					if indentOf(lines[j]) == 0 && strings.TrimSpace(lines[j]) != "" {
						break
					}
					if cm := reSQLAlchemyCol.FindStringSubmatch(lines[j]); cm != nil {
						t.Columns = append(t.Columns, cm[1])
					}
				}
				out = append(out, t)
			}
		}

		out = append(out, extractSQLTables(file, lines, module)...)
	case file.Language == "Go":

		for i, ln := range lines {
			if declRules["Go"][2].re.MatchString(ln) {
				m := declRules["Go"][2].re.FindStringSubmatch(ln)
				name := m[1]
				end := findBraceEnd(lines, i)
				var cols []string
				hasTag := false
				for j := i + 1; j < end && j < len(lines); j++ {
					if reGoStructTagTable.MatchString(lines[j]) {
						hasTag = true
					}
					if fm := regexp.MustCompile(`^\s*(\w+)\s+[\w\.\*\[\]]+\s*` + "`" + `(?:json|db|gorm):`).FindStringSubmatch(lines[j]); fm != nil {
						cols = append(cols, fm[1])
					}
				}
				if hasTag && len(cols) > 0 {
					out = append(out, Table{Name: pluralize(snake(name)), Source: "struct", File: file.Path, Line: i + 1, Columns: cols, Module: module})
				}
			}
		}
	}

	if filepath.Ext(file.Path) == ".prisma" || file.Language == "GraphQL" {
		for i, ln := range lines {
			if m := rePrismaModel.FindStringSubmatch(ln); m != nil {
				t := Table{Name: m[1], Source: "prisma", File: file.Path, Line: i + 1, Module: module}
				for j := i + 1; j < len(lines) && j < i+120; j++ {
					if strings.Contains(lines[j], "}") {
						break
					}
					if fm := rePrismaField.FindStringSubmatch(lines[j]); fm != nil {
						t.Columns = append(t.Columns, fm[1])
					}
				}
				out = append(out, t)
			}
		}
	}

	for i := range out {
		out[i].Name = canonicalTableName(out[i].Name)
	}
	return out
}

func canonicalTableName(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	return snake(s)
}

func pluralize(s string) string {
	if s == "" {
		return s
	}
	if strings.HasSuffix(s, "s") || strings.HasSuffix(s, "data") {
		return s
	}
	switch {
	case strings.HasSuffix(s, "y") && len(s) > 1 && !isVowel(rune(s[len(s)-2])):
		return s[:len(s)-1] + "ies"
	case strings.HasSuffix(s, "ch"), strings.HasSuffix(s, "sh"), strings.HasSuffix(s, "x"), strings.HasSuffix(s, "z"):
		return s + "es"
	}
	return s + "s"
}

func isVowel(r rune) bool {
	switch r {
	case 'a', 'e', 'i', 'o', 'u':
		return true
	}
	return false
}

var reUpperRun = regexp.MustCompile(`([a-z0-9])([A-Z])`)

func snake(s string) string {
	return strings.ToLower(reUpperRun.ReplaceAllString(s, "${1}_${2}"))
}

func extractDeps(root string, files []FileFact) []DepGroup {
	var out []DepGroup
	for _, f := range files {
		base := strings.ToLower(filepath.Base(f.Path))
		switch base {
		case "go.mod":
			if g, ok := parseGoMod(root, f); ok {
				out = append(out, g)
			}
		case "package.json":
			if g, ok := parsePackageJSON(root, f); ok {
				out = append(out, g)
			}
		case "requirements.txt":
			if g, ok := parseRequirements(root, f); ok {
				out = append(out, g)
			}
		case "pyproject.toml":
			if g, ok := parsePyproject(root, f); ok {
				out = append(out, g)
			}
		case "cargo.toml":
			if g, ok := parseCargo(root, f); ok {
				out = append(out, g)
			}
		case "pom.xml":
			if g, ok := parsePom(root, f); ok {
				out = append(out, g)
			}
		}
	}
	return out
}
