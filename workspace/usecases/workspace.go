package usecases

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/workspace"
	"github.com/gorazana/core/workspace/domain"
)

var ErrWorkspaceAppUnavailable = errors.New("workspace app is unavailable")

// An actorID of 0 means "no personal state" (ADR-23 R59.9): the request's
// actor is not a User (http.PersonalAccount), for example a support session.
// Reads give the defaults without a store call, a visit is skipped and every
// personal write is refused with errPersonalState.
func errPersonalState() error {
	return errs.New(errs.Forbidden, "core.workspace.personal_state_unavailable", "core.personal_state_unavailable")
}

// Authorizer answers whether the current actor holds a Gate ability. HTTP
// adapters supply it; the use case never sees a request.
type Authorizer func(ability string) bool

const (
	HomeTileLimit    = 17
	PinLimit         = 12
	RecentVisitLimit = 5
	UpdateLimit      = 5
	freshUpdate      = 24 * time.Hour
)

type Workspace struct {
	registry    contracts.WorkspaceRegistry
	preferences contracts.WorkspacePreferences
	now         func() time.Time
}

func NewWorkspace(registry contracts.WorkspaceRegistry, preferences contracts.WorkspacePreferences, now func() time.Time) *Workspace {
	if now == nil {
		now = time.Now
	}
	return &Workspace{registry: registry, preferences: preferences, now: now}
}

// Shell is the navigation state shared by every workspace page.
type Shell struct {
	Apps    []contracts.WorkspaceApp
	Primary []contracts.WorkspaceApp
	Pinned  []contracts.WorkspaceApp
	// Badges are the counts of primary and pinned entries whose counter the
	// actor may read; zero counts are left out.
	Badges map[string]int
	// Warnings are counter failures: the badge is omitted and the page renders.
	Warnings []error
	pinned   map[string]bool
	counted  map[string]bool
}

// SidebarPinLimit (UX-W1-04) is how many pinned entries the sidebar shows.
// The sidebar has no Recent section (UX-SHELL-01): recent visits are read
// only for the Home Recent visits card.
const SidebarPinLimit = 6

func (s Shell) IsPinned(key string) bool { return s.pinned[key] }

// Badge returns an app's counter figure and whether its counter was read
// for this page (a zero count is read but not listed in Badges), so a caller
// can reuse it instead of reading the same source again.
func (s Shell) Badge(key string) (int, bool) {
	if !s.counted[key] {
		return 0, false
	}
	return s.Badges[key], true
}

// Registry exposes the registered catalogue for existence checks.
func (w *Workspace) Registry() contracts.WorkspaceRegistry { return w.registry }

// decisions caches one Gate answer per distinct ability.
type decisions struct {
	allows Authorizer
	seen   map[string]bool
}

func newDecisions(allows Authorizer) *decisions {
	return &decisions{allows: allows, seen: map[string]bool{}}
}

func (d *decisions) allowed(ability string) bool {
	if ability == "" || d.allows == nil {
		return false
	}
	allowed, ok := d.seen[ability]
	if !ok {
		allowed = d.allows(ability)
		d.seen[ability] = allowed
	}
	return allowed
}

// resolve reports whether the actor may open app and fills its entry link.
// An app with its own ability needs it; otherwise any permitted section opens
// the workspace, and a missing Href becomes the first permitted section.
func (d *decisions) resolve(app contracts.WorkspaceApp) (contracts.WorkspaceApp, bool) {
	var first string
	for _, section := range app.Sections {
		if d.allowed(section.Ability) {
			first = section.Href
			break
		}
	}
	if app.Ability != "" {
		if !d.allowed(app.Ability) {
			return app, false
		}
	} else if first == "" {
		return app, false
	}
	if app.Href == "" && first != "" {
		app.Href = first
	}
	return app, true
}

// Visible filters registered apps through the actor's Gate abilities. Each
// distinct ability is checked once per call.
func (w *Workspace) Visible(allows Authorizer) []contracts.WorkspaceApp {
	gate := newDecisions(allows)
	var visible []contracts.WorkspaceApp
	for _, app := range w.registry.Apps() {
		if resolved, ok := gate.resolve(app); ok {
			visible = append(visible, resolved)
		}
	}
	return visible
}

