import React from 'react'
import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { CoachMark } from './CoachMark'

const help = {
  active: { index: 0, guide: { key: 'access.invite', title: 'Invite', steps: [
    { key: 'save', path: '/', title: 'Save invitation', body: 'Complete the form.', placement: 'auto', advance: 'submit' },
  ] } },
  move: vi.fn(), dismiss: vi.fn(), announce: vi.fn(), busy: false,
}
vi.mock('./HelpProvider', () => ({ useHelp: () => help }))
afterEach(() => vi.restoreAllMocks())

it('tabs through visible disclosure summaries and fields to external Save, excluding collapsed and unavailable controls', async () => {
  // Chromium can report geometry for collapsed details contents. Rectangles
  // must not be used as proof that these native controls can receive focus.
  vi.spyOn(HTMLElement.prototype, 'getClientRects').mockReturnValue([new DOMRect(0, 0, 100, 30)] as unknown as DOMRectList)
  // Settle the coach's portal insertion and MutationObserver target lookup
  // before testing focus; those callbacks run after the synchronous render.
  await act(async () => {
    render(<>
      <style>{'.test-display-hidden { display: none } .test-visibility-hidden { visibility: hidden }'}</style>
      <form id="native-invite" data-ui-guide="access.invite.save">
        <label>Name<input aria-label="Name" /></label>
        <details>
          <summary>API permissions</summary>
          <input aria-label="Closed permission" />
          <details open><summary>Hidden nested summary</summary><input aria-label="Hidden nested permission" /></details>
        </details>
        <details open>
          <summary>Roles</summary>
          <label>Role<input type="checkbox" aria-label="Role" /></label>
          <details><summary>Nested permissions</summary><input aria-label="Nested closed permission" /></details>
        </details>
        <div className="test-display-hidden"><input aria-label="CSS display hidden" /></div>
        <input className="test-visibility-hidden" aria-label="CSS visibility hidden" />
        <div hidden><input aria-label="Hidden attribute" /></div>
        <div inert><input aria-label="Inert control" /></div>
        <div aria-hidden="true"><input aria-label="Aria hidden ancestor" /></div>
        <fieldset disabled><input aria-label="Disabled fieldset control" /></fieldset>
        <input disabled aria-label="Disabled control" />
        <input tabIndex={-1} aria-label="Excluded tab stop" />
      </form>
      <button type="submit" form="native-invite">Create user</button>
      <CoachMark />
    </>)
  })
  const skip = screen.getByRole('button', { name: 'Exit guide' })
  act(() => skip.focus())
  const tab = (expected: HTMLElement, backwards = false) => {
    fireEvent.keyDown(document.activeElement!, { key: 'Tab', shiftKey: backwards })
    expect(expected).toHaveFocus()
  }
  tab(screen.getByRole('textbox', { name: 'Name' }))
  const api = screen.getByText('API permissions')
  tab(api)
  const roles = screen.getByText('Roles')
  tab(roles)
  tab(screen.getByRole('checkbox', { name: 'Role' }))
  const nested = screen.getByText('Nested permissions')
  tab(nested)
  const save = screen.getByRole('button', { name: 'Create user' })
  tab(save)
  tab(nested, true)
  tab(screen.getByRole('checkbox', { name: 'Role' }), true)
  tab(roles, true)
  tab(api, true)
  // Opening the real disclosure makes its fields and nested open disclosure
  // available on the next Tab, without a coach restart or forced-open groups.
  fireEvent.click(api)
  tab(screen.getByRole('textbox', { name: 'Closed permission' }))
  tab(screen.getByText('Hidden nested summary'))
  tab(screen.getByRole('textbox', { name: 'Hidden nested permission' }))
  tab(roles)
})

it('uses explicit luminance masking and transparent paint defaults for visible SVG shapes', async () => {
  await act(async () => {
    render(<><form data-ui-guide="access.invite.save"><input aria-label="Invitation" /></form><CoachMark /></>)
  })
  const shade = document.querySelector('.ui-help-shade')!
  // Presentation attributes also protect the first paint before CSS is ready.
  expect(shade).toHaveAttribute('fill', 'none')
  expect(shade.querySelector('mask')).toHaveAttribute('mask-type', 'luminance')
  expect(shade.querySelector('mask')).toHaveAttribute('maskUnits', 'userSpaceOnUse')
  expect(shade.querySelector('.ui-help-target-outline')).toHaveAttribute('fill', 'none')
  expect(shade.querySelector('.ui-help-mask-full')).toHaveAttribute('fill', 'white')
  expect(shade.querySelector('.ui-help-cutout')).toHaveAttribute('fill', 'black')
})

it('does not paint a shade while the target is missing', async () => {
  await act(async () => { render(<CoachMark />) })
  expect(screen.getByRole('heading', { name: 'Save invitation' })).toBeVisible()
  expect(document.querySelector('.ui-help-shade')).toBeNull()
})
