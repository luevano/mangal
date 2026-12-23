import { afterEach, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

afterEach(() => vi.unstubAllGlobals())

it('shows what changes before setting, gets the missing in place, then sets them all', async () => {
  setActivePinia(createPinia())
  const NativeRequest = globalThis.Request
  vi.stubGlobal(
    'Request',
    class extends NativeRequest {
      constructor(input: RequestInfo | URL, init?: RequestInit) {
        super(
          typeof input === 'string' && input.startsWith('/') ? `http://localhost${input}` : input,
          init
        )
      }
    }
  )
  const posts: { path: string; body: { chapters: { number: number }[]; volume?: number } }[] = []
  vi.stubGlobal('fetch', async (raw: Request | string, init?: RequestInit) => {
    const input = typeof raw === 'string' ? new Request(raw, init) : raw
    const path = new URL(input.url).pathname
    if (input.method !== 'POST') return Response.json([])
    const body = await input.json()
    posts.push({ path: path.split('/volumes/')[1]!, body })
    if (!path.endsWith('/plan')) return Response.json({ volumes: [], loose: [] })
    const numbers = body.chapters.map((c: { number: number }) => c.number)
    return Response.json({
      changes: numbers.map((number: number) => ({ number, from: 0, to: body.volume ?? 1 })),
      same: 0,
      unknown: [],
      together: [4, 5].filter((n) => !numbers.includes(n)).map((number) => ({ number })),
      missing: [{ number: 5 }],
      files: [],
      checked: '2026-12-01T00:00:00Z'
    })
  })
  vi.resetModules()
  const { default: SetVolumeDialog } = await import('../SetVolumeDialog.vue')
  const { useJobs } = await import('@/stores/jobs')
  const job = { id: 3, kind: 'download', title: 'M', providers: [], added: '' }
  const download = vi.fn(async () => ({ ...job, id: job.id++ && job.id, status: 'queued' }))
  const w = mount(SetVolumeDialog, {
    props: {
      open: true,
      manga: 7,
      download,
      chapters: [{ number: 1 }, { number: 2 }, { number: 3 }]
    },
    attachTo: document.body
  })
  await flushPromises()
  // nothing to plan without a number
  expect(posts).toEqual([])
  await w.get('[data-test=set-volume-number]').setValue('2')
  await flushPromises()
  expect(w.get('[data-test=set-volume-change]').text()).toMatch(/1-3.*no volume.*Vol\. 2/)
  expect(w.get('[data-test=set-volume-together]').text()).toContain('4-5')
  // two steps: Set waits for the download, what came goes in with the ticked ones
  await w.get('[data-test=set-volume-download]').trigger('click')
  await flushPromises()
  expect(download).toHaveBeenCalledWith([{ number: 5 }])
  const submit = () => w.get('[data-test=set-volume] [type=submit]').attributes('disabled')
  expect(submit()).toBeDefined()
  useJobs().apply({
    kind: 'updated',
    data: { ...job, status: 'done', results: [{ chapter: 5, title: '', path: 'a.cbz' }] }
  } as never)
  await flushPromises()
  expect(submit()).toBeUndefined()
  expect(w.find('[data-test=set-volume-downloading]').exists()).toBe(false)
  expect(w.find('[data-test=set-volume-failed]').exists()).toBe(false)
  expect(w.get('[data-test=set-volume-together]').text()).toContain('4')
  await w.get('[data-test=set-volume-include]').trigger('click')
  await flushPromises()
  expect(w.find('[data-test=set-volume-together]').exists()).toBe(false)
  expect(posts.every((p) => p.path === 'tag/plan' || p.path === 'sources')).toBe(true)

  // one that fails says why
  await w.get('[data-test=set-volume-download]').trigger('click')
  await flushPromises()
  useJobs().apply({
    kind: 'updated',
    data: { ...job, status: 'failed', results: [{ chapter: 5, title: '', error: 'no pages' }] }
  } as never)
  await flushPromises()
  expect(w.get('[data-test=set-volume-failed]').text()).toContain('no pages')

  await w.get('[data-test=set-volume] form').trigger('submit')
  await flushPromises()
  const set = posts.pop()!
  expect(set.path).toBe('tag')
  expect(set.body.chapters.map((c) => c.number).sort()).toEqual([1, 2, 3, 4, 5])
})
