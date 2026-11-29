// workspace.go: shell capabilities owned by core; identity/directory ports by modules.
//
// Contract               Binding key                  Implemented by  Used by
// WorkspaceInsights      (registry registration)     owning modules  core workspace
// WorkspacePeriod        (registry AddPeriods)       products        core workspace, insight sources
// WorkspaceComparison    (on WorkspaceMetric)        insight sources core usecases and HTTP (trend)
// WorkspaceCounter       (registry registration)     owning modules  core workspace (sidebar badges)
// WorkspaceRegistry      WorkspaceRegistryBinding     core/workspace  module providers
// WorkspacePreferences   WorkspacePreferencesBinding  core adapters   core usecases
// WorkspacePinsUpdater   (optional, on WorkspacePreferencesBinding) core adapters  core usecases (atomic pin customization)
// WorkspaceSettingsBatch (optional, on WorkspacePreferencesBinding) core adapters  Notifications (recipient language and zone)
// WorkspaceActors        WorkspaceActorsBinding       Access          core usecases
// WorkspaceActorNames    (optional, on WorkspaceActorsBinding) Access   module list pages via ActorNames
// WorkspaceActorsByEmail (optional, on WorkspaceActorsBinding) Access   Comments via ActorsByEmail
// WorkspaceTenants       WorkspaceTenantsBinding      Tenancy         core usecases
// Workspace service      WorkspaceServiceBinding      core usecases   core HTTP
package contracts

import (
	"context"
	"strings"
	"time"

	"github.com/gorazana/core/workspace/domain"
)

// Container bindings owned by the core workspace shell.
const (
	WorkspaceRegistryBinding    = "workspace.registry"
	WorkspacePreferencesBinding = "workspace.preferences"
	WorkspaceActorsBinding      = "workspace.actors"
	WorkspaceTenantsBinding     = "workspace.tenants"
	// WorkspaceServiceBinding resolves the core *usecases.Workspace.
	WorkspaceServiceBinding = "workspace.service"
)

// WorkspaceApp describes one launcher entry. Modules register their own apps
// with the core registry; placeholders reserve a future module's workspace.
type WorkspaceApp struct {
	// Key is stable, lowercase and URL-safe; it identifies pins and visits.
	Key         string
	Name        string
	Description string
	// Label is optional: the label key ("<module>.labels.<noun>",
	// core/blocks/labels) of the noun the app is named after. When the
	// organisation has chosen its own word for that noun, its plural names
	// the app wherever the shell shows it (launcher, sidebar, dock, search
	// palette, breadcrumbs, and a page title that is the app's name). Name
	// stays the name everywhere else, and when no word was chosen.
	Label string
	// Icon is a brand icon path below a treatment, such as "roles".
	Icon string
	// Href is the module's entry route. Placeholders use /workspaces/{key}.
	// An app with Sections and no Href opens its first permitted section.
	Href string
	// Ability is the Gate ability required to see and open the app. An app
	// with Sections may omit it: it is then visible when any section is allowed.
	Ability string
	// Group is the core-declared navigation group the app belongs to:
	// work, content, data, organisation, oversight or platform (see
	// core/workspace.Groups). Labels come from the core catalogue.
	Group string
	// Tone selects the tile tint: primary, secondary, green, blue, purple, rose,
	// stone, amber or teal (the tile-<tone>-bg/-ink design tokens).
	Tone  string
	Order int
	// Placeholder marks a reserved workspace whose module is not implemented yet.
	Placeholder bool
	// Highlights describe the planned scope of a placeholder workspace.
	Highlights []string
	// Within names the app whose sidebar entry also stands for this one
	// (Notifications and Messages are reached from the unified Inbox): while
	// that app is visible the sidebar lists only it. Pages, sections and the
	// All apps page are unchanged.
	Within string
	// Section places the app in the sidebar's primary navigation when set
	// and leaves it out of the home launcher tiles.
	Section string
	// Setup marks an app an organisation needs while it is being set up
	// (code lists, imports). While a person has not arranged their home, a
	// setup app they may open is kept among the home tiles even when the
	// catalogue order would leave it under "More apps". A saved arrangement
	// is never changed.
	Setup bool
	// Primary also lists the app among the sidebar's primary entries (after
	// Home), regardless of Within, while keeping it in the launcher tiles.
	Primary bool
	// Sections are the workspace's own pages, shown in the sidebar while the
	// workspace is open. Each section is gated by its own ability.
	Sections []WorkspaceSection
}

