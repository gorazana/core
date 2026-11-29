// Package workspace holds the framework-independent launcher registry and the
// catalogue of reserved tenant workspaces.
package workspace

import (
	"fmt"
	"regexp"
	"sort"
	"sync"

	"github.com/gorazana/core/contracts"
)

var (
	keyPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
	// iconPattern names a shared or module-owned brand role glyph.
	iconPattern  = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	glyphPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,40}$`)
	tones        = map[string]bool{"primary": true, "secondary": true, "green": true, "blue": true, "purple": true, "rose": true, "stone": true, "amber": true, "teal": true}
)

// Registry is safe for concurrent reads after boot-time registration.
// A registration may replace a reserved placeholder, but never a live app.
type Registry struct {
	mu          sync.RWMutex
	apps        map[string]contracts.WorkspaceApp
	validateApp func(contracts.WorkspaceApp) error
	insights    []contracts.WorkspaceInsightSource
	counters    []contracts.WorkspaceCounterSource
	periods     []contracts.WorkspacePeriod
}

var _ contracts.WorkspaceRegistry = (*Registry)(nil)

func NewRegistry() *Registry {
	return NewRegistryWithValidation(nil)
}

// NewRegistryWithValidation adds application-specific validation for live apps.
// Reserved placeholders are checked structurally without calling validateApp.
func NewRegistryWithValidation(validateApp func(contracts.WorkspaceApp) error) *Registry {
	return &Registry{apps: make(map[string]contracts.WorkspaceApp), validateApp: validateApp}
}

// Register commits the whole batch only after every app is valid and each key
// is unique in the batch and does not already belong to a live app.
func (r *Registry) Register(apps ...contracts.WorkspaceApp) error {
	seen := make(map[string]bool, len(apps))
	for _, app := range apps {
		if err := validate(app); err != nil {
			return err
		}
		if seen[app.Key] {
			return fmt.Errorf("workspace app %q is repeated in the registration batch", app.Key)
		}
		seen[app.Key] = true
		if !app.Placeholder && r.validateApp != nil {
			if err := r.validateApp(app); err != nil {
				return fmt.Errorf("workspace app %q: %w", app.Key, err)
			}
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, app := range apps {
		if existing, ok := r.apps[app.Key]; ok && !existing.Placeholder {
			return fmt.Errorf("workspace app %q is already implemented", app.Key)
		}
	}
	for _, app := range apps {
		r.apps[app.Key] = clone(app)
	}
	return nil
}

func clone(app contracts.WorkspaceApp) contracts.WorkspaceApp {
	app.Highlights = append([]string(nil), app.Highlights...)
	app.Sections = append([]contracts.WorkspaceSection(nil), app.Sections...)
	return app
}

func localPath(href string) bool {
	return href != "" && href[0] == '/' && !(len(href) > 1 && (href[1] == '/' || href[1] == '\\'))
}

func validate(app contracts.WorkspaceApp) error {
	switch {
	case !keyPattern.MatchString(app.Key):
		return fmt.Errorf("workspace app key %q must be lowercase letters, digits or hyphens", app.Key)
	case app.Name == "":
		return fmt.Errorf("workspace app %q needs a name", app.Key)
	case !iconPattern.MatchString(app.Icon):
		return fmt.Errorf("workspace app %q has an invalid icon %q", app.Key, app.Icon)
	case app.Ability == "" && len(app.Sections) == 0:
		// Every workspace is permission-gated; nothing is visible implicitly.
		return fmt.Errorf("workspace app %q needs a Gate ability", app.Key)
	case !app.Placeholder && app.Group != "" && !IsGroup(app.Group):
		return fmt.Errorf("workspace app %q has an unknown group %q (use one of %v)", app.Key, app.Group, Groups)
	case app.Within != "" && (!keyPattern.MatchString(app.Within) || app.Within == app.Key):
		return fmt.Errorf("workspace app %q has an invalid Within %q", app.Key, app.Within)
	case app.Tone != "" && !tones[app.Tone]:
		return fmt.Errorf("workspace app %q has an unknown tone %q", app.Key, app.Tone)
	case app.Href != "" && !localPath(app.Href):
		return fmt.Errorf("workspace app %q must link to a local path", app.Key)
	}
	seen := map[string]bool{}
	for _, section := range app.Sections {
		switch {
		case !keyPattern.MatchString(section.Key) || seen[section.Key]:
			return fmt.Errorf("workspace app %q has an invalid or duplicate section key %q", app.Key, section.Key)
		case section.Label == "":
			return fmt.Errorf("workspace section %s/%s needs a label", app.Key, section.Key)
		case !glyphPattern.MatchString(section.Glyph):
			return fmt.Errorf("workspace section %s/%s has an invalid glyph %q", app.Key, section.Key, section.Glyph)
		case !localPath(section.Href):
			return fmt.Errorf("workspace section %s/%s must link to a local path", app.Key, section.Key)
		case section.Ability == "":
			return fmt.Errorf("workspace section %s/%s needs a Gate ability", app.Key, section.Key)
		case section.Kind != "" && section.Kind != contracts.SectionPage && section.Kind != contracts.SectionAction:
			return fmt.Errorf("workspace section %s/%s has an unknown kind %q", app.Key, section.Key, section.Kind)
		}
		seen[section.Key] = true
	}
	return nil
}

// Apps returns copies sorted by order, then name.
func (r *Registry) Apps() []contracts.WorkspaceApp {
	r.mu.RLock()
	defer r.mu.RUnlock()
	apps := make([]contracts.WorkspaceApp, 0, len(r.apps))
	for _, app := range r.apps {
		apps = append(apps, clone(app))
	}
	sort.SliceStable(apps, func(i, j int) bool {
		if apps[i].Order != apps[j].Order {
			return apps[i].Order < apps[j].Order
		}
		return apps[i].Name < apps[j].Name
	})
	return apps
}

func (r *Registry) App(key string) (contracts.WorkspaceApp, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	app, ok := r.apps[key]
	if ok {
		app = clone(app)
	}
	return app, ok
}

func (r *Registry) AddInsights(ability string, source contracts.WorkspaceInsights) {
	if ability == "" || source == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.insights = append(r.insights, contracts.WorkspaceInsightSource{Ability: ability, Source: source})
}

func (r *Registry) Insights() []contracts.WorkspaceInsightSource {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]contracts.WorkspaceInsightSource(nil), r.insights...)
}

// AddCounter keeps an app's badge source. An empty app or ability, or a nil
// source, is ignored: every badge is Gate-checked.
func (r *Registry) AddCounter(app, ability string, source contracts.WorkspaceCounter) {
	if app == "" || ability == "" || source == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.counters = append(r.counters, contracts.WorkspaceCounterSource{App: app, Ability: ability, Source: source})
}

func (r *Registry) Counters() []contracts.WorkspaceCounterSource {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]contracts.WorkspaceCounterSource(nil), r.counters...)
}

// AddPeriods offers comparison periods on the Overview card. A key that is
// already registered is replaced in place; at most one period may be the
// default. Nothing is registered when any period is invalid.
func (r *Registry) AddPeriods(periods ...contracts.WorkspacePeriod) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	next := append([]contracts.WorkspacePeriod(nil), r.periods...)
	for _, period := range periods {
		switch {
		case !keyPattern.MatchString(period.Key):
			return fmt.Errorf("workspace period key %q must be lowercase letters, digits or hyphens", period.Key)
		case period.Label == "":
			return fmt.Errorf("workspace period %q needs a label", period.Key)
		}
		replaced := false
		for i := range next {
			if next[i].Key == period.Key {
				next[i], replaced = period, true
			}
		}
		if !replaced {
			next = append(next, period)
		}
	}
	defaults := 0
	for _, period := range next {
		if period.Default {
			defaults++
		}
	}
	if defaults > 1 {
		return fmt.Errorf("workspace periods have %d defaults; mark at most one", defaults)
	}
	r.periods = next
	return nil
}

// Periods returns the registered periods in registration order.
func (r *Registry) Periods() []contracts.WorkspacePeriod {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]contracts.WorkspacePeriod(nil), r.periods...)
}

// SelectPeriod returns the period whose key is key, else the default period,
// else the first one; false when periods is empty.
func SelectPeriod(periods []contracts.WorkspacePeriod, key string) (contracts.WorkspacePeriod, bool) {
	if len(periods) == 0 {
		return contracts.WorkspacePeriod{}, false
	}
	for _, period := range periods {
		if key != "" && period.Key == key {
			return period, true
		}
	}
	for _, period := range periods {
		if period.Default {
			return period, true
		}
	}
	return periods[0], true
}
