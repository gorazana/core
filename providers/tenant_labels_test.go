package providers

import (
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/contracts/settings"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

func TestCoreRegistersBoundedInstallationTenantLabels(t *testing.T) {
	app := fakes.App(t)
	registry := module.NewRegistry(Module(Inputs{}))
	module.Bind(app, registry)
	registry.Providers(app.MakeConfig())
	app.MakeConfig().Add("app.tenant_label", "Team")
	app.MakeConfig().Add("app.tenant_label_plural", "Teams")
	(&CoreProvider{}).Register(app)
	if err := registry.Err(); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{corehttp.TenantLabelSetting: "Team", corehttp.TenantLabelPluralSetting: "Teams"}
	for _, def := range settings.Definitions.All(registry) {
		expected, ok := want[def.Key]
		if !ok {
			continue
		}
		if def.Type != settings.TypeString || def.Default != expected || !slices.Equal(def.Levels, []string{"installation"}) || def.Edit != "" || def.Validate == nil {
			t.Fatalf("incorrect definition for %s: %#v", def.Key, def)
		}
		if err := def.Validate(" " + strings.Repeat("é", 40) + " "); err != nil {
			t.Fatal(err)
		}
		for _, v := range []string{" ", strings.Repeat("é", 41)} {
			if !errs.Is(def.Validate(v), "core.settings.length") {
				t.Fatalf("unbounded definition for %s", def.Key)
			}
		}
		delete(want, def.Key)
	}
	if len(want) != 0 {
		t.Fatalf("missing tenant label definitions: %v", want)
	}
}
