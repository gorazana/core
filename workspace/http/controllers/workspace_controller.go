package controllers

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/workspace"
	"github.com/gorazana/core/workspace/domain"
	"github.com/gorazana/core/workspace/usecases"
)

// WorkspaceController renders the shared launcher shell pages.
type WorkspaceController struct {
	app       foundation.Application
	workspace *usecases.Workspace
}

func NewWorkspaceController(app foundation.Application, workspace *usecases.Workspace) *WorkspaceController {
	return &WorkspaceController{app: app, workspace: workspace}
}

func (c *WorkspaceController) Home(ctx contractshttp.Context) contractshttp.Response {
	frame, err := corehttp.WorkspacePage(ctx, corehttp.WorkspacePageOptions{Title: "core.home", Active: "home"})
	if err != nil {
		return corehttp.WorkspaceFailure(ctx, err)
	}
	shell := frame.Shell
	if !shell.CanViewHome {
		return denied(ctx, frame, "core.this_workspace_needs_permission", "core.home_denied_body")
	}
	settings := shell.Settings
	arranging := settings.Arrange && ctx.Request().Query("arrange") == "1"
	tiles, more := usecases.ArrangedTiles(shell.Apps, settings)
	if arranging {
		// Arranging shows every launcher app so any of them can be placed.
		tiles, more = usecases.Launcher(shell.Apps, settings.Order), false
	}
	if more && !arranging {
		count := len(usecases.HomeLauncher(shell.Apps, settings)) - len(tiles)
		word := "more"
		if resolver, err := facades.Resolve[contracts.LocaleResolver](contracts.LocaleResolverBinding); err == nil && strings.HasPrefix(resolver.Resolve(ctx).Locale, "fr") {
			word = "autres"
		}
		tiles = append(tiles, contracts.WorkspaceApp{Key: "home-more-apps", Name: fmt.Sprintf("%s (%d %s)", corehttp.Text(ctx, "core.all_apps", nil), count, word), Href: "/apps", Icon: "dashboard", Tone: "stone"})
	}
	// The Overview period (?period=, else the product's default) reaches
	// insight sources through the request context; none on the plain starter.
	if period, ok := c.workspace.SelectPeriod(ctx.Request().Query("period")); ok {
		ctx.WithValue(contracts.WorkspacePeriodKey{}, period)
	}
	// account is 0 without personal state: no recent visits (ADR-23 R59.9).
	account, personal := corehttp.PersonalAccount(ctx)
	home := c.workspace.Home(ctx, account, shell.Apps, corehttp.Authorize(ctx))
	for _, warning := range home.Warnings {
		corehttp.Log(ctx).Warningf("Workspace insight unavailable: %v", warning)
	}

	home = corehttp.LocaliseHome(ctx, home)
	homeProps := corehttp.ToWorkspaceHomeProps(arranging, tiles, more, home)
	if settings.ShowUpdates {
		var inbox []contracts.InboxItem
		if personal {
			inbox = c.inboxItems(ctx, account)
		}
		homeProps.Updates = corehttp.MergeUpdates(inbox, home.Updates, corehttp.HomeUpdateLimit)
	}
	if shell.Inbox != nil {
		inbox := *shell.Inbox
		homeProps.Inbox = &inbox
	}

	// JSON clients get the page's metric shape (value, change, trend, tone)
	// and, when the product registers periods, which period they cover.
	data := map[string]any{
		"apps":    appKeys(tiles),
		"metrics": homeProps.Metrics,
		"updates": home.Updates,
	}
	if len(homeProps.Periods) > 0 {
		data["periods"], data["period"] = homeProps.Periods, homeProps.Period
	}
	return corehttp.SuccessResponse(ctx, map[string]any{"data": data}, corehttp.ResponseOptions{
		Component: "core/workspace/Home",
		Props: struct {
			corehttp.WorkspaceHomeProps
			HiddenApps []string `json:"hiddenApps"`
		}{homeProps, settings.HiddenApps},
		Frame: frame,
	})
}

