import { afterEach, describe, expect, it, vi } from 'vitest'

describe('markReads', () => {
  afterEach(() => vi.unstubAllGlobals())

  it('sends the selector of the manga, says what it did', async () => {
    const posts: { url: string; body: unknown }[] = []
    vi.stubGlobal('fetch', async (input: Request) => {
      posts.push({ url: input.url, body: await input.json() })
      return Response.json({ chapters: 3, changed: 2, synced: ['AniList'] })
    })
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
    vi.resetModules()
    const { markReads, marked, numbers, chapter } = await import('../markReads')
    expect(numbers([chapter(2, 5), chapter(0, 5), chapter(2, 5)])).toBe('v2:5,5')
    const r = await markReads(
      { provider: 'mango-x', manga_id: 'm' },
      numbers([1, 2.5, 2.5, 10]),
      true
    )
    expect(posts).toEqual([
      {
        url: 'http://localhost/api/v1/history/mark',
        body: { provider: 'mango-x', manga_id: 'm', chapters: '1,2.5,10', unread: true, sync: true }
      }
    ])
    expect(marked(r, true)).toBe('Marked 2 chapters unread, sent to AniList')
    expect(marked({ chapters: 2, changed: 1, synced: [], error: 'sync: down' })).toBe(
      'Marked 1 chapter read (sync: down)'
    )
  })
})
