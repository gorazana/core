package subject_test

import (
	"reflect"
	"testing"

	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/kernel/subject"
)

func TestSubjectPointsUseOwnerKeys(t *testing.T) {
	for _, tt := range []struct {
		name       string
		descriptor extension.Descriptor
		item       any
		key        string
	}{
		{"core.subjects", subject.Types.Descriptor(), subject.Type{Kind: "alpha.item", Label: "alpha.items"}, "alpha.item"},
		{"core.references", subject.References.Descriptor(), subject.Reference{Name: "links.attachments", Kinds: []string{"alpha.item"}}, "links.attachments"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			d := tt.descriptor
			if d.Err != nil {
				t.Fatal(d.Err)
			}
			if d.Name != tt.name || d.Keys != extension.OwnerKeys || d.Key == nil {
				t.Fatalf("point descriptor = %#v", d)
			}
			if got := d.Key(tt.item); got != tt.key {
				t.Fatalf("item key = %q, want %q", got, tt.key)
			}
		})
	}
}

type pointSource map[string][]extension.Contribution

func (s pointSource) Contributions(name string) []extension.Contribution { return s[name] }

func TestSubjectPointsReadTheirOwnTypedContributions(t *testing.T) {
	source := pointSource{
		"core.subjects": {{Owner: "alpha", Item: subject.Type{Kind: "alpha.item", Label: "alpha.items"}}},
		"core.references": {{Owner: "links", Item: subject.Reference{
			Name: "links.attachments", Kinds: []string{"alpha.item"},
		}}},
	}
	typ, found := subject.Types.Get(source, "alpha.item")
	if !found || typ.Kind != "alpha.item" || typ.Label != "alpha.items" {
		t.Fatalf("subject type = %#v, %v", typ, found)
	}
	references := subject.References.ByOwner(source, "links")
	if len(references) != 1 || references[0].Name != "links.attachments" || !reflect.DeepEqual(references[0].Kinds, []string{"alpha.item"}) {
		t.Fatalf("subject references = %#v", references)
	}
}
