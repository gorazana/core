import React from 'react'
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import axe from 'axe-core'
import { HelpProvider, useHelp, ChecklistCard, HelpLink } from './index'
import type { HelpChecklistView, HelpGuideView } from '@core/types/generated'
import { setToken } from '@core/lib/csrf'
import { SEARCH_DEBOUNCE_MS } from '../SearchField'
import { syncServerRoutes } from '@core/lib/server_routes'

vi.mock('@inertiajs/react', async original => ({ ...(await original<typeof import('@inertiajs/react')>()),
  // Only the Toaster reads page props here; it observes Help's own toasts.
  usePage: () => ({ props: {} }),
  Link: ({ children, href, ...props }: React.AnchorHTMLAttributes<HTMLAnchorElement>) => <a href={href} {...props}>{children}</a>,
}))
const guide: HelpGuideView = { key: 'access.invite', title: 'Invite a colleague', steps: [
  { key: 'open', path: '/', title: 'Open invite', body: 'Use this control.', placement: 'auto', advance: 'next' },
  { key: 'save', path: '/', title: 'Save invite', body: 'Submit a valid invitation.', placement: 'bottom', advance: 'submit' },
] }
const checklist: HelpChecklistView = { audience: 'member', tasks: [
  { key: 'access.first', title: 'Invite someone', body: 'Add your first colleague.', href: '/account', guide: guide.key, order: 1, done: false, error: '' },
], guides: [guide], progress: [] }
function response(value: unknown, status = 200) { return Promise.resolve(new Response(JSON.stringify(value), { status, headers: { 'Content-Type': 'application/json' } })) }
const fetcher = vi.fn<typeof fetch>()
function Controls() {
  const help = useHelp()!
  return <><button onClick={() => help.openPanel()}>Open help</button><button onClick={() => help.start(guide.key)}>Start guide</button><ChecklistCard home /><HelpLink article="access.invitation" /></>
}
function mount(scope = 'tenant:1:7:session-a') { return render(<HelpProvider scope={scope}><Controls /></HelpProvider>) }
beforeEach(() => {
  fetcher.mockReset(); setToken('test-token'); vi.stubGlobal('fetch', fetcher)
  fetcher.mockImplementation((url, init) => {
    if (init?.method === 'POST') return response({ progress: { ...JSON.parse(init.body as string), updatedAt: 'now' } })
    if (String(url).includes('/guides/')) return response(guide)
    if (String(url).includes('/search')) return response({ results: [] })
    return response(checklist)
  })
})
afterEach(() => { vi.unstubAllGlobals(); vi.clearAllMocks(); vi.useRealTimers() })

