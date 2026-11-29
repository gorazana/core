/**
 * The freshly delivered document, not browser history, is authoritative at
 * the anonymous sign-in boundary. Inertia's initial Back/Forward handler
 * otherwise decrypts history.state.page before comparing asset versions;
 * that page may have been saved before the session expired.
 */
export function discardAnonymousHistory(doc: Document = document, win: Window = window): void {
  const raw = doc.querySelector('script[data-page="app"]')?.textContent
    ?? doc.getElementById('app')?.getAttribute('data-page')
  if (!raw) return
  let initial: { component?: string; props?: { shell?: { actor?: unknown } | null } }
  try { initial = JSON.parse(raw) } catch { return }
  if (!initial.component?.startsWith('access/auth/') || initial.props?.shell?.actor) return
  // In particular an encrypted previous workspace cannot be inspected here.
  // Discard this entry before Inertia initialises; the fresh page will write
  // its own history entry and the existing logout key invalidation still
  // protects older entries. Do not affect an authenticated page's history.
  if (win.history.state !== null) win.history.replaceState(null, '', win.location.href)
}
