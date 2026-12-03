package module

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
)

// Observation is what one module contributed in this application.
type Observation struct {
	Module string
	Points map[string][]string // Point name to contributed keys, in registration order; keyed points only.
}

// Observe returns one observation per installed module, in dependency order.
// Before Finalize it reports core.modules.not_finalized. Failed boot or rejected
// runtime writes return the registry's errors instead of a partial observation.
// Keys are captured during registration; all returned maps and slices are new.
func (r *Registry) Observe() ([]Observation, error) {
	if r == nil || r.boot == nil {
		return nil, unavailable()
	}
	s := r.frozen.Load()
	if s == nil {
		return nil, errs.New(errs.Unavailable, "core.modules.not_finalized", "core.modules.not_finalized")
	}
	if err := r.Err(); err != nil {
		return nil, err
	}
	owners := slices.Clone(s.keys)
	sort.SliceStable(owners, func(i, j int) bool { return s.order[owners[i]] < s.order[owners[j]] })
	observations := make([]Observation, 0, len(owners))
	for _, owner := range owners {
		observation := Observation{Module: owner, Points: map[string][]string{}}
		for name, point := range s.points {
			if keys := point.observed[owner]; len(keys) != 0 {
				observation.Points[name] = slices.Clone(keys)
			}
		}
		observations = append(observations, observation)
	}
	return observations, nil
}

type registrar struct {
	registry *Registry
	owner    string
}

func (r registrar) Owner() string { return r.owner }

func (r registrar) Contribute(point extension.Descriptor, items []any) {
	r.registry.contribute(r.owner, point, items)
}

func (r *Registry) contribute(owner string, descriptor extension.Descriptor, items []any) {
	detail := fmt.Sprintf("point %q from %s", descriptor.Name, owner)
	if r == nil || r.boot == nil {
		r.reject(bootProblem("core.modules.unavailable", detail, nil))
		return
	}
	if r.frozen.Load() != nil {
		r.reject(bootProblem("core.extension.finalized", detail, nil))
		return
	}
	s := r.boot
	if _, known := s.order[owner]; !known {
		s.problems = append(s.problems, bootProblem("core.extension.unknown_owner", detail, nil))
		return
	}
	if !descriptor.SameDefinition(descriptor) {
		s.problems = append(s.problems, bootProblem("core.extension.undefined_point", detail, descriptor.Err))
		return
	}
	point := s.points[descriptor.Name]
	if point == nil {
		point = &pointValues{descriptor: descriptor, owner: owner, keys: map[string]string{}}
		s.points[descriptor.Name] = point
	} else if !point.descriptor.SameDefinition(descriptor) {
		s.problems = append(s.problems, bootProblem("core.extension.duplicate_point", fmt.Sprintf("point %q defined by %s and %s", descriptor.Name, point.owner, owner), nil))
		return
	}
	if descriptor.Err != nil {
		s.problems = append(s.problems, bootProblem("core.extension.invalid_point", detail, descriptor.Err))
		return
	}
	// The first accepted descriptor remains authoritative for all submissions.
	descriptor = point.descriptor
	for _, item := range items {
		valid := true
		if nilValue(item) {
			s.problems = append(s.problems, bootProblem("core.extension.invalid_item", detail, nil))
			continue
		}
		if err := validateItem(descriptor, owner, item); err != nil {
			s.problems = append(s.problems, bootProblem("core.extension.invalid_item", detail, err))
			valid = false
		}
		var key string
		if descriptor.Keys != extension.Unkeyed {
			key = itemKey(descriptor, item)
			switch {
			case key == "":
				s.problems = append(s.problems, bootProblem("core.extension.invalid_key", detail, nil))
				valid = false
			case descriptor.Keys == extension.OwnerKeys && !ownsKey(owner, key):
				s.problems = append(s.problems, bootProblem("core.extension.foreign_key", fmt.Sprintf("%s key %q", detail, key), nil))
				valid = false
			}
			if key != "" {
				if previous, exists := point.keys[key]; exists {
					s.problems = append(s.problems, bootProblem("core.extension.duplicate_key", fmt.Sprintf("point %q key %q from %s and %s", descriptor.Name, key, previous, owner), nil))
					valid = false
				} else {
					point.keys[key] = owner
				}
			}
		}
		if valid {
			if descriptor.Name == "core.routes" {
				var err error
				item, err = r.captureRoute(owner, item)
				if err != nil {
					s.problems = append(s.problems, err)
					continue
				}
			}
			point.items = append(point.items, extension.Contribution{Owner: owner, Item: item})
			if key != "" {
				if point.observed == nil {
					point.observed = map[string][]string{}
				}
				point.observed[owner] = append(point.observed[owner], key)
			}
		}
	}
}

func validateItem(descriptor extension.Descriptor, owner string, item any) (err error) {
	if descriptor.Validate == nil {
		return nil
	}
	defer func() {
		if recover() != nil {
			err = errors.New("extension item validator panicked")
		}
	}()
	return descriptor.Validate(owner, item)
}

func itemKey(descriptor extension.Descriptor, item any) (key string) {
	if descriptor.Key == nil {
		return ""
	}
	defer func() {
		if recover() != nil {
			key = ""
		}
	}()
	return descriptor.Key(item)
}

func ownsKey(owner, key string) bool {
	prefix, rest, ok := strings.Cut(key, ".")
	if !ok || rest == "" {
		return false
	}
	if prefix == owner {
		return true
	}
	if owner != "core" {
		return false
	}
	switch prefix {
	case "security", "tenancy", "units", "settings", "entitlement", "audit", "notify", "search", "files", "target", "ui":
		return true
	default:
		return false
	}
}
