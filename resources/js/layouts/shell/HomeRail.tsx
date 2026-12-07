import { useEffect, useId, useState, type ReactNode } from 'react'
import { t } from '@core/lib/i18n'
import { Button } from '@core/components/Button'
import { Drawer } from '@core/components/Drawer'

/** Laptops and wider (64rem, 1024px): the home's summary rail sits beside the launcher. */
export const HOME_RAIL_QUERY = '(min-width: 64rem)'

function railBeside(): boolean {
  return typeof window === 'undefined' || typeof window.matchMedia !== 'function' || window.matchMedia(HOME_RAIL_QUERY).matches
}

export interface HomeRailState {
  /** True from 64rem: the rail is shown beside the launcher. */
  wide: boolean
  /** Below 64rem: whether the Overview drawer is open. */
  open: boolean
  setOpen: (open: boolean) => void
  /** The drawer's id, named by the Overview button's aria-controls. */
  id: string
}

/**
 * The home's summary rail placement. From 64rem the rail is rendered beside
 * the launcher; below it, the rail is rendered only inside the Overview
 * drawer while that is open, so its cards (and their data) exist once.
 */
export function useHomeRail(): HomeRailState {
  const [wide, setWide] = useState(railBeside)
  const [open, setOpen] = useState(false)
  const id = `home-rail-${useId().replace(/:/g, '')}`
  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return
    const query = window.matchMedia(HOME_RAIL_QUERY)
    const change = () => {
      setWide(query.matches)
      // Widening to a laptop shows the rail inline; no drawer stays open.
      if (query.matches) setOpen(false)
    }
    change()
    query.addEventListener('change', change)
    return () => query.removeEventListener('change', change)
  }, [])
  return { wide, open, setOpen, id }
}

export interface HomeRailButtonProps {
  rail: HomeRailState
  /** Unread updates in the rail; a small dot marks the button when above zero. */
  unread?: number
}

/**
 * The home header's Overview button (below 64rem only): opens the summary
 * rail in a drawer. Its accessible name counts unread updates.
 */
export function HomeRailButton({ rail, unread = 0 }: HomeRailButtonProps) {
  if (rail.wide) return null
  const label = t('core.overview')
  return (
    <Button
      className="ui-ws-home-overview"
      glyph="dashboard"
      size="small"
      emphasis="ghost"
      ariaLabel={unread > 0 ? t('core.overview_unread', { count: unread }) : undefined}
      aria-haspopup="dialog"
      aria-expanded={rail.open}
      aria-controls={rail.id}
      onClick={() => rail.setOpen(true)}
    >
      <span>{label}</span>
      {unread > 0 && <span className="ui-ws-dot" data-overview-unread="" aria-hidden="true" />}
    </Button>
  )
}

export interface HomeRailProps {
  rail: HomeRailState
  /** The rail landmark's name and the drawer's title. */
  label: string
  /** The drawer close link's fallback address (the home itself). */
  closeUrl?: string
  children: ReactNode
}

/** The summary rail: beside the launcher from 64rem, otherwise in the Overview drawer. */
export function HomeRail({ rail, label, closeUrl = '#', children }: HomeRailProps) {
  if (rail.wide) return <aside className="ui-ws-rail" aria-label={label}>{children}</aside>
  if (!rail.open) return null
  return (
    <Drawer id={rail.id} title={label} closeUrl={closeUrl} onClose={() => rail.setOpen(false)} glyph="dashboard" size="small">
      <div className="ui-ws-rail-sheet">{children}</div>
    </Drawer>
  )
}