describe('shared Help', () => {
  it('shows unavailable Help without fetching the current page when the module is absent', async () => {
    syncServerRoutes({})
    mount()
    expect(await screen.findByRole('alert')).toBeVisible()
    expect(fetcher).not.toHaveBeenCalled()
  })

  it('loads lazily once, shows server completion and offers fallback without a fake support tab', async () => {
    const view = render(<HelpProvider scope="platform:7:a"><button>Page</button></HelpProvider>)
    expect(fetcher).not.toHaveBeenCalled(); view.unmount()
    mount()
    expect(await screen.findByText('Invite someone')).toBeVisible()
    fireEvent.click(screen.getByText('Open help'))
    expect(await screen.findByRole('tab', { name: 'Get started' })).toHaveAttribute('aria-selected', 'true')
    expect(screen.queryByRole('tab', { name: 'Contact support' })).not.toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Open Help centre' })).toHaveAttribute('href', '/help')
    expect(fetcher.mock.calls.filter(([url]) => url === '/api/help/checklist')).toHaveLength(1)
    expect(screen.getAllByRole('progressbar')[0]).toHaveAttribute('value', '0')
  })
  it('shows unavailable completion as pending and saves task hiding rather than completion with CSRF', async () => {
    fetcher.mockImplementation((url, init) => init?.method === 'POST' ? response({ progress: { ...JSON.parse(init.body as string), updatedAt: 'now' } }) : response({ ...checklist, tasks: [{ ...checklist.tasks[0], error: 'help.check_unavailable' }] }))
    mount(); expect(await screen.findByText('Completion could not be checked. Try again.')).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: 'Hide checklist' }))
    await waitFor(() => expect(screen.queryByText('Invite someone')).not.toBeInTheDocument())
    const post = fetcher.mock.calls.find(([, options]) => options?.method === 'POST')!
    expect(JSON.parse(post[1]!.body as string)).toMatchObject({ kind: 'task', key: 'access.first', state: 'dismissed' })
    expect(post[1]?.headers).toMatchObject({ 'X-CSRF-TOKEN': 'test-token' })
    fireEvent.click(screen.getByText('Open help'))
    fireEvent.click(await screen.findByRole('button', { name: 'Restore checklist' }))
    await waitFor(() => expect(screen.getAllByText('Invite someone')).toHaveLength(2))
  })
  it('suppresses the previous account response and cancels requests on scope changes', async () => {
    let resolve!: (value: Response) => void
    fetcher.mockImplementationOnce(() => new Promise(done => { resolve = done }))
    const view = mount()
    const signal = fetcher.mock.calls[0]?.[1]?.signal
    view.rerender(<HelpProvider scope="platform:7:session-b"><Controls /></HelpProvider>)
    await act(async () => { resolve(new Response(JSON.stringify({ ...checklist, tasks: [{ ...checklist.tasks[0], title: 'Old private task' }] }))) })
    expect(await screen.findByText('Invite someone')).toBeVisible()
    expect(screen.queryByText('Old private task')).not.toBeInTheDocument()
    expect(signal?.aborted).toBe(true)
  })
  it('reports failed progress, deduplicates activation, and retries before hiding', async () => {
    let resolve!: (value: Response) => void
    mount(); await screen.findByText('Invite someone')
    fetcher.mockImplementationOnce(() => new Promise(done => { resolve = done }))
    const hide = screen.getByRole('button', { name: 'Hide checklist' })
    fireEvent.click(hide); fireEvent.click(hide)
    expect(fetcher.mock.calls.filter(([, options]) => options?.method === 'POST')).toHaveLength(1)
    await act(async () => { resolve(new Response('{}', { status: 503 })) })
    expect(await screen.findByRole('alert')).toHaveTextContent('Your Help progress could not be saved.')
    expect(screen.getByText('Invite someone')).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: 'Retry saving progress' }))
    await waitFor(() => expect(screen.queryByText('Invite someone')).not.toBeInTheDocument())
  })
  it('debounces IME search, clears immediately and ignores superseded results', async () => {
    mount(); fireEvent.click(screen.getByText('Open help')); fireEvent.click(await screen.findByRole('tab', { name: 'Search' }))
    const input = screen.getByRole('searchbox', { name: 'Search Help' })
    vi.useFakeTimers()
    fireEvent.compositionStart(input); fireEvent.change(input, { target: { value: 'inv' } })
    await act(async () => { vi.advanceTimersByTime(400) })
    expect(fetcher.mock.calls.filter(([url]) => String(url).includes('/search'))).toHaveLength(0)
    let resolve!: (value: Response) => void
    fetcher.mockImplementationOnce(() => new Promise(done => { resolve = done }))
    fireEvent.compositionEnd(input)
    await act(async () => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS) })
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }))
    await act(async () => { resolve(new Response(JSON.stringify({ results: [{ key: 'access.old', title: 'Stale result', href: '/help/access.old', summary: '' }] }))) })
    expect(input).toHaveValue(''); expect(input).toHaveFocus()
    expect(screen.queryByText('Stale result')).not.toBeInTheDocument()
  })
  it('opens the four-field article via its published semantic route and key parameter', async () => {
    await act(async () => { mount() })
    expect(screen.getByText('Invite someone')).toBeVisible()
    const article = {
      key: 'access.invitation', title: 'Invitation help',
      html: '<h2 id="section-1">Invitations</h2><p>Safe server copy.</p>',
      toc: [{ id: 'section-1', text: 'Invitations', level: 2 }],
    }
    fetcher.mockImplementationOnce(() => response(article))
    const link = screen.getByRole('link', { name: 'Learn how' })
    expect(link).toHaveAttribute('href', '/help/access.invitation')
    await act(async () => { fireEvent.click(link) })
    expect(fetcher.mock.calls.at(-1)?.[0]).toBe('/api/help/articles/access.invitation')
    expect(screen.getByText('Safe server copy.')).toBeVisible()
    const heading = screen.getByRole('heading', { name: 'Invitations' })
    expect(screen.getByRole('link', { name: 'Invitations' })).toHaveAttribute('href', '#' + heading.id)
    expect(screen.queryByRole('button', { name: 'Yes' })).not.toBeInTheDocument()
    expect(fetcher.mock.calls.some(([, init]) => init?.method === 'POST')).toBe(false)
  })
  it('opens on F1 but leaves editable and composition shortcuts alone', async () => {
    mount(); await screen.findByText('Invite someone')
    const input = document.createElement('input'); document.body.append(input)
    fireEvent.keyDown(input, { key: '?', shiftKey: true })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    fireEvent.keyDown(window, { key: 'F1', isComposing: true })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
    fireEvent.keyDown(window, { key: 'F1' })
    expect(await screen.findByRole('dialog')).toBeVisible(); input.remove()
  })
  it('has no axe violations in the open checklist panel', async () => {
    mount(); fireEvent.click(screen.getByText('Open help')); await screen.findByRole('tab', { name: 'Get started' })
    const results = await axe.run(screen.getByRole('dialog'), { rules: { 'color-contrast': { enabled: false } } })
    expect(results.violations).toEqual([])
  })
})

