package module

import (
	"fmt"
	"strings"
)

// UIRoute exposes one owner-approved endpoint through shared page props. Keys
// describe a stable UI capability; owners retain their route names and patterns.
// Optional is reserved for a route installed only when a capability is absent.
type UIRoute struct {
	Key, Name string
	Optional  bool
}

// UIRoutes is startup-only registration, alongside the owner's other metadata.
func (r *Registry) UIRoutes(owner string, links ...UIRoute) {
	if !r.owner(owner) {
		return
	}
	for _, link := range links {
		r.uiRoutes = append(r.uiRoutes, entry[UIRoute]{owner: owner, value: link})
	}
}

func UIRoutes(owner string, links ...UIRoute) { Current().UIRoutes(owner, links...) }

func (r *Registry) resolveUIRoutes() error {
	r.clientRoutes = map[string]NamedRoute{}
	for _, owned := range r.uiRoutes {
		link := owned.value
		parts := strings.Split(link.Key, ".")
		if len(parts) < 2 {
			return fmt.Errorf("UI route %q needs a qualified capability key", link.Key)
		}
		for _, part := range parts {
			if !routeNamePart.MatchString(part) {
				return fmt.Errorf("invalid UI route key %q", link.Key)
			}
		}
		if link.Name == "" {
			link.Name = link.Key
		}
		named, exists := r.named[link.Name]
		if !exists && link.Optional {
			continue
		}
		if !exists {
			return fmt.Errorf("UI route %s references missing route %s", link.Key, link.Name)
		}
		if named.Owner != owned.owner {
			return fmt.Errorf("UI route %s: %s cannot expose %s's route", link.Key, owned.owner, named.Owner)
		}
		if previous, exists := r.clientRoutes[link.Key]; exists && previous.Name != named.Name {
			return fmt.Errorf("duplicate UI route capability %s", link.Key)
		}
		r.clientRoutes[link.Key] = named
	}
	return nil
}

// ClientRoutes returns only explicitly exposed metadata, never the full route
// inventory. Paths stay host-relative and requests retain normal authorization.
func (r *Registry) ClientRoutes() map[string]NamedRoute {
	out := make(map[string]NamedRoute, len(r.clientRoutes))
	for key, value := range r.clientRoutes {
		value.Params = append([]string{}, value.Params...)
		out[key] = value
	}
	return out
}

func ClientRoutes() map[string]NamedRoute { return Current().ClientRoutes() }
