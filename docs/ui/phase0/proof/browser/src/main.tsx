import { createInertiaApp, router } from '@inertiajs/react'
import { createRoot } from 'react-dom/client'
import './generated/tokens.css'
import './kit/base.css'
import type { Definition } from './types'

window.uiProofErrors = []
window.uiProofCSP = []
window.uiProofDefinitionCache = new Map<string, Definition>()
router.on('before', event => {
  const etag = window.uiProofDefinitionCache.keys().next().value
  if (etag) event.detail.visit.headers['X-Gorazana-Schema-ETag'] = etag
})
window.uiProofRevisit = () => router.visit(location.pathname + location.search)
window.addEventListener('error', event => window.uiProofErrors.push(event.message))
window.addEventListener('unhandledrejection', event => window.uiProofErrors.push(String(event.reason)))
document.addEventListener('securitypolicyviolation', event => window.uiProofCSP.push({directive:event.effectiveDirective,blockedURI:event.blockedURI}))

void createInertiaApp({
  progress: false,
  resolve: async name => {
    if (name === 'Described') return (await import('./kit/DescribedPage')).default
    if (name === 'Handwritten') return (await import('./baseline/HandwrittenPage')).default
    if (name === 'Styling') return (await import('./kit/Styling')).default
    throw new Error(`Unknown proof page: ${name}`)
  },
  setup({el, App, props}) { createRoot(el).render(<App {...props} />) },
})
