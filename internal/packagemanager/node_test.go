package packagemanager

import "testing"

func TestSupportedNodeIsAMinimum(t *testing.T) {
	for value, want := range map[string]bool{
		"v22.0.0":   true,
		"v22.23.5":  true,
		"v24.1.0\n": true,
		"v25.0.0":   true,
		"v20.19.0":  false,
		"v21.7.3":   false,
		"22.12.0":   false,
		"":          false,
	} {
		if got := SupportedNode(value, MinimumNode); got != want {
			t.Errorf("SupportedNode(%q) = %v, want %v", value, got, want)
		}
	}
	if SupportedNode("v22.11.0", "v22.12.0") || !SupportedNode("v24.0.0", "v22.12.0") {
		t.Error("a stricter kit minimum must still accept newer majors and reject older releases")
	}
}
