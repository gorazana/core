package http

import (
	"context"
	"errors"
	"net/url"
	"path"
	"strings"

	kernelerrs "github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"

	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/contracts"
	coredatabase "github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/workspace"
	"github.com/gorazana/core/workspace/domain"
	"github.com/gorazana/core/workspace/usecases"
)

// HomeAbility opens the workspace home launcher.
const HomeAbility = "core.home.view"

// WorkspacePageOptions describes one page rendered inside the workspace shell.
type WorkspacePageOptions struct {
	// Title is the complete document title.
	Title string
	// Active is the current app key, or "home", "apps", "account" or "help".
	Active string
	// Section is the open workspace's current sidebar section, such as "users".
	Section string
	// RecordVisit stores Active as a recent visit for registered apps.
	RecordVisit bool
}

// WorkspaceShell is the server-owned data projected into React WorkspaceLayout.
type WorkspaceShell struct {
	usecases.Shell
	Actor       *contracts.WorkspaceActor
	Tenants     []contracts.WorkspaceTenant
	Tenant      *contracts.WorkspaceTenant
	CanSwitch   bool
	Active      string
	CanViewHome bool
	Status      string
	StatusTone  string
	ReturnPath  string
	// Current is the open module workspace, whose sections fill the sidebar.
	Current *usecases.Current
	// Realm is "tenant" on a resolved tenant host and "platform" on landlord hosts.
	Realm string
	// SidebarCollapsed restores the actor's compact sidebar without a flash.
	SidebarCollapsed bool
	// Settings are the actor's workspace preferences.
	Settings domain.WorkspaceSettings
	// Inbox is set when a Notifications module is installed: the unread
	// count for the shell's bell.
	Inbox *ShellInbox
	// Search is set when a Search module is installed: where the palette
	// asks for records and where full results live.
	Search *ShellSearch
	// Support is set while a support session is active for the actor: the
	// operator on central hosts, the support identity on the tenant host.
	Support *ShellSupport
	// GroupKeys maps app keys to their declared navigation group; Groups
	// are the realm's groups in order with their labels (UX-W1-04).
	GroupKeys map[string]string
	Groups    []ShellGroupView
}

// ShellGroupView is one sidebar navigation group.
type ShellGroupView struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

// ShellInbox is the bell: where the inbox is and how much is unread
// (notifications plus messages when Messages is installed). Asked for JSON,
// URL answers {"data": rows} or {"data": {"rows": rows}} with each row's
// title, created_at, read and open_url: the bell's preview reads it.
type ShellInbox struct {
	URL    string `json:"url"`
	Unread int    `json:"unread"`
}

// ShellSearch tells the palette where to search records.
type ShellSearch struct {
	URL string `json:"url"`
	API string `json:"api"`
}

// Sidebar preference cookie, written through the workspace sidebar endpoint.
const SidebarCookie = "ui_sidebar"

// Realm names for WorkspaceShell.Realm.
const (
	RealmTenant   = "tenant"
	RealmPlatform = "platform"
)

// Authorize adapts the request's Gate to the use-case authorizer port.
func Authorize(ctx contractshttp.Context) usecases.Authorizer {
	gate := facades.Gate(ctx)
	return func(ability string) bool { return ability != "" && gate.Allows(ability, nil) }
}

// WorkspaceService resolves the provider-bound workspace use case.
func WorkspaceService() (*usecases.Workspace, error) {
	return facades.Resolve[*usecases.Workspace](contracts.WorkspaceServiceBinding)
}

