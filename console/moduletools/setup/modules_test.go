package setup

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	modulecatalogue "github.com/gorazana/core/console/moduletools/catalogue"
)

// menuCatalogue is a synthetic catalogue: neutral modules and a profile.
func menuCatalogue() ModuleCatalogue {
	return ModuleCatalogue{
		Base: []string{"access", "files", "jobs", "notifications", "settings"},
		Offers: []ModuleOffer{
			{Key: "health", Installed: true, Title: "Health", Group: "platform", Requires: []string{"jobs.run"}},
			{Key: "messages", Installed: true, Title: "Messages", Group: "collaboration", Requires: []string{"files.read", "jobs.run", "notifications.send", "settings.read"}},
			{Key: "directory", Installed: true, Title: "Directory", Group: "records", Requires: []string{"access.check"}},
			{Key: "reports", Installed: true, Title: "Reports", Group: "records", Requires: []string{"directory.read"}},
			{Key: "tasks", Installed: true, Title: "Tasks", Group: "collaboration", Requires: []string{}},
			{Key: "cms", Installed: true, Title: "Pages", Group: "content"},
		},
		Profiles: []modulecatalogue.Profile{{Schema: 1, Key: "sample", Title: "Sample", Summary: "Synthetic.", DefaultVariant: "small",
			Variants: []modulecatalogue.ProfileVariant{
				{Key: "small", Title: "Small", TenantLabel: modulecatalogue.TenantLabel{One: "Team", Other: "Teams"}},
				{Key: "large", Title: "Large", TenantLabel: modulecatalogue.TenantLabel{One: "Division", Other: "Divisions"}}},
			Modules: []modulecatalogue.ProfileModule{
				{Key: "reports", Mark: "required", Reason: "Dashboards."},
				{Key: "messages", Mark: "recommended", Reason: "Talk."},
				{Key: "tasks", Mark: "optional", Reason: "Follow-ups.", Variants: map[string]string{"large": "required"}},
				{Key: "rosters", Mark: "required", Reason: "Shifts."}},
			Labels: map[string]map[string]modulecatalogue.LabelValue{"reports.labels.report": {"*": {En: "Summary"}}},
			Packs:  []modulecatalogue.ProfilePack{{Key: "sample.codes", UsedBy: []string{"reports"}}, {Key: "sample.demo", UsedBy: []string{}, Demo: true}}}},
	}
}

func TestSelectionNamesRequiredCapabilitiesAndTicksOnlyChosenModules(t *testing.T) {
	s := NewSelection(menuCatalogue(), false)
	if got := strings.Join(s.Keys(), ","); got != "health" {
		t.Fatalf("default = %s", got)
	}
	notes, err := s.Tick("messages")
	if err != nil || len(notes) != 1 || notes[0] != "messages requires capabilities files.read, jobs.run, notifications.send, settings.read" {
		t.Fatalf("notes = %q, %v", notes, err)
	}
	notes, _ = s.Tick("reports")
	if s.Ticked["directory"] || strings.Join(notes, "|") != "reports requires capabilities directory.read" {
		t.Fatalf("closure notes = %q", notes)
	}
	if err := s.Untick("directory"); err != nil {
		t.Fatalf("untick needed = %v", err)
	}
	if err := s.Untick("access"); err == nil || !strings.Contains(err.Error(), "protected module") {
		t.Fatalf("untick base = %v", err)
	}
	// Unticking a dependent and its requirement together succeeds.
	_, refused := s.SetTicked([]string{"health", "messages"})
	if len(refused) != 0 || strings.Join(s.Keys(), ",") != "health,messages" {
		t.Fatalf("keys = %v refused = %v", s.Keys(), refused)
	}
	// Leaving a possible provider unticked never acquires it.
	s.Tick("reports")
	_, refused = s.SetTicked([]string{"health", "messages", "reports"})
	if len(refused) != 0 || s.Ticked["directory"] {
		t.Fatalf("refused = %v keys = %v", refused, s.Keys())
	}
	if _, err := s.Tick("payroll"); err == nil || !strings.Contains(err.Error(), "unknown module") {
		t.Fatalf("unknown = %v", err)
	}
}