// inboxItems reads the newest inbox rows when the installed Inbox also
// offers the optional InboxPreview capability. A failure is logged and the
// card falls back to insight updates.
func (c *WorkspaceController) inboxItems(ctx contractshttp.Context, actor uint) []contracts.InboxItem {
	inbox, err := facades.Resolve[contracts.Inbox](contracts.InboxBinding)
	if err != nil {
		return nil
	}
	preview, ok := inbox.(contracts.InboxPreview)
	if !ok {
		return nil
	}
	items, err := preview.Latest(ctx, actor, corehttp.HomeUpdateLimit)
	if err != nil {
		corehttp.Log(ctx).Warningf("Inbox preview unavailable: %v", err)
		return nil
	}
	return items
}

func (c *WorkspaceController) Apps(ctx contractshttp.Context) contractshttp.Response {
	frame, err := corehttp.WorkspacePage(ctx, corehttp.WorkspacePageOptions{Title: "core.all_apps", Active: "apps"})
	if err != nil {
		return corehttp.WorkspaceFailure(ctx, err)
	}
	shell := frame.Shell
	// Sections follow the navigation groups (UX-W1-04) and their keys
	// (workspace.GroupOf, the key the Spaces flyout and dock use), in their
	// declared order, so every key and #group-<key> anchor is unique.
	byKey := map[string][]contracts.WorkspaceApp{}
	for _, app := range shell.Apps {
		key := shell.GroupKeys[app.Key]
		byKey[key] = append(byKey[key], app)
	}
	labels := map[string]string{}
	for _, group := range shell.Groups {
		labels[group.Key] = group.Label
	}
	groups := []corehttp.WorkspaceAppGroupView{}
	for _, key := range workspace.Groups {
		apps := byKey[key]
		if len(apps) == 0 {
			continue
		}
		name, ok := labels[key]
		if !ok {
			name = corehttp.Display(ctx, workspace.GroupLabel(key))
		}
		groups = append(groups, corehttp.WorkspaceAppGroupView{Key: key, Name: name, Apps: corehttp.ToWorkspaceTileViews(apps)})
	}
	visibleHome := usecases.HomeLauncher(shell.Apps, shell.Settings)
	homeKeys := make([]string, 0, len(visibleHome))
	for _, app := range visibleHome {
		homeKeys = append(homeKeys, app.Key)
	}
	appsProps := map[string]any{"groups": groups, "homeVisible": homeKeys}

	return corehttp.SuccessResponse(ctx, map[string]any{"data": appKeys(shell.Apps)}, corehttp.ResponseOptions{
		Component: "core/workspace/Apps",
		Props:     appsProps,
		Frame:     frame,
	})
}

func (c *WorkspaceController) Search(ctx contractshttp.Context) contractshttp.Response {
	query := strings.TrimSpace(ctx.Request().Query("q"))
	if len(query) > 100 {
		query = query[:100]
	}
	frame, err := corehttp.WorkspacePage(ctx, corehttp.WorkspacePageOptions{Title: "core.search", Active: "search"})
	if err != nil {
		return corehttp.WorkspaceFailure(ctx, err)
	}
	shell := frame.Shell
	results := usecases.Search(shell.Apps, query)

	searchProps := corehttp.WorkspaceSearchProps{
		Query:   query,
		Results: corehttp.ToWorkspaceTileViews(results),
	}

	return corehttp.SuccessResponse(ctx, map[string]any{"data": appKeys(results)}, corehttp.ResponseOptions{
		Component: "core/workspace/Search",
		Props:     searchProps,
		Frame:     frame,
	})
}

func (c *WorkspaceController) Help(ctx contractshttp.Context) contractshttp.Response {
	frame, err := corehttp.WorkspacePage(ctx, corehttp.WorkspacePageOptions{Title: "core.help_and_support", Active: "help"})
	if err != nil {
		return corehttp.WorkspaceFailure(ctx, err)
	}
	items, err := readHelp(c.app, ctx)
	if err != nil {
		return corehttp.WorkspaceFailure(ctx, err)
	}
	props := corehttp.WorkspaceHelpProps{Items: make([]corehttp.HelpItemView, 0, len(items))}
	for _, item := range items {
		props.Items = append(props.Items, corehttp.HelpItemView{Key: item.Key, Title: item.Title, Route: item.Route})
	}
	return corehttp.SuccessResponse(ctx, props, corehttp.ResponseOptions{
		Component: "core/workspace/Help",
		Props:     props,
		Frame:     frame,
	})
}

