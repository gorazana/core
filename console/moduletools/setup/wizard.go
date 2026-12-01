package setup

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gorazana/core/module"
)

// This file is the interactive starter:init wizard: a small state machine
// over two ports. Console is the terminal (core/console adapts Goravel's
// console.Context to it); Host performs every side effect (System is the real
// one). Both are replaced by fakes in the tests, so the wizard is pure Go.

// StarterVersion is shown in the wizard's header.
const StarterVersion = "v" + module.StarterVersion

// OriginalModule is the starter's own Go module path; any other module in
// go.mod means starter:init has already renamed the tree.
const OriginalModule = "starter"

// Tone selects how the console adapter styles a line.
type Tone int

const (
	Plain Tone = iota
	Info
	Success
	Warning
	Failure
	Comment
)

// Prompt is one text question.
type Prompt struct {
	Question, Description, Default, Placeholder string
	Validate                                    func(string) error
}

// Option is one answer of a choice question.
type Option struct{ Label, Value string }

// Console is the terminal the wizard writes to and reads from.
type Console interface {
	Banner(title string, lines ...string)
	Step(n, total int, title string)
	Say(tone Tone, message string)
	Check(ok bool, label, detail string)
	Detail(label, value string)
	Divider()
	NewLine()
	Ask(p Prompt) (string, error)
	Secret(p Prompt) (string, error)
	Confirm(question, description string, def bool) (bool, error)
	Choice(question, description string, options []Option, def string) (string, error)
	// MultiSelect asks for a set of options; selected are ticked at first.
	MultiSelect(question, description string, options []Option, selected []string) ([]string, error)
	Spin(title string, action func() error) error
}

// Facts are what preflight found.
type Facts struct {
	GoVersion, GoRequired    string
	NodeVersion, NpmVersion  string
	Tygo                     bool // tygo (npm run types) is on PATH or in $(go env GOPATH)/bin
	Git, GitClean            bool
	EnvExists, KeySet        bool
	Module, Owner            string // current go.mod module; Git origin owner
	Values                   map[string]string
	AdminExists, TenantKnown bool
	StarterFiles             bool // starter-only files or blocks remain (starter-only.txt)
}

// Command is one external command of the apply step.
type Command struct {
	Artisan bool     // run through the application binary (go run . artisan)
	Args    []string // arguments after "artisan", or the full npm command
	// Rebuild compiles the current tree (go run . artisan) instead of the
	// running binary: the module step changed which modules are compiled.
	Rebuild bool
}

// String is the command a person types to run it again.
func (c Command) String() string {
	quoted := make([]string, len(c.Args))
	for i, a := range c.Args {
		quoted[i] = shellQuote(a)
	}
	if c.Artisan {
		return "go run . artisan " + strings.Join(quoted, " ")
	}
	return strings.Join(quoted, " ")
}

// Host performs the wizard's side effects. Test* methods only open and close
// a connection; Plan* methods never write.
type Host interface {
	Probe(ctx context.Context) Facts
	EnsureEnv(ctx context.Context) (bool, error)
	PlanEnv(values []EnvValue) ([]EnvChange, error)
	WriteEnv(ctx context.Context, values []EnvValue) error
	TestDatabase(ctx context.Context, db Database) error
	TestRedis(ctx context.Context, host, port string) error
	TestMail(ctx context.Context, host, port string) error
	PlanRename(o Options) (Report, error)
	Rename(ctx context.Context, o Options) (Report, error)
	PlanCleanup() (CleanupReport, error)
	Cleanup(ctx context.Context) (CleanupReport, error)
	Run(ctx context.Context, c Command) error
	// ModuleCatalogue lists the modules the menu offers and the profiles.
	ModuleCatalogue() (ModuleCatalogue, error)
	// CheckModules runs module:check's file stage on the selection and
	// returns its problems; it writes nothing.
	CheckModules(plan ModulePlan) []string
	// PlanModules describes what ApplyModules would do, without writing.
	PlanModules(plan ModulePlan) ([]string, error)
	// ApplyModules removes unselected modules (code only: the database was
	// never migrated, which it checks first), applies group moves and
	// records the profile.
	ApplyModules(ctx context.Context, plan ModulePlan) error
	// CheckModuleDatabase refuses a removing plan when the database the
	// application will use was migrated or cannot be determined.
	CheckModuleDatabase(ctx context.Context, plan ModulePlan) error
	// SaveRun records the run before the rename: the module plan (nil when
	// unchanged) and the untracked files an undo keeps. LoadIntent reads
	// the plan back on the renamed tree of the same run, so a rerun
	// completes it; ClearIntent drops the record.
	SaveRun(oldModule, newModule string, plan *ModulePlan) error
	LoadIntent() (*ModulePlan, error)
	ClearIntent() error
	// RestoreTree undoes this run's rename and cleanup (the tree was clean).
	RestoreTree(ctx context.Context) error
	// InspectDatabase lists the chosen database's tables and whether this
	// checkout applied to it before; it writes nothing.
	InspectDatabase(ctx context.Context, db Database) (DatabaseState, error)
	// CreateDatabase creates a PostgreSQL database owned by db.User.
	CreateDatabase(ctx context.Context, db Database) error
	// RememberDatabase records that this checkout applies to db.
	RememberDatabase(db Database) error
	// LogFile is where the output of the commands goes (relative path).
	LogFile() string
}

// ModulePreset carries the module flags (--profile, --variant, --modules,
// --group, --demo) into the Modules step as its starting answers.
type ModulePreset struct {
	Profile, Variant, Modules string
	Groups                    []string
	Demo                      bool
}

// Database is the chosen database.
type Database struct {
	Driver                           string // sqlite or postgres
	Path                             string
	Host, Port, Name, User, Password string
	Schema, SSLMode                  string // PostgreSQL: DB_SCHEMA, DB_SSLMODE
}

// Mail is the chosen mail transport.
type Mail struct {
	Driver                                     string // log or smtp
	Host, Port, User, Password, From, FromName string
}

// Answers are everything the wizard collected.
type Answers struct {
	Identity                 Options
	URL, Domains             string
	DB                       Database
	Session, Cache           string
	RedisHost, RedisPort     string
	Mail                     Mail
	AdminName, AdminEmail    string
	AdminPassword            string
	Build                    bool
	Tenant                   bool
	TenantName, TenantDomain string
	OrganisationMode         string
	KeepStarterFiles         bool // keep the starter-only files (--keep-starter-files)
	Modules                  ModulePlan
}

// Errors the wizard returns.
var (
	ErrCancelled = errors.New(text("err.cancel"))
	ErrAttempts  = errors.New(text("v.attempts"))
)

// ApplyError reports the failed apply action and the command to rerun.
type ApplyError struct {
	Action, Rerun string
	Err           error
}

func (e *ApplyError) Error() string { return e.Action + ": " + e.Err.Error() }
func (e *ApplyError) Unwrap() error { return e.Err }

type stage int

const (
	stagePreflight stage = iota + 1
	stageIdentity
	stageModules
	stageEnvironment
	stageAdmin
	stageReview
	stageApply
	stageDone
	stageEnd
)

