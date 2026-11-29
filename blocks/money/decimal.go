package money

import (
	"fmt"
	"math/big"
	"strings"
)

// Rounding chooses how a value between two minor units is rounded.
type Rounding int

const (
	// HalfUp rounds to the nearest unit, halves away from zero (commercial rounding).
	HalfUp Rounding = iota
	// HalfEven rounds to the nearest unit, halves to the even unit (banker's rounding).
	HalfEven
	// HalfDown rounds to the nearest unit, halves toward zero.
	HalfDown
	// Down truncates toward zero.
	Down
	// Up rounds away from zero.
	Up
	// Floor rounds toward negative infinity.
	Floor
	// Ceiling rounds toward positive infinity.
	Ceiling
)

// divRound returns num/den rounded with mode; den must be positive.
func divRound(num, den *big.Int, mode Rounding) *big.Int {
	q, r := new(big.Int).QuoRem(num, den, new(big.Int)) // q truncated toward zero
	if r.Sign() == 0 {
		return q
	}
	negative := num.Sign() < 0
	away := func() *big.Int {
		if negative {
			return q.Sub(q, big.NewInt(1))
		}
		return q.Add(q, big.NewInt(1))
	}
	twice := new(big.Int).Abs(r)
	twice.Lsh(twice, 1)
	half := twice.Cmp(den) // <0 below half, 0 exactly half, >0 above
	switch mode {
	case Down:
		return q
	case Up:
		return away()
	case Floor:
		if negative {
			return away()
		}
		return q
	case Ceiling:
		if negative {
			return q
		}
		return away()
	case HalfEven:
		if half > 0 || (half == 0 && q.Bit(0) == 1) {
			return away()
		}
		return q
	case HalfDown:
		if half > 0 {
			return away()
		}
		return q
	default: // HalfUp
		if half >= 0 {
			return away()
		}
		return q
	}
}

// maxText bounds the length of a parsed amount.
const maxText = 40

// Parse reads a plain decimal amount ("1500", "-12.34", "+0.5") in a known
// currency, exactly: more decimals than the currency's minor unit is
// ErrPrecision. Grouping separators, exponents, spaces inside the number and
// a leading or trailing point ("1.", ".5") are refused; surrounding spaces
// are ignored.
func Parse(text, currency string) (Money, error) { return parse(text, currency, nil) }

// ParseRound is Parse that rounds extra decimals with mode instead of
// refusing them ("12.345" EUR HalfEven is 12.34).
func ParseRound(text, currency string, mode Rounding) (Money, error) {
	return parse(text, currency, &mode)
}

func parse(text, currency string, mode *Rounding) (Money, error) {
	exponent, ok := Exponent(currency)
	if !ok {
		return Money{}, fmt.Errorf("%w: %q", ErrUnknownCurrency, currency)
	}
	text = strings.TrimSpace(text)
	if text == "" || len(text) > maxText {
		return Money{}, ErrSyntax
	}
	negative := false
	switch text[0] {
	case '-':
		negative, text = true, text[1:]
	case '+':
		text = text[1:]
	}
	whole, frac, hasPoint := strings.Cut(text, ".")
	if whole == "" || (hasPoint && frac == "") || !digits(whole) || !digits(frac) {
		return Money{}, ErrSyntax
	}
	value, _ := new(big.Int).SetString(whole+frac, 10)
	if negative {
		value.Neg(value)
	}
	scale := len(frac) - exponent
	switch {
	case scale > 0:
		divisor := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(scale)), nil)
		if mode == nil {
			if new(big.Int).Rem(value, divisor).Sign() != 0 {
				return Money{}, ErrPrecision
			}
			value.Quo(value, divisor)
		} else {
			value = divRound(value, divisor, *mode)
		}
	case scale < 0:
		value.Mul(value, new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(-scale)), nil))
	}
	return fromBig(value, currency)
}

func digits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// Decimal is the plain decimal text with exactly the currency's decimals:
// "1500" XAF, "12.30" EUR, "-0.005" KWD. It is the inverse of Parse.
func (m Money) Decimal() string {
	exponent, ok := Exponent(m.Currency)
	if !ok {
		exponent = 0
	}
	return decimalText(m.Minor, exponent, ".", "")
}

// FormatOptions chooses separators for display text. Locale-aware display
// in the browser uses Intl through core/resources/js/lib/money.ts; this is
// for documents, exports and messages rendered on the server.
type FormatOptions struct {
	// Point separates the decimals ("." when empty).
	Point string
	// Group separates thousands ("" for none).
	Group string
	// Code places the currency code: "before" ("XAF 1 500"), "after"
	// ("1 500 XAF") or "none".
	Code string
}

// Format renders the amount with the given separators and code position.
func (m Money) Format(o FormatOptions) string {
	exponent, ok := Exponent(m.Currency)
	if !ok {
		exponent = 0
	}
	point := o.Point
	if point == "" {
		point = "."
	}
	text := decimalText(m.Minor, exponent, point, o.Group)
	switch o.Code {
	case "after":
		return text + " " + m.Currency
	case "none":
		return text
	default:
		return m.Currency + " " + text
	}
}

func decimalText(minor int64, exponent int, point, group string) string {
	digits := new(big.Int).Abs(big.NewInt(minor)).String()
	sign := ""
	if minor < 0 {
		sign = "-"
	}
	if len(digits) <= exponent {
		digits = strings.Repeat("0", exponent-len(digits)+1) + digits
	}
	whole, frac := digits[:len(digits)-exponent], digits[len(digits)-exponent:]
	if group != "" && len(whole) > 3 {
		var b strings.Builder
		lead := len(whole) % 3
		if lead > 0 {
			b.WriteString(whole[:lead])
		}
		for i := lead; i < len(whole); i += 3 {
			if b.Len() > 0 {
				b.WriteString(group)
			}
			b.WriteString(whole[i : i+3])
		}
		whole = b.String()
	}
	if exponent == 0 {
		return sign + whole
	}
	return sign + whole + point + frac
}
