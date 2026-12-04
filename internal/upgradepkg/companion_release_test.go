package upgradepkg

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"testing"
)

const (
	defenderAccountRule = "v0.8.0-step5-defender-account-personal-data"
	defenderMemberRule  = "v0.8.0-step5-defender-member-permissions-registered"
	defenderInstallRule = "v0.8.0-step5-defender-install-registered-permissions"
	defenderSearchRule  = "v0.8.0-step5-defender-users-search-kind"
)

// These four declarations were public at Defender v0.4.0 (ee7fd4801c8220f0bc3a3950e38c9cf1e29f0e8b).
// Defender #2 handed their migration to C3; its reviewed source is
// 5dec932780757b9b69afd22cd7c174d7c42bfc00. The relative change paths are
// Defender's, while Package must identify its exact external import path.
func TestV080DefenderPublishedMigrationRecords(t *testing.T) {
	expected := map[string]struct{ path, symbol, kind, change, anchor string }{
		defenderAccountRule: {
			"providers", "AccountPersonalData", "manual",
			"./providers.AccountPersonalData: changed from func() github.com/gorazana/core/contracts.PersonalDataProvider to func(github.com/goravel/framework/contracts/foundation.Application) github.com/gorazana/core/contracts.PersonalDataProvider",
			"defender-application-ownership",
		},
		defenderMemberRule: {
			"documents", "MemberPermissions.Registered", "remove",
			"./documents.MemberPermissions.Registered: removed",
			"defender-application-ownership",
		},
		defenderInstallRule: {
			"database/repositories", "InstallRegisteredPermissions", "manual",
			"./database/repositories.InstallRegisteredPermissions: changed from func(context.Context, []github.com/gorazana/core/contracts.PermissionDefinition, bool) (int, error) to func(context.Context, github.com/goravel/framework/contracts/foundation.Application, []github.com/gorazana/core/contracts/security.Permission, bool) (int, error)",
			"defender-application-ownership",
		},
		defenderSearchRule: {
			"providers", "UsersSearchKind", "remove", "./providers.UsersSearchKind: removed", "defender-search",
		},
	}
	guide, err := os.ReadFile("../../docs/guide/upgrade-v0.8.0.md")
	if err != nil {
		t.Fatal(err)
	}
	changelog, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	_, release, found := strings.Cut(string(changelog), "\n## v0.8.0 ")
	if !found {
		t.Fatal("missing v0.8.0 changelog")
	}
	release, _, _ = strings.Cut(release, "\n## ")
	_, breaking, found := strings.Cut(release, "### Breaking\n")
	if !found {
		t.Fatal("companion changes lack Breaking evidence")
	}
	breaking, _, _ = strings.Cut(breaking, "\n### ")
	for _, rule := range stagingReleaseV080(t).Rules {
		if !strings.HasPrefix(rule.Package, "github.com/gorazana/defender/") {
			continue
		}
		want, ok := expected[rule.ID]
		if !ok {
			t.Fatalf("unreviewed or repeated Defender migration: %+v", rule)
		}
		if rule.Package != "github.com/gorazana/defender/"+want.path || rule.Symbol != want.symbol || rule.Kind != want.kind || rule.Change != want.change || rule.Step != 5 {
			t.Fatalf("wrong published API identity: %+v", rule)
		}
		if rule.Guide != "docs/guide/upgrade-v0.8.0.md#"+want.anchor || !strings.Contains(string(guide), "<a id=\""+want.anchor+"\"></a>") || !strings.Contains(breaking, "- `"+rule.Change+"`.") {
			t.Fatalf("companion migration lacks its own guide and Breaking entry: %+v", rule)
		}
		delete(expected, rule.ID)
	}
	if len(expected) != 0 {
		t.Fatalf("missing published Defender migrations: %v", expected)
	}
}

