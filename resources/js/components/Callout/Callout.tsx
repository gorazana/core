import type { ReactNode, Ref } from 'react'
import { t } from '@core/lib/i18n'
import { Glyph } from '../Glyph'
import { AppLink, type AppLinkOptions } from '../AppLink'

export type CalloutTone = 'neutral' | 'info' | 'success' | 'warning' | 'danger' | 'brand'
export type CalloutVariant = 'soft' | 'outline' | 'banner' | 'compact'

export interface CalloutItem extends AppLinkOptions {
  label: string
  detail?: string
  href?: string
}

export interface CalloutAction extends AppLinkOptions {
  label: string
  href?: string
  onClick?: () => void
  glyph?: string
}

export interface CalloutProps {
  tone?: CalloutTone
  variant?: CalloutVariant
  title?: string
  message: ReactNode
  /** Role/glyph name; false omits the decorative icon. */
  icon?: string | false
  items?: CalloutItem[]
  /** Existing primary action. */
  action?: CalloutAction
  secondaryAction?: CalloutAction
  /** The caller owns visibility and may restore focus after dismissal. */
  onDismiss?: () => void
  dismissLabel?: string
  role?: 'status' | 'alert' | string
  className?: string
  children?: ReactNode
  ref?: Ref<HTMLDivElement>
  tabIndex?: -1
  titleId?: string
  messageId?: string
  'aria-labelledby'?: string
  'aria-describedby'?: string
  'aria-label'?: string
}

const icons: Record<CalloutTone, string> = {
  neutral: 'info', info: 'info', success: 'check-circle',
  warning: 'alert', danger: 'ban', brand: 'overview',
}

function Action({ action, primary }: { action: CalloutAction; primary: boolean }) {
  const content = <>{action.glyph && <Glyph name={action.glyph} />}{action.label}</>
  return action.href ? (
    <AppLink className="ui-button ui-callout-action" data-size="small" data-emphasis={primary ? 'solid' : 'ghost'}
      href={action.href} download={action.download} reload={action.reload} onClick={action.onClick}>{content}</AppLink>
  ) : (
    <button type="button" className="ui-button ui-callout-action" data-size="small" data-emphasis={primary ? 'solid' : 'ghost'} onClick={action.onClick}>{content}</button>
  )
}

/** Shared Highlight: a heading, full-width message, and optional follow-up. */
export function Callout({
  tone = 'info', variant = 'soft', title, message, icon, items,
  action, secondaryAction, onDismiss, dismissLabel, role, className,
  children, ref, tabIndex, titleId, messageId, ...aria
}: CalloutProps) {
  const glyph = icon === false ? null : <Glyph name={icon || icons[tone]} className="ui-callout-icon" />
  const messageContent = <>{!title && glyph}{message}</>
  const text = typeof message === 'string' || typeof message === 'number'
    ? <p id={messageId} className="ui-callout-text">{messageContent}</p>
    : <div id={messageId} className="ui-callout-text">{messageContent}</div>

  const dismiss = onDismiss && <button type="button" className="ui-button ui-callout-dismiss" data-size="small" data-emphasis="ghost"
    aria-label={dismissLabel ?? t('core.dismiss_highlight')} data-tip={dismissLabel ?? t('core.dismiss_highlight')} onClick={onDismiss}><Glyph name="close" /></button>

  return (
    <div className={className ? `ui-alert ui-callout ${className}` : 'ui-alert ui-callout'}
      data-tone={tone} data-variant={variant} role={role ?? (tone === 'danger' ? 'alert' : 'status')}
      ref={ref} tabIndex={tabIndex} {...aria}>
      <div className="ui-callout-body">
        <div className="ui-callout-heading">
          {title ? <p id={titleId} className="ui-callout-title">{glyph}{title}</p> : text}
          {variant !== 'compact' && dismiss}
        </div>
        {title && message != null && text}
        {variant === 'compact' && dismiss}
        {children}
        {!!items?.length && (
          <ul className="ui-callout-items">
            {items.map((item, idx) => (
              <li key={idx}>
                {item.href ? <AppLink href={item.href} download={item.download} reload={item.reload}>{item.label}</AppLink> : <strong>{item.label}</strong>}
                {item.detail && <span>{item.detail}</span>}
              </li>
            ))}
          </ul>
        )}
      </div>
      {(action || secondaryAction) && <div className="ui-callout-actions">
        {action && <Action action={action} primary />}
        {secondaryAction && <Action action={secondaryAction} primary={false} />}
      </div>}
    </div>
  )
}

/** Compact general validation message that the owning form may focus. */
export function FormFeedback({ message, ref }: { message: string; ref?: import('react').Ref<HTMLDivElement> }) {
  return <Callout tone="danger" message={message} tabIndex={-1} ref={ref} />
}

/** A compact status or field-level refusal, for a repeated row (e.g. uploads). */
export function InlineFeedback({error=false,variant='default',as:Element='p',className,...props}: import('react').ComponentPropsWithRef<'p'> & {
  error?:boolean; variant?:'default'|'field'; as?:'p'|'span'
}) {
  const base=error?(variant==='field'?'ui-field-error':'ui-error'):'ui-help'
  return <Element {...props} role={error?'alert':undefined} className={[base,className].filter(Boolean).join(' ')}/>
}

/** Compact authentication feedback keeps its focus target and single
 * announcement inside the authentication form. */
export function AuthFeedback({tone = 'danger', className, role = 'alert', ...props}: import('react').ComponentPropsWithRef<'p'> & {tone?:string}) {
  return <p {...props} className={['ui-auth-feedback',className].filter(Boolean).join(' ')} data-tone={tone} role={role} />
}