// WorkspacePage builds the shell for a signed-in actor. It returns
// ErrUnauthenticated when the session has no existing user, and an error
// classified Unavailable (with ErrUnauthenticated when identity
// could not be resolved) when the store could not answer: a shell whose apps
// were hidden by failed permission checks is never served (PERF-F2).
func WorkspacePage(ctx contractshttp.Context, options WorkspacePageOptions) (*Frame, error) {
	if err := signedIn(ctx); err != nil {
		return nil, err
	}
	// Personal state (pins, visits, settings, inbox, badges, tenants) is
	// read only for a User actor; a support session sees the defaults under
	// its operator label (ADR-23 R59.9). userID is 0 for "no personal state".
	userID, personal := PersonalAccount(ctx)
	support := kernelscope.From(ctx).Actor.Kind == kernelscope.Support
	var actor *contracts.WorkspaceActor
	switch {
	case personal:
		actors, err := facades.Resolve[contracts.WorkspaceActors](contracts.WorkspaceActorsBinding)
		if err != nil {
			return nil, err
		}
		if actor, err = actors.Find(ctx, userID); err != nil {
			return nil, err
		}
		if actor == nil {
			return nil, ErrUnauthenticated
		}
	case support:
		session, ok := CurrentSupport(ctx)
		if !ok {
			return nil, ErrUnauthenticated
		}
		actor = &contracts.WorkspaceActor{Name: session.OperatorLabel}
	default:
		// Service and System actors have no workspace: its pages are for people.
		return nil, ErrUnauthenticated
	}
	service, err := WorkspaceService()
	if err != nil {
		return nil, err
	}
	allows := Authorize(ctx)
	state, err := service.Shell(ctx, userID, allows)
	if err != nil {
		return nil, err
	}
	for _, warning := range state.Warnings {
		Log(ctx).Warningf("Workspace badge is unavailable: %v", warning)
	}
	status, tone := PullNotice(ctx)
	shell := &WorkspaceShell{
		Shell:            state,
		Actor:            actor,
		Active:           options.Active,
		CanViewHome:      allows(HomeAbility),
		Status:           status,
		StatusTone:       tone,
		ReturnPath:       LocalPath(ctx.Request().Path(), "/dashboard"),
		Current:          service.Current(options.Active, options.Section, allows),
		Realm:            RealmPlatform,
		SidebarCollapsed: ctx.Request().Cookie(SidebarCookie) == "collapsed",
	}
	if kernelscope.From(ctx).Tenant != 0 {
		shell.Realm = RealmTenant
	}
	// A failed permission or badge lookup marked the request: stop before
	// the inbox, settings and visit queries (PERF-F2).
	if Unavailable(ctx) {
		return nil, kernelerrs.New(kernelerrs.Unavailable, "core.service.unavailable", "core.errors.unavailable")
	}
	if inbox, err := facades.Resolve[contracts.Inbox](contracts.InboxBinding); err == nil && personal {
		unread, _ := inbox.Unread(ctx, userID)
		target := "/notifications"
		if shell.Realm == RealmTenant {
			// One inbox entry: the unified inbox counts messages too. The
			// sidebar's Messages badge is the messages-only figure.
			target = "/inbox"
			unread += shellCounter(ctx, userID, contracts.MessagesAppKey, service.Registry(), state, allows)
		}
		shell.Inbox = &ShellInbox{URL: target, Unread: unread}
	}
	if _, err := facades.Resolve[contracts.Searcher](contracts.SearchBinding); err == nil {
		routes, err := ClientRoutes(facades.App())
		if err != nil {
			return nil, registryUnavailable(err)
		}
		shell.Search = clientSearchRoutes(routes)
	}
	if support {
		// Only a support session shows the banner, never a member whose
		// account id equals an operator's.
		shell.Support = supportBanner(ctx)
	}
	if shell.Settings, err = service.Settings(ctx, userID); err != nil {
		degraded(ctx, "Workspace settings", err)
	}
	if personal {
		shell.Tenants, shell.Tenant = tenants(ctx, userID)
	}
	shell.CanSwitch = len(shell.Tenants) > 1
	if personal && options.RecordVisit && options.Active != "" {
		if err := service.Visit(ctx, userID, options.Active); err != nil {
			degraded(ctx, "Workspace visit", err)
		}
	}

	shell.GroupKeys = map[string]string{}
	for _, app := range shell.Apps {
		shell.GroupKeys[app.Key] = workspace.GroupOf(app)
	}
	for _, group := range workspace.Groups {
		if group == workspace.GroupPlatform && shell.Realm != RealmPlatform {
			continue
		}
		shell.Groups = append(shell.Groups, ShellGroupView{Key: group, Label: Text(ctx, workspace.GroupLabel(group), nil)})
	}
	shell.Apps, shell.Primary, shell.Pinned = localiseApps(ctx, shell.Apps), localiseApps(ctx, shell.Primary), localiseApps(ctx, shell.Pinned)
	title := Display(ctx, options.Title)
	if shell.Current != nil {
		// A page titled with its app's name follows the organisation's word
		// for it, like the launcher (WorkspaceApp.Label).
		plain := Display(ctx, shell.Current.App.Name)
		shell.Current.App = localiseApp(ctx, shell.Current.App)
		if shell.Current.App.Name != plain {
			title = retitle(title, plain, shell.Current.App.Name)
		}
		for i := range shell.Current.Sections {
			shell.Current.Sections[i].Label = Display(ctx, shell.Current.Sections[i].Label)
		}
	}
	if Unavailable(ctx) {
		return nil, kernelerrs.New(kernelerrs.Unavailable, "core.service.unavailable", "core.errors.unavailable")
	}
	return &Frame{Title: title, Shell: shell, Crumbs: shell.pageCrumbs(ctx.Request().Path(), title, func(key string) string { return Text(ctx, key, nil) })}, nil
}

