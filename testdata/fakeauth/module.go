package fakeauth

import (
	"embed"
	"io/fs"
	"os"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/module"
)

// EnableEnv must equal "1" and app.env must equal "testing" before registration.
const EnableEnv = "FAKEAUTH_TEST_ONLY"

//go:embed resources/lang/en.json
var resources embed.FS

func Module() module.Module {
	return module.Definition{
		Key: "fakeauth",
		Catalogue: module.CatalogueMetadata{
			Area: "identity", Version: "0.4.0", Starter: ">=0.4.0", DefaultGroup: "identity",
			Summary: "Synthetic in-memory identity fixture for disposable testbench applications.", Vocabulary: "neutral",
			Env:         []module.EnvironmentVariable{{Name: EnableEnv, Default: []byte(`"0"`)}},
			LegacyNames: []string{contracts.WorkspaceActorsBinding},
			UI:          map[string][]string{"react": {}},
		},
		SensitiveContextKeys: []any{identityKey{}},
		Services:             []foundation.ServiceProvider{&Provider{}},
	}
}

// Provider registers a fixture once. Supply Fixture to use preconfigured data;
// its zero value creates New. It refuses accidental non-test composition.
type Provider struct{ Fixture *Fixture }

func (*Provider) Relationship() binding.Relationship {
	return binding.Relationship{
		Bindings: []string{FixtureBinding, contracts.WorkspaceActorsBinding, contracts.LandlordAccountsBinding, contracts.TenantAccountsBinding,
			contracts.CurrentIdentityBinding, contracts.PermissionCheckerBinding, contracts.TenantPermissionsBinding},
		Dependencies: []string{binding.Config},
	}
}

func (p *Provider) Register(app foundation.Application) {
	if os.Getenv(EnableEnv) != "1" || app.MakeConfig().GetString("app.env") != "testing" {
		panic("fakeauth is a synthetic test fixture: set FAKEAUTH_TEST_ONLY=1 and app.env=testing")
	}
	if p.Fixture == nil {
		p.Fixture = New()
	}
	fixture := p.Fixture
	for _, key := range p.Relationship().Bindings {
		app.Singleton(key, func(foundation.Application) (any, error) { return fixture, nil })
	}
	translations, err := fs.Sub(resources, "resources/lang")
	if err != nil {
		panic(err)
	}
	module.Catalogues("fakeauth", "fakeauth", translations)
}

func (*Provider) Boot(foundation.Application) {}
