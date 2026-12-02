package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type composeService struct {
	Name    string
	Image   string
	Ports   []string
	Depends []string
}

var (
	rePortMapping = regexp.MustCompile(`^\s*-\s*["']?(\d+:\d+)["']?\s*$`)
	reImageTag    = regexp.MustCompile(`[:@][^/:@]+$`)
)

func findComposeFiles(root string) []string {
	var out []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		low := strings.ToLower(d.Name())
		if (strings.HasPrefix(low, "compose") || low == "docker-compose.yml" || low == "docker-compose.yaml") &&
			(strings.HasSuffix(low, ".yml") || strings.HasSuffix(low, ".yaml")) {
			out = append(out, p)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func parseCompose(content string) []composeService {
	lines := strings.Split(content, "\n")
	var out []composeService
	inServices := false
	svcIndent := -1
	scope := ""
	var cur *composeService

	flush := func() {
		if cur != nil {
			out = append(out, *cur)
			cur = nil
		}
	}

	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		indent := len(ln) - len(strings.TrimLeft(ln, " "))

		if t == "services:" {
			inServices = true
			continue
		}
		if !inServices {
			continue
		}
		if indent == 0 {
			break
		}
		if svcIndent < 0 {
			svcIndent = indent
		}
		if indent == svcIndent && strings.HasSuffix(t, ":") {
			flush()
			cur = &composeService{Name: strings.TrimSuffix(t, ":")}
			scope = ""
			continue
		}
		if cur == nil {
			continue
		}
		if indent == svcIndent+2 && strings.HasSuffix(t, ":") {
			scope = strings.TrimSuffix(t, ":")
			continue
		}
		switch {
		case strings.HasPrefix(t, "image:"):
			img := strings.TrimSpace(strings.TrimPrefix(t, "image:"))
			img = strings.Trim(img, `"'`)
			cur.Image = reImageTag.ReplaceAllString(img, "")
		case scope == "ports":
			if m := rePortMapping.FindStringSubmatch(t); m != nil {
				cur.Ports = append(cur.Ports, m[1])
			}
		}
	}
	flush()
	return out
}

func renderDeployDiagram(root string) (string, bool) {
	files := findComposeFiles(root)
	if len(files) == 0 {
		return "", false
	}

	var b strings.Builder
	seen := map[string]bool{}
	nodeID := map[string]string{}
	names := []string{}

	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, s := range parseCompose(string(data)) {
			if s.Name == "" || seen[s.Name] {
				continue
			}
			seen[s.Name] = true
			names = append(names, s.Name)
			nodeID[s.Name] = "svc_" + sanitizeID(s.Name)
			_ = s.Image
		}
	}
	if len(names) == 0 {
		return "", false
	}
	sort.Strings(names)

	b.WriteString("```mermaid\nflowchart TB\n")
	for _, n := range names {
		b.WriteString(fmt.Sprintf("  %s[\"%s\"]\n", nodeID[n], mermaidLabel(n)))
	}
	b.WriteString("```\n\n")
	b.WriteString("| 服务 | 说明 |\n|---|---|\n")
	for _, f := range files {
		rel, _ := filepath.Rel(root, f)
		b.WriteString(fmt.Sprintf("| `%s` | 定义于 `%s` |\n", filepath.Base(f), filepath.ToSlash(rel)))
	}
	b.WriteString("\n")
	return b.String(), true
}

func renderCapabilityMap(bm *BusinessModel) (string, bool) {
	if bm == nil || len(bm.Domains) == 0 {
		return "", false
	}
	name := bm.Product.Name
	if name == "" {
		name = "系统"
	}
	var b strings.Builder
	b.WriteString("```mermaid\nflowchart LR\n")
	b.WriteString(fmt.Sprintf("  ROOT[\"%s\"]\n", mermaidLabel(name)))
	for i, d := range bm.Domains {
		id := fmt.Sprintf("d%d", i)
		b.WriteString(fmt.Sprintf("  ROOT --> %s[\"%s\"]\n", id, mermaidLabel(d.Name)))
		for j, c := range d.Capabilities {
			if j >= 3 {
				break
			}
			b.WriteString(fmt.Sprintf("  %s --> %s_%d[\"%s\"]\n", id, id, j, mermaidLabel(c)))
		}
	}
	b.WriteString("```\n\n")
	return b.String(), true
}

