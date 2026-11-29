import { act, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { HomeHeader } from './HomeHeader'

vi.mock('@core/components/Help', () => ({ WelcomeChip: () => null }))
vi.mock('@inertiajs/react', () => ({
  usePage: () => ({ props: { i18n: { locale: 'en-GB', timeZone: 'Pacific/Auckland' } } }),
  Link: ({ children, href, ...props }: React.PropsWithChildren<{ href: string }>) => <a href={href} {...props}>{children}</a>,
}))

describe('HomeHeader clock', () => {
  afterEach(() => vi.useRealTimers())

  it('uses the reader time zone and updates after a minute', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-11-14T12:34:00Z'))
    const { container, unmount } = render(<HomeHeader realm="platform" product="Starter" actorName="Ada Example" arranging={false} canArrange={false} />)
    expect(screen.getByRole('heading', { level: 1 })).toHaveTextContent('Welcome, Ada')
    const clock = container.querySelector('time')!
    expect(clock).toHaveTextContent('Sunday, 15 November 2026 at 01:34')
    act(() => vi.advanceTimersByTime(60_000))
    expect(clock).toHaveTextContent('01:35')
    unmount()
    expect(vi.getTimerCount()).toBe(0)
  })
})
