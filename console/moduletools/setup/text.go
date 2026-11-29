package setup

import (
	"fmt"
	"strings"
)

// Wizard text. starter:init is a developer console tool, so its text is
// English only and lives here, in one place. Lines stay under 76 columns so
// the wizard reads well on an 80-column terminal; text() panics on a missing
// key, which the tests exercise for every key the wizard uses.
var catalogue = map[string]string{
	"banner.title":    "Enterprise Starter %s · installation wizard",
	"banner.subtitle": "Names your product, writes .env and prepares the databases.",
	"banner.dry":      "Dry run: every question and check, nothing is written.",
	"banner.keys":     "Press Enter to accept a default; Ctrl+C cancels at any time.",

	"step.preflight":   "Preflight checks",
	"step.identity":    "Product identity",
	"step.modules":     "Modules",
	"step.environment": "Environment",
	"step.admin":       "First administrator",
	"step.review":      "Review",
	"step.apply":       "Apply",
	"step.dry":         "Plan (dry run)",
	"step.done":        "Done",

	"pre.go":            "Go %s (go.mod needs %s)",
	"pre.go.fix":        "Install Go %s or newer from https://go.dev/dl/, or set GOTOOLCHAIN=auto.",
	"pre.node":          "Node.js %s",
	"pre.node.missing":  "Node.js not found",
	"pre.node.fix":      "Install Node.js 20 or newer (https://nodejs.org/); the frontend build needs it.",
	"pre.npm":           "npm %s",
	"pre.npm.missing":   "npm not found",
	"pre.npm.fix":       "npm ships with Node.js; reinstall Node.js 20 or newer.",
	"pre.tygo":          "tygo (TypeScript types from the Go page props)",
	"pre.tygo.missing":  "tygo not found (needed only to build the frontend)",
	"pre.tygo.fix":      "go install github.com/gzuidhof/tygo@v0.2.21",
	"pre.git.clean":     "Git working tree is clean",
	"pre.git.dirty":     "Git working tree has uncommitted changes",
	"pre.git.fix":       "The rename needs a clean tree: commit or stash (git status).",
	"pre.git.renamed":   "Already renamed to %s; the rename will be skipped",
	"pre.git.missing":   "Not a Git checkout",
	"pre.git.missfix":   "Run the wizard in a clone of the starter (git clone …).",
	"pre.env":           ".env exists",
	"pre.env.missing":   ".env does not exist yet",
	"pre.env.fix":       "It is created from .env.example (git-ignored, mode 0600).",
	"pre.key":           "APP_KEY is set",
	"pre.key.missing":   "APP_KEY is empty",
	"pre.key.fix":       "A random 32-character key is generated into .env.",
	"pre.create":        "Create .env from .env.example and generate APP_KEY now?",
	"pre.create.desc":   "Every artisan command needs the key. Secrets stay in .env only.",
	"pre.created":       ".env created (mode 0600) with a new APP_KEY.",
	"pre.later":         ".env will be created when the settings are applied.",
	"pre.dry":           "Dry run: .env would be created from .env.example.",
	"pre.continue":      "Some checks failed. Continue anyway?",
	"pre.continue.desc": "You can fix them now and re-run the wizard; nothing has changed.",

	"id.name":          "Product name",
	"id.name.desc":     "Shown to people in titles, e-mails and the browser tab.",
	"id.slug":          "Slug",
	"id.slug.desc":     "Lowercase identifier for package names, e.g. hotelhub.",
	"id.module":        "Go module path",
	"id.module.desc":   "Usually your repository path, e.g. github.com/acme/hotelhub.",
	"id.label":         "Word for one tenant",
	"id.label.desc":    "A customer organisation: Hotel, School, Company, Tenant…",
	"id.plural":        "Word for several tenants",
	"id.plural.desc":   "Plural of the word above: Hotels, Schools, Companies…",
	"env.url":          "Application URL",
	"env.url.desc":     "Where people reach the platform (landlord) pages.",
	"env.domains":      "Landlord domains",
	"env.domains.desc": "Comma-separated hosts that serve the platform, not a tenant.",
	"env.db":           "Database",
	"env.db.desc":      "SQLite needs no server; PostgreSQL suits shared deployments.",
	"env.db.sqlite":    "SQLite (default, a file in storage/)",
	"env.db.postgres":  "PostgreSQL",
	"env.db.path":      "SQLite database file",
	"env.db.path.desc": "Relative to the project root; created on first migration.",
	"env.pg.host":      "PostgreSQL host",
	"env.pg.port":      "PostgreSQL port",
	"env.pg.name":      "Database name",
	"env.pg.name.desc": "Use a dedicated, empty database, e.g. %s (offered to be created if missing), not postgres.",
	"env.pg.user":      "Database user",
	"env.pg.user.desc": "A PostgreSQL role that can log in; on a Mac often your login name.",
	"env.pg.password":  "Database password",
	"env.pg.pass.desc": "Stored in .env only and never shown again.",
	"env.keep":         "Leave empty to keep the password entered before.",
	"env.pg.test":      "Testing the PostgreSQL connection",
	"env.pg.ok":        "Connected to PostgreSQL as %s: database %s on %s:%s.",
	"env.pg.fail":      "Could not connect to PostgreSQL as %s (database %s on %s:%s).",
	"env.session":      "Session store",
	"env.session.desc": "Where signed-in sessions live.",
	"env.s.file":       "File (default, one server)",
	"env.s.database":   "Database (several servers sharing the database)",
	"env.s.redis":      "Redis (several servers)",
	"env.cache":        "Cache store",
	"env.cache.desc":   "Rate limits and maintenance mode; Redis shares them.",
	"env.c.memory":     "Memory (default, per process)",
	"env.c.redis":      "Redis (shared between servers)",
	"env.redis.host":   "Redis host",
	"env.redis.port":   "Redis port",
	"env.redis.test":   "Testing the Redis connection",
	"env.redis.ok":     "✓ Redis answered.",
	"env.redis.auth":   "Redis needs a password; set REDIS_PASSWORD in .env afterwards.",
	"env.mail":         "Mail",
	"env.mail.desc":    "The log transport writes e-mails to the application log.",
	"env.m.log":        "Log (default, for development)",
	"env.m.smtp":       "SMTP server",
	"env.smtp.host":    "SMTP host",
	"env.smtp.port":    "SMTP port",
	"env.smtp.pdesc":   "587 for STARTTLS, 465 for implicit TLS.",
	"env.smtp.user":    "SMTP user (optional)",
	"env.smtp.pass":    "SMTP password (optional)",
	"env.smtp.from":    "Sender address",
	"env.smtp.fname":   "Sender name",
	"env.smtp.ask":     "Test the SMTP connection now?",
	"env.smtp.askd":    "Reads the server greeting only; no e-mail is sent.",
	"env.smtp.test":    "Reading the SMTP greeting",
	"env.smtp.ok":      "✓ The SMTP server answered.",
	"env.fail":         "✗ %s",
	"env.retry":        "What now?",
	"env.retry.desc":   "The settings are kept unless you change them.",
	"env.r.again":      "Try again",
	"env.r.edit":       "Change the settings",
	"env.r.skip":       "Keep these settings without a successful test",
	"env.skipped":      "Test skipped; check the settings before you apply.",

	"adm.name":        "Administrator name",
	"adm.email":       "Administrator e-mail",
	"adm.email.desc":  "Used to sign in to the platform pages.",
	"adm.pass":        "Password",
	"adm.pass.desc":   "At least 8 characters and at most 72 bytes; never shown.",
	"adm.confirm":     "Confirm the password",
	"adm.mismatch":    "The passwords do not match; enter them again.",
	"rev.identity":    "Product identity",
	"rev.environment": "Environment",
	"rev.admin":       "First administrator",
	"rev.name":        "Product name",
	"rev.slug":        "Slug",
	"rev.module":      "Go module",
	"rev.labels":      "Tenant label",
	"rev.url":         "Application URL",
	"rev.domains":     "Landlord domains",
	"rev.db":          "Database",
	"rev.session":     "Sessions",
	"rev.cache":       "Cache",
	"rev.redis":       "Redis",
	"rev.mail":        "Mail",
	"rev.adm.name":    "Name",
	"rev.adm.email":   "E-mail",
	"rev.adm.pass":    "Password",
	"rev.modules":     "Modules",
	"rev.mod.base":    "Always installed",
	"rev.mod.profile": "Profile",
	"rev.mod.kept":    "Modules",
	"rev.mod.removed": "Not installed",
	"rev.mod.moves":   "Group changes",
	"rev.mod.labels":  "Labels and packs",
	"rev.mod.lp":      "%d label values, %d content packs (applied as their modules are installed)",
	"rev.mod.none":    "none",
	"rev.mod.check":   "module:check passed for this selection.",
	"rev.mod.fail":    "module:check refuses this selection; change the modules:",
	"rev.back.mod":    "Change the modules",
	"rev.question":    "Apply these settings?",
	"rev.desc":        "A dry run shows every change without writing anything.",
	"rev.apply":       "Apply",
	"rev.dry":         "Dry run only (change nothing)",
	"rev.back.id":     "Change the product identity",
	"rev.back.env":    "Change the environment",
	"rev.back.adm":    "Change the administrator",
	"rev.cancel":      "Cancel without changes",
	"rev.cancelled":   "Cancelled. Nothing was changed.",

	"app.build":        "Install and build the frontend (npm ci, npm run types, npm run build)?",
	"app.build.desc":   "Needed before the server can render pages.",
	"app.tenant":       "Create the first %s now?",
	"app.tenant.desc":  "You can also create it later from the platform pages.",
	"app.t.name":       "%s name",
	"app.t.domain":     "%s domain",
	"app.t.ddesc":      "A host that serves this %s; *.localhost works locally.",
	"app.t.taken":      "The domain must differ from the landlord domains.",
	"app.rename":       "Rename the product (module, names, labels)",
	"app.renamed":      "Rename skipped: the tree is already %s",
	"app.cleanup":      "Remove starter-only files (plan history, examples, load tooling)",
	"app.cleanup.kept": "Starter-only files kept (--keep-starter-files)",
	"app.cleanup.none": "Starter-only files already removed",
	"app.modules":      "Apply the module selection (remove, regroup, record the profile)",
	"app.modules.none": "Module selection unchanged: nothing to remove or move",
	"app.demo":         "Seed demo data (%s)",
	"app.env":          "Write .env (mode 0600)",
	"app.npm.ci":       "Install frontend dependencies",
	"app.npm.types":    "Regenerate the page types and routes of the installed modules",
	"app.npm.build":    "Build the frontend",
	"app.migrate":      "Run landlord migrations",
	"app.seed":         "Seed permissions, roles and the administrator",
	"app.forget":       "Remove the administrator password from .env",
	"app.tmigrate":     "Migrate tenant stores",
	"app.tcreate":      "Create the first %s",
	"app.failed":       "Stopped: %s failed.",
	"app.error":        "What the command said (last lines):",
	"app.log":          "Full output: %s",
	"app.todo":         "Not run yet: %s.",
	"app.rerun":        "Fix the cause, then run the wizard again; it skips what is done:",
	"app.rerun.step":   "or run only the failed step:",
	"app.cmd.wizard":   "go run . artisan starter:init",

	"dry.rename":       "Would rewrite %d tracked files (module %s → %s):",
	"dry.more":         "… and %d more",
	"dry.renamed":      "Would skip the rename: the tree is already %s.",
	"dry.cleanup":      "Would remove %d starter-only paths (core/console/moduletools/setup/starter-only.txt):",
	"dry.cleanup.edit": "Would remove starter-only passages from %d documents:",
	"dry.modules":      "Would apply the module selection:",
	"dry.env.new":      "Would create .env from .env.example with a new APP_KEY.",
	"dry.env":          "Would set these .env keys (secrets masked):",
	"dry.env.none":     "No .env key would change.",
	"dry.commands":     "Would run, in order:",
	"dry.nothing":      "Dry run complete. Nothing was written to disk or to a database.",
	"dry.again":        "Run the wizard again and choose Apply to make these changes.",

	"done.title":   "%s is ready",
	"done.landing": "Platform sign-in",
	"done.admin":   "Administrator",
	"done.tenant":  "%s sign-in",
	"done.next":    "What's next",
	"done.n1":      "Review and commit the rename: git diff, then git commit.",
	"done.n2":      "Start the server: go run .",
	"done.n3":      "Add a business module: go run . artisan make:module <name> --group <group>",
	"done.n4":      "Brand it: core/resources/brand (tokens, identity, icons).",
	"done.n5":      "Read README.md, AGENTS.md, docs/module-recipe.md and docs/known-limitations.md.",

	"v.name":            "Use up to 60 characters, without quotes or backslashes.",
	"v.slug":            "Use 2–41 lowercase letters, digits or hyphens; start with a letter.",
	"v.module":          "Use a lowercase Go module path such as github.com/acme/product.",
	"v.label":           "Use a word or two, letters only, e.g. Hotel or Company.",
	"v.url":             "Use an http(s) URL without a path, e.g. http://localhost:3000.",
	"v.host":            "Use a host name or IP address, e.g. localhost or db.internal.",
	"v.domains":         "Use comma-separated host names, e.g. localhost,127.0.0.1.",
	"v.port":            "Use a port number between 1 and 65535.",
	"v.identifier":      "Use letters, digits and underscores; start with a letter.",
	"v.identifier.long": "PostgreSQL names are at most 63 bytes; this one has %d. Choose a shorter name.",
	"v.path":            "Use a file path without quotes or dollar signs.",
	"v.person":          "Enter a name of at most 100 characters.",
	"v.email":           "Enter one e-mail address, e.g. admin@example.test.",
	"v.password":        "Use at least 8 characters and at most 72 bytes.",
	"v.secret":          "Avoid a single quote combined with \", $ or \\.",
	"v.attempts":        "too many invalid answers; run the wizard again",

	"err.cancel":     "cancelled",
	"err.production": "starter:init is a development tool and does not run with APP_ENV=production",
	"err.terminal":   "the interactive wizard needs a terminal; pass the options or --no-interaction",
}

