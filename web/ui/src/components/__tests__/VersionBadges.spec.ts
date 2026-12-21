import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import VersionBadges from '../VersionBadges.vue'

const v = { id: 1, download: '/m/1.cbz', format: 'CBZ', size: 1, created: '' }

describe('VersionBadges', () => {
  it('the kind, and in use on the active one; one look, never a button', () => {
    setActivePinia(createPinia())
    for (const [kind, word] of [
      ['original', 'original'],
      ['provider', ''],
      ['repack', 'processed']
    ]) {
      const w = mount(VersionBadges, { props: { version: { ...v, kind: kind! } } })
      // another provider's version: no badge, the Provider column names it
      expect(w.find('[data-test=version-kind]').exists()).toBe(!!word)
      if (word) expect(w.find('[data-test=version-kind]').text()).toBe(word)
      expect(w.find('[data-test=version-in-use]').exists()).toBe(false)
      expect(w.find('button').exists()).toBe(false)
    }
    const active = mount(VersionBadges, {
      props: {
        version: { ...v, kind: 'provider', provider: 'q', manga_title: 'B (Colored)', active: true }
      }
    })
    expect(active.find('[data-test=version-in-use]').text()).toBe('in use')
    expect(active.text()).not.toContain('other provider')
    expect(active.attributes('title')).toBe('From q: B (Colored)')
  })
})
