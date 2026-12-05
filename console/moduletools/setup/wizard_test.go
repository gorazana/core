package setup

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// fakeConsole answers questions from a script keyed by question text and
// records everything the wizard prints. An unscripted question takes the
// default. Secret answers are recorded masked, as a terminal shows them.
type fakeConsole struct {
	answers map[string][]string
	out     strings.Builder
	asked   map[string]int
}

func newConsole(script map[string][]string) *fakeConsole {
	return &fakeConsole{answers: script, asked: map[string]int{}}
}

func (f *fakeConsole) next(q string) (string, bool) {
	f.asked[q]++
	if f.asked[q] > 25 {
		// An unscripted loop (a review that keeps sending a step back) must
		// fail the test, not hang it.
		panic(fmt.Sprintf("question asked %d times: %s\n%s", f.asked[q], q, f.out.String()))
	}
	list := f.answers[q]
	if len(list) == 0 {
		return "", false
	}
	f.answers[q] = list[1:]
	return list[0], true
}
func (f *fakeConsole) printf(format string, a ...any) { fmt.Fprintf(&f.out, format+"\n", a...) }
func (f *fakeConsole) Banner(title string, lines ...string) {
	f.printf("== %s", title)
	for _, l := range lines {
		f.printf("   %s", l)
	}
}
func (f *fakeConsole) Step(n, total int, title string) {
	f.printf("Step %d of %d — %s", n, total, title)
}
func (f *fakeConsole) Say(_ Tone, message string) { f.printf("%s", message) }
func (f *fakeConsole) Check(ok bool, label, detail string) {
	mark := map[bool]string{true: "✓", false: "✗"}[ok]
	f.printf("%s %s %s", mark, label, detail)
}
func (f *fakeConsole) Detail(label, value string) { f.printf("  %s ..... %s", label, value) }
func (f *fakeConsole) Divider()                   { f.printf("----") }
func (f *fakeConsole) NewLine()                   { f.printf("") }
func (f *fakeConsole) Ask(p Prompt) (string, error) {
	a, ok := f.next(p.Question)
	if !ok {
		a = p.Default
	}
	f.printf("? %s [%s] > %s", p.Question, p.Default, a)
	return a, nil
}
func (f *fakeConsole) Secret(p Prompt) (string, error) {
	a, _ := f.next(p.Question)
	f.printf("? %s > ********", p.Question)
	return a, nil
}
func (f *fakeConsole) Confirm(q, _ string, def bool) (bool, error) {
	a, ok := f.next(q)
	v := def
	if ok {
		v = a == "yes"
	}
	f.printf("? %s > %v", q, v)
	return v, nil
}
func (f *fakeConsole) Choice(q, _ string, options []Option, def string) (string, error) {
	a, ok := f.next(q)
	if !ok {
		a = def
	}
	f.printf("? %s > %s", q, a)
	return a, nil
}
func (f *fakeConsole) MultiSelect(q, _ string, options []Option, selected []string) ([]string, error) {
	f.printf("? %s options: %d, ticked: %s", q, len(options), strings.Join(selected, ","))
	a, ok := f.next(q)
	if !ok {
		return selected, nil
	}
	var out []string
	for _, key := range strings.Split(a, ",") {
		if key = strings.TrimSpace(key); key != "" {
			out = append(out, key)
		}
	}
	f.printf("  > %s", strings.Join(out, ","))
	return out, nil
}
func (f *fakeConsole) Spin(title string, action func() error) error {
	f.printf("~ %s", title)
	return action()
}

// fakeHost records side effects.
type fakeHost struct {
	facts            Facts
	dbErrs           []error
	fail             map[string]error
	calls            []string
	env              map[string]string
	renamed          int
	modules          ModuleCatalogue
	applied          []ModulePlan
	problems, advice []string
	dbErr            error
	intent           *ModulePlan
	restored         int
	cleared          int
	// The database check: states returned in turn (the last one repeats).
	states     []DatabaseState
	inspectErr error
	created    []string
	remembered []Database
	inspected  []Database
}

