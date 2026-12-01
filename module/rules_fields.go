package module

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/gorazana/core/blocks/fields"
	"github.com/gorazana/core/blocks/rules"
	"github.com/gorazana/core/contracts/facts"
)

// RuleFactSource is one owner's facts and the provider that reads them
// (docs/architecture/rules-and-fields.md). ChangeEvents are the outbox
// event types after which a consumer should re-evaluate conditions that
// use these facts ("receivables.payment.applied").
type RuleFactSource struct {
	Facts        []rules.Fact
	Provider     facts.RuleFacts
	ChangeEvents []string
}

var changeEventPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)

// RuleFacts declares the facts an owner publishes. Fact keys start with
// the owner's key and are unique across owners; an owner registers one
// source.
func (r *Registry) RuleFacts(owner string, source RuleFactSource) {
	if !r.owner(owner) {
		return
	}
	fail := func(format string, args ...any) {
		r.errors = append(r.errors, fmt.Errorf("rule facts from %s: "+format, append([]any{owner}, args...)...))
	}
	if nilValue(source.Provider) {
		fail("no provider")
		return
	}
	if len(source.Facts) == 0 {
		fail("no facts")
		return
	}
	for _, e := range r.ruleFacts {
		if e.owner == owner {
			fail("registered twice")
			return
		}
	}
	seen := map[string]bool{}
	for _, f := range source.Facts {
		if err := f.Validate(); err != nil {
			fail("%v", err)
			return
		}
		if rules.Owner(f.Key) != owner || seen[f.Key] {
			fail("fact %q must be unique and start with %q", f.Key, owner+".")
			return
		}
		seen[f.Key] = true
	}
	for _, event := range source.ChangeEvents {
		if !changeEventPattern.MatchString(event) {
			fail("change event %q must be <module>.<subject>.<happened>", event)
			return
		}
	}
	source.Facts = slices.Clone(source.Facts)
	source.ChangeEvents = slices.Clone(source.ChangeEvents)
	r.ruleFacts = append(r.ruleFacts, entry[RuleFactSource]{owner: owner, value: source})
}

// RuleFactReader returns the registered facts and their providers, for
// consumers that validate and evaluate rules.
func (r *Registry) RuleFactReader() (RuleFactReader, error) {
	if err := r.Validate(); err != nil {
		return RuleFactReader{}, err
	}
	reader := RuleFactReader{catalogue: &rules.Registry{}, providers: map[string]facts.RuleFacts{}, events: map[string][]string{}}
	for _, e := range orderedEntries(r, r.ruleFacts) {
		for _, f := range e.value.Facts {
			if err := reader.catalogue.Register(f); err != nil {
				return RuleFactReader{}, err
			}
		}
		reader.providers[e.owner] = e.value.Provider
		reader.events[e.owner] = e.value.ChangeEvents
	}
	return reader, nil
}

// RuleFactReader is the boot-time catalogue of facts with the providers
// that read them. It is safe for concurrent use. A fact whose module is not
// installed is simply absent: conditions over it evaluate to unknown.
type RuleFactReader struct {
	catalogue *rules.Registry
	providers map[string]facts.RuleFacts
	events    map[string][]string
}

// Lookup implements rules.Lookup.
func (r RuleFactReader) Lookup(key string) (rules.Fact, bool) { return r.catalogue.Lookup(key) }

// Facts lists the facts that can be read for a subject kind ("" for all).
func (r RuleFactReader) Facts(kind string) []rules.Fact { return r.catalogue.ForSubject(kind) }

// ChangeEvents lists the events after which conditions over the given
// facts should be re-evaluated, without repeats.
func (r RuleFactReader) ChangeEvents(keys ...string) []string {
	var out []string
	for _, key := range keys {
		for _, event := range r.events[rules.Owner(key)] {
			if !slices.Contains(out, event) {
				out = append(out, event)
			}
		}
	}
	return out
}

