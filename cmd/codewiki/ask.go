package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type askDoc struct {
	Slug    string
	Title   string
	Section string
	Body    string
	TF      map[string]int
	Len     int
}

type askHit struct {
	Slug    string
	Title   string
	Section string
	Score   float64
	Reasons []string
}

type AskResult struct {
	Question string   `json:"question"`
	Answer   string   `json:"answer"`
	Pages    []string `json:"pages"`
	Files    []string `json:"files"`
}

var (
	reAskWord   = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]{2,}`)
	reAskPath   = regexp.MustCompile(`[A-Za-z0-9_./-]+\.(go|py|ts|tsx|js|java|rs|sql|yaml|yml|json|md)`)
	reAskRoute  = regexp.MustCompile(`(?:GET|POST|PUT|PATCH|DELETE)\s+/[A-Za-z0-9_./{}:-]+`)
	reAskSlash  = regexp.MustCompile(`/[A-Za-z0-9_./{}:-]{2,}`)
	askStopWord = map[string]bool{
		"the": true, "and": true, "for": true, "how": true, "what": true, "why": true,
		"does": true, "is": true, "are": true, "can": true, "with": true, "this": true,
		"如何": true, "怎么": true, "什么": true, "哪些": true, "是否": true, "可以": true,
		"一个": true, "这个": true, "那个": true, "为什": true, "么样": true,
	}
)

func tokenizeAsk(text string) []string {
	var out []string
	for _, w := range reAskWord.FindAllString(text, -1) {
		lw := strings.ToLower(w)
		if !askStopWord[lw] {
			out = append(out, lw)
		}
	}
	var cjk []rune
	flush := func() {
		if len(cjk) >= 2 {
			for i := 0; i+2 <= len(cjk); i++ {
				gram := string(cjk[i : i+2])
				if !askStopWord[gram] {
					out = append(out, gram)
				}
			}
		}
		cjk = cjk[:0]
	}
	for _, r := range text {
		if r >= 0x4e00 && r <= 0x9fff {
			cjk = append(cjk, r)
			continue
		}
		flush()
	}
	flush()
	return out
}

func loadAskDocs(docsDir string, plan *WikiPlan) []askDoc {
	entries, err := os.ReadDir(docsDir)
	if err != nil {
		return nil
	}
	meta := map[string]*WikiPage{}
	if plan != nil {
		for i := range plan.Pages {
			meta[plan.Pages[i].Slug] = &plan.Pages[i]
		}
	}
	var docs []askDoc
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		slug := strings.TrimSuffix(e.Name(), ".md")
		if slug == "index" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(docsDir, e.Name()))
		if err != nil {
			continue
		}
		body := string(raw)
		d := askDoc{Slug: slug, Body: body}
		if m, ok := meta[slug]; ok {
			d.Title = m.Title
			d.Section = m.Section
		}
		if d.Title == "" {
			d.Title = extractTitle(body, slug)
		}
		d.TF = map[string]int{}
		toks := tokenizeAsk(d.Title + " " + d.Section + " " + body)
		for _, t := range toks {
			d.TF[t]++
			d.Len++
		}
		docs = append(docs, d)
	}
	return docs
}

func extractEntities(f *Facts, question string) (symbols, tables, routes, files []string) {
	lower := strings.ToLower(question)

	for _, s := range f.Symbols {
		if len(s.Name) < 4 {
			continue
		}
		if strings.Contains(question, s.Name) || strings.Contains(lower, strings.ToLower(s.Name)) {
			symbols = append(symbols, s.Name)
		}
	}
	for _, t := range f.Tables {
		if len(t.Name) >= 4 && strings.Contains(lower, strings.ToLower(t.Name)) {
			tables = append(tables, t.Name)
		}
	}
	for _, m := range reAskRoute.FindAllString(question, -1) {
		routes = append(routes, m)
	}
	for _, p := range reAskSlash.FindAllString(question, -1) {
		if strings.Count(p, "/") >= 2 && !containsStr(routes, p) {
			routes = append(routes, p)
		}
	}
	for _, p := range reAskPath.FindAllString(question, -1) {
		files = append(files, p)
	}
	for _, fl := range f.Files {
		base := filepath.Base(fl.Path)
		if len(base) > 6 && strings.Contains(lower, strings.ToLower(base)) {
			files = append(files, fl.Path)
		}
	}
	return
}

func scoreAskDocs(docs []askDoc, weights map[string]float64) []askHit {
	if len(docs) == 0 || len(weights) == 0 {
		return nil
	}
	df := map[string]int{}
	for _, d := range docs {
		for t := range weights {
			if d.TF[t] > 0 {
				df[t]++
			}
		}
	}

	var hits []askHit
	for _, d := range docs {
		var score float64
		for t, weight := range weights {
			tf := d.TF[t]
			if tf == 0 {
				continue
			}
			idf := math.Log(float64(len(docs)+1) / float64(df[t]+1))
			w := float64(tf) * (idf + 0.5) * weight
			if strings.Contains(strings.ToLower(d.Title), t) {
				w += 28 * weight
			}
			score += w
		}
		if score <= 0 {
			continue
		}
		hits = append(hits, askHit{
			Slug:    d.Slug,
			Title:   d.Title,
			Section: d.Section,
			Score:   score,
		})
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	return hits
}

func boostByIndex(hits []askHit, links *WikiLinks, symbols, tables, routes, files []string) []askHit {
	if links == nil {
		return hits
	}
	bySlug := map[string]*askHit{}
	for i := range hits {
		bySlug[hits[i].Slug] = &hits[i]
	}
	add := func(slug, reason string) {
		if h, ok := bySlug[slug]; ok {
			h.Score += 20
			h.Reasons = appendUnique(h.Reasons, reason)
			return
		}
		hits = append(hits, askHit{Slug: slug, Score: 20, Reasons: []string{reason}})
		bySlug[slug] = &hits[len(hits)-1]
	}
	for _, s := range symbols {
		for _, slug := range links.BySymbol[s] {
			add(slug, "符号 "+s)
		}
	}
	for _, t := range tables {
		for _, slug := range links.ByTable[t] {
			add(slug, "表 "+t)
		}
	}
	for _, r := range routes {
		for _, slug := range links.ByRoute[r] {
			add(slug, "路由 "+r)
		}
	}
	for _, f := range files {
		for _, slug := range links.ByFile[f] {
			add(slug, "文件 "+filepath.Base(f))
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].Score > hits[j].Score })
	return hits
}

func buildAskContext(docs []askDoc, hits []askHit, f *Facts, symbols, tables, files []string, maxBytes int) string {
	bySlug := map[string]askDoc{}
	for _, d := range docs {
		bySlug[d.Slug] = d
	}

	var b strings.Builder
	total := 0
	used := 0

	b.WriteString("## 相关文档页面\n\n")
	for _, h := range hits {
		if used >= 4 || total > maxBytes*2/3 {
			break
		}
		d, ok := bySlug[h.Slug]
		if !ok {
			continue
		}
		body := d.Body
		if len(body) > 22000 {
			body = body[:22000] + "\n…（已截断）"
		}
		b.WriteString(fmt.Sprintf("### [%s] %s\n\n", d.Section, d.Title))
		b.WriteString(body)
		b.WriteString("\n\n")
		total += len(body)
		used++
	}

	if len(symbols) > 0 || len(tables) > 0 {
		b.WriteString("## 索引命中的代码位置\n\n")
		for _, s := range symbols {
			for _, sym := range f.Symbols {
				if sym.Name == s {
					b.WriteString(fmt.Sprintf("- 符号 `%s` (%s) — %s\n", sym.Name, sym.Kind, sym.Signature))
					if sym.Doc != "" {
						b.WriteString("  " + truncate(sym.Doc, 200) + "\n")
					}
					b.WriteString(fmt.Sprintf("  位置: %s:%d-%d\n", sym.Path, sym.Line, sym.End))
					break
				}
			}
		}
		for _, t := range tables {
			for _, tb := range f.Tables {
				if tb.Name == t {
					cols := tb.Columns
					if len(cols) > 18 {
						cols = cols[:18]
					}
					b.WriteString(fmt.Sprintf("- 表 `%s` (%s): %s\n", tb.Name, tb.File, strings.Join(cols, ", ")))
					break
				}
			}
		}
		b.WriteString("\n")
	}

	if len(files) > 0 && total < maxBytes*3/4 {
		b.WriteString("## 源码片段\n\n")
		for _, rel := range files {
			if total > maxBytes {
				break
			}
			data, err := os.ReadFile(filepath.Join(f.Root, filepath.FromSlash(rel)))
			if err != nil {
				continue
			}
			content := string(data)
			if len(content) > 12000 {
				lines := strings.Split(content, "\n")
				if len(lines) > 260 {
					content = strings.Join(lines[:260], "\n") + "\n…（已截断）"
				} else {
					content = content[:12000] + "\n…（已截断）"
				}
			}
			b.WriteString(fmt.Sprintf("### %s\n\n```\n%s\n```\n\n", rel, content))
			total += len(content)
		}
	}

	return b.String()
}

func cmdAsk(args []string) int {
	fs := newFlagSet("ask")
	root := fs.String("root", ".", "仓库根目录")
	factsPath := fs.String("facts", "", "facts.json 路径")
	docs := fs.String("docs", "", "wiki 文档目录")
	showHits := fs.Bool("hits", false, "只显示检索命中的页面，不调用 LLM")
	noRewrite := fs.Bool("no-rewrite", false, "禁用查询改写（改写会多一次模型调用，但检索更准）")
	maxBytes := fs.Int("max-context", 90000, "送给模型的材料上限（字节）")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	question := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if question == "" {
		fmt.Fprintln(os.Stderr, "用法: codewiki ask \"你的问题\"")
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
	plan := loadPlanFile(filepath.Join(dd, "wiki.json"))
	links := loadLinksFile(filepath.Join(dd, "links.json"))

	docsList := loadAskDocs(dd, plan)
	if len(docsList) == 0 {
		fmt.Fprintf(os.Stderr, "文档目录为空: %s（先运行 codewiki wiki -stage write）\n", dd)
		return 1
	}

	symbols, tables, routes, files := extractEntities(&facts, question)

	cfg := loadLLMConfig()
	key := resolveAPIKey(cfg.Provider)

	var client *LLMClient
	if key != "" && !*showHits {
		client = newLLMClient(cfg, key)
	}

	searchText := question
	if client != nil && !*noRewrite {
		if rw, rerr := rewriteQuery(client, docsList, question); rerr == nil && rw != "" {
			searchText = question + " " + rw
		}
	}

	syn := loadGlossary(resolveGlossaryPath(dd, facts.Root))
	if syn == nil {
		syn = buildCooccurrence(docsList)
	}

	baseTerms := tokenizeAsk(searchText)
	expanded := syn.expand(baseTerms)
	weights := map[string]float64{}
	for _, t := range baseTerms {
		weights[t] = 1.0
	}
	for _, t := range expanded {
		if _, ok := weights[t]; !ok {
			weights[t] = 0.8
		}
	}

	hits := scoreAskDocs(docsList, weights)
	hits = boostByIndex(hits, links, symbols, tables, routes, files)

	if len(hits) == 0 {
		fmt.Println("没有找到与问题相关的文档页面。")
		fmt.Println("建议：先用 codewiki wiki 生成文档，或换一种问法。")
		return 1
	}
	if len(hits) > 8 {
		hits = hits[:8]
	}

	if *showHits {
		fmt.Printf("问题: %s\n\n", question)
		if len(symbols) > 0 {
			fmt.Printf("识别到符号: %s\n", strings.Join(symbols, ", "))
		}
		if len(tables) > 0 {
			fmt.Printf("识别到表: %s\n", strings.Join(tables, ", "))
		}
		if len(routes) > 0 {
			fmt.Printf("识别到路由: %s\n", strings.Join(routes, ", "))
		}
		if len(files) > 0 {
			fmt.Printf("识别到文件: %s\n", strings.Join(files, ", "))
		}
		fmt.Println()
		for i, h := range hits {
			fmt.Printf("%d. [%.1f] %s — %s\n", i+1, h.Score, h.Title, h.Slug)
			if len(h.Reasons) > 0 {
				fmt.Printf("     命中: %s\n", strings.Join(h.Reasons, ", "))
			}
		}
		return 0
	}

	if client == nil {
		fmt.Fprintln(os.Stderr, "未配置 API key，先运行 codewiki config -set-key <key>")
		fmt.Fprintln(os.Stderr, "或用 -hits 只查看检索结果")
		return 1
	}

	ctx := buildAskContext(docsList, hits, &facts, symbols, tables, files, *maxBytes)

	system := `你是这个代码库的讲解员。基于提供的材料回答用户问题。

