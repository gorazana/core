import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { readJSON, remove, writeJSON } from './storage'

/** Where the dock was moved to, as fractions of the free work area. */
export const DOCK_POSITION_KEY = 'ui.dock.position'
/** '1' when the dock is folded to its grip, '0' otherwise. */
export const DOCK_COLLAPSED_KEY = 'ui.dock.collapsed'
/** Window event that returns the dock to its default place (Settings). */
export const DOCK_RESET_EVENT = 'ui:dock-reset'
/** Phones get a compact bar that folds but does not move. */
export const DOCK_COMPACT_QUERY = '(max-width: 44rem)'

const DRAG_THRESHOLD = 4
const STEP = 16
const BIG_STEP = 64

export interface DockFractions {
  fx: number
  fy: number
}

const unit = (value: unknown): value is number => typeof value === 'number' && Number.isFinite(value) && value >= 0 && value <= 1

/** The stored position, or null when absent, malformed or out of range. */
export function readDockPosition(): DockFractions | null {
  const stored = readJSON<{ v?: unknown; fx?: unknown; fy?: unknown }>(DOCK_POSITION_KEY)
  if (!stored || typeof stored !== 'object' || stored.v !== 1) return null
  if (!unit(stored.fx) || !unit(stored.fy)) return null
  return { fx: stored.fx, fy: stored.fy }
}

/** Forgets the stored position and tells a mounted dock to return home. */
export function resetDockPosition(): void {
  remove(DOCK_POSITION_KEY)
  window.dispatchEvent(new Event(DOCK_RESET_EVENT))
}

/** Tracks a media query; false where matchMedia is unavailable. */
export function useMediaQuery(query: string): boolean {
  const read = () => (typeof window.matchMedia === 'function' ? window.matchMedia(query).matches : false)
  const [matches, setMatches] = useState(read)
  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return
    const list = window.matchMedia(query)
    const update = () => setMatches(list.matches)
    update()
    list.addEventListener?.('change', update)
    return () => list.removeEventListener?.('change', update)
  }, [query])
  return matches
}

const lengthPx = (value: string, fallback: number): number => {
  const number = parseFloat(value)
  if (!Number.isFinite(number)) return fallback
  if (value.trim().endsWith('rem')) {
    const root = parseFloat(getComputedStyle(document.documentElement).fontSize)
    return number * (Number.isFinite(root) && root > 0 ? root : 16)
  }
  return number
}

interface Bounds {
  minX: number
  maxX: number
  minY: number
  maxY: number
}

/**
 * The right edge of the page canvas: the main region's right, or the rail's
 * left when a summary rail (aside.ui-ws-rail) sits beside the canvas (laptops
 * and wider; on tablets and phones the rail opens in the Overview drawer
 * instead). Falls back to the viewport's client width.
 */
function canvasRight(viewport: number): number {
  const main = document.getElementById('workspace-main')
  const box = main?.getBoundingClientRect()
  let right = box && box.width > 0 ? Math.min(viewport, box.right) : viewport
  const rail = main?.querySelector<HTMLElement>('aside.ui-ws-rail')?.getBoundingClientRect()
  // Beside the canvas, the rail starts right of the main region's left edge;
  // a rail that is not displayed has no box and leaves the main region's right.
  if (box && rail && rail.width > 0 && rail.left > box.left + 1 && rail.left < right) right = rail.left
  return right
}

/**
 * The canvas the dock may sit in: right of the sidebar (unless it is the
 * drawer), under the top bar, left of a summary rail beside the canvas,
 * inside the viewport, inset by space-2.
 */
function dockBounds(region: HTMLElement): Bounds {
  const root = document.documentElement
  const drawer = document.body.dataset.navOpen !== undefined || (typeof window.matchMedia === 'function' && window.matchMedia('(max-width: 64rem)').matches)
  const nav = document.getElementById('workspace-nav')
  const left = drawer || !nav ? 0 : nav.getBoundingClientRect().right
  const top = document.querySelector('.ui-ws-topbar')?.getBoundingClientRect().bottom ?? 0
  const right = canvasRight(root.clientWidth || window.innerWidth)
  const bottom = window.innerHeight
  const margin = lengthPx(getComputedStyle(root).getPropertyValue('--ui-space-2'), 8)
  const { width, height } = region.getBoundingClientRect()
  const minX = left + margin
  const minY = top + margin
  return {
    minX,
    maxX: Math.max(minX, right - margin - width),
    minY,
    maxY: Math.max(minY, bottom - margin - height),
  }
}

