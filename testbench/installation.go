package testbench

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gorazana/core/internal/apppackages"
	"golang.org/x/mod/modfile"
)

// Check the selected source before generating assets or replacing copied tests.
// A matching UI link alone cannot prove which checkout Go will actually test.
func validateInstallation(app string, p localPackage) error {
	linked := filepath.Join("modules", p.Group, p.Key)
	checkout, err := filepath.EvalSymlinks(filepath.Join(app, linked))
	if err != nil {
		return fmt.Errorf("run testbench add for this checkout first: %w", err)
	}
	if checkout != p.dir {
		return fmt.Errorf("%s is linked to %s, run testbench add for %s first", linked, checkout, p.dir)
	}
	source, err := os.ReadFile(filepath.Join(app, "bootstrap", "modules.go"))
	if err != nil {
		return err
	}
	activations, err := apppackages.ReadComposition(source)
	if err != nil {
		return err
	}
	active := false
	for _, activation := range activations {
		active = active || activation.ImportPath == p.mod
	}
	if !active {
		return fmt.Errorf("%s has no registered descriptor; run testbench add first", p.mod)
	}
	name := filepath.Join(app, "go.mod")
	raw, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	f, err := modfile.Parse(name, raw, nil)
	if err != nil {
		return fmt.Errorf("inspect app go.mod: %w", err)
	}
	required := false
	for _, requirement := range f.Require {
		required = required || requirement.Mod.Path == p.mod
	}
	if !required {
		return fmt.Errorf("%s is not required by the app; run testbench add first", p.mod)
	}
	var replacements []*modfile.Replace
	for _, replacement := range f.Replace {
		if replacement.Old.Path == p.mod {
			replacements = append(replacements, replacement)
		}
	}
	if len(replacements) != 1 || replacements[0].Old.Version != "" || replacements[0].New.Version != "" {
		return fmt.Errorf("%s needs one unversioned local Go replacement; run testbench add first", p.mod)
	}
	target := replacements[0].New.Path
	if !filepath.IsAbs(target) {
		target = filepath.Join(app, target)
	}
	target, err = filepath.EvalSymlinks(target)
	if err != nil {
		return fmt.Errorf("resolve Go replacement for %s: %w", p.mod, err)
	}
	if target != p.dir {
		//lint:ignore ST1005 Go is the proper name of the module system in this diagnostic.
		return fmt.Errorf("Go replacement for %s points to %s, not the selected checkout %s", p.mod, target, p.dir)
	}
	return nil
}