要求：
1. **先给结论**：第一段 1-3 句直接回答问题，不要铺垫。
2. **再展开**：分点说明机制、边界、易错点。每一条关键事实后面紧跟出处。
3. **出处格式**：引用文档用页面标题，引用代码用 ` + "`Sources: [文件名](路径#L起-L止)`" + `。
4. **材料不足时明说**：材料里没有的信息，直接说"文档未覆盖 X"，不要推测补充。
5. **不要复述材料**：材料里已经写清楚的，概括即可，不要大段照抄。
6. 用中文回答，代码标识符保留原文并用反引号包裹。`

	user := fmt.Sprintf(`# 问题

%s

# 可用材料

%s

请基于以上材料回答。`, question, ctx)

	answer, _, err := client.Complete(system, user)
	if err != nil {
		fmt.Fprintf(os.Stderr, "模型调用失败: %v\n", err)
		return 1
	}
	answer = stripThinkBlocks(answer)

	fmt.Println(strings.TrimSpace(answer))
	fmt.Println()
	fmt.Println("---")
	fmt.Println("参考页面：")
	seen := map[string]bool{}
	for _, h := range hits {
		if seen[h.Slug] {
			continue
		}
		seen[h.Slug] = true
		fmt.Printf("  - %s  (/doc/%s)\n", h.Title, h.Slug)
		if len(seen) >= 4 {
			break
		}
	}
	if len(files) > 0 {
		fmt.Println("参考代码：")
		for _, f := range files {
			fmt.Printf("  - %s\n", f)
		}
	}
	return 0
}

func loadPlanFile(path string) *WikiPlan {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	p := &WikiPlan{}
	if json.Unmarshal(raw, p) != nil {
		return nil
	}
	return p
}

func loadLinksFile(path string) *WikiLinks {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	l := &WikiLinks{}
	if json.Unmarshal(raw, l) != nil {
		return nil
	}
	return l
}

func rewriteQuery(client *LLMClient, docs []askDoc, question string) (string, error) {
	var b strings.Builder
	b.WriteString("## 文档页面标题\n\n")
	for i, d := range docs {
		if i >= 40 {
			break
		}
		fmt.Fprintf(&b, "- %s\n", d.Title)
	}

	system := `把用户的问题改写成检索用的关键词。

规则：
- 只输出关键词，不要解释、不要标点、不要引号
- 用文档里实际出现的术语代替口语说法
- 保留问题里的专有名词（函数名、路由、配置项）
- 补上问题隐含但未写出的相关概念
- 输出不超过 20 个词，用空格分隔`

	user := fmt.Sprintf("%s\n\n问题：%s\n\n输出关键词：", b.String(), question)

	out, _, err := client.Complete(system, user)
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(stripThinkBlocks(out))
	out = strings.ReplaceAll(out, "\n", " ")
	if len([]rune(out)) > 200 {
		out = string([]rune(out)[:200])
	}
	return out, nil
}
