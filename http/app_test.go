package http

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	kernelscope "github.com/gorazana/core/kernel/scope"

	"github.com/goravel/framework/foundation"
	mocksconfig "github.com/goravel/framework/mocks/config"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	"github.com/gorazana/core/brand"
	"github.com/gorazana/core/contracts"
)

type appearanceBatchReader struct {
	values      map[string]contracts.SettingValue
	batchCalls  int
	singleCalls int
	context     context.Context
	keys        []string
}

type productLabelReader func(context.Context, string) (contracts.SettingValue, error)

func (r productLabelReader) Effective(ctx context.Context, key string) (contracts.SettingValue, error) {
	return r(ctx, key)
}

func TestProductLabelParamsUseConfiguredFallbacks(t *testing.T) {
	for _, unavailable := range []bool{false, true} {
		t.Run(map[bool]string{false: "settings read fails", true: "settings unavailable"}[unavailable], func(t *testing.T) {
			original := foundation.App
			app := mocksfoundation.NewApplication(t)
			foundation.App = app
			t.Cleanup(func() { foundation.App = original })
			config := mocksconfig.NewConfig(t)
			config.EXPECT().GetString("app.name", "Starter").Return("Compass")
			config.EXPECT().GetString("app.tenant_label", "Organisation").Return("Group")
			config.EXPECT().GetString("app.tenant_label_plural", "Organisations").Return("Groups")
			app.EXPECT().MakeConfig().Return(config)
			if unavailable {
				app.EXPECT().Make(contracts.SettingsReaderBinding).Return(nil, errors.New("not installed"))
			} else {
				reader := productLabelReader(func(context.Context, string) (contracts.SettingValue, error) {
					return contracts.SettingValue{}, errors.New("synthetic read failure")
				})
				app.EXPECT().Make(contracts.SettingsReaderBinding).Return(reader, nil)
			}
			want := map[string]any{"productName": "Compass", "tenantLabel": "Group", "tenantLabelPlural": "Groups"}
			if got := ProductLabelParams(t.Context()); !maps.Equal(got, want) {
				t.Fatalf("label defaults = %#v, want %#v", got, want)
			}
		})
	}
}

func TestProductLabelParamsResolveSettingsForEachContext(t *testing.T) {
	original := foundation.App
	app := mocksfoundation.NewApplication(t)
	foundation.App = app
	t.Cleanup(func() { foundation.App = original })
	config := mocksconfig.NewConfig(t)
	config.EXPECT().GetString("app.name", "Starter").Return("Compass")
	config.EXPECT().GetString("app.tenant_label", "Organisation").Return("Group")
	config.EXPECT().GetString("app.tenant_label_plural", "Organisations").Return("Groups")
	app.EXPECT().MakeConfig().Return(config)

	type contextKey struct{}
	first := context.WithValue(t.Context(), contextKey{}, "first")
	second := context.WithValue(t.Context(), contextKey{}, "second")
	seen := map[context.Context]bool{}
	reader := productLabelReader(func(ctx context.Context, key string) (contracts.SettingValue, error) {
		seen[ctx] = true
		values := map[string]string{TenantLabelSetting: "  Acme  ", TenantLabelPluralSetting: "  Teams  "}
		if ctx == second {
			values = map[string]string{TenantLabelSetting: "Branch", TenantLabelPluralSetting: "Branches"}
		}
		value, ok := values[key]
		if !ok {
			t.Fatalf("unexpected setting lookup %q", key)
		}
		return contracts.SettingValue{Key: key, Value: value, Source: contracts.SettingPlatform}, nil
	})
	app.EXPECT().Make(contracts.SettingsReaderBinding).Return(reader, nil)

	wantFirst := map[string]any{"productName": "Compass", "tenantLabel": "Acme", "tenantLabelPlural": "Teams"}
	wantSecond := map[string]any{"productName": "Compass", "tenantLabel": "Branch", "tenantLabelPlural": "Branches"}
	got := ProductLabelParams(first)
	if !maps.Equal(got, wantFirst) {
		t.Fatalf("first context = %#v, want %#v", got, wantFirst)
	}
	got["tenantLabel"] = "caller-owned mutation"
	got["name"] = "record name"
	if got := ProductLabelParams(second); !maps.Equal(got, wantSecond) {
		t.Fatalf("second context = %#v, want %#v", got, wantSecond)
	}
	if got := ProductLabelParams(first); !maps.Equal(got, wantFirst) {
		t.Fatalf("first context reused mutable or foreign values: %#v", got)
	}
	if len(seen) != 2 || !seen[first] || !seen[second] {
		t.Fatalf("settings did not receive the exact call contexts: %v", seen)
	}
}

