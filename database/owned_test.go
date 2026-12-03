package database

import (
	"reflect"
	"testing"

	"github.com/gorazana/core/module"
	"github.com/ncruces/go-sqlite3/gormlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestOwnedByMatchesTheModuleNamespaceAndItsExactNames(t *testing.T) {
	condition, args := OwnedBy("key", module.PurgeRequest{Module: "ledger"})
	if condition != `key LIKE ? ESCAPE '\'` || !reflect.DeepEqual(args, []any{"ledger.%"}) {
		t.Fatalf("condition = %q, args = %v", condition, args)
	}
	condition, args = OwnedBy("type", module.PurgeRequest{Module: "cms", Names: []string{"public.pages"}})
	if condition != `(type LIKE ? ESCAPE '\' OR type IN ?)` || !reflect.DeepEqual(args, []any{"cms.%", []string{"public.pages"}}) {
		t.Fatalf("condition = %q, args = %v", condition, args)
	}
}

// "_" and "%" are LIKE wildcards. A key such as pay_roll must match only
// "pay_roll.…", never "payXroll.…"; the end-to-end purge test runs the
// escaped condition on SQLite and PostgreSQL.
func TestOwnedByEscapesLikeWildcards(t *testing.T) {
	_, args := OwnedBy("key", module.PurgeRequest{Module: "pay_roll"})
	if args[0] != `pay\_roll.%` {
		t.Fatalf("pattern = %q", args[0])
	}
	_, args = OwnedBy("key", module.PurgeRequest{Module: `a%b\c`})
	if args[0] != `a\%b\\c.%` {
		t.Fatalf("pattern = %q", args[0])
	}
}

func TestOwnedBySelectsOnlyTheNamespaceOrExactRecordedNames(t *testing.T) {
	db, err := gorm.Open(gormlite.Open(":memory:"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.Exec("CREATE TABLE purge_names (name TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pay_roll.runs.default", "external.name", "payXroll.runs.default", "pay_roll", "pay_rollx.runs", "external.name.more", ""} {
		if err := db.Exec("INSERT INTO purge_names(name) VALUES (?)", name).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, test := range []struct {
		name    string
		request module.PurgeRequest
		want    []string
	}{
		{"namespace and recorded", module.PurgeRequest{Module: "pay_roll", Names: []string{"external.name"}}, []string{"external.name", "pay_roll.runs.default"}},
		{"leftover exact names", module.PurgeRequest{Module: "pay_roll", Names: []string{"external.name"}, ExactNames: true}, []string{"external.name"}},
		{"leftover without names", module.PurgeRequest{Module: "pay_roll", ExactNames: true}, []string{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			condition, args := OwnedBy("name", test.request)
			var got []string
			if err := db.Table("purge_names").Where(condition, args...).Order("name").Pluck("name", &got).Error; err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("selected names = %v, want %v", got, test.want)
			}
		})
	}
}

func TestOwnedAppMatchesTheModuleAppAndItsNamedApps(t *testing.T) {
	condition, args := OwnedApp("app_key", module.PurgeRequest{Module: "pay_roll", Names: []string{"legacy-app"}})
	if condition != `(app_key = ? OR app_key LIKE ? ESCAPE '\' OR app_key IN ?)` || args[0] != "pay_roll" || args[1] != `pay\_roll-%` {
		t.Fatalf("condition %q args %v", condition, args)
	}
}
