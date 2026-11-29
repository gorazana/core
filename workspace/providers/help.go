package providers

import (
	"context"
	"embed"
	"io/fs"
	c "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/module"
)

//go:embed help_articles/*/*.md
var helpArticles embed.FS

func helpDefinitions() c.HelpDefinitions {
	d := c.HelpDefinitions{}
	d.Guides = append(d.Guides, c.HelpGuide{Key: "core.pins", Module: "core", Self: true, Realm: "tenant", Audience: c.HelpAudience("member"), Title: "core.help_pins_title", Steps: []c.HelpStep{
		{Key: "choose", Path: "/apps", Title: "core.help_pins_title", Body: "core.help_pins_choose", Placement: "auto", Advance: "click"},
	}})
	bodypins, _ := fs.Sub(helpArticles, "help_articles/pins")
	d.Articles = append(d.Articles, c.HelpArticle{Key: "core.pins", Module: "core", Self: true, Realm: "tenant", Audience: c.HelpAudience("member"), Title: "core.help_pins_title", Summary: "core.help_pins_body", Body: bodypins, Keywords: []string{"Pin a workspace", "Épingler un espace de travail"}})
	d.Tasks = append(d.Tasks, c.HelpTask{Key: "core.pins", Self: true, Audience: c.HelpAudience("member"), Title: "core.help_pins_title", Body: "core.help_pins_body", Href: "/apps", Guide: "core.pins", Order: 40, Done: helpCheck(c.HelpAudience("member"), "", helpPins)})
	return d
}

func registerHelp() { module.Help("core", helpDefinitions()) }

// Each callback rechecks its immutable authorization snapshot and detached scope
// before asking its owner for data. Errors remain pending in the Help service.
func helpCheck(audience c.HelpAudience, ability string, check func(context.Context, c.HelpActor) (bool, error)) func(context.Context, c.HelpActor) (bool, error) {
	return func(ctx context.Context, a c.HelpActor) (bool, error) {
		if err := a.CheckContext(ctx, "core", audience, ability); err != nil {
			return false, err
		}
		return check(ctx, a)
	}
}