const clamp = (value: number, min: number, max: number) => Math.min(max, Math.max(min, value))
const fraction = (value: number, min: number, max: number) => (max > min ? clamp((value - min) / (max - min), 0, 1) : 0)

export interface DockPositionOptions {
  /** False on phones: the dock stays in its bar and the grip only folds. */
  enabled: boolean
  /** Folds or unfolds the dock (grip click, Enter or Space). */
  onToggle: () => void
  /** Polite announcement after a move or a reset. */
  announce?: (change: 'moved' | 'reset') => void
}

export interface DockPosition {
  placed: boolean
  dragging: boolean
  onGripPointerDown: (event: React.PointerEvent<HTMLElement>) => void
  onGripPointerMove: (event: React.PointerEvent<HTMLElement>) => void
  onGripPointerUp: (event: React.PointerEvent<HTMLElement>) => void
  onGripPointerCancel: (event: React.PointerEvent<HTMLElement>) => void
  onGripKeyDown: (event: React.KeyboardEvent<HTMLElement>) => void
  onGripClick: (event: React.MouseEvent<HTMLElement>) => void
  /** Returns the dock to its default place and forgets the stored one. */
  reset: () => void
  /** Recomputes the placement from the stored fractions on the next frame. */
  reclamp: () => void
}

interface DragState {
  pointerId: number
  startX: number
  startY: number
  originX: number
  originY: number
  moved: boolean
}

/**
 * Geometry for the floating dock. The position is kept as fractions of the
 * free work area, so it stays proportionally placed (and inside the canvas)
 * across resizes, sidebar collapse and folding. It is applied only through
 * CSSOM custom properties (--ui-dock-x/--ui-dock-y) and data attributes on
 * the region: the CSP forbids style attributes.
 */