const totalSteps = 8
const maxAttempts = 5

// Wizard runs the interactive installation.
type Wizard struct {
	Console Console
	Host    Host
	DryRun  bool // decided up front (--dry-run) or at the review
	// KeepStarterFiles skips removing the starter-only files
	// (--keep-starter-files).
	KeepStarterFiles bool
	// Preset starts the Modules step from the module flags.
	Preset           ModulePreset
	OrganisationMode string

	selection *Selection
	answers   Answers
	facts     Facts
	reviewing bool
	result    []string // titles of completed actions, for the summary
}

// Answers returns the collected answers (for tests and the summary).
func (w *Wizard) Answers() Answers { return w.answers }

// Run walks the stages until the wizard finishes, is cancelled or fails.
func (w *Wizard) Run(ctx context.Context) error {
	lines := []string{text("banner.subtitle")}
	if w.DryRun {
		lines = append(lines, text("banner.dry"))
	}
	w.Console.Banner(text("banner.title", StarterVersion), append(lines, text("banner.keys"))...)
	for s := stagePreflight; s != stageEnd; {
		next, err := w.stage(ctx, s)
		if err != nil {
			if errors.Is(err, ErrCancelled) && s < stageApply {
				w.Console.Say(Warning, text("rev.cancelled"))
			}
			return err
		}
		s = next
	}
	return nil
}

func (w *Wizard) stage(ctx context.Context, s stage) (stage, error) {
	if ctx.Err() != nil {
		return 0, ErrCancelled
	}
	switch s {
	case stagePreflight:
		return w.preflight(ctx)
	case stageIdentity, stageModules, stageEnvironment, stageAdmin:
		var err error
		switch s {
		case stageIdentity:
			err = w.identity()
		case stageModules:
			err = w.modules()
		case stageEnvironment:
			err = w.environment(ctx)
		default:
			err = w.admin()
		}
		if err != nil {
			return 0, err
		}
		if w.reviewing {
			return stageReview, nil
		}
		return s + 1, nil
	case stageReview:
		return w.review()
	case stageApply:
		return w.apply(ctx)
	case stageDone:
		w.done()
		return stageEnd, nil
	}
	return stageEnd, nil
}

func (w *Wizard) heading(s stage, key string) {
	w.Console.NewLine()
	w.Console.Divider()
	w.Console.Step(int(s), totalSteps, text(key))
	w.Console.Divider()
}

// ask repeats a question until its answer validates, at most maxAttempts.
func (w *Wizard) ask(p Prompt, secret bool) (string, error) {
	for attempt := 1; ; attempt++ {
		var answer string
		var err error
		if secret {
			answer, err = w.Console.Secret(p)
		} else {
			answer, err = w.Console.Ask(p)
			answer = strings.TrimSpace(answer)
		}
		if err != nil {
			return "", ErrCancelled
		}
		if answer == "" {
			answer = p.Default
		}
		if p.Validate == nil {
			return answer, nil
		}
		verr := p.Validate(answer)
		if verr == nil {
			return answer, nil
		}
		w.Console.Say(Failure, "✗ "+verr.Error())
		if attempt >= maxAttempts {
			return "", ErrAttempts
		}
	}
}

func (w *Wizard) confirm(key, desc string, def bool, args ...any) (bool, error) {
	ok, err := w.Console.Confirm(text(key, args...), desc, def)
	if err != nil {
		return false, ErrCancelled
	}
	return ok, nil
}

func (w *Wizard) choice(question, desc string, options []Option, def string) (string, error) {
	for attempt := 1; ; attempt++ {
		v, err := w.Console.Choice(question, desc, options, def)
		if err != nil {
			return "", ErrCancelled
		}
		if v == "" {
			v = def
		}
		for _, o := range options {
			if o.Value == v {
				return v, nil
			}
		}
		if attempt >= maxAttempts {
			return "", ErrAttempts
		}
	}
}

// secret asks for a password; on a revisit an empty answer keeps the old one.
func (w *Wizard) secret(p Prompt, current string, validate func(string) error) (string, error) {
	if current != "" {
		p.Description = strings.TrimSpace(p.Description + " " + text("env.keep"))
	}
	p.Validate = func(s string) error {
		if s == "" && current != "" {
			return nil
		}
		return validate(s)
	}
	v, err := w.ask(p, true)
	if v == "" {
		v = current
	}
	return v, err
}

// ---- Step 1: preflight ----------------------------------------------------

func (w *Wizard) preflight(ctx context.Context) (stage, error) {
	w.heading(stagePreflight, "step.preflight")
	f := w.Host.Probe(ctx)
	w.facts = f
	failed := false
	check := func(ok bool, label, fix string) {
		w.Console.Check(ok, label, map[bool]string{true: "", false: fix}[ok])
		failed = failed || !ok
	}
	check(VersionAtLeast(f.GoVersion, f.GoRequired), text("pre.go", f.GoVersion, f.GoRequired), text("pre.go.fix", f.GoRequired))
	if f.NodeVersion == "" {
		check(false, text("pre.node.missing"), text("pre.node.fix"))
	} else {
		check(VersionAtLeast(f.NodeVersion, "20"), text("pre.node", f.NodeVersion), text("pre.node.fix"))
	}
	if f.NpmVersion == "" {
		check(false, text("pre.npm.missing"), text("pre.npm.fix"))
	} else {
		check(true, text("pre.npm", f.NpmVersion), "")
	}
	// tygo is only needed by the frontend build (npm run types), which is
	// optional: a missing tygo is reported, not a stop.
	w.Console.Check(f.Tygo, text(map[bool]string{true: "pre.tygo", false: "pre.tygo.missing"}[f.Tygo]), map[bool]string{true: "", false: text("pre.tygo.fix")}[f.Tygo])
	switch {
	case !f.Git:
		check(false, text("pre.git.missing"), text("pre.git.missfix"))
	case f.GitClean:
		check(true, text("pre.git.clean"), "")
	case f.Module != "" && f.Module != OriginalModule:
		check(true, text("pre.git.renamed", f.Module), "")
	default:
		check(false, text("pre.git.dirty"), text("pre.git.fix"))
	}
	envMissing := !f.EnvExists || !f.KeySet
	if !f.EnvExists {
		w.Console.Check(false, text("pre.env.missing"), text("pre.env.fix"))
	} else {
		w.Console.Check(true, text("pre.env"), "")
		if f.KeySet {
			w.Console.Check(true, text("pre.key"), "")
		} else {
			w.Console.Check(false, text("pre.key.missing"), text("pre.key.fix"))
		}
	}
	if envMissing {
		w.Console.NewLine()
		if w.DryRun {
			w.Console.Say(Comment, text("pre.dry"))
		} else {
			create, err := w.confirm("pre.create", text("pre.create.desc"), true)
			if err != nil {
				return 0, err
			}
			if create {
				if _, err := w.Host.EnsureEnv(ctx); err != nil {
					return 0, err
				}
				w.facts.EnvExists, w.facts.KeySet = true, true
				w.Console.Say(Success, "✓ "+text("pre.created"))
			} else {
				w.Console.Say(Comment, text("pre.later"))
			}
		}
	}
	if failed {
		w.Console.NewLine()
		ok, err := w.confirm("pre.continue", text("pre.continue.desc"), true)
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, ErrCancelled
		}
	}
	w.defaults()
	return stageIdentity, nil
}

