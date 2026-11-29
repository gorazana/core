package console

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	frameworkconsole "github.com/goravel/framework/console"
	contractsconsole "github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"

	"github.com/gorazana/core/module"
)

type namedCommand string

func (c namedCommand) Signature() string                   { return string(c) }
func (namedCommand) Description() string                   { return "" }
func (namedCommand) Extend() command.Extend                { return command.Extend{} }
func (namedCommand) Handle(contractsconsole.Context) error { return nil }

// frameworkSignatures is every command Goravel v1.18.0 registers
// (framework@v1.18.0, grep `Signature() string` under */console).
var frameworkSignatures = []string{
	"about", "build", "cache:clear", "db:seed", "db:show", "db:table", "db:wipe", "deploy", "down",
	"env:decrypt", "env:encrypt", "jwt:secret", "key:generate", "lang:publish", "list",
	"make:agent", "make:command", "make:controller", "make:event", "make:factory", "make:filter",
	"make:job", "make:listener", "make:mail", "make:middleware", "make:migration", "make:model",
	"make:observer", "make:package", "make:policy", "make:provider", "make:request", "make:rule",
	"make:seeder", "make:test", "make:tool", "make:view",
	"migrate", "migrate:fresh", "migrate:refresh", "migrate:reset", "migrate:rollback", "migrate:status",
	"package:install", "package:uninstall", "queue:failed", "queue:retry", "route:list",
	"schedule:list", "schedule:run", "up", "vendor:publish",
}

var destructive = []string{
	"migrate:fresh", "migrate:reset", "migrate:refresh", "migrate:rollback", "db:wipe", "deploy",
	"key:generate", "jwt:secret", "build", "vendor:publish", "package:install", "package:uninstall",
	"make:migration", "make:module", "starter:init", "env:encrypt",
}

var signaturePattern = regexp.MustCompile(`Signature\(\) string\s*\{\s*return "([a-z][a-z0-9_-]*:[a-z0-9_:-]+)"`)

// moduleCommandSignatures reads every Artisan signature the modules declare
// in their console packages, so a new module command is checked as well.
func moduleCommandSignatures(t *testing.T) []string {
	t.Helper()
	dirs, err := module.Directories("../..")
	if err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, dir := range dirs {
		matched, err := filepath.Glob(filepath.Join(dir, "console", "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, matched...)
	}
	sort.Strings(files)
	var found []string
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		content, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range signaturePattern.FindAllStringSubmatch(string(content), -1) {
			found = append(found, m[1])
		}
	}
	if len(found) == 0 {
		t.Fatal("no module command signatures found")
	}
	return found
}

func moduleNames(t *testing.T) []string {
	t.Helper()
	dirs, err := module.Directories("../..")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for key := range dirs {
		names = append(names, key)
	}
	sort.Strings(names)
	return names
}

func kept(filter []string, signatures []string) map[string]bool {
	commands := make([]contractsconsole.Command, 0, len(signatures))
	for _, s := range signatures {
		commands = append(commands, namedCommand(s))
	}
	out := map[string]bool{}
	for _, c := range frameworkconsole.FilterCommandsByAllowlist(commands, filter) {
		out[c.Signature()] = true
	}
	return out
}

func TestCommandsFilterKeepsEverythingOutsideProduction(t *testing.T) {
	for _, env := range []string{"", "local", "testing", "staging"} {
		if filter := CommandsFilter(env, moduleNames(t)); filter != nil {
			t.Fatalf("APP_ENV=%q filtered commands: %v", env, filter)
		}
	}
}

func TestProductionDropsDestructiveCommands(t *testing.T) {
	modules := moduleCommandSignatures(t)
	all := append(append(append([]string{}, frameworkSignatures...), "make:module", "starter:init", "dev"), modules...)
	for _, env := range []string{"production", " Production "} {
		result := kept(CommandsFilter(env, moduleNames(t)), all)
		for _, signature := range destructive {
			if result[signature] {
				t.Errorf("APP_ENV=%q keeps destructive command %s", env, signature)
			}
		}
		for _, signature := range strings.Fields("make:controller make:model package:install vendor:publish dev") {
			if result[signature] {
				t.Errorf("APP_ENV=%q keeps development command %s", env, signature)
			}
		}
		for _, signature := range append([]string{"migrate", "migrate:status", "db:seed", "down", "up", "about", "list"}, modules...) {
			if !result[signature] {
				t.Errorf("APP_ENV=%q drops operator command %s", env, signature)
			}
		}
	}
}

func TestModuleNamesCannotReadmitFrameworkNamespaces(t *testing.T) {
	result := kept(CommandsFilter("production", []string{"migrate", "make", "db", "deploy", "starter", "*", "a:b"}), append(frameworkSignatures, "make:module", "starter:init"))
	for _, signature := range destructive {
		if result[signature] {
			t.Errorf("module names re-admitted %s", signature)
		}
	}
}

func TestProductionCatalogueCommandsAreExactAndCannotExpandFromModuleName(t *testing.T) {
	readOnly := []string{"module:list", "module:show", "module:check", "module:doctor", "module:describe"}
	// module:purge is admitted by its exact name (owner decision P1) and
	// guards itself; the code-changing catalogue commands stay out.
	readOnly = append(readOnly, "module:purge")
	mutations := []string{"module:add", "module:remove", "module:move", "module:update", "module:retire", "module:purge-all"}
	for _, modules := range [][]string{nil, {"module"}, {" module "}} {
		filter := CommandsFilter("production", modules)
		result := kept(filter, append(append([]string{}, readOnly...), mutations...))
		for _, signature := range readOnly {
			if !result[signature] || !Allowed(filter, signature) || GuardArtisan([]string{"app", "artisan", signature}, filter) != nil {
				t.Errorf("production refused exact read-only command %s", signature)
			}
		}
		for _, signature := range mutations {
			if result[signature] || Allowed(filter, signature) || GuardArtisan([]string{"app", "artisan", signature}, filter) == nil {
				t.Errorf("module name admitted mutating tooling command %s", signature)
			}
		}
		// Existing permission-installation compatibility is a separate policy;
		// this change neither adds nor widens the universal *:permissions rule.
		if !Allowed(filter, "audit:permissions") {
			t.Fatal("catalogue namespace reservation changed permission compatibility")
		}
	}
}
