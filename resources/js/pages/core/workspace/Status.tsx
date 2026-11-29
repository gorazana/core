import { Panel } from '@core/components/Panel'
import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { getServerRoute } from '@core/lib/server_routes'
import { createElement, useEffect, useState, type ReactNode } from 'react'
import { Head, usePage } from '@inertiajs/react'
import { HELP_CENTRE_HREF, HelpLink, useHelp } from '@core/components/Help'
import { Button } from '@core/components/Button'
import { PageHeader } from '@core/components/PageHeader'
import { iconUrl } from '@core/lib/format'
import { usePublicBranding } from '@core/lib/app'
import PublicLayout from '@core/layouts/PublicLayout'
import WorkspaceLayout from '@core/layouts/WorkspaceLayout'
import type { PageProps, SharedProps } from '@core/types/page'

export interface StatusContent {
  kicker?: string
  heading?: string
  body?: string
}

export interface StatusPageProps {
  status?: StatusContent
  code?: number
  /** The controller's own message, shown when the code has no sentence. */
  detail?: string
  /** A same-origin page to return to, such as the form that expired. */
  back?: string
  retry?: string
  reference_id?: string
}

const known = [403, 405, 408, 419, 429, 500, 503, 504]

/** The core status and error page (403, 404, 405, 419, 429, 500, 503). */
export default function Status({ status, code, detail, back, retry, reference_id, shell }: PageProps<StatusPageProps>) {
  const help = useHelp()
  const refresh = help?.refresh
  const watch = help?.watch
  // Only a snapshot read for this status page may name an article: a cached
  // snapshot from an earlier page can predate a permission or module change.
  const [fresh, setFresh] = useState(false)
  useEffect(() => {
    let current = true
    const release = shell ? watch?.() : undefined
    setFresh(false)
    if (shell) void refresh?.().then(value => { if (current) setFresh(!!value) })
    return () => { current = false; release?.() }
  }, [shell, refresh, watch])
  const article = fresh && !help?.loading && !help?.unavailable ? help?.data?.articles?.find(key => ['access.profile', 'access.mfa', 'health.review'].includes(key)) : undefined
  const defaults = (): StatusContent => {
    if (code === 404) {
      return {
        kicker: t('core.not_found'),
        heading: t('core.we_couldnt_find_that_page'),
        body: t('core.it_may_have_been_renamed_or'),
      }
    }
    if (code && known.includes(code)) {
      return {
        kicker: t(`core.error_title_${code}`),
        heading: t(`core.error_heading_${code}`),
        body: t(`core.error_body_${code}`),
      }
    }
    if (code && code >= 400) {
      return { kicker: t('core.error_code', { code }), heading: t('core.error_title'), body: detail || t('core.error_request') }
    }
    return {
      kicker: t('core.notice'),
      heading: t('core.everything_looks_good'),
      body: t('core.status_nothing_to_show'),
    }
  }

  const current = status ?? defaults()
  const signedIn = Boolean(shell)
  const home = signedIn ? (shell?.canViewHome ? routes.workspace.home.url() : getServerRoute('auth.account')?.url({})) : routes.public.home.url()
  const login = getServerRoute('auth.login')

  return (
    <div className="ui-ws-page ui-status-page">
      <Panel variant="status" aria-labelledby="status-title" data-code={code || undefined}>
        <img className="ui-status-art" src={iconUrl(code === 404 ? 'search' : 'lock')} width={72} height={72} alt="" />
        <PageHeader titleId="status-title" title={current.heading ?? ''} kicker={current.kicker} description={current.body}
          actions={<nav className="ui-status-actions" aria-label={t('core.error_actions')}>
          {retry && <Button href={retry} label={t('core.error_retry')} emphasis="solid" />}
          {back ? (
            <Button href={back} label={t('core.return_to_page')} emphasis={retry ? 'secondary' : 'solid'} />
          ) : null}
          {home ? (
            <Button href={home} label={signedIn && !shell?.canViewHome ? t('core.go_to_your_account') : t('core.go_home')} emphasis={retry ? 'secondary' : 'solid'} />
          ) : null}
          {signedIn && shell?.search && <Button href={shell.search.url} label={t('core.search')} emphasis="secondary" glyph="search" />}
          {signedIn ? (
            article ? <HelpLink article={article} authorizedOnly>{t('core.get_help')}</HelpLink> : <Button href={HELP_CENTRE_HREF} label={t('core.get_help')} emphasis="ghost" />
          ) : (
            <><Button href={HELP_CENTRE_HREF} label={t('core.get_help')} emphasis="ghost" />{code !== 404 && login && <Button href={login.url({})} label={t('core.sign_in')} emphasis="ghost" />}</>
          )}
        </nav>} />
        {reference_id && <p>{t('core.error_reference', { id: reference_id })}</p>}
      </Panel>
    </div>
  )
}

/** Signed-in people keep the workspace shell; everyone else gets the public frame. */
function StatusFrame({ children }: { children: ReactNode }) {
  const { shell, title } = usePage<SharedProps>().props
  const branding = usePublicBranding()
  if (shell) return createElement(WorkspaceLayout, null, children)
  return (
    <PublicLayout branding={branding} noIndex>
      <Head title={title} />
      {children}
    </PublicLayout>
  )
}

Status.layout = (page: ReactNode) => <StatusFrame>{page}</StatusFrame>
