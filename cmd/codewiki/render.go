package main

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	reFence      = regexp.MustCompile("^```(.*)$")
	reTableSep   = regexp.MustCompile(`^\s*\|?[\s:\-|]+\|[\s:\-|]*$`)
	reHeading    = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	reULItem     = regexp.MustCompile(`^\s*[-*+]\s+(.*)$`)
	reOLItem     = regexp.MustCompile(`^\s*(\d+)\.\s+(.*)$`)
	reTaskItem   = regexp.MustCompile(`^\s*[-*+]\s+\[( |x|X)\]\s+(.*)$`)
	reQuote      = regexp.MustCompile(`^>\s?(.*)$`)
	reSrcComment = regexp.MustCompile(`<!--\s*src:\s*(\S+?):(\d+)-(\d+)\s+sha:([0-9a-f]+)\s+anchor:"([^"]*)"\s*-->`)
)

func renderMarkdown(md string) string {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var b strings.Builder

	inFence := false
	fenceLang := ""
	var fenceBody strings.Builder
	inList := false
	listTag := ""
	tableBuf := [][]string{}
	tableAlign := []string{}
	inTable := false

	flushTable := func() {
		if len(tableBuf) == 0 {
			return
		}
		b.WriteString("<div class=\"table-wrap\"><table>")
		for ri, row := range tableBuf {
			if ri == 0 {
				b.WriteString("<thead><tr>")
				for ci, cell := range row {
					align := ""
					if ci < len(tableAlign) && tableAlign[ci] != "" {
						align = " style=\"text-align:" + tableAlign[ci] + "\""
					}
					b.WriteString("<th" + align + ">" + inline(cell) + "</th>")
				}
				b.WriteString("</tr></thead><tbody>")
				continue
			}
			b.WriteString("<tr>")
			for ci, cell := range row {
				align := ""
				if ci < len(tableAlign) && tableAlign[ci] != "" {
					align = " style=\"text-align:" + tableAlign[ci] + "\""
				}
				b.WriteString("<td" + align + ">" + inline(cell) + "</td>")
			}
			b.WriteString("</tr>")
		}
		b.WriteString("</tbody></table></div>\n")
		tableBuf = nil
		tableAlign = nil
		inTable = false
	}

	closeList := func() {
		if inList {
			b.WriteString("</" + listTag + ">\n")
			inList = false
		}
	}

	for _, raw := range lines {
		line := raw

		if inFence {
			if strings.HasPrefix(strings.TrimSpace(line), "```") {
				body := fenceBody.String()
				if fenceLang == "mermaid" {
					b.WriteString(`<div class="mermaid">` + htmlEscape(body) + `</div>` + "\n")
				} else {
					b.WriteString(`<pre class="code"><code>` + htmlEscape(body) + `</code></pre>` + "\n")
				}
				inFence = false
				fenceLang = ""
				fenceBody.Reset()
				continue
			}
			fenceBody.WriteString(line + "\n")
			continue
		}
		if m := reFence.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			flushTable()
			closeList()
			inFence = true
			fenceLang = strings.TrimSpace(m[1])
			continue
		}

		trimmed := strings.TrimSpace(line)

		if strings.Contains(trimmed, "|") && strings.HasPrefix(trimmed, "|") {
			if reTableSep.MatchString(trimmed) {

				for _, cell := range splitTableRow(trimmed) {
					c := strings.TrimSpace(cell)
					switch {
					case strings.HasPrefix(c, ":") && strings.HasSuffix(c, ":"):
						tableAlign = append(tableAlign, "center")
					case strings.HasSuffix(c, ":"):
						tableAlign = append(tableAlign, "right")
					case strings.HasPrefix(c, ":"):
						tableAlign = append(tableAlign, "left")
					default:
						tableAlign = append(tableAlign, "")
					}
				}
				inTable = true
				continue
			}
			flushTable0 := func() {}
			_ = flushTable0
			closeList()
			if !inTable {
				flushTable()
			}
			tableBuf = append(tableBuf, splitTableRow(trimmed))
			continue
		}
		if inTable {
			flushTable()
		}

		if trimmed == "" {
			closeList()
			continue
		}

		if m := reSrcComment.FindStringSubmatch(trimmed); m != nil {
			closeList()
			b.WriteString(fmt.Sprintf(
				`<div class="src-ref" title="代码出处">`+
					`<span class="src-path">%s:%s–%s</span>`+
					`<span class="src-anchor">%s</span></div>`+"\n",
				htmlEscape(m[1]), m[2], m[3], htmlEscape(m[5])))
			continue
		}

		if m := reHeading.FindStringSubmatch(trimmed); m != nil {
			flushTable()
			closeList()
			lvl := len(m[1])
			id := slugify(m[2])
			b.WriteString(fmt.Sprintf(`<h%d id="%s">%s</h%d>`+"\n", lvl, id, inline(m[2]), lvl))
			continue
		}

		if m := reQuote.FindStringSubmatch(trimmed); m != nil {
			closeList()
			b.WriteString(`<blockquote>` + inline(m[1]) + `</blockquote>` + "\n")
			continue
		}

		if m := reTaskItem.FindStringSubmatch(line); m != nil {
			if !inList || listTag != "ul" {
				closeList()
				b.WriteString(`<ul class="tasks">` + "\n")
				inList, listTag = true, "ul"
			}
			checked := m[1] != " "
			cls, mark := "", "☐"
			if checked {
				cls, mark = ` class="done"`, "☑"
			}
			b.WriteString(fmt.Sprintf(`<li%s><span class="cb">%s</span> %s</li>`+"\n", cls, mark, inline(m[2])))
			continue
		}

		if m := reULItem.FindStringSubmatch(line); m != nil {
			if !inList || listTag != "ul" {
				closeList()
				b.WriteString("<ul>\n")
				inList, listTag = true, "ul"
			}
			b.WriteString("<li>" + inline(m[1]) + "</li>\n")
			continue
		}

		if m := reOLItem.FindStringSubmatch(line); m != nil {
			if !inList || listTag != "ol" {
				closeList()
				b.WriteString("<ol>\n")
				inList, listTag = true, "ol"
			}
			b.WriteString("<li>" + inline(m[2]) + "</li>\n")
			continue
		}

		if trimmed == "---" || trimmed == "***" {
			closeList()
			b.WriteString("<hr>\n")
			continue
		}

		closeList()
		b.WriteString("<p>" + inline(trimmed) + "</p>\n")
	}
	flushTable()
	closeList()
	if inFence {
		b.WriteString(`<pre class="code"><code>` + htmlEscape(fenceBody.String()) + `</code></pre>` + "\n")
	}
	_ = flushTable
	return b.String()
}

