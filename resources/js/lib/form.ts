import { usePage, useForm } from '@inertiajs/react'
import type { VisitOptions } from '@inertiajs/core'
import type { SharedProps } from '../types/page'

export function focusFirstError(root: Document | HTMLElement = typeof document !== 'undefined' ? document : ({} as Document)): boolean {
  if (typeof document === 'undefined') return false
  const invalid = root.querySelector<HTMLElement>('[aria-invalid="true"]')
  if (invalid) {
    invalid.focus({ preventScroll: false })
    return true
  }
  return false
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function usePageForm<T extends Record<string, any>>(initial: T) {
  const page = usePage<SharedProps>()
  const oldValues = (page.props?.old || {}) as Partial<T>
  const form = useForm<T>({ ...initial, ...oldValues })

  const submit = (
    method: 'post' | 'put' | 'patch' | 'delete',
    url: string,
    options: VisitOptions = {},
  ) => {
    if (form.processing) {
      return
    }
    return form.submit(method, url, {
      preserveScroll: true,
      ...options,
      onError: (errors) => {
        setTimeout(() => focusFirstError(), 0)
        options.onError?.(errors)
      },
    })
  }

  return {
    ...form,
    errors: { ...(page.props?.errors || {}), ...form.errors } as unknown as Partial<
      Record<keyof T, string>
    >,
    submit,
  }
}
