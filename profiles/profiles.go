// Package profiles carries version-pinned app installation profiles with the CLI.
package profiles

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"

	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

//go:embed *.json
var definitions embed.FS

type Profile struct {
	Core     string   `json:"core"`
	Packages []string `json:"packages"`
}

func Load(name string) (Profile, error) {
	if !fs.ValidPath(name) || strings.Contains(name, "/") {
		return Profile{}, fmt.Errorf("invalid profile name %q", name)
	}
	raw, err := definitions.ReadFile(name + ".json")
	if err != nil {
		return Profile{}, fmt.Errorf("unknown profile %q", name)
	}
	var p Profile
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, err
	}
	if !exact(p.Core) || len(p.Packages) == 0 {
		return p, fmt.Errorf("profile %s needs an exact core version and packages", name)
	}
	seen := map[string]bool{}
	for _, spec := range p.Packages {
		path, v, found := strings.Cut(spec, "@")
		if !found || !exact(v) || module.Check(path, v) != nil || seen[path] {
			return p, fmt.Errorf("invalid or repeated package pin %q in profile %s", spec, name)
		}
		seen[path] = true
	}
	return p, nil
}

func exact(v string) bool { return semver.IsValid(v) && semver.Canonical(v) == v }
