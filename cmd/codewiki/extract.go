package main

import (
	"regexp"
	"sort"
	"strings"
)

type declRule struct {
	re     *regexp.Regexp
	kind   string
	nameAt int
	recvAt int
	style  string
}

var declRules = map[string][]declRule{
	"Go": {
		{regexp.MustCompile(`^func\s+\((\w+)\s+\*?(\w+)\)\s+(\w+)\s*\(`), "method", 3, 2, "brace"},
		{regexp.MustCompile(`^func\s+(\w+)\s*\(`), "function", 1, 0, "brace"},
		{regexp.MustCompile(`^type\s+(\w+)\s+struct\b`), "struct", 1, 0, "brace"},
		{regexp.MustCompile(`^type\s+(\w+)\s+interface\b`), "interface", 1, 0, "brace"},
		{regexp.MustCompile(`^type\s+(\w+)\s+`), "type", 1, 0, "single"},
		{regexp.MustCompile(`^const\s+(\w+)\s*=`), "const", 1, 0, "single"},
	},
	"Python": {
		{regexp.MustCompile(`^class\s+(\w+)\s*[\(:]`), "class", 1, 0, "indent"},
		{regexp.MustCompile(`^(\s*)async\s+def\s+(\w+)\s*\(`), "function", 2, 0, "indent"},
		{regexp.MustCompile(`^(\s*)def\s+(\w+)\s*\(`), "function", 2, 0, "indent"},
	},
	"TypeScript": {
		{regexp.MustCompile(`^\s*export\s+default\s+class\s+(\w+)`), "class", 1, 0, "brace"},
		{regexp.MustCompile(`^\s*(?:export\s+)?(?:abstract\s+)?class\s+(\w+)`), "class", 1, 0, "brace"},
		{regexp.MustCompile(`^\s*(?:export\s+)?interface\s+(\w+)`), "interface", 1, 0, "brace"},
		{regexp.MustCompile(`^\s*(?:export\s+)?type\s+(\w+)\s*=`), "type", 1, 0, "single"},
		{regexp.MustCompile(`^\s*(?:export\s+)?(?:async\s+)?function\s+(\w+)`), "function", 1, 0, "brace"},
		{regexp.MustCompile(`^\s*(?:export\s+)?(?:const|let|var)\s+(\w+)\s*(?::[^=]+)?=\s*(?:async\s*)?\(`), "function", 1, 0, "brace"},
		{regexp.MustCompile(`^\s*(?:export\s+)?(?:const|let|var)\s+(\w+)\s*=`), "var", 1, 0, "single"},
	},
	"Rust": {
		{regexp.MustCompile(`^\s*(?:pub\s+)?(?:async\s+)?fn\s+(\w+)`), "function", 1, 0, "brace"},
		{regexp.MustCompile(`^\s*(?:pub\s+)?struct\s+(\w+)`), "struct", 1, 0, "brace"},
		{regexp.MustCompile(`^\s*(?:pub\s+)?(?:trait|enum)\s+(\w+)`), "type", 1, 0, "brace"},
		{regexp.MustCompile(`^\s*impl(?:<[^>]*>)?\s+(\w+)`), "impl", 1, 0, "brace"},
	},
	"Java": {
		{regexp.MustCompile(`^\s*(?:public|private|protected)?\s*(?:static\s+)?(?:final\s+)?class\s+(\w+)`), "class", 1, 0, "brace"},
		{regexp.MustCompile(`^\s*(?:public|private|protected)?\s*interface\s+(\w+)`), "interface", 1, 0, "brace"},
		{regexp.MustCompile(`^\s*(?:public|private|protected|static|final|synchronized|\s)*[\w<>\[\], ]+\s+(\w+)\s*\([^;]*\)\s*\{`), "method", 1, 0, "brace"},
	},
}

func init() {
	declRules["JavaScript"] = declRules["TypeScript"]
	declRules["Kotlin"] = declRules["Java"]
	declRules["C#"] = declRules["Java"]
	declRules["PHP"] = []declRule{
		{regexp.MustCompile(`^\s*(?:final\s+|abstract\s+)?class\s+(\w+)`), "class", 1, 0, "brace"},
		{regexp.MustCompile(`^\s*(?:public|private|protected|static|\s)*function\s+(\w+)`), "function", 1, 0, "brace"},
	}
}

func commentPrefix(lang string) []string {
	switch lang {
	case "Python", "Shell", "Ruby", "Dotenv", "YAML", "TOML":
		return []string{"#"}
	case "SQL":
		return []string{"--"}
	default:
		return []string{"//"}
	}
}

var reBlankOrComment = regexp.MustCompile(`^\s*$`)

func docAbove(lines []string, idx int, lang string) string {
	prefixes := commentPrefix(lang)
	var parts []string
	for i := idx - 1; i >= 0 && len(parts) < 4; i-- {
		t := strings.TrimSpace(lines[i])
		if t == "" {
			if len(parts) == 0 {
				continue
			}
			break
		}
		matched := false
		for _, p := range prefixes {
			if strings.HasPrefix(t, p) {
				parts = append([]string{strings.TrimSpace(strings.TrimPrefix(t, p))}, parts...)
				matched = true
				break
			}
		}
		if !matched {
			break
		}
	}
	return strings.Join(parts, " ")
}

func indentOf(s string) int {
	n := 0
	for _, r := range s {
		switch r {
		case ' ':
			n++
		case '\t':
			n += 4
		default:
			return n
		}
	}
	return n
}

