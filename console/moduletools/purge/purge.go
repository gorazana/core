// Package purge is module:purge: the only tool that deletes a module's data.
// It works on a removed (retired) module, or on an installed one before its
// removal. Run decides and reports; every deletion goes through a port:
// Tenancy for organisation tables, the owning modules' purge handlers for
// rows they keep about the module, core/authz and Access for permissions.
package purge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"time"

	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

// Target is what a module owns, from the live registry (installed) or from
// the retired record (removed).
type Target struct {
	Key       string
	Installed bool
	Protected bool
	// InstallationTables and TenantTables list parents before children.
	InstallationTables, TenantTables         []string
	InstallationMigrations, TenantMigrations []string
	// Leftover marks the retired record of tables and names an earlier
	// version of the installed module left: only those exact names match,
	// never the installed module's "<key>." namespace or its permissions.
	Leftover bool
	// Names are every registry name the module registered, whatever its
	// namespace: from the live registry when installed, from the retired
	// record (recorded by module:remove) when removed.
	Names []string
	// Dependents are the installed modules that require this one. Their
	// data may reference its tables, so they are purged or removed first.
	Dependents []string
	// ProvidesBackups marks the module that binds TenantBackups. Its archive
	// records are central tables of its own: a snapshot taken through it
	// would be dropped by the same purge.
	ProvidesBackups bool
}

// Options are the operator's choices.
type Options struct {
	// Leftover purges only what an earlier version of the installed module
	// left (its leftover retired record).
	Leftover   bool
	Key        string
	Apply      bool
	NoSnapshot bool
	PurgeFiles bool
	// Production is the operator's explicit --production: with
	// APP_ENV=production, --apply is refused without it. It changes nothing
	// elsewhere.
	Production bool
	// Confirm is the typed confirmation; empty asks through Dependencies.Ask.
	Confirm string
	// Actor is the platform operator a snapshot is taken for.
	Actor uint
	// AcceptUninspected names the stores that could not be opened and that
	// the operator acknowledges as holding nothing of the module.
	AcceptUninspected []string
}

// LandlordStore works on the central database.
type LandlordStore interface {
	// Rows counts the named tables that exist; an absent table has no entry.
	Rows(ctx context.Context, tables []string) (map[string]int64, error)
	// Migrations counts the recorded signatures still present.
	Migrations(ctx context.Context, signatures []string) (int64, error)
	// Drop drops the named tables, children first, and deletes the migration
	// records. It returns the tables it dropped.
	Drop(ctx context.Context, tables, signatures []string) ([]string, error)
}

// Permissions prunes one realm's permission rows and grants.
type Permissions struct {
	Prunable func(ctx context.Context, module string) (corecontracts.PermissionPrune, error)
	Prune    func(ctx context.Context, module string) (corecontracts.PermissionPrune, error)
}

// Dependencies are the ports Run works through. Optional capabilities are
// nil when their module is not installed.
type Dependencies struct {
	// Environment is app.env. In production --apply needs --production and
	// a snapshot (owner decision P1); a dry run needs neither.
	Environment string
	Target      func(key string) (Target, bool, error)
	// Leftover describes only the leftover record of an installed module.
	Leftover func(key string) (Target, bool, error)
	Landlord LandlordStore
	Tenants  tenancy.StorePurges
	// Modules retains the installed lifecycle implementations in dependency order.
	Modules []module.Module
	// LandlordPermissions is core/authz; TenantPermissions is Access's
	// installer for the organisation in scope.
	LandlordPermissions Permissions
	TenantPermissions   *Permissions
	// Backups is nil when the Backup module is not installed.
	Backups corecontracts.TenantBackups
	// Ask reads the typed confirmation; nil when prompting is impossible.
	Ask func(question string) (string, error)
	// Retire removes the completed module's retired record from the product
	// source and returns what it did, for the report.
	Retire func(key string) (string, error)
	Out    io.Writer
	Now    func() time.Time
}

