import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises, mount } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import HealthFindingCard from '../HealthFindingCard.vue'
import type { HealthFinding } from '@/api/schemas'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'

// a user with the given permissions (every button needs its own)
function as(scopes: string[]) {
  setActivePinia(createPinia())
  useStatus().me = { name: 'ana', kind: 'user', scopes, admin: false, hide_unavailable: true }
}

const router = createRouter({
  history: createMemoryHistory(),
  routes: ['/', '/m/:id', '/w/:id', '/trash', '/upgrade', '/dup', '/p/:provider/:manga'].map(
    (path, i) => ({
      path,
      name: ['home', 'library-manga', 'watch', 'trash', 'upgrade', 'duplicates', 'provider-manga'][
        i
      ],
      component: { template: '<div/>' }
    })
  )
})

function finding(over: Partial<HealthFinding>): HealthFinding {
  return {
    check: 'M6',
    category: 'metadata',
    severity: 'warning',
    subject: { kind: 'manga', id: 5, name: 'One-Punch Man' },
    message: 'm',
    fix: {},
    key: 'k',
    ...over
  }
}

describe('HealthFindingCard', () => {
  beforeEach(() => as(['read', 'progress', 'browse', 'download', 'manage']))

  it('shows the mangas sharing an id as the duplicates page does, each merged into the one that stays', async () => {
    const mangas = [5, 6, 7].map((id) => ({
      id,
      slug: `m${id}`,
      title: `One-Punch Man ${id}`,
      dir: `/l/m${id}`,
      folder: `m${id}`,
      downloads: 3
    }))
    const w = mount(HealthFindingCard, {
      props: {
        finding: finding({ fix: { action: { kind: 'merge', mangas: [5, 6, 7] } }, details: ['a'] }),
        duplicate: { source: 'al', id: '30002', mangas } as never
      },
      global: { plugins: [router] }
    })
    const open = vi.spyOn(usePlan(), 'open').mockResolvedValue()
    expect(w.find('[data-test=duplicate-group]').text()).toContain('30002')
    expect(w.find('[data-test=fix]').exists()).toBe(false)
    expect(w.find('[data-test=finding-details]').exists()).toBe(false)
    // another stays: the two others go into it, one each or all at once
    await w.findAll('[data-test=duplicate-mangas] input[type=radio]')[1]!.setValue()
    expect(w.findAll('[data-test=merge-into]')).toHaveLength(2)
    await w.find('[data-test=merge-into]').trigger('click')
    expect(open.mock.calls[0]![0].title).toBe('Merge One-Punch Man 5 into One-Punch Man 6')
    await w.find('[data-test=merge-all]').trigger('click')
    expect(open.mock.calls[1]![0].title).toBe('Merge 2 mangas into One-Punch Man 6')
  })

  it("lists a summary's items 50 at a time, each with its fix", async () => {
    const items = Array.from({ length: 120 }, (_, i) =>
      finding({
        check: 'W10',
        key: `W10/manga/${i}`,
        subject: { kind: 'manga', id: i + 1, name: `Manga ${i}` },
        fix: { action: { kind: 'watch', provider: 'p' } }
      })
    )
    const w = mount(HealthFindingCard, {
      props: {
        finding: finding({ check: 'W10', subject: { kind: 'library', name: 'library' }, items })
      },
      global: { plugins: [router] }
    })
    expect(w.findAll('[data-test=finding-item]')).toHaveLength(0)
    await w.find('[data-test=items]').trigger('click')
    expect(w.findAll('[data-test=finding-item]')).toHaveLength(50)
    expect(w.find('[data-test=pager]').text()).toContain('1–50 of 120')
    await w.find('[data-test=pager-next]').trigger('click')
    expect(w.find('[data-test=finding-item]').text()).toContain('Manga 50')
    await w.find('[data-test=finding-item] [data-test=fix]').trigger('click')
    expect((w.emitted('fix')![0]![0] as HealthFinding).key).toBe('W10/manga/50')
  })

  afterEach(() => vi.unstubAllGlobals())

  it("plans L12's id lookup, not when read-only", async () => {
    const sent: string[] = []
    vi.stubGlobal('fetch', async (url: string, init: RequestInit) => {
      sent.push(`${init.method} ${url} ${init.body}`)
      const plan = {
        kind: 'id-lookup',
        summary: 'look up',
        hash: 'h',
        lines: ['q: 2 chapters in 1 manga'],
        nothing: false
      }
      return new Response(JSON.stringify({ plan }), {
        headers: { 'Content-Type': 'application/json' }
      })
    })
    const l12 = finding({ check: 'L12', subject: { kind: 'library', name: 'library' } })
    as(['read'])
    expect(
      mount(HealthFindingCard, { props: { finding: l12 }, global: { plugins: [router] } })
        .find('[data-test=look-up-ids]')
        .exists()
    ).toBe(false)
    as(['read', 'progress', 'browse', 'download', 'manage'])
    const w = mount(HealthFindingCard, { props: { finding: l12 }, global: { plugins: [router] } })
    await w.find('[data-test=look-up-ids]').trigger('click')
    await vi.waitFor(() => expect(usePlan().plan?.lines).toEqual(['q: 2 chapters in 1 manga']))
    expect(sent).toEqual(['POST /api/v1/library/ids {}'])
  })

  it("links an L12 item's chapters: one button, looked up or picked from a search of its provider", async () => {
    as(['read', 'progress', 'browse', 'download', 'manage'])
    const sent: string[] = []
    vi.stubGlobal('fetch', async (input: string | Request, init?: RequestInit) => {
      const req = typeof input === 'string' ? new Request(input, init) : input
      const body = req.method === 'POST' ? ' ' + (await req.text()) : ''
      sent.push(`${req.method} ${req.url.replace('http://localhost', '')}${body}`)
      if (req.url.endsWith('/v1/providers'))
        return Response.json([
          { id: 'q', name: 'Q' },
          { id: 'r', name: 'R' }
        ])
      if (req.url.includes('/search')) return Response.json([{ id: 'b', title: 'Berserk B' }])
      if (req.url.endsWith('/chapters')) {
        const ch = (chapter: number, over: object) => ({
          download: { path: `/${chapter}`, provider: 'q', manga_id: '', chapter, ...over }
        })
        return Response.json([
          ch(116, { manga_id: 'b' }),
          ch(117, { unlinked: true }),
          ch(118, { unlinked: true, provider: 'r' })
        ])
      }
      if (req.url.includes('/library/ids'))
        return Response.json({
          chapters: 1,
          providers: [{ provider: 'q', chapters: 1, mangas: 1, cant_look_up: 'unsupported' }]
        })
      return Response.json({
        plan: {
          kind: 'origin',
          summary: 's',
          hash: 'h',
          lines: ['chapter 117 → q "Berserk B" (b)'],
          nothing: false
        }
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
    const { default: Card } = await import('../HealthFindingCard.vue')
    const item = finding({
      check: 'L12',
      part: 'q',
      subject: { kind: 'manga', id: 5, name: 'Berserk' },
      message: 'chapter 117 from q: no source id',
      fix: {
        steps: [
          { kind: 'origin', manga: 5, provider: 'q' },
          { kind: 'look-up-ids', manga: 5, provider: 'q' }
        ]
      }
    })
    const w = mount(Card, { props: { finding: item }, global: { plugins: [router] } })
    expect(w.find('[data-test=look-up-ids]').exists()).toBe(false)
    expect(w.find('[data-test=steps]').exists()).toBe(false)
    await w.find('[data-test=set-origin]').trigger('click')
    await flushPromises()
    expect(w.find('[data-test=origin-chapters]').text()).toBe('Q: chapter 117')
    expect(w.find('[data-test=origin-cant]').exists()).toBe(true)
    expect(w.find('[data-test=origin-look-up]').exists()).toBe(false)
    const page = w.find('[data-test=card-page]')
    expect([page.attributes('href'), page.attributes('target')]).toEqual(['/p/q/b', '_blank'])
    // only the chapters' provider, searched for the title right away
    expect(w.find('[data-test=multi-providers]').exists()).toBe(false)
    expect(sent.filter((x) => x.includes('/search'))).toEqual([
      'GET /api/v1/providers/q/search?q=Berserk'
    ])
    await w.find('[data-test=multi-result]').trigger('click')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(sent[sent.length - 1]).toBe(
      'POST /api/v1/library/mangas/5/origin {"provider":"q","manga_id":"b","title":"Berserk B","paths":["/117"]}'
    )
    expect(usePlan().plan?.lines).toEqual(['chapter 117 → q "Berserk B" (b)'])
  })

  it('goes to the subject from its line, not from its buttons; steps are buttons', async () => {
    await router.push('/')
    const f = finding({
      fix: { action: { kind: 'merge', mangas: [5, 6] }, steps: [{ kind: 'upgrade' }] }
    })
    const w = mount(HealthFindingCard, { props: { finding: f }, global: { plugins: [router] } })
    expect(w.find('[data-test=finding]').attributes('role')).toBeUndefined()
    await w.find('[data-test=fix]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/')
    await w.find('[data-test=subject]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.path).toBe('/m/5')
    expect(w.findAll('[data-test=steps] .btn').length).toBeGreaterThan(0)
  })

  it('an L12 summary goes to the upgrade page; a subject without a page is no link', () => {
    const up = mount(HealthFindingCard, {
      props: { finding: finding({ check: 'L12', subject: { kind: 'library', name: 'Library' } }) },
      global: { plugins: [router] }
    })
    expect(up.find('[data-test=subject]').attributes('role')).toBe('link')
    const none = mount(HealthFindingCard, {
      props: { finding: finding({ check: 'S1', subject: { kind: 'settings', name: 'Settings' } }) },
      global: { plugins: [router] }
    })
    expect(none.find('[data-test=subject]').attributes('role')).toBeUndefined()
  })
})

describe('HealthFindingCard note', () => {
  beforeEach(() => as(['read']))

  it('renders the note from its code, else the text the server sent', () => {
    const coded = finding({
      fix: { note: 'old text', note_code: 'health.note.watched_twice', note_args: { watch: '4' } }
    })
    expect(
      mount(HealthFindingCard, { props: { finding: coded }, global: { plugins: [router] } })
        .find('[data-test=fix-note]')
        .text()
    ).toBe('keep watch 4, pause or stop the others')
    const unknown = finding({
      fix: { note: 'from a newer server', note_code: 'health.note.not_here_yet' }
    })
    expect(
      mount(HealthFindingCard, { props: { finding: unknown }, global: { plugins: [router] } })
        .find('[data-test=fix-note]')
        .text()
    ).toBe('from a newer server')
  })
})

describe('HealthFindingCard message', () => {
  beforeEach(() => as(['read']))

  it('renders the message from its code, plural by n, with the dismissed items', () => {
    const text = (f: ReturnType<typeof finding>) =>
      mount(HealthFindingCard, { props: { finding: f }, global: { plugins: [router] } }).text()
    expect(
      text(
        finding({
          message: 'x',
          message_code: 'health.message.chapters_missing',
          message_args: { n: '1', chapters: '3' }
        })
      )
    ).toContain('1 chapter missing: 3')
    expect(
      text(
        finding({
          message: 'x',
          message_code: 'health.message.chapters_missing',
          message_args: { n: '2', chapters: '3-4' },
          dismissed_items: 1
        })
      )
    ).toContain('2 chapters missing: 3-4 (1 dismissed)')
    expect(
      text(finding({ message: 'from a newer server', message_code: 'health.message.not_here_yet' }))
    ).toContain('from a newer server')
  })
})

describe('HealthFindingCard message refs', () => {
  beforeEach(() => as(['read']))

  it('shows a library manga its message names as its reference', () => {
    const f = finding({
      message: 'x',
      message_code: 'health.message.duplicate',
      message_args: { site: 'AniList', id: '30002', n: '2', keep: '6' },
      refs: [{ id: 6, slug: 'berserk', title: 'Berserk' }]
    })
    const w = mount(HealthFindingCard, { props: { finding: f }, global: { plugins: [router] } })
    expect(w.find('[data-test=link-badge-value]').text()).toBe('30002')
    expect(w.text()).toContain('is in 2 folders, keep')
    expect(w.find('[data-test=manga-ref]').text()).toContain('6/berserk')
  })

  it('says its details from their codes, a library manga as its reference, the English without one', () => {
    const f = finding({
      message: 'x',
      details: ['library manga 6 Berserk: Berserk', 'plain line'],
      detail_codes: [
        {
          code: 'health.detail.library_manga_at',
          args: { manga: '6', title: 'Berserk', path: 'Berserk' }
        },
        { code: '' }
      ],
      refs: [{ id: 6, slug: 'berserk', title: 'Berserk' }]
    })
    const w = mount(HealthFindingCard, { props: { finding: f }, global: { plugins: [router] } })
    const rows = w.find('[data-test=finding-details]')
    expect(rows.find('[data-test=manga-ref]').text()).toContain('6/berserk')
    expect(rows.text()).toContain('library manga')
    expect(rows.text()).toContain('plain line')
  })
})