func newHost() *fakeHost {
	return &fakeHost{facts: Facts{GoVersion: "1.26.1", GoRequired: "1.26.1", NodeVersion: "22.3.0", NpmVersion: "10.9.0", Tygo: true,
		Git: true, GitClean: true, EnvExists: true, KeySet: true, Module: "starter", Values: map[string]string{"APP_NAME": "Starter"}, StarterFiles: true},
		fail: map[string]error{}, env: map[string]string{}}
}
func (h *fakeHost) Probe(context.Context) Facts { return h.facts }
func (h *fakeHost) EnsureEnv(context.Context) (bool, error) {
	h.calls = append(h.calls, "ensure-env")
	return true, nil
}
func (h *fakeHost) PlanEnv(values []EnvValue) ([]EnvChange, error) {
	var out []EnvChange
	for _, v := range values {
		out = append(out, EnvChange{EnvValue: v, Changed: h.env[v.Key] != v.Value})
	}
	return out, nil
}
func (h *fakeHost) WriteEnv(_ context.Context, values []EnvValue) error {
	h.calls = append(h.calls, "env")
	for _, v := range values {
		h.env[v.Key] = v.Value
	}
	return nil
}
func (h *fakeHost) TestDatabase(context.Context, Database) error {
	h.calls = append(h.calls, "test-db")
	if len(h.dbErrs) > 0 {
		err := h.dbErrs[0]
		h.dbErrs = h.dbErrs[1:]
		return err
	}
	return nil
}
func (h *fakeHost) TestRedis(context.Context, string, string) error {
	h.calls = append(h.calls, "test-redis")
	return nil
}
func (h *fakeHost) TestMail(context.Context, string, string) error {
	h.calls = append(h.calls, "test-mail")
	return nil
}
func (h *fakeHost) PlanRename(o Options) (Report, error) {
	return Report{OldModule: "starter", Changed: []string{"go.mod", "main.go", "config/app.go"}}, nil
}
func (h *fakeHost) Rename(context.Context, Options) (Report, error) {
	h.calls = append(h.calls, "rename")
	h.renamed++
	return Report{}, nil
}
func (h *fakeHost) PlanCleanup() (CleanupReport, error) {
	return CleanupReport{Removed: []string{"docs/starter/", "tools/loadtest/"}, Edited: []string{"README.md"}}, nil
}
func (h *fakeHost) Cleanup(context.Context) (CleanupReport, error) {
	h.calls = append(h.calls, "cleanup")
	return CleanupReport{}, h.fail["cleanup"]
}
func (h *fakeHost) ModuleCatalogue() (ModuleCatalogue, error)    { return h.modules, nil }
func (h *fakeHost) CheckModules(ModulePlan) ([]string, []string) { return h.problems, h.advice }
func (h *fakeHost) PlanModules(p ModulePlan) ([]string, error) {
	return []string{"remove " + strings.Join(p.Remove, ","), fmt.Sprintf("moves %v", p.Moves)}, nil
}
func (h *fakeHost) ApplyModules(_ context.Context, p ModulePlan) error {
	h.calls = append(h.calls, "modules")
	h.applied = append(h.applied, p)
	return h.fail["modules"]
}
func (h *fakeHost) CheckModuleDatabase(context.Context, ModulePlan) error {
	return h.dbErr
}
func (h *fakeHost) SaveRun(oldModule, newModule string, p *ModulePlan) error {
	h.calls = append(h.calls, "record")
	if p != nil && p.Changes() {
		h.intent = p
	}
	return nil
}
func (h *fakeHost) ClearIntent() error {
	h.cleared++
	h.intent = nil
	return nil
}
func (h *fakeHost) LoadIntent() (*ModulePlan, error) { return h.intent, nil }
func (h *fakeHost) RestoreTree(context.Context) error {
	h.calls = append(h.calls, "restore")
	h.restored++
	h.intent = nil
	return nil
}
func (h *fakeHost) InspectDatabase(_ context.Context, db Database) (DatabaseState, error) {
	h.inspected = append(h.inspected, db)
	if h.inspectErr != nil || len(h.states) == 0 {
		return DatabaseState{}, h.inspectErr
	}
	state := h.states[0]
	if len(h.states) > 1 {
		h.states = h.states[1:]
	}
	return state, nil
}
func (h *fakeHost) CreateDatabase(_ context.Context, db Database) error {
	h.created = append(h.created, db.Name)
	return h.fail["createdb"]
}
func (h *fakeHost) RememberDatabase(db Database) error {
	h.remembered = append(h.remembered, db)
	return nil
}
func (h *fakeHost) LogFile() string { return LogPath }
func (h *fakeHost) Run(_ context.Context, c Command) error {
	h.calls = append(h.calls, c.String())
	return h.fail[c.String()]
}

const (
	adminPassword = "Correct-Horse-9"
	dbPassword    = "pg-Secret-42"
)

// happy answers the questions that have no usable default.
func happy() map[string][]string {
	return map[string][]string{
		text("id.name"):     {"Hotel Hub"},
		text("id.label"):    {"Hotel"},
		text("adm.email"):   {"admin@example.test"},
		text("adm.pass"):    {adminPassword},
		text("adm.confirm"): {adminPassword},
	}
}

func run(t *testing.T, script map[string][]string, host *fakeHost, dry bool) (*Wizard, *fakeConsole, error) {
	t.Helper()
	c := newConsole(script)
	w := &Wizard{Console: c, Host: host, DryRun: dry}
	err := w.Run(context.Background())
	for _, secret := range []string{adminPassword, dbPassword, "smtp-Pass-7"} {
		if strings.Contains(c.out.String(), secret) {
			t.Fatalf("secret %q printed:\n%s", secret, c.out.String())
		}
	}
	return w, c, err
}

