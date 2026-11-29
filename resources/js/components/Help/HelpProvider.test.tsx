import React from 'react'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { HelpProvider, useHelp, welcomeStamp, type HelpContextValue } from './HelpProvider'
import type { HelpGuideView } from '@core/types/generated'

vi.mock('@core/lib/app', () => ({ useApp: () => ({ name: 'Acme Suite', tenantLabel: 'Tenant', tenantLabelPlural: 'Tenants' }) }))

const guide: HelpGuideView = { key: 'access.invite', title: 'Invite', steps: [
  { key: 'save', path: '/', title: 'Save invitation', body: 'Complete the form.', placement: 'auto', advance: 'submit' },
] }
let help: HelpContextValue
const fetcher = vi.fn<typeof fetch>()
const response = (value: unknown) => new Response(JSON.stringify(value))
function Page() {
  help = useHelp()!
  return <><form data-ui-guide="access.invite.save"><input aria-label="Invitation" /></form><button data-ui-guide="access.invite.review">Other page action</button></>
}
async function mount() {
  const view = render(<HelpProvider scope="tenant:1:1:a"><Page /></HelpProvider>)
  await act(async () => { await help.start(guide.key) })
  return view
}
function visitEvent(name: string, id = 'visit-a') {
  return new CustomEvent(`inertia:${name}`, { cancelable: name === 'before', detail: { visit: { id, url: new URL('/', window.location.origin), method: 'get' } } })
}
beforeEach(() => {
  window.history.replaceState({}, '', '/')
  fetcher.mockReset()
  fetcher.mockImplementation(async (url, init) => {
    if (init?.method === 'POST') return response({ progress: { ...JSON.parse(init.body as string), updatedAt: 'now' } })
    return response(String(url).includes('/guides/') ? guide : { audience: 'member', tasks: [], guides: [guide], progress: [] })
  })
  vi.stubGlobal('fetch', fetcher)
  const style = document.createElement('style')
  style.dataset.uiHelpTest = 'true'
  style.textContent = '.ui-help-coach-geometry { --ui-help-target-x: 0px; }'
  document.head.append(style)
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue(new DOMRect(32, 64, 240, 120))
})
afterEach(() => {
  window.history.replaceState({}, '', '/')
  document.querySelectorAll('[data-ui-help-test]').forEach(node => node.remove())
  vi.unstubAllGlobals(); vi.restoreAllMocks()
})
const geometry = () => (Array.from(document.styleSheets).flatMap(sheet => Array.from(sheet.cssRules))
  .find(rule => rule instanceof CSSStyleRule && rule.selectorText === '.ui-help-coach-geometry') as CSSStyleRule).style
const expectReleased = () => {
  expect(document.querySelector('.ui-help-coach')).toBeNull()
  expect(document.querySelector('.ui-help-inline-slot')).toBeNull()
  expect(geometry().getPropertyValue('--ui-help-target-width')).toBe('')
}

it('releases overlay geometry and input interception synchronously when an accepted visit starts', async () => {
  await mount()
  expect(document.querySelector('.ui-help-inline-slot')).not.toBeNull()
  expect(geometry().getPropertyValue('--ui-help-target-width')).toBe('240px')
  act(() => {
    document.dispatchEvent(visitEvent('start'))
    // The next page must not inherit the old coach, even before React's batch ends.
    expectReleased()
    const other = screen.getByRole('button', { name: 'Other page action' })
    other.focus(); expect(other).toHaveFocus()
    expect(other.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))).toBe(true)
    expect(other.dispatchEvent(new KeyboardEvent('keydown', { key: 'Tab', bubbles: true, cancelable: true }))).toBe(true)
  })
})