export function useDockPosition(regionRef: React.RefObject<HTMLElement | null>, options: DockPositionOptions): DockPosition {
  const { enabled } = options
  const latest = useRef(options)
  latest.current = options
  const fractions = useRef<DockFractions | null>(null)
  const coords = useRef<{ x: number; y: number } | null>(null)
  const drag = useRef<DragState | null>(null)
  const suppressClick = useRef(false)
  // Where the grip was when a placed dock was folded or unfolded: its centre
  // and top. Placements keep it while the region resizes (the bar's hide
  // transition ends after the fold, so this spans several frames) until the
  // window or sidebar changes, or the dock is moved or reset; re-projecting
  // the stored fractions alone would move the grip away from the pointer.
  const anchor = useRef<{ cx: number; top: number } | null>(null)
  const frame = useRef(0)
  const [placed, setPlaced] = useState(false)
  const [dragging, setDragging] = useState(false)

  const setVars = useCallback((region: HTMLElement, x: number, y: number) => {
    region.style.setProperty('--ui-dock-x', `${Math.round(x)}px`)
    region.style.setProperty('--ui-dock-y', `${Math.round(y)}px`)
    region.dataset.placed = ''
    coords.current = { x, y }
  }, [])

  const unplace = useCallback((region: HTMLElement) => {
    region.style.removeProperty('--ui-dock-x')
    region.style.removeProperty('--ui-dock-y')
    delete region.dataset.placed
    coords.current = null
  }, [])

  const apply = useCallback(() => {
    const region = regionRef.current
    if (!region) return
    const stored = fractions.current
    if (!latest.current.enabled || !stored) {
      unplace(region)
      setPlaced(false)
      return
    }
    const bounds = dockBounds(region)
    const pinned = anchor.current
    const grip = pinned ? region.querySelector<HTMLElement>('[data-ws-dock-toggle]') : null
    if (pinned && grip) {
      // Keep the grip under the pointer: offset the region by where the grip
      // now sits inside it, then store the new place as fractions.
      const box = region.getBoundingClientRect()
      const handle = grip.getBoundingClientRect()
      const x = clamp(pinned.cx - (handle.left + handle.width / 2 - box.left), bounds.minX, bounds.maxX)
      const y = clamp(pinned.top - (handle.top - box.top), bounds.minY, bounds.maxY)
      setVars(region, x, y)
      const next = { fx: fraction(x, bounds.minX, bounds.maxX), fy: fraction(y, bounds.minY, bounds.maxY) }
      fractions.current = next
      writeJSON(DOCK_POSITION_KEY, { v: 1, ...next })
      setPlaced(true)
      return
    }
    setVars(region, bounds.minX + stored.fx * (bounds.maxX - bounds.minX), bounds.minY + stored.fy * (bounds.maxY - bounds.minY))
    setPlaced(true)
  }, [regionRef, setVars, unplace])

  const reclamp = useCallback(() => {
    if (frame.current) return
    const run = () => {
      frame.current = 0
      apply()
    }
    frame.current = typeof window.requestAnimationFrame === 'function' ? window.requestAnimationFrame(run) : window.setTimeout(run, 16)
  }, [apply])

  /** Stores the current coordinates as fractions of the free area. */
  const commit = useCallback((region: HTMLElement) => {
    if (!coords.current) return
    const bounds = dockBounds(region)
    const next = {
      fx: fraction(coords.current.x, bounds.minX, bounds.maxX),
      fy: fraction(coords.current.y, bounds.minY, bounds.maxY),
    }
    fractions.current = next
    writeJSON(DOCK_POSITION_KEY, { v: 1, ...next })
    setPlaced(true)
  }, [])

  const reset = useCallback(() => {
    anchor.current = null
    fractions.current = null
    remove(DOCK_POSITION_KEY)
    const region = regionRef.current
    if (region) unplace(region)
    setPlaced(false)
  }, [regionRef, unplace])

  const endDrag = useCallback((region: HTMLElement | null) => {
    if (region) delete region.dataset.dragging
    setDragging(false)
  }, [])

  const cancelDrag = useCallback(() => {
    const state = drag.current
    drag.current = null
    if (!state?.moved) return
    endDrag(regionRef.current)
    suppressClick.current = true
    apply()
  }, [apply, endDrag, regionRef])

  // Restore the stored place before paint, and drop it while disabled.
  useLayoutEffect(() => {
    fractions.current = readDockPosition()
    apply()
  }, [enabled, apply])

  // Keep it inside the work area as the window, sidebar or dock change size.
  useEffect(() => {
    const region = regionRef.current
    const onReset = () => {
      anchor.current = null
      fractions.current = null
      apply()
    }
    // The work area changed: the place follows the stored fractions again.
    const relayout = () => {
      anchor.current = null
      reclamp()
    }
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || !drag.current?.moved) return
      event.preventDefault()
      event.stopImmediatePropagation()
      cancelDrag()
    }
    window.addEventListener('resize', relayout)
    window.addEventListener(DOCK_RESET_EVENT, onReset)
    window.addEventListener('keydown', onKey, true)
    const mutations = typeof MutationObserver === 'function' ? new MutationObserver(relayout) : null
    mutations?.observe(document.body, { attributes: true, attributeFilter: ['data-sidebar', 'data-nav-open'] })
    // A page with or without a summary rail changes the canvas's right edge.
    const main = document.getElementById('workspace-main')
    const pages = typeof MutationObserver === 'function' && main ? new MutationObserver(relayout) : null
    if (main) pages?.observe(main, { childList: true })
    const sizes = typeof ResizeObserver === 'function' && region ? new ResizeObserver(reclamp) : null
    if (region) sizes?.observe(region)
    if (main) sizes?.observe(main)
    return () => {
      window.removeEventListener('resize', relayout)
      window.removeEventListener(DOCK_RESET_EVENT, onReset)
      window.removeEventListener('keydown', onKey, true)
      mutations?.disconnect()
      pages?.disconnect()
      sizes?.disconnect()
      if (frame.current) {
        if (typeof window.cancelAnimationFrame === 'function') window.cancelAnimationFrame(frame.current)
        window.clearTimeout(frame.current)
        frame.current = 0
      }
    }
  }, [apply, cancelDrag, reclamp, regionRef])

  const onGripPointerDown = useCallback((event: React.PointerEvent<HTMLElement>) => {
    suppressClick.current = false
    const region = regionRef.current
    if (!latest.current.enabled || event.button !== 0 || !region) return
    const rect = region.getBoundingClientRect()
    const origin = coords.current ?? { x: rect.left, y: rect.top }
    drag.current = { pointerId: event.pointerId, startX: event.clientX, startY: event.clientY, originX: origin.x, originY: origin.y, moved: false }
    try {
      event.currentTarget.setPointerCapture?.(event.pointerId)
    } catch {
      // capture is best effort
    }
  }, [regionRef])

  const onGripPointerMove = useCallback((event: React.PointerEvent<HTMLElement>) => {
    const state = drag.current
    const region = regionRef.current
    if (!state || !region || event.pointerId !== state.pointerId) return
    const dx = event.clientX - state.startX
    const dy = event.clientY - state.startY
    if (!state.moved) {
      if (Math.hypot(dx, dy) <= DRAG_THRESHOLD) return
      state.moved = true
      anchor.current = null
      region.dataset.dragging = ''
      setDragging(true)
    }
    const bounds = dockBounds(region)
    setVars(region, clamp(state.originX + dx, bounds.minX, bounds.maxX), clamp(state.originY + dy, bounds.minY, bounds.maxY))
  }, [regionRef, setVars])

  const onGripPointerUp = useCallback((event: React.PointerEvent<HTMLElement>) => {
    const state = drag.current
    if (!state || event.pointerId !== state.pointerId) return
    drag.current = null
    try {
      event.currentTarget.releasePointerCapture?.(event.pointerId)
    } catch {
      // already released
    }
    if (!state.moved) return
    const region = regionRef.current
    endDrag(region)
    suppressClick.current = true
    if (region) commit(region)
    latest.current.announce?.('moved')
  }, [commit, endDrag, regionRef])

  const onGripPointerCancel = useCallback(() => cancelDrag(), [cancelDrag])

  const onGripClick = useCallback((event: React.MouseEvent<HTMLElement>) => {
    // A pointer click that ended a drag does not fold; keyboard clicks (detail 0) always do.
    if (suppressClick.current && event.detail !== 0) {
      suppressClick.current = false
      return
    }
    suppressClick.current = false
    // A placed dock folds and unfolds around its grip, which stays put.
    if (latest.current.enabled && coords.current) {
      const handle = event.currentTarget.getBoundingClientRect()
      anchor.current = { cx: handle.left + handle.width / 2, top: handle.top }
    }
    latest.current.onToggle()
  }, [])

  const onGripKeyDown = useCallback((event: React.KeyboardEvent<HTMLElement>) => {
    if (event.key === 'Home') {
      event.preventDefault()
      reset()
      latest.current.announce?.('reset')
      return
    }
    const moves: Record<string, [number, number]> = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }
    const move = moves[event.key]
    const region = regionRef.current
    if (!move || !region || !latest.current.enabled) return
    event.preventDefault()
    anchor.current = null
    const step = event.shiftKey ? BIG_STEP : STEP
    const rect = region.getBoundingClientRect()
    const from = coords.current ?? { x: rect.left, y: rect.top }
    const bounds = dockBounds(region)
    setVars(region, clamp(from.x + move[0] * step, bounds.minX, bounds.maxX), clamp(from.y + move[1] * step, bounds.minY, bounds.maxY))
    commit(region)
    latest.current.announce?.('moved')
  }, [commit, regionRef, reset, setVars])

  return { placed, dragging, onGripPointerDown, onGripPointerMove, onGripPointerUp, onGripPointerCancel, onGripKeyDown, onGripClick, reset, reclamp }
}