func TestWizardHappyPathSQLite(t *testing.T) {
	host := newHost()
	w, c, err := run(t, happy(), host, false)
	if err != nil {
		t.Fatal(err, c.out.String())
	}
	want := []string{"record", "rename", "cleanup", "env", "npm ci", "npm run types", "npm run build", "go run . artisan migrate", "go run . artisan modules:apply", "go run . artisan db:seed", "env", "go run . artisan tenant:migrate --all"}
	if strings.Join(host.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls = %q", host.calls)
	}
	id := w.Answers().Identity
	if id != (Options{Name: "Hotel Hub", Slug: "hotel-hub", Module: "github.com/hotel-hub/hotel-hub", TenantLabel: "Hotel", TenantLabelPlural: "Hotels"}) {
		t.Fatalf("identity = %+v", id)
	}
	for key, value := range map[string]string{"APP_NAME": "Hotel Hub", "DB_CONNECTION": "sqlite", "DB_DATABASE": "storage/database.sqlite",
		"APP_URL": "http://localhost:3000", "APP_PORT": "3000", "TENANT_LANDLORD_DOMAINS": "localhost,127.0.0.1", "SESSION_DRIVER": "file",
		"CACHE_STORE": "memory", "MAIL_HOST": "", "AUTH_SEED_NAME": "Administrator", "AUTH_SEED_PASSWORD": "", "AUTH_SEED_EMAIL": ""} {
		if host.env[key] != value {
			t.Errorf("%s = %q, want %q", key, host.env[key], value)
		}
	}
	out := c.out.String()
	for _, want := range []string{"Step 1 of 8 — Preflight checks", "Step 6 of 8 — Review", "Step 8 of 8 — Done", "Hotel Hub is ready",
		"Platform sign-in ..... http://localhost:3000/login", "Administrator ..... admin@example.test", "Password ..... ••••", "What's next"} {
		if !strings.Contains(out, want) {
			t.Errorf("transcript lacks %q", want)
		}
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "?") || strings.HasPrefix(line, "  ") {
			continue // prompts and details are laid out by the adapter
		}
		if n := len([]rune(line)); n > 80 {
			t.Errorf("line of %d columns: %q", n, line)
		}
	}
}

func TestWizardPostgresFailureThenRetry(t *testing.T) {
	host := newHost()
	host.dbErrs = []error{errors.New("password authentication failed for user \"hotel_hub\" (" + dbPassword + ")")}
	script := happy()
	script[text("env.db")] = []string{"postgres"}
	script[text("env.pg.password")] = []string{dbPassword}
	script[text("env.retry")] = []string{"again"}
	w, c, err := run(t, script, host, false)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(strings.Join(host.calls, "|"), "test-db"); n != 2 {
		t.Fatalf("tested %d times", n)
	}
	out := c.out.String()
	// One clear result per attempt: who, where, what failed in plain words,
	// the driver's message indented after it.
	want := "✗ Could not connect to PostgreSQL as hotel_hub (database hotel_hub on 127.0.0.1:5432).\n" +
		"  The password for the user \"hotel_hub\" was refused.\n" +
		"    password authentication failed for user \"hotel_hub\" (••••)\n"
	if !strings.Contains(out, want) || !strings.Contains(out, "✓ Connected to PostgreSQL as hotel_hub: database hotel_hub on 127.0.0.1:5432.") {
		t.Fatalf("transcript:\n%s", out)
	}
	db := w.Answers().DB
	if db.Driver != "postgres" || db.Name != "hotel_hub" || db.User != "hotel_hub" || db.Host != "127.0.0.1" || db.Port != "5432" || host.env["DB_PASSWORD"] != dbPassword {
		t.Fatalf("db = %+v env %q", db, host.env["DB_CONNECTION"])
	}
}

func TestWizardPostgresFailureThenEditThenSkip(t *testing.T) {
	host := newHost()
	host.dbErrs = []error{errors.New("connection refused"), errors.New("connection refused")}
	script := happy()
	script[text("env.db")] = []string{"postgres"}
	script[text("env.pg.port")] = []string{"5432", "6543"}
	script[text("env.pg.password")] = []string{dbPassword, ""} // second time keeps it
	script[text("env.retry")] = []string{"edit", "skip"}
	w, c, err := run(t, script, host, false)
	if err != nil {
		t.Fatal(err)
	}
	if w.Answers().DB.Port != "6543" || w.Answers().DB.Password != dbPassword || !strings.Contains(c.out.String(), text("env.skipped")) {
		t.Fatalf("db = %+v", w.Answers().DB)
	}
}

