package subjects

import (
	"context"
	"slices"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
)

type registry struct {
	source extension.Source
}

// New reads subject types and reference holders from src on each operation.
// A missing source fails closed. Source and owner callback failures are typed
// errors; Type reports false because its port has no error result.
func New(src extension.Source) subject.Registry {
	return &registry{source: src}
}

func (r *registry) ready() error {
	if r == nil || nilValue(r.source) {
		return unavailable(nil)
	}
	return nil
}

func (r *registry) Type(kind string) (subject.Type, bool) {
	type lookup struct {
		typ   subject.Type
		found bool
	}
	result, err := guarded(func() (lookup, error) {
		if err := r.ready(); err != nil {
			return lookup{}, err
		}
		typ, found := subject.Types.Get(r.source, kind)
		return lookup{typ: typ, found: found}, nil
	})
	if err != nil {
		return subject.Type{}, false
	}
	return result.typ, result.found
}

func (r *registry) Describe(ctx context.Context, refs ...subject.Ref) ([]subject.Summary, error) {
	return guarded(func() ([]subject.Summary, error) {
		if err := r.ready(); err != nil {
			return nil, err
		}
		return r.describe(ctx, refs)
	})
}

func (r *registry) describe(ctx context.Context, refs []subject.Ref) ([]subject.Summary, error) {
	type batch struct {
		typ subject.Type
		ids []string
	}
	tenant := scope.From(ctx).Tenant
	allowed := make(map[subject.Ref]bool)
	batches := make(map[string]*batch)
	var kinds []string
	for _, ref := range refs {
		if ref.Tenant != tenant || allowed[ref] {
			continue
		}
		kind := ref.Kind()
		typ, ok := subject.Types.Get(r.source, kind)
		if !ok || typ.CanView == nil || typ.Resolve == nil {
			continue
		}
		visible, err := typ.CanView(ctx, ref)
		if err != nil {
			return nil, err
		}
		if !visible {
			continue
		}
		allowed[ref] = true
		if batches[kind] == nil {
			batches[kind] = &batch{typ: typ}
			kinds = append(kinds, kind)
		}
		batches[kind].ids = append(batches[kind].ids, ref.ID)
	}

	resolved := make(map[subject.Ref]subject.Summary)
	for _, kind := range kinds {
		batch := batches[kind]
		summaries, err := batch.typ.Resolve(ctx, batch.ids)
		if err != nil {
			return nil, err
		}
		for _, summary := range summaries {
			if summary.Ref.Kind() == kind && allowed[summary.Ref] {
				resolved[summary.Ref] = summary
			}
		}
	}
	var summaries []subject.Summary
	for _, ref := range refs {
		if summary, ok := resolved[ref]; ok {
			summaries = append(summaries, summary)
		}
	}
	return summaries, nil
}

func (r *registry) Usages(ctx context.Context, ref subject.Ref) ([]subject.Usage, error) {
	return guarded(func() ([]subject.Usage, error) {
		if err := r.ready(); err != nil {
			return nil, err
		}
		if ref.Tenant != scope.From(ctx).Tenant {
			return nil, errs.New(errs.Forbidden, "core.subject.tenant_mismatch", "core.subject.errors.tenant_mismatch")
		}
		var usages []subject.Usage
		for _, reference := range subject.References.All(r.source) {
			if !slices.Contains(reference.Kinds, ref.Kind()) && !slices.Contains(reference.Kinds, "*") {
				continue
			}
			if reference.Count == nil {
				return nil, errs.New(errs.Internal, "core.subject.count_required", "core.subject.errors.count_required")
			}
			count, err := reference.Count(ctx, ref)
			if err != nil {
				return nil, err
			}
			if count < 0 {
				return nil, errs.New(errs.Internal, "core.subject.invalid_count", "core.subject.errors.invalid_count")
			}
			usages = append(usages, subject.Usage{Reference: reference.Name, Count: count})
		}
		return usages, nil
	})
}

func (r *registry) Guard(ctx context.Context, ref subject.Ref) error {
	usages, err := r.Usages(ctx, ref)
	if err != nil {
		return err
	}
	for _, usage := range usages {
		if usage.Count > 0 {
			return errs.New(errs.Conflict, "core.subject.in_use", "core.subject.errors.in_use")
		}
	}
	return nil
}

func (r *registry) UnitOf(ctx context.Context, ref subject.Ref) (string, error) {
	return guarded(func() (string, error) {
		if err := r.ready(); err != nil {
			return "", err
		}
		if ref.Tenant != scope.From(ctx).Tenant {
			return "", errs.New(errs.Forbidden, "core.subject.tenant_mismatch", "core.subject.errors.tenant_mismatch")
		}
		typ, ok := subject.Types.Get(r.source, ref.Kind())
		if !ok {
			return "", errs.New(errs.NotFound, "core.subject.type_not_found", "core.subject.errors.type_not_found")
		}
		if typ.UnitOf == nil {
			return "", nil
		}
		units, err := typ.UnitOf(ctx, []string{ref.ID})
		if err != nil {
			return "", err
		}
		unit := units[ref.ID]
		if unit == "" {
			return "", nil
		}
		unitRef, err := subject.Parse(unit)
		if err != nil {
			return "", err
		}
		if unitRef.String() != unit {
			return "", errs.New(errs.Invalid, "core.subject.invalid", "core.errors.subject_invalid")
		}
		if unitRef.Tenant != ref.Tenant {
			return "", errs.New(errs.Forbidden, "core.subject.tenant_mismatch", "core.subject.errors.tenant_mismatch")
		}
		return unit, nil
	})
}