// defaults seeds the answers from the current .env so a re-run proposes
// what is already configured.
func (w *Wizard) defaults() {
	v := w.facts.Values
	get := func(key, fallback string) string {
		if s := strings.TrimSpace(v[key]); s != "" {
			return s
		}
		return fallback
	}
	a := &w.answers
	name := get("APP_NAME", "")
	if name == "Starter" {
		name = ""
	}
	a.Identity.Name = name
	if w.facts.Module != "" && w.facts.Module != OriginalModule {
		a.Identity.Module = w.facts.Module
	}
	a.Identity.TenantLabel = get("APP_TENANT_LABEL", "Tenant")
	a.Identity.TenantLabelPlural = get("APP_TENANT_LABEL_PLURAL", "")
	if a.Identity.TenantLabel == "Organisation" {
		a.Identity.TenantLabel, a.Identity.TenantLabelPlural = "Tenant", "Tenants"
	}
	a.Identity.Slug = Slugify(a.Identity.Name)
	a.URL = get("APP_URL", "http://localhost:3000")
	if a.URL == "http://localhost" {
		a.URL = "http://localhost:" + get("APP_PORT", "3000")
	}
	a.Domains = get("TENANT_LANDLORD_DOMAINS", "")
	a.OrganisationMode = get("TENANT_ORGANISATION_MODE", "multi")
	if w.OrganisationMode != "" {
		a.OrganisationMode = w.OrganisationMode
	}
	a.TenantName = get("TENANT_DEFAULT_NAME", "")
	a.TenantDomain = get("TENANT_DEFAULT_HOST", "")
	a.DB = Database{Driver: get("DB_CONNECTION", "sqlite"), Path: "storage/database.sqlite", Host: get("DB_HOST", "127.0.0.1"),
		Port: get("DB_PORT", "5432"), Name: v["DB_DATABASE"], User: v["DB_USERNAME"], Password: v["DB_PASSWORD"],
		Schema: get("DB_SCHEMA", "public"), SSLMode: get("DB_SSLMODE", "disable")}
	if a.DB.Driver == "sqlite" && v["DB_DATABASE"] != "" {
		a.DB.Path = v["DB_DATABASE"]
	}
	a.Session = get("SESSION_DRIVER", "file")
	a.Cache = get("CACHE_STORE", "memory")
	a.RedisHost, a.RedisPort = get("REDIS_HOST", "127.0.0.1"), get("REDIS_PORT", "6379")
	a.Mail = Mail{Driver: "log", Host: v["MAIL_HOST"], Port: get("MAIL_PORT", "587"), User: v["MAIL_USERNAME"],
		Password: v["MAIL_PASSWORD"], From: v["MAIL_FROM_ADDRESS"], FromName: v["MAIL_FROM_NAME"]}
	if a.Mail.Host != "" {
		a.Mail.Driver = "smtp"
	}
	a.AdminName = get("AUTH_SEED_NAME", "Administrator")
	a.AdminEmail = get("AUTH_SEED_EMAIL", v["TENANT_DEFAULT_OWNER_EMAIL"])
	a.Build = true
}

// ---- Step 2: product identity ---------------------------------------------

func (w *Wizard) identity() error {
	w.heading(stageIdentity, "step.identity")
	id := &w.answers.Identity
	var err error
	if w.OrganisationMode == "" {
		a := &w.answers
		if a.OrganisationMode, err = w.choice("Organisation mode", "One organisation, or several independent organisations.", []Option{{"One organisation", "single"}, {"Multiple organisations", "multi"}}, a.OrganisationMode); err != nil {
			return err
		}
	}
	if old := w.facts.Values["TENANT_ORGANISATION_MODE"]; old != "" && old != w.answers.OrganisationMode {
		//lint:ignore ST1005 Preserve the established CLI diagnostic text for compatible setup failures.
		return errors.New("Changing organisation mode requires a separate migration.")
	}
	previousName := id.Name
	if id.Name, err = w.ask(Prompt{Question: text("id.name"), Description: text("id.name.desc"), Default: id.Name, Placeholder: "Acme Cloud", Validate: ValidName}, false); err != nil {
		return err
	}
	slug := id.Slug
	if slug == "" || slug == Slugify(previousName) || ValidSlug(slug) != nil {
		slug = Slugify(id.Name)
	}
	if id.Slug, err = w.ask(Prompt{Question: text("id.slug"), Description: text("id.slug.desc"), Default: slug, Validate: ValidSlug}, false); err != nil {
		return err
	}
	module := id.Module
	if module == "" {
		owner := w.facts.Owner
		if owner == "" {
			owner = id.Slug
		}
		module = "github.com/" + owner + "/" + id.Slug
	}
	if id.Module, err = w.ask(Prompt{Question: text("id.module"), Description: text("id.module.desc"), Default: module, Validate: ValidModule}, false); err != nil {
		return err
	}
	previous := id.TenantLabel
	if id.TenantLabel, err = w.ask(Prompt{Question: text("id.label"), Description: text("id.label.desc"), Default: id.TenantLabel, Validate: ValidLabel}, false); err != nil {
		return err
	}
	plural := id.TenantLabelPlural
	if plural == "" || previous != id.TenantLabel {
		plural = Pluralize(id.TenantLabel)
	}
	id.TenantLabelPlural, err = w.ask(Prompt{Question: text("id.plural"), Description: text("id.plural.desc"), Default: plural, Validate: ValidLabel}, false)
	return err
}

// Pluralize forms a simple English plural for the default tenant label.
func Pluralize(word string) string {
	lower := strings.ToLower(word)
	switch {
	case strings.HasSuffix(lower, "y") && len(lower) > 1 && !strings.ContainsAny(lower[len(lower)-2:len(lower)-1], "aeiou"):
		return word[:len(word)-1] + "ies"
	case strings.HasSuffix(lower, "s"), strings.HasSuffix(lower, "x"), strings.HasSuffix(lower, "ch"), strings.HasSuffix(lower, "sh"):
		return word + "es"
	}
	return word + "s"
}

// ---- Step 3: environment --------------------------------------------------