// Crumb is one breadcrumb in the top bar. The last crumb is the current page.
type Crumb struct {
	Label string `json:"label"`
	Href  string `json:"href,omitempty"`
	Glyph string `json:"glyph,omitempty"`
}

var pageLabels = map[string]string{"apps": "core.all_apps", "help": "core.help_and_support", "account": "core.my_account", "search": "core.search", "preferences": "core.workspace_settings"}

// crumbs starts at the open workspace and its current section, or the core
// page itself. Controllers extend it with Frame.AddCrumb.
func (s *WorkspaceShell) crumbs(text func(key string) string) []Crumb {
	if s.Current != nil {
		trail := []Crumb{{Label: s.Current.App.Name, Href: s.Current.App.URL()}}
		for _, section := range s.Current.Sections {
			if section.Current {
				trail = append(trail, Crumb{Label: section.Label, Href: section.Href})
			}
		}
		return trail
	}
	if label, ok := pageLabels[s.Active]; ok {
		return []Crumb{{Label: text(label)}}
	}
	root := Crumb{Label: text("core.home"), Href: "/dashboard", Glyph: "home"}
	if !s.CanViewHome {
		root.Href = "/account"
	}
	return []Crumb{root}
}

// pageCrumbs links the known core parent for nested pages that do not have
// a registered workspace section. The root pages retain their ordinary
// unlinked breadcrumb; do not synthesize a parent by guessing URL segments.
func (s *WorkspaceShell) pageCrumbs(current, title string, text func(string) string) []Crumb {
	trail := s.crumbs(text)
	root := map[string]string{"account": "/account", "help": "/help", "preferences": "/workspace/settings", "apps": "/apps", "search": "/search"}[s.Active]
	if s.Current == nil && len(trail) == 1 && root != "" && strings.HasPrefix(current, root+"/") {
		trail[0].Href = root
		trail = append(trail, Crumb{Label: title})
	}
	return trail
}

