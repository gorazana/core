package apppackages

import (
	"errors"
	"github.com/gorazana/core/internal/privateaccess"
	"golang.org/x/mod/modfile"
	"os"
	"path/filepath"
	"strings"
)

// PrivateDownloads selects remote Gorazana references for an access check.
// Locally replaced checkouts and third-party modules use their own resolution.
func PrivateDownloads(dir string, inputs []string) ([]string, error) {
	var mod *modfile.File
	if dir != "" {
		path := filepath.Join(dir, "go.mod")
		data, err := os.ReadFile(path)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if err == nil {
			mod, err = modfile.Parse(path, data, nil)
			if err != nil {
				return nil, err
			}
		}
	}
	var remote []string
	for _, input := range inputs {
		spec, err := parseSpec(input)
		if err != nil {
			return nil, err
		}
		if !strings.HasPrefix(spec.Path, privateaccess.Org) {
			continue
		}
		local := false
		if mod != nil {
			for _, r := range mod.Replace {
				if r.Old.Path == spec.Path && r.New.Version == "" && (r.Old.Version == "" || r.Old.Version == spec.Query) {
					local = true
					break
				}
			}
		}
		if !local {
			remote = append(remote, spec.Path+"@"+spec.Query)
		}
	}
	return remote, nil
}
