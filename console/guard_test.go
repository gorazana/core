package console

import (
	"testing"

	frameworkconsole "github.com/goravel/framework/console"
	contractsconsole "github.com/goravel/framework/contracts/console"
)

// The database, queue, schedule, route and Inertia providers register their
// commands with Artisan().Register, outside WithCommandsFilter; the guard
// refuses them before Goravel runs os.Args.
func TestGuardArtisanRefusesFilteredCommandsInProduction(t *testing.T) {
	production := CommandsFilter("production", moduleNames(t))
	local := CommandsFilter("local", moduleNames(t))
	// Module namespaces are admitted only when that module is installed.
	if err := GuardArtisan([]string{"app", "artisan", "jobs:work"}, CommandsFilter("production", nil)); err == nil {
		t.Fatal("production admitted an uninstalled module's command")
	}
	for _, args := range [][]string{
		{"./main", "artisan", "migrate:fresh"},
		{"./main", "artisan", "--no-ansi", "db:wipe", "--force"},
		{"/app/main", "artisan", "migrate:rollback"},
		{"./main", "artisan", "migrate:reset"},
		{"./main", "artisan", "migrate:refresh", "--seed"},
		{"./main", "artisan", "make:model", "Thing"},
		{"./main", "artisan", "inertia:install"},
		// The code-changing catalogue commands stay development tools.
		{"./main", "artisan", "module:remove", "observability"},
		{"./main", "artisan", "--no-ansi", "module:add", "observability"},
	} {
		if err := GuardArtisan(args, production); err == nil {
			t.Errorf("production accepted %v", args)
		}
		if err := GuardArtisan(args, local); err != nil {
			t.Errorf("local refused %v: %v", args, err)
		}
	}
	for _, args := range [][]string{
		{"./main"}, {"./main", "artisan"}, {"./main", "artisan", "--no-ansi"},
		{"./main", "artisan", "migrate"}, {"./main", "artisan", "migrate:status"},
		{"./main", "artisan", "tenant:migrate", "--all"}, {"./main", "artisan", "jobs:work"},
		{"./main", "artisan", "audit:permissions", "--tenant=1"}, {"./main", "artisan", "list"},
		{"./main", "artisan", "module:doctor"}, {"./main", "artisan", "module:list", "--installed"},
		// The data lives in production: module:purge runs there and refuses
		// --apply itself without --production and a snapshot (decision P1).
		{"./main", "artisan", "module:purge", "observability"},
		{"./main", "artisan", "--no-ansi", "module:purge", "observability", "--apply", "--production", "--actor=1"},
	} {
		if err := GuardArtisan(args, production); err != nil {
			t.Errorf("production refused operator command %v: %v", args, err)
		}
	}
}

func TestAllowedMatchesLikeTheFramework(t *testing.T) {
	filter := []string{"migrate", "tenant:*", " ", "*:permissions"}
	var commands []contractsconsole.Command
	for _, s := range []string{"migrate", "migrate:fresh", "tenant:migrate", "audit:permissions", "audit:prune", "about"} {
		commands = append(commands, namedCommand(s))
	}
	kept := map[string]bool{}
	for _, c := range frameworkconsole.FilterCommandsByAllowlist(commands, filter) {
		kept[c.Signature()] = true
	}
	for _, c := range commands {
		if Allowed(filter, c.Signature()) != kept[c.Signature()] {
			t.Errorf("Allowed(%s) differs from the framework filter", c.Signature())
		}
	}
	if !Allowed(nil, "migrate:fresh") {
		t.Error("a nil filter keeps every command")
	}
}
