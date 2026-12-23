import { computed, onBeforeMount, onScopeDispose, ref, watch, type Ref } from 'vue'
import { t } from '@/i18n'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { ChangeResponse, ChapterRef, ProviderChapter } from '@/api/schemas'
import type { FillPlan } from '@/components/plan/types'
import type { ChapterPick, PlanSpec } from '@/stores/plan'
import { useProviders } from '@/stores/providers'
import { ago } from './format'
import { refreshState } from './refreshing'

// a library manga's chapters on its provider, as the provider page lists them: downloaded
// is the library's match by number (the same as the watches'), one request per manga. The
// server shares a list for 30 minutes and the provider caches it for cache.ttl; fresh asks the
// site again, cached only takes a kept one (undefined when none is). at is when the site listed
// it, expires when the cache keeping it longest (cache) drops it
export async function providerChapters(
  provider: string,
  mangaId: string,
  mode?: 'fresh' | 'cached'
): Promise<ListedChapters | undefined> {
  const r = client.GET('/v1/providers/{provider}/chapters', {
    params: {
      path: { provider },
      query: {
        manga_id: mangaId,
        fresh: mode === 'fresh' || undefined,
        cached: mode === 'cached' || undefined
      }
    }
  })
  const list = await ok(r)
  const { headers, status } = (await r).response
  if (status === 204) return undefined
  const now = Date.now()
  const left = headers.get('Mangal-Expires-In')
  return {
    list,
    at: new Date(now - (Number(headers.get('Age')) || 0) * 1000).toISOString(),
    expires: left === null ? undefined : new Date(now + Number(left) * 1000).toISOString(),
    cache: headers.get('Mangal-Cache') ?? undefined
  }
}

export interface ListedChapters {
  list: ProviderChapter[]
  at: string
  expires?: string
  cache?: string
}

type Position = { volume: number; number: number }
// selector.Position.Before: by volume when both have one, else by number
const before = (a: Position, b: Position) =>
  a.volume && b.volume && a.volume !== b.volume ? a.volume < b.volume : a.number < b.number

// the list with the library's reads (by number: its chapters load again after a mark) and
// next worked out again the server's way (core.NextChapter): the first available chapter
// above the highest read, of the list's or the library's. The list's own next is when it
// was listed: a read marked since moves it
export function withReads(
  list: ProviderChapter[],
  library: { volume: number; number: number; reads: number }[]
): ProviderChapter[] {
  const reads = new Map<number, number>()
  for (const l of library) reads.set(l.number, Math.max(reads.get(l.number) ?? 0, l.reads))
  const out = list.map((c) => {
    const r = reads.get(c.number)
    return r === undefined || r === c.reads ? c : { ...c, reads: r }
  })
  let top: Position | undefined
  for (const p of [...out, ...library]) if (p.reads && (!top || before(top, p))) top = p
  let next: ProviderChapter | undefined
  for (const c of out)
    if (!c.unavailable && (!top || before(top, c)) && (!next || before(c, next))) next = c
  return out.map((c) => ((c === next) === !!c.next ? c : { ...c, next: c === next || undefined }))
}

// the list with a mark (markReads' selector: "5", "v2:5", "-12" up to 12, comma separated)
// applied, as the server just did
export function markListed(list: ProviderChapter[], which: string, unread: boolean) {
  const hit = marksChapter(which)
  return list.map((c) =>
    hit(c) && !!c.reads === unread ? { ...c, reads: unread ? 0 : Math.max(1, c.reads) } : c
  )
}
// whether a mark's selector ("-12", "v2:5,6") picks a chapter
export function marksChapter(which: string): (c: ProviderChapter) => boolean {
  const parts = which.split(',').flatMap((s) => {
    const m = /^(-)?(?:v([\d.]+):)?([\d.]+)$/.exec(s.trim())
    return m ? [{ upTo: !!m[1], volume: Number(m[2] ?? 0), number: Number(m[3]) }] : []
  })
  return (c) =>
    parts.some((p) =>
      p.upTo
        ? !before(p, c)
        : c.number === p.number && (!p.volume || !c.volume || c.volume === p.volume)
    )
}

