package http

import (
	"context"
	"testing"

	"github.com/gorazana/core/blocks/labels"
	"github.com/gorazana/core/contracts"
)

// Friction 5 (walkthrough 2026-11-21): after "Participant" was renamed to
// "Learner" in label settings the launcher still said "Participants".
func TestAppIsNamedByTheOrganisationsWordWhenItChoseOne(t *testing.T) {
	for _, c := range []struct {
		name, chosen string
		defaults     []string
		want         string
	}{
		{"Participants", "learners", []string{"Participants", "participants"}, "Learners"},
		{"Participants", "Élèves", []string{"Participants", "participants"}, "Élèves"},
		{"Participants", "Participants", []string{"Participants", "participants"}, "Participants"}, // the catalogue word: not chosen
		{"Staff", "workers", []string{"Workers", "workers"}, "Staff"},                              // the default noun never renames an app
		{"Staff", "Teachers", []string{"Workers", "workers"}, "Teachers"},
		{"Participants", "", []string{"Participants"}, "Participants"},
	} {
		if got := appName(c.name, labels.Forms{Other: c.chosen}, c.defaults...); got != c.want {
			t.Fatalf("appName(%q, %q) = %q, want %q", c.name, c.chosen, got, c.want)
		}
	}
	for _, c := range []struct{ title, want string }{
		{"Participants", "Learners"},
		{"Import · Participants", "Import · Learners"},
		{"Participants · Acme", "Learners · Acme"},
		{"Groups", "Groups"},
		{"Participants of a group", "Participants of a group"},
	} {
		if got := retitle(c.title, "Participants", "Learners"); got != c.want {
			t.Fatalf("retitle(%q) = %q, want %q", c.title, got, c.want)
		}
	}
}

// productWords is a LabelResolver step with only the product's words
// (config/labels.json), as Localisation resolves them when the organisation
// chose none.
type productWords struct{ product labels.Product }

func (p productWords) Label(_ context.Context, key string) labels.Forms {
	value, _ := p.product.Value(key)
	forms, _ := value.Forms("en")
	return forms
}
func (productWords) Text(context.Context, string, string, map[string]any) string { return "" }

// LBL: an app that declares WorkspaceApp.Label is named by the product's
// word for its noun, without any organisation setting.
func TestAppIsNamedByTheProductWord(t *testing.T) {
	product, err := labels.DecodeProduct([]byte(`{"schema":1,"profile":"education","variant":"day","labels":{"testapp.labels.member":{"en":"Pupil | Pupils"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	app := contracts.WorkspaceApp{Key: "testapp", Name: "testapp.app_name", Label: "testapp.labels.member"}
	if got := resolvedAppName(context.Background(), productWords{product}, app, "Members", "Members"); got != "Pupils" {
		t.Fatalf("app name = %q, want the product word Pupils", got)
	}
	if got := resolvedAppName(context.Background(), productWords{}, app, "Members", "Members"); got != "Members" {
		t.Fatalf("without a product word = %q, want Members", got)
	}
}
