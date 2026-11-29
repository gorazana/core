package money

import "sort"

// Currency is an ISO 4217 currency: its alphabetic code and the number of
// decimal places of its minor unit (XAF 0, EUR 2, KWD 3, CLF 4).
type Currency struct {
	Code     string
	Exponent int
}

// exponents is the ISO 4217 table of active currencies and funds that have
// a minor unit. Codes without one (XAU, XAG, XPD, XPT, XDR, XSU, XUA, XTS,
// XXX and the European composite units) are not money here. The table is
// mirrored in core/resources/js/lib/money.ts; money_test checks they match.
var exponents = func() map[string]int {
	table := map[string]int{}
	for _, code := range []string{
		"AED", "AFN", "ALL", "AMD", "ANG", "AOA", "ARS", "AUD", "AWG", "AZN",
		"BAM", "BBD", "BDT", "BGN", "BMD", "BND", "BOB", "BOV", "BRL", "BSD",
		"BTN", "BWP", "BYN", "BZD", "CAD", "CDF", "CHE", "CHF", "CHW", "CNY",
		"COP", "COU", "CRC", "CUP", "CVE", "CZK", "DKK", "DOP", "DZD", "EGP",
		"ERN", "ETB", "EUR", "FJD", "FKP", "GBP", "GEL", "GHS", "GIP", "GMD",
		"GTQ", "GYD", "HKD", "HNL", "HTG", "HUF", "IDR", "ILS", "INR", "IRR",
		"JMD", "KES", "KGS", "KHR", "KPW", "KYD", "KZT", "LAK", "LBP", "LKR",
		"LRD", "LSL", "MAD", "MDL", "MGA", "MKD", "MMK", "MNT", "MOP", "MRU",
		"MUR", "MVR", "MWK", "MXN", "MXV", "MYR", "MZN", "NAD", "NGN", "NIO",
		"NOK", "NPR", "NZD", "PAB", "PEN", "PGK", "PHP", "PKR", "PLN", "QAR",
		"RON", "RSD", "RUB", "SAR", "SBD", "SCR", "SDG", "SEK", "SGD", "SHP",
		"SLE", "SOS", "SRD", "SSP", "STN", "SVC", "SYP", "SZL", "THB", "TJS",
		"TMT", "TOP", "TRY", "TTD", "TWD", "TZS", "UAH", "USD", "USN", "UYU",
		"UZS", "VED", "VES", "WST", "XCD", "XCG", "YER", "ZAR", "ZMW", "ZWG",
	} {
		table[code] = 2
	}
	for _, code := range []string{"BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG", "RWF", "UGX", "UYI", "VND", "VUV", "XAF", "XOF", "XPF"} {
		table[code] = 0
	}
	for _, code := range []string{"BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND"} {
		table[code] = 3
	}
	for _, code := range []string{"CLF", "UYW"} {
		table[code] = 4
	}
	return table
}()

// ValidCode reports whether code has the shape of an ISO 4217 code: three
// upper-case ASCII letters. It does not check that the code is known.
func ValidCode(code string) bool {
	if len(code) != 3 {
		return false
	}
	for i := 0; i < 3; i++ {
		if code[i] < 'A' || code[i] > 'Z' {
			return false
		}
	}
	return true
}

// Lookup returns a known currency.
func Lookup(code string) (Currency, bool) {
	exponent, ok := exponents[code]
	if !ok {
		return Currency{}, false
	}
	return Currency{Code: code, Exponent: exponent}, true
}

// Known reports whether code is a currency in the table.
func Known(code string) bool {
	_, ok := exponents[code]
	return ok
}

// Exponent is the number of decimal places of a known currency's minor unit.
func Exponent(code string) (int, bool) {
	exponent, ok := exponents[code]
	return exponent, ok
}

// Currencies lists every known currency, ordered by code.
func Currencies() []Currency {
	out := make([]Currency, 0, len(exponents))
	for code, exponent := range exponents {
		out = append(out, Currency{Code: code, Exponent: exponent})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// pow10 holds 10^n for the exponents in use and for rounding work.
func pow10(n int) int64 {
	p := int64(1)
	for i := 0; i < n; i++ {
		p *= 10
	}
	return p
}
