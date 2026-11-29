package money

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestCurrencyTable(t *testing.T) {
	for code, want := range map[string]int{"XAF": 0, "XOF": 0, "NGN": 2, "GHS": 2, "KES": 2, "USD": 2, "EUR": 2, "GBP": 2, "JPY": 0, "KWD": 3, "CLF": 4} {
		got, ok := Exponent(code)
		if !ok || got != want {
			t.Errorf("Exponent(%s) = %d %v, want %d", code, got, ok, want)
		}
	}
	for _, code := range []string{"XAU", "XXX", "XTS", "eur", "EU", "ZZZ", ""} {
		if Known(code) {
			t.Errorf("%q must not be a currency", code)
		}
	}
	if !ValidCode("ZZZ") || ValidCode("eur") || ValidCode("EURO") {
		t.Error("ValidCode checks the shape only")
	}
	list := Currencies()
	if len(list) < 150 || list[0].Code != "AED" {
		t.Fatalf("Currencies() = %d, first %v", len(list), list[0])
	}
}

func TestParseAndDecimalRoundTrip(t *testing.T) {
	cases := []struct {
		text, currency string
		minor          int64
		decimal        string
	}{
		{"1500", "XAF", 1500, "1500"},
		{"12.34", "EUR", 1234, "12.34"},
		{"12.3", "EUR", 1230, "12.30"},
		{"-0.05", "USD", -5, "-0.05"},
		{"+7", "GBP", 700, "7.00"},
		{" 0.001 ", "KWD", 1, "0.001"},
		{"12.30", "XAF", 0, ""}, // precision error below
		{"92233720368547758.07", "EUR", math.MaxInt64, "92233720368547758.07"},
	}
	for _, c := range cases {
		m, err := Parse(c.text, c.currency)
		if c.decimal == "" {
			if !errors.Is(err, ErrPrecision) {
				t.Errorf("Parse(%q, %s) = %v, want ErrPrecision", c.text, c.currency, err)
			}
			continue
		}
		if err != nil || m.Minor != c.minor || m.Currency != c.currency {
			t.Errorf("Parse(%q, %s) = %+v %v", c.text, c.currency, m, err)
			continue
		}
		if m.Decimal() != c.decimal {
			t.Errorf("Decimal(%+v) = %q want %q", m, m.Decimal(), c.decimal)
		}
		if back, err := Parse(m.Decimal(), m.Currency); err != nil || back != m {
			t.Errorf("round trip of %+v: %+v %v", m, back, err)
		}
	}
	if _, err := Parse("12.300", "XAF"); !errors.Is(err, ErrPrecision) {
		t.Error("XAF has no decimals")
	}
	if m, err := Parse("12.00", "XAF"); err != nil || m.Minor != 12 {
		t.Errorf("trailing zero decimals are exact: %+v %v", m, err)
	}
	for _, bad := range []string{"", "1.", ".5", "1,00", "1 000", "1e3", "--1", "abc", "0x10", "1.2.3", "92233720368547758.08"} {
		if _, err := Parse(bad, "EUR"); err == nil {
			t.Errorf("Parse(%q) accepted", bad)
		}
	}
	if _, err := Parse("1", "ZZZ"); !errors.Is(err, ErrUnknownCurrency) {
		t.Error("unknown currency")
	}
}