func renderLayerDiagram(f *Facts) (string, bool) {
	layers := map[string][]string{}
	for _, m := range f.Modules {
		if m.Name == "(root)" {
			continue
		}
		layer := classifyLayer(m.Name)
		layers[layer] = append(layers[layer], m.Name)
	}
	if len(layers) == 0 {
		return "", false
	}

	order := []string{"接入层", "业务层", "数据层", "基础设施", "其他"}
	var b strings.Builder
	b.WriteString("```mermaid\nflowchart TB\n")
	idx := map[string]int{}
	for i, lname := range order {
		mods, ok := layers[lname]
		if !ok {
			continue
		}
		sort.Strings(mods)
		idx[lname] = i
		b.WriteString(fmt.Sprintf("  subgraph L%d[\"%s\"]\n", i, lname))
		for j, m := range mods {
			b.WriteString(fmt.Sprintf("    L%dM%d[\"%s\"]\n", i, j, mermaidLabel(m)))
		}
		b.WriteString("  end\n")
	}
	for i := 0; i < len(order)-1; i++ {
		_, ok1 := layers[order[i]]
		_, ok2 := layers[order[i+1]]
		if !ok1 || !ok2 {
			continue
		}
		b.WriteString(fmt.Sprintf("  L%d --> L%d\n", i, i+1))
	}
	b.WriteString("```\n\n")
	return b.String(), true
}

func classifyLayer(module string) string {
	low := strings.ToLower(module)
	switch {
	case strings.Contains(low, "web") || strings.Contains(low, "frontend") ||
		strings.Contains(low, "ui") || strings.Contains(low, "client"):
		return "接入层"
	case strings.Contains(low, "api") || strings.Contains(low, "gateway") ||
		strings.Contains(low, "handler") || strings.Contains(low, "route"):
		return "接入层"
	case strings.Contains(low, "db") || strings.Contains(low, "store") ||
		strings.Contains(low, "repo") || strings.Contains(low, "data"):
		return "数据层"
	case strings.Contains(low, "deploy") || strings.Contains(low, "infra") ||
		strings.Contains(low, "script") || strings.Contains(low, "ops"):
		return "基础设施"
	case strings.Contains(low, "core") || strings.Contains(low, "common") ||
		strings.Contains(low, "shared") || strings.Contains(low, "pkg"):
		return "基础设施"
	default:
		return "业务层"
	}
}

func renderDomainStructure(f *Facts, core []Symbol) (string, bool) {
	if len(core) < 2 {
		return "", false
	}
	names := map[string]bool{}
	idx := map[string]int{}
	for i, s := range core {
		names[s.Name] = true
		idx[s.Name] = i
	}
	type edge struct{ from, to int }
	var edges []edge
	seen := map[string]bool{}
	for i, s := range core {
		for _, c := range s.Calls {
			if !names[c] || c == s.Name {
				continue
			}
			k := s.Name + ">" + c
			if seen[k] {
				continue
			}
			seen[k] = true
			edges = append(edges, edge{i, idx[c]})
		}
	}
	if len(edges) == 0 {
		return "", false
	}
	used := map[int]bool{}
	for _, e := range edges {
		used[e.from] = true
		used[e.to] = true
	}
	var b strings.Builder
	b.WriteString("```mermaid\nflowchart LR\n")
	for i, s := range core {
		if !used[i] {
			continue
		}
		b.WriteString(fmt.Sprintf("  N%d[\"%s\"]\n", i, mermaidLabel(s.Name)))
	}
	for _, e := range edges {
		b.WriteString(fmt.Sprintf("  N%d --> N%d\n", e.from, e.to))
	}
	b.WriteString("```\n\n")
	return b.String(), true
}


func mermaidLabelWide(s string) string {
	s = strings.ReplaceAll(s, `"`, "'")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "[", "(")
	s = strings.ReplaceAll(s, "]", ")")
	s = collapseSpaces(s)
	r := []rune(s)
	if len(r) > 34 {
		s = string(r[:34]) + "…"
	}
	return s
}

func renderDomainGraph(bm *BusinessModel) (string, bool) {
	if bm == nil || len(bm.Domains) < 2 {
		return "", false
	}
	idx := map[string]int{}
	labels := make([]string, len(bm.Domains))
	for i, d := range bm.Domains {
		labels[i] = d.Name
		idx[d.Name] = i
		if d.Key != "" {
			idx[d.Key] = i
		}
	}

	type pair struct{ from, to int }
	var edges []pair
	seen := map[string]bool{}
	for i, d := range bm.Domains {
		for _, dep := range d.DependsOn {
			j, ok := idx[dep]
			if !ok || j == i {
				continue
			}
			k := fmt.Sprintf("%d>%d", j, i)
			if seen[k] {
				continue
			}
			seen[k] = true
			edges = append(edges, pair{j, i})
		}
	}
	if len(edges) == 0 {
		return "", false
	}

	used := map[int]bool{}
	for _, e := range edges {
		used[e.from] = true
		used[e.to] = true
	}
	var b strings.Builder
	b.WriteString("```mermaid\nflowchart LR\n")
	for i, name := range labels {
		if !used[i] {
			continue
		}
		b.WriteString(fmt.Sprintf("  D%d[\"%s\"]\n", i, mermaidLabel(name)))
	}
	for _, e := range edges {
		b.WriteString(fmt.Sprintf("  D%d --> D%d\n", e.from, e.to))
	}
	b.WriteString("```\n\n")
	return b.String(), true
}
