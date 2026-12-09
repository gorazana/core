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
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/support/path"

	"github.com/gorazana/core/authz"
	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/console/moduletools/moduleops"
	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
)

// ModuleOpsCommands are module:add, module:remove, module:move,
// module:update and module:docs, which change the product source and so
// print a plan unless --apply is given, module:recover, and the source
// inspections module:status and module:diff. None is on the production
// command allowlist (commands_filter.go): a deployed binary has no source.
func ModuleOpsCommands(app foundation.Application) []console.Command {
	return []console.Command{&ModuleAdd{}, &ModuleRemove{App: app}, &ModuleMove{}, &ModuleRecover{},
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
type ModuleRemove struct {
	interruptible
	App foundation.Application
}

func (*ModuleRemove) Signature() string { return "module:remove" }
func (*ModuleRemove) Description() string {
	return "Remove an installed module, keeping or deleting its data (plan unless --apply)"
}
func (*ModuleRemove) Extend() command.Extend {
	return command.Extend{Category: "starter", ArgsUsage: "<key>", Flags: append(commonOpsFlags(),
		&command.BoolFlag{Name: "cascade", Usage: "Also remove the modules that require it, dependents first"},
		&command.BoolFlag{Name: "keep-data", Usage: "Keep the module's tables and record them as retired"},
		&command.BoolFlag{Name: "purge-data", Usage: "Delete the module's data with module:purge once it is removed"},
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
	deps := moduleops.RemoveDeps{Root: path.Base(), Tools: tools, ForgetApplied: c.forgetApplied}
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
	return "Add explicitly selected catalogue modules or a local module folder (plan unless --apply)"
}
func (*ModuleAdd) Extend() command.Extend {
	return command.Extend{Category: "starter", ArgsUsage: "[key...]", Flags: append(commonOpsFlags(),
		&command.StringFlag{Name: "from", Usage: "A module folder to copy, a starter checkout, or <git url>#<ref>; the catalogue otherwise (catalogue/ here, else the release modules.lock.json records)"},
		&command.StringFlag{Name: "group", Usage: "Group folder for each added module; modules/<key> otherwise"},
		&command.BoolFlag{Name: "migrate", Usage: "Then run migrate, migrate:scoped and its database seeder"},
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
		Migrate: ctx.OptionBool("migrate"), Today: today(),
	})
	return writeOpsReport(ctx, report, err)
}

// addProfile is module:add --profile: it shows the profile's suggestions the
// product lacks, Required and Recommended ticked and Optional unticked, and
// adds only the list the developer confirms. Without a terminal it needs
// --accept-profile, which accepts the ticked list as shown.
func addProfile(ctx console.Context) error {
	if ctx.Argument(0) != "" {
		return errors.New("usage: module:add --profile <name> [--variant <name>] [--from <starter checkout|git url#ref>] [--group <group>] [--apply] [--accept-profile]")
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
			if !ctx.Confirm("Add these "+strconv.Itoa(len(keys))+" selected modules?", console.ConfirmOption{Default: false, Affirmative: "Add", Negative: "Cancel"}) {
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
		Keys: keys, Group: ctx.Option("group"), Profile: true, From: ctx.Option("from"), Apply: ctx.OptionBool("apply"), Migrate: ctx.OptionBool("migrate"), Today: today(),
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

// ModulesApply applies installed modules' lifecycle hooks after migrations.
type ModulesApply struct{ App foundation.Application }

func (*ModulesApply) Signature() string   { return "modules:apply" }
func (*ModulesApply) Description() string { return "Apply installed module lifecycle hooks" }
func (*ModulesApply) Extend() command.Extend {
	return command.Extend{Category: "modules", Flags: []command.Flag{
		&command.StringFlag{Name: "installed", Usage: "Comma-separated keys of newly installed modules"},
	}}
}

func (c *ModulesApply) Handle(ctx console.Context) error {
	registry, err := module.Of(c.App)
	if err != nil {
		return err
	}
	if err := registry.Err(); err != nil {
		return err
	}
	selected := map[string]bool{}
	if keys := ctx.Option("installed"); keys != "" {
		for _, key := range strings.Split(keys, ",") {
			if _, ok := registry.Module(key); !ok {
				return errs.New(errs.Invalid, "core.module.invalid_module", "module is not installed")
			}
			selected[key] = true
		}
	}
	modules := registry.Modules()
	store := database.SafeOrm(c.App.MakeOrm())
	if err := pruneAppliedModuleVersions(ctx, modules, store); err != nil {
		return err
	}
	// Scoped stores first: the catalogues and hooks below may write to them
	// (ADR-23 R48).
	migrated, err := migrateScopedStores(ctx, c.App)
	for _, store := range migrated {
		ctx.Info("Migrated store " + storeName(store))
	}
	if err != nil {
		return err
	}
	if err := authz.SyncCatalogues(ctx, c.App); err != nil {
		if failure := errs.From(err); failure.Code == "core.security.catalogue_tenants_skipped" {
			ctx.Error("Permission catalogues not synced for tenant(s) " + failure.Params["tenants"] + " (not enterable); run modules:apply again once they can be entered")
		}
		return err
	}
	return applyModuleVersions(ctx, modules, selected, store)
}

func pruneAppliedModuleVersions(ctx context.Context, modules []module.Module, store orm.Orm) error {
	keys := make([]string, 0, len(modules))
	for _, installed := range modules {
		keys = append(keys, installed.Manifest().Key)
	}
	if len(keys) == 0 {
		return errs.New(errs.Invalid, "core.module.invalid_module", "no installed modules")
	}
	_, err := store.WithContext(ctx).Query().Exec("DELETE FROM core_module_versions WHERE module NOT IN ?", keys)
	return err
}

type appliedModuleVersion struct{ Version string }

func applyModuleVersions(ctx context.Context, modules []module.Module, selected map[string]bool, store orm.Orm) error {
	for _, installed := range modules {
		if err := ctx.Err(); err != nil {
			return err
		}
		metadata := installed.Manifest()
		target, err := module.ParseVersion(metadata.Version)
		if err != nil {
			return err
		}
		var rows []appliedModuleVersion
		if err := store.WithContext(ctx).Query().Table("core_module_versions").Where("module = ?", metadata.Key).Limit(1).Get(&rows); err != nil {
			return err
		}
		from := module.Version{}
		if len(rows) != 0 {
			from, err = module.ParseVersion(rows[0].Version)
			if err != nil {
				return err
			}
			switch from.Compare(target) {
			case 1:
				failure := errs.New(errs.Invalid, "core.module.downgrade", "")
				failure.Params = map[string]string{"module": metadata.Key, "from": from.String(), "to": target.String()}
				return failure
			case 0:
				// An earlier attempt already completed this module.
				continue
			}
		}
		if selected[metadata.Key] {
			if hook, ok := installed.(module.Installer); ok {
				if err := hook.Install(ctx); err != nil {
					return err
				}
			}
		} else if hook, ok := installed.(module.Upgrader); ok {
			if err := hook.Upgrade(ctx, from, target); err != nil {
				return err
			}
		}
		// Each successful hook is followed by one statement. A retry reads only completed records.
		query := store.WithContext(ctx).Query()
		applied := time.Now().UTC()
		if len(rows) == 0 {
			if _, err := query.Exec("INSERT INTO core_module_versions (module, version, applied_at) VALUES (?, ?, ?)", metadata.Key, target.String(), applied); err != nil {
				return err
			}
		} else {
			if _, err := query.Exec("UPDATE core_module_versions SET version = ?, applied_at = ? WHERE module = ?", target.String(), applied, metadata.Key); err != nil {
				return err
			}
		}
	}
	return nil
}

// forgetApplied removes the applied-version rows only after source verification.
// A never-migrated installation has no table and therefore no rows to forget.
func (c *ModuleRemove) forgetApplied(ctx context.Context, keys []string) error {
	if !c.App.MakeSchema().HasTable("core_module_versions") {
		return nil
	}
	query := database.SafeOrm(c.App.MakeOrm()).WithContext(ctx).Query()
	_, err := query.Exec("DELETE FROM core_module_versions WHERE module IN ?", keys)
	return err
}

// MigrateScoped is migrate:scoped (ADR-23 R48, R60.8, R61.5): it walks every
// tenant (Stores.After and Stores.Locate, without Tenants.Enter, so the
// stores of suspended and archived tenants are migrated too), runs
// database.MigrateScoped once per
// distinct store (connection and prefix) and continues past a failing store.
// A tenant that is moving or restoring is skipped; any skipped or failed
// tenant or store fails the command. It is allowed in production.
type MigrateScoped struct{ App foundation.Application }

func (*MigrateScoped) Signature() string { return "migrate:scoped" }
func (*MigrateScoped) Description() string {
	return "Apply the scoped migrations to every tenant store"
}
func (*MigrateScoped) Extend() command.Extend { return command.Extend{Category: "migrate"} }

func (c *MigrateScoped) Handle(ctx console.Context) error {
	migrated, err := migrateScopedStores(ctx, c.App)
	for _, store := range migrated {
		ctx.Info("Migrated store " + storeName(store))
	}
	return err
}

// migrateScopedStores migrates every store a tenant uses, each once, and
// returns those that succeeded. It walks Stores.After, never Tenants.After,
// and never enters a tenant: Locate answers for every existing tenant,
// archived ones included. A tenant deleted after After (NotFound) is ignored;
// a busy tenant (Unavailable) is reported as
// core.database.scoped_migration_skipped, any other Locate error as
// core.database.store_unavailable. A store that fails does not stop the
// others. The returned error joins every skip and failure, so a later run
// completes the set.
func migrateScopedStores(ctx context.Context, app foundation.Application) ([]tenancy.Store, error) {
	stores, err := database.StoresOf(app)
	if err != nil {
		return nil, err
	}
	var problems []error
	var distinct []tenancy.Store
	seen := map[tenancy.Store]bool{}
	for after := scope.TenantID(0); ; {
		page, err := stores.After(ctx, after, 100)
		if err != nil {
			return nil, err
		}
		for _, id := range page {
			store, err := stores.Locate(ctx, id)
			switch kind := errs.KindOf(err); {
			case err == nil:
				if !seen[store] {
					seen[store] = true
					distinct = append(distinct, store)
				}
			case kind == errs.NotFound:
			case kind == errs.Unavailable:
				skipped := errs.Wrap(err, errs.Unavailable, "core.database.scoped_migration_skipped")
				skipped.Params = map[string]string{"tenant": fmt.Sprint(id)}
				problems = append(problems, fmt.Errorf("tenant %d busy; run again after the operation: %w", id, skipped))
			default:
				failure := errs.Wrap(err, kind, "core.database.store_unavailable")
				failure.Params = map[string]string{"tenant": fmt.Sprint(id)}
				problems = append(problems, fmt.Errorf("tenant %d: %w", id, failure))
			}
		}
		if len(page) < 100 {
			break
		}
		after = page[len(page)-1]
	}
	var migrated []tenancy.Store
	for _, store := range distinct {
		if err := database.MigrateScoped(ctx, app, store); err != nil {
			problems = append(problems, fmt.Errorf("store %s: %w", storeName(store), err))
			continue
		}
		migrated = append(migrated, store)
	}
	return migrated, errors.Join(problems...)
}

func storeName(store tenancy.Store) string {
	if store.Prefix == "" {
		return store.Connection
	}
	return store.Connection + " (prefix " + store.Prefix + ")"
}
