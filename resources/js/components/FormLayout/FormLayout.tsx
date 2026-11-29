import type { ComponentPropsWithRef, ReactNode } from 'react'

/** Full-width settings or multi-panel form with a shared vertical rhythm. */
export function FormStack({className, ...props}: ComponentPropsWithRef<'form'>) {
  return <form {...props} className={['ui-form-stack',className].filter(Boolean).join(' ')} />
}

/** Compact wrapping field row; its hint spans the row below the controls. */
export function FormRow({children,hint}: {children:ReactNode;hint?:ReactNode}) {
  return <div className="ui-form-row">{children}{hint && <p className="ui-help ui-form-row-help">{hint}</p>}</div>
}

export function FormActions({children,align='start'}:{children:ReactNode;align?:'start'|'end'}) {
  return <div className="ui-form-actions" data-align={align}>{children}</div>
}
