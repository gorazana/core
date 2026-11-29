package usecases

import (
	"fmt"
	"testing"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/workspace/domain"
)

// Friction 16 (walkthrough 2026-11-21): Reference data and Data were under
// "More apps" on the owner's first home page.
func TestSetupAppsStayOnAnUnarrangedHome(t *testing.T) {
	var apps []contracts.WorkspaceApp
	for i := 0; i < 30; i++ {
		apps = append(apps, contracts.WorkspaceApp{Key: fmt.Sprintf("app%02d", i), Setup: i == 28 || i == 29})
	}
	settings := domain.DefaultWorkspaceSettings()
	settings.HomeApps = HomeTileLimit
	keys := func(list []contracts.WorkspaceApp) string {
		out := ""
		for _, app := range list {
			out += app.Key[3:] + " "
		}
		return out
	}
	tiles, more := ArrangedTiles(apps, settings)
	if got := keys(tiles); !more || len(tiles) != HomeTileLimit || got != "00 01 02 03 04 05 06 07 08 09 10 11 12 13 14 28 29 " {
		t.Fatalf("default home = %q", got)
	}
	// Nobody loses an app, and nothing is listed twice.
	all := keepSetupApps(Launcher(apps, nil), HomeTileLimit)
	seen := map[string]bool{}
	for _, app := range all {
		seen[app.Key] = true
	}
	if len(all) != 30 || len(seen) != 30 || keys(all[HomeTileLimit:HomeTileLimit+3]) != "15 16 17 " {
		t.Fatalf("rest = %q", keys(all))
	}
	// A saved arrangement is the person's own.
	settings.Order = []string{"app20"}
	tiles, _ = ArrangedTiles(apps, settings)
	if got := keys(tiles); got != "20 00 01 02 03 04 05 06 07 08 09 10 11 12 13 14 15 " {
		t.Fatalf("arranged home = %q", got)
	}
	// Setup apps already in view stay where they are.
	apps[1].Setup = true
	settings.Order = nil
	tiles, _ = ArrangedTiles(apps, settings)
	if got := keys(tiles); got != "00 01 02 03 04 05 06 07 08 09 10 11 12 13 14 28 29 " {
		t.Fatalf("mixed home = %q", got)
	}
}

func TestHomeLauncherHidesAppsAndIncludesSelectedPrimaryApps(t *testing.T) {
	apps := []contracts.WorkspaceApp{
		{Key: "work"},
		{Key: "reports"},
		{Key: "access", Section: "primary"},
	}
	settings := domain.DefaultWorkspaceSettings()
	settings.HiddenApps = []string{"reports"}
	settings.ShownApps = []string{"access"}
	all := HomeLauncher(apps, settings)
	if len(all) != 2 || all[0].Key != "work" || all[1].Key != "access" {
		t.Fatalf("Home launcher = %+v", all)
	}
	tiles, more := ArrangedTiles(apps, settings)
	if len(tiles) != 2 || more {
		t.Fatalf("Home tiles = %+v, more = %t", tiles, more)
	}
	if apps[2].Section != "primary" {
		t.Fatal("Home selection changed the registered navigation")
	}
	settings.HiddenApps = nil
	settings.ShownApps = nil
	if defaultApps := HomeLauncher(apps, settings); len(defaultApps) != 2 || defaultApps[1].Key != "reports" {
		t.Fatalf("default Home = %+v", defaultApps)
	}
}
