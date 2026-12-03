package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Gate struct {
	Name   string  `json:"name"`
	Value  float64 `json:"value"`
	Target float64 `json:"target"`
	Unit   string  `json:"unit"`
	Pass   bool    `json:"pass"`
}

type RefStat struct {
	Name  string  `json:"name"`
	Value float64 `json:"value"`
	Unit  string  `json:"unit"`
}

type AuditReport struct {
	Pages                     int            `json:"pages"`
	Gates                     []Gate         `json:"gates"`
	Reference                 []RefStat      `json:"reference"`
	Passed                    bool           `json:"passed"`
	FigureTypes               map[string]int `json:"figure_types"`
	MissingFigureTypes        []string       `json:"missing_figure_types"`
	DomainsMissingPage        []string       `json:"domains_missing_page"`
	JourneysMissingPage       []string       `json:"journeys_missing_page"`
	StateTablesMissingDiagram []string       `json:"state_tables_missing_diagram"`
	UncoveredRoutes           []string       `json:"uncovered_routes"`
	UncoveredTables           []string       `json:"uncovered_tables"`
	AvgNodesPerFigure         float64        `json:"avg_nodes_per_figure"`
	TotalFigures              int            `json:"total_figures"`
	TotalUncited              int            `json:"total_uncited"`
}

var qualityTargets = struct {
	DomainCoverage  float64
	JourneyCoverage float64
	StateCoverage   float64
	IdentDensity    float64
	CiteDensity     float64
	MinNodeDensity  float64
	MaxUncitedRate  float64
}{
	DomainCoverage:  0.90,
	JourneyCoverage: 0.70,
	StateCoverage:   0.50,
	IdentDensity:    12.0,
	CiteDensity:     2.0,
	MinNodeDensity:  6.0,
	MaxUncitedRate:  0.35,
}

func requiredFigureTypesFor(f *Facts) []string {
	types := []string{"flowchart", "sequenceDiagram", "stateDiagram"}
	if len(f.Tables) > 0 {
		types = append(types, "erDiagram")
	}
	return types
}