// how long ago a list was listed ("2m ago") and how long its cache keeps it, kept current
export function useListed(at: Ref<string | undefined>, expires: Ref<string | undefined>) {
  const now = ref(Date.now())
  const tick = setInterval(() => (now.value = Date.now()), 15_000)
  onScopeDispose(() => clearInterval(tick))
  return {
    age: computed(() => (now.value && at.value ? ago(at.value) : '')),
    left: computed(() => (now.value && expires.value ? ago(expires.value) : ''))
  }
}

// one page's list of a manga's provider chapters, the found rows', the read next pill's and
// Download all missing's: load takes a kept one (no site request), get reuses it until its
// cache drops it (refresh: the site is asked again), reset drops it; age is how long ago the
// site listed it ("2m ago"), left how long its cache keeps it, both kept current
// reload asks the server again (no site request while it keeps the list). "Refresh the data"
// of the manga counts as loading and loads the list again (refreshed: called after)
export function useProviderChapters(
  source: () => { provider: string; manga_id: string } | undefined,
  refreshed?: () => void
) {
  const data = ref<ProviderChapter[]>()
  const at = ref<string>()
  const expires = ref<string>()
  const cache = ref<string>()
  const asking = ref(false)
  const loading = computed(() => asking.value || refreshState(source()).busy)
  const error = ref('')
  let pending: Promise<ProviderChapter[]> | undefined
  let seq = 0
  const { age, left } = useListed(at, expires)

  function ask(mode?: 'fresh' | 'cached'): Promise<ProviderChapter[] | undefined> {
    const s = source()
    if (!s) return Promise.resolve(undefined)
    const mine = ++seq
    asking.value = true
    const p = providerChapters(s.provider, s.manga_id, mode)
      .then((r) => {
        if (mine === seq && r) {
          data.value = r.list
          at.value = r.at
          expires.value = r.expires
          cache.value = r.cache
          error.value = ''
        }
        return r?.list
      })
      .catch((e) => {
        if (mine === seq) error.value = errorMessage(e)
        throw e
      })
      .finally(() => {
        if (mine === seq) {
          asking.value = false
          pending = undefined
        }
      })
    if (mode !== 'cached') pending = p as Promise<ProviderChapter[]>
    return p
  }
  // a kept list, if any: never asks the site
  const load = () => ask('cached').catch(() => undefined)
  const reload = () => ask().catch(() => undefined)
  // at mount: source reads what its page defines further down
  onBeforeMount(() =>
    watch(
      () => [source(), refreshState(source()).done] as const,
      ([s, done], [was, before]) => {
        if (s?.provider === was?.provider && s?.manga_id === was?.manga_id && done > before)
          void reload().then((l) => l && refreshed?.())
      }
    )
  )
  function get(refresh = false): Promise<ProviderChapter[]> {
    if (!refresh && data.value && (!expires.value || Date.now() < Date.parse(expires.value)))
      return Promise.resolve(data.value)
    if (pending && !refresh) return pending
    return ask(refresh ? 'fresh' : undefined).then((l) => l ?? [])
  }
  // a mark read the server just did, on the list: no new list
  function mark(which: string, unread: boolean) {
    if (data.value) data.value = markListed(data.value, which, unread)
  }
  function reset() {
    seq++
    pending = undefined
    asking.value = false
    data.value = at.value = expires.value = cache.value = undefined
    error.value = ''
  }
  return { data, at, age, expires, left, cache, loading, error, load, reload, get, mark, reset }
}

// the ones the library lacks that can be downloaded, the first of each number; byVolume
// adds the ones the server marks (volume_extra) of numbers that restart each volume
export function missingChapters(list: ProviderChapter[], byVolume = false): ProviderChapter[] {
  // a number with a file is had (its volumes' when they restart each)
  const seen = new Set(list.filter((c) => c.downloaded).map((c) => c.number))
  const first = new Set(
    list.filter(
      (c) => !c.downloaded && !c.unavailable && !seen.has(c.number) && !!seen.add(c.number)
    )
  )
  return list.filter((c) => first.has(c) || (byVolume && c.volume_extra && !c.unavailable))
}

