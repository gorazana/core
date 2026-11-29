import { useEffect, useId, useRef, useState } from 'react'
import { t } from '@core/lib/i18n'
import { Button } from '../Button'
import { Callout } from '../Callout'

export interface OneTimeSecretProps {
  /** The generated value, present on this one render only. */
  value: string
  /** The account it belongs to, named so the reader shares it with the right person. */
  name?: string
  email?: string
  /** Defaults to "Temporary password — shown once". */
  title?: string
  /** Defaults to the temporary-password sharing advice. */
  help?: string
  className?: string
}

/**
 * Shows a generated credential once (PWD-01): the value in a monospace field
 * the reader can select, a copy button and the "shown once" warning. The page
 * never stores it; it disappears on the next visit.
 */
export function OneTimeSecret({ value, name, email, title, help, className }: OneTimeSecretProps) {
  const id = useId()
  const region = useRef<HTMLDivElement>(null)
  // The reveal usually follows a redirect that preserves scroll: bring it into
  // view and move focus to it so keyboard and screen-reader users find it.
  useEffect(() => {
    const el = region.current
    if (!el) return
    el.focus({ preventScroll: true })
    el.scrollIntoView?.({ block: 'nearest' })
  }, [value])
  const [copied, setCopied] = useState<'idle' | 'copied' | 'failed'>('idle')
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value)
      setCopied('copied')
    } catch {
      setCopied('failed')
    }
  }
  const account = [name, email].filter(Boolean).join(' · ')
  return (
    <Callout tone="warning" icon="lock" role="region" ref={region} tabIndex={-1}
      className={className ? `ui-one-time ${className}` : 'ui-one-time'}
      title={title ?? t('core.temporary_password_shown_once')} titleId={`${id}-title`}
      message={account || null} aria-labelledby={`${id}-title`} aria-describedby={`${id}-help`}>
        <div className="ui-one-time-value">
          <span className="ui-sr-only">{t('core.temporary_password')}: </span>
          <code className="ui-secret" id={`${id}-value`} data-one-time-secret="">
            {value}
          </code>
          <Button
            size="small"
            glyph={copied === 'copied' ? 'check' : undefined}
            label={copied === 'copied' ? t('core.copied') : t('core.copy')}
            ariaLabel={copied === 'copied' ? undefined : t('core.copy_temporary_password')}
            onClick={copy}
          />
        </div>
        <p className="ui-callout-text" id={`${id}-help`}>
          {help ?? t('core.temporary_password_help')}
        </p>
        <p className="ui-callout-text" role="status">
          {copied === 'copied' ? t('core.copied') : copied === 'failed' ? t('core.copy_failed') : ''}
        </p>
    </Callout>
  )
}
