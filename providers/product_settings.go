package providers

import (
	"github.com/goravel/framework/contracts/config"

	"github.com/gorazana/core/contracts/settings"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/extension"
)

func registerProductSettings(r extension.Registrar, cfg config.Config) {
	settings.Definitions.Add(r,
		settings.Definition{Key: corehttp.TenantLabelSetting, Type: settings.TypeString,
			Default: cfg.GetString("app.tenant_label", "Organisation"), Levels: []string{"installation"}, Validate: settings.Length(1, 40)},
		settings.Definition{Key: corehttp.TenantLabelPluralSetting, Type: settings.TypeString,
			Default: cfg.GetString("app.tenant_label_plural", "Organisations"), Levels: []string{"installation"}, Validate: settings.Length(1, 40)},
	)
}