func (w *Wizard) environment(ctx context.Context) error {
	w.heading(stageEnvironment, "step.environment")
	a := &w.answers
	var err error
	if a.URL, err = w.ask(Prompt{Question: text("env.url"), Description: text("env.url.desc"), Default: a.URL, Validate: ValidURL}, false); err != nil {
		return err
	}
	a.URL = strings.TrimSuffix(a.URL, "/")
	domains := a.Domains
	if domains == "" || w.reviewing {
		domains = defaultDomains(a.URL, a.Domains)
	}
	if a.Domains, err = w.ask(Prompt{Question: text("env.domains"), Description: text("env.domains.desc"), Default: domains, Validate: ValidDomains}, false); err != nil {
		return err
	}
	a.Domains = strings.Join(SplitList(a.Domains), ",")
	if err = w.database(ctx); err != nil {
		return err
	}
	if a.Session, err = w.choice(text("env.session"), text("env.session.desc"), []Option{
		{text("env.s.file"), "file"}, {text("env.s.database"), "database"}, {text("env.s.redis"), "redis"}}, a.Session); err != nil {
		return err
	}
	if a.Cache, err = w.choice(text("env.cache"), text("env.cache.desc"), []Option{
		{text("env.c.memory"), "memory"}, {text("env.c.redis"), "redis"}}, a.Cache); err != nil {
		return err
	}
	if a.Session == "redis" || a.Cache == "redis" {
		if err = w.redis(ctx); err != nil {
			return err
		}
	}
	return w.mail(ctx)
}

