package console

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/goravel/framework/contracts/console/command"
	mocksconsole "github.com/goravel/framework/mocks/console"
	"github.com/mattn/go-runewidth"
	"github.com/stretchr/testify/mock"

	"github.com/gorazana/core/console/moduletools/setup"
)

func checkout(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{
		"go.mod":        "module starter\n\ngo 1.26.1\n",
		"main.go":       "package main\n\nimport _ \"" + setup.OriginalModule + "/core\"\n",
		"config/app.go": "package config\n\nvar _ = config.Env(\"APP_NAME\", \"Starter\")\n",
		".gitignore":    ".env\n",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}, {"-c", "user.email=f@example.test", "-c", "user.name=F", "commit", "-qm", "f"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	return root
}

// optionsContext answers Option/OptionBool and records Info/Line output.
func optionsContext(t *testing.T, options map[string]string, flags map[string]bool, out *strings.Builder) *mocksconsole.Context {
	ctx := mocksconsole.NewContext(t)
	ctx.EXPECT().Option(mock.Anything).RunAndReturn(func(key string) string { return options[key] }).Maybe()
	ctx.EXPECT().OptionBool(mock.Anything).RunAndReturn(func(key string) bool { return flags[key] }).Maybe()
	ctx.EXPECT().OptionSlice(mock.Anything).RunAndReturn(func(key string) []string {
		if options[key] == "" {
			return nil
		}
		return strings.Split(options[key], ";")
	}).Maybe()
	record := func(m string) { out.WriteString(m + "\n") }
	ctx.EXPECT().Info(mock.Anything).Run(record).Maybe()
	ctx.EXPECT().Line(mock.Anything).Run(record).Maybe()
	return ctx
}

var hotelOptions = map[string]string{"name": "Hotel Hub", "module": "github.com/acme/hotelhub", "slug": "hotelhub", "tenant-label": "Hotel", "tenant-label-plural": "Hotels"}

func noTerminal() bool       { return false }
func terminalAttached() bool { return true }
func local() string          { return "local" }

func TestStarterInitOptionsPathIsUnchanged(t *testing.T) {
	root := checkout(t)
	var out strings.Builder
	ctx := optionsContext(t, hotelOptions, map[string]bool{"skip-sync": true}, &out)
	// A terminal is attached, but options select the non-interactive rename.
	cmd := &StarterInit{Root: root, Env: local, Interactive: terminalAttached}
	if err := cmd.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	goMod, _ := os.ReadFile(filepath.Join(root, "go.mod"))
	if !strings.Contains(string(goMod), "module github.com/acme/hotelhub") || !strings.Contains(out.String(), "Renamed module starter → github.com/acme/hotelhub; files changed: 3") ||
		!strings.Contains(out.String(), "Next steps:") {
		t.Fatalf("go.mod %s\n%s", goMod, out.String())
	}
}

func TestStarterInitOptionsRemoveStarterFiles(t *testing.T) {
	for _, keep := range []bool{false, true} {
		root := checkout(t)
		for name, content := range map[string]string{"docs/starter/log.md": "history\n", "tools/loadtest/main.go": "package main\n"} {
			path := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, args := range [][]string{{"add", "-A"}, {"-c", "user.email=f@example.test", "-c", "user.name=F", "commit", "-qm", "starter files"}} {
			cmd := exec.Command("git", args...)
			cmd.Dir = root
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
		var dry strings.Builder
		ctx := optionsContext(t, hotelOptions, map[string]bool{"skip-sync": true, "dry-run": true, "keep-starter-files": keep}, &dry)
		if err := (&StarterInit{Root: root, Env: local, Interactive: noTerminal}).Handle(ctx); err != nil {
			t.Fatal(err)
		}
		if listed := strings.Contains(dry.String(), "  docs/starter/\n  tools/loadtest/\n"); listed == keep {
			t.Fatalf("keep=%v dry run:\n%s", keep, dry.String())
		}
		var out strings.Builder
		ctx = optionsContext(t, hotelOptions, map[string]bool{"skip-sync": true, "keep-starter-files": keep}, &out)
		if err := (&StarterInit{Root: root, Env: local, Interactive: noTerminal}).Handle(ctx); err != nil {
			t.Fatal(err)
		}
		_, docs := os.Stat(filepath.Join(root, "docs", "starter"))
		_, tools := os.Stat(filepath.Join(root, "tools"))
		if removed := docs != nil && tools != nil; removed == keep {
			t.Fatalf("keep=%v: docs/starter %v, tools %v\n%s", keep, docs, tools, out.String())
		}
	}
}

func TestStarterInitWithoutTerminalNeedsOptions(t *testing.T) {
	var out strings.Builder
	ctx := optionsContext(t, map[string]string{"name": "Hotel Hub"}, nil, &out)
	err := (&StarterInit{Root: checkout(t), Env: local, Interactive: noTerminal}).Handle(ctx)
	if err == nil || !strings.Contains(err.Error(), `Required flags "module, slug, tenant-label, tenant-label-plural" not set`) {
		t.Fatalf("err = %v", err)
	}
	ctx = optionsContext(t, nil, map[string]bool{"no-interaction": true}, &out)
	if err := (&StarterInit{Root: checkout(t), Env: local, Interactive: terminalAttached}).Handle(ctx); err == nil {
		t.Fatal("--no-interaction without options started the wizard")
	}
}

func TestStarterInitOptionsDryRunChangesNothing(t *testing.T) {
	root := checkout(t)
	before, _ := os.ReadFile(filepath.Join(root, "go.mod"))
	var out strings.Builder
	ctx := optionsContext(t, hotelOptions, map[string]bool{"dry-run": true}, &out)
	if err := (&StarterInit{Root: root, Env: local, Interactive: noTerminal}).Handle(ctx); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(root, "go.mod"))
	if string(before) != string(after) {
		t.Fatal("dry run wrote go.mod")
	}
	for _, want := range []string{"files that would change: 3", "  go.mod", "Would run: npm run modules:sync", "Nothing was changed."} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestStarterInitRefusesProduction(t *testing.T) {
	root := checkout(t)
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("APP_ENV=production\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := mocksconsole.NewContext(t)
	err := (&StarterInit{Root: root, Env: func() string { return "production" }}).Handle(ctx)
	if err == nil || !strings.Contains(err.Error(), "APP_ENV=production") {
		t.Fatalf("err = %v", err)
	}
}

// typed runs a form on scripted key presses instead of a terminal.
func typed(keys string) func(*huh.Form) error {
	return func(f *huh.Form) error {
		// This helper supplies terminal key presses, even when the host test
		// runner sets TERM=dumb and huh otherwise chooses line-based input.
		return f.WithAccessible(false).WithInput(strings.NewReader(keys)).WithOutput(io.Discard).Run()
	}
}

func recorder(t *testing.T, lines *[]string) *mocksconsole.Context {
	ctx := mocksconsole.NewContext(t)
	ctx.EXPECT().Line(mock.Anything).Run(func(m string) { *lines = append(*lines, ansiCode.ReplaceAllString(m, "")) }).Maybe()
	ctx.EXPECT().Err().Return(nil).Maybe()
	return ctx
}

var ansiCode = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

func TestPrompterAnswersAndEchoesThem(t *testing.T) {
	var lines []string
	ctx := recorder(t, &lines)
	if v, err := (Prompter{Ctx: ctx, Run: typed("Edupilot\r")}).Ask(setup.Prompt{Question: "Product name", Validate: func(string) error { return nil }}); err != nil || v != "Edupilot" {
		t.Fatal(v, err)
	}
	if v, err := (Prompter{Ctx: ctx, Run: typed("s3cret-value\r")}).Secret(setup.Prompt{Question: "Password"}); err != nil || v != "s3cret-value" {
		t.Fatal(v, err)
	}
	options := []setup.Option{{Label: "SQLite", Value: "sqlite"}, {Label: "PostgreSQL", Value: "postgres"}}
	if v, err := (Prompter{Ctx: ctx, Run: typed("j\r")}).Choice("Database", "d", options, "sqlite"); err != nil || v != "postgres" {
		t.Fatal(v, err)
	}
	if ok, err := (Prompter{Ctx: ctx, Run: typed("\r")}).Confirm("Build?", "d", true); err != nil || !ok {
		t.Fatal(ok, err)
	}
	want := []string{"  Product name: Edupilot", "  Database: PostgreSQL", "  Build?: Yes"}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("echo lines (the password must never be echoed):\n%s", strings.Join(lines, "\n"))
	}
}

// TestPrompterDrawsFormsAtAFixedWidth: a form drawn at the width of a wide
// terminal wrapped and was redrawn without clearing, so the title and
// description of "Product name" appeared twice on one very wide line.
func TestPrompterDrawsFormsAtAFixedWidth(t *testing.T) {
	for _, terminal := range []int{60, 80, 120, 250} {
		var lines []string
		limit := min(terminal, 80)
		view := func(f *huh.Form) error {
			f.Init()
			// The terminal reports its real size after the first draw.
			f.Update(tea.WindowSizeMsg{Width: terminal, Height: 50})
			drawn := ansiCode.ReplaceAllString(f.View(), "")
			for _, line := range strings.Split(drawn, "\n") {
				if w := runewidth.StringWidth(line); w > limit {
					t.Errorf("terminal %d: a line of %d columns: %q", terminal, w, line)
				}
			}
			if strings.Count(drawn, "Product name") != 1 || strings.Count(drawn, "Shown to people") != 1 {
				t.Errorf("terminal %d: title or description not drawn exactly once:\n%s", terminal, drawn)
			}
			return nil
		}
		p := Prompter{Ctx: recorder(t, &lines), Width: terminal, Run: view}
		if _, err := p.Ask(setup.Prompt{Question: "Product name", Description: "Shown to people in titles, e-mails and the browser tab.", Default: "Edupilot"}); err != nil {
			t.Fatal(err)
		}
		p.Divider()
		p.Detail("Database", "PostgreSQL elcomware@127.0.0.1:5432/edupilot, password ••••")
		p.Say(setup.Plain, strings.Repeat("word ", 40))
		for _, line := range lines {
			if w := runewidth.StringWidth(line); w > limit {
				t.Errorf("terminal %d: printed a line of %d columns: %q", terminal, w, line)
			}
		}
	}
}

func TestPrompterWrapsForNarrowTerminals(t *testing.T) {
	ctx := mocksconsole.NewContext(t)
	var lines []string
	ctx.EXPECT().Line(mock.Anything).Run(func(m string) { lines = append(lines, m) }).Maybe()
	Prompter{Ctx: ctx}.Say(setup.Plain, strings.Repeat("word ", 40))
	if len(lines) < 3 {
		t.Fatalf("not wrapped: %q", lines)
	}
	for _, l := range lines {
		if len([]rune(l)) > 80 {
			t.Fatalf("line of %d columns", len([]rune(l)))
		}
	}
}

func TestFreshCheckoutFilterAdmitsOnlyStarterInit(t *testing.T) {
	filter := CommandsFilter("production", nil)
	if Allowed(FreshCheckoutFilter(filter, false), "starter:init") || !Allowed(FreshCheckoutFilter(filter, true), "starter:init") ||
		Allowed(FreshCheckoutFilter(filter, true), "migrate:fresh") || FreshCheckoutFilter(nil, true) != nil {
		t.Fatal("fresh checkout filter")
	}
}

func TestStarterInitOptionsRefuseAnUnknownModuleBeforeWriting(t *testing.T) {
	root := checkout(t)
	var out strings.Builder
	options := map[string]string{"modules": "health,payroll", "group": "payroll=work"}
	for k, v := range hotelOptions {
		options[k] = v
	}
	ctx := optionsContext(t, options, map[string]bool{"skip-sync": true}, &out)
	cmd := &StarterInit{Root: root, Env: local, Interactive: noTerminal}
	err := cmd.Handle(ctx)
	if err == nil || !strings.Contains(err.Error(), "unknown module") {
		t.Fatalf("err = %v", err)
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "go.mod")); !strings.Contains(string(raw), "module starter") {
		t.Fatal("the tree was renamed before the module flags were validated")
	}
}

// moduleHost is the real System with a synthetic module catalogue and
// injectable module-step failures.
type moduleHost struct {
	setup.System
	dbErr, applyErr error
	applied         int
	recorded        *setup.ModulePlan
}

func (h *moduleHost) ModuleCatalogue() (setup.ModuleCatalogue, error) {
	return setup.ModuleCatalogue{Base: []string{"access"}, Offers: []setup.ModuleOffer{
		{Key: "health", Installed: true, Title: "Health", Group: "platform"},
		{Key: "cms", Installed: true, Title: "Pages", Group: "content"}}}, nil
}
func (h *moduleHost) CheckModules(setup.ModulePlan) ([]string, []string) { return nil, nil }
func (h *moduleHost) CheckModuleDatabase(context.Context, setup.ModulePlan) error {
	return h.dbErr
}
func (h *moduleHost) ApplyModules(context.Context, setup.ModulePlan) error {
	h.applied++
	// The run is recorded before the rename and binds to the renamed tree.
	if plan, _ := setup.LoadIntent(h.Root); plan != nil {
		h.recorded = plan
	}
	return h.applyErr
}

func TestStarterInitOptionsRefuseAMigratedDatabaseBeforeRenaming(t *testing.T) {
	for _, dry := range []bool{false, true} {
		root := checkout(t)
		var out strings.Builder
		host := &moduleHost{System: setup.System{Root: root}, dbErr: errors.New("the database already holds tables (SQLite storage/database.sqlite)")}
		ctx := optionsContext(t, hotelOptions, map[string]bool{"skip-sync": true, "dry-run": dry}, &out)
		err := (&StarterInit{Root: root, Env: local, Interactive: noTerminal, Host: host}).Handle(ctx)
		if err == nil || !strings.Contains(err.Error(), "already holds tables") {
			t.Fatalf("dry=%v err = %v", dry, err)
		}
		if dry && !strings.Contains(err.Error(), "Would refuse") {
			t.Fatalf("dry run must report the refusal: %v", err)
		}
		if raw, _ := os.ReadFile(filepath.Join(root, "go.mod")); !strings.Contains(string(raw), "module starter") || host.applied != 0 {
			t.Fatalf("dry=%v: renamed or applied before the database check", dry)
		}
	}
}

func TestStarterInitOptionsUndoTheRenameWhenTheModuleStepFails(t *testing.T) {
	root := checkout(t)
	var out strings.Builder
	host := &moduleHost{System: setup.System{Root: root}, applyErr: errors.New("verification failed; the module step was rolled back: go build failed")}
	ctx := optionsContext(t, hotelOptions, map[string]bool{"skip-sync": true}, &out)
	err := (&StarterInit{Root: root, Env: local, Interactive: noTerminal, Host: host}).Handle(ctx)
	if err == nil || !strings.Contains(err.Error(), "were undone") || !strings.Contains(err.Error(), "go run . artisan") {
		t.Fatalf("err = %v", err)
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "go.mod")); !strings.Contains(string(raw), "module starter") {
		t.Fatal("the rename was not undone")
	}
	status := exec.Command("git", "status", "--porcelain")
	status.Dir = root
	if out, _ := status.Output(); len(out) != 0 {
		t.Fatalf("tree not restored:\n%s", out)
	}
	if intent, _ := setup.LoadIntent(root); intent != nil {
		t.Fatal("the intent record outlived the undo")
	}
}

func TestStarterInitOptionsRecordTheRunAndClearItOnSuccess(t *testing.T) {
	root := checkout(t)
	var out strings.Builder
	host := &moduleHost{System: setup.System{Root: root}}
	ctx := optionsContext(t, hotelOptions, map[string]bool{"skip-sync": true}, &out)
	if err := (&StarterInit{Root: root, Env: local, Interactive: noTerminal, Host: host}).Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if host.applied != 1 || host.recorded == nil || strings.Join(host.recorded.Remove, ",") != "cms" {
		t.Fatalf("the module step did not see its run record: %+v", host.recorded)
	}
	if plan, _ := setup.LoadIntent(root); plan != nil {
		t.Fatal("the run record outlived a successful run")
	}
}

func TestStarterInitClearsAStaleRecordOnAFreshTree(t *testing.T) {
	root := checkout(t)
	// An abandoned run's record, bound to this HEAD and to a renamed tree.
	if err := setup.SaveRun(root, "starter", "github.com/acme/hotelhub", &setup.ModulePlan{Keep: []string{"health"}, Remove: []string{"cms"}}); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	host := &moduleHost{System: setup.System{Root: root}}
	options := map[string]string{"modules": "cms"}
	for k, v := range hotelOptions {
		options[k] = v
	}
	ctx := optionsContext(t, options, map[string]bool{"skip-sync": true}, &out)
	if err := (&StarterInit{Root: root, Env: local, Interactive: noTerminal, Host: host}).Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if host.recorded != nil && strings.Contains(strings.Join(host.recorded.Remove, ","), "cms") {
		t.Fatal("the stale record removed a module the user kept")
	}
}

func TestRerunCommandQuotesArguments(t *testing.T) {
	got := rerunCommand([]string{"starter:init", "--no-interaction", "--name", "Acme Desk", "--modules", "health,-cms"})
	if got != "go run . artisan starter:init --no-interaction --name 'Acme Desk' --modules health,-cms" {
		t.Fatalf("rerun = %s", got)
	}
}

// catalogueHost offers health from catalogue/ (not installed) and records
// whether catalogue/ was still there when the module step ran.
type catalogueHost struct {
	moduleHost
	catalogueAtApply bool
}

func (h *catalogueHost) ModuleCatalogue() (setup.ModuleCatalogue, error) {
	return setup.ModuleCatalogue{Base: []string{"access"}, Offers: []setup.ModuleOffer{
		{Key: "health", Title: "Health", Group: "platform"}}}, nil
}
func (h *catalogueHost) ApplyModules(ctx context.Context, plan setup.ModulePlan) error {
	_, err := os.Stat(filepath.Join(h.Root, "catalogue", "catalogue.json"))
	h.catalogueAtApply = err == nil
	h.recorded = &plan
	h.applied++
	return nil
}

// Options mode runs the module step before the starter-only cleanup, as the
// wizard does: the default selection adds health from catalogue/, which the
// cleanup then removes.
func TestStarterInitOptionsAddCatalogueModulesBeforeTheCleanup(t *testing.T) {
	root := checkout(t)
	for name, content := range map[string]string{"catalogue/catalogue.json": "{}\n", "catalogue/platform/health/module.go": "package healthmodule\n"} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.email=f@example.test", "-c", "user.name=F", "commit", "-qm", "catalogue"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	var out strings.Builder
	host := &catalogueHost{moduleHost: moduleHost{System: setup.System{Root: root}}}
	ctx := optionsContext(t, hotelOptions, map[string]bool{"skip-sync": true}, &out)
	if err := (&StarterInit{Root: root, Env: local, Interactive: noTerminal, Host: host}).Handle(ctx); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if host.applied != 1 || strings.Join(host.recorded.Add, ",") != "health" || !host.catalogueAtApply {
		t.Fatalf("module step: applied %d, plan %+v, catalogue present %v", host.applied, host.recorded, host.catalogueAtApply)
	}
	if _, err := os.Stat(filepath.Join(root, "catalogue")); !os.IsNotExist(err) {
		t.Fatal("the cleanup did not remove catalogue/ after the module step")
	}
}

// runHost records the commands of a single-mode run without running them.
type runHost struct {
	moduleHost
	commands [][]string
}

func (h *runHost) InspectDatabase(context.Context, setup.Database) (setup.DatabaseState, error) {
	return setup.DatabaseState{}, nil
}
func (h *runHost) RememberDatabase(setup.Database) error { return nil }
func (h *runHost) Run(_ context.Context, c setup.Command) error {
	h.commands = append(h.commands, c.Args)
	return nil
}

// ADR-23 R64.3 §1: single mode names the operator with --operator-email and
// never passes an owner flag; the .env names no default owner.
func TestStarterInitSingleModeNamesTheOperator(t *testing.T) {
	single := func(t *testing.T, extra map[string]string) (string, *runHost, string, error) {
		root := checkout(t)
		if err := os.WriteFile(filepath.Join(root, ".env"), []byte("AUTH_SEED_PASSWORD=Seed-password-1!\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		options := map[string]string{"organisation-mode": "single", "organisation-name": "Grand Hotel", "organisation-domain": "grand.localhost"}
		for k, v := range hotelOptions {
			options[k] = v
		}
		for k, v := range extra {
			options[k] = v
		}
		var out strings.Builder
		host := &runHost{moduleHost: moduleHost{System: setup.System{Root: root}}}
		err := (&StarterInit{Root: root, Env: local, Interactive: noTerminal, Host: host}).Handle(optionsContext(t, options, map[string]bool{"skip-sync": true}, &out))
		return root, host, out.String(), err
	}
	root, host, out, err := single(t, map[string]string{"organisation-operator-email": "operator@example.test"})
	if err != nil {
		t.Fatal(err)
	}
	var create []string
	for _, args := range host.commands {
		if args[0] == "tenant:create" {
			create = args
		}
	}
	want := []string{"tenant:create", "--name=Grand Hotel", "--slug=grand-hotel", "--domain=grand.localhost", "--operator-email=operator@example.test"}
	if strings.Join(create, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("tenant:create = %q, want %q", create, want)
	}
	env, _ := os.ReadFile(filepath.Join(root, ".env"))
	if strings.Contains(string(env), "TENANT_DEFAULT_OWNER_EMAIL") {
		t.Fatalf(".env names a default owner:\n%s", env)
	}
	if !strings.Contains(out, "Invite the owner of Grand Hotel from its People tab, signed in as operator@example.test.") {
		t.Fatalf("missing the owner next step:\n%s", out)
	}
	// The old flag is gone: its value is not read, so single mode lacks the
	// operator and nothing is written.
	root, host, _, err = single(t, map[string]string{"organisation-owner-email": "owner@example.test"})
	if err == nil || err.Error() != "single mode requires --organisation-name, --organisation-domain and --organisation-operator-email" {
		t.Fatalf("missing operator = %v", err)
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "go.mod")); !strings.Contains(string(raw), "module starter") || len(host.commands) != 0 {
		t.Fatal("a refused single-mode run wrote or ran something")
	}
	for _, flag := range (&StarterInit{}).Extend().Flags {
		if f, ok := flag.(*command.StringFlag); ok && f.Name == "organisation-owner-email" {
			t.Fatal("--organisation-owner-email is still declared")
		}
	}
}
