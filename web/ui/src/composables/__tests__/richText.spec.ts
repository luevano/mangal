import { describe, expect, it } from 'vitest'
import { richText } from '../richText'

describe('richText', () => {
  it('keeps the formatting', () => {
    expect(richText('One <i>two</i><br><b>three</b>')).toBe('One <i>two</i><br><b>three</b>')
  })
  it('drops scripts, handlers and javascript links', () => {
    const out = richText('<img src=x onerror="alert(1)"><script>alert(2)</script><a href="javascript:alert(3)" onclick="x()">a</a><i style="color:red">i</i>')
    expect(out).not.toMatch(/script|onerror|onclick|javascript|style|img/)
    expect(out).toContain('<i>i</i>')
  })
  it('opens links in a new tab', () => {
    expect(richText('<a href="https://example.org">x</a>')).toBe('<a href="https://example.org" target="_blank" rel="noopener noreferrer">x</a>')
  })
  it('escapes plain text, keeping its line breaks', () => {
    expect(richText('a < b\nc')).toBe('a &#60; b<br>c')
  })
})
