import { expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'

const { GET } = vi.hoisted(() => ({ GET: vi.fn() }))
vi.mock('@/api/client', async (original) => ({
  ...(await original<object>()),
  default: { GET }
}))
vi.mock('vue-router', async (original) => ({
  ...(await original<object>()),
  useRoute: () => ({ query: {} }),
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() })
}))
import TrashView from '../TrashView.vue'

const folder = { path: 'p/Claymore', chapters: 1, files: 2, size: 30 }
const batch = {
  name: '2026-12-22 22-26-03',
  path: '/t/2026-12-22 22-26-03',
  files: 2,
  size: 30,
  folders: [folder],
  op: {
    id: 29,
    kind: 'merge',
    summary: 'merge 3 mangas',
    started: '2026-12-22T22:26:03Z',
    steps: 1
  }
}

it('a batch says what trashed it, and opens to its files, asked for only then', async () => {
  GET.mockImplementation(async (_: string, o?: { params?: { query?: { batch?: string } } }) => ({
    data: {
      files: 2,
      size: 30,
      batches: [
        o?.params?.query?.batch
          ? { ...batch, folders: [{ ...folder, list: [{ path: '1.cbz', size: 29 }] }] }
          : batch
      ]
    },
    response: new Response()
  }))
  const w = mount(TrashView, { global: { stubs: { RouterLink: true, CrumbActions: true } } })
  // the page is there before its rows
  expect(w.find('[data-test=trash-table]').text()).toContain('Loading…')
  await flushPromises()
  expect(w.text()).not.toContain('Loading…')
  expect(w.text()).toContain('merge 3 mangas')
  // the page's own requests (its stores ask for others)
  const asked = () =>
    GET.mock.calls.filter((c) => c[0] === '/v1/library/trash').map((c) => c[1]?.params.query.batch)
  expect([asked(), w.findAll('[data-test=trash-file]').length]).toEqual([[undefined], 0])
  await w.find('[data-test=batch-open]').trigger('click')
  await flushPromises()
  expect(asked()).toEqual([undefined, batch.name])
  expect(w.find('[data-test=trash-file]').text()).toContain('1.cbz')
  await w.find('[data-test=batch-open]').trigger('click')
  expect(asked().length).toBe(2)
})