// Read asks each owning provider for the registered keys that apply to
// the subject. Unregistered keys, keys for another subject kind and values
// a provider returns for keys it was not asked are left out (unknown). A
// failing provider leaves its keys out and its error is returned joined
// with the others, beside the facts the other providers read.
func (r RuleFactReader) Read(ctx context.Context, subject rules.Subject, keys []string) (rules.Facts, error) {
	if !subject.Valid() {
		return nil, fmt.Errorf("rule facts: invalid subject %q/%q", subject.Kind, subject.ID)
	}
	byOwner := map[string][]string{}
	var owners []string
	for _, key := range keys {
		f, ok := r.catalogue.Lookup(key)
		if !ok || !f.AppliesTo(subject.Kind) {
			continue
		}
		owner := rules.Owner(key)
		if _, ok := byOwner[owner]; !ok {
			owners = append(owners, owner)
		}
		if !slices.Contains(byOwner[owner], key) {
			byOwner[owner] = append(byOwner[owner], key)
		}
	}
	out := rules.Facts{}
	var errs []error
	for _, owner := range owners {
		asked := byOwner[owner]
		values, err := r.providers[owner].ReadFacts(ctx, subject, slices.Clone(asked))
		if err != nil {
			errs = append(errs, fmt.Errorf("rule facts of %s: %w", owner, err))
			continue
		}
		for key, value := range values {
			if slices.Contains(asked, key) {
				out[key] = value
			}
		}
	}
	return out, errors.Join(errs...)
}

// Evaluate reads the facts a rule uses for a subject and evaluates it.
// local adds facts the consumer defines and reads itself (its own form
// answers, built-in dates), consulted before the registry; localValues are
// their values. A provider error is returned beside the outcome, in which
// that provider's facts are unknown.
func (r RuleFactReader) Evaluate(ctx context.Context, rule rules.Rule, subject rules.Subject, local rules.Lookup, localValues rules.Facts) (rules.Outcome, error) {
	var remote []string
	for _, key := range rule.FactKeys() {
		if local != nil {
			if _, ok := local.Lookup(key); ok {
				continue
			}
		}
		remote = append(remote, key)
	}
	values, err := r.Read(ctx, subject, remote)
	if values == nil {
		values = rules.Facts{}
	}
	for key, value := range localValues {
		values[key] = value
	}
	return rules.Evaluate(rule, rules.Lookups{local, r.catalogue}, values), err
}

// CustomFields declares the record types of an owner that carry custom
// fields ("people.worker"). Keys start with the owner's key and are unique.
// The owner stores the fields and answers in its own tables through
// core/fieldstore.
func (r *Registry) CustomFields(owner string, targets ...fields.Target) {
	if !r.owner(owner) {
		return
	}
	for _, t := range targets {
		if err := t.Validate(); err != nil {
			r.errors = append(r.errors, fmt.Errorf("custom fields from %s: %w", owner, err))
			return
		}
		if t.Owner() != owner {
			r.errors = append(r.errors, fmt.Errorf("custom fields from %s: target %q belongs to another module", owner, t.Key))
			return
		}
		for _, e := range r.fieldTargets {
			if e.value.Key == t.Key {
				r.errors = append(r.errors, fmt.Errorf("duplicate custom-field target %q from %s", t.Key, owner))
				return
			}
		}
		r.fieldTargets = append(r.fieldTargets, entry[fields.Target]{owner: owner, value: t})
	}
}

// CustomFieldTargets lists the declared record types in owner order.
func (r *Registry) CustomFieldTargets() ([]fields.Target, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return ordered(r, r.fieldTargets), nil
}

// CustomFieldTarget returns one declared record type.
func (r *Registry) CustomFieldTarget(key string) (fields.Target, bool) {
	for _, e := range r.fieldTargets {
		if e.value.Key == key {
			return e.value, true
		}
	}
	return fields.Target{}, false
}

// RuleFacts declares an owner's facts in the current registry.
func RuleFacts(owner string, source RuleFactSource) { Current().RuleFacts(owner, source) }

// CustomFields declares an owner's custom-field record types in the
// current registry.
func CustomFields(owner string, targets ...fields.Target) { Current().CustomFields(owner, targets...) }
