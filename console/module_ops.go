package console

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/support/path"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/console/moduletools/moduleops"
	"github.com/gorazana/core/module"
)

// ModuleOpsCommands are module:add, module:remove, module:move,
// module:update and module:docs, which change the product source and so
// print a plan unless --apply is given, module:recover, and the source
// inspections module:status and module:diff. None is on the production
// command allowlist (commands_filter.go): a deployed binary has no source.
func ModuleOpsCommands() []console.Command {
	return []console.Command{&ModuleAdd{}, &ModuleRemove{}, &ModuleMove{}, &ModuleRecover{},
		&ModuleStatus{}, &ModuleDiff{}, &ModuleUpdate{}, &ModuleDocs{}}
}

func commonOpsFlags() []command.Flag {
	return []command.Flag{
		&command.BoolFlag{Name: "apply", Usage: "Make the change; without it the command prints its plan"},
		&command.BoolFlag{Name: "json", Usage: "Write the plan or result as one JSON document"},
		&command.StringFlag{Name: "verify", Value: moduleops.VerifyFull, Usage: "Verification after the change: full (build, vet, architecture, lint, production build) or quick (build, vet, typecheck)"},
		&command.BoolFlag{Name: "no-interaction", Usage: "Never prompt"},
	}
}

func opsToolchain(ctx console.Context) (moduleops.Exec, error) {
	level := ctx.Option("verify")
	if level != moduleops.VerifyFull && level != moduleops.VerifyQuick {
		return moduleops.Exec{}, fmt.Errorf("--verify must be %s or %s", moduleops.VerifyFull, moduleops.VerifyQuick)
	}
	var progress io.Writer = ctx.Instance().Writer
	if ctx.OptionBool("json") {
		progress = os.Stderr
	}
	return moduleops.Exec{Level: level, Progress: progress, Stdout: progress, Stderr: os.Stderr}, nil
}

// interruptible lets a module command finish its rollback when the process
// receives SIGINT or SIGTERM. Goravel cancels the command's context (so the
// running tool is stopped and the change rolled back) and calls Shutdown,
// which waits until Handle has returned before the process exits. Goravel
// also calls Shutdown after an ordinary return: then it reports nothing.
type interruptible struct {
	mu          sync.Mutex
	done        chan struct{}
	closed      bool
	interrupted bool
}

// channel returns the current run's channel. Shutdown may come before
// Handle has started (it then creates the channel start will use) or after
// it ended (the closed channel of that run).
func (i *interruptible) channel(fresh bool) chan struct{} {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.done == nil || fresh && i.closed {
		i.done, i.closed, i.interrupted = make(chan struct{}), false, false
	}
	return i.done
}

// start begins a run; the returned func ends it, recording whether the
// command's context was cancelled.
func (i *interruptible) start(ctx context.Context) func() {
	done := i.channel(true)
	return func() {
		i.mu.Lock()
		i.interrupted, i.closed = ctx.Err() != nil, true
		i.mu.Unlock()
		close(done)
	}
}

func (i *interruptible) Shutdown(ctx console.Context) error { return i.wait(ctx) }

func (i *interruptible) wait(ctx context.Context) error {
	done := i.channel(false)
	select {
	case <-done:
		i.mu.Lock()
		defer i.mu.Unlock()
		if !i.interrupted {
			return nil
		}
		// The process exits non-zero: the command did not complete.
		return errors.New("module command interrupted; its change was rolled back")
	case <-ctx.Done():
		return errors.New("the interrupted module command did not finish its rollback in time: run module:recover")
	}
}

func today() string { return time.Now().UTC().Format("2006-01-02") }

func writeOpsReport(ctx console.Context, report *moduleops.Report, err error) error {
	if err != nil && ctx.Err() != nil {
		// Goravel has stopped waiting for this command: say what happened.
		fmt.Fprintln(os.Stderr, "module command interrupted:", err)
	}
	// A refused or rolled-back command reports only its error: printing the
	// plan under it would read as if nothing had been attempted.
	if report != nil && err == nil {
		if writeErr := report.Write(ctx.Instance().Writer, ctx.OptionBool("json")); writeErr != nil {
			return errors.Join(err, writeErr)
		}
	}
	return err
}

// ModuleRemove is module:remove.
type ModuleRemove struct{ interruptible }

