package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type MermaidIssue struct {
	File   string
	Line   int
	Kind   string
	Detail string
}

var (
	reMermaidFence = regexp.MustCompile("^\\s*```mermaid\\s*$")
	reCodeFence    = regexp.MustCompile("^\\s*```")
	reFlowNode     = regexp.MustCompile(`^\s*([^\s\[\]\(\)\{\}\|"';>]+)\s*(\[|\(|\{)`)
	reFlowEdge     = regexp.MustCompile(`^\s*([^\s\[\]\(\)\{\}\|"';>]+)\s*(-->|-.->|==>|---)\s*\|?`)
	reErEntity     = regexp.MustCompile(`^\s*([^\s\{]+)\s*\{`)
	reSeqPart      = regexp.MustCompile(`^\s*(?:participant|actor)\s+([^\s]+)`)
	reSeqMsg       = regexp.MustCompile(`^\s*([^\s:>-]+)\s*(-->>|->>|-->|->|--x|-x)\s*([^\s:>-]+)\s*:`)
	reValidID      = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	reMermaidKw    = regexp.MustCompile(`^(flowchart|graph|sequenceDiagram|erDiagram|classDiagram|stateDiagram|stateDiagram-v2|journey|gantt|pie|mindmap|subgraph|end|direction|style|class|classDef|linkStyle|click|participant|actor|note|loop|alt|else|opt|par|rect|activate|deactivate|autonumber|title|accTitle|accDescr)$`)
)

func checkMermaidBlocks(file, text string) []MermaidIssue {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var issues []MermaidIssue

	i := 0
	for i < len(lines) {
		if !reMermaidFence.MatchString(lines[i]) {
			i++
			continue
		}
		startLine := i + 1
		var body []string
		j := i + 1
		closed := false
		for j < len(lines) {
			if reCodeFence.MatchString(lines[j]) {
				closed = true
				break
			}
			body = append(body, lines[j])
			j++
		}
		if !closed {
			issues = append(issues, MermaidIssue{file, startLine, "unclosed", "mermaid 代码块未闭合"})
			break
		}
		issues = append(issues, checkOneMermaid(file, startLine, body)...)
		i = j + 1
	}
	return issues
}

func checkOneMermaid(file string, startLine int, body []string) []MermaidIssue {
	var issues []MermaidIssue
	add := func(line int, kind, detail string) {
		issues = append(issues, MermaidIssue{file, startLine + line, kind, detail})
	}

	var content []string
	for _, ln := range body {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "%%") {
			continue
		}
		content = append(content, ln)
	}
	if len(content) == 0 {
		add(0, "empty", "mermaid 块为空")
		return issues
	}

	head := strings.TrimSpace(content[0])
	kind := ""
	switch {
	case strings.HasPrefix(head, "flowchart"), strings.HasPrefix(head, "graph"):
		kind = "flow"
	case strings.HasPrefix(head, "sequenceDiagram"):
		kind = "seq"
	case strings.HasPrefix(head, "erDiagram"):
		kind = "er"
	case strings.HasPrefix(head, "stateDiagram"), strings.HasPrefix(head, "classDiagram"):
		kind = "generic"
	default:
		add(0, "unknown", "无法识别的图类型: "+truncate(head, 30))
		return issues
	}

	switch kind {
	case "flow":
		issues = append(issues, checkFlow(file, startLine, content[1:])...)
	case "seq":
		issues = append(issues, checkSequence(file, startLine, content[1:])...)
	case "er":
		issues = append(issues, checkEr(file, startLine, content[1:])...)
	}
	return issues
}

