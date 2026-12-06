package main

import (
	"fmt"
	"go/format"
)

// Standalone packages expose their bound services without coupling callers to
// provider implementation details. The shared in-application scaffold keeps its
// existing layout.
func setPackageFacades(files map[string][]byte, path string) error {
	facade := fmt.Sprintf(`// Package facades exposes the package's registered services.
package facades

import (
 corefacades "github.com/gorazana/core/facades"

 "%[1]s/http/controllers"
 "%[1]s/providers"
)

// Controller resolves the controller singleton from the current application.
func Controller() (*controllers.Controller,error) {
 return corefacades.Resolve[*controllers.Controller](providers.ControllerBinding)
}
`, path)
	source, err := format.Source([]byte(facade))
	if err != nil {
		return err
	}
	files["facades/facades.go"] = source
	files["README.md"] = append(files["README.md"], []byte(fmt.Sprintf("\n## Package facades\n\nImport `%s/facades` and call `facades.Controller()` to resolve the registered controller. Handle the returned error when the service is unavailable. To expose another bound service, add a typed accessor for its registered binding. Shared capabilities are declared with their interface versions in `provides` and `requires` in `module.json`.\n", path))...)
	return nil
}
