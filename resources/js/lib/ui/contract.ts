/** Runtime support for generated concrete contracts. There is no permissive fallback. */
export type Shape =
  | { kind: 'string'; enum?: readonly string[]; pattern?: string; minLength?: number; maxLength?: number }
  | { kind: 'number'; integer?: boolean; unsigned?: boolean; minimum?: number; maximum?: number }
  | { kind: 'boolean' }
  | { kind: 'literal'; value: string | number | boolean | null }
  | { kind: 'array'; item: Shape; length?: number; minLength?: number; maxLength?: number }
  | { kind: 'object'; fields: Readonly<Record<string, Shape>>; optional?: readonly string[] }
  | { kind: 'nullable'; item: Shape }
  | { kind: 'union'; members: readonly Shape[] }
  | { kind: 'ref'; name: string }

export type Definitions = Readonly<Record<string, Shape>>

const forbidden = new Set(['__proto__', 'constructor', 'prototype'])
const MAX_BYTES = 1024 * 1024
const MAX_DEPTH = 64
const integerToken = /^-?(?:0|[1-9][0-9]*)$/u

function propertyPath(path: string, key: string): string {
  // Quoted segments distinguish a literal dotted/bracketed key from nesting.
  return `${path}[${JSON.stringify(key)}]`
}

/**
 * Parse raw JSON before it loses duplicate member information. JSON.parse plus
 * a reviver cannot detect duplicate keys, because the earlier value is gone.
 */
export function parseStrictJSON(raw: string): unknown {
  return parseJSON(raw)
}

function parseJSON(raw: string, numbers?: Map<string, string>): unknown {
  if (raw.length > MAX_BYTES || new TextEncoder().encode(raw).length > MAX_BYTES) throw new Error('UI JSON exceeds byte limit')
  let offset = 0
  const fail = (reason: string): never => { throw new Error(`Invalid UI JSON at ${offset}: ${reason}`) }
  const space = () => { while (/[ \n\r\t]/.test(raw[offset] ?? '\0')) offset++ }
  const string = (): string => {
    const start = offset++
    while (offset < raw.length) {
      const char = raw[offset++]
      if (char === '\\') { offset++; continue }
      if (char === '"') {
        try { return JSON.parse(raw.slice(start, offset)) as string } catch { return fail('bad string') }
      }
    }
    return fail('unterminated string')
  }
  const value = (depth: number, path: string): unknown => {
    if (depth > MAX_DEPTH) return fail('nesting limit')
    space()
    const char = raw[offset]
    if (char === '"') return string()
    if (char === '{') {
      offset++; space()
      const object: Record<string, unknown> = Object.create(null) as Record<string, unknown>
      const keys = new Set<string>()
      if (raw[offset] === '}') { offset++; return object }
      while (offset < raw.length) {
        space()
        if (raw[offset] !== '"') return fail('expected object key')
        const key = string()
        if (keys.has(key)) return fail('duplicate key')
        if (forbidden.has(key)) return fail('reserved key')
        keys.add(key); space()
        if (raw[offset++] !== ':') return fail('expected colon')
        object[key] = value(depth + 1, propertyPath(path, key)); space()
        const separator = raw[offset++]
        if (separator === '}') return object
        if (separator !== ',') return fail('expected object separator')
      }
      return fail('unterminated object')
    }
    if (char === '[') {
      offset++; space()
      const array: unknown[] = []
      if (raw[offset] === ']') { offset++; return array }
      while (offset < raw.length) {
        array.push(value(depth + 1, `${path}[${array.length}]`)); space()
        const separator = raw[offset++]
        if (separator === ']') return array
        if (separator !== ',') return fail('expected array separator')
      }
      return fail('unterminated array')
    }
    for (const [token, literal] of [['true', true], ['false', false], ['null', null]] as const) {
      if (raw.startsWith(token, offset)) { offset += token.length; return literal }
    }
    const number = /^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?/.exec(raw.slice(offset))
    if (number) {
      offset += number[0].length
      const result = Number(number[0])
      if (!Number.isFinite(result)) return fail('nonfinite number')
      numbers?.set(path, number[0])
      return result
    }
    return fail('expected value')
  }
  const parsed = value(0, '$')
  space()
  if (offset !== raw.length) return fail('trailing data')
  return parsed
}

function object(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value) &&
    (Object.getPrototypeOf(value) === null || Object.getPrototypeOf(value) === Object.prototype)
}

