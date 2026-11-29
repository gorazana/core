package http

import (
	"context"
	"sync"

	"github.com/gorazana/core/blocks/labels"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
)

// LabelForms is one noun's resolved words, as a page prop
// (core/resources/js/lib/labels.ts).
type LabelForms struct {
	One   string `json:"one"`
	Other string `json:"other"`
}

// Labels resolves label keys ("<module>.labels.<noun>") for a page in the
// reader's language through Localisation's LabelResolver: a controller adds
// the result to its props, and the page fills {noun} and {nouns}. Without a
// resolver each noun is humanised; an invalid key is left out.
func Labels(ctx context.Context, keys ...string) map[string]LabelForms {
	return resolveLabels(ctx, labelResolver(), keys)
}

// labelResolver is the bound LabelResolver, or nil. A binding that fails
// (for example an unreadable product label file) is logged once per process
// instead of silently showing humanised nouns.
func labelResolver() contracts.LabelResolver {
	resolver, err := facades.Resolve[contracts.LabelResolver](contracts.LabelResolverBinding)
	if err != nil {
		resolverFailure.report(err, func(message string) { facades.Log().Error(message) })
		return nil
	}
	return resolver
}

// onceReporter logs the first failure only.
type onceReporter struct{ once sync.Once }

func (r *onceReporter) report(err error, log func(string)) {
	r.once.Do(func() {
		log("labels: the label resolver is unavailable, so generic nouns show their humanised words: " + err.Error())
	})
}

var resolverFailure onceReporter

func resolveLabels(ctx context.Context, resolver contracts.LabelResolver, keys []string) map[string]LabelForms {
	out := make(map[string]LabelForms, len(keys))
	for _, key := range keys {
		_, noun, err := labels.ParseKey(key)
		if err != nil {
			continue
		}
		forms := labels.Humanise(noun)
		if resolver != nil {
			if resolved := resolver.Label(ctx, key); !resolved.Empty() {
				forms = resolved
			}
		}
		out[key] = LabelForms{One: forms.One, Other: forms.Other}
	}
	return out
}
