package module

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	c "github.com/gorazana/core/contracts"
	"io"
	"io/fs"
	"regexp"
	"strings"
	"time"
)

var helpKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}\.[a-z][a-z0-9_]{0,62}$`)
var helpAbility = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
var helpStepKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)

func Help(owner string, d c.HelpDefinitions) { current.Help(owner, d) }
func (r *Registry) Help(owner string, d c.HelpDefinitions) {
	appendItems(r, &r.help, owner, 0, []c.HelpDefinitions{cloneHelp(d)})
}
func cloneHelp(d c.HelpDefinitions) c.HelpDefinitions {
	d.Tasks = append([]c.HelpTask(nil), d.Tasks...)
	d.Guides = append([]c.HelpGuide(nil), d.Guides...)
	d.Articles = append([]c.HelpArticle(nil), d.Articles...)
	for i := range d.Tasks {
		d.Tasks[i].RequiresAbilities = append([]string(nil), d.Tasks[i].RequiresAbilities...)
	}
	for i := range d.Guides {
		d.Guides[i].RequiresAbilities = append([]string(nil), d.Guides[i].RequiresAbilities...)
		d.Guides[i].Steps = append([]c.HelpStep(nil), d.Guides[i].Steps...)
	}
	for i := range d.Articles {
		d.Articles[i].RequiresAbilities = append([]string(nil), d.Articles[i].RequiresAbilities...)
		d.Articles[i].Keywords = append([]string(nil), d.Articles[i].Keywords...)
		if d.Articles[i].Body != nil {
			f := helpFiles{}
			for _, locale := range []string{"en", "fr"} {
				if data, e := fs.ReadFile(d.Articles[i].Body, locale+".md"); e == nil {
					f[locale+".md"] = string(data)
				}
			}
			d.Articles[i].Body = f
		}
	}
	return d
}
func (r *Registry) HelpDefinitions() (c.HelpDefinitions, error) {
	if e := r.Validate(); e != nil {
		return c.HelpDefinitions{}, e
	}
	out := c.HelpDefinitions{Tasks: []c.HelpTask{}, Guides: []c.HelpGuide{}, Articles: []c.HelpArticle{}}
	for _, e := range r.help {
		d := cloneHelp(e.value)
		out.Tasks = append(out.Tasks, d.Tasks...)
		out.Guides = append(out.Guides, d.Guides...)
		out.Articles = append(out.Articles, d.Articles...)
	}
	return out, nil
}
func (r *Registry) Definitions() (c.HelpDefinitions, error) { return r.HelpDefinitions() }

// OwnedHelpRegistry adapts the audit contract to an explicit lifecycle owner.
// Registration is startup-only and final validation waits for all catalogues.
func (r *Registry) OwnedHelpRegistry(owner string) c.HelpRegistry { return ownedHelp{r, owner} }

type ownedHelp struct {
	r     *Registry
	owner string
}

func (o ownedHelp) AddTasks(v ...c.HelpTask) error {
	o.r.Help(o.owner, c.HelpDefinitions{Tasks: v})
	return o.r.registrationError()
}
func (o ownedHelp) AddGuides(v ...c.HelpGuide) error {
	o.r.Help(o.owner, c.HelpDefinitions{Guides: v})
	return o.r.registrationError()
}
func (o ownedHelp) AddArticles(v ...c.HelpArticle) error {
	o.r.Help(o.owner, c.HelpDefinitions{Articles: v})
	return o.r.registrationError()
}
func (r *Registry) registrationError() error {
	if len(r.errors) > 0 {
		return r.errors[0]
	}
	return nil
}
func helpAudience(a c.HelpAudience) bool {
	return a == c.HelpMember || a == c.HelpTenantAdmin || a == c.HelpPlatformOperator
}
func helpRealm(r string, a c.HelpAudience) bool {
	return (r == c.HelpRealmTenant || r == c.HelpRealmPlatform || r == c.HelpRealmAny) && (a == "" || helpAudience(a)) && (a != c.HelpPlatformOperator || r != c.HelpRealmTenant) && ((a != c.HelpMember && a != c.HelpTenantAdmin) || r != c.HelpRealmPlatform)
}
func helpPath(s string) bool {
	return len(s) > 0 && len(s) <= 256 && strings.HasPrefix(s, "/") && !strings.HasPrefix(s, "//") && !strings.ContainsAny(s, "\\\r\n\t\x00") && !strings.Contains(s, "://")
}
func (r *Registry) validateHelp() error {
	var problems []error
	if len(r.help) == 0 {
		return nil
	}
	messages := map[string]map[string]string{"en": {}, "fr": {}}
	for _, cat := range r.catalogues {
		for _, locale := range []string{"en", "fr"} {
			raw, e := fs.ReadFile(cat.value.Files, locale+".json")
			if e != nil {
				continue
			}
			var values map[string]string
			if json.Unmarshal(raw, &values) != nil {
				continue
			}
			for k, v := range values {
				messages[locale][cat.value.Namespace+"."+k] = v
			}
		}
	}
	text := func(key string) bool {
		return strings.TrimSpace(messages["en"][key]) != "" && strings.TrimSpace(messages["fr"][key]) != ""
	}
	seen := map[string]bool{}
	guides := map[string]bool{}
	count := 0
	check := func(kind, owner, key, ability string, self bool, requires []string) bool {
		count++
		if len(requires) > 12 || (self && len(requires) > 0) {
			return false
		}
		extra := map[string]bool{}
		for _, v := range requires {
			if !helpAbility.MatchString(v) || v == ability || extra[v] {
				return false
			}
			extra[v] = true
		}
		id := kind + ":" + key
		if count > 3000 || seen[id] || !helpKey.MatchString(key) || OwnerOf(key) != owner || (self && ability != "") || (!self && !helpAbility.MatchString(ability)) {
			return false
		}
		seen[id] = true
		return true
	}
	for _, e := range r.help {
		for _, g := range e.value.Guides {
			if !check("guide", e.owner, g.Key, g.Ability, g.Self, g.RequiresAbilities) || g.Module != e.owner || !helpRealm(g.Realm, g.Audience) || !text(g.Title) || len(g.Steps) == 0 || len(g.Steps) > 30 {
				problems = append(problems, fmt.Errorf("invalid help guide %s from %s", g.Key, e.owner))
			}
			steps := map[string]bool{}
			for _, s := range g.Steps {
				if !helpStepKey.MatchString(s.Key) || steps[s.Key] || !helpPath(s.Path) || !text(s.Title) || !text(s.Body) || !oneOf(s.Placement, "auto", "top", "bottom", "start", "end") || !oneOf(s.Advance, "next", "click", "submit", "navigate") {
					problems = append(problems, fmt.Errorf("invalid help step %s.%s", g.Key, s.Key))
				}
				steps[s.Key] = true
			}
			// A declared guide remains a reference target even when its content
			// has errors, so one defect does not create a dependent task error.
			guides[g.Key] = true
		}
	}
	for _, e := range r.help {
		for _, t := range e.value.Tasks {
			if !check("task", e.owner, t.Key, t.Ability, t.Self, t.RequiresAbilities) || !helpAudience(t.Audience) || !text(t.Title) || !text(t.Body) || !helpPath(t.Href) || t.Done == nil || (t.Guide != "" && (!guides[t.Guide] || OwnerOf(t.Guide) != e.owner)) {
				problems = append(problems, fmt.Errorf("invalid help task %s from %s", t.Key, e.owner))
			}
		}
		for _, a := range e.value.Articles {
			if !check("article", e.owner, a.Key, a.Ability, a.Self, a.RequiresAbilities) || a.Module != e.owner || !helpRealm(a.Realm, a.Audience) || !text(a.Title) || !text(a.Summary) || a.Body == nil || len(a.Keywords) > 30 {
				problems = append(problems, fmt.Errorf("invalid help article %s from %s", a.Key, e.owner))
			}
			for _, k := range a.Keywords {
				if len(k) > 80 {
					problems = append(problems, fmt.Errorf("invalid help keyword %s", a.Key))
				}
			}
			if a.Body == nil {
				continue // The missing body is already reported by the article check.
			}
			for _, locale := range []string{"en", "fr"} {
				raw, err := fs.ReadFile(a.Body, locale+".md")
				if err != nil || len(raw) == 0 || len(raw) > 65536 {
					problems = append(problems, fmt.Errorf("invalid help article file %s/%s", a.Key, locale))
				}
			}
		}
	}
	return errors.Join(problems...)
}
func oneOf(s string, choices ...string) bool {
	for _, v := range choices {
		if s == v {
			return true
		}
	}
	return false
}

type helpFiles map[string]string

func (f helpFiles) Open(name string) (fs.File, error) {
	v, ok := f[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return &helpFile{Reader: bytes.NewReader([]byte(v)), name: name, size: int64(len(v))}, nil
}

type helpFile struct {
	*bytes.Reader
	name string
	size int64
}

func (f *helpFile) Close() error               { return nil }
func (f *helpFile) Stat() (fs.FileInfo, error) { return helpInfo{f.name, f.size}, nil }

type helpInfo struct {
	name string
	size int64
}

func (f helpInfo) Name() string     { return f.name }
func (f helpInfo) Size() int64      { return f.size }
func (helpInfo) Mode() fs.FileMode  { return 0444 }
func (helpInfo) ModTime() time.Time { return time.Time{} }
func (helpInfo) IsDir() bool        { return false }
func (helpInfo) Sys() any           { return nil }

var _ io.Reader = (*helpFile)(nil)