func checkFlow(file string, base int, lines []string) []MermaidIssue {
	var issues []MermaidIssue
	depth := 0
	for idx, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "subgraph") {
			depth++
			continue
		}
		if t == "end" || strings.HasPrefix(t, "end ") {
			depth--
			if depth < 0 {
				issues = append(issues, MermaidIssue{file, base + idx + 1, "unbalanced", "多余的 end"})
				depth = 0
			}
			continue
		}
		if strings.HasPrefix(t, "style ") || strings.HasPrefix(t, "linkStyle ") ||
			strings.HasPrefix(t, "classDef ") || strings.HasPrefix(t, "class ") ||
			strings.HasPrefix(t, "click ") || strings.HasPrefix(t, "direction ") ||
			strings.HasPrefix(t, "accTitle") || strings.HasPrefix(t, "accDescr") {
			continue
		}

		for _, m := range reFlowNode.FindAllStringSubmatch(ln, -1) {
			id := m[1]
			if !reValidID.MatchString(id) && !reMermaidKw.MatchString(id) {
				issues = append(issues, MermaidIssue{file, base + idx + 1, "bad-node-id",
					fmt.Sprintf("节点 ID %q 含非法字符（只能是字母数字下划线）", id)})
			}
		}
		if m := reFlowEdge.FindStringSubmatch(ln); m != nil {
			id := m[1]
			if !reValidID.MatchString(id) && !reMermaidKw.MatchString(id) {
				issues = append(issues, MermaidIssue{file, base + idx + 1, "bad-node-id",
					fmt.Sprintf("节点 ID %q 含非法字符", id)})
			}
		}
		if strings.Contains(ln, "\"") && strings.Count(ln, "\"")%2 != 0 {
			issues = append(issues, MermaidIssue{file, base + idx + 1, "unbalanced-quote", "双引号未配对"})
		}
		if strings.Contains(ln, "[") && !strings.Contains(ln, "]") {
			issues = append(issues, MermaidIssue{file, base + idx + 1, "unbalanced-bracket", "方括号未闭合"})
		}
	}
	if depth > 0 {
		issues = append(issues, MermaidIssue{file, base + len(lines), "unbalanced", "subgraph 未闭合"})
	}
	return issues
}

func checkSequence(file string, base int, lines []string) []MermaidIssue {
	var issues []MermaidIssue
	declared := map[string]bool{}
	for idx, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "%%") {
			continue
		}
		if m := reSeqPart.FindStringSubmatch(ln); m != nil {
			id := m[1]
			if !reValidID.MatchString(id) && id != "as" {
				issues = append(issues, MermaidIssue{file, base + idx + 1, "bad-participant",
					fmt.Sprintf("participant %q 含非法字符", id)})
			}
			declared[id] = true
			continue
		}
		if m := reSeqMsg.FindStringSubmatch(ln); m != nil {
			for _, id := range []string{m[1], strings.TrimSpace(m[3])} {
				if id == "" || reMermaidKw.MatchString(id) {
					continue
				}
				if !reValidID.MatchString(id) {
					issues = append(issues, MermaidIssue{file, base + idx + 1, "bad-participant",
						fmt.Sprintf("消息端点 %q 含非法字符", id)})
				}
			}
		}
	}
	return issues
}

func checkEr(file string, base int, lines []string) []MermaidIssue {
	var issues []MermaidIssue
	depth := 0
	for idx, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "%%") {
			continue
		}
		if depth == 0 {
			// 关系行形如 A ||--o{ B : "label"，其中的 { 不是块开始。
			if strings.Contains(t, "||--") || strings.Contains(t, "--o{") ||
				strings.Contains(t, "--|") || strings.Contains(t, "}o--") {
				continue
			}
			if m := reErEntity.FindStringSubmatch(ln); m != nil && strings.HasSuffix(t, "{") {
				name := m[1]
				if !reValidID.MatchString(name) {
					issues = append(issues, MermaidIssue{file, base + idx + 1, "bad-entity",
						fmt.Sprintf("实体名 %q 含非法字符", name)})
				}
				depth = 1
				continue
			}
			continue
		}
		if t == "}" {
			depth = 0
			continue
		}
		fields := strings.Fields(t)
		if len(fields) >= 1 {
			name := strings.TrimSuffix(fields[0], ",")
			if !reValidID.MatchString(name) {
				issues = append(issues, MermaidIssue{file, base + idx + 1, "bad-field",
					fmt.Sprintf("字段名 %q 含非法字符", name)})
			}
		}
		if strings.Contains(t, ",") {
			issues = append(issues, MermaidIssue{file, base + idx + 1, "bad-field-attr",
				fmt.Sprintf("字段属性不能用逗号分隔: %s", truncate(t, 40))})
		}
	}
	if depth != 0 {
		issues = append(issues, MermaidIssue{file, base + len(lines), "unbalanced", "实体块未闭合"})
	}
	return issues
}

