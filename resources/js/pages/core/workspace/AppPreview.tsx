import { Panel, PanelHeader, PanelText } from '@core/components/Panel'
import { RecordList } from '@core/components/RecordList'
import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { Link, usePage } from '@inertiajs/react'
import { Glyph } from '@core/components/Glyph'
import { Button } from '@core/components/Button'
import { Badge } from '@core/components/Badge'
import { PageHeader } from '@core/components/PageHeader'
import { iconUrl } from '@core/lib/format'
import type { PageProps, SharedProps } from '@core/types/page'
import type { WorkspaceAppPreviewProps } from '@core/types/generated'
import { submitWithInertia } from '@core/lib/navigation'

export default function AppPreview({
  app,
  related = [],
}: PageProps<WorkspaceAppPreviewProps>) {
  const page = usePage<SharedProps>()
  const { shell, csrf_token } = page.props

  const isPinned = Boolean(shell?.pinned?.some((p) => p.key === app.key))

  return (
    <div className="ui-ws-page">
      <PageHeader titleId="app-title" glyph={app.icon || 'workspace'} tone={app.tone || 'stone'}
        title={app.name} kicker={app.group}
        help={app.description ? { title: app.name, body: app.description } : undefined}
        actions={<>
            <form
              className="ui-pin-form"
              method="post" onSubmit={submitWithInertia}
              action={routes.workspace.pins.store.url()}
            >
              <input type="hidden" name="_token" value={csrf_token} />
              <input type="hidden" name="app" value={app.key} />
              <input
                type="hidden"
                name="return"
                value={routes.workspace.app.show.url({ key: app.key })}
              />
              <input
                type="hidden"
                name="action"
                value={isPinned ? 'unpin' : 'pin'}
              />
              <Button
                variant="pin"
                type="submit"
                aria-pressed={isPinned}
                aria-label={
                  `${isPinned ? t('core.unpin') : t('core.pin_to_sidebar')}: ${app.name}`
                }
                title={isPinned ? t('core.unpin_from_sidebar') : t('core.pin_to_sidebar')}
              >
                <Glyph name={isPinned ? 'unpin' : 'pin'} />
                <span>{isPinned ? t('core.unpin') : t('core.pin_to_sidebar')}</span>
              </Button>
            </form>
            <Button href={routes.workspace.home.url()} label={t('core.back_to_home')} emphasis="ghost" />
        </>} />

      <div className="ui-ws-columns">
        <Panel aria-labelledby="scope-title">
          <PanelHeader titleId="scope-title" title={t('core.what_this_workspace_will_cover')}
            description={t('core.this_workspace_is_reserved_in_your')} actions={<Badge label={t('core.being_prepared')} tone="warning" />} />
          {app.highlights && app.highlights.length > 0 && (
            <RecordList className="ui-checklist" rows={app.highlights} rowKey={item => item} renderRow={item => item} />
          )}
        </Panel>

        <Panel aria-labelledby="ready-title">
          <PanelHeader titleId="ready-title" title={t('core.until_its_ready')} />
          <PanelText>
            {t('core.no_tenant_data_is_stored_or')}
          </PanelText>
          {related.length > 0 && (
            <>
              <PanelText variant="subtitle">{t('core.also_in')}{' '}{app.group}</PanelText>
              <RecordList className="ui-related" rows={related} rowKey={rel => rel.key} renderRow={rel => (
                    <Link href={rel.url}>
                      <span
                        className="ui-ws-pin-art"
                        data-tone={rel.tone || 'stone'}
                      >
                        <img
                          src={iconUrl(rel.icon || 'workspace')}
                          width={24}
                          height={24}
                          alt=""
                        />
                      </span>
                      {rel.name}
                    </Link>
              )} />
            </>
          )}
        </Panel>
      </div>
    </div>
  )
}
