import type { ShellView, Crumb, ProductView, HostTenantView, NoticeView, ClientRouteView } from './generated'

export type {
  ShellView,
  ShellActorView,
  ShellTenantView,
  ShellCurrentSectionView,
  ShellAppView,
  ShellSettingsView,
  Crumb,
  ProductView,
  HostTenantView,
} from './generated'

/** A one-time notice; `id` is new for every notice the server renders. */
export interface Notice extends Omit<NoticeView, 'tone'> {
  tone: 'success' | 'info' | 'warning' | 'danger'
}

export interface SharedProps {
  [key: string]: unknown
  csrf_token: string
  shell: ShellView | null
  crumbs: Crumb[]
  /** Logical parent resolved before the display trail is deduplicated. */
  page_parent?: Crumb | null
  notice: Notice | null
  errors: Record<string, string>
  message: string
  old: Record<string, unknown>
  title: string
  urls: Record<string, ClientRouteView>
  product?: ProductView
  /** Host identity on tenant workspaces and declared branded public pages. */
  host_tenant?: HostTenantView
}

export type PageProps<T = Record<string, unknown>> = T & Partial<SharedProps>
