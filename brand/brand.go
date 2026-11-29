// Package brand validates realm appearance documents against canonical design
// tokens and renders same-origin stylesheets with documented contrast checks.
package brand

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/gorazana/core/resources/brand/styles"
)

// Setting is the palette setting key; platform and tenant scopes.
const Setting = "core.branding.palette"

type palette map[string]map[string]string // mode → token → colour

var (
	once         sync.Once
	palettes     map[string]palette
	modes        map[string]map[string]string
	fallback     string
	scales       map[string]string
	density      map[string]map[string]string
	aliases      map[string]string
	forcedColors map[string]string
)

func load() {
	once.Do(func() {
		var tokens struct {
			Modes          map[string]map[string]string `json:"modes"`
			Palettes       map[string]palette           `json:"palettes"`
			DefaultPalette string                       `json:"defaultPalette"`
			Scales         map[string]string            `json:"scales"`
			Density        map[string]map[string]string `json:"density"`
			Aliases        map[string]string            `json:"aliases"`
			ForcedColors   map[string]string            `json:"forcedColors"`
		}
		if err := json.Unmarshal(styles.Tokens, &tokens); err != nil {
			panic(fmt.Errorf("brand tokens: %w", err))
		}
		palettes, modes, fallback = tokens.Palettes, tokens.Modes, tokens.DefaultPalette
		scales, density, aliases, forcedColors = tokens.Scales, tokens.Density, tokens.Aliases, tokens.ForcedColors
	})
}

// Names lists the palettes, the default first.
func Names() []string {
	load()
	names := make([]string, 0, len(palettes))
	for name := range palettes {
		if name != fallback {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return append([]string{fallback}, names...)
}

// Default is the palette the tokens declare as default.
func Default() string {
	load()
	return fallback
}

// Valid reports whether a palette exists.
func Valid(name string) bool {
	load()
	_, ok := palettes[name]
	return ok
}

func block(selector string, values map[string]string) string {
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(selector + " {\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "  --ui-%s: %s;\n", k, values[k])
	}
	b.WriteString("}\n")
	return b.String()
}

// Stylesheet applies a palette to the page with the same selectors (and
// zero specificity) as the generated tokens, so it follows the theme the
// reader chose. The default palette needs no stylesheet.
func Stylesheet(name string) string {
	load()
	p, ok := palettes[name]
	if !ok || name == fallback {
		return "/* default palette */\n"
	}
	css := "/* Brand palette " + name + "; generated from the design tokens. */\n"
	css += block(":where(:root)", p["light"])
	css += "@media (prefers-color-scheme: dark) {\n" + block(`:where([data-ui-theme="system"])`, p["dark"]) + "}\n"
	css += block(`:where(.dark:not([data-ui-theme]), [data-ui-theme="dark"])`, p["dark"])
	css += block(`:where([data-ui-theme="light"])`, p["light"])
	return css
}

// Check is one contrast pair of a palette in one mode.
type Check struct {
	Mode       string  `json:"mode"`
	Foreground string  `json:"foreground"`
	Background string  `json:"background"`
	Ratio      float64 `json:"ratio"`
	Minimum    float64 `json:"minimum"`
	Pass       bool    `json:"pass"`
}

var pairs = []struct {
	fg, bg string
	min    float64
}{
	{"on-brand", "brand", 4.5}, {"accent", "surface", 4.5}, {"accent", "canvas", 4.5},
	{"chrome-muted", "chrome-bg", 4.5}, {"chrome-ink", "chrome-bg", 4.5}, {"chrome-accent", "chrome-bg", 3},
	// The top bar sits on the deeper chrome; the count pill and bell dot on chrome.
	{"chrome-muted", "chrome-bg-deep", 4.5}, {"chrome-ink", "chrome-bg-deep", 4.5}, {"chrome-accent", "chrome-bg-deep", 3},
	{"chrome-badge", "chrome-bg", 3}, {"chrome-alert", "chrome-bg-deep", 3},
	// The primary tone tile (pins, launcher tiles, dock) draws accent on soft.
	{"accent", "soft", 4.5},
}

// Checks computes WCAG AA contrast for the pairs a palette changes, in
// light and dark modes.
func Checks(name string) []Check {
	load()
	p, ok := palettes[name]
	if !ok {
		return nil
	}
	out := []Check{}
	for _, mode := range []string{"light", "dark"} {
		values := map[string]string{}
		for k, v := range modes[mode] {
			values[k] = v
		}
		for k, v := range p[mode] {
			values[k] = v
		}
		for _, pair := range pairs {
			ratio := Contrast(values[pair.fg], values[pair.bg])
			out = append(out, Check{Mode: mode, Foreground: pair.fg, Background: pair.bg, Ratio: math.Round(ratio*100) / 100, Minimum: pair.min, Pass: ratio >= pair.min})
		}
	}
	return out
}

// Contrast is the WCAG 2 contrast ratio of two "#rrggbb" colours (0 when
// either cannot be read).
func Contrast(a, b string) float64 {
	la, okA := luminance(a)
	lb, okB := luminance(b)
	if !okA || !okB {
		return 0
	}
	return (math.Max(la, lb) + 0.05) / (math.Min(la, lb) + 0.05)
}

func luminance(hex string) (float64, bool) {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return 0, false
	}
	channel := func(s string) (float64, bool) {
		n, err := strconv.ParseUint(s, 16, 8)
		if err != nil {
			return 0, false
		}
		c := float64(n) / 255
		if c <= 0.04045 {
			return c / 12.92, true
		}
		return math.Pow((c+0.055)/1.055, 2.4), true
	}
	r, ok1 := channel(hex[0:2])
	g, ok2 := channel(hex[2:4])
	b, ok3 := channel(hex[4:6])
	return 0.2126*r + 0.7152*g + 0.0722*b, ok1 && ok2 && ok3
}
