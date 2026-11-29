import { createElement, type ComponentPropsWithRef } from 'react'

/** Shared filter/action strip for a register with fields other than free-text search. */
export function ToolbarGroup({className,as='div',...props}:ComponentPropsWithRef<'div'> & {as?:'div'|'nav'|'section'}) {
  return createElement(as,{...props,className:['ui-toolbar',className].filter(Boolean).join(' ')})
}
/** The native GET/action form remains the submit owner for its controls. */
export function ToolbarForm({className,...props}:ComponentPropsWithRef<'form'>) {
  return <form {...props} className={['ui-toolbar',className].filter(Boolean).join(' ')}/>
}
export function ToolbarSummary({children,...props}:ComponentPropsWithRef<'p'>) {
  return <p {...props} className="ui-toolbar-summary" role="status">{children}</p>
}
