import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import client from '@/api/client'
import { useWatching } from '@/stores/watching'
import WatchDialog from '../WatchDialog.vue'

const { posted } = vi.hoisted(() => ({ posted: [] as unknown[] }))
vi.mock('@/api/client', async (original) => ({
  ...(await original<object>()),
  default: {
    GET: vi.fn(async () => ({ data: [], response: new Response() })),
    POST: vi.fn(async (_path: string, o: { body: unknown }) => {
      posted.push(o.body)
      return { data: { title: 'Berserk' }, response: new Response() }
    })
  }
}))

describe('WatchDialog', () => {
  afterEach(() => void (posted.length = 0))

  it('watches with the picked options, the defaults left to the server', async () => {
    const w = mount(WatchDialog)
    const watching = useWatching()
    const changed = vi.fn()
    watching.start({ provider: 'p', mangaId: 'm', title: 'Berserk', changed })
    await flushPromises()
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(posted[0]).toEqual({ provider: 'p', manga_id: 'm', enabled: true })
    expect(changed).toHaveBeenCalledOnce()

    watching.start({ provider: 'p', mangaId: 'm' })
    await flushPromises()
    await w.find('[data-test=watch-paused]').setValue(true)
    await w.find('[data-test=watch-from]').setValue('12')
    await w.find('[data-test=watch-gaps]').setValue(true)
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(posted[1]).toEqual({
      provider: 'p',
      manga_id: 'm',
      enabled: false,
      from: 12,
      gaps: true
    })
  })

  it('stays open as filled when the server refuses it', async () => {
    const w = mount(WatchDialog)
    const watching = useWatching()
    const changed = vi.fn()
    vi.mocked(client.POST).mockRejectedValueOnce(new Error('bad schedule'))
    watching.start({ provider: 'p', mangaId: 'm', changed })
    await flushPromises()
    await w.find('[data-test=watch-schedule]').setValue('every day')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(changed).not.toHaveBeenCalled()
    expect((w.find('[data-test=watch-schedule]').element as HTMLInputElement).value).toBe(
      'every day'
    )
  })
})
