// Generated host transport. Wire payloads are decoded by the application contracts.
import { createElement } from 'react'
import { router } from '@inertiajs/react'
import { RendererRequestError, type RendererHost, type ResolvedEndpoint } from '@gorazana/ui-react/renderers'
import WorkspaceLayout from '../../core/resources/js/layouts/WorkspaceLayout'
import PublicLayout from '../../core/resources/js/layouts/PublicLayout'
import { currentToken } from '../../core/resources/js/lib/csrf'
import { t } from '../../core/resources/js/lib/i18n'
import { route } from '../../core/resources/js/lib/routes'
import { decodeSchema, decodeResponse, schemaEntry, routes, listState, listRequest } from './registry'

function localURL(path: string): URL {
  const url = new URL(path, window.location.origin)
  if (!path.startsWith('/') || path.startsWith('//') || url.origin !== window.location.origin) throw new Error('UI endpoint must remain on this application origin')
  return url
}

async function readJSON(path: string, signal: AbortSignal, headers: Readonly<Record<string, string>> = {}): Promise<string> {
  const response = await fetch(localURL(path), {
    method: 'GET', credentials: 'same-origin', cache: 'no-store', signal,
    headers: { Accept: 'application/json', 'X-Requested-With': 'XMLHttpRequest', 'X-CSRF-TOKEN': currentToken(), ...headers },
  })
  if (!response.ok) throw new RendererRequestError('The UI request could not be completed.', response.status)
  if (!response.headers.get('Content-Type')?.toLowerCase().startsWith('application/json')) throw new RendererRequestError('The UI endpoint did not return JSON.')
  return response.text()
}

const resolveRoute: RendererHost['resolveRoute'] = target => {
  const definition = routes.get(target.name)
  if (!definition) throw new Error('UI route is not exposed by this application: ' + target.name)
  const params: Record<string, string> = Object.create(null) as Record<string, string>
  for (const parameter of target.parameters ?? []) {
    if (!definition.parameters.includes(parameter.name) || Object.prototype.hasOwnProperty.call(params, parameter.name)) throw new Error('Invalid UI route parameters')
    params[parameter.name] = parameter.value
  }
  if (Object.keys(params).length !== definition.parameters.length) throw new Error('Missing UI route parameters')
  const url = route<string>(target.name, definition.method, definition.path).url(params)
  localURL(url)
  return { url, method: definition.method } satisfies ResolvedEndpoint
}

export function createRendererHost(): RendererHost {
  return {
    decodeSchema,
    decodeResponse,
    async loadSchema(ref, signal) {
      const selected = schemaEntry(ref)
      return { pageID: selected.pageID, raw: await readJSON(selected.url, signal) }
    },
    resolveRoute,
    async execute(request) {
      if (request.ticket.signal.aborted) throw new DOMException('UI request was cancelled', 'AbortError')
      if (request.action.type.id !== 'react.action.open_page' || request.endpoint.method !== 'get' || request.input || request.export || request.keys?.length) {
        throw new Error('This action requires an explicit application host adapter; its request payload is not part of the neutral UI contract.')
      }
      localURL(request.endpoint.url)
      router.visit(request.endpoint.url)
      return { kind: 'navigation' }
    },
    list: {
      state: listState,
      async query(query, document, ticket) {
        const request = listRequest(document, query)
        const endpoint = resolveRoute({ name: request.route, parameters: [] })
        if (endpoint.method !== 'get') throw new Error('List adapter requires its registered GET route')
        const url = localURL(endpoint.url)
        for (const [key, value] of Object.entries(request.parameters)) url.searchParams.set(key, value)
        return readJSON(url.pathname + url.search, ticket.signal, ticket.headers)
      },
    },
    translate: message => t(message.key),
    layout: (kind, children) => kind === 'workspace'
      ? createElement(WorkspaceLayout, null, children)
      : createElement(PublicLayout, null, children),
  }
}
