package database

import (
	"reflect"
	"testing"

	"github.com/gorazana/core/module"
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


func TestOwnedAppMatchesTheModuleAppAndItsNamedApps(t *testing.T) {
	condition, args := OwnedApp("app_key", module.PurgeRequest{Module: "pay_roll", Names: []string{"legacy-app"}})
	if condition != `(app_key = ? OR app_key LIKE ? ESCAPE '\' OR app_key IN ?)` || args[0] != "pay_roll" || args[1] != `pay\_roll-%` {
		t.Fatalf("condition %q args %v", condition, args)
	}
}
