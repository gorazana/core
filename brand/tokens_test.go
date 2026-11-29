package brand

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/resources/brand/styles"
)

func encode(document Document) string { data, _ := json.Marshal(document); return string(data) }

func TestDocumentValuePreservesTenantLegacyAppearance(t *testing.T) {
	tokens := contracts.SettingValue{Value: `{"palette":"teal","tokens":{}}`, Source: contracts.SettingPlatform}
	palette := contracts.SettingValue{Value: "rose", Source: contracts.SettingTenant}
	if DocumentValue(tokens, palette) != "" {
		t.Fatal("inherited appearance superseded tenant palette")
	}
	tokens.Source = contracts.SettingTenant
	if DocumentValue(tokens, palette) != tokens.Value {
		t.Fatal("tenant document did not take precedence")
	}
	tokens.Source = contracts.SettingPlatform
	palette.Source = contracts.SettingPlatform
	if DocumentValue(tokens, palette) != tokens.Value {
		t.Fatal("platform document did not take precedence")
	}
}

func TestCatalogCoversSourceModesScalesAndDensities(t *testing.T) {
	var source struct {
		Modes, Density map[string]map[string]string
		Scales         map[string]string
	}
	if err := json.Unmarshal(styles.Tokens, &source); err != nil {
		t.Fatal(err)
	}
	want := len(source.Scales)
	for _, values := range source.Modes {
		want += len(values)
	}
	for _, values := range source.Density {
		want += len(values)
	}
	catalog := Catalog()
	if len(catalog) != want {
		t.Fatalf("catalog %d, source %d", len(catalog), want)
	}
	for _, token := range catalog {
		if !validValue(token, token.Default) {
			t.Fatalf("invalid default %s", token.Key)
		}
	}
	for _, palette := range Names() {
		all := Document{Palette: palette, Tokens: Defaults(palette)}
		raw := encode(all)
		if len(raw) < 2000 {
			t.Fatal("fixture does not exercise structured-setting size")
		}
		canonical, err := Normalise(raw)
		if err != nil {
			t.Fatalf("%s: %v", palette, err)
		}
		parsed, err := Parse(canonical)
		if err != nil || len(parsed.Tokens) != 0 {
			t.Fatalf("default normalisation: %s, %v", canonical, err)
		}
	}
}

func TestAppearanceChangesEveryTokenAspect(t *testing.T) {
	document := Document{Palette: Default(), Tokens: map[string]string{
		"modes.light.ink": "#111111", "modes.dark.ink": "#ffffff", "modes.light.chrome-hover": "rgb(255 255 255 / .12)",
		"scales.font-body": "Georgia, serif", "scales.text-body": "1rem", "scales.space-4": "1.25rem", "scales.radius-panel": ".75rem",
		"scales.duration-control": "180ms", "scales.ease-standard": "cubic-bezier(.2,0,.3,1)", "scales.layout-sidebar-width": "16rem",
		"density.compact.control-height": "2.5rem", "density.comfortable.field-height": "3rem",
	}}
	canonical, err := Normalise(encode(document))
	if err != nil {
		t.Fatal(err)
	}
	css, err := TokenStylesheet(canonical)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"--ui-font-body: Georgia, serif;", "--ui-space-4: 1.25rem;", "--ui-radius-panel: .75rem;", "--ui-layout-sidebar-width: 16rem;", `[data-ui-density="comfortable"]`, "--ui-field-height: 3rem;", `[data-ui-theme="dark"]`, "prefers-reduced-motion", "forced-colors", `[data-motion="reduced"]`} {
		if !strings.Contains(css, value) {
			t.Errorf("missing %s", value)
		}
	}
	if strings.Contains(css, "url(") || strings.Contains(css, "<") {
		t.Fatal("unsafe stylesheet")
	}
	if Fingerprint(canonical) == Fingerprint("") {
		t.Fatal("appearance fingerprint did not change")
	}
}

