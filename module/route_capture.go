package module

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"

	"github.com/gorazana/core/kernel/errs"
)

type ownedRoute struct {
	owner string
}

type routeCapture struct {
	owner string
	done  bool
}

var ginParameter = regexp.MustCompile(`:([A-Za-z0-9_]+)`)

func routeKey(method, pattern string) string {
	return strings.ToUpper(method) + " " + canonicalRoutePath(pattern)
}

func canonicalRoutePath(pattern string) string {
	return ginParameter.ReplaceAllString(pattern, "{$1}")
}

func (r *Registry) captureRoute(owner string, item any) (any, error) {
	register, ok := item.(func(route.Router))
	if !ok || register == nil {
		return nil, bootProblem("core.extension.invalid_item", fmt.Sprintf("core.routes from %s must be a route callback", owner), nil)
	}
	capture := &routeCapture{owner: owner}
	r.boot.captures = append(r.boot.captures, capture)
	return func(router route.Router) {
		if r.frozen.Load() != nil {
			r.reject(bootProblem("core.extension.finalized", "core.routes from "+owner, nil))
			return
		}
		if capture.done {
			r.boot.problems = append(r.boot.problems, bootProblem("core.routes.already_registered", "core.routes from "+owner, nil))
			return
		}
		capture.done = true
		before, err := applicationRoutes(r.boot.app)
		if err != nil {
			r.boot.problems = append(r.boot.problems, bootProblem("core.routes.unavailable", "core.routes from "+owner, err))
			return
		}
		beforeRecords := routeRecords(before)
		defer func() {
			if recover() != nil {
				r.boot.problems = append(r.boot.problems, bootProblem("core.routes.registration_failed", "core.routes from "+owner, nil))
			}
		}()
		register(router)
		after, err := applicationRoutes(r.boot.app)
		if err != nil {
			r.boot.problems = append(r.boot.problems, bootProblem("core.routes.unavailable", "core.routes from "+owner, err))
			return
		}
		for _, info := range after {
			for _, method := range strings.Split(info.Method, "|") {
				key := routeKey(method, info.Path)
				if before, existed := beforeRecords[key]; existed {
					if before.Name != info.Name {
						if recorded, known := r.boot.routes[key]; !known || recorded.owner != owner {
							r.boot.problems = append(r.boot.problems, bootProblem("core.routes.foreign_name", fmt.Sprintf("route %q renamed by %s without ownership", key, owner), nil))
						}
					}
					continue
				}
				r.boot.routes[key] = ownedRoute{owner: owner}
			}
		}
	}, nil
}

func applicationRoutes(app foundation.Application) (routes []contractshttp.Info, err error) {
	if nilValue(app) {
		return nil, unavailable()
	}
	defer func() {
		if recover() != nil {
			routes, err = nil, errors.New("application route collection unavailable")
		}
	}()
	router := app.MakeRoute()
	if nilValue(router) {
		return nil, unavailable()
	}
	return router.GetRoutes(), nil
}

func routeRecords(infos []contractshttp.Info) map[string]contractshttp.Info {
	records := map[string]contractshttp.Info{}
	for _, info := range infos {
		for _, method := range strings.Split(info.Method, "|") {
			record := info
			record.Method, record.Path = strings.ToUpper(method), canonicalRoutePath(info.Path)
			records[routeKey(method, info.Path)] = record
		}
	}
	return records
}

func (r *Registry) finalizeRoutes() {
	s := r.boot
	for _, capture := range s.captures {
		if !capture.done {
			s.problems = append(s.problems, bootProblem("core.routes.not_registered", "core.routes from "+capture.owner, nil))
		}
	}
	if len(s.captures) == 0 && s.points["core.route_rules"] == nil {
		return
	}
	infos, err := applicationRoutes(s.app)
	if err != nil {
		s.problems = append(s.problems, bootProblem("core.routes.unavailable", "cannot finalize route ownership", err))
		return
	}
	actual := routeRecords(infos)
	seen := map[string]bool{}
	for _, info := range infos {
		for _, method := range strings.Split(info.Method, "|") {
			key := routeKey(method, info.Path)
			if seen[key] {
				s.problems = append(s.problems, bootProblem("core.routes.duplicate", "duplicate registered route "+key, nil))
			}
			seen[key] = true
		}
		pattern := canonicalRoutePath(info.Path)
		if !strings.HasPrefix(pattern, "/") || path.Clean(pattern) != pattern || strings.ContainsAny(pattern, "\\?#\x00\r\n\t") {
			s.problems = append(s.problems, bootProblem("core.routes.invalid_path", fmt.Sprintf("invalid route pattern %q", pattern), nil))
		}
	}
	r.collectNamedRoutes(infos)
	rules := map[string]string{}
	if point := s.points["core.route_rules"]; point != nil {
		for _, contribution := range r.Contributions("core.route_rules") {
			key := itemKey(point.descriptor, contribution.Item)
			method, pattern, ok := strings.Cut(key, " ")
			if !ok || method == "" || pattern == "" {
				s.problems = append(s.problems, bootProblem("core.routes.invalid_rule", fmt.Sprintf("route rule %q from %s", key, contribution.Owner), nil))
				continue
			}
			key = routeKey(method, pattern)
			if previous, exists := rules[key]; exists {
				s.problems = append(s.problems, bootProblem("core.routes.duplicate_rule", fmt.Sprintf("route rule %q from %s and %s", key, previous, contribution.Owner), nil))
			}
			rules[key] = contribution.Owner
			if _, exists := actual[key]; !exists {
				s.problems = append(s.problems, bootProblem("core.routes.unregistered_rule", fmt.Sprintf("route rule %q from %s has no registered route", key, contribution.Owner), nil))
				continue
			}
			owner, known := s.routes[key]
			if !known || owner.owner != contribution.Owner {
				s.problems = append(s.problems, bootProblem("core.routes.foreign_rule", fmt.Sprintf("route rule %q from %s does not own its route", key, contribution.Owner), nil))
			}
		}
	}
	keys := make([]string, 0, len(actual))
	for key, info := range actual {
		if strings.HasPrefix(info.Path, "/api/") {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, covered := rules[key]; covered {
			continue
		}
		info := actual[key]
		if info.Method == "HEAD" {
			if _, covered := rules[routeKey("GET", info.Path)]; covered {
				continue
			}
		}
		s.problems = append(s.problems, bootProblem("core.routes.missing_rule", "registered API route "+key+" has no authorization rule", nil))
	}
}

// RouteOwner resolves actual registration provenance, including unnamed routes.
// Unknown ownership and an unavailable finalized registry return Unavailable.
func (r *Registry) RouteOwner(method, pattern string) (string, error) {
	if r == nil {
		return "", unavailable()
	}
	s := r.frozen.Load()
	if s == nil || r.Err() != nil {
		return "", unavailable()
	}
	key := routeKey(method, pattern)
	if owned, ok := s.routes[key]; ok {
		return owned.owner, nil
	}
	if strings.EqualFold(method, "HEAD") {
		if owned, ok := s.routes[routeKey("GET", pattern)]; ok {
			return owned.owner, nil
		}
	}
	return "", errs.New(errs.Unavailable, "core.routes.unknown_owner", "core.routes.unknown_owner")
}
