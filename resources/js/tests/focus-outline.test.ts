import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { afterEach, beforeAll, describe, expect, it } from 'vitest'
import { applyDisplayPreferences, clearDisplayPreferences } from '../lib/displayPreferences'

// "Always show focus outline" must ring every focusable control on any focus,
// including pointer and scripted focus and controls whose component styles
// remove the outline. With the preference off, only :focus-visible rings.

const styles = resolve(__dirname, '../..') + '/'
const sheets = ['brand/styles/base.css', 'brand/styles/recipes.css', 'styles/components.css', 'styles/data.css', 'styles/workspace.css', 'styles/auth.css']

beforeAll(() => {
  for (const sheet of sheets) {
    const style = document.createElement('style')
    style.dataset.sheet = sheet
    // jsdom's selector engine has no :focus-visible; those rules only apply
    // in browsers and do not matter for the always-on preference.
    // jsdom does not resolve custom properties either, so the focus tokens
    // are substituted with fixed values.
    style.textContent = readFileSync(styles + sheet, 'utf8')
      .replace(/\/\*[\s\S]*?\*\//g, '')
      .replace(/[^{}]*:focus-visible[^{}]*\{[^{}]*\}/g, '')
      .replace(/var\(--ui-focus-(?:width|offset)\)/g, '2px').replace(/var\(--ui-focus\)/g, 'rgb(1, 2, 3)')
    document.head.append(style)
  }
})

afterEach(() => {
  clearDisplayPreferences()
  document.body.className = ''
  document.body.innerHTML = ''
})

function mount() {
  document.body.className = 'ui-foundation ui-ws'
  document.body.innerHTML = `
    <main>
      <input id="text" class="ui-field" type="text">
      <textarea id="area" class="ui-field"></textarea>
      <select id="select" class="ui-field"><option>One</option></select>
      <button id="button" class="ui-button" type="button">Go</button>
      <a id="link" href="/x">Link</a>
      <input id="switch" class="ui-switch" type="checkbox" role="switch">
      <div class="ui-toolbar-search"><input id="search" type="search"></div>
      <div class="ui-ws-palette-search"><input id="palette" type="text"></div>
      <a id="menu" class="ui-menu-item" role="menuitem" href="/m">Menu</a>
      <div id="custom" class="ui-ws-card" tabindex="0">Card</div>
      <label id="theme" class="ui-theme-card"><input id="theme-input" type="radio" name="t"></label>
      <label id="check" class="ui-check"><input id="check-input" type="checkbox"> Remember</label>
    </main>`
}

const outline = (id: string) => getComputedStyle(document.getElementById(id)!).outlineStyle

describe('always show focus outline', () => {
  it('rings every focused control, including those whose components remove the outline', () => {
    mount()
    applyDisplayPreferences({ focusOutline: true })
    expect(document.body.dataset.uiFocusOutline).toBe('true')
    for (const id of ['text', 'area', 'select', 'button', 'link', 'switch', 'search', 'palette', 'menu', 'custom']) {
      document.getElementById(id)!.focus()
      expect(document.activeElement?.id).toBe(id)
      expect(outline(id), id).toBe('solid')
    }
    // Controls drawn over a native input ring their visible wrapper.
    for (const [input, wrapper] of [['theme-input', 'theme'], ['check-input', 'check']]) {
      document.getElementById(input!)!.focus()
      expect(outline(wrapper!), wrapper).toBe('solid')
    }
  })

  it('leaves pointer focus without a ring when the preference is off', () => {
    mount()
    applyDisplayPreferences({ focusOutline: false })
    for (const id of ['text', 'select', 'search', 'palette']) {
      document.getElementById(id)!.focus()
      expect(outline(id), id).not.toBe('solid')
    }
  })
})
