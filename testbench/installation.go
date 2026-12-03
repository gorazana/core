package testbench

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gorazana/core/internal/apppackages"
)

// Check the selected source before generating assets or replacing copied tests.
// A matching UI link alone cannot prove which checkout Go will actually test.
func validateInstallation(app string, p localPackage) error {
	linked := filepath.Join("modules", p.localGroup, p.Key)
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
	target, err := selectedCheckout(app, p.mod)
	if err != nil {
		return err
	}
	if target != p.dir {
		//lint:ignore ST1005 Go is the proper name of the module system in this diagnostic.
		return fmt.Errorf("Go replacement for %s points to %s, not the selected checkout %s", p.mod, target, p.dir)
	}
	return nil
}
