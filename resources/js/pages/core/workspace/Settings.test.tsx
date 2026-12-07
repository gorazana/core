import React from 'react'
import userEvent from '@testing-library/user-event'
import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import Settings from './Settings'
import { ConfirmProvider } from '@core/components/ConfirmDialog'
import type { SharedProps } from '@core/types/page'
import type { WorkspaceSettingsProps } from '@core/types/generated'

const inertia = vi.hoisted(() => ({
  errors: {} as Record<string, string>,
  old: {} as Record<string, unknown>,
  message: '',
  submit: vi.fn(),
  post: vi.fn(),
  payloads: [] as Record<string, unknown>[],
}))

vi.mock('@inertiajs/react', () => ({
  usePage: () => ({
    props: {
      csrf_token: 'test-csrf-token',
      errors: inertia.errors,
      old: inertia.old,
      message: inertia.message,
      i18n: {
        locale: 'fr', timeZone: 'UTC', dateFormat: 'medium', numberFormat: 'fr', weekStart: 1, locales: ['en', 'fr'],
        messages: { 'core.region_title': 'Langue et région', 'core.region_language': 'Langue', 'core.region_automatic': 'Automatique', 'core.region_week_start': 'La semaine commence le' },
      },
    } as unknown as SharedProps,
  }),
  useForm: (initial: Record<string, unknown>) => {
    const [data, setData] = React.useState(initial)
    const transform = React.useRef<(value: Record<string, unknown>) => Record<string, unknown>>(value => value)
    return {
      data,
      processing: false,
      errors: {},
      setData: (name: string, value: unknown) => setData((previous) => ({ ...previous, [name]: value })),
      submit: (...args: unknown[]) => { inertia.payloads.push({ ...transform.current(data) }); inertia.submit(...args) },
      post: (...args: unknown[]) => { inertia.payloads.push({ ...transform.current(data) }); inertia.post(...args) },
      transform: (callback: typeof transform.current) => { transform.current = callback },
    }
  },
  Link: ({
    children,
    href,
    ...props
  }: {
    children: React.ReactNode
    href: string
    [key: string]: unknown
  }) => (
    <a href={href} {...props}>
      {children}
    </a>
  ),
}))

beforeEach(() => {
  inertia.errors = {}
  inertia.old = {}
  inertia.message = ''
  inertia.submit.mockReset()
  inertia.post.mockReset()
  inertia.payloads = []
})

