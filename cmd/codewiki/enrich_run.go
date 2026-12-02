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
	"strings"
	"sync"
)

func blockHashKey(s string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(s)))
	return hex.EncodeToString(sum[:])[:12]
}

type enrichedIndex struct {
	Docs map[string][]string `json:"docs"`
}

func enrichedIndexPath(root string) string {
	return filepath.Join(root, ".codewiki", "enriched.json")
}

func loadEnrichedIndex(root string) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	b, err := os.ReadFile(enrichedIndexPath(root))
	if err != nil {
		return out
	}
	var idx enrichedIndex
	if err := json.Unmarshal(b, &idx); err != nil {
		return out
	}
	for doc, hashes := range idx.Docs {
		set := map[string]bool{}
		for _, h := range hashes {
			set[h] = true
		}
		out[doc] = set
	}
	return out
}

func saveEnrichedIndex(root string, done map[string]map[string]bool) error {
	idx := enrichedIndex{Docs: map[string][]string{}}
	for doc, set := range done {
		var hashes []string
		for h := range set {
			hashes = append(hashes, h)
		}
		sort.Strings(hashes)
		idx.Docs[doc] = hashes
	}
	p := enrichedIndexPath(root)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(b, '\n'), 0o644)
}

func processDoc(f *Facts, docsDir, file string, group []enrichJob, client *LLMClient, cfg LLMConfig, total *enrichStats, mu *sync.Mutex) ([]string, error) {
	slug := file
	path := filepath.Join(docsDir, filepath.FromSlash(file)+".md")
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	original := strings.ReplaceAll(string(b), "\r\n", "\n")

	type replacement struct {
		start, end int
		text       string
		key        string
	}
	var reps []replacement

	workers := cfg.Concurrency
	if workers < 1 {
		workers = 1
	}
	if workers > len(group) {
		workers = len(group)
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	var repMu sync.Mutex

	for _, j := range group {
		wg.Add(1)
		go func(j enrichJob) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			prompt := buildUserPrompt(j.spec, j.sec, j.block, j.ev, cfg.Language)
			out, tokens, err := client.Complete(enrichSystemPrompt, prompt)

			mu.Lock()
			total.PromptToks += estimateTokens(prompt)
			total.OutputToks += tokens
			mu.Unlock()

			if err != nil {
				mu.Lock()
				total.Failed++
				mu.Unlock()
				fmt.Fprintf(os.Stderr, "  [%s] 章节「%s」失败: %v\n", slug, lastHeading(j.sec), err)
				return
			}

			clean := sanitizeMermaidIn(cleanLLMOutput(out))
			if clean == "" {
				mu.Lock()
				total.Skipped++
				mu.Unlock()
				return
			}

			withCite, _ := convertCitationsWithRoot(f.Root, clean, j.ev)
			newBlock := dedupeSrcTags(strings.TrimRight(withCite, "\n"))

			repMu.Lock()
			reps = append(reps, replacement{j.start, j.end, newBlock, blockHashKey(j.block)})
			repMu.Unlock()
		}(j)
	}
	wg.Wait()

	if len(reps) == 0 {
		return nil, nil
	}

	sort.Slice(reps, func(i, j int) bool { return reps[i].start > reps[j].start })
	lines := strings.Split(original, "\n")
	var appliedKeys []string
	prevStart := len(lines) + 1
	for _, r := range reps {
		start, end := r.start, r.end
		if start < 1 || end < start || end > len(lines) {
			continue
		}

		if end >= prevStart {
			continue
		}
		newLines := strings.Split(r.text, "\n")
		tail := append([]string{}, lines[end:]...)
		lines = append(lines[:start-1], append(newLines, tail...)...)
		prevStart = start
		appliedKeys = append(appliedKeys, r.key)
	}

	if len(appliedKeys) == 0 {
		return nil, nil
	}

	updated := strings.Join(lines, "\n")
	if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
		return nil, err
	}

	mu.Lock()
	total.Filled += len(appliedKeys)
	total.Sections += len(group)
	mu.Unlock()
	fmt.Printf("  [%s] 补全 %d/%d 个段落\n", slug, len(appliedKeys), len(group))
	return appliedKeys, nil
}

func lastHeading(sec docSection) string {
	if len(sec.HeadingPath) == 0 {
		return "(无标题)"
	}
	return sec.HeadingPath[len(sec.HeadingPath)-1]
}

