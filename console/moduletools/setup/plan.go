package setup

import (
	"net/url"
	"strings"
)

// ActionKind is what an apply action does.
type ActionKind int

const (
	ActionRename ActionKind = iota + 1
	ActionEnv
	ActionCommand
	ActionForgetSeed
	ActionCleanup
	ActionModules
)

// Action is one apply sub-step. The same plan drives Apply and Dry run.
type Action struct {
	Kind    ActionKind
	Title   string
	Skip    string // non-empty: already done, with the reason shown instead
	Env     []EnvValue
	Command Command
	Rerun   string // the exact command to run again after a failure
	Modules ModulePlan
}

// EnvValues maps the answers to .env keys. Secrets are flagged so that they
// are only ever written to .env and masked everywhere else.
func EnvValues(a Answers) []EnvValue {
	id := a.Identity
	v := []EnvValue{
		{Key: "APP_NAME", Value: id.Name},
		{Key: "APP_TENANT_LABEL", Value: id.TenantLabel},
		{Key: "APP_TENANT_LABEL_PLURAL", Value: id.TenantLabelPlural},
		{Key: "APP_URL", Value: a.URL},
		{Key: "TENANT_LANDLORD_DOMAINS", Value: a.Domains},
	}
	if a.OrganisationMode != "" {
		v = append(v, EnvValue{Key: "TENANT_ORGANISATION_MODE", Value: a.OrganisationMode})
	}
	if a.OrganisationMode == "single" {
		v = append(v, EnvValue{Key: "TENANT_DEFAULT_NAME", Value: a.TenantName}, EnvValue{Key: "TENANT_DEFAULT_HOST", Value: strings.ToLower(a.TenantDomain)})
	}
	if u, err := url.Parse(a.URL); err == nil && u.Port() != "" {
		v = append(v, EnvValue{Key: "APP_PORT", Value: u.Port()})
	}
	if a.DB.Driver == "postgres" {
		v = append(v,
			EnvValue{Key: "DB_CONNECTION", Value: "postgres"},
			EnvValue{Key: "DB_HOST", Value: a.DB.Host},
			EnvValue{Key: "DB_PORT", Value: a.DB.Port},
			EnvValue{Key: "DB_DATABASE", Value: a.DB.Name},
			EnvValue{Key: "DB_USERNAME", Value: a.DB.User},
			EnvValue{Key: "DB_PASSWORD", Value: a.DB.Password, Secret: true},
			EnvValue{Key: "DB_SCHEMA", Value: pgSchema(a.DB)},
			EnvValue{Key: "DB_SSLMODE", Value: sslMode(a.DB)})
	} else {
		v = append(v,
			EnvValue{Key: "DB_CONNECTION", Value: "sqlite"},
			EnvValue{Key: "DB_DATABASE", Value: a.DB.Path})
	}
	v = append(v, EnvValue{Key: "SESSION_DRIVER", Value: a.Session}, EnvValue{Key: "CACHE_STORE", Value: a.Cache})
	if a.Session == "redis" || a.Cache == "redis" {
		v = append(v, EnvValue{Key: "REDIS_HOST", Value: a.RedisHost}, EnvValue{Key: "REDIS_PORT", Value: a.RedisPort})
	}
	if a.Mail.Driver == "smtp" {
		v = append(v,
			EnvValue{Key: "MAIL_HOST", Value: a.Mail.Host},
			EnvValue{Key: "MAIL_PORT", Value: a.Mail.Port},
			EnvValue{Key: "MAIL_USERNAME", Value: a.Mail.User},
			EnvValue{Key: "MAIL_PASSWORD", Value: a.Mail.Password, Secret: true},
			EnvValue{Key: "MAIL_FROM_ADDRESS", Value: a.Mail.From},
			EnvValue{Key: "MAIL_FROM_NAME", Value: a.Mail.FromName})
	} else {
		v = append(v, EnvValue{Key: "MAIL_HOST", Value: ""})
	}
	return append(v,
		EnvValue{Key: "AUTH_SEED_NAME", Value: a.AdminName},
		EnvValue{Key: "AUTH_SEED_EMAIL", Value: a.AdminEmail},
		EnvValue{Key: "AUTH_SEED_PASSWORD", Value: a.AdminPassword, Secret: true})
}

