import { act, cleanup, render, screen, waitFor } from '@testing-library/react'
import { createRef } from 'react'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { CommandPalette, type CommandPaletteHandle } from './CommandPalette'
import type { ShellView } from '../../types/generated'

const shell = { apps: [], search: true } as unknown as ShellView
const people = {
  kind: 'directory.people', label: 'People', icon: 'members', total: 1, unavailable: false,
  results: [{ id: 'p1', kind: 'directory.people', title: 'Ada Lovelace', snippet: '', url: '/directory/people/p1' }],
}

function answer(body: unknown) {
  vi.stubGlobal('fetch', vi.fn(() => Promise.resolve({ ok: true, json: () => Promise.resolve(body) })))
}

async function search(query: string) {
  const ref = createRef<CommandPaletteHandle>()
  render(<CommandPalette ref={ref} shell={shell} productName="Product" />)
  // The status region is in the dialog before any search, so lines added to it are announced.
  const status = document.querySelector('[data-palette-status]')
  expect(status).toHaveAttribute('role', 'status')
  expect(status).toBeEmptyDOMElement()
  act(() => ref.current?.open(query))
  await waitFor(() => expect(screen.getByText('Ada Lovelace')).toBeInTheDocument(), { timeout: 2000 })
  return status
}

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

describe('CommandPalette', () => {
  it('says that some records could not be searched and still lists the results', async () => {
    answer({ groups: [people], incomplete: true })
    const status = await search('ada')
    await waitFor(() => expect(status).toHaveTextContent('Some records could not be searched.'))
    expect(screen.getByRole('option', { name: /Ada Lovelace/, hidden: true })).toBeInTheDocument()
  })

  it('shows no notice for a complete answer', async () => {
    answer({ groups: [people] })
    const status = await search('ada')
    expect(status).not.toHaveTextContent('Some records could not be searched.')
  })
})