it('keeps an active guide after a cancelled visit and restores it after a failed accepted visit', async () => {
  await mount()
  const cancelled = visitEvent('before')
  cancelled.preventDefault()
  fireEvent(document, cancelled)
  expect(screen.getByRole('heading', { name: 'Save invitation' })).toBeVisible()
  fireEvent(document, visitEvent('start'))
  expectReleased()
  fireEvent(document, visitEvent('finish'))
  expect(await screen.findByRole('heading', { name: 'Save invitation' })).toBeVisible()
  expect(document.querySelectorAll('.ui-help-inline-slot')).toHaveLength(1)
})

it('does not let an older visit finish restore the overlay during a newer visit', async () => {
  await mount()
  fireEvent(document, visitEvent('start'))
  fireEvent(document, visitEvent('start', 'visit-b'))
  fireEvent(document, visitEvent('finish'))
  expectReleased()
  fireEvent(document, visitEvent('finish', 'visit-b'))
  expect(await screen.findByRole('heading', { name: 'Save invitation' })).toBeVisible()
})

it.each(['navigate', 'finish'])('clears before a cached page update without a network start and restores on %s', async end => {
  await mount()
  act(() => {
    document.dispatchEvent(new CustomEvent('inertia:beforeUpdate'))
    expectReleased()
  })
  await act(async () => {
    fireEvent(document, end === 'navigate'
      ? new CustomEvent('inertia:navigate', { detail: { visitId: 'cached-visit' } })
      : visitEvent('finish', 'cached-visit'))
  })
  expect(await screen.findByRole('heading', { name: 'Save invitation' })).toBeVisible()
})

it('ignores background prefetch and clears before history navigation, then reacquires the target', async () => {
  await mount()
  fireEvent(document, new CustomEvent('inertia:start', { detail: { visit: { id: 'prefetch', prefetch: true } } }))
  expect(screen.getByRole('heading', { name: 'Save invitation' })).toBeVisible()
  act(() => {
    window.dispatchEvent(new PopStateEvent('popstate'))
    expectReleased()
  })
  await act(async () => { fireEvent(document, new CustomEvent('inertia:navigate', { detail: { type: 'history' } })) })
  expect(await screen.findByRole('heading', { name: 'Save invitation' })).toBeVisible()
  expect(document.querySelectorAll('.ui-help-inline-slot')).toHaveLength(1)
})

it.each(['navigate', 'replace'])('leaves an unrelated destination usable after %s while retaining resumable guide progress', async navigation => {
  await mount()
  fireEvent(document, visitEvent('start'))
  window.history.pushState({}, '', '/another-page')
  await act(async () => {
    if (navigation === 'navigate') fireEvent(document, new CustomEvent('inertia:navigate', { detail: { visitId: 'visit-a' } }))
    fireEvent(document, visitEvent('finish'))
  })
  expectReleased()
  expect(screen.queryByRole('heading', { name: 'Save invitation' })).not.toBeInTheDocument()
  expect(help.active?.guide.key).toBe(guide.key)
  const other = screen.getByRole('button', { name: 'Other page action' })
  act(() => other.focus()); expect(other).toHaveFocus()
})

it('does not restore a coach from an old network finish during history navigation', async () => {
  await mount()
  fireEvent(document, visitEvent('start'))
  fireEvent(window, new PopStateEvent('popstate'))
  fireEvent(document, visitEvent('finish'))
  expectReleased()
  await act(async () => { fireEvent(document, new CustomEvent('inertia:navigate', { detail: { type: 'history' } })) })
  expect(await screen.findByRole('heading', { name: 'Save invitation' })).toBeVisible()
})

it('retains live guide advancement through navigation and reveals only the next persisted step', async () => {
  const nextGuide: HelpGuideView = { ...guide, steps: [...guide.steps,
    { key: 'review', path: '/done', title: 'Review invitation', body: 'Review saved work.', placement: 'auto', advance: 'next' },
  ] }
  fetcher.mockImplementation(async (url, init) => {
    if (init?.method === 'POST') return response({ progress: { ...JSON.parse(init.body as string), updatedAt: 'now' } })
    return response(String(url).includes('/guides/') ? nextGuide : { audience: 'member', tasks: [], guides: [nextGuide], progress: [] })
  })
  await mount()
  fireEvent(document, visitEvent('start'))
  await act(async () => { await help.move(1) })
  expectReleased()
  window.history.pushState({}, '', '/done')
  await act(async () => {
    fireEvent(document, new CustomEvent('inertia:navigate', { detail: { visitId: 'visit-a' } }))
    fireEvent(document, visitEvent('finish'))
  })
  expect(await screen.findByRole('heading', { name: 'Review invitation' })).toBeVisible()
  expect(screen.queryByRole('heading', { name: 'Save invitation' })).not.toBeInTheDocument()
})

