package main

import (
	"reflect"
	"testing"

	"github.com/gorazana/core/internal/appinit"
	"github.com/gorazana/core/internal/apppackages"
)

func TestEducationProfilePins(t *testing.T) {
	created := false
	create := func(o appinit.Options) error {
		created = true
		if o.Version != "v0.9.0" || o.Dir != "school" {
			t.Fatalf("profile options %+v", o)
		}
		return nil
	}
	add := func(o apppackages.Options, packages []string) error {
		if !created || o.Dir != "school" || !reflect.DeepEqual(packages, []string{"github.com/gorazana/defender@v0.5.1-0.20261208200908-dbfca843eebc", "github.com/gorazana/tenancy@v0.5.1-0.20261208200749-773b57c37210"}) {
			t.Fatalf("profile installation: %v %v", o, packages)
		}
		return nil
	}
	for _, name := range []string{"missing", "../education"} {
		if err := installProfile(appinit.Options{Dir: "school"}, name, create, add); err == nil || created {
			t.Fatal("created unknown profile", name)
		}
	}
	if err := installProfile(appinit.Options{Dir: "school"}, "education", create, add); err != nil {
		t.Fatal(err)
	}
}
