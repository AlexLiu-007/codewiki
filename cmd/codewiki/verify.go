package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var reSrcTag = regexp.MustCompile(`<!--\s*src:\s*(\S+?):(\d+)-(\d+)\s+sha:([0-9a-f]{8})\s+anchor:"([^"]*)"\s*-->`)

func nowStamp() string {
	return time.Now().UTC().Format(time.RFC3339)
}

type Ref struct {
	DocFile string
	DocLine int
	Path    string
	Start   int
	End     int
	SHA     string
	Anchor  string
}

type RefResult struct {
	Ref
	Status  string `json:"status"`
	Actual  string `json:"actual_sha,omitempty"`
	Detail  string `json:"detail,omitempty"`
	Suggest [2]int `json:"suggested_range,omitempty"`
}

type VerifyReport struct {
	Schema      int            `json:"schema"`
	Tool        string         `json:"tool"`
	CheckedAt   string         `json:"checked_at"`
	DocsDir     string         `json:"docs_dir"`
	DocsScanned int            `json:"docs_scanned"`
	TotalRefs   int            `json:"total_refs"`
	OK          int            `json:"ok"`
	Stale       int            `json:"stale"`
	MissingFile int            `json:"missing_file"`
	BadRange    int            `json:"bad_range"`
	LineDrift   int            `json:"line_drift"`
	NoRefDocs   []string       `json:"docs_without_any_ref"`
	OrphanFiles []string       `json:"files_no_doc_references"`
	Coverage    float64        `json:"symbol_coverage_pct"`
	MissingSym  int            `json:"symbols_without_doc"`
	Incomplete  int            `json:"unfilled_placeholders"`
	Mermaid     int            `json:"mermaid_issues"`
	MermaidList []MermaidIssue `json:"mermaid_details,omitempty"`
	Results     []RefResult    `json:"results"`
}

func cmdVerify(args []string) int {
	fs := newFlagSet("verify")
	root := fs.String("root", ".", "仓库根目录")
	docs := fs.String("docs", "", "文档目录，默认 <root>/docs")
	factsPath := fs.String("facts", "", "facts.json 路径")
	strict := fs.Bool("strict", false, "行号漂移也算失败（默认仅 内容过期/文件缺失/区间非法 算失败）")
	fix := fs.Bool("fix", false, "自动修正纯行号漂移的出处标记（不改任何代码）")
	asJSON := fs.Bool("json", false, "输出 JSON 报告")
	maxList := fs.Int("max", 20, "每类问题最多列出的条数")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	fp := *factsPath
	if fp == "" {
		fp = filepath.Join(*root, ".codewiki", "facts.json")
	}
	facts, err := loadFacts(fp)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取 facts 失败（先跑 codewiki scan）: %v\n", err)
		return 1
	}

	docsDir := resolveDocsDir(*root, *docs)

	rep, err := verifyDocs(*root, docsDir, facts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "verify 失败: %v\n", err)
		return 1
	}

	if *fix && rep.LineDrift > 0 {
		n, ferr := applyFix(*root, docsDir, rep)
		if ferr != nil {
			fmt.Fprintf(os.Stderr, "修正失败: %v\n", ferr)
		} else {
			fmt.Printf("已修正 %d 处行号漂移（内容未变，仅更新行号）\n", n)
			rep, err = verifyDocs(*root, docsDir, facts)
			if err != nil {
				fmt.Fprintf(os.Stderr, "复检失败: %v\n", err)
				return 1
			}
		}
	}

	if *asJSON {
		b, _ := json.MarshalIndent(rep, "", "  ")
		fmt.Println(string(b))
	} else {
		printReport(rep, *maxList)
	}

	fail := rep.Stale > 0 || rep.MissingFile > 0 || rep.BadRange > 0 || rep.Incomplete > 0 || rep.Mermaid > 0
	if *strict && rep.LineDrift > 0 {
		fail = true
	}
	if fail {
		return 1
	}
	return 0
}

