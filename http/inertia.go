package http

import (
	"context"
	"encoding/json"
	"maps"
	"sort"
	"strconv"
	"strings"
	"time"

	kernelscope "github.com/gorazana/core/kernel/scope"

	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/foundation"
	"github.com/goravel/inertia/facades"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/workspace"
	"github.com/gorazana/core/workspace/domain"
	"github.com/gorazana/core/workspace/usecases"
)

// mergeProps adds a page's own props to the shared ones; a page prop wins
// over a shared prop of the same name. A map is copied as it is. Any other
// value is encoded once and split into its top-level fields, each kept as
// encoded JSON (PERF-F15c, PA-24): the response encodes them again as they
// are, instead of decoding the whole tree into maps and encoding it a
// second time. The Inertia adapters only copy and filter top-level keys, so
// partial reloads still work. "errors" stays decoded for the adapter
// (which adds flashed context errors to its map), and "title" stays decoded
// because the document template renders it before React mounts. A value that is not a JSON object,
// or that cannot be encoded, adds nothing.
func mergeProps(merged map[string]any, props any) {
	if props == nil {
		return
	}
	if propMap, ok := props.(map[string]any); ok {
		maps.Copy(merged, propMap)
		return
	}
	marshaled, err := json.Marshal(props)
	if err != nil {
		return
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(marshaled, &fields); err != nil || fields == nil {
		return
	}
	for k, raw := range fields {
		if k == "errors" || k == "title" {
			var decoded any
			if err := json.Unmarshal(raw, &decoded); err != nil {
				continue
			}
			merged[k] = decoded
			continue
		}
		merged[k] = raw
	}
}

// clearMissingPagerProps accepts only bounded top-level JSON field names.
// A client can request removal of stale keys, never inject a value or
// change the authorised server projection.
func clearMissingPagerProps(props map[string]any, keys string) {
	if len(keys) == 0 || len(keys) > 4096 {
		return
	}
	for _, key := range strings.Split(keys, ",") {
		if len(key) == 0 || len(key) > 80 || key == "urls" || key == "__proto__" || key == "constructor" || key == "prototype" {
			continue
		}
		valid := true
		for i, r := range key {
			if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || i > 0 && r >= '0' && r <= '9') {
				valid = false
				break
			}
		}
		if valid {
			if _, present := props[key]; !present {
				props[key] = nil
			}
		}
	}
}

// PageOptions are the transport options for an Inertia page.
type PageOptions struct {
	Status int    // 0 means 200
	Form   string // form namespace whose flashed errors, old input and message to share
	// OwnerMessageKeys optionally limits the page owner namespace; core shell messages always remain complete.
	OwnerMessageKeys []string
	// MessageOwner is the trusted server-selected catalogue owner when a page
	// uses a shared renderer. Empty preserves component-prefix inference.
	MessageOwner string
}

// ShellActorView is the authenticated user representation in the shell.
type ShellActorView struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Email     string   `json:"email"`
	Initials  string   `json:"initials"`
	Roles     []string `json:"roles,omitempty"`
	AvatarURL string   `json:"avatarUrl,omitempty"`
}

// ShellTenantView is a tenant the user has access to.
type ShellTenantView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Current bool   `json:"current"`
	Href    string `json:"href,omitempty"`
}

// ShellCurrentSectionView is an active section in the open workspace.
type ShellCurrentSectionView struct {
	// Kind is "page" or "action" (shown as the page's primary action).
	Kind    string `json:"kind"`
	Key     string `json:"key"`
	Label   string `json:"label"`
	Glyph   string `json:"glyph"`
	Href    string `json:"href"`
	Current bool   `json:"current"`
}

// ShellAppView is a launcher application or current workspace definition.
type ShellAppView struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Icon        string `json:"icon,omitempty"`
	Href        string `json:"href"`
	Group       string `json:"group,omitempty"`
	// Within is the app whose sidebar entry stands for this one.
	Within string `json:"within,omitempty"`
	// GroupKey is the declared navigation group (work, content, …).
	GroupKey    string                    `json:"groupKey,omitempty"`
	Tone        string                    `json:"tone,omitempty"`
	Placeholder bool                      `json:"placeholder,omitempty"`
	Sections    []ShellCurrentSectionView `json:"sections,omitempty"`
	// Badge is the entry's real count (such as unread conversations), set
	// on primary and pinned entries only when above zero.
	Badge int `json:"badge,omitempty"`
}

