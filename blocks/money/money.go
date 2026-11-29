package money

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
)

var (
	// ErrUnknownCurrency: the code is not an ISO 4217 currency with a minor unit.
	ErrUnknownCurrency = errors.New("money: unknown currency")
	// ErrCurrencyMismatch: arithmetic or comparison across two currencies.
	ErrCurrencyMismatch = errors.New("money: currencies differ")
	// ErrSyntax: the text is not a plain decimal amount.
	ErrSyntax = errors.New("money: invalid amount")
	// ErrPrecision: the amount has more decimals than the currency's minor unit.
	ErrPrecision = errors.New("money: more decimals than the currency allows")
	// ErrOverflow: the result does not fit in int64 minor units.
	ErrOverflow = errors.New("money: amount out of range")
	// ErrRatios: allocation ratios are empty, negative or all zero.
	ErrRatios = errors.New("money: invalid allocation ratios")
)

// Money is an exact amount: an integer number of minor units of one ISO 4217
// currency. 1500 XAF is {1500, "XAF"}; 12.34 EUR is {1234, "EUR"}. The zero
// value (no currency) means "no amount" and is refused by arithmetic.
//
// Store it as two columns, amount_minor (BIGINT) and currency (CHAR(3)),
// using Minor/Currency and FromMinor; no database driver type is involved.
type Money struct {
	Minor    int64
	Currency string
}

// FromMinor builds an amount from minor units of a known currency.
func FromMinor(minor int64, currency string) (Money, error) {
	if !Known(currency) {
		return Money{}, fmt.Errorf("%w: %q", ErrUnknownCurrency, currency)
	}
	if minor == math.MinInt64 {
		return Money{}, ErrOverflow
	}
	return Money{Minor: minor, Currency: currency}, nil
}

// MustFromMinor is FromMinor for constants and tests; it panics on error.
func MustFromMinor(minor int64, currency string) Money {
	m, err := FromMinor(minor, currency)
	if err != nil {
		panic(err)
	}
	return m
}

// Zero is a zero amount of a known currency.
func Zero(currency string) (Money, error) { return FromMinor(0, currency) }

// Valid reports whether the currency is known and the amount in range.
func (m Money) Valid() bool { return Known(m.Currency) && m.Minor != math.MinInt64 }

// IsZero reports a zero amount (of any currency, or the zero value).
func (m Money) IsZero() bool { return m.Minor == 0 }

// Sign is -1, 0 or +1.
func (m Money) Sign() int {
	switch {
	case m.Minor < 0:
		return -1
	case m.Minor > 0:
		return 1
	}
	return 0
}

// Neg is the amount with the opposite sign.
func (m Money) Neg() Money { return Money{Minor: -m.Minor, Currency: m.Currency} }

// Abs is the amount without its sign.
func (m Money) Abs() Money {
	if m.Minor < 0 {
		return m.Neg()
	}
	return m
}

func (m Money) same(o Money) error {
	if !m.Valid() {
		return fmt.Errorf("%w: %q", ErrUnknownCurrency, m.Currency)
	}
	if m.Currency != o.Currency {
		return fmt.Errorf("%w: %s and %s", ErrCurrencyMismatch, m.Currency, o.Currency)
	}
	if !o.Valid() {
		return ErrOverflow
	}
	return nil
}

// Add returns m + o; both must be in the same currency.
func (m Money) Add(o Money) (Money, error) {
	if err := m.same(o); err != nil {
		return Money{}, err
	}
	sum := m.Minor + o.Minor
	if (o.Minor > 0 && sum < m.Minor) || (o.Minor < 0 && sum > m.Minor) || sum == math.MinInt64 {
		return Money{}, ErrOverflow
	}
	return Money{Minor: sum, Currency: m.Currency}, nil
}

// Sub returns m - o; both must be in the same currency.
func (m Money) Sub(o Money) (Money, error) {
	if err := m.same(o); err != nil {
		return Money{}, err
	}
	return m.Add(o.Neg())
}

// Sum adds amounts of one currency; no amounts sum to zero of that currency.
func Sum(currency string, amounts ...Money) (Money, error) {
	total, err := Zero(currency)
	if err != nil {
		return Money{}, err
	}
	for _, a := range amounts {
		if total, err = total.Add(a); err != nil {
			return Money{}, err
		}
	}
	return total, nil
}

// Mul multiplies by a whole quantity.
func (m Money) Mul(quantity int64) (Money, error) {
	if !m.Valid() {
		return Money{}, fmt.Errorf("%w: %q", ErrUnknownCurrency, m.Currency)
	}
	product := new(big.Int).Mul(big.NewInt(m.Minor), big.NewInt(quantity))
	return fromBig(product, m.Currency)
}

// MulRatio multiplies by numerator/denominator and rounds the result to a
// minor unit with mode: a 19.25% rate is MulRatio(1925, 10000, HalfUp).
func (m Money) MulRatio(numerator, denominator int64, mode Rounding) (Money, error) {
	if !m.Valid() {
		return Money{}, fmt.Errorf("%w: %q", ErrUnknownCurrency, m.Currency)
	}
	if denominator == 0 {
		return Money{}, ErrRatios
	}
	num := new(big.Int).Mul(big.NewInt(m.Minor), big.NewInt(numerator))
	den := big.NewInt(denominator)
	if den.Sign() < 0 {
		num.Neg(num)
		den.Neg(den)
	}
	return fromBig(divRound(num, den, mode), m.Currency)
}

