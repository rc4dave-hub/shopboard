import DOMPurify from 'dompurify'
import { marked } from 'marked'

let hooked = false

function ensureHook() {
  if (hooked) return
  hooked = true
  DOMPurify.addHook('afterSanitizeAttributes', (node) => {
    if (node.tagName === 'A') {
      node.setAttribute('rel', 'noreferrer noopener')
      node.setAttribute('target', '_blank')
    }
  })
}

export function Markdown({ text }: { text: string }) {
  ensureHook()
  const html = marked.parse(text, { async: false, gfm: true, breaks: true })
  const clean = DOMPurify.sanitize(html, { USE_PROFILES: { html: true } })
  return <div className="prose-shop text-sm leading-relaxed" dangerouslySetInnerHTML={{ __html: clean }} />
}
