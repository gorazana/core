import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { cleanup, fireEvent, render } from '@testing-library/react'
import { HelpTip, type HelpTipProps } from './HelpTip'

let stylesheet: HTMLStyleElement

beforeEach(() => {
  // jsdom has no layout engine. Supply measured layout inputs at its boundary;
  // the real component still owns disclosure events and its CSSOM correction.
  stylesheet = document.createElement('style')
  stylesheet.textContent = '.ui-helptip-panel { position: absolute; padding-inline-start: 16px; padding-inline-end: 16px; }'
  document.head.append(stylesheet)
})

afterEach(() => {
  cleanup()
  stylesheet.remove()
  vi.restoreAllMocks()
})

function layout(details: HTMLDetailsElement, anchorLeft: number, panelOffset: number) {
  const panel = details.querySelector<HTMLDivElement>('[role="note"]')!
  vi.spyOn(details, 'getBoundingClientRect').mockReturnValue(new DOMRect(anchorLeft, 92, 22.4, 22.4))
  Object.defineProperties(panel, {
    offsetParent: { configurable: true, get: () => details },
    offsetLeft: { configurable: true, get: () => panelOffset },
    offsetWidth: { configurable: true, get: () => 320 },
  })
  const left = () => {
    const shift = Array.from(stylesheet.sheet!.cssRules)
      .filter((rule): rule is CSSStyleRule => rule instanceof CSSStyleRule && panel.matches(rule.selectorText))
      .map(rule => Number.parseFloat(rule.style.getPropertyValue('translate')))
      .reduce((previous, value) => Number.isFinite(value) ? value : previous, 0)
    return anchorLeft + panelOffset + shift
  }
  return { panel, left }
}

function disclose(details: HTMLDetailsElement, open = true) {
  details.open = open
  fireEvent(details, new Event('toggle'))
}

describe('HelpTip viewport geometry', () => {
  it.each([
    { name: 'phone right edge from the tier-help trace', width: 390, anchor: 292.28125, offset: -8, align: undefined, want: 54 },
    { name: 'phone left edge with end alignment', width: 390, anchor: 40, offset: -289.6, align: 'end', want: 16 },
    { name: 'desktop start alignment already inside the viewport', width: 1440, anchor: 292.28125, offset: -8, align: undefined, want: 284.28125 },
    { name: 'desktop end alignment already inside the viewport', width: 1440, anchor: 900, offset: -289.6, align: 'end', want: 610.4 },
  ] satisfies Array<{ name: string; width: number; anchor: number; offset: number; align: HelpTipProps['align']; want: number }>)('keeps the panel visible: $name', ({ width, anchor, offset, align, want }) => {
    vi.spyOn(document.documentElement, 'clientWidth', 'get').mockReturnValue(width)
    const { container } = render(<HelpTip title="About tiers" body="An inactive tier blocks signing in." align={align} />)
    const details = container.querySelector('details')!
    const summary = details.querySelector('summary')!
    const measured = layout(details, anchor, offset)
    summary.focus()

    disclose(details)

    expect(measured.left()).toBeCloseTo(want)
    // CSSOM serializes subpixel translations with finite precision.
    expect(measured.left()).toBeGreaterThanOrEqual(15.99)
    expect(measured.left() + 320).toBeLessThanOrEqual(width - 15.99)
    expect(document.activeElement).toBe(summary)
    expect(details.open).toBe(true)
    expect(measured.panel).toHaveTextContent('An inactive tier blocks signing in.')
    expect(container.querySelector('[style]')).toBeNull()
  })

  it('recomputes when the viewport resizes and removes its correction on close', () => {
    const viewport = vi.spyOn(document.documentElement, 'clientWidth', 'get').mockReturnValue(390)
    const { container, unmount } = render(<HelpTip title="About tiers" body="Full warning text." />)
    const details = container.querySelector('details')!
    const measured = layout(details, 292.28125, -8)
    disclose(details)
    expect(measured.left()).toBeCloseTo(54)
    fireEvent(window, new Event('scroll'))
    fireEvent(window, new Event('scroll'))
    expect(measured.left()).toBeCloseTo(54)

    viewport.mockReturnValue(1440)
    fireEvent(window, new Event('resize'))
    expect(measured.left()).toBeCloseTo(284.28125)
    viewport.mockReturnValue(390)
    fireEvent(window, new Event('resize'))
    expect(measured.left()).toBeCloseTo(54)

    disclose(details, false)
    expect(measured.left()).toBeCloseTo(284.28125)
    unmount()
    expect(stylesheet.sheet!.cssRules).toHaveLength(1)
  })

  it('keeps corrections separate when two disclosures are open', () => {
    vi.spyOn(document.documentElement, 'clientWidth', 'get').mockReturnValue(390)
    const { container } = render(<><HelpTip title="Right" /><HelpTip title="Left" align="end" /></>)
    const [right, left] = Array.from(container.querySelectorAll('details'))
    const rightPanel = layout(right!, 292.28125, -8)
    const leftPanel = layout(left!, 40, -289.6)
    disclose(right!)
    disclose(left!)
    expect(rightPanel.left()).toBeCloseTo(54)
    expect(leftPanel.left()).toBeCloseTo(16)
    disclose(right!, false)
    expect(leftPanel.left()).toBeCloseTo(16)
  })

  it('preserves a module-owned in-flow help panel', () => {
    vi.spyOn(document.documentElement, 'clientWidth', 'get').mockReturnValue(390)
    stylesheet.sheet!.insertRule('.inline-help .ui-helptip-panel { position: static; }', 1)
    const { container } = render(<HelpTip className="inline-help" title="Document fields" />)
    const details = container.querySelector('details')!
    const measured = layout(details, 0, 0)
    disclose(details)
    expect(measured.left()).toBe(0)
    expect(stylesheet.sheet!.cssRules).toHaveLength(2)
  })
})
