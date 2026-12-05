package controllers

import (
	"context"
	"reflect"

	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/database"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/ui"
)

// readHelp returns final content declarations only after the same named route
// rule admits the request's trusted actor. It never evaluates completion state.
func readHelp(app foundation.Application, ctx context.Context) (items []ui.HelpItem, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			cause, _ := failure.(error)
			items, err = nil, helpUnavailable(cause)
		}
	}()
	if err := helpRequest(ctx); err != nil {
		return nil, err
	}
	authenticated := scope.From(ctx).Actor.ID != 0
	registry, err := module.Of(app)
	if err != nil {
		return nil, err
	}
	if _, err := registry.Observe(); err != nil {
		return nil, helpUnavailable(err)
	}
	routes, err := corehttp.ClientRoutes(app)
	if err != nil {
		return nil, helpUnavailable(err)
	}
	items = make([]ui.HelpItem, 0)
	for _, contribution := range registry.Contributions(ui.Help.Name()) {
		item, ok := contribution.Item.(ui.HelpItem)
		if !ok {
			return nil, helpUnavailable(nil)
		}
		if !registry.Enabled(ctx, contribution.Owner) {
			continue
		}
		if item.Route == "" {
			if authenticated {
				items = append(items, item)
			}
			continue
		}
		route, found := routes[item.Route]
		if !found {
			return nil, helpUnavailable(nil)
		}
		if !registry.Enabled(ctx, route.Owner) {
			continue
		}
		rule, found := pipeline.RouteRules.Get(registry, route.Method+" "+route.Path)
		if !found {
			continue
		}
		allowed := rule.Public
		if !rule.Public && rule.Permission != "" {
			gate, err := helpGate(app)
			if err != nil {
				return nil, err
			}
			allowed = gate.WithContext(ctx).Allows(rule.Permission, nil)
		} else if !rule.Public {
			allowed = rule.AnyActor && authenticated
		}
		if err := helpRequest(ctx); err != nil {
			return nil, err
		}
		if allowed {
			items = append(items, item)
		}
	}
	if err := helpRequest(ctx); err != nil {
		return nil, err
	}
	return items, nil
}

func readHelpArticle(app foundation.Application, ctx context.Context, key string) (ui.HelpItem, error) {
	items, err := readHelp(app, ctx)
	if err != nil {
		return ui.HelpItem{}, err
	}
	for _, item := range items {
		if item.Key == key && item.Body != nil {
			return item, nil
		}
	}
	return ui.HelpItem{}, errs.New(errs.NotFound, "core.help.not_found", "core.help.not_found")
}

func helpRequest(ctx context.Context) error {
	if ctx == nil {
		return errs.New(errs.Unauthenticated, "core.help.unauthenticated", "core.help.unauthenticated")
	}
	if err := ctx.Err(); err != nil {
		return errs.From(err)
	}
	if err := database.FailuresFrom(ctx).Err(); err != nil {
		if typed, ok := err.(*errs.Error); ok && typed != nil {
			return typed
		}
		return errs.Wrap(err, errs.KindOf(err), errs.CodeOf(err))
	}
	return nil
}

func helpGate(app foundation.Application) (contractsaccess.Gate, error) {
	value, err := app.Make(binding.Gate)
	if err != nil {
		return nil, helpUnavailable(err)
	}
	gate, ok := value.(contractsaccess.Gate)
	if !ok || gate == nil {
		return nil, helpUnavailable(nil)
	}
	reflected := reflect.ValueOf(gate)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		if reflected.IsNil() {
			return nil, helpUnavailable(nil)
		}
	}
	return gate, nil
}

func helpUnavailable(cause error) *errs.Error {
	if cause != nil {
		return errs.Wrap(cause, errs.Unavailable, "core.help.unavailable")
	}
	return errs.New(errs.Unavailable, "core.help.unavailable", "core.help.unavailable")
}
