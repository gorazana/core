package http

import (
	"context"
	"testing"

	"github.com/goravel/framework/foundation"
	mocksconfig "github.com/goravel/framework/mocks/config"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"

	"github.com/gorazana/core/contracts"
)

func TestProductLabelReadersTrimStoredTextWithoutWritingIt(t *testing.T) {
	previous := foundation.App
	app := mocksfoundation.NewApplication(t)
	foundation.App = app
	t.Cleanup(func() { foundation.App = previous })
	cfg := mocksconfig.NewConfig(t)
	cfg.EXPECT().GetString("app.name", "Starter").Return("Compass")
	cfg.EXPECT().GetString("app.tenant_label", "Organisation").Return("Organisation")
	cfg.EXPECT().GetString("app.tenant_label_plural", "Organisations").Return("Organisations")
	app.EXPECT().MakeConfig().Return(cfg)
	stored := map[string]string{TenantLabelSetting: "  Acme  ", TenantLabelPluralSetting: "\tAcmes\n"}
	reader := productLabelReader(func(_ context.Context, key string) (contracts.SettingValue, error) {
		return contracts.SettingValue{Key: key, Value: stored[key], Source: contracts.SettingPlatform}, nil
	})
	app.EXPECT().Make(contracts.SettingsReaderBinding).Return(reader, nil)
	got := CurrentApp(t.Context())
	if got.Name != "Compass" || got.TenantLabel != "Acme" || got.TenantLabelPlural != "Acmes" {
		t.Fatalf("owner did not return canonical label text: %+v", got)
	}
	if stored[TenantLabelSetting] != "  Acme  " || stored[TenantLabelPluralSetting] != "\tAcmes\n" {
		t.Fatal("reading a label changed its stored spelling")
	}
}