// WorkspaceSection is one page of a module workspace, such as Users inside Access.
type WorkspaceSection struct {
	// Key is unique within the app and selects the current sidebar entry.
	Key   string
	Label string
	// Glyph names an interface glyph from components.css, such as "people".
	Glyph   string
	Href    string
	Ability string
	// Kind is "page" (navigation) or "action" (a create action such as
	// "New report": shown as the page's primary button, not in the
	// sidebar). Empty means "action" for the "add" glyph, else "page".
	Kind string
}

// Section kinds.
const (
	SectionPage   = "page"
	SectionAction = "action"
)

// SectionKind resolves an empty Kind.
func (s WorkspaceSection) SectionKind() string {
	if s.Kind != "" {
		return s.Kind
	}
	if s.Glyph == "add" {
		return SectionAction
	}
	return SectionPage
}

// URL returns the app's entry point.
func (a WorkspaceApp) URL() string {
	if a.Href != "" {
		return a.Href
	}
	return "/workspaces/" + a.Key
}

// WorkspaceMetric is one real, permission-filtered overview value.
type WorkspaceMetric struct {
	Label string
	// Value is the figure as shown. When it is empty and Comparison is set,
	// core formats Comparison.Current in the reader's number format.
	Value string
	Hint  string
	Icon  string
	Href  string
	Order int
	// Comparison is set only when the source has a real comparison for the
	// selected period (see WorkspacePeriodFrom). Core derives the trend
	// direction and the signed change from it; sources never set them.
	Comparison *WorkspaceComparison
}

// WorkspaceComparison compares a metric's current value with the value it
// had in the previous period. Build one with core/workspace.Compare or
// CompareCounts.
type WorkspaceComparison struct {
	Current  float64
	Previous float64
	// Decimals is how many fraction digits Current and the change show (0-6).
	// The direction is decided at that precision, so 4.001 against 4.004
	// with 2 decimals is flat.
	Decimals int
	// Change, when set, is shown instead of the computed signed difference
	// (for example "+2 pts"); the direction still comes from the values.
	Change string
	// Better says which direction is good for this metric: BetterUp (more
	// is good, such as sales), BetterDown (less is good, such as overdue
	// items or costs) or "" (the default: no judgement). Without it the
	// trend is drawn in a neutral colour, showing direction only; with it
	// core marks the change as good or bad (TrendToneGood/TrendToneBad),
	// coloured by the --ui-trend-good and --ui-trend-bad tokens and named in
	// the hidden sentence. A flat change is always neutral.
	Better string
}

// Metric trend directions, derived by core from a WorkspaceComparison.
const (
	TrendUp   = "up"
	TrendDown = "down"
	TrendFlat = "flat"
)

// Which direction of a comparison is good (WorkspaceComparison.Better).
const (
	BetterUp   = "up"
	BetterDown = "down"
)

// Trend tones, derived by core from the direction and Better: a change in
// the better direction is good, the other bad; no Better or a flat change
// has no tone (neutral).
const (
	TrendToneGood = "good"
	TrendToneBad  = "bad"
)

// WorkspacePeriod is a comparison period a product offers on the Overview
// card, such as "quarter" or "month". Products register their periods with
// WorkspaceRegistry.AddPeriods; with none registered the card shows values
// only and no period select.
type WorkspacePeriod struct {
	// Key is stable, lowercase and URL-safe; it is the ?period= value.
	Key string
	// Label is a catalogue key (or literal text) such as "orders.this_quarter".
	Label string
	// Default marks the period selected when the reader has chosen none.
	// Without one, the first registered period is the default.
	Default bool
}

// WorkspacePeriodKey is the context key carrying the selected
// WorkspacePeriod to insight sources. HTTP adapters may store the value
// under this key on the framework request; others use WithWorkspacePeriod.
type WorkspacePeriodKey struct{}

// WithWorkspacePeriod returns ctx carrying the selected period.
func WithWorkspacePeriod(ctx context.Context, period WorkspacePeriod) context.Context {
	return context.WithValue(ctx, WorkspacePeriodKey{}, period)
}

// WorkspacePeriodFrom returns the period selected for this request; false
// when the product registers no periods. Periods are product-wide, so a
// source may see a key another module registered: a source that does not
// understand the selected key returns its value without a Comparison rather
// than comparing over some other window under that period's label.
func WorkspacePeriodFrom(ctx context.Context) (WorkspacePeriod, bool) {
	if ctx == nil {
		return WorkspacePeriod{}, false
	}
	period, ok := ctx.Value(WorkspacePeriodKey{}).(WorkspacePeriod)
	return period, ok && period.Key != ""
}

// WorkspaceUpdate is one dated item in the home updates feed.
type WorkspaceUpdate struct {
	Title string
	Meta  string
	Icon  string
	Href  string
	At    time.Time
}

