import { describe, expect, it, vi } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import { useSlugRoute } from '../slugRoute'

const slug = ref<string>()
const Page = defineComponent({
  setup() {
    useSlugRoute(() => slug.value)
    return () => h('div')
  }
})

function setup() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/library/:id(\\d+)/:slug?', name: 'library-manga', component: Page }]
  })
  return router
}

describe('useSlugRoute', () => {
  it('replaces a stale or missing slug with the manga’s, no history entry; the id decides', async () => {
    const router = setup()
    slug.value = undefined
    await router.push('/library/11/old-name?tab=covers')
    const replace = vi.spyOn(router, 'replace')
    const push = vi.spyOn(router, 'push')
    mount({ template: '<RouterView />' }, { global: { plugins: [router] } })
    await flushPromises()
    // not loaded yet: left alone
    expect(router.currentRoute.value.fullPath).toBe('/library/11/old-name?tab=covers')
    slug.value = 'shingeki-no-kyojin'
    await flushPromises()
    expect(router.currentRoute.value.fullPath).toBe('/library/11/shingeki-no-kyojin?tab=covers')
    expect(replace).toHaveBeenCalledTimes(1)
    expect(push).not.toHaveBeenCalled()
    // the page kept, another stale slug in the url
    await router.push('/library/11/again-stale')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/library/11/shingeki-no-kyojin')
  })

  it('an old /library/:id link gets the slug; an empty slug drops it', async () => {
    const router = setup()
    slug.value = undefined
    await router.push('/library/11')
    mount({ template: '<RouterView />' }, { global: { plugins: [router] } })
    slug.value = 'berserk'
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/library/11/berserk')
    slug.value = ''
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/library/11')
  })
})