// TenantOnly lists the registered apps that open only inside a tenant, for
// the platform home: every ability the app uses is a registered tenant
// permission and none is a landlord permission, its module is enabled for
// the installation, and the actor cannot open it here. Placeholders and apps
// without abilities are left out.
func (w *Workspace) TenantOnly(tenant, landlord, enabled func(string) bool, allows Authorizer) []contracts.WorkspaceApp {
	gate := newDecisions(allows)
	var out []contracts.WorkspaceApp
	for _, app := range w.registry.Apps() {
		if app.Placeholder {
			continue
		}
		abilities := make([]string, 0, len(app.Sections)+1)
		if app.Ability != "" {
			abilities = append(abilities, app.Ability)
		}
		for _, section := range app.Sections {
			if section.Ability != "" {
				abilities = append(abilities, section.Ability)
			}
		}
		only := len(abilities) > 0
		for _, ability := range abilities {
			owner, _, _ := strings.Cut(ability, ".")
			if !tenant(ability) || landlord(ability) || !enabled(owner) {
				only = false
				break
			}
		}
		if !only {
			continue
		}
		if _, visible := gate.resolve(app); !visible {
			out = append(out, app)
		}
	}
	return out
}

// App returns a visible app by key, with its entry link resolved for the actor.
func (w *Workspace) App(key string, allows Authorizer) (contracts.WorkspaceApp, error) {
	app, ok := w.registry.App(key)
	if !ok {
		return contracts.WorkspaceApp{}, ErrWorkspaceAppUnavailable
	}
	resolved, ok := newDecisions(allows).resolve(app)
	if !ok {
		return contracts.WorkspaceApp{}, ErrWorkspaceAppUnavailable
	}
	return resolved, nil
}

// Section is one sidebar entry of the open workspace.
type Section struct {
	contracts.WorkspaceSection
	Current bool
}

// Current is the open workspace: its app and the sections the actor may use.
type Current struct {
	App      contracts.WorkspaceApp
	Sections []Section
}

// Current describes the open workspace for the sidebar, or nil when key is not
// a workspace the actor can open (for example the home page or My account).
func (w *Workspace) Current(key, section string, allows Authorizer) *Current {
	app, err := w.App(key, allows)
	if err != nil {
		return nil
	}
	gate := newDecisions(allows)
	current := &Current{App: app}
	for _, candidate := range app.Sections {
		if gate.allowed(candidate.Ability) {
			current.Sections = append(current.Sections, Section{WorkspaceSection: candidate, Current: candidate.Key == section})
		}
	}
	return current
}

func (w *Workspace) Shell(ctx context.Context, actorID uint, allows Authorizer) (Shell, error) {
	apps := w.Visible(allows)
	shell := Shell{Apps: apps, pinned: map[string]bool{}}
	byKey := make(map[string]contracts.WorkspaceApp, len(apps))
	for _, app := range apps {
		byKey[app.Key] = app
		if IsPrimary(app) {
			shell.Primary = append(shell.Primary, app)
		}
	}
	if actorID == 0 {
		// No personal state: the default pins and no badges.
		for _, key := range defaultPins(apps) {
			shell.Pinned = append(shell.Pinned, byKey[key])
			shell.pinned[key] = true
		}
		return shell, nil
	}
	keys, err := w.preferences.Pins(ctx, actorID)
	if err != nil {
		return shell, err
	}
	if _, supported := w.preferences.(contracts.WorkspacePinsUpdater); supported && len(keys) == 0 {
		settings, err := w.preferences.Settings(ctx, actorID)
		if err != nil {
			return shell, err
		}
		keys = effectivePins(keys, settings.PinsCustomized, defaultPins(apps))
	}
	for _, key := range keys {
		// Pins to apps the actor can no longer open stay stored but hidden.
		if app, ok := byKey[key]; ok {
			shell.Pinned = append(shell.Pinned, app)
			shell.pinned[key] = true
		}
	}
	w.badges(ctx, actorID, &shell, newDecisions(allows))
	return shell, nil
}

// IsPrimary reports whether app is a primary sidebar entry: marked Primary
// (it stays a launcher tile) or placed in the primary Section (it does not).
func IsPrimary(app contracts.WorkspaceApp) bool {
	return app.Primary || app.Section == workspace.SectionPrimary
}