// App opens a registered workspace. Module apps redirect to their own routes;
// reserved workspaces render their placeholder page.
func (c *WorkspaceController) App(ctx contractshttp.Context) contractshttp.Response {
	key := ctx.Request().Route("key")
	frame, err := corehttp.WorkspacePage(ctx, corehttp.WorkspacePageOptions{Title: "core.workspace", Active: key, RecordVisit: true})
	if err != nil {
		return corehttp.WorkspaceFailure(ctx, err)
	}
	shell := frame.Shell
	app, err := c.workspace.App(key, corehttp.Authorize(ctx))
	if err != nil {
		if _, exists := c.workspace.Registry().App(key); exists {
			return denied(ctx, frame, "core.this_workspace_needs_permission", "core.your_account_hasnt_been_granted_access")
		}
		frame.Title = corehttp.Text(ctx, "core.workspace_not_found", nil)
		statusData := map[string]any{"kicker": corehttp.Text(ctx, "core.not_found", nil), "heading": corehttp.Text(ctx, "core.workspace_missing_heading", nil), "body": corehttp.Text(ctx, "core.it_may_have_been_renamed_or", nil)}
		return corehttp.NotFoundResponse(ctx, corehttp.ResponseOptions{
			Component: "core/workspace/Status",
			Props:     map[string]any{"status": statusData},
			Frame:     frame,
		})
	}
	if !app.Placeholder {
		return ctx.Response().Redirect(contractshttp.StatusSeeOther, app.URL())
	}
	app = corehttp.LocaliseApp(ctx, app)
	var related []contracts.WorkspaceApp
	for _, candidate := range shell.Apps {
		if candidate.Group == app.Group && candidate.Key != app.Key && len(related) < 4 {
			related = append(related, candidate)
		}
	}
	frame.Title = app.Name

	previewProps := corehttp.WorkspaceAppPreviewProps{
		App:     corehttp.ToWorkspaceTileView(app),
		Related: corehttp.ToWorkspaceTileViews(related),
	}

	return corehttp.SuccessResponse(ctx, map[string]any{"data": map[string]any{"key": app.Key, "name": app.Name, "placeholder": true, "highlights": app.Highlights}}, corehttp.ResponseOptions{
		Component: "core/workspace/AppPreview",
		Props:     previewProps,
		Frame:     frame,
	})
}

// Pin adds or removes a sidebar/dock pin, then returns to the caller's page.
func (c *WorkspaceController) Pin(ctx contractshttp.Context) contractshttp.Response {
	if err := signedIn(ctx); err != nil {
		return signInResponse(ctx)
	}
	key := ctx.Request().Input("app")
	back := corehttp.LocalPath(ctx.Request().Input("return"), "/apps")
	userID, personal := corehttp.PersonalAccount(ctx)
	if !personal {
		return personalStateUnavailable(ctx, back)
	}
	var err error
	pin := ctx.Request().Input("action") != "unpin"
	if pin {
		err = c.workspace.Pin(ctx, userID, key, corehttp.Authorize(ctx))
	} else {
		err = c.workspace.Unpin(ctx, userID, key, corehttp.Authorize(ctx))
	}
	switch {
	case errors.Is(err, usecases.ErrWorkspaceAppUnavailable):
		return corehttp.FailedResponse(ctx, contractshttp.StatusNotFound, corehttp.Text(ctx, "core.workspace_unavailable", nil), corehttp.ResponseOptions{Redirect: back})
	case errors.Is(err, usecases.ErrPinLimit):
		corehttp.FlashStatus(ctx, corehttp.Text(ctx, "core.pin_limit_full", map[string]any{"count": usecases.PinLimit}))
		return corehttp.FailedResponse(ctx, contractshttp.StatusUnprocessableEntity, corehttp.Text(ctx, "core.pin_limit", map[string]any{"count": usecases.PinLimit}), corehttp.ResponseOptions{Redirect: back})
	case err != nil:
		return corehttp.ErrorResponse(ctx, err, corehttp.ResponseOptions{Redirect: back})
	}
	message := corehttp.Text(ctx, "core.unpinned", nil)
	if pin {
		message = corehttp.Text(ctx, "core.pinned", nil)
	}
	corehttp.FlashStatus(ctx, message)
	return corehttp.SuccessResponse(ctx, map[string]any{"message": message, "pinned": pin}, corehttp.ResponseOptions{Redirect: back})
}

