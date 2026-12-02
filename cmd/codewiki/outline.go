package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return fs
}

type docSpec struct {
	Slug      string
	Title     string
	Audience  string
	Questions []string
}

var docSuite = []docSpec{
	{
		Slug: "01-business", Title: "业务说明", Audience: "产品、新同事、外部对接方",
		Questions: []string{
			"这个系统替谁解决什么问题？一句话价值主张。",
			"核心业务对象（名词）有哪些，各自生命周期？",
			"主要用例（动词）与触发方式是什么？",
			"有哪些业务规则/不变式是代码强制执行的？违反了会怎样？",
			"术语表：同一个概念在代码里叫 A、在业务里叫 B 时，必须列出映射。",
		},
	},
	{
		Slug: "02-architecture", Title: "架构总览", Audience: "工程师、架构评审",
		Questions: []string{
			"C4 三层：系统上下文、容器、组件。用模块事实画真实边界。",
			"模块间依赖方向是什么？有没有环？哪个模块是被依赖的核心？",
			"技术选型与理由（ADR 式记录），尤其是那些「不显然」的选择。",
			"横切关注点放在哪：认证、日志、错误处理、配置加载。",
		},
	},
	{
		Slug: "03-detailed-design", Title: "详细设计", Audience: "接手实现的工程师",
		Questions: []string{
			"逐模块：职责边界、对外暴露的符号、内部关键类型。",
			"每个关键函数的输入/输出/副作用/失败模式。",
			"数据流：一次请求从入口到落库经过哪些层？",
			"并发与事务：锁、事务边界、幂等性在哪里保证？",
			"异常路径：错误如何传播、如何被转成对外错误码。",
		},
	},
	{
		Slug: "04-data-model", Title: "数据模型", Audience: "后端、数据分析、DBA",
		Questions: []string{
			"实体关系图（表/集合/模型）与主外键。",
			"每个字段的语义、约束、默认值。",
			"schema 演进史：迁移文件按时间排列，说明每次改动的动机。",
			"数据生命周期：何时创建、何时归档/删除、保留多久。",
		},
	},
	{
		Slug: "05-api-reference", Title: "接口参考", Audience: "前端、外部集成方、测试",
		Questions: []string{
			"每个 HTTP/gRPC/CLI/事件端点的：方法、路径、入参、出参、错误码。",
			"鉴权方式与需要的权限。",
			"所有错误码汇总表，逐个说明触发条件与处理建议。",
			"限流、分页、幂等键等约定。",
		},
	},
	{
		Slug: "06-workflows", Title: "端到端流程", Audience: "所有人",
		Questions: []string{
			"挑 3-5 条最重要的业务流程，画时序（参与者 → 模块 → 存储 → 外部系统）。",
			"异步与定时任务：谁触发、多久一次、失败怎么重试。",
			"外部集成点：第三方 API、消息队列、文件系统，各自的契约与降级。",
		},
	},
	{
		Slug: "07-operations", Title: "运维与配置", Audience: "SRE、值班同学",
		Questions: []string{
			"配置矩阵：每个环境变量的用途、默认值、缺省后果、是否必填。",
			"部署拓扑与启动顺序。",
			"可观测性：日志在哪、关键指标有哪些、如何判断「它坏了」。",
			"故障排查手册：症状 → 可能原因 → 检查命令 → 处置动作。",
			"发布与回滚步骤。",
		},
	},
	{
		Slug: "08-quality", Title: "质量与风险", Audience: "Tech Lead、评审者",
		Questions: []string{
			"测试地图：哪些行为被测试覆盖，哪些是空白（用测试文件与符号事实对照）。",
			"信任边界：不可信输入从哪进入，在哪校验。",
			"已知技术债与风险点，按影响 × 概率排序。",
			"性能敏感路径与已观测到的瓶颈。",
		},
	},
	{
		Slug: "09-change-impact", Title: "变更影响分析", Audience: "要改代码的人",
		Questions: []string{
			"热点文件：提交最频繁的文件往往是最脆弱的地方。",
			"反查表：改某个符号/表/配置，会波及哪些模块与端点。",
			"新增一个端点/一张表/一个配置项的完整 checklist。",
		},
	},
	{
		Slug: "10-onboarding", Title: "入门导览", Audience: "第一天上班的人",
		Questions: []string{
			"5 分钟跑起来：依赖、命令、验证成功的标志。",
			"阅读路线：按依赖顺序推荐读哪 5-8 个文件，每个文件看什么。",
			"常见任务 how-to：加一个字段、加一个端点、加一个配置。",
			"踩坑清单：新手最容易搞错的 5 件事。",
		},
	},
}

func cmdOutline(args []string) int {
	fs := newFlagSet("outline")
	root := fs.String("root", ".", "仓库根目录")
	out := fs.String("out", "", "文档输出目录；默认 .codewiki/docs，也可是上次 outline 设定的位置")
	force := fs.Bool("force", false, "覆盖已存在的文档")
	factsPath := fs.String("facts", "", "facts.json 路径，默认 <root>/.codewiki/facts.json")
	businessPath := fs.String("business", "", "business-model.json 路径，默认 <root>/.codewiki/business-model.json")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	fp := *factsPath
	if fp == "" {
		fp = filepath.Join(*root, ".codewiki", "facts.json")
	}
	f, err := loadFacts(fp)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取 facts 失败（先跑 codewiki scan）: %v\n", err)
		return 1
	}

	bm := loadBusinessModel(*root, *businessPath)

	dir := resolveDocsDir(*root, *out)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "创建目录失败: %v\n", err)
		return 1
	}

	cfg := loadConfig(*root)
	cfg.DocsDir = dir
	if err := saveConfig(*root, cfg); err != nil {
		fmt.Fprintf(os.Stderr, "警告：无法保存配置: %v\n", err)
	}

	written, skipped := 0, 0
	for _, spec := range docSuite {
		path := filepath.Join(dir, spec.Slug+".md")
		subdir := filepath.Join(dir, spec.Slug)
		_, errFile := os.Stat(path)
		_, errDir := os.Stat(subdir)
		if !*force && (errFile == nil || errDir == nil) {
			skipped++
			continue
		}
		body := safeRender(spec, f, bm)
		n, werr := writeDoc(dir, spec, body)
		if werr != nil {
			fmt.Fprintf(os.Stderr, "写入 %s 失败: %v\n", path, werr)
			return 1
		}
		written += n
	}

	if err := writeWikiIndex(dir); err != nil {
		fmt.Fprintf(os.Stderr, "写入目录索引失败: %v\n", err)
	}

	idx := renderIndex(f)
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(idx), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "写入索引失败: %v\n", err)
		return 1
	}
	fmt.Printf("文档骨架：写入 %d 篇，跳过 %d 篇（已存在，用 -force 覆盖）\n→ %s\n", written, skipped, dir)
	if skipped > 0 {
		fmt.Println("提示：跳过的是你已有的内容，codewiki 不会静默覆盖人工撰写。")
	}
	return 0
}

func writeDoc(dir string, spec docSpec, body string) (int, error) {
	lines := strings.Split(body, "\n")
	hasManySections := strings.Count(body, "\n### ") >= 6
	if len(lines) <= 900 || !hasManySections {
		return 1, os.WriteFile(filepath.Join(dir, spec.Slug+".md"), []byte(body), 0o644)
	}

	subdir := filepath.Join(dir, spec.Slug)
	if err := os.MkdirAll(subdir, 0o755); err != nil {
		return 0, err
	}
	os.Remove(filepath.Join(dir, spec.Slug+".md"))

	firstSub := strings.Index(body, "\n### ")
	head := body[:firstSub+1]
	rest := body[firstSub+1:]

	if err := os.WriteFile(filepath.Join(subdir, "00-概览.md"), []byte(head), 0o644); err != nil {
		return 0, err
	}
	n := 1

	for _, chunk := range splitByHeading(rest) {
		title := headingOf(chunk)
		if title == "" {
			continue
		}
		name := fmt.Sprintf("%02d-%s.md", n, safeFileName(title))
		if err := os.WriteFile(filepath.Join(subdir, name), []byte(chunk), 0o644); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func splitByHeading(s string) []string {
	parts := strings.Split(s, "\n### ")
	var out []string
	for i, p := range parts {
		if i == 0 && strings.TrimSpace(p) == "" {
			continue
		}
		if i > 0 {
			p = "### " + p
		}
		out = append(out, p)
	}
	return out
}

func headingOf(chunk string) string {
	for _, ln := range strings.Split(chunk, "\n") {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "### ") {
			return strings.TrimSpace(strings.TrimPrefix(t, "### "))
		}
	}
	return ""
}

func safeFileName(s string) string {
	r := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "*", "", "?", "", "\"", "", "<", "", ">", "", "|", "-", "`", "")
	s = r.Replace(s)
	s = collapseSpaces(s)
	if len([]rune(s)) > 40 {
		s = string([]rune(s)[:40])
	}
	return s
}

