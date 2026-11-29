import type { ReactNode, MouseEvent, ButtonHTMLAttributes, Ref } from 'react'
import { Link } from '@inertiajs/react'
import { Glyph } from '../Glyph'
import { inertiaHref } from '../../lib/navigation'

export interface ButtonProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, 'onClick'> {
  /** Existing compact pin and launcher move controls share their canonical styles. */
  ref?: Ref<HTMLButtonElement>
  variant?: 'standard' | 'pin' | 'move' | 'tab' | 'reveal' | 'text' | 'menu' | 'bulk' | 'icon' | 'choice' | 'navigation'
  'data-ui-guide'?: string
  'data-tip'?: string
  'data-tip-align'?: string
  label?: string
  href?: string
  /** Same-page editor links retain their page state and connected opener. */
  preserveState?: boolean
  preserveScroll?: boolean
  type?: 'button' | 'submit' | 'reset'
  form?: string
  emphasis?: 'primary' | 'secondary' | 'subtle' | string
  intent?: 'brand' | 'danger' | 'warning' | 'neutral' | string
  size?: 'small' | 'large' | string
  glyph?: string
  busy?: string
  isBusy?: boolean
  ariaLabel?: string
  disabled?: boolean
  onClick?: (e: MouseEvent<Element>) => void
  className?: string
  children?: ReactNode
  download?: boolean | string
  /** Opt out of Inertia: the link loads a whole new document (a file opened
   * in place, a host behind the same origin). */
  reload?: boolean
  target?: string
}

export function Button({
  'data-ui-guide': guideAnchor,
  label,
  href,
  preserveState,
  preserveScroll,
  type = 'button',
  form,
  emphasis,
  intent,
  size,
  glyph,
  busy,
  isBusy,
  ariaLabel,
  disabled,
  onClick,
  className,
  children,
  download,
  reload,
  target,
  variant = 'standard',
  ref,
  ...native
}: ButtonProps) {
  const content = (
    <>
      {/* UI-LOAD-01: a busy button shows the shared spinner in place of its glyph. */}
      {isBusy && !href ? <span className="ui-spinner" aria-hidden="true" /> : glyph && <Glyph name={glyph} />}
      {children ?? (
        href ? (
          label
        ) : (
          <span data-submit-label>{isBusy && busy ? busy : label}</span>
        )
      )}
    </>
  )

  const base = variant === 'pin' ? 'ui-pin-button' : variant === 'tab' ? 'ui-settings-tab' : variant === 'move' ? 'ui-launcher-move' : variant === 'reveal' ? 'ui-auth-reveal' : variant === 'text' ? 'ui-text-button' : variant === 'menu' ? 'ui-menu-item' : variant === 'bulk' ? 'ui-bulkbar-action' : variant === 'icon' ? 'ui-icon-action' : variant === 'choice' ? 'ui-choice-button' : variant === 'navigation' ? 'ui-navigation-choice' : 'ui-button'
  const classNames = [base, className].filter(Boolean).join(' ')
  // HELPTIP-01: an icon-only button shows its accessible name as a tooltip.
  const tip = glyph && !label && children === undefined ? ariaLabel : undefined

  if (href) {
    // UX1: every same-origin page ("/…", "?…", "#…") is an Inertia visit;
    // downloads, new windows and other origins or schemes stay native.
    const internal = inertiaHref(href, { download, target, reload })
    if (internal !== null) {
      return (
        <Link
          data-ui-guide={guideAnchor}
          className={classNames}
          data-emphasis={emphasis}
          data-intent={intent}
          data-size={size}
          href={internal}
          preserveState={preserveState}
          preserveScroll={preserveScroll}
          aria-label={ariaLabel}
          data-tip={tip}
          onClick={onClick}
        >
          {content}
        </Link>
      )
    }
    return (
      <a
        data-ui-guide={guideAnchor}
        className={classNames}
        data-emphasis={emphasis}
        data-intent={intent}
        data-size={size}
        href={href}
        aria-label={ariaLabel}
        data-tip={tip}
        download={download}
        target={target}
        onClick={onClick}
      >
        {content}
      </a>
    )
  }

  return (
    <button
      {...native}
      ref={ref}
      data-ui-guide={guideAnchor}
      className={classNames}
      data-emphasis={emphasis}
      data-intent={intent}
      data-size={size}
      type={type}
      form={form}
      data-busy-label={busy}
      aria-label={ariaLabel ?? native['aria-label']}
      data-tip={tip ?? native['data-tip']}
      aria-busy={isBusy || native['aria-busy'] || undefined}
      aria-disabled={disabled || isBusy ? true : native['aria-disabled']}
      disabled={disabled}
      onClick={onClick}
    >
      {content}
    </button>
  )
}
