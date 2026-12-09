package http

import (
	"context"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/brand"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/facades"
	kernelscope "github.com/gorazana/core/kernel/scope"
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
		TenantLabel:       strings.TrimSpace(coresettings.String(ctx, TenantLabelSetting, config.GetString("app.tenant_label", "Organisation"))),
		TenantLabelPlural: strings.TrimSpace(coresettings.String(ctx, TenantLabelPluralSetting, config.GetString("app.tenant_label_plural", "Organisations"))),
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
// "host_tenant".
// Signed-in tenant workspaces and declared branded public pages receive it;
// landlord hosts and products without tenancy do not.
type HostTenantView struct {
	Name string `json:"name"`
}

// hostTenantPolicy is published during provider registration. A repeated
// registration replaces an immutable value in the owning application.
type hostTenantPolicy struct{ names []string }

const hostTenantPolicyBinding = "core.http.host_tenant_pages"

// ShowHostTenantOn declares components (exact names, or prefixes ending in
// "/") whose shell-less pages receive "host_tenant". Modules call it from
// their provider's Register for the branded sign-in, status or verification
// pages they own. The core error component is always included.
func ShowHostTenantOn(app foundation.Application, components ...string) (err error) {
	defer func() {
		if recover() != nil {
			err = registryUnavailable(nil)
		}
	}()
	names, err := registeredHostTenantPages(app)
	if err != nil {
		return err
	}
	next := append([]string(nil), names...)
	for _, name := range components {
		if name = strings.TrimSpace(name); name != "" {
			next = append(next, name)
		}
	}
	app.Instance(hostTenantPolicyBinding, &hostTenantPolicy{names: next})
	app.Fresh(hostTenantPolicyBinding)
	return nil
}

func registeredHostTenantPages(app foundation.Application) (names []string, err error) {
	defer func() {
		if recover() != nil {
			names = nil
			err = registryUnavailable(nil)
		}
	}()
	if nilRuntimeValue(app) {
		return nil, registryUnavailable(nil)
	}
	installed := false
	for _, key := range app.Bindings() {
		if name, ok := key.(string); ok && name == hostTenantPolicyBinding {
			installed = true
			break
		}
	}
	if !installed {
		return nil, nil
	}
	value, err := app.Make(hostTenantPolicyBinding)
	if err != nil {
		return nil, registryUnavailable(err)
	}
	policy, ok := value.(*hostTenantPolicy)
	if !ok || policy == nil {
		return nil, registryUnavailable(nil)
	}
	return policy.names, nil
}

// showsHostTenant reports whether a shell-less page of component shows the
// host's tenant. Reads never create policy in an application.
func showsHostTenant(app foundation.Application, component string) (bool, error) {
	names, err := registeredHostTenantPages(app)
	if err != nil {
		return false, err
	}
	if component == ErrorComponent {
		return true, nil
	}
	for _, name := range names {
		if component == name || (strings.HasSuffix(name, "/") && strings.HasPrefix(component, name)) {
			return true, nil
		}
	}
	return false, nil
}

// includesHostTenant limits profile reads to the tenant shell and declared
// branded public pages. A platform shell must never adopt a tenant identity.
func includesHostTenant(app foundation.Application, shell *ShellView, component string) (bool, error) {
	if nilRuntimeValue(app) {
		return false, registryUnavailable(nil)
	}
	if shell != nil {
		return shell.Realm == "tenant" && shell.Actor != nil, nil
	}
	return showsHostTenant(app, component)
}

// hostTenant names the tenant the request entered (core.tenant), from
// tenancy.tenants (ADR-23 R60.6): its name only. An installation request, an
// application that runs one tenant only, a Single or Find error and an empty
// name show none; none of them fails the page.
func hostTenant(ctx context.Context) *HostTenantView {
	tenant := kernelscope.From(ctx).Tenant
	if tenant == 0 {
		return nil
	}
	tenants, err := facades.Resolve[tenancy.Tenants](tenancy.TenantsBinding)
	if err != nil || tenants == nil {
		return nil
	}
	if _, single, err := tenants.Single(ctx); err != nil || single {
		return nil
	}
	found, err := tenants.Find(ctx, tenant)
	if err != nil || found[tenant].Name == "" {
		return nil
	}
	return &HostTenantView{Name: found[tenant].Name}
}
