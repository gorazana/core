package controllers

import (
	"errors"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"

	corehttp "github.com/gorazana/core/http"
)

// helpDocument holds the existing bounded, escaped Markdown output only.
type helpDocument struct {
	HTML string
	TOC  []corehttp.HelpHeadingView
}

var helpMarkdownLink = regexp.MustCompile(`\[([^\]\n]{1,200})\]\(([^\s)]{1,1000})\)`)

func helpMarkdownURL(v string) bool {
	if strings.ContainsAny(v, "\\\r\n\t\x00") {
		return false
	}
	if strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//") {
		return true
	}
	u, e := url.Parse(v)
	return e == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil
}
func helpMarkdownInline(s string) string {
	var b strings.Builder
	at := 0
	for _, m := range helpMarkdownLink.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(html.EscapeString(s[at:m[0]]))
		target := s[m[4]:m[5]]
		label := s[m[2]:m[3]]
		if (m[0] > 0 && s[m[0]-1] == '!') || !helpMarkdownURL(target) {
			b.WriteString(html.EscapeString(s[m[0]:m[1]]))
		} else {
			b.WriteString(`<a href="` + html.EscapeString(target) + `" rel="noreferrer">` + html.EscapeString(label) + `</a>`)
		}
		at = m[1]
	}
	b.WriteString(html.EscapeString(s[at:]))
	return b.String()
}
func renderHelpMarkdown(raw string) (helpDocument, error) {
	out := helpDocument{TOC: []corehttp.HelpHeadingView{}}
	if len(raw) > 65536 {
		return out, errors.New("help article exceeds 64 KiB")
	}
	var b strings.Builder
	list, code := false, false
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "```") {
			if list {
				b.WriteString("</ul>")
				list = false
			}
			if code {
				b.WriteString("</code></pre>")
			} else {
				b.WriteString("<pre><code>")
			}
			code = !code
			continue
		}
		if code {
			b.WriteString(html.EscapeString(line) + "\n")
			continue
		}
		if strings.HasPrefix(line, "- ") {
			if !list {
				b.WriteString("<ul>")
				list = true
			}
			b.WriteString("<li>" + helpMarkdownInline(line[2:]) + "</li>")
			continue
		}
		if list {
			b.WriteString("</ul>")
			list = false
		}
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		level := 0
		for level < len(trim) && level < 6 && trim[level] == '#' {
			level++
		}
		if level > 0 && len(trim) > level && trim[level] == ' ' {
			title := strings.TrimSpace(trim[level:])
			id := fmt.Sprintf("section-%d", len(out.TOC)+1)
			out.TOC = append(out.TOC, corehttp.HelpHeadingView{ID: id, Text: title, Level: level})
			fmt.Fprintf(&b, `<h%d id="%s">%s</h%d>`, level, id, helpMarkdownInline(title), level)
		} else {
			b.WriteString("<p>" + helpMarkdownInline(trim) + "</p>")
		}
	}
	if list {
		b.WriteString("</ul>")
	}
	if code {
		b.WriteString("</code></pre>")
	}
	out.HTML = b.String()
	return out, nil
}
