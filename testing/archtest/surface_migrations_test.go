package archtest

import "testing"

func TestSurfaceMigrationConstantRangeUsesExactVariable(t *testing.T) {
	for _, tt := range []struct{ name, body, want string }{
		{"literal range", `for _,name:=range []string{"core_one","core_two"}{s.Create(name,nil)}`, "core_one\ncore_two\n"},
		{"shadow does not replace range", `for _,name:=range []string{"core_one","core_two"}{{name:="not_a_table";unrelated{}.Create(name)};s.Create(name,nil)}`, "core_one\ncore_two\n"},
		{"assigned loop variable is computed", `for _,name:=range []string{"core_one","core_two"}{name=changed();s.Create(name,nil)}`, "\n"},
		{"parenthesized assigned loop variable is computed", `for _,name:=range []string{"core_one","core_two"}{(name)=changed();s.Create(name,nil)}`, "\n"},
		{"escaped loop variable is computed", `for _,name:=range []string{"core_one","core_two"}{mutate(&name);s.Create(name,nil)}`, "\n"},
		{"reused variable is not isolated", `var name string;for _,name=range []string{"core_one","core_two"}{s.Create(name,nil)}`, "\n"},
		{"shadow used by Create is not range variable", `for _,name:=range []string{"core_one","core_two"}{_=name;{name:=changed();s.Create(name,nil)}}`, "\n"},
		{"another range is not table evidence", `for _,name:=range []string{"not_a_table"}{unrelated{}.Create(name)}`, "\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{
				"database/migrations/items.go": `package migrations
import "github.com/goravel/framework/contracts/database/schema"
type unrelated struct{}
func(unrelated)Create(string){}
func changed()string{return "dynamic"}
func mutate(name *string){*name=changed()}
func Up(s schema.Schema){` + tt.body + `}
`,
			}, true)
			if got := surfaceInventory(a)["tables.txt"]; got != tt.want {
				t.Fatalf("table inventory = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSurfaceMigrationNamedCallbackOutsideMigrationDirectory(t *testing.T) {
	a := packageTypedMigrationFixture(t, `
func up(ctx context.Context,s schema.Schema)error{return s.Create("sample_items",nil)}
var item=database.ScopedMigration{Signature:"items",Up:up}
func Register(){database.ScopedMigrations.Add(nil,item)}
`)
	a.checkPackage()
	if packageHasRule(a, "P-4") {
		t.Fatalf("named callback should have static package evidence: %+v", a.findings)
	}
	if got := surfaceInventory(a)["tables.txt"]; got != "sample_items\n" {
		t.Fatalf("registered named callback missing from table surface: got %q", got)
	}
}
