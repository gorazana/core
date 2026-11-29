import type { ComponentPropsWithRef, ReactNode } from 'react'
import { Glyph } from '../Glyph'

/** Shared section within an existing Drawer; never creates another dialog. */
export function DrawerSection({className,...props}:ComponentPropsWithRef<'section'>) {
  return <section {...props} className={['ui-drawer-section',className].filter(Boolean).join(' ')}/>
}
export function DrawerSectionHeader({title,titleId,glyph,description,help,actions}:{title:ReactNode;titleId?:string;glyph?:string;description?:ReactNode;help?:ReactNode;actions?:ReactNode}) {
  return <div className="ui-drawer-section-head">
    {glyph&&<Glyph name={glyph}/>}
    <div>
      {help?<div className="ui-data-title-line"><h3 id={titleId}>{title}</h3>{help}</div>:<h3 id={titleId}>{title}</h3>}
      {description!==undefined&&<p>{description}</p>}
    </div>
    {actions}
  </div>
}
export function DrawerActions({children,start=false}:{children:ReactNode;start?:boolean}) {
  return <div className={start?'ui-drawer-foot-start':'ui-drawer-foot'}>{children}</div>
}

/** A fieldset is a drawer section when its controls share a legend. */
export function DrawerFieldset({className,...props}:ComponentPropsWithRef<'fieldset'>) {
  return <fieldset {...props} className={['ui-drawer-section ui-fieldset',className].filter(Boolean).join(' ')}/>
}