describe('coach lifetime', () => {
  it('persists each step, blocks Next for submit, and keeps target fields keyboard reachable', async () => {
    render(<HelpProvider scope="tenant:1:a"><Controls /><button data-ui-guide="access.invite.open">Target</button><form noValidate data-ui-guide="access.invite.save"><label>Email<input name="email" required /></label><button>Invite</button></form></HelpProvider>)
    fireEvent.click(screen.getByText('Start guide'))
    expect(await screen.findByRole('heading', { name: 'Open invite' })).toBeVisible()
    await waitFor(() => expect(screen.getByRole('button', { name: 'Next' })).toBeEnabled())
    fireEvent.click(screen.getByRole('button', { name: 'Next' }))
    expect(await screen.findByRole('heading', { name: 'Save invite' })).toBeVisible()
    expect(screen.getByRole('button', { name: 'Finish guide' })).toBeDisabled()
    fireEvent.submit(screen.getByRole('textbox').closest('form')!)
    fireEvent(document, new CustomEvent('inertia:success', { detail: { page: { props: { errors: {} } } } }))
    expect(screen.getByRole('heading', { name: 'Save invite' })).toBeVisible()
    await waitFor(() => expect(document.querySelector('.ui-help-coach')).toHaveAttribute('data-ui-target', 'true'))
    const skip = screen.getByRole('button', { name: 'Exit guide' }); skip.focus()
    fireEvent.keyDown(skip, { key: 'Tab' })
    expect(screen.getByRole('textbox')).toHaveFocus()
    expect(document.querySelector('.ui-help-coach [style]')).toBeNull()
    fireEvent.click(skip)
    await waitFor(() => expect(screen.queryByRole('heading', { name: 'Save invite' })).not.toBeInTheDocument())
  })
  it('skips missing targets with a bounded note and does not assert completion', async () => {
    mount(); fireEvent.click(screen.getByText('Start guide'))
    expect(await screen.findByText('This step is unavailable here and was skipped.', {}, { timeout: 3500 })).toBeVisible()
    await waitFor(() => expect(screen.queryByRole('heading', { name: 'Open invite' })).not.toBeInTheDocument(), { timeout: 4000 })
    const writes = fetcher.mock.calls.filter(([, init]) => init?.method === 'POST').map(([, init]) => JSON.parse(init!.body as string))
    expect(writes.length).toBeLessThanOrEqual(4)
    expect(writes.some(value => value.state === 'completed')).toBe(false)
  })
  it('resumes the stored server step and respects account reduced motion', async () => {
    fetcher.mockImplementation((url, init) => init?.method === 'POST' ? response({ progress: { ...JSON.parse(init.body as string), updatedAt: 'now' } }) : String(url).includes('/guides/') ? response(guide) : response({ ...checklist, progress: [{ kind: 'guide', key: guide.key, state: 'in_progress', step: 'save', updatedAt: 'now' }] }))
    render(<HelpProvider scope="tenant:1:a" reduceMotion><Controls /><form noValidate data-ui-guide="access.invite.save"><label>Email<input /></label></form></HelpProvider>)
    fireEvent.click(screen.getByText('Open help'))
    fireEvent.click(await screen.findByRole('button', { name: 'Resume guide' }))
    expect(await screen.findByRole('heading', { name: 'Save invite' })).toBeVisible()
    expect(document.querySelector('.ui-help-coach')).toHaveAttribute('data-ui-reduced-motion', 'true')
  })
})

it('keeps external form submit buttons in the coach keyboard boundary inside an existing Drawer', async () => {
  const { Drawer } = await import('../Drawer')
  fetcher.mockImplementation((url, init) => init?.method === 'POST' ? response({ progress: { ...JSON.parse(init.body as string), updatedAt: 'now' } }) : String(url).includes('/guides/') ? response({ ...guide, steps: [guide.steps[1]] }) : response(checklist))
  render(<HelpProvider scope="tenant:1:a"><Controls /><Drawer title="New user" closeUrl="/" footer={<button type="submit" form="invitation-form">Save user</button>}>
    <form noValidate id="invitation-form" data-ui-guide="access.invite.save"><label>Email<input type="email" name="email" /></label></form>
  </Drawer></HelpProvider>)
  fireEvent.click(screen.getByText('Start guide'))
  await screen.findByRole('heading', { name: 'Save invite' })
  await waitFor(() => expect(document.querySelector('.ui-help-coach')).toHaveAttribute('data-ui-target', 'true'))
  const email = screen.getByRole('textbox'); email.focus()
  fireEvent.keyDown(email, { key: 'Tab' })
  expect(screen.getByRole('button', { name: 'Save user' })).toHaveFocus()
  fireEvent.change(email, { target: { value: 'new@example.test' } })
  expect(email).toHaveValue('new@example.test')
  fireEvent.keyDown(screen.getByRole('button', { name: 'Save user' }), { key: 'Escape' })
  await waitFor(() => expect(screen.queryByRole('heading', { name: 'Save invite' })).not.toBeInTheDocument())
  expect(screen.getByRole('dialog', { name: 'New user' })).toBeInTheDocument()
})

it('offers a real Help centre fallback when the optional Help API is unavailable', async () => {
  fetcher.mockImplementation(() => response({}, 503))
  mount()
  expect(await screen.findByRole('alert')).toHaveTextContent('Help is temporarily unavailable.')
  expect(screen.getByRole('link', { name: 'Open Help centre' })).toHaveAttribute('href', '/help')
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
  await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(2))
})
it('submits explicit search immediately and lets a failed search retry the same query', async () => {
  mount(); fireEvent.click(screen.getByText('Open help')); fireEvent.click(await screen.findByRole('tab', { name: 'Search' }))
  const input = screen.getByRole('searchbox', { name: 'Search Help' })
  vi.useFakeTimers()
  fetcher.mockImplementationOnce(() => response({}, 503))
  fireEvent.change(input, { target: { value: 'account' } }); fireEvent.keyDown(input, { key: 'Enter' })
  await act(async () => { vi.advanceTimersByTime(0) })
  expect(screen.getByRole('alert')).toHaveTextContent('Help is temporarily unavailable.')
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
  await act(async () => { vi.advanceTimersByTime(0) })
  expect(screen.getByText('No articles match your search. Try another word.')).toBeVisible()
})
it('retries the same Help query when Enter is pressed again after a failure', async () => {
  mount(); fireEvent.click(screen.getByText('Open help')); fireEvent.click(await screen.findByRole('tab', { name: 'Search' }))
  const input = screen.getByRole('searchbox', { name: 'Search Help' })
  vi.useFakeTimers()
  fetcher.mockImplementationOnce(() => response({}, 503))
  fireEvent.change(input, { target: { value: 'account' } }); fireEvent.keyDown(input, { key: 'Enter' })
  await act(async () => { vi.advanceTimersByTime(0) })
  expect(screen.getByRole('alert')).toHaveTextContent('Help is temporarily unavailable.')
  const calls = fetcher.mock.calls.length
  fireEvent.keyDown(input, { key: 'Enter' })
  await act(async () => { vi.advanceTimersByTime(0) })
  expect(fetcher.mock.calls.length).toBe(calls + 1)
  expect(screen.getByText('No articles match your search. Try another word.')).toBeVisible()
})
it('ignores stale article responses after closing and returns focus to the Help link', async () => {
  mount(); await screen.findByText('Invite someone')
  let resolve!: (value: Response) => void
  fetcher.mockImplementationOnce(() => new Promise(done => { resolve = done }))
  const link = screen.getByRole('link', { name: 'Learn how' }); link.focus(); fireEvent.click(link)
  fireEvent.click(await screen.findByRole('link', { name: 'Close' }))
  await act(async () => { resolve(new Response(JSON.stringify({ key: 'access.invitation', title: 'Old article', html: '<p>Old copy</p>', toc: [] }))) })
  expect(screen.queryByText('Old copy')).not.toBeInTheDocument(); expect(link).toHaveFocus()
})
it('applies system reduced motion and removes its listener on unmount', async () => {
  const remove = vi.fn(); const add = vi.fn()
  vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: add, removeEventListener: remove }))
  const view = render(<HelpProvider scope="tenant:1:a"><Controls /><button data-ui-guide="access.invite.open">Target</button></HelpProvider>)
  fireEvent.click(screen.getByText('Start guide')); await screen.findByRole('heading', { name: 'Open invite' })
  expect(document.querySelector('.ui-help-coach')).toHaveAttribute('data-ui-reduced-motion', 'true')
  view.unmount(); expect(remove).toHaveBeenCalledWith('change', expect.any(Function))
})

