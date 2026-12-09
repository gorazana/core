package archtest

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPackageTableBaselines(t *testing.T) {
	const fixtureEnvironment = "GORAZANA_ARCHTEST_TABLE_BASELINE_DIR"
	const baselineEnvironment = "GORAZANA_ARCHTEST_TABLE_BASELINE_PATH"
	if dir := os.Getenv(fixtureEnvironment); dir != "" {
		Package(t, Options{Key: "invoices", Dir: dir, BaselineDir: os.Getenv(baselineEnvironment)})
		return
	}
	loaderOfflineEnvironment(t)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	known := finding{Rule: "P-3", Path: "module.json", Symbol: "storage.installation", Detail: "registered name must start with invoices_: orders"}
	for _, test := range []struct {
		name, baselineDir, want string
		tables, created         []string
		baseline                []finding
	}{
		{name: "new unprefixed table", tables: []string{"orders"}, created: []string{"orders"}, want: "P-3 module.json:0 [storage.installation] registered name must start with invoices_: orders"},
		{name: "new prefixed table", tables: []string{"invoices_orders"}, created: []string{"invoices_orders"}},
		{name: "recorded historical table", tables: []string{"orders"}, created: []string{"orders"}, baseline: []finding{known}},
		{name: "relative baseline directory", baselineDir: "architecture/known", tables: []string{"orders"}, created: []string{"orders"}, baseline: []finding{known}},
		{name: "absolute baseline directory", baselineDir: "absolute", tables: []string{"orders"}, created: []string{"orders"}, baseline: []finding{known}},
		{name: "removed table is stale", baseline: []finding{known}, want: "stale table baseline"},
		{name: "renamed table is stale", tables: []string{"invoices_orders"}, created: []string{"invoices_orders"}, baseline: []finding{known}, want: "stale table baseline"},
		{name: "duplicate record is stale", tables: []string{"orders"}, created: []string{"orders"}, baseline: []finding{known, known}, want: "stale table baseline"},
		{name: "new table alongside historical table", tables: []string{"orders", "payments"}, created: []string{"orders", "payments"}, baseline: []finding{known}, want: "registered name must start with invoices_: payments"},
		{name: "undeclared table write", tables: []string{"orders"}, created: []string{"orders", "foreign_orders"}, baseline: []finding{known}, want: "registered name must start with invoices_: foreign_orders"},
	} {
		t.Run(test.name, func(t *testing.T) {
			tables, err := json.Marshal(test.tables)
			if err != nil {
				t.Fatal(err)
			}
			if test.tables == nil {
				tables = []byte("[]")
			}
			var source strings.Builder
			source.WriteString("package migrations\ntype schema struct{}\nfunc(schema) Create(string, any) error { return nil }\nfunc Up() error {\n")
			for _, name := range test.created {
				fmt.Fprintf(&source, "if err := (schema{}).Create(%q, nil); err != nil { return err }\n", name)
			}
			source.WriteString("return nil\n}\n")
			dir := writeLoaderModule(t, t.TempDir(), map[string]string{
				"go.mod":                        "module example.test/invoices\n\ngo 1.26.11\n",
				"module.json":                   `{"schema":2,"key":"invoices","package":"example.test/invoices","version":"0.9.0","core":"^0.9.0","title":"Invoices","summary":"Historical table control.","storage":{"installation":` + string(tables) + `}}`,
				"database/migrations/orders.go": source.String(),
			})
			selected := test.baselineDir
			if selected == "absolute" {
				selected = filepath.Join(t.TempDir(), "known")
			}
			baselineDir := selected
			if baselineDir == "" {
				baselineDir = "testing/archtest/baseline"
			}
			if !filepath.IsAbs(baselineDir) {
				baselineDir = filepath.Join(dir, baselineDir)
			}
			if err := writeBaselines(baselineDir, test.baseline); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, executable, "-test.run=^TestPackageTableBaselines$", "-test.v")
			command.Env = append(os.Environ(), fixtureEnvironment+"="+dir, baselineEnvironment+"="+selected)
			output, err := command.CombinedOutput()
			if ctx.Err() != nil {
				t.Fatalf("bounded package check did not finish: %v\n%s", ctx.Err(), output)
			}
			if test.want == "" {
				if err != nil {
					t.Fatalf("historical/prefixed table was rejected: %v\n%s", err, output)
				}
			} else if err == nil || !strings.Contains(string(output), test.want) {
				t.Fatalf("wanted %q failure, got %v\n%s", test.want, err, output)
			}
		})
	}
}

