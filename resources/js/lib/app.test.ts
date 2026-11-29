import { expect, it } from 'vitest'
import { publicBranding } from './app'

const product = { name: 'Product', tenantLabel: 'Organisation', tenantLabelPlural: 'Organisations' }

it('names the product on central hosts with neutral catalogue copy', () => {
  const b = publicBranding(product)
  expect(b.tenant).toBeUndefined()
  expect(b.eyebrow).toBe('Welcome to Product')
  expect(b.intro).toEqual(['Sign in to reach your organisation’s workspace.'])
  expect(b.headline).toEqual(['One place for', 'your work.'])
})

it('names the host tenant on tenant hosts', () => {
  const b = publicBranding(product, { name: 'Northwind' })
  expect(b.name).toBe('Product')
  expect(b.tenant?.name).toBe('Northwind')
  expect(b.eyebrow).toBe('Sign in to Northwind')
  expect(b.intro).toEqual(['Use your Northwind account to reach its Product workspace.'])
})
