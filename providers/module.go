package providers

import (
	"maps"

	"github.com/gorazana/core/module"
	workspaceproviders "github.com/gorazana/core/workspace/providers"
)

// Module supplies Core's static descriptor, providers and workspace purge hook.
// sourceDirectories comes from the installed-package catalogue and authorizes
// linked package resource roots. Construction performs no runtime setup.
func Module(sourceDirectories map[string]string) module.Module {
	return coreModule{Module: module.New(moduleManifest,
		&CoreProvider{SourceDirectories: maps.Clone(sourceDirectories)},
		&workspaceproviders.WorkspaceProvider{},
	)}
}