func writeWikiIndex(dir string) error {
	type pageNode struct {
		File  string `json:"file"`
		Title string `json:"title"`
	}
	type groupNode struct {
		Title string     `json:"title"`
		Pages []pageNode `json:"pages"`
	}
	type wikiIndex struct {
		Groups []groupNode `json:"groups"`
	}

	idx := wikiIndex{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasSuffix(name, ".md") {
			if name == "README.md" {
				continue
			}
			title := strings.TrimSuffix(name, ".md")
			idx.Groups = append(idx.Groups, groupNode{Title: title, Pages: []pageNode{{File: name, Title: title}}})
			continue
		}
		if !e.IsDir() {
			continue
		}
		g := groupNode{Title: name}
		files, _ := os.ReadDir(filepath.Join(dir, name))
		for _, f := range files {
			if !strings.HasSuffix(f.Name(), ".md") {
				continue
			}
			p := filepath.Join(dir, name, f.Name())
			b, _ := os.ReadFile(p)
			t := firstH1(string(b))
			if t == "" {
				t = strings.TrimSuffix(f.Name(), ".md")
			}
			g.Pages = append(g.Pages, pageNode{File: name + "/" + f.Name(), Title: t})
		}
		if len(g.Pages) > 0 {
			idx.Groups = append(idx.Groups, g)
		}
	}

	b, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "wiki.json"), append(b, '\n'), 0o644)
}

func firstH1(md string) string {
	for _, ln := range strings.Split(md, "\n") {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "# ") && !strings.HasPrefix(t, "## ") {
			return strings.TrimSpace(strings.TrimPrefix(t, "# "))
		}
	}
	return ""
}

func loadFacts(path string) (*Facts, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f Facts
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	if f.Schema != 1 {
		return nil, fmt.Errorf("facts schema 版本不支持: %d", f.Schema)
	}
	return &f, nil
}

func srcTag(root, path string, start, end int) string {
	b, ok := readFile(root, path)
	if !ok {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	if start < 1 || end < start || end > len(lines) {
		return ""
	}
	h := blockHash(lines, start, end)
	anchor := ""
	for i := start - 1; i < end && i < len(lines); i++ {
		if t := strings.TrimSpace(lines[i]); t != "" {
			anchor = sanitizeAnchor(t)
			break
		}
	}
	if anchor == "" {
		return ""
	}
	return fmt.Sprintf("<!-- src: %s:%d-%d sha:%s anchor:\"%s\" -->", path, start, end, h, anchor)
}

func segmentSHA(root, path string, start, end int) string {
	b, ok := readFile(root, path)
	if !ok {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	if start < 1 || end < start || end > len(lines) {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.Join(lines[start-1:end], "\n")))
	return hex.EncodeToString(sum[:])[:8]
}

func shortSHA(s string) string {
	if len(s) >= 7 {
		return s[:7]
	}
	return s
}

func renderIndex(f *Facts) string {
	var b strings.Builder
	b.WriteString("# 文档索引\n\n")
	b.WriteString("> 由 codewiki 依据代码事实生成骨架，正文需人工/模型补齐。\n")
	b.WriteString("> 每条论断附 `<!-- src: path:start-end sha:... -->` 出处；`codewiki verify` 会校验其是否仍准确。\n\n")
	b.WriteString("## 仓库快照\n\n")
	b.WriteString("| 项 | 值 |\n|---|---|\n")
	b.WriteString(fmt.Sprintf("| 文件数 | %d |\n", f.Stats.Files))
	b.WriteString(fmt.Sprintf("| 代码行 | %d |\n", f.Stats.Lines))
	b.WriteString(fmt.Sprintf("| 模块数 | %d |\n", len(f.Modules)))
	b.WriteString(fmt.Sprintf("| 端点 | %d |\n", len(f.Routes)))
	b.WriteString(fmt.Sprintf("| 配置项 | %d |\n", len(f.Config)))
	b.WriteString(fmt.Sprintf("| 数据表 | %d |\n", len(f.Tables)))
	if f.Git.Available {
		b.WriteString(fmt.Sprintf("| git | `%s` @ `%s`，%d 次提交 |\n", f.Git.Branch, f.Git.Head, f.Git.Commits))
	} else {
		b.WriteString("| git | 无仓库历史 |\n")
	}
	b.WriteString(fmt.Sprintf("\n生成时间：%s\n\n", f.GeneratedAt))

	b.WriteString("## 语言构成\n\n| 语言 | 文件 | 代码行 |\n|---|---:|---:|\n")
	for _, l := range f.Stats.ByLanguage {
		b.WriteString(fmt.Sprintf("| %s | %d | %d |\n", l.Language, l.Files, l.Code))
	}
	b.WriteString("\n## 文档清单\n\n")
	for i, s := range docSuite {
		b.WriteString(fmt.Sprintf("%d. [%s](./%s.md) — 读者：%s\n", i+1, s.Title, s.Slug, s.Audience))
	}
	return b.String()
}

func factsWithoutTests(f *Facts) *Facts {
	out := *f
	var syms []Symbol
	for _, s := range f.Symbols {
		if !isTestPath(s.Path) {
			syms = append(syms, s)
		}
	}
	out.Symbols = syms
	var routes []Route
	for _, r := range f.Routes {
		if !isTestPath(r.File) {
			routes = append(routes, r)
		}
	}
	out.Routes = routes
	var eps []Entrypoint
	for _, e := range f.Entrypoints {
		if !isTestPath(e.File) {
			eps = append(eps, e)
		}
	}
	out.Entrypoints = eps
	var tables []Table
	for _, tb := range f.Tables {
		if !isTestPath(tb.File) {
			tables = append(tables, tb)
		}
	}
	out.Tables = tables
	return &out
}

func renderDoc(spec docSpec, f *Facts, bm *BusinessModel) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("# %s\n\n", spec.Title))
	b.WriteString(fmt.Sprintf("> **读者**：%s\n>\n", spec.Audience))
	b.WriteString("> **状态**：由代码事实生成，每条论断附出处。\n\n")
	b.WriteString("---\n\n")

	ff := f
	if spec.Slug != "08-quality" {
		ff = factsWithoutTests(f)
	}

	switch spec.Slug {
	case "01-business":
		b.WriteString(renderBusiness(ff, bm))
	case "02-architecture":
		b.WriteString(renderArchitecture(ff, bm))
	case "03-detailed-design":
		b.WriteString(renderDetailed(ff, bm))
	case "04-data-model":
		b.WriteString(renderDataModel(ff))
	case "05-api-reference":
		b.WriteString(renderAPI(ff))
	case "06-workflows":
		b.WriteString(renderWorkflows(ff))
	case "07-operations":
		b.WriteString(renderOps(ff))
	case "08-quality":
		b.WriteString(renderQuality(ff))
	case "09-change-impact":
		b.WriteString(renderImpact(ff))
	case "10-onboarding":
		b.WriteString(renderOnboarding(ff))
	}
	return b.String()
}