func (r *appearanceBatchReader) Effective(context.Context, string) (contracts.SettingValue, error) {
	r.singleCalls++
	return contracts.SettingValue{}, errors.New("appearance must use the batch reader")
}

func (r *appearanceBatchReader) EffectiveMany(ctx context.Context, keys []string) (map[string]contracts.SettingValue, error) {
	r.batchCalls++
	r.context, r.keys = ctx, slices.Clone(keys)
	return r.values, nil
}

func TestCurrentBrandUsesBatchAppearanceInheritance(t *testing.T) {
	platformDocument := `{"palette":"rose","tokens":{"scales.space-4":"1.75rem"}}`
	tenantDocument := `{"palette":"teal","tokens":{"scales.space-4":"1.5rem"}}`
	sourceDocument := `{"palette":"` + brand.Default() + `","tokens":{}}`
	for _, test := range []struct {
		name         string
		tenant       bool
		palette      string
		paletteFrom  string
		document     string
		documentFrom string
		stylesheet   string
	}{
		{name: "source defaults", palette: brand.Default(), paletteFrom: "default", documentFrom: "default"},
		{name: "platform legacy palette", palette: "teal", paletteFrom: contracts.SettingPlatform, documentFrom: "default", stylesheet: "/theme.css?palette=teal"},
		{name: "platform document", palette: "teal", paletteFrom: contracts.SettingPlatform, document: platformDocument, documentFrom: contracts.SettingPlatform, stylesheet: "/theme.css?version=" + brand.Fingerprint(platformDocument)},
		{name: "stored spelling canonicalized on read", palette: "teal", paletteFrom: contracts.SettingPlatform, document: ` { "tokens": {"scales.space-4":"1.75rem"}, "palette": "rose" } `, documentFrom: contracts.SettingPlatform, stylesheet: "/theme.css?version=" + brand.Fingerprint(platformDocument)},
		{name: "tenant inherits platform document", tenant: true, palette: "teal", paletteFrom: contracts.SettingPlatform, document: platformDocument, documentFrom: contracts.SettingPlatform, stylesheet: "/theme.css?version=" + brand.Fingerprint(platformDocument)},
		{name: "tenant legacy palette precedes inherited document", tenant: true, palette: "teal", paletteFrom: contracts.SettingTenant, document: platformDocument, documentFrom: contracts.SettingPlatform, stylesheet: "/theme.css?palette=teal"},
		{name: "tenant document precedes legacy palette", tenant: true, palette: "rose", paletteFrom: contracts.SettingTenant, document: tenantDocument, documentFrom: contracts.SettingTenant, stylesheet: "/theme.css?version=" + brand.Fingerprint(tenantDocument)},
		{name: "tenant explicit source defaults precede platform document", tenant: true, palette: "rose", paletteFrom: contracts.SettingPlatform, document: sourceDocument, documentFrom: contracts.SettingTenant, stylesheet: "/theme.css?version=" + brand.Fingerprint(sourceDocument)},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := t.Context()
			if test.tenant {
				ctx = kernelscope.WithTenant(ctx, kernelscope.TenantID(7))
			}
			reader := &appearanceBatchReader{values: map[string]contracts.SettingValue{
				brand.Setting:      {Key: brand.Setting, Value: test.palette, Source: test.paletteFrom},
				brand.TokenSetting: {Key: brand.TokenSetting, Value: test.document, Source: test.documentFrom},
			}}
			original := foundation.App
			app := mocksfoundation.NewApplication(t)
			foundation.App = app
			t.Cleanup(func() { foundation.App = original })
			app.EXPECT().Make(contracts.SettingsReaderBinding).Return(reader, nil).Once()

			view := CurrentBrand(ctx)
			if view.Stylesheet != test.stylesheet {
				t.Fatalf("stylesheet = %q, want %q", view.Stylesheet, test.stylesheet)
			}
			if reader.batchCalls != 1 || reader.singleCalls != 0 {
				t.Fatalf("settings reads = %d batch, %d single", reader.batchCalls, reader.singleCalls)
			}
			if reader.context != ctx || !slices.Equal(reader.keys, []string{brand.Setting, brand.TokenSetting}) {
				t.Fatalf("appearance lookup lost context or keys: %v", reader.keys)
			}
		})
	}
}
