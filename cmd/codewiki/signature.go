package main

import (
	"regexp"
	"strings"
)

func extractSignature(lines []string, start int, kind string) string {
	if start < 0 || start >= len(lines) {
		return ""
	}

	var parts []string
	for i := start; i < len(lines) && i < start+6; i++ {
		t := strings.TrimSpace(lines[i])
		parts = append(parts, t)
		if strings.ContainsAny(t, "{:") && i > start-1 {

			break
		}
	}
	sig := strings.Join(parts, " ")

	if idx := strings.Index(sig, "{"); idx >= 0 {
		sig = sig[:idx]
	}
	if strings.HasPrefix(kind, "def") && strings.HasSuffix(sig, ":") {
		sig = strings.TrimSuffix(sig, ":")
	}
	sig = strings.TrimSpace(sig)
	return collapseSpaces(sig)
}

func collapseSpaces(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func parseGoParams(sig string) (params []Param, returns []string) {

	searchFrom := 0
	if idx := strings.Index(sig, "func"); idx >= 0 {
		rest := sig[idx+4:]
		trimmed := strings.TrimLeft(rest, " \t")
		if strings.HasPrefix(trimmed, "(") {

			_, after := matchParen(trimmed, 0)
			searchFrom = len(sig) - len(after)
		}
	}

	open := strings.Index(sig[searchFrom:], "(")
	if open < 0 {
		return nil, nil
	}
	open += searchFrom
	body, rest := matchParen(sig, open)
	if body == "" && rest == "" {
		return nil, nil
	}
	params = splitGoNames(body)

	rest = strings.TrimSpace(rest)
	if rest == "" {
		return params, nil
	}
	if strings.HasPrefix(rest, "(") {
		rbody, _ := matchParen(rest, 0)
		for _, chunk := range splitTopLevel(rbody, ',') {
			c := strings.TrimSpace(chunk)
			if c == "" {
				continue
			}

			if f := strings.Fields(c); len(f) >= 2 {
				returns = append(returns, strings.Join(f[1:], " "))
			} else {
				returns = append(returns, c)
			}
		}
		return params, returns
	}

	if idx := strings.Index(rest, "{"); idx >= 0 {
		rest = rest[:idx]
	}
	rest = strings.TrimSpace(rest)
	if rest != "" {
		returns = append(returns, rest)
	}
	return params, returns
}

func matchParen(s string, open int) (body, rest string) {
	if open >= len(s) || s[open] != '(' {
		return "", s
	}
	depth := 0
	for i := open; i < len(s); i++ {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return s[open+1 : i], s[i+1:]
			}
		}
	}
	return s[open+1:], ""
}

func splitTopLevel(s string, sep byte) []string {
	var out []string
	depth := 0
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}', '>':
			depth--
		default:
			if s[i] == sep && depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

func splitGoNames(body string) []Param {
	chunks := splitTopLevel(body, ',')
	var out []Param
	var pending []string
	for _, ch := range chunks {
		f := strings.Fields(strings.TrimSpace(ch))
		switch len(f) {
		case 0:
			continue
		case 1:

			if pending == nil && looksLikeType(f[0]) {
				out = append(out, Param{Name: "", Type: f[0]})
			} else {
				pending = append(pending, f[0])
			}
		default:
			name := f[0]
			typ := strings.Join(f[1:], " ")
			for _, p := range pending {
				out = append(out, Param{Name: p, Type: typ})
			}
			pending = nil
			out = append(out, Param{Name: name, Type: typ})
		}
	}

	for _, p := range pending {
		out = append(out, Param{Name: "", Type: p})
	}
	return out
}

var reTypey = regexp.MustCompile(`^[\[\]\*]?[A-Za-z_][\w\.\[\]\*]*(\.\.\.)?$`)

func looksLikeType(s string) bool {

	if strings.ContainsAny(s, "*[].") {
		return true
	}
	if s == "" {
		return false
	}
	c := s[0]
	return c >= 'A' && c <= 'Z'
}

