// Package fakes provides in-memory implementations of core ports for tests.
package fakes

import (
	"context"
	"slices"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
)

// Subjects is an in-memory subject.Registry configured with record types and
// reference counters. Its zero value is an empty registry. Configure its slices
// and callbacks before using it.
type Subjects struct {
	Types      []subject.Type
	References []subject.Reference
}

var _ subject.Registry = (*Subjects)(nil)

// Type finds a registered record kind.
func (s *Subjects) Type(kind string) (subject.Type, bool) {
	for _, typ := range s.Types {
		if typ.Kind == kind {
			return typ, true
		}
	}
	return subject.Type{}, false
}

// Describe resolves visible references in request order, batching unique ids by
// kind. Missing CanView callbacks deny access. Missing types or resolvers produce
// no summaries. Foreign-tenant and unrequested summaries are always hidden.
func (s *Subjects) Describe(ctx context.Context, refs ...subject.Ref) ([]subject.Summary, error) {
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
		typ, ok := s.Type(kind)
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

// Usages counts the registered holders of a reference in the current tenant.
// A mismatched tenant diagnoses an invalid test scope. Missing counters and
// negative counts diagnose fake configuration errors and cannot permit deletion.
func (s *Subjects) Usages(ctx context.Context, ref subject.Ref) ([]subject.Usage, error) {
	if ref.Tenant != scope.From(ctx).Tenant {
		return nil, errs.New(errs.Forbidden, "core.subject.tenant_mismatch", "core.subject.errors.tenant_mismatch")
	}
	var usages []subject.Usage
	for _, reference := range s.References {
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
}

// Guard refuses deletion while a registered holder refers to the record.
func (s *Subjects) Guard(ctx context.Context, ref subject.Ref) error {
	usages, err := s.Usages(ctx, ref)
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

// UnitOf asks the record owner for a canonical unit reference in this tenant.
// An absent callback or map entry means tenant-wide. It does not call CanView:
// permission checks may themselves need UnitOf to determine the record's unit.
func (s *Subjects) UnitOf(ctx context.Context, ref subject.Ref) (string, error) {
	if ref.Tenant != scope.From(ctx).Tenant {
		return "", errs.New(errs.Forbidden, "core.subject.tenant_mismatch", "core.subject.errors.tenant_mismatch")
	}
	typ, ok := s.Type(ref.Kind())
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
}
