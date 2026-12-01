package module

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	corecontracts "github.com/gorazana/core/contracts"
)

// Legacy exceptions are exact identifiers. Environment-family patterns are
// interpreted only by environment validation, never by registration guards.
func (r *Registry) legacyName(owner, name string) bool {
	return slices.Contains(r.descriptors[owner].Metadata.LegacyNames, name)
}

func (r *Registry) ownsName(owner, name, separator string) bool {
	if owner == "core" || r.legacyName(owner, name) {
		return true
	}
	if separator == "" {
		return name == owner
	}
	return strings.HasPrefix(name, owner+separator)
}

func (r *Registry) requireName(kind, owner, name, separator string) bool {
	if r.ownsName(owner, name, separator) {
		return true
	}
	err := fmt.Errorf("%s %q registered by %s must use its owner namespace", kind, name, owner)
	if r.finalized {
		panic(err)
	}
	r.errors = append(r.errors, err)
	return false
}

// checkBatch rejects duplicates inside one call before anything is appended.
// Existing-entry checks remain at each typed registration boundary.
func checkBatch[T any](r *Registry, kind, owner string, items []T, key func(T) string, owned bool) bool {
	if !r.owner(owner) {
		return false
	}
	seen := map[string]bool{}
	for _, item := range items {
		name := key(item)
		if owned && !r.requireName(kind, owner, name, ".") {
			return false
		}
		if seen[name] {
			r.errors = append(r.errors, fmt.Errorf("duplicate %s %q from %s", kind, name, owner))
			return false
		}
		seen[name] = true
	}
	return true
}

func (r *Registry) descriptorOwners() []string {
	owners := make([]string, 0, len(r.descriptors))
	for owner := range r.descriptors {
		owners = append(owners, owner)
	}
	sort.Slice(owners, func(i, j int) bool { return r.owners[owners[i]] < r.owners[owners[j]] })
	return owners
}

func (r *Registry) validateDescriptorOwnership() error {
	bindings, launchers := map[string]string{}, map[string]string{}
	var problems []error
	for _, owner := range r.descriptorOwners() {
		d := r.descriptors[owner]
		for _, provider := range d.Providers {
			for _, binding := range provider.Bindings {
				if !corecontracts.IsSecurityBinding(binding) && !r.ownsName(owner, binding, ".") {
					problems = append(problems, fmt.Errorf("binding %q provided by %s must use its owner namespace", binding, owner))
				}
				if previous, exists := bindings[binding]; exists {
					problems = append(problems, fmt.Errorf("duplicate binding %q provided by %s and %s", binding, previous, owner))
				} else {
					bindings[binding] = owner
				}
			}
		}
		for _, key := range d.Metadata.Launcher {
			if key != owner && !r.ownsName(owner, key, "-") {
				problems = append(problems, fmt.Errorf("launcher %q declared by %s must use its owner namespace", key, owner))
			}
			if previous, exists := launchers[key]; exists {
				problems = append(problems, fmt.Errorf("duplicate launcher %q declared by %s and %s", key, previous, owner))
			} else {
				launchers[key] = owner
			}
		}
	}
	return errors.Join(problems...)
}

// CoreLandlordTables declares core's complete central table inventory for
// collision checks. Unlike LandlordTables, this does not add transfer exclusions.
func (r *Registry) CoreLandlordTables(names ...string) {
	appendItems(r, &r.coreLandlordTables, "core", 0, names)
}

