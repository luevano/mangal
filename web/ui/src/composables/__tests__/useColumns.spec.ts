import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

describe('useColumns', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.useRealTimers()
  })

  it('applies the saved layout, moves, hides, sizes and saves it', async () => {
    const puts: unknown[] = []
    vi.stubGlobal('fetch', async (input: Request) => {
      if (input.method === 'PUT') puts.push(JSON.parse(await input.text()))
      // saved: status first, sources hidden, a column the page has no more
      const value = {
        order: ['status', 'title', 'gone'],
        hidden: ['sources'],
        widths: { title: 300 }
      }
      return new Response(input.method === 'GET' ? JSON.stringify({ value }) : null, {
        status: input.method === 'GET' ? 200 : 204,
        headers: { 'Content-Type': 'application/json' }
      })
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
    setActivePinia(createPinia())
    const { useStatus } = await import('@/stores/status')
    useStatus().me = {
      name: 'r',
      kind: 'user',
      scopes: ['read'],
      admin: false,
      hide_unavailable: true
    }
    const { useColumns } = await import('../useColumns')
    vi.useFakeTimers()
    const cols = useColumns('library', [
      { id: 'title', label: 'Title', fixed: true },
      { id: 'status', label: 'Status' },
      { id: 'sources', label: 'Sources' },
      { id: 'size', label: 'Size', optional: true },
      { id: 'ops', label: 'Ops', perm: 'GET /v1/ops' }
    ])
    await vi.waitFor(() => expect(cols.width('title')).toBe(300))
    const ids = () => cols.shown.value.map((c) => c.id)
    // a column without its permission isn't offered
    expect(cols.all.value.map((c) => c.id)).toEqual(['status', 'title', 'sources', 'size'])
    expect(ids()).toEqual(['status', 'title'])

    cols.move('status', 'sources')
    cols.setShown('sources', true)
    // an optional column: hidden until shown
    expect(cols.hidden('size')).toBe(true)
    cols.setShown('size', true)
    cols.setWidth('title')
    expect(ids()).toEqual(['title', 'sources', 'status', 'size'])
    expect(cols.width('title')).toBeUndefined()
    await vi.advanceTimersByTimeAsync(600)
    await flushPromises()
    expect(puts).toEqual([
      {
        value: {
          order: ['title', 'sources', 'status', 'size'],
          hidden: [],
          shown: ['size'],
          widths: {}
        }
      }
    ])
  })
})
