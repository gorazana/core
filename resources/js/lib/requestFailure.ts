import { t } from './i18n'
import { toast } from '../components/Toaster'

const statuses = new Set([408, 419, 500, 503, 504])

/** Keep the current form/navigation state when infrastructure returns a non-Inertia error.
 * Never trust the response body or retry a mutation automatically. */
export function installRequestFailureNotice(target: Document = document, notify = toast) {
  const handler = (event: Event) => {
    const response = (event as CustomEvent<{ response?: { status?: number; headers?: Record<string, string> } }>).detail?.response
    const status = response?.status
    if (!status || !statuses.has(status) || response?.headers?.['x-inertia']) return
    event.preventDefault()
    const id = response?.headers?.['x-request-id']
    notify(t(`core.error_heading_${status}`), 'danger', {
      description: [t(`core.error_body_${status}`), id && /^[A-Za-z0-9._:-]{8,64}$/.test(id) ? t('core.error_reference', { id }) : ''].filter(Boolean).join(' '),
    })
  }
  target.addEventListener('inertia:httpException', handler)
  return () => target.removeEventListener('inertia:httpException', handler)
}
