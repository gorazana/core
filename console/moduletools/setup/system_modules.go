package setup

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	modulecatalogue "github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/console/moduletools/moduleops"
)

// ModuleCatalogue reads the installed modules, the modules of catalogue/
// and the profiles.
func (s System) ModuleCatalogue() (ModuleCatalogue, error) {
	return ReadModuleCatalogue(s.Root)
}

// ReadModuleCatalogue is ModuleCatalogue for any checkout: its installed
// non-base modules, then the catalogue/ modules it does not have installed.
func ReadModuleCatalogue(root string) (ModuleCatalogue, error) {
	inventory, err := modulecatalogue.ReadInventory(root)
	if err != nil {
		return ModuleCatalogue{}, err
	}
	var c ModuleCatalogue
	var keys []string
	offered := map[string]bool{}
	offer := func(entry modulecatalogue.InventoryEntry, installed bool) {
		if entry.Manifest == nil || base(entry.Key) || offered[entry.Key] {
			return
		}
		offered[entry.Key] = true
		m := entry.Manifest
		c.Offers = append(c.Offers, ModuleOffer{Key: m.Key, Title: m.Title, Summary: m.Summary, Area: m.Area, Installed: installed, Group: entry.Group,
			DefaultGroup: m.DefaultGroup, Requires: slices.Clone(m.Requires.Modules), Demo: slices.Clone(m.Seeders.Demo)})
	}
	for _, entry := range inventory.Installed {
		keys = append(keys, entry.Key)
		offer(entry, true)
	}
	for _, entry := range inventory.Available {
		offer(entry, false)
	}
	c.Base = BaseKeys(keys)
	if c.Profiles, err = modulecatalogue.ReadProfiles(root); err != nil {
		return ModuleCatalogue{}, err
	}
	return c, nil
}

// apply runs the module step: module:add copies the ticked catalogue
// modules in (with what they require), then Prune removes the unticked
// installed ones, moves the others and records the profile. Each is one
// rollback-safe session; a failure after the rename restores the tree.
func (s System) apply(ctx context.Context, plan ModulePlan, apply bool) ([]*moduleops.Report, error) {
	return ApplyModulePlan(ctx, s.Root, plan, apply, moduleTools{s}, s.regenerate, s.verifyModules)
}

// ApplyModulePlan is the module step for any checkout; regenerate and verify
// are Prune's ports, tools module:add's.
func ApplyModulePlan(ctx context.Context, root string, plan ModulePlan, apply bool, tools moduleops.Toolchain,
	regenerate, verify func(context.Context, string) error) ([]*moduleops.Report, error) {
	var reports []*moduleops.Report
	add, moves := addedMoves(plan)
	if len(plan.Add) > 0 {
		report, err := moduleops.Add(ctx, moduleops.AddDeps{Root: root, Tools: tools}, moduleops.AddOptions{
			Keys: plan.Add, Groups: add, Apply: apply, Today: time.Now().Format(time.DateOnly)})
		reports = append(reports, report)
		if err != nil {
			return reports, err
		}
	}
	if len(plan.Remove) > 0 || len(moves) > 0 || plan.Profile.Key != "" {
		report, err := moduleops.Prune(ctx, moduleops.PruneDeps{Root: root, Regenerate: regenerate, Verify: verify},
			moduleops.PruneOptions{Remove: plan.Remove, Moves: moves, Profile: plan.Profile, Apply: apply})
		reports = append(reports, report)
		if err != nil {
			return reports, err
		}
	}
	return reports, nil
}

// addedMoves splits the plan's group choices: those of modules the step
// adds, and those of installed modules Prune moves.
func addedMoves(plan ModulePlan) (added, moved map[string]string) {
	added, moved = map[string]string{}, map[string]string{}
	for key, group := range plan.Moves {
		if slices.Contains(plan.Add, key) {
			added[key] = group
		} else {
			moved[key] = group
		}
	}
	return added, moved
}

// moduleTools is module:add's toolchain inside starter:init, which runs
// before npm ci: discovery and glyphs from the plain Node scripts, then a
// Go build. The product's full checks follow in the wizard's own steps.
type moduleTools struct{ s System }

