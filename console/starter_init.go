package console

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/charmbracelet/huh"
	goravelconsole "github.com/goravel/framework/console"
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/support/color"
	"github.com/goravel/framework/support/path"
	"github.com/gorazana/core/console/moduletools/setup"
	"github.com/gorazana/core/facades"
	"github.com/mattn/go-runewidth"
	"github.com/pterm/pterm"
)

// StarterInit names a fresh clone. Without options on a terminal it runs the
// interactive installation wizard (core/console/moduletools/setup.Wizard); with any option,
// --no-interaction or without a terminal it renames from the options exactly
// as before, for CI and scripts. --dry-run changes nothing in either mode.
type StarterInit struct {
	// Interactive overrides terminal detection (tests).
	Interactive func() bool
	// Host overrides the real system (tests).
	Host setup.Host
	// Root and Env override the project root and APP_ENV (tests).
	Root string
	Env  func() string
}

func (c *StarterInit) root() string {
	if c.Root != "" {
		return c.Root
	}
	return path.Base()
}

func (c *StarterInit) env() string {
	if c.Env != nil {
		return c.Env()
	}
	return facades.Config().GetString("app.env")
}

var initOptions = []string{"name", "module", "slug", "tenant-label", "tenant-label-plural"}

func (*StarterInit) Signature() string { return "starter:init" }
func (*StarterInit) Description() string {
	return "Install this product: interactive wizard, or rename from options (--no-interaction)"
}
func (*StarterInit) Extend() command.Extend {
	option := func(name, usage string) command.Flag {
		return &command.StringFlag{Name: name, Usage: usage}
	}
	return command.Extend{Category: "starter", Flags: []command.Flag{
		option("name", "product name, e.g. \"HotelHub\" (required without the wizard)"),
		option("module", "Go module path, e.g. github.com/acme/hotelhub (required without the wizard)"),
		option("slug", "lowercase identifier, e.g. hotelhub (required without the wizard)"),
		option("tenant-label", "word for one tenant, e.g. Hotel (required without the wizard)"),
		option("tenant-label-plural", "word for several tenants, e.g. Hotels (required without the wizard)"),
		&command.BoolFlag{Name: "keep-starter-files", Usage: "keep the starter-only files (plan history, examples, load tooling)"},
		&command.BoolFlag{Name: "skip-sync", Usage: "do not run npm run modules:sync afterwards"},
		&command.BoolFlag{Name: "no-interaction", Usage: "never prompt; rename from the options only"},
		&command.BoolFlag{Name: "dry-run", Usage: "show what would change and change nothing"},
		option("organisation-mode", "single or multi (default multi)"),
		option("organisation-name", "name of the default organisation (single mode)"),
		option("organisation-domain", "exact default organisation host (single mode)"),
		option("organisation-operator-email", "email of the first administrator, the installation operator (single mode)"),
		option("profile", "industry profile that preselects modules, labels and content packs (module:list --profile <name>)"),
		option("variant", "variant of the profile (its default otherwise)"),
		option("modules", "modules to tick (x or +x) or untick (-x) after the default and the profile, e.g. health,tasks,-cms"),
		&command.StringSliceFlag{Name: "group", Usage: "group folder for a ticked module, key=group (repeatable)"},
		&command.BoolFlag{Name: "demo", Usage: "also seed the synthetic demo data of the ticked modules (never part of db:seed)"},
	}}
}

func (c *StarterInit) Handle(ctx console.Context) error {
	if strings.EqualFold(c.env(), "production") && !setup.FreshCheckout(c.root()) {
		return errors.New(setup.Text("err.production"))
	}
	mode := ctx.Option("organisation-mode")
	if mode != "" && mode != "single" && mode != "multi" {
		return errors.New("--organisation-mode must be single or multi")
	}
	given := false
	for _, name := range initOptions {
		given = given || ctx.Option(name) != ""
	}
	interactive := c.Interactive
	if interactive == nil {
		interactive = terminal
	}
	if given || ctx.OptionBool("skip-sync") || ctx.OptionBool("no-interaction") || !interactive() {
		return c.fromOptions(ctx)
	}
	if os.Getenv("NO_COLOR") != "" {
		color.Disable()
	}
	host := c.Host
	if host == nil {
		host = setup.System{Root: c.root()}
	}
	wizard := &setup.Wizard{Console: Prompter{Ctx: ctx}, Host: host, DryRun: ctx.OptionBool("dry-run"), KeepStarterFiles: ctx.OptionBool("keep-starter-files"),
		Preset: modulePreset(ctx), OrganisationMode: mode}
	err := wizard.Run(ctx)
	if errors.Is(err, setup.ErrCancelled) {
		return nil
	}
	var failed *setup.ApplyError
	if errors.As(err, &failed) {
		// The wizard already explained the failure and the rerun command.
		return errors.New("starter:init stopped at: " + failed.Action)
	}
	return err
}

