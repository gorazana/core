import { useEffect, useId } from 'react'
import { t } from '@core/lib/i18n'
import routes from '@core/routes.generated'
import { Button } from '../Button'
import { Callout } from '../Callout'
import { EmptyState } from '../EmptyState'
import { Glyph } from '../Glyph'
import { Skeleton } from '../Skeleton'
import { useHelp } from './HelpProvider'

export function HelpProgressError() {
  const help = useHelp()
  return help?.progressError ? <div><Callout role="alert" tone="warning" message={t(help.exitNotice === 'dismissed' ? 'core.help_dismiss_unsaved' : help.exitNotice === 'paused' ? 'core.help_pause_unsaved' : 'core.help_save_error')} /><Button label={t('core.help_retry_progress')} onClick={help.retry} disabled={help.busy} /></div> : null
}
export function HelpUnavailable({ retry, centre = false }: { retry: () => void; centre?: boolean }) {
  return <div><Callout role="alert" tone="warning" message={t('core.help_unavailable')} /><div className="ui-help-actions"><Button label={t('core.help_retry')} onClick={retry} />{centre && <Button href={routes.workspace.help.index.url()} label={t('core.help_open_centre')} emphasis="ghost" />}</div></div>
}
export function ChecklistCard({ home = false }: { home?: boolean }) {
  const help = useHelp()
  const title = useId()
  // PERF-F10c: a Home card shows the checklist, so it watches it: read when
  // missing or stale, reloaded on navigation only while mounted.
  const watch = help?.watch
  useEffect(() => home ? watch?.() : undefined, [home, watch])
  if (!help) return null
  const { data, loading, unavailable } = help
  const tasks = data?.tasks ?? []
  const hidden = tasks.length > 0 && tasks.every(task => data?.progress.some(item => item.kind === 'task' && item.key === task.key && item.state === 'dismissed'))
  if (home && hidden) return null
  const done = tasks.filter(task => task.done && !task.error).length
  return <section className="ui-panel ui-checklist-card" aria-labelledby={title} aria-busy={loading || help.busy}>
    <header className="ui-panel-header"><h2 id={title}>{t('core.help_get_started')}</h2>
      {tasks.length > 0 && <p>{t('core.help_completed_count', { done, total: tasks.length })}</p>}
    </header>
    <HelpProgressError />
    {loading && !data && <Skeleton rows={4} label={t('core.help_loading')} />}
    {unavailable && <HelpUnavailable retry={() => { void help.refresh() }} centre={home} />}
    {data && tasks.length === 0 && <EmptyState icon="help" title={t('core.help_no_tasks')} />}
    {hidden ? <Button label={t('core.help_restore_checklist')} emphasis="ghost" disabled={help.busy} onClick={() => help.hideChecklist(false)} /> : tasks.length > 0 && <>
      <progress className="ui-help-progress" aria-label={t('core.help_checklist_progress')} value={done} max={tasks.length} />
      <ol className="ui-steps">{tasks.map((task, index) => <li className="ui-step" key={task.key} data-ui-task={task.key} data-done={task.done && !task.error ? 'true' : undefined}>
        <span className="ui-step-mark" aria-hidden="true">{task.done && !task.error ? <Glyph name="check" /> : index + 1}</span>
        <div className="ui-step-text ui-help-task"><h3 className="ui-step-label" tabIndex={-1}>{task.title}</h3><p>{task.body}</p>
          <p className="ui-help-task-state">{task.error ? t('core.help_check_unavailable') : t(task.done ? 'core.help_task_done' : 'core.help_task_pending')}</p>
          {(!task.done || !!task.error) && <div className="ui-help-actions">
            <Button href={task.href} label={t('core.help_start_task')} size="small" />
            {task.guide && <Button label={t('core.help_show_me')} size="small" emphasis="ghost" disabled={help.busy} onClick={() => { void help.start(task.guide) }} />}
          </div>}
        </div>
      </li>)}</ol>
      <Button label={t('core.help_hide_checklist')} emphasis="ghost" disabled={help.busy} onClick={() => help.hideChecklist(true)} />
    </>}
  </section>
}