// badges reads the counters of primary and pinned entries the actor may read.
// A failing counter is reported in Warnings and its badge omitted.
func (w *Workspace) badges(ctx context.Context, actorID uint, shell *Shell, gate *decisions) {
	shown := map[string]bool{}
	for _, app := range shell.Primary {
		shown[app.Key] = true
	}
	for _, app := range shell.Pinned {
		shown[app.Key] = true
	}
	for _, counter := range w.registry.Counters() {
		if !shown[counter.App] || !gate.allowed(counter.Ability) {
			continue
		}
		if shell.counted[counter.App] {
			continue
		}
		count, err := counter.Source.Count(ctx, actorID)
		if err != nil {
			shell.Warnings = append(shell.Warnings, fmt.Errorf("workspace badge %s: %w", counter.App, err))
			continue
		}
		if shell.counted == nil {
			shell.counted = map[string]bool{}
		}
		shell.counted[counter.App] = true
		if count > 0 {
			if shell.Badges == nil {
				shell.Badges = map[string]int{}
			}
			shell.Badges[counter.App] = count
		}
	}
}

// Tiles returns the home launcher's apps: everything except primary sidebar
// entries, capped so the grid can end with a "More apps" tile.
func Tiles(apps []contracts.WorkspaceApp) (tiles []contracts.WorkspaceApp, more bool) {
	settings := domain.DefaultWorkspaceSettings()
	settings.HomeApps = HomeTileLimit
	return ArrangedTiles(apps, settings)
}

// Launcher returns every launcher app (not primary sidebar entries) in the
// person's saved order; apps they have not placed follow in catalogue order.
func Launcher(apps []contracts.WorkspaceApp, order []string) []contracts.WorkspaceApp {
	byKey := map[string]contracts.WorkspaceApp{}
	for _, app := range apps {
		if app.Section == "" {
			byKey[app.Key] = app
		}
	}
	placed := map[string]bool{}
	var result []contracts.WorkspaceApp
	for _, key := range order {
		if app, ok := byKey[key]; ok && !placed[key] {
			placed[key] = true
			result = append(result, app)
		}
	}
	for _, app := range apps {
		if app.Section == "" && !placed[app.Key] {
			result = append(result, app)
		}
	}
	return result
}

// HomeLauncher includes sidebar apps the person explicitly shows on Home, and
// leaves all hidden apps available elsewhere in the workspace.
func HomeLauncher(apps []contracts.WorkspaceApp, settings domain.WorkspaceSettings) []contracts.WorkspaceApp {
	settings = settings.Normalize()
	chosen := map[string]bool{}
	for _, key := range settings.ShownApps {
		chosen[key] = true
	}
	hidden := map[string]bool{}
	for _, key := range settings.HiddenApps {
		hidden[key] = true
	}
	included := make([]contracts.WorkspaceApp, 0, len(apps))
	for _, app := range apps {
		if (app.Section == "" || chosen[app.Key]) && !hidden[app.Key] {
			app.Section = ""
			included = append(included, app)
		}
	}
	return Launcher(included, settings.Order)
}

// ArrangedTiles orders the person's visible Home apps and caps the grid.
func ArrangedTiles(apps []contracts.WorkspaceApp, settings domain.WorkspaceSettings) (tiles []contracts.WorkspaceApp, more bool) {
	ordered := HomeLauncher(apps, settings)
	limit := settings.Normalize().HomeApps
	if len(ordered) > limit {
		if len(settings.Order) == 0 {
			ordered = keepSetupApps(ordered, limit)
		}
		return ordered[:limit], true
	}
	return ordered, false
}

// keepSetupApps moves the setup apps that the limit would cut off to the end
// of the visible tiles, in place of the last tiles that are not setup apps.
// The apps are the ones the person may open; their relative order is kept.
func keepSetupApps(ordered []contracts.WorkspaceApp, limit int) []contracts.WorkspaceApp {
	var cut []contracts.WorkspaceApp
	for _, app := range ordered[limit:] {
		if app.Setup {
			cut = append(cut, app)
		}
	}
	if len(cut) == 0 || limit <= 0 {
		return ordered
	}
	if len(cut) > limit {
		cut = cut[:limit]
	}
	kept := make([]contracts.WorkspaceApp, 0, len(ordered))
	var displaced []contracts.WorkspaceApp
	room := len(cut)
	for i := limit - 1; i >= 0; i-- {
		if room > 0 && !ordered[i].Setup {
			displaced = append([]contracts.WorkspaceApp{ordered[i]}, displaced...)
			room--
			continue
		}
		kept = append([]contracts.WorkspaceApp{ordered[i]}, kept...)
	}
	cut = cut[:len(cut)-room]
	moved := map[string]bool{}
	for _, app := range cut {
		moved[app.Key] = true
	}
	out := append(kept, cut...)
	out = append(out, displaced...)
	for _, app := range ordered[limit:] {
		if !moved[app.Key] {
			out = append(out, app)
		}
	}
	return out
}

