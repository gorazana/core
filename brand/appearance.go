package brand

import (
	"fmt"
	"math"
	"strings"
)

type contrastPair struct {
	foreground, background string
	minimum                float64
}

// documentedPairs mirrors the opaque pairs enforced by styles/scripts/contrast.mjs.
func documentedPairs() []contrastPair {
	out := []contrastPair{}
	add := func(fg, bg string, minimum float64) { out = append(out, contrastPair{fg, bg, minimum}) }
	for _, surface := range []string{"canvas", "surface", "sidebar", "chrome", "rail-bg", "card", "home-bg", "glass-solid", "dock-bg"} {
		for _, fg := range []string{"ink", "muted", "faint", "accent", "secondary"} {
			add(fg, surface, 4.5)
		}
	}
	for _, surface := range []string{"canvas", "surface", "dock-bg"} {
		add("dock-line", surface, 3)
	}
	for _, name := range []string{"success", "warning", "danger", "info"} {
		add(name, name+"-soft", 4.5)
	}
	for _, pair := range []contrastPair{
		{"on-brand", "brand", 4.5}, {"on-secondary", "secondary", 4.5}, {"secondary", "secondary-soft", 4.5},
		{"chrome-ink", "chrome-bg", 4.5}, {"chrome-muted", "chrome-bg", 4.5}, {"chrome-accent", "chrome-bg", 3},
		{"stroke", "surface", 3}, {"accent", "surface", 3}, {"accent", "canvas", 3},
		{"chrome-ink", "chrome-bg-deep", 4.5}, {"chrome-muted", "chrome-bg-deep", 4.5}, {"chrome-accent", "chrome-bg-deep", 3},
		{"on-chrome-badge", "chrome-badge", 4.5}, {"chrome-badge", "chrome-bg", 3}, {"chrome-alert", "chrome-bg-deep", 3},
		{"accent", "soft", 4.5},
	} {
		add(pair.foreground, pair.background, pair.minimum)
	}
	for _, trend := range []string{"trend-good", "trend-bad", "trend-neutral"} {
		for _, surface := range []string{"card", "surface"} {
			add(trend, surface, 4.5)
		}
	}
	for _, tone := range []string{"blue", "amber", "green", "purple", "stone", "rose", "teal"} {
		add("tile-"+tone+"-ink", "tile-"+tone+"-bg", 4.5)
	}
	for _, fg := range []string{"ink", "muted", "accent"} {
		add(fg, "site-band", 4.5)
	}
	for _, fg := range []string{"ink", "muted"} {
		add(fg, "soft", 4.5)
	}
	for _, surface := range []string{"surface", "card"} {
		add("accent", surface, 3)
		add("stroke", surface, 3)
	}
	for _, surface := range []string{"chrome-bg", "chrome-bg-deep"} {
		for _, fg := range []string{"chrome-ink", "chrome-muted", "chrome-accent"} {
			add(fg, surface, 4.5)
		}
	}
	return out
}

// DocumentChecks covers every documented opaque contrast pair in both modes.
func DocumentChecks(document Document) []Check {
	load()
	out := []Check{}
	seen := map[string]bool{}
	for _, mode := range []string{"light", "dark"} {
		values := modeValues(document, mode)
		for _, pair := range documentedPairs() {
			key := fmt.Sprintf("%s:%s:%s:%g", mode, pair.foreground, pair.background, pair.minimum)
			if seen[key] {
				continue
			}
			seen[key] = true
			ratio := Contrast(values[pair.foreground], values[pair.background])
			out = append(out, Check{Mode: mode, Foreground: pair.foreground, Background: pair.background, Ratio: math.Round(ratio*1000) / 1000, Minimum: pair.minimum, Pass: ratio >= pair.minimum})
		}
	}
	return out
}

func modeValues(document Document, mode string) map[string]string {
	out := map[string]string{}
	for name, value := range modes[mode] {
		out[name] = value
	}
	for name, value := range palettes[document.Palette][mode] {
		out[name] = value
	}
	for key, value := range document.Tokens {
		if name, ok := strings.CutPrefix(key, "modes."+mode+"."); ok {
			out[name] = value
		}
	}
	return out
}

func groupValues(document Document, prefix string, defaults map[string]string) map[string]string {
	out := map[string]string{}
	for name, value := range defaults {
		out[name] = value
	}
	for key, value := range document.Tokens {
		if name, ok := strings.CutPrefix(key, prefix+"."); ok {
			out[name] = value
		}
	}
	return out
}

// TokenStylesheet emits validated declarations under the generated token
// selectors, preserving system theme, density, reduced motion and forced colours.
func TokenStylesheet(raw string) (string, error) {
	canonical, err := normalise(raw)
	if err != nil {
		return "", err
	}
	document, err := Parse(canonical)
	if err != nil {
		return "", err
	}
	base := groupValues(document, "scales", scales)
	for name, value := range groupValues(document, "density.compact", density["compact"]) {
		base[name] = value
	}
	for name, value := range modeValues(document, "light") {
		base[name] = value
	}
	css := "/* Realm appearance, validated against source-declared tokens. */\n" + block(":where(:root)", base)
	css += block(":where(:root, .dark, [data-ui-theme])", aliases)
	css += "@media (prefers-color-scheme: dark) {\n" + block(`:where([data-ui-theme="system"])`, modeValues(document, "dark")) + "}\n"
	css += block(`:where(.dark:not([data-ui-theme]), [data-ui-theme="dark"])`, modeValues(document, "dark"))
	css += block(`:where([data-ui-theme="light"])`, modeValues(document, "light"))
	for _, name := range []string{"compact", "standard", "comfortable"} {
		css += block(fmt.Sprintf(`:where([data-ui-density="%s"])`, name), groupValues(document, "density."+name, density[name]))
	}
	still := map[string]string{}
	for name := range scales {
		switch {
		case strings.HasPrefix(name, "duration-"):
			still[name] = "0ms"
		case strings.HasPrefix(name, "motion-scale-"):
			still[name] = "1"
		case strings.HasPrefix(name, "motion-"):
			still[name] = "0rem"
		}
	}
	css += "@media (prefers-reduced-motion: reduce) {\n" + block(":where(:root, [data-ui-theme])", still) + "}\n"
	css += block(`:where([data-motion="reduced"])`, still)
	css += "@media (forced-colors: active) {\n" + block(":where(:root, .dark, [data-ui-theme])", forcedColors) + "}\n"
	return css, nil
}