func (r *Registry) validateTableOwnership() error {
	landlord := map[string]string{}
	var problems []error
	claim := func(owner, table string, repeated bool) error {
		if table == "" || !r.ownsName(owner, table, "_") {
			return fmt.Errorf("landlord table %q declared by %s must use its owner namespace", table, owner)
		}
		if previous, exists := landlord[table]; exists && (!repeated || previous != owner) {
			return fmt.Errorf("duplicate landlord table %q declared by %s and %s", table, previous, owner)
		}
		landlord[table] = owner
		return nil
	}
	for _, e := range r.coreLandlordTables {
		problems = append(problems, claim(e.owner, e.value, false))
	}
	for _, owner := range r.descriptorOwners() {
		for _, table := range r.descriptors[owner].Metadata.LandlordTables {
			problems = append(problems, claim(owner, table, false))
		}
	}
	for _, e := range r.landlordTables {
		// Metadata and the transfer-exclusion list can name the same table
		// for the same owner. A second owner can never acquire that claim.
		problems = append(problems, claim(e.owner, e.value, true))
	}
	for _, e := range r.tenants {
		for _, table := range e.value.Tables {
			if !r.ownsName(e.owner, table.Name, "_") {
				problems = append(problems, fmt.Errorf("tenant table %q declared by %s must use its owner namespace", table.Name, e.owner))
			}
			if owner, exists := landlord[table.Name]; exists {
				problems = append(problems, fmt.Errorf("tenant table %q declared by %s collides with landlord table owned by %s", table.Name, e.owner, owner))
			}
		}
	}
	return errors.Join(append(problems, r.validateRetired(landlord))...)
}

// ConfigWriteClaim validates the writer and returns the namespace whose writes
// must retain one owner. The facade holds those claims for the config lifetime.
func (r *Registry) ConfigWriteClaim(owner, key string) (string, error) {
	if _, known := r.owners[owner]; !known {
		return "", fmt.Errorf("unknown configuration owner %q writing %q", owner, key)
	}
	// Goravel's Viper configuration treats keys case-insensitively. Keep
	// diagnostics in the caller's spelling, but share claims across aliases.
	parts := strings.Split(strings.ToLower(key), ".")
	for _, part := range parts {
		if part == "" {
			return "", fmt.Errorf("%s writes invalid configuration key %q", owner, key)
		}
	}
	root := parts[0]
	if root == "database" && len(parts) >= 3 && parts[1] == "connections" {
		return strings.Join(parts[:3], "."), nil
	}
	if root == "http" && len(parts) >= 3 && parts[1] == "clients" && (parts[2] == owner || owner == "core") {
		return strings.Join(parts[:3], "."), nil
	}
	if owner == "core" {
		if _, installed := r.descriptors[root]; installed && root != "core" {
			return "", fmt.Errorf("core writes configuration %q owned by %s", key, root)
		}
		if root == "auth" && r.legacyName("access", "auth") {
			return "", fmt.Errorf("core writes configuration %q owned by access", key)
		}
		return root, nil
	}
	if root == owner {
		return root, nil
	}
	if root == "auth" && owner == "access" {
		if r.legacyName(owner, "auth") {
			return "auth", nil
		}
		if len(parts) >= 3 && parts[1] == "guards" {
			return "auth.guards." + parts[2], nil
		}
	}
	if _, anotherModule := r.descriptors[root]; anotherModule {
		return "", fmt.Errorf("%s writes configuration %q owned by %s", owner, key, root)
	}
	// Shared framework roots remain core-owned. The explicitly permitted
	// extensions and Access auth compatibility root were handled above.
	if _, reserved := reservedNameReasons[root]; !reserved && r.legacyName(owner, root) {
		return root, nil
	}
	return "", fmt.Errorf("%s writes configuration %q outside its owner namespace", owner, key)
}

// ValidateWorkspaceApp checks declared ownership. Registry separately rejects
// duplicate live registrations, while products can reserve future placeholders.
func (r *Registry) ValidateWorkspaceApp(app corecontracts.WorkspaceApp) error {
	if app.Placeholder {
		return nil
	}
	for _, owner := range r.descriptorOwners() {
		if slices.Contains(r.descriptors[owner].Metadata.Launcher, app.Key) {
			if app.Key == owner || r.ownsName(owner, app.Key, "-") {
				return nil
			}
			return fmt.Errorf("launcher %q declared by %s must use its owner namespace", app.Key, owner)
		}
	}
	return fmt.Errorf("implemented launcher %q has no module owner declaration", app.Key)
}
