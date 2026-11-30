package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"reflect"

	"github.com/gorazana/core/ui"
	"github.com/gorazana/core/ui/examples"
	"github.com/gorazana/core/ui/examples/generated"
)

func main() {
	if len(os.Args) != 2 {
		fail(fmt.Errorf("usage: roundtrip <Node output JSON>"))
	}
	registry, err := examples.Candidate()
	if err != nil {
		fail(err)
	}
	expected, err := examples.Fixtures(registry)
	if err != nil {
		fail(err)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fail(err)
	}
	if err := ui.CheckJSON(data); err != nil {
		fail(err)
	}
	var actual map[ui.PageID]examples.Fixture
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&actual); err != nil {
		fail(err)
	}
	if len(actual) != len(expected) {
		fail(fmt.Errorf("roundtrip fixture count differs"))
	}
	for id, want := range expected {
		got, ok := actual[id]
		if !ok {
			fail(fmt.Errorf("missing roundtrip fixture %s", id))
		}
		page, err := registry.Page(id)
		if err != nil {
			fail(err)
		}
		if err := page.ValidateResponseJSON("", got.Response); err != nil {
			fail(err)
		}
		var concrete any
		switch id {
		case "access.authentication.login":
			concrete = &generated.AccessAuthenticationLoginResponse{}
		case "access.members.index":
			concrete = &generated.AccessMembersIndexResponse{}
		case "access.members.edit":
			concrete = &generated.AccessMembersEditResponse{}
		case "access.members.show":
			concrete = &generated.AccessMembersShowResponse{}
		case "documents.editor.index":
			concrete = &generated.DocumentsEditorIndexResponse{}
		default:
			fail(fmt.Errorf("unknown response type"))
		}
		d := json.NewDecoder(bytes.NewReader(got.Response))
		d.DisallowUnknownFields()
		if err := d.Decode(concrete); err != nil {
			fail(err)
		}
		decoded, err := json.Marshal(concrete)
		if err != nil {
			fail(err)
		}
		if !sameJSON(decoded, want.Response) {
			fail(fmt.Errorf("%s generated concrete DTO lost a field", id))
		}
		if !sameJSON(got.Response, want.Response) {
			fail(fmt.Errorf("%s response changed across languages", id))
		}
		for _, pair := range [][2]json.RawMessage{{got.Schema, want.Schema}, {got.LegacySchema, want.LegacySchema}} {
			if len(pair[1]) == 0 {
				if len(pair[0]) != 0 {
					fail(fmt.Errorf("unexpected legacy schema"))
				}
				continue
			}
			a, err := registry.DecodeSchema(pair[0])
			if err != nil {
				fail(err)
			}
			b, err := registry.DecodeSchema(pair[1])
			if err != nil {
				fail(err)
			}
			ab, _ := json.Marshal(a)
			bb, _ := json.Marshal(b)
			if !sameJSON(ab, bb) {
				fail(fmt.Errorf("%s schema changed across languages", id))
			}
		}
	}
	fmt.Printf("Go -> Node -> Go: %d concrete responses and all current/prior schemas preserved\n", len(actual))
}
func sameJSON(a, b []byte) bool {
	var av, bv any
	da := json.NewDecoder(bytes.NewReader(a))
	da.UseNumber()
	db := json.NewDecoder(bytes.NewReader(b))
	db.UseNumber()
	if da.Decode(&av) != nil || db.Decode(&bv) != nil {
		return false
	}
	return reflect.DeepEqual(av, bv)
}
func fail(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
