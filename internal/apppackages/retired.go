package apppackages

import (
	"fmt"
	"maps"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module/manifest"
)

// Retire records manifest-owned tables and captured registrations without
// dropping data. An uncaptured entry must be observed before source mutation.
// It returns independent lock maps and the compiled retained-storage input.
func Retire(lock catalogue.Lock, manifests []manifest.Manifest, date string) (catalogue.Lock, []byte, error) {
	if err := lock.Validate(); err != nil {
		return lock, nil, err
	}
	next := lock
	next.Modules = maps.Clone(lock.Modules)
	next.Retired = maps.Clone(lock.Retired)
	if next.Retired == nil {
		next.Retired = map[string]catalogue.RetiredModule{}
	}
	for _, m := range manifests {
		if err := manifest.Validate(m); err != nil {
			return lock, nil, fmt.Errorf("module %q: %w", m.Key, err)
		}
		if m.Protected {
			return lock, nil, fmt.Errorf("%s is protected and cannot be removed", m.Key)
		}
		installed, ok := next.Modules[m.Key]
		if !ok {
			return lock, nil, fmt.Errorf("module %q is not installed", m.Key)
		}
		if installed.Observed == nil {
			return lock, nil, fmt.Errorf("module %q has no observed registrations; capture the still-installed application before removal", m.Key)
		}
		next.Retired[m.Key] = next.Retired[m.Key].WithRemoved(m, *installed.Observed, date)
		delete(next.Modules, m.Key)
	}
	source, err := catalogue.RenderRetired(next)
	if err != nil {
		return lock, nil, err
	}
	return next, source, nil
}

// Reactivate is called after the caller records the installed lock entry.
// Data absent from the new version remains a leftover; manifest storage and
// newly observed registrations stop being retired. No data is changed.
func Reactivate(lock catalogue.Lock, declaration manifest.Manifest) (catalogue.Lock, []byte, error) {
	if err := manifest.Validate(declaration); err != nil {
		return lock, nil, fmt.Errorf("module %q: %w", declaration.Key, err)
	}
	installed, ok := lock.Modules[declaration.Key]
	if !ok {
		return lock, nil, fmt.Errorf("module %q must be installed before reactivation", declaration.Key)
	}
	if installed.Observed == nil {
		return lock, nil, fmt.Errorf("module %q has no observed registrations; capture the installed application before reactivation", declaration.Key)
	}
	next := lock
	next.Modules = maps.Clone(lock.Modules)
	next.Retired = maps.Clone(lock.Retired)
	next.Purged = maps.Clone(lock.Purged)
	next.UpdateLeftovers(declaration, installed.Observed)
	source, err := catalogue.RenderRetired(next)
	if err != nil {
		return lock, nil, err
	}
	return next, source, nil
}