func findBraceEnd(lines []string, start int) int {
	depth := 0
	seenOpen := false
	inBlockComment := false

	for i := start; i < len(lines); i++ {
		line := lines[i]
		for j := 0; j < len(line); j++ {
			c := line[j]

			if inBlockComment {
				if c == '*' && j+1 < len(line) && line[j+1] == '/' {
					inBlockComment = false
					j++
				}
				continue
			}

			if c == '/' && j+1 < len(line) {
				if line[j+1] == '/' {
					break
				}
				if line[j+1] == '*' {
					inBlockComment = true
					j++
					continue
				}
			}

			if c == '"' || c == '`' || c == '\'' {
				quote := c
				for j++; j < len(line); j++ {
					if line[j] == '\\' {
						j++
						continue
					}
					if line[j] == quote {
						break
					}
				}
				continue
			}

			switch c {
			case '{':
				depth++
				seenOpen = true
			case '}':
				depth--
				if seenOpen && depth <= 0 {
					return i + 1
				}
			}
		}

		if !seenOpen && i-start > 5 {
			return start + 1
		}
	}
	return len(lines)
}

func findIndentEnd(lines []string, start int) int {
	base := indentOf(lines[start])
	end := start + 1
	for i := start + 1; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if t == "" {
			continue
		}
		if indentOf(lines[i]) <= base {
			break
		}
		end = i + 1
	}
	return end
}

func extractSymbols(file FileFact, src []byte, module string) []Symbol {
	rules, ok := declRules[file.Language]
	if !ok {
		return nil
	}
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	lines := strings.Split(text, "\n")
	var out []Symbol
	seen := map[string]bool{}
	for i, ln := range lines {
		for _, r := range rules {
			m := r.re.FindStringSubmatch(ln)
			if m == nil {
				continue
			}
			name := m[r.nameAt]
			if name == "" || seen[name+"@"+string(rune(i))] {
				continue
			}
			recv := ""
			if r.recvAt > 0 && r.recvAt < len(m) {
				recv = m[r.recvAt]
			}
			key := r.kind + ":" + recv + "." + name + ":" + itoa(i)
			if seen[key] {
				continue
			}
			seen[key] = true
			var end int
			switch r.style {
			case "brace":
				end = findBraceEnd(lines, i)
			case "indent":
				end = findIndentEnd(lines, i)
			default:
				end = i + 1
			}
			if end < i+1 {
				end = i + 1
			}
			sym := Symbol{
				Path:     file.Path,
				Kind:     r.kind,
				Name:     name,
				Receiver: recv,
				Line:     i + 1,
				End:      end,
				Exported: isExported(name, file.Language),
				Doc:      truncate(docAbove(lines, i, file.Language), 200),
				Module:   module,
			}

			if file.Language == "Python" {
				if ds := extractPyDocstring(lines, i, end); ds != "" {
					sym.Doc = truncate(ds, 200)
				}
			}
			sym.Signature = extractSignature(lines, i, r.kind)
			switch file.Language {
			case "Go":
				if r.kind == "function" || r.kind == "method" {
					sym.Params, sym.Returns = parseGoParams(sym.Signature)
				}
				if r.kind == "struct" {
					sym.Fields = extractGoFields(lines, i, end)
				}
				if r.kind == "interface" {
					sym.Extends = extractIfaceMethods(lines, i, end)
				}
			case "Python":
				if r.kind == "function" {
					sym.Params, sym.Returns = parsePyParams(sym.Signature)
				}
				if r.kind == "class" {
					sym.Fields = extractPyFields(lines, i, end)
				}
			case "TypeScript", "JavaScript":
				if r.kind == "function" || r.kind == "method" {
					sym.Params, sym.Returns = parseTSParams(sym.Signature)
				}
			}
			out = append(out, sym)
			break
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func isExported(name, lang string) bool {
	if name == "" {
		return false
	}
	if lang == "Go" {
		r := rune(name[0])
		return r >= 'A' && r <= 'Z'
	}

	return !strings.HasPrefix(name, "_")
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var b []byte
	neg := i < 0
	if neg {
		i = -i
	}
	for i > 0 {
		b = append([]byte{byte('0' + i%10)}, b...)
		i /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func extractPyDocstring(lines []string, start, end int) string {
	if start+1 >= end || end > len(lines) {
		return ""
	}
	for i := start + 1; i < end && i < start+6; i++ {
		t := strings.TrimSpace(lines[i])
		if t == "" {
			continue
		}
		for _, q := range []string{`"""`, `'''`} {
			if !strings.HasPrefix(t, q) {
				continue
			}
			body := strings.TrimPrefix(t, q)

			if idx := strings.Index(body, q); idx >= 0 {
				return strings.TrimSpace(body[:idx])
			}

			var parts []string
			if body != "" {
				parts = append(parts, strings.TrimSpace(body))
			}
			for j := i + 1; j < end && j < i+12; j++ {
				lt := strings.TrimSpace(lines[j])
				if idx := strings.Index(lt, q); idx >= 0 {
					if pre := strings.TrimSpace(lt[:idx]); pre != "" {
						parts = append(parts, pre)
					}
					return strings.TrimSpace(strings.Join(parts, " "))
				}
				if lt != "" {
					parts = append(parts, lt)
				}
			}
			return strings.TrimSpace(strings.Join(parts, " "))
		}

		break
	}
	return ""
}