func TestPackageHistoricalTableBaselineDoesNotHideOtherRegistrations(t *testing.T) {
	a := packageRulesFixture(t, map[string]string{
		"module.json":                   packageSchema2(`,"storage":{"installation":["orders"]}`),
		"database/migrations/orders.go": `package migrations; type schema struct{}; func(schema)Create(string,any)error{return nil};func Up()error{return (schema{}).Create("orders",nil)}`,
		"providers/routes.go":           `package providers; import "github.com/gorazana/core/ui"; var Route=ui.RouteKey{Route:"foreign.orders"}`,
	})
	a.checkPackage()
	baseline := []finding{{Rule: "P-3", Path: "module.json", Symbol: "storage.installation", Detail: "registered name must start with sample_: orders"}}
	remaining := unbaselined(a.activeFindings(), baseline)
	if len(remaining) != 1 || remaining[0].Rule != "P-3" || remaining[0].Path != "providers/routes.go" || !strings.Contains(remaining[0].Detail, "foreign.orders") {
		t.Fatalf("table record must suppress only the declared table finding: %+v", remaining)
	}
}

func TestPackageHistoricalScopedTableBaselineKeepsMigrationParity(t *testing.T) {
	baseline := []finding{{Rule: "P-3", Path: "module.json", Symbol: "storage.scoped", Detail: "registered name must start with sample_: orders"}}
	for _, table := range []string{"orders", "sample_other", "foreign_orders"} {
		t.Run(table, func(t *testing.T) {
			a := packageRulesFixture(t, map[string]string{
				"module.json":                          packageSchema2(`,"storage":{"scoped":["orders"]}`),
				"database/migrations/scoped/orders.go": `package scoped; import("context";"github.com/goravel/framework/contracts/database/schema");func Up(ctx context.Context,s schema.Schema)error{return s.Create("` + table + `",nil)}`,
				"providers/migrations.go":              `package providers;import("github.com/gorazana/core/database";"example.com/sample/database/migrations/scoped");func Register(){database.ScopedMigrations.Add(r,database.ScopedMigration{Signature:"create_orders",Up:scoped.Up})}`,
			})
			a.checkPackage()
			remaining := unbaselined(a.activeFindings(), baseline)
			if table == "orders" && len(remaining) != 0 {
				t.Fatalf("declared historical scoped migration was rejected: %+v", remaining)
			}
			if table != "orders" && !packageHasRule(a, "P-4") {
				t.Fatalf("baseline hid migration/manifest parity: %+v", remaining)
			}
			if table == "foreign_orders" && (len(remaining) != 3 || !strings.Contains(remaining[0].Detail+remaining[1].Detail+remaining[2].Detail, "registered name must start with sample_: foreign_orders")) {
				t.Fatalf("historical table record hid undeclared source ownership: %+v", remaining)
			}
		})
	}
}

func TestPackageTableBaselineRequiresCurrentCanonicalRecord(t *testing.T) {
	current := finding{Rule: "P-3", Path: "module.json", Symbol: "storage.scoped", Detail: "registered name must start with sample_: orders"}
	for _, test := range []struct {
		name   string
		change func(*finding)
		stale  bool
	}{
		{"line moved", func(f *finding) { f.Line = 72 }, false},
		{"storage scope changed", func(f *finding) { f.Symbol = "storage.installation" }, true},
		{"unknown storage scope", func(f *finding) { f.Symbol = "storage.tenant" }, true},
		{"noncanonical manifest path", func(f *finding) { f.Path = "./module.json" }, true},
		{"advisory record", func(f *finding) { f.Warning = true }, true},
		{"different module key", func(f *finding) { f.Detail = "registered name must start with other_: orders" }, true},
		{"source method on storage receiver", func(f *finding) { f.Path = "providers/route.go" }, false},
		{"unrelated fixed P3", func(f *finding) { f.Path = "providers/route.go"; f.Symbol = "Route" }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			entry := current
			test.change(&entry)
			got := stalePackageTableBaselines([]finding{current}, []finding{entry})
			if (len(got) != 0) != test.stale {
				t.Fatalf("stale=%t, findings=%+v", test.stale, got)
			}
			for _, item := range got {
				if item.Rule != "P-3" || item.Warning || !strings.HasPrefix(item.Detail, "stale table baseline:") {
					t.Fatalf("stale baseline did not produce enforced P-3: %+v", item)
				}
			}
		})
	}
}
