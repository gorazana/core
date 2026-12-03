package module

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gorazana/core/kernel/extension"
)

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
		if descriptor.Keys != extension.Unkeyed {
			key := itemKey(descriptor, item)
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
