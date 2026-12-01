package module

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// RetiredNames separates the landlord and tenant realms of a retired module's
// tables or migration signatures. Tenant tables keep their registration
// order: parents before children.
type RetiredNames struct {
	Landlord []string
	Tenant   []string
}

// RetiredModule records the data a removed module left behind. Nothing here
// creates, migrates or drops a table: the entry only tells storage tooling
// that these tables are known, so tenant stores that still hold them stay
// valid and their rows are carried by snapshot, restore and transfer until
// module:purge removes them.
type RetiredModule struct {
	Key        string
	Tables     RetiredNames
	Migrations RetiredNames
	// Names lists every registry name the module had registered, whatever
	// its namespace (permissions, settings keys, notification and job types,
	// catalogue namespaces, help keys, …), so module:purge can remove rows
	// stored under names outside "<key>.". Sorted; nil when none were recorded.
	Names []string
	// Leftover marks what an earlier version of an installed module left
	// behind: tables, migrations and names the re-added version no longer
	// registers. Such a record coexists with the installed module.
	Leftover bool
}

var retiredTablePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// RetiredTables registers retained data of removed modules. It is called once
// by the composition root (bootstrap/retired.go mirrors the lock's "retired"
// entry) before providers register; it is not a module contribution.
func (r *Registry) RetiredTables(items ...RetiredModule) {
	if r.finalized {
		panic("retired table registration after Finalize")
	}
	if r.runtimeDone {
		r.errors = append(r.errors, fmt.Errorf("retired table registration after runtime freeze"))
		return
	}
	for _, item := range items {
		item.Tables = RetiredNames{Landlord: slices.Clone(item.Tables.Landlord), Tenant: slices.Clone(item.Tables.Tenant)}
		item.Migrations = RetiredNames{Landlord: slices.Clone(item.Migrations.Landlord), Tenant: slices.Clone(item.Migrations.Tenant)}
		item.Names = slices.Clone(item.Names)
		r.retired = append(r.retired, item)
	}
}

// PurgedTables records tenant tables module:purge removed
// (bootstrap/retired.go, from the lock's "purged" entry). No store holds
// them any more, but a backup taken before the purge still lists them:
// Tenancy lets restore accept such an archive and skip those tables.
func (r *Registry) PurgedTables(names ...string) {
	if r.finalized {
		panic("purged table registration after Finalize")
	}
	r.purged = append(r.purged, names...)
}

// PurgedTenantTables lists the purged tenant tables in registration order.
func (r *Registry) PurgedTenantTables() ([]string, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return slices.Clone(r.purged), nil
}

// RetiredModuleList returns the retired modules in registration order.
func (r *Registry) RetiredModuleList() ([]RetiredModule, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	out := make([]RetiredModule, len(r.retired))
	for i, item := range r.retired {
		item.Tables = RetiredNames{Landlord: slices.Clone(item.Tables.Landlord), Tenant: slices.Clone(item.Tables.Tenant)}
		item.Migrations = RetiredNames{Landlord: slices.Clone(item.Migrations.Landlord), Tenant: slices.Clone(item.Migrations.Tenant)}
		item.Names = slices.Clone(item.Names)
		out[i] = item
	}
	return out, nil
}

// RetiredTenantTables lists every retired tenant table, parents first within
// each module, in registration order.
func (r *Registry) RetiredTenantTables() ([]string, error) {
	retired, err := r.RetiredModuleList()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, item := range retired {
		names = append(names, item.Tables.Tenant...)
	}
	return names, nil
}

// RetiredLandlordTables lists every retired landlord table in registration order.
func (r *Registry) RetiredLandlordTables() ([]string, error) {
	retired, err := r.RetiredModuleList()
	if err != nil {
		return nil, err
	}
	var names []string
	for _, item := range retired {
		names = append(names, item.Tables.Landlord...)
	}
	return names, nil
}

// validateRetired refuses a retired record that an installed module or
// another retired record contradicts. Retired names are facts recorded at
// removal, so the owner-prefix rule for new registrations does not apply.
func (r *Registry) validateRetired(landlord map[string]string) error {
	keys := map[string]bool{}
	tables := map[string]string{}
	active := map[string]string{}
	var problems []error
	for _, e := range r.tenants {
		for _, table := range e.value.Tables {
			active[table.Name] = e.owner
		}
	}
	for _, item := range r.retired {
		if err := ValidateKey(item.Key); err != nil {
			problems = append(problems, fmt.Errorf("retired module: %w", err))
		}
		if Base(item.Key) {
			problems = append(problems, fmt.Errorf("retired module %q is a base module: base modules are never removed or retired", item.Key))
		}
		if keys[item.Key] {
			problems = append(problems, fmt.Errorf("retired module %q is recorded twice", item.Key))
		}
		keys[item.Key] = true
		if _, installed := r.owners[item.Key]; installed && !item.Leftover {
			problems = append(problems, fmt.Errorf("retired module %q is also installed", item.Key))
		}
		for _, list := range [][]string{item.Tables.Landlord, item.Tables.Tenant} {
			for _, table := range list {
				if !retiredTablePattern.MatchString(table) {
					problems = append(problems, fmt.Errorf("retired module %q records invalid table %q", item.Key, table))
				}
				if previous, exists := tables[table]; exists {
					problems = append(problems, fmt.Errorf("retired table %q is recorded by %s and %s", table, previous, item.Key))
				} else {
					tables[table] = item.Key
				}
				if owner, exists := active[table]; exists {
					problems = append(problems, fmt.Errorf("retired table %q of %s is a tenant table registered by %s", table, item.Key, owner))
				}
				if owner, exists := landlord[table]; exists {
					problems = append(problems, fmt.Errorf("retired table %q of %s is a landlord table owned by %s", table, item.Key, owner))
				}
			}
		}
		for _, list := range [][]string{item.Migrations.Landlord, item.Migrations.Tenant} {
			seen := map[string]bool{}
			for _, signature := range list {
				if signature == "" || seen[signature] {
					problems = append(problems, fmt.Errorf("retired module %q records an empty or repeated migration %q", item.Key, signature))
				}
				seen[signature] = true
			}
		}
		seen := map[string]bool{}
		for _, name := range item.Names {
			if name == "" || strings.TrimSpace(name) != name || seen[name] {
				problems = append(problems, fmt.Errorf("retired module %q records an empty or repeated registry name %q", item.Key, name))
			}
			seen[name] = true
		}
	}
	// A purged table is gone: it cannot also be retained or registered. An
	// installed module that re-adds it must first have the record removed.
	purged := map[string]bool{}
	for _, table := range r.purged {
		if !retiredTablePattern.MatchString(table) || purged[table] {
			problems = append(problems, fmt.Errorf("invalid or repeated purged table %q", table))
		}
		purged[table] = true
		if key, exists := tables[table]; exists {
			problems = append(problems, fmt.Errorf("purged table %q is still recorded as retired by %s", table, key))
		}
		if owner, exists := active[table]; exists {
			problems = append(problems, fmt.Errorf("purged table %q is a tenant table registered by %s", table, owner))
		}
		if owner, exists := landlord[table]; exists {
			problems = append(problems, fmt.Errorf("purged table %q is a landlord table owned by %s", table, owner))
		}
	}
	return errors.Join(problems...)
}
