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
		if o.Version != "v0.7.0" || o.Dir != "school" {
			t.Fatalf("profile options %+v", o)
		}
		return nil
	}
	add := func(o apppackages.Options, packages []string) error {
		if !created || o.Dir != "school" || !reflect.DeepEqual(packages, []string{"github.com/gorazana/defender@v0.3.1-0.20261202085018-0a95fb09ae96", "github.com/gorazana/tenancy@v0.3.1-0.20261202084828-7e1c8e7d4be5"}) {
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