func parsePyParams(sig string) (params []Param, returns []string) {
	open := strings.Index(sig, "(")
	if open < 0 {
		return nil, nil
	}
	body, rest := matchParen(sig, open)
	for _, chunk := range splitTopLevel(body, ',') {
		c := strings.TrimSpace(chunk)
		if c == "" || c == "self" || c == "cls" {
			continue
		}
		name, typ := c, ""
		if i := strings.Index(c, ":"); i >= 0 {
			name = strings.TrimSpace(c[:i])
			typ = strings.TrimSpace(c[i+1:])
			if j := strings.Index(typ, "="); j >= 0 {
				typ = strings.TrimSpace(typ[:j])
			}
		} else if i := strings.Index(c, "="); i >= 0 {
			name = strings.TrimSpace(c[:i])
		}
		name = strings.TrimPrefix(name, "*")
		name = strings.TrimPrefix(name, "**")
		if name != "" {
			params = append(params, Param{Name: name, Type: typ})
		}
	}

	if i := strings.Index(rest, "->"); i >= 0 {
		rt := strings.TrimSpace(rest[i+2:])
		if j := strings.Index(rt, ":"); j >= 0 {
			rt = rt[:j]
		}
		if rt != "" {
			returns = append(returns, strings.TrimSpace(rt))
		}
	}
	return params, returns
}

func parseTSParams(sig string) (params []Param, returns []string) {
	open := strings.Index(sig, "(")
	if open < 0 {
		return nil, nil
	}
	body, rest := matchParen(sig, open)
	for _, chunk := range splitTopLevel(body, ',') {
		c := strings.TrimSpace(chunk)
		if c == "" {
			continue
		}
		name, typ := c, ""
		if i := strings.Index(c, ":"); i >= 0 {
			name = strings.TrimSpace(c[:i])
			typ = strings.TrimSpace(c[i+1:])
			if j := strings.Index(typ, "="); j >= 0 {
				typ = strings.TrimSpace(typ[:j])
			}
		} else if i := strings.Index(c, "="); i >= 0 {
			name = strings.TrimSpace(c[:i])
		}
		name = strings.TrimPrefix(name, "...")
		if name != "" {
			params = append(params, Param{Name: name, Type: typ})
		}
	}

	if i := strings.Index(rest, ":"); i >= 0 {
		rt := strings.TrimSpace(rest[i+1:])
		if j := strings.IndexAny(rt, "{;="); j >= 0 {
			rt = rt[:j]
		}
		rt = strings.TrimSpace(rt)
		if rt != "" && !strings.Contains(rt, "=>") {
			returns = append(returns, rt)
		}
	}
	return params, returns
}

var reGoField = regexp.MustCompile("^\\s*([A-Za-z_]\\w*)\\s+([\\w\\.\\*\\[\\]\\{\\}]+(?:\\s+`[^`]*`)?)")
var reGoIfaceMethod = regexp.MustCompile(`^\s*([A-Za-z_]\w*)\s*\(`)

func extractGoFields(lines []string, start, end int) []string {
	var out []string
	for i := start + 1; i < end && i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if t == "" || strings.HasPrefix(t, "//") || t == "}" {
			continue
		}
		if m := reGoField.FindStringSubmatch(lines[i]); m != nil {
			typ := m[2]

			if idx := strings.Index(typ, "`"); idx >= 0 {
				typ = strings.TrimSpace(typ[:idx])
			}
			out = append(out, m[1]+" "+typ)
		}
	}
	return out
}

func extractIfaceMethods(lines []string, start, end int) []string {
	var out []string
	for i := start + 1; i < end && i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		if t == "" || strings.HasPrefix(t, "//") || t == "}" {
			continue
		}
		if m := reGoIfaceMethod.FindStringSubmatch(lines[i]); m != nil {
			sig := strings.TrimSuffix(strings.TrimSpace(t), "")
			out = append(out, collapseSpaces(sig))
		}
	}
	return out
}

var rePyField = regexp.MustCompile(`^\s*(\w+)\s*=\s*(?:db\.|models\.)?Column\(`)

func extractPyFields(lines []string, start, end int) []string {
	var out []string
	for i := start + 1; i < end && i < len(lines); i++ {
		if m := rePyField.FindStringSubmatch(lines[i]); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

func extractCalls(lines []string, start, end int, known map[string]bool) []string {
	if start+1 >= end || end > len(lines) {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	body := strings.Join(lines[start+1:min(end, len(lines))], "\n")
	for _, m := range reCallSite.FindAllStringSubmatch(body, -1) {
		name := m[1]
		if !known[name] || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
		if len(out) >= 20 {
			break
		}
	}
	return out
}

var reCallSite = regexp.MustCompile(`\b([A-Za-z_]\w*)\s*\(`)
