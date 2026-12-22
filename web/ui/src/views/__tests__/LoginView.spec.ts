import { expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { createMemoryHistory, createRouter } from 'vue-router'
import { useStatus } from '@/stores/status'
import LoginView from '../LoginView.vue'

// the app's session (events, jobs) starts on it: without it the page forwarded to stays dead
it('tells the app of a login found on the login page', async () => {
  const pinia = createPinia()
  setActivePinia(pinia)
  const st = useStatus()
  vi.spyOn(st, 'loadMe').mockImplementation(
    async () =>
      (st.me = { name: 'a', kind: 'user', scopes: [], admin: false, hide_unavailable: true })
  )
  const told = vi.fn()
  st.onLoginChange(told)
  const page = { template: '<i />' }
  const router = createRouter({
    history: createMemoryHistory(),
    routes: ['/login', '/watches'].map((path) => ({ path, component: page }))
  })
  await router.push('/login?next=/watches')
  mount(LoginView, { global: { plugins: [pinia, router] } })
  await flushPromises()
  expect(told).toHaveBeenCalledOnce()
  expect(router.currentRoute.value.fullPath).toBe('/watches')
})
