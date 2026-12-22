import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import client from '@/api/client'
import PlanDialog from '@/components/PlanDialog.vue'
import { fillSpec } from '@/composables/fill'
import { usePlan } from '@/stores/plan'

afterEach(() => vi.restoreAllMocks())

it('gets the chapters ticked in the plan, every one at first', async () => {
  setActivePinia(createPinia())
  const bodies: unknown[] = []
  vi.spyOn(client, 'GET').mockResolvedValue({ data: [], response: new Response() } as never)
  vi.spyOn(client, 'POST').mockImplementation((async (_: string, init: { body: unknown }) => {
    bodies.push(init.body)
    return {
      data: {
        provider: 'a',
        manga_id: 'm',
        manga_title: 'Berserk',
        folder: 'Berserk',
        from: 'b',
        found: [1, 2, 2.5].map((number) => ({ number, title: '' })),
        not_found: [{ number: 9, title: '' }],
        downloaded: [],
        lines: [],
        format: 'CBZ'
      },
      response: new Response()
    }
  }) as never)
  const plan = usePlan()
  const w = mount(PlanDialog, { attachTo: document.body, global: { stubs: { RouterLink: true } } })
  const open = async () => {
    await plan.open(fillSpec('a', () => ({ manga_id: 'm', from: 'b' }), 'Berserk'))
    await flushPromises()
  }
  const all = () => document.querySelector<HTMLInputElement>('[data-test=select-all]')!
  const row = (n: string) => document.getElementById(`fetch-${n}`) as HTMLInputElement
  const button = () => document.querySelector<HTMLButtonElement>('[data-test=plan-apply]')!
  const click = async (el: HTMLElement) => (el.click(), await flushPromises())

  await open()
  expect(all().checked).toBe(true)
  await click(button())
  expect(bodies[1]).toEqual({ manga_id: 'm', from: 'b' })

  await open()
  await click(row('2'))
  expect(document.body.textContent).toContain('2 of 3 selected')
  expect(button().textContent).toContain('(2)')
  await click(all())
  expect(button().disabled).toBe(true)
  await click(all())
  await click(row('1'))
  await click(button())
  expect(bodies[3]).toEqual({ manga_id: 'm', from: 'b', chapters: '2,2.5' })
  // ticking never planned again
  expect(bodies.length).toBe(4)
  w.unmount()
})