func modulePreset(ctx console.Context) setup.ModulePreset {
	return setup.ModulePreset{Profile: ctx.Option("profile"), Variant: ctx.Option("variant"), Modules: ctx.Option("modules"),
		Groups: ctx.OptionSlice("group"), Demo: ctx.OptionBool("demo")}
}

// fromOptions is the non-interactive rename, unchanged for CI and scripts.
func (c *StarterInit) fromOptions(ctx console.Context) error {
	var missing []string
	for _, name := range initOptions {
		if ctx.Option(name) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return errors.New(`Required flags "` + strings.Join(missing, ", ") + `" not set (or run starter:init on a terminal without options for the wizard)`)
	}
	options := setup.Options{
		Name:              ctx.Option("name"),
		Module:            ctx.Option("module"),
		Slug:              ctx.Option("slug"),
		TenantLabel:       ctx.Option("tenant-label"),
		TenantLabelPlural: ctx.Option("tenant-label-plural"),
	}
	mode := ctx.Option("organisation-mode")
	explicitMode := mode != ""
	if mode == "" {
		mode = "multi"
	}
	var single []setup.EnvValue
	var tenantName, operatorEmail string
	if mode == "single" {
		name, host, operator := ctx.Option("organisation-name"), ctx.Option("organisation-domain"), ctx.Option("organisation-operator-email")
		tenantName, operatorEmail = name, operator
		if name == "" || host == "" || operator == "" {
			return errors.New("single mode requires --organisation-name, --organisation-domain and --organisation-operator-email")
		}
		if err := setup.ValidName(name); err != nil {
			return err
		}
		if err := setup.ValidHost(host); err != nil {
			return err
		}
		if err := setup.ValidEmail(operator); err != nil {
			return err
		}
		// The operator is the first administrator (AUTH_SEED_*), an
		// installation account; the tenant owner is invited from the
		// tenant's People tab (ADR-23 R64.3 §1).
		single = []setup.EnvValue{{Key: "TENANT_ORGANISATION_MODE", Value: "single"}, {Key: "TENANT_DEFAULT_NAME", Value: name}, {Key: "TENANT_DEFAULT_HOST", Value: strings.ToLower(host)}, {Key: "AUTH_SEED_EMAIL", Value: operator}}
	}
	keep := ctx.OptionBool("keep-starter-files")
	var host setup.Host = setup.System{Root: c.root()}
	if c.Host != nil {
		host = c.Host
	}
	facts := host.Probe(context.Background())
	if old := facts.Values["TENANT_ORGANISATION_MODE"]; old != "" && explicitMode && old != mode {
		//lint:ignore ST1005 Preserve the established CLI diagnostic text for compatible setup failures.
		return errors.New("Changing organisation mode requires a separate migration")
	}
	if !explicitMode && facts.Values["TENANT_ORGANISATION_MODE"] == "single" {
		//lint:ignore ST1005 Preserve the established CLI diagnostic text for compatible installation retries.
		return errors.New("Retry single mode with --organisation-mode=single and its existing organisation details")
	}
	if mode == "single" {
		v := facts.Values
		db, err := setup.ResolveDatabase(c.root(), v)
		if err != nil {
			return err
		}
		// Reject a missing installation credential before any rename or migration.
		if v["TENANT_DEFAULT_NAME"] == "" && v["AUTH_SEED_PASSWORD"] == "" {
			//lint:ignore ST1005 Preserve the established CLI diagnostic text for missing installation credentials.
			return errors.New("Configure AUTH_SEED_PASSWORD before installing one organisation")
		}
		for _, h := range setup.SplitList(v["TENANT_LANDLORD_DOMAINS"]) {
			if strings.EqualFold(h, ctx.Option("organisation-domain")) {
				//lint:ignore ST1005 Preserve the established CLI diagnostic text for incompatible organisation hosts.
				return errors.New("Organisation host must differ from the recovery host")
			}
		}
		state, err := host.InspectDatabase(ctx, db)
		if err != nil {
			return err
		}
		if state.TenantCount > 1 || (state.TenantCount > 0 && v["TENANT_ORGANISATION_MODE"] != "single") {
			//lint:ignore ST1005 Preserve the established CLI diagnostic spelling and punctuation shared with setup tests.
			return errors.New("Single organisation mode requires a fresh installation or its own retry.")
		}
		if old := facts.Values["TENANT_ORGANISATION_MODE"]; old != "" && old != "single" {
			//lint:ignore ST1005 Preserve the established CLI diagnostic text for compatible setup failures.
			return errors.New("Changing organisation mode requires a separate migration")
		}
		for _, v := range single {
			if strings.HasPrefix(v.Key, "TENANT_DEFAULT_") {
				if old := facts.Values[v.Key]; old != "" && old != v.Value {
					//lint:ignore ST1005 Preserve the established CLI diagnostic text for compatible installation retries.
					return errors.New("Default organisation configuration differs from prior installation")
				}
			}
		}
		// A completed install has already cleared its seed credentials. Do not
		// reintroduce only the email on a retry without a password.
		if facts.Values["TENANT_DEFAULT_NAME"] != "" && facts.Values["AUTH_SEED_PASSWORD"] == "" {
			single = single[:len(single)-1]
		}
	}
	catalogue, err := host.ModuleCatalogue()
	if err != nil {
		return err
	}
	current, _ := setup.CurrentModule(c.root())
	renamed := current != "" && current != setup.OriginalModule
	var intent *setup.ModulePlan
	if renamed {
		if intent, err = host.LoadIntent(); err != nil {
			return err
		}
	}
	plan, notes, err := setup.SelectModules(catalogue, modulePreset(ctx), renamed, intent)
	if err != nil {
		return err
	}
	for _, note := range notes {
		ctx.Line("  " + note)
	}
	// Every check that can refuse runs before anything is written, in the
	// dry run too: the selection, its placement and the database.
	refuse := func(err error) error {
		if ctx.OptionBool("dry-run") {
			return errors.New(setup.Text("mod.would.refuse", err.Error()))
		}
		return err
	}
	problems, advice := host.CheckModules(plan)
	for _, note := range advice {
		ctx.Line("  " + note)
	}
	if len(problems) > 0 {
		return refuse(errors.New("module:check refuses this selection:\n  " + strings.Join(problems, "\n  ")))
	}
	if err := host.CheckModuleDatabase(context.Background(), plan); err != nil {
		return refuse(err)
	}
	if ctx.OptionBool("dry-run") {
		report, err := setup.Plan(c.root(), options)
		if err != nil {
			return err
		}
		ctx.Info("Dry run: would rename module " + report.OldModule + " → " + options.Module + "; files that would change: " + strconv.Itoa(len(report.Changed)))
		for _, file := range report.Changed {
			ctx.Line("  " + file)
		}
		if !keep {
			cleanup, err := setup.PlanCleanup(c.root())
			if err != nil {
				return err
			}
			ctx.Info("Would remove starter-only paths: " + strconv.Itoa(len(cleanup.Removed)))
			for _, p := range cleanup.Removed {
				ctx.Line("  " + p)
			}
			ctx.Info("Would remove starter-only passages from documents: " + strconv.Itoa(len(cleanup.Edited)))
			for _, p := range cleanup.Edited {
				ctx.Line("  " + p)
			}
		}
		if plan.Changes() {
			lines, err := host.PlanModules(plan)
			if err != nil {
				return err
			}
			ctx.Info("Would apply the module selection (kept: " + strings.Join(plan.Keep, ", ") + "):")
			for _, line := range lines {
				ctx.Line("  " + line)
			}
		}
		if !ctx.OptionBool("skip-sync") {
			ctx.Line("Would run: npm run modules:sync")
		}
		ctx.Info("Organisation mode: " + mode)
		if mode == "single" {
			ctx.Info("Would migrate, seed and provision the default organisation via tenant:create.")
		}
		ctx.Info("Nothing was changed.")
		return nil
	}
	// Record the run before the rename: a run stopped after it is completed
	// by the next one, and an undo keeps the files untracked before it.
	if err := host.SaveRun(current, options.Module, &plan); err != nil {
		return err
	}
	report, err := setup.Init(c.root(), options)
	if err != nil {
		return errors.Join(err, host.ClearIntent())
	}
	renamedNow := report.OldModule != options.Module
	// After this run's rename, a failed cleanup or module step undoes the
	// rename and cleanup, so the product never silently keeps every module.
	undo := func(cause error) error {
		if !renamedNow {
			return cause
		}
		rerun := rerunCommand(commandLine())
		if rerr := host.RestoreTree(context.Background()); rerr != nil {
			return fmt.Errorf("%w\n%s\n  %s", cause, setup.Text("mod.restore.failed", rerr.Error()), rerun)
		}
		return fmt.Errorf("%w\n%s\n  %s", cause, setup.Text("mod.restored"), rerun)
	}
	ctx.Info("Renamed module " + report.OldModule + " → " + options.Module + "; files changed: " + strconv.Itoa(len(report.Changed)))
	// The module step runs before the cleanup, as in the wizard (BuildPlan):
	// it adds modules from catalogue/, a starter-only folder the cleanup
	// then removes.
	if plan.Changes() {
		if err := host.ApplyModules(context.Background(), plan); err != nil {
			return undo(err)
		}
		ctx.Info("Applied the module selection. Kept: " + strings.Join(plan.Keep, ", ") + "; removed: " + strconv.Itoa(len(plan.Remove)) + "; moved: " + strconv.Itoa(len(plan.Moves)) + ".")
	}
	if keep {
		ctx.Info("Kept the starter-only files (--keep-starter-files).")
	} else {
		cleanup, err := setup.Cleanup(c.root())
		if err != nil {
			return undo(err)
		}
		ctx.Info("Removed starter-only paths: " + strconv.Itoa(len(cleanup.Removed)) + "; documents edited: " + strconv.Itoa(len(cleanup.Edited)))
		for _, p := range cleanup.Removed {
			ctx.Line("  - " + p)
		}
	}
	if plan.DemoRequested {
		ctx.Line("  Demo data, after creating an organisation: go run . artisan demo:seed --organisation=<domain> --size=small")
	}
	if !ctx.OptionBool("skip-sync") {
		if err := setup.SyncModules(c.root()); err != nil {
			return err
		}
		ctx.Info("Regenerated tsconfig.json and tygo.yaml (npm run modules:sync).")
	}
	if err := host.ClearIntent(); err != nil {
		return err
	}
	if explicitMode && mode == "multi" {
		if _, err := host.EnsureEnv(ctx); err != nil {
			return err
		}
		if err := host.WriteEnv(ctx, []setup.EnvValue{{Key: "TENANT_ORGANISATION_MODE", Value: "multi"}}); err != nil {
			return err
		}
	}
	if mode == "single" {
		if _, err := host.EnsureEnv(ctx); err != nil {
			return err
		}
		if err := host.WriteEnv(ctx, single); err != nil {
			return err
		}
		for _, args := range [][]string{{"migrate"}, {"modules:apply"}, {"db:seed"}, {"migrate:scoped"}, {"tenant:create", "--name=" + ctx.Option("organisation-name"), "--slug=" + setup.Slugify(ctx.Option("organisation-name")), "--domain=" + strings.ToLower(ctx.Option("organisation-domain")), "--operator-email=" + ctx.Option("organisation-operator-email")}} {
			command := setup.Command{Artisan: true, Args: args, Rebuild: true}
			if err := host.Run(ctx, command); err != nil {
				return fmt.Errorf("%s: %w", command.String(), err)
			}
			if args[0] == "migrate" {
				db, err := setup.ResolveDatabase(c.root(), nil)
				if err != nil {
					return err
				}
				if err := host.RememberDatabase(db); err != nil {
					return err
				}
			}
		}
		if err := host.WriteEnv(ctx, []setup.EnvValue{{Key: "AUTH_SEED_EMAIL", Value: ""}, {Key: "AUTH_SEED_PASSWORD", Value: "", Secret: true}}); err != nil {
			return err
		}
	}
	ctx.Info("Next steps:")
	if mode == "single" {
		ctx.Line("  - " + setup.Text("app.owner.next", tenantName, operatorEmail))
	}
	for _, step := range setup.NextSteps() {
		ctx.Line("  - " + step)
	}
	return nil
}