func TestWizardRepromptsInvalidInput(t *testing.T) {
	host := newHost()
	script := happy()
	script[text("id.name")] = []string{`Bad"Name`, "Hotel Hub"}
	script[text("id.slug")] = []string{"Hotel Hub", "hotelhub"}
	script[text("id.module")] = []string{"github.com/Acme", "github.com/acme/hotelhub"}
	script[text("env.url")] = []string{"localhost", "https://hub.example.test"}
	script[text("adm.email")] = []string{"not-an-email", "admin@example.test"}
	script[text("adm.pass")] = []string{"short", adminPassword, adminPassword}
	script[text("adm.confirm")] = []string{"Different-Pass-1", adminPassword}
	w, c, err := run(t, script, host, false)
	if err != nil {
		t.Fatal(err, c.out.String())
	}
	out := c.out.String()
	for _, key := range []string{"v.name", "v.slug", "v.module", "v.url", "v.email", "v.password", "adm.mismatch"} {
		if !strings.Contains(out, "✗ "+text(key)) {
			t.Errorf("no inline error %s", key)
		}
	}
	a := w.Answers()
	if a.Identity.Slug != "hotelhub" || a.Identity.Module != "github.com/acme/hotelhub" || a.URL != "https://hub.example.test" ||
		a.Domains != "hub.example.test" || host.env["APP_PORT"] != "" {
		t.Fatalf("answers = %+v", a)
	}
}

func TestWizardGivesUpAfterRepeatedInvalidInput(t *testing.T) {
	script := happy()
	script[text("id.name")] = []string{`"`, `"`, `"`, `"`, `"`}
	_, _, err := run(t, script, newHost(), false)
	if !errors.Is(err, ErrAttempts) {
		t.Fatalf("err = %v", err)
	}
}

func TestWizardReviewGoBackChangeApply(t *testing.T) {
	host := newHost()
	script := happy()
	script[text("id.name")] = []string{"Hotel Hub", "School Hub"}
	script[text("id.label")] = []string{"Hotel", "School"}
	script[text("rev.question")] = []string{"identity", "admin", "apply"}
	script[text("adm.pass")] = []string{adminPassword, ""} // the revisit keeps the password
	w, c, err := run(t, script, host, false)
	if err != nil {
		t.Fatal(err)
	}
	id := w.Answers().Identity
	if id.Name != "School Hub" || id.Slug != "school-hub" || id.TenantLabelPlural != "Schools" || host.env["APP_NAME"] != "School Hub" || host.env["AUTH_SEED_EMAIL"] != "" {
		t.Fatalf("identity = %+v", id)
	}
	if c.asked[text("rev.question")] != 3 || c.asked[text("adm.confirm")] != 1 || c.asked[text("env.url")] != 1 {
		t.Fatalf("asked = %v", c.asked)
	}
}

func TestWizardMigrateFailureShowsRerunCommand(t *testing.T) {
	host := newHost()
	host.fail["go run . artisan migrate"] = errors.New("exit status 1\nno such table: secret " + adminPassword)
	_, c, err := run(t, happy(), host, false)
	var failed *ApplyError
	if !errors.As(err, &failed) || failed.Rerun != "go run . artisan migrate" || strings.Contains(err.Error(), adminPassword) {
		t.Fatalf("err = %v", err)
	}
	out := c.out.String()
	for _, want := range []string{"✗ Stopped: Run landlord migrations failed.", "✓ Write .env (mode 0600)", "✓ Build the frontend",
		"Full output: storage/logs/starter-init.log", "Fix the cause, then run the wizard again; it skips what is done:\n  go run . artisan starter:init\n",
		"or run only the failed step:\n  go run . artisan migrate", "Not run yet: Apply module lifecycle and installation catalogue; Seed permissions, roles and the administrator; Remove the administrator password from .env; Migrate tenant stores."} {
		if !strings.Contains(out, want) {
			t.Errorf("transcript lacks %q:\n%s", want, out)
		}
	}
	// The completed actions are listed once, as they run, never again in
	// the failure summary.
	if n := strings.Count(out, "✓ Write .env (mode 0600)"); n != 1 {
		t.Errorf("completed action listed %d times:\n%s", n, out)
	}
	if strings.Contains(strings.Join(host.calls, "|"), "db:seed") || strings.Contains(out, "is ready") {
		t.Fatal("ran past the failure")
	}
}

func TestWizardRerunSkipsRename(t *testing.T) {
	host := newHost()
	host.facts.Module = "github.com/acme/hotelhub"
	host.facts.GitClean = false
	host.facts.Values = map[string]string{"APP_NAME": "Hotel Hub", "APP_TENANT_LABEL": "Hotel", "APP_TENANT_LABEL_PLURAL": "Hotels", "AUTH_SEED_NAME": "Owner"}
	script := happy()
	delete(script, text("id.name"))
	delete(script, text("id.label"))
	w, c, err := run(t, script, host, false)
	if err != nil {
		t.Fatal(err, c.out.String())
	}
	if host.renamed != 0 || w.Answers().Identity.Module != "github.com/acme/hotelhub" || w.Answers().AdminName != "Owner" {
		t.Fatalf("renamed %d, answers %+v", host.renamed, w.Answers())
	}
	out := c.out.String()
	if !strings.Contains(out, "✓ Already renamed to github.com/acme/hotelhub") || !strings.Contains(out, "✓ Rename skipped: the tree is already github.com/acme/hotelhub") {
		t.Fatalf("transcript:\n%s", out)
	}
}