func loadBusinessModel(root, explicit string) *BusinessModel {
	p := explicit
	if p == "" {
		p = filepath.Join(root, ".codewiki", "business-model.json")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var bm BusinessModel
	if err := json.Unmarshal(b, &bm); err != nil {
		return nil
	}
	if len(bm.Domains) == 0 {
		return nil
	}
	if bm.Product.Purpose == "" {
		for _, d := range bm.Domains {
			if d.Purpose != "" {
				bm.Product.Purpose = d.Purpose
				break
			}
		}
	}
	if bm.Product.Name == "" {
		bm.Product.Name = "本系统"
	}
	return &bm
}

func moduleTable(f *Facts) string {
	var b strings.Builder
	b.WriteString("| 模块 | 文件 | 行数 | 语言 | 依赖的其他模块 |\n|---|---:|---:|---|---|\n")
	for _, m := range f.Modules {
		dep := strings.Join(m.DependsOn, ", ")
		if dep == "" {
			dep = "—"
		}
		b.WriteString(fmt.Sprintf("| `%s` | %d | %d | %s | %s |\n",
			m.Name, m.Files, m.Lines, strings.Join(m.Languages, "/"), dep))
	}
	return b.String()
}

func firstFileInModule(f *Facts, mod string) string {
	for _, ff := range f.Files {
		if ff.Module == mod && isCodeLang(ff.Language) && !isTestPath(ff.Path) {
			return ff.Path
		}
	}
	for _, ff := range f.Files {
		if ff.Module == mod {
			return ff.Path
		}
	}
	return ""
}

func fileSHA(f *Facts, path string) string {
	for _, ff := range f.Files {
		if ff.Path == path {
			return ff.SHA
		}
	}
	return ""
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func lineCount(root, path string) int {
	b, ok := readFile(root, path)
	if !ok {
		return 0
	}
	return len(strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n"))
}

func renderBusiness(f *Facts, bm *BusinessModel) string {
	var b strings.Builder

	b.WriteString("## 系统定位\n\n")
	if bm != nil && bm.Product.Purpose != "" {
		b.WriteString("**" + bm.Product.Purpose + "**\n\n")
		if bm.Product.Problem != "" {
			b.WriteString(bm.Product.Problem + "\n\n")
		}
		if len(bm.Product.CoreConcepts) > 0 {
			b.WriteString("**核心概念**：\n\n")
			for _, c := range bm.Product.CoreConcepts {
				b.WriteString("- " + c + "\n")
			}
			b.WriteString("\n")
		}
		if len(bm.Product.Audience) > 0 {
			b.WriteString("**使用者**：" + strings.Join(bm.Product.Audience, "、") + "\n\n")
		}
	} else {
		b.WriteString("<!-- need: 一两句话说明系统为谁解决什么问题 -->\n\n")
	}

	if bm == nil {
		b.WriteString("## 业务域与模块映射\n\n代码里的模块边界是最硬的事实，先照实列出，再说明每个模块承担的业务职责。\n\n")
		b.WriteString(moduleTable(f))
		b.WriteString("\n")
		for _, m := range f.Modules {
			p := firstFileInModule(f, m.Name)
			if p == "" {
				continue
			}
			b.WriteString(fmt.Sprintf("### `%s`\n\n", m.Name))
			b.WriteString("<!-- need: 这个模块对业务意味着什么（不是技术职责，是业务职责） -->\n\n")
			b.WriteString(srcTag(f.Root, p, 1, 1))
			b.WriteString("\n\n")
		}
		b.WriteString(renderBusinessTables(f))
		return b.String()
	}

	if len(bm.Journeys) > 0 {
		b.WriteString("## 核心业务链路\n\n")
		b.WriteString("> 从用户视角看，系统被这样使用。\n\n")
		for i, j := range bm.Journeys {
			b.WriteString(fmt.Sprintf("### %d. %s\n\n", i+1, j.Name))
			if j.Value != "" {
				b.WriteString(j.Value + "\n\n")
			}
			b.WriteString("```mermaid\nflowchart LR\n")
			limit := len(j.Steps)
			if limit > 6 {
				limit = 6
			}
			for k := 0; k < limit; k++ {
				b.WriteString(fmt.Sprintf("  J%d_%d[\"%s\"]\n", i, k, mermaidLabelWide(j.Steps[k])))
			}
			for k := 1; k < limit; k++ {
				b.WriteString(fmt.Sprintf("  J%d_%d --> J%d_%d\n", i, k-1, i, k))
			}
			b.WriteString("```\n\n")
			if len(j.Steps) > 0 {
				b.WriteString("流程：" + strings.Join(j.Steps, " → ") + "\n\n")
			}
		}
	}

	b.WriteString("## 业务能力域\n\n")
	b.WriteString(fmt.Sprintf("> 以下 %d 个业务域由 LLM 阅读源码后归纳，不是按目录划分。\n\n", len(bm.Domains)))
	b.WriteString("| 业务域 | 解决的业务问题 | 核心实体 |\n|---|---|---|\n")
	for _, d := range bm.Domains {
		ents := strings.Join(d.Entities, "、")
		if ents == "" {
			ents = "—"
		}
		b.WriteString(fmt.Sprintf("| **%s** | %s | %s |\n", d.Name, d.Purpose, ents))
	}
	b.WriteString("\n")

	if dg, ok := renderDomainGraph(bm); ok {
		b.WriteString("业务域之间的关系：\n\n")
		b.WriteString(dg)
	}

	for _, d := range bm.Domains {
		b.WriteString(fmt.Sprintf("### %s\n\n", d.Name))
		if d.Purpose != "" {
			b.WriteString(d.Purpose + "\n\n")
		}
		if len(d.Capabilities) > 0 {
			b.WriteString("**能做什么**：\n\n")
			for _, c := range d.Capabilities {
				b.WriteString("- " + c + "\n")
			}
			b.WriteString("\n")
		}
		if len(d.RoutesSample) > 0 {
			b.WriteString("**代表接口**：" + wrapAll(d.RoutesSample) + "\n\n")
		}
		if d.Key != "" {
			b.WriteString(fmt.Sprintf("**代码标识**：`%s`\n\n", d.Key))
		}
		for _, ev := range d.Evidence {
			if tag := evidenceTag(f, ev); tag != "" {
				b.WriteString(tag + "\n")
			}
		}
		b.WriteString("\n")
	}

	b.WriteString("## 核心业务对象\n\n")
	if len(bm.Entities) > 0 {
		b.WriteString("| 业务对象 | 含义 | 状态/生命周期 |\n|---|---|---|\n")
		for _, e := range bm.Entities {
			states := strings.Join(e.States, " → ")
			if states == "" {
				states = "—"
			}
			b.WriteString(fmt.Sprintf("| **%s** | %s | %s |\n", e.Name, e.Meaning, states))
		}
		b.WriteString("\n")
	} else {
		b.WriteString("<!-- need: 核心业务对象及其生命周期 -->\n\n")
	}

	b.WriteString("## 业务规则\n\n")
	if len(bm.Rules) > 0 {
		b.WriteString("| 规则 | 强制点 |\n|---|---|\n")
		for _, r := range bm.Rules {
			at := r.EnforcedAt
			if at == "" {
				at = "—"
			}
			b.WriteString(fmt.Sprintf("| %s | %s |\n", r.Rule, at))
		}
		b.WriteString("\n")
	} else {
		b.WriteString("<!-- need: 代码中强制执行的业务规则 -->\n\n")
	}

	b.WriteString("## 术语表\n\n")
	b.WriteString("| 业务术语 | 代码标识 | 备注 |\n|---|---|---|\n")
	for _, d := range bm.Domains {
		b.WriteString(fmt.Sprintf("| %s | `%s` | |\n", d.Name, d.Key))
	}
	return b.String()
}

func firstNonTestConfig(f *Facts) (ConfigItem, bool) {
	var fallback *ConfigItem
	for i := range f.Config {
		c := f.Config[i]
		if isTestPath(c.File) {
			continue
		}
		if isToolingPath(c.File) {
			if fallback == nil {
				fallback = &c
			}
			continue
		}
		return c, true
	}
	if fallback != nil {
		return *fallback, true
	}
	return ConfigItem{}, false
}

func isToolingPath(rel string) bool {
	low := strings.ToLower(rel)
	for _, seg := range []string{"scripts/", "tools/", "build/", "ci/", "hack/", "makefile"} {
		if strings.Contains(low, seg) {
			return true
		}
	}
	return false
}

func mermaidLabel(s string) string {
	s = strings.ReplaceAll(s, `"`, "'")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "[", "(")
	s = strings.ReplaceAll(s, "]", ")")
	s = collapseSpaces(s)
	r := []rune(s)
	if len(r) > 18 {
		s = string(r[:18]) + "…"
	}
	return s
}

func evidenceTag(f *Facts, ref string) string {
	i := strings.LastIndex(ref, ":")
	if i <= 0 {
		return ""
	}
	path := ref[:i]
	if isTestPath(path) {
		return ""
	}
	rest := ref[i+1:]
	start, end := 0, 0
	if j := strings.Index(rest, "-"); j > 0 {
		start = atoiSafe(rest[:j])
		end = atoiSafe(rest[j+1:])
	} else {
		start = atoiSafe(rest)
		end = start
	}
	if start < 1 {
		return ""
	}
	if end < start {
		end = start
	}
	return srcTag(f.Root, path, start, end)
}

func renderBusinessTables(f *Facts) string {
	var b strings.Builder
	b.WriteString("## 核心业务对象\n\n")
	if len(f.Tables) > 0 {
		b.WriteString("以下数据表由代码/迁移中抽取，可作为业务对象的候选起点：\n\n")
		for _, t := range f.Tables {
			b.WriteString(fmt.Sprintf("- `%s`（%s，%s）\n", t.Name, t.Source, t.File))
		}
	} else {
		b.WriteString("<!-- need: 核心业务对象 -->\n")
	}
	b.WriteString("\n<!-- need: 为每个对象补一句业务语义、生命周期（创建→流转→归档） -->\n\n")
	b.WriteString("## 业务规则与不变式\n\n")
	b.WriteString("> 只写代码里真正强制执行的规则。每条都要能指到校验代码。\n\n")
	b.WriteString("| 规则 | 强制点（文件:行） | 违反后果 |\n|---|---|---|\n")
	
	b.WriteString("## 术语表\n\n")
	b.WriteString("| 业务术语 | 代码标识符 | 备注 |\n|---|---|---|\n")
	
	return b.String()
}

func renderArchitecture(f *Facts, bm *BusinessModel) string {
	var b strings.Builder
	mods := append([]Module(nil), f.Modules...)
	sort.Slice(mods, func(i, j int) bool { return mods[i].Files > mods[j].Files })

	if bm != nil && len(bm.Domains) > 0 {
		b.WriteString("## 功能分解\n\n")
		b.WriteString("> 从业务域与能力清单推导。\n\n")
		if capMap, ok := renderCapabilityMap(bm); ok {
			b.WriteString(capMap)
		}
	}

	b.WriteString("## 系统上下文\n\n")
	if bm != nil && (len(bm.Actors) > 0 || len(bm.Externals) > 0) {
		name := bm.Product.Name
		if name == "" {
			name = "本系统"
		}
		b.WriteString("```mermaid\nflowchart LR\n")
		b.WriteString(fmt.Sprintf("  SYS[\"%s\"]\n", mermaidLabel(name)))
		for i, a := range bm.Actors {
			b.WriteString(fmt.Sprintf("  A%d[\"%s\"] --> SYS\n", i, mermaidLabel(a.Name)))
		}
		for i, e := range bm.Externals {
			b.WriteString(fmt.Sprintf("  SYS --> E%d[\"%s\"]\n", i, mermaidLabel(e.Name)))
		}
		b.WriteString("```\n\n")

		if len(bm.Actors) > 0 {
			b.WriteString("### 参与者\n\n| 角色 | 识别方式 |\n|---|---|\n")
			for _, a := range bm.Actors {
				how := a.How
				if how == "" {
					how = "—"
				}
				b.WriteString(fmt.Sprintf("| **%s** | %s |\n", a.Name, how))
			}
			b.WriteString("\n")
		}
		if len(bm.Externals) > 0 {
			b.WriteString("### 外部依赖\n\n| 系统 | 依据 |\n|---|---|\n")
			for _, e := range bm.Externals {
				ev := e.Evidence
				if ev == "" {
					ev = "—"
				}
				b.WriteString(fmt.Sprintf("| %s | %s |\n", e.Name, ev))
			}
			b.WriteString("\n")
		}
	} else {
		b.WriteString("```mermaid\nflowchart LR\n")
		b.WriteString("  U[使用者] --> S[本系统]\n")
		b.WriteString("  S --> X[外部系统]\n")
		b.WriteString("```\n\n")
		b.WriteString("<!-- need: 系统参与者与外部依赖 -->\n\n")
	}

	if bm != nil && bm.Notes != "" {
		b.WriteString("## 架构判断\n\n" + bm.Notes + "\n\n")
	}

	b.WriteString("## 分层架构\n\n")
	if layer, ok := renderLayerDiagram(f); ok {
		b.WriteString(layer)
	}

	b.WriteString("## 容器/组件视图\n\n")
	b.WriteString("模块事实来自 import 关系推导，是最可信的结构信息：\n\n")
	b.WriteString(moduleTable(f))
	b.WriteString("\n```mermaid\nflowchart TD\n")
	for _, m := range mods {
		safe := sanitizeID(m.Name)
		b.WriteString(fmt.Sprintf("  %s[\"%s<br/>%d files\"]\n", safe, m.Name, m.Files))
	}
	for _, m := range mods {
		for _, d := range m.DependsOn {
			b.WriteString(fmt.Sprintf("  %s --> %s\n", sanitizeID(m.Name), sanitizeID(d)))
		}
	}
	b.WriteString("```\n\n")

	b.WriteString("## 核心模块深读\n\n")
	top := mods
	if len(top) > 5 {
		top = top[:5]
	}
	for _, m := range top {
		b.WriteString(fmt.Sprintf("### `%s`\n\n", m.Name))
		b.WriteString(fmt.Sprintf("- 规模：%d 文件 / %d 行\n", m.Files, m.Lines))
		if len(m.Imports) > 0 {
			b.WriteString(fmt.Sprintf("- 外部依赖：%s\n", strings.Join(m.Imports, ", ")))
		}
		if len(m.DependsOn) > 0 {
			b.WriteString(fmt.Sprintf("- 内部依赖：%s\n", strings.Join(m.DependsOn, ", ")))
		}
		b.WriteString("- <!-- need: 这个模块为什么这样切？边界在哪，代价是什么？ -->\n\n")
	}

	b.WriteString("## 模块间依赖明细\n\n")
	b.WriteString("以下是 `scan` 从 import 语句解析出的真实依赖边，不是猜测：\n\n")
	anyEdge := false
	for _, m := range mods {
		if len(m.DependsOn) == 0 {
			continue
		}
		anyEdge = true
		b.WriteString(fmt.Sprintf("- `%s` 依赖 %s\n", m.Name, strings.Join(wrapBackticks(m.DependsOn), ", ")))
	}
	if !anyEdge {
		b.WriteString("未解析到模块间的代码级 import。模块间若通过 HTTP/消息通信，请在此手工补充调用关系——**服务间调用不会体现在 import 图里**。\n")
	}
	b.WriteString("\n")
	for _, m := range mods {
		if len(m.DependsOn) == 0 {
			continue
		}
		p := firstFileInModule(f, m.Name)
		if p == "" {
			continue
		}
		b.WriteString(srcTag(f.Root, p, 1, minInt(3, lineCount(f.Root, p))))
		b.WriteString("\n\n")
		break
	}

	b.WriteString("## 决策记录（ADR）\n\n")
	b.WriteString("| 日期 | 决策 | 备选方案 | 理由 | 后果 |\n|---|---|---|---|---|\n")
	

	b.WriteString("## 横切关注点\n\n")
	b.WriteString("| 关注点 | 实现位置 | 说明 |\n|---|---|---|\n")

	cfgFile := ""
	if c, ok := firstNonTestConfig(f); ok {
		cfgFile = c.File
	}
	cfgLoc := "—"
	if cfgFile != "" {
		cfgLoc = fmt.Sprintf("`%s`", cfgFile)
	}
	b.WriteString(fmt.Sprintf("| 配置加载 | %s | 共 %d 个配置读取点，见《运维与配置》 |\n", cfgLoc, len(f.Config)))
	b.WriteString("| 认证鉴权 | <!-- need: 认证鉴权实现位置 --> | |\n| 日志/追踪 | <!-- need: 日志实现位置 --> | |\n| 错误处理 | <!-- need: 错误处理实现位置 --> | |\n")
	if cfgFile != "" {
		b.WriteString("\n")
		b.WriteString(srcTag(f.Root, cfgFile, 1, minInt(2, lineCount(f.Root, cfgFile))))
		b.WriteString("\n")
	}
	return b.String()
}

func wrapBackticks(xs []string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = "`" + x + "`"
	}
	return out
}

func sanitizeID(s string) string {
	r := strings.NewReplacer("/", "_", "-", "_", ".", "_", "(", "", ")", "", " ", "_")
	return r.Replace(s)
}

func renderDetailedByDomain(f *Facts, bm *BusinessModel) string {
	var b strings.Builder
	b.WriteString("> 按业务域组织。每个域只列核心实现，完整符号索引见 `.codewiki/facts.json`。\n\n")

	for _, d := range bm.Domains {
		b.WriteString(fmt.Sprintf("## %s\n\n", d.Name))
		if d.Purpose != "" {
			b.WriteString(d.Purpose + "\n\n")
		}

		core := coreSymbolsForDomain(f, d)
		if len(core) > 0 {
			b.WriteString("### 核心实现\n\n")
			b.WriteString("| 符号 | 位置 | 说明 |\n|---|---|---|\n")
			for _, s := range core {
				name := s.Name
				if s.Receiver != "" {
					name = s.Receiver + "." + s.Name
				}
				doc := s.Doc
				if doc == "" {
					doc = "—"
				}
				b.WriteString(fmt.Sprintf("| `%s` | `%s:%d` | %s |\n", name, s.Path, s.Line, truncate(doc, 90)))
			}
			b.WriteString("\n")
			for i, s := range core {
				if i >= 2 {
					break
				}
				if tag := srcTag(f.Root, s.Path, s.Line, s.End); tag != "" {
					b.WriteString(tag + "\n")
				}
			}
			b.WriteString("\n")
			if structDiagram, ok := renderDomainStructure(f, core); ok {
				b.WriteString("调用关系：\n\n")
				b.WriteString(structDiagram)
			}
		}

		if len(d.Capabilities) > 0 {
			b.WriteString("### 能力边界\n\n")
			for _, c := range d.Capabilities {
				b.WriteString("- " + c + "\n")
			}
			b.WriteString("\n")
		}

		ents := domainTables(f, d)
		if len(ents) > 0 {
			b.WriteString("### 数据落点\n\n")
			for _, t := range ents {
				cols := len(t.Columns)
				b.WriteString(fmt.Sprintf("- `%s`（%d 个字段，`%s:%d`）\n", t.Name, cols, t.File, t.Line))
			}
			b.WriteString("\n")
		}

		if len(d.RoutesSample) > 0 {
			b.WriteString("### 对外接口\n\n")
			for _, r := range d.RoutesSample {
				b.WriteString("- `" + r + "`\n")
			}
			b.WriteString("\n")
		}
	}

	b.WriteString("## 并发与事务\n\n")
	writeConcurrencyHints(&b, f)
	b.WriteString("\n## 错误传播路径\n\n")
	writeErrorHints(&b, f)
	return b.String()
}

func coreSymbolsForDomain(f *Facts, d BusinessDomain) []Symbol {
	files := map[string]bool{}
	for _, ev := range d.Evidence {
		if i := strings.LastIndex(ev, ":"); i > 0 {
			files[ev[:i]] = true
		}
	}
	for _, r := range d.RoutesSample {
		parts := strings.Fields(strings.ReplaceAll(r, "`", ""))
		if len(parts) == 0 {
			continue
		}
		path := parts[len(parts)-1]
		for _, rt := range f.Routes {
			if rt.Path == path {
				files[rt.File] = true
			}
		}
	}
	if len(files) == 0 {
		for _, rt := range f.Routes {
			for _, r := range d.RoutesSample {
				if strings.Contains(r, rt.Path) {
					files[rt.File] = true
				}
			}
		}
	}

	type scored struct {
		sym   Symbol
		score int
	}
	key := strings.ToLower(d.Key)
	prefixes := map[string]bool{}
	for p := range files {
		parts := strings.Split(p, "/")
		if len(parts) >= 2 {
			prefixes[parts[0]+"/"+parts[1]] = true
		}
	}
	var cands []scored
	for _, s := range f.Symbols {
		if !s.Exported {
			continue
		}
		if s.Kind == "const" || s.Kind == "var" {
			continue
		}
		lowPath := strings.ToLower(s.Path)
		inEvidence := files[s.Path]
		inDomain := key != "" && strings.Contains(lowPath, key)
		if !inEvidence && !inDomain {
			continue
		}
		span := s.End - s.Line
		if span > 60 {
			span = 60 + (span-60)/6
		}
		score := span
		if files[s.Path] {
			score += 40
		}
		if s.Doc != "" {
			score += 20
		}
		if s.Kind == "class" || s.Kind == "struct" || s.Kind == "interface" {
			score += 15
		}
		score += len(s.Calls) * 3
		sParts := strings.Split(lowPath, "/")
		if len(sParts) >= 2 && prefixes[sParts[0]+"/"+sParts[1]] {
			score += 80
		}
		if strings.Contains(lowPath, "/modules/") || strings.Contains(lowPath, "/services/") {
			score += 60
		}
		if strings.Contains(lowPath, "/api/") || strings.Contains(lowPath, "/routes/") {
			score -= 50
		}
		if strings.Contains(lowPath, "/views/") || strings.Contains(lowPath, "/components/") {
			score -= 40
		}
		cands = append(cands, scored{s, score})
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].score > cands[j].score })

	seen := map[string]bool{}
	var out []Symbol
	for _, c := range cands {
		key := c.sym.Path + "|" + c.sym.Name
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, c.sym)
		if len(out) >= 6 {
			break
		}
	}
	return out
}