func runAudit(f *Facts, bm *BusinessModel, links *WikiLinks, outDir string) (*AuditReport, error) {
	r := &AuditReport{
		Pages:       len(links.Pages),
		FigureTypes: map[string]int{},
	}

	for _, p := range links.Pages {
		for _, ft := range p.FigTypes {
			r.FigureTypes[ft]++
		}
		r.TotalFigures += p.Figures
		r.TotalUncited += p.Uncited
	}

	for _, want := range requiredFigureTypesFor(f) {
		found := false
		for k := range r.FigureTypes {
			if strings.HasPrefix(k, want) {
				found = true
			}
		}
		if !found {
			r.MissingFigureTypes = append(r.MissingFigureTypes, want)
		}
	}

	coveredRoutes := map[string]bool{}
	coveredTables := map[string]bool{}
	coveredSymbols := map[string]bool{}
	for _, p := range links.Pages {
		for _, rt := range p.Routes {
			coveredRoutes[rt] = true
		}
		for _, tb := range p.Tables {
			coveredTables[tb] = true
		}
		for _, sy := range p.Symbols {
			coveredSymbols[sy] = true
		}
	}

	routeSet := map[string]bool{}
	for _, rt := range f.Routes {
		routeSet[rt.Path] = true
	}
	tableSet := map[string]bool{}
	for _, t := range f.Tables {
		tableSet[t.Name] = true
	}
	for rt := range routeSet {
		if !coveredRoutes[rt] {
			r.UncoveredRoutes = append(r.UncoveredRoutes, rt)
		}
	}
	sort.Strings(r.UncoveredRoutes)
	for tb := range tableSet {
		if !coveredTables[tb] {
			r.UncoveredTables = append(r.UncoveredTables, tb)
		}
	}
	sort.Strings(r.UncoveredTables)

	corpus := strings.ToLower(strings.Join(pageTexts(links), " "))

	domainTotal, domainHit := 0, 0
	if bm != nil {
		for _, d := range bm.Domains {
			domainTotal++
			if textHasAny(corpus, d.Name, d.Key) {
				domainHit++
			} else {
				r.DomainsMissingPage = append(r.DomainsMissingPage, d.Name)
			}
		}
	}

	journeyTotal, journeyHit := 0, 0
	if bm != nil {
		for _, j := range bm.Journeys {
			journeyTotal++
			keys := []string{j.Name}
			keys = append(keys, j.Steps...)
			if textHasAny(corpus, keys...) {
				journeyHit++
			} else {
				r.JourneysMissingPage = append(r.JourneysMissingPage, j.Name)
			}
		}
	}

	stateTables := map[string]bool{}
	stateTableFile := map[string]string{}
	for _, t := range f.Tables {
		joined := strings.ToLower(strings.Join(t.Columns, " "))
		if strings.Contains(joined, "status") || strings.Contains(joined, "state") || strings.Contains(joined, " stage") {
			stateTables[t.Name] = true
			stateTableFile[t.Name] = t.File
		}
	}
	stateCovered := map[string]bool{}
	for _, p := range links.Pages {
		hasState := false
		for _, ft := range p.FigTypes {
			if strings.HasPrefix(ft, "stateDiagram") {
				hasState = true
			}
		}
		if !hasState {
			continue
		}
		for _, tb := range p.Tables {
			if stateTables[tb] {
				stateCovered[tb] = true
			}
		}
		for tb, file := range stateTableFile {
			if file == "" {
				continue
			}
			for _, pf := range p.Files {
				if pf == file || strings.HasSuffix(pf, file) {
					stateCovered[tb] = true
				}
			}
		}
	}
	for tb := range stateTables {
		if !stateCovered[tb] {
			r.StateTablesMissingDiagram = append(r.StateTablesMissingDiagram, tb)
		}
	}
	sort.Strings(r.StateTablesMissingDiagram)

	if nodes, figs := figureNodeStats(outDir); figs > 0 {
		r.AvgNodesPerFigure = float64(nodes) / float64(figs)
	}

	totalChars, totalCites, totalIdents := 0, 0, 0
	for _, p := range links.Pages {
		totalChars += p.Chars
		totalCites += p.Cites
		totalIdents += len(p.Symbols)
	}

	ratio := func(a, b int) float64 {
		if b == 0 {
			return 0
		}
		return float64(a) / float64(b)
	}
	perK := func(n, chars int) float64 {
		if chars == 0 {
			return 0
		}
		return float64(n) * 1000 / float64(chars)
	}

	domainCov := ratio(domainHit, domainTotal)
	journeyCov := ratio(journeyHit, journeyTotal)
	stateCov := ratio(len(stateCovered), len(stateTables))
	identDens := perK(totalIdents, totalChars)
	citeDens := perK(totalCites, totalChars)
	uncitedRate := ratio(r.TotalUncited, r.TotalUncited+totalCites)

	figureComplete := len(r.MissingFigureTypes) == 0
	figureValue := 0.0
	if figureComplete {
		figureValue = 100
	}

	r.Gates = []Gate{
		{Name: "业务域覆盖", Value: domainCov * 100, Target: qualityTargets.DomainCoverage * 100, Unit: "%", Pass: domainTotal == 0 || domainCov >= qualityTargets.DomainCoverage},
		{Name: "业务链路覆盖", Value: journeyCov * 100, Target: qualityTargets.JourneyCoverage * 100, Unit: "%", Pass: journeyTotal == 0 || journeyCov >= qualityTargets.JourneyCoverage},
		{Name: "图类型完整", Value: figureValue, Target: 100, Unit: "%", Pass: figureComplete},
		{Name: "状态机覆盖", Value: stateCov * 100, Target: qualityTargets.StateCoverage * 100, Unit: "%", Pass: len(stateTables) == 0 || stateCov >= qualityTargets.StateCoverage},
		{Name: "标识符密度", Value: identDens, Target: qualityTargets.IdentDensity, Unit: "/千字", Pass: identDens >= qualityTargets.IdentDensity},
		{Name: "出处密度", Value: citeDens, Target: qualityTargets.CiteDensity, Unit: "/千字", Pass: citeDens >= qualityTargets.CiteDensity},
		{Name: "图节点密度", Value: r.AvgNodesPerFigure, Target: qualityTargets.MinNodeDensity, Unit: "节点/图", Pass: r.AvgNodesPerFigure >= qualityTargets.MinNodeDensity},
		{Name: "无出处断言率", Value: uncitedRate * 100, Target: qualityTargets.MaxUncitedRate * 100, Unit: "%", Pass: uncitedRate <= qualityTargets.MaxUncitedRate},
	}

	pageCount := len(links.Pages)
	if pageCount == 0 {
		pageCount = 1
	}
	r.Reference = []RefStat{
		{Name: "路由覆盖（参考）", Value: ratio(len(coveredRoutes), len(routeSet)) * 100, Unit: "%"},
		{Name: "数据表覆盖（参考）", Value: ratio(len(coveredTables), len(tableSet)) * 100, Unit: "%"},
		{Name: "符号密度（参考）", Value: float64(len(coveredSymbols)) / float64(pageCount), Unit: "/页"},
	}

	r.Passed = true
	for _, g := range r.Gates {
		if !g.Pass {
			r.Passed = false
		}
	}
	return r, nil
}

