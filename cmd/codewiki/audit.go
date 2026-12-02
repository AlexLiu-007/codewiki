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

type AuditReport struct {
	Pages                     int      `json:"pages"`
	Gates                     []Gate   `json:"gates"`
	Passed                    bool     `json:"passed"`
	UncoveredRoutes           []string `json:"uncovered_routes"`
	UncoveredTables           []string `json:"uncovered_tables"`
	StateTablesMissingDiagram []string `json:"state_tables_missing_diagram"`
	FigureTypes               map[string]int `json:"figure_types"`
	AvgNodesPerFigure         float64  `json:"avg_nodes_per_figure"`
	TotalFigures              int      `json:"total_figures"`
	TotalUncited              int      `json:"total_uncited"`
}

var qualityTargets = struct {
	RouteCoverage  float64
	TableCoverage  float64
	SymbolDensity  float64
	IdentDensity   float64
	CiteDensity    float64
	StateCoverage  float64
	MinNodeDensity float64
	MaxUncitedRate float64
}{
	RouteCoverage:  0.60,
	TableCoverage:  0.60,
	SymbolDensity:  12.0,
	IdentDensity:   12.0,
	CiteDensity:    2.0,
	StateCoverage:  0.50,
	MinNodeDensity: 6.0,
	MaxUncitedRate: 0.35,
}

func runAudit(f *Facts, links *WikiLinks, outDir string) (*AuditReport, error) {
	r := &AuditReport{
		Pages:       len(links.Pages),
		FigureTypes: map[string]int{},
	}

	routeSet := map[string]bool{}
	for _, rt := range f.Routes {
		routeSet[rt.Path] = true
	}
	tableSet := map[string]bool{}
	for _, t := range f.Tables {
		tableSet[t.Name] = true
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
		for _, ft := range p.FigTypes {
			r.FigureTypes[ft]++
		}
		r.TotalFigures += p.Figures
		r.TotalUncited += p.Uncited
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
			if ft == "stateDiagram" || ft == "stateDiagram-v2" {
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

	totalChars := 0
	totalCites := 0
	totalIdents := 0
	totalClaims := 0
	for _, p := range links.Pages {
		totalChars += p.Chars
		totalCites += p.Cites
		totalIdents += len(p.Symbols)
		totalClaims += p.Uncited
	}

	if nodes, figs := figureNodeStats(outDir); figs > 0 {
		r.AvgNodesPerFigure = float64(nodes) / float64(figs)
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

	routeCov := ratio(len(coveredRoutes), len(routeSet))
	tableCov := ratio(len(coveredTables), len(tableSet))

	identDens := perK(totalIdents, totalChars)
	citeDens := perK(totalCites, totalChars)
	stateCov := ratio(len(stateCovered), len(stateTables))
	symPerPage := 0.0
	if len(links.Pages) > 0 {
		symPerPage = float64(len(coveredSymbols)) / float64(len(links.Pages))
	}
	uncitedRate := ratio(totalClaims, totalClaims+totalCites)

	r.Gates = []Gate{
		{Name: "路由覆盖", Value: routeCov * 100, Target: qualityTargets.RouteCoverage * 100, Unit: "%", Pass: routeCov >= qualityTargets.RouteCoverage},
		{Name: "数据表覆盖", Value: tableCov * 100, Target: qualityTargets.TableCoverage * 100, Unit: "%", Pass: tableCov >= qualityTargets.TableCoverage},
		{Name: "符号密度", Value: symPerPage, Target: qualityTargets.SymbolDensity, Unit: "/页", Pass: symPerPage >= qualityTargets.SymbolDensity},
		{Name: "状态机覆盖", Value: stateCov * 100, Target: qualityTargets.StateCoverage * 100, Unit: "%", Pass: stateCov >= qualityTargets.StateCoverage},
		{Name: "标识符密度", Value: identDens, Target: qualityTargets.IdentDensity, Unit: "/千字", Pass: identDens >= qualityTargets.IdentDensity},
		{Name: "出处密度", Value: citeDens, Target: qualityTargets.CiteDensity, Unit: "/千字", Pass: citeDens >= qualityTargets.CiteDensity},
		{Name: "图节点密度", Value: r.AvgNodesPerFigure, Target: qualityTargets.MinNodeDensity, Unit: "节点/图", Pass: r.AvgNodesPerFigure >= qualityTargets.MinNodeDensity},
		{Name: "无出处断言率", Value: uncitedRate * 100, Target: qualityTargets.MaxUncitedRate * 100, Unit: "%", Pass: uncitedRate <= qualityTargets.MaxUncitedRate},
	}

	r.Passed = true
	for _, g := range r.Gates {
		if !g.Pass {
			r.Passed = false
		}
	}
	return r, nil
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

func cmdAudit(f *Facts, outDir string) int {
	links, err := buildLinks(f, nil, outDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "构建索引失败: %v\n", err)
		return 1
	}
	report, err := runAudit(f, links, outDir)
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
		fmt.Printf("  %s %-12s %8.1f %-8s 目标 ≥ %.1f\n", mark, g.Name, g.Value, g.Unit, g.Target)
	}
	fmt.Println()

	fmt.Printf("图：%d 张，平均 %.1f 节点/图\n", report.TotalFigures, report.AvgNodesPerFigure)
	types := make([]string, 0, len(report.FigureTypes))
	for k := range report.FigureTypes {
		types = append(types, k)
	}
	sort.Strings(types)
	for _, k := range types {
		fmt.Printf("  %-16s %d 页\n", k, report.FigureTypes[k])
	}
	fmt.Println()

	if len(report.UncoveredRoutes) > 0 {
		fmt.Printf("未覆盖路由 %d 条：\n", len(report.UncoveredRoutes))
		for i, r := range report.UncoveredRoutes {
			if i >= 12 {
				fmt.Printf("  … 共 %d 条\n", len(report.UncoveredRoutes))
				break
			}
			fmt.Printf("  %s\n", r)
		}
		fmt.Println()
	}
	if len(report.UncoveredTables) > 0 {
		fmt.Printf("未覆盖数据表 %d 张：\n", len(report.UncoveredTables))
		for i, t := range report.UncoveredTables {
			if i >= 15 {
				fmt.Printf("  … 共 %d 张\n", len(report.UncoveredTables))
				break
			}
			fmt.Printf("  %s\n", t)
		}
		fmt.Println()
	}
	if len(report.StateTablesMissingDiagram) > 0 {
		fmt.Printf("有状态列但无状态图 %d 张：\n", len(report.StateTablesMissingDiagram))
		for i, t := range report.StateTablesMissingDiagram {
			if i >= 12 {
				fmt.Printf("  … 共 %d 张\n", len(report.StateTablesMissingDiagram))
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
	if *jsonOut != "" {
		links, lerr := buildLinks(&facts, nil, dd)
		if lerr != nil {
			fmt.Fprintf(os.Stderr, "构建索引失败: %v\n", lerr)
			return 1
		}
		report, rerr := runAudit(&facts, links, dd)
		if rerr != nil {
			fmt.Fprintf(os.Stderr, "审计失败: %v\n", rerr)
			return 1
		}
		b, _ := json.MarshalIndent(report, "", "  ")
		if err := os.WriteFile(*jsonOut, b, 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "写入报告失败: %v\n", err)
			return 1
		}
	}
	return cmdAudit(&facts, dd)
}
