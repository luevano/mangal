import { describe, expect, it } from 'vitest'

// every colour lives in the theme layer (assets/theme/, docs/ui-decisions.md "Themes"):
// components, views and main.css use its tokens (or Bootstrap's --bs-* vars), never a literal
const files = import.meta.glob(['/src/**/*.{vue,ts,css}', '!/src/assets/theme/**'], {
  query: '?raw',
  import: 'default',
  eager: true
}) as Record<string, string>

const hex = /(?<![\w&/#])#(?:[0-9a-f]{8}|[0-9a-f]{6}|[0-9a-f]{3,4})(?![\w-])(?!\s*>)/gi
const fn = /\b(?:rgba?|hsla?|hwb|lab|lch|oklab|oklch)\(/gi
const named = /(?<![\w-])(?:white|black)(?![\w-])/gi

// the CSS a file holds: a .vue's style blocks, a .css whole; masks are alpha, not colour
const css = (path: string, src: string) =>
  (path.endsWith('.css')
    ? src
    : [...src.matchAll(/<style[^>]*>([\s\S]*?)<\/style>/g)].map((m) => m[1]).join('\n')
  ).replace(/mask[\w-]*:[^;]*;/g, '')

function literals(path: string, src: string): string[] {
  const code = src.replace(/\/\*[\s\S]*?\*\//g, '').replace(/^\s*\/\/.*$/gm, '')
  return [
    ...(code.match(hex) ?? []),
    ...(code.match(fn) ?? []),
    ...(css(path, code).match(named) ?? [])
  ]
}

describe('theme', () => {
  it('scans the sources', () => {
    expect(Object.keys(files).length).toBeGreaterThan(100)
    expect(Object.keys(files).some((p) => p.includes('/assets/theme/'))).toBe(false)
  })

  it('has no colour outside the theme files', () => {
    const found = Object.entries(files)
      .filter(([p]) => !p.includes('/__tests__/') && !p.endsWith('/api/mangal.ts'))
      .flatMap(([p, src]) => literals(p, src).map((l) => `${p}: ${l}`))
    expect(found).toEqual([])
  })

  it('catches a literal', () => {
    expect(
      literals('x.css', '.a { color: #fff; background: rgb(0 0 0); border-color: white }')
    ).toEqual(['#fff', 'rgb(', 'white'])
    expect(literals('x.vue', '<template #add><a href="#/library">#1</a></template>')).toEqual([])
  })
})
