import './HierarchyChart.css'
import { useCallback, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type PointerEvent, type ReactNode } from 'react'
import { Link } from '@inertiajs/react'
import { Avatar } from '../Avatar'
import { Button } from '../Button'
import { Glyph } from '../Glyph'
import { Select } from '../Select'
import { t } from '../../lib/i18n'
import { buildHierarchy, type HierarchyNode } from './model'

export interface HierarchyCardProps {
  node: HierarchyNode
  children?: ReactNode
}

export function HierarchyCard({ node, children }: HierarchyCardProps) {
  return <div className="ui-hierarchy-card">
    <div className="ui-hierarchy-card-head">
      <span className="ui-hierarchy-icon">
        {node.avatar || node.initials
          ? <Avatar name={node.name} src={node.avatar} initials={node.initials} size="sm" />
          : <Glyph name={node.glyph || 'team'} />}
      </span>
      <div className="ui-hierarchy-card-body">
        {node.href
          ? <Link className="ui-hierarchy-name" href={node.href} preserveState={node.preserveState} preserveScroll={node.preserveState}>{node.name}</Link>
          : <span className="ui-hierarchy-name">{node.name}</span>}
        {node.description && <p className="ui-hierarchy-description">{node.description}</p>}
        {node.meta != null && <div className="ui-hierarchy-meta">{node.meta}</div>}
      </div>
    </div>
    {children}
  </div>
}

export interface HierarchyChartProps {
  nodes: readonly HierarchyNode[]
  label: string
  initialDepth?: number
}

const zoomLevels = [50, 75, 100, 125, 150] as const
const compactQuery = '(max-width: 44rem)'
const branchKey = (id: string) => `root:${id}`

