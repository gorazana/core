package module

import (
	"context"
	"errors"
	"fmt"
	c "github.com/gorazana/core/contracts"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func TestValidateCollectsHelpRegistrationAndStructuralErrors(t *testing.T) {
	r, d := helpFixture()
	owner := d.Guides[0].Module
	d.Guides[0].Title = "missing"
	r.Help(owner, d)
	sentinel := errors.New("stored registration failure")
	r.errors = append(r.errors, sentinel)
	r.Migrations(owner, MigrationPhase(7), migration("first"))

	err := r.Validate()
	requireValidationMessages(t, err,
		fmt.Sprintf("invalid help guide %s from %s", d.Guides[0].Key, owner),
		"invalid migration phase 7",
	)
	if !errors.Is(err, sentinel) {
		t.Error("help validation prevented the registration cause from being returned")
	}
}

func TestHelpValidationCollectsIndependentProblems(t *testing.T) {
	r, d := helpFixture()
	d.Guides[0].Title = "missing"
	d.Guides[0].Steps[0].Path = "invalid"
	second := d.Guides[0].Steps[0]
	second.Key = "continue"
	d.Guides[0].Steps = append(d.Guides[0].Steps, second)
	d.Tasks[0].Done = nil
	d.Articles[0].Body = nil
	article := d.Articles[0]
	article.Key = article.Module + ".second"
	article.Body = fstest.MapFS{}
	d.Articles = append(d.Articles, article)
	r.Help(d.Guides[0].Module, d)
	want := strings.Join([]string{
		fmt.Sprintf("invalid help guide %s from %s", d.Guides[0].Key, d.Guides[0].Module),
		fmt.Sprintf("invalid help step %s.open", d.Guides[0].Key),
		fmt.Sprintf("invalid help step %s.continue", d.Guides[0].Key),
		fmt.Sprintf("invalid help task %s from %s", d.Tasks[0].Key, d.Guides[0].Module),
		fmt.Sprintf("invalid help article %s from %s", d.Articles[0].Key, d.Articles[0].Module),
		fmt.Sprintf("invalid help article file %s/en", article.Key),
		fmt.Sprintf("invalid help article file %s/fr", article.Key),
	}, "\n")
	for range 3 {
		err := r.validateHelp()
		if err == nil || err.Error() != want {
			t.Fatalf("help errors = %v; want %s", err, want)
		}
	}
	if len(r.errors) != 0 {
		t.Fatal("validation added errors to registration state")
	}
}

func TestHelpValidationKeepsSingleProblemDiagnostic(t *testing.T) {
	r, d := helpFixture()
	d.Guides[0].Steps[0].Path = "invalid"
	r.Help(d.Guides[0].Module, d)
	want := fmt.Sprintf("invalid help step %s.open", d.Guides[0].Key)
	if err := r.validateHelp(); err == nil || err.Error() != want {
		t.Fatalf("single help error = %v; want %s", err, want)
	}
}

func helpFixture() (*Registry, c.HelpDefinitions) {
	r := New("access")
	r.Catalogues("access", "access", fstest.MapFS{"en.json": {Data: []byte(`{"title":"Title","body":"Body"}`)}, "fr.json": {Data: []byte(`{"title":"Titre","body":"Texte"}`)}})
	d := c.HelpDefinitions{Tasks: []c.HelpTask{{Key: "access.invite", Audience: c.HelpMember, Ability: "access.users.view", Title: "access.title", Body: "access.body", Href: "/users", Guide: "access.invite", Done: func(context.Context, c.HelpActor) (bool, error) { return false, nil }}}, Guides: []c.HelpGuide{{Key: "access.invite", Module: "access", Realm: c.HelpRealmTenant, Audience: c.HelpMember, Ability: "access.users.view", Title: "access.title", Steps: []c.HelpStep{{Key: "open", Path: "/users", Title: "access.title", Body: "access.body", Placement: "auto", Advance: "next"}}}}, Articles: []c.HelpArticle{{Key: "access.invite", Module: "access", Realm: c.HelpRealmTenant, Audience: c.HelpMember, Ability: "access.users.view", Title: "access.title", Summary: "access.body", Body: fstest.MapFS{"en.md": {Data: []byte("Hello")}, "fr.md": {Data: []byte("Bonjour")}}}}}
	return r, d
}
func TestHelpOwnerValidationAndCopies(t *testing.T) {
	r, d := helpFixture()
	r.Help("access", d)
	d.Guides[0].Steps[0].Path = "/changed"
	out, e := r.HelpDefinitions()
	if e != nil || out.Guides[0].Steps[0].Path != "/users" {
		t.Fatalf("copy: %v %#v", e, out)
	}
	out.Guides[0].Steps[0].Path = "/again"
	out, _ = r.HelpDefinitions()
	if out.Guides[0].Steps[0].Path != "/users" {
		t.Fatal("mutable returned definition")
	}
}
func TestHelpInvalidRegistration(t *testing.T) {
	cases := map[string]func(*Registry, *c.HelpDefinitions){"owner": func(r *Registry, d *c.HelpDefinitions) { d.Tasks[0].Key = "other.invite" }, "ability": func(r *Registry, d *c.HelpDefinitions) { d.Tasks[0].Ability = "*" }, "translation": func(r *Registry, d *c.HelpDefinitions) { d.Tasks[0].Title = "access.missing" }, "article": func(r *Registry, d *c.HelpDefinitions) {
		d.Articles[0].Body = fstest.MapFS{"en.md": {Data: []byte("English")}}
	}, "steps": func(r *Registry, d *c.HelpDefinitions) { d.Guides[0].Steps = nil }, "path": func(r *Registry, d *c.HelpDefinitions) { d.Guides[0].Steps[0].Path = "//evil.test" }, "placement": func(r *Registry, d *c.HelpDefinitions) { d.Guides[0].Steps[0].Placement = "left" }, "advance": func(r *Registry, d *c.HelpDefinitions) { d.Guides[0].Steps[0].Advance = "javascript" }, "duplicate": func(r *Registry, d *c.HelpDefinitions) { d.Tasks = append(d.Tasks, d.Tasks[0]) }, "audience": func(r *Registry, d *c.HelpDefinitions) { d.Guides[0].Realm = "" }}
	for name, alter := range cases {
		t.Run(name, func(t *testing.T) {
			r, d := helpFixture()
			alter(r, &d)
			r.Help("access", d)
			if r.Validate() == nil {
				t.Fatal("invalid help accepted")
			}
		})
	}
}

func TestHelpUnknownOwnerMissingFrenchAndFileSnapshot(t *testing.T) {
	t.Run("unknown owner", func(t *testing.T) {
		r, d := helpFixture()
		r.Help("other", d)
		if r.Validate() == nil {
			t.Fatal("unknown owner")
		}
	})
	t.Run("missing french", func(t *testing.T) {
		r, d := helpFixture()
		r.catalogues[0].value.Files = fstest.MapFS{"en.json": {Data: []byte(`{"title":"Title","body":"Body"}`)}}
		r.Help("access", d)
		if r.Validate() == nil {
			t.Fatal("missing French text accepted")
		}
	})
	t.Run("file snapshot", func(t *testing.T) {
		r, d := helpFixture()
		source := d.Articles[0].Body.(fstest.MapFS)
		r.Help("access", d)
		source["en.md"].Data = []byte("changed")
		out, err := r.HelpDefinitions()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := fs.ReadFile(out.Articles[0].Body, "en.md")
		if err != nil || string(raw) != "Hello" {
			t.Fatal("mutable article file", string(raw), err)
		}
	})
}

func TestHelpAbilityXorExplicitSelf(t *testing.T) {
	for _, kind := range []string{"task", "guide", "article"} {
		for _, both := range []bool{false, true} {
			t.Run(kind+fmt.Sprint(both), func(t *testing.T) {
				r, d := helpFixture()
				switch kind {
				case "task":
					d.Tasks[0].Self = both
					if !both {
						d.Tasks[0].Ability = ""
					}
				case "guide":
					d.Guides[0].Self = both
					if !both {
						d.Guides[0].Ability = ""
					}
				case "article":
					d.Articles[0].Self = both
					if !both {
						d.Articles[0].Ability = ""
					}
				}
				r.Help("access", d)
				if r.Validate() == nil {
					t.Fatal("both/neither accepted")
				}
			})
		}
	}
	r, d := helpFixture()
	d.Tasks[0].Self = true
	d.Tasks[0].Ability = ""
	d.Guides[0].Self = true
	d.Guides[0].Ability = ""
	d.Articles[0].Self = true
	d.Articles[0].Ability = ""
	r.Help("access", d)
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestHelpCrossOwnerCapabilities(t *testing.T) {
	for _, tc := range []struct {
		owner, ability string
		valid          bool
	}{
		{"tenancy", "settings.branding.update", true},
		{"search", "directory.people.view", true},
		{"tenancy", "settings.branding", false},
		{"search", "directory.people.view.extra", false},
		{"search", "*", false},
	} {
		t.Run(tc.owner+"/"+tc.ability, func(t *testing.T) {
			r := New(tc.owner)
			r.Catalogues(tc.owner, tc.owner, fstest.MapFS{"en.json": {Data: []byte(`{"title":"Title","body":"Body"}`)}, "fr.json": {Data: []byte(`{"title":"Titre","body":"Texte"}`)}})
			key, title, body := tc.owner+".intro", tc.owner+".title", tc.owner+".body"
			r.Help(tc.owner, c.HelpDefinitions{
				Tasks:    []c.HelpTask{{Key: key, Audience: c.HelpTenantAdmin, Ability: tc.ability, Title: title, Body: body, Href: "/account", Guide: key, Done: func(context.Context, c.HelpActor) (bool, error) { return false, nil }}},
				Guides:   []c.HelpGuide{{Key: key, Module: tc.owner, Realm: c.HelpRealmTenant, Ability: tc.ability, Title: title, Steps: []c.HelpStep{{Key: "open", Path: "/account", Title: title, Body: body, Placement: "auto", Advance: "next"}}}},
				Articles: []c.HelpArticle{{Key: key, Module: tc.owner, Realm: c.HelpRealmTenant, Ability: tc.ability, Title: title, Summary: body, Body: fstest.MapFS{"en.md": {Data: []byte("Body")}, "fr.md": {Data: []byte("Texte")}}}},
			})
			err := r.Validate()
			if (err == nil) != tc.valid {
				t.Fatalf("valid=%t, error=%v", tc.valid, err)
			}
		})
	}
}

func TestHelpAdditionalAbilityValidationAndSnapshots(t *testing.T) {
	for _, kind := range []string{"task", "guide", "article"} {
		for _, bad := range [][]string{{"*"}, {"access.users"}, {"access.users.invite", "access.users.invite"}, {"access.users.view"}} {
			r, d := helpFixture()
			switch kind {
			case "task":
				d.Tasks[0].RequiresAbilities = bad
			case "guide":
				d.Guides[0].RequiresAbilities = bad
			case "article":
				d.Articles[0].RequiresAbilities = bad
			}
			r.Help("access", d)
			if r.Validate() == nil {
				t.Fatal("invalid extra authority accepted", kind, bad)
			}
		}
	}
	r, d := helpFixture()
	d.Tasks[0].RequiresAbilities = []string{"access.users.invite"}
	d.Guides[0].RequiresAbilities = []string{"access.users.invite"}
	d.Articles[0].RequiresAbilities = []string{"access.users.invite"}
	r.Help("access", d)
	d.Tasks[0].RequiresAbilities[0] = "mutated"
	d.Guides[0].RequiresAbilities[0] = "mutated"
	d.Articles[0].RequiresAbilities[0] = "mutated"
	out, e := r.HelpDefinitions()
	if e != nil {
		t.Fatal(e)
	}
	out.Tasks[0].RequiresAbilities[0] = "mutated"
	out.Guides[0].RequiresAbilities[0] = "mutated"
	out.Articles[0].RequiresAbilities[0] = "mutated"
	out, e = r.HelpDefinitions()
	if e != nil || out.Tasks[0].RequiresAbilities[0] != "access.users.invite" || out.Guides[0].RequiresAbilities[0] != "access.users.invite" || out.Articles[0].RequiresAbilities[0] != "access.users.invite" {
		t.Fatal("extra authority not frozen", e)
	}
	r, d = helpFixture()
	d.Tasks[0].Ability = ""
	d.Tasks[0].Self = true
	d.Tasks[0].RequiresAbilities = []string{"access.users.invite"}
	r.Help("access", d)
	if r.Validate() == nil {
		t.Fatal("Self with business authority accepted")
	}
}
