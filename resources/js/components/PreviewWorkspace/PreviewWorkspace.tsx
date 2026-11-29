import type { ReactNode } from 'react'
import { Panel } from '../Panel'

/** A self-contained token specimen, not a second live workspace shell. */
export function PreviewWorkspace({brand,label,links,children}:{brand:string;label:string;links:readonly {href:string;label:string}[];children:ReactNode}) {
  return <>
    <header className="ui-branding-sample-chrome"><strong>{brand}</strong><span>{label}</span></header>
    <div className="ui-branding-sample-workspace">
      <aside className="ui-branding-sample-sidebar">
        <nav aria-label={label}>{links.map(link=><a key={link.href} href={link.href}>{link.label}</a>)}</nav>
      </aside>
      <Panel variant="preview">{children}</Panel>
    </div>
  </>
}
