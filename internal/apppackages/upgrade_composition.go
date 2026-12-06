package apppackages

import (
	"bytes"
	"fmt"
	"path"
)

type UpgradeActivation struct{ Key, ModulePath, PackageName string }

// RebaseUpgradeComposition recognizes only the released generated composition
// plus its ordinary package activations. Custom source remains a three-way
// publication conflict rather than being overwritten by this reconstruction.
func RebaseUpgradeComposition(previous, current, incoming []byte, packages []UpgradeActivation) ([]byte, bool, error) {
	activations, err := ReadComposition(current)
	if err != nil {
		return nil, false, err
	}
	keys := map[string]UpgradeActivation{}
	for _, pkg := range packages {
		if pkg.ModulePath == "" || keys[pkg.ModulePath].Key != "" {
			return nil, false, fmt.Errorf("invalid or repeated upgrade activation")
		}
		keys[pkg.ModulePath] = pkg
	}
	if len(activations) != len(keys) {
		return nil, false, fmt.Errorf("bootstrap/modules.go and installed package identities disagree")
	}
	old, newSource := previous, incoming
	for _, activation := range activations {
		pkg, ok := keys[activation.ImportPath]
		if !ok {
			return nil, false, fmt.Errorf("bootstrap/modules.go contains unowned activation %s", activation.ImportPath)
		}
		name := pkg.PackageName
		if name == "" {
			name = path.Base(pkg.ModulePath)
		}
		old, err = registerCompositionVersion(old, pkg.ModulePath, pkg.Key, name, nil, false)
		if err != nil {
			return nil, false, err
		}
		newSource, err = Register(newSource, pkg.ModulePath, pkg.Key, name)
		if err != nil {
			return nil, false, err
		}
	}
	if !bytes.Equal(old, current) {
		return nil, false, nil
	}
	return newSource, true, nil
}
