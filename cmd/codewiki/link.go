package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

type PageLink struct {
	Slug     string   `json:"slug"`
	Title    string   `json:"title"`
	Section  string   `json:"section"`
	Files    []string `json:"files"`
	Routes   []string `json:"routes"`
	Tables   []string `json:"tables"`
	Symbols  []string `json:"symbols"`
	Figures  int      `json:"figures"`
	Cites    int      `json:"cites"`
	Chars    int      `json:"chars"`
	Uncited  int      `json:"uncited"`
	FigTypes []string `json:"figure_types"`
}

type WikiLinks struct {
	Version  int                  `json:"version"`
	Pages    []*PageLink          `json:"pages"`
	ByFile   map[string][]string  `json:"by_file"`
	ByTable  map[string][]string  `json:"by_table"`
	ByRoute  map[string][]string  `json:"by_route"`
	BySymbol map[string][]string  `json:"by_symbol"`
}

var (
	reCitePath   = regexp.MustCompile(`\[[^\]]*\]\(([^)#\s]+)(?:#L\d+(?:-L\d+)?)?\)`)
	reWordToken  = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]{2,}`)
	reMermaidTag = regexp.MustCompile("(?s)```mermaid\\s*\\n([a-zA-Z0-9-]+)")
	reCiteMark   = regexp.MustCompile(`Sources:`)
)

func tokenSet(text string) map[string]bool {
	set := map[string]bool{}
	for _, t := range reWordToken.FindAllString(text, -1) {
		set[t] = true
	}
	return set
}

func buildLinks(f *Facts, plan *WikiPlan, outDir string) (*WikiLinks, error) {
	links := &WikiLinks{
		Version:  1,
		ByFile:   map[string][]string{},
		ByTable:  map[string][]string{},
		ByRoute:  map[string][]string{},
		BySymbol: map[string][]string{},
	}

	meta := map[string]*WikiPage{}
	if plan != nil {
		for i := range plan.Pages {
			meta[plan.Pages[i].Slug] = &plan.Pages[i]
		}
	}

	routeList := make([]string, 0, len(f.Routes))
	for _, r := range f.Routes {
		routeList = append(routeList, r.Path)
	}
	tableList := make([]string, 0, len(f.Tables))
	for _, t := range f.Tables {
		tableList = append(tableList, t.Name)
	}

	entries, err := os.ReadDir(outDir)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") || e.Name() == "index.md" {
			continue
		}
		slug := strings.TrimSuffix(e.Name(), ".md")
		raw, err := os.ReadFile(filepath.Join(outDir, e.Name()))
		if err != nil {
			continue
		}
		text := string(raw)
		pl := &PageLink{Slug: slug}
		if m, ok := meta[slug]; ok {
			pl.Title = m.Title
			pl.Section = m.Section
		}
		if pl.Title == "" {
			pl.Title = extractTitle(text, slug)
		}
		pl.Chars = len(strings.Join(strings.Fields(text), ""))
		pl.Cites = len(reCiteMark.FindAllString(text, -1))

		fileSeen := map[string]bool{}
		for _, m := range reCitePath.FindAllStringSubmatch(text, -1) {
			p := m[1]
			if strings.HasPrefix(p, "http") || fileSeen[p] {
				continue
			}
			if _, statErr := os.Stat(filepath.Join(f.Root, filepath.FromSlash(p))); statErr != nil {
				continue
			}
			fileSeen[p] = true
			pl.Files = append(pl.Files, p)
		}

		for _, r := range routeList {
			if strings.Contains(text, r) && len(r) > 3 {
				pl.Routes = append(pl.Routes, r)
			}
		}

		toks := tokenSet(text)
		for _, t := range tableList {
			if toks[t] {
				pl.Tables = append(pl.Tables, t)
			}
		}
		for _, s := range f.Symbols {
			if s.Exported && toks[s.Name] && len(s.Name) > 3 {
				pl.Symbols = append(pl.Symbols, s.Name)
			}
		}

		figTypes := map[string]bool{}
		for _, m := range reMermaidTag.FindAllStringSubmatch(text, -1) {
			pl.Figures++
			figTypes[strings.TrimSpace(m[1])] = true
		}
		for k := range figTypes {
			pl.FigTypes = append(pl.FigTypes, k)
		}
		sort.Strings(pl.FigTypes)
		sort.Strings(pl.Tables)
		sort.Strings(pl.Symbols)

		pl.Uncited = countUncitedClaims(text)
		links.Pages = append(links.Pages, pl)
	}

	for _, p := range links.Pages {
		for _, file := range p.Files {
			links.ByFile[file] = appendUnique(links.ByFile[file], p.Slug)
		}
		for _, t := range p.Tables {
			links.ByTable[t] = appendUnique(links.ByTable[t], p.Slug)
		}
		for _, r := range p.Routes {
			links.ByRoute[r] = appendUnique(links.ByRoute[r], p.Slug)
		}
		for _, s := range p.Symbols {
			links.BySymbol[s] = appendUnique(links.BySymbol[s], p.Slug)
		}
	}

	return links, nil
}

func appendUnique(list []string, v string) []string {
	for _, x := range list {
		if x == v {
			return list
		}
	}
	return append(list, v)
}

func countUncitedClaims(text string) int {
	lines := strings.Split(text, "\n")
	inBlock := false
	var total, cited int
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "```") {
			inBlock = !inBlock
			continue
		}
		if inBlock || t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "|") {
			continue
		}
		if !endsWithSentence(t) {
			continue
		}
		if !hasTechnicalClaim(t) {
			continue
		}
		total++
		if strings.Contains(t, "Sources:") {
			cited++
		}
	}
	if total == 0 {
		return 0
	}
	return total - cited
}

func endsWithSentence(s string) bool {
	r := []rune(s)
	if len(r) == 0 {
		return false
	}
	last := r[len(r)-1]
	return last == '.' || last == '\u3002' || last == ';' || last == '\uff1b'
}

func hasTechnicalClaim(s string) bool {
	markers := []string{"必须", "不能", "禁止", "强制", "否则", "否则会", "只允许", "唯一", "不可"}
	for _, m := range markers {
		if strings.Contains(s, m) {
			return true
		}
	}
	if strings.Contains(s, "`") {
		return true
	}
	for _, r := range s {
		if unicode.IsUpper(r) {
			return true
		}
	}
	return false
}

func cmdLinks(f *Facts, plan *WikiPlan, outDir string) int {
	links, err := buildLinks(f, plan, outDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "构建索引失败: %v\n", err)
		return 1
	}
	b, err := json.MarshalIndent(links, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "序列化失败: %v\n", err)
		return 1
	}
	path := filepath.Join(outDir, "links.json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "写入失败: %v\n", err)
		return 1
	}
	fmt.Printf("索引已生成: %s\n", path)
	fmt.Printf("  %d 页 · %d 文件 · %d 表 · %d 路由 · %d 符号\n",
		len(links.Pages), len(links.ByFile), len(links.ByTable), len(links.ByRoute), len(links.BySymbol))
	return 0
}
