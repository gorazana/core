package domain

import "testing"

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