func TestWizardCreatesEnvAndFirstTenant(t *testing.T) {
	host := newHost()
	host.facts.EnvExists, host.facts.KeySet = false, false
	script := happy()
	script[text("app.tenant", "hotel")] = []string{"yes"}
	script[text("app.t.name", "Hotel")] = []string{"Grand Hotel"}
	script[text("app.t.domain", "Hotel")] = []string{"localhost", "grand.localhost"}
	script[text("env.session")] = []string{"redis"}
	script[text("env.mail")] = []string{"smtp"}
	script[text("env.smtp.host")] = []string{"smtp.example.test"}
	script[text("env.smtp.pass")] = []string{"smtp-Pass-7"}
	script[text("env.smtp.from")] = []string{"hello@example.test"}
	_, c, err := run(t, script, host, false)
	if err != nil {
		t.Fatal(err)
	}
	calls := strings.Join(host.calls, "|")
	for _, want := range []string{"ensure-env", "test-redis", "test-mail", "go run . artisan tenant:create '--name=Grand Hotel' --slug=grand-hotel --domain=grand.localhost --owner-email=admin@example.test"} {
		if !strings.Contains(calls, want) {
			t.Errorf("calls lack %q: %s", want, calls)
		}
	}
	if host.env["MAIL_PASSWORD"] != "smtp-Pass-7" || host.env["REDIS_HOST"] != "127.0.0.1" || host.env["MAIL_FROM_NAME"] != "Hotel Hub" {
		t.Fatalf("env = %v", host.env)
	}
	if !strings.Contains(c.out.String(), "Hotel sign-in ..... http://grand.localhost:3000/login") || !strings.Contains(c.out.String(), text("app.t.taken")) {
		t.Fatal(c.out.String())
	}
}

func TestWizardDryRunChangesNothing(t *testing.T) {
	host := newHost()
	script := happy()
	script[text("app.tenant", "hotel")] = []string{"yes"}
	script[text("app.t.name", "Hotel")] = []string{"Grand Hotel"}
	script[text("env.db")] = []string{"postgres"}
	script[text("env.pg.password")] = []string{dbPassword}
	_, c, err := run(t, script, host, true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(host.calls, "|") != "test-db" {
		t.Fatalf("dry run had side effects: %v", host.calls)
	}
	out := c.out.String()
	for _, want := range []string{"Would rewrite 3 tracked files (module starter → github.com/hotel-hub/hotel-hub):", "  go.mod",
		"DB_PASSWORD ..... ••••", "AUTH_SEED_PASSWORD ..... ••••", "APP_NAME ..... Hotel Hub", "Install frontend dependencies ..... npm ci",
		"Build the frontend ..... npm run build", "..... go run . artisan migrate", "..... go run . artisan db:seed", "..... go run . artisan tenant:migrate --all", "Remove the administrator password from .env ..... AUTH_SEED_EMAIL=, AUTH_SEED_PASSWORD=",
		"Create the first hotel ..... go run . artisan tenant:create '--name=Grand Hotel'", text("dry.nothing"),
		text("dry.cleanup", 2), "  docs/starter/", "  tools/loadtest/", text("dry.cleanup.edit", 1), "  README.md"} {
		if !strings.Contains(out, want) {
			t.Errorf("plan lacks %q:\n%s", want, out)
		}
	}
}

func TestPlanRemovesStarterFilesAfterTheModuleStep(t *testing.T) {
	a := Answers{Identity: hotel}
	plan := BuildPlan(a, Facts{Module: "starter", StarterFiles: true})
	if plan[0].Kind != ActionRename || plan[1].Kind != ActionModules || plan[2].Kind != ActionCleanup || plan[3].Kind != ActionEnv || plan[2].Skip != "" {
		t.Fatalf("order: %+v", plan[:3])
	}
	if got := BuildPlan(a, Facts{Module: "starter"})[2].Skip; got != text("app.cleanup.none") {
		t.Fatalf("nothing left: skip = %q", got)
	}
	a.KeepStarterFiles = true
	if got := BuildPlan(a, Facts{Module: "starter", StarterFiles: true})[2].Skip; got != text("app.cleanup.kept") {
		t.Fatalf("kept: skip = %q", got)
	}
}

func TestWizardKeepStarterFiles(t *testing.T) {
	host := newHost()
	c := newConsole(happy())
	w := &Wizard{Console: c, Host: host, KeepStarterFiles: true}
	if err := w.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(host.calls, "|"), "cleanup") || !strings.Contains(c.out.String(), text("app.cleanup.kept")) {
		t.Fatalf("calls %v\n%s", host.calls, c.out.String())
	}
}

