package scaffold

import (
	"path/filepath"
	"testing"
)

func TestPlacementUsesExplicitPublicationInventory(t *testing.T) {
	root := t.TempDir()
	// No module directories exist here. The caller's composed publication map
	// is authoritative even when a checkout is not available during this call.
	directories := map[string]string{"core": filepath.Join(root, "core"), "orders": "modules/sales/orders"}
	for _, candidate := range [][2]string{{"orders", "stock"}, {"sales", "stock"}, {"inventory", "orders"}, {"inventory", ""}} {
		if err := placement(root, directories, candidate[0], candidate[1]); err == nil {
			t.Fatalf("accepted %s in group %q against explicit inventory", candidate[0], candidate[1])
		}
	}
	if err := placement(root, directories, "inventory", "s"); err != nil {
		t.Fatalf("valid placement beside composed module: %v", err)
	}
}

func TestPlacementRejectsInvalidPublicationInventory(t *testing.T) {
	root := t.TempDir()
	for name, directories := range map[string]map[string]string{
		"absent":            nil,
		"outside root":      {"orders": filepath.Join(root, "..", "orders")},
		"unclean":           {"orders": "modules/../orders"},
		"wrong key":         {"orders": "modules/sales/other"},
		"nested group":      {"orders": "modules/sales/nested/orders"},
		"invalid key":       {"a": "modules/a"},
		"reserved group":    {"orders": "modules/core/orders"},
		"key group overlap": {"orders": "modules/sales/orders", "sales": "modules/sales"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := placement(root, directories, "inventory", "stock"); err == nil {
				t.Fatal("invalid publication inventory accepted")
			}
		})
	}
}