// ErrIncomplete reports a purge that stopped before everything was removed.
// What was done is kept and reported; running the command again continues.
var ErrIncomplete = errors.New("the purge is incomplete")

type counted struct {
	label string
	rows  int64
	files int64
}

type tenantCounts struct {
	permissions corecontracts.PermissionPrune
	handlers    []counted
}

// planned is what the counting pass found. A snapshot-first purge deletes
// only what this pass saw.
type planned struct {
	// holding lists organisations with something to delete; cleared those
	// that were counted without error and not blocked (holding or not).
	holding []scope.TenantID
	cleared map[scope.TenantID]bool
	// failed names organisations and stores that could not be counted.
	failed []string
}

type runner struct {
	Dependencies
	options Options
	target  Target
	purge   module.PurgeRequest
	store   tenancy.StorePurge
	plan    planned
}

func (r *runner) printf(format string, args ...any) { fmt.Fprintf(r.Out, format, args...) }

func (r *runner) storeRequest() tenancy.StorePurge {
	request := r.store
	request.Tables = slices.Clone(request.Tables)
	request.Migrations = slices.Clone(request.Migrations)
	request.AcceptUninspected = slices.Clone(request.AcceptUninspected)
	return request
}

type purger struct {
	owner string
	work  module.Purger
}

// purgers uses the concrete installed descriptors, never the target's own
// lifecycle implementation or a callback reconstructed from declarations.
func (r *runner) purgers() []purger {
	var out []purger
	for _, installed := range r.Modules {
		owner := installed.Manifest().Key
		if work, ok := installed.(module.Purger); ok && owner != r.target.Key {
			out = append(out, purger{owner: owner, work: work})
		}
	}
	return out
}

func (r *runner) moduleWork(ctx context.Context, tenant scope.TenantID, apply bool) ([]counted, error) {
	var counts []counted
	var failures []error
	for _, purger := range r.purgers() {
		req := r.purge
		req.Names = slices.Clone(req.Names)
		req.Tenant, req.Apply = tenant, apply
		reports, err := purger.work.Purge(ctx, req)
		for _, report := range reports {
			counts = append(counts, counted{label: report.Label, rows: report.Rows, files: report.Files})
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", purger.owner, err))
			if tenant != 0 || !apply {
				return counts, errors.Join(failures...)
			}
		}
	}
	return counts, errors.Join(failures...)
}

func (r *runner) printCounts(counts []counted, prefix string, width int) {
	for _, item := range counts {
		if item.rows != 0 || item.files == 0 {
			r.printf("%s%-*s %d\n", prefix, width, item.label, item.rows)
		}
		if item.files != 0 {
			r.printf("%s%-*s %d%s\n", prefix, width, item.label, item.files, r.keptFiles())
		}
	}
}