func (*ModuleRemove) Signature() string { return "module:remove" }
func (*ModuleRemove) Description() string {
	return "Remove an installed module, keeping or deleting its data (plan unless --apply)"
}
func (*ModuleRemove) Extend() command.Extend {
	return command.Extend{Category: "starter", ArgsUsage: "<key>", Flags: append(commonOpsFlags(),
		&command.BoolFlag{Name: "cascade", Usage: "Also remove the modules that require it, dependents first"},
		&command.BoolFlag{Name: "keep-data", Usage: "Keep the module's tables and record them as retired"},
		&command.BoolFlag{Name: "purge-data", Usage: "Delete the module's data with module:purge first"},
		&command.BoolFlag{Name: "no-snapshot", Usage: "With --purge-data: passed to module:purge"},
		&command.IntFlag{Name: "actor", Usage: "With --purge-data: platform operator the backups are taken for"},
		&command.StringFlag{Name: "confirm", Usage: `With --purge-data: the typed confirmation "purge <key>" (with --cascade it covers every module removed)`},
		&command.StringFlag{Name: "accept-uninspected-stores", Usage: "With --purge-data: passed to module:purge"},
	)}
}

func (c *ModuleRemove) Handle(ctx console.Context) error {
	defer c.start(ctx)()
	if ctx.Argument(0) == "" || ctx.Argument(1) != "" {
		return errors.New("usage: module:remove <key> [--cascade] [--keep-data | --purge-data] [--apply]")
	}
	keep, purge := ctx.OptionBool("keep-data"), ctx.OptionBool("purge-data")
	if keep && purge {
		return errors.New("choose one: --keep-data or --purge-data")
	}
	data := ""
	switch {
	case keep:
		data = moduleops.KeepData
	case purge:
		data = moduleops.DeleteData
	}
	tools, err := opsToolchain(ctx)
	if err != nil {
		return err
	}
	var purgeArgs []string
	if ctx.OptionBool("no-snapshot") {
		purgeArgs = append(purgeArgs, "--no-snapshot")
	}
	if actor := ctx.OptionInt("actor"); actor > 0 {
		purgeArgs = append(purgeArgs, "--actor="+strconv.Itoa(actor))
	}
	if ctx.Instance().IsSet("accept-uninspected-stores") {
		purgeArgs = append(purgeArgs, "--accept-uninspected-stores="+ctx.Option("accept-uninspected-stores"))
	}
	deps := moduleops.RemoveDeps{Root: path.Base(), Live: liveModules, Tools: tools}
	if ctx.OptionBool("no-interaction") {
		purgeArgs = append(purgeArgs, "--no-interaction")
	} else if terminal() {
		deps.Ask = func(question string) (string, error) { return ctx.Ask(question) }
	}
	report, err := moduleops.Remove(ctx, deps, moduleops.RemoveOptions{
		Key: ctx.Argument(0), Apply: ctx.OptionBool("apply"), Cascade: ctx.OptionBool("cascade"),
		Data: data, PurgeArgs: purgeArgs, Confirm: ctx.Option("confirm"), Today: today(),
	})
	return writeOpsReport(ctx, report, err)
}

// liveModules reads what the running application registered for every
// installed module: tables and migrations per realm, every registry name
// and hard requirements.
func liveModules() (map[string]moduleops.LiveModule, error) {
	registry := module.Current()
	snapshot, err := registry.Snapshot()
	if err != nil {
		return nil, err
	}
	requires := map[string][]string{}
	for _, info := range registry.ModuleList() {
		requires[info.Key] = slices.Clone(info.Requires)
	}
	out := map[string]moduleops.LiveModule{}
	for _, item := range snapshot {
		if item.Key == "core" {
			continue
		}
		live := moduleops.LiveModule{Key: item.Key, Requires: requires[item.Key],
			Tables:     catalogue.ScopedNames{Landlord: slices.Clone(item.Metadata.LandlordTables), Tenant: []string{}},
			Migrations: catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{}}}
		if live.Tables.Landlord == nil {
			live.Tables.Landlord = []string{}
		}
		for _, migration := range item.Migrations {
			live.Migrations.Landlord = append(live.Migrations.Landlord, migration.Signature)
		}
		for _, migration := range item.TenantMigrations {
			live.Migrations.Tenant = append(live.Migrations.Tenant, migration.Signature)
			for _, table := range migration.Tables {
				if !slices.Contains(live.Tables.Tenant, table.Name) {
					live.Tables.Tenant = append(live.Tables.Tenant, table.Name)
				}
			}
		}
		if live.Names, err = registry.RegisteredNames(item.Key); err != nil {
			return nil, err
		}
		out[item.Key] = live
	}
	return out, nil
}

