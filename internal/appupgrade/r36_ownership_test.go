package appupgrade

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/packageownership"
)

func TestR36CataloguePublicationRetainsOriginGroupFromAndOwnership(t *testing.T) {
	f, s, _ := r36Fixture(t)
	lock, err := catalogue.DecodeLock(strings.NewReader(get(t, f.root, "modules.lock.json")))
	if err != nil {
		t.Fatal(err)
	}
	item := lock.Modules["access"]
	item.Origin = "catalogue"
	item.From = "catalogue/identity/access"
	lock.Modules["access"] = item
	if err := saveLock(f.root, &lock); err != nil {
		t.Fatal(err)
	}
	before := r36Snapshot(t, f.root)
	if err := upgrade(t.Context(), Options{Root: f.root, To: f.target.version, DryRun: true, Out: &f.out}, s); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(before, r36Snapshot(t, f.root)) {
		t.Fatal("catalogue dry run changed files")
	}
	if err := upgrade(t.Context(), Options{Root: f.root, To: f.target.version, Out: &f.out}, s); err != nil {
		t.Fatal(err)
	}
	after, err := catalogue.DecodeLock(strings.NewReader(get(t, f.root, "modules.lock.json")))
	if err != nil {
		t.Fatal(err)
	}
	got := after.Modules["access"]
	if got.Origin != item.Origin || got.From != item.From || got.Group != item.Group || got.InstalledAt != item.InstalledAt || got.Version != "0.5.0" || got.Source.URL != item.Source.URL || got.Source.Ref != "v0.5.0" {
		t.Fatalf("lost catalogue provenance: %#v", got)
	}
	state, err := packageownership.Read(f.root)
	if err != nil {
		t.Fatal(err)
	}
	record := state.Packages["access"]
	if record.Group != item.Group || record.ModulePath != r36Module || record.Version != "v0.5.0" || len(record.Files) == 0 {
		t.Fatalf("lost catalogue ownership: %#v", record)
	}
}

func TestR36LinkedSchema1CheckoutRefusesWithoutWrites(t *testing.T) {
	f, lock := linkedUpgradeFixture(t)
	source := lock.Modules["orders"].From
	raw := get(t, source, "module.json")
	put(t, source, "module.json", strings.Replace(raw, `"schema":2`, `"schema":1`, 1))
	beforeApp := r36Snapshot(t, f.root)
	beforeSource := r36Snapshot(t, source)
	if err := f.invoke(t, f.target.version, false); err == nil || !strings.Contains(err.Error(), "linked checkout") {
		t.Fatalf("expected linked legacy blocker: %v", err)
	}
	if len(f.commands) != 0 || !maps.Equal(beforeApp, r36Snapshot(t, f.root)) || !maps.Equal(beforeSource, r36Snapshot(t, source)) {
		t.Fatal("linked legacy refusal changed app or checkout")
	}
}

func TestR36CatalogueWithoutReleaseIdentityRefusesWithoutWrites(t *testing.T) {
	f, s, _ := r36Fixture(t)
	lock, err := catalogue.DecodeLock(strings.NewReader(get(t, f.root, "modules.lock.json")))
	if err != nil {
		t.Fatal(err)
	}
	item := lock.Modules["access"]
	item.Origin = "catalogue"
	item.From = "catalogue/identity/access"
	lock.Modules["access"] = item
	if err := saveLock(f.root, &lock); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(f.root, packageownership.Path)); err != nil {
		t.Fatal(err)
	}
	s.versions = func(context.Context, string) ([]string, error) { t.Fatal("unverified release lookup"); return nil, nil }
	before := r36Snapshot(t, f.root)
	err = upgrade(t.Context(), Options{Root: f.root, To: f.target.version, Out: &f.out}, s)
	if err == nil || !strings.Contains(err.Error(), "no verified package ownership") || !maps.Equal(before, r36Snapshot(t, f.root)) || len(f.commands) != 0 {
		t.Fatalf("unowned catalogue accepted: %v", err)
	}
}
