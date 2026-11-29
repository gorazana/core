package console

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/gorazana/core/console/moduletools/catalogue"
	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/module"
)

// ModuleDescribe reads the already-booted application's registrations. It does
// not write manifests, run migrations or seeders, or create another application.
type ModuleDescribe struct{}

func (*ModuleDescribe) Signature() string { return "module:describe" }
func (*ModuleDescribe) Description() string {
	return "Describe the live registrations of installed modules"
}
func (*ModuleDescribe) Extend() command.Extend {
	return command.Extend{Category: "starter", ArgsUsage: "[key]", Flags: []command.Flag{
		&command.BoolFlag{Name: "json", Usage: "Print manifest metadata as JSON"},
	}}
}
func (*ModuleDescribe) Handle(ctx console.Context) error {
	if len(ctx.Arguments()) > 1 {
		return fmt.Errorf("usage: module:describe [key] [--json]")
	}
	snapshot, err := module.Current().Snapshot()
	if err != nil {
		return err
	}
	workspace, err := facades.Resolve[corecontracts.WorkspaceRegistry](corecontracts.WorkspaceRegistryBinding)
	if err != nil {
		return fmt.Errorf("read launcher registrations: %w", err)
	}
	manifests, err := catalogue.BuildManifests(snapshot, workspace.Apps())
	if err != nil {
		return err
	}
	if key := ctx.Argument(0); key != "" {
		at := slices.IndexFunc(manifests, func(m catalogue.Manifest) bool { return m.Key == key })
		if at < 0 {
			return fmt.Errorf("module %q is not installed", key)
		}
		manifests = manifests[at : at+1]
	}
	return writeModuleDescription(ctx, manifests)
}

func writeModuleDescription(ctx console.Context, manifests []catalogue.Manifest) error {
	if ctx.OptionBool("json") {
		// Goravel's Line applies terminal colours even to redirected output.
		// The command writer is initialized by the CLI and supports redirection
		// and test capture without global stdout or colour-state changes.
		encoder := json.NewEncoder(ctx.Instance().Writer)
		encoder.SetIndent("", "  ")
		encoder.SetEscapeHTML(false)
		return encoder.Encode(manifests)
	}
	for _, m := range manifests {
		ctx.Line(fmt.Sprintf("%s\t%s\t%s", m.Key, m.Version, m.Title))
	}
	return nil
}
