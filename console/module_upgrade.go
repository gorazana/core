package console

import (
	"errors"
	"fmt"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/support/path"

	"github.com/gorazana/core/console/moduletools/moduleops"
)

// ModuleStatus is module:status.
type ModuleStatus struct{}

func (*ModuleStatus) Signature() string { return "module:status" }
func (*ModuleStatus) Description() string {
	return "Show installed modules: recorded version and source, local changes, available updates, retired and purged data"
}
func (*ModuleStatus) Extend() command.Extend {
	return command.Extend{Category: "starter", Flags: []command.Flag{
		&command.StringFlag{Name: "from", Usage: "Compare with a starter checkout or <git url>#<ref> (default: catalogue/ here, else nothing unless --fetch)"},
		&command.StringFlag{Name: "to", Usage: "Compare with this ref of the starter release modules.lock.json records"},
		&command.BoolFlag{Name: "fetch", Usage: "Compare with the starter release modules.lock.json records (fetches its catalogue)"},
		&command.BoolFlag{Name: "json", Usage: "Write the result as one JSON document"},
		&command.BoolFlag{Name: "no-interaction", Usage: "Never prompt (this command does not prompt)"},
	}}
}
func (*ModuleStatus) Handle(ctx console.Context) error {
	if ctx.Argument(0) != "" {
		return errors.New("usage: module:status [--from <starter checkout|git url#ref> | --to <ref> | --fetch] [--json]")
	}
	report, err := moduleops.Status(ctx, path.Base(), moduleops.StatusOptions{From: ctx.Option("from"), To: ctx.Option("to"), Fetch: ctx.OptionBool("fetch")})
	if err != nil {
		return err
	}
	return report.Write(ctx.Instance().Writer, ctx.OptionBool("json"))
}

// ModuleDiff is module:diff.
type ModuleDiff struct{}

func (*ModuleDiff) Signature() string { return "module:diff" }
func (*ModuleDiff) Description() string {
	return "Show a module's local changes against its installed baseline, or (--upstream) what an update would bring"
}
func (*ModuleDiff) Extend() command.Extend {
	return command.Extend{Category: "starter", ArgsUsage: "<key>", Flags: []command.Flag{
		&command.BoolFlag{Name: "upstream", Usage: "Compare the installed baseline with the available version instead of the local tree"},
		&command.StringFlag{Name: "from", Usage: "With --upstream: a module folder, a starter checkout or <git url>#<ref>"},
		&command.StringFlag{Name: "to", Usage: "With --upstream: a ref of the starter release modules.lock.json records"},
		&command.StringFlag{Name: "base", Usage: "The source the module was installed from, when modules.lock.json's records cannot re-create it"},
		&command.BoolFlag{Name: "stat", Usage: "Summarise changed files only"},
		&command.BoolFlag{Name: "no-interaction", Usage: "Never prompt (this command does not prompt)"},
	}}
}
func (*ModuleDiff) Handle(ctx console.Context) error {
	if ctx.Argument(0) == "" || ctx.Argument(1) != "" {
		return errors.New("usage: module:diff <key> [--upstream [--from <source> | --to <ref>]] [--base <source>] [--stat]")
	}
	if !ctx.OptionBool("upstream") && (ctx.Option("from") != "" || ctx.Option("to") != "") {
		return errors.New("--from and --to name the upstream version: add --upstream")
	}
	text, err := moduleops.Diff(ctx, path.Base(), moduleops.DiffOptions{Key: ctx.Argument(0), Base: ctx.Option("base"), Upstream: ctx.OptionBool("upstream"),
		From: ctx.Option("from"), To: ctx.Option("to"), Stat: ctx.OptionBool("stat")})
	if err != nil {
		return err
	}
	_, err = fmt.Fprint(ctx.Instance().Writer, text)
	return err
}

// ModuleUpdate is module:update.
type ModuleUpdate struct{ interruptible }

func (*ModuleUpdate) Signature() string { return "module:update" }
func (*ModuleUpdate) Description() string {
	return "Update installed catalogue modules by a three-way merge that keeps local edits (plan unless --apply)"
}
func (*ModuleUpdate) Extend() command.Extend {
	return command.Extend{Category: "starter", ArgsUsage: "<key>...", Flags: append(commonOpsFlags(),
		&command.StringFlag{Name: "from", Usage: "The new version: a module folder, a starter checkout or <git url>#<ref> (default: catalogue/ here, else the release modules.lock.json records)"},
		&command.StringFlag{Name: "to", Usage: "The new version: a ref (tag, branch or commit) of the starter release modules.lock.json records"},
		&command.StringFlag{Name: "base", Usage: "The source the module was installed from, when modules.lock.json's records cannot re-create it"},
		&command.StringFlag{Name: "conflicts", Value: moduleops.ConflictsRefuse, Usage: "refuse (default: change nothing when a file conflicts) or markers (write conflict markers, resolve them, then --continue)"},
		&command.BoolFlag{Name: "continue", Usage: "Finish an update stopped on conflicts once the markers are resolved"},
		&command.BoolFlag{Name: "migrate", Usage: "Then run migrate, tenant:migrate --all and its database seeder"},
	)}
}
func (c *ModuleUpdate) Handle(ctx console.Context) error {
	defer c.start(ctx)()
	keys := ctx.Arguments()
	if len(keys) == 0 {
		return errors.New("usage: module:update <key>... [--from <source> | --to <ref>] [--base <source>] [--conflicts refuse|markers] [--continue] [--apply] [--migrate]")
	}
	tools, err := opsToolchain(ctx)
	if err != nil {
		return err
	}
	report, err := moduleops.Update(ctx, moduleops.UpdateDeps{Root: path.Base(), Tools: tools}, moduleops.UpdateOptions{
		Keys: keys, From: ctx.Option("from"), To: ctx.Option("to"), Base: ctx.Option("base"), Conflicts: ctx.Option("conflicts"),
		Continue: ctx.OptionBool("continue"), Apply: ctx.OptionBool("apply"), Migrate: ctx.OptionBool("migrate"), Today: today(),
	})
	return writeOpsReport(ctx, report, err)
}

// ModuleDocs is module:docs.
type ModuleDocs struct{}

func (*ModuleDocs) Signature() string { return "module:docs" }
func (*ModuleDocs) Description() string {
	return "Rebuild docs/modules.md (modules, sources and licences) from modules.lock.json (plan unless --apply)"
}
func (*ModuleDocs) Extend() command.Extend {
	return command.Extend{Category: "starter", Flags: []command.Flag{
		&command.BoolFlag{Name: "apply", Usage: "Write the page; without it the command says whether it is current"},
		&command.BoolFlag{Name: "check", Usage: "Fail when the page is missing or out of date"},
		&command.BoolFlag{Name: "json", Usage: "Write the result as one JSON document"},
		&command.BoolFlag{Name: "no-interaction", Usage: "Never prompt (this command does not prompt)"},
	}}
}
func (*ModuleDocs) Handle(ctx console.Context) error {
	report, err := moduleops.Docs(path.Base(), moduleops.DocsOptions{Apply: ctx.OptionBool("apply"), Check: ctx.OptionBool("check")})
	return writeOpsReport(ctx, report, err)
}
