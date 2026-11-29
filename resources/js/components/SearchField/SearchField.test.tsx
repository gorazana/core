import { act, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { SearchField } from './SearchField'
import { SEARCH_DEBOUNCE_MS } from './timing'

beforeEach(() => { vi.useFakeTimers() })
afterEach(() => { vi.useRealTimers() })

const type = (input: HTMLElement, ...values: string[]) => {
  for (const value of values) fireEvent.change(input, { target: { value } })
}

describe('SearchField (PERF-F10b)', () => {
  it('sends one search for a word typed quickly, after the shared debounce', () => {
    const onSearch = vi.fn()
    render(<SearchField id="q" label="Search people" onSearch={onSearch} />)
    const input = screen.getByRole('searchbox', { name: 'Search people' })
    type(input, 'a', 'ad', 'ada', 'adam')
    act(() => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS - 1) })
    expect(onSearch).not.toHaveBeenCalled()
    act(() => { vi.advanceTimersByTime(1) })
    expect(onSearch).toHaveBeenCalledTimes(1)
    expect(onSearch).toHaveBeenCalledWith('adam')
  })

  it('searches at once on Enter and does not send the pending search again', () => {
    const onSearch = vi.fn()
    render(<SearchField id="q" label="Search" onSearch={onSearch} />)
    const input = screen.getByRole('searchbox')
    type(input, 'ada')
    expect(fireEvent.keyDown(input, { key: 'Enter' })).toBe(false)
    expect(onSearch).toHaveBeenCalledWith('ada')
    act(() => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS * 2) })
    expect(onSearch).toHaveBeenCalledTimes(1)
  })

  it('sends nothing when only surrounding spaces change', () => {
    const onSearch = vi.fn()
    render(<SearchField id="q" label="Search" onSearch={onSearch} />)
    const input = screen.getByRole('searchbox')
    type(input, 'adam')
    act(() => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS) })
    type(input, 'adam ')
    act(() => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS) })
    expect(onSearch).toHaveBeenCalledTimes(1)
  })

  it('waits for the minimum length and clears at once', () => {
    const onSearch = vi.fn()
    const onValueChange = vi.fn()
    render(<SearchField id="q" label="Search" value="ada" onSearch={onSearch} onValueChange={onValueChange} />)
    const input = screen.getByRole('searchbox')
    type(input, 'a')
    expect(onValueChange).toHaveBeenLastCalledWith('a')
    act(() => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS) })
    expect(onSearch).not.toHaveBeenCalled()
    type(input, '')
    expect(onSearch).toHaveBeenCalledWith('')
    type(input, 'ad')
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }))
    expect(onSearch).toHaveBeenLastCalledWith('')
    expect(onSearch).toHaveBeenCalledTimes(1)
    expect(input).toHaveValue('')
  })

  it('reports nothing while an input method composes and holds Enter back', () => {
    const onSearch = vi.fn()
    const onValueChange = vi.fn()
    const submit = vi.fn((event: Event) => event.preventDefault())
    render(<form onSubmit={(event) => submit(event.nativeEvent)}><SearchField id="q" label="Search" onSearch={onSearch} onValueChange={onValueChange} /></form>)
    const input = screen.getByRole('searchbox')
    fireEvent.compositionStart(input)
    type(input, 'k', 'ka')
    act(() => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS) })
    expect(fireEvent.keyDown(input, { key: 'Enter', keyCode: 229 })).toBe(false)
    expect(onSearch).not.toHaveBeenCalled()
    expect(onValueChange).not.toHaveBeenCalled()
    expect(submit).not.toHaveBeenCalled()
    type(input, 'か')
    fireEvent.compositionEnd(input)
    expect(onValueChange).toHaveBeenCalledTimes(1)
    expect(onValueChange).toHaveBeenLastCalledWith('か')
    // A change after compositionend (Safari) is not reported twice.
    type(input, 'か')
    expect(onValueChange).toHaveBeenCalledTimes(1)
    act(() => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS) })
    expect(onSearch).not.toHaveBeenCalled() // one code point is below the minimum
    type(input, 'かな')
    act(() => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS) })
    expect(onSearch).toHaveBeenCalledTimes(1)
    expect(onSearch).toHaveBeenCalledWith('かな')
  })

  it('keeps focus in the field after the clear button', () => {
    render(<SearchField id="q" label="Search" defaultValue="ada" clearLabel="Clear people search" />)
    const input = screen.getByRole('searchbox')
    fireEvent.click(screen.getByRole('button', { name: 'Clear people search' }))
    expect(input).toHaveValue('')
    expect(input).toHaveFocus()
    expect(screen.queryByRole('button', { name: 'Clear people search' })).toBeNull()
  })

  it("focuses with '/' outside editable fields, and the last mounted owner wins", () => {
    render(<><input aria-label="Other" /><SearchField id="one" label="First" shortcut /><SearchField id="two" label="Second" shortcut /></>)
    const other = screen.getByRole('textbox', { name: 'Other' })
    other.focus()
    fireEvent.keyDown(other, { key: '/' })
    expect(other).toHaveFocus()
    fireEvent.keyDown(window, { key: '/' })
    expect(screen.getByRole('searchbox', { name: 'Second' })).toHaveFocus()
  })

  it('marks a busy search without hiding anything', () => {
    const { container, rerender } = render(<SearchField id="q" label="Search" busy />)
    const field = container.querySelector('.ui-search-field')!
    expect(field).toHaveAttribute('aria-busy', 'true')
    expect(field).toHaveAttribute('data-ui-busy')
    rerender(<SearchField id="q" label="Search" />)
    expect(field).not.toHaveAttribute('aria-busy')
  })

  it('with live={false} searches only on Enter and clear', () => {
    const onSearch = vi.fn()
    render(<SearchField id="q" label="Search" live={false} minLength={1} onSearch={onSearch} />)
    const input = screen.getByRole('searchbox')
    type(input, 'tree')
    act(() => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS * 2) })
    expect(onSearch).not.toHaveBeenCalled()
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(onSearch).toHaveBeenCalledWith('tree')
    fireEvent.click(screen.getByRole('button', { name: 'Clear search' }))
    expect(onSearch).toHaveBeenLastCalledWith('')
  })

  it('without onSearch lets Enter submit its GET form', () => {
    const submit = vi.fn((event: React.FormEvent<HTMLFormElement>) => {
      event.preventDefault()
      return new FormData(event.currentTarget).get('q')
    })
    render(<form method="get" onSubmit={submit}><SearchField id="q" name="q" label="Search" defaultValue="old" /><button type="submit">Go</button></form>)
    const input = screen.getByRole('searchbox')
    type(input, 'roles')
    expect(fireEvent.keyDown(input, { key: 'Enter' })).toBe(true)
    fireEvent.click(screen.getByRole('button', { name: 'Go' }))
    expect(submit).toHaveReturnedWith('roles')
  })

  it("leaves Enter to a caller that prevents it (a palette or picker)", () => {
    const onSearch = vi.fn()
    render(<SearchField id="q" label="Search" onSearch={onSearch} onKeyDown={(event) => { if (event.key === 'Enter') event.preventDefault() }} />)
    const input = screen.getByRole('searchbox')
    type(input, 'ada')
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(onSearch).not.toHaveBeenCalled()
    act(() => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS) })
    expect(onSearch).toHaveBeenCalledTimes(1)
  })

  it('replaces the text when the controlled value changes from outside and drops the pending search', () => {
    const onSearch = vi.fn()
    const { rerender } = render(<SearchField id="q" label="Search" value="" onSearch={onSearch} />)
    const input = screen.getByRole('searchbox')
    type(input, 'ada')
    rerender(<SearchField id="q" label="Search" value="grace" onSearch={onSearch} />)
    expect(input).toHaveValue('grace')
    act(() => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS) })
    expect(onSearch).not.toHaveBeenCalled()
  })

  it('keeps newer typing when a page echoes the query it was sent', () => {
    const onSearch = vi.fn()
    const { rerender } = render(<SearchField id="q" label="Search" value="" onSearch={onSearch} />)
    const input = screen.getByRole('searchbox')
    type(input, 'foo')
    act(() => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS) })
    expect(onSearch).toHaveBeenLastCalledWith('foo')
    type(input, 'foo ba')
    // The server's answer for 'foo' arrives while the person is still typing.
    rerender(<SearchField id="q" label="Search" value="foo" onSearch={onSearch} />)
    expect(input).toHaveValue('foo ba')
    act(() => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS) })
    expect(onSearch).toHaveBeenLastCalledWith('foo ba')
    expect(onSearch).toHaveBeenCalledTimes(2)
  })

  it("does not pass an input method's keys to the caller's onKeyDown", () => {
    const onKeyDown = vi.fn()
    render(<SearchField id="q" label="Search" onSearch={vi.fn()} onKeyDown={onKeyDown} />)
    const input = screen.getByRole('searchbox')
    fireEvent.compositionStart(input)
    for (const key of ['ArrowDown', 'Backspace', 'Enter']) fireEvent.keyDown(input, { key, keyCode: 229 })
    expect(onKeyDown).not.toHaveBeenCalled()
    fireEvent.compositionEnd(input)
    fireEvent.keyDown(input, { key: 'ArrowDown' })
    expect(onKeyDown).toHaveBeenCalledTimes(1)
  })

  it('renders only the label and input in the bare variant', () => {
    const { container } = render(<form><SearchField id="site" variant="bare" label="Search the site" labelClassName="ui-site-visually-hidden" /></form>)
    expect(container.querySelector('form > label.ui-site-visually-hidden')).not.toBeNull()
    expect(container.querySelector('form > input[type="search"]')).not.toBeNull()
    expect(container.querySelector('.ui-search-field')).toBeNull()
  })
})
