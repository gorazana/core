package module

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"

	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/hr"
	"github.com/gorazana/core/contracts/pipelines"
	"github.com/gorazana/core/facades"
)

// ConversionTargets declares the conversion targets an owner registers
// (core/contracts/pipelines). A target's key is "<owner>.<name>", unique,
// and its definition must validate. Pipelines reads them through
// ConversionTargetReader.
func (r *Registry) ConversionTargets(owner string, targets ...pipelines.ConversionTarget) {
	if !r.owner(owner) {
		return
	}
	fail := func(format string, args ...any) {
		r.errors = append(r.errors, fmt.Errorf("conversion targets from %s: "+format, append([]any{owner}, args...)...))
	}
	seen := map[string]bool{}
	for _, e := range r.conversionTargets {
		seen[e.value.Definition().Key] = true
	}
	for _, target := range targets {
		if nilValue(target) {
			fail("nil target")
			return
		}
		d := target.Definition()
		if err := d.Validate(); err != nil || d.Module != owner {
			fail("invalid target %q (its key must start with %q)", d.Key, owner+".")
			return
		}
		if seen[d.Key] {
			fail("target %q registered twice", d.Key)
			return
		}
		seen[d.Key] = true
	}
	for _, target := range targets {
		r.conversionTargets = append(r.conversionTargets, entry[pipelines.ConversionTarget]{owner: owner, value: target})
	}
}

// ConversionTargetReader returns the registered targets as the read-only
// pipelines.ConversionTargets port, ordered by key.
func (r *Registry) ConversionTargetReader() (pipelines.ConversionTargets, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	list := ordered(r, r.conversionTargets)
	sort.SliceStable(list, func(i, j int) bool { return list[i].Definition().Key < list[j].Definition().Key })
	return conversionTargets(list), nil
}

type conversionTargets []pipelines.ConversionTarget

func (c conversionTargets) Target(key string) (pipelines.ConversionTarget, bool) {
	for _, target := range c {
		if target.Definition().Key == key {
			return target, true
		}
	}
	return nil, false
}

func (c conversionTargets) Targets() []pipelines.ConversionTarget {
	return append([]pipelines.ConversionTarget(nil), c...)
}

var countryPattern = regexp.MustCompile(`^([A-Z]{2})?$`)

// PayrollPacks declares payroll rules packs (core/contracts/hr), one per
// ISO 3166-1 alpha-2 country across owners; the country "" is Payroll's
// generic calculator. Payroll reads them through PayrollPackReader.
func (r *Registry) PayrollPacks(owner string, packs ...hr.PayrollRules) {
	if !r.owner(owner) {
		return
	}
	fail := func(format string, args ...any) {
		r.errors = append(r.errors, fmt.Errorf("payroll packs from %s: "+format, append([]any{owner}, args...)...))
	}
	seen := map[string]bool{}
	for _, e := range r.payrollPacks {
		seen[e.value.Country()] = true
	}
	for _, pack := range packs {
		if nilValue(pack) {
			fail("nil pack")
			return
		}
		if !countryPattern.MatchString(pack.Country()) {
			fail("country %q must be an ISO 3166-1 alpha-2 code or \"\"", pack.Country())
			return
		}
		if seen[pack.Country()] {
			fail("country %q registered twice", pack.Country())
			return
		}
		seen[pack.Country()] = true
	}
	for _, pack := range packs {
		r.payrollPacks = append(r.payrollPacks, entry[hr.PayrollRules]{owner: owner, value: pack})
	}
}

// PayrollPackReader returns the registered packs as the read-only
// hr.PayrollPacks port.
func (r *Registry) PayrollPackReader() (hr.PayrollPacks, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return payrollPacks(ordered(r, r.payrollPacks)), nil
}

type payrollPacks []hr.PayrollRules

func (p payrollPacks) Rules(country string) (hr.PayrollRules, bool) {
	var fallback hr.PayrollRules
	for _, pack := range p {
		switch {
		case country != "" && pack.Country() == country:
			return pack, true
		case pack.Country() == "":
			fallback = pack
		}
	}
	return fallback, fallback != nil
}

func (p payrollPacks) Countries() []string {
	var out []string
	for _, pack := range p {
		if pack.Country() != "" {
			out = append(out, pack.Country())
		}
	}
	sort.Strings(out)
	return out
}

// ErrNoPayrollRules: neither the organisation's country nor the generic
// calculator has registered rules.
var ErrNoPayrollRules = errors.New("no payroll rules for the organisation's country")

// PayrollRulesFor returns the payroll rules of the organisation in ctx: its
// country's pack (the country comes from the organisation profile), else
// the generic calculator.
func PayrollRulesFor(ctx context.Context) (hr.PayrollRules, error) {
	country := ""
	if profiles, err := facades.Resolve[corecontracts.OrganisationProfiles](corecontracts.OrganisationProfileBinding); err == nil {
		profile, err := profiles.Profile(ctx)
		if err != nil {
			return nil, err
		}
		country = profile.Country
	}
	packs, err := Current().PayrollPackReader()
	if err != nil {
		return nil, err
	}
	rules, ok := packs.Rules(country)
	if !ok {
		return nil, fmt.Errorf("%w (%q)", ErrNoPayrollRules, country)
	}
	return rules, nil
}

// ConversionTargets declares an owner's conversion targets in the current
// registry.
func ConversionTargets(owner string, targets ...pipelines.ConversionTarget) {
	Current().ConversionTargets(owner, targets...)
}

// PayrollPacks declares an owner's payroll rules packs in the current
// registry.
func PayrollPacks(owner string, packs ...hr.PayrollRules) { Current().PayrollPacks(owner, packs...) }