func domainTables(f *Facts, d BusinessDomain) []Table {
	want := map[string]bool{}
	for _, e := range d.Entities {
		want[strings.ToLower(e)] = true
	}
	var out []Table
	for _, t := range f.Tables {
		base := strings.ToLower(t.Name)
		if i := strings.LastIndex(base, "."); i >= 0 {
			base = base[i+1:]
		}
		if want[base] {
			out = append(out, t)
		}
	}
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

func renderDetailed(f *Facts, bm *BusinessModel) string {
	if bm != nil && len(bm.Domains) > 0 {
		return renderDetailedByDomain(f, bm)
	}
	return renderDetailedByModule(f)
}

func renderDetailedByModule(f *Facts) string {
	var b strings.Builder
	b.WriteString("## 模块职责与对外符号\n\n")
	for _, m := range f.Modules {
		b.WriteString(fmt.Sprintf("### `%s`\n\n", m.Name))
		var syms []Symbol
		for _, s := range f.Symbols {
			if s.Module == m.Name && s.Exported {
				syms = append(syms, s)
			}
		}
		if len(syms) == 0 {
			b.WriteString("<!-- need: 该模块的职责与对外接口 -->\n\n")
			continue
		}

		const maxSymRows = 40
		shown := syms
		if len(shown) > maxSymRows {
			shown = shown[:maxSymRows]
		}
		b.WriteString("| 符号 | 种类 | 位置 | 文档注释 |\n|---|---|---|---|\n")
		for _, s := range shown {
			name := s.Name
			if s.Receiver != "" {
				name = s.Receiver + "." + s.Name
			}
			doc := s.Doc
			if doc == "" {
				doc = "—"
			}
			b.WriteString(fmt.Sprintf("| `%s` | %s | `%s:%d-%d` | %s |\n", name, s.Kind, s.Path, s.Line, s.End, doc))
		}
		b.WriteString("\n")
		if len(syms) > maxSymRows {
			b.WriteString(fmt.Sprintf("> 该模块共有 **%d** 个导出符号，上表仅列出前 %d 个。完整清单见 `.codewiki/facts.json` 的 `symbols` 字段。\n\n",
				len(syms), maxSymRows))
		}

		for i, s := range syms {
			if i >= 4 {
				break
			}
			b.WriteString(renderSymbolDetail(f, s))
		}
	}

	b.WriteString("## 并发与事务\n\n")
	b.WriteString("> 以下为从代码中可见的线索，是否构成并发风险需要人判断。\n\n")
	writeConcurrencyHints(&b, f)

	b.WriteString("\n## 错误传播路径\n\n")
	writeErrorHints(&b, f)
	return b.String()
}

func renderSymbolDetail(f *Facts, s Symbol) string {
	var b strings.Builder
	name := s.Name
	if s.Receiver != "" {
		name = s.Receiver + "." + s.Name
	}
	b.WriteString(fmt.Sprintf("#### `%s`\n\n", name))
	b.WriteString(fmt.Sprintf("- 种类：`%s`%s\n", s.Kind, exportLabel(s.Exported)))
	if s.Signature != "" {
		b.WriteString(fmt.Sprintf("- 签名：`%s`\n", s.Signature))
	}
	if s.Doc != "" {
		b.WriteString(fmt.Sprintf("- 注释：%s\n", s.Doc))
	}
	if len(s.Params) > 0 {
		b.WriteString("\n| 参数 | 类型 |\n|---|---|\n")
		for _, p := range s.Params {
			pn := p.Name
			if pn == "" {
				pn = "（匿名）"
			}
			pt := p.Type
			if pt == "" {
				pt = "—"
			}
			b.WriteString(fmt.Sprintf("| `%s` | `%s` |\n", pn, pt))
		}
	}
	if len(s.Returns) > 0 {
		b.WriteString(fmt.Sprintf("\n- 返回：%s\n", wrapAll(s.Returns)))
	}
	if len(s.Fields) > 0 {
		b.WriteString(fmt.Sprintf("\n- 字段/成员：%s\n", wrapAll(s.Fields)))
	}
	if len(s.Extends) > 0 {
		b.WriteString("\n- 方法集：\n")
		for _, m := range s.Extends {
			b.WriteString(fmt.Sprintf("  - `%s`\n", m))
		}
	}
	if len(s.Calls) > 0 {
		b.WriteString(fmt.Sprintf("\n- 内部调用：%s\n", wrapAll(s.Calls)))
	}
	if f.Git.Available {
		for _, ff := range f.Files {
			if ff.Path == s.Path && ff.Churn > 0 {
				b.WriteString(fmt.Sprintf("- 变更频度：该文件历史提交 %d 次\n", ff.Churn))
				break
			}
		}
	}

	b.WriteString("\n")
	b.WriteString(srcTag(f.Root, s.Path, s.Line, s.End))
	b.WriteString("\n\n")
	return b.String()
}

func exportLabel(exported bool) string {
	if exported {
		return "，对外可见"
	}
	return "，内部使用"
}

func wrapAll(xs []string) string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = "`" + x + "`"
	}
	return strings.Join(out, "、")
}

