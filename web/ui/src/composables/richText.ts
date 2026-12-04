import DOMPurify from 'dompurify'

// a site's description (AniList's <br>, <i>, links) as safe html: only these tags, only
// href, links open in a new tab; plain text keeps its line breaks
const tags = ['br', 'p', 'i', 'em', 'b', 'strong', 'u', 's', 'a', 'ul', 'ol', 'li', 'blockquote']

const purify = DOMPurify()
purify.addHook('afterSanitizeAttributes', (node) => {
  if (node.tagName === 'A') {
    node.setAttribute('target', '_blank')
    node.setAttribute('rel', 'noopener noreferrer')
  }
})

const escape = (s: string) => s.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`)

export function richText(s: string): string {
  if (!/<[a-z][^>]*>/i.test(s)) return escape(s).replace(/\n/g, '<br>')
  return purify.sanitize(s, { ALLOWED_TAGS: tags, ALLOWED_ATTR: ['href', 'target', 'rel'] })
}
