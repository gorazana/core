import { afterEach, describe, expect, it } from 'vitest'
import { applyDisplayPreferences, clearDisplayPreferences, normalizeTextSize, TEXT_SIZES, textSizePixels } from './displayPreferences'

describe('text size preference', () => {
  afterEach(() => clearDisplayPreferences())

  it('keeps every allowed size and resets unknown sizes to 100', () => {
    for (const size of TEXT_SIZES) expect(normalizeTextSize(size)).toBe(size)
    for (const size of [undefined, 0, 70, 95, 140, 300]) expect(normalizeTextSize(size)).toBe(100)
  })

  it('applies the size to the document root', () => {
    applyDisplayPreferences({ textSize: 80 })
    expect(document.documentElement.dataset.uiTextSize).toBe('80')
    applyDisplayPreferences({ textSize: 95 })
    expect(document.documentElement.dataset.uiTextSize).toBe('100')
  })

  it('reports the resulting pixel size from the 16 px root', () => {
    expect(TEXT_SIZES.map(textSizePixels)).toEqual([12, 12.8, 13.6, 14.4, 16, 17.6, 19.2, 20.8, 24])
  })
})