// Run prints the plan and, with Apply, purges. Nothing is deleted before every
// precondition (production, snapshot, typed confirmation) has passed. A dry
// run only reads, so it is allowed everywhere, production included.
func Run(ctx context.Context, deps Dependencies, options Options) error {
	if deps.Out == nil || deps.Target == nil || deps.Landlord == nil {
		return errors.New("module:purge is not available: its dependencies are missing")
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if err := manifest.CheckKey(options.Key); err != nil {
		return err
	}
	describe := deps.Target
	if options.Leftover {
		describe = deps.Leftover
		if describe == nil {
			return errors.New("--leftover is not available here")
		}
	}
	target, found, err := describe(options.Key)
	if err != nil {
		return err
	}
	if !found && options.Leftover {
		return fmt.Errorf("%s has no leftover record of an earlier version: there is nothing recorded to purge", options.Key)
	}
	if !found {
		return fmt.Errorf("%s is neither an installed module nor a retired one: there is nothing recorded to purge", options.Key)
	}
	if target.Protected {
		return fmt.Errorf("%s is protected and cannot be purged", target.Key)
	}
	if deps.Tenants == nil {
		// With no store owner both declarations name the default connection
		// and its configured migration history (ADR-20 R3, ADR-22 R23).
		target.InstallationTables = append(slices.Clone(target.InstallationTables), target.TenantTables...)
		target.InstallationMigrations = append(slices.Clone(target.InstallationMigrations), target.TenantMigrations...)
	}
	ctx = scope.WithTenant(ctx, 0)
	r := &runner{Dependencies: deps, options: options, target: target}
	r.purge = module.PurgeRequest{Module: target.Key, Names: slices.Clone(target.Names), ExactNames: target.Leftover, Files: options.PurgeFiles}
	r.store = tenancy.StorePurge{Module: target.Key, Tables: slices.Clone(target.TenantTables), Migrations: slices.Clone(target.TenantMigrations), AcceptUninspected: slices.Clone(options.AcceptUninspected)}
	if target.Leftover {
		// The installed module still owns its permissions.
		r.LandlordPermissions, r.TenantPermissions = Permissions{}, nil
		r.printf("%s is installed: only what an earlier version left behind is purged (its retired tables and exact recorded names).\n", target.Key)
	}

	if target.ProvidesBackups {
		// Its own archive records would be dropped with it (see Target).
		r.Backups = nil
	}
	if r.plan, err = r.count(ctx); err != nil {
		return err
	}
	if !options.Apply {
		apply := "--apply"
		if isProduction(r.Environment) {
			apply = "--apply --production"
		}
		r.printf("\nDry run: nothing was changed. Run the command again with %s to delete this data.\n", apply)
		return nil
	}
	if err := r.preconditions(); err != nil {
		return err
	}
	if err := r.snapshot(ctx, r.plan.holding); err != nil {
		return err
	}
	return r.apply(ctx)
}

// count counts everything and prints the plan.
func (r *runner) count(ctx context.Context) (planned, error) {
	plan := planned{cleared: map[scope.TenantID]bool{}}
	err := r.printPlan(ctx, &plan)
	return plan, err
}

func (r *runner) printPlan(ctx context.Context, plan *planned) error {
	state := "retired"
	if r.target.Installed {
		state = "installed"
	}
	r.printf("module:purge %s (%s)\n", r.target.Key, state)

	r.printf("\nCentral database\n")
	rows, err := r.Landlord.Rows(ctx, r.target.InstallationTables)
	if err != nil {
		return err
	}
	for _, table := range r.target.InstallationTables {
		if count, present := rows[table]; present {
			r.printf("  table %-40s %d row(s)\n", table, count)
		} else {
			r.printf("  table %-40s absent\n", table)
		}
	}
	if len(r.target.InstallationTables) == 0 {
		r.printf("  no tables\n")
	}
	if len(r.target.InstallationMigrations) > 0 {
		recorded, err := r.Landlord.Migrations(ctx, r.target.InstallationMigrations)
		if err != nil {
			return err
		}
		r.printf("  %-46s %d\n", "migration records", recorded)
	}
	if r.LandlordPermissions.Prunable != nil {
		permissions, err := r.LandlordPermissions.Prunable(ctx, r.target.Key)
		if err != nil {
			return err
		}
		r.printf("  %-46s %s\n", "permissions", describePermissions(permissions))
	}
	counts, err := r.moduleWork(ctx, 0, false)
	r.printCounts(counts, "  ", 46)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrIncomplete, err)
	}

	if r.Tenants == nil {
		return nil
	}
	perTenant := map[scope.TenantID]tenantCounts{}
	report, err := r.Tenants.Inspect(ctx, r.storeRequest(), func(scoped context.Context, id scope.TenantID) error {
		counts, err := r.tenantWork(scoped, id, false)
		perTenant[id] = counts
		return err
	})
	if err != nil {
		return err
	}
	r.printf("\nOrganisations\n")
	if len(report.Tenants) == 0 {
		r.printf("  none\n")
	}
	for _, tenant := range report.Tenants {
		store := fmt.Sprintf("store %q", tenant.Connection)
		if tenant.Shared {
			store = fmt.Sprintf("shared store %q", tenant.Connection)
		}
		r.printf("  #%d %s (%s, %s)\n", tenant.Tenant, tenant.Name, tenant.Status, store)
		if tenant.Blocked != "" {
			r.printf("    blocked: %s\n", tenant.Blocked)
		}
		if tenant.Failed != nil {
			r.printf("    could not be counted: %v\n", tenant.Failed)
			plan.failed = append(plan.failed, fmt.Sprintf("organisation #%d %s", tenant.Tenant, tenant.Name))
		}
		if tenant.Blocked != "" || tenant.Failed != nil {
			r.printCounts(perTenant[tenant.Tenant].handlers, "    ", 44)
			continue
		}
		plan.cleared[tenant.Tenant] = true
		has := false
		for _, table := range r.target.TenantTables {
			if count, present := tenant.Rows[table]; present {
				r.printf("    table %-38s %d row(s)\n", table, count)
				has = has || count > 0
			}
		}
		counts := perTenant[tenant.Tenant]
		if r.TenantPermissions != nil {
			r.printf("    %-44s %s\n", "permissions", describePermissions(counts.permissions))
			has = has || counts.permissions != (corecontracts.PermissionPrune{})
		}
		r.printCounts(counts.handlers, "    ", 44)
		for _, item := range counts.handlers {
			// Files this run keeps are not a reason to take a snapshot.
			has = has || item.rows > 0 || item.files > 0 && r.options.PurgeFiles
		}
		if has {
			// Archived organisations are backed up too, as they are: the
			// snapshot does not change their status (owner decision P6).
			plan.holding = append(plan.holding, tenant.Tenant)
		}
	}
	r.printf("\nOrganisation stores\n")
	for _, store := range report.Stores {
		name := fmt.Sprintf("store %q", store.Connection)
		if store.Shared {
			name = fmt.Sprintf("shared store %q", store.Connection)
		}
		if store.Failed != nil {
			r.printf("  %s: could not be counted: %v\n", name, store.Failed)
			plan.failed = append(plan.failed, name)
			continue
		}
		if len(store.Rows) == 0 {
			r.printf("  %s: holds none of the module's tables\n", name)
			continue
		}
		for _, table := range r.target.TenantTables {
			if count, present := store.Rows[table]; present {
				note := ""
				if slices.Contains(store.Copies, table) {
					note = " (data-only copy)"
				}
				r.printf("  %s: table %s, %d row(s) of all organisations%s\n", name, table, count, note)
			}
		}
	}
	if len(report.Uninspected) > 0 {
		r.printf("  could not be opened: %s. These configured stores may still hold the module's tables, so the purge cannot complete: make them reachable, remove the profiles, or name the ones you know hold nothing with --accept-uninspected-stores=%s.\n", strings.Join(report.Uninspected, ", "), strings.Join(report.Uninspected, ","))
	}
	r.printf("\nKept: audit events, setting change history, sent notices and finished job executions.\n")
	if !r.options.PurgeFiles {
		r.printf("Kept: stored files of the module's file policies (pass --purge-files to delete them). While any remain, a removed module's retired record is kept so they can still be purged.\n")
	}
	if r.target.ProvidesBackups {
		r.printf("%s provides the backups itself: its archive records are deleted with it, so no snapshot is taken. Secure the data yourself and pass --no-snapshot.\n", r.target.Key)
	}
	if len(r.target.InstallationTables) > 0 {
		r.printf("Organisation backups do not contain the central database: back it up yourself before --apply.\n")
	}
	if r.target.Installed {
		r.printf("%s is still installed: its tables are recreated empty by the next migrate and tenant:migrate --all.\n", r.target.Key)
	}
	if len(r.target.Dependents) > 0 {
		r.printf("%s is required by the installed module(s) %s: --apply is refused until they are purged or removed.\n", r.target.Key, strings.Join(r.target.Dependents, ", "))
	}
	return nil
}