func (t moduleTools) Types(ctx context.Context, root string) error { return t.s.regenerate(ctx, root) }
func (t moduleTools) Verify(ctx context.Context, root string, _ []string) error {
	return t.s.verifyModules(ctx, root)
}
func (moduleTools) Artisan(context.Context, string, ...string) error {
	return errors.New("starter:init runs migrate and the seeders in its own steps")
}

// CheckModules runs module:check's manifest stage on the kept selection,
// then the module step's own placement and closure checks, writing nothing.
func (s System) CheckModules(plan ModulePlan) []string {
	return CheckModuleSelection(s.Root, plan)
}

// CheckModuleSelection is CheckModules for any checkout.
func CheckModuleSelection(root string, plan ModulePlan) []string {
	inventory, err := modulecatalogue.ReadInventory(root)
	if err != nil {
		return []string{err.Error()}
	}
	if inventory.Lock == nil && !plan.Changes() {
		return nil // a tree without module metadata keeps what it has
	}
	var manifests []modulecatalogue.Manifest
	kept := map[string]bool{}
	for _, entry := range slices.Concat(inventory.Installed, inventory.Available) {
		if entry.Manifest != nil && !kept[entry.Key] && (base(entry.Key) || slices.Contains(plan.Keep, entry.Key)) {
			kept[entry.Key] = true
			manifests = append(manifests, *entry.Manifest)
		}
	}
	options, diagnostics := modulecatalogue.SourceCheckOptions(root)
	diagnostics = append(diagnostics, modulecatalogue.CheckManifests(manifests, options)...)
	var problems []string
	for _, d := range diagnostics {
		problems = append(problems, strings.TrimSpace(fmt.Sprintf("%s %s: %s", d.Code, d.Module, d.Message)))
	}
	if !plan.Changes() {
		return problems
	}
	noop := func(context.Context, string) error { return nil }
	if _, err := ApplyModulePlan(context.Background(), root, plan, false, planOnly{}, noop, noop); err != nil {
		problems = append(problems, err.Error())
	}
	return problems
}

// planOnly is the toolchain of a plan that writes nothing.
type planOnly struct{}

func (planOnly) Types(context.Context, string) error              { return nil }
func (planOnly) Verify(context.Context, string, []string) error   { return nil }
func (planOnly) Artisan(context.Context, string, ...string) error { return nil }

// PlanModules describes the module step without writing.
func (s System) PlanModules(plan ModulePlan) ([]string, error) {
	reports, err := s.apply(context.Background(), plan, false)
	if err != nil {
		return nil, err
	}
	var lines []string
	for _, report := range reports {
		lines = append(lines, report.Steps...)
		lines = append(lines, report.Warnings...)
	}
	return lines, nil
}

// ApplyModules checks that the database was never migrated, then adds the
// ticked catalogue modules, removes and moves installed ones and records
// the profile. The check is a backstop: CheckModuleDatabase runs it before
// the rename.
func (s System) ApplyModules(ctx context.Context, plan ModulePlan) error {
	if err := s.CheckModuleDatabase(ctx, plan); err != nil {
		return err
	}
	if _, err := s.apply(ctx, plan, true); err != nil {
		return err
	}
	return ClearIntent(s.Root)
}

// CheckModuleDatabase refuses a plan that removes modules when the database
// the application will use already holds the landlord migrations table, or
// cannot be determined. It writes nothing.
func (s System) CheckModuleDatabase(ctx context.Context, plan ModulePlan) error {
	if len(plan.Remove) == 0 {
		return nil
	}
	db, err := ResolveDatabase(s.Root, plan.DBValues)
	if err != nil {
		return err
	}
	return s.databaseUnused(ctx, db)
}