// rerunCommand is the command to run again, each argument shell-quoted.
func rerunCommand(args []string) string { return setup.Command{Artisan: true, Args: args}.String() }

// commandLine is this command's arguments after "artisan", for the rerun
// hint.
func commandLine() []string {
	for i, arg := range os.Args {
		if arg == "artisan" {
			return os.Args[i+1:]
		}
	}
	return []string{"starter:init"}
}

// terminal reports whether stdin and stdout are both terminals.
func terminal() bool {
	for _, f := range []*os.File{os.Stdin, os.Stdout} {
		info, err := f.Stat()
		if err != nil || info.Mode()&os.ModeCharDevice == 0 {
			return false
		}
	}
	return true
}

// Prompter adapts Goravel's console.Context to the wizard's Console port.
// Lines go through the context; questions are huh forms in Goravel's theme,
// drawn at a fixed width of at most 80 columns. A form drawn at the full
// width of a wide terminal wrapped and was redrawn without clearing, so a
// title could appear twice; a fixed width never relayouts. huh clears an
// answered form, so each answer is echoed as one plain line afterwards.
type Prompter struct {
	Ctx console.Context
	// Width overrides the terminal width (tests).
	Width int
	// Run overrides how a form runs (tests); nil runs it on the terminal.
	Run func(*huh.Form) error
}

