import { Panel, PanelHeader } from '@core/components/Panel'
import { RecordList } from '@core/components/RecordList'
import { useEffect } from 'react'
import { t } from '@core/lib/i18n'
import { PageHeader } from '@core/components/PageHeader'
import { Button } from '@core/components/Button'
import { EmptyState } from '@core/components/EmptyState'
import { ChecklistCard, useHelp } from '@core/components/Help'
import { HelpSearch } from '@core/components/Help/HelpSearch'
import { HelpProgressError } from '@core/components/Help/ChecklistCard'

export default function Help() {
  const help = useHelp()
  const refresh = help?.refresh
  useEffect(() => { void refresh?.() }, [refresh])
  return <div className="ui-ws-page">
    <PageHeader glyph="help" title={t('core.help_and_support')} description={t('core.help_centre_description')} />
    <div className="ui-help-centre">
      <ChecklistCard />
      <Panel className="ui-help-library" aria-labelledby="help-guides-title">
        <PanelHeader titleId="help-guides-title" title={t('core.help_all_guides')} />
        <HelpProgressError />
        {help?.data && help.data.guides.length === 0 && <EmptyState icon="help" title={t('core.help_no_guides')} />}
        <RecordList className="ui-help-results" rows={help?.data?.guides ?? []} rowKey={guide => guide.key}
          renderRow={guide => <Button label={guide.title} disabled={help?.busy} onClick={() => { void help?.start(guide.key) }} />} />
      </Panel>
      <HelpSearch />
    </div>
  </div>
}
