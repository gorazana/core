package console

import (
	"fmt"
	"path"
	"strings"
)

// ProductionFrameworkCommands are the Goravel commands a production binary
// keeps. Everything else the framework registers is dropped there:
// generators (make:*), package:*, vendor:publish, build, the undocumented
// deploy command, key:generate, jwt:secret, env:encrypt, lang:publish,
// db:wipe, migrate:fresh/refresh/reset/rollback and queue:failed/retry (the
// Goravel queue is sync-only; there is no failed_jobs table). Goravel v1.18.0 prompts
// only in db:seed and db:wipe; the migrate variants drop tables without
// asking (docs digest D10, D12).
var ProductionFrameworkCommands = []string{
	"about", "list",
	"migrate", "migrate:status",
	"db:seed", "db:show", "db:table",
	"down", "up",
	"cache:clear", "env:decrypt", "route:list",
	"schedule:list", "schedule:run",
}

// ProductionCatalogueCommands are exact read-only tooling signatures. Never
// admit module:*: that would also expose future catalogue mutation commands.
var ProductionCatalogueCommands = []string{
	"module:list", "module:show", "module:check", "module:doctor", "module:describe",
}

// ProductionDataCommands are exact catalogue commands that change data and
// still run in production because the data lives there. module:purge
// refuses --apply there without --production, the typed confirmation and a
// snapshot (owner decision P1); its dry run only reads.
var ProductionDataCommands = []string{"module:purge", "modules:apply", "migrate:scoped"}

// ProductionModuleCommands are module command namespaces kept in
// production in addition to one "<module>:*" glob per installed module.
// Tenancy's operator commands use the tenant: namespace.
var ProductionModuleCommands = []string{"tenant:*", "*:permissions"}

// reservedNamespaces never become module globs, so a module name cannot
// re-admit framework or starter tooling commands.
var reservedNamespaces = map[string]bool{
	"make": true, "migrate": true, "db": true, "package": true, "vendor": true,
	"key": true, "jwt": true, "env": true, "deploy": true, "build": true,
	"starter": true, "demo": true, "lang": true, "cache": true, "queue": true, "schedule": true,
	"route": true, "routes": true, "module": true, "modules": true,
}

// CommandsFilter is the WithCommandsFilter allowlist (Goravel signatures,
// path.Match globs). Outside production it is nil, which keeps every
// command; in production it keeps the framework and exact catalogue allowlists
// (module:purge included, which guards itself),
// Tenancy's tenant:* commands, *:permissions and each module's own namespace. The
// starter's make:module and starter:init are development tools and are
// dropped as well.
func CommandsFilter(env string, modules []string) []string {
	if !strings.EqualFold(strings.TrimSpace(env), "production") {
		return nil
	}
	keep := append([]string{}, ProductionFrameworkCommands...)
	keep = append(keep, ProductionCatalogueCommands...)
	keep = append(keep, ProductionDataCommands...)
	keep = append(keep, ProductionModuleCommands...)
	for _, name := range modules {
		name = strings.TrimSpace(name)
		if name == "" || reservedNamespaces[name] || strings.ContainsAny(name, ":*?[]\\") {
			continue
		}
		keep = append(keep, name+":*")
	}
	return keep
}

// FreshCheckoutFilter adds starter:init to a production filter when the
// checkout is fresh: no .env file and no APP_ENV in the process environment.
// Goravel's app.env then defaults to "production", but nothing has been
// configured yet, and the wizard's first step creates .env (APP_ENV=local).
// An explicit APP_ENV=production, in .env or the environment, still refuses
// starter:init.
func FreshCheckoutFilter(filter []string, fresh bool) []string {
	if filter == nil || !fresh {
		return filter
	}
	return append(append([]string{}, filter...), "starter:init")
}

// Allowed reports whether a command signature passes the filter, with the
// framework's matching rules (exact, or path.Match for entries with '*').
func Allowed(filter []string, signature string) bool {
	if filter == nil {
		return true
	}
	for _, entry := range filter {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if !strings.Contains(entry, "*") {
			if entry == signature {
				return true
			}
			continue
		}
		if ok, _ := path.Match(entry, signature); ok {
			return true
		}
	}
	return false
}

// GuardArtisan refuses an Artisan invocation (os.Args form: binary,
// "artisan", flags, command, …) whose command the filter does not allow.
// Goravel v1.18.0 applies WithCommandsFilter only to commands registered
// through app.Commands and the console provider; the database, queue,
// schedule, route and Inertia providers call Artisan().Register directly
// (framework database/service_provider.go:142-168), so migrate:fresh,
// migrate:reset, migrate:refresh, migrate:rollback, db:wipe and make:* would
// still run in production. This guard closes that gap before Start.
func GuardArtisan(args []string, filter []string) error {
	if filter == nil {
		return nil
	}
	at := -1
	for i, arg := range args {
		if arg == "artisan" {
			at = i
			break
		}
	}
	if at < 0 {
		return nil
	}
	for _, arg := range args[at+1:] {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		if !Allowed(filter, arg) {
			return fmt.Errorf("artisan %s is disabled in production (APP_ENV=production); run it from a non-production environment if it is really intended", arg)
		}
		return nil
	}
	return nil // no command: Goravel runs "list"
}
