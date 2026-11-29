import { act, fireEvent, render, screen, within } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest'
import { SEARCH_DEBOUNCE_MS } from '../SearchField/timing'
import { SearchPicker, type SearchPickerProps } from './SearchPicker'
import { localSource } from './sources'

type Person = { id: string; name: string; locked?: boolean }
const key = (p: Person) => p.id
const name = (p: Person) => p.name

type Pending = { text: string; signal: AbortSignal; resolve: (rows: Person[]) => void; reject: (error: Error) => void }
function controlledSource() {
  const pending: Pending[] = []
  const search = vi.fn((text: string, signal: AbortSignal) => new Promise<Person[]>((resolve, reject) => { pending.push({ text, signal, resolve, reject }) }))
  return { pending, search }
}

function Picker({ initial = [], ...props }: Partial<SearchPickerProps<Person>> & { initial?: Person[]; search: SearchPickerProps<Person>['search'] }) {
  const [value, setValue] = useState<Person[]>(initial)
  return <form><SearchPicker<Person> id="people" label="People" getKey={key} getLabel={name} value={value} onChange={setValue} {...props} /></form>
}

const settle = async () => { await act(async () => { vi.advanceTimersByTime(SEARCH_DEBOUNCE_MS) }) }

beforeEach(() => { vi.useFakeTimers() })
afterEach(() => { vi.useRealTimers() })