func defaultDomains(appURL, current string) string {
	u, err := url.Parse(appURL)
	if err != nil {
		return current
	}
	list := []string{strings.ToLower(u.Hostname())}
	if list[0] == "localhost" {
		list = append(list, "127.0.0.1")
	}
	for _, d := range SplitList(current) {
		if !contains(list, d) {
			list = append(list, d)
		}
	}
	return strings.Join(list, ",")
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// retry runs a connection test until it passes, the person keeps the
// settings untested, or asks to change them (edit == true).
func (w *Wizard) retry(ctx context.Context, title, ok string, test func() error) (edit bool, err error) {
	for {
		terr := w.Console.Spin(title, test)
		if terr == nil {
			w.Console.Say(Success, ok)
			return false, nil
		}
		if ctx.Err() != nil {
			return false, ErrCancelled
		}
		w.Console.Say(Failure, text("env.fail", w.redact(terr.Error())))
		choice, err := w.choice(text("env.retry"), text("env.retry.desc"), []Option{
			{text("env.r.edit"), "edit"}, {text("env.r.again"), "again"}, {text("env.r.skip"), "skip"}}, "edit")
		if err != nil {
			return false, err
		}
		switch choice {
		case "edit":
			return true, nil
		case "skip":
			w.Console.Say(Warning, text("env.skipped"))
			return false, nil
		}
	}
}

func (w *Wizard) database(ctx context.Context) error {
	a := &w.answers
	var err error
	if a.DB.Driver != "postgres" {
		a.DB.Driver = "sqlite"
	}
	if a.DB.Driver, err = w.choice(text("env.db"), text("env.db.desc"), []Option{
		{text("env.db.sqlite"), "sqlite"}, {text("env.db.postgres"), "postgres"}}, a.DB.Driver); err != nil {
		return err
	}
	if a.DB.Driver == "sqlite" {
		for {
			if a.DB.Path, err = w.ask(Prompt{Question: text("env.db.path"), Description: text("env.db.path.desc"), Default: a.DB.Path, Validate: ValidPath}, false); err != nil {
				return err
			}
			edit, err := w.checkDatabase(ctx)
			if err != nil || !edit {
				return err
			}
		}
	}
	for {
		db := &a.DB
		if db.Name == "" || strings.HasSuffix(db.Name, ".sqlite") {
			// A dedicated database named after the product, never the
			// server's default postgres database.
			db.Name = ProductDatabase(a.Identity.Slug)
		}
		if db.User == "" {
			db.User = db.Name
		}
		if db.Host, err = w.ask(Prompt{Question: text("env.pg.host"), Default: db.Host, Validate: ValidHost}, false); err != nil {
			return err
		}
		if db.Port, err = w.ask(Prompt{Question: text("env.pg.port"), Default: db.Port, Validate: ValidPort}, false); err != nil {
			return err
		}
		if db.Name, err = w.ask(Prompt{Question: text("env.pg.name"), Description: text("env.pg.name.desc", ProductDatabase(a.Identity.Slug)), Default: db.Name, Validate: ValidIdentifier}, false); err != nil {
			return err
		}
		if db.User, err = w.ask(Prompt{Question: text("env.pg.user"), Description: text("env.pg.user.desc"), Default: db.User, Validate: ValidIdentifier}, false); err != nil {
			return err
		}
		if db.Password, err = w.secret(Prompt{Question: text("env.pg.password"), Description: text("env.pg.pass.desc")}, db.Password, ValidEnvSecret); err != nil {
			return err
		}
		edit, tested, err := w.connect(ctx)
		if err != nil {
			return err
		}
		if !edit && tested {
			edit, err = w.checkDatabase(ctx)
		}
		if err != nil || !edit {
			return err
		}
	}
}

// connect tests the PostgreSQL settings until they work, the person keeps
// them untested, or asks to change them (edit). Each result is one plain
// sentence naming the user, database and server; the driver's own message
// follows, indented.
func (w *Wizard) connect(ctx context.Context) (edit, tested bool, err error) {
	db := &w.answers.DB
	for {
		terr := w.Console.Spin(text("env.pg.test"), func() error { return w.Host.TestDatabase(ctx, *db) })
		if terr == nil {
			w.Console.Say(Success, "✓ "+text("env.pg.ok", db.User, db.Name, db.Host, db.Port))
			return false, true, nil
		}
		if ctx.Err() != nil {
			return false, false, ErrCancelled
		}
		reason, hint := ExplainDatabaseError(*db, terr)
		w.Console.Say(Failure, "✗ "+text("env.pg.fail", db.User, db.Name, db.Host, db.Port))
		w.Console.Say(Plain, "  "+reason)
		w.Console.Say(Comment, indent(w.redact(terr.Error()), "    "))
		if hint != "" {
			w.Console.Say(Plain, "  → "+hint)
		}
		options := []Option{{text("env.r.edit"), "edit"}, {text("env.r.again"), "again"}, {text("env.r.skip"), "skip"}}
		def := "edit"
		if DatabaseMissing(terr) {
			options = append([]Option{{text("db.create", db.Name), "create"}}, options...)
			def = "create"
		}
		choice, err := w.choice(text("env.retry"), text("env.retry.desc"), options, def)
		if err != nil {
			return false, false, err
		}
		switch choice {
		case "edit":
			return true, false, nil
		case "skip":
			w.Console.Say(Warning, text("env.skipped"))
			return false, false, nil
		case "create":
			w.createDatabase(ctx)
			if w.DryRun {
				return false, false, nil // nothing was created: there is nothing to test
			}
		}
	}
}

// createDatabase creates db.Name and says what happened.
func (w *Wizard) createDatabase(ctx context.Context) bool {
	db := w.answers.DB
	if w.DryRun {
		w.Console.Say(Comment, text("db.would.create", db.Name, db.User))
		return true
	}
	err := w.Console.Spin(text("db.creating", db.Name), func() error { return w.Host.CreateDatabase(ctx, db) })
	if err == nil {
		w.Console.Say(Success, "✓ "+text("db.created", db.Name, db.User))
		return true
	}
	w.Console.Say(Failure, "✗ "+text("db.create.fail", db.Name))
	w.Console.Say(Comment, indent(w.redact(err.Error()), "    "))
	w.Console.Say(Plain, "  → "+text("db.create.hint", db.User, db.Name))
	return false
}

// checkDatabase looks at the chosen database before anything is written:
// empty or this checkout's own earlier run continue; tables of another
// installation stop here with the two ways out. edit asks for other
// settings.
func (w *Wizard) checkDatabase(ctx context.Context) (edit bool, err error) {
	db := &w.answers.DB
	product := ProductDatabase(w.answers.Identity.Slug)
	for {
		state, ierr := w.Host.InspectDatabase(ctx, *db)
		if ierr != nil {
			w.Console.Say(Warning, text("db.inspect.fail"))
			w.Console.Say(Comment, indent(w.redact(ierr.Error()), "    "))
			return false, nil // the apply step checks again before writing
		}
		if state.Missing {
			if !w.createDatabase(ctx) {
				return true, nil
			}
			if w.DryRun {
				return false, nil // a dry run creates nothing to look into
			}
			continue
		}
		switch state.Verdict() {
		case DatabaseEmpty:
			w.Console.Say(Success, "✓ "+text("db.empty"))
			return false, nil
		case DatabaseRerun:
			w.Console.Say(Success, "✓ "+text("db.rerun", len(state.Tables)))
			return false, nil
		}
		w.Console.NewLine()
		for i, line := range ForeignReport(*db, state, w.otherModules(), w.answers.Identity.Slug) {
			tone := Plain
			if i == 0 {
				tone, line = Failure, "✗ "+line
			}
			w.Console.Say(tone, line)
		}
		var options []Option
		if db.Driver == "postgres" && db.Name != product {
			options = append(options, Option{text("db.use.new.pg", product), "new"})
		}
		if db.Driver != "postgres" && db.Path != "storage/"+product+".sqlite" {
			options = append(options, Option{text("db.use.new.sqlite", "storage/"+product+".sqlite"), "new"})
		}
		options = append(options, Option{text("db.use.other"), "edit"}, Option{text("db.use.again"), "again"}, Option{text("db.use.cancel"), "cancel"})
		choice, err := w.choice(text("db.what"), text("db.what.desc"), options, options[0].Value)
		if err != nil {
			return false, err
		}
		switch choice {
		case "edit":
			return true, nil
		case "cancel":
			return false, ErrCancelled
		case "new":
			if db.Driver != "postgres" {
				db.Path = "storage/" + product + ".sqlite"
				continue
			}
			db.Name = product // created on the next pass when it does not exist
		}
	}
}

// otherModules are the catalogue's modules this selection does not
// include: a leftover table named after one points at an earlier attempt.
func (w *Wizard) otherModules() []string {
	if w.selection == nil {
		return nil
	}
	var out []string
	for _, o := range w.selection.Catalogue.Offers {
		if !w.selection.Ticked[o.Key] {
			out = append(out, o.Key)
		}
	}
	return out
}

func indent(s, prefix string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i, line := range lines {
		lines[i] = prefix + line
	}
	return strings.Join(lines, "\n")
}

func (w *Wizard) redis(ctx context.Context) error {
	a := &w.answers
	for {
		var err error
		if a.RedisHost, err = w.ask(Prompt{Question: text("env.redis.host"), Default: a.RedisHost, Validate: ValidHost}, false); err != nil {
			return err
		}
		if a.RedisPort, err = w.ask(Prompt{Question: text("env.redis.port"), Default: a.RedisPort, Validate: ValidPort}, false); err != nil {
			return err
		}
		edit, err := w.retry(ctx, text("env.redis.test"), text("env.redis.ok"), func() error { return w.Host.TestRedis(ctx, a.RedisHost, a.RedisPort) })
		if err != nil || !edit {
			return err
		}
	}
}

func (w *Wizard) mail(ctx context.Context) error {
	m := &w.answers.Mail
	var err error
	if m.Driver, err = w.choice(text("env.mail"), text("env.mail.desc"), []Option{
		{text("env.m.log"), "log"}, {text("env.m.smtp"), "smtp"}}, m.Driver); err != nil {
		return err
	}
	if m.Driver == "log" {
		return nil
	}
	for {
		if m.Host, err = w.ask(Prompt{Question: text("env.smtp.host"), Default: m.Host, Placeholder: "smtp.example.test", Validate: ValidHost}, false); err != nil {
			return err
		}
		if m.Port, err = w.ask(Prompt{Question: text("env.smtp.port"), Description: text("env.smtp.pdesc"), Default: m.Port, Validate: ValidPort}, false); err != nil {
			return err
		}
		if m.User, err = w.ask(Prompt{Question: text("env.smtp.user"), Default: m.User, Validate: ValidEnvSecret}, false); err != nil {
			return err
		}
		if m.Password, err = w.secret(Prompt{Question: text("env.smtp.pass"), Description: text("env.pg.pass.desc")}, m.Password, ValidEnvSecret); err != nil {
			return err
		}
		if m.From, err = w.ask(Prompt{Question: text("env.smtp.from"), Default: m.From, Placeholder: "hello@example.test", Validate: ValidEmail}, false); err != nil {
			return err
		}
		if m.FromName == "" {
			m.FromName = w.answers.Identity.Name
		}
		if m.FromName, err = w.ask(Prompt{Question: text("env.smtp.fname"), Default: m.FromName, Validate: ValidName}, false); err != nil {
			return err
		}
		test, err := w.confirm("env.smtp.ask", text("env.smtp.askd"), true)
		if err != nil || !test {
			return err
		}
		edit, err := w.retry(ctx, text("env.smtp.test"), text("env.smtp.ok"), func() error { return w.Host.TestMail(ctx, m.Host, m.Port) })
		if err != nil || !edit {
			return err
		}
	}
}

// ---- Step 4: first administrator ------------------------------------------

func (w *Wizard) admin() error {
	w.heading(stageAdmin, "step.admin")
	a := &w.answers
	var err error
	if a.AdminName, err = w.ask(Prompt{Question: text("adm.name"), Default: a.AdminName, Validate: ValidPersonName}, false); err != nil {
		return err
	}
	if a.AdminEmail, err = w.ask(Prompt{Question: text("adm.email"), Description: text("adm.email.desc"), Default: a.AdminEmail, Placeholder: "admin@example.test", Validate: ValidEmail}, false); err != nil {
		return err
	}
	strong := func(s string) error {
		if err := ValidPassword(s); err != nil {
			return err
		}
		return ValidEnvSecret(s)
	}
	for attempt := 1; ; attempt++ {
		password, err := w.secret(Prompt{Question: text("adm.pass"), Description: text("adm.pass.desc")}, a.AdminPassword, strong)
		if err != nil {
			return err
		}
		if password == a.AdminPassword && password != "" {
			return nil // kept the password entered before
		}
		confirm, err := w.Console.Secret(Prompt{Question: text("adm.confirm")})
		if err != nil {
			return ErrCancelled
		}
		if confirm == password {
			a.AdminPassword = password
			return nil
		}
		w.Console.Say(Failure, "✗ "+text("adm.mismatch"))
		if attempt >= maxAttempts {
			return ErrAttempts
		}
	}
}

// ---- Step 5: review -------------------------------------------------------

func (w *Wizard) summary() {
	a := w.answers
	id := a.Identity
	section := func(key string) {
		w.Console.NewLine()
		w.Console.Say(Info, text(key))
	}
	section("rev.identity")
	w.Console.Detail("Organisation mode", a.OrganisationMode)
	if a.OrganisationMode == "single" {
		w.Console.Detail("Default organisation", a.TenantName)
		w.Console.Detail("Organisation domain", a.TenantDomain)
	}
	w.Console.Detail(text("rev.name"), id.Name)
	w.Console.Detail(text("rev.slug"), id.Slug)
	w.Console.Detail(text("rev.module"), id.Module)
	w.Console.Detail(text("rev.labels"), id.TenantLabel+" / "+id.TenantLabelPlural)
	section("rev.environment")
	w.Console.Detail(text("rev.url"), a.URL)
	w.Console.Detail(text("rev.domains"), a.Domains)
	if a.DB.Driver == "postgres" {
		w.Console.Detail(text("rev.db"), fmt.Sprintf("PostgreSQL %s@%s:%s/%s, password %s", a.DB.User, a.DB.Host, a.DB.Port, a.DB.Name, mask(a.DB.Password)))
	} else {
		w.Console.Detail(text("rev.db"), "SQLite "+a.DB.Path)
	}
	w.Console.Detail(text("rev.session"), a.Session)
	w.Console.Detail(text("rev.cache"), a.Cache)
	if a.Session == "redis" || a.Cache == "redis" {
		w.Console.Detail(text("rev.redis"), a.RedisHost+":"+a.RedisPort)
	}
	if a.Mail.Driver == "smtp" {
		w.Console.Detail(text("rev.mail"), fmt.Sprintf("SMTP %s:%s, from %s", a.Mail.Host, a.Mail.Port, a.Mail.From))
	} else {
		w.Console.Detail(text("rev.mail"), "log")
	}
	section("rev.admin")
	w.Console.Detail(text("rev.adm.name"), a.AdminName)
	w.Console.Detail(text("rev.adm.email"), a.AdminEmail)
	w.Console.Detail(text("rev.adm.pass"), mask(a.AdminPassword))
}

func (w *Wizard) review() (stage, error) {
	w.heading(stageReview, "step.review")
	if w.answers.OrganisationMode == "single" {
		w.answers.Tenant = true
		if err := w.organisationDetails(); err != nil {
			return 0, err
		}
	}
	w.summary()
	// The whole module selection runs through module:check before
	// anything is written; a refused selection cannot be applied.
	problems := w.moduleSummary()
	foreign := w.databaseReview()
	w.Console.NewLine()
	def := "apply"
	if w.DryRun {
		def = "dry"
	}
	options := []Option{{text("rev.apply"), "apply"}, {text("rev.dry"), "dry"}}
	switch {
	case len(problems) > 0:
		options, def = nil, "modules"
	case foreign:
		options, def = nil, "environment"
	}
	options = append(options, Option{text("rev.back.id"), "identity"}, Option{text("rev.back.mod"), "modules"},
		Option{text("rev.back.env"), "environment"}, Option{text("rev.back.adm"), "admin"}, Option{text("rev.cancel"), "cancel"})
	choice, err := w.choice(text("rev.question"), text("rev.desc"), options, def)
	if err != nil {
		return 0, err
	}
	w.reviewing = true
	switch choice {
	case "apply":
		w.DryRun = false
		return stageApply, nil
	case "dry":
		w.DryRun = true
		return stageApply, nil
	case "identity":
		return stageIdentity, nil
	case "modules":
		return stageModules, nil
	case "environment":
		return stageEnvironment, nil
	case "admin":
		return stageAdmin, nil
	}
	return 0, ErrCancelled
}

// databaseReview checks the chosen database for the review; it reports
// whether the database holds tables of another installation.
func (w *Wizard) databaseReview() bool {
	state, err := w.Host.InspectDatabase(context.Background(), w.answers.DB)
	if err != nil || state.Verdict() != DatabaseForeign {
		return false
	}
	w.Console.Say(Failure, "✗ "+text("db.review.foreign", len(state.Tables)))
	return true
}

// guardDatabase runs before anything is written: it stops on a database
// that cannot be reached or holds tables of another installation, creates
// a PostgreSQL database that does not exist yet, and records the database
// so a re-run recognises its own tables.
func (w *Wizard) guardDatabase(ctx context.Context) error {
	db := w.answers.DB
	stop := func(err error) error {
		w.Console.Say(Comment, text("db.nothing"))
		w.Console.Say(Plain, "  "+text("app.cmd.wizard"))
		return &ApplyError{Action: text("db.check"), Rerun: text("app.cmd.wizard"), Err: errors.New(w.redact(err.Error()))}
	}
	state, err := w.Host.InspectDatabase(ctx, db)
	if err != nil {
		reason, hint := ExplainDatabaseError(db, err)
		w.Console.Say(Failure, "✗ "+text("db.guard.fail", describeDB(db)))
		w.Console.Say(Plain, "  "+reason)
		w.Console.Say(Comment, indent(w.redact(err.Error()), "    "))
		if hint != "" {
			w.Console.Say(Plain, "  → "+hint)
		}
		return stop(err)
	}
	if w.answers.OrganisationMode == "single" && (state.TenantCount > 1 || state.TenantCount > 0 && w.facts.Values["TENANT_ORGANISATION_MODE"] != "single") {
		//lint:ignore ST1005 Preserve the established CLI diagnostic spelling and punctuation asserted by setup tests.
		return stop(errors.New("Single organisation mode requires a fresh installation or its own retry."))
	}
	if state.Missing && !w.DryRun {
		if !w.createDatabase(ctx) {
			return stop(errors.New(text("db.create.fail", db.Name)))
		}
	}
	switch state.Verdict() {
	case DatabaseForeign:
		for i, line := range ForeignReport(db, state, w.otherModules(), w.answers.Identity.Slug) {
			tone := Plain
			if i == 0 {
				tone, line = Failure, "✗ "+line
			}
			w.Console.Say(tone, line)
		}
		if w.DryRun {
			w.Console.Say(Warning, text("db.dry.stop"))
			return nil
		}
		return stop(errors.New(text("db.foreign", describeDB(db), len(state.Tables))))
	case DatabaseRerun:
		w.Console.Check(true, text("db.rerun", len(state.Tables)), "")
	default:
		w.Console.Check(true, text("db.empty"), "")
	}
	return nil
}

// ---- Step 6: apply --------------------------------------------------------

func (w *Wizard) runOptions() error {
	a := &w.answers
	label := a.Identity.TenantLabel
	var err error
	if a.Build, err = w.confirm("app.build", text("app.build.desc"), a.Build && w.facts.NpmVersion != "" && w.facts.Tygo); err != nil {
		return err
	}
	if a.OrganisationMode == "single" {
		a.Tenant = true
		return nil
	} else if a.Tenant, err = w.confirm("app.tenant", text("app.tenant.desc"), false, strings.ToLower(label)); err != nil || !a.Tenant {
		return err
	}
	return w.organisationDetails()
}

func (w *Wizard) organisationDetails() error {
	a := &w.answers
	label := a.Identity.TenantLabel
	var err error
	if a.TenantName, err = w.ask(Prompt{Question: text("app.t.name", label), Default: a.TenantName, Validate: ValidName}, false); err != nil {
		return err
	}
	domain := a.TenantDomain
	if domain == "" {
		domain = Slugify(a.TenantName) + ".localhost"
	}
	landlord := SplitList(a.Domains)
	a.TenantDomain, err = w.ask(Prompt{Question: text("app.t.domain", label), Description: text("app.t.ddesc", strings.ToLower(label)), Default: domain,
		Validate: func(s string) error {
			if err := ValidHost(s); err != nil {
				return err
			}
			if contains(landlord, strings.ToLower(s)) {
				return errors.New(text("app.t.taken"))
			}
			return nil
		}}, false)
	if err == nil && a.OrganisationMode == "single" {
		for k, v := range map[string]string{"TENANT_DEFAULT_NAME": a.TenantName, "TENANT_DEFAULT_HOST": strings.ToLower(a.TenantDomain), "TENANT_DEFAULT_OWNER_EMAIL": a.AdminEmail} {
			if old := w.facts.Values[k]; old != "" && old != v {
				//lint:ignore ST1005 Preserve the established CLI diagnostic text for compatible installation retries.
				return errors.New("Default organisation configuration cannot be changed during an installation retry.")
			}
		}
	}
	return err
}

func (w *Wizard) apply(ctx context.Context) (stage, error) {
	if w.DryRun {
		w.heading(stageApply, "step.dry")
	} else {
		w.heading(stageApply, "step.apply")
	}
	if err := w.runOptions(); err != nil {
		return 0, err
	}
	w.answers.KeepStarterFiles = w.KeepStarterFiles
	w.answers.Modules = w.modulePlan()
	plan := BuildPlan(w.answers, w.facts)
	w.Console.NewLine()
	// The database is checked before anything is written.
	if err := w.guardDatabase(ctx); err != nil {
		return 0, err
	}
	if w.DryRun {
		return stageDone, w.printPlan(plan)
	}
	// Record the run before anything is written: a run that stops after the
	// rename is completed by the next one, and an undo keeps the files that
	// were untracked before it.
	modules := w.answers.Modules
	if err := w.Host.SaveRun(w.facts.Module, w.answers.Identity.Module, &modules); err != nil {
		return 0, err
	}
	renamedNow := false
	for i, action := range plan {
		if action.Skip != "" {
			w.Console.Check(true, action.Skip, "")
			continue
		}
		started := time.Now()
		err := w.Console.Spin(action.Title, func() error { return w.execute(ctx, action) })
		if err == nil && action.Kind == ActionRename {
			renamedNow = true
		}
		if err != nil {
			w.Console.Check(false, action.Title+elapsed(started), "")
			if renamedNow && (action.Kind == ActionCleanup || action.Kind == ActionModules) {
				// Never leave a renamed product that silently keeps every
				// module: undo this run's rename and cleanup.
				w.Console.NewLine()
				w.Console.Say(Failure, "✗ "+text("app.failed", action.Title))
				w.Console.Say(Comment, text("app.error"))
				w.Console.Say(Comment, indent(w.redact(lastLines(err.Error(), 8)), "    "))
				if rerr := w.Host.RestoreTree(ctx); rerr != nil {
					w.Console.Say(Warning, text("mod.restore.failed", rerr.Error()))
				} else {
					w.Console.Say(Warning, text("mod.restored"))
				}
				w.Console.Say(Plain, "  "+text("app.cmd.wizard"))
				return 0, &ApplyError{Action: action.Title, Rerun: text("app.cmd.wizard"), Err: errors.New(w.redact(err.Error()))}
			}
			w.failure(plan[:i], action, plan[i+1:], err)
			return 0, &ApplyError{Action: action.Title, Rerun: action.Rerun, Err: errors.New(w.redact(err.Error()))}
		}
		w.Console.Check(true, action.Title+elapsed(started), "")
		w.result = append(w.result, action.Title)
		if action.Kind == ActionCommand && action.Command.Artisan && len(action.Command.Args) > 0 && action.Command.Args[0] == "migrate" {
			// Only now are these tables this product's own: a re-run
			// recognises them (by name and a marker inside the database).
			if err := w.Host.RememberDatabase(w.answers.DB); err != nil {
				w.Console.Say(Warning, text("db.remember.fail", w.redact(err.Error())))
			}
		}
	}
	if err := w.Host.ClearIntent(); err != nil {
		w.Console.Say(Warning, err.Error())
	}
	return stageDone, nil
}

func (w *Wizard) execute(ctx context.Context, a Action) error {
	switch a.Kind {
	case ActionRename:
		_, err := w.Host.Rename(ctx, w.answers.Identity)
		return err
	case ActionCleanup:
		_, err := w.Host.Cleanup(ctx)
		return err
	case ActionModules:
		return w.Host.ApplyModules(ctx, a.Modules)
	case ActionEnv, ActionForgetSeed:
		return w.Host.WriteEnv(ctx, a.Env)
	default:
		return w.Host.Run(ctx, a.Command)
	}
}

// failure explains a failed action once: what failed, the plain reason
// when it is known, the last lines of its output, where the full output
// is, what has not run and the exact command to continue. The completed
// actions were just listed above it, so they are not repeated.
func (w *Wizard) failure(_ []Action, failed Action, todo []Action, err error) {
	w.Console.NewLine()
	w.Console.Divider()
	w.Console.Say(Failure, "✗ "+text("app.failed", failed.Title))
	if reason := FailureReason(err.Error()); reason != "" {
		w.Console.Say(Plain, reason)
	}
	w.Console.Say(Comment, text("app.error"))
	w.Console.Say(Comment, indent(w.redact(lastLines(err.Error(), 8)), "    "))
	if failed.Kind == ActionCommand {
		w.Console.Say(Comment, text("app.log", w.Host.LogFile()))
	}
	var left []string
	for _, a := range todo {
		if a.Skip == "" {
			left = append(left, a.Title)
		}
	}
	if len(left) > 0 {
		w.Console.Say(Plain, text("app.todo", strings.Join(left, "; ")))
	}
	w.Console.NewLine()
	w.Console.Say(Warning, text("app.rerun"))
	w.Console.Say(Plain, "  "+text("app.cmd.wizard"))
	if failed.Rerun != text("app.cmd.wizard") {
		w.Console.Say(Comment, text("app.rerun.step"))
		w.Console.Say(Comment, "  "+failed.Rerun)
	}
}

// FailureReason is the plain explanation of a known failure, or "".
func FailureReason(output string) string {
	switch {
	case strings.Contains(output, "missing from the migration registry"):
		return text("why.registry")
	case strings.Contains(output, "connection refused"):
		return text("why.server")
	case strings.Contains(output, "SQLSTATE 28P01"), strings.Contains(output, "password authentication failed"):
		return text("why.password")
	case strings.Contains(output, "tygo: not found"), strings.Contains(output, "tygo: command not found"):
		return text("why.tygo")
	case strings.Contains(output, "npm ERR!"), strings.Contains(output, "npm error"):
		return text("why.npm")
	}
	return ""
}

// elapsed is " (1m 05s)" for an action that took a while, else "".
func elapsed(started time.Time) string {
	d := time.Since(started).Round(time.Second)
	switch {
	case d < 5*time.Second:
		return ""
	case d < time.Minute:
		return fmt.Sprintf(" (%ds)", int(d.Seconds()))
	}
	return fmt.Sprintf(" (%dm %02ds)", int(d.Minutes()), int(d.Seconds())%60)
}

func (w *Wizard) printPlan(plan []Action) error {
	for _, action := range plan {
		switch action.Kind {
		case ActionRename:
			if action.Skip != "" {
				w.Console.Say(Comment, text("dry.renamed", w.answers.Identity.Module))
				continue
			}
			report, err := w.Host.PlanRename(w.answers.Identity)
			if err != nil {
				w.Console.Check(false, action.Title, w.redact(err.Error()))
				continue
			}
			w.Console.Say(Info, text("dry.rename", len(report.Changed), report.OldModule, w.answers.Identity.Module))
			for i, file := range report.Changed {
				if i == 8 {
					w.Console.Say(Comment, "  "+text("dry.more", len(report.Changed)-8))
					break
				}
				w.Console.Say(Plain, "  "+file)
			}
		case ActionCleanup:
			w.printCleanup(action)
		case ActionModules:
			if action.Skip != "" {
				w.Console.Say(Comment, action.Skip)
				continue
			}
			lines, err := w.Host.PlanModules(action.Modules)
			if err != nil {
				w.Console.Check(false, action.Title, w.redact(err.Error()))
				continue
			}
			w.Console.Say(Info, text("dry.modules"))
			for _, line := range lines {
				w.Console.Say(Plain, "  "+line)
			}
		case ActionForgetSeed:
			w.Console.Detail(action.Title, "AUTH_SEED_EMAIL=, AUTH_SEED_PASSWORD=")
		case ActionEnv:
			w.Console.NewLine()
			if !w.facts.EnvExists {
				w.Console.Say(Info, text("dry.env.new"))
			}
			changes, err := w.Host.PlanEnv(action.Env)
			if err != nil {
				return err
			}
			listed := false
			for _, c := range changes {
				if !c.Changed {
					continue
				}
				if !listed {
					w.Console.Say(Info, text("dry.env"))
					listed = true
				}
				value := c.Value
				if c.Secret {
					value = mask(c.Value)
				} else if value == "" {
					value = "(empty)"
				}
				w.Console.Detail(c.Key, value)
			}
			if !listed {
				w.Console.Say(Comment, text("dry.env.none"))
			}
			w.Console.NewLine()
			w.Console.Say(Info, text("dry.commands"))
		default:
			w.Console.Detail(action.Title, action.Rerun)
		}
	}
	w.Console.NewLine()
	w.Console.Say(Success, "✓ "+text("dry.nothing"))
	w.Console.Say(Comment, text("dry.again"))
	return nil
}

func (w *Wizard) printCleanup(action Action) {
	if action.Skip != "" {
		w.Console.Say(Comment, action.Skip)
		return
	}
	report, err := w.Host.PlanCleanup()
	if err != nil {
		w.Console.Check(false, action.Title, w.redact(err.Error()))
		return
	}
	if report.Empty() {
		w.Console.Say(Comment, text("app.cleanup.none"))
		return
	}
	w.Console.Say(Info, text("dry.cleanup", len(report.Removed)))
	for _, p := range report.Removed {
		w.Console.Say(Plain, "  "+p)
	}
	if len(report.Edited) > 0 {
		w.Console.Say(Info, text("dry.cleanup.edit", len(report.Edited)))
		for _, p := range report.Edited {
			w.Console.Say(Plain, "  "+p)
		}
	}
}

// ---- Step 7: done ---------------------------------------------------------

func (w *Wizard) done() {
	if w.DryRun {
		return
	}
	a := w.answers
	w.heading(stageDone, "step.done")
	w.Console.Banner(text("done.title", a.Identity.Name))
	if a.OrganisationMode == "single" {
		w.Console.Detail("Operator recovery sign-in", a.URL+"/login")
	} else {
		w.Console.Detail(text("done.landing"), a.URL+"/login")
	}
	w.Console.Detail(text("done.admin"), a.AdminEmail)
	if a.Tenant {
		w.Console.Detail(text("done.tenant", a.Identity.TenantLabel), tenantURL(a.URL, a.TenantDomain)+"/login")
	}
	w.Console.NewLine()
	w.Console.Say(Info, text("done.next"))
	for _, key := range []string{"done.n1", "done.n2", "done.n3", "done.n4", "done.n5"} {
		for i, line := range wrap(text(key), 72) {
			prefix := "  → "
			if i > 0 {
				prefix = "    "
			}
			w.Console.Say(Plain, prefix+line)
		}
	}
}

func tenantURL(appURL, host string) string {
	u, err := url.Parse(appURL)
	if err != nil {
		return "http://" + host
	}
	if port := u.Port(); port != "" {
		host += ":" + port
	}
	return u.Scheme + "://" + host
}

// redact replaces every secret the person entered with a mask.
func (w *Wizard) redact(s string) string {
	for _, secret := range []string{w.answers.DB.Password, w.answers.Mail.Password, w.answers.AdminPassword} {
		if len(secret) >= 3 {
			s = strings.ReplaceAll(s, secret, "••••")
		}
	}
	return s
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// VersionAtLeast compares dotted versions ("go1.26.1", "v22.3.0", "1.26").
func VersionAtLeast(have, want string) bool {
	parse := func(s string) []int {
		s = strings.TrimLeft(strings.TrimSpace(s), "gov")
		var out []int
		for _, part := range strings.Split(s, ".") {
			digits := strings.TrimRightFunc(part, func(r rune) bool { return r < '0' || r > '9' })
			if i := strings.IndexFunc(digits, func(r rune) bool { return r < '0' || r > '9' }); i >= 0 {
				digits = digits[:i]
			}
			n, err := strconv.Atoi(digits)
			if err != nil {
				break
			}
			out = append(out, n)
		}
		return out
	}
	h, wv := parse(have), parse(want)
	if len(h) == 0 {
		return false
	}
	for i := range wv {
		if i >= len(h) {
			return false
		}
		if h[i] != wv[i] {
			return h[i] > wv[i]
		}
	}
	return true
}

func shellQuote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./:=@,+", r))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
