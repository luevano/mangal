import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import SizeWithVersions from '@/components/SizeWithVersions.vue'

describe('SizeWithVersions', () => {
  it('a chapter: in use, all its versions muted, the tooltip counts them', () => {
    const w = mount(SizeWithVersions, { props: { size: 48e6, all: 131e6, others: 2 } })
    expect(w.text()).toBe('48 MB (131 MB)')
    expect(w.find('[data-test=size-all]').classes()).toContain('text-secondary')
    expect(w.attributes('title')).toBe('48 MB in use; 131 MB with its 2 other versions')
    expect(
      mount(SizeWithVersions, { props: { size: 48e6, all: 60e6, others: 1 } }).attributes('title')
    ).toBe('48 MB in use; 60 MB with its 1 other version')
  })

  it('a total: the chapters in use, everything with versions', () => {
    const w = mount(SizeWithVersions, { props: { size: 1.2e9, all: 3.4e9 } })
    expect(w.text()).toBe('1.2 GB (3.4 GB)')
    expect(w.attributes('title')).toBe("1.2 GB in use; 3.4 GB with the chapters' other versions")
  })

  it('no versions: only the size, no tooltip; no size: nothing', () => {
    for (const all of [undefined, 48e6]) {
      const w = mount(SizeWithVersions, { props: { size: 48e6, all, others: 0 } })
      expect(w.text()).toBe('48 MB')
      expect(w.find('[data-test=size-all]').exists()).toBe(false)
      expect(w.attributes('title')).toBeUndefined()
    }
    expect(mount(SizeWithVersions, { props: {} }).text()).toBe('')
  })
})