// RoundToIncrement rounds to a multiple of increment minor units, for cash
// rounding (for example to the nearest 5 or 25 XAF).
func (m Money) RoundToIncrement(increment int64, mode Rounding) (Money, error) {
	if !m.Valid() {
		return Money{}, fmt.Errorf("%w: %q", ErrUnknownCurrency, m.Currency)
	}
	if increment <= 0 {
		return Money{}, ErrRatios
	}
	q := divRound(big.NewInt(m.Minor), big.NewInt(increment), mode)
	return fromBig(q.Mul(q, big.NewInt(increment)), m.Currency)
}

// Cmp compares two amounts of the same currency: -1, 0 or +1.
func (m Money) Cmp(o Money) (int, error) {
	if err := m.same(o); err != nil {
		return 0, err
	}
	switch {
	case m.Minor < o.Minor:
		return -1, nil
	case m.Minor > o.Minor:
		return 1, nil
	}
	return 0, nil
}

// Equal reports the same currency and the same amount.
func (m Money) Equal(o Money) bool { return m == o }

// LessThan reports m < o; it is false for different currencies.
func (m Money) LessThan(o Money) bool {
	c, err := m.Cmp(o)
	return err == nil && c < 0
}

// GreaterThan reports m > o; it is false for different currencies.
func (m Money) GreaterThan(o Money) bool {
	c, err := m.Cmp(o)
	return err == nil && c > 0
}

// Allocate splits the amount by ratios with no minor unit lost: each share is
// rounded toward zero, then the remaining units go one by one to the shares
// with the largest remainders (the earlier share on a tie). The shares
// always add up to the amount, and carry its sign.
func (m Money) Allocate(ratios ...int64) ([]Money, error) {
	if !m.Valid() {
		return nil, fmt.Errorf("%w: %q", ErrUnknownCurrency, m.Currency)
	}
	total := new(big.Int)
	for _, r := range ratios {
		if r < 0 {
			return nil, ErrRatios
		}
		total.Add(total, big.NewInt(r))
	}
	if len(ratios) == 0 || total.Sign() == 0 {
		return nil, ErrRatios
	}
	amount := m.Minor
	sign := int64(1)
	if amount < 0 {
		sign, amount = -1, -amount
	}
	shares := make([]int64, len(ratios))
	remainders := make([]*big.Int, len(ratios))
	left := amount
	for i, r := range ratios {
		q, rem := new(big.Int).QuoRem(new(big.Int).Mul(big.NewInt(amount), big.NewInt(r)), total, new(big.Int))
		shares[i] = q.Int64() // q <= amount, so it fits
		remainders[i] = rem
		left -= shares[i]
	}
	order := make([]int, len(ratios))
	for i := range order {
		order[i] = i
	}
	// Stable selection by largest remainder; left < len(ratios).
	for n := int64(0); n < left; n++ {
		best := -1
		for _, i := range order {
			if remainders[i] == nil {
				continue
			}
			if best < 0 || remainders[i].Cmp(remainders[best]) > 0 {
				best = i
			}
		}
		shares[best]++
		remainders[best] = nil
	}
	out := make([]Money, len(ratios))
	for i, s := range shares {
		out[i] = Money{Minor: sign * s, Currency: m.Currency}
	}
	return out, nil
}

// Split divides the amount into n shares that differ by at most one minor
// unit, earlier shares taking the extra units.
func (m Money) Split(n int) ([]Money, error) {
	if n <= 0 {
		return nil, ErrRatios
	}
	ratios := make([]int64, n)
	for i := range ratios {
		ratios[i] = 1
	}
	return m.Allocate(ratios...)
}

func fromBig(v *big.Int, currency string) (Money, error) {
	if !v.IsInt64() || v.Int64() == math.MinInt64 {
		return Money{}, ErrOverflow
	}
	return Money{Minor: v.Int64(), Currency: currency}, nil
}

// String is the code and the plain decimal, as in "XAF 1500" or "EUR -12.34".
func (m Money) String() string {
	if !Known(m.Currency) {
		return fmt.Sprintf("%d %s", m.Minor, m.Currency)
	}
	return m.Currency + " " + m.Decimal()
}

// jsonMoney is the wire shape: minor units and the code.
type jsonMoney struct {
	Minor    *int64 `json:"minor"`
	Currency string `json:"currency"`
}

// MarshalJSON writes {"minor":1500,"currency":"XAF"}.
func (m Money) MarshalJSON() ([]byte, error) {
	minor := m.Minor
	return json.Marshal(jsonMoney{Minor: &minor, Currency: m.Currency})
}

// UnmarshalJSON reads {"minor":1500,"currency":"XAF"}. It refuses an unknown
// currency, a fractional or missing minor value, and accepts only the zero
// value without a currency.
func (m *Money) UnmarshalJSON(data []byte) error {
	if strings.TrimSpace(string(data)) == "null" {
		return nil
	}
	var raw jsonMoney
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&raw); err != nil {
		return fmt.Errorf("%w: %v", ErrSyntax, err)
	}
	if raw.Minor == nil {
		return fmt.Errorf("%w: minor is required", ErrSyntax)
	}
	if raw.Currency == "" && *raw.Minor == 0 {
		*m = Money{}
		return nil
	}
	parsed, err := FromMinor(*raw.Minor, raw.Currency)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}