func splitTableRow(s string) []string {
	s = strings.TrimPrefix(strings.TrimSpace(s), "|")
	s = strings.TrimSuffix(s, "|")
	parts := strings.Split(s, "|")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = strings.TrimSpace(p)
	}
	return out
}

var (
	reInlineCode = regexp.MustCompile("`([^`]+)`")
	reBold       = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reItalic     = regexp.MustCompile(`(?:^|[^*])\*([^*]+)\*`)
	reLink       = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	reAutoURL    = regexp.MustCompile(`(^|[\s(])(https?://[^\s<)]+)`)
	reTODO       = regexp.MustCompile(`\bTODO\b`)
)

func inline(s string) string {
	s = htmlEscape(s)

	var codes []string
	s = reInlineCode.ReplaceAllStringFunc(s, func(m string) string {
		codes = append(codes, m[1:len(m)-1])
		return fmt.Sprintf("\x00CODE%d\x00", len(codes)-1)
	})

	s = reLink.ReplaceAllString(s, `<a href="$2">$1</a>`)
	s = reAutoURL.ReplaceAllString(s, `$1<a href="$2">$2</a>`)
	s = reBold.ReplaceAllString(s, `<strong>$1</strong>`)
	s = reItalic.ReplaceAllString(s, ` <em>$1</em>`)
	s = reTODO.ReplaceAllString(s, `<span class="todo">TODO</span>`)

	for i, c := range codes {
		s = strings.ReplaceAll(s, fmt.Sprintf("\x00CODE%d\x00", i), "<code>"+htmlEscape(c)+"</code>")
	}
	return s
}

func slugify(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteRune('-')
		case r > 127:
			b.WriteRune(r)
		}
	}
	return b.String()
}

