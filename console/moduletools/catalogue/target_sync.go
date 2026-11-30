package catalogue

import (
	"fmt"
	"io/fs"
	"regexp"
	"strings"
	"unicode"

	"github.com/gorazana/core/module"
)

type Target = module.TargetMetadata
type TargetFile = module.TargetFileMetadata
type Sync = module.SyncMetadata
type SyncEntity = module.SyncEntityMetadata

func relativeTargetPath(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, `\:`) && strings.IndexFunc(name, unicode.IsControl) < 0
}

// ValidateTargetDestination limits target publication to additive application
// locations. Core composition, dependencies, environment and runtime data are
// managed separately and cannot be claimed by a package template.
func ValidateTargetDestination(name string) error {
	if !relativeTargetPath(name) {
		return fmt.Errorf("target destination %q must be a clean relative file path", name)
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") {
			return fmt.Errorf("target destination %q cannot contain hidden path components", name)
		}
	}
	first, rest, nested := strings.Cut(name, "/")
	if nested && rest != "" {
		switch first {
		case "cmd", "config", "internal", "build", "docs":
			return nil
		}
	}
	if !nested && (name == "NATIVE.md" || name == "wails.json" || strings.HasPrefix(name, "Taskfile.") && strings.HasSuffix(name, ".yml")) {
		return nil
	}
	return fmt.Errorf("target destination %q is not an additive target application file", name)
}

func ValidateTarget(kind string, target Target) error {
	if target.Files != nil && kind != "target" {
		return fmt.Errorf("manifest.target requires kind target")
	}
	if len(target.Files) > 512 {
		return fmt.Errorf("manifest.target has too many files")
	}
	seen := map[string]bool{}
	for _, file := range target.Files {
		if !relativeTargetPath(file.Source) {
			return fmt.Errorf("manifest.target source %q must be a clean relative file path", file.Source)
		}
		if err := ValidateTargetDestination(file.Destination); err != nil {
			return err
		}
		name := strings.ToLower(file.Destination)
		for previous := range seen {
			if previous == name || strings.HasPrefix(previous, name+"/") || strings.HasPrefix(name, previous+"/") {
				return fmt.Errorf("manifest.target has overlapping destinations %q and %q", previous, file.Destination)
			}
		}
		seen[name] = true
	}
	return nil
}

var syncEntityKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)
var syncFieldName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func validateSync(sync Sync) error {
	seen := map[string]bool{}
	for _, entity := range sync.Entities {
		if !syncEntityKey.MatchString(entity.Key) || seen[entity.Key] {
			return fmt.Errorf("manifest.sync has an invalid or repeated entity %q", entity.Key)
		}
		seen[entity.Key] = true
		if !syncFieldName.MatchString(entity.IDField) || !syncFieldName.MatchString(entity.RevisionField) || entity.IDField == entity.RevisionField {
			return fmt.Errorf("manifest.sync entity %s requires distinct ID and revision field names", entity.Key)
		}
		switch entity.ConflictPolicy {
		case "server_wins", "last_write_wins", "manual":
		default:
			return fmt.Errorf("manifest.sync entity %s has unsupported conflict policy %q", entity.Key, entity.ConflictPolicy)
		}
	}
	return nil
}
