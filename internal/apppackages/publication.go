package apppackages

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"

	"github.com/gorazana/core/internal/packageownership"
)

// publishPackage is the single writable publication path for package updates
// and Core upgrades. A source transaction owns every path changed here.
func publishPackage(root string, tx *transaction, pkg Package, old packageownership.Record, installed bool, group string, targetPlan []targetFile) (packageownership.Record, error) {
	key := pkg.Manifest.Key
	relative := publication(group, key)
	target := filepath.Join(root, filepath.FromSlash(relative))
	if pathsOverlap(pkg.Dir, target) {
		return packageownership.Record{}, fmt.Errorf("%s source overlaps its app publication %s; use a separate package checkout", key, relative)
	}
	if err := tx.Watch(relative); err != nil {
		return packageownership.Record{}, err
	}
	if installed {
		hashes, err := hashTree(target)
		if err != nil {
			return packageownership.Record{}, err
		}
		if !maps.Equal(hashes, old.Files) {
			return packageownership.Record{}, fmt.Errorf("%s has local edits; publication was preserved", key)
		}
		if err := os.RemoveAll(target); err != nil {
			return packageownership.Record{}, err
		}
	} else if _, err := os.Lstat(target); err == nil {
		return packageownership.Record{}, fmt.Errorf("%s already exists without package ownership; its files were preserved", relative)
	} else if !os.IsNotExist(err) {
		return packageownership.Record{}, err
	}
	if err := copyTree(pkg.Dir, target); err != nil {
		return packageownership.Record{}, fmt.Errorf("publish %s: %w", key, err)
	}
	sourceFiles, err := hashTree(target)
	if err != nil {
		return packageownership.Record{}, err
	}
	targetFiles, err := applyTargetFiles(root, tx, old.TargetFiles, targetPlan)
	if err != nil {
		return packageownership.Record{}, fmt.Errorf("publish %s target: %w", key, err)
	}
	return packageownership.Record{ModulePath: pkg.ModulePath, Version: pkg.Version, Name: pkg.Name, Group: group, Files: map[string]string{}, SourceFiles: sourceFiles, TargetFiles: targetFiles}, nil
}
