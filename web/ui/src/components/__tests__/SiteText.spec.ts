import { expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import SiteText from '../SiteText.vue'

it('gives each site a line names its icon, the words as they are', () => {
  const w = mount(SiteText, {
    props: { text: 'Use another AniList entry, not AniLists or Kitsu' },
    global: { stubs: { SiteText: false } }
  })
  expect(w.text()).toBe('Use another AniList entry, not AniLists or Kitsu')
  expect(w.findAll('.text-nowrap').map((x) => x.text())).toEqual(['AniList', 'Kitsu'])
})