func (r *runner) keptFiles() string {
	if !r.options.PurgeFiles {
		return " (kept: pass --purge-files)"
	}
	return ""
}

func describePermissions(p corecontracts.PermissionPrune) string {
	return fmt.Sprintf("%d (%d role grant(s), %d user grant(s))", p.Permissions, p.RoleGrants, p.UserGrants)
}

// tenantWork counts or deletes the other modules' rows for the organisation
// in ctx: its permissions and grants, then each purge handler.
func (r *runner) tenantWork(ctx context.Context, tenant scope.TenantID, apply bool) (tenantCounts, error) {
	var counts tenantCounts
	if r.TenantPermissions != nil {
		work := r.TenantPermissions.Prunable
		if apply {
			work = r.TenantPermissions.Prune
		}
		permissions, err := work(ctx, r.target.Key)
		if err != nil {
			return counts, fmt.Errorf("permissions: %w", err)
		}
		counts.permissions = permissions
	}
	var err error
	counts.handlers, err = r.moduleWork(ctx, tenant, apply)
	return counts, err
}

// preconditions refuse before anything is deleted.
func (r *runner) preconditions() error {
	if isProduction(r.Environment) {
		// Owner decision P1: deliberate only, and never without a snapshot.
		if !r.options.Production {
			return errors.New("APP_ENV=production: --apply also needs --production, the typed confirmation and a snapshot of each organisation first; nothing was changed")
		}
		if r.options.NoSnapshot {
			return errors.New("--no-snapshot is refused with APP_ENV=production: a snapshot of each organisation is mandatory there; nothing was changed")
		}
		if r.target.ProvidesBackups {
			return fmt.Errorf("%s cannot be purged with APP_ENV=production: it provides the backups itself, so no snapshot can be taken first; nothing was changed", r.target.Key)
		}
		if r.Backups == nil {
			return errors.New("the Backup module is not installed, so no snapshot can be taken first, and a snapshot is mandatory with APP_ENV=production; nothing was changed")
		}
	}
	if len(r.target.Dependents) > 0 {
		return fmt.Errorf("%s is required by the installed module(s) %s: purge or remove them first; nothing was changed", r.target.Key, strings.Join(r.target.Dependents, ", "))
	}
	if !r.options.NoSnapshot {
		if r.target.ProvidesBackups {
			return fmt.Errorf("%s cannot snapshot its own purge: its archive records are deleted with it. Secure the data yourself and pass --no-snapshot; nothing was changed", r.target.Key)
		}
		if r.Backups == nil {
			return errors.New("the Backup module is not installed, so no snapshot can be taken first: secure the data yourself and pass --no-snapshot to continue; nothing was changed")
		}
		if r.options.Actor == 0 {
			return errors.New("a snapshot is taken first: pass --actor with the ID of a platform operator who may manage backups, or pass --no-snapshot; nothing was changed")
		}
	}
	if !r.options.NoSnapshot {
		// A snapshot-first purge deletes only what it could count and back up.
		if len(r.plan.failed) > 0 {
			return fmt.Errorf("%s could not be counted, so no snapshot of it can be taken: resolve that, or secure the data yourself and pass --no-snapshot; nothing was changed", strings.Join(r.plan.failed, ", "))
		}
	}
	want := "purge " + r.target.Key
	typed := r.options.Confirm
	if typed == "" {
		if r.Ask == nil {
			return fmt.Errorf("this deletes data permanently: pass --confirm=%q to confirm; nothing was changed", want)
		}
		answer, err := r.Ask(fmt.Sprintf("This deletes the data above permanently. Type %q to continue", want))
		if err != nil {
			return err
		}
		typed = answer
	}
	if strings.TrimSpace(typed) != want {
		return fmt.Errorf("the confirmation did not match %q; nothing was changed", want)
	}
	return nil
}

