package domain

import (
	"slices"
	"strings"
	"time"

	coredomain "github.com/gorazana/core/domain"
)

// WorkspaceVisit records when a user last opened a workspace app.
type WorkspaceVisit struct {
	AppKey    string
	VisitedAt time.Time
}

// Workspace preference values.
const (
	TileCompact     = "compact"
	TileComfortable = "comfortable"
	TileLarge       = "large"
	DensityRelaxed  = "comfortable"
	DensityCompact  = "compact"
	DensityStandard = "standard"
	MinHomeApps     = 6
	MaxHomeApps     = 40
	MaxDockApps     = 8
	ThemeLight      = "light"
	ThemeDark       = "dark"
	ThemeSystem     = "system"
)

// WorkspaceSettings are one person's preferences for organising their workspace:
// the home launcher, its side panels, the dock, the sidebar and lists.
type WorkspaceSettings struct {
	// Launcher
	TileSize   string `json:"tile_size"`
	TileLabels bool   `json:"tile_labels"`
	// Columns fixes the launcher grid; 0 fits as many as the screen allows.
	Columns int `json:"columns"`
	// HomeApps is how many apps the launcher shows before "More apps".
	HomeApps int `json:"home_apps"`
	// Arrange lets the person drag launcher apps into their own order.
	Arrange bool `json:"arrange"`
	// Order is the person's launcher order; unlisted apps follow in catalogue order.
	Order []string `json:"order,omitempty"`
	// HiddenApps removes apps from Home only, not All apps or navigation.
	HiddenApps []string `json:"hidden_apps,omitempty"`
	// ShownApps adds an app normally available only in the primary sidebar to Home.
	ShownApps []string `json:"shown_apps,omitempty"`
	// Home side panel
	ShowOverview bool `json:"show_overview"`
	ShowUpdates  bool `json:"show_updates"`
	ShowRecent   bool `json:"show_recent"`
	// Dock
	ShowDock bool `json:"show_dock"`
	DockApps int  `json:"dock_apps"`
	// Sidebar
	ShowPinned bool `json:"show_pinned"`
	// PinsCustomized distinguishes an intentional empty selection from defaults.
	// It is managed by the preference repository independently of display settings.
	PinsCustomized bool `json:"pins_customized,omitempty"`
	// Lists
	Density        string              `json:"density"`
	TablePageSizes map[string]int      `json:"table_page_sizes,omitempty"`
	TableColumns   map[string][]string `json:"table_columns,omitempty"`
	// Motion
	ReduceMotion   bool `json:"reduce_motion"`
	TextSize       int  `json:"text_size,omitempty"`
	HighContrast   bool `json:"high_contrast,omitempty"`
	FocusOutline   bool `json:"focus_outline,omitempty"`
	UnderlineLinks bool `json:"underline_links,omitempty"`
	// Theme is light, dark or system (follow the device).
	Theme string `json:"theme"`
	// Language and regional formats; empty (or 0) means automatic.
	Language     string `json:"language"`
	TimeZone     string `json:"time_zone"`
	DateFormat   string `json:"date_format"`   // short, medium or long
	NumberFormat string `json:"number_format"` // locale tag for numbers
	WeekStart    int    `json:"week_start"`    // ISO: 1 Monday … 7 Sunday
}

// ValidTablePageSize bounds persisted table preferences.
func ValidTablePageSize(key string, size int) bool {
	return strings.HasPrefix(key, "/") && !strings.HasPrefix(key, "//") && len(key) <= 160 && !strings.ContainsAny(key, "\\\r\n") && slices.Contains([]int{10, 25, 50, 100}, size)
}

// ValidTableColumns bounds the persisted list of hidden column keys.
func ValidTableColumns(key string, hidden []string) bool {
	if !ValidTablePageSize(key, 25) || len(hidden) > 100 {
		return false
	}
	for _, column := range hidden {
		if column == "" || len(column) > 80 || strings.ContainsAny(column, "\\\r\n") {
			return false
		}
	}
	return true
}

