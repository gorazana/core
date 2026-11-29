package http

import (
	"context"
	"strings"
	"sync"

	"github.com/gorazana/core/brand"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
	coresettings "github.com/gorazana/core/settings"
)

// Product settings: the name of a tenant, editable by platform operators;
// APP_TENANT_LABEL(_PLURAL) are their defaults.
const (
	TenantLabelSetting       = "core.product.tenant_label"
	TenantLabelPluralSetting = "core.product.tenant_label_plural"
)

// ProductView names the product and its tenants for every page (shared prop
// "product"). Products set the name with APP_NAME; the tenant words come
// from settings, by default APP_TENANT_LABEL(_PLURAL).
type ProductView struct {
	Name              string `json:"name"`
	TenantLabel       string `json:"tenantLabel"`
	TenantLabelPlural string `json:"tenantLabelPlural"`
}

// CurrentApp reads the product and tenant names for the request.
func CurrentApp(ctx context.Context) ProductView {
	config := facades.Config()
	return ProductView{
		Name:              config.GetString("app.name", "Starter"),
		TenantLabel:       coresettings.String(ctx, TenantLabelSetting, config.GetString("app.tenant_label", "Organisation")),
		TenantLabelPlural: coresettings.String(ctx, TenantLabelPluralSetting, config.GetString("app.tenant_label_plural", "Organisations")),
	}
}

// ProductLabelParams resolves reserved translation defaults for this call.
// Record-name parameters such as name and tenant remain caller-owned.
func ProductLabelParams(ctx context.Context) map[string]any {
	product := CurrentApp(ctx)
	return map[string]any{
		"productName":       product.Name,
		"tenantLabel":       product.TenantLabel,
		"tenantLabelPlural": product.TenantLabelPlural,
	}
}

// BrandView links the realm's same-origin appearance stylesheet. Source defaults
// need no extra link; custom tokens use a content identity for cache invalidation.
type BrandView struct {
	Stylesheet string `json:"stylesheet"`
}

func appearanceValues(ctx context.Context) (string, string) {
	palette := contracts.SettingValue{Value: brand.Default()}
	tokens := contracts.SettingValue{}
	reader, err := facades.Resolve[contracts.SettingsReader](contracts.SettingsReaderBinding)
	if err == nil && reader != nil {
		if batch, ok := reader.(contracts.SettingsBatchReader); ok {
			if values, err := batch.EffectiveMany(ctx, []string{brand.Setting, brand.TokenSetting}); err == nil {
				palette, tokens = values[brand.Setting], values[brand.TokenSetting]
			}
		} else {
			if value, err := reader.Effective(ctx, brand.Setting); err == nil {
				palette = value
			}
			if value, err := reader.Effective(ctx, brand.TokenSetting); err == nil {
				tokens = value
			}
		}
	}
	if !brand.Valid(palette.Value) {
		palette.Value = brand.Default()
	}
	return palette.Value, brand.DocumentValue(tokens, palette)
}

// CurrentBrand resolves the tenant/platform appearance, retaining old palette
// overrides. Stylesheet content is chosen from trusted host scope, never query input.
func CurrentBrand(ctx context.Context) BrandView {
	palette, raw := appearanceValues(ctx)
	if raw != "" {
		if _, err := brand.Parse(raw); err == nil {
			return BrandView{Stylesheet: "/theme.css?version=" + brand.Fingerprint(raw)}
		}
	}
	if palette == brand.Default() {
		return BrandView{}
	}
	return BrandView{Stylesheet: "/theme.css?palette=" + palette}
}

// CurrentBrandStylesheet renders the stored appearance with safe palette fallback.
func CurrentBrandStylesheet(ctx context.Context) string {
	palette, raw := appearanceValues(ctx)
	if raw != "" {
		if css, err := brand.TokenStylesheet(raw); err == nil {
			return css
		}
	}
	return brand.Stylesheet(palette)
}

// HostTenantView names the tenant of a tenant host in the shared prop
// "host_tenant": its name and, when stored, a same-origin logo URL.
// Signed-in tenant workspaces and declared branded public pages receive it;
// landlord hosts and products without tenancy do not.
type HostTenantView struct {
	Name    string `json:"name"`
	LogoURL string `json:"logoUrl,omitempty"`
}

// hostTenantPages lists the Inertia components whose shell-less pages show the
// host's tenant: exact names, or prefixes ending in "/". Other public pages
// (CMS sites, for instance) do not pay for the lookup.
var hostTenantPages = struct {
	sync.RWMutex
	names []string
}{names: []string{ErrorComponent}}

// ShowHostTenantOn declares components (exact names, or prefixes ending in
// "/") whose shell-less pages receive "host_tenant". Modules call it from
// their provider's Register for the branded sign-in, status or verification
// pages they own.
func ShowHostTenantOn(components ...string) {
	hostTenantPages.Lock()
	defer hostTenantPages.Unlock()
	for _, name := range components {
		if name = strings.TrimSpace(name); name != "" {
			hostTenantPages.names = append(hostTenantPages.names, name)
		}
	}
}

// showsHostTenant reports whether a shell-less page of component shows the
// host's tenant.
func showsHostTenant(component string) bool {
	hostTenantPages.RLock()
	defer hostTenantPages.RUnlock()
	for _, name := range hostTenantPages.names {
		if component == name || (strings.HasSuffix(name, "/") && strings.HasPrefix(component, name)) {
			return true
		}
	}
	return false
}

// includesHostTenant limits profile reads to the tenant shell and declared
// branded public pages. A platform shell must never adopt a tenant identity.
func includesHostTenant(shell *ShellView, component string) bool {
	if shell != nil {
		return shell.Realm == "tenant" && shell.Actor != nil
	}
	return showsHostTenant(component)
}

// CurrentHostTenant reads the identity of the request host's tenant.
func CurrentHostTenant(ctx context.Context) *HostTenantView {
	identities, err := facades.Resolve[contracts.TenantIdentities](contracts.TenantIdentitiesBinding)
	if err != nil || identities == nil {
		return nil
	}
	identity, ok := identities.Current(ctx)
	if !ok || identity.Name == "" {
		return nil
	}
	return &HostTenantView{Name: identity.Name, LogoURL: identity.LogoURL}
}