func TestV080DefenderFunctionImportsRequireManualApplicationSelection(t *testing.T) {
	set := stagingReleaseV080(t)
	for _, api := range []struct{ rule, path, name, oldCall, newCall string }{
		{defenderAccountRule, "providers", "providers", "AccountPersonalData()", "AccountPersonalData(nil)"},
		{defenderInstallRule, "database/repositories", "repositories", "InstallRegisteredPermissions(nil, nil, true)", "InstallRegisteredPermissions(nil, nil, nil, true)"},
	} {
		for _, form := range []struct{ name, alias, qualifier string }{
			{"ordinary", "", api.name + "."},
			{"alias", "access ", "access."},
			{"dot", ". ", ""},
			{"blank", "_ ", ""},
			{"unused", "", ""},
			{"already adapted", "access ", "access."},
		} {
			t.Run(api.path+"/"+form.name, func(t *testing.T) {
				path := "github.com/gorazana/defender/" + api.path
				body := ""
				if form.name != "blank" && form.name != "unused" {
					call := api.oldCall
					if form.name == "already adapted" {
						call = api.newCall
					}
					body = "func use() { " + form.qualifier + call + " }\n"
				}
				raw := []byte("package consumer\nimport " + form.alias + strconv.Quote(path) + "\n" + body)
				reports := defenderMigrationPlan(t, raw, set)
				if len(reports) != 1 {
					t.Fatalf("exact imported API must report one manual advisory: %+v", reports)
				}
				assertDefenderDiagnostic(t, raw, reports[0], set, api.rule, strconv.Quote(path), true)
			})
		}
	}
}

func TestV080DefenderRemovedAPIsFollowExactBindings(t *testing.T) {
	set := stagingReleaseV080(t)
	for _, tc := range []struct{ name, imports, body, rule, needle string }{
		{"member literal", `"github.com/gorazana/defender/documents"`, `var _ = documents.MemberPermissions{Registered: nil}`, defenderMemberRule, "Registered"},
		{"member alias", `access "github.com/gorazana/defender/documents"`, `var _ = &access.MemberPermissions{Registered: nil}`, defenderMemberRule, "Registered"},
		{"member dot import", `. "github.com/gorazana/defender/documents"`, `var _ = MemberPermissions{Registered: nil}`, defenderMemberRule, "Registered"},
		{"member typed selector", `access "github.com/gorazana/defender/documents"`, `func use(p access.MemberPermissions) { _ = p.Registered }`, defenderMemberRule, "Registered"},
		{"member local alias", `access "github.com/gorazana/defender/documents"`, `type Installer = access.MemberPermissions; var _ = Installer{Registered: nil}`, defenderMemberRule, "Registered"},
		{"search constant", `"github.com/gorazana/defender/providers"`, `var _ = providers.UsersSearchKind`, defenderSearchRule, "providers.UsersSearchKind"},
		{"search alias", `access "github.com/gorazana/defender/providers"`, `var _ = access.UsersSearchKind`, defenderSearchRule, "access.UsersSearchKind"},
		{"search dot import", `. "github.com/gorazana/defender/providers"`, `var _ = UsersSearchKind`, defenderSearchRule, "UsersSearchKind"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte("package consumer\nimport " + tc.imports + "\n" + tc.body + "\n")
			reports := defenderMigrationPlan(t, raw, set)
			want := 1
			if tc.rule == defenderSearchRule {
				// The same providers import also carries AccountPersonalData's
				// advisory; it must not mask the located constant removal.
				want++
			}
			if len(reports) != want {
				t.Fatalf("missing or unrelated API diagnostics: %+v", reports)
			}
			for _, report := range reports {
				if report.Advisory {
					assertDefenderDiagnostic(t, raw, report, set, defenderAccountRule, `"github.com/gorazana/defender/providers"`, true)
				} else {
					assertDefenderDiagnostic(t, raw, report, set, tc.rule, tc.needle, false)
				}
			}
		})
	}
}