func checkMermaidInDir(docsDir string) []MermaidIssue {
	var all []MermaidIssue
	_ = walkDocs(docsDir, func(rel, full string, content []byte) {
		all = append(all, checkMermaidBlocks(rel, string(content))...)
	})
	return all
}

func walkDocs(docsDir string, fn func(rel, full string, content []byte)) error {
	return filepath.WalkDir(docsDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(p), ".md") {
			return nil
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		rel, _ := filepath.Rel(docsDir, p)
		fn(filepath.ToSlash(rel), p, b)
		return nil
	})
}

func sanitizeMermaidIn(md string) string {
	lines := strings.Split(md, "\n")
	var out []string
	i := 0
	for i < len(lines) {
		if !reMermaidFence.MatchString(lines[i]) {
			out = append(out, lines[i])
			i++
			continue
		}
		start := i
		j := i + 1
		var body []string
		closed := false
		for j < len(lines) {
			if reCodeFence.MatchString(lines[j]) {
				closed = true
				break
			}
			body = append(body, lines[j])
			j++
		}
		if !closed {
			return strings.Join(out, "\n")
		}
		fixed := repairMermaid(body)
		if len(fixed) == 0 {
			i = j + 1
			continue
		}
		if len(checkOneMermaid("x", 0, fixed)) > 0 {
			i = j + 1
			continue
		}
		out = append(out, lines[start])
		out = append(out, fixed...)
		out = append(out, lines[j])
		i = j + 1
	}
	return strings.Join(out, "\n")
}

var (
	reDangerSlash = regexp.MustCompile(`\[(/[^\]"]*)\]`)
	reDangerBack  = regexp.MustCompile(`\[(\\[^\]"]*)\]`)
)

var (
	reEdgeLabelBrace = regexp.MustCompile(`\|([^|\n]+)\|`)
	reNodeBrace      = regexp.MustCompile(`\[([^\]\n"]*[{}][^\]\n"]*)\]`)
)

func escapeBraces(line string) string {
	line = reEdgeLabelBrace.ReplaceAllStringFunc(line, func(m string) string {
		inner := m[1 : len(m)-1]
		inner = strings.ReplaceAll(inner, "{", "&lbrace;")
		inner = strings.ReplaceAll(inner, "}", "&rbrace;")
		return "|" + inner + "|"
	})
	line = reNodeBrace.ReplaceAllStringFunc(line, func(m string) string {
		inner := m[1 : len(m)-1]
		if strings.HasPrefix(inner, "[") || strings.HasPrefix(inner, "(") {
			return m
		}
		return `["` + inner + `"]`
	})
	return line
}

func quoteDangerousLabels(line string) string {
	line = reDangerSlash.ReplaceAllStringFunc(line, func(m string) string {
		inner := m[1 : len(m)-1]
		if strings.HasSuffix(inner, "/") {
			return m
		}
		return `["` + inner + `"]`
	})
	line = reDangerBack.ReplaceAllStringFunc(line, func(m string) string {
		inner := m[1 : len(m)-1]
		if strings.HasSuffix(inner, "\\") {
			return m
		}
		return `["` + inner + `"]`
	})
	return line
}

func repairMermaid(body []string) []string {
	var out []string
	for _, ln := range body {
		ln = quoteDangerousLabels(ln)
		ln = escapeBraces(ln)
		t := strings.TrimSpace(ln)
		ln = strings.ReplaceAll(ln, "PK_FK", "PK, FK")
		ln = strings.ReplaceAll(ln, "FK_PK", "FK, PK")
		ln = strings.ReplaceAll(ln, "PK,FK", "PK, FK")
		ln = strings.ReplaceAll(ln, "FK,PK", "FK, PK")
		if strings.Contains(t, ",") && !strings.Contains(t, "|--") && !strings.Contains(t, ":") {
			fields := strings.Fields(t)
			if len(fields) >= 2 && len(fields) <= 4 {
				ln = strings.Join(strings.Split(t, ","), " ")
				_ = fields
			}
		}
		out = append(out, ln)
	}
	return out
}
