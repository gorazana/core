package console

import (
	"slices"
	"strings"
	"testing"
)

func TestModuleAddOnlyExposesExplicitSelectionFlags(t *testing.T) {
	command := &ModuleAdd{}
	flags := []string{}
	for _, flag := range command.Extend().Flags {
		flags = append(flags, flagName(flag))
	}
	if slices.Contains(flags, "with-enhancements") {
		t.Fatal("module:add still offers automatic provider acquisition")
	}
	for _, name := range []string{"from", "group", "profile", "variant", "accept-profile", "apply", "migrate"} {
		if !slices.Contains(flags, name) {
			t.Errorf("unrelated explicit operation flag %q was lost", name)
		}
	}
	if !strings.Contains(command.Description(), "explicitly") {
		t.Fatalf("help does not describe explicit selection: %s", command.Description())
	}
}
