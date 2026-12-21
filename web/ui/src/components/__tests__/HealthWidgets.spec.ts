import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { mount } from '@vue/test-utils'
import { createRouter, createMemoryHistory } from 'vue-router'
import HealthWidgets from '../HealthWidgets.vue'
import type { HealthStatus } from '@/api/schemas'
import { useStatus } from '@/stores/status'

const names = ['library', 'watches', 'run', 'providers', 'jobs', 'accounts', 'trash', 'ops', 'logs']
const router = createRouter({
  history: createMemoryHistory(),
  routes: names.map((name) => ({
    path: '/' + name + (name === 'run' ? '/:id' : ''),
    name,
    component: { template: '<div/>' }
  }))
})

function as(scopes: string[], admin = false) {
  setActivePinia(createPinia())
  useStatus().me = { name: 'ana', kind: 'user', scopes, admin, hide_unavailable: true }
}

const folder = { count: 0, bytes: 0 }
function status(over: Partial<HealthStatus> = {}): HealthStatus {
  return {
    taken: '2026-12-13T10:00:00Z',
    version: '5.32.0',
    disks: [
      { uses: ['library'], total: 1000e9, free: 50e9, low: true },
      { uses: ['data', 'cache'], total: 100e9, free: 60e9 }
    ],
    databases: [{ name: 'data', size: 16e6, wal: 4e6, backlog: 0 }],
    logs: folder,
    covers: { count: 4, bytes: 2e6, oldest: '2026-11-01T00:00:00Z' },
    versions: { count: 5, bytes: 3e9 },
    trash: folder,
    backups: folder,
    snapshots: { count: 3, bytes: 48e6, oldest: '2026-12-01T00:00:00Z' },
    storage: [
      { name: 'library', code: 'health.storage.library', bytes: 12e9 },
      { name: 'versions', code: 'health.storage.versions', bytes: 3e9 },
      { name: 'covers', code: 'health.storage.covers', bytes: 2e6 },
      { name: 'data', code: 'health.storage.data', bytes: 20e6 },
      { name: 'cache', code: 'health.storage.cache', bytes: 0 },
      { name: 'logs', code: 'health.storage.logs', bytes: 0 },
      { name: 'trash', code: 'health.storage.trash', bytes: 0 },
      { name: 'backups', code: 'health.storage.backups', bytes: 48e6 }
    ],
    days: [
      {
        day: '2026-12-06',
        library: 10e9,
        data: 0,
        cache: 0,
        logs: 0,
        trash: 0,
        backups: 0,
        covers: 0,
        versions: 0
      },
      {
        day: '2026-12-12',
        library: 10e9,
        data: 0,
        cache: 0,
        logs: 0,
        trash: 0,
        backups: 0,
        covers: 0,
        versions: 0
      },
      {
        day: '2026-12-13',
        library: 12e9,
        data: 0,
        cache: 0,
        logs: 0,
        trash: 0,
        backups: 0,
        covers: 0,
        versions: 0
      }
    ],
    growth_week: 2e9,
    library: {
      mangas: 3,
      chapters: 40,
      added: 2,
      files: 40,
      bytes: 12e9,
      no_metadata: 1,
      unapproved: { '97': 2, '50': 1 }
    },
    watches: {
      total: 2,
      active: 1,
      paused: 1,
      held: 0,
      failing: 0,
      relink: 0,
      overdue: [{ id: 1, title: 'x', provider: 'p', due: '2026-12-12T00:00:00Z' }]
    },
    providers: [
      {
        provider: 'mango-mangadex',
        day: { checks: 4, errors: 3, rate_limited: 1, challenged: 0, down: 2 },
        week: { checks: 10, errors: 3, rate_limited: 1, challenged: 0, down: 2 },
        failing: true
      }
    ],
    ...over
  }
}

