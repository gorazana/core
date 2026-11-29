package module

import (
	"fmt"
	"slices"

	corecontracts "github.com/gorazana/core/contracts"
)

// PurgeHandler is a registered ModulePurger with the module that owns it.
type PurgeHandler struct {
	Owner string
	corecontracts.ModulePurger
}

// PurgeHandlers declares what an owner removes for module:purge when another
// module's data is purged: the rows it keeps about that module. Keys are
// "<owner>.<what>" and unique.
func (r *Registry) PurgeHandlers(owner string, purgers ...corecontracts.ModulePurger) {
	if !checkBatch(r, "purge handler", owner, purgers, func(v corecontracts.ModulePurger) string { return v.Key }, true) {
		return
	}
	for _, p := range purgers {
		if !auditTypePattern.MatchString(p.Key) || p.Label == "" || (p.Landlord == nil && p.Tenant == nil) {
			r.errors = append(r.errors, fmt.Errorf("invalid purge handler %q from %s", p.Key, owner))
			return
		}
		for _, existing := range r.purgers {
			if existing.value.Key == p.Key {
				r.errors = append(r.errors, fmt.Errorf("duplicate purge handler %q from %s", p.Key, owner))
				return
			}
		}
	}
	appendItems(r, &r.purgers, owner, 0, purgers)
}

// PurgeHandlerList returns the registered purge handlers in owner order.
func (r *Registry) PurgeHandlerList() ([]PurgeHandler, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	entries := orderedEntries(r, r.purgers)
	out := make([]PurgeHandler, 0, len(entries))
	for _, e := range entries {
		out = append(out, PurgeHandler{Owner: e.owner, ModulePurger: e.value})
	}
	return out, nil
}

// OwnedNames lists the registry names an installed module declares: its
// settings, job types, scheduled tasks, notification types, file policies,
// features, sequences and its reviewed legacy names. module:purge passes
// them to purge handlers so a name outside the "<key>." namespace is still
// recognised as the module's.
func (r *Registry) OwnedNames(owner string) ([]string, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	var names []string
	for _, e := range r.settings {
		if e.owner == owner {
			names = append(names, e.value.Key)
		}
	}
	for _, e := range r.jobTypes {
		if e.owner == owner {
			names = append(names, e.value.Type)
		}
	}
	for _, e := range r.scheduledTasks {
		if e.owner == owner {
			names = append(names, e.value.Key)
		}
	}
	for _, e := range r.noticeTypes {
		if e.owner == owner {
			names = append(names, e.value.Key)
		}
	}
	for _, e := range r.filePolicies {
		if e.owner == owner {
			names = append(names, e.value.Owner)
		}
	}
	for _, e := range r.features {
		if e.owner == owner {
			names = append(names, e.value.Key)
		}
	}
	for _, e := range r.sequences {
		if e.owner == owner {
			names = append(names, e.value.Key)
		}
	}
	names = append(names, r.descriptors[owner].Metadata.LegacyNames...)
	slices.Sort(names)
	return slices.Compact(names), nil
}