describe('SearchPicker (PERF-F10b)', () => {
  it('sends one request per word and names its options `${id}-option-${key}`', async () => {
    const { pending, search } = controlledSource()
    render(<Picker search={search} />)
    const input = screen.getByRole('combobox', { name: 'People' })
    for (const value of ['a', 'ad', 'ada']) fireEvent.change(input, { target: { value } })
    await settle()
    expect(search).toHaveBeenCalledTimes(1)
    expect(search.mock.calls[0]![0]).toBe('ada')
    await act(async () => { pending[0]!.resolve([{ id: '9007199254740993', name: 'Ada' }]) })
    const option = screen.getByRole('option', { name: 'Ada' })
    expect(option).toHaveAttribute('id', 'people-option-9007199254740993')
    expect(input).toHaveAttribute('aria-expanded', 'true')
    expect(input).toHaveAttribute('aria-controls', 'people-listbox')
    expect(input).toHaveAttribute('aria-autocomplete', 'list')
  })

  it('aborts the earlier request, ignores its late answer and keeps options while loading', async () => {
    const { pending, search } = controlledSource()
    render(<Picker search={search} />)
    const input = screen.getByRole('combobox')
    fireEvent.change(input, { target: { value: 'ad' } })
    await settle()
    await act(async () => { pending[0]!.resolve([{ id: '1', name: 'Ada' }]) })
    fireEvent.change(input, { target: { value: 'adam' } })
    await settle()
    expect(pending[1]!.text).toBe('adam')
    // The previous answer stays visible while the next one loads.
    expect(screen.getByRole('option', { name: 'Ada' })).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('Searching…')
    fireEvent.change(input, { target: { value: 'adams' } })
    await settle()
    expect(pending[1]!.signal.aborted).toBe(true)
    await act(async () => { pending[2]!.resolve([{ id: '3', name: 'Adams' }]) })
    await act(async () => { pending[1]!.resolve([{ id: '2', name: 'Adam' }]) })
    expect(screen.getByRole('option', { name: 'Adams' })).toBeInTheDocument()
    expect(screen.queryByRole('option', { name: 'Adam' })).toBeNull()
  })

  it('shows the empty and error states and retries', async () => {
    const { pending, search } = controlledSource()
    render(<Picker search={search} />)
    const input = screen.getByRole('combobox')
    fireEvent.change(input, { target: { value: 'zz' } })
    await settle()
    await act(async () => { pending[0]!.resolve([]) })
    expect(screen.getByRole('status')).toHaveTextContent('No matches.')
    fireEvent.change(input, { target: { value: 'zzz' } })
    await settle()
    await act(async () => { pending[1]!.reject(new Error('offline')) })
    expect(screen.getByRole('status')).toHaveTextContent('The search could not be completed.')
    fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
    expect(search).toHaveBeenCalledTimes(3)
    await act(async () => { pending[2]!.resolve([{ id: '1', name: 'Zz' }]) })
    expect(screen.getByRole('option', { name: 'Zz' })).toBeInTheDocument()
  })

  it('moves with wrapping arrows, picks with Enter without submitting and closes on Escape only', async () => {
    const submit = vi.fn((event: React.FormEvent) => event.preventDefault())
    const outer = vi.fn()
    const search = localSource<Person>([{ id: '1', name: 'Ada' }, { id: '2', name: 'Adam' }, { id: '3', name: 'Adele' }], name)
    function Host() {
      const [value, setValue] = useState<Person[]>([])
      return <><form onSubmit={submit}><SearchPicker<Person> id="p" label="People" search={search} getKey={key} getLabel={name} value={value} onChange={setValue} delay={0} /></form><output>{value.map(name).join(',')}</output></>
    }
    // A surrounding Drawer listens for Escape on the document.
    document.addEventListener('keydown', outer)
    onTestFinished(() => document.removeEventListener('keydown', outer))
    render(<Host />)
    const input = screen.getByRole('combobox')
    fireEvent.change(input, { target: { value: 'ad' } })
    await act(async () => {})
    expect(input).toHaveAttribute('aria-activedescendant', 'p-option-1')
    fireEvent.keyDown(input, { key: 'ArrowUp' })
    expect(input).toHaveAttribute('aria-activedescendant', 'p-option-3')
    fireEvent.keyDown(input, { key: 'ArrowDown' })
    expect(input).toHaveAttribute('aria-activedescendant', 'p-option-1')
    fireEvent.keyDown(input, { key: 'ArrowDown' })
    expect(screen.getByRole('option', { name: 'Adam' })).toHaveAttribute('aria-selected', 'true')
    expect(fireEvent.keyDown(input, { key: 'Enter' })).toBe(false)
    expect(submit).not.toHaveBeenCalled()
    expect(screen.getByText('Adam', { selector: 'output' })).toBeInTheDocument()
    expect(input).toHaveValue('')
    fireEvent.change(input, { target: { value: 'ad' } })
    await act(async () => {})
    expect(input).toHaveAttribute('aria-expanded', 'true')
    outer.mockClear()
    fireEvent.keyDown(input, { key: 'Escape' })
    expect(input).toHaveAttribute('aria-expanded', 'false')
    expect(outer).not.toHaveBeenCalled()
    fireEvent.keyDown(input, { key: 'Escape' })
    expect(outer).toHaveBeenCalledTimes(1)
  })

  it('in multiple mode shows chips with named remove buttons, hides chosen options and locks disabled items', async () => {
    const people = [{ id: '1', name: 'Ada' }, { id: '2', name: 'Adam' }, { id: '3', name: 'Adele', locked: true }]
    render(<Picker search={localSource(people, name)} multiple initial={[people[2]!]} isDisabled={(p) => !!p.locked} name="people[]" delay={0} minLength={0} browse />)
    const input = screen.getByRole('combobox')
    const chips = () => within(screen.getByRole('list', { name: 'People' }))
    expect(chips().queryByRole('button', { name: 'Remove Adele' })).toBeNull()
    fireEvent.focus(input)
    await act(async () => {})
    expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['Ada', 'Adam'])
    fireEvent.mouseDown(screen.getByRole('option', { name: 'Ada' }))
    fireEvent.mouseDown(screen.getByRole('option', { name: 'Adam' }))
    expect(chips().getAllByRole('listitem').map((li) => li.textContent)).toEqual(['Adele', 'Ada', 'Adam'])
    expect([...document.querySelectorAll<HTMLInputElement>('input[type="hidden"][name="people[]"]')].map((i) => i.value)).toEqual(['3', '1', '2'])
    fireEvent.click(chips().getByRole('button', { name: 'Remove Ada' }))
    expect(chips().getAllByRole('listitem').map((li) => li.textContent)).toEqual(['Adele', 'Adam'])
    fireEvent.keyDown(input, { key: 'Backspace' })
    expect(chips().getAllByRole('listitem').map((li) => li.textContent)).toEqual(['Adele'])
    // The locked last item stays.
    fireEvent.keyDown(input, { key: 'Backspace' })
    expect(chips().getAllByRole('listitem').map((li) => li.textContent)).toEqual(['Adele'])
  })

  it('in single mode replaces the selection', async () => {
    const people = [{ id: '1', name: 'Ada' }, { id: '2', name: 'Grace' }]
    render(<Picker search={localSource(people, name)} initial={[people[0]!]} delay={0} minLength={0} browse name="owner" />)
    fireEvent.focus(screen.getByRole('combobox'))
    await act(async () => {})
    fireEvent.mouseDown(screen.getByRole('option', { name: 'Grace' }))
    expect(within(screen.getByRole('list', { name: 'People' })).getAllByRole('listitem').map((li) => li.textContent)).toEqual(['Grace'])
    expect([...document.querySelectorAll<HTMLInputElement>('input[type="hidden"][name="owner"]')].map((i) => i.value)).toEqual(['2'])
  })

  it('browses a local list from an empty query and filters without a request delay', async () => {
    const people = [{ id: '1', name: 'Ada' }, { id: '2', name: 'Grace' }]
    render(<Picker search={localSource(people, name)} delay={0} minLength={0} browse />)
    const input = screen.getByRole('combobox')
    fireEvent.keyDown(input, { key: 'ArrowDown' })
    await act(async () => {})
    expect(screen.getAllByRole('option')).toHaveLength(2)
    fireEvent.change(input, { target: { value: 'gr' } })
    await act(async () => {})
    expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['Grace'])
  })

  it('ignores Enter, the arrows and Backspace while an input method composes', async () => {
    const people = [{ id: '1', name: 'Ada' }, { id: '2', name: 'Adam' }]
    render(<Picker search={localSource(people, name)} multiple initial={[{ id: '9', name: 'Grace' }]} delay={0} minLength={0} browse />)
    const input = screen.getByRole('combobox')
    fireEvent.focus(input)
    await act(async () => {})
    expect(input).toHaveAttribute('aria-activedescendant', 'people-option-1')
    fireEvent.compositionStart(input)
    fireEvent.keyDown(input, { key: 'ArrowDown', keyCode: 229 })
    expect(input).toHaveAttribute('aria-activedescendant', 'people-option-1')
    fireEvent.keyDown(input, { key: 'Enter', keyCode: 229 })
    fireEvent.keyDown(input, { key: 'Backspace', keyCode: 229 })
    const chips = within(screen.getByRole('list', { name: 'People' }))
    expect(chips.getAllByRole('listitem').map((li) => li.textContent)).toEqual(['Grace'])
  })

  it('does not let Enter pick a result of an earlier text', async () => {
    const { pending, search } = controlledSource()
    render(<Picker search={search} />)
    const input = screen.getByRole('combobox')
    fireEvent.change(input, { target: { value: 'ada' } })
    await settle()
    await act(async () => { pending[0]!.resolve([{ id: '1', name: 'Ada' }]) })
    expect(input).toHaveAttribute('aria-activedescendant', 'people-option-1')
    fireEvent.change(input, { target: { value: 'a' } })
    fireEvent.change(input, { target: { value: 'al' } })
    expect(input).not.toHaveAttribute('aria-activedescendant')
    fireEvent.keyDown(input, { key: 'Enter' })
    expect(screen.queryByRole('list', { name: 'People' })).toBeNull()
    // Enter searched 'al' at once instead.
    expect(pending[1]!.text).toBe('al')
  })

  it('keeps the browse list visible while typed text waits for the debounce', async () => {
    const { pending, search } = controlledSource()
    render(<Picker search={search} minLength={0} browse />)
    const input = screen.getByRole('combobox')
    fireEvent.focus(input)
    await act(async () => {})
    await act(async () => { pending[0]!.resolve([{ id: '1', name: 'Ada' }, { id: '2', name: 'Grace' }]) })
    fireEvent.change(input, { target: { value: 'g' } })
    await act(async () => {})
    expect(screen.getAllByRole('option')).toHaveLength(2)
    expect(search).toHaveBeenCalledTimes(1)
    await settle()
    expect(pending[1]!.text).toBe('g')
    expect(screen.getAllByRole('option')).toHaveLength(2)
    await act(async () => { pending[1]!.resolve([{ id: '2', name: 'Grace' }]) })
    expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['Grace'])
  })

  it('asks again when the source changes (other local items)', async () => {
    const { rerender } = render(<Picker search={localSource([{ id: '1', name: 'Ada' }], name)} delay={0} minLength={0} browse />)
    fireEvent.focus(screen.getByRole('combobox'))
    await act(async () => {})
    expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['Ada'])
    rerender(<Picker search={localSource([{ id: '1', name: 'Ada' }, { id: '2', name: 'Grace' }], name)} delay={0} minLength={0} browse />)
    await act(async () => {})
    expect(screen.getAllByRole('option').map((o) => o.textContent)).toEqual(['Ada', 'Grace'])
  })

  it("writes a chosen item's kind on its chip", () => {
    render(<Picker search={localSource<Person>([], name)} multiple initial={[{ id: 'u1', name: 'Finance' }]} chipKind={(p) => (p.id.startsWith('u') ? 'unit' : 'person')} />)
    expect(within(screen.getByRole('list', { name: 'People' })).getByRole('listitem')).toHaveAttribute('data-kind', 'unit')
  })
})