/**
 * Validates one exact generated shape and rejects omitted required fields.
 * decodeValue also supplies raw numeric tokens: an already-parsed JS number
 * cannot distinguish Go integer spelling from a rounded decimal or exponent.
 */
export function assertShape(value: unknown, shape: Shape, definitions: Definitions, path = '$', depth = 0, numbers?: ReadonlyMap<string, string>): void {
  if (depth > MAX_DEPTH) throw new Error(`${path}: contract nesting limit`)
  const fail = (reason: string): never => { throw new Error(`${path}: ${reason}`) }
  if (!object(shape) || !Object.prototype.hasOwnProperty.call(shape, 'kind')) return fail('invalid contract shape')
  const integer = (): void => {
    if (numbers !== undefined) {
      const token = numbers.get(path)
      if (token === undefined || !integerToken.test(token)) return fail('expected integer JSON token')
    }
  }
  switch (shape.kind) {
    case 'string':
      if (typeof value !== 'string') return fail('expected string')
      if (shape.enum && !shape.enum.includes(value)) return fail('unknown enum value')
      if (shape.pattern) {
        const match = new RegExp(shape.pattern, 'u').exec(value)
        if (!match || match.index !== 0 || match[0] !== value) return fail('invalid string format')
      }
      if (shape.minLength !== undefined && [...value].length < shape.minLength) return fail('string too short')
      if (shape.maxLength !== undefined && [...value].length > shape.maxLength) return fail('string too long')
      return
    case 'number':
      if (typeof value !== 'number' || !Number.isFinite(value) || (shape.integer && !Number.isSafeInteger(value))) return fail('expected safe number')
      if (shape.integer) integer()
      if (shape.unsigned && (value < 0 || Object.is(value, -0) || numbers?.get(path)?.startsWith('-'))) return fail('expected unsigned number')
      if (shape.minimum !== undefined && value < shape.minimum) return fail('number below minimum')
      if (shape.maximum !== undefined && value > shape.maximum) return fail('number above maximum')
      return
    case 'boolean':
      if (typeof value !== 'boolean') return fail('expected boolean')
      return
    case 'literal':
      if (value !== shape.value) return fail('unexpected literal')
      if (typeof shape.value === 'number' && Number.isInteger(shape.value)) {
        if (!Number.isSafeInteger(value)) return fail('expected safe integer literal')
        integer()
      }
      return
    case 'nullable':
      if (value !== null) assertShape(value, shape.item, definitions, path, depth + 1, numbers)
      return
    case 'array':
      if (!Array.isArray(value)) return fail('expected array')
      if (shape.length !== undefined && value.length !== shape.length) return fail('wrong array length')
      if (shape.minLength !== undefined && value.length < shape.minLength) return fail('array too short')
      if (shape.maxLength !== undefined && value.length > shape.maxLength) return fail('array too long')
      value.forEach((entry, index) => assertShape(entry, shape.item, definitions, `${path}[${index}]`, depth + 1, numbers))
      return
    case 'object': {
      if (!object(value)) return fail('expected object')
      for (const key of Object.keys(value)) {
        if (forbidden.has(key) || !Object.prototype.hasOwnProperty.call(shape.fields, key)) return fail(`unknown property ${key}`)
      }
      for (const [key, member] of Object.entries(shape.fields)) {
        if (!Object.prototype.hasOwnProperty.call(value, key)) {
          if (!shape.optional?.includes(key)) return fail(`missing property ${key}`)
        } else assertShape(value[key], member, definitions, propertyPath(path, key), depth + 1, numbers)
      }
      return
    }
    case 'ref': {
      if (!Object.prototype.hasOwnProperty.call(definitions, shape.name)) return fail('unknown contract reference')
      const resolved = definitions[shape.name]
      if (!resolved) return fail('unknown contract reference')
      assertShape(value, resolved, definitions, path, depth + 1, numbers)
      return
    }
    case 'union':
      for (const member of shape.members) {
        try { assertShape(value, member, definitions, path, depth + 1, numbers); return } catch { /* Try next exact member. */ }
      }
      return fail('no selected contract variant matches')
    default:
      return fail('invalid contract kind')
  }
}

export function decodeValue(raw: string, name: string, definitions: Definitions): unknown {
  const numbers = new Map<string, string>()
  const value = parseJSON(raw, numbers)
  assertShape(value, { kind: 'ref', name }, definitions, '$', 0, numbers)
  return value
}
