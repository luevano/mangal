import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import CodeText from '../CodeText.vue'

const router = createRouter({
  history: createMemoryHistory(),
  routes: [{ path: '/', component: { template: '<div/>' } }]
})

describe('CodeText', () => {
  it('shows a manga arg sent as a reference ("#3 berserk") as its chip', () => {
    const w = mount(CodeText, {
      props: {
        code: 'plan.line.forget.manga',
        args: { manga: '#3 berserk', title: 'Berserk', path: '/l/Berserk' },
        english: 'en',
        refs: [{ id: 3, slug: 'berserk', title: 'Berserk' }]
      },
      global: { plugins: [router] }
    })
    expect(w.find('[data-test=manga-ref]').text()).toBe('3/berserk')
    expect(w.text()).toContain("its files aren't touched")
  })
})
