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
// A caller managing Go module files may pin its validated environment and
// supply its process runner. Nil uses the normal child process.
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
				return nil, err
			}
		}
		if _, ok := result[key]; ok {
			return nil, fmt.Errorf("duplicate observation for module %q", key)
		}
		facts := Registrations{ObservedModule: ObservedModule{Names: []string{}, Migrations: ScopedNames{Landlord: []string{}, Tenant: []string{}}}, Seeders: slices.Clone(observation.Points["core.seeders"])}
		for point, keys := range observation.Points {
			if err := validateNamedLists(key, namedList{point, keys}, namedList{"point", []string{point}}); err != nil {
				return nil, err
			}
			switch point {
			case "core.migrations":
				facts.Migrations.Landlord = append(facts.Migrations.Landlord, keys...)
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
			return lock, fmt.Errorf("module %q has no installed lock entry", key)
		}
		observed, ok := observations[key]
		if !ok {
			return lock, fmt.Errorf("module %q is missing from the application observation", key)
		}
		entry.Observed = &observed.ObservedModule
		next.Modules[key] = entry
	}
	return next, nil
}
