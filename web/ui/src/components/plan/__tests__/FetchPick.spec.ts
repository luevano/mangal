import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import client from '@/api/client'
import PlanDialog from '@/components/PlanDialog.vue'
import { fillSpec } from '@/composables/fill'
import { usePlan, type ChapterPick } from '@/stores/plan'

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

it("names a fill's chapters a side or one at a time, never planned again", async () => {
  setActivePinia(createPinia())
  const bodies: unknown[] = []
  vi.spyOn(client, 'GET').mockResolvedValue({ data: [], response: new Response() } as never)
  vi.spyOn(client, 'POST').mockImplementation((async (_: string, init: { body: never }) => {
    bodies.push(init.body)
    return {
      data: {
        provider: 'a',
        manga_id: 'm',
        manga_title: 'Berserk',
        folder: '/lib/a/Berserk',
        library_path: 'a/Berserk',
        from: 'b',
        found: [
          { number: 1, title: 'A1', own_title: 'A1', from_title: 'B1' },
          { number: 2, title: 'A2', own_title: 'A2', from_title: 'Chapter 2', from_plain: true },
          { number: 3, title: 'It’s On', own_title: 'It’s On', from_title: 'Chapter 3: its on' },
          { number: 4, title: 'Same', own_title: 'Same', from_title: 'Same' },
          { number: 5, title: 'B5', from_title: 'B5' }
        ],
        not_found: [],
        downloaded: [],
        lines: [],
        format: 'CBZ'
      },
      response: new Response()
    }
  }) as never)
  const plan = usePlan()
  const w = mount(PlanDialog, { attachTo: document.body, global: { stubs: { RouterLink: true } } })
  const $ = (test: string) => document.querySelector<HTMLInputElement>(`[data-test=${test}]`)!
  const theirs = (n: number) =>
    document.getElementById(`fetch-name-v0:${n}-true`) as HTMLInputElement | null
  const click = async (el: HTMLElement) => (el.click(), await flushPromises())
  await plan.open(fillSpec('a', () => ({ manga_id: 'm', from: 'b' }), 'Berserk'))
  await flushPromises()
  expect($('fetch-names-own').checked).toBe(true)
  // the same name, or only one: nothing to pick
  expect([theirs(4), theirs(5)]).toEqual([null, null])
  const marks = [...document.querySelectorAll('[data-test=fetch-alike]')].map((e) => e.textContent)
  expect(marks).toEqual(['≈', '='])

  await click($('fetch-names-from'))
  expect([1, 2, 3].map((n) => theirs(n)!.checked)).toEqual([true, false, true])
  // one of them back: neither side is picked whole
  await click(document.getElementById('fetch-name-v0:3-false')!)
  expect([$('fetch-names-own').checked, $('fetch-names-from').checked]).toEqual([false, false])
  // the path in the library, the whole one on a click
  expect($('file-chip').textContent).toBe('a/Berserk')
  await click($('file-chip'))
  expect($('file-chip').textContent).toBe('/lib/a/Berserk')
  await click($('plan-apply'))
  expect(bodies).toEqual([
    { manga_id: 'm', from: 'b' },
    { manga_id: 'm', from: 'b', from_titles: [1, 5] }
  ])
  w.unmount()
})

it('retitle: the picked chapters go as paths, a whole side leaves out the numbers', async () => {
  setActivePinia(createPinia())
  const dl = (n: number, title: string) => ({
    Path: `/l/${n}.cbz`,
    Chapter: n,
    ChapterTitle: title
  })
  const plan = usePlan()
  const pick: ChapterPick = {}
  await plan.open({
    title: 't',
    verb: 'v',
    pick,
    run: async () => ({
      applied: false,
      plan: {
        kind: 'retitle',
        hash: 'h',
        lines: [],
        detail: {
          provider: { id: 'p', name: 'P' },
          from: { id: 'b', title: 'B' },
          plan: {
            Manga: { ID: 1, Title: 'B' },
            Retitles: [1, 2].map((n) => ({
              Download: dl(n, `old ${n}`),
              Title: `new ${n}`,
              To: `/l/n${n}.cbz`,
              ComicInfo: false,
              Skip: ''
            })),
            Kept: [{ Download: dl(3, 'Casca'), Title: 'Chapter 3', Number: true }],
            Unmatched: null
          }
        }
      }
    })
  })
  const w = mount(PlanDialog, { attachTo: document.body, global: { stubs: { RouterLink: true } } })
  await flushPromises()
  const boxes = (row: number) => [
    ...document
      .querySelectorAll('[data-test=retitle-row]')
      [row]!.querySelectorAll<HTMLInputElement>('input[type=radio]')
  ]
  const click = async (el: Element | null) => {
    ;(el as HTMLElement).click()
    await flushPromises()
  }
  expect(pick.paths).toBeUndefined()
  await click(boxes(0)[0]!)
  await click(boxes(2)[1]!)
  expect(pick.paths).toEqual(['/l/2.cbz', '/l/3.cbz'])
  await click(document.querySelector('[data-test=retitle-side-now]'))
  expect(pick.paths).toEqual([])
  await click(document.querySelector('[data-test=retitle-side-theirs]'))
  // the plan's own pick again
  expect(pick.paths).toBeUndefined()
  w.unmount()
})
