import type { ReactNode, Ref } from 'react'
import { Glyph } from '../Glyph'
import { Button } from '../Button'

/** A filter disclosure containing either its own form or grouped fields
 * that submit the owning register query form. */
export function FilterMenu({label,form,applyLabel,children,className,ref,showLabel=false,count,countLabel,heading=true,align='end'}:{
  label:string;form?:string;applyLabel?:string;children:ReactNode;className?:string;ref?:Ref<HTMLDetailsElement>;
  showLabel?:boolean;count?:number;countLabel?:string;heading?:boolean;align?:'start'|'end'
}) {
  return <details className="ui-toolbar-menu ui-menu" data-ws-menu ref={ref}>
    <summary className={showLabel?'ui-toolbar-button':'ui-toolbar-button ui-toolbar-icon'} aria-label={showLabel?undefined:label} data-tip={label} data-active={count?'':undefined}>
      <Glyph name="filter"/>{showLabel&&label}
      {Boolean(count)&&<span className="ui-toolbar-count">{countLabel&&<span className="ui-sr-only">{countLabel} </span>}{count}</span>}
    </summary>
    <div className={['ui-menu-panel',align==='end'?'ui-menu-panel-end':undefined,className].filter(Boolean).join(' ')}>
      {heading&&<p className="ui-menu-title">{label}</p>}
      {children}
      {applyLabel&&<div className="ui-menu-actions"><Button emphasis="solid" type="submit" form={form}>{applyLabel}</Button></div>}
    </div>
  </details>
}
