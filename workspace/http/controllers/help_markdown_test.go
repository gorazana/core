package controllers

import (
	"strings"
	"testing"
)

func TestHelpMarkdownSafeSubset(t *testing.T) {
	v, e := renderHelpMarkdown("# Title\n\n<script>alert(1)</script>\n\n[bad](javascript:alert) [good](/help) ![image](https://example.test/a.png)\n\n## Second")
	if e != nil {
		t.Fatal(e)
	}
	if strings.Contains(v.HTML, "<script") || strings.Contains(v.HTML, `href="javascript`) || strings.Contains(v.HTML, "<img") {
		t.Fatal(v.HTML)
	}
	if !strings.Contains(v.HTML, `href="/help"`) || len(v.TOC) != 2 {
		t.Fatal(v)
	}
}
func TestHelpMarkdownBound(t *testing.T) {
	if _, e := renderHelpMarkdown(strings.Repeat("x", 65536)); e != nil {
		t.Fatal("exact byte bound rejected", e)
	}
	if _, e := renderHelpMarkdown(strings.Repeat("x", 65537)); e == nil {
		t.Fatal("unbounded")
	}
}

func TestHelpMarkdownKeepsTheExistingSubset(t *testing.T) {
	raw := " # Heading\r\n- <one>\r\n- [second](https://example.test/path)\r\n" +
		"\x60\x60\x60go\r\n<script>code</script>\r\n\x60\x60\x60\r\n" +
		"###### Last\r\n[credential](https://user@example.test) [fragment](#section-1) **plain**"
	v, err := renderHelpMarkdown(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"<h1 id=\"section-1\">Heading</h1>",
		"<ul><li>&lt;one&gt;</li><li><a href=\"https://example.test/path\" rel=\"noreferrer\">second</a></li></ul>",
		"<pre><code>&lt;script&gt;code&lt;/script&gt;\n</code></pre>",
		"<h6 id=\"section-2\">Last</h6>",
		"[credential](https://user@example.test) [fragment](#section-1) **plain**",
	} {
		if !strings.Contains(v.HTML, expected) {
			t.Fatalf("renderer changed %q: %s", expected, v.HTML)
		}
	}
	if len(v.TOC) != 2 || v.TOC[0].Text != "Heading" || v.TOC[1].Level != 6 {
		t.Fatalf("deterministic TOC changed: %+v", v.TOC)
	}
}
