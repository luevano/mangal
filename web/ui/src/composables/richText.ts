import DOMPurify from 'dompurify'
import { marked } from 'marked'

// a site's description as safe html: AniList's html (<br>, <i>, links) as it is, anything
// else as markdown (MangaDex's **bold**, [links](…), plain text's line breaks); then only
// these tags, only href, links open in a new tab
const tags = [
  'br',
  'p',
  'i',
  'em',
  'b',
  'strong',
  'u',
  's',
  'del',
  'a',
  'ul',
  'ol',
  'li',
  'blockquote',
  'hr',
  'code',
  'h1',
  'h2',
  'h3',
  'h4',
  'h5',
  'h6'
]

const purify = DOMPurify()
purify.addHook('afterSanitizeAttributes', (node) => {
  if (node.tagName === 'A') {
    node.setAttribute('target', '_blank')
    node.setAttribute('rel', 'noopener noreferrer')
  }
})

export function richText(s: string): string {
  const html = /<[a-z][^>]*>/i.test(s) ? s : marked.parse(s, { async: false, breaks: true })
  return purify.sanitize(html, { ALLOWED_TAGS: tags, ALLOWED_ATTR: ['href', 'target', 'rel'] })
}
