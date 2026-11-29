package main

import (
	"reflect"
	"testing"
)

func TestPackageCommandArguments(t *testing.T) {
	for _, test := range []struct {
		args     []string
		dir      string
		packages []string
	}{
		{[]string{"gorazana/tenancy"}, ".", []string{"gorazana/tenancy"}},
		{[]string{"--dir", "app", "github.com/acme/inventory@v1.2.3"}, "app", []string{"github.com/acme/inventory@v1.2.3"}},
		{[]string{"inventory", "--dir=app", "orders"}, "app", []string{"inventory", "orders"}},
	} {
		options, packages, err := parsePackageArguments(test.args)
		if err != nil || options.Dir != test.dir || !reflect.DeepEqual(packages, test.packages) {
			t.Errorf("%v = %q, %v, %v", test.args, options.Dir, packages, err)
		}
	}
	for _, args := range [][]string{nil, {"--dir"}, {"--dir="}, {"--unknown", "inventory"}} {
		if _, _, err := parsePackageArguments(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}
