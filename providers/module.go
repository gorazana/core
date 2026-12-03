package providers

import (
	"github.com/gorazana/core/module"
	workspaceproviders "github.com/gorazana/core/workspace/providers"
)

// Module supplies Core's static descriptor, providers and workspace purge hook.
// It clones every input collection and performs no runtime setup. Source roots
// authorize reads; only publication roots authorize generated route output.
func Module(in Inputs) module.Module {
	in = cloneInputs(in)
	return coreModule{Module: module.New(moduleManifest,
		&CoreProvider{SourceDirectories: in.Sources, PublicationDirectories: in.Publications, retained: in.Retained},
		&workspaceproviders.WorkspaceProvider{},
	)}
}
