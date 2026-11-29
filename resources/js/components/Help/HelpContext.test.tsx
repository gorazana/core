import React from 'react'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { EmptyState } from '../EmptyState'
import { HelpTip } from '../HelpTip'
import { HelpLink, HelpProvider } from './index'
import { HelpFeedback } from './HelpFeedback'
vi.mock('@inertiajs/react', async original => ({ ...(await original<typeof import('@inertiajs/react')>()), Link: ({children, href, ...props}: React.AnchorHTMLAttributes<HTMLAnchorElement>) => <a href={href} {...props}>{children}</a> }))
const response = (data: unknown, status = 200) => Promise.resolve(new Response(JSON.stringify(data), {status}))
afterEach(() => {vi.unstubAllGlobals(); vi.restoreAllMocks()})
it('keeps external links and normal Help fallback without a provider, hiding guarded content', () => {
 render(<><EmptyState title="Empty" help={{href:'https://example.test/guide',label:'External guide'}} /><HelpLink article="access.profile">Profile fallback</HelpLink><EmptyState title="Restricted" help={{href:'/help/access.invite',label:'Private invitation'}} /></>)
 expect(screen.getByRole('link',{name:'External guide'})).toHaveAttribute('href','https://example.test/guide')
 expect(screen.getByRole('link',{name:'Profile fallback'})).toHaveAttribute('href','/help/access.profile')
 expect(screen.queryByRole('link',{name:'Private invitation'})).not.toBeInTheDocument()
})
it('reveals only server-authorized contextual keys after loading, including HelpTip', async () => {
 let resolve!: (response: Response) => void
 vi.stubGlobal('fetch',vi.fn(() => new Promise<Response>(done => {resolve=done})))
 render(<HelpProvider scope="member"><EmptyState title="Allowed" help={{href:'/help/access.profile',label:'Profile'}} /><EmptyState title="Denied" help={{href:'/help/access.invite',label:'Invite'}} /><HelpTip title="Profile" body="Own account" link="/help/access.profile" /></HelpProvider>)
 expect(screen.queryByRole('link',{name:'Profile'})).not.toBeInTheDocument()
 resolve(new Response(JSON.stringify({audience:'member',tasks:[],guides:[],progress:[],articles:['access.profile']})))
 expect(await screen.findByRole('link',{name:'Profile'})).toHaveAttribute('href','/help/access.profile')
 expect(screen.queryByRole('link',{name:'Invite'})).not.toBeInTheDocument()
 expect(document.querySelector('.ui-panel-link')).toHaveAttribute('href','/help/access.profile')
})
it('keeps false feedback accurate across failed save and successful retry', async () => {
 let fail = true
 const fetcher = vi.fn<typeof fetch>((_url,init) => response({progress:{kind:'article',key:'access.profile',state:'read',step:'',feedback:true,updatedAt:'now'}},init?.method==='POST' && fail ? 503:200))
 vi.stubGlobal('fetch',fetcher)
 render(<HelpProvider scope="member"><HelpFeedback article="access.profile" initial={false} /></HelpProvider>)
 expect(screen.getByRole('button',{name:'No'})).toHaveAttribute('aria-pressed','true')
 fireEvent.click(screen.getByRole('button',{name:'Yes'}))
 expect(await screen.findByRole('button',{name:'Retry saving progress'})).toBeVisible()
 expect(screen.getByRole('button',{name:'No'})).toHaveAttribute('aria-pressed','true')
 fail=false
 fireEvent.click(screen.getByRole('button',{name:'Retry saving progress'}))
 await waitFor(() => expect(screen.queryByRole('button',{name:'Retry saving progress'})).not.toBeInTheDocument())
 expect(fetcher.mock.calls.filter(([,init])=>init?.method==='POST')).toHaveLength(2)
 // A page/panel normally loads the checklist. Without it, the provider still
 // must retain an acknowledged article feedback write for this component.
 expect(screen.getByRole('button',{name:'Yes'})).toHaveAttribute('aria-pressed','true')
})
it('rechecks contextual authorization on navigation and hides revoked or unavailable keys', async () => {
 const allowed = {audience:'member',tasks:[],guides:[],progress:[],articles:['access.profile']}
 let next: (response: Response) => void = () => undefined
 const fetcher = vi.fn<typeof fetch>().mockImplementationOnce(() => response(allowed)).mockImplementation(() => new Promise<Response>(resolve => {next=resolve}))
 vi.stubGlobal('fetch',fetcher)
 render(<HelpProvider scope="member"><HelpLink article="access.profile" authorizedOnly>Own profile</HelpLink></HelpProvider>)
 expect(await screen.findByRole('link',{name:'Own profile'})).toBeVisible()
 fireEvent(document, new CustomEvent('inertia:navigate'))
 expect(screen.queryByRole('link',{name:'Own profile'})).not.toBeInTheDocument()
 next(new Response(JSON.stringify({...allowed,articles:[]})))
 await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(2))
 await waitFor(() => expect(screen.queryByRole('link',{name:'Own profile'})).not.toBeInTheDocument())
 fireEvent(document, new CustomEvent('inertia:navigate'))
 next(new Response('{}',{status:404}))
 await waitFor(() => expect(fetcher).toHaveBeenCalledTimes(3))
 expect(screen.queryByRole('link',{name:'Own profile'})).not.toBeInTheDocument()
})