// maxColumns is the widest the wizard draws, whatever the terminal.
const maxColumns = 80

const width = maxColumns - 4 // text wraps here, inside the two-space indent

// columns is the drawing width: the terminal's, at most maxColumns.
func (p Prompter) columns() int {
	w := p.Width
	if w <= 0 {
		w = pterm.GetTerminalWidth()
	}
	if w <= 0 || w > maxColumns {
		return maxColumns
	}
	return w
}

func (p Prompter) lines(style func(...any) string, indent, message string) {
	limit := min(width, p.columns()-len(indent))
	for _, paragraph := range strings.Split(message, "\n") {
		if len([]rune(paragraph)) <= limit {
			p.Ctx.Line(indent + style(paragraph))
			continue
		}
		// Keep a paragraph's own leading spaces on its continuation lines.
		lead := paragraph[:len(paragraph)-len(strings.TrimLeft(paragraph, " "))]
		var line string
		for _, word := range strings.Fields(paragraph) {
			if line != "" && len([]rune(line))+1+len([]rune(word)) > limit {
				p.Ctx.Line(indent + style(line))
				line = ""
			}
			if line == "" {
				line = lead + word
				continue
			}
			line += " " + word
		}
		if line != "" {
			p.Ctx.Line(indent + style(line))
		}
	}
}

