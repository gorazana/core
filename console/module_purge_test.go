package console

import (
	"slices"
	"testing"
)

func TestAcceptedStoresParsesTheOperatorsList(t *testing.T) {
	for value, want := range map[string][]string{
		"":                      nil,
		" ":                     nil,
		",,":                    nil,
		"tenant_a":              {"tenant_a"},
		"tenant_a,tenant_b":     {"tenant_a", "tenant_b"},
		" tenant_a , tenant_b ": {"tenant_a", "tenant_b"},
		"tenant_a,,tenant_b,":   {"tenant_a", "tenant_b"},
	} {
		if got := acceptedStores(value); !slices.Equal(got, want) {
			t.Errorf("acceptedStores(%q) = %v, want %v", value, got, want)
		}
	}
}
