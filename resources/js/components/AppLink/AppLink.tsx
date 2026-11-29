import type { AnchorHTMLAttributes, MouseEvent, ReactNode } from 'react'
import { Link } from '@inertiajs/react'
import { inertiaHref } from '../../lib/navigation'

export interface AppLinkOptions {
  /** A file: the browser downloads it (plain link with the download attribute). */
  download?: boolean | string
  /** Opt out of Inertia: the link loads a whole new document (a file opened
   * in place, a page on another host behind the same origin). */
  reload?: boolean
}

export type AppLinkProps = AppLinkOptions & Omit<AnchorHTMLAttributes<HTMLAnchorElement>, 'href' | 'download'> & {
  href: string
  children?: ReactNode
  preserveState?: boolean
  preserveScroll?: boolean
}

/** UX1: one link for every shared component. A same-origin page opens with an
 * Inertia visit; downloads, reload links, any explicit target, other origins,
 * other schemes and in-page anchors stay plain browser links. */
export function AppLink({ href, download, reload, target, preserveState, preserveScroll, onClick, onProgress, onError, children, ...rest }: AppLinkProps) {
  const internal = inertiaHref(href, { download, reload, target })
  if (internal !== null) {
    return <Link {...rest} href={internal} preserveState={preserveState} preserveScroll={preserveScroll}
      onClick={onClick ? (event) => onClick(event as MouseEvent<HTMLAnchorElement>) : undefined}>{children}</Link>
  }
  return <a {...rest} href={href} target={target} download={download || undefined} onClick={onClick}
    onProgress={onProgress} onError={onError}>{children}</a>
}
