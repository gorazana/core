package server

import (
	"slices"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
)

func TestServiceProviderRelationshipMatchesRegistrations(t *testing.T) {
	app := &providerBindingRecorder{t: t}
	provider := &ServiceProvider{}
	provider.Register(app)

	registered := slices.Clone(app.bindings)
	slices.Sort(registered)
	if want := []string{binding.Http, binding.RateLimiter}; !slices.Equal(registered, want) {
		t.Fatalf("HTTP provider registered %v, want %v", registered, want)
	}
	relationship := provider.Relationship()
	declared := slices.Clone(relationship.Bindings)
	slices.Sort(declared)
	if !slices.Equal(declared, registered) {
		t.Errorf("declared bindings %v differ from actual registrations %v", declared, registered)
	}
	dependencies := slices.Clone(relationship.Dependencies)
	slices.Sort(dependencies)
	if want := []string{binding.Cache, binding.Config, binding.Log}; !slices.Equal(dependencies, want) {
		t.Errorf("HTTP provider dependencies = %v, want %v", dependencies, want)
	}
	if len(relationship.ProvideFor) != 0 {
		t.Errorf("HTTP provider unexpectedly provides a driver for %v", relationship.ProvideFor)
	}
}

// Factories remain lazy: this fake records declarations without constructing
// services or making the rest of the application available.
type providerBindingRecorder struct {
	foundation.Application
	t        *testing.T
	bindings []string
}

func (a *providerBindingRecorder) Singleton(key any, factory func(foundation.Application) (any, error)) {
	a.t.Helper()
	name, ok := key.(string)
	if !ok || factory == nil {
		a.t.Fatalf("invalid singleton declaration %v", key)
	}
	a.bindings = append(a.bindings, name)
}
