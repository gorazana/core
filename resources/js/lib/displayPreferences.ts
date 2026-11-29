export interface DisplayPreferences {
  density?: string
  textSize?: number
  highContrast?: boolean
  focusOutline?: boolean
  underlineLinks?: boolean
  reduceMotion?: boolean
  theme?: string
}

export function applyDisplayPreferences(settings: DisplayPreferences) {
  const root = document.documentElement
  const body = document.body
  const density = ['compact', 'standard', 'comfortable'].includes(settings.density ?? '') ? settings.density! : 'standard'
  body.dataset.uiDensity = density
  body.dataset.densityDefault = density
  root.dataset.uiTextSize = String([90, 100, 110, 120, 130].includes(settings.textSize ?? 100) ? settings.textSize ?? 100 : 100)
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
