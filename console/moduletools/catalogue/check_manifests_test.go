package catalogue

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestCheckManifestsAcceptsOwnedClaimsAndOptionalPartners(t *testing.T) {
	alpha, beta := checkManifestFixture(t, "alpha"), checkManifestFixture(t, "beta")
	alpha.Requires = Dependencies{Modules: []string{"beta"}, Bindings: []string{"beta.runs", "alpha.runs", "goravel.config"}}
	alpha.RuntimeRequires = []string{"beta.runs"}
	alpha.Enhances = Dependencies{Modules: []string{"uninstalled"}, Bindings: []string{"uninstalled.service", "beta.optional"}}
	beta.Enhances = Dependencies{Modules: []string{"alpha"}, Bindings: []string{"alpha.runs"}}
	alpha.Env = []EnvVar{{Name: "ALPHA_LIMIT", Required: true, Default: json.RawMessage(`0`)}}
	options := manifestCheckOptions()
	options.NPMPackages = []string{"alpha", "@alphabeta/client", "@scope/alpha"}
	requireNoManifestDiagnostics(t, CheckManifests([]Manifest{beta, alpha}, options))
	requireNoManifestDiagnostics(t, CheckManifests(nil, options))
}

func TestCheckManifestsRejectsForeignNamespaceClaims(t *testing.T) {
	for _, test := range []struct {
		name, claim string
		change      func(*Manifest, string)
	}{
		{"binding", "alphabeta.service", func(m *Manifest, s string) { m.Provides.Bindings = []string{s} }},
		{"launcher", "alphabeta", func(m *Manifest, s string) { m.Launcher = []string{s} }},
		{"setting", "alphabeta.options.limit", func(m *Manifest, s string) { m.Settings = []string{s} }},
		{"catalogue", "alphabeta", func(m *Manifest, s string) { m.Catalogue = s }},
		{"environment", "ALPHABETA_LIMIT", func(m *Manifest, s string) { m.Env = []EnvVar{{Name: s}} }},
		{"landlord table", "alphabeta_records", func(m *Manifest, s string) { m.Tables.Landlord = []string{s} }},
		{"tenant table", "alphabeta_records", func(m *Manifest, s string) { m.Tables.Tenant = []string{s} }},
		{"web route", "/alphabeta", func(m *Manifest, s string) { m.Routes.Web = []string{s} }},
		{"api route", "/api/alphabeta", func(m *Manifest, s string) { m.Routes.API = []string{s} }},
		{"admin route", "/api/admin/alphabeta", func(m *Manifest, s string) { m.Routes.Admin = []string{s} }},
		{"job type", "alphabeta.run", func(m *Manifest, s string) { m.Registries.JobTypes = []string{s} }},
		{"audit type", "alphabeta.run", func(m *Manifest, s string) { m.Registries.AuditTypes = []string{s} }},
		{"feature", "alphabeta.run", func(m *Manifest, s string) { m.Registries.Features = []string{s} }},
		{"scheduled task", "alphabeta.run", func(m *Manifest, s string) { m.Registries.ScheduledTasks = []string{s} }},
		{"sequence", "alphabeta.run", func(m *Manifest, s string) { m.Registries.Sequences = []string{s} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			manifest := checkManifestFixture(t, "alpha")
			manifest.LegacyNames = []string{"alphabeta.*", "alphabeta_*", "alphabeta-*", "/alphabeta/*"}
			test.change(&manifest, test.claim)
			diagnostics := CheckManifests([]Manifest{manifest}, manifestCheckOptions())
			requireManifestDiagnostic(t, diagnostics, "manifest.namespace", "alpha", test.claim)
		})
	}
}

