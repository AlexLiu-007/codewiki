package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

func truncateNavLabel(s string) string {
	if r := []rune(s); len(r) > 46 {
		return string(r[:46]) + "…"
	}
	return s
}

var assetVer = strconv.FormatInt(time.Now().Unix(), 36)

func cmdServe(args []string) int {
	fs := newFlagSet("serve")
	root := fs.String("root", ".", "仓库根目录")
	docs := fs.String("docs", "", "文档目录，默认沿用 outline 设定的位置")
	port := fs.Int("port", 0, "端口，默认 9681，被占用时自动顺延")
	host := fs.String("host", "127.0.0.1", "监听地址；内网共享可设 0.0.0.0")
	open := fs.Bool("open", false, "启动后自动打开浏览器")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	docsDir := resolveDocsDir(*root, *docs)
	if st, err := os.Stat(docsDir); err != nil || !st.IsDir() {
		fmt.Fprintf(os.Stderr, "文档目录不存在: %s\n先运行 codewiki outline -root %s\n", docsDir, *root)
		return 1
	}

	p := *port
	if p == 0 {
		cfg := loadConfig(*root)
		p = cfg.ServePort
	}
	if p == 0 {
		p = defaultServePort
	}
	cfg := loadConfig(*root)
	cfg.ServePort = p
	_ = saveConfig(*root, cfg)

	srv := &docServer{root: *root, docsDir: docsDir, started: time.Now()}
	mux := http.NewServeMux()
	mux.HandleFunc("/", srv.handleIndex)
	mux.HandleFunc("/doc/", srv.handleDoc)
	mux.HandleFunc("/api/search", srv.handleSearch)
	mux.HandleFunc("/api/status", srv.handleStatus)
	mux.HandleFunc("/assets/app.css", srv.handleCSS)
	mux.HandleFunc("/assets/app.js", srv.handleJS)
	mux.HandleFunc("/assets/mermaid.min.js", srv.handleMermaid)

	addr, ln, err := listenWithFallback(*host, p, 20)
	if err != nil {
		fmt.Fprintf(os.Stderr, "无法监听端口: %v\n", err)
		return 1
	}
	url := fmt.Sprintf("http://%s", addr)

	fmt.Printf("文档站点已启动: %s\n", url)
	fmt.Printf("  文档目录: %s\n", docsDir)
	fmt.Printf("  修改文档后刷新页面即可，无需重启（Ctrl+C 退出）\n")

	if *open {
		go func() {
			time.Sleep(300 * time.Millisecond)
			openBrowser(url)
		}()
	}

	server := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if err := server.Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "服务异常退出: %v\n", err)
		return 1
	}
	return 0
}

func listenWithFallback(host string, port, tries int) (string, net.Listener, error) {
	var lastErr error
	for i := 0; i < tries; i++ {
		p := port + i
		addr := fmt.Sprintf("%s:%d", host, p)
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			shown := addr
			if host == "0.0.0.0" || host == "::" {
				shown = fmt.Sprintf("<本机IP>:%d", p)
			}
			return shown, ln, nil
		}
		lastErr = err
	}
	return "", nil, lastErr
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

type docServer struct {
	root    string
	docsDir string
	started time.Time
}

type pageEntry struct {
	Slug    string
	Title   string
	File    string
	Group   string
	HasTODO int
	Lines   int
	Missing bool
}

func (s *docServer) scanPages() []pageEntry {
	var out []pageEntry
	_ = filepath.WalkDir(s.docsDir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(p), ".md") {
			return nil
		}
		rel, rerr := filepath.Rel(s.docsDir, p)
		if rerr != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if rel == "README.md" {
			return nil
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return nil
		}
		text := string(b)
		group := ""
		name := rel
		if i := strings.LastIndex(rel, "/"); i >= 0 {
			group = rel[:i]
			name = rel[i+1:]
		}
		out = append(out, pageEntry{
			Slug:    strings.TrimSuffix(rel, ".md"),
			Title:   extractTitle(text, name),
			File:    rel,
			Group:   group,
			HasTODO: strings.Count(text, "TODO"),
			Lines:   strings.Count(text, "\n") + 1,
		})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out
}

