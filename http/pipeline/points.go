package pipeline

import (
	"path"
	"reflect"
	"strings"

	contracthttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
)

// When places contributed middleware around the fixed session pipeline.
type When uint8

const (
	BeforeSession When = iota + 1
	AfterSession
)

// Stage is middleware at a fixed boundary, ordered within that boundary.
type Stage struct {
	When    When
	Handler contracthttp.Middleware
	Order   int
}

// BodyLimit sets a request body cap for a method and path.Match pattern.
type BodyLimit struct {
	Route string
	Bytes int64
}

// PathKind identifies an endpoint's existing pipeline treatment.
type PathKind uint8

const (
	Static PathKind = iota + 1
	Signed
	Probe
)

// Path declares a public static prefix, signed endpoint prefix, or exact probe.
type Path struct {
	Pattern string
	Kind    PathKind
}

// RouteRule declares the authorization required by one exact route pattern.
// The registry checks the contributing module against captured route ownership.
type RouteRule struct {
	Method     string
	Path       string
	Public     bool
	Permission string
	AnyActor   bool
}

var (
	// Routes registers callbacks in module dependency and contribution order.
	Routes = extension.Define("core.routes", extension.Options[func(route.Router)]{
		Keys: extension.Unkeyed,
		Validate: func(_ string, register func(route.Router)) error {
			if register == nil {
				return errs.New(errs.Invalid, "core.http.route_required", "")
			}
			return nil
		},
	})
	// Middleware places handlers around the fixed session pipeline.
	Middleware = extension.Define("core.middleware", extension.Options[Stage]{
		Keys: extension.Unkeyed,
		Validate: func(_ string, stage Stage) error {
			if (stage.When != BeforeSession && stage.When != AfterSession) || missingMiddleware(stage.Handler) {
				return errs.New(errs.Invalid, "core.http.invalid_stage", "")
			}
			return nil
		},
	})
	// BodyLimits supplies bounded exceptions to the default HTTP body cap.
	BodyLimits = extension.Define("core.body_limits", extension.Options[BodyLimit]{
		Key:  func(limit BodyLimit) string { return limit.Route },
		Keys: extension.SharedKeys,
		Validate: func(_ string, limit BodyLimit) error {
			if _, err := path.Match(limit.Route, ""); err != nil || limit.Bytes <= 0 || limit.Bytes > 32<<20 {
				return errs.New(errs.Invalid, "core.http.invalid_body_limit", "")
			}
			return nil
		},
	})
	// Paths declares endpoint treatment without changing route ownership.
	Paths = extension.Define("core.paths", extension.Options[Path]{
		Key:  func(p Path) string { return p.Pattern },
		Keys: extension.SharedKeys,
		Validate: func(_ string, p Path) error {
			if p.Kind < Static || p.Kind > Probe || !strings.HasPrefix(p.Pattern, "/") || path.Clean(p.Pattern) != p.Pattern || strings.ContainsAny(p.Pattern, "\\?#\x00\r\n\t") {
				return errs.New(errs.Invalid, "core.http.invalid_path", "")
			}
			if p.Kind != Static && len(p.Pattern) < 3 {
				return errs.New(errs.Invalid, "core.http.invalid_path", "")
			}
			return nil
		},
	})
	// RouteRules supplies the public, permission, or authenticated-actor rule.
	RouteRules = extension.Define("core.route_rules", extension.Options[RouteRule]{
		Key:  func(rule RouteRule) string { return rule.Method + " " + rule.Path },
		Keys: extension.SharedKeys,
		Validate: func(_ string, rule RouteRule) error {
			if rule.AnyActor && (rule.Public || rule.Permission != "") {
				return errs.New(errs.Invalid, "core.http.invalid_route_rule", "")
			}
			switch rule.Method {
			case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "TRACE":
				return nil
			default:
				return errs.New(errs.Invalid, "core.http.invalid_route_rule", "")
			}
		},
	})
)

func missingMiddleware(handler contracthttp.Middleware) bool {
	if handler == nil {
		return true
	}
	value := reflect.ValueOf(handler)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}
