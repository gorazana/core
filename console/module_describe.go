package console

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

// ModuleDescribe reads declared manifests from the application's explicit
// registry or emits its finalized registrations with --observed.
type ModuleDescribe struct {
	App foundation.Application
}

func (*ModuleDescribe) Signature() string { return "module:describe" }
func (*ModuleDescribe) Description() string {
	return "Describe installed module manifests or observed registrations"
}
func (*ModuleDescribe) Extend() command.Extend {
	return command.Extend{Category: "starter", ArgsUsage: "[key]", Flags: []command.Flag{
		&command.BoolFlag{Name: "json", Usage: "Print manifest metadata as JSON"},
		&command.BoolFlag{Name: "observed", Usage: "Print the finalized registry observations as JSON"},
	}}
}
func (d *ModuleDescribe) Handle(ctx console.Context) error {
	if len(ctx.Arguments()) > 1 {
		return fmt.Errorf("usage: module:describe [key] [--json] [--observed]")
	}
	registry, err := module.Of(d.App)
	if err != nil {
		return err
	}
	return describeRegistry(ctx, registry)
}

func describeRegistry(ctx console.Context, registry *module.Registry) error {
	if err := registry.Err(); err != nil {
		return err
	}
	if ctx.OptionBool("observed") {
		observations, err := registry.Observe()
		if err != nil {
			return err
		}
		if key := ctx.Argument(0); key != "" {
			at := slices.IndexFunc(observations, func(item module.Observation) bool { return item.Module == key })
			if at < 0 {
				return fmt.Errorf("module %q is not installed", key)
			}
			observations = observations[at : at+1]
		}
		return writeDescriptionJSON(ctx, observations)
	}
	manifests := []manifest.Manifest{}
	for _, installed := range registry.Modules() {
		declaration := installed.Manifest()
		if declaration.Key == "core" {
			continue
		}
		if err := manifest.Validate(declaration); err != nil {
			return fmt.Errorf("module %q declaration: %w", declaration.Key, err)
		}
		manifests = append(manifests, declaration)
	}
	if key := ctx.Argument(0); key != "" {
		at := slices.IndexFunc(manifests, func(m manifest.Manifest) bool { return m.Key == key })
		if at < 0 {
			return fmt.Errorf("module %q is not installed", key)
		}
		manifests = manifests[at : at+1]
	}
	return writeModuleDescription(ctx, manifests)
}

func writeModuleDescription(ctx console.Context, manifests []manifest.Manifest) error {
	if ctx.OptionBool("json") {
		return writeDescriptionJSON(ctx, manifests)
	}
	for _, m := range manifests {
		ctx.Line(fmt.Sprintf("%s\t%s\t%s", m.Key, m.Version, m.Title))
	}
	return nil
}

func writeDescriptionJSON(ctx console.Context, value any) error {
	// Goravel's Line applies terminal colours even to redirected output.
	// The command writer is initialized by the CLI and supports redirection
	// and test capture without global stdout or colour-state changes.
	encoder := json.NewEncoder(ctx.Instance().Writer)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	return encoder.Encode(value)
}
