import { expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import UnavailableBadge from '../UnavailableBadge.vue'

it('red when nobody can read it there, yellow otherwise, a link only to a web page', () => {
  const badge = (reason: string, url?: string) =>
    mount(UnavailableBadge, { props: { reason, url } }).find('[data-test=unavailable]')
  expect(badge('retired').classes()).toContain('text-bg-danger')
  expect(badge('0 pages').classes()).toContain('text-bg-danger')
  expect(badge('external').classes()).toContain('text-bg-warning')
  expect(badge('external', 'https://x.test/1').attributes()).toMatchObject({
    href: 'https://x.test/1',
    target: '_blank'
  })
  expect(badge('external', 'javascript:alert(1)').attributes('href')).toBeUndefined()
})
