package workspace

import (
	"math"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"

	"github.com/gorazana/core/contracts"
)

// MaxDecimals bounds WorkspaceComparison.Decimals.
const MaxDecimals = 6

// Compare is the comparison an insight source attaches to a metric: current
// against the previous period's value, shown with decimals fraction digits.
//
//	metric.Comparison = workspace.Compare(96.4, 95.1, 1)
func Compare(current, previous float64, decimals int) *contracts.WorkspaceComparison {
	return &contracts.WorkspaceComparison{Current: current, Previous: previous, Decimals: clampDecimals(decimals)}
}

// CompareCounts is Compare for whole numbers such as record counts.
func CompareCounts(current, previous int64) *contracts.WorkspaceComparison {
	return Compare(float64(current), float64(previous), 0)
}

func clampDecimals(decimals int) int {
	return min(max(decimals, 0), MaxDecimals)
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

func round(v float64, decimals int) float64 {
	scale := math.Pow10(clampDecimals(decimals))
	return math.Round(v*scale) / scale
}

// Delta is current minus previous at the comparison's precision.
func Delta(c contracts.WorkspaceComparison) float64 {
	return round(round(c.Current, c.Decimals)-round(c.Previous, c.Decimals), c.Decimals)
}

// Direction is TrendUp, TrendDown or TrendFlat at the comparison's precision,
// or "" when either value is not a finite number (the comparison is dropped).
func Direction(c contracts.WorkspaceComparison) string {
	if !finite(c.Current) || !finite(c.Previous) {
		return ""
	}
	switch delta := Delta(c); {
	case delta > 0:
		return contracts.TrendUp
	case delta < 0:
		return contracts.TrendDown
	}
	return contracts.TrendFlat
}

// FormatNumber formats value with exactly decimals fraction digits in the
// number format of locale (a language tag such as "en" or "fr"; unknown tags
// fall back to English).
func FormatNumber(locale string, value float64, decimals int) string {
	tag, err := language.Parse(locale)
	if err != nil {
		tag = language.English
	}
	d := clampDecimals(decimals)
	value = round(value, d)
	if value == 0 {
		value = 0 // no negative zero
	}
	return message.NewPrinter(tag).Sprint(number.Decimal(value, number.MinFractionDigits(d), number.MaxFractionDigits(d)))
}

// FormatChange is the signed change shown beside the value: the source's
// own Change when set, else the difference in locale's number format with a
// leading "+" for a rise, "-" for a fall and none when flat.
func FormatChange(locale string, c contracts.WorkspaceComparison) string {
	if c.Change != "" {
		return c.Change
	}
	delta := Delta(c)
	text := FormatNumber(locale, math.Abs(delta), c.Decimals)
	switch {
	case delta > 0:
		return "+" + text
	case delta < 0:
		return "-" + text
	}
	return text
}

// Tone is TrendToneGood when trend moves in the better direction,
// TrendToneBad when it moves the other way, and "" (neutral) when better is
// unset or the trend is flat or unknown.
func Tone(trend, better string) string {
	if better != contracts.BetterUp && better != contracts.BetterDown || trend != contracts.TrendUp && trend != contracts.TrendDown {
		return ""
	}
	if trend == better {
		return contracts.TrendToneGood
	}
	return contracts.TrendToneBad
}
