package appui

import (
	"bytes"
	"strings"
	"testing"
)

const hostProviderBody = `app := facades.App()
 module.Bind(app, registry)
 if err := configureUI(app); err != nil { fail(err) }
 providers := registry.Providers(facades.Config())
 if err := registry.Err(); err != nil { fail(err) }
 return append(frameworkProviders(), providers...)`

func hostProviderFixture(body string) []byte {
	return []byte(`package bootstrap
 import (
  foundation "github.com/goravel/framework/contracts/foundation"
 framework "github.com/goravel/framework/foundation"
  "github.com/gorazana/core/module"
  "example.test/app/app/facades"
 )
 func SetupFor() foundation.ApplicationBuilder {
  registry := module.NewRegistry(Modules()...)
  return framework.Setup().WithProviders(func() []foundation.ServiceProvider {
   ` + body + `
  })
 }
 `)
}

func TestHostConfigurationUsesBoundApplication(t *testing.T) {
	for _, alias := range []string{"foundation", "contractsfoundation"} {
		t.Run(alias, func(t *testing.T) {
			source := bytes.ReplaceAll(hostProviderFixture(hostProviderBody), []byte("foundation."), []byte(alias+"."))
			source = bytes.ReplaceAll(source, []byte("foundation \""), []byte(alias+" \""))
			before := bytes.Clone(source)
			got, err := validateHostConfiguration(source)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, source) || !bytes.Equal(got, source) {
				t.Fatal("validation must preserve the complete generated bootstrap byte for byte")
			}
			again, err := validateHostConfiguration(got)
			if err != nil || !bytes.Equal(got, again) {
				t.Fatalf("bootstrap validation is not stable: %v", err)
			}
		})
	}
}

func TestHostConfigurationRejectsUnprovedApplicationHooks(t *testing.T) {
	cases := map[string][]byte{
		"old hook":           []byte("package bootstrap\nfunc configureFor(){}"),
		"missing UI":         hostProviderFixture(strings.Replace(hostProviderBody, "if err := configureUI(app); err != nil { fail(err) }", "", 1)),
		"UI before Bind":     hostProviderFixture(strings.Replace(hostProviderBody, "module.Bind(app, registry)\n if err := configureUI(app); err != nil { fail(err) }", "if err := configureUI(app); err != nil { fail(err) }; module.Bind(app,registry)", 1)),
		"wrong app":          hostProviderFixture(strings.Replace(hostProviderBody, "configureUI(app)", "configureUI(other)", 1)),
		"old UI call":        hostProviderFixture(strings.Replace(hostProviderBody, "configureUI(app)", "configureUI()", 1)),
		"duplicate UI":       hostProviderFixture(hostProviderBody + "\nconfigureUI(app)"),
		"ignored UI error":   hostProviderFixture(strings.Replace(hostProviderBody, "if err := configureUI(app); err != nil { fail(err) }", "configureUI(app)", 1)),
		"nested UI":          hostProviderFixture(strings.Replace(hostProviderBody, "if err := configureUI(app); err != nil { fail(err) }", "if ready { if err := configureUI(app); err != nil { fail(err) } }", 1)),
		"reassigned app":     hostProviderFixture(strings.Replace(hostProviderBody, "module.Bind(app, registry)", "module.Bind(app,registry); app = other", 1)),
		"escaped app":        hostProviderFixture(strings.Replace(hostProviderBody, "module.Bind(app, registry)", "module.Bind(app,registry); change(&app)", 1)),
		"wrong Bind app":     hostProviderFixture(strings.Replace(hostProviderBody, "module.Bind(app, registry)", "module.Bind(other,registry)", 1)),
		"nested Bind":        hostProviderFixture(strings.Replace(hostProviderBody, "module.Bind(app, registry)", "if ready { module.Bind(app,registry) }", 1)),
		"early return":       hostProviderFixture("if ready { return nil }; " + hostProviderBody),
		"provider before UI": hostProviderFixture(strings.Replace(hostProviderBody, "module.Bind(app, registry)", "module.Bind(app,registry); registry.Providers(facades.Config())", 1)),
	}
	cases["foreign module"] = bytes.Replace(hostProviderFixture(hostProviderBody), []byte("github.com/gorazana/core/module"), []byte("example.test/module"), 1)
	cases["foreign foundation"] = bytes.Replace(hostProviderFixture(hostProviderBody), []byte("github.com/goravel/framework/contracts/foundation"), []byte("example.test/foundation"), 1)
	cases["UI import alias"] = bytes.Replace(hostProviderFixture(hostProviderBody), []byte("import ("), []byte("import (\n configureUI \"example.test/other\""), 1)
	cases["second WithProviders"] = bytes.Replace(hostProviderFixture(hostProviderBody), []byte("})"), []byte("}).WithProviders(func() []foundation.ServiceProvider { return nil })"), 1)
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			before := bytes.Clone(source)
			if got, err := validateHostConfiguration(source); err == nil || len(got) != 0 {
				t.Fatalf("unproved bootstrap accepted:\n%s", got)
			}
			if !bytes.Equal(before, source) {
				t.Fatal("rejected bootstrap changed input")
			}
		})
	}
}

func TestKitConfigurationRequiresFinalApplicationSignature(t *testing.T) {
	const imported = "package bootstrap\nimport foundation \"github.com/goravel/framework/contracts/foundation\"\n"
	for _, body := range []string{
		"func configureUI(app foundation.Application) error { return nil }",
		"func configureUI(app foundation.Application) (err error) { return nil }",
	} {
		if err := validateKitConfiguration([]byte(imported + body)); err != nil {
			t.Fatal(err)
		}
	}
	for name, source := range map[string]string{
		"old global":      imported + "func configureUI() error { return nil }",
		"pointer":         imported + "func configureUI(app *foundation.Application) error { return nil }",
		"wrong result":    imported + "func configureUI(app foundation.Application) {}",
		"extra parameter": imported + "func configureUI(app, other foundation.Application) error { return nil }",
		"method":          imported + "type other struct{}; func (other) configureUI(app foundation.Application) error { return nil }",
		"foreign type":    strings.Replace(imported, "github.com/goravel/framework/contracts/foundation", "example.test/foundation", 1) + "func configureUI(app foundation.Application) error { return nil }",
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateKitConfiguration([]byte(source)); err == nil {
				t.Fatal("accepted incompatible kit configuration")
			}
		})
	}
}