func verifyDocs(root, docsDir string, facts *Facts) (*VerifyReport, error) {
	rep := &VerifyReport{
		Schema: 1, Tool: "codewiki/" + toolVersion,
		DocsDir:   filepath.ToSlash(docsDir),
		CheckedAt: nowStamp(),
	}

	var docs []string
	err := filepath.WalkDir(docsDir, func(p string, d os.DirEntry, e error) error {
		if e != nil || d.IsDir() {
			return nil
		}
		if strings.EqualFold(filepath.Ext(p), ".md") {
			docs = append(docs, p)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("无法遍历文档目录 %s: %w", docsDir, err)
	}
	sort.Strings(docs)
	rep.DocsScanned = len(docs)
	for _, d := range docs {
		if b, err := os.ReadFile(d); err == nil {
			rep.Incomplete += strings.Count(string(b), placeholderMarker)
		}
	}

	referenced := map[string]bool{}
	docsWithRef := map[string]bool{}
	var results []RefResult

	lineCache := map[string][]string{}

	for _, docPath := range docs {
		b, rerr := os.ReadFile(docPath)
		if rerr != nil {
			continue
		}
		rel, _ := filepath.Rel(docsDir, docPath)
		rel = filepath.ToSlash(rel)
		lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
		for i, ln := range lines {
			for _, m := range reSrcTag.FindAllStringSubmatch(ln, -1) {
				start, _ := strconv.Atoi(m[2])
				end, _ := strconv.Atoi(m[3])
				r := Ref{
					DocFile: rel, DocLine: i + 1, Path: m[1],
					Start: start, End: end, SHA: m[4], Anchor: m[5],
				}
				res := checkRef(root, r, lineCache)
				results = append(results, res)
				docsWithRef[rel] = true
				if res.Status == "ok" || res.Status == "line-drift" {
					referenced[r.Path] = true
				}
			}
		}
	}

	for _, d := range docs {
		rel, _ := filepath.Rel(docsDir, d)
		rel = filepath.ToSlash(rel)
		if !docsWithRef[rel] {
			rep.NoRefDocs = append(rep.NoRefDocs, rel)
		}
	}

	rep.TotalRefs = len(results)
	for _, r := range results {
		switch r.Status {
		case "ok":
			rep.OK++
		case "stale":
			rep.Stale++
		case "missing-file":
			rep.MissingFile++
		case "bad-range":
			rep.BadRange++
		case "line-drift":
			rep.LineDrift++
		}
	}

	for _, f := range facts.Files {
		if !isCodeLang(f.Language) {
			continue
		}
		if !referenced[f.Path] {
			rep.OrphanFiles = append(rep.OrphanFiles, f.Path)
		}
	}
	sort.Strings(rep.OrphanFiles)

	if len(facts.Symbols) > 0 {
		var all strings.Builder
		for _, d := range docs {
			if b, err := os.ReadFile(d); err == nil {
				all.Write(b)
			}
		}
		text := all.String()
		total, missing := 0, 0
		for _, s := range facts.Symbols {
			if !s.Exported {
				continue
			}
			total++
			if !strings.Contains(text, s.Name) {
				missing++
			}
		}
		rep.MissingSym = missing
		if total > 0 {
			rep.Coverage = float64(total-missing) / float64(total) * 100
		}
	}

	sort.SliceStable(results, func(i, j int) bool {
		return results[i].Status != "ok" && results[j].Status == "ok"
	})
	rep.Results = results

	if issues := checkMermaidInDir(docsDir); len(issues) > 0 {
		rep.Mermaid = len(issues)
		rep.MermaidList = issues
	}
	return rep, nil
}

func checkRef(root string, r Ref, cache map[string][]string) RefResult {
	res := RefResult{Ref: r}
	if r.Start < 1 || r.End < r.Start {
		res.Status = "bad-range"
		res.Detail = fmt.Sprintf("区间非法：%d-%d", r.Start, r.End)
		return res
	}
	lines, ok := cache[r.Path]
	if !ok {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(r.Path)))
		if err != nil {
			res.Status = "missing-file"
			res.Detail = "文件不存在或不可读"
			return res
		}
		lines = strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
		cache[r.Path] = lines
	}
	if r.End > len(lines) {
		res.Status = "bad-range"
		res.Detail = fmt.Sprintf("区间越界：文件只有 %d 行", len(lines))
		return res
	}

	cur := blockHash(lines, r.Start, r.End)
	res.Actual = cur

	if cur == r.SHA {
		res.Status = "ok"
		return res
	}

	n := r.End - r.Start + 1
	for _, cand := range candidateStarts(lines, r.Anchor) {
		if cand+n-1 > len(lines) {
			continue
		}
		if blockHash(lines, cand, cand+n-1) == r.SHA {
			res.Status = "line-drift"
			res.Detail = fmt.Sprintf("内容未变但行号已移动：%d-%d → %d-%d", r.Start, r.End, cand, cand+n-1)
			res.Suggest = [2]int{cand, cand + n - 1}
			return res
		}
	}

	res.Status = "stale"
	res.Detail = "被引用的代码段已变更，文档正文需复核"
	return res
}

func blockHash(lines []string, start, end int) string {
	if start < 1 || end < start || end > len(lines) {
		return ""
	}
	sum := sha256.Sum256([]byte(strings.Join(lines[start-1:end], "\n")))
	return hex.EncodeToString(sum[:])[:8]
}

func candidateStarts(lines []string, anchor string) []int {
	a := normalizeAnchor(anchor)
	if a == "" {
		return nil
	}
	var out []int
	for i, ln := range lines {
		t := normalizeAnchor(ln)
		if t == "" {
			continue
		}
		if t == a || strings.HasPrefix(t, a) {
			out = append(out, i+1)
		}
	}
	return out
}

func normalizeAnchor(s string) string {
	s = strings.ReplaceAll(s, "\t", " ")

	s = strings.ReplaceAll(s, "\"", "")
	s = strings.ReplaceAll(s, "'", "")
	s = strings.Join(strings.Fields(s), " ")
	s = strings.TrimSuffix(s, " {")
	s = strings.TrimSpace(s)
	return s
}