var reH1 = regexp.MustCompile(`(?m)^#\s+(.+)$`)

func extractTitle(md, fallback string) string {
	if m := reH1.FindStringSubmatch(md); m != nil {
		return strings.TrimSpace(m[1])
	}
	return strings.TrimSuffix(fallback, ".md")
}

func (s *docServer) handleStatus(w http.ResponseWriter, r *http.Request) {
	pages := s.scanPages()
	total := 0
	for _, p := range pages {
		total += p.HasTODO
	}
	writeJSONResp(w, map[string]any{
		"ok": true, "pages": len(pages), "todos": total,
		"uptime_sec": int(time.Since(s.started).Seconds()),
	})
}

func (s *docServer) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	s.renderShell(w, "", nil)
}

func (s *docServer) handleDoc(w http.ResponseWriter, r *http.Request) {
	slug := strings.TrimPrefix(r.URL.Path, "/doc/")
	slug = strings.TrimSuffix(slug, "/")
	if slug == "" || strings.Contains(slug, "..") || strings.Contains(slug, "\\") ||
		strings.Count(slug, "/") > 1 {
		http.NotFound(w, r)
		return
	}
	fp := filepath.Join(s.docsDir, slug+".md")
	b, err := os.ReadFile(fp)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	body := renderMarkdown(string(b))
	s.renderShell(w, slug, []byte(body))
}

func (s *docServer) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	if q == "" {
		writeJSONResp(w, map[string]any{"results": []any{}})
		return
	}
	type hit struct {
		Slug    string `json:"slug"`
		Title   string `json:"title"`
		Snippet string `json:"snippet"`
		Line    int    `json:"line"`
	}
	var hits []hit
	for _, p := range s.scanPages() {
		b, err := os.ReadFile(filepath.Join(s.docsDir, p.File))
		if err != nil {
			continue
		}
		lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
		for i, ln := range lines {
			if strings.Contains(strings.ToLower(ln), q) {
				snip := strings.TrimSpace(ln)
				if len(snip) > 160 {
					snip = snip[:160] + "…"
				}
				hits = append(hits, hit{Slug: p.Slug, Title: p.Title, Snippet: snip, Line: i + 1})
				break
			}
		}
	}
	if len(hits) > 30 {
		hits = hits[:30]
	}
	writeJSONResp(w, map[string]any{"results": hits})
}

func writeJSONResp(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}


type navPage struct {
	Slug  string
	Title string
}

type navGroup struct {
	Title string
	Pages []navPage
}

type wikiPlanFile struct {
	Pages []struct {
		Slug    string `json:"slug"`
		Title   string `json:"title"`
		Section string `json:"section"`
		Group   string `json:"group"`
	} `json:"pages"`
}

func (s *docServer) orderedPages(pages []pageEntry) []pageEntry {
	b, err := os.ReadFile(filepath.Join(s.docsDir, "wiki.json"))
	if err != nil {
		return pages
	}
	var plan wikiPlanFile
	if json.Unmarshal(b, &plan) != nil || len(plan.Pages) == 0 {
		return pages
	}
	bySlug := map[string]pageEntry{}
	var indexPage *pageEntry
	for _, p := range pages {
		if p.Slug == "index" || p.Slug == "README" {
			cp := p
			indexPage = &cp
			continue
		}
		bySlug[p.Slug] = p
	}
	var out []pageEntry
	if indexPage != nil {
		out = append(out, *indexPage)
	}
	for _, wp := range plan.Pages {
		p, ok := bySlug[wp.Slug]
		if !ok {
			continue
		}
		p.Group = wp.Section
		out = append(out, p)
		delete(bySlug, wp.Slug)
	}
	rest := make([]pageEntry, 0, len(bySlug))
	for _, p := range bySlug {
		rest = append(rest, p)
	}
	sort.Slice(rest, func(i, j int) bool { return rest[i].Slug < rest[j].Slug })
	return append(out, rest...)
}

