import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import ExternalLink from '../ExternalLink.vue'

describe('ExternalLink', () => {
  it('opens outside in a new tab, its text then the icon', () => {
    const w = mount(ExternalLink, {
      props: { href: 'https://anilist.co/manga/1' },
      slots: { default: 'AniList 1' }
    })
    expect(w.attributes('href')).toBe('https://anilist.co/manga/1')
    expect(w.attributes('target')).toBe('_blank')
    expect(w.attributes('rel')).toBe('noopener noreferrer')
    expect(w.text()).toBe('AniList 1')
    expect(w.find('.bi-box-arrow-up-right').classes()).toContain('ms-1')
  })

  it('without text is the icon alone', () => {
    const w = mount(ExternalLink, {
      props: { href: 'https://x' },
      attrs: { title: 'The chapter on its site' }
    })
    expect(w.find('.bi-box-arrow-up-right').classes()).not.toContain('ms-1')
    expect(w.attributes('title')).toBe('The chapter on its site')
  })
})