it('browses a permission-scoped paged source, appends without duplicates and cancels the next page on a new query', async () => {
  type Page = { rows: Person[]; nextPage?: number }
  const pending: { text: string; page: number; signal: AbortSignal; resolve: (data: Page) => void }[] = []
  const pageSearch = vi.fn((text: string, page: number, signal: AbortSignal) =>
    new Promise<Page>(resolve => { pending.push({ text, page, signal, resolve }) }))
  const search = vi.fn(async () => [])
  render(<Picker search={search} searchPage={pageSearch} minLength={0} browse multiple />)
  const input = screen.getByRole('combobox')
  fireEvent.focus(input)
  await act(async () => {})
  expect(pending[0]).toMatchObject({text:'',page:1})
  await act(async () => { pending[0]!.resolve({rows:[{id:'1',name:'Ada'}],nextPage:2}) })
  fireEvent.click(screen.getByRole('button',{name:'Load more results'}))
  await act(async () => { pending[1]!.resolve({rows:[{id:'1',name:'Ada'},{id:'2',name:'Grace'}],nextPage:3}) })
  expect(screen.getAllByRole('option')).toHaveLength(2)
  fireEvent.click(screen.getByRole('button',{name:'Load more results'}))
  fireEvent.change(input,{target:{value:'Zoe'}})
  await settle()
  expect(pending[2]!.signal.aborted).toBe(true)
  expect(pending[3]).toMatchObject({text:'Zoe',page:1})
  await act(async () => { pending[2]!.resolve({rows:[{id:'3',name:'Stale'}]}) })
  await act(async () => { pending[3]!.resolve({rows:[{id:'4',name:'Zoe'}]}) })
  expect(screen.getAllByRole('option').map(row=>row.textContent)).toEqual(['Zoe'])
})

