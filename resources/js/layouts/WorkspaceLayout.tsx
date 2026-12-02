import { applyDisplayPreferences, clearDisplayPreferences } from '@core/lib/displayPreferences'
import { t } from '@core/lib/i18n'
import React, { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Head, usePage } from '@inertiajs/react'
import { HelpProvider, welcomeStamp } from '../components/Help'
import { Toaster } from '../components/Toaster'
import { SupportBanner } from './SupportBanner'
import { TopBar } from './shell/TopBar'
import { Sidebar } from './shell/Sidebar'
import { Dock } from './shell/Dock'
import { CommandPalette, type CommandPaletteHandle } from './shell/CommandPalette'
import { usePageCycle } from './shell/usePageCycle'
import { useNavigationFeedback } from './shell/useNavigationBusy'
import { WorkspaceLoading } from './shell/WorkspaceLoading'
import { PageParentContext, pageParent } from '../components/DataHead/parent'
import { useApp } from '../lib/app'
import { syncI18n } from '../lib/i18n'
import type { I18nView } from '../types/generated'
import type { SharedProps } from '../types/page'

export interface WorkspaceLayoutProps {
  children: React.ReactNode
}

/**
 * The signed-in shell (UX-SHELL-01): top bar, sidebar, page, dock and the
 * search palette. This file composes them and owns the shared behaviour:
 * body attributes, one-open-menu, outside click, Escape and Ctrl/Cmd+K.
 * The dock owns its fold state and position (shell/useDockPosition).
 */
export function WorkspaceLayout({ children }: WorkspaceLayoutProps) {
  const page = usePage<SharedProps>()
  syncI18n((page.props as { i18n?: I18nView }).i18n, page.props.product)
  const shell = page.props.shell
  // Native realm + account + tenant + session token isolate identical numeric IDs.
  // The fingerprint remains local; APIs resolve their own authenticated identity.
  if (!shell?.actor) return <WorkspaceFrame>{children}</WorkspaceFrame>
  const scope = JSON.stringify([shell.realm, shell.tenant?.id ?? '', shell.actor.id, page.props.csrf_token])
  const welcome = { account: `${shell.realm}:${shell.tenant?.id ?? ''}:${shell.actor.id}`, session: welcomeStamp(page.props.csrf_token ?? '') }
  return <HelpProvider scope={scope} welcome={welcome} reduceMotion={shell.settings.reduceMotion}><WorkspaceFrame>{children}</WorkspaceFrame></HelpProvider>
}