const siteCSS = `
:root {
  --bg: #ffffff; --fg: #1f2328; --muted: #656d76; --border: #d1d9e0;
  --accent: #0969da; --code-bg: #f6f8fa; --sidebar-bg: #f6f8fa;
  --todo-bg: #fff8c5; --todo-fg: #7d4e00; --ok: #1a7f37;
}
body.dark {
  --bg: #0d1117; --fg: #e6edf3; --muted: #8d96a0; --border: #30363d;
  --accent: #4493f8; --code-bg: #161b22; --sidebar-bg: #010409;
  --todo-bg: #3d2e00; --todo-fg: #d29922; --ok: #3fb950;
}
* { box-sizing: border-box; }
body {
  margin: 0; background: var(--bg); color: var(--fg);
  font: 15px/1.7 -apple-system, "Segoe UI", "PingFang SC", "Microsoft YaHei", sans-serif;
}
.topbar {
  position: sticky; top: 0; z-index: 20; display: flex; align-items: center; gap: 12px;
  padding: 10px 20px; background: var(--bg); border-bottom: 1px solid var(--border);
}
.brand { font-weight: 600; color: var(--fg); text-decoration: none; font-size: 16px; }
.search {
  flex: 1; max-width: 420px; padding: 6px 12px; border: 1px solid var(--border);
  border-radius: 6px; background: var(--code-bg); color: var(--fg); font-size: 14px;
}
.menu-btn, .theme-btn {
  background: none; border: 1px solid var(--border); border-radius: 6px;
  color: var(--fg); cursor: pointer; padding: 4px 10px; font-size: 15px;
}
.menu-btn { display: none; }
.layout { display: flex; min-height: calc(100vh - 53px); }
.sidebar {
  width: 260px; flex: 0 0 260px; padding: 16px 10px; overflow-y: auto;
  background: var(--sidebar-bg); border-right: 1px solid var(--border);
  position: sticky; top: 53px; height: calc(100vh - 53px);
}
.nav-item {
  display: flex; align-items: center; justify-content: space-between; gap: 8px;
  padding: 7px 12px; border-radius: 6px; color: var(--fg);
  text-decoration: none; font-size: 14px; margin-bottom: 2px;
}
.nav-group { margin-bottom: 4px; }
.nav-group > summary {
  cursor: pointer; padding: 7px 12px; border-radius: 6px;
  font-size: 14px; font-weight: 600; color: var(--fg);
  display: flex; align-items: center; gap: 8px; list-style: none;
}
.nav-group > summary::-webkit-details-marker { display: none; }
.nav-group > summary::before { content: "▸"; color: var(--muted); font-size: 11px; }
.nav-group[open] > summary::before { content: "▾"; }
.nav-group > summary:hover { background: var(--border); }
.nav-count { margin-left: auto; font-size: 11px; color: var(--muted); font-weight: 400; }
.nav-group-body { padding-left: 12px; border-left: 1px solid var(--border); margin-left: 14px; }
.nav-sub {
  display: block; padding: 5px 10px; border-radius: 5px;
  font-size: 12.5px; color: var(--muted); text-decoration: none;
  overflow: hidden; text-overflow: ellipsis; white-space: nowrap;
}
.nav-sub:hover { background: var(--border); color: var(--fg); }
.nav-sub.active { background: var(--accent); color: #fff; }
.nav-leaf { font-weight: 600; }
.nav-item:hover { background: var(--border); }
.nav-item.active { background: var(--accent); color: #fff; }
.badge {
  font-size: 11px; padding: 1px 6px; border-radius: 10px;
  background: var(--todo-bg); color: var(--todo-fg); white-space: nowrap;
}
.badge.done { background: transparent; color: var(--ok); border: 1px solid var(--ok); }
.content { flex: 1; padding: 28px 40px 120px; max-width: 980px; min-width: 0; }
.content h1 { font-size: 28px; margin-top: 0; padding-bottom: 10px; border-bottom: 1px solid var(--border); }
.content h2 { font-size: 21px; margin-top: 34px; padding-bottom: 6px; border-bottom: 1px solid var(--border); }
.content h3 { font-size: 17px; margin-top: 26px; }
.content h4 { font-size: 15px; margin-top: 20px; color: var(--muted); }
.content a { color: var(--accent); }
.content code {
  background: var(--code-bg); padding: 2px 5px; border-radius: 4px;
  font: 13px/1.5 ui-monospace, "Cascadia Code", Consolas, monospace;
}
.content pre.code {
  background: var(--code-bg); padding: 14px 16px; border-radius: 8px;
  overflow-x: auto; border: 1px solid var(--border);
}
.content pre.code code { background: none; padding: 0; font-size: 13px; }
.content blockquote {
  margin: 14px 0; padding: 8px 16px; border-left: 4px solid var(--border);
  color: var(--muted); background: var(--code-bg); border-radius: 0 6px 6px 0;
}
.table-wrap { overflow-x: auto; margin: 14px 0; }
.content table { border-collapse: collapse; width: 100%; font-size: 14px; }
.content th, .content td { border: 1px solid var(--border); padding: 7px 12px; text-align: left; }
.content th { background: var(--code-bg); font-weight: 600; }
.content ul, .content ol { padding-left: 24px; }
ul.tasks { list-style: none; padding-left: 4px; }
ul.tasks li { display: flex; gap: 8px; align-items: flex-start; }
ul.tasks li.done { color: var(--muted); }
.cb { color: var(--accent); }
.todo {
  background: var(--todo-bg); color: var(--todo-fg); padding: 1px 6px;
  border-radius: 4px; font-size: 12px; font-weight: 600;
}
.src-ref {
  display: flex; flex-wrap: wrap; gap: 8px; align-items: baseline;
  margin: 6px 0 14px; padding: 6px 10px; border-left: 3px solid var(--accent);
  background: var(--code-bg); border-radius: 0 4px 4px 0;
  font: 12px/1.5 ui-monospace, Consolas, monospace;
}
.src-path { color: var(--accent); }
.src-anchor { color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(260px, 1fr)); gap: 14px; margin-top: 20px; }
.card {
  display: block; padding: 16px; border: 1px solid var(--border);
  border-radius: 8px; text-decoration: none; color: var(--fg); background: var(--bg);
}
.card:hover { border-color: var(--accent); }
.card h3 { margin: 0 0 8px; font-size: 15px; }
.card p { margin: 0; font-size: 12px; color: var(--muted); display: flex; gap: 8px; align-items: center; }
.meta { color: var(--muted); font-size: 14px; }
.mermaid { margin: 16px 0; text-align: center; overflow-x: auto; }
.search-results {
  position: fixed; top: 60px; left: 50%; transform: translateX(-50%);
  width: min(680px, 92vw); max-height: 70vh; overflow-y: auto; z-index: 30;
  background: var(--bg); border: 1px solid var(--border); border-radius: 10px;
  box-shadow: 0 12px 32px rgba(0,0,0,.22); padding: 8px;
}
.search-results.hidden { display: none; }
.sr-item { display: block; padding: 10px 12px; border-radius: 6px; text-decoration: none; color: var(--fg); }
.sr-item:hover { background: var(--code-bg); }
.sr-title { font-weight: 600; font-size: 13px; color: var(--accent); }
.sr-snippet { font-size: 12px; color: var(--muted); margin-top: 3px; }
@media (max-width: 860px) {
  .menu-btn { display: block; }
  .sidebar {
    position: fixed; left: 0; top: 53px; z-index: 15;
    transform: translateX(-100%); transition: transform .18s;
  }
  body.nav-open .sidebar { transform: translateX(0); }
  .content { padding: 20px 18px 100px; }
}
`