func TestWizardReviewOffersDryRun(t *testing.T) {
	host := newHost()
	script := happy()
	script[text("rev.question")] = []string{"dry"}
	_, c, err := run(t, script, host, false)
	if err != nil || len(host.calls) != 0 || !strings.Contains(c.out.String(), text("dry.nothing")) {
		t.Fatalf("err %v calls %v", err, host.calls)
	}
}

func TestWizardCancelAtReview(t *testing.T) {
	host := newHost()
	script := happy()
	script[text("rev.question")] = []string{"cancel"}
	_, c, err := run(t, script, host, false)
	if !errors.Is(err, ErrCancelled) || len(host.calls) != 0 || !strings.Contains(c.out.String(), text("rev.cancelled")) {
		t.Fatalf("err %v calls %v", err, host.calls)
	}
}

func TestPreflightReportsFailuresWithFixes(t *testing.T) {
	host := newHost()
	host.facts.GoVersion, host.facts.NodeVersion, host.facts.NpmVersion, host.facts.GitClean = "1.25.0", "", "", false
	script := map[string][]string{text("pre.continue"): {"no"}}
	_, c, err := run(t, script, host, false)
	if !errors.Is(err, ErrCancelled) {
		t.Fatal(err)
	}
	out := c.out.String()
	for _, want := range []string{"✗ Go 1.25.0 (go.mod needs 1.26.1)", text("pre.go.fix", "1.26.1"), "✗ Node.js not found", text("pre.node.fix"), "✗ npm not found",
		"✗ Git working tree has uncommitted changes", text("pre.git.fix")} {
		if !strings.Contains(out, want) {
			t.Errorf("preflight lacks %q", want)
		}
	}
}

func TestEveryTextKeyExists(t *testing.T) {
	for key := range catalogue {
		if strings.TrimSpace(text(key)) == "" {
			t.Errorf("%s is empty", key)
		}
	}
	defer func() {
		if recover() == nil {
			t.Fatal("missing key did not panic")
		}
	}()
	text("no.such.key")
}

func TestHelpers(t *testing.T) {
	for in, want := range map[string]string{"Hotel": "Hotels", "Company": "Companies", "School": "Schools", "Day": "Days", "Branch": "Branches", "Tenant": "Tenants"} {
		if got := Pluralize(in); got != want {
			t.Errorf("Pluralize(%s) = %s", in, got)
		}
	}
	for in, want := range map[string]string{"Hotel Hub": "hotel-hub", "  ACME  Cloud!! ": "acme-cloud", "9lives": "lives", "Café": "caf"} {
		if got := Slugify(in); got != want {
			t.Errorf("Slugify(%q) = %q", in, got)
		}
	}
	for have, want := range map[[2]string]bool{{"1.26.1", "1.26.1"}: true, {"go1.27rc1", "1.26.1"}: true, {"1.25.9", "1.26"}: false, {"22.3.0", "20"}: true, {"", "1"}: false} {
		if VersionAtLeast(have[0], have[1]) != want {
			t.Errorf("VersionAtLeast(%v) != %v", have, want)
		}
	}
	if ValidPassword("seven77") == nil || ValidPassword(strings.Repeat("é", 37)) == nil || ValidPassword("eight888") != nil {
		t.Error("password rule")
	}
	if (Command{Artisan: true, Args: []string{"tenant:create", "--name=It's"}}).String() != `go run . artisan tenant:create '--name=It'\''s'` {
		t.Error("shell quoting")
	}
}

// TestWizardStopsOnAnotherInstallationsTablesAndOffersANewDatabase is the
// owner's failure: the server's default postgres database held the tables
// of an earlier attempt with Comments. Step 4 now says so before anything
// is written and creates a dedicated database named after the product.
func TestWizardStopsOnAnotherInstallationsTablesAndOffersANewDatabase(t *testing.T) {
	host := newHost()
	leftovers := DatabaseState{Tables: []string{"comments_threads", "migrations", "users"}, CanCreate: true}
	host.states = []DatabaseState{leftovers, {Missing: true}, {}}
	script := happy()
	script[text("env.db")] = []string{"postgres"}
	script[text("env.pg.name")] = []string{"postgres"}
	script[text("env.pg.password")] = []string{dbPassword}
	w, c, err := run(t, script, host, false)
	if err != nil {
		t.Fatal(err, c.out.String())
	}
	out := c.out.String()
	for _, want := range []string{"✗ The PostgreSQL database postgres on 127.0.0.1:5432 (user hotel_hub) already holds 3 tables",
		"comments_threads, migrations, users", "? What now? > new", "✓ Created the empty database hotel_hub (owner hotel_hub).",
		"✓ The database is empty: ready for a new installation."} {
		if !strings.Contains(out, want) {
			t.Errorf("transcript lacks %q:\n%s", want, out)
		}
	}
	if w.Answers().DB.Name != "hotel_hub" || host.env["DB_DATABASE"] != "hotel_hub" || strings.Join(host.created, ",") != "hotel_hub" {
		t.Fatalf("db = %+v, created %v", w.Answers().DB, host.created)
	}
	if len(host.remembered) != 1 || host.remembered[0].Name != "hotel_hub" {
		t.Fatalf("remembered %+v", host.remembered)
	}
}