func TestCheckManifestsLegacyNamesAreExactExceptEnvironmentFamilies(t *testing.T) {
	manifest := checkManifestFixture(t, "alpha")
	manifest.Provides.Bindings = []string{"old.service"}
	manifest.Launcher = []string{"old-app"}
	manifest.Settings = []string{"old.options.limit"}
	manifest.Tables.Tenant = []string{"old_items"}
	manifest.Routes.Web = []string{"/account/old-app"}
	manifest.Registries.Features = []string{"old.feature"}
	manifest.Env = []EnvVar{{Name: "MAIL_ALPHA_FROM"}, {Name: "TENANT_SERVER_EU_HOST"}}
	manifest.LegacyNames = []string{"old.service", "old-app", "old.options.limit", "old_items", "/account/old-app", "old.feature", "MAIL_ALPHA_FROM", "TENANT_SERVER_*_HOST"}
	requireNoManifestDiagnostics(t, CheckManifests([]Manifest{manifest}, manifestCheckOptions()))

	for _, test := range []struct {
		name, claim string
		change      func(*Manifest, string)
	}{
		{"binding descendant", "old.service.extra", func(m *Manifest, s string) { m.Provides.Bindings = []string{s} }},
		{"launcher descendant", "old-app-extra", func(m *Manifest, s string) { m.Launcher = []string{s} }},
		{"table descendant", "old_items_extra", func(m *Manifest, s string) { m.Tables.Tenant = []string{s} }},
		{"route descendant", "/account/old-app/{id}", func(m *Manifest, s string) { m.Routes.Web = []string{s} }},
		{"environment descendant", "MAIL_ALPHA_FROM_EXTRA", func(m *Manifest, s string) { m.Env = []EnvVar{{Name: s}} }},
		{"environment family cannot authorize table", "TENANT_SERVER_EU_HOST", func(m *Manifest, s string) { m.Tables.Tenant = []string{s} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			changed := manifest
			test.change(&changed, test.claim)
			requireManifestDiagnostic(t, CheckManifests([]Manifest{changed}, manifestCheckOptions()), "manifest.namespace", "alpha", test.claim)
		})
	}
}

func TestCheckManifestsPermissionsCannotUseLegacyToChangeOwnerOrSyntax(t *testing.T) {
	for _, name := range []string{"beta.records.view", "alpha.view", "alpha.records.view.extra", "Alpha.records.view", "alpha.records.*"} {
		t.Run(name, func(t *testing.T) {
			manifest := checkManifestFixture(t, "alpha")
			manifest.Permissions = []string{name}
			manifest.LegacyNames = []string{name}
			requireManifestDiagnostic(t, CheckManifests([]Manifest{manifest}, manifestCheckOptions()), "manifest.permission", "alpha", name)
		})
	}
}

func TestCheckManifestsCoreSettingsCannotBeGrandfathered(t *testing.T) {
	for _, name := range []string{"core.product.tenant_label", "core.branding.tokens", "core.future.value"} {
		manifest := checkManifestFixture(t, "alpha")
		manifest.Settings, manifest.LegacyNames = []string{name}, []string{name}
		requireManifestDiagnostic(t, CheckManifests([]Manifest{manifest}, manifestCheckOptions()), "manifest.namespace", "alpha", name, "core")
	}
}

func TestCheckManifestsEnvironmentReservationsAndRequiredInputs(t *testing.T) {
	for _, prefix := range []string{"APP", "DB", "TENANT", "SESSION", "HTTP", "MAIL", "REDIS", "CACHE", "QUEUE", "LOG", "AUTH", "VITE", "STARTER"} {
		t.Run(prefix, func(t *testing.T) {
			manifest := checkManifestFixture(t, "alpha")
			name := prefix + "_ALPHA"
			manifest.Env = []EnvVar{{Name: name}}
			requireManifestDiagnostic(t, CheckManifests([]Manifest{manifest}, manifestCheckOptions()), "manifest.namespace", "alpha", name)
			manifest.LegacyNames = []string{name}
			requireNoManifestDiagnostics(t, CheckManifests([]Manifest{manifest}, manifestCheckOptions()))
		})
	}
	manifest := checkManifestFixture(t, "db")
	manifest.Env = []EnvVar{{Name: "DB_LIMIT"}}
	requireManifestDiagnostic(t, CheckManifests([]Manifest{manifest}, manifestCheckOptions()), "manifest.namespace", "db", "DB_LIMIT")

	manifest = checkManifestFixture(t, "alpha")
	manifest.Env = []EnvVar{{Name: "ALPHA_TOKEN", Required: true, Secret: true}}
	requireManifestDiagnostic(t, CheckManifests([]Manifest{manifest}, manifestCheckOptions()), "manifest.required_env", "alpha", "ALPHA_TOKEN")
	options := manifestCheckOptions()
	options.EnvironmentKeys = map[string]bool{"ALPHA_TOKEN": true}
	requireNoManifestDiagnostics(t, CheckManifests([]Manifest{manifest}, options))
	options.EnvironmentKeys["ALPHA_TOKEN"] = false
	requireManifestDiagnostic(t, CheckManifests([]Manifest{manifest}, options), "manifest.required_env", "alpha", "ALPHA_TOKEN")
	for _, value := range []string{`false`, `0`, `""`, `null`} {
		manifest.Env[0].Default = json.RawMessage(value)
		requireNoManifestDiagnostics(t, CheckManifests([]Manifest{manifest}, manifestCheckOptions()))
	}
}