func TestResponsiveTokenArithmeticPreservesSourceExpressions(t *testing.T) {
	document := Document{Palette: Default(), Tokens: map[string]string{}}
	for _, token := range Catalog() {
		if strings.HasPrefix(token.Default, "clamp(") {
			// Exercise the grammar instead of the exact-default shortcut.
			document.Tokens[token.Key] = strings.Replace(token.Default, "clamp(", "clamp( ", 1)
		}
	}
	document.Tokens["scales.site-hero-heading"] = "clamp(2.25rem, 1.25rem + 3.5vw, 4rem)"
	document.Tokens["scales.site-section-gap"] = "clamp(3rem,\t2rem\t+\t4vw, 6.5rem)"
	document.Tokens["scales.site-body"] = "clamp(12px, 24px - .25vw, 32px)"
	document.Tokens["scales.site-card-min"] = "clamp(1rem, 4096px + 256vw, 256rem)"

	canonical, err := Normalise(encode(document))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(canonical)
	if err != nil {
		t.Fatal(err)
	}
	css, err := TokenStylesheet(canonical)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range document.Tokens {
		if parsed.Tokens[key] != value {
			t.Errorf("%s = %q, want %q", key, parsed.Tokens[key], value)
		}
		name := strings.TrimPrefix(key, "scales.")
		if !strings.Contains(css, "--ui-"+name+": "+value+";") {
			t.Errorf("stylesheet omitted responsive token %s", key)
		}
	}
}

func TestResponsiveTokenArithmeticRejectsUnboundedOrUnsafeExpressions(t *testing.T) {
	for _, value := range []string{
		"1rem + 2vw",
		"calc(1rem + 2vw)",
		"clamp(1rem, calc(1rem + 2vw), 4rem)",
		"clamp(1rem, min(1rem, 2vw), 4rem)",
		"clamp(1rem, clamp(1rem, 2vw, 3rem), 4rem)",
		"clamp(1rem, var(--ui-space-4) + 2vw, 4rem)",
		"clamp(1rem, env(safe-area-inset-top) + 2vw, 4rem)",
		"clamp(1rem, url(https://example.test) + 2vw, 4rem)",
		"clamp(1rem, 1rem + 2vw; color:red, 4rem)",
		"clamp(1rem, 1rem + 2vw) } body { color:red } /*, 4rem)",
		"clamp(1rem, 1rem + 2vw + 3px, 4rem)",
		"clamp(1rem, 1rem * 2, 4rem)",
		"clamp(1rem, 1rem / 2, 4rem)",
		"clamp(1rem, 1rem+2vw, 4rem)",
		"clamp(1rem, 1rem +2vw, 4rem)",
		"clamp(1rem, 1rem\u00a0+\u00a02vw, 4rem)",
		"clamp(1rem, 1rem +, 4rem)",
		"clamp(1rem, 0 + 2vw, 4rem)",
		"clamp(1rem, 1rem + 0, 4rem)",
		"clamp(1rem, -1rem + 2vw, 4rem)",
		"clamp(1rem, 1rem + 257vw, 4rem)",
		"clamp(1rem, 4097px - 2vw, 4rem)",
		"clamp(1rem, 1rem + NaNvw, 4rem)",
		"clamp(1rem, 1rem + 1e309vw, 4rem)",
		"clamp(1rem + 2vw, 2rem, 4rem)",
		"clamp(1rem, 2rem, 4rem + 2vw)",
	} {
		t.Run(value, func(t *testing.T) {
			_, err := Normalise(encode(Document{Palette: Default(), Tokens: map[string]string{"scales.site-hero-heading": value}}))
			if err == nil {
				t.Fatal("accepted unsupported responsive expression")
			}
		})
	}
}