it('browses local choices alphabetically in bounded windows', async () => {
  const items = Array.from({length:45}, (_,i) => ({id:String(i),name:'Person '+String(45-i).padStart(2,'0')}))
  render(<Picker search={localSource(items,name)} browse minLength={0} />)
  fireEvent.focus(screen.getByRole('combobox'))
  await act(async () => {})
  expect(screen.getAllByRole('option')).toHaveLength(20)
  expect(screen.getAllByRole('option')[0]).toHaveTextContent('Person 01')
  fireEvent.click(screen.getByRole('button',{name:'Load more results'}))
  expect(screen.getAllByRole('option')).toHaveLength(40)
  fireEvent.click(screen.getByRole('button',{name:'Load more results'}))
  expect(screen.getAllByRole('option')).toHaveLength(45)
  expect(screen.queryByRole('button',{name:'Load more results'})).toBeNull()
})


it('keeps checked people in the list and toggles them using keyboard and pointer', async () => {
  render(<Picker search={localSource([{id:'1',name:'Ada'},{id:'2',name:'Grace'}], name)} multiple checkOptions browse minLength={0} delay={0} />)
  const input=screen.getByRole('combobox')
  fireEvent.focus(input)
  await act(async()=>{})
  expect(screen.getByRole('listbox')).toHaveAttribute('aria-multiselectable','true')
  fireEvent.keyDown(input,{key:'Enter'})
  expect(screen.getByRole('option',{name:'Ada'})).toHaveAttribute('aria-selected','true')
  fireEvent.mouseDown(screen.getByRole('option',{name:'Grace'}))
  expect(screen.getByRole('option',{name:'Grace'})).toHaveAttribute('aria-selected','true')
  fireEvent.mouseDown(screen.getByRole('option',{name:'Ada'}))
  expect(screen.getByRole('option',{name:'Ada'})).toHaveAttribute('aria-selected','false')
})
