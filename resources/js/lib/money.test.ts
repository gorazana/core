import { describe, expect, it } from 'vitest'
import {
  addMoney,
  allocateMoney,
  compareMoney,
  currencyExponent,
  formatMoney,
  money,
  moneyDecimal,
  MoneyError,
  parseMoney,
  scaleMoney,
  subtractMoney,
} from './money'

describe('money', () => {
  it('knows the currency exponents', () => {
    expect(currencyExponent('XAF')).toBe(0)
    expect(currencyExponent('XOF')).toBe(0)
    expect(currencyExponent('NGN')).toBe(2)
    expect(currencyExponent('KWD')).toBe(3)
    expect(currencyExponent('XAU')).toBeUndefined()
    expect(() => money(1, 'ZZZ')).toThrow(MoneyError)
  })

  it('parses exactly and round-trips the decimal', () => {
    expect(parseMoney('1500', 'XAF')).toEqual({ minor: 1500, currency: 'XAF' })
    expect(parseMoney('-12.3', 'EUR')).toEqual({ minor: -1230, currency: 'EUR' })
    expect(moneyDecimal(parseMoney('0.05', 'USD'))).toBe('0.05')
    expect(moneyDecimal(money(-5, 'KWD'))).toBe('-0.005')
    expect(() => parseMoney('12.5', 'XAF')).toThrow('precision')
    for (const bad of ['', '1.', '.5', '1,00', '1 000', '1e3']) {
      expect(() => parseMoney(bad, 'EUR')).toThrow(MoneyError)
    }
    expect(() => parseMoney('90071992547409.92', 'EUR')).toThrow('overflow')
  })

  it('rounds like the Go block', () => {
    expect(parseMoney('1.005', 'EUR', 'halfUp').minor).toBe(101)
    expect(parseMoney('1.005', 'EUR', 'halfEven').minor).toBe(100)
    expect(parseMoney('-1.005', 'EUR', 'floor').minor).toBe(-101)
    expect(parseMoney('-1.005', 'EUR', 'ceiling').minor).toBe(-100)
    expect(scaleMoney(money(10000, 'XAF'), 1925, 10000).minor).toBe(1925)
  })

  it('refuses mixed currencies', () => {
    const a = money(1500, 'XAF')
    expect(addMoney(a, money(250, 'XAF'))).toEqual({ minor: 1750, currency: 'XAF' })
    expect(subtractMoney(a, money(2000, 'XAF')).minor).toBe(-500)
    expect(compareMoney(a, money(1499, 'XAF'))).toBe(1)
    expect(() => addMoney(a, money(1, 'EUR'))).toThrow('XAF and EUR')
    expect(() => compareMoney(a, money(1, 'EUR'))).toThrow(MoneyError)
  })

  it('allocates without losing a minor unit', () => {
    expect(allocateMoney(money(100, 'XAF'), [1, 1, 1]).map((m) => m.minor)).toEqual([34, 33, 33])
    expect(allocateMoney(money(5, 'XAF'), [3, 7]).map((m) => m.minor)).toEqual([2, 3])
    expect(allocateMoney(money(-100, 'XAF'), [1, 1, 1]).map((m) => m.minor)).toEqual([-34, -33, -33])
    expect(() => allocateMoney(money(1, 'XAF'), [0, 0])).toThrow('ratios')
  })

  it('formats with the currency decimals for the locale', () => {
    expect(formatMoney(money(150000, 'XAF'), 'en', 'code').replace(/\s/g, ' ')).toBe('XAF 150,000')
    expect(formatMoney(money(123456, 'EUR'), 'fr-FR').replace(/\s/g, ' ')).toBe('1 234,56 €')
  })
})
