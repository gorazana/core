package testbench

import (
	"fmt"
	"path/filepath"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/modulelayout"
)

// Placement is an application fact. The lock retains an installed group's
// spelling even when a checkout moved; a discovered source-only leaf grants no
// publication authority and does not create an ownership record.
func packagePlacement(app, key string, lock catalogue.Lock) (string, bool, error) {
	if previous, exists := lock.Modules[key]; exists {
		if previous.Origin != "linked" {
			return "", false, fmt.Errorf("modules.lock.json already records %s with different ownership", key)
		}
		return previous.Group, true, nil
	}
	dirs, err := modulelayout.Directories(app)
	if err != nil {
		return "", false, err
	}
	dir, installed := dirs[key]
	if !installed {
		return "", false, nil
	}
	parent := filepath.Dir(dir)
	if parent == filepath.Join(app, "modules") {
		return "", true, nil
	}
	return filepath.Base(parent), true, nil
}