func TestWorkspaceGeometryTokensNormaliseNonDefaultValues(t *testing.T) {
	catalog := map[string]Token{}
	for _, token := range Catalog() {
		catalog[token.Key] = token
	}
	for name, value := range map[string]string{
		"focus-offset-tight":           "3px",
		"motion-dock-lift":             "3px",
		"icon-data-mark-sm":            "1.25rem",
		"icon-dock-control":            "1.5rem",
		"icon-dock-app":                "1.6rem",
		"icon-dock-grip-width":         "1.5rem",
		"icon-dock-grip-height":        "1.125rem",
		"layout-dock-grip-phone":       "5rem",
		"layout-dock-control":          "3rem",
		"layout-dock-search":           "clamp(14rem, 28vw, 24rem)",
		"layout-dock-search-min":       "14rem",
		"layout-dock-divider-height":   "2rem",
		"layout-data-mark":             "3.5rem",
		"layout-data-mark-sm":          "2.5rem",
		"layout-language-card-min":     "20rem",
		"layout-branding-intro-min":    "18rem",
		"layout-branding-intro-max":    "26rem",
		"layout-palette-card-min":      "15rem",
		"tracking-eyebrow":             "0.1em",
		"data-mark-shadow-x":           "1px",
		"data-mark-shadow-y":           "12px",
		"data-mark-shadow-blur":        "24px",
		"data-mark-shadow-contraction": "16px",
	} {
		t.Run(name, func(t *testing.T) {
			key := "scales." + name
			token, ok := catalog[key]
			if !ok || token.Kind != "length" {
				t.Fatalf("expected editable length declaration for %s, got %+v", key, token)
			}
			if value == token.Default {
				t.Fatal("fixture must exercise the grammar beyond the default shortcut")
			}
			canonical, err := Normalise(encode(Document{Palette: Default(), Tokens: map[string]string{key: value}}))
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := Parse(canonical)
			if err != nil {
				t.Fatal(err)
			}
			if parsed.Tokens[key] != value || len(parsed.Tokens) != 1 {
				t.Fatalf("normalised tokens = %v, want only %s = %q", parsed.Tokens, key, value)
			}
			css, err := TokenStylesheet(canonical)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(css, "--ui-"+name+": "+value+";") {
				t.Fatalf("stylesheet omitted edited geometry %s = %q", key, value)
			}
		})
	}
}

func TestDataMarkShadowLengthsRejectCompoundShadowsAndInvalidValues(t *testing.T) {
	for _, name := range []string{"x", "y", "blur", "contraction"} {
		key := "scales.data-mark-shadow-" + name
		for _, value := range []string{
			"0 2px 3px #ffffff",
			"0 2px 3px rgb(0 0 0 / .2)",
			"inset 0 2px 3px",
			"none",
			"-1px",
			"4097px",
			"257rem",
			"1px; color:red",
		} {
			t.Run(name+"/"+value, func(t *testing.T) {
				_, err := Normalise(encode(Document{Palette: Default(), Tokens: map[string]string{key: value}}))
				var valueError *ValueError
				if !errors.As(err, &valueError) || valueError.Key != key {
					t.Fatalf("expected value rejection for %s = %q, got %v", key, value, err)
				}
			})
		}
	}
}

func TestAppearanceRejectsUnknownKeysInjectionAndInvalidTypes(t *testing.T) {
	for key, value := range map[string]string{
		"modes.light.missing": "#ffffff", "aliases.primary": "red", "forcedColors.ink": "red",
		"scales.font-body": "url(https://example.test/font)", "scales.space-4": "1rem; color:red", "scales.radius-panel": "-1rem",
		"scales.layout-sidebar-width": "var(--ui-unknown)", "scales.duration-control": "-1ms", "scales.ease-standard": "cubic-bezier(NaN,0,0,1)",
		"scales.site-card-ratio": "NaN / 1", "modes.light.chrome-hover": "rgb(999 0 0 / 1)", "modes.light.shadow-card": "0 0 url(//example.test)",
		"scales.shadow-panel": "0 0 2px rgb(0 0 0 / .1)}body{color:red}", "scales.z-menu": "1.5",
	} {
		if _, err := Normalise(encode(Document{Palette: Default(), Tokens: map[string]string{key: value}})); err == nil {
			t.Errorf("accepted %s = %s", key, value)
		}
	}
	for _, raw := range []string{`null`, `{"palette":"missing"}`, `{"unknown":1}`, `{"tokens":{"scales.space-4":4}}`, `{} {}`, strings.Repeat(" ", MaxDocument+1) + "{}"} {
		if _, err := Normalise(raw); err == nil {
			t.Errorf("accepted malformed document %.80s", raw)
		}
	}
}