// ResolveDatabase returns the landlord database as the application resolves
// it (config/database.go through Goravel's config): the process environment
// first, then values (the wizard's answers; nil reads .env), then the
// configuration defaults.
func ResolveDatabase(root string, values map[string]string) (Database, error) {
	if values == nil {
		read, err := (EnvFile{Path: filepath.Join(root, ".env")}).Read()
		if err != nil {
			return Database{}, fmt.Errorf("read .env to find the database: %w", err)
		}
		values = read
	}
	get := func(key, fallback string) string {
		if v, ok := os.LookupEnv(key); ok {
			return v
		}
		if v, ok := values[key]; ok {
			return v
		}
		return fallback
	}
	switch driver := get("DB_CONNECTION", "sqlite"); driver {
	case "sqlite":
		return Database{Driver: "sqlite", Path: get("DB_DATABASE", "storage/database.sqlite")}, nil
	case "postgres":
		db := Database{Driver: "postgres", Host: get("DB_HOST", ""), Port: get("DB_PORT", "5432"), Name: get("DB_DATABASE", ""),
			User: get("DB_USERNAME", ""), Password: get("DB_PASSWORD", ""), Schema: get("DB_SCHEMA", "public"), SSLMode: get("DB_SSLMODE", "disable")}
		if db.Host == "" || db.Name == "" {
			return Database{}, fmt.Errorf("%s", text("mod.db.unknown", "PostgreSQL without DB_HOST or DB_DATABASE"))
		}
		return db, nil
	default:
		return Database{}, fmt.Errorf("%s", text("mod.db.unknown", "DB_CONNECTION="+driver))
	}
}

// regenerate rewrites discovery and the glyph stylesheet. Both are plain
// Node scripts: they need no installed npm dependencies.
func (s System) regenerate(ctx context.Context, root string) error {
	if err := s.sync(); err != nil {
		return err
	}
	return s.Run(ctx, Command{Args: []string{"node", "scripts/glyphs.mjs"}})
}

// verifyModules compiles the remaining tree; a failure rolls the step back.
func (s System) verifyModules(ctx context.Context, root string) error {
	return s.Run(ctx, Command{Args: []string{"go", "build", "./..."}})
}

// databaseUnused refuses when the chosen database already holds the
// landlord migrations table: removing modules then needs module:remove,
// which records or purges their data.
func (s System) databaseUnused(ctx context.Context, db Database) error {
	if db.Driver == "postgres" {
		ctx, cancel := context.WithTimeout(ctx, s.timeout())
		defer cancel()
		mode := db.SSLMode
		if mode == "" {
			mode = "disable"
		}
		dsn := url.URL{Scheme: "postgres", User: url.UserPassword(db.User, db.Password), Host: net.JoinHostPort(db.Host, db.Port), Path: "/" + db.Name,
			RawQuery: url.Values{"sslmode": {mode}, "connect_timeout": {"5"}}.Encode()}
		conn, err := pgx.Connect(ctx, dsn.String())
		if err != nil {
			return fmt.Errorf("check that the database was never migrated: %w", friendly(err))
		}
		defer conn.Close(context.Background())
		schema := db.Schema
		if schema == "" {
			schema = "public"
		}
		var found *string
		// The landlord migrations table (config/database.go) in DB_SCHEMA.
		if err := conn.QueryRow(ctx, "select to_regclass(quote_ident($1) || '.migrations')::text", schema).Scan(&found); err != nil {
			return err
		}
		if found != nil {
			return fmt.Errorf("%s", text("mod.db.used", "PostgreSQL "+db.Name+" ("+schema+")"))
		}
		return nil
	}
	path := db.Path
	if path == "" {
		path = "storage/database.sqlite"
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.Root, path)
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) || err == nil && info.Size() == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("%s", text("mod.db.used", "SQLite "+db.Path))
}

// RestoreTree undoes the rename and the cleanup of this run: the tree was
// clean when the rename started (Init refuses a dirty tree), so Git's HEAD
// is exactly what it was. Ignored files (.env, node_modules) are kept.
func (s System) RestoreTree(ctx context.Context) error {
	if err := RestoreFromGit(ctx, s.Root); err != nil {
		return err
	}
	return ClearIntent(s.Root)
}

// SaveRun records the run before the rename (RunRecord): its module plan,
// so a run that stops after the rename can be completed, and the untracked
// files an undo must keep. It lives in storage/ (ignored by Git).
func (s System) SaveRun(oldModule, newModule string, plan *ModulePlan) error {
	return SaveRun(s.Root, oldModule, newModule, plan)
}

// ClearIntent removes the run record.
func (s System) ClearIntent() error { return ClearIntent(s.Root) }

// LoadIntent returns a recorded module plan, or nil.
func (s System) LoadIntent() (*ModulePlan, error) { return LoadIntent(s.Root) }

// rebuildPrefix is how an artisan command compiles the current tree.
var rebuildPrefix = []string{"go", "run", ".", "artisan"}