it('refreshes authoritative checklist completion after an Inertia visit, without reloading for shell renders', async () => {
  mount(); await screen.findByText('Invite someone')
  fetcher.mockImplementationOnce(() => response({ ...checklist, tasks: [{ ...checklist.tasks[0], done: true }] }))
  fireEvent(document, new CustomEvent('inertia:navigate'))
  fireEvent.click(screen.getByText('Open help'))
  await waitFor(() => expect(screen.getAllByText('1 of 1 tasks completed')).toHaveLength(2))
  expect(fetcher.mock.calls.filter(([url]) => url === '/api/help/checklist')).toHaveLength(2)
})

it('retries the failed initial guide start and opens its requested step', async () => {
  let failed = false
  fetcher.mockImplementation((url, init) => {
    if (init?.method === 'POST') {
      if (!failed) { failed = true; return response({}, 503) }
      return response({ progress: { ...JSON.parse(init.body as string), updatedAt: 'now' } })
    }
    return response(String(url).includes('/guides/') ? guide : checklist)
  })
  render(<HelpProvider scope="tenant:1:a"><Controls /><button data-ui-guide="access.invite.open">Target</button></HelpProvider>)
  await screen.findByText('Invite someone'); fireEvent.click(screen.getByText('Start guide'))
  expect(await screen.findByRole('alert')).toHaveTextContent('Your Help progress could not be saved.')
  expect(screen.queryByRole('heading', { name: 'Open invite' })).not.toBeInTheDocument()
  fireEvent.click(screen.getByRole('button', { name: 'Retry saving progress' }))
  expect(await screen.findByRole('heading', { name: 'Open invite' })).toBeVisible()
})
it('retries final completion with the same panel, announcement and authoritative refresh as direct success', async () => {
  let completed = false, failed = false
  const single = { ...guide, steps: [guide.steps[0]!] }
  fetcher.mockImplementation((url, init) => {
    if (init?.method === 'POST') {
      const write = JSON.parse(init.body as string)
      if (write.state === 'completed' && !failed) { failed = true; return response({}, 503) }
      if (write.state === 'completed') completed = true
      return response({ progress: { ...write, updatedAt: 'now' } })
    }
    return response(String(url).includes('/guides/') ? single : { ...checklist, tasks: [{ ...checklist.tasks[0], done: completed }] })
  })
  render(<HelpProvider scope="tenant:1:a"><Controls /><button data-ui-guide="access.invite.open">Target</button></HelpProvider>)
  await screen.findByText('Invite someone'); fireEvent.click(screen.getByText('Start guide'))
  await waitFor(() => expect(screen.getByRole('button', { name: 'Finish guide' })).toBeEnabled())
  fireEvent.click(screen.getByRole('button', { name: 'Finish guide' }))
  await screen.findByRole('dialog', { name: 'Open invite' })
  await waitFor(() => expect(screen.getAllByRole('button', { name: 'Retry saving progress' }).length).toBeGreaterThan(0))
  fireEvent.click(screen.getAllByRole('button', { name: 'Retry saving progress' }).at(-1)!)
  expect(await screen.findByRole('tab', { name: 'Get started' })).toBeVisible()
  expect(screen.getByText('Guide completed. Your checklist reflects saved changes.')).toBeInTheDocument()
  await waitFor(() => expect(screen.getAllByText('1 of 1 tasks completed')).toHaveLength(2))
})
it('does not replay a failed guide start after a newer panel session supersedes it', async () => {
  let failed = false
  fetcher.mockImplementation((url, init) => {
    if (init?.method === 'POST') {
      if (!failed) { failed = true; return response({}, 503) }
      return response({ progress: { ...JSON.parse(init.body as string), updatedAt: 'now' } })
    }
    return response(String(url).includes('/guides/') ? guide : checklist)
  })
  render(<HelpProvider scope="tenant:1:a"><Controls /><button data-ui-guide="access.invite.open">Target</button></HelpProvider>)
  await screen.findByText('Invite someone'); fireEvent.click(screen.getByText('Start guide')); await screen.findByRole('alert')
  fireEvent.click(screen.getByText('Open help'))
  fireEvent.click(screen.getAllByRole('button', { name: 'Retry saving progress' }).at(-1)!)
  expect(screen.queryByRole('heading', { name: 'Open invite' })).not.toBeInTheDocument()
  expect(fetcher.mock.calls.filter(([, init]) => init?.method === 'POST')).toHaveLength(1)
})