it('invalidates a pending guide start when navigation begins, including its late progress response', async () => {
  render(<HelpProvider scope="pending-start"><Page /></HelpProvider>)
  let settle!: (response: Response) => void
  fetcher.mockImplementation(async (url, init) => {
    if (init?.method === 'POST') return new Promise(done => { settle = done })
    return response(String(url).includes('/guides/') ? guide : { audience: 'member', tasks: [], guides: [guide], progress: [] })
  })
  let pending!: Promise<void>
  act(() => { pending = help.start(guide.key) })
  await waitFor(() => expect(settle).toBeTypeOf('function'))
  fireEvent(document, visitEvent('start'))
  fireEvent(document, new CustomEvent('inertia:navigate'))
  fireEvent(document, visitEvent('finish'))
  await act(async () => {
    settle(response({ progress: { kind: 'guide', key: guide.key, state: 'in_progress', step: 'save', updatedAt: 'late' } }))
    await pending
  })
  expectReleased()
  expect(help.active).toBeNull()
  expect(help.busy).toBe(false)
})

it.each(['pause', 'dismiss', 'panel', 'unmount'] as const)('clears inline slots and measured geometry on %s without waiting for the network', async action => {
  const view = await mount()
  fetcher.mockImplementation(() => new Promise(() => {}))
  act(() => {
    if (action === 'unmount') view.unmount()
    else if (action === 'panel') help.openPanel()
    else void help[action]()
  })
  expectReleased()
})