// WorkspaceInsights supplies overview metrics and updates for the home page.
// Implementations return real stored data only. Metrics may read the
// selected period with WorkspacePeriodFrom(ctx) and attach a comparison for
// the periods they understand; for any other key (or none) they leave
// Comparison nil and show the value only.
type WorkspaceInsights interface {
	Metrics(ctx context.Context) ([]WorkspaceMetric, error)
	Updates(ctx context.Context, limit int) ([]WorkspaceUpdate, error)
}

// WorkspaceInsightSource pairs a source with the ability that may read it.
type WorkspaceInsightSource struct {
	Ability string
	Source  WorkspaceInsights
}

// WorkspaceCounter supplies an app's sidebar badge: a real count for the
// actor in the request's realm, such as unread conversations. Zero shows none.
type WorkspaceCounter interface {
	Count(ctx context.Context, userID uint) (int, error)
}

// WorkspaceCounterSource pairs an app's counter with the ability that may read it.
type WorkspaceCounterSource struct {
	App     string
	Ability string
	Source  WorkspaceCounter
}

// WorkspaceRegistry is populated by providers during boot and read per request.
type WorkspaceRegistry interface {
	Register(apps ...WorkspaceApp) error
	Apps() []WorkspaceApp
	App(key string) (WorkspaceApp, bool)
	AddInsights(ability string, source WorkspaceInsights)
	Insights() []WorkspaceInsightSource
	// AddPeriods offers comparison periods on the Overview card, in order.
	// Re-registering a key replaces it; at most one period may be Default.
	AddPeriods(periods ...WorkspacePeriod) error
	Periods() []WorkspacePeriod
	// AddCounter gives app a badge, read only when ability is allowed and
	// the app is a primary or pinned sidebar entry.
	AddCounter(app, ability string, source WorkspaceCounter)
	Counters() []WorkspaceCounterSource
}

// WorkspaceActor is the signed-in person shown by the shell.
type WorkspaceActor struct {
	ID    uint
	Name  string
	Email string
	Roles []string
	// AvatarURL is an optional same-origin image for this authenticated identity.
	AvatarURL string
}

// WorkspaceActors resolves identity details of active accounts in the
// context's realm: by session user ID, or by email (to link records such as
// directory entries to an account). Both return nil when there is none.
type WorkspaceActors interface {
	Find(ctx context.Context, userID uint) (*WorkspaceActor, error)
	FindByEmail(ctx context.Context, email string) (*WorkspaceActor, error)
}

// WorkspaceTenant is an explicitly associated tenant destination, or the
// current host's tenant for a tenant account. It grants no tenant identity.
type WorkspaceTenant struct {
	ID      uint
	Name    string
	Current bool
	// Href opens the authorized primary-domain host for separate sign-in.
	// It is empty when this value only names the current tenant account's host.
	Href string
}

// WorkspaceTenants lists server-authorized destinations. Tenant accounts see
// only their resolved host; their IDs must never be used as landlord IDs.
// Select retains the legacy landlord session choice; it does not authenticate
// a tenant account. Browser switching navigates to ForUser's host links.
type WorkspaceTenants interface {
	ForUser(ctx context.Context, userID uint) ([]WorkspaceTenant, error)
	Select(ctx context.Context, userID, tenantID uint) error
}

// WorkspacePreferences stores the actor's pinned apps and recent visits.
type WorkspacePreferences interface {
	Pins(ctx context.Context, userID uint) ([]string, error)
	Pin(ctx context.Context, userID uint, appKey string) error
	Unpin(ctx context.Context, userID uint, appKey string) error
	RecordVisit(ctx context.Context, userID uint, appKey string, at time.Time) error
	RecentVisits(ctx context.Context, userID uint, limit int) ([]domain.WorkspaceVisit, error)
	// Settings returns the stored preferences, or the defaults when none exist.
	Settings(ctx context.Context, userID uint) (domain.WorkspaceSettings, error)
	SaveSettings(ctx context.Context, userID uint, settings domain.WorkspaceSettings) error
}

// WorkspaceTablePreferences updates one table preference without overwriting other settings.
type WorkspaceTablePreferences interface {
	SetTablePageSize(ctx context.Context, userID uint, key string, size int) error
	SetTableColumns(ctx context.Context, userID uint, key string, hidden []string) error
}

// WorkspacePinsUpdater optionally supports default pins and atomic customization.
// UpdatePins serializes pin and settings writes for this actor in ctx's realm.
// The callback receives stored keys and the customization marker. On success,
// both its ordered selection and a true marker are committed together. Callback
// or storage failures roll back the whole change. Display settings saves retain
// the marker under the same serialization boundary.
type WorkspacePinsUpdater interface {
	UpdatePins(ctx context.Context, userID uint, update func(keys []string, customized bool) ([]string, error)) error
}