func TestCheckManifestsClaimsCannotCollideEvenWithLegacyExceptions(t *testing.T) {
	for _, test := range []struct {
		name, claim string
		change      func(*Manifest, string)
	}{
		{"binding", "old.service", func(m *Manifest, s string) { m.Provides.Bindings = []string{s} }},
		{"launcher", "old-app", func(m *Manifest, s string) { m.Launcher = []string{s} }},
		{"setting", "old.options.limit", func(m *Manifest, s string) { m.Settings = []string{s} }},
		{"catalogue", "old_catalogue", func(m *Manifest, s string) { m.Catalogue = s }},
		{"environment", "OLD_INPUT", func(m *Manifest, s string) { m.Env = []EnvVar{{Name: s}} }},
		{"landlord table", "old_items", func(m *Manifest, s string) { m.Tables.Landlord = []string{s} }},
		{"tenant table", "old_items", func(m *Manifest, s string) { m.Tables.Tenant = []string{s} }},
		{"route", "/old-items/{id}", func(m *Manifest, s string) { m.Routes.Web = []string{s} }},
		{"job type", "old.run", func(m *Manifest, s string) { m.Registries.JobTypes = []string{s} }},
		{"audit type", "old.run", func(m *Manifest, s string) { m.Registries.AuditTypes = []string{s} }},
		{"feature", "old.run", func(m *Manifest, s string) { m.Registries.Features = []string{s} }},
		{"scheduled task", "old.run", func(m *Manifest, s string) { m.Registries.ScheduledTasks = []string{s} }},
		{"sequence", "old.run", func(m *Manifest, s string) { m.Registries.Sequences = []string{s} }},
	} {
		t.Run(test.name, func(t *testing.T) {
			alpha, beta := checkManifestFixture(t, "alpha"), checkManifestFixture(t, "beta")
			for _, manifest := range []*Manifest{&alpha, &beta} {
				test.change(manifest, test.claim)
				manifest.LegacyNames = []string{test.claim}
			}
			requireManifestDiagnostic(t, CheckManifests([]Manifest{beta, alpha}, manifestCheckOptions()), "manifest.collision", "", test.claim, "alpha", "beta")
		})
	}
	alpha, beta := checkManifestFixture(t, "alpha"), checkManifestFixture(t, "beta")
	alpha.Tables.Landlord, beta.Tables.Tenant = []string{"old_items"}, []string{"old_items"}
	alpha.LegacyNames, beta.LegacyNames = []string{"old_items"}, []string{"old_items"}
	requireManifestDiagnostic(t, CheckManifests([]Manifest{alpha, beta}, manifestCheckOptions()), "manifest.collision", "", "old_items", "alpha", "beta")
}

func TestCheckManifestsProtectsCoreClaimsAndExactReservedRoutes(t *testing.T) {
	for _, name := range []string{"sessions", "workspace_pins", "workspace_visits", "workspace_settings", "member_workspace_pins", "member_workspace_visits", "member_workspace_settings"} {
		for _, scope := range []string{"landlord", "tenant"} {
			t.Run(scope+"/"+name, func(t *testing.T) {
				manifest := checkManifestFixture(t, "alpha")
				if scope == "landlord" {
					manifest.Tables.Landlord = []string{name}
				} else {
					manifest.Tables.Tenant = []string{name}
				}
				manifest.LegacyNames = []string{name}
				requireManifestDiagnostic(t, CheckManifests([]Manifest{manifest}, manifestCheckOptions()), "manifest.collision", "alpha", name, "core")
			})
		}
	}
	manifest := checkManifestFixture(t, "alpha")
	manifest.Provides.Bindings, manifest.LegacyNames = []string{"goravel.config"}, []string{"goravel.config"}
	requireManifestDiagnostic(t, CheckManifests([]Manifest{manifest}, manifestCheckOptions()), "manifest.collision", "alpha", "goravel.config", "core")
	for _, name := range []string{"/login", "/account/payslips", "/api/me", "/api/workspace", "/api/settings", "/admin/tenants", "/admin/tiers", "/api/admin/tenants", "/help/article", "/brand/icons", "/public/alpha", "/build/alpha"} {
		manifest = checkManifestFixture(t, "alpha")
		manifest.Routes.Web = []string{name}
		requireManifestDiagnostic(t, CheckManifests([]Manifest{manifest}, manifestCheckOptions()), "manifest.namespace", "alpha", name)
		manifest.LegacyNames = []string{name}
		requireNoManifestDiagnostics(t, CheckManifests([]Manifest{manifest}, manifestCheckOptions()))
	}
}

