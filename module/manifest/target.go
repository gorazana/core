package manifest

import (
	"fmt"
	"regexp"
	"strings"
)

type target struct {
	Files []targetFile `json:"files,omitzero"`
	Modes []targetMode `json:"modes" unique:"Name"`
}

type targetFile struct {
	Source      string `json:"source" check:"target-source"`
	Destination string `json:"destination" check:"target-destination"`
	Template    bool   `json:"template,omitempty"`
	Executable  bool   `json:"executable,omitempty"`
}

type targetMode struct {
	Name         string   `json:"name" check:"target-mode"`
	Capabilities []string `json:"capabilities" items:"target-capability" unique:"true"`
}

var targetCapabilityCheck = regexp.MustCompile(`^(store\.local|store\.remote|app\.embedded|background|sync|device)$`)

// Applied alongside pathPattern, this preserves the additive publication roots
// and rejects hidden destination components. Sources may use hidden stubs.
const targetDestinationPattern = `^(?!\.)(?![\s\S]*/\.)(?:(?:cmd|config|internal|build|docs)/[\s\S]+|NATIVE\.md|wails\.json|Taskfile\.(?:[^/]*\.)?yml)$`

func validateTarget(m Manifest) []error {
	if m.Target == nil {
		if m.Kind == "target" {
			return []error{fmt.Errorf("manifest.target is required for kind target")}
		}
		return nil
	}
	var problems []error
	if m.Kind != "target" {
		problems = append(problems, fmt.Errorf("manifest.target requires kind target"))
	}
	if len(m.Target.Modes) == 0 {
		problems = append(problems, fmt.Errorf("manifest.target.modes must contain at least one mode"))
	}
	if len(m.Target.Files) > 512 {
		problems = append(problems, fmt.Errorf("manifest.target.files must contain at most 512 files"))
	}
	// Visit destinations in declaration order so independent failures always
	// produce the same diagnostics, including case-insensitive path collisions.
	seen := make([]string, 0, len(m.Target.Files))
	for i, file := range m.Target.Files {
		name := strings.ToLower(file.Destination)
		for _, previous := range seen {
			if previous == name || strings.HasPrefix(previous, name+"/") || strings.HasPrefix(name, previous+"/") {
				problems = append(problems, fmt.Errorf("manifest.target.files[%d].destination overlaps %q", i, previous))
				break
			}
		}
		seen = append(seen, name)
	}
	return problems
}

// CheckTargetDestination reports whether name is a valid target file destination.
// It applies the same additive application-path rule as Validate.
func CheckTargetDestination(name string) error {
	if err := validateString(name, "path"); err != nil {
		return err
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") {
			return fmt.Errorf("must not contain hidden path components")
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
	return fmt.Errorf("must be an additive target application file")
}
