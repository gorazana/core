package setup

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	modulecatalogue "github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module"
)

// This file is the module menu's model (catalogue plan section 5,
// "starter:init module menu"): what is offered, what is ticked and why, and
// the plan that applies it. It is pure: the wizard and the options mode both
// drive it, and the Host reads and changes the tree.

// DefaultModule is ticked on a fresh install unless a selection says
// otherwise (owner decision 1: health is ticked by default).
const DefaultModule = "health"

// ModuleOffer is one module the menu can tick: an installed module of this
// checkout that is not a base module, or a module of its catalogue/.
type ModuleOffer struct {
	Key, Title, Summary, Area string
	// Installed is true for a module in modules/; false for one the module
	// step adds from catalogue/.
	Installed    bool
	Group        string   // current group folder (the default group in catalogue/)
	DefaultGroup string   // the manifest's default group
	Requires     []string // hard requirements, base modules included
	Demo         []string // demo seeders (synthetic data, --demo only)
}

// ModuleCatalogue is what the menu chooses from.
type ModuleCatalogue struct {
	Base     []string // installed base modules: always kept
	Offers   []ModuleOffer
	Profiles []modulecatalogue.Profile
}

func (c ModuleCatalogue) offer(key string) (ModuleOffer, bool) {
	for _, o := range c.Offers {
		if o.Key == key {
			return o, true
		}
	}
	return ModuleOffer{}, false
}

func (c ModuleCatalogue) profile(key string) (modulecatalogue.Profile, bool) {
	for _, p := range c.Profiles {
		if p.Key == key {
			return p, true
		}
	}
	return modulecatalogue.Profile{}, false
}

// Selection is the menu's state.
type Selection struct {
	Catalogue ModuleCatalogue
	Ticked    map[string]bool
	Groups    map[string]string // key → new group, only when it changes
	Profile   string            // "" when none
	Variant   string
	Demo      bool
	// Recorded is the profile of a recorded plan being completed (its
	// profile file may already be gone with the starter-only files).
	Recorded modulecatalogue.LockProfile
	locked   map[string]string // key → why it cannot be unticked
}

// FromIntent starts a selection from a recorded plan: an earlier run stopped
// after the rename, and this one completes what it meant to do.
func FromIntent(c ModuleCatalogue, plan ModulePlan) *Selection {
	s := NewSelection(c, false)
	s.Ticked = map[string]bool{}
	for _, key := range plan.Keep {
		if _, ok := c.offer(key); ok {
			s.Ticked[key] = true
		}
	}
	for key, group := range plan.Moves {
		if s.Ticked[key] {
			s.Groups[key] = group
		}
	}
	s.Recorded = plan.Profile
	return s
}

// NewSelection starts with the default module ticked, or with every offered
// module ticked when the tree was already initialised (a rerun keeps what
// the product has).
func NewSelection(c ModuleCatalogue, keepAll bool) *Selection {
	s := &Selection{Catalogue: c, Ticked: map[string]bool{}, Groups: map[string]string{}, locked: map[string]string{}}
	for _, o := range c.Offers {
		if keepAll && o.Installed || !keepAll && o.Key == DefaultModule {
			s.Ticked[o.Key] = true
		}
	}
	return s
}

// Keys lists the ticked modules, sorted.
func (s *Selection) Keys() []string { return slices.Sorted(maps.Keys(s.Ticked)) }

// Locked reports why a module cannot be unticked, or "".
func (s *Selection) Locked(key string) string { return s.locked[key] }

func base(key string) bool { return module.Base(key) }

// Tick ticks a module and everything it requires. Each returned note says
// what a ticked module needs ("messages needs files, jobs, notifications,
// settings"), naming the modules it ticked for it.
func (s *Selection) Tick(key string) ([]string, error) {
	if base(key) {
		return nil, nil
	}
	if _, ok := s.Catalogue.offer(key); !ok {
		return nil, s.unknown(key)
	}
	var notes []string
	var visit func(key string)
	visit = func(key string) {
		if s.Ticked[key] || base(key) {
			return
		}
		offer, ok := s.Catalogue.offer(key)
		if !ok {
			return
		}
		s.Ticked[key] = true
		var added []string
		for _, required := range offer.Requires {
			if !s.Ticked[required] && !base(required) {
				if _, ok := s.Catalogue.offer(required); ok {
					added = append(added, required)
				}
			}
			visit(required)
		}
		if len(offer.Requires) > 0 {
			note := text("mod.needs", key, strings.Join(offer.Requires, ", "))
			if len(added) > 0 {
				note += " " + text("mod.needs.ticked", strings.Join(added, ", "))
			}
			notes = append(notes, note)
		}
	}
	visit(key)
	return notes, nil
}

// Dependents lists ticked modules that require key.
func (s *Selection) Dependents(key string) []string {
	var out []string
	for _, o := range s.Catalogue.Offers {
		if s.Ticked[o.Key] && o.Key != key && slices.Contains(o.Requires, key) {
			out = append(out, o.Key)
		}
	}
	sort.Strings(out)
	return out
}