it('restarts missing-target recovery when the same step anchor appears then disappears', async () => {
  mount(); await screen.findByText('Invite someone')
  vi.useFakeTimers()
  await act(async () => { fireEvent.click(screen.getByText('Start guide')) })
  expect(screen.getByRole('heading', { name: 'Open invite' })).toBeVisible()
  await act(async () => { vi.advanceTimersByTime(400) })
  const anchor = document.createElement('button'); anchor.dataset.uiGuide = 'access.invite.open'; anchor.textContent = 'Recovered target'
  await act(async () => { document.body.append(anchor) })
  expect(document.querySelector('.ui-help-coach')).toHaveAttribute('data-ui-target', 'true')
  await act(async () => { vi.advanceTimersByTime(400); anchor.remove() })
  await act(async () => { vi.advanceTimersByTime(1300) })
  expect(screen.getByRole('heading', { name: 'Save invite' })).toBeVisible()
  expect(screen.getByText('This step is unavailable here and was skipped.')).toBeInTheDocument()
})

it.each([
  { key: 'ArrowRight', initial: 'Get started', selected: 'Guides for this page' },
  { key: 'End', initial: 'Get started', selected: 'Search' },
  { key: 'Home', initial: 'Search', selected: 'Get started' },
  { key: 'Pointer', initial: 'Get started', selected: 'Search' },
])('cancels pending article on $key tab selection and ignores its late response', async ({ key, initial, selected }) => {
  mount(); await screen.findByText('Invite someone'); fireEvent.click(screen.getByText('Open help'))
  fireEvent.click(screen.getByRole('tab', { name: initial }))
  let resolve!: (value: Response) => void
  fetcher.mockImplementationOnce(() => new Promise(done => { resolve = done }))
  fireEvent.click(screen.getByRole('link', { name: 'Learn how' }))
  expect(await screen.findByText('Loading Help…')).toBeVisible()
  const signal = fetcher.mock.calls.find(([url]) => String(url).includes('/articles/'))?.[1]?.signal
  if (key === 'Pointer') fireEvent.click(screen.getByRole('tab', { name: selected }))
  else fireEvent.keyDown(screen.getByRole('tab', { name: initial }), { key })
  expect(signal?.aborted).toBe(true)
  expect(screen.getByRole('tab', { name: selected })).toHaveAttribute('aria-selected', 'true')
  expect(screen.queryByText('Loading Help…')).not.toBeInTheDocument()
  await act(async () => { resolve(new Response(JSON.stringify({ key: 'access.invitation', title: 'Stale article', html: '<p>Late article content</p>', toc: [] }))) })
  expect(screen.queryByText('Late article content')).not.toBeInTheDocument()
})
it.each(['ArrowRight', 'End', 'Home', 'Pointer'])('leaves failed article state through %s tab selection', async key => {
  mount(); await screen.findByText('Invite someone'); fireEvent.click(screen.getByText('Open help'))
  const initial = key === 'Home' ? 'Search' : 'Get started'
  fireEvent.click(screen.getByRole('tab', { name: initial }))
  fetcher.mockImplementationOnce(() => response({}, 503))
  fireEvent.click(screen.getByRole('link', { name: 'Learn how' })); await screen.findByRole('alert')
  if (key === 'Pointer') fireEvent.click(screen.getByRole('tab', { name: 'Search' }))
  else fireEvent.keyDown(screen.getByRole('tab', { name: initial }), { key })
  expect(screen.queryByText('This article is unavailable. Open the Help centre to find another article.')).not.toBeInTheDocument()
  expect(screen.getByRole('tabpanel')).not.toBeEmptyDOMElement()
})

it('reserves flow space before a narrow/tall guided form and keeps its external Save usable with details collapsed', async () => {
  vi.stubGlobal('innerWidth', 390); vi.stubGlobal('innerHeight', 844)
  const rects = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function(this: HTMLElement) {
    const rect = this.matches('form[data-ui-guide]') ? { x: 16, y: 80, width: 358, height: 720 } : { x: 16, y: 12, width: 358, height: 320 }
    return { ...rect, left: rect.x, top: rect.y, right: rect.x + rect.width, bottom: rect.y + rect.height, toJSON: () => rect } as DOMRect
  })
  try {
    const { Drawer } = await import('../Drawer')
    const saveClick = vi.fn()
    fetcher.mockImplementation((url, init) => init?.method === 'POST' ? response({ progress: { ...JSON.parse(init.body as string), updatedAt: 'now' } }) : response(String(url).includes('/guides/') ? { ...guide, steps: [guide.steps[1]!] } : checklist))
    render(<HelpProvider scope="tenant:1:a"><Controls /><Drawer title="New user" closeUrl="/" footer={<button type="submit" form="tall-invitation" onClick={saveClick}>Save user</button>}>
      <form noValidate id="tall-invitation" data-ui-guide="access.invite.save" onSubmit={event => event.preventDefault()}><label>Email<input type="email" /></label></form>
    </Drawer></HelpProvider>)
    fireEvent.click(screen.getByText('Start guide')); await screen.findByRole('heading', { name: 'Save invite' })
    await waitFor(() => expect(document.querySelector('.ui-help-popover')).toHaveAttribute('data-ui-layout', 'inline'))
    const form = screen.getByRole('textbox').closest('form')!, popover = document.querySelector('.ui-help-popover')!
    expect(popover.parentElement).toHaveClass('ui-help-inline-slot')
    expect(popover.parentElement?.nextElementSibling).toBe(form)
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Hide guide details' })) })
    expect(screen.getByText('Submit a valid invitation.')).not.toBeVisible()
    expect(screen.getByRole('button', { name: 'Show guide details' })).toHaveAttribute('aria-expanded', 'false')
    const email = screen.getByRole('textbox')
    await act(async () => { fireEvent.click(email); email.focus(); fireEvent.keyDown(email, { key: 'Tab' }) })
    expect(screen.getByRole('button', { name: 'Save user' })).toHaveFocus()
    await act(async () => { fireEvent.click(screen.getByRole('button', { name: 'Save user' })) })
    expect(saveClick).toHaveBeenCalledTimes(1)
    expect(document.querySelector('.ui-help-inline-slot [style]')).toBeNull()
    fireEvent.click(screen.getByRole('button', { name: 'Exit guide' }))
    await waitFor(() => expect(document.querySelector('.ui-help-inline-slot')).toBeNull())
  } finally { rects.mockRestore() }
})

