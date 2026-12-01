package subject

import (
	"context"
	"strconv"
	"strings"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// Ref identifies a record by its owner, type, textual identity, and tenant.
type Ref struct {
	Module string
	Type   string
	ID     string
	Tenant scope.TenantID
}

// New constructs a reference with the tenant from ctx. It preserves the owner's
// supplied strings without validation; Parse validates serialized references.
func New(ctx context.Context, module, typ, id string) Ref {
	return Ref{Module: module, Type: typ, ID: id, Tenant: scope.From(ctx).Tenant}
}

// Kind returns the module and record type joined by a dot, or empty for zero Ref.
func (r Ref) Kind() string {
	if r.IsZero() {
		return ""
	}
	return r.Module + "." + r.Type
}

// String returns module.type:id@tenant, or an empty string for the zero Ref.
// IDs may contain colons and at signs; the first colon and last at sign delimit
// the kind and tenant when parsing.
func (r Ref) String() string {
	if r.IsZero() {
		return ""
	}
	return r.Kind() + ":" + r.ID + "@" + strconv.FormatUint(uint64(r.Tenant), 10)
}

// Parse reads module.type:id@tenant. The module key must match the approved
// lowercase, 2–32 character module grammar. Type and ID must be nonempty; the
// first colon ends the kind and the final at sign starts a uint64 tenant.
// A malformed or empty reference returns Invalid with code core.subject.invalid.
func Parse(s string) (Ref, error) {
	kind, rest, found := strings.Cut(s, ":")
	if !found {
		return Ref{}, invalidRef()
	}
	module, typ, found := strings.Cut(kind, ".")
	if !found || !validModule(module) || typ == "" {
		return Ref{}, invalidRef()
	}
	at := strings.LastIndexByte(rest, '@')
	if at <= 0 || at == len(rest)-1 {
		return Ref{}, invalidRef()
	}
	tenant, err := strconv.ParseUint(rest[at+1:], 10, 64)
	if err != nil {
		return Ref{}, invalidRef()
	}
	return Ref{Module: module, Type: typ, ID: rest[:at], Tenant: scope.TenantID(tenant)}, nil
}

// IsZero reports whether every field has its zero value.
func (r Ref) IsZero() bool {
	return r == (Ref{})
}

func validModule(module string) bool {
	if len(module) < 2 || len(module) > 32 || module[0] < 'a' || module[0] > 'z' {
		return false
	}
	for i := 1; i < len(module); i++ {
		c := module[i]
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return true
}

func invalidRef() *errs.Error {
	return errs.New(errs.Invalid, "core.subject.invalid", "core.errors.subject_invalid")
}
