package workspace_test

import (
	"math"
	"testing"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/workspace"
)

func TestCompareDirectionAndChange(t *testing.T) {
	cases := []struct {
		name       string
		comparison *contracts.WorkspaceComparison
		locale     string
		trend      string
		change     string
		value      string
	}{
		{"ints up", workspace.CompareCounts(12, 9), "en", contracts.TrendUp, "+3", "12"},
		{"ints down", workspace.CompareCounts(7, 10), "en", contracts.TrendDown, "-3", "7"},
		{"equal", workspace.CompareCounts(5, 5), "en", contracts.TrendFlat, "0", "5"},
		{"zero previous", workspace.CompareCounts(4, 0), "en", contracts.TrendUp, "+4", "4"},
		{"zero both", workspace.CompareCounts(0, 0), "en", contracts.TrendFlat, "0", "0"},
		{"decimals", workspace.Compare(96.45, 95.1, 1), "en", contracts.TrendUp, "+1.4", "96.5"},
		{"flat at shown precision", workspace.Compare(4.001, 4.004, 2), "en", contracts.TrendFlat, "0.00", "4.00"},
		{"grouping en", workspace.CompareCounts(12500, 10000), "en", contracts.TrendUp, "+2,500", "12,500"},
		{"french decimals", workspace.Compare(1234.5, 1234.25, 2), "fr", contracts.TrendUp, "+0,25", "1 234,50"},
		{"unknown locale falls back", workspace.Compare(2.5, 3, 1), "not a tag!", contracts.TrendDown, "-0.5", "2.5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := *tc.comparison
			if got := workspace.Direction(c); got != tc.trend {
				t.Fatalf("direction = %q, want %q", got, tc.trend)
			}
			if got := workspace.FormatChange(tc.locale, c); got != tc.change {
				t.Fatalf("change = %q, want %q", got, tc.change)
			}
			if got := workspace.FormatNumber(tc.locale, c.Current, c.Decimals); got != tc.value {
				t.Fatalf("value = %q, want %q", got, tc.value)
			}
		})
	}
}

func TestCompareKeepsAnExplicitChangeAndRejectsNonNumbers(t *testing.T) {
	c := workspace.Compare(52, 50, 0)
	c.Change = "+2 pts"
	if workspace.FormatChange("en", *c) != "+2 pts" || workspace.Direction(*c) != contracts.TrendUp {
		t.Fatalf("explicit change = %q %q", workspace.FormatChange("en", *c), workspace.Direction(*c))
	}
	if workspace.Direction(*workspace.Compare(math.NaN(), 1, 0)) != "" || workspace.Direction(*workspace.Compare(1, math.Inf(1), 0)) != "" {
		t.Fatal("a non-finite comparison has a direction")
	}
	if c := workspace.Compare(1, 2, 12); c.Decimals != workspace.MaxDecimals {
		t.Fatalf("decimals = %d, want clamped to %d", c.Decimals, workspace.MaxDecimals)
	}
}

func TestPeriodsRegisterReplaceAndSelect(t *testing.T) {
	reg := workspace.NewRegistry()
	if p, ok := workspace.SelectPeriod(reg.Periods(), "quarter"); ok || p.Key != "" {
		t.Fatalf("no periods selected %#v", p)
	}
	if err := reg.AddPeriods(contracts.WorkspacePeriod{Key: "month", Label: "This month"}, contracts.WorkspacePeriod{Key: "quarter", Label: "This quarter", Default: true}); err != nil {
		t.Fatal(err)
	}
	if err := reg.AddPeriods(contracts.WorkspacePeriod{Key: "Bad Key", Label: "x"}); err == nil {
		t.Fatal("an invalid key was accepted")
	}
	if err := reg.AddPeriods(contracts.WorkspacePeriod{Key: "year", Label: "This year", Default: true}); err == nil {
		t.Fatal("a second default was accepted")
	}
	if err := reg.AddPeriods(contracts.WorkspacePeriod{Key: "week"}); err == nil {
		t.Fatal("a period without a label was accepted")
	}
	if err := reg.AddPeriods(contracts.WorkspacePeriod{Key: "month", Label: "Month to date"}); err != nil {
		t.Fatal(err)
	}
	periods := reg.Periods()
	if len(periods) != 2 || periods[0].Key != "month" || periods[0].Label != "Month to date" || periods[1].Key != "quarter" {
		t.Fatalf("periods = %#v", periods)
	}
	for key, want := range map[string]string{"": "quarter", "month": "month", "unknown": "quarter"} {
		if p, ok := workspace.SelectPeriod(periods, key); !ok || p.Key != want {
			t.Fatalf("select %q = %#v, want %s", key, p, want)
		}
	}
	if p, _ := workspace.SelectPeriod([]contracts.WorkspacePeriod{{Key: "a", Label: "A"}, {Key: "b", Label: "B"}}, ""); p.Key != "a" {
		t.Fatalf("without a default the first period is selected: %#v", p)
	}
}

// Better turns a direction into good or bad news: a fall in a metric where
// less is better (overdue items, costs) is good, never shown as bad.
func TestToneFollowsWhichDirectionIsBetter(t *testing.T) {
	cases := []struct{ trend, better, tone string }{
		{contracts.TrendUp, "", ""},
		{contracts.TrendDown, "", ""},
		{contracts.TrendUp, contracts.BetterUp, contracts.TrendToneGood},
		{contracts.TrendDown, contracts.BetterUp, contracts.TrendToneBad},
		{contracts.TrendDown, contracts.BetterDown, contracts.TrendToneGood},
		{contracts.TrendUp, contracts.BetterDown, contracts.TrendToneBad},
		{contracts.TrendFlat, contracts.BetterUp, ""},
		{"", contracts.BetterDown, ""},
		{contracts.TrendUp, "sideways", ""},
	}
	for _, tc := range cases {
		if got := workspace.Tone(tc.trend, tc.better); got != tc.tone {
			t.Fatalf("tone(%q, %q) = %q, want %q", tc.trend, tc.better, got, tc.tone)
		}
	}
}