// Settings reads the actor's preferences; storage failures fall back to defaults.
func (w *Workspace) Settings(ctx context.Context, actorID uint) (domain.WorkspaceSettings, error) {
	if actorID == 0 {
		return domain.DefaultWorkspaceSettings(), nil
	}
	settings, err := w.preferences.Settings(ctx, actorID)
	if err != nil {
		return domain.DefaultWorkspaceSettings(), err
	}
	return settings.Normalize(), nil
}

// SaveSettings stores preferences. The saved launcher order is kept unless reset.
func (w *Workspace) SaveSettings(ctx context.Context, actorID uint, settings domain.WorkspaceSettings, resetOrder bool) error {
	if actorID == 0 {
		return errPersonalState()
	}
	current, err := w.Settings(ctx, actorID)
	if err != nil {
		return err
	}
	settings.Order = current.Order
	settings.HiddenApps = current.HiddenApps
	settings.ShownApps = current.ShownApps
	settings.PinsCustomized = current.PinsCustomized
	if resetOrder {
		settings.Order = nil
	}
	return w.preferences.SaveSettings(ctx, actorID, settings.Normalize())
}

// SetHomeVisible keeps the person's Home selection separate from the full app
// catalogue. It refuses apps outside their current access rights.
func (w *Workspace) SetHomeVisible(ctx context.Context, actorID uint, key string, show bool, allows Authorizer) error {
	if actorID == 0 {
		return errPersonalState()
	}
	var selected *contracts.WorkspaceApp
	for _, app := range w.Visible(allows) {
		if app.Key == key {
			selected = &app
			break
		}
	}
	if selected == nil {
		return ErrWorkspaceAppUnavailable
	}
	settings, err := w.Settings(ctx, actorID)
	if err != nil {
		return err
	}
	settings.HiddenApps = withoutAppKey(settings.HiddenApps, key)
	settings.ShownApps = withoutAppKey(settings.ShownApps, key)
	if show && selected.Section != "" {
		settings.ShownApps = append(settings.ShownApps, key)
	} else if !show {
		settings.HiddenApps = append(settings.HiddenApps, key)
	}
	return w.preferences.SaveSettings(ctx, actorID, settings.Normalize())
}

func withoutAppKey(keys []string, key string) []string {
	out := make([]string, 0, len(keys))
	for _, candidate := range keys {
		if candidate != key {
			out = append(out, candidate)
		}
	}
	return out
}

// Arrange saves a launcher order. Only apps the actor can open are kept; any
// others keep their relative place after the arranged ones.
func (w *Workspace) Arrange(ctx context.Context, actorID uint, order []string, allows Authorizer) error {
	if actorID == 0 {
		return errPersonalState()
	}
	settings, err := w.Settings(ctx, actorID)
	if err != nil {
		return err
	}
	if !settings.Arrange {
		return ErrArrangeDisabled
	}
	visible := map[string]bool{}
	for _, app := range w.Visible(allows) {
		visible[app.Key] = true
	}
	var keys []string
	for _, key := range order {
		if visible[key] {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return ErrWorkspaceAppUnavailable
	}
	settings.Order = keys
	return w.preferences.SaveSettings(ctx, actorID, settings.Normalize())
}

// Move shifts one launcher app one place earlier or later.
func (w *Workspace) Move(ctx context.Context, actorID uint, key string, earlier bool, allows Authorizer) error {
	if actorID == 0 {
		return errPersonalState()
	}
	settings, err := w.Settings(ctx, actorID)
	if err != nil {
		return err
	}
	apps := Launcher(w.Visible(allows), settings.Order)
	keys := make([]string, len(apps))
	index := -1
	for i, app := range apps {
		keys[i] = app.Key
		if app.Key == key {
			index = i
		}
	}
	if index < 0 {
		return ErrWorkspaceAppUnavailable
	}
	target := index + 1
	if earlier {
		target = index - 1
	}
	if target < 0 || target >= len(keys) {
		return nil
	}
	keys[index], keys[target] = keys[target], keys[index]
	return w.Arrange(ctx, actorID, keys, allows)
}

var ErrArrangeDisabled = errors.New("arranging the launcher is turned off")

// Group is a named launcher section.
type Group struct {
	Name string
	Apps []contracts.WorkspaceApp
}

// Groups arranges apps by launcher group, preserving app order within groups
// and ordering groups by their first app.
func Groups(apps []contracts.WorkspaceApp) []Group {
	var groups []Group
	index := map[string]int{}
	for _, app := range apps {
		name := app.Group
		if name == "" {
			name = "More"
		}
		i, ok := index[name]
		if !ok {
			i = len(groups)
			index[name] = i
			groups = append(groups, Group{Name: name})
		}
		groups[i].Apps = append(groups[i].Apps, app)
	}
	return groups
}

// Search matches app names, descriptions, groups and highlights.
func Search(apps []contracts.WorkspaceApp, query string) []contracts.WorkspaceApp {
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) == 0 {
		return nil
	}
	var results []contracts.WorkspaceApp
	for _, app := range apps {
		text := strings.ToLower(strings.Join(append([]string{app.Name, app.Description, app.Group}, app.Highlights...), " "))
		matched := true
		for _, term := range terms {
			if !strings.Contains(text, term) {
				matched = false
				break
			}
		}
		if matched {
			results = append(results, app)
		}
	}
	return results
}