// ShellSettingsView holds user workspace preferences.
type ShellSettingsView struct {
	Theme          string              `json:"theme"`
	Density        string              `json:"density"`
	TablePageSizes map[string]int      `json:"tablePageSizes,omitempty"`
	TableColumns   map[string][]string `json:"tableColumns,omitempty"`
	ShowDock       bool                `json:"showDock"`
	ShowPinned     bool                `json:"showPinned"`
	ReduceMotion   bool                `json:"reduceMotion"`
	TextSize       int                 `json:"textSize,omitempty"`
	HighContrast   bool                `json:"highContrast,omitempty"`
	FocusOutline   bool                `json:"focusOutline,omitempty"`
	UnderlineLinks bool                `json:"underlineLinks,omitempty"`
	DockApps       int                 `json:"dockApps"`
	Columns        int                 `json:"columns"`
	TileSize       string              `json:"tileSize"`
	TileLabels     bool                `json:"tileLabels"`
	HomeApps       int                 `json:"homeApps"`
	Arrange        bool                `json:"arrange"`
	ShowOverview   bool                `json:"showOverview"`
	ShowUpdates    bool                `json:"showUpdates"`
	ShowRecent     bool                `json:"showRecent"`
}

// ShellView is the clean, serialized view model for the workspace shell.
type ShellView struct {
	Actor            *ShellActorView   `json:"actor"`
	Realm            string            `json:"realm"`
	Tenants          []ShellTenantView `json:"tenants,omitempty"`
	Tenant           *ShellTenantView  `json:"tenant,omitempty"`
	CanSwitch        bool              `json:"canSwitch"`
	CanViewHome      bool              `json:"canViewHome"`
	Active           string            `json:"active"`
	Current          *ShellAppView     `json:"current,omitempty"`
	Apps             []ShellAppView    `json:"apps,omitempty"`
	Primary          []ShellAppView    `json:"primary,omitempty"`
	Pinned           []ShellAppView    `json:"pinned,omitempty"`
	Groups           []ShellGroupView  `json:"groups,omitempty"`
	Dock             []ShellAppView    `json:"dock,omitempty"`
	Settings         ShellSettingsView `json:"settings"`
	SidebarCollapsed bool              `json:"sidebarCollapsed"`
	ReturnPath       string            `json:"returnPath"`
	Status           string            `json:"status,omitempty"`
	StatusTone       string            `json:"statusTone,omitempty"`
	Inbox            *ShellInbox       `json:"inbox,omitempty"`
	Search           *ShellSearch      `json:"search,omitempty"`
	Support          *ShellSupport     `json:"support,omitempty"`
}

