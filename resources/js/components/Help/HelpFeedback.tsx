import { useEffect, useState } from 'react'
import { t } from '@core/lib/i18n'
import { Button } from '../Button'
import { Callout } from '../Callout'
import { useHelp } from './HelpProvider'

export function HelpFeedback({ article, initial }: { article: string; initial?: boolean | null }) {
  const help = useHelp()
  const [saved, setSaved] = useState<boolean | null | undefined>(initial)
  const [retryValue, setRetryValue] = useState<boolean | null>(null)
  useEffect(() => { setSaved(initial); setRetryValue(null) }, [article, initial])
  // PERF-F10c: checklist data read before this article mounted can predate
  // its server-rendered `initial`; only a later read (or a save) overrides it.
  const [mountData] = useState(() => help?.data)
  const fresh = help?.data !== mountData ? help?.data : null
  const progress = fresh?.progress.find(item => item.kind === 'article' && item.key === article)
  const feedback = progress ? progress.feedback : saved
  const submit = (value: boolean) => {
    void help?.save({ kind: 'article', key: article, state: 'read', step: '', feedback: value }).then(result => {
      if (result) { setSaved(result.feedback); setRetryValue(null) } else setRetryValue(value)
    })
  }
  return <>
    <fieldset className="ui-help-feedback" disabled={!help || help.busy}><legend>{t('core.help_feedback')}</legend>{[true, false].map(value => <button className="ui-button" key={String(value)} type="button" aria-pressed={feedback === value} onClick={() => submit(value)}>{t(value ? 'core.help_yes' : 'core.help_no')}</button>)}</fieldset>
    {typeof feedback === 'boolean' && <p role="status">{t('core.help_feedback_saved')}</p>}
    {retryValue !== null && <div><Callout role="alert" tone="warning" message={t('core.help_save_error')} /><Button label={t('core.help_retry_progress')} disabled={help?.busy} onClick={() => submit(retryValue)} /></div>}
  </>
}