// TestWizardApplyStopsBeforeAnyChangeOnAForeignDatabase: the backstop runs
// before the run record, the rename and every command.
func TestWizardApplyStopsBeforeAnyChangeOnAForeignDatabase(t *testing.T) {
	host := newHost()
	host.states = []DatabaseState{{}, {}, {Tables: []string{"comments_threads"}}}
	_, c, err := run(t, happy(), host, false)
	var failed *ApplyError
	if !errors.As(err, &failed) || failed.Action != text("db.check") {
		t.Fatalf("err = %v\n%s", err, c.out.String())
	}
	if len(host.calls) != 0 || len(host.remembered) != 0 {
		t.Fatalf("changed something: %v", host.calls)
	}
	if out := c.out.String(); !strings.Contains(out, "Nothing was changed. Fix the database, then run the wizard again:") || !strings.Contains(out, "storage/hotel_hub.sqlite") {
		t.Fatalf("transcript:\n%s", out)
	}
}

// TestWizardRerunContinuesOnItsOwnTables: tables this checkout recorded
// are a re-run, not a refusal.
func TestWizardRerunContinuesOnItsOwnTables(t *testing.T) {
	host := newHost()
	host.states = []DatabaseState{{Tables: []string{"migrations", "users"}, Recorded: true}}
	_, c, err := run(t, happy(), host, false)
	if err != nil || !strings.Contains(c.out.String(), "holds this product's 2 tables from an earlier run") {
		t.Fatalf("err = %v\n%s", err, c.out.String())
	}
}

// TestWizardCreatesAMissingDatabase: a database that does not exist yet is
// offered to be created, then tested again.
func TestWizardCreatesAMissingDatabase(t *testing.T) {
	host := newHost()
	host.dbErrs = []error{errors.New(`FATAL: database "hotel_hub" does not exist (SQLSTATE 3D000)`)}
	script := happy()
	script[text("env.db")] = []string{"postgres"}
	script[text("env.pg.password")] = []string{dbPassword}
	_, c, err := run(t, script, host, false)
	out := c.out.String()
	if err != nil || strings.Join(host.created, ",") != "hotel_hub" || !strings.Contains(out, "The database \"hotel_hub\" does not exist yet.") ||
		!strings.Contains(out, "? What now? > create") || !strings.Contains(out, "✓ Connected to PostgreSQL as hotel_hub") {
		t.Fatalf("err = %v created %v\n%s", err, host.created, out)
	}
}

// TestWizardUsesTheSchemaAndSSLModeOfEnv: the check looks where migrate
// will write (DB_SCHEMA) and connects as the application does (DB_SSLMODE);
// both are written back to .env.
func TestWizardUsesTheSchemaAndSSLModeOfEnv(t *testing.T) {
	host := newHost()
	host.facts.Values = map[string]string{"APP_NAME": "Starter", "DB_SCHEMA": "app", "DB_SSLMODE": "require"}
	script := happy()
	script[text("env.db")] = []string{"postgres"}
	script[text("env.pg.password")] = []string{dbPassword}
	if _, c, err := run(t, script, host, false); err != nil {
		t.Fatal(err, c.out.String())
	}
	if len(host.inspected) == 0 {
		t.Fatal("never inspected")
	}
	for _, db := range host.inspected {
		if db.Schema != "app" || db.SSLMode != "require" {
			t.Fatalf("inspected %+v", db)
		}
	}
	if host.env["DB_SCHEMA"] != "app" || host.env["DB_SSLMODE"] != "require" {
		t.Fatalf("env %v", host.env)
	}
}

// TestWizardDryRunCreatesNoDatabase: a dry run says it would create the
// database and creates nothing.
func TestWizardDryRunCreatesNoDatabase(t *testing.T) {
	host := newHost()
	host.dbErrs = []error{errors.New(`FATAL: database "hotel_hub" does not exist (SQLSTATE 3D000)`)}
	host.states = []DatabaseState{{Missing: true}}
	script := happy()
	script[text("env.db")] = []string{"postgres"}
	script[text("env.pg.password")] = []string{dbPassword}
	_, c, err := run(t, script, host, true)
	if err != nil || len(host.created) != 0 || len(host.remembered) != 0 || !strings.Contains(c.out.String(), "Dry run: would create the database hotel_hub") {
		t.Fatalf("err %v created %v\n%s", err, host.created, c.out.String())
	}
}