// forgetSeed clears the administrator's seed credentials once the account
// exists, so the plaintext password does not stay in .env.
var forgetSeed = []EnvValue{{Key: "AUTH_SEED_EMAIL", Value: ""}, {Key: "AUTH_SEED_PASSWORD", Value: "", Secret: true}}

// BuildPlan lists the apply actions in order. It is pure: the same answers
// and facts always give the same plan.
func BuildPlan(a Answers, f Facts) []Action {
	wizard := text("app.cmd.wizard")
	rename := Action{Kind: ActionRename, Title: text("app.rename"), Rerun: wizard}
	if f.Module == a.Identity.Module {
		rename.Skip = text("app.renamed", a.Identity.Module)
	}
	cleanup := Action{Kind: ActionCleanup, Title: text("app.cleanup"), Rerun: wizard}
	switch {
	case a.KeepStarterFiles:
		cleanup.Skip = text("app.cleanup.kept")
	case !f.StarterFiles:
		cleanup.Skip = text("app.cleanup.none")
	}
	// The module step runs after the rename and before the cleanup, npm,
	// migrate, seed and tenant:migrate: a new install has no data yet, and
	// the catalogue/ it adds modules from is a starter-only folder that the
	// cleanup then removes.
	modules := Action{Kind: ActionModules, Title: text("app.modules"), Modules: a.Modules, Rerun: wizard}
	if !a.Modules.Changes() {
		modules.Skip = text("app.modules.none")
	}
	rebuild := modules.Skip == ""
	plan := []Action{rename, modules, cleanup, {Kind: ActionEnv, Title: text("app.env"), Env: EnvValues(a), Rerun: wizard}}
	command := func(title string, artisan bool, args ...string) {
		c := Command{Artisan: artisan, Args: args, Rebuild: artisan && rebuild}
		plan = append(plan, Action{Kind: ActionCommand, Title: title, Command: c, Rerun: c.String()})
	}
	if a.Build {
		command(text("app.npm.ci"), false, "npm", "ci")
		// The committed generated types and routes describe the starter's own
		// module set; after the module step they are regenerated for the
		// product's selection before the build type-checks them.
		command(text("app.npm.types"), false, "npm", "run", "types")
		command(text("app.npm.build"), false, "npm", "run", "build")
	}
	command(text("app.migrate"), true, "migrate")
	apply := []string{"modules:apply"}
	if len(a.Modules.Add) > 0 {
		apply = append(apply, "--installed="+strings.Join(a.Modules.Add, ","))
	}
	command(text("app.apply"), true, apply...)
	command(text("app.seed"), true, "db:seed")
	if a.OrganisationMode != "single" {
		plan = append(plan, Action{Kind: ActionForgetSeed, Title: text("app.forget"), Env: forgetSeed, Rerun: wizard})
	}
	command(text("app.tmigrate"), true, "migrate:scoped")
	if a.Tenant {
		// The administrator is the installation operator, never the tenant
		// owner: the owner is invited from the tenant's People tab, so no
		// link reaches the wizard's log (ADR-23 R64.3 §1).
		command(text("app.tcreate", strings.ToLower(a.Identity.TenantLabel)), true, "tenant:create",
			"--name="+a.TenantName, "--slug="+Slugify(a.TenantName), "--domain="+strings.ToLower(a.TenantDomain), "--operator-email="+a.AdminEmail)
	}
	if a.OrganisationMode == "single" {
		plan = append(plan, Action{Kind: ActionForgetSeed, Title: text("app.forget"), Env: forgetSeed, Rerun: wizard})
	}
	// Demo data is synthetic, never part of db:seed, and only with --demo.
	if a.Tenant && a.Modules.DemoRequested {
		command(text("app.demo", a.TenantDomain), true, "demo:seed", "--organisation="+strings.ToLower(a.TenantDomain), "--size=small")
	}
	return plan
}