// text returns a catalogue entry formatted with args.
func text(key string, args ...any) string {
	s, ok := catalogue[key]
	if !ok {
		panic("setup: missing wizard text " + key)
	}
	if len(args) > 0 {
		s = fmt.Sprintf(s, args...)
	}
	return s
}

// Module menu text (modules.go and the wizard's Modules step).
func init() {
	for key, value := range map[string]string{
		"mod.base":              "Always installed (base): %s.",
		"mod.base.desc":         "Base modules ship with every product and cannot be unticked.",
		"mod.profile":           "What kind of organisation is this product for?",
		"mod.profile.desc":      "A profile preselects suggested modules and records its labels and content packs.",
		"mod.profile.no":        "None: choose modules myself",
		"mod.variant":           "Which kind of %s?",
		"mod.variant.desc":      "The variant changes which modules are required or recommended.",
		"mod.profile.none":      "profile %q is not available: this checkout holds no profiles",
		"mod.profile.unknown":   "profile %q is not available; choose one of: %s",
		"mod.locked.profile":    "required by the %s profile",
		"mod.unavailable.count": "Modules the profile suggests that are not available yet: %d.",
		"mod.chosen":            "%d modules chosen: %s.",
		"mod.chosen.none":       "No module chosen besides the base modules.",
		"mod.added.by":          "added %s — needed by %s",
		"mod.kept.by":           "kept %s — %s",
		"mod.label":             "The profile suggests %s / %s as the everyday name of an organisation. Use it?",
		"mod.label.desc":        "It replaces the label from the identity step; you can change it later in .env.",
		"mod.pick":              "Modules (Space ticks, Enter confirms)",
		"mod.pick.desc":         "Grouped by area. Ticking a module ticks what it needs.",
		"mod.needs":             "%s needs %s",
		"mod.needs.ticked":      "(ticked: %s)",
		"mod.untick.base":       "%s is a base module: base modules are always installed",
		"mod.untick.locked":     "%s stays ticked: %s",
		"mod.untick.needed":     "%s stays ticked: %s need it",
		"mod.unknown":           "unknown module %q (module:list lists what this checkout offers)",
		"mod.unavailable":       "%s is suggested by the profile but is not in the catalogue yet",
		"mod.regroup":           "Change the group folder of a module?",
		"mod.regroup.desc":      "Groups are folders only; the default is the module's area. No data changes.",
		"mod.group":             "Group folder for %s",
		"mod.group.desc":        "Default group: %s.",
		"mod.group.unticked":    "%s is not ticked",
		"mod.group.same":        "the group of %s must differ from its key",
		"mod.group.key":         "group %q is a module key",
		"mod.group.flag":        "--group needs key=group, got %q",
		"mod.demo.none":         "No ticked module ships demo data yet; --demo has nothing to seed.",
		"mod.db.unknown":        "cannot tell which database the application will use (%s); set DB_CONNECTION and its settings, or keep every module",
		"mod.intent":            "Completing the module selection of an earlier run that stopped after the rename.",
		"mod.intent.flags":      "The module options are ignored: an earlier run that stopped after the rename recorded the selection, and this run completes it.",
		"mod.restored":          "The rename and the starter-only cleanup of this run were undone (tracked files reset to HEAD; only files this run created were removed). Fix the problem, then run again:",
		"mod.restore.failed":    "The rename and cleanup could not be undone (%s). Restore the tracked files with git reset --hard, review what git clean -nd lists (files this run created), then run again:",
		"mod.would.refuse":      "Would refuse: %s",
		"mod.db.used":           "the database already holds tables (%s): this step only removes modules from a product that was never migrated. Use module:remove with --keep-data or --purge-data instead",
	} {
		catalogue[key] = value
	}
}

