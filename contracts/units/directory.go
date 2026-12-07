package units

import (
	"context"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/scope"
)

// DirectoryBinding resolves Directory. It is optional and core binds no
// default (ADR-23 R38).
const DirectoryBinding = "units.directory"

// Unit is one node of the provider's structure.
type Unit struct {
	Ref    string // subject.Ref text, for example "directory.organisation:12@7"
	Kind   string // defined by the provider; core never reads it
	Label  string
	Parent string // "" for a top-level unit; a team spanning organisations has none
}

// Directory answers for the tenant in ctx's scope.
//
//   - Find omits unknown refs.
//   - MemberOf lists the units the actor belongs to, directly and by
//     inheritance, teams included.
//   - Within reports whether inner equals unit, sits below it, or is covered
//     by it (a team covers the units the provider links to it).
//   - Covered lists every inner with Within(unit, inner):
//     Within(g, u) ⇔ u ∈ Covered(g).
//   - Resolve returns the working unit chosen in the request's session, or ""
//     for the whole tenant. It returns only "" or a unit u with Within(m, u)
//     for some m in MemberOf of the actor in ctx.
type Directory interface {
	Find(ctx context.Context, refs ...string) (map[string]Unit, error)
	MemberOf(ctx context.Context, actor scope.ActorID) ([]string, error)
	Within(ctx context.Context, unit, inner string) (bool, error)
	Covered(ctx context.Context, unit string) ([]string, error)
	Resolve(ctx context.Context, req security.Request) (string, error)
}
