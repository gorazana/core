import { act, fireEvent, screen } from '@testing-library/react'
import { expect, vi } from 'vitest'
import { installHistoryGuard, resetHistoryGuard } from '../lib/historyGuard'

// UI-2: shared proof, for module tests, that an edited form guarded by
// `useUnsavedChanges` keeps its page when the browser goes Back or Forward.
// History traversal is jsdom's real (asynchronous) one; the page under test
// must render inside a `ConfirmProvider`.

export interface HistoryFixture {
  /** The address of the form's own history entry. */
  form: string
  /** Called for every traversal that reached the page's router. */
  restored: ReturnType<typeof vi.fn>
  cleanup: () => void
}

/**
 * Installs the shared history guard and leaves the document on `form`, with
 * an entry before it (`before`) and one after it (`after`). Call before
 * rendering the form.
 */
export async function historyAround(form: string, before = '?history-fixture=before', after = '?history-fixture=after'): Promise<HistoryFixture> {
  installHistoryGuard()
  window.history.replaceState({ page: 'before' }, '', before)
  window.history.pushState({ page: 'form' }, '', form)
  window.history.pushState({ page: 'after' }, '', after)
  // Nothing guards yet: this Back reaches the form's entry.
  await act(async () => {
    window.history.back()
    await vi.waitFor(() => expect(where()).toBe(form))
  })
  const restored = vi.fn()
  window.addEventListener('popstate', restored)
  return {
    form,
    restored,
    cleanup: () => {
      window.removeEventListener('popstate', restored)
      resetHistoryGuard()
    },
  }
}

function where(): string {
  return window.location.pathname + window.location.search
}

const question = () => document.querySelector<HTMLDialogElement>('dialog.ui-confirm')

/**
 * Presses Back, then Forward, with the form edited: each time the shared
 * question opens on the form's own entry and "keep" (the cancel label) leaves
 * the address and the page where they were.
 */
export async function expectHistoryKeepsForm(fixture: HistoryFixture, keep: string | RegExp = 'Keep editing'): Promise<void> {
  for (const go of [() => window.history.back(), () => window.history.forward()]) {
    await act(async () => { go() })
    await act(async () => { await vi.waitFor(() => expect(question()?.open).toBe(true)) })
    await act(async () => {
      await vi.waitFor(() => expect(where()).toBe(fixture.form))
      await new Promise((resolve) => setTimeout(resolve, 30))
    })
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: keep, hidden: true })) })
    await act(async () => { await new Promise((resolve) => setTimeout(resolve, 60)) })
    expect(question()?.open).toBe(false)
    expect(where()).toBe(fixture.form)
    expect(fixture.restored).not.toHaveBeenCalled()
  }
}
