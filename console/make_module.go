package console

import (
	"fmt"
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/support/path"
	"github.com/gorazana/core/console/moduletools/scaffold"
)

type MakeModule struct {
	// PublicationDirectories is the application's explicit module inventory.
	PublicationDirectories map[string]string
}

func (*MakeModule) Signature() string { return "make:module" }
func (*MakeModule) Description() string {
	return "Generate a self-registering tenant module with tests"
}
func (*MakeModule) Extend() command.Extend {
	return command.Extend{Category: "starter", ArgsUsage: "<name>", Arguments: []command.Argument{&command.ArgumentBase[string]{Name: "name", Required: true}},
		Flags: []command.Flag{&command.StringFlag{Name: "group", Usage: "Group directory: creates modules/<group>/<name>; required once any module lives in a group"}}}
}
func (c *MakeModule) Handle(ctx console.Context) error {
	if len(ctx.Arguments()) != 0 {
		return fmt.Errorf("usage: make:module <name> [--group <group>]")
	}
	name := ctx.ArgumentString("name")
	if err := scaffold.Generate(ctx, path.Base(), c.PublicationDirectories, name, ctx.Option("group"), scaffold.Sync); err != nil {
		return err
	}
	ctx.Info("Created " + name + "; run npm run types, then verify the generated module before adding features.")
	return nil
}
