import { createElement, type ComponentPropsWithRef, type ReactNode } from 'react'
import { Glyph } from '../Glyph'

export interface PanelProps extends ComponentPropsWithRef<'section'> {
  /** The shared surface, including the workspace rail and status variants. */
  variant?: 'standard' | 'rail' | 'status' | 'inset' | 'preview' | 'role' | 'content' | 'menu'
  as?: 'section' | 'article' | 'div' | 'aside'
}

/** A token-driven content surface. The caller owns its domain content and
 * accessible name; the shared component owns the surface and semantics. */
export function Panel({ variant = 'standard', as: Element = 'section', className, ...props }: PanelProps) {
  const base = variant === 'rail' ? 'ui-ws-card' : variant === 'status' ? 'ui-status-card' : variant === 'inset' ? 'ui-panel-inset' : variant === 'preview' ? 'ui-branding-sample-panel' : variant === 'role' ? 'ui-role-card' : variant === 'content' ? 'ui-panel-content' : variant === 'menu' ? 'ui-menu-panel' : 'ui-panel'
  return createElement(Element, {...props, className:[base, className].filter(Boolean).join(' ')})
}

export interface PanelHeaderProps {
  title: ReactNode
  titleId?: string
  description?: ReactNode
  glyph?: string
  actions?: ReactNode
  level?: 2 | 3
  variant?: 'standard' | 'rail'
  focusable?: boolean
}
export function PanelHeader({ title, titleId, description, glyph, actions, level = 2, variant = 'standard', focusable }: PanelHeaderProps) {
  const Heading = level === 3 ? 'h3' : 'h2'
  return <header className={variant === 'rail' ? 'ui-ws-card-head' : 'ui-panel-header'}>
    <div><Heading id={titleId} tabIndex={focusable ? -1 : undefined}>{glyph && <Glyph name={glyph} />}{title}</Heading>
      {description !== undefined && <p>{description}</p>}</div>
    {actions}
  </header>
}

export function PanelText({ variant = 'copy', children }: { variant?: 'copy' | 'subtitle' | 'rail-note'; children: ReactNode }) {
  return <p className={variant === 'rail-note' ? 'ui-ws-card-note' : variant === 'subtitle' ? 'ui-panel-subtitle' : 'ui-panel-copy'}>{children}</p>
}

/** A form is itself the panel, so native submission and field ownership remain intact. */
export function PanelForm({className,variant='standard',...props}:ComponentPropsWithRef<'form'> & {variant?: 'standard' | 'menu'}) {
  return <form {...props} className={[variant==='menu'?'ui-menu-panel':'ui-panel',className].filter(Boolean).join(' ')}/>
}

/** A record panel with a named section and the canonical panel heading. */
export function RecordPanel({id,title,hint,children}:{id:string;title:string;hint?:string;children:ReactNode}) {
  return <Panel className="ui-record-section" aria-labelledby={id}>
    <PanelHeader titleId={id} title={title} description={hint}/>{children}
  </Panel>
}