// snapshot backs up every organisation that holds something to delete. One
// failure stops the purge before any deletion.
func (r *runner) snapshot(ctx context.Context, organisations []scope.TenantID) error {
	if r.options.NoSnapshot {
		r.printf("\nNo snapshot was taken (--no-snapshot).\n")
		return nil
	}
	r.printf("\nSnapshots\n")
	stamp := r.Now().UTC().Format("20060102T150405")
	for _, id := range organisations {
		if scope.TenantID(uint(id)) != id {
			return fmt.Errorf("tenant %d cannot be represented by the backup port; nothing was deleted", id)
		}
		archive, err := r.Backups.Backup(ctx, r.options.Actor, uint(id), fmt.Sprintf("purge-%s-%d-%s", r.target.Key, id, stamp))
		if err != nil {
			return fmt.Errorf("the backup of organisation %d failed, so nothing was deleted: %w", id, err)
		}
		r.printf("  organisation #%d: archive %s\n", id, archive)
	}
	if len(organisations) == 0 {
		r.printf("  no organisation holds data of this module\n")
	}
	return nil
}

// apply deletes: organisations first, then the central database. It stops
// before the central database when an organisation is left, and removes the
// retired record only when everything is gone.
func (r *runner) apply(ctx context.Context) error {
	r.printf("\nPurging\n")
	var filesKept int64
	if r.Tenants != nil {
		totals := map[string]int64{}
		var permissions corecontracts.PermissionPrune
		report, err := r.Tenants.Purge(ctx, r.storeRequest(), func(scoped context.Context, id scope.TenantID) error {
			// Snapshot first: an organisation the plan did not count (it
			// was blocked or new then) has no backup from this run.
			if !r.options.NoSnapshot && !r.plan.cleared[id] {
				return errors.New("it was not counted and backed up in this run; run the command again")
			}
			counts, err := r.tenantWork(scoped, id, true)
			permissions.Permissions += counts.permissions.Permissions
			permissions.RoleGrants += counts.permissions.RoleGrants
			permissions.UserGrants += counts.permissions.UserGrants
			for _, item := range counts.handlers {
				totals[item.label] += item.rows
				if r.options.PurgeFiles {
					totals[item.label] += item.files
				} else {
					filesKept += item.files
				}
			}
			return err
		})
		if err != nil {
			return fmt.Errorf("%w: %w", ErrIncomplete, err)
		}
		var left []string
		var causes []error
		for _, tenant := range report.Tenants {
			if tenant.Blocked != "" {
				left = append(left, fmt.Sprintf("organisation #%d %s was skipped: %s", tenant.Tenant, tenant.Name, tenant.Blocked))
			}
			if tenant.Failed != nil {
				left = append(left, fmt.Sprintf("organisation #%d %s failed: %v", tenant.Tenant, tenant.Name, tenant.Failed))
				causes = append(causes, tenant.Failed)
			}
			if tenant.Blocked == "" && tenant.Failed == nil {
				var rows int64
				for _, count := range tenant.Rows {
					rows += count
				}
				r.printf("  organisation #%d %s: %d table row(s) deleted\n", tenant.Tenant, tenant.Name, rows)
			}
		}
		if r.TenantPermissions != nil {
			r.printf("  organisation permissions deleted: %s\n", describePermissions(permissions))
		}
		labels := make([]string, 0, len(totals))
		for label := range totals {
			labels = append(labels, label)
		}
		sort.Strings(labels)
		for _, label := range labels {
			r.printf("  organisation %s deleted: %d\n", label, totals[label])
		}
		var unopened []string
		for _, name := range report.Uninspected {
			if slices.Contains(r.options.AcceptUninspected, name) {
				r.printf("  store %q: not inspected, as acknowledged with --accept-uninspected-stores\n", name)
			} else {
				unopened = append(unopened, name)
			}
		}
		if len(unopened) > 0 {
			left = append(left, fmt.Sprintf("store(s) %s could not be opened and may still hold the module's tables: make them reachable or remove the profiles, or name the ones you know hold nothing with --accept-uninspected-stores=%s", strings.Join(unopened, ", "), strings.Join(unopened, ",")))
		}
		for _, store := range report.Stores {
			switch {
			case store.Failed != nil:
				left = append(left, fmt.Sprintf("store %q failed: %v", store.Connection, store.Failed))
				causes = append(causes, store.Failed)
			case len(store.Rows) != 0:
				left = append(left, fmt.Sprintf("store %q still holds rows in %s: its tables were kept", store.Connection, strings.Join(sortedKeys(store.Rows), ", ")))
			case len(store.Dropped) > 0:
				r.printf("  store %q: dropped %s\n", store.Connection, strings.Join(store.Dropped, ", "))
			}
		}
		if len(left) > 0 || !report.Complete {
			return r.incomplete(left, "The central database was not touched yet.", causes...)
		}
	}

	var left []string
	var causes []error
	counts, err := r.moduleWork(ctx, 0, true)
	for _, item := range counts {
		r.printf("  central %s deleted: %d\n", item.label, item.rows)
		if r.options.PurgeFiles {
			if item.files > 0 {
				r.printf("  central %s files deleted: %d\n", item.label, item.files)
			}
		} else {
			filesKept += item.files
		}
	}
	if err != nil {
		left = append(left, fmt.Sprintf("central cleanup failed: %v", err))
		causes = append(causes, err)
	}
	if r.LandlordPermissions.Prune != nil {
		permissions, err := r.LandlordPermissions.Prune(ctx, r.target.Key)
		if err != nil {
			left = append(left, fmt.Sprintf("central permissions failed: %v", err))
			causes = append(causes, err)
		} else {
			r.printf("  central permissions deleted: %s\n", describePermissions(permissions))
		}
	}
	if len(left) > 0 {
		return r.incomplete(left, "The central tables were kept.", causes...)
	}
	dropped, err := r.Landlord.Drop(ctx, r.target.InstallationTables, r.target.InstallationMigrations)
	if len(dropped) > 0 {
		r.printf("  central database: dropped %s\n", strings.Join(dropped, ", "))
	}
	if err != nil {
		return r.incomplete([]string{fmt.Sprintf("central tables failed: %v", err)}, "", err)
	}

	if r.target.Installed {
		r.printf("\nThe data of %s is purged. The module is still installed: remove it, or run migrate, modules:apply, tenant:migrate --all and db:seed to recreate its empty tables and permissions.\n", r.target.Key)
		return nil
	}
	r.printf("\nThe data of %s is purged.\n", r.target.Key)
	if filesKept > 0 {
		// Without its record the module's files could never be purged.
		r.printf("%d stored file(s) of its file policies were kept. The retired record of %s is kept so they stay purgeable: run the command again with --purge-files to delete them and remove the record.\n", filesKept, r.target.Key)
		return nil
	}
	if r.Retire != nil {
		message, err := r.Retire(r.target.Key)
		if err != nil {
			return fmt.Errorf("the data is purged, but the retired record could not be removed: %w", err)
		}
		r.printf("%s\n", message)
	}
	return nil
}

func (r *runner) incomplete(left []string, note string, causes ...error) error {
	r.printf("\nThe purge is incomplete. What was deleted stays deleted; the rest is untouched.\n")
	for _, line := range left {
		r.printf("  - %s\n", line)
	}
	if note != "" {
		r.printf("%s\n", note)
	}
	if !r.target.Installed {
		r.printf("The retired record of %s is kept. ", r.target.Key)
	}
	r.printf("Resolve the points above and run the same command again.\n")
	return errors.Join(append([]error{ErrIncomplete}, causes...)...)
}

// isProduction reports whether app.env names the production environment.
func isProduction(environment string) bool {
	return strings.EqualFold(strings.TrimSpace(environment), "production")
}

func sortedKeys(m map[string]int64) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