// ValidTheme reports whether theme is a supported colour theme.
func ValidTheme(theme string) bool {
	return theme == ThemeLight || theme == ThemeDark || theme == ThemeSystem
}

// textSizes lists the allowed root text sizes, in percent of the 16 px
// browser default. The browser copy in resources/js/lib/displayPreferences.ts
// and the :root[data-ui-text-size] rules in the brand base.css must list the
// same values; TestTextSizesMatchBrowserAndStyles guards this.
var textSizes = []int{75, 80, 85, 90, 100, 110, 120, 130, 150}

const defaultTextSize = 100

// DefaultWorkspaceSettings is the workspace as first delivered.
func DefaultWorkspaceSettings() WorkspaceSettings {
	return WorkspaceSettings{TileSize: TileComfortable, TileLabels: true, HomeApps: 17, Arrange: true, ShowOverview: true, ShowUpdates: true, ShowRecent: true, ShowDock: true, DockApps: 6, ShowPinned: true, Density: DensityStandard, Theme: ThemeSystem, TextSize: defaultTextSize}
}

// Normalize replaces unknown or out-of-range values with defaults.
func (s WorkspaceSettings) Normalize() WorkspaceSettings {
	defaults := DefaultWorkspaceSettings()
	if s.TileSize != TileCompact && s.TileSize != TileComfortable && s.TileSize != TileLarge {
		s.TileSize = defaults.TileSize
	}
	if s.Columns != 0 && (s.Columns < 3 || s.Columns > 8) {
		s.Columns = 0
	}
	if s.HomeApps < MinHomeApps || s.HomeApps > MaxHomeApps {
		s.HomeApps = defaults.HomeApps
	}
	if s.DockApps < 0 || s.DockApps > MaxDockApps {
		s.DockApps = defaults.DockApps
	}
	if s.Density != DensityRelaxed && s.Density != DensityCompact && s.Density != DensityStandard {
		s.Density = defaults.Density
	}
	if !slices.Contains(textSizes, s.TextSize) {
		s.TextSize = defaultTextSize
	}
	if !ValidTheme(s.Theme) {
		s.Theme = defaults.Theme
	}
	if s.Language != "" && !coredomain.ValidLocale(s.Language) {
		s.Language = ""
	}
	if s.TimeZone != "" && !coredomain.ValidTimeZone(s.TimeZone) {
		s.TimeZone = ""
	}
	if s.DateFormat != "" && !slices.Contains(coredomain.DateFormats, s.DateFormat) {
		s.DateFormat = ""
	}
	if s.NumberFormat != "" && !coredomain.ValidLocale(s.NumberFormat) {
		s.NumberFormat = ""
	}
	if s.WeekStart < 0 || s.WeekStart > 7 {
		s.WeekStart = 0
	}
	seen := map[string]bool{}
	order := make([]string, 0, len(s.Order))
	for _, key := range s.Order {
		if key != "" && len(key) <= 63 && !seen[key] && len(order) < 200 {
			seen[key] = true
			order = append(order, key)
		}
	}
	s.Order = order
	sizes := map[string]int{}
	for key, size := range s.TablePageSizes {
		if len(sizes) < 200 && ValidTablePageSize(key, size) {
			sizes[key] = size
		}
	}
	if len(sizes) == 0 {
		s.TablePageSizes = nil
	} else {
		s.TablePageSizes = sizes
	}
	columns := map[string][]string{}
	for key, hidden := range s.TableColumns {
		if len(columns) < 200 && ValidTableColumns(key, hidden) {
			columns[key] = append([]string{}, hidden...)
		}
	}
	if len(columns) == 0 {
		s.TableColumns = nil
	} else {
		s.TableColumns = columns
	}
	s.HiddenApps = cleanAppKeys(s.HiddenApps)
	s.ShownApps = cleanAppKeys(s.ShownApps)
	return s
}

// cleanAppKeys bounds and deduplicates app identities saved by the account.
func cleanAppKeys(keys []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		if key != "" && len(key) <= 63 && !seen[key] && len(out) < 200 {
			seen[key] = true
			out = append(out, key)
		}
	}
	return out
}