// the chapters exactly as listed (by url, else number and title, and volume): one download job
export const chapterRef = (c: ProviderChapter): ChapterRef => ({
  number: c.number,
  title: c.title,
  url: c.url,
  volume: c.volume || undefined
})
// byVolume keeps the chapters of numbers that restart each volume apart; left out, the server
// does when they do restart
export function downloadChapters(
  provider: string,
  mangaId: string,
  list: ProviderChapter[],
  byVolume?: boolean
) {
  return ok(
    client.POST('/v1/downloads', {
      body: {
        provider,
        manga_id: mangaId,
        chapter_refs: list.map(chapterRef),
        by_volume: byVolume
      }
    })
  )
}

export interface MissingOptions {
  // the manga's provider chapters (useProviderChapters' get)
  list: (refresh?: boolean) => Promise<ProviderChapter[]>
  // when the site listed them, once list answered
  listed?: () => Omit<NonNullable<FillPlan['listed']>[number], 'provider'> | undefined
  provider: string
  mangaId: string
  title: string
  folder: string
  // it in the download directory, absent elsewhere
  libraryPath?: string
  // the plan of this one chapter (its number), titled so
  one?: number
}

// "Download all missing" as the plan dialog's spec (no hash), its plan the fetch's view: the
// chapters, the folder, format and processing (the
// server's, DownloadProcessingBadge); applied, one download job of the planned
// chapters, no new list (the job skips what the library got meanwhile: download.skip_if_exists)
export function downloadMissingSpec(o: MissingOptions): PlanSpec {
  const providers = useProviders()
  const pick: ChapterPick = {}
  // the plan's switch (FetchPlan); until it's used, on when the numbers do restart
  const choice: { by_volume?: boolean } = {}
  let planned: { todo: ProviderChapter[]; plan: NonNullable<ChangeResponse['plan']> } | undefined
  async function run(apply: boolean, refresh = false): Promise<ChangeResponse> {
    if (!apply || !planned) planned = await makePlan(refresh)
    const { plan } = planned
    const todo = planned.todo.filter(
      (c) => pick.positions?.includes(`v${c.volume}:${c.number}`) ?? true
    )
    const job =
      apply && todo.length
        ? await downloadChapters(o.provider, o.mangaId, todo, choice.by_volume)
        : undefined
    return {
      applied: apply,
      plan,
      result: apply
        ? {
            kind: 'download-missing',
            summary: job
              ? t('plan.download_missing.queued', { title: job.title })
              : t('plan.download_missing.nothing')
          }
        : undefined
    }
  }
  async function makePlan(refresh: boolean) {
    const list = await o.list(refresh)
    const listed = o.listed?.()
    const byVolume = choice.by_volume ?? list.some((c) => c.volumes_restart)
    const todo = missingChapters(list, byVolume)
    const extra = o.one === undefined ? list.filter((c) => c.volume_extra && !c.unavailable) : []
    const unavailable = new Set(
      list.filter((c) => !c.downloaded && c.unavailable).map((c) => c.number)
    ).size
    const what = await ok(
      client.GET('/v1/downloads/processing', {
        params: { query: { provider: o.provider, manga_id: o.mangaId } }
      })
    )
    const detail: FillPlan = {
      provider: o.provider,
      manga_id: o.mangaId,
      manga_title: o.title,
      from: o.provider,
      folder: o.folder,
      library_path: o.libraryPath,
      found: todo.map((c) => ({
        number: c.number,
        title: c.title,
        url: c.url,
        volume: c.volume || undefined
      })),
      by_volume: byVolume,
      extra: extra.map((c) => ({ number: c.number, title: c.title, volume: c.volume })),
      not_found: [],
      downloaded: [],
      lines: todo.map((c) =>
        t('plan.download_missing.line', { n: c.number, title: JSON.stringify(c.title) })
      ),
      format: what.format,
      listed: listed && [{ provider: o.provider, ...listed }]
    }
    return {
      todo,
      plan: {
        kind: 'download-missing',
        hash: '',
        lines: detail.lines,
        warnings: unavailable
          ? [
              t('plan.download_missing.unavailable', {
                n: unavailable,
                provider: providers.name(o.provider)
              })
            ]
          : undefined,
        nothing: !todo.length,
        detail
      }
    }
  }
  return {
    title:
      o.one === undefined
        ? t('plan.download_missing.title', { title: o.title })
        : t('plan.download_missing.title_one', { n: o.one, title: o.title }),
    verb: t('plan.verb.download'),
    run: (apply) => run(apply),
    pick,
    choice,
    again: o.listed && (() => run(false, true))
  }
}
