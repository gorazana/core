import { afterEach, describe, expect, it } from 'vitest'
import { discardAnonymousHistory } from './anonymousHistory'

function initial(component: string, actor?: object) {
  const script = document.createElement('script')
  script.type = 'application/json'
  script.dataset.page = 'app'
  script.textContent = JSON.stringify({ component, props: { shell: actor ? { actor } : null } })
  document.body.append(script)
}
afterEach(() => {
  document.querySelectorAll('script[data-page="app"]').forEach(n => n.remove())
  history.replaceState(null, '', '/')
})
describe('anonymous history boundary', () => {
  it('drops cached workspace state at an anonymous login before the router starts', () => {
    initial('access/auth/Login')
    history.replaceState({ page: new ArrayBuffer(8), uiHistory: 12 }, '', '/login')
    discardAnonymousHistory()
    expect(history.state).toBeNull()
    expect(location.pathname).toBe('/login')
  })
  it('leaves signed-in workspace history alone', () => {
    initial('core/workspace/Home', { id: '1' })
    history.replaceState({ page: { component: 'core/workspace/Home' } }, '', '/dashboard')
    discardAnonymousHistory()
    expect(history.state.page.component).toBe('core/workspace/Home')
  })
})
