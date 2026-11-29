package http

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/workspace"
	"github.com/gorazana/core/workspace/domain"
	"github.com/gorazana/core/workspace/usecases"
)

func TestShellViewMarshalOnlyAllowedFields(t *testing.T) {
	ws := &WorkspaceShell{
		Shell: usecases.Shell{
			Apps: []contracts.WorkspaceApp{
				{
					Key:         "users",
					Name:        "Users",
					Description: "User management",
					Icon:        "users",
					Group:       "admin",
					Tone:        "brand",
					Placeholder: false,
					Href:        "/admin/users",
				},
			},
			Pinned: []contracts.WorkspaceApp{
				{
					Key:  "users",
					Name: "Users",
					Href: "/admin/users",
				},
			},
		},
		Actor: &contracts.WorkspaceActor{
			ID:        42,
			Name:      "Ada Lovelace",
			Email:     "ada@example.com",
			Roles:     []string{"administrator"},
			AvatarURL: "/account/avatar/synthetic-version",
		},
		Tenants: []contracts.WorkspaceTenant{
			{
				ID:      1,
				Name:    "Tenant One",
				Current: true,
				Href:    "https://one.example.test/dashboard",
			},
			{
				ID:      2,
				Name:    "Tenant Two",
				Current: false,
			},
		},
		Tenant: &contracts.WorkspaceTenant{
			ID:      1,
			Name:    "Tenant One",
			Current: true,
			Href:    "https://one.example.test/dashboard",
		},
		CanSwitch:   true,
		CanViewHome: true,
		Active:      "users",
		Current: &usecases.Current{
			App: contracts.WorkspaceApp{
				Key:  "users",
				Name: "Users",
				Href: "/admin/users",
			},
			Sections: []usecases.Section{
				{
					WorkspaceSection: contracts.WorkspaceSection{
						Key:   "all",
						Label: "All Users",
						Glyph: "users",
						Href:  "/admin/users",
					},
					Current: true,
				},
			},
		},
		Realm:            RealmTenant,
		SidebarCollapsed: true,
		Settings: domain.WorkspaceSettings{
			Theme:        "dark",
			Density:      "compact",
			ShowDock:     true,
			ReduceMotion: false,
			DockApps:     4,
			Columns:      3,
		},
		Status:     "User created",
		StatusTone: ToneSuccess,
		ReturnPath: "/admin/users",
	}

	view := BuildShellView(ws)
	if view == nil {
		t.Fatal("expected non-nil ShellView")
	}
	if view.Tenants[0].Href != "https://one.example.test/dashboard" || view.Tenant.Href != "https://one.example.test/dashboard" {
		t.Fatal("authorized tenant destinations were not projected")
	}

	data, err := json.Marshal(view)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}

	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("json.Unmarshal failed: %v", err)
	}

	allowedTopLevel := map[string]bool{
		"actor":            true,
		"realm":            true,
		"tenants":          true,
		"tenant":           true,
		"canSwitch":        true,
		"canViewHome":      true,
		"active":           true,
		"current":          true,
		"apps":             true,
		"primary":          true,
		"pinned":           true,
		"dock":             true,
		"settings":         true,
		"sidebarCollapsed": true,
		"returnPath":       true,
		"status":           true,
		"statusTone":       true,
	}

	for k := range raw {
		if !allowedTopLevel[k] {
			t.Errorf("unexpected top-level key in ShellView JSON: %q", k)
		}
	}

	// Verify actor keys
	if actorMap, ok := raw["actor"].(map[string]any); ok {
		allowedActorKeys := map[string]bool{"id": true, "name": true, "email": true, "initials": true, "roles": true, "avatarUrl": true}
		for k := range actorMap {
			if !allowedActorKeys[k] {
				t.Errorf("unexpected actor key in ShellView JSON: %q", k)
			}
		}
		if actorMap["id"] != "42" {
			t.Errorf("expected actor.id to be string '42', got %v", actorMap["id"])
		}
		if actorMap["initials"] != "AL" {
			t.Errorf("expected actor.initials to be 'AL', got %v", actorMap["initials"])
		}
		if actorMap["avatarUrl"] != "/account/avatar/synthetic-version" {
			t.Errorf("avatar URL was not projected: %v", actorMap["avatarUrl"])
		}
	} else {
		t.Error("expected actor to be map[string]any")
	}

	// Verify settings keys
	if settingsMap, ok := raw["settings"].(map[string]any); ok {
		allowedSettingsKeys := map[string]bool{
			"theme":        true,
			"density":      true,
			"showDock":     true,
			"showPinned":   true,
			"reduceMotion": true,
			"dockApps":     true,
			"columns":      true,
			"tileSize":     true,
			"tileLabels":   true,
			"homeApps":     true,
			"arrange":      true,
			"showOverview": true,
			"showUpdates":  true,
			"showRecent":   true,
		}
		for k := range settingsMap {
			if !allowedSettingsKeys[k] {
				t.Errorf("unexpected settings key in ShellView JSON: %q", k)
			}
		}
		if settingsMap["columns"] != float64(3) {
			t.Errorf("expected settings.columns to be 3, got %v", settingsMap["columns"])
		}
	} else {
		t.Error("expected settings to be map[string]any")
	}

	// Ensure no internal usecases.Shell fields leaked
	unwantedFields := []string{"Shell", "User", "authorizer", "registry", "Items", "badges", "Badges", "warnings", "Warnings"}
	for _, field := range unwantedFields {
		if _, exists := raw[field]; exists {
			t.Errorf("leaked internal field %q into ShellView JSON", field)
		}
	}
}

