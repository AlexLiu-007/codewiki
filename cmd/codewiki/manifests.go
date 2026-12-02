package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

func readFile(root, rel string) ([]byte, bool) {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return nil, false
	}
	return b, true
}

var reGoModRequire = regexp.MustCompile(`^\s*([\w\.\-/]+\.[\w\.\-/]+)\s+(v[\w\.\-\+]+)`)
var reGoModSingleRequire = regexp.MustCompile(`^require\s+([\w\.\-/]+)\s+(v[\w\.\-\+]+)`)

func parseGoMod(root string, f FileFact) (DepGroup, bool) {
	b, ok := readFile(root, f.Path)
	if !ok {
		return DepGroup{}, false
	}
	g := DepGroup{Ecosystem: "go", Manifest: f.Path, Module: f.Module}
	inBlock := false
	for _, ln := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "require (") {
			inBlock = true
			continue
		}
		if inBlock && strings.HasPrefix(t, ")") {
			inBlock = false
			continue
		}
		if inBlock {
			if m := reGoModRequire.FindStringSubmatch(t); m != nil {
				scope := "runtime"
				if strings.Contains(t, "// indirect") {
					scope = "indirect"
				}
				g.Deps = append(g.Deps, Dep{Name: m[1], Version: m[2], Scope: scope})
			}
			continue
		}
		if m := reGoModSingleRequire.FindStringSubmatch(t); m != nil {
			g.Deps = append(g.Deps, Dep{Name: m[1], Version: m[2], Scope: "runtime"})
		}
	}
	return g, len(g.Deps) > 0
}

func parsePackageJSON(root string, f FileFact) (DepGroup, bool) {
	b, ok := readFile(root, f.Path)
	if !ok {
		return DepGroup{}, false
	}
	var doc struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
		Scripts         map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return DepGroup{}, false
	}
	g := DepGroup{Ecosystem: "npm", Manifest: f.Path, Module: f.Module}
	for k, v := range doc.Dependencies {
		g.Deps = append(g.Deps, Dep{Name: k, Version: v, Scope: "runtime"})
	}
	for k, v := range doc.DevDependencies {
		g.Deps = append(g.Deps, Dep{Name: k, Version: v, Scope: "dev"})
	}
	return g, true
}

func parseRequirements(root string, f FileFact) (DepGroup, bool) {
	b, ok := readFile(root, f.Path)
	if !ok {
		return DepGroup{}, false
	}
	g := DepGroup{Ecosystem: "pypi", Manifest: f.Path, Module: f.Module}
	for _, ln := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "-") {
			continue
		}
		name, ver := t, ""
		if i := strings.Index(t, "=="); i >= 0 {
			name, ver = strings.TrimSpace(t[:i]), strings.TrimSpace(t[i+2:])
		}
		if i := strings.IndexAny(name, "[<>=~! "); i > 0 {
			name = name[:i]
		}
		if name != "" {
			g.Deps = append(g.Deps, Dep{Name: strings.ToLower(name), Version: ver, Scope: "runtime"})
		}
	}
	return g, len(g.Deps) > 0
}

var reTomlDep = regexp.MustCompile(`^([A-Za-z0-9_\-]+)\s*=\s*(?:"([^"]+)"|.*version\s*=\s*"([^"]+)")`)

func parsePyproject(root string, f FileFact) (DepGroup, bool) {
	b, ok := readFile(root, f.Path)
	if !ok {
		return DepGroup{}, false
	}
	g := DepGroup{Ecosystem: "pypi", Manifest: f.Path, Module: f.Module}
	section := ""
	inArray := false

	for _, ln := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}

		if !inArray && rePep621Array.MatchString(t) {
			inArray = true
			if rest := t[strings.Index(t, "[")+1:]; strings.TrimSpace(rest) != "" {
				addPyDep(&g, rest)
			}
			if strings.Contains(t, "]") {
				inArray = false
			}
			continue
		}
		if inArray {
			if strings.HasPrefix(t, "]") {
				inArray = false
				continue
			}
			addPyDep(&g, t)
			continue
		}
		if strings.HasPrefix(t, "[") {
			section = strings.ToLower(t)
			continue
		}

		if strings.Contains(section, "dependencies") {
			if m := reTomlDep.FindStringSubmatch(t); m != nil {
				ver := m[2]
				if ver == "" {
					ver = m[3]
				}
				g.Deps = append(g.Deps, Dep{Name: strings.ToLower(m[1]), Version: ver, Scope: "runtime"})
			}
		}
	}
	return g, len(g.Deps) > 0
}

var rePep621Array = regexp.MustCompile(`^(?:dependencies|requires)\s*=\s*\[`)

func addPyDep(g *DepGroup, raw string) {
	s := strings.TrimSpace(raw)
	if i := strings.Index(s, "#"); i >= 0 {
		s = strings.TrimSpace(s[:i])
	}
	s = strings.TrimSpace(strings.Trim(strings.TrimSuffix(s, ","), `",'`))
	if s == "" {
		return
	}
	name, ver := s, ""
	if i := strings.IndexAny(s, "<>=!~^"); i > 0 {
		name = strings.TrimSpace(s[:i])
		ver = strings.TrimSpace(s[i:])
	}

	if i := strings.Index(name, "["); i > 0 {
		name = name[:i]
	}
	if name == "" {
		return
	}
	g.Deps = append(g.Deps, Dep{Name: strings.ToLower(name), Version: ver, Scope: "runtime"})
}

func parseCargo(root string, f FileFact) (DepGroup, bool) {
	b, ok := readFile(root, f.Path)
	if !ok {
		return DepGroup{}, false
	}
	g := DepGroup{Ecosystem: "crates", Manifest: f.Path, Module: f.Module}
	section := ""
	for _, ln := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(ln)
		if strings.HasPrefix(t, "[") {
			section = strings.ToLower(t)
			continue
		}
		if strings.Contains(section, "dependencies") {
			if m := reTomlDep.FindStringSubmatch(t); m != nil {
				ver := m[2]
				if ver == "" {
					ver = m[3]
				}
				scope := "runtime"
				if strings.Contains(section, "dev-dependencies") {
					scope = "dev"
				}
				g.Deps = append(g.Deps, Dep{Name: m[1], Version: ver, Scope: scope})
			}
		}
	}
	return g, len(g.Deps) > 0
}

var rePomDep = regexp.MustCompile(`<artifactId>([^<]+)</artifactId>`)
var rePomVer = regexp.MustCompile(`<version>([^<]+)</version>`)

func parsePom(root string, f FileFact) (DepGroup, bool) {
	b, ok := readFile(root, f.Path)
	if !ok {
		return DepGroup{}, false
	}
	g := DepGroup{Ecosystem: "maven", Manifest: f.Path, Module: f.Module}
	body := string(b)

	if i := strings.Index(body, "<dependencies>"); i >= 0 {
		if j := strings.Index(body[i:], "</dependencies>"); j > 0 {
			body = body[i : i+j]
		}
	}
	for _, block := range strings.Split(body, "<dependency>")[1:] {
		am := rePomDep.FindStringSubmatch(block)
		if am == nil {
			continue
		}
		d := Dep{Name: am[1], Scope: "runtime"}
		if vm := rePomVer.FindStringSubmatch(block); vm != nil {
			d.Version = vm[1]
		}
		g.Deps = append(g.Deps, d)
	}
	return g, len(g.Deps) > 0
}
