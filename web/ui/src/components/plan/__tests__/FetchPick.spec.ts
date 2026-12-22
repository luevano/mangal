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
        found: [1, 2, 2.5].map((number) => ({
          number,
          title: '',
          volume: number === 1 ? 3 : undefined
        })),
        not_found: [{ number: 9, title: '' }],
        downloaded: [],
        lines: [],
        format: 'CBZ',
        listed: ['a', 'b'].map((provider, i) => ({
          provider,
          at: new Date(Date.now() - (i ? 300_000 : 600_000)).toISOString(),
          cache: 'shared'
        }))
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
  const row = (n: string) =>
    document.getElementById(`fetch-v${n === '1' ? 3 : 0}:${n}`) as HTMLInputElement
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

  // from kept lists, each with its age; refresh asks that site, what's unticked stays so
  await open()
  await click(row('2'))
  const ages = [...document.querySelectorAll('[data-test=found-age]')].map((a) => a.textContent)
  expect(ages).toEqual([expect.stringContaining('5'), expect.stringContaining('10')])
  await click(document.querySelectorAll<HTMLElement>('[data-test=refresh-found]')[1]!)
  expect(bodies[5]).toEqual({ manga_id: 'm', from: 'b', fresh: ['a'] })
  expect(row('2').checked).toBe(false)
  expect(plan.spec!.pick!.positions).toEqual(['v3:1', 'v0:2.5'])
  expect(row('1').checked).toBe(true)
  w.unmount()
})