// sprint is the unstyled counterpart of color.X().Sprint.
func sprint(a ...any) string {
	var b strings.Builder
	for _, v := range a {
		if s, ok := v.(string); ok {
			b.WriteString(s)
		}
	}
	return b.String()
}

func (p Prompter) rule(filler string) { p.Ctx.Line(strings.Repeat(filler, p.columns())) }

func (p Prompter) Banner(title string, lines ...string) {
	p.Ctx.NewLine()
	p.rule("═")
	p.Ctx.Line("  " + color.Green().Sprint("◆ "+title))
	for _, line := range lines {
		p.lines(color.Gray().Sprint, "    ", line)
	}
	p.rule("═")
}

func (p Prompter) Step(n, total int, title string) {
	p.Ctx.Line("  " + color.Cyan().Sprint("Step "+strconv.Itoa(n)+" of "+strconv.Itoa(total)) + color.Gray().Sprint(" — ") + color.Yellow().Sprint(title))
}

func (p Prompter) Say(tone setup.Tone, message string) {
	style := sprint
	switch tone {
	case setup.Info:
		style = color.Cyan().Sprint
	case setup.Success:
		style = color.Green().Sprint
	case setup.Warning:
		style = color.Yellow().Sprint
	case setup.Failure:
		style = color.Red().Sprint
	case setup.Comment:
		style = color.Gray().Sprint
	}
	p.lines(style, "  ", message)
}

