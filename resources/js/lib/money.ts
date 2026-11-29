// Money on the page: the TypeScript side of core/blocks/money. An amount is
// an integer number of minor units of one ISO 4217 currency, exactly as the
// server sends it ({"minor":1500,"currency":"XAF"}). Arithmetic refuses mixed
// currencies and unsafe integers; parsing is exact (BigInt), and display uses
// Intl with the currency's own number of decimals.

export interface Money {
  minor: number
  currency: string
}

export type Rounding = 'halfUp' | 'halfEven' | 'halfDown' | 'down' | 'up' | 'floor' | 'ceiling'

export class MoneyError extends Error {
  constructor(
    readonly code: 'unknown_currency' | 'currency_mismatch' | 'syntax' | 'precision' | 'overflow' | 'ratios',
    message?: string,
  ) {
    super(message ?? code)
    this.name = 'MoneyError'
  }
}

// currency table start (mirrors core/blocks/money/currency.go; a Go test checks they match)
const table: Record<number, string> = {
  0: 'BIF CLP DJF GNF ISK JPY KMF KRW PYG RWF UGX UYI VND VUV XAF XOF XPF',
  2:
    'AED AFN ALL AMD ANG AOA ARS AUD AWG AZN BAM BBD BDT BGN BMD BND BOB BOV BRL BSD ' +
    'BTN BWP BYN BZD CAD CDF CHE CHF CHW CNY COP COU CRC CUP CVE CZK DKK DOP DZD EGP ' +
    'ERN ETB EUR FJD FKP GBP GEL GHS GIP GMD GTQ GYD HKD HNL HTG HUF IDR ILS INR IRR ' +
    'JMD KES KGS KHR KPW KYD KZT LAK LBP LKR LRD LSL MAD MDL MGA MKD MMK MNT MOP MRU ' +
    'MUR MVR MWK MXN MXV MYR MZN NAD NGN NIO NOK NPR NZD PAB PEN PGK PHP PKR PLN QAR ' +
    'RON RSD RUB SAR SBD SCR SDG SEK SGD SHP SLE SOS SRD SSP STN SVC SYP SZL THB TJS ' +
    'TMT TOP TRY TTD TWD TZS UAH USD USN UYU UZS VED VES WST XCD XCG YER ZAR ZMW ZWG',
  3: 'BHD IQD JOD KWD LYD OMR TND',
  4: 'CLF UYW',
}
// currency table end

const exponents = new Map<string, number>()
for (const [exponent, codes] of Object.entries(table)) {
  for (const code of codes.split(' ')) exponents.set(code, Number(exponent))
}

/** The number of decimals of a known currency's minor unit, or undefined. */
export function currencyExponent(code: string): number | undefined {
  return exponents.get(code)
}

export function isCurrency(code: string): boolean {
  return exponents.has(code)
}

function exponentOf(code: string): number {
  const exponent = exponents.get(code)
  if (exponent === undefined) throw new MoneyError('unknown_currency', `unknown currency ${code}`)
  return exponent
}

function checked(minor: bigint, currency: string): Money {
  if (minor > BigInt(Number.MAX_SAFE_INTEGER) || minor < BigInt(-Number.MAX_SAFE_INTEGER)) {
    throw new MoneyError('overflow')
  }
  return { minor: Number(minor), currency }
}

/** Builds an amount from minor units of a known currency. */
export function money(minor: number, currency: string): Money {
  exponentOf(currency)
  if (!Number.isSafeInteger(minor)) throw new MoneyError('overflow')
  return { minor, currency }
}

function divRound(num: bigint, den: bigint, mode: Rounding): bigint {
  const q = num / den // truncates toward zero
  const r = num % den
  if (r === 0n) return q
  const negative = num < 0n
  const away = negative ? q - 1n : q + 1n
  const twice = (r < 0n ? -r : r) * 2n
  const half = twice === den ? 0 : twice < den ? -1 : 1
  switch (mode) {
    case 'down':
      return q
    case 'up':
      return away
    case 'floor':
      return negative ? away : q
    case 'ceiling':
      return negative ? q : away
    case 'halfEven':
      return half > 0 || (half === 0 && (q < 0n ? -q : q) % 2n === 1n) ? away : q
    case 'halfDown':
      return half > 0 ? away : q
    default:
      return half >= 0 ? away : q
  }
}

const amountPattern = /^([+-]?)(\d+)(?:\.(\d+))?$/

/**
 * Reads a plain decimal ("1500", "-12.34") exactly. Without a rounding mode,
 * more decimals than the currency allows is an error; grouping separators,
 * exponents and a bare point are refused.
 */
