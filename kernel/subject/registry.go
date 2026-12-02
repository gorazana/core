package subject

import "context"

// Type describes a record type that its owning module permits others to link to.
type Type struct {
	Kind    string
	Label   string
	Resolve func(ctx context.Context, ids []string) ([]Summary, error)
	CanView func(ctx context.Context, ref Ref) (bool, error)
	UnitOf  func(ctx context.Context, ids []string) (map[string]string, error)
}

// Summary contains the display information for a reference.
type Summary struct {
	Ref    Ref
	Label  string
	URL    string
	Exists bool
}

// Reference describes a holder of links to records of the listed kinds.
// Kinds may contain "*" to indicate any kind. Purge handles deleted records.
type Reference struct {
	Name  string
	Kinds []string
	Count func(ctx context.Context, ref Ref) (int, error)
	Purge func(ctx context.Context, ref Ref) error
}

// Usage is the number of links reported by a named reference holder.
type Usage struct {
	Reference string
	Count     int
}

// Registry describes record types, accessible summaries, and reference holders.
// Implementations batch Describe by kind and hide records denied by CanView.
// Guard returns Conflict with code core.subject.in_use for positive usage.
// UnitOf calls the owner's optional Type.UnitOf; an empty result is tenant-wide.
// Nonempty unit references must be canonical and belong to the current tenant.
type Registry interface {
	Type(kind string) (Type, bool)
	Describe(ctx context.Context, refs ...Ref) ([]Summary, error)
	Usages(ctx context.Context, ref Ref) ([]Usage, error)
	Guard(ctx context.Context, ref Ref) error
	UnitOf(ctx context.Context, ref Ref) (string, error)
}