it('retries the same article after a failed load without writing read progress', async () => {
  let failed = true
  fetcher.mockImplementation((url, init) => {
    expect(init?.method).not.toBe('POST')
    if (String(url).includes('/articles/')) return response({key:'access.invitation',title:'Invitation article',html:'<h1 id="section-1">Invitation article</h1><p>Article details</p>',toc:[]},failed?503:200)
    return response(checklist)
  })
  mount()
  fireEvent.click(screen.getByRole('link', {name:'Learn how'}))
  const retry = await screen.findByRole('button', {name:'Try again'})
  failed = false
  fireEvent.click(retry)
  expect(await screen.findByText('Article details')).toBeVisible()
  expect(screen.queryByRole('button', { name: 'No' })).not.toBeInTheDocument()
  expect(fetcher.mock.calls.filter(([url]) => String(url).includes('/articles/access.invitation'))).toHaveLength(2)
})

it.each([200, 503])('reloads after an overlapping progress write instead of deduplicating completion onto stale work (%i)', async status => {
  let resolve!: (value: Response) => void
  let reads = 0
  fetcher.mockImplementation((_url, init) => {
    if (init?.method === 'POST') return response({ progress: { ...JSON.parse(init.body as string), updatedAt: 'now' } })
    reads++
    if (reads === 2) return new Promise(done => { resolve = done })
    return response(reads > 2 ? { ...checklist, tasks: [{ ...checklist.tasks[0], done: true }] } : checklist)
  })
  function Finish() {
    const help = useHelp()!
    return <button onClick={() => { void help.save({ kind: 'article', key: 'access.invitation', state: 'read', step: '', feedback: true }).then(() => help.refresh()) }}>Finish stored work</button>
  }
  render(<HelpProvider scope="member"><Controls /><Finish /></HelpProvider>)
  await screen.findByText('Invite someone')
  // PERF-F10c: a navigation reloads only while the panel shows the checklist.
  fireEvent.click(screen.getByText('Open help'))
  fireEvent(document, new CustomEvent('inertia:navigate'))
  expect(reads).toBe(2)
  fireEvent.click(screen.getByRole('button', { name: 'Finish stored work' }))
  await waitFor(() => expect(fetcher.mock.calls.some(([, init]) => init?.method === 'POST')).toBe(true))
  await act(async () => { resolve(new Response(JSON.stringify(checklist), { status })) })
  await waitFor(() => expect(screen.getAllByText('1 of 1 tasks completed')).toHaveLength(2))
  expect(reads).toBe(3)
})

