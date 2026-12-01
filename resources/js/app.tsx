import '../styles/core.css'
import '../styles/workspace.css'
import { createInertiaApp } from '@inertiajs/react'
import { createRoot } from 'react-dom/client'
import { createElement, type ReactNode } from 'react'
import { installCsrf } from './lib/csrf'
import { discardAnonymousHistory } from './lib/anonymousHistory'
import { installHistoryGuard } from './lib/historyGuard'
import { installFileVisitFallback } from './lib/navigation'
import { installRequestFailureNotice } from './lib/requestFailure'
import WorkspaceLayout from './layouts/WorkspaceLayout'
import { NAVIGATION_BUSY_DELAY_MS } from './layouts/shell/useNavigationBusy'
import { ConfirmProvider } from './components/ConfirmDialog'
import { installToastHistory } from './components/Toaster'
import type { SharedProps } from './types/page'
import type { I18nView } from './types/generated'
import { syncI18n } from './lib/i18n'
import { syncServerRoutes } from './lib/server_routes'
import { createPageResolver, type PageComponent } from './lib/page_resolver'

type PageModule = {
  default: PageComponent
}

const pages = import.meta.glob<PageModule>([
  '/core/resources/js/pages/**/*.tsx',
  '/modules/**/resources/js/pages/**/*.tsx',
  '!/core/resources/js/pages/**/*.test.tsx',
  '!/modules/**/resources/js/pages/**/*.test.tsx',
  '!/modules/examples/**',
])

// Page names are "<owner>/<page>": core pages live under pages/core/, and a
// module's under modules/[<group>/]<key>/resources/js/pages/, so the key (not
// the group) names the owner at either depth.
const corePage = /^\/core\/resources\/js\/pages\/(core\/.+)\.tsx$/
const modulePage = /^\/modules\/(?:[^/]+\/)?([^/]+)\/resources\/js\/pages\/(.+)\.tsx$/
const pageIndex: Record<string, () => Promise<PageModule>> = {}
for (const [path, load] of Object.entries(pages)) {
  const core = corePage.exec(path)
  const owned = core ? null : modulePage.exec(path)
  const name = core ? core[1] : owned ? `${owned[1]}/${owned[2]}` : undefined
  if (name) pageIndex[name] = load
}

const standalonePagePrefixes = ['access/auth/', 'documentation/Verify', 'settings/BrandPreview', 'cms/public/']

function isStandalone(name: string): boolean {
  return standalonePagePrefixes.some((prefix) => name === prefix || name.startsWith(prefix))
}

// Before the router starts: the guard stamps every history entry and hears
// popstate first, so a form with unsaved changes can stop browser Back/Forward
// (lib/unsavedChanges). It does nothing while no form asks for it.
discardAnonymousHistory()
installHistoryGuard()
// After the guard, so a Back/Forward it stops is not taken for a restore.
installToastHistory()
// UX1: a visit that answers with a file downloads it like a plain link.
installFileVisitFallback()
installRequestFailureNotice()

// A module-level layout keeps one stable reference for every workspace page.
const workspaceLayout = (page: ReactNode) => createElement(WorkspaceLayout, null, page)

createInertiaApp({
  progress: {
    delay: NAVIGATION_BUSY_DELAY_MS,
    color: 'var(--ui-accent)',
    includeCSS: false,
    showSpinner: false,
  },
  title: (title) => title,
  resolve: createPageResolver({ pages: pageIndex, isStandalone, defaultLayout: workspaceLayout }),
  setup({ el, App, props }) {
    const sharedProps = props.initialPage.props as unknown as SharedProps
    syncI18n((props.initialPage.props as { i18n?: I18nView }).i18n, sharedProps.product)
    syncServerRoutes(sharedProps.urls)
    // Always listen: a session-less public page (CMS) has no token yet, and
    // the next page (for example /login) brings the session's token.
    installCsrf(sharedProps.csrf_token ?? '')
    const theme = sharedProps.shell?.settings?.theme ?? 'system'
    document.documentElement.dataset.uiTheme = theme

    // Pages ask for confirmation with useConfirm(); one provider serves them all.
    createRoot(el).render(createElement(ConfirmProvider, null, createElement(App, props)))
  },
})