// Tenant switches the session's current tenant through the bound directory.
func (c *WorkspaceController) Tenant(ctx contractshttp.Context) contractshttp.Response {
	if err := signedIn(ctx); err != nil {
		return signInResponse(ctx)
	}
	back := corehttp.LocalPath(ctx.Request().Input("return"), "/dashboard")
	userID, personal := corehttp.PersonalAccount(ctx)
	if !personal {
		return personalStateUnavailable(ctx, back)
	}
	id, err := strconv.ParseUint(ctx.Request().Input("tenant"), 10, strconv.IntSize)
	if err != nil || id == 0 {
		return corehttp.ValidationResponse(ctx, corehttp.ResponseOptions{Redirect: back})
	}
	directory, err := facades.Resolve[contracts.WorkspaceTenants](contracts.WorkspaceTenantsBinding)
	if err != nil {
		return corehttp.NotFoundResponse(ctx, corehttp.ResponseOptions{Redirect: back})
	}
	if err := directory.Select(ctx, userID, uint(id)); err != nil {
		corehttp.FlashStatus(ctx, corehttp.Text(ctx, "core.tenant_unavailable", nil))
		return corehttp.ForbiddenResponse(ctx, corehttp.ResponseOptions{Redirect: back})
	}
	switched := corehttp.Text(ctx, "core.tenant_switched", nil)
	corehttp.FlashStatus(ctx, switched)
	return corehttp.SuccessResponse(ctx, map[string]any{"message": switched}, corehttp.ResponseOptions{Redirect: back})
}

// Sidebar stores the compact-sidebar preference for browsers without
// JavaScript; workspace.js writes the same cookie directly. It is a display
// preference only, so it needs no identity.
func (c *WorkspaceController) Sidebar(ctx contractshttp.Context) contractshttp.Response {
	value := "expanded"
	if ctx.Request().Input("collapsed") == "1" {
		value = "collapsed"
	}
	ctx.Response().Cookie(contractshttp.Cookie{Name: corehttp.SidebarCookie, Value: value, Path: "/", MaxAge: 365 * 24 * 60 * 60, SameSite: "lax", Secure: ctx.Request().Origin().TLS != nil})
	return ctx.Response().Redirect(contractshttp.StatusSeeOther, corehttp.LocalPath(ctx.Request().Input("return"), "/dashboard"))
}

// Settings renders the workspace preferences page opened from the dock.
func (c *WorkspaceController) Settings(ctx contractshttp.Context) contractshttp.Response {
	frame, err := corehttp.WorkspacePage(ctx, corehttp.WorkspacePageOptions{Title: "core.workspace_settings", Active: "preferences"})
	if err != nil {
		return corehttp.WorkspaceFailure(ctx, err)
	}
	shell := frame.Shell
	toSelectOptions := func(values []string, labels []string, current string) []corehttp.WorkspaceSelectOption {
		result := make([]corehttp.WorkspaceSelectOption, len(values))
		for i := range values {
			result[i] = corehttp.WorkspaceSelectOption{Value: values[i], Label: labels[i], Selected: values[i] == current}
		}
		return result
	}
	s := shell.Settings

	settingsProps := corehttp.WorkspaceSettingsProps{
		Settings:      corehttp.ToWorkspaceSettingsData(s),
		TileSizes:     toSelectOptions([]string{domain.TileCompact, domain.TileComfortable, domain.TileLarge}, []string{corehttp.Text(ctx, "core.compact", nil), corehttp.Text(ctx, "core.comfortable", nil), corehttp.Text(ctx, "core.large", nil)}, s.TileSize),
		ColumnOptions: toSelectOptions([]string{"0", "3", "4", "5", "6", "7", "8"}, columnLabels(ctx), strconv.Itoa(s.Columns)),
		Themes: []corehttp.WorkspaceThemeOption{
			{Value: domain.ThemeLight, Label: corehttp.Text(ctx, "core.light", nil), Glyph: "light-mode", Selected: s.Theme == domain.ThemeLight},
			{Value: domain.ThemeSystem, Label: corehttp.Text(ctx, "core.system", nil), Glyph: "desktop", Selected: s.Theme == domain.ThemeSystem},
			{Value: domain.ThemeDark, Label: corehttp.Text(ctx, "core.dark", nil), Glyph: "dark-mode", Selected: s.Theme == domain.ThemeDark},
		},
		Densities:   toSelectOptions([]string{domain.DensityCompact, domain.DensityStandard, domain.DensityRelaxed}, []string{corehttp.Text(ctx, "core.compact", nil), corehttp.Text(ctx, "core.display_standard", nil), corehttp.Text(ctx, "core.comfortable", nil)}, s.Density),
		Arranged:    len(s.Order) > 0,
		MinHomeApps: domain.MinHomeApps,
		MaxHomeApps: domain.MaxHomeApps,
		MaxDockApps: domain.MaxDockApps,
	}

	return corehttp.SuccessResponse(ctx, map[string]any{"data": s}, corehttp.ResponseOptions{
		Component: "core/workspace/Settings",
		Props:     settingsProps,
		Frame:     frame,
	})
}

