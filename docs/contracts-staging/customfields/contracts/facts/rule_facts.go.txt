// rule_facts.go: the fact provider port, implemented by every module that
// registers facts.
//
// Contract   Binding key                    Implemented by  Used by
// RuleFacts  (none: core/module RuleFacts)  fact owners     rule consumers (pipelines first)
package facts

import (
	"context"

	"github.com/gorazana/core/blocks/rules"
)

// RuleFacts reads the current values of the facts one module registered,
// for one subject. A module implements it once and registers it with its
// fact definitions through core/module (module.RuleFacts).
//
// ReadFacts is called inside the caller's tenant scope (the context carries
// it) and must read only that organisation's data. It returns values only
// for the keys it was asked for, all of them the owner's own facts:
//   - a value for a fact it read (rules.Text, Number, Bool, Date);
//   - rules.Absent() for a fact known to have no value (nothing paid yet);
//   - nothing for a fact it cannot say about this subject, which makes the
//     condition unknown.
//
// An error means the source failed as a whole (its store is unavailable);
// the caller treats every key it asked for as unknown. Facts carry values,
// never secrets or personal answers marked sensitive.
type RuleFacts interface {
	ReadFacts(ctx context.Context, subject rules.Subject, keys []string) (rules.Facts, error)
}

// RuleFactsFunc adapts a function to RuleFacts.
type RuleFactsFunc func(ctx context.Context, subject rules.Subject, keys []string) (rules.Facts, error)

// ReadFacts calls f.
func (f RuleFactsFunc) ReadFacts(ctx context.Context, subject rules.Subject, keys []string) (rules.Facts, error) {
	return f(ctx, subject, keys)
}
