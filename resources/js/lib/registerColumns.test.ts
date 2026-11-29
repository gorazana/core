import { describe, expect, it } from 'vitest'
import { registerColumns } from './registerColumns'

describe('register columns', () => {
  it('omits unavailable keys and never invents personal details', () => {
    expect(registerColumns(undefined)).toEqual([])
    const columns = registerColumns(['first_name', 'birth_date', 'secret'])
    expect(columns.map(c => c.key)).toEqual(['person-first_name', 'person-birth_date'])
    expect(columns.every(c => c.defaultHidden && c.hideable)).toBe(true)
    expect(columns[0]?.render?.({ person_fields: { first_name: 'Ada' } })).toBe('Ada')
    expect(columns[1]?.render?.({ person_fields: {} })).toBe('—')
  })
})
