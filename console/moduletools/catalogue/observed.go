package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"reflect"
	"slices"
	"unicode/utf8"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

// Registrations contains the persisted facts and the transient seeder signatures
// needed by module:add and module:update after verification.
type Registrations struct {
	ObservedModule
	Seeders []string
}

// ObserveLive boots a fresh isolated application with its configured provider
// selection and maps the registry's actual contributions into lock facts.
// Both the default child and a supplied process runner receive the same
// application-local, read-only Go build environment.
func ObserveLive(ctx context.Context, root string, run func(*exec.Cmd) error) (map[string]Registrations, error) {
	return describeLive(ctx, root, "registry observations", decodeObserved, run, "--observed")
}

func decodeObserved(r io.Reader) (map[string]Registrations, error) {
	input, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(input) {
		return nil, fmt.Errorf("observations must be valid UTF-8")
	}
	d := json.NewDecoder(bytes.NewReader(input))
	if err := validateJSONValue(d, reflect.TypeFor[[]module.Observation](), "observations", false); err != nil {
		return nil, err
	}
	var observations []module.Observation
	// Unmarshal also rejects any trailing JSON document.
	if err := json.Unmarshal(input, &observations); err != nil {
		return nil, err
	}
	return ObservedFacts(observations)
}

// ObservedFacts keeps migration registration order by realm. All other keyed
// points contribute to the sorted, unique set of names owned by each module.
func ObservedFacts(observations []module.Observation) (map[string]Registrations, error) {
	result := make(map[string]Registrations, len(observations))
	for _, observation := range observations {
		key := observation.Module
		if key != "core" {
			if err := manifest.CheckKey(key); err != nil {
				return nil, catalogueFailure(errs.Wrap(err, errs.Invalid, "core.module.observations_invalid"), "invalid observation module key")
			}
		}
		if _, ok := result[key]; ok {
			return nil, errs.New(errs.Invalid, "core.module.observations_invalid", fmt.Sprintf("duplicate observation for module %q", key))
		}
		facts := Registrations{ObservedModule: ObservedModule{Names: []string{}, Migrations: ScopedNames{Installation: []string{}, Tenant: []string{}}}, Seeders: slices.Clone(observation.Points["core.seeders"])}
		for point, keys := range observation.Points {
			if err := validateNamedLists(key, namedList{point, keys}, namedList{"point", []string{point}}); err != nil {
				return nil, catalogueFailure(errs.Wrap(err, errs.Invalid, "core.module.observations_invalid"), fmt.Sprintf("invalid contribution names observed for module %q", key))
			}
			switch point {
			case "core.migrations":
				facts.Migrations.Installation = append(facts.Migrations.Installation, keys...)
			case "core.migrations.scoped":
				facts.Migrations.Tenant = append(facts.Migrations.Tenant, keys...)
			default:
				facts.Names = append(facts.Names, keys...)
			}
		}
		slices.Sort(facts.Names)
		facts.Names = slices.Compact(facts.Names)
		result[key] = facts
	}
	return result, nil
}

// Capture records only requested installed modules and returns an independent
// module map. A missing observation leaves the original lock intact.
func (lock Lock) Capture(keys []string, observations map[string]Registrations) (Lock, error) {
	next := lock
	next.Modules = maps.Clone(lock.Modules)
	for _, key := range keys {
		entry, installed := next.Modules[key]
		if !installed {
			return lock, errs.New(errs.Invalid, "core.module.observation_missing", fmt.Sprintf("module %q has no installed lock entry", key))
		}
		observed, ok := observations[key]
		if !ok {
			return lock, errs.New(errs.Invalid, "core.module.observation_missing", fmt.Sprintf("module %q is missing from the application observation", key))
		}
		entry.Observed = &observed.ObservedModule
		next.Modules[key] = entry
	}
	return next, nil
}
