package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/subosito/gotenv"
)

// Registration drift is diagnostic evidence. It never updates the captured
// lock or turns a changed provider selection into a boot failure.
func reportObservedDrift(ctx context.Context, root string, out io.Writer, observe func(context.Context, string, func(*exec.Cmd) error) (map[string]catalogue.Registrations, error)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	report := func(message string) error {
		_, err := fmt.Fprintln(out, message)
		return err
	}
	nonProduction, err := doctorNonProduction(root)
	if err != nil {
		return report("Module registrations: unavailable (environment input could not be read; values are omitted).")
	}
	if !nonProduction {
		return report("Module registrations: comparison skipped in production.")
	}
	raw, err := doctorMetadataFile(root, "modules.lock.json")
	if err != nil {
		return report("Module registrations: unavailable (modules.lock.json could not be read).")
	}
	lock, err := catalogue.DecodeLock(bytes.NewReader(raw))
	if err != nil {
		return report("Module registrations: unavailable (modules.lock.json is invalid).")
	}
	live, err := observe(ctx, root, nil)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		// A process or injected runner may include configuration in its error.
		return report("Module registrations: unavailable (the isolated observation failed; child output is omitted).")
	}
	var differences strings.Builder
	for _, key := range slices.Sorted(maps.Keys(lock.Modules)) {
		captured := lock.Modules[key].Observed
		if captured == nil {
			fmt.Fprintf(&differences, "  %s: no recorded observation; capture is required during install or upgrade.\n", key)
			continue
		}
		current, present := live[key]
		if !present {
			fmt.Fprintf(&differences, "  %s: missing from the live registry.\n", key)
			continue
		}
		for _, change := range []struct {
			label         string
			before, after []string
		}{
			{"names", sortedObservationNames(captured.Names), sortedObservationNames(current.Names)},
			{"installation migrations", captured.Migrations.Installation, current.Migrations.Installation},
			{"scoped migrations", captured.Migrations.Tenant, current.Migrations.Tenant},
		} {
			if !slices.Equal(change.before, change.after) {
				fmt.Fprintf(&differences, "  %s: %s changed: %v -> %v\n", key, change.label, change.before, change.after)
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(live)) {
		if _, installed := lock.Modules[key]; !installed && key != "core" {
			fmt.Fprintf(&differences, "  %s: live module has no installed lock entry.\n", key)
		}
	}
	if differences.Len() == 0 {
		return report("Module registrations match the captured lock observations.")
	}
	_, err = fmt.Fprintf(out, "Module registration differences (report only):\n%s", differences.String())
	return err
}

func sortedObservationNames(names []string) []string {
	ordered := slices.Clone(names)
	slices.Sort(ordered)
	return ordered
}

func doctorNonProduction(root string) (bool, error) {
	value, supplied := os.LookupEnv("APP_ENV")
	if !supplied {
		raw, err := doctorMetadataFile(root, ".env")
		if os.IsNotExist(err) {
			return false, nil // The generated app defaults to production.
		}
		if err != nil {
			return false, err
		}
		values, err := gotenv.StrictParse(bytes.NewReader(raw))
		if err != nil {
			return false, fmt.Errorf("environment input is invalid")
		}
		value = values["APP_ENV"]
	}
	value = strings.TrimSpace(value)
	return value != "" && !strings.EqualFold(value, "production"), nil
}

func doctorMetadataFile(root, name string) ([]byte, error) {
	info, err := os.Lstat(filepath.Join(root, name))
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("diagnostic metadata must be a regular file")
	}
	directory, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	return directory.ReadFile(name)
}
