import React, { useEffect } from 'react'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { HelpProvider, useHelp, WelcomeChip, welcomeStamp } from './index'
import type { HelpChecklistView } from '@core/types/generated'
import { setToken } from '@core/lib/csrf'

vi.mock('@inertiajs/react', async original => ({ ...(await original<typeof import('@inertiajs/react')>()),
  usePage: () => ({ props: { product: { name: 'Acme Suite' } } }),
  Link: ({ children, href, ...props }: React.AnchorHTMLAttributes<HTMLAnchorElement>) => <a href={href} {...props}>{children}</a>,
}))
vi.mock('@core/lib/app', () => ({ useApp: () => ({ name: 'Acme Suite', tenantLabel: 'Tenant', tenantLabelPlural: 'Tenants' }) }))

const task = (key: string, done: boolean, guide = '') => ({ key, title: `Task ${key}`, body: 'Body', href: '/account', guide, order: 1, done, error: '' })
const tasks = [task('a.one', true), task('a.two', false), task('a.three', false), task('a.four', false), task('a.five', false), task('a.six', false), task('a.seven', false)]
let checklist: HelpChecklistView
const writes: Record<string, unknown>[] = []
function response(value: unknown, status = 200) { return Promise.resolve(new Response(JSON.stringify(value), { status, headers: { 'Content-Type': 'application/json' } })) }
const fetcher = vi.fn<typeof fetch>()
const scope = { account: 'tenant:1:7', session: welcomeStamp('token-a') }

function Home() {
  const offer = useHelp()?.welcome.offer
  useEffect(() => { offer?.() }, [offer])
  return <header><button>Before</button><WelcomeChip /><button>Customise</button></header>
}
function mount(session = scope.session) {
  return render(<HelpProvider scope={`s:${session}`} welcome={{ ...scope, session }}><Home /></HelpProvider>)
}
beforeEach(() => {
  checklist = { audience: 'member', tasks, guides: [], progress: [] }
  writes.length = 0
  window.sessionStorage.clear()
  fetcher.mockReset(); setToken('test-token'); vi.stubGlobal('fetch', fetcher)
  fetcher.mockImplementation((_url, init) => {
    if (init?.method === 'POST') {
      const body = JSON.parse(init.body as string) as Record<string, unknown>
      writes.push(body)
      return response({ progress: { ...body, updatedAt: 'now' } })
    }
    return response(checklist)
  })
})
afterEach(() => { vi.unstubAllGlobals(); vi.clearAllMocks() })