export function parseMoney(text: string, currency: string, rounding?: Rounding): Money {
  const exponent = exponentOf(currency)
  const match = amountPattern.exec(text.trim())
  if (!match || text.trim().length > 40) throw new MoneyError('syntax')
  const [, sign = '', whole = '0', frac = ''] = match
  let value = BigInt(whole + frac)
  if (sign === '-') value = -value
  const scale = frac.length - exponent
  if (scale > 0) {
    const divisor = 10n ** BigInt(scale)
    if (rounding === undefined) {
      if (value % divisor !== 0n) throw new MoneyError('precision')
      value = value / divisor
    } else {
      value = divRound(value, divisor, rounding)
    }
  } else if (scale < 0) {
    value = value * 10n ** BigInt(-scale)
  }
  return checked(value, currency)
}

/** The plain decimal with exactly the currency's decimals ("12.30"). */
export function moneyDecimal(m: Money): string {
  const exponent = exponentOf(m.currency)
  const negative = m.minor < 0
  let digits = Math.abs(m.minor).toString()
  if (exponent === 0) return (negative ? '-' : '') + digits
  digits = digits.padStart(exponent + 1, '0')
  return `${negative ? '-' : ''}${digits.slice(0, -exponent)}.${digits.slice(-exponent)}`
}

/** Locale display through Intl, always with the currency's own decimals. */
export function formatMoney(m: Money, locale?: string, display: 'code' | 'symbol' | 'narrowSymbol' = 'symbol'): string {
  const exponent = exponentOf(m.currency)
  return new Intl.NumberFormat(locale, {
    style: 'currency',
    currency: m.currency,
    currencyDisplay: display,
    minimumFractionDigits: exponent,
    maximumFractionDigits: exponent,
  }).format(Number(moneyDecimal(m)))
}

function same(a: Money, b: Money): void {
  exponentOf(a.currency)
  if (a.currency !== b.currency) throw new MoneyError('currency_mismatch', `${a.currency} and ${b.currency}`)
}

export function addMoney(a: Money, b: Money): Money {
  same(a, b)
  return checked(BigInt(a.minor) + BigInt(b.minor), a.currency)
}

export function subtractMoney(a: Money, b: Money): Money {
  same(a, b)
  return checked(BigInt(a.minor) - BigInt(b.minor), a.currency)
}

/** -1, 0 or 1; throws for different currencies. */
export function compareMoney(a: Money, b: Money): -1 | 0 | 1 {
  same(a, b)
  return a.minor < b.minor ? -1 : a.minor > b.minor ? 1 : 0
}

/** Multiplies by numerator/denominator, rounded to a minor unit. */
export function scaleMoney(m: Money, numerator: number, denominator: number, rounding: Rounding = 'halfUp'): Money {
  exponentOf(m.currency)
  if (!Number.isSafeInteger(numerator) || !Number.isSafeInteger(denominator) || denominator === 0) {
    throw new MoneyError('ratios')
  }
  let num = BigInt(m.minor) * BigInt(numerator)
  let den = BigInt(denominator)
  if (den < 0n) {
    num = -num
    den = -den
  }
  return checked(divRound(num, den, rounding), m.currency)
}

/**
 * Splits by ratios with no minor unit lost, as the Go Allocate does: shares
 * rounded toward zero, then one unit each to the largest remainders (the
 * earlier share on a tie).
 */
export function allocateMoney(m: Money, ratios: number[]): Money[] {
  exponentOf(m.currency)
  if (ratios.length === 0 || ratios.some((r) => !Number.isSafeInteger(r) || r < 0)) throw new MoneyError('ratios')
  const total = ratios.reduce((sum, r) => sum + BigInt(r), 0n)
  if (total === 0n) throw new MoneyError('ratios')
  const negative = m.minor < 0
  const amount = BigInt(Math.abs(m.minor))
  const shares = ratios.map((r) => (amount * BigInt(r)) / total)
  const remainders: (bigint | null)[] = ratios.map((r) => (amount * BigInt(r)) % total)
  let left = amount - shares.reduce((sum, s) => sum + s, 0n)
  while (left > 0n) {
    let best = -1
    remainders.forEach((rem, i) => {
      const current = best >= 0 ? remainders[best] : null
      if (rem !== null && (best < 0 || (current !== null && current !== undefined && rem > current))) best = i
    })
    shares[best] = (shares[best] ?? 0n) + 1n
    remainders[best] = null
    left -= 1n
  }
  return shares.map((s) => checked(negative ? -s : s, m.currency))
}