// Untick refuses base modules, modules the profile requires and modules
// that ticked modules need, naming them.
func (s *Selection) Untick(key string) error {
	switch {
	case base(key):
		return fmt.Errorf("%s", text("mod.untick.base", key))
	case s.locked[key] != "":
		return fmt.Errorf("%s", text("mod.untick.locked", key, s.locked[key]))
	}
	if _, ok := s.Catalogue.offer(key); !ok {
		return s.unknown(key)
	}
	if dependents := s.Dependents(key); len(dependents) > 0 {
		return fmt.Errorf("%s", text("mod.untick.needed", key, strings.Join(dependents, ", ")))
	}
	delete(s.Ticked, key)
	delete(s.Groups, key)
	return nil
}

// SetTicked applies a checklist answer: new ticks bring their requirements;
// unticks that something still ticked needs are refused and stay ticked.
// It returns the notes and the refusals.
func (s *Selection) SetTicked(keys []string) (notes, refused []string) {
	want := map[string]bool{}
	for _, key := range keys {
		want[key] = true
	}
	for _, key := range slices.Sorted(maps.Keys(want)) {
		if !s.Ticked[key] {
			n, err := s.Tick(key)
			if err != nil {
				refused = append(refused, err.Error())
			}
			notes = append(notes, n...)
		}
	}
	// Untick to a fixpoint: a module whose dependents are unticked in the
	// same answer goes once they have gone.
	pending := []string{}
	for _, key := range s.Keys() {
		if !want[key] {
			pending = append(pending, key)
		}
	}
	for progress := true; progress && len(pending) > 0; {
		progress = false
		var left []string
		for _, key := range pending {
			if s.Untick(key) == nil {
				progress = true
			} else {
				left = append(left, key)
			}
		}
		pending = left
	}
	for _, key := range pending {
		refused = append(refused, s.Untick(key).Error())
	}
	return notes, refused
}

// UseProfile resets the ticks to the default, then ticks the profile's
// Required and Recommended modules for the variant (with what they need)
// and locks the Required ones. "" clears the profile. It returns the notes
// and the suggested modules that are not in the catalogue yet.
func (s *Selection) UseProfile(key, variant string) (notes, unavailable []string, err error) {
	ticked := map[string]bool{}
	for _, o := range s.Catalogue.Offers {
		if o.Key == DefaultModule {
			ticked[o.Key] = true
		}
	}
	// Group changes belong to the modules ticked before; they go with them.
	s.Ticked, s.locked, s.Profile, s.Variant, s.Groups, s.Recorded = ticked, map[string]string{}, "", "", map[string]string{}, modulecatalogue.LockProfile{}
	if key == "" {
		return nil, nil, nil
	}
	profile, ok := s.Catalogue.profile(key)
	if !ok {
		var names []string
		for _, p := range s.Catalogue.Profiles {
			names = append(names, p.Key)
		}
		if len(names) == 0 {
			return nil, nil, fmt.Errorf("%s", text("mod.profile.none", key))
		}
		return nil, nil, fmt.Errorf("%s", text("mod.profile.unknown", key, strings.Join(names, ", ")))
	}
	v, err := profile.ResolveVariant(variant)
	if err != nil {
		return nil, nil, err
	}
	s.Profile, s.Variant = profile.Key, v.Key
	for _, suggestion := range profile.Suggestions(v.Key) {
		if _, ok := s.Catalogue.offer(suggestion.Key); !ok {
			if suggestion.Mark != modulecatalogue.MarkOptional {
				unavailable = append(unavailable, suggestion.Key)
			}
			continue
		}
		if suggestion.Mark == modulecatalogue.MarkOptional {
			continue
		}
		n, _ := s.Tick(suggestion.Key)
		notes = append(notes, n...)
		if suggestion.Mark == modulecatalogue.MarkRequired {
			s.locked[suggestion.Key] = text("mod.locked.profile", profile.Title)
		}
	}
	return notes, unavailable, nil
}

// Mark returns the profile's mark and reason for a module ("" without one).
func (s *Selection) Mark(key string) (string, string) {
	profile, ok := s.Catalogue.profile(s.Profile)
	if !ok {
		return "", ""
	}
	for _, suggestion := range profile.Suggestions(s.Variant) {
		if suggestion.Key == key {
			return suggestion.Mark, suggestion.Reason
		}
	}
	return "", ""
}

// TenantLabel is the chosen variant's suggested everyday name.
func (s *Selection) TenantLabel() (modulecatalogue.TenantLabel, bool) {
	profile, ok := s.Catalogue.profile(s.Profile)
	if !ok {
		return modulecatalogue.TenantLabel{}, false
	}
	v, err := profile.ResolveVariant(s.Variant)
	return v.TenantLabel, err == nil
}