var wikiSectionOrder = []string{
	"系统概览",
	"系统总览",
	"快速上手",
	"架构总览",
	"核心业务链路",
	"平台机制",
	"执行与异步层",
	"执行层与异步层",
	"前端工程",
	"工程质量与运维",
	"工程质量",
	"其他",
}

var wikiSectionKeywords = [][]string{
	{"系统概览", "系统总览", "概览", "总览", "整体"},
	{"快速", "上手", "开始", "启动", "入门"},
	{"架构", "拓扑"},
	{"核心交互", "核心业务", "核心集成", "业务链路", "链路"},
	{"平台机制", "机制", "安全", "认证", "授权"},
	{"执行", "协议", "异步", "集成"},
	{"前端", "界面", "UI"},
	{"工程", "质量", "运维", "测试", "部署"},
}

func wikiSectionRank(s string) int {
	if s == "index" || s == "README" || s == "项目 Wiki" || s == "项目wiki" {
		return -1
	}
	for i, kws := range wikiSectionKeywords {
		for _, kw := range kws {
			if strings.Contains(s, kw) {
				return i
			}
		}
	}
	return len(wikiSectionKeywords)
}

func (s *docServer) navGroups() []navGroup {
	byGroup := map[string][]navPage{}
	var order []string
	_ = order
	pages := s.orderedPages(s.scanPages())
	seenGroup := map[string]bool{}
	var groupKeys []string
	for _, p := range pages {
		k := p.Group
		if k == "" {
			k = p.Slug
		}
		if !seenGroup[k] {
			seenGroup[k] = true
			groupKeys = append(groupKeys, k)
		}
	}
	sort.SliceStable(groupKeys, func(i, j int) bool {
		return wikiSectionRank(groupKeys[i]) < wikiSectionRank(groupKeys[j])
	})
	groupOrder := groupKeys
	groupOrderIndex := map[string]int{}
	for i, k := range groupOrder {
		groupOrderIndex[k] = i
	}
	var ordered []pageEntry
	for _, k := range groupOrder {
		for _, p := range pages {
			pk := p.Group
			if pk == "" {
				pk = p.Slug
			}
			if pk == k {
				ordered = append(ordered, p)
			}
		}
	}
	for _, p := range ordered {
		key := p.Group
		if key == "" {
			key = p.Slug
		}
		if _, ok := byGroup[key]; !ok {
			order = append(order, key)
		}
		byGroup[key] = append(byGroup[key], navPage{Slug: p.Slug, Title: p.Title})
	}
	sort.SliceStable(order, func(i, j int) bool {
		ri, rj := wikiSectionRank(order[i]), wikiSectionRank(order[j])
		if ri != rj {
			return ri < rj
		}
		return sectionRank(order[i]) < sectionRank(order[j])
	})

	var out []navGroup
	for _, k := range order {
		pages := byGroup[k]
		title := k
		if i := strings.LastIndex(k, "/"); i >= 0 {
			title = k[i+1:]
		}
		out = append(out, navGroup{Title: title, Pages: pages})
	}
	return out
}