// Database check text (database.go and the wizard's database questions).
func init() {
	for key, value := range map[string]string{
		"db.err.role":        "The user %q does not exist on this PostgreSQL server.",
		"db.hint.role":       "Use an existing user (with Homebrew or Postgres.app usually your Mac login name), or create it: createuser --createdb %s",
		"db.err.password":    "The password for the user %q was refused.",
		"db.hint.password":   "Check the password, or use a user that signs in without one locally.",
		"db.err.missing":     "The database %q does not exist yet.",
		"db.err.server":      "No PostgreSQL server answered on %s:%s.",
		"db.hint.server":     "Start PostgreSQL (brew services start postgresql@16, or open Postgres.app) or check the host and port.",
		"db.err.other":       "The server refused the connection.",
		"db.create":          "Create the database %s now",
		"db.creating":        "Creating the database %s",
		"db.created":         "Created the empty database %s (owner %s).",
		"db.create.fail":     "Could not create the database %s.",
		"db.create.hint":     "Create it yourself (createdb -O %s %s) or ask the server's administrator, then choose Try again.",
		"db.inspect.fail":    "Could not look inside the database; it is checked again before anything is written.",
		"db.empty":           "The database is empty: ready for a new installation.",
		"db.rerun":           "The database holds this product's %d tables from an earlier run; the wizard continues from there.",
		"db.foreign":         "The %s already holds %d tables that this installation did not create:",
		"db.more":            " … and %d more",
		"db.foreign.modules": "Some belong to modules this product does not include (%s): probably an earlier attempt.",
		"db.remember.fail":   "Could not record this database as the product's own (%s); a re-run may ask about its tables.",
		"db.invalid":         "The file %s exists but is not a SQLite database.",
		"db.invalid.why":     "Migrations cannot run on it. Nothing has been changed.",
		"db.would.create":    "Dry run: would create the database %s (owner %s); nothing is created.",
		"db.foreign.other":   "They come from an earlier attempt or another application.",
		"db.foreign.why":     "The wizard would migrate on top of them and stop half-way (a table no installed module declares). Nothing has been changed.",
		"db.foreign.ways":    "Two ways out:",
		"db.way.new.pg":      "  1. Use a new, empty database, e.g. %s (the wizard can create it).",
		"db.way.drop.pg":     "  2. Remove the old tables yourself (only if nothing in %s is needed): psql -d <database> -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'",
		"db.way.new.sqlite":  "  1. Use a new database file, e.g. %s.",
		"db.way.drop.sqlite": "  2. Delete the old file %s yourself (only if nothing in it is needed).",
		"db.what":            "What now?",
		"db.what.desc":       "Nothing has been written to the database.",
		"db.use.new.pg":      "Create and use a new empty database %s",
		"db.use.new.sqlite":  "Use a new database file %s",
		"db.use.other":       "Use another database (change the settings)",
		"db.use.again":       "Check again (I removed the old tables)",
		"db.use.cancel":      "Cancel",
		"db.review.foreign":  "The database holds %d tables of another installation: change the environment.",
		"db.guard.fail":      "Could not open the %s.",
		"db.check":           "Check the database",
		"db.nothing":         "Nothing was changed. Fix the database, then run the wizard again:",
		"db.dry.stop":        "Apply would stop here, before changing anything.",
		"why.registry":       "The database holds a table that no installed module declares, left by an earlier installation with other modules. Use a new, empty database (or remove the old tables), then run the wizard again.",
		"why.server":         "The database server did not answer: start PostgreSQL or check DB_HOST and DB_PORT in .env.",
		"why.password":       "The database refused the user or password in .env.",
		"why.tygo":           "tygo was not found: install it with go install github.com/gzuidhof/tygo@v0.2.21, then run the wizard again.",
		"why.npm":            "npm failed: check the network and Node.js, then run the wizard again.",
	} {
		catalogue[key] = value
	}
}

// Text exposes the catalogue to the console adapter.
func Text(key string, args ...any) string { return text(key, args...) }

// mask hides a secret's value.
func mask(s string) string {
	if s == "" {
		return "(none)"
	}
	return "••••"
}

// wrap breaks s into lines of at most width columns.
func wrap(s string, width int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(s) {
		if line != "" && len([]rune(line))+1+len([]rune(word)) > width {
			lines = append(lines, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}