function WorkspaceFrame({ children }: WorkspaceLayoutProps) {
  const page = usePage<SharedProps>()
  // The layout persists across visits and renders before the page.
  syncI18n((page.props as { i18n?: I18nView }).i18n, page.props.product)
  const product = useApp()
  const { shell, crumbs, csrf_token } = page.props

  const [navOpen, setNavOpen] = useState(false)
  const [sidebarCollapsed, setSidebarCollapsed] = useState(shell?.sidebarCollapsed ?? false)
  const palette = useRef<CommandPaletteHandle>(null)
  const openPalette = () => palette.current?.open()
  const pageCycle = usePageCycle(page.component)
  // Pending pages stay mounted; slow full GETs show a content-only skeleton.
  const { busy, skeleton } = useNavigationFeedback()

  // UX1: an Inertia visit to another page moves focus to its heading (or the
  // main region) and announces its title, as a document load would. Visits
  // that stay on the same path (drawers, filters, saves) keep focus where the
  // page put it.
  const [arrival, setArrival] = useState('')
  useEffect(() => {
    let path = window.location.pathname
    const navigated = (event: Event) => {
      const next = (event as CustomEvent<{ page?: { url?: string; props?: { title?: unknown } } }>).detail?.page
      const nextPath = new URL(next?.url ?? window.location.href, window.location.href).pathname
      if (nextPath === path) return
      path = nextPath
      const title = typeof next?.props?.title === 'string' ? next.props.title : document.title
      setArrival(title)
      window.requestAnimationFrame(() => {
        const main = document.getElementById('workspace-main')
        const active = document.activeElement
        // The new page (a field, an opened drawer or dialog) already placed focus.
        if (!main || (active && active !== main && main.contains(active)) || active?.closest('[role="dialog"], dialog[open]') || document.querySelector('[role="dialog"][aria-modal="true"]')) return
        const heading = main.querySelector<HTMLElement>('h1')
        if (heading) {
          if (!heading.hasAttribute('tabindex')) heading.setAttribute('tabindex', '-1')
          heading.focus({ preventScroll: true })
        } else main.focus({ preventScroll: true })
      })
    }
    document.addEventListener('inertia:navigate', navigated)
    return () => document.removeEventListener('inertia:navigate', navigated)
  }, [])

  // Sync shell props on page navigation
  useEffect(() => {
    if (shell?.sidebarCollapsed !== undefined) {
      setSidebarCollapsed(shell.sidebarCollapsed)
    }
  }, [shell?.sidebarCollapsed])

  // A successful visit must reveal the new page rather than leave the phone
  // drawer over it. Waiting for navigate preserves cancelled visits.
  useEffect(() => {
    if (!navOpen) return
    const navigated = () => {
      const focusInSidebar = document.getElementById('workspace-nav')?.contains(document.activeElement)
      setNavOpen(false)
      if (focusInSidebar) document.getElementById('workspace-main')?.focus()
    }
    document.addEventListener('inertia:navigate', navigated)
    return () => document.removeEventListener('inertia:navigate', navigated)
  }, [navOpen])

  // Update body attributes matching shell before paint, so the account's
  // motion setting (data-motion) already holds for the first frame.
  useLayoutEffect(() => {
    if (!shell?.actor) {
      // The server root starts with the workspace grid, including on pages
      // without a shell. Let standalone content fill the available canvas.
      document.body.classList.remove('ui-ws')
      delete document.body.dataset.wsRealm
      delete document.body.dataset.realmPage
      delete document.body.dataset.sidebar
      delete document.body.dataset.dock
      delete document.body.dataset.navOpen
      return
    }
    document.body.className = 'ui-foundation ui-ws'
    document.body.dataset.wsRealm = shell.realm
    document.body.dataset.realmPage = shell.realm
    if (sidebarCollapsed) document.body.dataset.sidebar = 'collapsed'
    else delete document.body.dataset.sidebar
    applyDisplayPreferences(shell.settings)
    if (!shell.settings.showDock) document.body.dataset.dock = 'off'
    else delete document.body.dataset.dock
    if (navOpen) document.body.dataset.navOpen = 'true'
    else delete document.body.dataset.navOpen
  }, [shell, sidebarCollapsed, navOpen])

  useLayoutEffect(() => () => clearDisplayPreferences(), [])

  // One shell menu open at a time: opening one closes the others.
  useEffect(() => {
    const handleToggle = (event: Event) => {
      const opened = event.target
      if (!(opened instanceof HTMLDetailsElement) || !opened.open || !opened.matches('[data-ws-menu]')) return
      document.querySelectorAll<HTMLDetailsElement>('[data-ws-menu][open]').forEach((menu) => {
        if (menu !== opened && !menu.contains(opened)) menu.open = false
      })
    }
    document.addEventListener('toggle', handleToggle, true)
    return () => document.removeEventListener('toggle', handleToggle, true)
  }, [])

  // Global menu close on outside click
  useEffect(() => {
    const handleGlobalClick = (event: MouseEvent) => {
      const target = event.target as Node
      document.querySelectorAll<HTMLDetailsElement>('[data-ws-menu][open]').forEach((menu) => {
        if (!menu.contains(target)) menu.open = false
      })
      // Mobile nav close on outside click
      if (navOpen) {
        const nav = document.getElementById('workspace-nav')
        const toggle = document.querySelector('[data-ws-nav-toggle]')
        if (nav && toggle && !nav.contains(target) && !toggle.contains(target)) {
          setNavOpen(false)
        }
      }
    }
    document.addEventListener('click', handleGlobalClick)
    return () => document.removeEventListener('click', handleGlobalClick)
  }, [navOpen])

  // Keyboard shortcut Ctrl/Cmd+K for search palette, Escape for menus & nav
  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault()
        palette.current?.open()
        return
      }
      if (event.key === 'Escape') {
        const openMenus = Array.from(document.querySelectorAll<HTMLDetailsElement>('[data-ws-menu][open]'))
        if (openMenus.length > 0) {
          openMenus.forEach((menu) => {
            menu.open = false
            menu.querySelector('summary')?.focus()
          })
          return
        }
        if (navOpen) {
          setNavOpen(false)
          document.querySelector<HTMLElement>('[data-ws-nav-toggle]')?.focus()
        }
      }
    }
    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [navOpen])

  // If there's no shell (e.g. public or auth pages using this layout), render simple container
  if (!shell?.actor) {
    return (
      <div className="ui-foundation">
        <main className="ui-ws-main" id="workspace-main" tabIndex={-1}>
          {children}
        </main>
        <Toaster />
      </div>
    )
  }

  return (
    <>
      {/* Every signed-in page is titled; Inertia replaces the server's title on hydration. */}
      <Head title={page.props.title} />
      <a className="ui-ws-skip" href="#workspace-main">
        {t('core.skip_to_content')}
      </a>

      <TopBar shell={shell} csrf={csrf_token} crumbs={crumbs} navOpen={navOpen} onToggleNav={() => setNavOpen((prev) => !prev)} onSearch={openPalette} />

      <Sidebar shell={shell} csrf={csrf_token} collapsed={sidebarCollapsed} onCollapsedChange={setSidebarCollapsed} onClose={() => setNavOpen(false)} />

      {/* Main Content */}
      <main className="ui-ws-main" id="workspace-main" tabIndex={-1} data-realm-page={shell.realm} data-ui-page={pageCycle} aria-busy={busy || undefined} data-ui-busy={busy ? 'true' : undefined} data-ui-loading={skeleton ? 'true' : undefined}>
        {shell.support && <SupportBanner support={shell.support} csrf={csrf_token} />}
        <div className="ui-ws-content">
          <div className="ui-ws-content-body" inert={skeleton || undefined}><PageParentContext.Provider value={page.props.page_parent ?? pageParent(crumbs, page.url ?? window.location.pathname)}>{children}</PageParentContext.Provider></div>
          {skeleton && <WorkspaceLoading />}
        </div>
      </main>

      {/* Announce outside aria-busy so assistive technology need not defer it. */}
      <span className="ui-sr-only" role="status" aria-live="polite" aria-atomic="true">{skeleton ? t('core.page_loading') : arrival}</span>

      {shell.settings.showDock && <Dock shell={shell} onSearch={openPalette} />}

      <CommandPalette ref={palette} shell={shell} productName={product.name} />

      <Toaster />
    </>
  )
}

export default WorkspaceLayout