// SaveSettings stores the preferences form. Unchecked boxes mean "off".
func (c *WorkspaceController) SaveSettings(ctx contractshttp.Context) contractshttp.Response {
	if err := signedIn(ctx); err != nil {
		return signInResponse(ctx)
	}
	userID, personal := corehttp.PersonalAccount(ctx)
	if !personal {
		return personalStateUnavailable(ctx, "/workspace/settings")
	}
	request := ctx.Request()
	if request.Input("reset") == "all" {
		if err := c.workspace.SaveSettings(ctx, userID, domain.DefaultWorkspaceSettings(), true); err != nil {
			return corehttp.ErrorResponse(ctx, err, corehttp.ResponseOptions{Redirect: "/workspace/settings"})
		}
		corehttp.FlashStatus(ctx, corehttp.Text(ctx, "core.settings_reset", nil))
		return corehttp.SuccessResponse(ctx, map[string]any{"message": "reset"}, corehttp.ResponseOptions{Redirect: "/workspace/settings"})
	}
	number := func(key string) int { n, _ := strconv.Atoi(request.Input(key)); return n }
	on := func(key string) bool { return request.Input(key) == "1" }
	settings := domain.WorkspaceSettings{
		TileSize: request.Input("tile_size"), TileLabels: on("tile_labels"), Columns: number("columns"), HomeApps: number("home_apps"), Arrange: on("arrange"),
		ShowOverview: on("show_overview"), ShowUpdates: on("show_updates"), ShowRecent: on("show_recent"),
		ShowDock: on("show_dock"), DockApps: number("dock_apps"), ShowPinned: on("show_pinned"), Density: request.Input("density"), ReduceMotion: on("reduce_motion"), TextSize: number("text_size"), HighContrast: on("high_contrast"), FocusOutline: on("focus_outline"), UnderlineLinks: on("underline_links"),
		Theme: request.Input("theme"), Language: request.Input("language"), TimeZone: request.Input("time_zone"),
		DateFormat: request.Input("date_format"), NumberFormat: request.Input("number_format"), WeekStart: number("week_start"),
	}
	before, _ := c.workspace.Settings(ctx, userID)
	if err := c.workspace.SaveSettings(ctx, userID, settings, request.Input("reset") == "order"); err != nil {
		return corehttp.ErrorResponse(ctx, err, corehttp.ResponseOptions{Redirect: "/workspace/settings"})
	}
	saved, _ := c.workspace.Settings(ctx, userID)
	corehttp.Audit(ctx, contracts.AuditEvent{Type: "core.workspace.settings_saved", Module: "core", Action: "workspace.settings_saved", Outcome: contracts.AuditSuccess,
		SubjectKind: "workspace_settings", SubjectID: strconv.FormatUint(uint64(userID), 10), Changes: settingsChanges(before, saved)})
	corehttp.FlashStatus(ctx, corehttp.Text(ctx, "core.settings_saved", nil))
	return corehttp.SuccessResponse(ctx, map[string]any{"message": "saved"}, corehttp.ResponseOptions{Redirect: "/workspace/settings"})
}

// Theme saves only the colour theme, from the account menu's quick switch.
func (c *WorkspaceController) Theme(ctx contractshttp.Context) contractshttp.Response {
	if err := signedIn(ctx); err != nil {
		return signInResponse(ctx)
	}
	back := corehttp.LocalPath(ctx.Request().Input("return"), "/dashboard")
	userID, personal := corehttp.PersonalAccount(ctx)
	if !personal {
		return personalStateUnavailable(ctx, back)
	}
	theme := ctx.Request().Input("theme")
	if !domain.ValidTheme(theme) {
		return corehttp.ValidationResponse(ctx, corehttp.ResponseOptions{Redirect: back})
	}
	settings, err := c.workspace.Settings(ctx, userID)
	if err != nil {
		return corehttp.ErrorResponse(ctx, err, corehttp.ResponseOptions{Redirect: back})
	}
	settings.Theme = theme
	if err := c.workspace.SaveSettings(ctx, userID, settings, false); err != nil {
		return corehttp.ErrorResponse(ctx, err, corehttp.ResponseOptions{Redirect: back})
	}
	return corehttp.SuccessResponse(ctx, map[string]any{"theme": theme}, corehttp.ResponseOptions{Redirect: back})
}

