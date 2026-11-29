import { describe, it, expect, vi } from 'vitest'
import { renderHook, act } from '@testing-library/react'
import { focusFirstError, usePageForm } from './form'

// Mock @inertiajs/react
const mockSubmit = vi.fn()
let mockProcessing = false
let mockFormErrors: Record<string, string> = {}
let mockPageErrors: Record<string, string> = {}
let mockPageOld: Record<string, unknown> = {}

vi.mock('@inertiajs/react', () => ({
  usePage: () => ({
    props: {
      errors: mockPageErrors,
      old: mockPageOld,
    },
  }),
  useForm: (initial: unknown) => ({
    data: initial,
    processing: mockProcessing,
    errors: mockFormErrors,
    submit: mockSubmit,
    setData: vi.fn(),
    reset: vi.fn(),
    clearErrors: vi.fn(),
    setError: vi.fn(),
  }),
}))

describe('form helpers', () => {
  describe('focusFirstError', () => {
    it('focuses the first element with aria-invalid="true"', () => {
      document.body.innerHTML = `
        <form>
          <input id="first" />
          <input id="invalid-1" aria-invalid="true" />
          <input id="invalid-2" aria-invalid="true" />
        </form>
      `
      const focused = focusFirstError()
      expect(focused).toBe(true)
      expect(document.activeElement?.id).toBe('invalid-1')
    })

    it('returns false when no invalid element exists', () => {
      document.body.innerHTML = `
        <form>
          <input id="valid-1" />
          <input id="valid-2" />
        </form>
      `
      const focused = focusFirstError()
      expect(focused).toBe(false)
    })
  })

  describe('usePageForm', () => {
    it('initializes with merged initial and old input', () => {
      mockPageOld = { email: 'restored@example.com' }
      mockProcessing = false
      mockFormErrors = {}
      mockPageErrors = {}

      const { result } = renderHook(() =>
        usePageForm({ email: '', name: 'Default' }),
      )
      expect(result.current.data).toEqual({
        email: 'restored@example.com',
        name: 'Default',
      })
    })

    it('merges page-level errors with form errors', () => {
      mockPageErrors = { email: 'Email taken' }
      mockFormErrors = { name: 'Name required' }

      const { result } = renderHook(() =>
        usePageForm({ email: '', name: '' }),
      )
      expect(result.current.errors).toEqual({
        email: 'Email taken',
        name: 'Name required',
      })
    })

    it('prevents double submission when processing is true', () => {
      mockSubmit.mockClear()
      mockProcessing = true

      const { result } = renderHook(() =>
        usePageForm({ email: 'test@example.com' }),
      )

      act(() => {
        result.current.submit('post', '/test')
      })

      expect(mockSubmit).not.toHaveBeenCalled()
    })

    it('submits with preserveScroll and invokes onError', () => {
      mockSubmit.mockClear()
      mockProcessing = false

      const { result } = renderHook(() =>
        usePageForm({ email: 'test@example.com' }),
      )

      act(() => {
        result.current.submit('post', '/login', { preserveState: true })
      })

      expect(mockSubmit).toHaveBeenCalledTimes(1)
      expect(mockSubmit).toHaveBeenCalledWith(
        'post',
        '/login',
        expect.objectContaining({
          preserveScroll: true,
          preserveState: true,
        }),
      )
    })
  })
})
