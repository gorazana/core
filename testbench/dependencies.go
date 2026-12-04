package testbench

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/testbench/standins"
)

// Compose only explicit active descriptors and requested checkouts. Capabilities
// are validated by module.CheckManifests; they never select another package.
func selectPackages(app string, dirs []string, lock catalogue.Lock) (selected, ordered []localPackage, err error) {
	requested, err := readRequestedSources(dirs)
	if err != nil {
		return nil, nil, err
	}
	source, err := os.ReadFile(filepath.Join(app, "bootstrap", "modules.go"))
	if err != nil {
		return nil, nil, err
	}
	activations, err := apppackages.ReadComposition(source)
	if err != nil {
		return nil, nil, err
	}
	active := make([]packageSource, 0, len(activations))
	placements := map[string]string{}
	requestedByModule := map[string]packageSource{}
	for _, p := range requested {
		requestedByModule[p.mod] = p
	}
	for _, activation := range activations {
		if activation.ImportPath == standins.ImportPath {
			continue // The separately managed disposable fixture is handled below.
		}
		if replacement, selected := requestedByModule[activation.ImportPath]; selected {
			placement, exists, err := packagePlacement(app, replacement.Key, lock)
			if err != nil {
				return nil, nil, err
			}
			if !exists {
				return nil, nil, fmt.Errorf("active checkout %s has no recorded or installed placement; inspect the composition before relinking", replacement.Key)
			}
			// An explicitly supplied checkout can repair a moved source. The
			// transaction's link guard still refuses an unrelated old module.
			active = append(active, replacement)
			placements[replacement.Key] = placement
			continue
		}
		dir, err := selectedCheckout(app, activation.ImportPath)
		if err != nil {
			return nil, nil, err
		}
		p, err := readPackageSource(dir)
		if err != nil {
			return nil, nil, err
		}
		if p.mod != activation.ImportPath {
			return nil, nil, fmt.Errorf("bootstrap/modules.go: descriptor %s selects checkout %s", activation.ImportPath, p.mod)
		}
		placement, exists, err := packagePlacement(app, p.Key, lock)
		if err != nil {
			return nil, nil, err
		}
		if !exists {
			return nil, nil, fmt.Errorf("active checkout %s has no installed placement; run testbench add for the checkout", p.Key)
		}
		if record, recorded := lock.Modules[p.Key]; recorded {
			from := record.From
			if !filepath.IsAbs(from) {
				from = filepath.Join(app, from)
			}
			if !sameDirectory(from, p.dir) {
				return nil, nil, fmt.Errorf("modules.lock.json: active checkout %s disagrees with its recorded source", p.Key)
			}
		}
		installed := localPackage{packageSource: p, localGroup: placement}
		if err := validateInstallation(app, installed); err != nil {
			return nil, nil, err
		}
		active = append(active, p)
		placements[p.Key] = placement
	}
	chosen, complete, err := mergeSourceSelection(active, requested)
	if err != nil {
		return nil, nil, err
	}
	packages := map[string]localPackage{}
	for _, p := range complete {
		placement, installed := placements[p.Key]
		if !installed {
			placement, _, err = packagePlacement(app, p.Key, lock)
			if err != nil {
				return nil, nil, err
			}
		}
		packages[p.Key] = localPackage{packageSource: p, localGroup: placement}
	}
	for _, p := range complete {
		local := packages[p.Key]
		if _, clash := packages[local.localGroup]; local.localGroup != "" && clash {
			return nil, nil, fmt.Errorf("group %q conflicts with a module key", local.localGroup)
		}
		ordered = append(ordered, local)
	}
	for _, p := range chosen {
		selected = append(selected, packages[p.Key])
	}
	// A marked bench explicitly projects missing supported capabilities and
	// the real package keys used to read runtime declarations after Finalize.
	fixture, err := fixtureSelection(app, packages)
	if err != nil {
		return nil, nil, err
	}
	if fixture.fixture {
		ordered = append([]localPackage{fixture}, ordered...)
	}
	return selected, ordered, nil
}

// The shared composition editor keeps ModuleKeys and Modules in the same
// transaction. Existing real descriptor order is retained; only an obsolete
// managed fixture may be removed when the fixture owner no longer selects it.
func registerPackages(source []byte, ordered []localPackage) ([]byte, error) {
	active, err := apppackages.ReadComposition(source)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	for _, p := range ordered {
		known[p.mod] = true
	}
	for _, activation := range active {
		if known[activation.ImportPath] {
			continue
		}
		if activation.ImportPath != standins.ImportPath {
			return nil, fmt.Errorf("descriptor %s has no package checkout; run testbench add for that checkout first", activation.ImportPath)
		}
		source, err = apppackages.Unregister(source, standins.ImportPath)
		if err != nil {
			return nil, err
		}
	}
	for _, p := range ordered {
		if p.fixture {
			c := p.fixtureInputs
			source, err = apppackages.RegisterStandins(source, c.Capabilities, c.Packages, c.TenantPackages)
		} else {
			source, err = apppackages.Register(source, p.mod, p.Key, p.name)
		}
		if err != nil {
			return nil, err
		}
	}
	return source, nil
}