func TestRoundingModes(t *testing.T) {
	type row struct {
		text string
		want map[Rounding]int64
	}
	rows := []row{
		{"1.005", map[Rounding]int64{HalfUp: 101, HalfEven: 100, HalfDown: 100, Down: 100, Up: 101, Floor: 100, Ceiling: 101}},
		{"1.015", map[Rounding]int64{HalfUp: 102, HalfEven: 102, HalfDown: 101, Down: 101, Up: 102, Floor: 101, Ceiling: 102}},
		{"-1.005", map[Rounding]int64{HalfUp: -101, HalfEven: -100, HalfDown: -100, Down: -100, Up: -101, Floor: -101, Ceiling: -100}},
		{"2.0049", map[Rounding]int64{HalfUp: 200, HalfEven: 200, HalfDown: 200, Down: 200, Up: 201, Floor: 200, Ceiling: 201}},
		{"2.0051", map[Rounding]int64{HalfUp: 201, HalfEven: 201, HalfDown: 201, Down: 200, Up: 201, Floor: 200, Ceiling: 201}},
	}
	for _, r := range rows {
		for mode, want := range r.want {
			m, err := ParseRound(r.text, "EUR", mode)
			if err != nil || m.Minor != want {
				t.Errorf("ParseRound(%s, mode %d) = %d %v, want %d", r.text, mode, m.Minor, err, want)
			}
		}
	}
	price := MustFromMinor(10000, "XAF")
	tax, err := price.MulRatio(1925, 10000, HalfUp) // 19.25%
	if err != nil || tax.Minor != 1925 {
		t.Fatalf("MulRatio = %+v %v", tax, err)
	}
	third, _ := MustFromMinor(100, "XAF").MulRatio(1, 3, HalfEven)
	if third.Minor != 33 {
		t.Errorf("1/3 of 100 = %d", third.Minor)
	}
	cash, _ := MustFromMinor(1013, "XAF").RoundToIncrement(25, HalfUp)
	if cash.Minor != 1025 {
		t.Errorf("cash rounding to 25 = %d", cash.Minor)
	}
	if _, err := price.MulRatio(1, 0, HalfUp); err == nil {
		t.Error("a zero denominator must fail")
	}
}

func TestArithmeticRefusesMixedCurrencies(t *testing.T) {
	a, b := MustFromMinor(1500, "XAF"), MustFromMinor(250, "XAF")
	sum, err := a.Add(b)
	if err != nil || sum != MustFromMinor(1750, "XAF") {
		t.Fatalf("Add = %+v %v", sum, err)
	}
	diff, _ := b.Sub(a)
	if diff.Minor != -1250 || diff.Sign() != -1 || diff.Abs().Minor != 1250 {
		t.Fatalf("Sub = %+v", diff)
	}
	euro := MustFromMinor(100, "EUR")
	if _, err := a.Add(euro); !errors.Is(err, ErrCurrencyMismatch) {
		t.Error("Add across currencies")
	}
	if _, err := a.Cmp(euro); !errors.Is(err, ErrCurrencyMismatch) {
		t.Error("Cmp across currencies")
	}
	if a.LessThan(euro) || a.GreaterThan(euro) || a.Equal(euro) {
		t.Error("comparisons across currencies are false")
	}
	if !b.LessThan(a) || !a.GreaterThan(b) {
		t.Error("ordering")
	}
	if _, err := (Money{}).Add(Money{}); !errors.Is(err, ErrUnknownCurrency) {
		t.Error("the zero value has no currency")
	}
	if _, err := MustFromMinor(math.MaxInt64, "EUR").Add(MustFromMinor(1, "EUR")); !errors.Is(err, ErrOverflow) {
		t.Error("overflow")
	}
	if _, err := MustFromMinor(math.MaxInt64/2+1, "EUR").Mul(2); !errors.Is(err, ErrOverflow) {
		t.Error("Mul overflow")
	}
	total, err := Sum("XAF", a, b, b)
	if err != nil || total.Minor != 2000 {
		t.Errorf("Sum = %+v %v", total, err)
	}
	if _, err := Sum("XAF", a, euro); !errors.Is(err, ErrCurrencyMismatch) {
		t.Error("Sum across currencies")
	}
	if _, err := FromMinor(math.MinInt64, "EUR"); !errors.Is(err, ErrOverflow) {
		t.Error("MinInt64 has no negation")
	}
}

