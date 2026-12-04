package module

import (
	"context"

	"github.com/gorazana/core/contracts"
)

// Enabled reports module enablement for the trusted tenant/unit scope in ctx.
// Unknown modules, an unavailable application, or a failing entitlement service
// deny. When no entitlement provider is installed, the published default enables
// known modules; the existing port remains until its coordinated ports step.
func (r *Registry) Enabled(ctx context.Context, key string) (enabled bool) {
	s := r.state()
	if s == nil || nilValue(s.app) || key == "" {
		return false
	}
	if _, known := s.order[key]; !known {
		return false
	}
	if s.err != nil || (r.frozen.Load() == nil && r.Err() != nil) {
		return false
	}
	if key == "core" {
		return true
	}
	defer func() {
		if recover() != nil {
			enabled = false
		}
	}()
	installed := false
	for _, binding := range s.app.Bindings() {
		if name, ok := binding.(string); ok && name == contracts.EntitlementsBinding {
			installed = true
			break
		}
	}
	if !installed {
		// A declared provider whose binding is absent is unavailable, not the
		// deliberate no-provider default.
		for _, m := range s.manifests {
			for _, provided := range m.Provides {
				if provided.Capability == contracts.EntitlementsBinding {
					return false
				}
			}
		}
		return true
	}
	value, err := s.app.Make(contracts.EntitlementsBinding)
	if err != nil {
		return false
	}
	service, ok := value.(contracts.Entitlements)
	return ok && !nilValue(service) && service.ModuleEnabled(ctx, key)
}
