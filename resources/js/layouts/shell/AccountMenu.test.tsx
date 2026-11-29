import { fireEvent, render } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import { AccountMenu } from './AccountMenu'
import type { ShellView } from '@core/types/generated'

vi.mock('@inertiajs/react', () => ({
  usePage: () => ({ props: {} }),
  Link: ({ href, children }: { href: string; children: React.ReactNode }) => <a href={href}>{children}</a>,
}))

it('uses the uploaded image in both account menu sizes with load-failure fallback', () => {
  const actor = { id: '7', name: 'Ada Lovelace', email: 'ada@example.test', initials: 'AL', avatarUrl: '/account/avatar/version' }
  const shell: ShellView = {
    actor, realm: 'platform', canSwitch: false, canViewHome: true, active: 'account', sidebarCollapsed: false, returnPath: '/account',
    settings: { theme: 'light', density: 'comfortable', showDock: true, showPinned: true, reduceMotion: false, dockApps: 3, columns: 4, tileSize: 'comfortable', tileLabels: true, homeApps: 8, arrange: true, showOverview: true, showUpdates: true, showRecent: true },
  }
  const { container } = render(<AccountMenu shell={shell} csrf="test" />)
  const images = container.querySelectorAll('.ui-avatar img')
  expect(images).toHaveLength(2)
  expect(images[0]?.parentElement).toHaveAttribute('data-size', 'sm')
  expect(images[1]?.parentElement).toHaveAttribute('data-size', 'lg')
  images.forEach((image) => {
    expect(image).toHaveAttribute('src', '/account/avatar/version')
    fireEvent.error(image)
  })
  expect(container.querySelectorAll('.ui-avatar img')).toHaveLength(0)
  expect([...container.querySelectorAll('.ui-avatar')].map((avatar) => avatar.textContent)).toEqual(['AL', 'AL'])
})
