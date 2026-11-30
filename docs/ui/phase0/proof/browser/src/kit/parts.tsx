import { useEffect, useLayoutEffect, useRef, useState, type ReactNode, type ComponentProps } from 'react'
import { router } from '@inertiajs/react'
import type { Data, Row } from '../types'
import s from './kit.module.css'

type ButtonProps = Omit<ComponentProps<'button'>,'style'|'className'|'dangerouslySetInnerHTML'> & {emphasis?: 'primary'|'neutral'}
export function Button({emphasis='neutral', ...props}:ButtonProps) {return <button {...props} className={`${s.button} ${emphasis==='primary'?s.primary:''}`} />}
export function TextInput(props:Omit<ComponentProps<'input'>,'style'|'className'|'dangerouslySetInnerHTML'>) {return <input {...props} className={s.input} />}
export function Field({id,label,children,error}:{id:string;label:string;children:ReactNode;error?:string}) {return <div className={s.field}><label className={s.label} htmlFor={id}>{label}</label><div className={s.fieldLine}>{children}</div><span className={s.error} id={`${id}-error`} role={error?'alert':undefined}>{error??' '}</span></div>}
export function Unit({children}:{children:ReactNode}) {return <span className={s.muted}>{children}</span>}
export function Status({label,meaning}:{label:string;meaning:'success'|'warning'|'neutral'}) {return <span className={s.status} data-meaning={meaning}>{label}</span>}
export function Cell({children}:{children:ReactNode}) {return <td>{children}</td>}
export function useReady() {useEffect(()=>{requestAnimationFrame(()=>requestAnimationFrame(()=>{window.uiProofReady=performance.now()}))},[])}

export function ListFrame({data,headers,renderCells}:{data:Data;headers:ReactNode;renderCells:(row:Row)=>ReactNode}) {
  useReady()
  const [selected,setSelected]=useState<Set<number>>(new Set())
  const [start,setStart]=useState(0)
  const [rowHeight,setRowHeight]=useState(32)
  const [busy,setBusy]=useState(false)
  const [error,setError]=useState('')
  const region=useRef<HTMLDivElement>(null)
  const visibleCount=20
  const end=Math.min(data.rows.length,start+visibleCount)
  useLayoutEffect(()=>{const row=region.current?.querySelector('[data-row-id]');if(row) setRowHeight(row.getBoundingClientRect().height)},[data.rows])
  useEffect(()=>{setStart(0);setSelected(new Set());if(region.current)region.current.scrollTop=0},[data.cursor,data.status,data.columns.join(',')])
  function load(cursor:number,status=data.status,columns=data.columns) {
    setError('')
    const query=new URLSearchParams({cursor:String(cursor),status,columns:columns.join(',')})
    router.get(`${location.pathname}?${query}`,{}, {only:['data'],preserveState:true,preserveScroll:true,onStart:()=>setBusy(true),onFinish:()=>setBusy(false),onError:()=>setError('Records could not be loaded. Try again.')})
  }
  return <main className={s.page}>
    <header className={s.header}><div><h1 className={s.title}>Records</h1><p className={s.muted}>{data.total.toLocaleString('en-US')} records</p></div></header>
    <section className={s.panel} aria-label="Record list">
      <div className={s.toolbar}>
        <label htmlFor="status-filter">Status</label><select className={s.input} id="status-filter" value={data.status} onChange={e=>load(0,e.target.value)} disabled={busy}>
          <option value="">All statuses</option><option value="active">Active</option><option value="paused">Paused</option><option value="missing">No matching records</option>
        </select>
        <label className={s.fieldLine}><input type="checkbox" aria-label="Show email column" checked={data.columns.includes('email')} onChange={e=>load(0,data.status,e.target.checked?['name','status','email']:['name','status'])} disabled={busy}/> Show email</label>
        <span role="status" data-testid="selection-count">{selected.size} selected on this page</span>
      </div>
      {error&&<div role="alert">{error} <Button onClick={()=>load(data.cursor)}>Try again</Button></div>}
      <div className={s.tableRegion} ref={region} tabIndex={0} role="region" aria-label="Records table" aria-busy={busy} onScroll={e=>setStart(Math.max(0,Math.min(data.rows.length-visibleCount,Math.floor(e.currentTarget.scrollTop/rowHeight)-2)))}>
        {data.rows.length===0?<div className={s.empty}><h2>No records match</h2><Button onClick={()=>load(0,'')}>Clear filters</Button></div>:<table className={s.table} aria-label="Records" aria-rowcount={data.rows.length+1}>
          <thead><tr><th scope="col">Select</th>{headers}</tr></thead>
          <tbody><tr data-ui-gap={start} aria-hidden="true"><td colSpan={data.columns.length+1}/></tr>
            {data.rows.slice(start,end).map((row,index)=><tr key={row.id} data-row-id={row.id} aria-rowindex={start+index+2} data-selected={selected.has(row.id)}>
              <td><input type="checkbox" aria-label={`Select record ${row.id}`} checked={selected.has(row.id)} onChange={()=>setSelected(previous=>{const next=new Set(previous);if(next.has(row.id))next.delete(row.id);else next.add(row.id);return next})}/></td>{renderCells(row)}
            </tr>)}
            <tr data-ui-gap={Math.max(0,data.rows.length-end)} aria-hidden="true"><td colSpan={data.columns.length+1}/></tr>
          </tbody>
        </table>}
      </div>
      <footer className={s.footer}><span>{data.rows.length} loaded · up to {data.pageSize} per request</span><div className={s.toolbar}><Button disabled={busy||data.cursor===0} onClick={()=>load(0)}>First page</Button><Button disabled={busy||!data.hasMore} onClick={()=>load(data.nextCursor)}>Next page</Button></div></footer>
    </section>
  </main>
}