func TestSelectionProfilePreselectsLocksAndPlans(t *testing.T) {
	s := NewSelection(menuCatalogue(), false)
	_, unavailable, err := s.UseProfile("sample", "large")
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(s.Keys(), ","); got != "health,messages,reports,tasks" {
		t.Fatalf("profile keys = %s", got)
	}
	if strings.Join(unavailable, ",") != "rosters" {
		t.Fatalf("unavailable = %v", unavailable)
	}
	if err := s.Untick("reports"); err == nil || !strings.Contains(err.Error(), "required by the Sample profile") {
		t.Fatalf("locked untick = %v", err)
	}
	if err := s.Untick("messages"); err != nil {
		t.Fatalf("recommended untick = %v", err)
	}
	if _, err := s.Tick("rosters"); err == nil || !strings.Contains(err.Error(), "not in the catalogue yet") {
		t.Fatalf("unavailable tick = %v", err)
	}
	if label, ok := s.TenantLabel(); !ok || label.One != "Division" {
		t.Fatalf("label = %+v", label)
	}
	if err := s.SetGroup("tasks", "work"); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"reports", "tasks", "Work", "access"} {
		if err := s.SetGroup("tasks", bad); err == nil {
			t.Errorf("group %q accepted", bad)
		}
	}
	s.Demo = true
	plan := s.Plan()
	if strings.Join(plan.Remove, ",") != "cms,directory,messages" || plan.Moves["tasks"] != "work" || !plan.DemoRequested {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.Profile.Key != "sample" || plan.Profile.Variant != "large" || plan.Profile.Labels["reports.labels.report"].En != "Summary" ||
		strings.Join(plan.Profile.Packs, ",") != "sample.codes,sample.demo" {
		t.Fatalf("profile record = %+v", plan.Profile)
	}
	if _, _, err := s.UseProfile("other", ""); err == nil || !strings.Contains(err.Error(), "choose one of: sample") {
		t.Fatalf("unknown profile = %v", err)
	}
}