// ModuleMove is module:move.
type ModuleMove struct{ interruptible }

func (*ModuleMove) Signature() string { return "module:move" }
func (*ModuleMove) Description() string {
	return "Move an installed module to another group folder (plan unless --apply)"
}
func (*ModuleMove) Extend() command.Extend {
	return command.Extend{Category: "starter", ArgsUsage: "<key>", Flags: append(commonOpsFlags(),
		&command.StringFlag{Name: "group", Usage: "The new group folder"},
	)}
}

func (c *ModuleMove) Handle(ctx console.Context) error {
	defer c.start(ctx)()
	if ctx.Argument(0) == "" || ctx.Argument(1) != "" || ctx.Option("group") == "" {
		return errors.New("usage: module:move <key> --group <group> [--apply]")
	}
	tools, err := opsToolchain(ctx)
	if err != nil {
		return err
	}
	report, err := moduleops.Move(ctx, moduleops.MoveDeps{Root: path.Base(), Tools: tools},
		moduleops.MoveOptions{Key: ctx.Argument(0), Group: ctx.Option("group"), Apply: ctx.OptionBool("apply")})
	return writeOpsReport(ctx, report, err)
}

// ModuleAdd is module:add.
type ModuleAdd struct{ interruptible }

func (*ModuleAdd) Signature() string { return "module:add" }
func (*ModuleAdd) Description() string {
	return "Add catalogue modules, or a module from a local folder, with the modules they require (plan unless --apply)"
}
func (*ModuleAdd) Extend() command.Extend {
	return command.Extend{Category: "starter", ArgsUsage: "[key...]", Flags: append(commonOpsFlags(),
		&command.StringFlag{Name: "from", Usage: "A module folder to copy, a starter checkout, or <git url>#<ref>; the catalogue otherwise (catalogue/ here, else the release modules.lock.json records)"},
		&command.StringFlag{Name: "group", Usage: "Group folder for the module; its default group otherwise"},
		&command.BoolFlag{Name: "with-enhancements", Usage: "Also add the modules it enhances"},
		&command.BoolFlag{Name: "migrate", Usage: "Then run migrate, tenant:migrate --all and its database seeder"},
		&command.StringFlag{Name: "profile", Usage: "Add the modules an industry profile suggests, from the catalogue, after you confirm the ticked list"},
		&command.StringFlag{Name: "variant", Usage: "With --profile: the profile variant (its default otherwise)"},
		&command.BoolFlag{Name: "accept-profile", Usage: "With --profile and --no-interaction: accept the Required and Recommended modules as ticked"},
	)}
}

func (c *ModuleAdd) Handle(ctx console.Context) error {
	defer c.start(ctx)()
	if ctx.Option("profile") != "" {
		return addProfile(ctx)
	}
	keys := ctx.Arguments()
	if len(keys) == 0 && ctx.Option("from") == "" {
		return errors.New("usage: module:add <key>... [--from <module folder|starter checkout|git url#ref>] [--group <group>] [--apply] [--migrate]")
	}
	options := moduleops.AddOptions{From: ctx.Option("from")}
	if len(keys) > 1 {
		options.Keys = keys
	} else if len(keys) == 1 {
		options.Key = keys[0]
	}
	tools, err := opsToolchain(ctx)
	if err != nil {
		return err
	}
	report, err := moduleops.Add(ctx, moduleops.AddDeps{Root: path.Base(), Tools: tools}, moduleops.AddOptions{
		Key: options.Key, Keys: options.Keys, From: options.From, Group: ctx.Option("group"), Apply: ctx.OptionBool("apply"),
		WithEnhancements: ctx.OptionBool("with-enhancements"), Migrate: ctx.OptionBool("migrate"), Today: today(),
	})
	return writeOpsReport(ctx, report, err)
}

