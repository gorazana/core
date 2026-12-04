package catalogue

import (
	"slices"

	"github.com/gorazana/core/module/manifest"
)

// WithRemoved combines the installed version's declared storage and observed
// contributions with any earlier history. Current table order is authoritative.
func (previous RetiredModule) WithRemoved(m manifest.Manifest, observed ObservedModule, date string) RetiredModule {
	names := mergeNames(observed.Names, previous.Names)
	slices.Sort(names)
	return RetiredModule{RemovedAt: date, Tables: mergeScoped(declaredStorage(m), previous.Tables),
		Migrations: mergeScoped(observed.Migrations, previous.Migrations), Names: names}
}

// UpdateLeftovers narrows a module's prior history against its installation.
// Before the new application can boot, a nil observation projects only table
// history. The transaction retains the complete old record to compute the
// final difference after capture, or restore it if capture fails.
func (lock Lock) UpdateLeftovers(m manifest.Manifest, observed *ObservedModule) {
	if prior, ok := lock.Retired[m.Key]; ok {
		prior.Tables = subtractScoped(prior.Tables, declaredStorage(m))
		if observed == nil {
			prior.Names = nil
			prior.Migrations = ScopedNames{Installation: []string{}, Tenant: []string{}}
		} else {
			prior.Migrations = subtractScoped(prior.Migrations, observed.Migrations)
			prior.Names = subtractNames(prior.Names, observed.Names)
		}
		prior.Leftover = true
		if len(prior.Tables.Installation)+len(prior.Tables.Tenant)+len(prior.Migrations.Installation)+len(prior.Migrations.Tenant)+len(prior.Names) == 0 {
			delete(lock.Retired, m.Key)
		} else {
			lock.Retired[m.Key] = prior
		}
	}
	if prior, ok := lock.Purged[m.Key]; ok {
		prior.Tables = subtractNames(prior.Tables, m.Storage.Scoped)
		if len(prior.Tables) == 0 {
			delete(lock.Purged, m.Key)
		} else {
			lock.Purged[m.Key] = prior
		}
	}
}

func declaredStorage(m manifest.Manifest) ScopedNames {
	return ScopedNames{Installation: append([]string{}, m.Storage.Installation...), Tenant: append([]string{}, m.Storage.Scoped...)}
}

func mergeNames(current, previous []string) []string {
	out := append([]string{}, current...)
	for _, name := range previous {
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}
func mergeScoped(current, previous ScopedNames) ScopedNames {
	return ScopedNames{Installation: mergeNames(current.Installation, previous.Installation), Tenant: mergeNames(current.Tenant, previous.Tenant)}
}
func subtractNames(previous, current []string) []string {
	out := []string{}
	for _, name := range previous {
		if !slices.Contains(current, name) {
			out = append(out, name)
		}
	}
	return out
}
func subtractScoped(previous, current ScopedNames) ScopedNames {
	return ScopedNames{Installation: subtractNames(previous.Installation, current.Installation), Tenant: subtractNames(previous.Tenant, current.Tenant)}
}