// logicalParent uses the authorized, pre-deduplication trail. Display
// deduplication can collapse equal app/section labels even when their
// destinations differ; that must not discard the actual parent action.
func logicalParent(trail []Crumb, current string) *Crumb {
	internal := func(raw string) string {
		if !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") || strings.Contains(raw, "\\") {
			return ""
		}
		u, err := url.Parse(raw)
		if err != nil || u.IsAbs() || u.Host != "" || strings.HasPrefix(u.Path, "//") || strings.ContainsAny(u.Path, "\\\r\n\t") {
			return ""
		}
		return path.Clean(u.Path)
	}
	where := internal(current)
	if where == "" {
		return nil
	}
	for i := len(trail) - 1; i >= 0; i-- {
		if dest := internal(trail[i].Href); dest != "" && dest != where {
			parent := trail[i]
			return &parent
		}
	}
	return nil
}

// Frame is what every page carries besides its own props: the title, the
// signed-in shell (nil on public pages) and the breadcrumb trail.
type Frame struct {
	Title  string
	Shell  *WorkspaceShell
	Crumbs []Crumb
	// Form replaces the flashed form state, e.g. with translated errors.
	Form *FormState
}

// AddCrumb appends a record or drawer to the breadcrumb trail.
func (f *Frame) AddCrumb(label, href string) {
	if f != nil {
		f.Crumbs = append(f.Crumbs, Crumb{Label: label, Href: href})
	}
}

// DistinctCrumbs drops a crumb repeating the label of the one before it
// ("Settings › Settings"); the later crumb's link wins, so the trail still
// ends on the current page (UX-W1-04). An explicitly supplied home-glyph root
// remains a separate level.
func DistinctCrumbs(trail []Crumb) []Crumb {
	out := make([]Crumb, 0, len(trail))
	for _, crumb := range trail {
		if n := len(out); n > 0 && out[n-1].Glyph != "home" && strings.EqualFold(strings.TrimSpace(out[n-1].Label), strings.TrimSpace(crumb.Label)) {
			if crumb.Glyph == "" {
				crumb.Glyph = out[n-1].Glyph
			}
			out[n-1] = crumb
			continue
		}
		out = append(out, crumb)
	}
	return out
}

// tenants reads authorized destinations only for a trusted tenant scope.
// Landlord pages omit the operator's tenant directory from their shell.
func tenants(ctx context.Context, userID uint) ([]contracts.WorkspaceTenant, *contracts.WorkspaceTenant) {
	if kernelscope.From(ctx).Tenant == 0 {
		return nil, nil
	}
	directory, err := facades.Resolve[contracts.WorkspaceTenants](contracts.WorkspaceTenantsBinding)
	if err != nil {
		// No module has bound a tenant directory.
		return nil, nil
	}
	list, err := directory.ForUser(ctx, userID)
	if err != nil {
		Log(ctx).Warningf("Workspace tenants are unavailable: %v", err)
		return nil, nil
	}
	for i := range list {
		if list[i].Current {
			return list, &list[i]
		}
	}
	return list, nil
}

// degraded logs a failure the page survives: nothing for an aborted
// request, one rate-limited warning per request for an unavailable store,
// otherwise a warning as before.
func degraded(ctx context.Context, source string, err error) {
	if coredatabase.Aborted(ctx, err) {
		return
	}
	if coredatabase.IsUnavailable(err) {
		LogUnavailable(ctx, source, err)
		return
	}
	Log(ctx).Warningf("%s failed: %v", source, err)
}

// WorkspaceFailure renders the right response when WorkspacePage fails.
func WorkspaceFailure(ctx contractshttp.Context, err error) contractshttp.Response {
	if coredatabase.IsUnavailable(err) || Unavailable(ctx) {
		ReportFailure(ctx, "Workspace", err)
		return UnavailableResponse(ctx)
	}
	if errors.Is(err, ErrUnauthenticated) {
		location, routeErr := loginLocation(facades.App())
		if routeErr != nil {
			ReportFailure(ctx, "Sign-in route", routeErr)
			return UnavailableResponse(ctx)
		}
		return UnauthorizedResponse(ctx, ResponseOptions{Redirect: location, Namespace: "auth"})
	}
	return ErrorResponse(ctx, err, ResponseOptions{Redirect: "/", Namespace: "auth"})
}
