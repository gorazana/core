package domain

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestWorkspaceSettingsNormalize(t *testing.T) {
	s := WorkspaceSettings{TileSize: "huge", Columns: 12, HomeApps: 2, DockApps: 99, Density: "tight", Order: []string{"a", "a", "", "b"}}.Normalize()
	d := DefaultWorkspaceSettings()
	if s.TileSize != d.TileSize || s.Columns != 0 || s.HomeApps != d.HomeApps || s.DockApps != d.DockApps || s.Density != d.Density || len(s.Order) != 2 {
		t.Fatalf("normalized = %#v", s)
	}
	kept := WorkspaceSettings{TileSize: TileLarge, Columns: 5, HomeApps: 24, DockApps: 0, Density: DensityCompact}.Normalize()
	if kept.TileSize != TileLarge || kept.Columns != 5 || kept.HomeApps != 24 || kept.DockApps != 0 || kept.Density != DensityCompact {
		t.Fatalf("valid settings changed: %#v", kept)
	}
}

func TestDisplaySettingsNormalize(t *testing.T) {
	d := DefaultWorkspaceSettings()
	if d.Density != DensityStandard || d.Theme != ThemeSystem || d.TextSize != 100 {
		t.Fatalf("defaults: %+v", d)
	}
	for _, density := range []string{DensityCompact, DensityStandard, DensityRelaxed} {
		s := WorkspaceSettings{Density: density, TextSize: 130, HighContrast: true, FocusOutline: true, UnderlineLinks: true}.Normalize()
		if s.Density != density || s.TextSize != 130 || !s.HighContrast || !s.FocusOutline || !s.UnderlineLinks {
			t.Fatalf("display: %+v", s)
		}
	}
	if s := (WorkspaceSettings{TextSize: 300}).Normalize(); s.TextSize != 100 {
		t.Fatalf("unbounded text: %+v", s)
	}
}

func TestDisplaySettingsTextSizes(t *testing.T) {
	for _, size := range []int{75, 80, 85, 90, 100, 110, 120, 130, 150} {
		if s := (WorkspaceSettings{TextSize: size}).Normalize(); s.TextSize != size {
			t.Fatalf("text size %d reset to %d", size, s.TextSize)
		}
	}
	for _, size := range []int{0, -10, 70, 95, 140, 160} {
		if s := (WorkspaceSettings{TextSize: size}).Normalize(); s.TextSize != 100 {
			t.Fatalf("text size %d kept as %d", size, s.TextSize)
		}
	}
}

// TestTextSizesMatchBrowserAndStyles keeps the server's allowed text sizes,
// the browser copy that applies them, and the stylesheet rules identical.
func TestTextSizesMatchBrowserAndStyles(t *testing.T) {
	read := func(path string) string {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	script := read("../../resources/js/lib/displayPreferences.ts")
	list := regexp.MustCompile(`TEXT_SIZES = \[([0-9, ]+)\] as const`).FindStringSubmatch(script)
	if list == nil {
		t.Fatal("TEXT_SIZES not found in displayPreferences.ts")
	}
	var browser []int
	for _, field := range strings.Split(list[1], ",") {
		n, err := strconv.Atoi(strings.TrimSpace(field))
		if err != nil {
			t.Fatalf("TEXT_SIZES entry %q: %v", field, err)
		}
		browser = append(browser, n)
	}
	if !slices.Equal(browser, textSizes) {
		t.Fatalf("browser text sizes %v, server %v", browser, textSizes)
	}
	var styled []int
	for _, match := range regexp.MustCompile(`:root\[data-ui-text-size="(\d+)"\] \{ font-size: (\d+)%; \}`).FindAllStringSubmatch(read("../../resources/brand/styles/base.css"), -1) {
		if match[1] != match[2] {
			t.Fatalf("text size rule %s sets %s%%", match[1], match[2])
		}
		n, _ := strconv.Atoi(match[1])
		styled = append(styled, n)
	}
	if !slices.Equal(styled, textSizes) {
		t.Fatalf("stylesheet text sizes %v, server %v", styled, textSizes)
	}
}
