package module

import "slices"

// RegisteredNames lists every registry name an owner registered, whatever
// its namespace: the names OwnedNames gives module:purge (settings, job and
// notification types, scheduled tasks, file policies, features, sequences,
// grandfathered names), plus landlord and tenant permissions, audit types,
// catalogue namespaces, search kinds and help task, guide and article keys.
// module:remove records them in the lock's retired entry (owner decision
// P4), so nothing the module stored under any of its names is left behind
// once it is purged. Sorted and without repeats.
func (r *Registry) RegisteredNames(owner string) ([]string, error) {
	names, err := r.OwnedNames(owner)
	if err != nil {
		return nil, err
	}
	for _, e := range r.permissions {
		if e.owner == owner {
			names = append(names, e.value.Name)
		}
	}
	for _, e := range r.tenantPermissions {
		if e.owner == owner {
			names = append(names, e.value.Name)
		}
	}
	for _, e := range r.auditTypes {
		if e.owner == owner {
			names = append(names, e.value.Type)
		}
	}
	for _, e := range r.catalogues {
		if e.owner == owner {
			names = append(names, e.value.Namespace)
		}
	}
	for _, e := range r.searchProviders {
		if e.owner == owner {
			names = append(names, e.value.Kind)
		}
	}
	for _, e := range r.help {
		if e.owner != owner {
			continue
		}
		for _, task := range e.value.Tasks {
			names = append(names, task.Key)
		}
		for _, guide := range e.value.Guides {
			names = append(names, guide.Key)
		}
		for _, article := range e.value.Articles {
			names = append(names, article.Key)
		}
	}
	out := slices.DeleteFunc(names, func(name string) bool { return name == "" })
	slices.Sort(out)
	return slices.Compact(out), nil
}