// PERF-F10c (PA-08): the checklist is read only when something shows it.
describe('on-demand checklist', () => {
  const reads = () => fetcher.mock.calls.filter(([url]) => String(url).includes('/help/checklist')).length
  const navigate = (type = 'push') => fireEvent(document, new CustomEvent('inertia:navigate', { detail: { type } }))
  const welcome = { account: 'tenant:1:7', session: welcomeStamp('token-a') }
  const key = `ui-help-welcome:${welcome.account}`
  const checklist = (done: number, total: number) => ({ audience: 'member', guides: [], progress: [],
    tasks: Array.from({ length: total }, (_, index) => ({ key: `a.t${index}`, title: `Task ${index}`, body: '', href: '/', guide: '', order: index, done: index < done, error: '' })) })
  beforeEach(() => { window.sessionStorage.clear() })

  it('reads nothing on mount or navigation, then once when the panel opens', async () => {
    render(<HelpProvider scope="tenant:1:1:a"><Page /></HelpProvider>)
    navigate('initial'); navigate()
    expect(reads()).toBe(0)
    await act(async () => { help.openPanel() })
    await waitFor(() => expect(help.data).not.toBeNull())
    expect(reads()).toBe(1)
  })

  it('marks loaded data stale on navigation and reloads only when the panel is open or next opens', async () => {
    render(<HelpProvider scope="tenant:1:1:a"><Page /></HelpProvider>)
    await act(async () => { await help.refresh() })
    expect(reads()).toBe(1)
    navigate()
    expect(reads()).toBe(1)
    await act(async () => { help.openPanel() })
    expect(reads()).toBe(2)
    await waitFor(() => expect(help.loading).toBe(false))
    act(() => { navigate() })
    expect(reads()).toBe(3)
    await waitFor(() => expect(help.loading).toBe(false))
  })

  it('does not hand a read started before a navigation to a caller after it', async () => {
    const pending: ((value: Response) => void)[] = []
    fetcher.mockImplementation(() => new Promise(done => { pending.push(done) }))
    render(<HelpProvider scope="tenant:1:1:a"><Page /></HelpProvider>)
    let first!: Promise<unknown>, second!: Promise<unknown>
    act(() => { first = help.refresh() })
    act(() => { navigate(); second = help.refresh() })
    expect(reads()).toBe(1)
    await act(async () => { pending[0]!(response(checklist(1, 2))); await first })
    expect(reads()).toBe(2)
    await act(async () => { pending[1]!(response(checklist(2, 3))); await second })
    await expect(second).resolves.toMatchObject({ tasks: expect.any(Array) })
    expect(help.data?.tasks).toHaveLength(3)
    // The post-navigation read is current: the next opener reads nothing more.
    await act(async () => { help.openPanel() })
    expect(reads()).toBe(2)
  })

  it.each([
    ['complete', () => checklist(3, 3)],
    ['dismissed', () => ({ ...checklist(1, 3), progress: [{ kind: 'welcome', key: 'help.welcome', state: 'dismissed', step: '', updatedAt: 'now' }] })],
  ])('remembers a %s welcome for the sign-in so a remount reads nothing', async (_name, value) => {
    fetcher.mockImplementation(async () => response(value()))
    const first = render(<HelpProvider scope="tenant:1:1:a" welcome={welcome}><Page /></HelpProvider>)
    await act(async () => { help.welcome.offer() })
    await waitFor(() => expect(help.data).not.toBeNull())
    expect(help.welcome.open).toBe(false)
    expect(reads()).toBe(1)
    first.unmount()
    render(<HelpProvider scope="tenant:1:1:a" welcome={welcome}><Page /></HelpProvider>)
    act(() => { help.welcome.offer() })
    expect(reads()).toBe(1)
    expect(help.welcome.available).toBe(false)
  })

  it('keeps the cached chip when a reminded sign-in reminds again before its read lands', () => {
    fetcher.mockImplementation(() => new Promise(() => undefined))
    window.sessionStorage.setItem(key, `${welcome.session}:1/7`)
    render(<HelpProvider scope="tenant:1:1:a" welcome={welcome}><Page /></HelpProvider>)
    act(() => { help.welcome.show() })
    act(() => { help.welcome.remind() })
    expect(help.welcome).toMatchObject({ open: false, available: true, done: 1, total: 7 })
    expect(window.sessionStorage.getItem(key)).toBe(`${welcome.session}:1/7`)
  })

  it('keeps a pending welcome read through the initial navigation and offers only once', async () => {
    let resolve!: (value: Response) => void
    fetcher.mockImplementation(() => new Promise(done => { resolve = done }))
    render(<HelpProvider scope="tenant:1:1:a" welcome={welcome}><Page /></HelpProvider>)
    act(() => { help.welcome.offer() })
    navigate('initial')
    await act(async () => { resolve(response(checklist(1, 7))) })
    expect(reads()).toBe(1)
    expect(help.data?.tasks).toHaveLength(7)
    expect(help.welcome.open).toBe(true)
    act(() => { help.welcome.offer() })
    expect(reads()).toBe(1)
  })

  it('uses cached chip counts for a reminded sign-in without reading', () => {
    window.sessionStorage.setItem(key, `${welcome.session}:1/7`)
    render(<HelpProvider scope="tenant:1:1:a" welcome={welcome}><Page /></HelpProvider>)
    act(() => { help.welcome.offer() })
    expect(reads()).toBe(0)
    expect(help.welcome).toMatchObject({ open: false, available: true, done: 1, total: 7 })
  })

  it('shows no chip and reads nothing for a bare reminded stamp', () => {
    window.sessionStorage.setItem(key, welcome.session)
    render(<HelpProvider scope="tenant:1:1:a" welcome={welcome}><Page /></HelpProvider>)
    act(() => { help.welcome.offer() })
    expect(reads()).toBe(0)
    expect(help.welcome.available).toBe(false)
  })
})
