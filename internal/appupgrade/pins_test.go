package appupgrade

import (
	"strings"
	"testing"
)

func TestUpgradeFutureMinorCannotChangeRequiredToolchainPins(t *testing.T) {
	for _, test := range []struct{ name, goVersion, frameworkVersion, toolchain string }{
		{"Go", "1.26.12", "v1.18.0", ""},
		{"Goravel", "1.26.11", "v1.18.1", ""},
		{"toolchain directive", "1.26.11", "v1.18.0", "toolchain go1.26.12\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := setup(t)
			f.target.version = "v0.7.0"
			put(t, f.target.dir, "go.mod", "module "+corePath+"\ngo "+test.goVersion+"\n"+test.toolchain+"require "+framework+" "+test.frameworkVersion+"\n")
			before := get(t, f.root, "go.mod")
			err := f.invoke(t, f.target.version, false, nil)
			if err == nil || !strings.Contains(err.Error(), "Go 1.26.11") || !strings.Contains(err.Error(), "Goravel v1.18.0") {
				t.Fatalf("pin drift not explained: %v", err)
			}
			if len(f.commands) != 0 || get(t, f.root, "go.mod") != before {
				t.Fatal("pin drift changed the app")
			}
		})
	}
}
