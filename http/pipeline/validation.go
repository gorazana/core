package pipeline

import (
	"errors"
	"fmt"
	"strings"

	"github.com/goravel/framework/contracts/foundation"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

type endpointClaim struct {
	owner string
	path  Path
}

// Validate checks HTTP metadata after the module registry has finalized and
// before serving. Prefix treatments cannot cover another owner's route or an
// incompatible declared treatment. UI keys expose only their owner's routes.
func Validate(app foundation.Application) (err error) {
	defer func() {
		if recover() != nil {
			err = errs.New(errs.Unavailable, "core.http.routes_unavailable", "core.errors.unavailable")
		}
	}()
	r, err := module.Of(app)
	if err != nil {
		return err
	}
	if _, err := corehttp.ClientRoutes(app); err != nil {
		return err
	}
	var endpoints []endpointClaim
	for _, contribution := range r.Contributions(Paths.Name()) {
		endpoint, ok := contribution.Item.(Path)
		if !ok {
			return errs.New(errs.Invalid, "core.http.invalid_path", "core.http.invalid_path")
		}
		endpoints = append(endpoints, endpointClaim{owner: contribution.Owner, path: endpoint})
	}
	if len(endpoints) == 0 {
		return nil
	}
	router := app.MakeRoute()
	if router == nil {
		return errs.New(errs.Unavailable, "core.http.routes_unavailable", "core.errors.unavailable")
	}
	actual := router.GetRoutes()
	var problems []error
	for i, current := range endpoints {
		for _, previous := range endpoints[:i] {
			if (previous.owner != current.owner || previous.path.Kind != current.path.Kind) && prefixesOverlap(previous.path.Pattern, current.path.Pattern) {
				problems = append(problems, fmt.Errorf("endpoint %s from %s overlaps endpoint %s from %s", current.path.Pattern, current.owner, previous.path.Pattern, previous.owner))
			}
		}
		for _, route := range actual {
			if !pathWithin(route.Path, current.path.Pattern) {
				continue
			}
			for _, method := range strings.Split(route.Method, "|") {
				owner, err := r.RouteOwner(method, route.Path)
				if err != nil {
					problems = append(problems, err)
					continue
				}
				if owner != current.owner {
					problems = append(problems, fmt.Errorf("endpoint %s from %s covers route %s %s from %s", current.path.Pattern, current.owner, method, route.Path, owner))
				}
			}
		}
	}
	if len(problems) != 0 {
		return errs.Wrap(errors.Join(problems...), errs.Invalid, "core.http.invalid_paths")
	}
	return nil
}

func pathWithin(value, prefix string) bool {
	return value == prefix || prefix == "/" && strings.HasPrefix(value, "/") || strings.HasPrefix(value, prefix+"/")
}

func prefixesOverlap(first, second string) bool {
	return pathWithin(first, second) || pathWithin(second, first)
}