// Arrange saves the launcher order: order[] from drag and drop, or one app
// moved earlier/later by the no-script buttons.
func (c *WorkspaceController) Arrange(ctx contractshttp.Context) contractshttp.Response {
	if err := signedIn(ctx); err != nil {
		return signInResponse(ctx)
	}
	userID, personal := corehttp.PersonalAccount(ctx)
	if !personal {
		return personalStateUnavailable(ctx, "/dashboard?arrange=1")
	}
	var err error
	request := ctx.Request()
	if action := request.Input("action"); action == "home-show" || action == "home-hide" {
		return c.HomeApp(ctx)
	}
	if key := request.Input("move"); key != "" {
		err = c.workspace.Move(ctx, userID, key, request.Input("direction") == "earlier", corehttp.Authorize(ctx))
	} else {
		order := request.InputArray("order")
		if len(order) == 0 {
			order = request.InputArray("order[]")
		}
		err = c.workspace.Arrange(ctx, userID, order, corehttp.Authorize(ctx))
	}
	back := "/dashboard?arrange=1"
	switch {
	case errors.Is(err, usecases.ErrArrangeDisabled):
		return corehttp.FailedResponse(ctx, contractshttp.StatusConflict, corehttp.Text(ctx, "core.arranging_off", nil), corehttp.ResponseOptions{Redirect: "/workspace/settings"})
	case errors.Is(err, usecases.ErrWorkspaceAppUnavailable):
		return corehttp.FailedResponse(ctx, contractshttp.StatusUnprocessableEntity, corehttp.Text(ctx, "core.choose_launcher_apps", nil), corehttp.ResponseOptions{Redirect: back})
	case err != nil:
		return corehttp.ErrorResponse(ctx, err, corehttp.ResponseOptions{Redirect: back})
	}
	return corehttp.SuccessResponse(ctx, map[string]any{"message": "arranged"}, corehttp.ResponseOptions{Redirect: back})
}

// HomeApp changes the visible Home apps for only the signed-in account.
func (c *WorkspaceController) HomeApp(ctx contractshttp.Context) contractshttp.Response {
	if err := signedIn(ctx); err != nil {
		return signInResponse(ctx)
	}
	key := strings.TrimSpace(ctx.Request().Input("app"))
	back := corehttp.LocalPath(ctx.Request().Input("return"), "/apps")
	actor, personal := corehttp.PersonalAccount(ctx)
	if !personal {
		return personalStateUnavailable(ctx, back)
	}
	action := ctx.Request().Input("action")
	if action != "home-show" && action != "home-hide" {
		return corehttp.ValidationResponse(ctx, corehttp.ResponseOptions{Redirect: back})
	}
	show := action == "home-show"
	if err := c.workspace.SetHomeVisible(ctx, actor, key, show, corehttp.Authorize(ctx)); err != nil {
		if errors.Is(err, usecases.ErrWorkspaceAppUnavailable) {
			return corehttp.FailedResponse(ctx, contractshttp.StatusUnprocessableEntity, corehttp.Text(ctx, "core.choose_launcher_apps", nil), corehttp.ResponseOptions{Redirect: back})
		}
		return corehttp.ErrorResponse(ctx, err, corehttp.ResponseOptions{Redirect: back})
	}
	return corehttp.SuccessResponse(ctx, map[string]any{"app": key, "shown": show}, corehttp.ResponseOptions{Redirect: back})
}

func denied(ctx contractshttp.Context, frame *corehttp.Frame, heading, body string) contractshttp.Response {
	frame.Title = corehttp.Text(ctx, "core.access_unavailable", nil)
	statusData := map[string]any{"kicker": corehttp.Text(ctx, "core.access_unavailable", nil), "heading": corehttp.Text(ctx, heading, nil), "body": corehttp.Text(ctx, body, nil)}
	return corehttp.ForbiddenResponse(ctx, corehttp.ResponseOptions{
		Component: "core/workspace/Status",
		Props:     map[string]any{"status": statusData},
		Frame:     frame,
	})
}