describe('welcome dialog', () => {
  it('opens once per sign-in as a labelled modal with the product name and progress', async () => {
    await act(async () => { mount() })
    const dialog = await screen.findByRole('dialog', { name: 'Welcome to Acme Suite' })
    expect(dialog).toHaveAttribute('aria-modal', 'true')
    expect(dialog).toHaveTextContent('1 of 7 tasks completed')
    expect(screen.getByRole('button', { name: 'Start setup' })).toHaveFocus()
    expect(dialog.closest('.ui-welcome')).not.toHaveAttribute('style')
  })

  it('"Remind me next time" hides it for this sign-in only and keeps the chip', async () => {
    const first = mount()
    await screen.findByRole('dialog')
    fireEvent.click(screen.getByRole('button', { name: 'Remind me next time' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(writes).toHaveLength(0)
    expect(screen.getByRole('button', { name: 'Get started 1/7' })).toBeVisible()
    first.unmount()
    const calls = fetcher.mock.calls.length
    const second = mount()
    await screen.findByRole('button', { name: 'Get started 1/7' })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    // PERF-F10c: the reminded sign-in shows its chip from the cached counts.
    expect(fetcher).toHaveBeenCalledTimes(calls)
    second.unmount()
    mount(welcomeStamp('token-b'))
    expect(await screen.findByRole('dialog')).toBeVisible()
  })

  it('Escape and a backdrop click both mean remind me next time, and focus returns', async () => {
    mount()
    const dialog = await screen.findByRole('dialog')
    // Wait for the opening effects: finding the DOM alone can precede the
    // document Escape listener and autofocus under a busy full-suite run.
    await waitFor(() => expect(screen.getByRole('button', { name: 'Start setup' })).toHaveFocus())
    fireEvent.keyDown(dialog, { key: 'Escape' })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    const chip = screen.getByRole('button', { name: 'Get started 1/7' })
    chip.focus(); fireEvent.click(chip)
    await screen.findByRole('dialog')
    fireEvent.click(document.querySelector('.ui-welcome-backdrop')!)
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(chip).toHaveFocus()
    expect(writes).toHaveLength(0)
  })

  it('traps Tab inside the dialog', async () => {
    mount()
    await screen.findByRole('dialog')
    const start = screen.getByRole('button', { name: 'Start setup' })
    const never = screen.getByRole('button', { name: 'Don’t show again' })
    never.focus(); fireEvent.keyDown(never, { key: 'Tab' })
    expect(start).toHaveFocus()
    fireEvent.keyDown(start, { key: 'Tab', shiftKey: true })
    expect(never).toHaveFocus()
  })

  it('"Don\'t show again" saves the server record with CSRF and hides the chip', async () => {
    mount()
    await screen.findByRole('dialog')
    fireEvent.click(screen.getByRole('button', { name: 'Don’t show again' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    expect(writes).toEqual([{ kind: 'welcome', key: 'help.welcome', state: 'dismissed', step: '' }])
    const post = fetcher.mock.calls.find(([, init]) => init?.method === 'POST')!
    expect(post[1]?.headers).toMatchObject({ 'X-CSRF-TOKEN': 'test-token' })
    expect(screen.queryByRole('button', { name: /Get started/ })).not.toBeInTheDocument()
  })

  it('"Don\'t show again" leaves no chip and no checklist read on a later Home view', async () => {
    const first = mount()
    await screen.findByRole('dialog')
    fireEvent.click(screen.getByRole('button', { name: 'Don’t show again' }))
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument())
    first.unmount()
    const calls = fetcher.mock.calls.length
    await act(async () => { mount() })
    expect(screen.queryByRole('button', { name: /Get started/ })).not.toBeInTheDocument()
    expect(fetcher).toHaveBeenCalledTimes(calls)
  })

  it('keeps the dialog open with an alert when the choice cannot be saved', async () => {
    fetcher.mockImplementation((_url, init) => init?.method === 'POST' ? response({}, 503) : response(checklist))
    mount()
    await screen.findByRole('dialog')
    fireEvent.click(screen.getByRole('button', { name: 'Don’t show again' }))
    expect(await screen.findByText('Your choice could not be saved. Try again.')).toBeVisible()
    expect(screen.getByRole('dialog')).toBeVisible()
  })

  it('"Start setup" opens Help at Getting started on the first unfinished task', async () => {
    mount()
    await screen.findByRole('dialog')
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Start setup' })) })
    expect(screen.queryByRole('dialog', { name: 'Welcome to Acme Suite' })).not.toBeInTheDocument()
    expect(await screen.findByRole('tab', { name: 'Get started' })).toHaveAttribute('aria-selected', 'true')
    await waitFor(() => expect(screen.getByRole('heading', { name: 'Task a.two' })).toHaveFocus())
  })

  it('stays closed and hides the chip when finished or turned off, and Help can turn it back on', async () => {
    checklist = { ...checklist, tasks: tasks.map(item => ({ ...item, done: true })) }
    const done = mount()
    await waitFor(() => expect(fetcher).toHaveBeenCalled())
    await act(async () => {})
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Get started/ })).not.toBeInTheDocument()
    done.unmount()
    // PERF-F10c: the same sign-in remembers that no welcome is offered.
    const again = mount()
    await act(async () => {})
    expect(fetcher).toHaveBeenCalledTimes(1)
    again.unmount()
    window.sessionStorage.clear()

    checklist = { audience: 'member', tasks, guides: [], progress: [{ kind: 'welcome', key: 'help.welcome', state: 'dismissed', step: '', updatedAt: 'now' }] }
    function OpenHelp() { const help = useHelp()!; return <button onClick={() => help.openPanel()}>Open help</button> }
    render(<HelpProvider scope="s:off" welcome={scope}><Home /><OpenHelp /></HelpProvider>)
    await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(2))
    await act(async () => {})
    expect(screen.queryByRole('dialog', { name: /Welcome/ })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Get started 1/ })).not.toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: 'Open help' }))
    fireEvent.click(await screen.findByRole('button', { name: 'Show the welcome again' }))
    expect(await screen.findByRole('dialog', { name: 'Welcome to Acme Suite' })).toBeVisible()
    expect(writes).toEqual([{ kind: 'welcome', key: 'help.welcome', state: 'active', step: '' }])
    expect(screen.getByRole('button', { name: 'Get started 1/7' })).toBeInTheDocument()
  })

  it('works when session storage is unavailable', async () => {
    const storage = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => { throw new Error('blocked') })
    const set = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new Error('blocked') })
    mount()
    await screen.findByRole('dialog')
    fireEvent.click(screen.getByRole('button', { name: 'Remind me next time' }))
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    storage.mockRestore(); set.mockRestore()
  })
})