func TestCheckManifestsDoesNotInventRoutePrefixesOrMergeRegistryKinds(t *testing.T) {
	alpha, beta := checkManifestFixture(t, "alpha"), checkManifestFixture(t, "beta")
	alpha.Routes.Web, alpha.LegacyNames = []string{"/shared"}, []string{"/shared"}
	beta.Routes.Web, beta.LegacyNames = []string{"/shared/other"}, []string{"/shared/other"}
	alpha.Registries.Features, alpha.Registries.Sequences = []string{"alpha.run"}, []string{"alpha.run"}
	requireNoManifestDiagnostics(t, CheckManifests([]Manifest{alpha, beta}, manifestCheckOptions()))
}

func TestCheckManifestsDependencyClosureAndBindingOwners(t *testing.T) {
	for _, test := range []struct {
		name, code, detail string
		change             func(Manifest, Manifest) []Manifest
	}{
		{"missing required module", "manifest.dependency", "beta", func(a, b Manifest) []Manifest { return []Manifest{a} }},
		{"missing required binding", "manifest.dependency", "beta.missing", func(a, b Manifest) []Manifest {
			a.Requires.Bindings = []string{"beta.missing"}
			return []Manifest{a, b}
		}},
		{"unrecognised framework binding", "manifest.dependency", "goravel.imaginary", func(a, b Manifest) []Manifest {
			a.Requires = Dependencies{Modules: []string{}, Bindings: []string{"goravel.imaginary"}}
			return []Manifest{a, b}
		}},
		{"missing own binding", "manifest.dependency", "alpha.missing", func(a, b Manifest) []Manifest {
			a.Requires = Dependencies{Modules: []string{}, Bindings: []string{"alpha.missing"}}
			return []Manifest{a, b}
		}},
		{"binding owner omitted from modules", "manifest.dependency", "beta", func(a, b Manifest) []Manifest {
			a.Requires.Modules = []string{}
			return []Manifest{a, b}
		}},
		{"module without a required binding", "manifest.dependency", "beta", func(a, b Manifest) []Manifest {
			a.Requires.Bindings = []string{"goravel.config", "alpha.runs"}
			return []Manifest{a, b}
		}},
		{"runtime binding omitted from hard requirements", "manifest.runtime", "beta.runs", func(a, b Manifest) []Manifest {
			a.Requires = Dependencies{Modules: []string{}, Bindings: []string{}}
			a.RuntimeRequires = []string{"beta.runs"}
			a.Enhances = Dependencies{Modules: []string{"beta"}, Bindings: []string{"beta.runs"}}
			return []Manifest{a, b}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			alpha, beta := checkManifestFixture(t, "alpha"), checkManifestFixture(t, "beta")
			alpha.Requires = Dependencies{Modules: []string{"beta"}, Bindings: []string{"beta.runs", "alpha.runs", "goravel.config"}}
			requireManifestDiagnostic(t, CheckManifests(test.change(alpha, beta), manifestCheckOptions()), test.code, "alpha", test.detail)
		})
	}
	alpha, beta, gamma := checkManifestFixture(t, "alpha"), checkManifestFixture(t, "beta"), checkManifestFixture(t, "gamma")
	alpha.Requires = Dependencies{Modules: []string{"beta"}, Bindings: []string{"beta.runs"}}
	beta.Requires = Dependencies{Modules: []string{"gamma"}, Bindings: []string{"gamma.runs"}}
	requireManifestDiagnostic(t, CheckManifests([]Manifest{alpha, beta}, manifestCheckOptions()), "manifest.dependency", "beta", "gamma")
	requireNoManifestDiagnostics(t, CheckManifests([]Manifest{alpha, beta, gamma}, manifestCheckOptions()))

	alpha = checkManifestFixture(t, "alpha")
	alpha.Requires.Bindings, alpha.RuntimeRequires = []string{"alpha.runs", "workspace.registry"}, []string{"alpha.runs"}
	requireNoManifestDiagnostics(t, CheckManifests([]Manifest{alpha}, manifestCheckOptions()))
	options := manifestCheckOptions()
	options.CoreBindings["workspace.registry"] = false
	requireManifestDiagnostic(t, CheckManifests([]Manifest{alpha}, options), "manifest.dependency", "alpha", "workspace.registry")
}