// Optional guidance must never hold the owning page hostage to persistence.
describe('local guide exit and edit handoff', () => {
  it.each(['Escape', 'Exit guide'])('releases the owning Drawer immediately on %s while dismissal is unresolved, then retries a rejection without reopening', async exit => {
    const { Drawer } = await import('../Drawer')
    let settle!: (value: Response) => void
    let rejectDismissal = true
    fetcher.mockImplementation((url, init) => {
      if (init?.method === 'POST') {
        const write = JSON.parse(init.body as string)
        if (write.state === 'dismissed' && rejectDismissal) return new Promise(done => { settle = done })
        return response({ progress: { ...write, updatedAt: 'now' } })
      }
      return response(String(url).includes('/guides/') ? { ...guide, steps: [guide.steps[1]] } : checklist)
    })
    const underlying = vi.fn()
    render(<HelpProvider scope="exit"><Controls /><Drawer title="Edit invitation" closeUrl="/">
      <form data-ui-guide="access.invite.save"><label>Email<input /></label></form>
      <button onClick={underlying}>Edit another field</button>
    </Drawer></HelpProvider>)
    fireEvent.click(screen.getByText('Start guide')); await screen.findByRole('heading', { name: 'Save invite' })
    await waitFor(() => expect(document.querySelector('.ui-help-coach')).toHaveAttribute('data-ui-target', 'true'))
    if (exit === 'Escape') fireEvent.keyDown(screen.getByRole('textbox'), { key: 'Escape' })
    else fireEvent.click(screen.getByRole('button', { name: exit }))
    expect(screen.queryByRole('heading', { name: 'Save invite' })).not.toBeInTheDocument()
    expect(screen.getByRole('dialog', { name: 'Edit invitation' })).toBeVisible()
    const edit = screen.getByRole('button', { name: 'Edit another field' })
    act(() => edit.focus()); expect(edit).toHaveFocus(); fireEvent.click(edit); expect(underlying).toHaveBeenCalledOnce()
    await act(async () => { settle(new Response('{}', { status: 503 })) })
    expect(screen.getByRole('alert')).toHaveTextContent('The guide is closed, but that choice could not be saved.')
    rejectDismissal = false
    // Opening Help must retain the safe persistence retry, not the old coach intent.
    fireEvent.click(screen.getByText('Open help'))
    await act(async () => { fireEvent.click(screen.getAllByRole('button', { name: 'Retry saving progress' }).at(-1)!) })
    // The Home checklist and the open panel can both show the same error
    // until the acknowledged retry clears it. Neither alert may remain.
    expect(screen.queryAllByRole('alert')).toHaveLength(0)
    expect(screen.queryByRole('heading', { name: 'Save invite' })).not.toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Resume guide' })).not.toBeInTheDocument()
  })

  it.each(['Escape', 'Exit guide', 'Pause guide'])('supersedes an unresolved move on %s and never applies its late completion', async exit => {
    let settle!: (value: Response) => void
    let moveWrite: Record<string, unknown> = {}
    fetcher.mockImplementation((url, init) => {
      if (init?.method === 'POST') {
        const write = JSON.parse(init.body as string)
        if (write.state === 'in_progress' && write.step === 'save') { moveWrite = write; return new Promise(done => { settle = done }) }
        return response({ progress: { ...write, updatedAt: 'now' } })
      }
      return response(String(url).includes('/guides/') ? guide : checklist)
    })
    render(<HelpProvider scope="pending-move"><Controls /><button data-ui-guide="access.invite.open">Target</button><input aria-label="Underlying field" /></HelpProvider>)
    fireEvent.click(screen.getByText('Start guide')); await screen.findByRole('heading', { name: 'Open invite' })
    await waitFor(() => expect(screen.getByRole('button', { name: 'Next' })).toBeEnabled())
    fireEvent.click(screen.getByRole('button', { name: 'Next' }))
    await waitFor(() => expect(moveWrite.step).toBe('save'))
    expect(screen.getByRole('button', { name: 'Exit guide' })).toBeEnabled()
    if (exit === 'Escape') fireEvent.keyDown(document, { key: 'Escape' })
    else fireEvent.click(screen.getByRole('button', { name: exit }))
    expect(screen.queryByRole('heading', { name: 'Open invite' })).not.toBeInTheDocument()
    const input = screen.getByRole('textbox', { name: 'Underlying field' })
    act(() => input.focus()); expect(input).toHaveFocus(); fireEvent.change(input, { target: { value: 'Still editable' } }); expect(input).toHaveValue('Still editable')
    await act(async () => { settle(new Response(JSON.stringify({ progress: { ...moveWrite, updatedAt: 'late' } }))) })
    expect(screen.queryByRole('heading', { name: 'Save invite' })).not.toBeInTheDocument()
    const writes = fetcher.mock.calls.filter(([, init]) => init?.method === 'POST').map(([, init]) => JSON.parse(init!.body as string))
    expect(writes.at(-1)).toMatchObject({ state: exit === 'Pause guide' ? 'in_progress' : 'dismissed', step: 'open' })
    await act(async () => { fireEvent.click(screen.getByText('Start guide')) })
    expect(screen.getByRole('heading', { name: 'Open invite' })).toBeVisible()
  })

  it('pauses at the saved publication step, allows editing, resumes that same step, and keeps Skip a dismissal', async () => {
    render(<HelpProvider scope="pause"><Controls /><button data-ui-guide="access.invite.open">Target</button><form data-ui-guide="access.invite.save"><label>Page title<input /></label></form></HelpProvider>)
    fireEvent.click(screen.getByText('Start guide')); await screen.findByRole('heading', { name: 'Open invite' })
    await waitFor(() => expect(screen.getByRole('button', { name: 'Next' })).toBeEnabled())
    fireEvent.click(screen.getByRole('button', { name: 'Next' })); await screen.findByRole('heading', { name: 'Save invite' })
    fireEvent.click(screen.getByRole('button', { name: 'Pause guide' }))
    expect(screen.queryByRole('heading', { name: 'Save invite' })).not.toBeInTheDocument()
    const title = screen.getByRole('textbox', { name: 'Page title' })
    act(() => title.focus()); expect(title).toHaveFocus(); fireEvent.change(title, { target: { value: 'Edited existing page' } })
    fireEvent.click(screen.getByText('Open help'))
    await waitFor(() => expect(screen.getByRole('button', { name: 'Resume guide' })).toBeEnabled())
    fireEvent.click(screen.getByRole('button', { name: 'Resume guide' }))
    expect(await screen.findByRole('heading', { name: 'Save invite' })).toBeVisible()
    expect(title).toHaveValue('Edited existing page')
    fireEvent.click(screen.getByRole('button', { name: 'Exit guide' }))
    fireEvent.click(screen.getByText('Open help'))
    await waitFor(() => expect(screen.queryByRole('button', { name: 'Resume guide' })).not.toBeInTheDocument())
    const writes = fetcher.mock.calls.filter(([, init]) => init?.method === 'POST').map(([, init]) => JSON.parse(init!.body as string))
    expect(writes.at(-1)).toMatchObject({ state: 'dismissed', step: 'save' })
  })
})


