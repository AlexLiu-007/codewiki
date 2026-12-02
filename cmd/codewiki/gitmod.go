package main

import (
	"bufio"
	"bytes"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func collectGit(root string, files []FileFact) GitInfo {
	info := GitInfo{}
	if _, err := exec.LookPath("git"); err != nil {
		return info
	}
	if !isGitRepo(root) {
		return info
	}
	info.Available = true

	if out, err := gitOut(root, "rev-parse", "--short", "HEAD"); err == nil {
		info.Head = strings.TrimSpace(out)
	}
	if out, err := gitOut(root, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		info.Branch = strings.TrimSpace(out)
	}
	if out, err := gitOut(root, "status", "--porcelain"); err == nil {
		info.WorkingDirty = strings.TrimSpace(out) != ""
	}
	if out, err := gitOut(root, "log", "--format=%cI", "--reverse"); err == nil {
		lines := nonEmptyLines(out)
		if len(lines) > 1 {
			info.FirstCommitAt = lines[0]
			info.LastCommitAt = lines[len(lines)-1]
		} else if len(lines) == 1 {
			info.FirstCommitAt = lines[0]
			info.LastCommitAt = lines[0]
		}
	}

	out, err := gitOut(root, "log", "--name-only", "--format=__C__%cI")
	if err != nil {
		return info
	}
	churn := map[string]int{}
	last := map[string]string{}
	curTime := ""
	commits := 0
	sc := bufio.NewScanner(bytes.NewBufferString(out))
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		ln := sc.Text()
		if strings.HasPrefix(ln, "__C__") {
			curTime = strings.TrimPrefix(ln, "__C__")
			commits++
			continue
		}
		p := strings.TrimSpace(ln)
		if p == "" {
			continue
		}
		churn[p]++
		if _, ok := last[p]; !ok {
			last[p] = curTime
		}
	}
	info.Commits = commits

	for i := range files {
		files[i].Churn = churn[files[i].Path]
		files[i].LastCommit = last[files[i].Path]
	}
	info.LastCommitAt = lastOf(last, info.LastCommitAt)
	return info
}

func lastOf(m map[string]string, fallback string) string {
	var best string
	for _, v := range m {
		if v > best {
			best = v
		}
	}
	if best == "" {
		return fallback
	}
	return best
}

func isGitRepo(root string) bool {
	out, err := gitOut(root, "rev-parse", "--is-inside-work-tree")
	return err == nil && strings.TrimSpace(out) == "true"
}

func gitOut(root string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root

	cmd.Env = append(cmd.Environ(), "GIT_PAGER=cat", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	b, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, ln := range strings.Split(s, "\n") {
		if t := strings.TrimSpace(ln); t != "" {
			out = append(out, t)
		}
	}
	return out
}

var aggregatorDirs = map[string]bool{
	"src": true, "services": true, "packages": true, "apps": true, "lib": true,
	"libs": true, "internal": true, "pkg": true, "cmd": true, "modules": true,
	"components": true, "server": true, "client": true, "backend": true, "frontend": true,
}

func moduleOf(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) == 1 {
		return "(root)"
	}
	if len(parts) == 2 {
		return parts[0]
	}
	if aggregatorDirs[parts[0]] {
		return parts[0] + "/" + parts[1]
	}
	return parts[0]
}

func buildModules(files []FileFact, syms []Symbol, routes []Route, cfg []ConfigItem, tables []Table) []Module {
	idx := map[string]*Module{}
	imports := map[string]map[string]bool{}
	for _, f := range files {
		m := f.Module
		mod, ok := idx[m]
		if !ok {
			mod = &Module{Name: m}
			idx[m] = mod
			imports[m] = map[string]bool{}
		}
		mod.Files++
		mod.Lines += f.Lines
		if !containsStr(mod.Languages, f.Language) {
			mod.Languages = append(mod.Languages, f.Language)
		}
	}
	out := make([]Module, 0, len(idx))
	for _, mod := range idx {
		out = append(out, *mod)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Files != out[j].Files {
			return out[i].Files > out[j].Files
		}
		return out[i].Name < out[j].Name
	})
	for i := range out {
		sort.Strings(out[i].Languages)
	}
	return out
}

func detectModuleDeps(root string, files []FileFact, mods []Module) map[string][]string {

	byPath := map[string]bool{}
	dirFiles := map[string][]string{}
	for _, f := range files {
		byPath[f.Path] = true
		d := pathDir(f.Path)
		dirFiles[d] = append(dirFiles[d], f.Path)
	}

	goModDirs := map[string]string{}
	for _, f := range files {
		if strings.HasSuffix(f.Path, "go.mod") {
			if b, ok := readFile(root, f.Path); ok {
				for _, ln := range strings.Split(string(b), "\n") {
					t := strings.TrimSpace(ln)
					if strings.HasPrefix(t, "module ") {
						goModDirs[strings.TrimSpace(strings.TrimPrefix(t, "module "))] = pathDir(f.Path)
					}
				}
			}
		}
	}

	deps := map[string]map[string]bool{}
	addDep := func(from, to string) {
		if from == to || from == "" || to == "" {
			return
		}
		if deps[from] == nil {
			deps[from] = map[string]bool{}
		}
		deps[from][to] = true
	}

	for _, f := range files {
		if !isCodeLang(f.Language) {
			continue
		}
		b, ok := readFile(root, f.Path)
		if !ok {
			continue
		}
		fileDir := pathDir(f.Path)
		for _, target := range importTargets(string(b), f.Language) {
			for _, resolved := range resolveImport(target, f.Language, fileDir, byPath, dirFiles, goModDirs) {
				addDep(f.Module, moduleOf(resolved))
			}
		}
	}

	out := map[string][]string{}
	for from, set := range deps {
		for to := range set {
			out[from] = append(out[from], to)
		}
		sort.Strings(out[from])
	}
	return out
}

