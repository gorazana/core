import { render, screen } from '@testing-library/react'
import { it, expect, vi } from 'vitest'
import PublicLayout from './PublicLayout'
vi.mock('@inertiajs/react', () => ({
  Head: ({ children }: { children: React.ReactNode }) => <>{children}</>,
  usePage: () => ({ props: {} }),
}))
it('has no industry branding defaults and restores workspace/theme on exit', () => {
  document.body.classList.add('ui-ws')
  document.documentElement.dataset.uiTheme = 'dark'
  const v = render(
    <PublicLayout>
      <main>
        <h1>Application</h1>
      </main>
    </PublicLayout>,
  )
  expect(screen.getByRole('heading')).toHaveTextContent('Application')
  expect(v.container.textContent).toBe('Application')
  expect(document.body).not.toHaveClass('ui-ws')
  expect(document.documentElement.dataset.uiTheme).toBe('light')
  v.unmount()
  expect(document.body).toHaveClass('ui-ws')
  expect(document.documentElement.dataset.uiTheme).toBe('dark')
  document.body.classList.remove('ui-ws')
  delete document.documentElement.dataset.uiTheme
})

const branding = {
  name: 'Product',
  eyebrow: 'Welcome',
  headline: ['One place for', 'your work.'],
  intro: ['Sign in.'],
  tagline: 'Secure workspace',
  footer: 'Your work, in one place.',
}

it('the branded frame follows the system colour scheme and draws the brand artwork', () => {
  document.documentElement.dataset.uiTheme = 'light'
  const v = render(<PublicLayout branding={branding}><p>Form</p></PublicLayout>)
  expect(document.documentElement.dataset.uiTheme).toBe('system')
  const panel = v.container.querySelector('.ui-auth-brand') as HTMLElement
  expect(panel.querySelector('.ui-auth-art')).toHaveAttribute('aria-hidden', 'true')
  expect(panel.querySelector('img.ui-auth-mark')).toHaveAttribute('src', '/brand/identity/mark.svg')
  expect(panel).not.toHaveAttribute('data-tenant')
  expect(screen.getByRole('link', { name: 'Product home' })).toBeInTheDocument()
  v.unmount()
  expect(document.documentElement.dataset.uiTheme).toBe('light')
  delete document.documentElement.dataset.uiTheme
})

it('on a tenant host the tenant name and logo lead, the product stays in the panel footer', () => {
  const v = render(
    <PublicLayout branding={{ ...branding, tenant: { name: 'Northwind', logoUrl: '/tenant-logo?v=1' } }}>
      <p>Form</p>
    </PublicLayout>,
  )
  const panel = v.container.querySelector('.ui-auth-brand') as HTMLElement
  expect(panel).toHaveAttribute('data-tenant')
  expect(panel.querySelector('.ui-auth-logo img')).toHaveAttribute('src', '/tenant-logo?v=1')
  expect(panel.querySelector('img.ui-auth-mark')).toBeNull()
  expect(screen.getByRole('link', { name: 'Northwind home' })).toHaveTextContent('Northwind')
  expect(panel.querySelector('.ui-auth-brand-footer')).toHaveTextContent('Product')
  v.unmount()
  delete document.documentElement.dataset.uiTheme
})