func writeConcurrencyHints(b *strings.Builder, f *Facts) {
	keywords := []struct{ kw, label string }{
		{"go func", "启动 goroutine"},
		{"sync.Mutex", "使用互斥锁"},
		{"sync.RWMutex", "使用读写锁"},
		{"sync.WaitGroup", "等待并发任务"},
		{"atomic.", "使用原子操作"},
		{"chan ", "使用 channel"},
		{"transaction", "提及事务"},
		{"Begin()", "开启事务"},
		{"Commit()", "提交事务"},
		{"Rollback", "回滚事务"},
		{"SELECT ... FOR UPDATE", "行级锁"},
		{"threading.", "使用线程"},
		{"asyncio.", "异步 IO"},
	}
	found := 0
	b.WriteString("| 线索 | 位置 |\n|---|---|\n")
	for _, kw := range keywords {
		for _, ff := range codeFiles(f) {
			src, ok := readFile(f.Root, ff.Path)
			if !ok {
				continue
			}
			lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
			for i, ln := range lines {
				if strings.Contains(ln, kw.kw) {
					b.WriteString(fmt.Sprintf("| %s | `%s:%d` |\n", kw.label, ff.Path, i+1))
					found++
					break
				}
			}
			if found >= 15 {
				break
			}
		}
		if found >= 15 {
			break
		}
	}
	if found == 0 {
		b.WriteString("| 未发现并发相关代码 | — |\n")
	}
}