func pathDir(p string) string {
	i := strings.LastIndex(p, "/")
	if i < 0 {
		return ""
	}
	return p[:i]
}

func resolveImport(target, lang, fileDir string, byPath map[string]bool, dirFiles map[string][]string, goModDirs map[string]string) []string {
	target = strings.TrimSpace(target)
	if target == "" {
		return nil
	}
	var out []string

	if strings.HasPrefix(target, ".") {
		base := joinPath(fileDir, target)
		for _, ext := range []string{"", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".py"} {
			p := base + ext
			if byPath[p] {
				out = append(out, p)
			}

			p = base + "/index" + ext
			if byPath[p] {
				out = append(out, p)
			}
		}
		return out
	}

	if lang == "Go" {
		for modPath, modDir := range goModDirs {
			if target == modPath {
				for _, fp := range dirFiles[modDir] {
					out = append(out, fp)
				}
				continue
			}
			if strings.HasPrefix(target, modPath+"/") {
				rel := strings.TrimPrefix(target, modPath+"/")
				d := joinPath(modDir, rel)
				for _, fp := range dirFiles[d] {
					out = append(out, fp)
				}
			}
		}
		return out
	}

	if lang == "Python" {
		if p := joinPath(fileDir, target) + ".py"; byPath[p] {
			out = append(out, p)
		}
		dotted := strings.ReplaceAll(target, ".", "/")
		if p := dotted + ".py"; byPath[p] {
			out = append(out, p)
		}
		if p := joinPath(fileDir, dotted) + ".py"; byPath[p] {
			out = append(out, p)
		}
		for _, fp := range dirFiles[dotted] {
			out = append(out, fp)
		}
		return out
	}

	return nil
}

func joinPath(a, b string) string {
	var parts []string
	if a != "" {
		parts = append(parts, strings.Split(a, "/")...)
	}
	parts = append(parts, strings.Split(b, "/")...)
	var stack []string
	for _, p := range parts {
		switch p {
		case "", ".":
			continue
		case "..":
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		default:
			stack = append(stack, p)
		}
	}
	return strings.Join(stack, "/")
}

func importTargets(src, lang string) []string {
	var out []string
	lines := strings.Split(src, "\n")
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		switch lang {
		case "Go":
			if strings.HasPrefix(t, "import ") || strings.Contains(t, "\"") && strings.Contains(t, "/") {
				if i := strings.Index(t, "\""); i >= 0 {
					if j := strings.Index(t[i+1:], "\""); j >= 0 {
						out = append(out, t[i+1:i+1+j])
					}
				}
			}
		case "TypeScript", "JavaScript":
			if strings.Contains(t, "import ") || strings.Contains(t, "require(") {
				if i := strings.Index(t, "'"); i >= 0 {
					if j := strings.Index(t[i+1:], "'"); j >= 0 {
						out = append(out, t[i+1:i+1+j])
					}
				} else if i := strings.Index(t, "\""); i >= 0 {
					if j := strings.Index(t[i+1:], "\""); j >= 0 {
						out = append(out, t[i+1:i+1+j])
					}
				}
			}
		case "Python":
			if strings.HasPrefix(t, "from ") {
				f := strings.Fields(t)
				if len(f) >= 2 {
					out = append(out, f[1])
				}
			} else if strings.HasPrefix(t, "import ") {
				f := strings.Fields(t)
				if len(f) >= 2 {
					out = append(out, strings.TrimSuffix(f[1], ","))
				}
			}
		}
	}
	return out
}

func containsStr(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}

func detectEntrypoints(files []FileFact, syms []Symbol) []Entrypoint {
	var out []Entrypoint
	for _, s := range syms {
		isTest := strings.HasSuffix(s.Path, "_test.go") ||
			strings.HasPrefix(filepath.Base(s.Path), "test_") ||
			strings.HasPrefix(pathDir(s.Path), "tests") ||
			strings.HasPrefix(s.Path, "tests/")

		if isTest {

			if s.Kind == "function" {
				out = append(out, Entrypoint{File: s.Path, Symbol: s.Name, Kind: "test-suite", Module: s.Module, Line: s.Line})
			}
			continue
		}

		switch {
		case s.Name == "main" && s.Kind == "function":
			out = append(out, Entrypoint{File: s.Path, Symbol: "main", Kind: "cli", Module: s.Module, Line: s.Line})
		case isWorkerName(s.Name):
			out = append(out, Entrypoint{File: s.Path, Symbol: s.Name, Kind: "worker", Module: s.Module, Line: s.Line})
		}
	}
	return out
}

func isWorkerName(name string) bool {
	n := strings.ToLower(name)
	for _, kw := range []string{"reconcile", "cron", "worker", "scheduler", "sweeper", "job", "consumer", "poller", "heartbeat", "cleanup"} {
		if n == kw || strings.HasPrefix(n, kw+"_") || strings.HasSuffix(n, "_"+kw) ||
			strings.HasPrefix(n, "run_"+kw) || strings.Contains(n, "_"+kw+"_") {
			return true
		}
	}
	return false
}