// BuildShellView converts a WorkspaceShell into a clean ShellView struct for serialization.
func BuildShellView(shell *WorkspaceShell) *ShellView {
	if shell == nil {
		return nil
	}

	view := &ShellView{
		Realm:            shell.Realm,
		CanSwitch:        shell.CanSwitch,
		CanViewHome:      shell.CanViewHome,
		Active:           shell.Active,
		SidebarCollapsed: shell.SidebarCollapsed,
		ReturnPath:       shell.ReturnPath,
		Status:           shell.Status,
		StatusTone:       shell.StatusTone,
		Inbox:            shell.Inbox,
		Search:           shell.Search,
		Support:          shell.Support,
		Groups:           shell.Groups,
		Settings: ShellSettingsView{
			Theme:          shell.Settings.Theme,
			Density:        shell.Settings.Density,
			TablePageSizes: shell.Settings.TablePageSizes,
			TableColumns:   shell.Settings.TableColumns,
			ShowDock:       shell.Settings.ShowDock,
			ShowPinned:     shell.Settings.ShowPinned,
			ReduceMotion:   shell.Settings.ReduceMotion,
			TextSize:       shell.Settings.TextSize, HighContrast: shell.Settings.HighContrast, FocusOutline: shell.Settings.FocusOutline, UnderlineLinks: shell.Settings.UnderlineLinks,
			DockApps:     shell.Settings.DockApps,
			Columns:      shell.Settings.Columns,
			TileSize:     shell.Settings.TileSize,
			TileLabels:   shell.Settings.TileLabels,
			HomeApps:     shell.Settings.HomeApps,
			Arrange:      shell.Settings.Arrange,
			ShowOverview: shell.Settings.ShowOverview,
			ShowUpdates:  shell.Settings.ShowUpdates,
			ShowRecent:   shell.Settings.ShowRecent,
		},
	}

	if shell.Actor != nil {
		view.Actor = &ShellActorView{
			ID:        actorID(shell.Actor.ID),
			Name:      shell.Actor.Name,
			Email:     shell.Actor.Email,
			AvatarURL: shell.Actor.AvatarURL,
			Initials:  Initials(shell.Actor.Name),
			Roles:     shell.Actor.Roles,
		}
	}

	if len(shell.Tenants) > 0 {
		view.Tenants = make([]ShellTenantView, len(shell.Tenants))
		for i, s := range shell.Tenants {
			view.Tenants[i] = ShellTenantView{
				ID:      strconv.FormatUint(uint64(s.ID), 10),
				Name:    s.Name,
				Current: s.Current,
				Href:    s.Href,
			}
		}
	}

	if shell.Tenant != nil {
		view.Tenant = &ShellTenantView{
			ID:      strconv.FormatUint(uint64(shell.Tenant.ID), 10),
			Name:    shell.Tenant.Name,
			Current: true,
			Href:    shell.Tenant.Href,
		}
	}

	if shell.Current != nil {
		currentApp := &ShellAppView{
			Key:         shell.Current.App.Key,
			Name:        shell.Current.App.Name,
			Description: shell.Current.App.Description,
			Icon:        shell.Current.App.Icon,
			Href:        shell.Current.App.URL(),
			Group:       shell.Current.App.Group,
			GroupKey:    shell.GroupKeys[shell.Current.App.Key],
			Tone:        shell.Current.App.Tone,
			Placeholder: shell.Current.App.Placeholder,
		}
		if len(shell.Current.Sections) > 0 {
			currentApp.Sections = make([]ShellCurrentSectionView, len(shell.Current.Sections))
			for i, sec := range shell.Current.Sections {
				currentApp.Sections[i] = ShellCurrentSectionView{
					Kind:    sec.SectionKind(),
					Key:     sec.Key,
					Label:   sec.Label,
					Glyph:   sec.Glyph,
					Href:    sec.Href,
					Current: sec.Current,
				}
			}
		}
		view.Current = currentApp
	}

	if len(shell.Apps) > 0 {
		view.Apps = make([]ShellAppView, len(shell.Apps))
		for i, a := range shell.Apps {
			view.Apps[i] = ShellAppView{
				Key:         a.Key,
				Name:        a.Name,
				Description: a.Description,
				Icon:        a.Icon,
				Href:        a.URL(),
				Group:       a.Group,
				GroupKey:    shell.GroupKeys[a.Key],
				Within:      a.Within,
				Tone:        a.Tone,
				Placeholder: a.Placeholder,
			}
		}
	}

	for _, p := range shell.Primary {
		view.Primary = append(view.Primary, ShellAppView{
			Key:         p.Key,
			Name:        p.Name,
			Description: p.Description,
			Icon:        p.Icon,
			Href:        p.URL(),
			Group:       p.Group,
			GroupKey:    shell.GroupKeys[p.Key],
			Within:      p.Within,
			Tone:        p.Tone,
			Placeholder: p.Placeholder,
			Badge:       shell.Badges[p.Key],
		})
	}

	if len(shell.Pinned) > 0 {
		view.Pinned = make([]ShellAppView, len(shell.Pinned))
		for i, p := range shell.Pinned {
			view.Pinned[i] = ShellAppView{
				Key:         p.Key,
				Name:        p.Name,
				Description: p.Description,
				Icon:        p.Icon,
				Href:        p.URL(),
				Group:       p.Group,
				GroupKey:    shell.GroupKeys[p.Key],
				Tone:        p.Tone,
				Placeholder: p.Placeholder,
				Badge:       shell.Badges[p.Key],
			}
		}
	}

	dockCount := shell.Settings.DockApps
	if dockCount > 0 && len(view.Pinned) > 0 {
		if dockCount > len(view.Pinned) {
			dockCount = len(view.Pinned)
		}
		view.Dock = view.Pinned[:dockCount]
	}

	return view
}