func TestSelectModulesFromFlags(t *testing.T) {
	plan, notes, err := SelectModules(menuCatalogue(), ModulePreset{Modules: "+tasks,messages,-health,cms", Groups: []string{"tasks=work"}, Demo: true}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(plan.Keep, ",") != "cms,messages,tasks" || plan.Moves["tasks"] != "work" || !plan.DemoRequested {
		t.Fatalf("plan = %+v notes = %v", plan, notes)
	}
	for spec, want := range map[string]string{
		"-access": "protected module",
		"payroll": "unknown module",
		"Bad-Key": "--modules",
	} {
		if _, _, err := SelectModules(menuCatalogue(), ModulePreset{Modules: spec}, false, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %q", spec, err, want)
		}
	}
	for _, preset := range []ModulePreset{
		{Groups: []string{"tasks"}}, {Groups: []string{"cms=content2"}}, {Variant: "large"}, {Profile: "sample", Variant: "huge"},
		{Profile: "sample", Modules: "-reports"},
	} {
		if _, _, err := SelectModules(menuCatalogue(), preset, false, nil); err == nil {
			t.Errorf("preset %+v accepted", preset)
		}
	}
	// Removing a dependent and its requirement in one flag works.
	if plan, _, err := SelectModules(menuCatalogue(), ModulePreset{Modules: "reports,-directory,-reports"}, false, nil); err != nil || strings.Join(plan.Keep, ",") != "health" {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	// A rerun keeps every installed module unless told otherwise.
	if plan, _, _ := SelectModules(menuCatalogue(), ModulePreset{}, true, nil); len(plan.Remove) != 0 {
		t.Fatalf("rerun removes %v", plan.Remove)
	}
}

func TestWizardModulesStep(t *testing.T) {
	host := newHost()
	host.modules = menuCatalogue()
	host.advice = []string{`choose a provider in config/core.go: "fixtures.lookup": "<module>",`}
	script := happy()
	script[text("mod.profile")] = []string{"sample"}
	script[text("mod.variant", "sample")] = []string{"small"}
	script[text("mod.label", "Team", "Teams")] = []string{"yes"}
	// Untick the recommended module and keep the required profile module.
	script[text("mod.pick")] = []string{"health,reports,tasks"}
	script[text("mod.regroup")] = []string{"yes"}
	script[text("mod.group", "tasks")] = []string{"work"}
	w, c, err := run(t, script, host, false)
	if err != nil {
		t.Fatal(err, c.out.String())
	}
	out := c.out.String()
	for _, want := range []string{"Step 3 of 8 — Modules", "Protected modules: access, files",
		"Modules the profile suggests that are not available yet: 1.", "module:check passed", host.advice[0], "Step 8 of 8 — Done"} {
		if !strings.Contains(out, want) {
			t.Errorf("transcript lacks %q", want)
		}
	}
	// The summary includes only the chosen modules.
	picker := strings.Index(out, "? "+text("mod.pick"))
	summary := strings.Index(out, "✓ 3 modules chosen: health, reports, tasks.\n")
	if picker < 0 || summary < picker || strings.Contains(out[max(picker, 0):], " needs ") || strings.Contains(out, "rosters") {
		t.Errorf("module summary:\n%s", out)
	}
	if id := w.Answers().Identity; id.TenantLabel != "Team" || id.TenantLabelPlural != "Teams" {
		t.Fatalf("identity = %+v", id)
	}
	if len(host.applied) != 1 {
		t.Fatalf("applied = %v\n%s", host.applied, out)
	}
	plan := host.applied[0]
	if strings.Join(plan.Keep, ",") != "health,reports,tasks" || strings.Join(plan.Remove, ",") != "cms,directory,messages" || plan.Moves["tasks"] != "work" || plan.Profile.Key != "sample" {
		t.Fatalf("plan = %+v", plan)
	}
	if got := strings.Join(host.calls, "|"); !strings.HasPrefix(got, "record|rename|modules|cleanup|env|npm ci") {
		t.Fatalf("calls = %s", got)
	}
}

func TestWizardReviewBlocksARefusedSelection(t *testing.T) {
	host := newHost()
	host.modules = menuCatalogue()
	host.problems = []string{"manifest.collision tasks: route /x is claimed twice"}
	script := happy()
	script[text("rev.question")] = []string{"cancel"}
	_, c, err := run(t, script, host, false)
	if err != ErrCancelled {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(c.out.String(), "module:check refuses this selection") || strings.Contains(strings.Join(host.calls, "|"), "modules") {
		t.Fatalf("transcript:\n%s\ncalls %v", c.out.String(), host.calls)
	}
}

func TestPlanRebuildsAfterTheModuleStep(t *testing.T) {
	a := Answers{Tenant: true, TenantDomain: "demo.example.test", Identity: Options{Module: "example.test/x", TenantLabel: "Team"}, Modules: ModulePlan{Remove: []string{"cms"}, DemoRequested: true}}
	plan := BuildPlan(a, Facts{Module: "starter", StarterFiles: true})
	if plan[1].Kind != ActionModules || plan[1].Skip != "" {
		t.Fatalf("second action = %+v", plan[1])
	}
	last := plan[len(plan)-1]
	if last.Rerun != "go run . artisan demo:seed --organisation=demo.example.test --size=small" || !last.Command.Rebuild {
		t.Fatalf("demo action = %+v", last)
	}
	plan = BuildPlan(Answers{Identity: a.Identity}, Facts{Module: "starter"})
	if plan[1].Skip == "" || plan[len(plan)-1].Command.Rebuild {
		t.Fatalf("unchanged selection must skip and not rebuild: %+v", plan[1])
	}
	_ = context.Background
}

// Finding 5: a profile change drops group moves of the modules it unticks.
func TestProfileChangeDropsStaleGroupMoves(t *testing.T) {
	s := NewSelection(menuCatalogue(), false)
	s.Tick("cms")
	if err := s.SetGroup("cms", "work"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.UseProfile("sample", ""); err != nil {
		t.Fatal(err)
	}
	if plan := s.Plan(); len(plan.Moves) != 0 {
		t.Fatalf("stale moves: %v", plan.Moves)
	}
	// Plan never moves an unticked module, whatever is left in Groups.
	s.Groups["cms"] = "work"
	if plan := s.Plan(); len(plan.Moves) != 0 {
		t.Fatalf("unticked module moved: %v", plan.Moves)
	}
}

// Findings 1, 2 and 4: a rerun on a renamed tree completes a recorded plan
// instead of keeping every module.
func TestSelectModulesCompletesARecordedPlan(t *testing.T) {
	recorded := &ModulePlan{Keep: []string{"health", "tasks"}, Moves: map[string]string{"tasks": "work"},
		Profile: modulecatalogue.LockProfile{Key: "sample", Variant: "small", Labels: map[string]modulecatalogue.LabelValue{}, Packs: []string{}}}
	plan, notes, err := SelectModules(menuCatalogue(), ModulePreset{Modules: "cms"}, true, recorded)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(plan.Keep, ",") != "health,tasks" || plan.Moves["tasks"] != "work" || plan.Profile.Key != "sample" ||
		strings.Join(plan.Remove, ",") != "cms,directory,messages,reports" {
		t.Fatalf("plan = %+v", plan)
	}
	if len(notes) != 2 || !strings.Contains(notes[1], "ignored") {
		t.Fatalf("notes = %v", notes)
	}
	// Without a record, a renamed tree keeps what it has.
	if plan, _, _ := SelectModules(menuCatalogue(), ModulePreset{}, true, nil); plan.Changes() {
		t.Fatalf("keep-all plan changes the tree: %+v", plan)
	}
}

func TestResolveDatabaseFollowsTheApplication(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"DB_CONNECTION", "DB_HOST", "DB_DATABASE", "DB_SCHEMA", "DB_PORT", "DB_USERNAME", "DB_PASSWORD", "DB_SSLMODE"} {
		if v, ok := os.LookupEnv(key); ok {
			t.Cleanup(func() { os.Setenv(key, v) })
			os.Unsetenv(key)
		}
	}
	// No .env, no environment: the configuration default.
	db, err := ResolveDatabase(root, nil)
	if err != nil || db.Driver != "sqlite" || db.Path != "storage/database.sqlite" {
		t.Fatalf("default = %+v, %v", db, err)
	}
	os.WriteFile(filepath.Join(root, ".env"), []byte("DB_CONNECTION=sqlite\nDB_DATABASE=storage/other.sqlite\n"), 0o600)
	if db, _ := ResolveDatabase(root, nil); db.Path != "storage/other.sqlite" {
		t.Fatalf(".env = %+v", db)
	}
	// The process environment wins over .env and over the wizard's answers.
	t.Setenv("DB_CONNECTION", "postgres")
	t.Setenv("DB_HOST", "db.example.test")
	t.Setenv("DB_DATABASE", "product")
	t.Setenv("DB_SCHEMA", "landlord")
	db, err = ResolveDatabase(root, map[string]string{"DB_CONNECTION": "sqlite"})
	if err != nil || db.Driver != "postgres" || db.Host != "db.example.test" || db.Schema != "landlord" {
		t.Fatalf("environment = %+v, %v", db, err)
	}
	t.Setenv("DB_CONNECTION", "mysql")
	if _, err := ResolveDatabase(root, nil); err == nil || !strings.Contains(err.Error(), "cannot tell") {
		t.Fatalf("unknown driver = %v", err)
	}
}

func TestCheckModuleDatabaseRefusesAMigratedSQLiteFile(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"DB_CONNECTION", "DB_DATABASE"} {
		if v, ok := os.LookupEnv(key); ok {
			t.Cleanup(func() { os.Setenv(key, v) })
			os.Unsetenv(key)
		}
	}
	host := System{Root: root}
	plan := ModulePlan{Remove: []string{"cms"}}
	if err := host.CheckModuleDatabase(context.Background(), plan); err != nil {
		t.Fatalf("fresh install refused: %v", err)
	}
	os.MkdirAll(filepath.Join(root, "storage"), 0o755)
	os.WriteFile(filepath.Join(root, "storage", "database.sqlite"), []byte("SQLite format 3"), 0o644)
	if err := host.CheckModuleDatabase(context.Background(), plan); err == nil || !strings.Contains(err.Error(), "already holds tables") {
		t.Fatalf("migrated database accepted: %v", err)
	}
	if err := host.CheckModuleDatabase(context.Background(), ModulePlan{}); err != nil {
		t.Fatalf("a plan that removes nothing needs no check: %v", err)
	}
}

func TestWizardReviewRefusesAMigratedDatabaseBeforeRenaming(t *testing.T) {
	host := newHost()
	host.modules = menuCatalogue()
	host.dbErr = errors.New("the database already holds tables (SQLite storage/database.sqlite)")
	script := happy()
	script[text("rev.question")] = []string{"cancel"}
	_, c, err := run(t, script, host, false)
	if err != ErrCancelled || !strings.Contains(c.out.String(), "already holds tables") {
		t.Fatalf("err = %v\n%s", err, c.out.String())
	}
	if len(host.calls) != 0 {
		t.Fatalf("calls = %v", host.calls)
	}
}

func TestWizardUndoesTheRenameWhenTheModuleStepFails(t *testing.T) {
	host := newHost()
	host.modules = menuCatalogue()
	host.fail["modules"] = errors.New("verification failed; the module step was rolled back: go build failed")
	_, c, err := run(t, happy(), host, false)
	var failed *ApplyError
	if !errors.As(err, &failed) || failed.Rerun != text("app.cmd.wizard") {
		t.Fatalf("err = %v", err)
	}
	if got := strings.Join(host.calls, "|"); got != "record|rename|modules|restore" {
		t.Fatalf("calls = %s", got)
	}
	if !strings.Contains(c.out.String(), "were undone") || host.intent != nil {
		t.Fatalf("transcript:\n%s", c.out.String())
	}
}

func TestWizardCompletesARecordedPlanOnARenamedTree(t *testing.T) {
	host := newHost()
	host.modules = menuCatalogue()
	host.facts.Module = "github.com/acme/hotel"
	host.facts.GitClean = false
	host.intent = &ModulePlan{Keep: []string{"health"}}
	_, c, err := run(t, happy(), host, false)
	if err != nil {
		t.Fatal(err, c.out.String())
	}
	if len(host.applied) != 1 || strings.Join(host.applied[0].Remove, ",") != "cms,directory,messages,reports,tasks" {
		t.Fatalf("applied = %+v\n%s", host.applied, c.out.String())
	}
	if !strings.Contains(c.out.String(), text("mod.intent")) {
		t.Fatal("no notice about completing the recorded selection")
	}
}

func TestSelectionAddsTickedCatalogueModulesAndRemovesUntickedInstalledOnes(t *testing.T) {
	c := menuCatalogue()
	for i := range c.Offers {
		// After the catalogue move: health, directory and reports are in
		// catalogue/; the rest stay installed.
		switch c.Offers[i].Key {
		case "health", "directory", "reports":
			c.Offers[i].Installed = false
		}
	}
	s := NewSelection(c, true)
	if strings.Join(s.Keys(), ",") != "cms,messages,tasks" {
		t.Fatalf("a rerun keeps what is installed, nothing more: %v", s.Keys())
	}
	s = NewSelection(c, false)
	if _, err := s.Tick("reports"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetGroup("reports", "insight"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetGroup("tasks", "work"); err == nil {
		t.Fatal("an unticked module was placed")
	}
	if _, err := s.Tick("tasks"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetGroup("tasks", "work"); err != nil {
		t.Fatal(err)
	}
	plan := s.Plan()
	if strings.Join(plan.Add, ",") != "health,reports" || strings.Join(plan.Remove, ",") != "cms,messages" || !plan.Changes() {
		t.Fatalf("plan = %+v", plan)
	}
	added, moved := addedMoves(plan)
	if added["reports"] != "insight" || len(added) != 1 || moved["tasks"] != "work" || len(moved) != 1 {
		t.Fatalf("added %v, moved %v", added, moved)
	}
}

func TestSetupChecksSelectedDescriptorsAndKeepsProviderChoiceExplicit(t *testing.T) {
	root := t.TempDir()
	core, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) {
		t.Helper()
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.test/product\n\ngo 1.26.11\n\nrequire github.com/gorazana/core v0.0.0\nreplace github.com/gorazana/core => "+filepath.ToSlash(core)+"\n")
	write("package.json", "{}")
	module := func(dir, fields string) {
		t.Helper()
		key := filepath.Base(dir)
		write(dir+"/module.go", "package "+key+"\n")
		write(dir+"/module.json", `{"schema":2,"key":"`+key+`","package":"example.test/`+key+`","version":"1.0.0","core":"^0.9.0","title":"Fixture","summary":"Test fixture",`+fields+`}`)
	}
	module("modules/records/payroll", `"requires":[{"capability":"fixtures.lookup","range":"^1"},{"capability":"notes.extra","range":"^1","optional":true}]`)
	module("modules/keeper", `"protected":true,"provides":[{"capability":"keeper.read","version":"1.0"}]`)
	module("catalogue/search/locator", `"provides":[{"capability":"fixtures.lookup","version":"1.1"}]`)
	c, err := ReadModuleCatalogue(root)
	if err != nil {
		t.Fatal(err)
	}
	protected := strings.Join(c.Base, ",")
	payroll, _ := c.offer("payroll")
	locator, ok := c.offer("locator")
	if protected != "keeper" || !ok || locator.Installed || locator.Group != "" || payroll.Group != "records" || strings.Join(payroll.Requires, ",") != "fixtures.lookup" {
		t.Fatalf("invalid setup inventory: %+v", c)
	}
	s := NewSelection(c, true)
	plan := s.Plan()
	host := System{Root: root}
	problems, advice := host.CheckModules(plan)
	if strings.Join(plan.Keep, ",") != "payroll" || len(plan.Add) != 0 || len(problems) != 1 || len(advice) != 0 || !strings.Contains(problems[0], "core.capability.missing") || !strings.Contains(problems[0], "locator") {
		t.Fatalf("selection %+v, diagnostics %v", plan, problems)
	}
	module("modules/search/alternative", `"provides":[{"capability":"fixtures.lookup","version":"1.0"}]`)
	plan.Keep = append(plan.Keep, "alternative")
	if problems, advice = host.CheckModules(plan); len(problems) != 0 || len(advice) != 0 {
		t.Fatalf("selected provider did not satisfy the requirement: %v", problems)
	}
	module("modules/backup", `"provides":[{"capability":"fixtures.lookup","version":"1.0"}]`)
	plan.Keep = append(plan.Keep, "backup")
	if problems, advice = host.CheckModules(plan); len(problems) != 0 || len(advice) != 1 || !strings.Contains(advice[0], "config/core.go") || !strings.Contains(advice[0], `"fixtures.lookup": "<module>",`) {
		t.Fatalf("ambiguous providers: problems %v, advice %v", problems, advice)
	}
	if _, err := os.Stat(filepath.Join(root, "modules/locator")); !os.IsNotExist(err) {
		t.Fatalf("preflight acquired catalogue provider: %v", err)
	}
}
