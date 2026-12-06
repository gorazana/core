package testbench

import (
	"fmt"
	"io"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module/manifest"
)

// Only explicitly named checkouts are read. A capability name is an interface,
// never a package path or permission to search sibling directories or caches.
func readRequestedSources(dirs []string) ([]packageSource, error) {
	sources := make([]packageSource, 0, len(dirs))
	for _, dir := range dirs {
		source, err := readPackageSource(dir)
		if err != nil {
			return nil, err
		}
		sources = append(sources, source)
	}
	selected, _, err := mergeSourceSelection(nil, sources)
	return selected, err
}

// The explicit Modules list owns composition order. Requested replacements
// keep that position; new checkouts are appended in command order. Runtime
// provider ordering and capability validation belong to the shared registry.
func mergeSourceSelection(active, requested []packageSource) (selected, ordered []packageSource, err error) {
	activeByKey, requestedByKey := map[string]packageSource{}, map[string]packageSource{}
	byModule := map[string]string{}
	for _, source := range active {
		if _, exists := activeByKey[source.Key]; exists {
			return nil, nil, fmt.Errorf("module key %q is active more than once", source.Key)
		}
		if previous, exists := byModule[source.mod]; exists {
			return nil, nil, fmt.Errorf("the Go module %q declares both %q and %q", source.mod, previous, source.Key)
		}
		activeByKey[source.Key], byModule[source.mod] = source, source.Key
	}
	for _, source := range requested {
		if previous, exists := requestedByKey[source.Key]; exists {
			if previous.dir != source.dir || previous.mod != source.mod {
				return nil, nil, fmt.Errorf("module key %q was selected from two checkouts", source.Key)
			}
			continue
		}
		if previous, exists := activeByKey[source.Key]; exists && previous.mod != source.mod {
			return nil, nil, fmt.Errorf("module key %q already belongs to %s", source.Key, previous.mod)
		}
		if previous, exists := byModule[source.mod]; exists && previous != source.Key {
			return nil, nil, fmt.Errorf("the Go module %q declares both %q and %q", source.mod, previous, source.Key)
		}
		requestedByKey[source.Key], byModule[source.mod] = source, source.Key
		selected = append(selected, source)
	}
	for _, source := range active {
		if replacement, exists := requestedByKey[source.Key]; exists {
			source = replacement
		}
		ordered = append(ordered, source)
	}
	for _, source := range selected {
		if _, exists := activeByKey[source.Key]; !exists {
			ordered = append(ordered, source)
		}
	}
	return selected, ordered, nil
}

func checkSourceSelection(core manifest.Manifest, sources []packageSource, output io.Writer) error {
	declarations := make([]manifest.Manifest, 1, len(sources)+1)
	declarations[0] = core
	for _, source := range sources {
		declarations = append(declarations, source.Manifest)
	}
	var blocking []string
	for _, diagnostic := range catalogue.CheckManifests(declarations, catalogue.ManifestCheckOptions{}) {
		message := strings.TrimSpace(diagnostic.Code + " " + diagnostic.Module + ": " + diagnostic.Message)
		if diagnostic.Code == "core.capability.ambiguous" {
			if _, err := fmt.Fprintln(output, "Advice: "+message); err != nil {
				return err
			}
			continue
		}
		blocking = append(blocking, message)
	}
	if len(blocking) != 0 {
		return fmt.Errorf("package preflight failed:\n%s", strings.Join(blocking, "\n"))
	}
	return nil
}