// Page renders an Inertia page. JSON API clients (WantsJSON) never reach
// this: controllers keep returning their JSON body for them.
func Page(ctx contractshttp.Context, component string, props any, frame *Frame, options ...PageOptions) contractshttp.Response {
	var opts PageOptions
	if len(options) > 0 {
		opts = options[0]
	}

	status := opts.Status
	if unavailableRead(ctx, status) {
		return UnavailableResponse(ctx)
	}
	if status != 0 && status != contractshttp.StatusOK {
		component = "core/workspace/Status"
		opts.MessageOwner = ""
	}

	merged := make(map[string]any)

	var shell *ShellView
	crumbs := []Crumb{}
	var parent *Crumb
	app := CurrentApp(ctx)
	title := app.Name
	var notice *NoticeView

	if frame != nil {
		if frame.Title != "" && frame.Title != app.Name {
			title = frame.Title + " · " + app.Name
		}
		if frame.Shell != nil {
			shell = BuildShellView(frame.Shell)
			notice = NewNotice(frame.Shell.Status, frame.Shell.StatusTone)
		}
		if frame.Crumbs != nil {
			crumbs = DistinctCrumbs(frame.Crumbs)
			if frame.Shell != nil {
				parent = logicalParent(frame.Crumbs, ctx.Request().Path())
			}
		}
	}
	csrf := CSRFToken(ctx)

	if notice == nil {
		notice = NewNotice(PullNotice(ctx))
	}

	errors := make(map[string]any)
	old := make(map[string]any)
	message := ""

	if opts.Form != "" || (frame != nil && frame.Form != nil) {
		var form FormState
		if frame != nil && frame.Form != nil {
			form = *frame.Form
		} else {
			form = PullForm(ctx, opts.Form)
		}
		message = form.Message
		for k, v := range form.Errors {
			errors[k] = v
		}
		for k, v := range form.Old {
			old[k] = v
		}
	}

	merged["csrf_token"] = csrf
	merged["shell"] = shell
	merged["crumbs"] = crumbs
	merged["page_parent"] = parent
	merged["title"] = title
	merged["product"] = app
	merged["brand"] = CurrentBrand(ctx)
	urls, err := clientRoutesView(foundation.App)
	if err != nil {
		MarkUnavailable(ctx, err)
		// A registry failure also prevents rendering the normal error page,
		// which needs the same route metadata. Terminate without page props.
		unavailableHeaders(ctx)
		return ctx.Response().Data(contractshttp.StatusServiceUnavailable, "text/plain; charset=utf-8", []byte("Service Unavailable"))
	}
	merged["urls"] = urls
	includeHost, err := includesHostTenant(foundation.App, shell, component)
	if err != nil {
		MarkUnavailable(ctx, err)
		unavailableHeaders(ctx)
		return ctx.Response().Data(contractshttp.StatusServiceUnavailable, "text/plain; charset=utf-8", []byte("Service Unavailable"))
	}
	if includeHost {
		// The signed-in tenant shell and declared branded public pages share
		// the host's profile; landlord and unrelated public pages skip it.
		if host := CurrentHostTenant(ctx); host != nil {
			merged["host_tenant"] = host
		}
	}
	merged["notice"] = notice
	merged["errors"] = errors
	merged["message"] = message
	merged["old"] = old
	merged["i18n"] = pageI18n(ctx, component, opts.MessageOwner, opts.OwnerMessageKeys)

	mergeProps(merged, props)
	// The shared pager reloads every dynamic prop, excluding only the static
	// route manifest. Explicitly clear any formerly present optional prop
	// omitted by this response (permission changes and one-time reveals).
	if ctx.Request().Header("X-Inertia-Partial-Component") == component &&
		ctx.Request().Header("X-Inertia-Partial-Except") == "urls" &&
		ctx.Request().Header("X-Inertia-Partial-Data") == "" {
		clearMissingPagerProps(merged, ctx.Request().Header("X-Starter-Pager-Keys"))
	}

	// Inertia keeps every page object, props included, in history.state. Tenant
	// pages and every signed-in (shell) page encrypt it, so personal data and
	// one-time reveals do not outlive logout, whose ClearHistory drops the key.
	if (kernelscope.From(ctx).Tenant != 0) || shell != nil {
		facades.Inertia().EncryptHistory(ctx)
	}
	// The first anonymous login in a session is a security boundary, including
	// session expiry. Do not invalidate history on every subsequent refresh:
	// the client still discards stale workspace state before Inertia starts.
	anonymousLogin := component == "access/auth/Login" && (shell == nil || shell.Actor == nil)
	session := requestSession(ctx)
	clear := anonymousLogin && session == nil
	if session != nil {
		clear, _ = session.Pull(historyClearKey).(bool)
		if anonymousLogin {
			id := session.GetID()
			seen, _ := session.Get(historyAnonymousKey).(string)
			if id == "" || seen != id {
				clear = true
				// Authentication regenerates the session ID; expiration loses
				// the stored marker. Both therefore open a new boundary.
				session.Put(historyAnonymousKey, id)
			}
		}
	}
	if clear {
		facades.Inertia().ClearHistory(ctx)
	}
	InstallFrontendNotice()
	resp := facades.Inertia().Render(ctx, component, merged)
	if status != 0 && status != contractshttp.StatusOK {
		return &statusInertiaResponse{status: status, ctx: ctx, inner: resp}
	}
	return resp
}

