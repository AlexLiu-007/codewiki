package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const toolVersion = "1.0.0"

const placeholderMarker = "<!-- need:"

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		usage()
		os.Exit(2)
	}
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "ask":
		os.Exit(cmdAsk(rest))
	case "audit":
		os.Exit(cmdAuditFromArgs(rest))
	case "wiki":
		os.Exit(cmdWiki(rest))
	case "generate", "gen":
		os.Exit(cmdGenerate(rest))
	case "scan":
		os.Exit(cmdScan(rest))
	case "outline":
		os.Exit(cmdOutline(rest))
	case "verify":
		os.Exit(cmdVerify(rest))
	case "serve":
		os.Exit(cmdServe(rest))
	case "enrich":
		os.Exit(cmdEnrich(rest))
	case "analyze":
		os.Exit(cmdAnalyze(rest))
	case "config":
		os.Exit(cmdConfig(rest))
	case "version", "--version", "-v":
		fmt.Printf("codewiki %s\n", toolVersion)
	case "help", "--help", "-h":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n\n", cmd)
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Print(`codewiki — 从代码生成可校验的人读文档

用法:
  codewiki generate [-root DIR] [-force] [-enrich]   一键：抽取事实 + 生成文档（推荐）
  codewiki verify   [-root DIR] [-fix] [-strict] [-json]  校验文档出处是否仍与代码一致
  codewiki serve    [-root DIR] [-port N] [-open]        本地浏览文档（带导航与搜索）
  codewiki analyze  [-root DIR] [-max-rounds N]      LLM 主动探索源码，推断业务模型
  codewiki enrich   [-root DIR] [-only SLUGS] [-dry-run]  用 LLM 补全文档中的 TODO
  codewiki config   [-provider P] [-set-key K] [-test]   配置 LLM 供应商、模型与密钥

  底层命令（CI 与调试用）:
  codewiki scan     [-root DIR] [-out FILE] [-json]   只抽取代码事实
  codewiki outline  [-root DIR] [-out DIR] [-force]   只生成文档骨架

设计原则:
  facts 可确定性重建；文档每条论断都要能追到 path:line。
  verify 发现漂移时退出码非 0，可直接当 CI 卡点。
`)
}

func cmdScan(args []string) int {
	fs := newFlagSet("scan")
	root := fs.String("root", ".", "仓库根目录")
	out := fs.String("out", "", "输出路径，默认 <root>/.codewiki/facts.json")
	asJSON := fs.Bool("json", false, "结果同时打印到 stdout")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	facts, err := buildFacts(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "scan 失败: %v\n", err)
		return 1
	}

	path := *out
	if path == "" {
		path = filepath.Join(*root, ".codewiki", "facts.json")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "无法创建输出目录: %v\n", err)
		return 1
	}
	b, err := json.MarshalIndent(facts, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "序列化失败: %v\n", err)
		return 1
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "写入失败: %v\n", err)
		return 1
	}

	fmt.Printf("已扫描 %d 个文件 / %d 行代码（%d 语言）\n", facts.Stats.Files, facts.Stats.Lines, len(facts.Stats.ByLanguage))
	fmt.Printf("  模块 %d · 符号 %d · 路由 %d · 配置 %d · 表 %d · 依赖组 %d\n",
		len(facts.Modules), len(facts.Symbols), len(facts.Routes), len(facts.Config), len(facts.Tables), len(facts.Deps))
	if facts.Git.Available {
		fmt.Printf("  git %s@%s · %d 次提交 · 脏工作区=%v\n",
			facts.Git.Branch, facts.Git.Head, facts.Git.Commits, facts.Git.WorkingDirty)
	} else {
		fmt.Println("  git 不可用：变更/热点类文档将标注为「无历史数据」")
	}
	if len(facts.Skipped) > 0 {
		fmt.Printf("  跳过 %d 项（见 skipped_manifests）\n", len(facts.Skipped))
	}
	fmt.Printf("→ %s\n", path)
	if *asJSON {
		fmt.Println(string(b))
	}
	return 0
}