func TestAppearanceEnforcesEveryDocumentedContrastPair(t *testing.T) {
	raw, err := os.ReadFile("../resources/brand/styles/scripts/contrast.mjs")
	if err != nil {
		t.Fatal(err)
	}
	actual := map[string]bool{}
	for _, check := range DocumentChecks(Document{Palette: Default(), Tokens: map[string]string{}}) {
		actual[fmt.Sprintf("%s:%s:%s:%g", check.Mode, check.Foreground, check.Background, check.Minimum)] = true
	}
	literals := regexp.MustCompile(`\['([^']+)','([^']+)',([0-9.]+),`).FindAllStringSubmatch(string(raw), -1)
	if len(literals) < 10 {
		t.Fatal("contrast source literal pairs were not found")
	}
	for _, pair := range literals {
		minimum, _ := strconv.ParseFloat(pair[3], 64)
		for _, mode := range []string{"light", "dark"} {
			if !actual[fmt.Sprintf("%s:%s:%s:%g", mode, pair[1], pair[2], minimum)] {
				t.Errorf("missing documented pair %s %v", mode, pair)
			}
		}
	}
	for _, mode := range []string{"light", "dark"} {
		for _, name := range []string{"ink", "faint", "trend-good", "tile-teal-ink"} {
			background := "canvas"
			if name == "trend-good" {
				background = "card"
			}
			if name == "tile-teal-ink" {
				background = "tile-teal-bg"
			}
			if _, err := Normalise(encode(Document{Palette: Default(), Tokens: map[string]string{"modes." + mode + "." + name: modes[mode][background]}})); err == nil {
				t.Errorf("accepted failing %s %s", mode, name)
			}
		}
	}
}

func TestAppearanceRejectsUnreadableDockOverrides(t *testing.T) {
	for _, mode := range []string{"light", "dark"} {
		for _, name := range []string{"dock-bg", "dock-line"} {
			t.Run(mode+"/"+name, func(t *testing.T) {
				load()
				value := modes[mode]["ink"]
				if name == "dock-line" {
					value = modes[mode]["dock-bg"]
				}
				_, err := Normalise(encode(Document{Palette: Default(), Tokens: map[string]string{"modes." + mode + "." + name: value}}))
				if err == nil {
					t.Fatal("accepted an unreadable dock override")
				}
			})
		}
	}
}

func TestPreviewDraftsAreOwnerBoundExpiringAndBounded(t *testing.T) {
	now := time.Unix(100, 0)
	cache := Previews{Now: func() time.Time { return now }}
	first, err := cache.Put("tenant:1:user:1", encode(Document{Palette: Default(), Tokens: map[string]string{}}))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.Get("tenant:2:user:1", first); ok {
		t.Fatal("foreign realm read preview")
	}
	if _, ok := cache.Get("tenant:1:user:2", first); ok {
		t.Fatal("foreign account read preview")
	}
	for range 4 {
		now = now.Add(time.Second)
		if _, err := cache.Put("tenant:1:user:1", "{}"); err != nil {
			t.Fatal(err)
		}
	}
	if _, ok := cache.Get("tenant:1:user:1", first); ok || len(cache.entries) > 4 {
		t.Fatal("owner draft bound")
	}
	for i := range previewCapacity + 5 {
		now = now.Add(time.Second)
		if _, err := cache.Put(fmt.Sprint(i), "{}"); err != nil {
			t.Fatal(err)
		}
	}
	if len(cache.entries) > previewCapacity {
		t.Fatal("global draft bound")
	}
	latest, err := cache.Put("owner", "{}")
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(previewLifetime)
	if _, ok := cache.Get("owner", latest); ok {
		t.Fatal("expired preview read")
	}
}
