import { renderHook } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { usePageCycle } from './usePageCycle'

describe('usePageCycle', () => {
  it('flips only when the page component changes', () => {
    const { result, rerender } = renderHook(({ component }) => usePageCycle(component), { initialProps: { component: 'core/Dashboard' } })
    expect(result.current).toBe('a')
    rerender({ component: 'core/Dashboard' })
    expect(result.current).toBe('a')
    rerender({ component: 'directory/People' })
    expect(result.current).toBe('b')
    rerender({ component: 'directory/People' })
    expect(result.current).toBe('b')
    rerender({ component: 'core/Dashboard' })
    expect(result.current).toBe('a')
  })
})