func (s *docServer) renderShell(w http.ResponseWriter, activeSlug string, body []byte) {
	pages := s.scanPages()
	var nav strings.Builder
	groups := s.navGroups()
	for _, g := range groups {
		if len(g.Pages) == 1 && g.Title == g.Pages[0].Slug {
			p := g.Pages[0]
			cls := "nav-item nav-leaf"
			if p.Slug == activeSlug {
				cls += " active"
			}
			nav.WriteString(fmt.Sprintf(`<a class="%s" href="/doc/%s">%s</a>`,
				cls, p.Slug, htmlEscape(p.Title)))
			continue
		}
		if len(g.Pages) == 1 {
			p := g.Pages[0]
			cls := "nav-sub"
			if p.Slug == activeSlug {
				cls += " active"
			}
			nav.WriteString(fmt.Sprintf(`<div class="nav-group-static"><div class="nav-group-title">%s<span class="nav-count">1</span></div><div class="nav-group-body"><a class="%s" href="/doc/%s">%s</a></div></div>`,
				htmlEscape(g.Title), cls, p.Slug, htmlEscape(truncateNavLabel(p.Title))))
			continue
		}
		openAttr := ""
		for _, p := range g.Pages {
			if p.Slug == activeSlug {
				openAttr = " open"
				break
			}
		}
		nav.WriteString(fmt.Sprintf(`<details class="nav-group"%s><summary>%s<span class="nav-count">%d</span></summary><div class="nav-group-body">`,
			openAttr, htmlEscape(g.Title), len(g.Pages)))
		for _, p := range g.Pages {
			cls := "nav-sub"
			if p.Slug == activeSlug {
				cls += " active"
			}
			label := truncateNavLabel(p.Title)
			nav.WriteString(fmt.Sprintf(`<a class="%s" href="/doc/%s">%s</a>`, cls, p.Slug, htmlEscape(label)))
		}
		nav.WriteString("</div></details>")
	}

	totalTODO := 0
	for _, p := range pages {
		totalTODO += p.HasTODO
	}

	var main string
	if body == nil {
		main = s.renderLanding(pages, totalTODO)
	} else {
		main = string(body)
	}

	page := `<!DOCTYPE html>
<html lang="zh-CN"><head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>codewiki</title>
<link rel="stylesheet" href="/assets/app.css?v={ASSET_VER}">
</head><body>
<header class="topbar">
  <button class="menu-btn" onclick="document.body.classList.toggle('nav-open')">☰</button>
  <a class="brand" href="/">codewiki</a>
  <input id="q" class="search" type="search" placeholder="搜索文档…" autocomplete="off">
  <button class="theme-btn" onclick="toggleTheme()" title="切换主题">◐</button>
</header>
<div class="layout">
  <nav class="sidebar">` + nav.String() + `</nav>
  <main class="content" id="content">` + main + `</main>
</div>
<div id="search-results" class="search-results hidden"></div>
<script src="/assets/app.js?v={ASSET_VER}"></script>
</body></html>`
	page = strings.ReplaceAll(page, "{ASSET_VER}", assetVer)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(page))
}

func (s *docServer) renderLanding(pages []pageEntry, totalTODO int) string {
	var b strings.Builder
	b.WriteString("<h1>文档索引</h1>")
	b.WriteString(fmt.Sprintf(`<p class="meta">%d 篇文档 · 共 %d 处 TODO 待补</p>`, len(pages), totalTODO))
	b.WriteString(`<div class="cards">`)
	for _, p := range pages {
		todo := ""
		if p.HasTODO > 0 {
			todo = fmt.Sprintf(`<span class="badge">%d TODO</span>`, p.HasTODO)
		} else {
			todo = `<span class="badge done">完整</span>`
		}
		b.WriteString(fmt.Sprintf(
			`<a class="card" href="/doc/%s"><h3>%s</h3><p>%d 行 %s</p></a>`,
			p.Slug, htmlEscape(p.Title), p.Lines, todo))
	}
	b.WriteString(`</div>`)
	return b.String()
}

func (s *docServer) handleCSS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, must-revalidate")
	_, _ = w.Write([]byte(siteCSS))
}

func (s *docServer) handleJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, must-revalidate")
	_, _ = w.Write([]byte(siteJS))
}

func htmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

var sectionKeywords = []string{
	"快速",
	"概览",
	"架构",
	"链路",
	"前端",
	"执行",
	"平台",
	"工程",
}

func sectionRank(name string) int {
	base := name
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	for i, kw := range sectionKeywords {
		if strings.Contains(base, kw) {
			return i
		}
	}
	return len(sectionKeywords) + 1
}