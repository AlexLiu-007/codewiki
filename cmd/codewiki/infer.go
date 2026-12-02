package main

import (
	"fmt"
	"strings"
)

var failFastPatterns = []struct{ sub, label string }{
	{"log.Fatal", "进程退出（log.Fatal）"},
	{"log.Panic", "进程 panic"},
	{"panic(", "进程 panic"},
	{"os.Exit(1", "进程退出"},
	{"raise ", "抛出异常，请求失败"},
	{"sys.exit(", "进程退出"},
	{"throw new", "抛出异常，请求失败"},
	{"process.exit(", "进程退出"},
	{"abort()", "中止进程"},
	{".expect(", "启动期断言失败即 panic"},
}

var softFallbackPatterns = []struct{ sub, label string }{
	{"else {", "走默认分支继续运行"},
	{"else:", "走默认分支继续运行"},
	{"|| ", "回退到默认值"},
	{" or ", "回退到默认值"},
	{"?? ", "回退到默认值"},
	{" ?? ", "回退到默认值"},
}

func inferMissingOutcome(root string, c ConfigItem) string {

	if c.Source == "envfile" {
		return "需确认（仅见声明，未见读取代码）"
	}
	src, ok := readFile(root, c.File)
	if !ok {
		return "需确认（无法读取源文件）"
	}
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	if c.Line < 1 || c.Line > len(lines) {
		return "需确认"
	}

	readLine := lines[c.Line-1]
	if strings.Contains(readLine, "os.environ[") || strings.Contains(readLine, "process.env[") {
		return "**必填**，缺失则启动即报错"
	}

	start := c.Line - 1
	end := min(start+9, len(lines))
	for i := start + 1; i < end; i++ {
		if isConfigReadLine(lines[i]) {
			end = i
			break
		}
	}

	candidates := []string{c.Name}
	if local := localVarName(lines[start], c.Name); local != "" {
		candidates = append(candidates, local)
	}
	for _, name := range candidates {
		if blockEnd, ok := validationBlock(lines, name, start, end); ok {
			window := lines[start:blockEnd]
			if p, hit := matchFailFast(window); hit {
				return "**必填**，" + p
			}
			if c.Default != "" && c.Default != "<redacted>" {
				return "可选，缺省用 `" + c.Default + "`"
			}
			if hasFallbackAssign(window) {
				return "可选，缺省走默认分支"
			}
			return "需确认（存在校验但未见明确处置）"
		}
	}

	window := lines[start:end]
	if p, hit := matchFailFast(window); hit {
		return "**必填**，" + p
	}

	if c.Default != "" && c.Default != "<redacted>" {
		return "可选，缺省用 `" + c.Default + "`"
	}

	for _, p := range softFallbackPatterns {
		for _, ln := range window {
			if strings.Contains(ln, p.sub) {
				return "可选，" + p.label
			}
		}
	}

	return "需确认（代码中未见显式校验）"
}

func matchFailFast(window []string) (string, bool) {
	for _, p := range failFastPatterns {
		for _, ln := range window {
			if strings.Contains(ln, p.sub) {
				return p.label, true
			}
		}
	}
	return "", false
}

func localVarName(line, envName string) string {
	idx := strings.Index(line, envName)
	if idx <= 0 {
		return ""
	}
	lhs := line[:idx]

	for _, sep := range []string{":=", "=", "=", "<-"} {
		if i := strings.LastIndex(lhs, sep); i >= 0 {
			lhs = lhs[:i]
		}
	}
	fields := strings.Fields(lhs)
	if len(fields) == 0 {
		return ""
	}
	name := fields[len(fields)-1]
	name = strings.TrimSpace(name)

	if name == "var" || name == "const" || name == "let" {
		return ""
	}
	if name == "" {
		return ""
	}

	for _, r := range name {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return ""
		}
	}
	return name
}

func hasFallbackAssign(window []string) bool {
	for _, ln := range window {
		t := strings.TrimSpace(ln)
		if strings.Contains(t, "=") && !strings.Contains(t, "==") &&
			!strings.HasPrefix(t, "if") && !strings.HasPrefix(t, "return") &&
			!strings.Contains(t, "log.") && !strings.Contains(t, "panic") {
			return true
		}
	}
	return false
}

func validationBlock(lines []string, varName string, start, limit int) (int, bool) {
	for i := start + 1; i < limit && i < start+5; i++ {
		ln := lines[i]
		if !strings.Contains(ln, varName) {
			continue
		}
		trimmed := strings.TrimSpace(ln)
		if !strings.HasPrefix(trimmed, "if ") && !strings.HasPrefix(trimmed, "if(") && !strings.HasPrefix(trimmed, "unless ") {
			continue
		}

		if !strings.Contains(ln, `== ""`) && !strings.Contains(ln, "== ''") &&
			!strings.Contains(ln, "not ") && !strings.Contains(ln, "!") &&
			!strings.Contains(ln, "== nil") && !strings.Contains(ln, "is None") &&
			!strings.Contains(ln, "== null") && !strings.Contains(ln, "===") {
			continue
		}

		if strings.Contains(ln, "{") {
			return min(findBraceEnd(lines, i), limit), true
		}

		return min(findIndentEnd(lines, i), limit), true
	}
	return 0, false
}

func isConfigReadLine(line string) bool {
	for _, r := range configRules {
		if r.re.MatchString(line) {
			return true
		}
	}
	return false
}

func renderLogEvidence(f *Facts) (markdown string, found bool) {
	type hit struct {
		label, loc string
	}
	patterns := []struct{ sub, label string }{
		{"log.Printf", "标准日志输出"},
		{"log.Println", "标准日志输出"},
		{"log.Info", "结构化日志"},
		{"logging.getLogger", "Python logging"},
		{"logger.", "日志记录"},
		{"console.log", "控制台日志"},
		{"console.error", "错误日志"},
		{"slog.", "结构化日志"},
		{"zap.", "结构化日志"},
		{"logrus.", "结构化日志"},
	}
	seen := map[string]bool{}
	var hits []hit
	for _, p := range patterns {
		if seen[p.label] {
			continue
		}
		for _, ff := range codeFiles(f) {
			src, ok := readFile(f.Root, ff.Path)
			if !ok {
				continue
			}
			lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
			for i, ln := range lines {
				if strings.Contains(ln, p.sub) {
					hits = append(hits, hit{p.label, fmt.Sprintf("`%s:%d`", ff.Path, i+1)})
					seen[p.label] = true
					break
				}
			}
			if seen[p.label] {
				break
			}
		}
	}
	if len(hits) == 0 {
		return "", false
	}
	var b strings.Builder
	b.WriteString("| 方式 | 示例位置 |\n|---|---|\n")
	for _, h := range hits {
		b.WriteString(fmt.Sprintf("| %s | %s |\n", h.label, h.loc))
	}
	return b.String(), true
}

func renderHealthEvidence(f *Facts) (string, bool) {
	var b strings.Builder
	found := false
	for _, r := range f.Routes {
		low := strings.ToLower(r.Path)
		if strings.Contains(low, "health") || strings.Contains(low, "ready") ||
			strings.Contains(low, "live") || strings.Contains(low, "ping") ||
			strings.Contains(low, "status") {
			if !found {
				b.WriteString("| 路径 | 方法 | 位置 |\n|---|---|---|\n")
				found = true
			}
			b.WriteString(fmt.Sprintf("| `%s` | %s | `%s:%d` |\n", r.Path, r.Method, r.File, r.Line))
		}
	}
	return b.String(), found
}