func TestShellViewProjectsPrimaryAndBadges(t *testing.T) {
	messages := contracts.WorkspaceApp{Key: "messages", Name: "Messages", Icon: "messages", Href: "/messages", Within: "inbox", Tone: "rose", Primary: true}
	calendar := contracts.WorkspaceApp{Key: "calendar", Name: "Calendar", Icon: "calendar", Href: "/calendar", Primary: true}
	files := contracts.WorkspaceApp{Key: "files", Name: "Files", Icon: "files", Href: "/files"}
	view := BuildShellView(&WorkspaceShell{
		Shell: usecases.Shell{
			Apps:    []contracts.WorkspaceApp{messages, calendar, files},
			Primary: []contracts.WorkspaceApp{messages, calendar},
			Pinned:  []contracts.WorkspaceApp{files, messages},
			Badges:  map[string]int{"messages": 3, "files": 0},
		},
		GroupKeys: map[string]string{"messages": "work", "calendar": "work", "files": "content"},
		Settings:  domain.WorkspaceSettings{DockApps: 4},
	})
	if len(view.Primary) != 2 || view.Primary[0].Key != "messages" || view.Primary[0].Badge != 3 || view.Primary[0].GroupKey != "work" || view.Primary[0].Within != "inbox" || view.Primary[0].Href != "/messages" {
		t.Fatalf("primary = %#v", view.Primary)
	}
	if view.Pinned[1].Badge != 3 || view.Dock[1].Badge != 3 || view.Pinned[0].Badge != 0 {
		t.Fatalf("pinned badges = %#v", view.Pinned)
	}
	for _, app := range view.Apps {
		if app.Badge != 0 {
			t.Fatalf("launcher app %q carries a badge", app.Key)
		}
	}
	data, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Primary []map[string]any `json:"primary"`
		Pinned  []map[string]any `json:"pinned"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if raw.Primary[0]["badge"] != float64(3) {
		t.Fatalf("primary JSON = %v", raw.Primary[0])
	}
	if _, ok := raw.Primary[1]["badge"]; ok {
		t.Fatal("a zero badge was serialised for calendar")
	}
	if _, ok := raw.Pinned[0]["badge"]; ok {
		t.Fatal("a zero badge was serialised for files")
	}
	if empty, _ := json.Marshal(BuildShellView(&WorkspaceShell{})); strings.Contains(string(empty), `"primary"`) {
		t.Fatalf("empty primary serialised: %s", empty)
	}
}

func TestBuildShellViewNil(t *testing.T) {
	if got := BuildShellView(nil); got != nil {
		t.Errorf("BuildShellView(nil) = %v; want nil", got)
	}
}

func TestShellViewReflectTagVerification(t *testing.T) {
	// Verify every field of ShellView has a json tag
	tp := reflect.TypeOf(ShellView{})
	for i := 0; i < tp.NumField(); i++ {
		field := tp.Field(i)
		tag := field.Tag.Get("json")
		if tag == "" {
			t.Errorf("field %s of ShellView is missing json tag", field.Name)
		}
	}
}

func TestMergeUpdatesOrdersAndFlagsUnread(t *testing.T) {
	at := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	items := []contracts.InboxItem{
		{Title: "Report ready", Meta: "Notification", Href: "/files/1", At: at.Add(3 * time.Minute)},
		{Title: "Project notes", Meta: "Avery Example", Href: "https://elsewhere.example/x", At: at.Add(time.Minute), Read: true},
	}
	insights := []usecases.Update{
		{WorkspaceUpdate: contracts.WorkspaceUpdate{Title: "New account", Icon: "onboarding", Href: "/admin/users/2", At: at.Add(2 * time.Minute)}, Fresh: true},
		{WorkspaceUpdate: contracts.WorkspaceUpdate{Title: "Oldest", At: at}},
	}
	got := MergeUpdates(items, insights, 3)
	if len(got) != 3 {
		t.Fatalf("rows = %d, want the limit 3", len(got))
	}
	titles := []string{got[0].Title, got[1].Title, got[2].Title}
	if want := []string{"Report ready", "New account", "Project notes"}; !reflect.DeepEqual(titles, want) {
		t.Fatalf("order = %v, want %v", titles, want)
	}
	if !got[0].Unread || got[0].Fresh || got[0].Href != "/files/1" || got[0].Icon != "notification" {
		t.Fatalf("unread inbox row = %#v", got[0])
	}
	if got[1].Unread || !got[1].Fresh {
		t.Fatalf("insight row = %#v", got[1])
	}
	if got[2].Unread || got[2].Href != "" {
		t.Fatalf("read row with a foreign link = %#v", got[2])
	}
	raw, _ := json.Marshal(got[2])
	if strings.Contains(string(raw), "unread") || strings.Contains(string(raw), "fresh") {
		t.Fatalf("false flags are omitted: %s", raw)
	}
	if len(MergeUpdates(nil, nil, 5)) != 0 {
		t.Fatal("no sources gives no rows")
	}
}

func TestWorkspaceHomePropsDropGreetingAndRailFlags(t *testing.T) {
	props := ToWorkspaceHomeProps(false, nil, false, usecases.Home{})
	raw, _ := json.Marshal(props)
	for _, gone := range []string{"firstName", "now", "showRail"} {
		if strings.Contains(string(raw), `"`+gone+`"`) {
			t.Fatalf("%s is still projected: %s", gone, raw)
		}
	}
}

func TestWorkspaceHomePropsCarryComparisonsAndPeriodsOnlyWhenSet(t *testing.T) {
	up := workspace.Compare(1234.5, 1200, 1)
	up.Better = contracts.BetterUp
	home := usecases.Home{
		Metrics: []usecases.Metric{
			{WorkspaceMetric: contracts.WorkspaceMetric{Label: "orders.records", Comparison: up}, Trend: contracts.TrendUp, Tone: contracts.TrendToneGood},
			{WorkspaceMetric: contracts.WorkspaceMetric{Label: "Tenants", Value: "2"}},
		},
		Periods: []contracts.WorkspacePeriod{{Key: "quarter", Label: "orders.this_quarter", Default: true}, {Key: "month", Label: "This month"}},
		Period:  contracts.WorkspacePeriod{Key: "month", Label: "This month"},
	}
	display := func(label string) string {
		if label == "orders.this_quarter" {
			return "Ce trimestre"
		}
		return label
	}
	props := ToWorkspaceHomeProps(false, nil, false, localiseHome(home, display, "fr"))
	if got := props.Metrics[0]; got.Value != "1\u00a0234,5" || got.Change != "+34,5" || got.Trend != contracts.TrendUp || got.Tone != contracts.TrendToneGood {
		t.Fatalf("compared metric = %#v", got)
	}
	if len(props.Periods) != 2 || props.Periods[0].Label != "Ce trimestre" || !props.Periods[0].Default || props.Periods[1].Default || props.Period != "month" {
		t.Fatalf("periods = %#v selected %q", props.Periods, props.Period)
	}
	raw, _ := json.Marshal(props.Metrics[1])
	for _, absent := range []string{"change", "trend", "tone"} {
		if strings.Contains(string(raw), `"`+absent+`"`) {
			t.Fatalf("a metric without a comparison projects %s: %s", absent, raw)
		}
	}
	plain, _ := json.Marshal(ToWorkspaceHomeProps(false, nil, false, usecases.Home{Metrics: home.Metrics[1:]}))
	if strings.Contains(string(plain), `"periods"`) || strings.Contains(string(plain), `"period"`) {
		t.Fatalf("the plain starter projects periods: %s", plain)
	}
}
