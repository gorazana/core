import { t } from '@core/lib/i18n'
import { PageHeader } from '@core/components/PageHeader'
import { HelpSearch } from '@core/components/Help'
import type { WorkspaceHelpProps } from '@core/types/generated'
import type { PageProps } from '@core/types/page'

/** The server filters these content items for the current actor on each GET. */
export default function Help({ items }: PageProps<WorkspaceHelpProps>) {
  return <div className="ui-ws-page">
    <PageHeader glyph="help" title={t('core.help_and_support')} description={t('core.help_centre_description')} />
    <div className="ui-help-centre"><HelpSearch items={items ?? []} /></div>
  </div>
}