var reFenceWrap = regexp.MustCompile("(?s)^```(?:markdown|md)?\\s*\n(.*)\n```\\s*$")

var reThinkPair = regexp.MustCompile(`(?is)<(?:think|thinking|reasoning|reflection)>.*?</(?:think|thinking|reasoning|reflection)>`)

func stripThinkBlocks(s string) string {
	s = reThinkPair.ReplaceAllString(s, "")
	lower := strings.ToLower(s)
	if idx := strings.LastIndex(lower, "<think"); idx >= 0 {
		if !strings.Contains(lower[idx:], "</think") {
			s = s[:idx]
		}
	}

	for _, tag := range []string{"</think>", "</thinking>", "</reasoning>", "</reflection>"} {
		s = strings.ReplaceAll(s, tag, "")
	}
	return strings.TrimSpace(s)
}

var reNeedInline = regexp.MustCompile(`(?s)<!--\s*need:.*?-->`)
var reTodoPhrase = regexp.MustCompile(`(?i)[（(\[【]?\s*TODO\s*[）)\]】]?[：:]?`)

func stripPlaceholderArtifacts(s string) string {
	s = reNeedInline.ReplaceAllString(s, "")
	s = reTodoPhrase.ReplaceAllString(s, "")
	s = reMultiSpace.ReplaceAllString(s, " ")
	s = strings.Join(strings.Split(s, "\n"), "\n")
	return strings.TrimSpace(s)
}

func cleanLLMOutput(s string) string {
	s = stripThinkBlocks(s)
	s = stripPlaceholderArtifacts(s)
	s = strings.TrimSpace(s)
	if m := reFenceWrap.FindStringSubmatch(s); m != nil {
		s = m[1]
	}
	s = strings.TrimSpace(s)

	for {
		parts := strings.SplitN(s, "\n", 2)
		if len(parts) < 2 {
			break
		}
		if reHeadingAny.MatchString(strings.TrimSpace(parts[0])) {
			s = strings.TrimSpace(parts[1])
			continue
		}
		break
	}
	return strings.TrimSpace(s)
}

var rePunctSpace = regexp.MustCompile(`\s+([，。；：、！？）】」》])`)
var reMultiSpace = regexp.MustCompile(`[ \t]{2,}`)

func dedupeSrcTags(block string) string {
	lines := strings.Split(block, "\n")
	seen := map[string]bool{}
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		trimmed := strings.TrimRight(ln, " \t")
		if reSrcTag.MatchString(strings.TrimSpace(trimmed)) {
			key := strings.TrimSpace(trimmed)
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		out = append(out, trimmed)
	}

	collapsed := make([]string, 0, len(out))
	blank := 0
	for _, ln := range out {
		if strings.TrimSpace(ln) == "" {
			blank++
			if blank > 1 {
				continue
			}
		} else {
			blank = 0
		}
		collapsed = append(collapsed, ln)
	}
	return strings.Join(collapsed, "\n")
}

func tidyPunctuation(s string) string {
	s = rePunctSpace.ReplaceAllString(s, "$1")
	s = reMultiSpace.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "（）", "")
	s = strings.ReplaceAll(s, "()", "")
	s = strings.ReplaceAll(s, "[]", "")
	return s
}

func convertCitationsWithRoot(root, text string, ev []evidence) (string, []evidence) {
	byIdx := map[int]evidence{}
	for _, e := range ev {
		byIdx[e.Index] = e
	}
	usedIdx := map[int]bool{}
	var used []evidence

	out := reEvidenceRef.ReplaceAllStringFunc(text, func(m string) string {
		sub := reEvidenceRef.FindStringSubmatch(m)
		if sub == nil {
			return m
		}
		idx := atoiSafe(sub[1])
		e, ok := byIdx[idx]
		if !ok {
			return ""
		}
		if !usedIdx[idx] {
			usedIdx[idx] = true
			used = append(used, e)
		}
		return ""
	})
	out = tidyPunctuation(out)

	if len(used) > 0 {
		sort.SliceStable(used, func(i, j int) bool { return used[i].Index < used[j].Index })
		var tags strings.Builder
		for _, e := range used {
			if tag := srcTag(root, e.Path, e.Start, e.End); tag != "" {
				tags.WriteString(tag + "\n")
			}
		}
		if tags.Len() > 0 {
			out = strings.TrimRight(out, "\n") + "\n\n" + strings.TrimRight(tags.String(), "\n")
		}
	}
	return out, used
}
