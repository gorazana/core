import { usePage } from '@inertiajs/react'
import type { HostTenantView, ProductView } from '../types/generated'
import { t } from './messages'
import { fallbackProduct } from './product'

/** Product and tenant names from configuration (shared prop `product`). */
export function useApp(): ProductView {
  const { props } = usePage<{ product?: ProductView }>()
  return props.product ?? fallbackProduct
}

/** The host's identity, supplied on tenant workspaces and branded public pages. */
export function useHostTenant(): HostTenantView | undefined {
  const { props } = usePage<{ host_tenant?: HostTenantView | null }>()
  return props.host_tenant ?? undefined
}

export interface PublicBranding {
  /** The product name (APP_NAME). */
  name: string
  /** On a tenant host: the tenant's name and stored logo, shown first. */
  tenant?: HostTenantView
  eyebrow: string
  headline: string[]
  intro: string[]
  tagline: string
  footer: string
}

/**
 * Neutral, configuration-driven copy for public and sign-in pages. On a
 * tenant host the tenant is named; products replace the catalogue texts.
 */
export function publicBranding(app: ProductView, tenant?: HostTenantView): PublicBranding {
  return {
    name: app.name,
    tenant,
    eyebrow: tenant
      ? t('core.auth_brand_eyebrow_tenant', { name: tenant.name })
      : t('core.welcome_to_name', { name: app.name }),
    headline: [t('core.auth_brand_headline_lead'), t('core.auth_brand_headline_emphasis')],
    intro: [
      tenant
        ? t('core.auth_brand_intro_tenant', { name: tenant.name, product: app.name })
        : t('core.auth_brand_intro', { tenant: app.tenantLabel.toLowerCase() }),
    ],
    tagline: t('core.auth_brand_tagline'),
    footer: t('core.auth_brand_footer'),
  }
}

/** publicBranding for the current page, with the host's tenant when there is one. */
export function usePublicBranding(): PublicBranding {
  return publicBranding(useApp(), useHostTenant())
}