func writeErrorHints(b *strings.Builder, f *Facts) {
	patterns := []struct{ sub, label string }{
		{"if err != nil", "检查并返回错误"},
		{"errors.New", "构造新错误"},
		{"fmt.Errorf", "包装错误"},
		{"raise ", "抛出异常"},
		{"except ", "捕获异常"},
		{"throw new", "抛出异常"},
		{"catch (", "捕获异常"},
		{"http.Error", "转为 HTTP 错误响应"},
		{"status_code", "设置状态码"},
	}
	b.WriteString("| 处理方式 | 示例位置 |\n|---|---|\n")
	found := 0
	for _, p := range patterns {
		hit := ""
		for _, ff := range codeFiles(f) {
			src, ok := readFile(f.Root, ff.Path)
			if !ok {
				continue
			}
			lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
			for i, ln := range lines {
				if strings.Contains(ln, p.sub) {
					hit = fmt.Sprintf("`%s:%d`", ff.Path, i+1)
					break
				}
			}
			if hit != "" {
				break
			}
		}
		if hit != "" {
			b.WriteString(fmt.Sprintf("| %s | %s |\n", p.label, hit))
			found++
		}
	}
	if found == 0 {
		b.WriteString("| 未发现显式错误处理 | — |\n")
	}
	b.WriteString("\n<!-- need: 哪些错误会被吞掉？哪些会导致部分写入？ -->\n")
}

func codeFiles(f *Facts) []FileFact {
	var out []FileFact
	for _, ff := range f.Files {
		if isCodeLang(ff.Language) && !isTestPath(ff.Path) {
			out = append(out, ff)
		}
	}
	return out
}

func renderDataModel(f *Facts) string {
	var b strings.Builder
	if len(f.Tables) == 0 {
		b.WriteString("未抽取到数据表定义（支持 SQL DDL、SQLAlchemy、Go struct tag、Prisma）。\n\n")
		b.WriteString("<!-- need: 数据模型定义位置 -->\n")
		return b.String()
	}
	b.WriteString("## 实体清单\n\n| 表/模型 | 来源 | 定义位置 | 字段 |\n|---|---|---|---|\n")
	for _, t := range f.Tables {
		cols := strings.Join(t.Columns, ", ")
		if cols == "" {
			cols = "（未解析到字段）"
		}
		b.WriteString(fmt.Sprintf("| `%s` | %s | `%s:%d` | %s |\n", t.Name, t.Source, t.File, t.Line, cols))
	}
	b.WriteString("\n## 关系图\n\n```mermaid\nerDiagram\n")
	for _, t := range f.Tables {
		b.WriteString(fmt.Sprintf("  %s {\n", sanitizeID(t.Name)))
		for _, c := range t.Columns {
			b.WriteString(fmt.Sprintf("    %s\n", sanitizeID(c)))
		}
		b.WriteString("  }\n")
	}
	b.WriteString("```\n\n<!-- need: 主外键关系与外键的级联行为 -->\n\n")

	b.WriteString("## 字段明细\n\n")
	b.WriteString("> 类型、约束、默认值直接解析自 DDL 与 ORM 定义；只有「业务语义」需要人补。\n\n")
	for _, t := range f.Tables {
		b.WriteString(fmt.Sprintf("### `%s`\n\n", t.Name))
		cols := tableColumnDetail(f.Root, t)
		if len(cols) > 0 {
			b.WriteString("| 字段 | 类型 | 约束 | 默认值 |\n|---|---|---|---|\n")
			for _, c := range cols {
				b.WriteString(fmt.Sprintf("| `%s` | `%s` | %s | %s |\n", c.Name, c.Type, c.Constraints, c.Default))
			}
		} else {

			b.WriteString("| 字段 |\n|---|\n")
			for _, c := range t.Columns {
				b.WriteString(fmt.Sprintf("| `%s` |\n", c))
			}
			b.WriteString("\n> 该表来自 " + t.Source + " 定义，未包含类型信息。\n")
		}
		b.WriteString("\n<!-- need: 本表的业务语义，一个字段一句话 -->\n\n")
		b.WriteString(srcTag(f.Root, t.File, t.Line, minInt(t.Line+15, lineCount(f.Root, t.File))))
		b.WriteString("\n\n")
	}

	b.WriteString("## Schema 演进\n\n")
	var migrations []string
	for _, ff := range f.Files {
		if strings.Contains(ff.Path, "migration") || strings.Contains(ff.Path, "migrate") {
			migrations = append(migrations, ff.Path)
		}
	}
	if len(migrations) > 0 {
		for _, m := range migrations {
			b.WriteString(fmt.Sprintf("- `%s`\n", m))
		}
		b.WriteString("\n<!-- need: 按时间排列，说明每次改动的动机与兼容性影响 -->\n")
	} else {
		b.WriteString("<!-- need: schema 变更流程 -->\n")
	}
	return b.String()
}

