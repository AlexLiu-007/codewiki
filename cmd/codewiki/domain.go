package main

import (
	"sort"
	"strings"
)

type Capability struct {
	Name      string   `json:"name"`
	Endpoints int      `json:"endpoints"`
	Methods   []string `json:"methods"`
	Tables    []string `json:"tables"`
	Modules   []string `json:"modules"`
	Files     []string `json:"files,omitempty"`
}

var pathNoise = map[string]bool{
	"api": true, "v1": true, "v2": true, "internal": true, "public": true,
	"rest": true, "rpc": true, "graphql": true, "health": true, "healthz": true,
	"metrics": true, "status": true, "version": true, "ping": true,
	"admin": true, "static": true, "assets": true,
}

func collectCapabilities(f *Facts) []Capability {
	idx := map[string]*Capability{}
	order := []string{}

	add := func(name string) *Capability {
		c, ok := idx[name]
		if !ok {
			c = &Capability{Name: name}
			idx[name] = c
			order = append(order, name)
		}
		return c
	}

	for _, r := range f.Routes {
		seg := primarySegment(r.Path)
		if seg == "" {
			continue
		}
		c := add(seg)
		c.Endpoints++
		if !containsStr(c.Methods, r.Method) {
			c.Methods = append(c.Methods, r.Method)
		}
		if r.Module != "" && !containsStr(c.Modules, r.Module) {
			c.Modules = append(c.Modules, r.Module)
		}
		if r.File != "" && !containsStr(c.Files, r.File) && len(c.Files) < 6 {
			c.Files = append(c.Files, r.File)
		}
	}

	for _, t := range f.Tables {
		base := strings.ToLower(t.Name)
		if i := strings.LastIndex(base, "."); i >= 0 {
			base = base[i+1:]
		}
		for name, c := range idx {
			if base == name || strings.HasPrefix(base, name+"_") ||
				strings.HasSuffix(base, "_"+name) || containsSeg(base, name) {
				if !containsStr(c.Tables, t.Name) {
					c.Tables = append(c.Tables, t.Name)
				}
			}
		}
	}

	for _, m := range f.Modules {
		base := pathBase(m.Name)
		if c, ok := idx[base]; ok && !containsStr(c.Modules, m.Name) {
			c.Modules = append(c.Modules, m.Name)
		}
	}

	out := make([]Capability, 0, len(idx))
	for _, name := range order {
		c := *idx[name]
		sort.Strings(c.Methods)
		sort.Strings(c.Tables)
		sort.Strings(c.Modules)
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Endpoints != out[j].Endpoints {
			return out[i].Endpoints > out[j].Endpoints
		}
		return len(out[i].Tables) > len(out[j].Tables)
	})
	if len(out) > 24 {
		out = out[:24]
	}
	return out
}

func primarySegment(p string) string {
	for _, seg := range strings.Split(strings.Trim(p, "/"), "/") {
		s := strings.ToLower(strings.TrimSpace(seg))
		if s == "" || strings.HasPrefix(s, "{") || strings.HasPrefix(s, ":") {
			continue
		}
		s = strings.Trim(s, "{}:")
		if pathNoise[s] {
			continue
		}

		if isNumeric(s) {
			continue
		}
		return s
	}
	return ""
}

func isNumeric(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func containsSeg(identifier, seg string) bool {
	for _, part := range strings.Split(identifier, "_") {
		if part == seg {
			return true
		}
	}
	return false
}

type DomainTerm struct {
	Term   string `json:"term"`
	Count  int    `json:"count"`
	Source string `json:"source"`
	Sample string `json:"sample,omitempty"`
}

func collectVocabulary(f *Facts) []DomainTerm {
	counts := map[string]*DomainTerm{}

	touch := func(term, source, sample string) {
		t := strings.TrimSpace(term)
		if len(t) < 3 || len(t) > 48 {
			return
		}
		low := strings.ToLower(t)
		if genericWords[low] {
			return
		}
		d, ok := counts[low]
		if !ok {
			d = &DomainTerm{Term: t, Source: source, Sample: sample}
			counts[low] = d
		}
		d.Count++
		if d.Sample == "" && sample != "" {
			d.Sample = sample
		}
	}

	for _, t := range f.Tables {
		name := t.Name
		if i := strings.LastIndex(name, "."); i >= 0 {
			name = name[i+1:]
		}
		touch(name, "table", "")
		for _, c := range t.Columns {
			low := strings.ToLower(c)

			if strings.HasSuffix(low, "_id") && len(low) > 4 {
				touch(strings.TrimSuffix(low, "_id"), "table", t.Name)
			}
		}
	}

	for _, r := range f.Routes {
		for _, seg := range strings.Split(strings.Trim(r.Path, "/"), "/") {
			s := strings.Trim(strings.ToLower(seg), "{}:")
			if s == "" || pathNoise[s] || isNumeric(s) {
				continue
			}
			touch(s, "route", r.Method+" "+r.Path)
		}
	}

	for _, s := range f.Symbols {
		if !s.Exported {
			continue
		}
		if base := stripTechSuffix(s.Name); base != "" {
			touch(base, "type", s.Name)
		}
	}

	var out []DomainTerm
	for _, d := range counts {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Term < out[j].Term
	})
	if len(out) > 80 {
		out = out[:80]
	}
	return out
}

var genericWords = map[string]bool{
	"get": true, "set": true, "list": true, "create": true, "update": true,
	"delete": true, "find": true, "load": true, "save": true, "run": true,
	"init": true, "main": true, "test": true, "string": true, "number": true,
	"object": true, "array": true, "value": true, "name": true, "type": true,
	"data": true, "item": true, "items": true, "result": true,
	"error": true, "errors": true, "config": true, "context": true, "handler": true,
	"handle": true, "service": true, "model": true, "schema": true, "common": true,
	"util": true, "utils": true, "helper": true, "base": true, "core": true,
}

var techSuffixes = []string{
	"Service", "Repository", "Repo", "Controller", "Handler", "Manager",
	"Factory", "Builder", "DTO", "Dto", "VO", "Vo", "Impl", "Adapter",
	"Middleware", "Interceptor", "Provider", "Client", "Api", "API",
}

func stripTechSuffix(name string) string {
	for _, suf := range techSuffixes {
		if strings.HasSuffix(name, suf) && len(name) > len(suf)+2 {
			return strings.TrimSuffix(name, suf)
		}
	}
	return ""
}
