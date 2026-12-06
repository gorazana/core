package testbench

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/mod/modfile"
)

// A bench checkout requires one unversioned local replacement. The caller
// independently checks the descriptor and publication leaf; directory discovery
// never selects a Go source.
func selectedCheckout(app, importPath string) (string, error) {
	name := filepath.Join(app, "go.mod")
	info, err := os.Lstat(name)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s must be a regular source file", name)
	}
	raw, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	f, err := modfile.Parse(name, raw, nil)
	if err != nil {
		return "", fmt.Errorf("inspect app go.mod: %w", err)
	}
	required := false
	for _, requirement := range f.Require {
		required = required || requirement.Mod.Path == importPath
	}
	if !required {
		return "", fmt.Errorf("%s is not required by the app; run testbench add first", importPath)
	}
	var replacements []*modfile.Replace
	for _, replacement := range f.Replace {
		if replacement.Old.Path == importPath {
			replacements = append(replacements, replacement)
		}
	}
	if len(replacements) != 1 || replacements[0].Old.Version != "" || replacements[0].New.Version != "" {
		return "", fmt.Errorf("%s needs one unversioned local Go replacement; run testbench add first", importPath)
	}
	target := replacements[0].New.Path
	if !filepath.IsAbs(target) {
		target = filepath.Join(app, target)
	}
	target, err = filepath.EvalSymlinks(target)
	if err != nil {
		return "", fmt.Errorf("resolve Go replacement for %s: %w", importPath, err)
	}
	info, err = os.Stat(target)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("the Go replacement for %s must select a checkout directory", importPath)
	}
	return target, nil
}
