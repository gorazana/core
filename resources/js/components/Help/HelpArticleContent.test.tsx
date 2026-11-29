import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import { HelpArticleContent } from './HelpArticleContent'

describe('Help article presentation', () => {
  it('keeps safe Markdown semantics and heading IDs without HTML injection', () => {
    const { container } = render(<HelpArticleContent html={'<h2 id="setting-up">Set up</h2><p>Read <a href="/account">your account</a>.</p><pre><code>saved &lt;value&gt;</code></pre><script>evil()</script><img src="/beacon" onerror="evil()"><p style="color:red" onclick="evil()">Safe text</p><a href="javascript:evil()">Bad link</a>'} />)
    expect(screen.getByRole('heading', { name: 'Set up' })).toHaveAttribute('id', 'setting-up')
    expect(screen.getByRole('link', { name: 'your account' })).toHaveAttribute('href', '/account')
    expect(screen.queryByRole('link', { name: 'Bad link' })).not.toBeInTheDocument()
    expect(container.querySelector('script,img,[style],[onclick]')).toBeNull()
    expect(screen.getByText('saved <value>')).toBeInTheDocument()
  })
})

it('scopes panel article IDs and fragment links away from the underlying page', () => {
  const { container } = render(<HelpArticleContent idPrefix="panel-" html={'<h2 id="setting-up">Set up</h2><a href="#setting-up">Jump to setup</a>'} />)
  expect(screen.getByRole('heading', { name: 'Set up' })).toHaveAttribute('id', 'panel-setting-up')
  expect(screen.getByRole('link', { name: 'Jump to setup' })).toHaveAttribute('href', '#panel-setting-up')
  expect(container.querySelector('#setting-up')).toBeNull()
})

it('omits the repeated source title under PageHeader while retaining deterministic targets', () => {
  const { container } = render(<><h1>Page title</h1><HelpArticleContent omitTitle html={'<h1 id="section-1">Source title</h1><h2 id="section-2">Details</h2><h1 id="section-3">Later heading</h1>'} /></>)
  expect(screen.getAllByRole('heading', { level: 1 })).toHaveLength(1)
  expect(screen.queryByText('Source title')).not.toBeInTheDocument()
  expect(container.querySelector('#section-1')).not.toBeNull()
  expect(screen.getByRole('heading', { name: 'Details' })).toHaveAttribute('id', 'section-2')
  expect(screen.getByRole('heading', { name: 'Later heading', level: 2 })).toHaveAttribute('id', 'section-3')
})