describe('Settings Page', () => {
  const defaultProps: WorkspaceSettingsProps = {
    settings: {
      theme: 'light',
      density: 'comfortable',
      columns: 4,
      tile_size: 'comfortable',
      tile_labels: true,
      home_apps: 8,
      arrange: true,
      show_overview: true,
      show_updates: true,
      show_recent: true,
      show_dock: true,
      dock_apps: 3,
      show_pinned: true,
      reduce_motion: false,
      language: '', time_zone: '', date_format: '', number_format: '', week_start: 0,
    },
    tileSizes: [
      { value: 'compact', label: 'Compact', selected: false },
      { value: 'comfortable', label: 'Comfortable', selected: true },
      { value: 'large', label: 'Large', selected: false },
    ],
    columnOptions: [
      { value: '0', label: 'Fit to screen', selected: false },
      { value: '4', label: '4 columns', selected: true },
    ],
    themes: [
      { value: 'light', label: 'Light', glyph: 'light-mode', selected: true },
      { value: 'system', label: 'System', glyph: 'desktop', selected: false },
      { value: 'dark', label: 'Dark', glyph: 'dark-mode', selected: false },
    ],
    densities: [
      { value: 'comfortable', label: 'Comfortable', selected: true },
      { value: 'compact', label: 'Compact', selected: false },
    ],
    arranged: true,
    minHomeApps: 3,
    maxHomeApps: 18,
    maxDockApps: 8,
  }

  it('offers language and regional formats, automatic by default', () => {
    render(
      <ConfirmProvider>
        <Settings {...defaultProps} />
      </ConfirmProvider>,
    )
    fireEvent.click(screen.getByRole('tab', { name: 'Langue et région' }))
    expect(screen.getByRole('heading', { name: 'Langue et région' })).toBeInTheDocument()
    const language = screen.getByLabelText('Langue', { selector: 'select' }) as HTMLSelectElement
    expect(language.value).toBe('')
    expect([...language.options].map((o) => o.textContent)).toEqual(['Automatique', 'English', 'Français'])
    const week = screen.getByLabelText('La semaine commence le') as HTMLSelectElement
    expect([...week.options].map((o) => o.value)).toEqual(['0', '1', '6', '7'])
    expect(screen.getByLabelText('Time zone')).toBeInTheDocument()
  })

  it('renders all preferences panels and theme cards', () => {
    render(
      <ConfirmProvider>
        <Settings {...defaultProps} />
      </ConfirmProvider>,
    )

    expect(screen.getByText('Workspace settings')).toBeInTheDocument()
    for (const name of ['Appearance', 'Home launcher', 'Home side panel', 'Dock and sidebar', 'Lists and motion']) {
      fireEvent.click(screen.getByRole('tab', { name }))
      expect(screen.getByRole('heading', { name })).toBeVisible()
    }

    fireEvent.click(screen.getByRole('tab', { name: 'Appearance' }))
    expect(screen.getByText('Light')).toBeInTheDocument()
    expect(screen.getByText('System')).toBeInTheDocument()
    expect(screen.getByText('Dark')).toBeInTheDocument()

    expect(
      screen.getByRole('button', { name: 'Save settings' }),
    ).toBeInTheDocument()
    expect(
      screen.getByRole('button', { name: 'Reset to defaults' }),
    ).toBeInTheDocument()
    expect(screen.getByText('Reset app order')).toBeInTheDocument()
  })

  it('switches six mounted panels with roving keyboard tabs and keeps one global Save and Reset', async () => {
    const user = userEvent.setup()
    const { container } = render(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    const tabs = within(screen.getByRole('tablist', { name: 'Sections' })).getAllByRole('tab')
    expect(tabs).toHaveLength(6)
    expect(container.querySelectorAll('[role="tabpanel"]')).toHaveLength(6)
    for (const tab of tabs) {
      const panel = document.getElementById(tab.getAttribute('aria-controls')!)!
      expect(panel).toHaveAttribute('aria-labelledby', tab.id)
      await user.click(tab)
      expect(panel).toBeVisible()
      expect(screen.getAllByRole('tabpanel')).toEqual([panel])
      expect(tab).toHaveAttribute('aria-selected', 'true')
      expect(tab).toHaveAttribute('tabindex', '0')
      expect(screen.getAllByRole('button', { name: 'Save settings' })).toHaveLength(1)
      expect(screen.getAllByRole('button', { name: 'Reset to defaults' })).toHaveLength(1)
    }
    await user.keyboard('{Home}')
    expect(tabs[0]).toHaveFocus()
    await user.keyboard('{ArrowRight}')
    expect(tabs[1]).toHaveFocus()
    expect(tabs[1]).toHaveAttribute('aria-selected', 'true')
    await user.keyboard('{End}{ArrowRight}')
    expect(tabs[0]).toHaveFocus()
    await user.keyboard('{ArrowLeft}')
    expect(tabs[5]).toHaveFocus()
    await user.keyboard('{Tab}')
    expect(screen.getByRole('radio', { name: 'Comfortable' })).toHaveFocus()
    expect(screen.getByText('Personal app and display preferences.')).toBeInTheDocument()
  })

  it('previews and saves the display and accessibility preferences', () => {
    render(<ConfirmProvider><Settings {...defaultProps} densities={[...defaultProps.densities, {value:'standard',label:'Standard',selected:false}]} /></ConfirmProvider>)
    fireEvent.click(screen.getByRole('tab', { name: 'Lists and motion' }))
    fireEvent.click(screen.getByRole('radio', { name: 'Standard' }))
    fireEvent.change(screen.getByLabelText('Text size'), { target: { value: '130' } })
    fireEvent.click(screen.getByRole('switch', { name: 'High contrast' }))
    expect(document.body.dataset.uiDensity).toBe('standard')
    expect(document.documentElement.dataset.uiTextSize).toBe('130')
    expect(document.body.dataset.uiContrast).toBe('true')
    fireEvent.click(screen.getByRole('button', { name: 'Save settings' }))
    expect(inertia.payloads.at(-1)).toMatchObject({density:'standard',text_size:'130',high_contrast:true})
  })

  it('offers smaller and larger text sizes labelled with the resulting pixel size', () => {
    render(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    fireEvent.click(screen.getByRole('tab', { name: 'Lists and motion' }))
    const select = screen.getByLabelText('Text size') as HTMLSelectElement
    expect(Array.from(select.options).map(option => option.value)).toEqual(['75','80','85','90','100','110','120','130','150'])
    expect(select.value).toBe('100')
    // The page's number format (French) formats both values.
    expect(within(select).getByRole('option', { name: '85% · 13,6 px' })).toHaveValue('85')
    expect(within(select).getByRole('option', { name: '150% · 24 px' })).toHaveValue('150')
    fireEvent.change(select, { target: { value: '75' } })
    expect(document.documentElement.dataset.uiTextSize).toBe('75')
    fireEvent.click(screen.getByRole('button', { name: 'Save settings' }))
    expect(inertia.payloads.at(-1)).toMatchObject({text_size:'75'})
  })

  it('retains mounted fields and submits edits from every group together', () => {
    render(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    fireEvent.click(screen.getByRole('radio', { name: 'Dark' }))
    fireEvent.click(screen.getByRole('tab', { name: 'Home launcher' }))
    const homeApps = screen.getByLabelText('Apps on Home')
    fireEvent.change(homeApps, { target: { value: '12' } })
    fireEvent.click(screen.getByRole('tab', { name: 'Home side panel' }))
    fireEvent.click(screen.getByRole('switch', { name: 'Overview' }))
    fireEvent.click(screen.getByRole('tab', { name: 'Dock and sidebar' }))
    fireEvent.change(screen.getByLabelText('Pinned apps in the dock'), { target: { value: '2' } })
    fireEvent.click(screen.getByRole('tab', { name: 'Langue et région' }))
    fireEvent.change(screen.getByLabelText('Langue'), { target: { value: 'fr' } })
    fireEvent.click(screen.getByRole('tab', { name: 'Lists and motion' }))
    fireEvent.click(screen.getByRole('switch', { name: /Reduce motion/ }))
    fireEvent.click(screen.getByRole('tab', { name: 'Home launcher' }))
    expect(screen.getByLabelText('Apps on Home')).toBe(homeApps)
    expect(homeApps).toHaveValue(12)
    fireEvent.click(screen.getByRole('button', { name: 'Save settings' }))
    const payload = inertia.payloads[inertia.payloads.length - 1]!
    expect(payload).toMatchObject({ theme: 'dark', home_apps: '12', show_overview: false, dock_apps: '2', language: 'fr', reduce_motion: true })
    expect(Object.keys(payload)).toHaveLength(23)
  })

  it.each(['all', 'order'])('submits complete edited preferences after confirming a reset of %s', async kind => {
    const user = userEvent.setup()
    render(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    if (kind === 'order') await user.click(screen.getByRole('tab', { name: 'Home launcher' }))
    await user.click(screen.getByRole('button', { name: kind === 'all' ? 'Reset to defaults' : 'Reset app order' }))
    const dialog = await screen.findByRole('dialog')
    await user.click(within(dialog).getByRole('button', { name: kind === 'all' ? 'Reset all' : 'Reset order' }))
    await waitFor(() => expect(inertia.post).toHaveBeenCalledWith('/workspace/settings'))
    expect(inertia.payloads[inertia.payloads.length - 1]).toEqual({ reset: kind })
    await user.click(screen.getByRole('tab', { name: 'Home launcher' }))
    fireEvent.change(screen.getByLabelText('Apps on Home'), { target: { value: '11' } })
    await user.click(screen.getByRole('tab', { name: 'Langue et région' }))
    fireEvent.change(screen.getByLabelText('Langue'), { target: { value: 'fr' } })
    await user.click(screen.getByRole('button', { name: 'Save settings' }))
    const payload = inertia.payloads[inertia.payloads.length - 1]!
    expect(payload).toMatchObject({ home_apps: '11', language: 'fr', theme: 'light' })
    expect(payload).not.toHaveProperty('reset')
    expect(Object.keys(payload)).toHaveLength(23)
  })

  it('links server errors to every preference control and retains their help', () => {
    inertia.errors = {
      theme: 'Choose an available theme.', tile_size: 'Choose an app size.', columns: 'Choose a column count.',
      home_apps: 'Choose fewer home apps.', dock_apps: 'Choose fewer dock apps.', density: 'Choose a row spacing.',
      tile_labels: 'Check app names.', arrange: 'Check arranging.', show_overview: 'Check overview.',
      show_updates: 'Check updates.', show_recent: 'Check recent visits.', show_dock: 'Check the dock.',
      show_pinned: 'Check pinned apps.', reduce_motion: 'Check motion.',
    }
    const { container } = render(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    for (const [name, error] of Object.entries(inertia.errors)) {
      const controls = container.querySelectorAll<HTMLInputElement | HTMLSelectElement>(`[name="${name}"]`)
      expect(controls.length).toBeGreaterThan(0)
      for (const control of controls) {
        const invalidField = control.type === 'radio' ? control.closest('fieldset') : control
        expect(invalidField).toHaveAttribute('aria-invalid', 'true')
        expect(control).toHaveAccessibleDescription(expect.stringContaining(error))
      }
    }
    fireEvent.click(screen.getByRole('tab', { name: 'Home launcher' }))
    expect(screen.getByLabelText('Apps on Home')).toHaveAccessibleDescription(expect.stringContaining('3 and 18.'))
    expect(screen.getByRole('switch', { name: 'Show app names' })).toHaveAccessibleDescription(expect.stringContaining('Turn off'))
  })

  it('keeps edited preferences after a rejected save and focuses the first invalid field', async () => {
    const view = render(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    fireEvent.click(screen.getByRole('tab', { name: 'Home launcher' }))
    const homeApps = screen.getByLabelText('Apps on Home')
    fireEvent.change(homeApps, { target: { value: '12' } })
    fireEvent.click(screen.getByRole('tab', { name: 'Langue et région' }))
    const language = screen.getByLabelText('Langue')
    fireEvent.change(language, { target: { value: 'fr' } })
    fireEvent.click(screen.getByRole('tab', { name: 'Appearance' }))
    const dark = screen.getByRole('radio', { name: 'Dark' })
    fireEvent.click(dark)
    const save = screen.getByRole('button', { name: 'Save settings' })
    expect(save.closest('form')).toHaveAttribute('novalidate')
    fireEvent.click(save)
    expect(inertia.submit).toHaveBeenCalledWith('post', '/workspace/settings', expect.objectContaining({ preserveScroll: true }))
    const options = inertia.submit.mock.calls[0]?.[2] as { onError: (errors: Record<string, string>) => void } | undefined
    if (!options) throw new Error('Expected form submit options')
    inertia.errors = { language: 'Choose an available language.', home_apps: 'Choose fewer home apps.' }
    inertia.message = 'Check the highlighted preferences.'
    view.rerender(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    act(() => options.onError(inertia.errors))

    expect(homeApps).toHaveValue(12)
    expect(language).toHaveValue('fr')
    expect(dark).toBeChecked()
    expect(homeApps).toHaveAccessibleDescription(expect.stringContaining('Choose fewer home apps.'))
    expect(language).toHaveAccessibleDescription('Choose an available language.')
    await waitFor(() => expect(homeApps).toHaveFocus())
    expect(screen.getByRole('tab', { name: 'Home launcher' })).toHaveAttribute('aria-selected', 'true')
    expect(homeApps).toBeVisible()
    expect(language.closest('[role="tabpanel"]')).toHaveAttribute('hidden')
    expect(screen.getByRole('alert')).not.toHaveFocus()
    fireEvent.click(screen.getByRole('tab', { name: 'Langue et région' }))
    expect(language).toBeVisible()
    fireEvent.click(screen.getByRole('button', { name: 'Save settings' }))
    const retry = inertia.submit.mock.calls[1]?.[2] as { onError: (errors: Record<string, string>) => void }
    act(() => retry.onError(inertia.errors))
    await waitFor(() => expect(homeApps).toHaveFocus())
    expect(screen.getByRole('tab', { name: 'Home launcher' })).toHaveAttribute('aria-selected', 'true')
  })

  it('keeps a rejected switch value and focuses the switch for correction', async () => {
    const view = render(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    fireEvent.click(screen.getByRole('tab', { name: 'Lists and motion' }))
    const motion = screen.getByRole('switch', { name: /Reduce motion/ })
    fireEvent.click(motion)
    fireEvent.click(screen.getByRole('tab', { name: 'Appearance' }))
    fireEvent.click(screen.getByRole('button', { name: 'Save settings' }))
    const options = inertia.submit.mock.calls[0]?.[2] as { onError: (errors: Record<string, string>) => void } | undefined
    if (!options) throw new Error('Expected form submit options')
    inertia.errors = { reduce_motion: 'Check this motion preference.' }
    view.rerender(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    act(() => options.onError(inertia.errors))
    expect(motion).toBeChecked()
    expect(motion).toHaveAccessibleDescription(expect.stringContaining('Check this motion preference.'))
    await waitFor(() => expect(motion).toHaveFocus())
    expect(motion).toBeVisible()
  })

  it('focuses an invalid radio group while retaining the selected preference', async () => {
    const view = render(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    fireEvent.click(screen.getByRole('radio', { name: 'Dark' }))
    fireEvent.click(screen.getByRole('tab', { name: 'Langue et région' }))
    fireEvent.click(screen.getByRole('button', { name: 'Save settings' }))
    const options = inertia.submit.mock.calls[0]?.[2] as { onError: (errors: Record<string, string>) => void } | undefined
    if (!options) throw new Error('Expected form submit options')
    inertia.errors = { theme: 'Choose an available theme.' }
    view.rerender(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    act(() => options.onError(inertia.errors))
    const theme = screen.getByRole('group', { name: 'Theme' })
    expect(theme).toHaveAttribute('aria-invalid', 'true')
    expect(theme).toHaveAccessibleDescription('Choose an available theme.')
    expect(screen.getByRole('radio', { name: 'Dark' })).toBeChecked()
    await waitFor(() => expect(theme).toHaveFocus())
  })

  it('shows and focuses a general save failure while keeping edited values', () => {
    const view = render(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    fireEvent.click(screen.getByRole('tab', { name: 'Home launcher' }))
    fireEvent.change(screen.getByLabelText('Apps on Home'), { target: { value: '10' } })
    fireEvent.click(screen.getByRole('button', { name: 'Save settings' }))
    inertia.message = 'Settings could not be saved. Try again.'
    view.rerender(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    const feedback = screen.getByRole('alert')
    expect(feedback).toHaveTextContent(inertia.message)
    expect(feedback).toHaveFocus()
    expect(screen.getByLabelText('Apps on Home')).toHaveValue(10)
  })

  it('restores safe flashed values into the displayed preference controls', () => {
    inertia.old = { theme: 'dark', home_apps: 11, language: 'fr', reduce_motion: true }
    render(<ConfirmProvider><Settings {...defaultProps} /></ConfirmProvider>)
    expect(screen.getByRole('radio', { name: 'Dark' })).toBeChecked()
    fireEvent.click(screen.getByRole('tab', { name: 'Home launcher' }))
    expect(screen.getByLabelText('Apps on Home')).toHaveValue(11)
    fireEvent.click(screen.getByRole('tab', { name: 'Langue et région' }))
    expect(screen.getByLabelText('Langue')).toHaveValue('fr')
    fireEvent.click(screen.getByRole('tab', { name: 'Lists and motion' }))
    expect(screen.getByRole('switch', { name: /Reduce motion/ })).toBeChecked()
  })

  it('resets the dock position in this browser and says so', () => {
    localStorage.setItem('ui.dock.position', JSON.stringify({ v: 1, fx: 0.2, fy: 0.3 }))
    const listener = vi.fn()
    window.addEventListener('ui:dock-reset', listener)
    render(
      <ConfirmProvider>
        <Settings {...defaultProps} />
      </ConfirmProvider>,
    )
    expect(screen.getByText(/Up to 8\. Pin apps from All apps or your sidebar\./)).toBeInTheDocument()
    expect(screen.getByText(/3 and 18\./)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('tab', { name: 'Dock and sidebar' }))
    fireEvent.click(screen.getByRole('button', { name: 'Reset dock position' }))
    window.removeEventListener('ui:dock-reset', listener)
    expect(localStorage.getItem('ui.dock.position')).toBeNull()
    expect(listener).toHaveBeenCalledTimes(1)
    expect(screen.getByRole('status')).toHaveTextContent('Dock returned to its place')
  })
})
