package module

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	corecontracts "github.com/gorazana/core/contracts"
)

// Role preset keys are neutral functions, not fixed organisation roles.
var presetKeys = []string{
	"cash_desk",
	"finance_officer",
	"records_officer",
	"people_officer",
	"payroll_officer",
	"approver",
	"self_service",
}

func knownPreset(key string) bool {
	for _, allowed := range presetKeys {
		if allowed == key {
			return true
		}
	}
	return false
}

// RolePresets registers an owner's explicit permission contributions. Separate
// modules contribute to the same preset, but must not name another owner's
// permissions. No wildcard or role is persisted by this registration.
func (r *Registry) RolePresets(owner string, presets map[string][]string) {
	if !r.owner(owner) {
		return
	}
	keys := make([]string, 0, len(presets))
	for key := range presets {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		names := presets[key]
		if !knownPreset(key) || len(names) == 0 {
			r.errors = append(r.errors, fmt.Errorf("invalid role preset %q from %s", key, owner))
			continue
		}
		seen := map[string]bool{}
		valid := true
		for _, name := range names {
			if !strings.HasPrefix(name, owner+".") || strings.Contains(name, "*") || seen[name] ||
				(key == "approver" && strings.HasSuffix(name, ".create")) {
				valid = false
				break
			}
			seen[name] = true
		}
		if !valid {
			r.errors = append(r.errors, fmt.Errorf("invalid role preset permissions for %s/%s", owner, key))
			continue
		}
		copyNames := append([]string(nil), names...)
		r.rolePresets = append(r.rolePresets, entry[corecontracts.RolePresetDefinition]{
			owner: owner,
			value: corecontracts.RolePresetDefinition{Key: key, Permissions: copyNames},
		})
	}
}

// Every preset permission must exist in its owning module's declarations.
// Manage permission requires its corresponding view permission in the preset;
// approvals never carry the permission to create the record they approve.
func (r *Registry) validateRolePresets() error {
	var problems []error
	declared := map[string]string{}
	for _, item := range r.tenantPermissions {
		declared[item.value.Name] = item.owner
	}
	for _, item := range r.permissions {
		declared[item.value.Name] = item.owner
	}
	seenByOwner := map[string]bool{}
	for _, item := range r.rolePresets {
		key := item.owner + "/" + item.value.Key
		if seenByOwner[key] {
			problems = append(problems, fmt.Errorf("role preset %s registered twice", key))
		}
		seenByOwner[key] = true
		names := map[string]bool{}
		var orderedNames []string
		for _, name := range item.value.Permissions {
			if declared[name] != item.owner {
				problems = append(problems, fmt.Errorf("role preset %s references undeclared permission %s", key, name))
			}
			if !names[name] {
				orderedNames = append(orderedNames, name)
			}
			names[name] = true
		}
		for _, name := range orderedNames {
			if strings.HasSuffix(name, ".manage") {
				view := strings.TrimSuffix(name, ".manage") + ".view"
				if declared[view] == item.owner && !names[view] {
					problems = append(problems, fmt.Errorf("role preset %s must include %s with %s", key, view, name))
				}
			}
		}
	}
	return errors.Join(problems...)
}

// RolePresetList returns one merged, deterministic suggestion for each key.
// A fresh copy is returned so callers cannot change the startup registry.
func (r *Registry) RolePresetList() ([]corecontracts.RolePresetDefinition, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	grouped := make(map[string]map[string]bool, len(presetKeys))
	for _, item := range r.rolePresets {
		names := grouped[item.value.Key]
		if names == nil {
			names = map[string]bool{}
			grouped[item.value.Key] = names
		}
		for _, name := range item.value.Permissions {
			names[name] = true
		}
	}
	result := make([]corecontracts.RolePresetDefinition, 0, len(grouped))
	for _, key := range presetKeys {
		names := grouped[key]
		if len(names) == 0 {
			continue
		}
		permissions := make([]string, 0, len(names))
		for name := range names {
			permissions = append(permissions, name)
		}
		sort.Strings(permissions)
		result = append(result, corecontracts.RolePresetDefinition{Key: key, Permissions: permissions})
	}
	return result, nil
}