func (w *Workspace) Pin(ctx context.Context, actorID uint, key string, allows Authorizer) error {
	if actorID == 0 {
		return errPersonalState()
	}
	if _, err := w.App(key, allows); err != nil {
		return err
	}
	if writer, supported := w.preferences.(contracts.WorkspacePinsUpdater); supported {
		return writer.UpdatePins(ctx, actorID, pinUpdate(defaultPins(w.Visible(allows)), key, true))
	}
	keys, err := w.preferences.Pins(ctx, actorID)
	if err != nil {
		return err
	}
	for _, pinned := range keys {
		if pinned == key {
			return nil
		}
	}
	if len(keys) >= PinLimit {
		return ErrPinLimit
	}
	return w.preferences.Pin(ctx, actorID, key)
}

var ErrPinLimit = errors.New("pinned app limit reached")

func (w *Workspace) Unpin(ctx context.Context, actorID uint, key string, allows ...Authorizer) error {
	if actorID == 0 {
		return errPersonalState()
	}
	if writer, supported := w.preferences.(contracts.WorkspacePinsUpdater); supported {
		var defaults []string
		if len(allows) > 0 && allows[0] != nil {
			defaults = defaultPins(w.Visible(allows[0]))
		}
		return writer.UpdatePins(ctx, actorID, pinUpdate(defaults, key, false))
	}
	return w.preferences.Unpin(ctx, actorID, key)
}

func defaultPins(apps []contracts.WorkspaceApp) []string {
	keys := make([]string, 0, 3)
	for _, app := range apps {
		if IsPrimary(app) || app.Within != "" || app.Placeholder {
			continue
		}
		keys = append(keys, app.Key)
		if len(keys) == 3 {
			break
		}
	}
	return keys
}

func effectivePins(saved []string, customized bool, defaults []string) []string {
	if len(saved) > 0 || customized {
		return slices.Clone(saved)
	}
	return slices.Clone(defaults)
}

func pinUpdate(defaults []string, key string, pin bool) func([]string, bool) ([]string, error) {
	return func(saved []string, customized bool) ([]string, error) {
		keys := effectivePins(saved, customized, defaults)
		if !pin {
			return slices.DeleteFunc(keys, func(existing string) bool { return existing == key }), nil
		}
		if slices.Contains(keys, key) {
			return keys, nil
		}
		if len(keys) >= PinLimit {
			return nil, ErrPinLimit
		}
		return append(keys, key), nil
	}
}

// Visit records an opened app. Unknown keys are ignored rather than stored.
func (w *Workspace) Visit(ctx context.Context, actorID uint, key string) error {
	if _, ok := w.registry.App(key); !ok || actorID == 0 {
		return nil
	}
	now := w.now()
	// Page views are reads: write only when this app's last recorded visit
	// is older than VisitRefresh, so repeated views do not queue writes.
	recent, err := w.preferences.RecentVisits(ctx, actorID, RecentVisitLimit*2)
	if err == nil {
		for _, visit := range recent {
			if visit.AppKey == key && now.Sub(visit.VisitedAt) < VisitRefresh {
				return nil
			}
		}
	}
	return w.preferences.RecordVisit(ctx, actorID, key, now)
}

// VisitRefresh is how long a recorded visit stays current before another
// view of the same app records a new one.
const VisitRefresh = 5 * time.Minute

// Home is the right-rail data for the launcher page.
type Home struct {
	Metrics  []Metric
	Updates  []Update
	Visits   []Visit
	Warnings []error
	// Periods are the comparison periods the product registers (none on the
	// plain starter) and Period the one selected for this request.
	Periods []contracts.WorkspacePeriod
	Period  contracts.WorkspacePeriod
}

