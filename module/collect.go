package module

import (
	"fmt"
	"reflect"
	"sort"

	contracthttp "github.com/goravel/framework/contracts/http"
)

// Contributions is what the application's module descriptors contribute to
// startup outside their providers: registry owners and the global HTTP
// pipeline inputs. Collect gathers it in one pass over the descriptor list.
type Contributions struct {
	// Owners is "core" followed by the module names in descriptor order.
	Owners []string
	// BodyLimits maps method/path patterns to their request body cap.
	BodyLimits map[string]int64
	// StaticAssets, SignedEndpoints and Probes are sorted.
	StaticAssets, SignedEndpoints, Probes []string
	// BeforeSession and AfterSession keep descriptor order.
	BeforeSession, AfterSession []contracthttp.Middleware
	// LogContextExclusions names key types, including every value of a key
	// carrying fields such as a guard or locale.
	LogContextExclusions []string
}

// Collect gathers the contributions of mods. coreStatic lists the public static
// prefixes core itself serves. A body-limit pattern, static prefix, signed
// prefix or probe path declared twice is an error.
func Collect(mods []Module, coreStatic []string) (Contributions, error) {
	c := Contributions{Owners: []string{"core"}, BodyLimits: map[string]int64{}}
	seen := map[string]map[string]bool{}
	add := func(kind, value string, dst *[]string) error {
		if seen[kind] == nil {
			seen[kind] = map[string]bool{}
		}
		if seen[kind][value] {
			return fmt.Errorf("duplicate %s %q", kind, value)
		}
		seen[kind][value] = true
		if dst != nil {
			*dst = append(*dst, value)
		}
		return nil
	}
	for _, prefix := range coreStatic {
		if err := add("static asset prefix", prefix, &c.StaticAssets); err != nil {
			return Contributions{}, err
		}
	}
	for _, m := range mods {
		c.Owners = append(c.Owners, m.Name())
		if provider, ok := m.(LogContextProvider); ok {
			for _, key := range provider.LogContextKeys() {
				kind := reflect.TypeOf(key)
				if kind == nil || kind.Name() == "" || kind.PkgPath() == "" || !kind.Comparable() {
					return Contributions{}, fmt.Errorf("module %s: log context key must be a named, comparable package type", m.Name())
				}
				if err := add("log context key", kind.PkgPath()+"."+kind.Name(), &c.LogContextExclusions); err != nil {
					return Contributions{}, err
				}
			}
		}
		if provider, ok := m.(BodyLimitProvider); ok {
			for pattern, size := range provider.RequestBodyLimits() {
				if err := add("body limit", pattern, nil); err != nil {
					return Contributions{}, err
				}
				c.BodyLimits[pattern] = size
			}
		}
		if provider, ok := m.(StaticAssetProvider); ok {
			for _, prefix := range provider.StaticAssetPrefixes() {
				if err := add("static asset prefix", prefix, &c.StaticAssets); err != nil {
					return Contributions{}, err
				}
			}
		}
		if provider, ok := m.(SignedEndpointProvider); ok {
			for _, prefix := range provider.SignedEndpointPrefixes() {
				if err := add("signed endpoint prefix", prefix, &c.SignedEndpoints); err != nil {
					return Contributions{}, err
				}
			}
		}
		if provider, ok := m.(ProbeProvider); ok {
			for _, probe := range provider.ProbePaths() {
				if err := add("probe path", probe, &c.Probes); err != nil {
					return Contributions{}, err
				}
			}
		}
		if provider, ok := m.(MiddlewareProvider); ok {
			c.BeforeSession = append(c.BeforeSession, provider.Middleware()...)
		}
		if provider, ok := m.(SessionMiddlewareProvider); ok {
			c.AfterSession = append(c.AfterSession, provider.SessionMiddleware()...)
		}
	}
	sort.Strings(c.StaticAssets)
	sort.Strings(c.SignedEndpoints)
	sort.Strings(c.Probes)
	sort.Strings(c.LogContextExclusions)
	return c, nil
}