func TestCheckManifestsRejectsHardCyclesConflictsAndDuplicateKeys(t *testing.T) {
	alpha, beta, gamma := checkManifestFixture(t, "alpha"), checkManifestFixture(t, "beta"), checkManifestFixture(t, "gamma")
	alpha.Requires = Dependencies{Modules: []string{"beta"}, Bindings: []string{"beta.runs"}}
	beta.Requires = Dependencies{Modules: []string{"gamma"}, Bindings: []string{"gamma.runs"}}
	gamma.Requires = Dependencies{Modules: []string{"alpha"}, Bindings: []string{"alpha.runs"}}
	requireManifestDiagnostic(t, CheckManifests([]Manifest{gamma, alpha, beta}, manifestCheckOptions()), "manifest.cycle", "", "alpha", "beta", "gamma")
	alpha.Requires = Dependencies{Modules: []string{"alpha"}, Bindings: []string{"alpha.runs"}}
	requireManifestDiagnostic(t, CheckManifests([]Manifest{alpha}, manifestCheckOptions()), "manifest.cycle", "alpha", "alpha")

	alpha, beta = checkManifestFixture(t, "alpha"), checkManifestFixture(t, "beta")
	alpha.Conflicts = []string{"beta"}
	requireManifestDiagnostic(t, CheckManifests([]Manifest{alpha, beta}, manifestCheckOptions()), "manifest.conflict", "alpha", "beta")
	requireNoManifestDiagnostics(t, CheckManifests([]Manifest{alpha}, manifestCheckOptions()))
	requireManifestDiagnostic(t, CheckManifests([]Manifest{alpha, alpha}, manifestCheckOptions()), "manifest.duplicate", "alpha", "alpha")
}

func TestCheckManifestsStarterComparisons(t *testing.T) {
	for _, test := range []struct {
		version, constraint string
		accepted            bool
	}{
		{"1.4.0", "1.4.0", true},
		{"1.4.0", "=1.4.0", true},
		{"1.4.0", ">=1.0.0 <2.0.0", true},
		{"1.4.0", ">1.3.0 <=1.4.0", true},
		{"v1.4.0", ">=v1.0.0", true},
		{"2026.12.3", ">=2026.12", true},
		{"1.4.0-rc.1", ">=1.4.0-rc.1 <1.4.0", true},
		{"1.4.0+build.7", "1.4.0", true},
		{"1.4.0", " >=1.0.0   <2.0.0 ", true},
		{"1.4.0", ">1.4.0", false},
		{"1.4.0", "<1.4.0", false},
		{"1.4.0-rc.1", ">=1.4.0", false},
		{"1.4.0", ">=2.0.0 <3.0.0", false},
		{"1.4.0", "^1.0.0", false},
		{"1.4.0", "~1.2", false},
		{"1.4.0", "1.x", false},
		{"1.4.0", ">=1.0.0 || >=3.0.0", false},
		{"1.4.0", ">=1.0.0, <2.0.0", false},
		{"1.4.0", "1.0.0 - 2.0.0", false},
		{"1.4.0", "latest", false},
		{"1.4.0", ">= 1.0.0", false},
		{"1.4.0", ">=", false},
		{"1.4.0", ">=01.0.0", false},
		{"unknown", ">=1.0.0", false},
		{"", ">=1.0.0", false},
	} {
		t.Run(test.version+"/"+test.constraint, func(t *testing.T) {
			manifest := checkManifestFixture(t, "alpha")
			manifest.Starter = test.constraint
			options := manifestCheckOptions()
			options.StarterVersion = test.version
			diagnostics := CheckManifests([]Manifest{manifest}, options)
			if test.accepted {
				requireNoManifestDiagnostics(t, diagnostics)
			} else {
				requireManifestDiagnostic(t, diagnostics, "manifest.starter", "alpha", test.constraint)
			}
		})
	}
}