// Metric is an overview metric with the trend core derives from its
// comparison. Trend is empty without a valid comparison; Tone is good or
// bad when the source says which direction is better (else neutral); Change
// (the signed, reader-formatted difference) is filled by the HTTP adapter.
type Metric struct {
	contracts.WorkspaceMetric
	Trend  string
	Tone   string
	Change string
}

type Update struct {
	contracts.WorkspaceUpdate
	Fresh bool
}

type Visit struct {
	App       contracts.WorkspaceApp
	VisitedAt time.Time
}

// checkedMetric derives the trend from a metric's comparison and drops a
// comparison that is not a pair of finite numbers, so the page never shows a
// trend that core did not compute.
func checkedMetric(metric contracts.WorkspaceMetric) Metric {
	if metric.Comparison == nil {
		return Metric{WorkspaceMetric: metric}
	}
	comparison := *metric.Comparison
	comparison.Decimals = min(max(comparison.Decimals, 0), workspace.MaxDecimals)
	if comparison.Better != contracts.BetterUp && comparison.Better != contracts.BetterDown {
		comparison.Better = ""
	}
	trend := workspace.Direction(comparison)
	if trend == "" {
		metric.Comparison = nil
		return Metric{WorkspaceMetric: metric}
	}
	metric.Comparison = &comparison
	return Metric{WorkspaceMetric: metric, Trend: trend, Tone: workspace.Tone(trend, comparison.Better)}
}

// SelectPeriod resolves the reader's ?period= choice against the registered
// periods (falling back to the default); false when the product has none.
// The HTTP adapter carries the result to insight sources in the request
// context (contracts.WorkspacePeriodKey).
func (w *Workspace) SelectPeriod(key string) (contracts.WorkspacePeriod, bool) {
	return workspace.SelectPeriod(w.registry.Periods(), key)
}

// Home gathers metrics and updates from sources the actor may read. A failing
// source is reported in Warnings and omitted, so one module cannot blank the page.
// The selected comparison period, if any, travels in ctx (see SelectPeriod).
func (w *Workspace) Home(ctx context.Context, actorID uint, visible []contracts.WorkspaceApp, allows Authorizer) Home {
	var home Home
	now := w.now()
	home.Periods = w.registry.Periods()
	// The period in ctx when it is registered, else the product's default
	// (a caller without one still reports, and sources still see, the
	// period the card selects).
	requested, _ := contracts.WorkspacePeriodFrom(ctx)
	if selected, found := workspace.SelectPeriod(home.Periods, requested.Key); found {
		home.Period = selected
		if selected.Key != requested.Key {
			ctx = contracts.WithWorkspacePeriod(ctx, selected)
		}
	}
	for _, source := range w.registry.Insights() {
		if allows == nil || !allows(source.Ability) {
			continue
		}
		metrics, err := source.Source.Metrics(ctx)
		if err != nil {
			home.Warnings = append(home.Warnings, err)
		} else {
			for _, metric := range metrics {
				home.Metrics = append(home.Metrics, checkedMetric(metric))
			}
		}
		updates, err := source.Source.Updates(ctx, UpdateLimit)
		if err != nil {
			home.Warnings = append(home.Warnings, err)
			continue
		}
		for _, update := range updates {
			home.Updates = append(home.Updates, Update{WorkspaceUpdate: update, Fresh: !update.At.IsZero() && now.Sub(update.At) < freshUpdate})
		}
	}
	sort.SliceStable(home.Metrics, func(i, j int) bool { return home.Metrics[i].Order < home.Metrics[j].Order })
	sort.SliceStable(home.Updates, func(i, j int) bool { return home.Updates[i].At.After(home.Updates[j].At) })
	if len(home.Updates) > UpdateLimit {
		home.Updates = home.Updates[:UpdateLimit]
	}

	byKey := make(map[string]contracts.WorkspaceApp, len(visible))
	for _, app := range visible {
		byKey[app.Key] = app
	}
	if actorID == 0 {
		return home
	}
	visits, err := w.preferences.RecentVisits(ctx, actorID, RecentVisitLimit*2)
	if err != nil {
		home.Warnings = append(home.Warnings, err)
		return home
	}
	for _, visit := range visits {
		if app, ok := byKey[visit.AppKey]; ok && len(home.Visits) < RecentVisitLimit {
			home.Visits = append(home.Visits, Visit{App: app, VisitedAt: visit.VisitedAt})
		}
	}
	return home
}