func (p Prompter) Check(ok bool, label, detail string) {
	mark := color.Green().Sprint("✓")
	if !ok {
		mark = color.Red().Sprint("✗")
	}
	p.Ctx.Line("  " + mark + " " + label)
	if detail != "" {
		p.lines(color.Gray().Sprint, "      ", "→ "+detail)
	}
}

// Detail prints "label ..... value" across the drawing width; a value too
// long for one line goes on the next, indented.
func (p Prompter) Detail(label, value string) {
	room := p.columns() - 2 - runewidth.StringWidth(label) - 2 - runewidth.StringWidth(value) - 2
	if room < 3 {
		p.Ctx.Line("  " + label)
		p.lines(sprint, "      ", value)
		return
	}
	p.Ctx.Line("  " + label + " " + color.Gray().Sprint(strings.Repeat(".", room)) + " " + value)
}

func (p Prompter) Divider() { p.rule("─") }
func (p Prompter) NewLine() { p.Ctx.NewLine() }

// form wraps one field in a form of the fixed drawing width.
func (p Prompter) form(field huh.Field, help bool) *huh.Form {
	return huh.NewForm(huh.NewGroup(field)).WithTheme(goravelconsole.GlobalHuhTheme).WithShowHelp(help).WithWidth(p.columns())
}

func (p Prompter) run(f *huh.Form) error {
	if p.Run != nil {
		return p.Run(f)
	}
	return f.RunWithContext(p.Ctx)
}

// echo leaves the answer on screen once huh has cleared the form.
func (p Prompter) echo(question, answer string) {
	p.lines(sprint, "  ", color.Gray().Sprint(question+":")+" "+answer)
}

func (p Prompter) Ask(q setup.Prompt) (string, error) {
	answer := q.Default
	input := huh.NewInput().Title(q.Question).Description(q.Description).Placeholder(q.Placeholder).Value(&answer)
	if q.Validate != nil {
		input.Validate(q.Validate)
	}
	if err := p.run(p.form(input, false)); err != nil {
		return "", err
	}
	p.echo(q.Question, strings.TrimSpace(answer))
	return answer, nil
}

// Secret masks the input and echoes nothing.
func (p Prompter) Secret(q setup.Prompt) (string, error) {
	var answer string
	input := huh.NewInput().Title(q.Question).Description(q.Description).Placeholder(q.Placeholder).EchoMode(huh.EchoModePassword).Value(&answer)
	if q.Validate != nil {
		input.Validate(q.Validate)
	}
	if err := p.run(p.form(input, false)); err != nil {
		return "", err
	}
	return answer, nil
}

func (p Prompter) Confirm(question, description string, def bool) (bool, error) {
	if p.Ctx.Err() != nil {
		return false, p.Ctx.Err()
	}
	answer := def
	if err := p.run(p.form(huh.NewConfirm().Title(question).Description(description).Affirmative("Yes").Negative("No").Value(&answer), false)); err != nil {
		return false, err
	}
	p.echo(question, map[bool]string{true: "Yes", false: "No"}[answer])
	return answer, nil
}

func (p Prompter) Choice(question, description string, options []setup.Option, def string) (string, error) {
	answer := def
	choices := make([]huh.Option[string], len(options))
	label := map[string]string{}
	for i, o := range options {
		choices[i] = huh.NewOption(o.Label, o.Value)
		label[o.Value] = o.Label
	}
	if err := p.run(p.form(huh.NewSelect[string]().Title(question).Description(description).Options(choices...).Value(&answer), true)); err != nil {
		return "", err
	}
	p.echo(question, label[answer])
	return answer, nil
}

// MultiSelect echoes nothing: the wizard summarises the selection itself.
func (p Prompter) MultiSelect(question, description string, options []setup.Option, selected []string) ([]string, error) {
	answer := append([]string(nil), selected...)
	choices := make([]huh.Option[string], len(options))
	for i, o := range options {
		choices[i] = huh.NewOption(o.Label, o.Value).Selected(slices.Contains(selected, o.Value))
	}
	field := huh.NewMultiSelect[string]().Title(question).Description(description).Options(choices...).Height(min(len(options)+4, 20)).Value(&answer)
	if err := p.run(p.form(field, true)); err != nil {
		return nil, err
	}
	return answer, nil
}

func (p Prompter) Spin(title string, action func() error) error {
	return p.Ctx.Spinner(title+"…", console.SpinnerOption{Ctx: p.Ctx, Action: action})
}
