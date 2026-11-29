// Package workspacetest provides neutral launcher fixtures for tests.
package workspacetest

import (
	"fmt"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/workspace"
)

// Apps returns three primary sidebar placeholders and eighteen launcher
// placeholders ordered 10, 20, 30, 40, 50, 70, 80, …, so a live app at order
// 55 lands sixth in the launcher grid. "logistics" is the only app whose
// highlights mention delivery routes.
func Apps() []contracts.WorkspaceApp {
	apps := []contracts.WorkspaceApp{
		{Key: "messages", Name: "Messages", Icon: "messages", Section: workspace.SectionPrimary, Order: 1, Description: "Conversations.", Highlights: []string{"Direct messages"}},
		{Key: "calendar", Name: "Calendar", Icon: "calendar", Section: workspace.SectionPrimary, Order: 2, Description: "Schedules.", Highlights: []string{"Events"}},
		{Key: "shared-spaces", Name: "Shared spaces", Icon: "shared-spaces", Section: workspace.SectionPrimary, Order: 3, Description: "Team spaces.", Highlights: []string{"Shared files"}},
	}
	names := []string{"directory", "planning", "finance", "reports", "team", "requests", "check-in", "reviews", "library", "assets", "logistics", "contracts", "inventory", "support", "training", "surveys", "compliance", "archive"}
	order := 10
	for _, key := range names {
		app := contracts.WorkspaceApp{Key: key, Name: key, Icon: "dashboard", Group: "work", Order: order, Description: "Planned " + key + ".", Highlights: []string{fmt.Sprintf("%s overview", key)}}
		if key == "logistics" {
			app.Highlights = []string{"Delivery routes and stops"}
		}
		apps = append(apps, app)
		order += 10
		if order == 60 {
			order = 70
		}
	}
	for i := range apps {
		apps[i].Ability = workspace.PlaceholderAbility
		apps[i].Placeholder = true
	}
	return apps
}