// addProfile is module:add --profile: it shows the profile's suggestions the
// product lacks, Required and Recommended ticked and Optional unticked, and
// adds only the list the developer confirms. Without a terminal it needs
// --accept-profile, which accepts the ticked list as shown.
func addProfile(ctx console.Context) error {
	if ctx.Argument(0) != "" || ctx.Option("group") != "" {
		return errors.New("usage: module:add --profile <name> [--variant <name>] [--from <starter checkout|git url#ref>] [--apply] [--accept-profile]")
	}
	choice, err := moduleops.ChooseProfile(ctx, path.Base(), ctx.Option("from"), ctx.Option("profile"), ctx.Option("variant"))
	if err != nil {
		return err
	}
	out := ctx.Instance().Writer
	fmt.Fprintf(out, "Profile %s, variant %s.\n", choice.Profile.Key, choice.Variant)
	if len(choice.Installed) > 0 {
		fmt.Fprintf(out, "Already installed: %s.\n", strings.Join(choice.Installed, ", "))
	}
	if len(choice.Unavailable) > 0 {
		fmt.Fprintf(out, "Suggested but not in the catalogue yet: %s.\n", strings.Join(choice.Unavailable, ", "))
	}
	keys := choice.TickedKeys()
	interactive := !ctx.OptionBool("no-interaction") && terminal()
	if interactive && len(choice.Ticked)+len(choice.Optional) > 0 {
		var options []console.Choice
		for _, s := range append(slices.Clone(choice.Ticked), choice.Optional...) {
			options = append(options, console.Choice{Key: s.Key + " (" + s.Mark + ") — " + s.Reason, Value: s.Key})
		}
		if keys, err = ctx.MultiSelect("Modules to add (Space ticks, Enter confirms)", options, console.MultiSelectOption{Default: keys,
			Description: "Required and Recommended are ticked; Optional are not. Ticking a module adds what it requires."}); err != nil {
			return err
		}
	}
	if len(keys) == 0 {
		fmt.Fprintln(out, "Nothing to add.")
		return nil
	}
	fmt.Fprintf(out, "Ticked: %s.\n", strings.Join(keys, ", "))
	if ctx.OptionBool("apply") {
		switch {
		case interactive:
			if !ctx.Confirm("Add these "+strconv.Itoa(len(keys))+" modules and what they require?", console.ConfirmOption{Default: false, Affirmative: "Add", Negative: "Cancel"}) {
				return errors.New("cancelled: nothing was added")
			}
		case !ctx.OptionBool("accept-profile"):
			return errors.New("module:add --profile --apply without a terminal needs --accept-profile to accept the ticked list shown above")
		}
	}
	tools, err := opsToolchain(ctx)
	if err != nil {
		return err
	}
	report, err := moduleops.Add(ctx, moduleops.AddDeps{Root: path.Base(), Tools: tools}, moduleops.AddOptions{
		Keys: keys, Profile: true, From: ctx.Option("from"), Apply: ctx.OptionBool("apply"), Migrate: ctx.OptionBool("migrate"), Today: today(),
		ProfileLabels: catalogue.LockProfile{Key: choice.Profile.Key, Variant: choice.Variant, Labels: choice.Profile.LabelsFor(choice.Variant), Packs: choice.Profile.PackKeys(false)},
	})
	return writeOpsReport(ctx, report, err)
}

// ModuleRecover is module:recover: it rolls back a module command that was
// interrupted before it finished (see moduleops.Recover). When the tree no
// longer builds, use go run ./tools/modules module:recover instead.
type ModuleRecover struct{}

func (*ModuleRecover) Signature() string { return "module:recover" }
func (*ModuleRecover) Description() string {
	return "Roll back a module:add, module:remove or module:move that was interrupted"
}
func (*ModuleRecover) Extend() command.Extend {
	return command.Extend{Category: "starter", Flags: []command.Flag{
		&command.BoolFlag{Name: "force", Usage: "Take the generator lock and restore even when its holder cannot be proved gone, or owned files changed since (check first)"},
	}}
}
func (*ModuleRecover) Handle(ctx console.Context) error {
	notes, err := moduleops.Recover(path.Base(), ctx.OptionBool("force"))
	for _, note := range notes {
		ctx.Info(note)
	}
	if err == nil && len(notes) == 0 {
		ctx.Info("No interrupted module command was found.")
	}
	return err
}
