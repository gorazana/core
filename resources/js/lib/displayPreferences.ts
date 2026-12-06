export interface DisplayPreferences {
  density?: string
  textSize?: number
  highContrast?: boolean
  focusOutline?: boolean
  underlineLinks?: boolean
  reduceMotion?: boolean
  theme?: string
}

/**
 * Allowed root text sizes, in percent of the 16 px browser default. The
 * server's list (workspace/domain/workspace.go) and the
 * :root[data-ui-text-size] rules in brand/styles/base.css must match.
 */
export const TEXT_SIZES = [75, 80, 85, 90, 100, 110, 120, 130, 150] as const
export const DEFAULT_TEXT_SIZE = 100
/** Root font size in CSS pixels before any text size is applied. */
export const ROOT_FONT_PX = 16

/** Returns size when allowed, otherwise the 100% default. */
export function normalizeTextSize(size: number | undefined): number {
  return (TEXT_SIZES as readonly number[]).includes(size ?? DEFAULT_TEXT_SIZE) ? size ?? DEFAULT_TEXT_SIZE : DEFAULT_TEXT_SIZE
}

/** The resulting root font size in pixels for a text size in percent. */
export function textSizePixels(size: number): number {
  return Math.round(ROOT_FONT_PX * size * 10 / 100) / 10
}

export function applyDisplayPreferences(settings: DisplayPreferences) {
  const root = document.documentElement
  const body = document.body
  const density = ['compact', 'standard', 'comfortable'].includes(settings.density ?? '') ? settings.density! : 'standard'
  body.dataset.uiDensity = density
  body.dataset.densityDefault = density
  root.dataset.uiTextSize = String(normalizeTextSize(settings.textSize))
  for (const [key, enabled] of [['uiContrast', settings.highContrast], ['uiFocusOutline', settings.focusOutline], ['uiUnderlineLinks', settings.underlineLinks], ['motion', settings.reduceMotion]] as const) {
    if (enabled) body.dataset[key] = key === 'motion' ? 'reduced' : 'true'
    else delete body.dataset[key]
  }
  if (settings.theme && ['light','dark','system'].includes(settings.theme)) root.dataset.uiTheme = settings.theme
  document.dispatchEvent(new Event('workspace:display'))
}
export function clearDisplayPreferences() {
  const body = document.body
  for (const key of ['uiDensity','densityDefault','uiContrast','uiFocusOutline','uiUnderlineLinks','motion']) delete body.dataset[key]
  delete document.documentElement.dataset.uiTextSize
}
