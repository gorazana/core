package database

import (
	"context"
	"encoding/json"
	"errors"
	"iter"
	"strings"

	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/foundation"
	frameworkfoundation "github.com/goravel/framework/foundation"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// InUnit is embedded in scoped entities whose rows belong to one unit inside
// the tenant (ADR-18). Tenant-wide entities do not embed it.
type InUnit struct {
	Unit string `gorm:"column:unit;index"`
}

// UnitFilter restricts q to the rows of the units where the actor in ctx
// holds permission (ADR-23 R47): a whole-tenant grant leaves q unchanged, a
// unit grant adds "unit IN ?" with Permissions.Where's expanded units, and no
// grant adds "1 = 0". The column is unqualified; a join calls
// Permissions.Where itself. Open mode (no security.permissions) and the
// System actor leave q unchanged without calling the port (R59.7.4).
func UnitFilter(ctx context.Context, q orm.Query, permission string) (orm.Query, error) {
	if scope.From(ctx).Actor.Kind == scope.System {
		return q, nil
	}
	permissions, open, err := permissionsOf(currentApp())
	if err != nil {
		return nil, err
	}
	if open {
		return q, nil
	}
	units, all, err := permissions.Where(ctx, permission)
	switch {
	case err != nil:
		return nil, err
	case all:
		return q, nil
	case len(units) == 0:
		return q.Where("1 = 0"), nil
	default:
		return q.Where("unit IN ?", units), nil
	}
}

// permissionsOf resolves security.permissions; open reports that it is unbound.
func permissionsOf(app foundation.Application) (security.Permissions, bool, error) {
	value, err := app.Make(security.PermissionsBinding)
	if err != nil {
		var unbound *frameworkfoundation.BindingNotFoundError
		if errors.As(err, &unbound) {
			return nil, true, nil
		}
		return nil, false, errs.Wrap(err, errs.Unavailable, "core.security.unavailable")
	}
	permissions, ok := value.(security.Permissions)
	if !ok || isNil(permissions) {
		return nil, false, errs.New(errs.Unavailable, "core.security.unavailable", "core.errors.unavailable")
	}
	return permissions, false, nil
}

// Page selects a keyset page: the rows after the cursor After, at most Limit
// of them (1…1000; 0 means 100).
type Page struct {
	After string
	Limit int
}

// Keyset walks q in ascending order of the order columns, from the row after
// p.After to the end, reading p.Limit rows per statement with a strict ">"
// on the order columns (ADR-23 R47). scan returns a row's cursor: its order
// column's value when order has one column, else the JSON array of its order
// columns' values as strings. The walk stops after the first error, which it
// yields. order names trusted columns, never input.
func Keyset[T any](q orm.Query, order []string, p Page, scan func(*T) string) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		limit := p.Limit
		if limit == 0 {
			limit = 100
		}
		if limit < 1 || limit > 1000 || len(order) == 0 {
			yield(zero, errs.New(errs.Invalid, "core.database.keyset_page", "core.errors.invalid"))
			return
		}
		after := p.After
		for {
			page := q
			if after != "" {
				condition, values, err := keysetAfter(order, after)
				if err != nil {
					yield(zero, err)
					return
				}
				page = page.Where(condition, values...)
			}
			for _, column := range order {
				page = page.OrderBy(column)
			}
			var rows []T
			if err := page.Limit(limit).Find(&rows); err != nil {
				yield(zero, err)
				return
			}
			for i := range rows {
				if !yield(rows[i], nil) {
					return
				}
			}
			if len(rows) < limit {
				return
			}
			after = scan(&rows[len(rows)-1])
		}
	}
}

// keysetAfter is the strict ">" on order for a cursor.
func keysetAfter(order []string, cursor string) (string, []any, error) {
	if len(order) == 1 {
		return order[0] + " > ?", []any{cursor}, nil
	}
	var parts []string
	if err := json.Unmarshal([]byte(cursor), &parts); err != nil || len(parts) != len(order) {
		return "", nil, errs.New(errs.Invalid, "core.database.keyset_cursor", "core.errors.invalid")
	}
	values := make([]any, len(parts))
	for i, part := range parts {
		values[i] = part
	}
	return "(" + strings.Join(order, ", ") + ") > (" + strings.TrimSuffix(strings.Repeat("?, ", len(order)), ", ") + ")", values, nil
}
