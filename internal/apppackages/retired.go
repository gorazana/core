package apppackages

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module"
)

// RenderRetired preserves the existing lock contract while generating imports
// for an application that consumes the extracted core as a Go module.
func RenderRetired(lock catalogue.Lock) ([]byte, error) {
	source, err := catalogue.RenderRetired(lock)
	if err != nil {
		return nil, err
	}
	return bytes.ReplaceAll(source, []byte(strconv.Quote(lock.ModulePath+"/core/module")), []byte(strconv.Quote("github.com/gorazana/core/module"))), nil
}

// Retire records validated package manifests without dropping any data.
// It returns independent lock maps and the compiled retained-data registry.
// Existing protected base-module policy applies to this command as well.
func Retire(lock catalogue.Lock, manifests []catalogue.Manifest, date string) (catalogue.Lock, []byte, error) {
	next := lock
	next.Modules = maps.Clone(lock.Modules)
	next.Retired = maps.Clone(lock.Retired)
	if next.Retired == nil {
		next.Retired = map[string]catalogue.RetiredModule{}
	}
	for _, m := range manifests {
		if module.Base(m.Key) {
			return lock, nil, fmt.Errorf("%s is a protected base module and cannot be removed", m.Key)
		}
		if _, ok := next.Modules[m.Key]; !ok {
			return lock, nil, fmt.Errorf("module %q is not installed", m.Key)
		}
		// LegacyNames grants namespace exceptions; it is not proof that each
		// exception was registered. Retired names later authorize data purges.
		// Refuse ambiguous history instead of recording an unowned name or
		// silently forgetting an actual legacy registration we cannot inspect.
		declared := concreteManifestNames(m)
		for _, legacy := range m.LegacyNames {
			if legacy == "" || !slices.Contains(declared, legacy) {
				return lock, nil, fmt.Errorf("module %s has legacy name %q without a concrete declared registry name; automatic removal cannot prove its ownership", m.Key, legacy)
			}
		}
		record := catalogue.RetiredModule{
			RemovedAt: date, Tables: cloneScoped(m.Tables), Migrations: cloneScoped(m.Migrations), Names: manifestNames(m),
		}
		if previous, ok := next.Retired[m.Key]; ok {
			record.Tables = mergeScoped(record.Tables, previous.Tables)
			record.Migrations = mergeScoped(record.Migrations, previous.Migrations)
			record.Names = mergeNames(record.Names, previous.Names)
			slices.Sort(record.Names)
		}
		next.Retired[m.Key] = record
		delete(next.Modules, m.Key)
	}
	source, err := RenderRetired(next)
	if err != nil {
		return lock, nil, err
	}
	return next, source, nil
}

// Reactivate is called after the caller records the installed lock entry.
// Data absent from the new version remains a leftover; restored declarations
// stop being retired. No table, migration, or persisted row is changed.
func Reactivate(lock catalogue.Lock, manifest catalogue.Manifest) (catalogue.Lock, []byte, error) {
	if _, ok := lock.Modules[manifest.Key]; !ok {
		return lock, nil, fmt.Errorf("module %q must be installed before reactivation", manifest.Key)
	}
	next := lock
	next.Modules = maps.Clone(lock.Modules)
	next.Retired = maps.Clone(lock.Retired)
	if prior, ok := next.Retired[manifest.Key]; ok {
		prior.Tables = subtractScoped(prior.Tables, manifest.Tables)
		prior.Migrations = subtractScoped(prior.Migrations, manifest.Migrations)
		prior.Names = subtractNames(prior.Names, manifestNames(manifest))
		prior.Leftover = true
		if len(prior.Tables.Landlord)+len(prior.Tables.Tenant)+len(prior.Migrations.Landlord)+len(prior.Migrations.Tenant)+len(prior.Names) == 0 {
			delete(next.Retired, manifest.Key)
		} else {
			next.Retired[manifest.Key] = prior
		}
	}
	next.Purged = maps.Clone(lock.Purged)
	if prior, ok := next.Purged[manifest.Key]; ok {
		prior.Tables = subtractNames(prior.Tables, manifest.Tables.Tenant)
		if len(prior.Tables) == 0 {
			delete(next.Purged, manifest.Key)
		} else {
			next.Purged[manifest.Key] = prior
		}
	}
	source, err := RenderRetired(next)
	if err != nil {
		return lock, nil, err
	}
	return next, source, nil
}

func manifestNames(m catalogue.Manifest) []string {
	// Reactivation conservatively protects even an unmatched legacy exception
	// from a future leftover purge, matching the existing module lifecycle.
	names := append(concreteManifestNames(m), m.LegacyNames...)
	names = slices.DeleteFunc(names, func(s string) bool { return s == "" })
	slices.Sort(names)
	return slices.Compact(names)
}

func concreteManifestNames(m catalogue.Manifest) []string {
	names := []string{m.Catalogue}
	for _, values := range [][]string{m.Settings, m.Permissions, m.Launcher, m.Registries.JobTypes, m.Registries.AuditTypes, m.Registries.Features, m.Registries.ScheduledTasks, m.Registries.Sequences} {
		names = append(names, values...)
	}
	return names
}
func cloneScoped(names catalogue.ScopedNames) catalogue.ScopedNames {
	return catalogue.ScopedNames{Landlord: append([]string{}, names.Landlord...), Tenant: append([]string{}, names.Tenant...)}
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
func mergeScoped(current, previous catalogue.ScopedNames) catalogue.ScopedNames {
	return catalogue.ScopedNames{Landlord: mergeNames(current.Landlord, previous.Landlord), Tenant: mergeNames(current.Tenant, previous.Tenant)}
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
func subtractScoped(previous, current catalogue.ScopedNames) catalogue.ScopedNames {
	return catalogue.ScopedNames{Landlord: subtractNames(previous.Landlord, current.Landlord), Tenant: subtractNames(previous.Tenant, current.Tenant)}
}