func applyFix(root, docsDir string, rep *VerifyReport) (int, error) {
	byDoc := map[string][]RefResult{}
	for _, r := range rep.Results {
		if r.Status == "line-drift" {
			byDoc[r.DocFile] = append(byDoc[r.DocFile], r)
		}
	}
	total := 0
	for docRel, refs := range byDoc {
		abs := filepath.Join(docsDir, filepath.FromSlash(docRel))
		b, err := os.ReadFile(abs)
		if err != nil {
			continue
		}
		text := strings.ReplaceAll(string(b), "\r\n", "\n")
		lines := strings.Split(text, "\n")
		for _, r := range refs {
			oldTag := buildTag(r.Ref)
			newRef := r.Ref
			newRef.Start, newRef.End = r.Suggest[0], r.Suggest[1]
			if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(r.Path))); err == nil {
				fl := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
				newRef.SHA = blockHash(fl, newRef.Start, newRef.End)

				newRef.Anchor = ""
				for i := newRef.Start - 1; i < newRef.End && i < len(fl); i++ {
					if t := strings.TrimSpace(fl[i]); t != "" {
						newRef.Anchor = t
						break
					}
				}
			}
			newTag := buildTag(newRef)
			idx := r.DocLine - 1
			if idx >= 0 && idx < len(lines) && strings.Contains(lines[idx], oldTag) {
				lines[idx] = strings.Replace(lines[idx], oldTag, newTag, 1)
				total++
			}
		}
		if err := os.WriteFile(abs, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
			return total, err
		}
	}
	return total, nil
}

func buildTag(r Ref) string {
	h := r.SHA
	return fmt.Sprintf(`<!-- src: %s:%d-%d sha:%s anchor:"%s" -->`,
		r.Path, r.Start, r.End, h, sanitizeAnchor(r.Anchor))
}

func sanitizeAnchor(s string) string {
	s = strings.ReplaceAll(s, `"`, `'`)
	s = strings.ReplaceAll(s, "-->", "- -")
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 100 {
		s = s[:100]
	}
	return s
}

func printReport(rep *VerifyReport, maxList int) {
	fmt.Printf("文档校验：%s\n", rep.DocsDir)
	fmt.Printf("扫描 %d 篇文档，%d 处出处引用\n\n", rep.DocsScanned, rep.TotalRefs)

	fmt.Printf("  ✅ 有效         %d\n", rep.OK)
	if rep.LineDrift > 0 {
		fmt.Printf("  ⚠️  行号漂移     %d  （内容未变；verify -fix 可自动修正）\n", rep.LineDrift)
	}
	if rep.Stale > 0 {
		fmt.Printf("  ❌ 内容过期     %d\n", rep.Stale)
	}
	if rep.MissingFile > 0 {
		fmt.Printf("  ❌ 文件缺失     %d\n", rep.MissingFile)
	}
	if rep.BadRange > 0 {
		fmt.Printf("  ❌ 区间非法     %d\n", rep.BadRange)
	}
	if rep.Incomplete > 0 {
		fmt.Printf("  ❌ 未填充占位   %d （文档不完整，先跑 codewiki enrich）\n", rep.Incomplete)
	}
	if rep.Mermaid > 0 {
		fmt.Printf("  ❌ Mermaid 语法   %d （图会渲染失败）\n", rep.Mermaid)
		for i, m := range rep.MermaidList {
			if i >= 8 {
				fmt.Printf("     … 共 %d 处\n", len(rep.MermaidList))
				break
			}
			fmt.Printf("     %s:%d  [%s] %s\n", m.File, m.Line, m.Kind, m.Detail)
		}
	}
	fmt.Printf("\n符号文档覆盖：%.1f%%（%d 个导出符号未被任何文档提及）\n", rep.Coverage, rep.MissingSym)

	shown := 0
	for _, r := range rep.Results {
		if r.Status == "ok" {
			continue
		}
		if shown >= maxList {
			fmt.Printf("\n… 其余问题省略（-max 调整）\n")
			break
		}
		fmt.Printf("\n[%s] %s:%d\n  引用 %s:%d-%d\n  %s\n",
			r.Status, r.DocFile, r.DocLine, r.Path, r.Start, r.End, r.Detail)
		shown++
	}

	if len(rep.NoRefDocs) > 0 && shown < maxList {
		fmt.Printf("\n未含任何出处的文档（无法校验，等于不可信）：\n")
		for i, d := range rep.NoRefDocs {
			if i >= 10 {
				fmt.Printf("  … 共 %d 篇\n", len(rep.NoRefDocs))
				break
			}
			fmt.Printf("  - %s\n", d)
		}
	}
	if len(rep.OrphanFiles) > 0 && shown < maxList {
		fmt.Printf("\n未被任何文档引用的代码文件：%d 个\n", len(rep.OrphanFiles))
		for i, d := range rep.OrphanFiles {
			if i >= 10 {
				fmt.Printf("  … 共 %d 个\n", len(rep.OrphanFiles))
				break
			}
			fmt.Printf("  - %s\n", d)
		}
	}
}