func renderAPI(f *Facts) string {
	var b strings.Builder
	if len(f.Routes) == 0 {
		b.WriteString("未抽取到 HTTP 路由声明。\n\n")
		b.WriteString("支持的框架：net/http、gin/echo、Flask、FastAPI、Express/Koa、Spring、axum、actix。\n")
		b.WriteString("<!-- need: 端点清单 -->\n")
		return b.String()
	}
	b.WriteString("## 端点总表\n\n| 方法 | 路径 | 框架 | 处理器 | 定义位置 |\n|---|---|---|---|---|\n")
	for _, r := range f.Routes {
		h := r.Handler
		if h == "" {
			h = "—"
		}
		b.WriteString(fmt.Sprintf("| %s | `%s` | %s | `%s` | `%s:%d` |\n",
			r.Method, r.Path, r.Framework, h, r.File, r.Line))
	}
	b.WriteString("\n## 端点详情\n\n")
	for _, r := range f.Routes {
		b.WriteString(fmt.Sprintf("### %s `%s`\n\n", r.Method, r.Path))
		h := r.Handler
		if h == "" {
			h = "（内联函数）"
		}
		b.WriteString(fmt.Sprintf("- 处理器：`%s`（`%s:%d`）\n", h, r.File, r.Line))
		b.WriteString(fmt.Sprintf("- 实现框架：%s\n", r.Framework))

		if sym := findSymbol(f, r.File, r.Handler); sym != nil {
			if sym.Doc != "" {
				b.WriteString(fmt.Sprintf("- 说明：%s\n", sym.Doc))
			}
			if sym.Signature != "" {
				b.WriteString(fmt.Sprintf("- 签名：`%s`\n", sym.Signature))
			}
			if len(sym.Params) > 0 {
				var ps []string
				for _, p := range sym.Params {
					if p.Type != "" {
						ps = append(ps, p.Name+" "+p.Type)
					} else {
						ps = append(ps, p.Name)
					}
				}
				b.WriteString(fmt.Sprintf("- 入参：%s\n", wrapAll(ps)))
			}
			if len(sym.Returns) > 0 {
				b.WriteString(fmt.Sprintf("- 出参：%s\n", wrapAll(sym.Returns)))
			}
		}

		codes := findStatusCodes(f.Root, r.File, r.Line)
		if len(codes) > 0 {
			b.WriteString(fmt.Sprintf("- 状态码：%s\n", strings.Join(codes, "、")))
		}

		if r.Method == "ANY" {
			b.WriteString("- 方法：注册处未声明，且 handler 体内未能唯一推断\n")
		}
		b.WriteString("- 鉴权：<!-- need: 该端点的鉴权方式 -->\n\n")
		b.WriteString(srcTag(f.Root, r.File, r.Line, r.Line+1))
		b.WriteString("\n\n")
	}
	b.WriteString("## 错误码汇总\n\n")
	b.WriteString("> 状态码从各 handler 代码抽取。具体含义与触发条件需要结合业务语义补充。\n\n")
	seenCode := map[string]bool{}
	var rows []string
	for _, r := range f.Routes {
		for _, c := range findStatusCodes(f.Root, r.File, r.Line) {
			key := r.Method + " " + r.Path + " " + c
			if seenCode[key] {
				continue
			}
			seenCode[key] = true
			rows = append(rows, fmt.Sprintf("| `%s` | %s | `%s:%d` |\n", c, r.Path, r.File, r.Line))
		}
	}
	if len(rows) == 0 {
		b.WriteString("未在 handler 代码中识别到显式状态码。若错误由框架默认处理，请在此说明其默认行为。\n")
	} else {
		b.WriteString("| 状态码 | 端点 | 触发位置 |\n|---|---|---|\n")
		for _, row := range rows {
			b.WriteString(row)
		}
		b.WriteString("\n> 上表是「代码里确实会返回哪些码」，具体在什么条件下返回、客户端怎么应对，需要人补。\n")
	}
	return b.String()
}

func renderWorkflows(f *Facts) string {
	var b strings.Builder
	b.WriteString("## 关键流程\n\n")
	b.WriteString("> 从端点与入口点事实出发，挑选最能解释系统的 3-5 条链路。\n\n")
	b.WriteString("<!-- need: 一条关键业务链路的时序图（mermaid sequenceDiagram） -->\n\n")
	b.WriteString("```mermaid\nsequenceDiagram\n```\n\n<!-- need: 逐步说明关键流程，每步指向代码位置 -->\n\n")
	b.WriteString(srcTag(f.Root, firstRouteFile(f), 1, 1))
	b.WriteString("\n\n")

	b.WriteString("## 异步与定时任务\n\n")
	var workers []Entrypoint
	for _, e := range f.Entrypoints {
		if e.Kind == "worker" {
			workers = append(workers, e)
		}
	}
	if len(workers) > 0 {
		b.WriteString("| 任务 | 位置 | 触发方式 | 重试策略 |\n|---|---|---|---|\n")
		for _, w := range workers {
			b.WriteString(fmt.Sprintf("| `%s` | `%s:%d` | | |\n", w.Symbol, w.File, w.Line))
		}
	} else {
		b.WriteString("未识别到定时或后台任务。\n")
	}
	b.WriteString("\n## 外部集成点\n\n<!-- need: 外部系统清单及其契约与降级策略 -->\n")
	return b.String()
}

func firstRouteFile(f *Facts) string {
	if len(f.Routes) > 0 {
		return f.Routes[0].File
	}
	if len(f.Files) > 0 {
		return f.Files[0].Path
	}
	return "(none)"
}

func renderOps(f *Facts) string {
	var b strings.Builder
	b.WriteString("## 配置矩阵\n\n")
	if len(f.Config) == 0 {
		b.WriteString("未抽取到配置读取点。\n\n")
	} else {
		b.WriteString("| 变量 | 读取位置 | 默认值 | 缺失后果 | 说明 |\n|---|---|---|---|---|\n")
		for _, c := range f.Config {
			def := c.Default
			if def == "" {
				def = "（无默认）"
			}
			b.WriteString(fmt.Sprintf("| `%s` | `%s:%d` | %s | %s | %s |\n",
				c.Name, c.File, c.Line, def, inferMissingOutcome(f.Root, c), c.Source))
		}
	}
	b.WriteString("\n> 「缺失后果」由读取点之后的控制流推断（如 `log.Fatal`、`panic`、`raise`）。\n")
	b.WriteString("> 标为**需确认**的，是代码里看不出明确后果的，必须人工补充。\n\n")

	b.WriteString("## 部署拓扑\n\n")
	if deploy, ok := renderDeployDiagram(f.Root); ok {
		b.WriteString(deploy)
	} else {
		b.WriteString("未发现 compose 或 k8s 部署定义。\n\n")
	}

	b.WriteString("## 可观测性\n\n")
	if logs, ok := renderLogEvidence(f); ok {
		b.WriteString("**日志**（从代码中识别到的记录方式）：\n\n")
		b.WriteString(logs)
		b.WriteString("\n")
	} else {
		b.WriteString("**日志**：代码中未识别到日志调用。这是一个风险点——出事后无迹可查。\n\n")
	}
	if health, ok := renderHealthEvidence(f); ok {
		b.WriteString("**健康检查端点**：\n\n")
		b.WriteString(health)
		b.WriteString("\n")
	} else {
		b.WriteString("**健康检查**：未发现 health/ready/live 类端点。部署编排需要探活时需额外实现。\n\n")
	}
	b.WriteString("**指标与告警**：<!-- need: 关键指标与告警阈值 -->\n\n")

	b.WriteString("## 故障排查手册\n\n<!-- need: 故障排查手册：症状 → 可能原因 → 检查命令 → 处置动作 -->\n\n")

	if c, ok := firstNonTestConfig(f); ok {
		b.WriteString("## 配置读取点出处\n\n")
		b.WriteString(fmt.Sprintf("第一个被识别的配置项是 `%s`，读取位置如下——修改配置语义时先看这里：\n\n", c.Name))
		b.WriteString(srcTag(f.Root, c.File, c.Line, minInt(c.Line+2, lineCount(f.Root, c.File))))
		b.WriteString("\n")
	}
	return b.String()
}

func renderQuality(f *Facts) string {
	var b strings.Builder
	b.WriteString("## 测试地图\n\n")
	var tests []Entrypoint
	seenFile := map[string]bool{}
	for _, e := range f.Entrypoints {
		if e.Kind == "test-suite" && !seenFile[e.File] {
			seenFile[e.File] = true
			tests = append(tests, e)
		}
	}
	if len(tests) > 0 {
		b.WriteString("| 测试文件 | 语言 | 覆盖的模块 |\n|---|---|---|\n")
		for _, t := range tests {
			b.WriteString(fmt.Sprintf("| `%s` | | %s |\n", t.File, t.Module))
		}
		b.WriteString("\n")
	} else {
		b.WriteString("**未发现测试文件。** 这是一个需要记录在案的风险。\n")
	}

	b.WriteString("\n## 测试覆盖盲区\n\n")
	b.WriteString("> 按「模块是否被任何测试文件引用」机械判定，不是覆盖率数字。\n\n")
	testedMods := map[string]bool{}
	for _, t := range tests {
		testedMods[t.Module] = true
	}

	for _, t := range tests {
		src, ok := readFile(f.Root, t.File)
		if !ok {
			continue
		}
		for _, mod := range f.Modules {
			if strings.Contains(string(src), mod.Name) ||
				strings.Contains(string(src), pathBase(mod.Name)) {
				testedMods[mod.Name] = true
			}
		}
	}

	var gaps, covered []string
	codeMods := map[string]bool{}
	for _, ff := range f.Files {
		if isCodeLang(ff.Language) {
			codeMods[ff.Module] = true
		}
	}
	for _, m := range f.Modules {
		if !codeMods[m.Name] || m.Name == "(root)" {
			continue
		}
		if testedMods[m.Name] {
			covered = append(covered, m.Name)
		} else {
			gaps = append(gaps, m.Name)
		}
	}

	if len(gaps) > 0 {
		b.WriteString(fmt.Sprintf("**无测试的模块（%d/%d）**——这是本文档里最值得行动的清单：\n\n", len(gaps), len(gaps)+len(covered)))
		for _, g := range gaps {
			b.WriteString(fmt.Sprintf("- `%s`\n", g))
		}
		b.WriteString("\n")
	}
	if len(covered) > 0 {
		b.WriteString(fmt.Sprintf("**有测试引用的模块（%d）**：%s\n\n", len(covered), wrapAll(covered)))
	}
	if len(gaps) == 0 && len(covered) > 0 {
		b.WriteString("所有代码模块均被测试文件引用。注意：引用不等于覆盖，仍需看断言质量。\n\n")
	}

	b.WriteString("\n## 信任边界与输入校验\n\n<!-- need: 不可信输入入口及其校验位置 -->\n\n")
	b.WriteString("## 风险登记\n\n<!-- need: 风险清单，按影响与概率排序 -->\n")

	if len(tests) > 0 {
		t := tests[0]
		b.WriteString(fmt.Sprintf("\n现有测试样例（`%s`）：\n\n", t.File))
		b.WriteString(srcTag(f.Root, t.File, 1, minInt(5, lineCount(f.Root, t.File))))
		b.WriteString("\n")
	}
	return b.String()
}

