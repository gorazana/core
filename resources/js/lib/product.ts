import type { ProductView } from '../types/generated'

/** Existing configuration defaults for pages without a product prop. */
export const fallbackProduct: ProductView = {
  name: 'Starter',
  tenantLabel: 'Organisation',
  tenantLabelPlural: 'Organisations',
}

/** Reserved label defaults; record-name parameters remain caller-owned. */
export function productLabelParams(product: ProductView = fallbackProduct): Record<string, string> {
  return {
    productName: product.name,
    tenantLabel: product.tenantLabel,
    tenantLabelPlural: product.tenantLabelPlural,
  }
}
