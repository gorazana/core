package standins

import (
	"errors"
	"fmt"

	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/route"
	"github.com/gorazana/core/module"
)

// The application boundary is a test double; the module registry, permission
// point, and standin service exercised below are their real implementations.
type standinApplication struct {
	foundation.Application
	cfg       config.Config
	schema    schema.Schema
	router    route.Route
	instances map[any]any
	factories map[any]func(foundation.Application) (any, error)
}

func newStandinApplication() *standinApplication {
	return &standinApplication{instances: map[any]any{}, factories: map[any]func(foundation.Application) (any, error){}}
}

func (a *standinApplication) Instance(key, value any)   { a.instances[key] = value }
func (a *standinApplication) MakeConfig() config.Config { return a.cfg }
func (a *standinApplication) MakeSchema() schema.Schema { return a.schema }
func (a *standinApplication) MakeRoute() route.Route    { return a.router }
func (a *standinApplication) Fresh(...any)              {}
func (a *standinApplication) Singleton(key any, factory func(foundation.Application) (any, error)) {
	a.factories[key] = factory
}
func (a *standinApplication) Make(key any) (any, error) {
	if value, ok := a.instances[key]; ok {
		return value, nil
	}
	if factory, ok := a.factories[key]; ok {
		value, err := factory(a)
		if err == nil {
			a.instances[key] = value
		}
		return value, err
	}
	return nil, errors.New("test binding is absent")
}
func (a *standinApplication) Bindings() []any {
	keys := make([]any, 0, len(a.instances)+len(a.factories))
	for key := range a.instances {
		keys = append(keys, key)
	}
	for key := range a.factories {
		if _, exists := a.instances[key]; !exists {
			keys = append(keys, key)
		}
	}
	return keys
}

func standinPermissionModule(owner string) module.Module {
	return module.New([]byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"version":"1.0.0","core":"^0.9.0","title":"Permission owner","summary":"Permission owner fixture"}`, owner, "example.test/"+owner)))
}
