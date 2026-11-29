import { router } from '@inertiajs/react'

let token = ''
export function setToken(value: string) {
  token = value
}
export function currentToken() {
  return token
}

export function installCsrf(initial: string) {
  token = initial
  router.on('navigate', (event) => {
    const next = (event.detail.page.props as { csrf_token?: string }).csrf_token
    if (next) {
      token = next
    }
  })
  router.on('before', (event) => {
    event.detail.visit.headers = {
      ...event.detail.visit.headers,
      'X-CSRF-TOKEN': token,
    }
  })
}
