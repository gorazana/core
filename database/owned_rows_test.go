package database

import (
	"reflect"
	"testing"

	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/gorazana/core/module"
)

func TestPurgePredicatesSelectOnlyModuleOwnedRows(t *testing.T) {
	db, err := gorm.Open(gormlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.Exec("CREATE TABLE purge_records (name TEXT PRIMARY KEY)").Error; err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pay_roll.runs.default", "extra.name", "payXroll.runs.default", "pay_roll", "pay_rollx.runs", "extra.name.more", "", ".x", "-x"} {
		if err := db.Exec("INSERT INTO purge_records (name) VALUES (?)", name).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		name  string
		where func(string, module.PurgeRequest) (string, []any)
		req   module.PurgeRequest
		want  []string
	}{
		{"namespace and named record", OwnedBy, module.PurgeRequest{Module: "pay_roll", Names: []string{"extra.name"}}, []string{"extra.name", "pay_roll.runs.default"}},
		{"exact names only", OwnedBy, module.PurgeRequest{Module: "pay_roll", Names: []string{"extra.name"}, ExactNames: true}, []string{"extra.name"}},
		{"empty exact names", OwnedBy, module.PurgeRequest{Module: "pay_roll", ExactNames: true}, []string{}},
		{"app and named record", OwnedApp, module.PurgeRequest{Module: "pay_roll", Names: []string{"extra.name"}}, []string{"extra.name", "pay_roll"}},
		{"namespace without module", OwnedBy, module.PurgeRequest{}, []string{}},
		{"namespace names without module", OwnedBy, module.PurgeRequest{Names: []string{"extra.name"}}, []string{}},
		{"namespace exact names without module", OwnedBy, module.PurgeRequest{Names: []string{"extra.name"}, ExactNames: true}, []string{}},
		{"app without module", OwnedApp, module.PurgeRequest{}, []string{}},
		{"app names without module", OwnedApp, module.PurgeRequest{Names: []string{"extra.name"}}, []string{}},
		{"app exact names without module", OwnedApp, module.PurgeRequest{Names: []string{"extra.name"}, ExactNames: true}, []string{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			condition, args := test.where("name", test.req)
			got := []string{}
			if err := db.Table("purge_records").Where(condition, args...).Order("name").Pluck("name", &got).Error; err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("selected rows = %v, want %v", got, test.want)
			}
		})
	}
}
