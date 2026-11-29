package brand

import (
	"strings"
	"testing"
)

func TestPalettesPassContrastAndRenderStylesheets(t *testing.T) {
	names := Names()
	if len(names) < 4 || names[0] != Default() || !Valid("teal") || Valid("neon") {
		t.Fatalf("names = %v", names)
	}
	for _, name := range names {
		for _, check := range Checks(name) {
			if !check.Pass {
				t.Errorf("%s %s %s/%s = %.2f < %.1f", name, check.Mode, check.Foreground, check.Background, check.Ratio, check.Minimum)
			}
		}
	}
	css := Stylesheet("teal")
	if !strings.Contains(css, "--ui-brand: #0f766e;") || !strings.Contains(css, `[data-ui-theme="dark"]`) || strings.Contains(css, "<") {
		t.Fatalf("stylesheet = %s", css)
	}
	if Stylesheet("neon") != Stylesheet(Default()) {
		t.Fatal("an unknown palette produced styles")
	}
}

func TestContrastWarnsBelowAA(t *testing.T) {
	if r := Contrast("#ffffff", "#000000"); r < 20.9 || r > 21.1 {
		t.Fatalf("black on white = %v", r)
	}
	if r := Contrast("#ffffff", "#facc15"); r >= 4.5 {
		t.Fatalf("white on yellow passes: %v", r)
	}
	if Contrast("red", "#000000") != 0 {
		t.Fatal("an unreadable colour has a ratio")
	}
}