func pageTexts(links *WikiLinks) []string {
	out := make([]string, 0, len(links.Pages))
	for _, p := range links.Pages {
		parts := []string{p.Title}
		parts = append(parts, p.Tables...)
		parts = append(parts, p.Symbols...)
		parts = append(parts, p.Files...)
		out = append(out, strings.ToLower(strings.Join(parts, " ")))
	}
	return out
}

func textHasAny(corpus string, keys ...string) bool {
	for _, k := range keys {
		k = strings.ToLower(strings.TrimSpace(k))
		if len([]rune(k)) < 2 {
			continue
		}
		if strings.Contains(corpus, k) {
			return true
		}
		for _, term := range splitTerms(k) {
			if len([]rune(term)) >= 2 && strings.Contains(corpus, term) {
				return true
			}
		}
	}
	return false
}

func splitTerms(s string) []string {
	repl := strings.NewReplacer(
		"与", " ", "和", " ", "、", " ", "及", " ", "的", " ",
		"：", " ", ":", " ", "，", " ", ",", " ", "（", " ", "）", " ",
		"(", " ", ")", " ", "/", " ", "·", " ", "-", " ",
	)
	return strings.Fields(repl.Replace(s))
}

func figureNodeStats(outDir string) (int, int) {
	entries, err := os.ReadDir(outDir)
	if err != nil {
		return 0, 0
	}
	var nodes, figs int
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(outDir, e.Name()))
		if err != nil {
			continue
		}
		for _, body := range reMermaidBlock.FindAllStringSubmatch(string(raw), -1) {
			figs++
			for _, ln := range strings.Split(body[1], "\n") {
				t := strings.TrimSpace(ln)
				if t == "" || strings.HasPrefix(t, "%%") {
					continue
				}
				low := strings.ToLower(t)
				if strings.HasPrefix(low, "flowchart") || strings.HasPrefix(low, "graph") ||
					strings.HasPrefix(low, "sequencediagram") || strings.HasPrefix(low, "statediagram") ||
					strings.HasPrefix(low, "erdiagram") || strings.HasPrefix(low, "classdiagram") ||
					low == "end" || strings.HasPrefix(low, "subgraph") {
					continue
				}
				nodes++
			}
		}
	}
	return nodes, figs
}

var reMermaidBlock = regexp.MustCompile("(?s)```mermaid\\s*\\n(.*?)```")

func loadBusinessModelForAudit(path string) *BusinessModel {
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	bm := &BusinessModel{}
	if json.Unmarshal(raw, bm) != nil {
		return nil
	}
	return bm
}

