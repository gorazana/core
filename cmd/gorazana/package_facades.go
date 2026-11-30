package main

import (
	"bytes"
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
	module := files["module.go"]
	decl := []byte("return module.Definition{")
	if bytes.Count(module, decl) != 1 {
		return fmt.Errorf("standalone package descriptor must return one module.Definition")
	}
	module = bytes.Replace(module, decl, []byte("return module.Definition{\n PackageManifest: packageManifest,"), 1)
	module = append(module, []byte("\n//go:embed module.json\nvar packageManifest []byte\n")...)
	files["module.go"], err = format.Source(module)
	if err != nil {
		return err
	}
	files["README.md"] = append(files["README.md"], []byte(fmt.Sprintf("\n## Package facades\n\nImport `%s/facades` and call `facades.Controller()` to resolve the registered controller. Handle the returned error when the service is unavailable. To expose another bound service, add a typed accessor and map its exported name to its provided container binding under `facades` in `module.json`.\n", path))...)
	return nil
}
