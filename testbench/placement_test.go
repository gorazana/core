package testbench

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

func TestPackagePlacementIsFlatUntilRecordedByTheApplication(t *testing.T) {
	app := t.TempDir()
	group, installed, err := packagePlacement(app, "notes", catalogue.Lock{})
	if err != nil || installed || group != "" {
		t.Fatalf("first checkout acquired a suggested group: %q, %v, %v", group, installed, err)
	}
	if _, err := os.Stat(filepath.Join(app, "modules")); !os.IsNotExist(err) {
		t.Fatalf("placement inspection created a publication: %v", err)
	}
	for _, want := range []string{"", "records"} {
		lock := catalogue.Lock{Modules: map[string]catalogue.LockedModule{"notes": {Origin: "linked", Group: want, From: "../moved-notes"}}}
		group, installed, err := packagePlacement(app, "notes", lock)
		if err != nil || !installed || group != want {
			t.Fatalf("a moved checkout lost recorded placement: %q, %v, %v", group, installed, err)
		}
	}
}

func TestPackagePlacementKeepsSourceOnlyLinksReadOnly(t *testing.T) {
	for _, want := range []string{"", "records"} {
		t.Run(want, func(t *testing.T) {
			app := t.TempDir()
			checkout := sourceCheckout(t)
			parent := filepath.Join(app, "modules", want)
			if err := os.MkdirAll(parent, 0o750); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(checkout, filepath.Join(parent, "notes")); err != nil {
				t.Fatal(err)
			}
			lock := catalogue.Lock{Modules: map[string]catalogue.LockedModule{}}
			group, installed, err := packagePlacement(app, "notes", lock)
			if err != nil || !installed || group != want {
				t.Fatalf("source-only placement = %q, %v, %v", group, installed, err)
			}
			if len(lock.Modules) != 0 {
				t.Fatal("reading placement invented linked output ownership")
			}
			if _, err := os.Stat(filepath.Join(app, "modules.lock.json")); !os.IsNotExist(err) {
				t.Fatalf("reading placement wrote an ownership file: %v", err)
			}
		})
	}
}

func TestPackagePlacementRefusesDifferentRecordedOwnership(t *testing.T) {
	for _, origin := range []string{"local", "remote"} {
		lock := catalogue.Lock{Modules: map[string]catalogue.LockedModule{"notes": {Origin: origin, Group: "records"}}}
		if _, _, err := packagePlacement(t.TempDir(), "notes", lock); err == nil {
			t.Fatalf("%s ownership was treated as a bench checkout", origin)
		}
	}
}