func cmdAudit(f *Facts, bm *BusinessModel, outDir string) int {
	links, err := buildLinks(f, nil, outDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "构建索引失败: %v\n", err)
		return 1
	}
	report, err := runAudit(f, bm, links, outDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "审计失败: %v\n", err)
		return 1
	}

	fmt.Printf("质量审计：%d 页\n\n", report.Pages)
	for _, g := range report.Gates {
		mark := "✅"
		if !g.Pass {
			mark = "❌"
		}
		fmt.Printf("  %s %-14s %8.1f %-8s 目标 ≥ %.1f\n", mark, g.Name, g.Value, g.Unit, g.Target)
	}
	fmt.Println()
	fmt.Println("  参考指标：")
	for _, s := range report.Reference {
		fmt.Printf("    %-18s %6.1f %s\n", s.Name, s.Value, s.Unit)
	}
	fmt.Println()

	fmt.Printf("图：%d 张，平均 %.1f 节点/图\n", report.TotalFigures, report.AvgNodesPerFigure)
	types := make([]string, 0, len(report.FigureTypes))
	for k := range report.FigureTypes {
		types = append(types, k)
	}
	sort.Strings(types)
	for _, k := range types {
		fmt.Printf("  %-18s %d 页\n", k, report.FigureTypes[k])
	}
	if len(report.MissingFigureTypes) > 0 {
		fmt.Printf("  缺少图类型：%s\n", strings.Join(report.MissingFigureTypes, ", "))
	}
	fmt.Println()

	if len(report.DomainsMissingPage) > 0 {
		fmt.Printf("未成页的业务域 %d 个：\n", len(report.DomainsMissingPage))
		for _, d := range report.DomainsMissingPage {
			fmt.Printf("  %s\n", d)
		}
		fmt.Println()
	}
	if len(report.JourneysMissingPage) > 0 {
		fmt.Printf("未展开的业务链路 %d 条：\n", len(report.JourneysMissingPage))
		for _, j := range report.JourneysMissingPage {
			fmt.Printf("  %s\n", j)
		}
		fmt.Println()
	}
	if len(report.StateTablesMissingDiagram) > 0 {
		fmt.Printf("有状态列但无状态图 %d 张（列前 10）：\n", len(report.StateTablesMissingDiagram))
		for i, t := range report.StateTablesMissingDiagram {
			if i >= 10 {
				fmt.Printf("  …\n")
				break
			}
			fmt.Printf("  %s\n", t)
		}
		fmt.Println()
	}

	if report.Passed {
		fmt.Println("结论：通过")
		return 0
	}
	fmt.Println("结论：未达标")
	return 1
}

func cmdAuditFromArgs(args []string) int {
	fs := newFlagSet("audit")
	root := fs.String("root", ".", "仓库根目录")
	factsPath := fs.String("facts", "", "facts.json 路径")
	businessPath := fs.String("business", "", "business-model.json 路径")
	docs := fs.String("docs", "", "文档目录")
	jsonOut := fs.String("json", "", "把报告写到指定文件")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	fp := *factsPath
	if fp == "" {
		fp = filepath.Join(*root, ".codewiki", "facts.json")
	}
	raw, err := os.ReadFile(fp)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取 facts 失败: %v\n", err)
		return 1
	}
	var facts Facts
	if err := json.Unmarshal(raw, &facts); err != nil {
		fmt.Fprintf(os.Stderr, "解析 facts 失败: %v\n", err)
		return 1
	}
	dd := *docs
	if dd == "" {
		dd = filepath.Join(*root, ".codewiki", "wiki")
	}
	bp := *businessPath
	if bp == "" {
		bp = filepath.Join(*root, ".codewiki", "business-model.json")
	}
	bm := loadBusinessModelForAudit(bp)

	if *jsonOut != "" {
		links, lerr := buildLinks(&facts, nil, dd)
		if lerr != nil {
			fmt.Fprintf(os.Stderr, "构建索引失败: %v\n", lerr)
			return 1
		}
		report, rerr := runAudit(&facts, bm, links, dd)
		if rerr != nil {
			fmt.Fprintf(os.Stderr, "审计失败: %v\n", rerr)
			return 1
		}
		b, _ := json.MarshalIndent(report, "", "  ")
		if werr := os.WriteFile(*jsonOut, b, 0o644); werr != nil {
			fmt.Fprintf(os.Stderr, "写入报告失败: %v\n", werr)
			return 1
		}
	}
	return cmdAudit(&facts, bm, dd)
}