func buildFacts(root string) (*Facts, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s 不是目录", abs)
	}

	files, skipped, err := walkRepo(abs)
	if err != nil {
		return nil, err
	}
	f := &Facts{
		Schema:      1,
		Tool:        "codewiki/" + toolVersion,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
		Root:        filepath.ToSlash(abs),
		Skipped:     skipped,
	}

	for i := range files {
		files[i].Module = moduleOf(files[i].Path)
	}
	f.Files = files

	for _, ff := range files {
		if isCodeLang(ff.Language) {
			b, ok := readFile(abs, ff.Path)
			if !ok {
				continue
			}
			f.Symbols = append(f.Symbols, extractSymbols(ff, b, ff.Module)...)
			f.Routes = append(f.Routes, extractRoutes(ff, b, ff.Module)...)
			f.Entrypoints = append(f.Entrypoints, detectEntrypoints([]FileFact{ff}, extractSymbols(ff, b, ff.Module))...)
		}
		b, ok := readFile(abs, ff.Path)
		if !ok {
			continue
		}
		if ff.Language == "Dotenv" || ff.Language == "YAML" || isCodeLang(ff.Language) {
			f.Config = append(f.Config, extractConfig(ff, b, ff.Module)...)
		}
		if ff.Language == "SQL" || ff.Language == "GraphQL" || isCodeLang(ff.Language) {
			f.Tables = append(f.Tables, extractTables(ff, b, ff.Module)...)
		}
	}

	known := map[string]bool{}
	for _, s := range f.Symbols {
		known[s.Name] = true
	}
	fileLines := map[string][]string{}
	for i := range f.Symbols {
		s := &f.Symbols[i]
		if s.Kind != "function" && s.Kind != "method" {
			continue
		}
		lines, ok := fileLines[s.Path]
		if !ok {
			b, ok2 := readFile(abs, s.Path)
			if !ok2 {
				continue
			}
			lines = strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
			fileLines[s.Path] = lines
		}
		s.Calls = extractCalls(lines, s.Line-1, s.End, known)
	}

	f.Config = dedupeConfig(f.Config)
	f.Tables = dedupeTables(f.Tables)
	f.Routes = dedupeRoutes(f.Routes)
	f.Deps = extractDeps(abs, f.Files)

	f.Git = collectGit(abs, f.Files)

	mods := buildModules(f.Files, f.Symbols, f.Routes, f.Config, f.Tables)
	deps := detectModuleDeps(abs, f.Files, mods)
	for i := range mods {
		mods[i].DependsOn = deps[mods[i].Name]
		mods[i].Imports = externalImports(f, mods[i].Name)
	}
	f.Modules = mods

	f.Capabilities = collectCapabilities(f)
	f.Vocabulary = collectVocabulary(f)

	langs := langStats(f.Files)
	f.Stats = Stats{Files: 0, Lines: 0, ByLanguage: langs}
	for _, l := range langs {
		f.Stats.Files += l.Files
		f.Stats.Lines += l.Lines
	}
	return f, nil
}

func externalImports(f *Facts, mod string) []string {

	var out []string
	seen := map[string]bool{}
	for _, g := range f.Deps {
		if moduleOf(g.Manifest) != mod {
			continue
		}
		for _, d := range g.Deps {
			if d.Scope != "runtime" || seen[d.Name] {
				continue
			}
			seen[d.Name] = true
			out = append(out, d.Name)
		}
	}
	sort.Strings(out)
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func dedupeRoutes(in []Route) []Route {
	seen := map[string]bool{}
	var out []Route
	for _, r := range in {
		k := r.Method + " " + r.Path
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, r)
	}
	return out
}

func dedupeConfig(in []ConfigItem) []ConfigItem {

	byName := map[string]*ConfigItem{}
	order := []string{}
	for _, c := range in {
		cur, seen := byName[c.Name]
		if !seen {
			cc := c
			byName[c.Name] = &cc
			order = append(order, c.Name)
			continue
		}
		isCode := c.Source == "env" || c.Source == "k8s"
		curIsCode := cur.Source == "env" || cur.Source == "k8s"
		if isCode && !curIsCode {

			if cur.Default != "" && c.Default == "" {
				c.Default = cur.Default
			}
			*cur = c
		} else if !isCode && curIsCode && c.Default != "" && cur.Default == "" {
			cur.Default = c.Default
		}
	}
	out := make([]ConfigItem, 0, len(byName))
	for _, n := range order {
		out = append(out, *byName[n])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func dedupeTables(in []Table) []Table {

	priority := map[string]int{"sql": 3, "orm": 2, "prisma": 2, "struct": 1, "sql-alter": 0}
	best := map[string]Table{}
	order := []string{}
	for _, t := range in {
		cur, seen := best[t.Name]
		if !seen {
			best[t.Name] = t
			order = append(order, t.Name)
			continue
		}

		if len(t.Columns) > len(cur.Columns) ||
			(len(t.Columns) == len(cur.Columns) && priority[t.Source] > priority[cur.Source]) {

			merged := t
			for _, c := range cur.Columns {
				if !containsStr(merged.Columns, c) {
					merged.Columns = append(merged.Columns, c)
				}
			}
			best[t.Name] = merged
		}
	}
	out := make([]Table, 0, len(best))
	for _, name := range order {
		out = append(out, best[name])
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
