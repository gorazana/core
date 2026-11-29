import routes from '@core/routes.generated'

function isBrandUrl(url: string): boolean {
  return routes.brand.styles.matches(url.split('?')[0] ?? '')
}

/** Replace the active brand after its same-origin successor has loaded. */
export function syncBrandStylesheet(stylesheet?: string): () => void {
  const current = [...document.querySelectorAll<HTMLLinkElement>('link[rel="stylesheet"]')]
    .filter((link) => isBrandUrl(link.getAttribute('href') ?? ''))
  if (!stylesheet) {
    current.forEach((link) => link.remove())
    return () => undefined
  }
  if (!isBrandUrl(stylesheet) || current.some((link) => link.getAttribute('href') === stylesheet)) {
    return () => undefined
  }
  const next = document.createElement('link')
  next.rel = 'stylesheet'
  next.href = stylesheet
  next.dataset.uiBrand = ''
  let loaded = false
  const activate = () => {
    loaded = true
    current.forEach((link) => link.remove())
  }
  const failed = () => next.remove()
  next.addEventListener('load', activate, { once: true })
  next.addEventListener('error', failed, { once: true })
  document.head.append(next)
  return () => {
    next.removeEventListener('load', activate)
    next.removeEventListener('error', failed)
    if (!loaded) next.remove()
  }
}