// WorkspaceSettingsBatch is the optional batch form of
// WorkspacePreferences.Settings (PERF-F15a), implemented by the
// WorkspacePreferencesBinding value: the settings of several users in the
// context's realm in a fixed number of reads. Every user asked is in the
// map; a user with no stored settings gets DefaultWorkspaceSettings(). An
// error is returned for the whole call.
type WorkspaceSettingsBatch interface {
	SettingsEach(ctx context.Context, ids []uint) (map[uint]domain.WorkspaceSettings, error)
}

// WorkspaceActorName is the identity a list shows for one account: never a
// credential or a grant (PERF-F5, PA-04).
type WorkspaceActorName struct {
	ID    uint
	Name  string
	Email string
}

// Label is the name, or the email when the account has no name.
func (n WorkspaceActorName) Label() string {
	if n.Name != "" {
		return n.Name
	}
	return n.Email
}

// WorkspaceActorNames is the optional batch form of WorkspaceActors.Find,
// implemented by the WorkspaceActorsBinding value. Names returns, in one
// read per call, the IDs that Find would answer with an actor; unknown,
// inactive and API identities and ID 0 are absent. The map is never nil.
type WorkspaceActorNames interface {
	Names(ctx context.Context, ids []uint) (map[uint]WorkspaceActorName, error)
}

// ActorNames names ids through actors: one batch when actors implements
// WorkspaceActorNames, otherwise one Find per distinct non-zero ID (keeping
// the first error and the names found). Nil actors or no IDs give an empty
// map.
func ActorNames(ctx context.Context, actors WorkspaceActors, ids []uint) (map[uint]WorkspaceActorName, error) {
	out := map[uint]WorkspaceActorName{}
	if actors == nil {
		return out, nil
	}
	seen := make(map[uint]bool, len(ids))
	distinct := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id != 0 && !seen[id] {
			seen[id] = true
			distinct = append(distinct, id)
		}
	}
	if len(distinct) == 0 {
		return out, nil
	}
	if batch, ok := actors.(WorkspaceActorNames); ok {
		names, err := batch.Names(ctx, distinct)
		if names == nil {
			names = out
		}
		return names, err
	}
	var first error
	for _, id := range distinct {
		actor, err := actors.Find(ctx, id)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		if actor != nil {
			out[id] = WorkspaceActorName{ID: actor.ID, Name: actor.Name, Email: actor.Email}
		}
	}
	return out, first
}

// WorkspaceActorsByEmail is the optional batch form of FindByEmail
// (PERF-F16b), implemented by the WorkspaceActorsBinding value. Keys are
// lowercased, trimmed addresses; an address is present only when
// FindByEmail would answer with an actor (an active account in the realm of
// ctx). The map is never nil. It runs in the tenant of ctx and keeps no
// state between calls.
type WorkspaceActorsByEmail interface {
	FindEachByEmail(ctx context.Context, emails []string) (map[string]WorkspaceActorName, error)
}

// ActorsByEmail finds the accounts with these addresses through actors.
// Addresses are lowercased and trimmed; empty and repeated ones are dropped.
// When actors implements WorkspaceActorsByEmail it makes one batch call and
// keeps only the addresses asked (a failed batch is retried per address);
// otherwise it calls FindByEmail per address, skipping one that fails and
// returning the first error with the accounts found. Nil actors or no
// addresses give an empty map. The map is never nil.
func ActorsByEmail(ctx context.Context, actors WorkspaceActors, emails []string) (map[string]WorkspaceActorName, error) {
	out := map[string]WorkspaceActorName{}
	if actors == nil {
		return out, nil
	}
	seen := make(map[string]bool, len(emails))
	distinct := make([]string, 0, len(emails))
	for _, email := range emails {
		email = strings.ToLower(strings.TrimSpace(email))
		if email != "" && !seen[email] {
			seen[email] = true
			distinct = append(distinct, email)
		}
	}
	if len(distinct) == 0 {
		return out, nil
	}
	if batch, ok := actors.(WorkspaceActorsByEmail); ok {
		if found, err := batch.FindEachByEmail(ctx, distinct); err == nil {
			for _, email := range distinct {
				if actor, ok := found[email]; ok {
					out[email] = actor
				}
			}
			return out, nil
		}
	}
	var first error
	for _, email := range distinct {
		actor, err := actors.FindByEmail(ctx, email)
		if err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		if actor != nil {
			out[email] = WorkspaceActorName{ID: actor.ID, Name: actor.Name, Email: actor.Email}
		}
	}
	return out, first
}