func TestV080DefenderMigrationsLeaveUnrelatedNamesAndDataAlone(t *testing.T) {
	set := stagingReleaseV080(t)
	for _, tc := range []struct{ name, source string }{
		{"local names", `type MemberPermissions struct { Registered any }; var _ = MemberPermissions{Registered: nil}; const UsersSearchKind = "access.users"; func AccountPersonalData() {}; func InstallRegisteredPermissions() {}`},
		{"different field owner", `import "github.com/gorazana/defender/documents"; type Other struct { Registered any }; var _ = Other{Registered: nil}; var _ = documents.MemberPermissions{App: nil}`},
		{"import suffix", `import access "github.com/gorazana/defender/documentsextra"; var _ = access.MemberPermissions{Registered: nil}`},
		{"import subpackage", `import access "github.com/gorazana/defender/providers/extra"; var _ = access.UsersSearchKind; var _ = access.AccountPersonalData`},
		{"other owner", `import access "example.test/defender/database/repositories"; var _ = access.InstallRegisteredPermissions`},
		{"document identifiers", `const SourceID = "access.tenant_accounts"; const TargetID = "access.tenant_accounts"; const ExportID = "access.tenant_accounts"; const Kind = "access.users"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := []byte("package consumer\n" + tc.source + "\n")
			if reports := defenderMigrationPlan(t, raw, set); len(reports) != 0 {
				t.Fatalf("unrelated source acquired a Defender migration: %+v", reports)
			}
		})
	}
}

func TestV080DefenderAdaptedCallersHaveNoBlockingMigration(t *testing.T) {
	set := stagingReleaseV080(t)
	raw := []byte(`package consumer
import (
	"context"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/contracts/security"
	access "github.com/gorazana/defender/providers"
	"github.com/gorazana/defender/documents"
	"github.com/gorazana/defender/database/repositories"
)
func prepare(app foundation.Application, ctx context.Context, definitions []security.Permission, grantOwner bool) {
	_ = access.AccountPersonalData(app)
	_ = documents.MemberPermissions{App: app}
	_, _ = repositories.InstallRegisteredPermissions(ctx, app, definitions, grantOwner)
	_ = access.UsersSearchName
	_ = access.TenantAccountKind
	_ = access.InstallationAccountKind
}
`)
	reports := defenderMigrationPlan(t, raw, set)
	if len(reports) != 2 {
		t.Fatalf("adapted caller must retain only the two import advisories: %+v", reports)
	}
	for _, report := range reports {
		switch report.RuleID {
		case defenderAccountRule:
			assertDefenderDiagnostic(t, raw, report, set, report.RuleID, `"github.com/gorazana/defender/providers"`, true)
		case defenderInstallRule:
			assertDefenderDiagnostic(t, raw, report, set, report.RuleID, `"github.com/gorazana/defender/database/repositories"`, true)
		default:
			t.Fatalf("adapted caller still has a blocking or unrelated diagnostic: %+v", report)
		}
	}
}

func defenderMigrationPlan(t *testing.T, raw []byte, set RuleSet) []Diagnostic {
	t.Helper()
	before := bytes.Clone(raw)
	edits, reports, err := Plan([]Source{{File: "consumer.go", Data: raw}}, set)
	if err != nil || len(edits) != 0 || !bytes.Equal(before, raw) {
		t.Fatalf("Defender migration must leave application, permissions, grants and identifiers manual: edits=%+v error=%v", edits, err)
	}
	return reports
}

func assertDefenderDiagnostic(t *testing.T, raw []byte, report Diagnostic, set RuleSet, id, needle string, advisory bool) {
	t.Helper()
	var rule Rule
	for _, candidate := range set.Rules {
		if candidate.ID == id {
			rule = candidate
			break
		}
	}
	at := bytes.Index(raw, []byte(needle))
	if rule.ID == "" || at < 0 {
		t.Fatalf("missing expected rule or fixture reference: %s %q", id, needle)
	}
	prefix := string(raw[:at])
	line, column := strings.Count(prefix, "\n")+1, len(prefix)-strings.LastIndex(prefix, "\n")
	if report.File != "consumer.go" || report.Line != line || report.Column != column || report.RuleID != id || report.Release != "v0.8.0" || report.Advisory != advisory || report.Guide != rule.Guide || !strings.Contains(report.Message, rule.Replacement) {
		t.Fatalf("wrong located manual migration: %+v; want %s:%d:%d %s advisory=%v", report, "consumer.go", line, column, id, advisory)
	}
}
