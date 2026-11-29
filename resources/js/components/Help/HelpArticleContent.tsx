import { createElement, useMemo, type ReactNode } from 'react'
import { Link } from '@inertiajs/react'

const tags = new Set(['h1', 'h2', 'h3', 'h4', 'h5', 'h6', 'p', 'ul', 'ol', 'li', 'pre', 'code', 'strong', 'em', 'a', 'br'])
function safeHref(raw: string | null): string | undefined {
  if (!raw || raw.startsWith('//') || raw.includes('\\')) return undefined
  if (raw.startsWith('#')) return /^#[a-z0-9_-]+$/i.test(raw) ? raw : undefined
  try {
    const url = new URL(raw, window.location.origin)
    if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) return undefined
    return raw.startsWith('/') || /^https?:\/\//i.test(raw) ? raw : undefined
  } catch { return undefined }
}
/** Render the first-party Markdown subset as React nodes; no innerHTML sink. */
export function HelpArticleContent({ html, idPrefix = '', omitTitle = false }: { html: string; idPrefix?: string; omitTitle?: boolean }) {
  const content = useMemo(() => {
    const document = new DOMParser().parseFromString(html, 'text/html')
    let titleOmitted = false
    const renderNode = (node: Node, key: string): ReactNode => {
      if (node.nodeType === Node.TEXT_NODE) return node.textContent
      if (!(node instanceof Element)) return null
      const tag = node.tagName.toLowerCase()
      if (!tags.has(tag)) return null
      const children = Array.from(node.childNodes).map((child, index) => renderNode(child, `${key}-${index}`))
      const id = /^[a-z0-9_-]+$/i.test(node.id) ? idPrefix + node.id : undefined
      if (tag === 'a') {
        const rawHref = safeHref(node.getAttribute('href'))
        const href = rawHref?.startsWith('#') ? `#${idPrefix}${rawHref.slice(1)}` : rawHref
        if (!href) return <span key={key}>{children}</span>
        return href.startsWith('/') ? <Link key={key} href={href}>{children}</Link> : <a key={key} href={href}>{children}</a>
      }
      if (omitTitle && tag === 'h1' && !titleOmitted) { titleOmitted = true; return <span key={key} id={id} aria-hidden="true" /> }
      return createElement(tag === 'h1' && omitTitle ? 'h2' : tag, { key, id }, tag === 'br' ? undefined : children)
    }
    return Array.from(document.body.childNodes).map((node, index) => renderNode(node, String(index)))
  }, [html, idPrefix, omitTitle])
  return <div className="ui-help-prose">{content}</div>
}
