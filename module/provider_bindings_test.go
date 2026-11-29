package module

import (
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
)

func TestValidateProvidersRejectsDuplicateBindings(t *testing.T) {
	shared := &bindingGuardProvider{relations: binding.Relationship{Bindings: []string{"feature.service"}}}
	for _, tc := range []struct {
		name      string
		providers []foundation.ServiceProvider
		base      []string
		duplicate string
	}{
		{
			name: "inside one provider",
			providers: []foundation.ServiceProvider{
				bindingGuardProvider{relations: binding.Relationship{Bindings: []string{"feature.service", "feature.service"}}},
			},
			duplicate: "feature.service",
		},
		{
			name:      "same provider instance twice",
			providers: []foundation.ServiceProvider{shared, shared},
			duplicate: "feature.service",
		},
		{
			name: "different instances of the same provider type",
			providers: []foundation.ServiceProvider{
				&bindingGuardProvider{relations: binding.Relationship{Bindings: []string{"feature.service"}}},
				&bindingGuardProvider{relations: binding.Relationship{Bindings: []string{"feature.service"}}},
			},
			duplicate: "feature.service",
		},
		{
			name: "different provider types",
			providers: []foundation.ServiceProvider{
				bindingGuardProvider{relations: binding.Relationship{Bindings: []string{"feature.service"}}},
				otherBindingGuardProvider{bindingGuardProvider{relations: binding.Relationship{Bindings: []string{"feature.service"}}}},
			},
			duplicate: "feature.service",
		},
		{
			name: "reserved framework base binding",
			providers: []foundation.ServiceProvider{
				bindingGuardProvider{relations: binding.Relationship{Bindings: []string{binding.Config}}},
			},
			base:      []string{binding.Config},
			duplicate: binding.Config,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateProviders(tc.providers, tc.base...)
			if err == nil || !strings.Contains(err.Error(), tc.duplicate) {
				t.Fatalf("duplicate binding %q must be rejected and identified, got %v", tc.duplicate, err)
			}
		})
	}
}

func TestValidateProvidersKeepsDistinctBindingsAndDependencies(t *testing.T) {
	providers := []foundation.ServiceProvider{
		bindingGuardProvider{relations: binding.Relationship{Bindings: []string{"consumer.service"}, Dependencies: []string{"dependency.service", binding.Config}}},
		bindingGuardProvider{relations: binding.Relationship{Bindings: []string{"dependency.service"}}},
		bindingGuardNoRelations{},
	}
	if err := ValidateProviders(providers, binding.Config); err != nil {
		t.Fatalf("distinct bindings with satisfied dependencies must remain valid: %v", err)
	}
	if err := ValidateProviders(providers); err == nil || !strings.Contains(err.Error(), binding.Config) {
		t.Fatalf("missing dependencies must still be rejected and identified, got %v", err)
	}
}

func TestValidateProvidersRejectsNilProvidersWithoutPanicking(t *testing.T) {
	var typedNil *bindingGuardProvider
	for _, tc := range []struct {
		name     string
		provider foundation.ServiceProvider
	}{
		{"nil interface", nil},
		{"typed nil", typedNil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateProviders([]foundation.ServiceProvider{tc.provider}); err == nil {
				t.Fatal("nil provider accepted")
			}
		})
	}
}

// Validation reads declarations only; executing a provider would be a test
// failure even if the resulting dependency map happened to look correct.
type bindingGuardProvider struct{ relations binding.Relationship }

func (p bindingGuardProvider) Relationship() binding.Relationship { return p.relations }
func (bindingGuardProvider) Register(foundation.Application) {
	panic("binding validation must not register providers")
}
func (bindingGuardProvider) Boot(foundation.Application) {
	panic("binding validation must not boot providers")
}

type otherBindingGuardProvider struct{ bindingGuardProvider }

type bindingGuardNoRelations struct{}

func (bindingGuardNoRelations) Register(foundation.Application) {
	panic("binding validation must not register providers")
}
func (bindingGuardNoRelations) Boot(foundation.Application) {
	panic("binding validation must not boot providers")
}