func appKeys(apps []contracts.WorkspaceApp) []map[string]any {
	result := make([]map[string]any, 0, len(apps))
	for _, app := range apps {
		result = append(result, map[string]any{"key": app.Key, "name": app.Name, "url": app.URL(), "placeholder": app.Placeholder})
	}
	return result
}

// columnLabels names the launcher column choices in the reader's language.
func columnLabels(ctx contractshttp.Context) []string {
	labels := []string{corehttp.Text(ctx, "core.fit_to_screen", nil)}
	for n := 3; n <= 8; n++ {
		labels = append(labels, corehttp.Text(ctx, "core.columns_count", map[string]any{"count": n}))
	}
	return labels
}

// settingsChanges lists the preferences a save changed.
func settingsChanges(before, after domain.WorkspaceSettings) []contracts.AuditChange {
	var a, b map[string]any
	rawBefore, _ := json.Marshal(before)
	rawAfter, _ := json.Marshal(after)
	_ = json.Unmarshal(rawBefore, &b)
	_ = json.Unmarshal(rawAfter, &a)
	keys := make([]string, 0, len(a))
	for key := range a {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var changes []contracts.AuditChange
	for _, key := range keys {
		if fmt.Sprint(a[key]) != fmt.Sprint(b[key]) {
			changes = append(changes, contracts.AuditChange{Field: key, Before: fmt.Sprint(b[key]), After: fmt.Sprint(a[key])})
		}
	}
	return changes
}

// TablePageSize stores a bounded preference for the authenticated account only.
func (c *WorkspaceController) TablePageSize(ctx contractshttp.Context) contractshttp.Response {
	if err := signedIn(ctx); err != nil {
		return corehttp.UnauthorizedResponse(ctx)
	}
	id, personal := corehttp.PersonalAccount(ctx)
	if !personal {
		return personalStateUnavailable(ctx, "")
	}
	key := ctx.Request().Input("table")
	size, _ := strconv.Atoi(ctx.Request().Input("size"))
	if !domain.ValidTablePageSize(key, size) {
		return corehttp.ValidationResponse(ctx)
	}
	prefs, err := facades.Resolve[contracts.WorkspacePreferences](contracts.WorkspacePreferencesBinding)
	if err != nil {
		return corehttp.ErrorResponse(ctx, err)
	}
	updater, ok := prefs.(contracts.WorkspaceTablePreferences)
	if !ok {
		return corehttp.FailedResponse(ctx, 503, corehttp.Text(ctx, "core.error_body_503", nil))
	}
	if err = updater.SetTablePageSize(ctx, id, key, size); err != nil {
		return corehttp.ErrorResponse(ctx, err)
	}
	return corehttp.SuccessResponse(ctx, map[string]any{"size": size})
}

// TableColumns updates only the current account's saved column visibility.
func (c *WorkspaceController) TableColumns(ctx contractshttp.Context) contractshttp.Response {
	if err := signedIn(ctx); err != nil {
		return corehttp.UnauthorizedResponse(ctx)
	}
	id, personal := corehttp.PersonalAccount(ctx)
	if !personal {
		return personalStateUnavailable(ctx, "")
	}
	key := ctx.Request().Input("table")
	var hidden []string
	raw := ctx.Request().Input("hidden")
	if len(raw) > 12000 || json.Unmarshal([]byte(raw), &hidden) != nil || hidden == nil || !domain.ValidTableColumns(key, hidden) {
		return corehttp.ValidationResponse(ctx)
	}
	prefs, err := facades.Resolve[contracts.WorkspacePreferences](contracts.WorkspacePreferencesBinding)
	if err != nil {
		return corehttp.ErrorResponse(ctx, err)
	}
	updater, ok := prefs.(contracts.WorkspaceTablePreferences)
	if !ok {
		return corehttp.FailedResponse(ctx, 503, corehttp.Text(ctx, "core.error_body_503", nil))
	}
	if err = updater.SetTableColumns(ctx, id, key, hidden); err != nil {
		return corehttp.ErrorResponse(ctx, err)
	}
	return corehttp.SuccessResponse(ctx, map[string]any{"hidden": hidden})
}
