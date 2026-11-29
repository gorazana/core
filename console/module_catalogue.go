package console

import (
	"context"
	"io"
	"strconv"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/support/path"
	"github.com/gorazana/core/console/moduletools/catalogue"
)

// ModuleCatalogueCommands advertises the read-only commands to Artisan and
// supports programmatic calls. The main entry point still dispatches their
// normal CLI invocations before application boot.
func ModuleCatalogueCommands() []console.Command {
	return []console.Command{
		&moduleCatalogueCommand{signature: "module:list"},
		&moduleCatalogueCommand{signature: "module:show"},
		&moduleCatalogueCommand{signature: "module:check"},
		&moduleCatalogueCommand{signature: "module:doctor"},
	}
}

type moduleCatalogueCommand struct {
	signature string
	run       func(context.Context, string, []string, io.Writer) error
}

func (c *moduleCatalogueCommand) Signature() string { return c.signature }

func (c *moduleCatalogueCommand) Description() string {
	switch c.signature {
	case "module:list":
		return "List installed and locally available module metadata"
	case "module:show":
		return "Show a module manifest, requirements and contributions"
	case "module:check":
		return "Check module source metadata and fresh live registrations"
	case "module:doctor":
		return "Check module source consistency and retained database tables"
	}
	return "Read module catalogue metadata"
}

func (c *moduleCatalogueCommand) Extend() command.Extend {
	extend := command.Extend{Category: "starter", Flags: []command.Flag{
		&command.StringFlag{Name: "root", Usage: "Product source directory"},
		&command.BoolFlag{Name: "json", Usage: "Write one plain JSON document"},
		&command.BoolFlag{Name: "no-interaction", Usage: "Never prompt (read-only commands do not prompt)"},
	}}
	switch c.signature {
	case "module:list":
		extend.Flags = append(extend.Flags,
			&command.BoolFlag{Name: "installed", Usage: "Installed modules"},
			&command.BoolFlag{Name: "available", Usage: "Locally available catalogue source"},
			&command.StringFlag{Name: "group", Usage: "Filter by group"},
			&command.StringFlag{Name: "profile", Usage: "Read a reviewed machine-readable profile"},
		)
	case "module:show":
		extend.ArgsUsage = "<key>"
	case "module:check":
		extend.ArgsUsage = "[key]"
		extend.Flags = append(extend.Flags,
			&command.BoolFlag{Name: "all", Usage: "Check all installed modules"},
			&command.StringFlag{Name: "group", Usage: "Candidate placement group"},
			&command.IntFlag{Name: "stage", Value: 2, Usage: "1: files only; 2: files and fresh live export"},
		)
	}
	return extend
}

func (c *moduleCatalogueCommand) Handle(ctx console.Context) error {
	args := []string{c.signature}
	for _, flag := range c.Extend().Flags {
		switch flag := flag.(type) {
		case *command.BoolFlag:
			if ctx.OptionBool(flag.Name) {
				args = append(args, "--"+flag.Name)
			}
		case *command.StringFlag:
			if ctx.Instance().IsSet(flag.Name) {
				args = append(args, "--"+flag.Name+"="+ctx.Option(flag.Name))
			}
		case *command.IntFlag:
			args = append(args, "--"+flag.Name+"="+strconv.Itoa(ctx.OptionInt(flag.Name)))
		}
	}
	if ctx.OptionBool("no-ansi") {
		args = append(args, "--no-ansi")
	}
	args = append(args, ctx.Arguments()...)
	run := c.run
	if run == nil {
		run = catalogue.Run
	}
	// Pass the real console context and configured writer. Goravel's Line
	// methods apply terminal formatting even to redirected JSON output.
	return run(ctx, path.Base(), args, ctx.Instance().Writer)
}
