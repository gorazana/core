package testbench

import (
	"fmt"
	"path/filepath"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/internal/modulelayout"
	"github.com/gorazana/core/testbench/standins"
)

// Keep the compact manifests emitted by older newpackage commands valid. Only
// the dependency metadata needed for ordering is passed to the shared planner.
func selectPackages(app string, dirs []string) (selected, ordered []localPackage, err error) {
	packages, requested := map[string]localPackage{}, map[string]bool{}
	for _, dir := range dirs {
		p, err := readPackage(dir)
		if err != nil {
			return nil, nil, err
		}
		if previous, ok := packages[p.Key]; ok && previous.dir != p.dir {
			return nil, nil, fmt.Errorf("module key %q was selected from two checkouts", p.Key)
		}
		packages[p.Key], requested[p.Key] = p, true
	}
	installed, err := modulelayout.Directories(app)
	if err != nil {
		return nil, nil, err
	}
	for key, dir := range installed {
		p, err := readPackage(dir)
		if err != nil {
			return nil, nil, err
		}
		if key != p.Key {
			return nil, nil, fmt.Errorf("registered module %q now declares key %q", key, p.Key)
		}
		if next, ok := packages[key]; ok {
			if next.mod != p.mod || dir != filepath.Join(app, "modules", next.Group, key) {
				return nil, nil, fmt.Errorf("module key %q already belongs to another package or group", key)
			}
			continue
		}
		packages[key] = p
	}
	fixture, err := fixtureSelection(app, packages)
	if err != nil {
		return nil, nil, err
	}
	if fixture.fixture {
		packages[fixture.Key] = fixture
	}
	manifests := map[string]catalogue.Manifest{}
	paths := map[string]string{}
	for key, p := range packages {
		if _, clash := packages[p.Group]; clash {
			return nil, nil, fmt.Errorf("group %q conflicts with a module key", p.Group)
		}
		if previous, clash := paths[p.mod]; clash && previous != key {
			//lint:ignore ST1005 Go is the proper name of the module system in this diagnostic.
			return nil, nil, fmt.Errorf("Go module %q declares both %q and %q", p.mod, previous, key)
		}
		paths[p.mod] = key
		manifests[key] = catalogue.Manifest{Key: key, Requires: p.Requires, Provides: p.Provides, RuntimeRequires: p.RuntimeRequires}
	}
	keys, err := apppackages.DependencyOrder(manifests)
	if err != nil {
		return nil, nil, err
	}
	for _, key := range keys {
		p := packages[key]
		ordered = append(ordered, p)
		if requested[key] {
			selected = append(selected, p)
		}
	}
	return selected, ordered, nil
}

// Reorder known descriptors when a checkout gains a dependency or an older
// bench registered consumers first. Unknown descriptors are never discarded.
func registerPackages(source []byte, ordered []localPackage) ([]byte, error) {
	active, err := apppackages.ReadComposition(source)
	if err != nil {
		return nil, err
	}
	for _, activation := range active {
		if activation.ImportPath == standins.ImportPath {
			source, err = apppackages.Unregister(source, standins.ImportPath)
			if err != nil {
				return nil, err
			}
		}
	}
	active, err = apppackages.ReadComposition(source)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, p := range ordered {
		known[p.mod] = true
	}
	prefix := len(active) <= len(ordered)
	for index, activation := range active {
		if !known[activation.ImportPath] {
			return nil, fmt.Errorf("descriptor %s has no package checkout; run testbench add for that checkout first", activation.ImportPath)
		}
		if index >= len(ordered) || activation.ImportPath != ordered[index].mod {
			prefix = false
		}
	}
	if !prefix {
		for index := len(active) - 1; index >= 0; index-- {
			source, err = apppackages.Unregister(source, active[index].ImportPath)
			if err != nil {
				return nil, fmt.Errorf("reorder package dependencies: %w", err)
			}
		}
	}
	for _, p := range ordered {
		source, err = register(source, p.mod, p.Key, p.name)
		if err != nil {
			return nil, err
		}
	}
	return source, nil
}