func TestCheckManifestsRejectsNPMScopeShadowing(t *testing.T) {
	manifest := checkManifestFixture(t, "alpha")
	options := manifestCheckOptions()
	options.NPMPackages = []string{"@alpha/client", "@other/client", "unscoped"}
	manifest.LegacyNames = []string{"@alpha"}
	requireManifestDiagnostic(t, CheckManifests([]Manifest{manifest}, options), "manifest.npm_scope", "alpha", "@alpha")
}

func TestCheckManifestsDiagnosticsAreStableAndInputsRemainUnchanged(t *testing.T) {
	alpha, beta := checkManifestFixture(t, "alpha"), checkManifestFixture(t, "beta")
	alpha.Requires = Dependencies{Modules: []string{"missing"}, Bindings: []string{"missing.service"}}
	alpha.Env = []EnvVar{{Name: "ALPHA_TOKEN", Required: true}}
	beta.Provides.Bindings, beta.LegacyNames = []string{"alpha.runs"}, []string{"alpha.runs"}
	beta.Routes.Web = []string{"/login"}
	input := []Manifest{beta, alpha}
	options := manifestCheckOptions()
	before, err := json.Marshal(struct {
		Manifests []Manifest
		Options   ManifestCheckOptions
	}{input, options})
	if err != nil {
		t.Fatal(err)
	}
	first := CheckManifests(input, options)
	if len(first) < 3 {
		t.Fatalf("independent errors were not all reported: %#v", first)
	}
	second := CheckManifests([]Manifest{alpha, beta}, options)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("manifest order changed diagnostics:\n%#v\n%#v", first, second)
	}
	keys := make([]string, 0, len(first))
	for _, diagnostic := range first {
		keys = append(keys, strings.Join([]string{diagnostic.Module, diagnostic.Path, diagnostic.Code, diagnostic.Message}, "\x00"))
	}
	if !slices.IsSorted(keys) {
		t.Fatalf("diagnostics are not sorted: %#v", first)
	}
	after, err := json.Marshal(struct {
		Manifests []Manifest
		Options   ManifestCheckOptions
	}{input, options})
	if err != nil || string(before) != string(after) {
		t.Fatalf("checker changed caller-owned input: %v", err)
	}
}

func checkManifestFixture(t *testing.T, key string) Manifest {
	t.Helper()
	manifest, err := DecodeManifest(strings.NewReader(strings.ReplaceAll(payrollManifest, "payroll", key)))
	if err != nil {
		t.Fatal(err)
	}
	manifest.Requires = Dependencies{Modules: []string{}, Bindings: []string{}}
	manifest.Enhances = Dependencies{}
	manifest.RuntimeRequires, manifest.Env = []string{}, []EnvVar{}
	return manifest
}

func manifestCheckOptions() ManifestCheckOptions {
	return ManifestCheckOptions{StarterVersion: "1.0.0", CoreBindings: map[string]bool{"goravel.config": true, "workspace.registry": true}}
}

func requireNoManifestDiagnostics(t *testing.T, diagnostics []Diagnostic) {
	t.Helper()
	if diagnostics == nil || len(diagnostics) != 0 {
		t.Fatalf("want a nonnil empty diagnostic slice, got %#v", diagnostics)
	}
}

func requireManifestDiagnostic(t *testing.T, diagnostics []Diagnostic, code, owner string, details ...string) {
	t.Helper()
	for _, diagnostic := range diagnostics {
		if diagnostic.Code != code || owner != "" && diagnostic.Module != owner {
			continue
		}
		matches := true
		for _, detail := range details {
			matches = matches && strings.Contains(diagnostic.Message, detail)
		}
		if matches {
			if diagnostic.Path != "module.json" {
				t.Fatalf("pure checker invented module placement: %#v", diagnostic)
			}
			return
		}
	}
	t.Fatalf("missing %s diagnostic for %q identifying %q; got %#v", code, owner, details, diagnostics)
}
