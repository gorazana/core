package catalogue

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

// ADR 22 removes runtime-to-manifest synthesis. The declared export must
// preserve the schema 2 descriptor; observed registrations are a separate API.
func TestDeclaredExportPreservesCapabilitiesStorageOrderAndDefaults(t *testing.T) {
	alpha := declaredCheckFixture(t, "alpha", `
  "provides":[{"capability":"alpha.reader","version":"1.3"}],
  "requires":[{"capability":"beta.reader","range":"^1"},{"capability":"gamma.reader","range":"^1","optional":true}],
  "storage":{"installation":["alpha_parent","alpha_child"],"scoped":["alpha_scoped_parent","alpha_scoped_child"]},
  "env":[{"name":"ALPHA_FLAG","default":false},{"name":"ALPHA_KEY","secret":true}],
  "licences":["LICENSE"]`)
	input := []manifest.Manifest{alpha, declaredCheckFixture(t, "beta", ""), declaredCheckFixture(t, "gamma", "")}
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeDescriptions(bytes.NewReader(raw))
	if err != nil || !reflect.DeepEqual(got, input) {
		t.Fatalf("declared export changed metadata or order: %#v, %v", got, err)
	}
	got[0].Storage.Installation[0] = "alpha_changed"
	got[0].Env[0].Default[0] = 'x'
	got[0].Requires[0].Range = "^9"
	if alpha.Storage.Installation[0] != "alpha_parent" || string(alpha.Env[0].Default) != "false" || alpha.Requires[0].Range != "^1" {
		t.Fatal("decoded declaration aliases its source")
	}
}

func TestDeclaredExportRejectsFormerSynthesizedMetadata(t *testing.T) {
	for _, field := range []string{
		`"area":"records"`, `"runtimeRequires":[]`, `"settings":[]`, `"permissions":[]`,
		`"tables":{}`, `"migrations":{}`, `"seeders":{}`, `"routes":{}`, `"launcher":[]`,
		`"icons":[]`, `"catalogue":"alpha"`, `"registries":{}`, `"vocabulary":"neutral"`,
	} {
		t.Run(strings.SplitN(field, ":", 2)[0], func(t *testing.T) {
			raw, err := json.Marshal(declaredCheckFixture(t, "alpha", ""))
			if err != nil {
				t.Fatal(err)
			}
			input := "[" + strings.TrimSuffix(string(raw), "}") + "," + field + "}]"
			if _, err := DecodeDescriptions(strings.NewReader(input)); err == nil {
				t.Fatalf("removed runtime metadata was accepted: %s", field)
			}
		})
	}
}

func TestDeclaredExportPreservesTargetAndSyncEventsIndependently(t *testing.T) {
	declaration := declaredCheckFixture(t, "native", `"kind":"target",
  "target":{"files":[{"source":"stubs/main","destination":"cmd/native/main.go","template":true}],"modes":[{"name":"local","capabilities":["store.local"]}]},
  "sync":{"events":["native.notes.*"]}`)
	raw, err := json.Marshal([]manifest.Manifest{declaration})
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeDescriptions(bytes.NewReader(raw))
	if err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], declaration) {
		t.Fatalf("target or sync declaration changed: %#v, %v", got, err)
	}
	got[0].Target.Files[0].Destination = "cmd/changed/main.go"
	got[0].Sync.Events[0] = "native.changed.*"
	if declaration.Target.Files[0].Destination != "cmd/native/main.go" || declaration.Sync.Events[0] != "native.notes.*" {
		t.Fatal("decoded target or sync metadata aliases its descriptor")
	}
}