export function HierarchyChart({ nodes, label, initialDepth = 1 }: HierarchyChartProps) {
  const forest = useMemo(() => buildHierarchy(nodes), [nodes])
  const id = useId().replace(/:/g, '')
  const childIDs = useMemo(() => new Map(forest.nodes.map((node, index) => [node.id, `${id}-children-${index}`])), [forest, id])
  const [branch, setBranch] = useState<string | undefined>(() => forest.roots[0] ? branchKey(forest.roots[0].id) : undefined)
  const selectedBranch = branch === '' || forest.roots.some(root => branchKey(root.id) === branch)
    ? branch
    : forest.roots[0] ? branchKey(forest.roots[0].id) : undefined
  useEffect(() => { if (branch !== selectedBranch) setBranch(selectedBranch) }, [branch, selectedBranch])
  const roots = selectedBranch ? forest.roots.filter(root => branchKey(root.id) === selectedBranch) : forest.roots
  const [expansion, setExpansion] = useState(new Map<string, boolean>())
  const expansionAnchor = useRef<
    { mode: 'root' } | { mode: 'card'; card: HTMLElement; left: number; top: number } | null
  >(null)
  const [zoomIndex, setZoomIndex] = useState(2)
  const [compact, setCompact] = useState(() => typeof window !== 'undefined' && Boolean(window.matchMedia?.(compactQuery).matches))
  useEffect(() => {
    const query = window.matchMedia?.(compactQuery)
    if (!query) return
    const changed = () => setCompact(query.matches)
    query.addEventListener?.('change', changed)
    changed()
    return () => query.removeEventListener?.('change', changed)
  }, [])
  const viewport = useRef<HTMLDivElement>(null)
  const wheelAnchor = useRef<{ x: number; y: number; left: number; top: number } | null>(null)
  const pan = useRef<{ pointer: number; x: number; y: number; left: number; top: number } | null>(null)
  const [panning, setPanning] = useState(false)
  const structure = JSON.stringify(forest.nodes.map(node => [node.id, node.parent]))
  const centerRoot = useCallback(() => {
    const element = viewport.current
    if (!element) return
    const card = element.querySelector<HTMLElement>('.ui-hierarchy-tree > .ui-hierarchy-node > .ui-hierarchy-card')
    element.scrollTop = 0
    if (!card || !element.clientWidth) { element.scrollLeft = 0; return }
    const root = card.getBoundingClientRect()
    const frame = element.getBoundingClientRect()
    element.scrollLeft = Math.max(0, element.scrollLeft + root.left + root.width / 2 - frame.left - element.clientLeft - element.clientWidth / 2)
  }, [])
  useLayoutEffect(() => {
    const anchor = wheelAnchor.current
    wheelAnchor.current = null
    const element = viewport.current
    if (!anchor || !element) { centerRoot(); return }
    const scale = zoomLevels[zoomIndex]! / 100
    element.scrollLeft = Math.max(0, anchor.x * scale - anchor.left)
    element.scrollTop = Math.max(0, anchor.y * scale - anchor.top)
  }, [centerRoot, structure, selectedBranch, zoomIndex])
  useEffect(() => {
    const element = viewport.current
    if (!element) return
    // React wheel listeners can be passive. The canvas alone needs a
    // cancellable listener so Ctrl+wheel does not also zoom the document.
    const onWheel = (event: WheelEvent) => {
      if (!event.ctrlKey || event.altKey || event.metaKey || !event.deltaY || !event.cancelable) return
      if (compact) return
      event.preventDefault()
      const next = Math.max(0, Math.min(zoomLevels.length - 1, zoomIndex + (event.deltaY < 0 ? 1 : -1)))
      if (next === zoomIndex) return
      const frame = element.getBoundingClientRect()
      const left = event.clientX - frame.left - element.clientLeft
      const top = event.clientY - frame.top - element.clientTop
      const scale = zoomLevels[zoomIndex]! / 100
      wheelAnchor.current = { x: (element.scrollLeft + left) / scale, y: (element.scrollTop + top) / scale, left, top }
      setZoomIndex(next)
    }
    element.addEventListener('wheel', onWheel, { passive: false })
    return () => element.removeEventListener('wheel', onWheel)
  }, [zoomIndex, compact])
  useLayoutEffect(() => {
    const element = viewport.current
    if (!element || typeof ResizeObserver === 'undefined') return
    let previous = element.getBoundingClientRect()
    const observer = new ResizeObserver(() => {
      const next = element.getBoundingClientRect()
      if (next.width === previous.width && next.height === previous.height) return
      previous = next
      centerRoot()
    })
    observer.observe(element, { box: 'border-box' })
    return () => observer.disconnect()
  }, [centerRoot])
  useLayoutEffect(() => {
    const anchor = expansionAnchor.current
    expansionAnchor.current = null
    const element = viewport.current
    if (!anchor || !element) return
    if (anchor.mode === 'root') { centerRoot(); return }
    if (!element.contains(anchor.card)) return
    const card = anchor.card.getBoundingClientRect()
    const frame = element.getBoundingClientRect()
    element.scrollLeft += card.left - frame.left - anchor.left
    element.scrollTop += card.top - frame.top - anchor.top
  }, [expansion, centerRoot])
  const setAllExpanded = (expanded: boolean) => {
    expansionAnchor.current = { mode: 'root' }
    setExpansion(new Map([...forest.children.keys()].map(key => [key, expanded])))
  }
  const endPan = (event: PointerEvent<HTMLDivElement>) => {
    if (pan.current?.pointer !== event.pointerId) return
    pan.current = null
    setPanning(false)
    if (event.currentTarget.hasPointerCapture?.(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId)
  }
  const renderNode = (node: HierarchyNode): ReactNode => {
    const children = forest.children.get(node.id) ?? []
    const expanded = expansion.get(node.id) ?? (forest.depths.get(node.id)! < initialDepth)
    return <li key={node.id} className="ui-hierarchy-node">
      <HierarchyCard node={node}>
        {children.length > 0 && <button type="button" className="ui-button ui-hierarchy-toggle" data-emphasis="ghost"
          aria-expanded={expanded} aria-controls={childIDs.get(node.id)}
          aria-label={t(expanded ? 'core.hierarchy_collapse_node' : 'core.hierarchy_expand_node', { name: node.name })}
          onClick={event => {
            const card = event.currentTarget.closest<HTMLElement>('.ui-hierarchy-card')
            const element = viewport.current
            if (card && element) {
              const position = card.getBoundingClientRect()
              const frame = element.getBoundingClientRect()
              expansionAnchor.current = { mode: 'card', card, left: position.left - frame.left, top: position.top - frame.top }
            }
            setExpansion(previous => new Map(previous).set(node.id, !expanded))
          }}>
          <span>{t('core.hierarchy_children', { count: children.length })}</span>
          <Glyph name={expanded ? 'chevron-up' : 'chevron-down'} />
        </button>}
      </HierarchyCard>
      {children.length > 0 && <ul id={childIDs.get(node.id)} className="ui-hierarchy-children" hidden={!expanded}>
        {expanded && children.map(renderNode)}
      </ul>}
    </li>
  }

  return <div className="ui-hierarchy" data-ui-zoom={zoomLevels[zoomIndex]}>
    <div className="ui-hierarchy-toolbar">
      {forest.roots.length > 1 && <Select className="ui-hierarchy-branch" id={`${id}-branch`} name="hierarchy_branch"
        label={t('core.hierarchy_branch')} value={selectedBranch ?? ''}
        options={[{ value: '', label: t('core.hierarchy_all_branches') }, ...forest.roots.map(root => ({ value: branchKey(root.id), label: root.name }))]}
        onChange={event => setBranch(event.target.value)} />}
      <div className="ui-hierarchy-controls">
        <Button label={t('core.hierarchy_expand_all')} emphasis="ghost" disabled={forest.children.size === 0} onClick={() => setAllExpanded(true)} />
        <Button label={t('core.hierarchy_collapse_all')} emphasis="ghost" disabled={forest.children.size === 0} onClick={() => setAllExpanded(false)} />
        <Button glyph="zoom-out" ariaLabel={t('core.hierarchy_zoom_out')} emphasis="ghost" disabled={zoomIndex === 0} onClick={() => setZoomIndex(index => Math.max(0, index - 1))} />
        <output className="ui-hierarchy-zoom" aria-live="polite" title={t('core.hierarchy_wheel_hint')}>{t('core.hierarchy_zoom', { percent: zoomLevels[zoomIndex]! })}</output>
        <Button glyph="zoom-in" ariaLabel={t('core.hierarchy_zoom_in')} emphasis="ghost" disabled={zoomIndex === zoomLevels.length - 1} onClick={() => setZoomIndex(index => Math.min(zoomLevels.length - 1, index + 1))} />
        <Button label={t('core.hierarchy_reset')} emphasis="ghost" onClick={() => {
          if (zoomIndex === 2) centerRoot()
          else setZoomIndex(2)
        }} />
      </div>
    </div>
    {!compact && <span className="ui-sr-only" id={`${id}-wheel-hint`}>{t('core.hierarchy_wheel_hint')}</span>}
    {/* A named overflow region needs keyboard focus for native scrolling; it is not a button. */}
    {/* eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex */}
    <div ref={viewport} className="ui-hierarchy-viewport" role="region" aria-label={label} aria-describedby={compact ? undefined : `${id}-wheel-hint`} tabIndex={0} data-ui-panning={panning || undefined}
      onPointerDown={event => {
        if (event.button !== 0 || event.pointerType === 'touch' || pan.current) return
        const target = event.target
        if (!(target instanceof Element) || !target.matches('.ui-hierarchy-viewport,.ui-hierarchy-canvas,.ui-hierarchy-tree,.ui-hierarchy-children,.ui-hierarchy-node')) return
        const element = event.currentTarget
        pan.current = { pointer: event.pointerId, x: event.clientX, y: event.clientY, left: element.scrollLeft, top: element.scrollTop }
        element.setPointerCapture?.(event.pointerId)
        element.focus({ preventScroll: true })
        event.preventDefault()
        setPanning(true)
      }}
      onPointerMove={event => {
        const start = pan.current
        if (!start || start.pointer !== event.pointerId) return
        event.currentTarget.scrollLeft = start.left + start.x - event.clientX
        event.currentTarget.scrollTop = start.top + start.y - event.clientY
      }}
      onPointerUp={endPan} onPointerCancel={endPan} onLostPointerCapture={endPan}>
      <div className="ui-hierarchy-canvas"><ul className="ui-hierarchy-tree">{roots.map(renderNode)}</ul></div>
    </div>
  </div>
}
