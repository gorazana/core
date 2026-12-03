package providers

import (
	"maps"

	"github.com/gorazana/core/module"
	workspaceproviders "github.com/gorazana/core/workspace/providers"
)

// Module supplies Core's static descriptor, providers and workspace purge hook.
// sourceDirectories authorizes linked resource roots. publicationDirectories
// names writable application publication roots for generated route files;
// read-only module-cache sources must not be used as output destinations.
// Construction performs no runtime setup.
func Module(sourceDirectories, publicationDirectories map[string]string) module.Module {
	return coreModule{Module: module.New(moduleManifest,
		&CoreProvider{SourceDirectories: maps.Clone(sourceDirectories), PublicationDirectories: maps.Clone(publicationDirectories)},
		&workspaceproviders.WorkspaceProvider{},
	)}
}
