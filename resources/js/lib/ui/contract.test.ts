import { describe, expect, it } from 'vitest'
import { assertShape, decodeValue, parseStrictJSON, type Definitions, type Shape } from './contract'

const definitions: Definitions = {
  Selected: { kind: 'object', fields: {
    type: { kind: 'object', fields: { id: { kind: 'literal', value: 'kit.field.phone' }, version: { kind: 'literal', value: 1 } } },
    options: { kind: 'object', fields: { region: { kind: 'string', pattern: '^[A-Z]{2}$' }, required: { kind: 'boolean' } } },
  } },
}
const valid = '{"type":{"id":"kit.field.phone","version":1},"options":{"region":"TG","required":true}}'

describe('raw contract decoding', () => {
  it('accepts a selected concrete plugin and preserves wire values', () => {
    expect(JSON.stringify(decodeValue(valid, 'Selected', definitions))).toBe(valid)
    expect(parseStrictJSON(' [true, false, null, -3.5e2, "\\u2603"] \n')).toEqual([true, false, null, -350, '☃'])
  })

  it.each([
    valid.replace('"region":"TG"', '"region":"TG","region":"GB"'),
    valid.replace('"region":"TG"', '"region":"TG","\\u0072egion":"GB"'),
    valid.replace('kit.field.phone', 'kit.field.unknown'),
    valid.replace('"version":1', '"version":2'),
    valid.replace('"region":"TG"', '"region":"togolese"'),
    valid.replace('"region":"TG"', '"region":"TG\\n"'),
    valid.replace('"required":true', '"required":"true"'),
    valid.replace('"required":true', '"required":null'),
    valid.replace(',"required":true', ''),
    valid.replace('"required":true', '"required":true,"className":"red"'),
    valid.replace('"required":true', '"required":true,"style":{"color":"red"}'),
    valid.replace('"required":true', '"required":true,"html":"<script>"'),
    valid.replace('"required":true', '"required":true,"__proto__":{}'),
  ])('rejects invalid concrete plugin members (%#)', raw => {
    expect(() => decodeValue(raw, 'Selected', definitions)).toThrow()
  })


  it.each([
    '',
    '+1',
    '1.',
    '1e',
    '{}{}',
    '{"a":1,}',
    '[1,]',
    '01',
    'NaN',
    '1e999',
    '"unterminated',
    '"bad\nstring"',
    '"\\x00"',
    'true false',
  ])('rejects invalid raw JSON grammar directly (%#)', raw => {
    expect(() => parseStrictJSON(raw)).toThrow()
  })

  it.each(['Missing', 'constructor', 'toString', '__proto__'])('requires an own definition for %s', name => {
    expect(() => decodeValue('{}', name, definitions)).toThrow(/unknown contract reference/)
  })

  it.each([{}, { kind: 'unsupported' }, Object.create({ kind: 'literal', value: 1 })] as unknown[])(
    'rejects a malformed runtime shape (%#)', shape => {
      expect(() => assertShape(1, shape as Shape, {})).toThrow(/invalid contract/)
    },
  )

  it.each(['1.0', '1e0', '1.0000000000000001', '1e-999', '-1e-999'])(
    'rejects non-integer spelling %s without changing ordinary float parsing', raw => {
      const numbers: Definitions = { Count: { kind: 'number', integer: true }, Ratio: { kind: 'number' } }
      expect(() => decodeValue(raw, 'Count', numbers)).toThrow(/integer/)
      expect(decodeValue(raw, 'Ratio', numbers)).toBe(Number(raw))
      expect(parseStrictJSON(raw)).toBe(Number(raw))
    },
  )

  it.each(['1.0', '1e0', '1.0000000000000001'])('rejects non-integer plugin version spelling %s', raw => {
    expect(() => decodeValue(valid.replace('"version":1', '"version":' + raw), 'Selected', definitions)).toThrow(/integer/)
  })

  it('checks numeric spelling through nested arrays, nullable values and union references', () => {
    const nested: Definitions = {
      Count: { kind: 'number', integer: true },
      Packet: { kind: 'object', fields: {
        values: { kind: 'array', item: { kind: 'nullable', item: { kind: 'union', members: [
          { kind: 'boolean' }, { kind: 'ref', name: 'Count' },
        ] } } },
      } },
    }
    expect(decodeValue('{"values":[null,true,0,2]}', 'Packet', nested)).toEqual({ values: [null, true, 0, 2] })
    expect(() => decodeValue('{"values":[null,true,0,2e0]}', 'Packet', nested)).toThrow()
  })

  it('does not confuse numeric paths with punctuation in a sibling JSON key', () => {
    const nested: Definitions = { Packet: { kind: 'object', fields: {
      nested: { kind: 'object', fields: { count: { kind: 'number', integer: true } } },
      'nested.count': { kind: 'number' },
    } } }
    expect(() => decodeValue('{"nested":{"count":1e0},"nested.count":1}', 'Packet', nested)).toThrow(/integer/)
    expect(decodeValue('{"nested":{"count":1},"nested.count":0.5}', 'Packet', nested)).toEqual({ nested: { count: 1 }, 'nested.count': 0.5 })
  })

  it('accepts bounded whole-number spellings and exact integer literals', () => {
    const counts: Definitions = { Count: { kind: 'number', integer: true }, Zero: { kind: 'literal', value: 0 } }
    expect(decodeValue('-12', 'Count', counts)).toBe(-12)
    expect(decodeValue('9007199254740991', 'Count', counts)).toBe(Number.MAX_SAFE_INTEGER)
    expect(decodeValue('0', 'Zero', counts)).toBe(0)
    expect(() => decodeValue('1e-999', 'Zero', counts)).toThrow(/integer/)
  })

  it('rejects negative unsigned wire values while preserving signed negative zero', () => {
    const unsigned = { kind: 'number', integer: true, unsigned: true, minimum: 0, maximum: 4294967295 } as const
    const counts: Definitions = {
      Totals: { kind: 'object', fields: { total: unsigned } },
      Signed: { kind: 'number', integer: true },
    }
    expect(() => decodeValue('{"total":-0}', 'Totals', counts)).toThrow(/unsigned/)
    expect(() => decodeValue('{"total":-1}', 'Totals', counts)).toThrow()
    expect(decodeValue('-0', 'Signed', counts)).toBe(-0)
    expect(decodeValue('{"total":0}', 'Totals', counts)).toEqual({ total: 0 })
    expect(decodeValue('{"total":4294967295}', 'Totals', counts)).toEqual({ total: 4294967295 })
    expect(() => decodeValue('{"total":4294967296}', 'Totals', counts)).toThrow(/maximum/)
  })

  it('rejects unsigned negative zero even without original numeric tokens', () => {
    const unsigned = { kind: 'number', integer: true, unsigned: true } as const
    expect(() => assertShape(-0, unsigned, {})).toThrow(/unsigned/)
    expect(() => assertShape(-1, unsigned, {})).toThrow(/unsigned/)
    expect(() => assertShape(0, unsigned, {})).not.toThrow()
    expect(() => assertShape(-0, { kind: 'number', integer: true }, {})).not.toThrow()
  })

  it('enforces Go collection length bounds while accepting both boundaries', () => {
    const bounded = { kind: 'array', item: { kind: 'number', integer: true }, minLength: 1, maxLength: 2 } as const
    const arrays: Definitions = { Values: bounded }
    expect(decodeValue('[1]', 'Values', arrays)).toEqual([1])
    expect(decodeValue('[1,2]', 'Values', arrays)).toEqual([1, 2])
    expect(() => decodeValue('[]', 'Values', arrays)).toThrow(/array too short/)
    expect(() => decodeValue('[1,2,3]', 'Values', arrays)).toThrow(/array too long/)
  })

  it('preserves own-property validation without Object.hasOwn, including shadowed names and null prototypes', () => {
    const original = Object.getOwnPropertyDescriptor(Object, 'hasOwn')
    Object.defineProperty(Object, 'hasOwn', { value: undefined, configurable: true })
    try {
      const fields = Object.assign(Object.create(null) as Record<string, Shape>, {
        hasOwnProperty: { kind: 'string' } as const,
      })
      const ownDefinitions = Object.assign(Object.create(null) as Record<string, Shape>, {
        Record: { kind: 'object', fields } as const,
      })
      expect(decodeValue('{"hasOwnProperty":"declared"}', 'Record', ownDefinitions)).toEqual({ hasOwnProperty: 'declared' })
      expect(() => decodeValue('{}', 'Record', ownDefinitions)).toThrow(/missing property/)
      expect(() => decodeValue('{"hasOwnProperty":"declared","toString":"inherited"}', 'Record', ownDefinitions)).toThrow(/unknown property/)
      const inheritedDefinitions = Object.create(ownDefinitions) as Definitions
      expect(() => decodeValue('{}', 'Record', inheritedDefinitions)).toThrow(/unknown contract reference/)
      expect(() => assertShape(1, Object.create({ kind: 'literal', value: 1 }) as Shape, {})).toThrow(/invalid contract/)
    } finally {
      if (original) Object.defineProperty(Object, 'hasOwn', original)
      else Reflect.deleteProperty(Object, 'hasOwn')
    }
  })

  it('bounds raw bytes and recursion before typed decoding', () => {
    expect(() => parseStrictJSON('"' + 'a'.repeat(1024 * 1024) + '"')).toThrow(/byte limit/)
    expect(() => parseStrictJSON('['.repeat(66) + '0' + ']'.repeat(66))).toThrow(/nesting/)
  })

  it('refuses unsafe integers and does not invent missing definitions', () => {
    expect(() => decodeValue('9007199254740992', 'Count', { Count: { kind: 'number', integer: true } })).toThrow(/safe number/)
    expect(() => decodeValue('{}', 'Missing', definitions)).toThrow(/unknown contract/)
  })
})
