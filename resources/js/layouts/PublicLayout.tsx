import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { Fragment, useEffect, useLayoutEffect, type ReactNode } from 'react'
import { Head } from '@inertiajs/react'
import { Toaster } from '../components/Toaster'
import { LanguageSwitch } from '../components/LanguageSwitch'
import '../../styles/auth.css'

import type { PublicBranding } from '../lib/app'

// Theme changes land before the first paint in the browser (no light flash).
const useBeforePaint = typeof window === 'undefined' ? useEffect : useLayoutEffect
export type { PublicBranding } from '../lib/app'
/** Public frame; branding is supplied by the caller, never an industry default. */
export default function PublicLayout({
  children,
  branding,
  noIndex = false,
  inlineFeedback = false,
  preview,
}: {
  children: ReactNode
  branding?: PublicBranding
  noIndex?: boolean
  /** The page itself renders server feedback; keep only programmatic toasts. */
  inlineFeedback?: boolean
  /** Isolated theme specimen; no live navigation or page notifications. */
  preview?: { theme: string; density: string }
}) {
  // The branded (sign-in) frame follows the reader's system colour scheme;
  // the plain frame keeps CMS site themes on their light tokens.
  const theme = preview?.theme ?? (branding ? 'system' : 'light')
  const density = preview?.density
  useBeforePaint(() => {
    const workspace = document.body.classList.contains('ui-ws')
    const previous = document.documentElement.dataset.uiTheme
    const previousDensity = document.documentElement.dataset.uiDensity
    document.body.classList.remove('ui-ws')
    document.documentElement.dataset.uiTheme = theme
    if (density !== undefined) document.documentElement.dataset.uiDensity = density
    return () => {
      if (workspace) document.body.classList.add('ui-ws')
      if (density !== undefined) {
        if (previousDensity === undefined) delete document.documentElement.dataset.uiDensity
        else document.documentElement.dataset.uiDensity = previousDensity
      }
      if (previous === undefined) delete document.documentElement.dataset.uiTheme
      else document.documentElement.dataset.uiTheme = previous
    }
  }, [theme, density])
  if (preview) return <main className="ui-branding-sample">{children}</main>
  if (!branding)
    return (
      <div className="ui-public">
        {noIndex && (
          <Head>
            <meta name="robots" content="noindex, nofollow" />
          </Head>
        )}
        {children}
        <Toaster pageFeedback={!inlineFeedback} />
      </div>
    )
  const b = branding
  // On a tenant host the tenant leads; the product name stays in the footer.
  const identity = b.tenant?.name || b.name
  const home = routes.public.home.url()
  return (
    <div className="ui-auth">
      {noIndex && (
        <Head>
          <meta name="robots" content="noindex, nofollow" />
        </Head>
      )}
      <a className="ui-auth-skip" href="#auth-main">
        {t('core.skip_to_content')}
      </a>
      <aside className="ui-auth-brand" aria-labelledby="auth-brand-title" data-tenant={b.tenant ? '' : undefined}>
        <a className="ui-auth-wordmark" href={home} aria-label={t('core.name_home', { name: identity })}>
          {b.tenant?.logoUrl ? (
            <span className="ui-auth-logo">
              <img src={b.tenant.logoUrl} alt="" />
            </span>
          ) : (
            <img className="ui-auth-mark" src="/brand/identity/mark.svg" width={40} height={40} alt="" />
          )}
          <span>{identity}</span>
        </a>
        <div className="ui-auth-story">
          <p className="ui-auth-eyebrow">{b.eyebrow}</p>
          <h2 id="auth-brand-title">
            {b.headline.map((line, i) => (
              <Fragment key={i}>
                {i > 0 && <br />}
                {i === b.headline.length - 1 ? <span>{line}</span> : line}
              </Fragment>
            ))}
          </h2>
          <p className="ui-auth-story-copy">
            {b.intro.map((line, i) => (
              <Fragment key={i}>
                {i > 0 && <br />}
                {line}
              </Fragment>
            ))}
          </p>
        </div>
        <div className="ui-auth-art" aria-hidden="true" />
        <div className="ui-auth-brand-footer">
          <span>{b.name}</span>
          <span>{b.tagline}</span>
        </div>
      </aside>
      <div className="ui-auth-workspace">
        <header className="ui-auth-header">
          <a className="ui-auth-back" href={home}>
            <span aria-hidden="true">←</span>{' '}{t('core.back_to_home')}
          </a>
        </header>
        <main className="ui-auth-main" id="auth-main" tabIndex={-1}>
          {children}
        </main>
        <footer className="ui-auth-footer">
          <span>{identity}</span>
          <span>{b.footer}</span>
          <LanguageSwitch />
        </footer>
        <Toaster pageFeedback={!inlineFeedback} />
      </div>
    </div>
  )
}