// SetGroup changes where a ticked module lives; its current group clears
// the change.
func (s *Selection) SetGroup(key, group string) error {
	offer, ok := s.Catalogue.offer(key)
	if !ok || !s.Ticked[key] {
		return fmt.Errorf("%s", text("mod.group.unticked", key))
	}
	if err := module.ValidateGroup(group); err != nil {
		return err
	}
	if group == key {
		return fmt.Errorf("%s", text("mod.group.same", key))
	}
	if base(group) || s.Ticked[group] {
		return fmt.Errorf("%s", text("mod.group.key", group))
	}
	if group == offer.Group {
		delete(s.Groups, key)
		return nil
	}
	s.Groups[key] = group
	return nil
}

// Group is where a ticked module will live.
func (s *Selection) Group(key string) string {
	if g := s.Groups[key]; g != "" {
		return g
	}
	offer, _ := s.Catalogue.offer(key)
	return offer.Group
}

func (s *Selection) unknown(key string) error {
	if profile, ok := s.Catalogue.profile(s.Profile); ok {
		for _, suggestion := range profile.Suggestions(s.Variant) {
			if suggestion.Key == key {
				return fmt.Errorf("%s", text("mod.unavailable", key))
			}
		}
	}
	return fmt.Errorf("%s", text("mod.unknown", key))
}

// ApplyModulesFlag applies --modules: a comma-separated list where "x" and
// "+x" tick and "-x" unticks, after the profile and the default.
func (s *Selection) ApplyModulesFlag(spec string) ([]string, error) {
	var notes []string
	var unticks []string
	for _, item := range strings.Split(spec, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		remove := strings.HasPrefix(item, "-")
		key := strings.TrimLeft(item, "+-")
		if err := module.ValidateKey(key); err != nil && !base(key) {
			return notes, fmt.Errorf("--modules %q: %w", item, err)
		}
		if remove {
			unticks = append(unticks, key)
			continue
		}
		n, err := s.Tick(key)
		if err != nil {
			return notes, fmt.Errorf("--modules: %w", err)
		}
		notes = append(notes, n...)
	}
	// Unticks run after the ticks, dependents named in the same flag first.
	for progress := true; progress && len(unticks) > 0; {
		progress = false
		var left []string
		for _, key := range unticks {
			if base(key) || s.Untick(key) != nil {
				left = append(left, key)
				continue
			}
			progress = true
		}
		unticks = left
	}
	for _, key := range unticks {
		if err := s.Untick(key); err != nil {
			return notes, fmt.Errorf("--modules: %w", err)
		}
	}
	return notes, nil
}

// ApplyGroupFlags applies --group key=group values.
func (s *Selection) ApplyGroupFlags(values []string) error {
	for _, value := range values {
		for _, item := range strings.Split(value, ",") {
			key, group, ok := strings.Cut(strings.TrimSpace(item), "=")
			if !ok || key == "" || group == "" {
				return fmt.Errorf("%s", text("mod.group.flag", item))
			}
			if err := s.SetGroup(key, group); err != nil {
				return fmt.Errorf("--group %s: %w", item, err)
			}
		}
	}
	return nil
}

// ModulePlan is what ActionModules applies.
type ModulePlan struct {
	Keep []string // ticked modules (base modules are always kept)
	// Add lists ticked catalogue modules: module:add copies them in.
	Add    []string `json:",omitempty"`
	Remove []string // installed offered modules that are not ticked
	// Moves maps a ticked module to a group other than its current (or, for
	// an added module, its default) group.
	Moves         map[string]string
	Profile       modulecatalogue.LockProfile
	Demo          []string // demo seeders of the kept modules, with --demo
	DemoRequested bool     `json:",omitempty"`
	// DBValues are the wizard's database answers as .env keys; nil reads
	// .env. The process environment overrides both (ResolveDatabase).
	DBValues map[string]string `json:",omitempty"`
}

// Changes reports whether the plan changes the tree.
func (p ModulePlan) Changes() bool {
	return len(p.Add) > 0 || len(p.Remove) > 0 || len(p.Moves) > 0 || p.Profile.Key != ""
}

// Plan turns the selection into the module step's plan.
func (s *Selection) Plan() ModulePlan {
	plan := ModulePlan{Keep: s.Keys(), Moves: map[string]string{}, DemoRequested: s.Demo}
	for key, group := range s.Groups {
		if s.Ticked[key] {
			plan.Moves[key] = group
		}
	}
	for _, o := range s.Catalogue.Offers {
		switch {
		case !s.Ticked[o.Key] && o.Installed:
			plan.Remove = append(plan.Remove, o.Key)
		case !s.Ticked[o.Key]:
		default:
			if !o.Installed {
				plan.Add = append(plan.Add, o.Key)
			}
			if s.Demo {
				plan.Demo = append(plan.Demo, o.Demo...)
			}
		}
	}
	sort.Strings(plan.Add)
	sort.Strings(plan.Remove)
	if profile, ok := s.Catalogue.profile(s.Profile); ok {
		plan.Profile = modulecatalogue.LockProfile{Key: profile.Key, Variant: s.Variant, Labels: profile.LabelsFor(s.Variant), Packs: profile.PackKeys(s.Demo)}
	} else if s.Recorded.Key != "" {
		plan.Profile = s.Recorded
	}
	return plan
}
