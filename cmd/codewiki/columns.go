package main

import (
	"regexp"
	"strings"
)

type ColumnDetail struct {
	Name        string
	Type        string
	Constraints string
	Default     string
}

var reSQLColumnLine = regexp.MustCompile(
	`^\s*["` + "`" + `\[]?(\w+)["` + "`" + `\]]?\s+(.+)$`)

var constraintStarters = map[string]bool{
	"NOT": true, "NULL": true, "PRIMARY": true, "UNIQUE": true,
	"REFERENCES": true, "DEFAULT": true, "CHECK": true, "GENERATED": true,
	"COLLATE": true, "CONSTRAINT": true, "AUTO_INCREMENT": true, "AUTOINCREMENT": true,
	"COMMENT": true, "ON": true,
}

var sqlNonColumns = map[string]bool{
	"PRIMARY": true, "FOREIGN": true, "UNIQUE": true, "CONSTRAINT": true,
	"CHECK": true, "INDEX": true, "KEY": true, "REFERENCES": true, "EXCLUDE": true,
}

func tableColumnDetail(root string, t Table) []ColumnDetail {
	if t.Source != "sql" && t.Source != "sql-alter" {
		return nil
	}
	src, ok := readFile(root, t.File)
	if !ok {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	if t.Line < 1 || t.Line > len(lines) {
		return nil
	}

	if t.Source == "sql-alter" {
		line := lines[t.Line-1]
		if m := reAlterAddColumn.FindStringSubmatch(line); m != nil {
			return []ColumnDetail{{
				Name: m[1], Type: m[2], Constraints: "（新增于迁移）",
				Default: extractDefault(line),
			}}
		}
		return nil
	}

	var out []ColumnDetail

	depth := 0
	started := false
	for i := t.Line - 1; i < len(lines) && i < t.Line+200; i++ {
		line := lines[i]
		for _, r := range line {
			if r == '(' {
				depth++
				started = true
			}
			if r == ')' {
				depth--
			}
		}

		content := line
		if !started || i == t.Line-1 {
			if idx := strings.Index(content, "("); idx >= 0 {
				content = content[idx+1:]
			} else if i == t.Line-1 {
				continue
			}
		}
		if idx := strings.LastIndex(content, ")"); idx >= 0 && depth <= 0 {
			content = content[:idx]
		}

		for _, chunk := range splitTopLevel(content, ',') {
			c := strings.TrimSpace(chunk)
			if c == "" {
				continue
			}
			if cd, ok := parseColumnDef(c); ok {
				out = append(out, cd)
			}
		}
		if depth <= 0 && started {
			break
		}
	}
	return out
}

var reAlterAddColumn = regexp.MustCompile(
	`(?i)ALTER\s+TABLE\s+\S+\s+ADD\s+(?:COLUMN\s+)?["` + "`" + `\[]?(\w+)["` + "`" + `\]]?\s+([A-Za-z][A-Za-z0-9_]*(?:\([0-9,\s]+\))?)`)

func parseColumnDef(def string) (ColumnDetail, bool) {
	def = strings.TrimSpace(strings.TrimSuffix(def, ","))
	m := reSQLColumnLine.FindStringSubmatch(def)
	if m == nil {
		return ColumnDetail{}, false
	}
	name := m[1]
	if sqlNonColumns[strings.ToUpper(name)] {
		return ColumnDetail{}, false
	}
	typ, rest := splitTypeAndConstraints(m[2])

	cd := ColumnDetail{Name: name, Type: collapseSpaces(strings.ToUpper(typ))}
	cd.Default = extractDefault(rest)

	cons := reDefaultClause.ReplaceAllString(rest, "")
	cons = reReferencesClause.ReplaceAllString(cons, "REFERENCES …")
	cons = collapseSpaces(strings.TrimSpace(cons))
	cons = strings.TrimSuffix(cons, ",")
	if cons == "" {
		cons = "—"
	}
	cd.Constraints = cons
	return cd, true
}

func splitTypeAndConstraints(s string) (typ, rest string) {
	s = strings.TrimSpace(s)
	tokens := strings.Fields(s)
	cut := len(tokens)
	for i, tok := range tokens {
		if constraintStarters[strings.ToUpper(tok)] {
			cut = i
			break
		}
	}
	if cut == 0 {
		return "", s
	}
	return strings.Join(tokens[:cut], " "), strings.Join(tokens[cut:], " ")
}

var reDefaultClause = regexp.MustCompile(`(?i)\bDEFAULT\s+('[^']*'|[\w\.]+(\s*\([^)]*\))?(\s*::\s*\w+)?)`)
var reReferencesClause = regexp.MustCompile(`(?i)REFERENCES\s+\S+\s*\([^)]*\)`)

func extractDefault(s string) string {
	if m := reDefaultClause.FindStringSubmatch(s); m != nil {
		v := strings.TrimSpace(m[1])
		v = strings.TrimSuffix(v, "::")
		return v
	}
	return "—"
}
