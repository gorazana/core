package providers

import (
	"reflect"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/workspace/usecases"
)

func makeWorkspace(app foundation.Application) (*usecases.Workspace, error) {
	registry, err := workspaceDependency[contracts.WorkspaceRegistry](app, contracts.WorkspaceRegistryBinding)
	if err != nil {
		return nil, err
	}
	preferences, err := workspaceDependency[contracts.WorkspacePreferences](app, contracts.WorkspacePreferencesBinding)
	if err != nil {
		return nil, err
	}
	return usecases.NewWorkspace(registry, preferences, nil), nil
}

func workspaceDependency[T any](app foundation.Application, key string) (dependency T, err error) {
	defer func() {
		if failure := recover(); failure != nil {
			cause, _ := failure.(error)
			err = workspaceUnavailable(cause)
		}
	}()
	if nilWorkspaceValue(app) {
		return dependency, workspaceUnavailable(nil)
	}
	value, err := app.Make(key)
	if err != nil {
		return dependency, workspaceUnavailable(err)
	}
	dependency, ok := value.(T)
	if !ok || nilWorkspaceValue(dependency) {
		var zero T
		return zero, workspaceUnavailable(nil)
	}
	return dependency, nil
}

func workspaceUnavailable(cause error) *errs.Error {
	if cause != nil {
		return errs.Wrap(cause, errs.Unavailable, "core.workspace.unavailable")
	}
	return errs.New(errs.Unavailable, "core.workspace.unavailable", "core.errors.unavailable")
}

func nilWorkspaceValue(value any) bool {
	if value == nil {
		return true
	}
	switch v := reflect.ValueOf(value); v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}