// TestWizardRecordsTheDatabaseOnlyAfterLandlordMigrations: a run that
// stops before or at migrate leaves no record, so a re-run does not take
// someone else's tables for its own.
func TestWizardRecordsTheDatabaseOnlyAfterLandlordMigrations(t *testing.T) {
	host := newHost()
	host.fail["go run . artisan migrate"] = errors.New("exit status 1")
	if _, _, err := run(t, happy(), host, false); err == nil || len(host.remembered) != 0 {
		t.Fatalf("err %v remembered %v", err, host.remembered)
	}
	host = newHost()
	if _, _, err := run(t, happy(), host, false); err != nil || len(host.remembered) != 1 {
		t.Fatalf("err %v remembered %v", err, host.remembered)
	}
}

// The committed generated types describe the starter's own modules: the
// plan regenerates them for the product's selection after npm ci and before
// the build type-checks them (a catalogue module with stale types once broke
// the first build of a new product).
func TestPlanRegeneratesTypesBeforeTheBuild(t *testing.T) {
	a := Answers{Identity: hotel, Build: true}
	var order []string
	for _, action := range BuildPlan(a, Facts{Module: "starter", StarterFiles: true}) {
		if action.Kind == ActionCommand && !action.Command.Artisan {
			order = append(order, strings.Join(action.Command.Args, " "))
		}
	}
	if want := []string{"npm ci", "npm run types", "npm run build"}; !slices.Equal(order, want) {
		t.Fatalf("npm steps = %q, want %q", order, want)
	}
	a.Build = false
	for _, action := range BuildPlan(a, Facts{Module: "starter"}) {
		if action.Kind == ActionCommand && !action.Command.Artisan {
			t.Fatalf("no build, yet %q runs", action.Command.Args)
		}
	}
}

func TestPreflightReportsMissingTygoWithoutStopping(t *testing.T) {
	host := newHost()
	host.facts.Tygo = false
	_, c, err := run(t, happy(), host, false)
	if err != nil {
		t.Fatal(err)
	}
	if out := c.out.String(); !strings.Contains(out, text("pre.tygo.missing")) || !strings.Contains(out, text("pre.tygo.fix")) {
		t.Fatalf("preflight lacks the tygo hint:\n%s", out)
	}
	if got := FailureReason("sh: 1: tygo: not found"); got != text("why.tygo") {
		t.Fatalf("FailureReason = %q", got)
	}
}

func TestSingleOrganisationPlan(t *testing.T) {
	a := Answers{OrganisationMode: "single", Tenant: true, TenantName: "Example Organisation", TenantDomain: "example.localhost", AdminEmail: "owner@example.test"}
	plan := BuildPlan(a, Facts{})
	create, forget := -1, -1
	for i, step := range plan {
		if step.Kind == ActionCommand && len(step.Command.Args) > 0 && step.Command.Args[0] == "tenant:create" {
			create = i
		}
		if step.Kind == ActionForgetSeed {
			forget = i
		}
	}
	if create < 0 || forget <= create {
		t.Fatalf("owner seed credentials cleared before provisioning: %v", plan)
	}
}

func TestSingleWizardRefusesTwoExistingOrganisations(t *testing.T) {
	host := newHost()
	host.states = []DatabaseState{{Tables: []string{"tenants"}, TenantCount: 2}}
	w := &Wizard{Console: newConsole(happy()), Host: host, answers: Answers{OrganisationMode: "single", DB: Database{Driver: "sqlite"}}, facts: host.facts}
	err := w.guardDatabase(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Single organisation mode") {
		t.Fatalf("error: %v", err)
	}
	if len(host.calls) != 0 {
		t.Fatalf("unexpected writes: %v", host.calls)
	}
}

func TestSingleWizardReviewsBeforeApplyAndMasksOwnerCredential(t *testing.T) {
	for _, dry := range []bool{true, false} {
		host := newHost()
		script := happy()
		script["Organisation mode"] = []string{"single"}
		script[text("app.t.name", "Hotel")] = []string{"Northwind"}
		script[text("app.t.domain", "Hotel")] = []string{"northwind.localhost"}
		w, c, err := run(t, script, host, dry)
		if err != nil {
			t.Fatal(err, c.out.String())
		}
		if w.Answers().TenantDomain != "northwind.localhost" || !w.Answers().Tenant {
			t.Fatalf("answers: %v", w.Answers().TenantDomain)
		}
		out := c.out.String()
		if !strings.Contains(out, "Default organisation ..... Northwind") || !strings.Contains(out, "Organisation domain ..... northwind.localhost") {
			t.Fatal("missing review details")
		}
		if dry && len(host.calls) != 0 {
			t.Fatalf("dry-run effects: %v", host.calls)
		}
		if !dry && (host.env["TENANT_ORGANISATION_MODE"] != "single" || host.env["AUTH_SEED_PASSWORD"] != "") {
			t.Fatal("mode or seed clearance wrong")
		}
	}
}