func TestAllocateLosesNoMinorUnit(t *testing.T) {
	cases := []struct {
		minor  int64
		ratios []int64
		want   []int64
	}{
		{100, []int64{1, 1, 1}, []int64{34, 33, 33}},
		{5, []int64{3, 7}, []int64{2, 3}},
		{-100, []int64{1, 1, 1}, []int64{-34, -33, -33}},
		{1000, []int64{0, 1}, []int64{0, 1000}},
		{7, []int64{1, 1, 1, 1, 1, 1, 1, 1, 1, 1}, []int64{1, 1, 1, 1, 1, 1, 1, 0, 0, 0}},
		{math.MaxInt64, []int64{math.MaxInt64, 1}, nil},
	}
	for _, c := range cases {
		m := MustFromMinor(c.minor, "XAF")
		shares, err := m.Allocate(c.ratios...)
		if err != nil {
			t.Fatalf("Allocate(%d, %v): %v", c.minor, c.ratios, err)
		}
		total, err := Sum("XAF", shares...)
		if err != nil || total != m {
			t.Errorf("Allocate(%d, %v) sums to %+v", c.minor, c.ratios, total)
		}
		for i, want := range c.want {
			if shares[i].Minor != want {
				t.Errorf("Allocate(%d, %v)[%d] = %d want %d", c.minor, c.ratios, i, shares[i].Minor, want)
			}
		}
	}
	split, _ := MustFromMinor(1001, "EUR").Split(4)
	if split[0].Minor != 251 || split[3].Minor != 250 {
		t.Errorf("Split = %v", split)
	}
	for _, bad := range [][]int64{nil, {0, 0}, {1, -1}} {
		if _, err := MustFromMinor(10, "EUR").Allocate(bad...); !errors.Is(err, ErrRatios) {
			t.Errorf("Allocate(%v) accepted", bad)
		}
	}
}

func TestFormat(t *testing.T) {
	m := MustFromMinor(123456789, "XAF")
	if got := m.Format(FormatOptions{Group: " ", Code: "after"}); got != "123 456 789 XAF" {
		t.Errorf("XAF = %q", got)
	}
	e := MustFromMinor(-123456789, "EUR")
	if got := e.Format(FormatOptions{Group: ".", Point: ","}); got != "EUR -1.234.567,89" {
		t.Errorf("EUR = %q", got)
	}
	if got := MustFromMinor(5, "EUR").Format(FormatOptions{Code: "none"}); got != "0.05" {
		t.Errorf("small = %q", got)
	}
	if got := MustFromMinor(1500, "XAF").String(); got != "XAF 1500" {
		t.Errorf("String = %q", got)
	}
}

func TestJSON(t *testing.T) {
	type line struct {
		Amount Money  `json:"amount"`
		Paid   *Money `json:"paid,omitempty"`
	}
	data, err := json.Marshal(line{Amount: MustFromMinor(1500, "XAF")})
	if err != nil || string(data) != `{"amount":{"minor":1500,"currency":"XAF"}}` {
		t.Fatalf("Marshal = %s %v", data, err)
	}
	var back line
	if err := json.Unmarshal(data, &back); err != nil || back.Amount != MustFromMinor(1500, "XAF") || back.Paid != nil {
		t.Fatalf("Unmarshal = %+v %v", back, err)
	}
	var zero Money
	if err := json.Unmarshal([]byte(`{"minor":0,"currency":""}`), &zero); err != nil || zero != (Money{}) {
		t.Error("the zero value round-trips")
	}
	for _, bad := range []string{`{"minor":1,"currency":"ZZZ"}`, `{"minor":1.5,"currency":"EUR"}`, `{"currency":"EUR"}`, `{"minor":1,"currency":""}`, `{"minor":1,"currency":"EUR","x":1}`, `"EUR 1"`} {
		var m Money
		if err := json.Unmarshal([]byte(bad), &m); err == nil {
			t.Errorf("Unmarshal(%s) accepted", bad)
		}
	}
}

// The TypeScript helpers carry the same exponent table.
func TestTypeScriptTableMatches(t *testing.T) {
	raw, err := os.ReadFile("../../resources/js/lib/money.ts")
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	start, end := strings.Index(body, "// currency table start"), strings.Index(body, "// currency table end")
	if start < 0 || end < start {
		t.Fatal("money.ts has no currency table markers")
	}
	ts := map[string]int{}
	exponent := -1
	for _, token := range regexp.MustCompile(`(\d):|'([A-Z ]+)'`).FindAllStringSubmatch(body[start:end], -1) {
		if token[1] != "" {
			exponent, _ = strconv.Atoi(token[1])
			continue
		}
		for _, code := range strings.Fields(token[2]) {
			ts[code] = exponent
		}
	}
	if len(ts) != len(exponents) {
		t.Errorf("money.ts lists %d currencies, Go %d", len(ts), len(exponents))
	}
	for code, exponent := range exponents {
		if got, ok := ts[code]; !ok || got != exponent {
			t.Errorf("money.ts %s = %d %v, want %d", code, got, ok, exponent)
		}
	}
}