const siteJS = `
(function () {
  var saved = localStorage.getItem('cw-theme');
  if (saved === 'dark' || (!saved && matchMedia('(prefers-color-scheme: dark)').matches)) {
    document.body.classList.add('dark');
  }
})();

function toggleTheme() {
  document.body.classList.toggle('dark');
  localStorage.setItem('cw-theme', document.body.classList.contains('dark') ? 'dark' : 'light');
}

(function () {
  var input = document.getElementById('q');
  var box = document.getElementById('search-results');
  if (!input || !box) return;
  var timer = null;

  function clear() { box.classList.add('hidden'); box.innerHTML = ''; }

  input.addEventListener('input', function () {
    var q = input.value.trim();
    clearTimeout(timer);
    if (!q) { clear(); return; }
    timer = setTimeout(function () {
      fetch('/api/search?q=' + encodeURIComponent(q))
        .then(function (r) { return r.json(); })
        .then(function (data) {
          if (!data.results || !data.results.length) { clear(); return; }
          box.innerHTML = data.results.map(function (h) {
            return '<a class="sr-item" href="/doc/' + h.slug + '">' +
                   '<div class="sr-title">' + escapeHtml(h.title) + ' : ' + h.line + '</div>' +
                   '<div class="sr-snippet">' + escapeHtml(h.snippet) + '</div></a>';
          }).join('');
          box.classList.remove('hidden');
        })
        .catch(clear);
    }, 180);
  });

  document.addEventListener('click', function (e) {
    if (!box.contains(e.target) && e.target !== input) clear();
  });
  document.addEventListener('keydown', function (e) {
    if (e.key === 'Escape') clear();
  });

  function escapeHtml(s) {
    return String(s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }
})();

(function () {
  var diagrams = document.querySelectorAll('.mermaid');
  if (!diagrams.length) return;
  var s = document.createElement('script');
  s.src = 'https://cdn.jsdelivr.net/npm/mermaid@10/dist/mermaid.min.js';
  s.onload = function () {
    try {
      mermaid.initialize({
        startOnLoad: false,
        theme: document.body.classList.contains('dark') ? 'dark' : 'default',
        securityLevel: 'loose'
      });
      mermaid.run({ nodes: diagrams });
    } catch (e) { fallback(); }
  };
  s.onerror = fallback;
  document.head.appendChild(s);

  function fallback() {
    diagrams.forEach(function (d) {
      var pre = document.createElement('pre');
      pre.className = 'code';
      pre.textContent = d.textContent;
      d.replaceWith(pre);
    });
  }
})();
`