describe('HealthWidgets', () => {
  beforeEach(() => {
    vi.stubGlobal(
      'fetch',
      vi.fn(() => Promise.reject(new Error('offline')))
    )
    as(['read', 'progress', 'browse', 'download', 'manage'])
  })

  it('shows the storage, library, watches and providers, warnings marked', async () => {
    const w = mount(HealthWidgets, {
      props: { status: status(), loading: false, error: '' },
      global: { plugins: [router] }
    })
    const disks = w.findAll('[data-test=disk]')
    expect(disks).toHaveLength(2)
    expect(disks[0]!.find('.text-danger').text()).toContain('50 GB free of 1.0 TB')
    expect(disks[1]!.text()).toContain('Data, cache')
    expect(w.find('[data-test=covers]').text()).toContain('2.0 MB')
    expect(w.find('[data-test=covers]').text()).toContain('4 ·')
    // the added mangas go to the library's Added filter (the row, not the library card)
    await w.find('[data-test=added]').trigger('click')
    await router.isReady()
    await new Promise((r) => setTimeout(r, 0))
    expect(router.currentRoute.value.fullPath).toBe('/library?hide.added=with+chapters')
    // the week's growth and the change since the last recorded day read the same days, over
    // the same pieces (versions and covers left out: that day was recorded without them)
    expect(w.find('[data-test=growth]').text()).toBe('+2.1 GB this week')
    expect(w.find('[data-test=storage-since]').text()).toBe('+2.1 GB since yesterday')
    expect(
      w
        .findAll('[data-test=unapproved] .match-pill')
        .map((p) => p.classes().find((c) => c !== 'match-pill' && c.startsWith('match-')))
    ).toEqual(['match-bad', 'match-good'])
    expect(w.find('[data-test=overdue]').text()).toContain('1 not checked')
    expect(w.find('[data-test=provider-row] .text-danger').text()).toBe('3/4')
    // no jobs queue (the CLI's status), no accounts for a manager
    expect(w.find('[data-test=widget-jobs]').exists()).toBe(false)
    expect(w.find('[data-test=widget-accounts]').exists()).toBe(false)
    // only the pages the user may open lead somewhere: no logs for a manager
    expect(w.find('[data-test=logs]').attributes('role')).toBeUndefined()
    expect(w.find('[data-test=trash]').attributes('role')).toBe('link')
    expect(w.find('[data-test=widget-library]').attributes('role')).toBe('link')
    // no bare links: the cards and rows are the way to the pages
    expect(w.find('a').exists()).toBe(false)
  })

  it('lists every piece of the storage bar, highlighting both ways', async () => {
    const w = mount(HealthWidgets, {
      props: { status: status(), loading: false, error: '' },
      global: { plugins: [router] }
    })
    const rows = () => w.findAll('[data-test=storage-rows] > *')
    // the bar's order (covers, the only piece under 20 MB, isn't grouped alone; the backups'
    // piece has the snapshots too), then the empty ones
    expect(rows().map((r) => r.attributes('data-test'))).toEqual([
      'row-library',
      'row-versions',
      'covers',
      'row-data',
      'snapshots',
      'backups',
      'logs',
      'trash'
    ])
    expect(w.find('[data-test=row-library]').text()).toContain('12 GB')
    expect(w.find('[data-test=row-library]').text()).toContain('80%')
    expect(w.find('[data-test=row-versions]').text()).toContain('3.0 GB')
    expect(w.find('[data-test=covers]').text()).toContain('<1%')
    // a row lights its piece, the piece its rows
    await w.find('[data-test=row-versions]').trigger('mouseenter')
    expect(w.find('[data-test=piece-versions]').classes()).toContain('stacked-on')
    expect(w.find('[data-test=piece-versions]').text()).toBe('Versions')
    await w.find('[data-test=row-versions]').trigger('mouseleave')
    await w.find('[data-test=piece-backups]').trigger('mouseenter')
    expect(w.find('[data-test=snapshots]').classes()).toContain('storage-on')
    expect(w.find('[data-test=backups]').classes()).toContain('storage-on')
    expect(w.find('[data-test=row-library]').classes()).not.toContain('storage-on')
    // since the last day recorded (versions left out: that day hasn't them)
    expect(w.find('[data-test=storage-since]').text()).toBe('+2.1 GB since yesterday')
  })

  it('groups the small pieces into Other, their rows under it', async () => {
    const s = status()
    s.storage = s.storage.map((p) => (p.name === 'logs' ? { ...p, bytes: 1e6 } : p))
    s.logs = { count: 2, bytes: 1e6 }
    const w = mount(HealthWidgets, {
      props: { status: s, loading: false, error: '' },
      global: { plugins: [router] }
    })
    const tests = w.findAll('[data-test=storage-rows] > *').map((r) => r.attributes('data-test'))
    expect(tests.slice(tests.indexOf('row-other'), tests.indexOf('row-other') + 3)).toEqual([
      'row-other',
      'covers',
      'logs'
    ])
    expect(w.find('[data-test=covers]').classes()).toContain('storage-sub')
    await w.find('[data-test=piece-other]').trigger('mouseenter')
    expect(w.find('[data-test=covers]').classes()).toContain('storage-on')
    expect(w.find('[data-test=logs]').classes()).toContain('storage-on')
    expect(w.find('[data-test=row-other]').classes()).toContain('storage-on')
    await w.find('[data-test=piece-other]').trigger('mouseleave')
    // one of Other's rows: Other lights up with that row's name
    await w.find('[data-test=logs]').trigger('mouseenter')
    expect(w.find('[data-test=piece-other]').classes()).toContain('stacked-on')
    expect(w.find('[data-test=piece-other]').text()).toBe('Logs')
  })

  it('shows an admin the jobs, the accounts and FlareSolverr', () => {
    as(['read', 'progress', 'browse', 'download', 'manage', 'tokens', 'admin'], true)
    const s = status({
      jobs: {
        queued: 2,
        running: 1,
        failed: 0,
        oldest_queued: '2026-12-13T08:00:00Z',
        stuck: true
      },
      accounts: [{ service: 'AniList', user: 'ana', expires: '2026-12-15T00:00:00Z' }],
      flaresolverr: { reachable: false, error: 'connection refused' }
    })
    const w = mount(HealthWidgets, {
      props: { status: s, loading: false, error: '' },
      global: { plugins: [router] }
    })
    expect(w.find('[data-test=widget-jobs] .text-danger').text()).toContain('Oldest queued')
    expect(w.find('[data-test=widget-accounts]').text()).toContain('AniList')
    expect(w.find('[data-test=flaresolverr]').text()).toContain("doesn't answer")
    expect(w.find('[data-test=logs]').attributes('role')).toBe('link')
  })
})