func renderImpact(f *Facts) string {
	var b strings.Builder
	b.WriteString("## 热点文件\n\n")
	if !f.Git.Available {
		b.WriteString("无 git 历史数据。\n")
	} else {
		files := append([]FileFact(nil), f.Files...)
		sort.Slice(files, func(i, j int) bool { return files[i].Churn > files[j].Churn })
		n := 15
		if len(files) < n {
			n = len(files)
		}
		b.WriteString("| 文件 | 提交次数 | 最后改动 | 行数 |\n|---|---:|---|---:|\n")
		for i := 0; i < n; i++ {
			if files[i].Churn == 0 {
				break
			}
			lc := files[i].LastCommit
			if len(lc) >= 10 {
				lc = lc[:10]
			}
			b.WriteString(fmt.Sprintf("| `%s` | %d | %s | %d |\n", files[i].Path, files[i].Churn, lc, files[i].Lines))
		}
		b.WriteString("\n> 提交频繁 + 行数大 = 改动风险高。这类文件改之前先读它的调用方。\n")
	}

	b.WriteString("\n## 反查表：改什么会波及谁\n\n")
	b.WriteString("### 改数据表\n\n| 表 | 定义 | 可能的受影响模块 |\n|---|---|---|\n")
	for _, t := range f.Tables {
		b.WriteString(fmt.Sprintf("| `%s` | `%s:%d` | %s |\n", t.Name, t.File, t.Line, t.Module))
	}
	b.WriteString("\n### 改端点\n\n| 端点 | 处理器位置 |\n|---|---|\n")
	for _, r := range f.Routes {
		b.WriteString(fmt.Sprintf("| %s `%s` | `%s:%d` |\n", r.Method, r.Path, r.File, r.Line))
	}
	b.WriteString("\n### 改配置\n\n| 配置 | 读取点 |\n|---|---|\n")
	for _, c := range f.Config {
		b.WriteString(fmt.Sprintf("| `%s` | `%s:%d` |\n", c.Name, c.File, c.Line))
	}

	b.WriteString("\n## 变更 checklist\n\n### 新增端点\n\n- [ ] 注册路由\n- [ ] 补接口参考文档与错误码\n- [ ] 补鉴权\n- [ ] 补测试\n- [ ] 更新端到端流程\n\n")
	b.WriteString("### 新增配置项\n\n- [ ] 加读取代码\n- [ ] 更新 `.env.example`\n- [ ] 更新配置矩阵（含缺失后果）\n- [ ] 更新部署清单\n\n")
	b.WriteString("### 新增数据表\n\n- [ ] 写迁移（可回滚）\n- [ ] 更新数据模型与 ER 图\n- [ ] 更新变更影响反查表\n")

	if f.Git.Available {
		files := append([]FileFact(nil), f.Files...)
		sort.Slice(files, func(i, j int) bool { return files[i].Churn > files[j].Churn })
		if len(files) > 0 && files[0].Churn > 0 {
			top := files[0]
			b.WriteString(fmt.Sprintf("\n## 最热点文件出处\n\n`%s` 历史提交 %d 次，改动前先读它的调用方：\n\n", top.Path, top.Churn))
			b.WriteString(srcTag(f.Root, top.Path, 1, minInt(5, lineCount(f.Root, top.Path))))
			b.WriteString("\n")
		}
	}
	return b.String()
}

func renderOnboarding(f *Facts) string {
	var b strings.Builder
	b.WriteString("## 5 分钟跑起来\n\n")
	b.WriteString("<!-- need: 本地启动命令 -->\n\n")
	b.WriteString("<!-- need: 启动成功的标志：哪个端口能访问、哪行日志出现 -->\n\n")

	b.WriteString("## 阅读路线\n\n")
	b.WriteString("按依赖顺序读，先看被依赖的：\n\n")

	rev := map[string]int{}
	for _, m := range f.Modules {
		for _, d := range m.DependsOn {
			rev[d]++
		}
	}
	mods := append([]Module(nil), f.Modules...)
	sort.Slice(mods, func(i, j int) bool { return rev[mods[i].Name] < rev[mods[j].Name] })
	for i, m := range mods {
		if i >= 8 {
			break
		}
		p := firstFileInModule(f, m.Name)
		b.WriteString(fmt.Sprintf("%d. `%s` → 从 `%s` 读起\n", i+1, m.Name, p))
	}
	b.WriteString("\n")

	b.WriteString("## 常见任务\n\n")
	b.WriteString("### 加一个字段\n\n<!-- need: 加字段的步骤清单 -->\n\n### 加一个端点\n\n<!-- need: 加端点的步骤清单 -->\n\n### 加一个配置项\n\n<!-- need: 加配置项的步骤清单 -->\n\n")

	b.WriteString("## 踩坑清单\n\n")
	

	if len(mods) > 0 {
		first := mods[0]
		if p := firstFileInModule(f, first.Name); p != "" {
			b.WriteString(fmt.Sprintf("\n## 起点代码\n\n建议从 `%s`（模块 `%s`）开始，此处是它的开头：\n\n", p, first.Name))
			b.WriteString(srcTag(f.Root, p, 1, minInt(5, lineCount(f.Root, p))))
			b.WriteString("\n")
		}
	}
	return b.String()
}

func findSymbol(f *Facts, path, name string) *Symbol {
	if name == "" {
		return nil
	}
	for i := range f.Symbols {
		s := &f.Symbols[i]
		if s.Path == path && s.Name == name {
			return s
		}
	}
	return nil
}

func findStatusCodes(root, path string, line int) []string {
	src, ok := readFile(root, path)
	if !ok {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(string(src), "\r\n", "\n"), "\n")
	start := line - 1
	end := min(start+120, len(lines))
	seen := map[string]bool{}
	var out []string
	for i := start; i < end && i < len(lines); i++ {
		for _, m := range reStatusCode.FindAllStringSubmatch(lines[i], -1) {
			if len(m) < 2 {
				continue
			}
			name := m[1]
			if seen[name] {
				continue
			}
			seen[name] = true
			if num := statusCodeNumber(name); num != "" {
				out = append(out, num+" ("+name+")")
			}
		}
	}
	return out
}

var reStatusCode = regexp.MustCompile(`Status(OK|Created|Accepted|NoContent|BadRequest|Unauthorized|Forbidden|NotFound|Conflict|UnprocessableEntity|InternalServerError|ServiceUnavailable|TooManyRequests)`)

func statusCodeNumber(name string) string {
	codes := map[string]string{
		"OK": "200", "Created": "201", "Accepted": "202", "NoContent": "204",
		"BadRequest": "400", "Unauthorized": "401", "Forbidden": "403",
		"NotFound": "404", "Conflict": "409", "UnprocessableEntity": "422",
		"TooManyRequests": "429", "InternalServerError": "500", "ServiceUnavailable": "503",
	}
	if n, ok := codes[name]; ok {
		return n
	}
	return ""
}

func safeRender(spec docSpec, f *Facts, bm *BusinessModel) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = fmt.Sprintf("# %s\n\n> ⚠️ 本文档生成时遇到内部错误，内容可能不完整。\n>\n> 错误：`%v`\n>\n> 请运行 `codewiki version` 确认版本，并把这行错误信息反馈给维护者。\n>\n> 其余文档不受影响。\n", spec.Title, r)
		}
	}()
	return renderDoc(spec, f, bm)
}

func pathBase(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}
