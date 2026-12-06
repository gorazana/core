package upgradepkg

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"testing"
)

type storageFieldMigration struct {
	path, owner, before, after, id string
}

func storageFieldMigrations() []storageFieldMigration {
	const prefix = "v0.8.0-step5-api-console-moduletools-"
	return []storageFieldMigration{
		{"catalogue", "ScopedNames", "Landlord", "Installation", prefix + "catalogue-scopednames-landlord"},
		{"purge", "Target", "LandlordTables", "InstallationTables", prefix + "purge-target-landlordtables"},
		{"purge", "Target", "LandlordMigrations", "InstallationMigrations", prefix + "purge-target-landlordmigrations"},
	}
}

func TestV080StorageFieldMigrationRecords(t *testing.T) {
	set := stagingReleaseV080(t)
	guide, err := os.ReadFile("../../docs/guide/upgrade-v0.8.0.md")
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range storageFieldMigrations() {
		t.Run(field.path+"/"+field.before, func(t *testing.T) {
			matches := 0
			for _, rule := range set.Rules {
				if rule.ID != field.id {
					continue
				}
				matches++
				change := "./console/moduletools/" + field.path + "." + field.owner + "." + field.before + ": removed"
				if rule.Kind != "remove" || rule.Package != "github.com/gorazana/core/console/moduletools/"+field.path || rule.Symbol != field.owner+"."+field.before || rule.Change != change || rule.Step != 5 {
					t.Fatalf("incorrect field migration identity: %+v", rule)
				}
				if rule.Guide != "docs/guide/upgrade-v0.8.0.md#retained-storage" || !strings.Contains(rule.Replacement, field.owner+"."+field.after) || !strings.Contains(string(guide), "<a id=\"retained-storage\"></a>") || !strings.Contains(string(log), "- `"+change+"`.") {
					t.Fatalf("field migration lacks its exact replacement and release guidance: %+v", rule)
				}
			}
			if matches != 1 {
				t.Fatalf("field migration records = %d; want exactly one", matches)
			}
		})
	}
}

func TestV080StorageFieldMigrationsFollowExactBindings(t *testing.T) {
	for _, field := range storageFieldMigrations() {
		for _, form := range []string{"literal", "import alias", "dot import", "selector", "local type alias"} {
			t.Run(field.path+"/"+field.before+"/"+form, func(t *testing.T) {
				importPath := "github.com/gorazana/core/console/moduletools/" + field.path
				imports, qualifier := strconv.Quote(importPath), field.path+"."
				if form == "import alias" {
					imports, qualifier = "storage "+imports, "storage."
				}
				if form == "dot import" {
					imports, qualifier = ". "+imports, ""
				}
				body := "var _ = " + qualifier + field.owner + "{" + field.before + ": nil}"
				if form == "selector" {
					body = "func use(value " + qualifier + field.owner + ") { _ = value." + field.before + " }"
				}
				if form == "local type alias" {
					body = "type Storage = " + qualifier + field.owner + "; var _ = Storage{" + field.before + ": nil}"
				}
				raw := []byte("package consumer\nimport " + imports + "\n" + body + "\n")
				reports := storageFieldPlan(t, raw)
				if len(reports) != 1 || reports[0].RuleID != field.id || reports[0].Advisory || reports[0].Release != "v0.8.0" || reports[0].Guide != "docs/guide/upgrade-v0.8.0.md#retained-storage" {
					t.Fatalf("removed field must receive one exact blocking migration: %+v", reports)
				}
				at := bytes.Index(raw, []byte(field.before))
				prefix := string(raw[:at])
				line, column := strings.Count(prefix, "\n")+1, len(prefix)-strings.LastIndex(prefix, "\n")
				if reports[0].File != "consumer.go" || reports[0].Line != line || reports[0].Column != column {
					t.Fatalf("diagnostic location = %+v; want %d:%d", reports[0], line, column)
				}
			})
		}
	}
}

func TestV080StorageFieldMigrationsPreserveOtherOwnersAndWireLabels(t *testing.T) {
	for _, field := range storageFieldMigrations() {
		for _, form := range []string{"current field", "local owner", "different owner", "different package"} {
			t.Run(field.path+"/"+field.before+"/"+form, func(t *testing.T) {
				importPath := "github.com/gorazana/core/console/moduletools/" + field.path
				body := "import storage " + strconv.Quote(importPath) + "\nvar _ = storage." + field.owner + "{" + field.after + ": nil}"
				switch form {
				case "local owner":
					body = "type " + field.owner + " struct { " + field.before + " []string }; var _ = " + field.owner + "{" + field.before + ": nil}"
				case "different owner":
					body = "import _ " + strconv.Quote(importPath) + "\ntype Other struct { " + field.before + " []string }; var _ = Other{" + field.before + ": nil}"
				case "different package":
					body = "import storage " + strconv.Quote(importPath+"extra") + "\nvar _ = storage." + field.owner + "{" + field.before + ": nil}"
				}
				raw := []byte("package consumer\n" + body + "\nconst oldWire = `{" + `"landlord":[],"tenant":[]` + "}`\n")
				if reports := storageFieldPlan(t, raw); len(reports) != 0 {
					t.Fatalf("unrelated owner, current field or retained wire label was migrated: %+v", reports)
				}
			})
		}
	}
	raw := []byte("package consumer\nimport \"github.com/gorazana/core/console/moduletools/purge\"\nvar _ = purge.Dependencies{Landlord: nil}\n")
	if reports := storageFieldPlan(t, raw); len(reports) != 0 {
		t.Fatalf("existing purge store port was renamed: %+v", reports)
	}
}

func storageFieldPlan(t *testing.T, raw []byte) []Diagnostic {
	t.Helper()
	before := bytes.Clone(raw)
	edits, all, err := Plan([]Source{{File: "consumer.go", Data: raw}}, stagingReleaseV080(t))
	if err != nil || len(edits) != 0 || !bytes.Equal(before, raw) {
		t.Fatalf("field migration must preserve source for manual review: edits=%+v error=%v", edits, err)
	}
	var reports []Diagnostic
	for _, report := range all {
		for _, field := range storageFieldMigrations() {
			if report.RuleID == field.id {
				reports = append(reports, report)
			}
		}
	}
	return reports
}
