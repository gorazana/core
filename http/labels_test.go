package http

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/gorazana/core/blocks/labels"
)

type fixedLabels map[string]labels.Forms

func (f fixedLabels) Label(_ context.Context, key string) labels.Forms { return f[key] }
func (f fixedLabels) Text(context.Context, string, string, map[string]any) string {
	return ""
}

func TestPageLabels(t *testing.T) {
	resolver := fixedLabels{"receivables.labels.customer": {One: "Fee payer", Other: "Fee payers"}}
	got := resolveLabels(context.Background(), resolver, []string{"receivables.labels.customer", "receivables.labels.fee_item", "not a key"})
	if len(got) != 2 || got["receivables.labels.customer"].One != "Fee payer" || got["receivables.labels.fee_item"].Other != "Fee items" {
		t.Fatalf("labels = %+v", got)
	}
	data, _ := json.Marshal(got["receivables.labels.customer"])
	if string(data) != `{"one":"Fee payer","other":"Fee payers"}` {
		t.Fatalf("prop = %s", data)
	}
	if got := resolveLabels(context.Background(), nil, []string{"people.labels.worker"}); got["people.labels.worker"].One != "Worker" {
		t.Fatalf("without a resolver = %+v", got)
	}
}

// C2: a failing label resolver is logged once, not silently humanised.
func TestLabelResolverFailureIsLoggedOnce(t *testing.T) {
	var r onceReporter
	logged := []string{}
	for range 3 {
		r.report(errors.New("config/labels.json: bad"), func(message string) { logged = append(logged, message) })
	}
	if len(logged) != 1 || !strings.Contains(logged[0], "config/labels.json: bad") {
		t.Fatalf("logged = %q", logged)
	}
}
