package extension

import (
	"fmt"
	"reflect"
	"strings"
)

// KeyRule controls how the registry checks contribution keys.
type KeyRule uint8

const (
	// OwnerKeys requires unique keys beginning with the contributor's owner.
	// The core owner may use the reserved prefixes accepted by the registry.
	OwnerKeys KeyRule = iota
	// SharedKeys requires unique keys without requiring an owner prefix.
	SharedKeys
	// Unkeyed allows contributions without keys, including duplicate items.
	Unkeyed
)

// Options configures a point. Key is required unless Keys is Unkeyed, in which
// case it must be nil. The zero KeyRule selects OwnerKeys. Validate is optional
// and is called by the registry during contribution registration.
type Options[T any] struct {
	Key      func(T) string
	Keys     KeyRule
	Validate func(owner string, item T) error
}

// Descriptor is a point's untyped definition, passed to the registry by Add.
// Err records invalid definition options or names; the registry reports it at
// boot. Key returns an empty string for an invalid item or a panicking callback.
// Validate, when present, returns an error for those cases.
type Descriptor struct {
	Name     string
	Keys     KeyRule
	Key      func(item any) string
	Validate func(owner string, item any) error
	Err      error

	id *definition
}

// A definition has nonzero size so distinct allocations have distinct addresses.
type definition struct{ _ byte }

// SameDefinition reports whether both descriptors came from the same Define
// call. It lets registries reject independently defined points with the same
// name while accepting repeated contributions to one point. A zero descriptor
// has no identity, even when compared with itself.
func (d Descriptor) SameDefinition(other Descriptor) bool {
	return d.id != nil && d.id == other.id
}

// Registrar receives contributions for one provider's module during Register.
// Implementations report errors through their registry rather than panicking.
type Registrar interface {
	Owner() string
	Contribute(point Descriptor, items []any)
}

// Contribution associates a value with its contributing module.
type Contribution struct {
	Owner string
	Item  any
}

// Source reads contributions after boot in module dependency order, followed by
// registration order. Implementations are responsible for safe concurrent reads.
type Source interface {
	Contributions(point string) []Contribution
}

// Point is a typed definition without storage. Define constructs a usable point;
// its zero value is invalid. Contribution data belongs to the application's
// registry, supplied separately through Registrar and Source.
type Point[T any] struct{ d Descriptor }

// Define creates a point named <owner>.<name>, with lower snake case segments.
// Nested names such as core.data.sources are allowed. The owner follows the
// module key grammar: 2–32 characters beginning with a lowercase letter.
// Define never calls user callbacks or panics for invalid input; it records an
// error in the descriptor so the registry can report the problem during boot.
func Define[T any](name string, opt Options[T]) *Point[T] {
	d := Descriptor{Name: name, Keys: opt.Keys, id: new(definition)}
	if !validName(name) {
		d.Err = fmt.Errorf("extension point %q: invalid name", name)
	} else {
		switch opt.Keys {
		case OwnerKeys, SharedKeys:
			if opt.Key == nil {
				d.Err = fmt.Errorf("extension point %q: keyed points require a key function", name)
			}
		case Unkeyed:
			if opt.Key != nil {
				d.Err = fmt.Errorf("extension point %q: unkeyed points cannot have a key function", name)
			}
		default:
			d.Err = fmt.Errorf("extension point %q: unknown key rule %d", name, opt.Keys)
		}
	}
	if opt.Key != nil && opt.Keys != Unkeyed {
		d.Key = func(raw any) (key string) {
			v, ok := typedItem[T](raw)
			if !ok {
				return ""
			}
			defer func() {
				if recover() != nil {
					key = ""
				}
			}()
			return opt.Key(v)
		}
	}
	if opt.Validate != nil {
		d.Validate = func(owner string, raw any) (err error) {
			v, ok := typedItem[T](raw)
			if !ok {
				return fmt.Errorf("extension point %q: expected a non-nil %v, got %T", name, reflect.TypeFor[T](), raw)
			}
			defer func() {
				if recover() != nil {
					err = fmt.Errorf("extension point %q: validator panicked", name)
				}
			}()
			return opt.Validate(owner, v)
		}
	}
	return &Point[T]{d: d}
}

// Name returns the point's name, or an empty string for an uninitialized point.
func (p *Point[T]) Name() string {
	if p == nil {
		return ""
	}
	return p.d.Name
}

// Descriptor returns a copy of the definition. Mutating its fields does not
// change the point. Nil and zero points return a descriptor with an error.
func (p *Point[T]) Descriptor() Descriptor {
	if p == nil || p.d.id == nil {
		return Descriptor{Err: fmt.Errorf("extension point was not defined")}
	}
	return p.d
}

// Add submits the definition and a new slice of values to r, including an empty
// slice when there are no items. Invalid definitions are submitted too, allowing
// the registry to report them. Ownership, uniqueness, and item validation belong
// to the registry. Nil and typed-nil registrars receive no call.
func (p *Point[T]) Add(r Registrar, items ...T) {
	if isNil(r) {
		return
	}
	values := make([]any, len(items))
	for i, item := range items {
		values[i] = item
	}
	r.Contribute(p.Descriptor(), values)
}

// All returns the point's contributions in source order. Nil or mismatched
// items are skipped. The result slice is new; values retain their normal Go copy
// semantics, so referenced data is not deep-copied.
func (p *Point[T]) All(s Source) []T {
	var result []T
	for _, contribution := range p.contributions(s) {
		if item, ok := typedItem[T](contribution.Item); ok {
			result = append(result, item)
		}
	}
	return result
}

// Get returns the first item whose key matches key. It returns false for
// Unkeyed points, empty keys, invalid definitions, or absent contributions.
func (p *Point[T]) Get(s Source, key string) (T, bool) {
	var zero T
	if p == nil || p.d.Err != nil || p.d.Key == nil || key == "" {
		return zero, false
	}
	for _, contribution := range p.contributions(s) {
		if item, ok := typedItem[T](contribution.Item); ok && p.d.Key(contribution.Item) == key {
			return item, true
		}
	}
	return zero, false
}

// ByOwner returns only the named owner's contributions, preserving source order
// and the same slice and value copying behavior as All.
func (p *Point[T]) ByOwner(s Source, owner string) []T {
	var result []T
	for _, contribution := range p.contributions(s) {
		if contribution.Owner == owner {
			if item, ok := typedItem[T](contribution.Item); ok {
				result = append(result, item)
			}
		}
	}
	return result
}

func (p *Point[T]) contributions(s Source) []Contribution {
	if p == nil || p.d.id == nil || p.d.Err != nil || isNil(s) {
		return nil
	}
	return s.Contributions(p.d.Name)
}

func typedItem[T any](raw any) (T, bool) {
	item, ok := raw.(T)
	return item, ok && !isNil(raw)
}

func isNil(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

func validName(name string) bool {
	parts := strings.Split(name, ".")
	if len(parts) < 2 || len(parts[0]) < 2 || len(parts[0]) > 32 {
		return false
	}
	for _, part := range parts {
		if len(part) == 0 || part[0] < 'a' || part[0] > 'z' {
			return false
		}
		for i := 1; i < len(part); i++ {
			c := part[i]
			if (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
				return false
			}
		}
	}
	return true
}
