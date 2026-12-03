package archtest

import "testing"

func TestNameRulesRejectModuleSpecifics(t *testing.T) {
	cases := []struct{ rule, path, bad, good string }{
		{"B-1", "database/model.go", "type LandlordAccount struct{}", "type Account struct{}"},
		{"B-2", "http/routes.go", "const route = \"/login\"", "const route = \"/core/sign-in\""},
		{"B-3", "contracts/security/identity.go", "const IdentityBinding = \"access.identity\"", "const IdentityBinding = \"security.identity\""},
		{"B-4", "database/migrations/create.go", "func up(s interface{Create(string,func())}) { s.Create(\"permissions\",func(){}) }", "func up(s interface{Create(string,func())}) { s.Create(\"core_events\",func(){}) }"},
		{"B-5", "module/base.go", "var modules = map[string]bool{\"access\":true,\"tenancy\":true}", "var modes = []string{\"read\",\"write\"}"},
		{"B-7", "database/model.go", "type Department struct{}", "type Unit struct{}"},
	}
	for _, tc := range cases {
		t.Run(tc.rule, func(t *testing.T) {
			for _, example := range []struct {
				name, source string
				want         bool
			}{{"bad", tc.bad, true}, {"good", tc.good, false}} {
				t.Run(example.name, func(t *testing.T) {
					a := parseFixture(t, map[string]string{tc.path: "package sample\n" + example.source + "\n"}, true)
					a.checkNames()
					assertABFRule(t, a, tc.rule, example.want)
				})
			}
		})
	}
}

func TestNameRulesContractDirectoryInventory(t *testing.T) {
	for _, path := range []string{"contracts/legacy.go", "contracts/finance/accounts.go"} {
		a := parseFixture(t, map[string]string{path: "package sample\n"}, true)
		a.checkNames()
		assertABFRule(t, a, "B-6", true)
	}
	for _, path := range []string{"contracts/security/identity.go", "contracts/units/directory.go", "contracts/files/fake/fake.go"} {
		a := parseFixture(t, map[string]string{path: "package sample\n"}, true)
		a.checkNames()
		assertABFRule(t, a, "B-6", false)
	}
}

func TestNameRulesRecognizeWordBoundaries(t *testing.T) {
	for _, source := range []string{"type MyLandlordID uint64", "var value = \"finance/report\"", "var value = \"starter_module\""} {
		a := parseFixture(t, map[string]string{"database/value.go": "package database\n" + source + "\n"}, true)
		a.checkNames()
		assertABFRule(t, a, "B-1", true)
	}
	for _, source := range []string{"type Encohorted struct{}", "var value = \"superlandlordship\"", "var hr = 2"} {
		a := parseFixture(t, map[string]string{"database/value.go": "package database\n" + source + "\n"}, true)
		a.checkNames()
		assertABFRule(t, a, "B-1", false)
	}
}

func TestNameRulesPathsAndDocumentExclusion(t *testing.T) {
	for _, path := range []string{"database/landlord_pool.go", "contracts/hr/pay.go"} {
		a := parseFixture(t, map[string]string{path: "package sample\n"}, true)
		a.checkNames()
		assertABFRule(t, a, "B-1", true)
	}
	a := parseFixture(t, map[string]string{"docs/landlord.go": "package docs\nvar x = \"access.identity\"\n"}, true)
	a.checkNames()
	assertABFRule(t, a, "B-1", false)
}

func TestNameRulesAllForeignRoutePatterns(t *testing.T) {
	for _, value := range []string{"access.dashboard.view", "/login", "/logout", "/account", "/admin/accounts", "custom/auth/Login"} {
		a := parseFixture(t, map[string]string{"http/route.go": "package http\nvar route = `" + value + "`\n"}, true)
		a.checkNames()
		assertABFRule(t, a, "B-2", true)
	}
}

func TestNameRulesBindingConstantsAndSQLTables(t *testing.T) {
	a := parseFixture(t, map[string]string{"contracts/security/port.go": "package security\nconst prefix = \"access.\"\nconst LoginBinding = prefix + \"login\"\n"}, true)
	a.checkNames()
	assertABFRule(t, a, "B-3", true)
	for _, name := range []string{"permissions", "core_events", "sessions"} {
		a := parseFixture(t, map[string]string{"database/migrations/create.go": "package migrations\nvar sql = `CREATE TABLE IF NOT EXISTS \"" + name + "\" (id integer)`\n"}, true)
		a.checkNames()
		assertABFRule(t, a, "B-4", name == "permissions")
	}
}

func TestNameRulesUnitsBindingOwner(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		want        bool
	}{
		{"units_owner", `"units.directory"`, false},
		{"units_constant_expression", `"units." + "directory"`, false},
		{"existing_core_owner", `"core.directory"`, false},
		{"foreign_owner", `"custom.directory"`, true},
		{"lookalike_owner", `"unitsx.directory"`, true},
		{"prefixed_owner", `"xunits.directory"`, true},
		{"singular_owner", `"unit.directory"`, true},
		{"wrong_case", `"Units.directory"`, true},
		{"missing_separator", `"units"`, true},
		{"empty_name", `"units."`, true},
		{"empty_owner", `".directory"`, true},
		{"empty_binding", `""`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{
				"contracts/units/directory.go": "package units\nconst DirectoryBinding = " + tc.value + "\n",
			}, true)
			a.checkNames()
			assertABFRule(t, a, "B-3", tc.want)
		})
	}
}

func TestNameRulesDoNotMistakeStructFieldsForModuleLists(t *testing.T) {
	a := parseFixture(t, map[string]string{"module/config.go": "package module\ntype Config struct{ Name string }; var value = Config{Name:\"native\"}\n"}, true)
	a.checkNames()
	assertABFRule(t, a, "B-5", false)
}

func TestNameRulesMigrationSQLForms(t *testing.T) {
	for _, tc := range []struct {
		sql  string
		want bool
	}{
		{`CREATE TEMPORARY TABLE permissions (id integer)`, true},
		{`CREATE TABLE public.permissions (id integer)`, true},
		{`CREATE TABLE "public"."core_events" (id integer)`, false},
		{`CREATE TABLE [main].[core_events] (id integer)`, false},
		{`CREATE TABLE core_%s (id integer)`, true},
	} {
		a := parseFixture(t, map[string]string{"database/migrations/create.go": "package migrations\nvar sql = `" + tc.sql + "`\n"}, true)
		a.checkNames()
		assertABFRule(t, a, "B-4", tc.want)
	}
}
