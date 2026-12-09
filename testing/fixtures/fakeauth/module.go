package fakeauth

import (
	"embed"
	"io/fs"
	"os"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/i18n"
	"github.com/gorazana/core/module"
)

// EnableEnv must equal "1" and app.env must equal "testing" before registration.
const EnableEnv = "FAKEAUTH_TEST_ONLY"

//go:embed resources/lang/en.json
var resources embed.FS

//go:embed module.json
var packageManifest []byte

func Module() module.Module {
	return module.New(packageManifest, &Provider{})
}

// Provider registers a fixture once. Supply Fixture to use preconfigured data;
// its zero value creates New. It refuses accidental non-test composition.
type Provider struct{ Fixture *Fixture }

var _ module.SensitiveContext = (*Provider)(nil)

func (*Provider) SensitiveContextKeys() []any { return []any{identityKey{}} }

func (*Provider) Relationship() binding.Relationship {
	return binding.Relationship{
		Bindings: []string{FixtureBinding, contracts.WorkspaceActorsBinding,
			security.IdentityBinding, security.PermissionsBinding, security.CatalogueBinding, security.AccountsBinding},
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
	fixture.app = app
	for _, key := range p.Relationship().Bindings {
		var value any = fixture
		if key == security.AccountsBinding {
			value = fixture.Accounts()
		}
		app.Singleton(key, func(foundation.Application) (any, error) { return value, nil })
	}
	translations, err := fs.Sub(resources, "resources/lang")
	if err != nil {
		panic(err)
	}
	registrar := module.For(app, "fakeauth")
	i18n.Catalogues.Add(registrar, i18n.Catalogue{Namespace: "fakeauth", Files: translations})
}

func (*Provider) Boot(foundation.Application) {}