type statusInertiaResponse struct {
	status int
	ctx    contractshttp.Context
	inner  contractshttp.Response
}

func (s *statusInertiaResponse) Render() error {
	s.ctx.Response().Writer().WriteHeader(s.status)
	return s.inner.Render()
}

// WorkspaceTileView is a serialized tile in the launcher grid.
type WorkspaceTileView struct {
	Key         string   `json:"key"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Icon        string   `json:"icon,omitempty"`
	URL         string   `json:"url"`
	Tone        string   `json:"tone,omitempty"`
	Group       string   `json:"group,omitempty"`
	Placeholder bool     `json:"placeholder,omitempty"`
	Highlights  []string `json:"highlights,omitempty"`
}

// WorkspaceMetricView is a metric shown on the Home Overview card.
type WorkspaceMetricView struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Hint  string `json:"hint,omitempty"`
	Icon  string `json:"icon,omitempty"`
	Href  string `json:"href,omitempty"`
	// Change (signed, in the reader's number format) and Trend ("up",
	// "down" or "flat") are set only when the source has a real comparison;
	// core derives both from it. Tone ("good" or "bad") is set only when the
	// source says which direction is better and the value moved; without it
	// the trend is neutral (direction only).
	Change string `json:"change,omitempty"`
	Trend  string `json:"trend,omitempty"`
	Tone   string `json:"tone,omitempty"`
}

// WorkspacePeriodView is one comparison period offered on the Overview card;
// Default marks the one selected when the reader has chosen none.
type WorkspacePeriodView struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Default bool   `json:"default,omitempty"`
}

// WorkspaceUpdateView is one row of the Home Updates card: an inbox item
// (Unread when not yet read) or an insight update (never Unread; Fresh when it
// happened in the last day).
type WorkspaceUpdateView struct {
	Title  string `json:"title"`
	Meta   string `json:"meta,omitempty"`
	Icon   string `json:"icon,omitempty"`
	Href   string `json:"href,omitempty"`
	At     string `json:"at"`
	Fresh  bool   `json:"fresh,omitempty"`
	Unread bool   `json:"unread,omitempty"`
}

// WorkspaceVisitView is a recent workspace visit on the Home Recent visits card.
type WorkspaceVisitView struct {
	App       WorkspaceTileView `json:"app"`
	VisitedAt string            `json:"visitedAt"`
}

// WorkspaceHomeProps contains data for the core/workspace/Home page.
type WorkspaceHomeProps struct {
	Arranging bool                  `json:"arranging"`
	Tiles     []WorkspaceTileView   `json:"tiles"`
	MoreApps  bool                  `json:"moreApps"`
	Metrics   []WorkspaceMetricView `json:"metrics"`
	// Periods are the comparison periods the product registers (absent on
	// the plain starter: no select) and Period the selected key.
	Periods []WorkspacePeriodView `json:"periods,omitempty"`
	Period  string                `json:"period,omitempty"`
	Updates []WorkspaceUpdateView `json:"updates"`
	Visits  []WorkspaceVisitView  `json:"visits"`
	// Inbox is where the Updates card's "View all" goes and how much is
	// unread there (the shell bell's figures).
	Inbox *ShellInbox `json:"inbox,omitempty"`
}

// WorkspaceAppGroupView represents a group of apps in the catalogue.
type WorkspaceAppGroupView struct {
	// Key is the declared navigation group (the Spaces flyout links to
	// /apps#group-<key>).
	Key  string              `json:"key"`
	Name string              `json:"name"`
	Apps []WorkspaceTileView `json:"apps"`
}

// WorkspaceAppsProps contains data for the core/workspace/Apps page.
type WorkspaceAppsProps struct {
	Groups []WorkspaceAppGroupView `json:"groups"`
}

// WorkspaceSearchProps contains data for the core/workspace/Search page.
type WorkspaceSearchProps struct {
	Query   string              `json:"query"`
	Results []WorkspaceTileView `json:"results"`
}

// WorkspaceAppPreviewProps contains data for the core/workspace/AppPreview page.
type WorkspaceAppPreviewProps struct {
	App     WorkspaceTileView   `json:"app"`
	Related []WorkspaceTileView `json:"related"`
}

// WorkspaceSelectOption represents a choice in select or segmented radio controls.
type WorkspaceSelectOption struct {
	Value    string `json:"value"`
	Label    string `json:"label"`
	Selected bool   `json:"selected"`
}

// WorkspaceThemeOption represents a theme card in appearance settings.
type WorkspaceThemeOption struct {
	Value    string `json:"value"`
	Label    string `json:"label"`
	Glyph    string `json:"glyph"`
	Selected bool   `json:"selected"`
}

// WorkspaceSettingsData is the full settings payload for the Settings page.
type WorkspaceSettingsData struct {
	TileSize       string   `json:"tile_size"`
	TileLabels     bool     `json:"tile_labels"`
	Columns        int      `json:"columns"`
	HomeApps       int      `json:"home_apps"`
	Arrange        bool     `json:"arrange"`
	Order          []string `json:"order,omitempty"`
	ShowOverview   bool     `json:"show_overview"`
	ShowUpdates    bool     `json:"show_updates"`
	ShowRecent     bool     `json:"show_recent"`
	ShowDock       bool     `json:"show_dock"`
	DockApps       int      `json:"dock_apps"`
	ShowPinned     bool     `json:"show_pinned"`
	Density        string   `json:"density"`
	ReduceMotion   bool     `json:"reduce_motion"`
	TextSize       int      `json:"text_size,omitempty"`
	HighContrast   bool     `json:"high_contrast,omitempty"`
	FocusOutline   bool     `json:"focus_outline,omitempty"`
	UnderlineLinks bool     `json:"underline_links,omitempty"`
	Theme          string   `json:"theme"`
	Language       string   `json:"language"`
	TimeZone       string   `json:"time_zone"`
	DateFormat     string   `json:"date_format"`
	NumberFormat   string   `json:"number_format"`
	WeekStart      int      `json:"week_start"`
}

// WorkspaceSettingsProps contains data for the core/workspace/Settings page.
type WorkspaceSettingsProps struct {
	Settings      WorkspaceSettingsData   `json:"settings"`
	TileSizes     []WorkspaceSelectOption `json:"tileSizes"`
	ColumnOptions []WorkspaceSelectOption `json:"columnOptions"`
	Themes        []WorkspaceThemeOption  `json:"themes"`
	Densities     []WorkspaceSelectOption `json:"densities"`
	Arranged      bool                    `json:"arranged"`
	MinHomeApps   int                     `json:"minHomeApps"`
	MaxHomeApps   int                     `json:"maxHomeApps"`
	MaxDockApps   int                     `json:"maxDockApps"`
}

// ToWorkspaceTileView converts a contracts.WorkspaceApp to WorkspaceTileView.
func ToWorkspaceTileView(app contracts.WorkspaceApp) WorkspaceTileView {
	return WorkspaceTileView{
		Key:         app.Key,
		Name:        app.Name,
		Description: app.Description,
		Icon:        app.Icon,
		URL:         app.URL(),
		Tone:        app.Tone,
		Group:       app.Group,
		Placeholder: app.Placeholder,
		Highlights:  app.Highlights,
	}
}

// ToWorkspaceTileViews converts a slice of contracts.WorkspaceApp to []WorkspaceTileView.
func ToWorkspaceTileViews(apps []contracts.WorkspaceApp) []WorkspaceTileView {
	result := make([]WorkspaceTileView, len(apps))
	for i, app := range apps {
		result[i] = ToWorkspaceTileView(app)
	}
	return result
}

// ToWorkspaceSettingsData converts domain.WorkspaceSettings to WorkspaceSettingsData.
func ToWorkspaceSettingsData(s domain.WorkspaceSettings) WorkspaceSettingsData {
	return WorkspaceSettingsData{
		TileSize:     s.TileSize,
		TileLabels:   s.TileLabels,
		Columns:      s.Columns,
		HomeApps:     s.HomeApps,
		Arrange:      s.Arrange,
		Order:        s.Order,
		ShowOverview: s.ShowOverview,
		ShowUpdates:  s.ShowUpdates,
		ShowRecent:   s.ShowRecent,
		ShowDock:     s.ShowDock,
		DockApps:     s.DockApps,
		ShowPinned:   s.ShowPinned,
		Density:      s.Density,
		ReduceMotion: s.ReduceMotion,
		TextSize:     s.TextSize, HighContrast: s.HighContrast, FocusOutline: s.FocusOutline, UnderlineLinks: s.UnderlineLinks,
		Theme:        s.Theme,
		Language:     s.Language,
		TimeZone:     s.TimeZone,
		DateFormat:   s.DateFormat,
		NumberFormat: s.NumberFormat,
		WeekStart:    s.WeekStart,
	}
}

// HomeUpdateLimit is how many rows the Home Updates card shows.
const HomeUpdateLimit = 5

// ToWorkspaceHomeProps builds the props for the core/workspace/Home Inertia
// page. Updates are merged separately with MergeUpdates.
func ToWorkspaceHomeProps(arranging bool, tiles []contracts.WorkspaceApp, moreApps bool, home usecases.Home) WorkspaceHomeProps {
	props := WorkspaceHomeProps{
		Arranging: arranging,
		Tiles:     ToWorkspaceTileViews(tiles),
		MoreApps:  moreApps,
		Metrics:   make([]WorkspaceMetricView, 0, len(home.Metrics)),
		Updates:   MergeUpdates(nil, home.Updates, HomeUpdateLimit),
		Visits:    make([]WorkspaceVisitView, 0, len(home.Visits)),
	}
	props.Metrics = ToWorkspaceMetricViews(home.Metrics)
	props.Periods, props.Period = ToWorkspacePeriodViews(home)
	for _, v := range home.Visits {
		props.Visits = append(props.Visits, WorkspaceVisitView{
			App:       ToWorkspaceTileView(v.App),
			VisitedAt: v.VisitedAt.Format(time.RFC3339),
		})
	}
	return props
}

// MergeUpdates combines inbox items with insight updates for the Home
// Updates card: newest first, at most limit rows. Inbox items are Unread
// until read; insight updates are never Unread and keep Fresh. Links that are
// not same-origin paths are dropped.
func MergeUpdates(items []contracts.InboxItem, insights []usecases.Update, limit int) []WorkspaceUpdateView {
	type row struct {
		at   time.Time
		view WorkspaceUpdateView
	}
	rows := make([]row, 0, len(items)+len(insights))
	for _, item := range items {
		rows = append(rows, row{at: item.At, view: WorkspaceUpdateView{Title: item.Title, Meta: item.Meta, Icon: "notification", Href: LocalPath(item.Href, ""), At: item.At.Format(time.RFC3339), Unread: !item.Read}})
	}
	for _, u := range insights {
		rows = append(rows, row{at: u.At, view: WorkspaceUpdateView{Title: u.Title, Meta: u.Meta, Icon: u.Icon, Href: LocalPath(u.Href, ""), At: u.At.Format(time.RFC3339), Fresh: u.Fresh}})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].at.After(rows[j].at) })
	if limit >= 0 && len(rows) > limit {
		rows = rows[:limit]
	}
	views := make([]WorkspaceUpdateView, 0, len(rows))
	for _, r := range rows {
		views = append(views, r.view)
	}
	return views
}

// ToWorkspaceMetricViews projects localised overview metrics for the page
// and for JSON clients alike.
func ToWorkspaceMetricViews(metrics []usecases.Metric) []WorkspaceMetricView {
	views := make([]WorkspaceMetricView, 0, len(metrics))
	for _, m := range metrics {
		view := WorkspaceMetricView{
			Label: m.Label,
			Value: m.Value,
			Hint:  m.Hint,
			Icon:  m.Icon,
			Href:  m.Href,
		}
		if m.Trend != "" && m.Comparison != nil {
			view.Change, view.Trend, view.Tone = m.Change, m.Trend, m.Tone
		}
		views = append(views, view)
	}
	return views
}

// ToWorkspacePeriodViews projects the registered comparison periods and the
// selected key; both are empty when the product registers none.
func ToWorkspacePeriodViews(home usecases.Home) ([]WorkspacePeriodView, string) {
	var views []WorkspacePeriodView
	for _, p := range home.Periods {
		views = append(views, WorkspacePeriodView{Key: p.Key, Label: p.Label, Default: p.Default})
	}
	if len(views) == 0 {
		return nil, ""
	}
	return views, home.Period.Key
}

// LocaliseHome renders insight labels, hints and update text that sources
// registered as catalogue keys; literal text is kept.
func LocaliseHome(ctx context.Context, home usecases.Home) usecases.Home {
	return localiseHome(home, func(label string) string { return Display(ctx, label) }, numberLocale(ctx))
}

// localiseHome translates with display and formats comparison values and
// changes in the locale's number format.
func localiseHome(home usecases.Home, display func(string) string, locale string) usecases.Home {
	metrics := make([]usecases.Metric, len(home.Metrics))
	for i, m := range home.Metrics {
		m.Label, m.Hint = display(m.Label), display(m.Hint)
		if m.Comparison != nil {
			if m.Value == "" {
				m.Value = workspace.FormatNumber(locale, m.Comparison.Current, m.Comparison.Decimals)
			}
			if m.Trend != "" {
				m.Change = workspace.FormatChange(locale, *m.Comparison)
			}
		}
		metrics[i] = m
	}
	updates := make([]usecases.Update, len(home.Updates))
	for i, u := range home.Updates {
		u.Title, u.Meta = display(u.Title), display(u.Meta)
		updates[i] = u
	}
	periods := make([]contracts.WorkspacePeriod, len(home.Periods))
	for i, p := range home.Periods {
		p.Label = display(p.Label)
		periods[i] = p
	}
	home.Period.Label = display(home.Period.Label)
	home.Metrics, home.Updates, home.Periods = metrics, updates, periods
	return home
}

const historyClearKey = "inertia_clear_history"
const historyAnonymousKey = "inertia_anonymous_history_session"

// ClearHistoryAfterRedirect also carries the instruction across a 303, which
// has no Inertia page body. Call after logout has rotated the session.
func ClearHistoryAfterRedirect(ctx contractshttp.Context) {
	facades.Inertia().ClearHistory(ctx)
	if session := requestSession(ctx); session != nil {
		session.Flash(historyClearKey, true)
	}
}

// actorID is the shared actor prop's id: "" for a shell actor without an
// account (a support session's operator label, ADR-23 R59.9).
func actorID(id uint) string {
	if id == 0 {
		return ""
	}
	return strconv.FormatUint(uint64(id), 10)
}