it.each([[200, 200], [503, 200], [200, 503], [503, 503]])('ignores an old move response (%i) and its retry after a newer guide opens; the old Skip (%i) stays out of the new session', async (status, skipStatus) => {
  const { Toaster, resetToasts } = await import('../Toaster')
  resetToasts()
  let settle!: (value: Response) => void
  const nextGuide = { key: 'directory.person', title: 'New guide', steps: [{ ...guide.steps[0]!, title: 'New session' }] }
  function NewGuide() { const help = useHelp()!; return <button onClick={() => help.start(nextGuide.key)}>Start another guide</button> }
  fetcher.mockImplementation((url, init) => {
    if (init?.method === 'POST') {
      const write = JSON.parse(init.body as string)
      if (write.key === guide.key && write.step === 'save') return new Promise(done => { settle = done })
      if (write.key === guide.key && write.state === 'dismissed' && skipStatus !== 200) return response({}, skipStatus)
      return response({ progress: { ...write, updatedAt: 'now' } })
    }
    return response(String(url).includes('/guides/directory.person') ? nextGuide : String(url).includes('/guides/') ? guide : checklist)
  })
  render(<HelpProvider scope="newer"><Toaster /><Controls /><NewGuide /><button data-ui-guide="access.invite.open">Old target</button><button data-ui-guide="directory.person.open">New target</button></HelpProvider>)
  fireEvent.click(screen.getByText('Start guide')); await screen.findByRole('heading', { name: 'Open invite' })
  await waitFor(() => expect(screen.getByRole('button', { name: 'Next' })).toBeEnabled())
  fireEvent.click(screen.getByRole('button', { name: 'Next' }))
  fireEvent.keyDown(document, { key: 'Escape' })
  fireEvent.click(screen.getByText('Start another guide'))
  await screen.findByRole('heading', { name: 'New session' })
  await act(async () => { settle(new Response(JSON.stringify({ progress: { kind: 'guide', key: guide.key, state: 'in_progress', step: 'save', updatedAt: 'old' } }), { status })) })
  expect(screen.getByRole('heading', { name: 'New session' })).toBeVisible()
  expect(screen.queryByRole('heading', { name: 'Save invite' })).not.toBeInTheDocument()
  if (skipStatus === 200) expect(screen.queryByRole('button', { name: 'Retry saving progress' })).not.toBeInTheDocument()
  // The closed guide's queued Skip still reaches the server after the old move,
  // so a successful late move can never leave that guide advanced or resumable.
  await waitFor(() => expect(fetcher.mock.calls.filter(([, init]) => init?.method === 'POST')).toHaveLength(4))
  const writes = fetcher.mock.calls.filter(([, init]) => init?.method === 'POST').map(([, init]) => JSON.parse(init!.body as string))
  expect(writes.filter(write => write.key === guide.key).at(-1)).toMatchObject({ state: 'dismissed', step: 'open' })
  // start() already dismissed the old pending toast; let it leave the deck.
  await waitFor(() => expect(screen.queryByText('Guide closed. Saving your choice…')).not.toBeInTheDocument())
  expect(screen.getByRole('heading', { name: 'New session' })).toBeVisible()
  // The old exit keeps its write and retry, but its notice, toasts and
  // announcement never surface over the newer guide session.
  for (const text of ['Guide closed and your choice saved.', 'The guide is closed, but that choice could not be saved.']) {
    expect(screen.queryByText(text)).not.toBeInTheDocument()
  }
  if (skipStatus !== 200) {
    // Retry stays available, with the generic message rather than A's exit notice.
    for (const alert of screen.getAllByRole('alert')) expect(alert).toHaveTextContent('Your Help progress could not be saved.')
    expect(screen.getAllByRole('button', { name: 'Retry saving progress' })[0]).toBeVisible()
  }
  resetToasts()
})

it.each([200, 503])('stores a superseded move response (%i) as server truth without reviving its coach state or retry', async status => {
  let settle!: (value: Response) => void
  fetcher.mockImplementation((url, init) => {
    if (init?.method === 'POST') {
      const write = JSON.parse(init.body as string)
      if (write.key === guide.key && write.step === 'save' && !settle) return new Promise(done => { settle = done })
      return response({ progress: { ...write, updatedAt: 'now' } })
    }
    return response(String(url).includes('/guides/') ? guide : checklist)
  })
  let openPanel!: () => void
  function Progress() {
    const help = useHelp()!
    openPanel = () => help.openPanel()
    return <output aria-label="Stored progress">{JSON.stringify(help.data?.progress.filter(item => item.kind === 'guide') ?? [])}</output>
  }
  render(<HelpProvider scope="superseded-store"><Controls /><Progress /><button data-ui-guide="access.invite.open">Target</button><form data-ui-guide="access.invite.save"><label>Email<input /></label></form></HelpProvider>)
  fireEvent.click(screen.getByText('Start guide')); await screen.findByRole('heading', { name: 'Open invite' })
  await waitFor(() => expect(screen.getByRole('button', { name: 'Next' })).toBeEnabled())
  fireEvent.click(screen.getByRole('button', { name: 'Next' }))
  await waitFor(() => expect(fetcher.mock.calls.filter(([, init]) => init?.method === 'POST')).toHaveLength(2))
  // Opening Help supersedes the move's coach session (the coach intercepts
  // outside clicks, so open it as the shell's Help entry does).
  act(() => openPanel())
  expect(screen.queryByRole('heading', { name: 'Open invite' })).not.toBeInTheDocument()
  const stored = { kind: 'guide', key: guide.key, state: 'in_progress', step: 'save', updatedAt: 'late' }
  await act(async () => { settle(status === 200 ? new Response(JSON.stringify({ progress: stored })) : new Response('{}', { status })) })
  const rows = () => JSON.parse(screen.getByRole('status', { name: 'Stored progress' }).textContent ?? '[]')
  if (status === 200) await waitFor(() => expect(rows()).toEqual([stored]))
  else expect(rows()).toEqual([expect.objectContaining({ step: 'open', updatedAt: 'now' })])
  // The superseded intent applies no coach state and leaves no retry.
  expect(screen.queryByRole('heading', { name: 'Save invite' })).not.toBeInTheDocument()
  expect(screen.queryByRole('heading', { name: 'Open invite' })).not.toBeInTheDocument()
  expect(screen.queryByRole('button', { name: 'Retry saving progress' })).not.toBeInTheDocument()
  // Resume follows the stored server row, not the older start snapshot.
  await waitFor(() => expect(screen.getByRole('button', { name: 'Resume guide' })).toBeEnabled())
  fireEvent.click(screen.getByRole('button', { name: 'Resume guide' }))
  expect(await screen.findByRole('heading', { name: status === 200 ? 'Save invite' : 'Open invite' })).toBeVisible()
})
