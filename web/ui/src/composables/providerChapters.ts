import { computed, onScopeDispose, ref } from 'vue'
import { t } from '@/i18n'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { ChangeResponse, ChapterRef, ProviderChapter } from '@/api/schemas'
import type { FillPlan } from '@/components/plan/types'
import type { PlanSpec } from '@/stores/plan'
import { useProviders } from '@/stores/providers'
import { ago } from './format'

// a library manga's chapters on its provider, as the provider page lists them: downloaded
// is the library's match by number (the same as the watches'), one request per manga. The
// server shares a list for 30 minutes (fresh: asks the site again); at is when it was listed
export async function providerChapters(provider: string, mangaId: string, fresh = false) {
  const r = client.GET('/v1/providers/{provider}/chapters', {
    params: { path: { provider }, query: { manga_id: mangaId, fresh: fresh || undefined } }
  })
  const list = await ok(r)
  const age = Number((await r).response.headers.get('Age')) || 0
  return { list, at: new Date(Date.now() - age * 1000).toISOString() }
}

// how long a listed manga's chapters are reused: Find chapters, then Download all missing's
// plan and apply in one go; a revisit, Clear or refresh lists them again
export const FRESH_MS = 30 * 60_000

// one page's list of a manga's provider chapters, shared by the found rows and Download all
// missing: get reuses it until it's FRESH_MS old (refresh: the site is asked again), reset
// drops it; age is how long ago the server listed it ("2m ago"), kept current
export function useProviderChapters(
  source: () => { provider: string; manga_id: string } | undefined
) {
  const data = ref<ProviderChapter[]>()
  const at = ref<string>()
  const loading = ref(false)
  const error = ref('')
  let pending: Promise<ProviderChapter[]> | undefined
  let seq = 0
  const now = ref(Date.now())
  const tick = setInterval(() => (now.value = Date.now()), 15_000)
  onScopeDispose(() => clearInterval(tick))
  const age = computed(() => (now.value && at.value ? ago(at.value) : ''))

  function get(refresh = false): Promise<ProviderChapter[]> {
    const s = source()
    if (!s) return Promise.resolve([])
    if (!refresh && data.value && at.value && Date.now() - Date.parse(at.value) < FRESH_MS)
      return Promise.resolve(data.value)
    if (pending && !refresh) return pending
    const mine = ++seq
    loading.value = true
    const p = providerChapters(s.provider, s.manga_id, refresh)
      .then((r) => {
        if (mine === seq) {
          data.value = r.list
          at.value = r.at
          error.value = ''
        }
        return r.list
      })
      .catch((e) => {
        if (mine === seq) error.value = errorMessage(e)
        throw e
      })
      .finally(() => {
        if (mine === seq) {
          loading.value = false
          pending = undefined
        }
      })
    pending = p
    return p
  }
  function reset() {
    seq++
    pending = undefined
    loading.value = false
    data.value = at.value = undefined
    error.value = ''
  }
  return { data, at, age, loading, error, get, reset }
}

// the ones the library lacks that can be downloaded, the first of each number
export function missingChapters(list: ProviderChapter[]): ProviderChapter[] {
  const seen = new Set<number>()
  return list.filter(
    (c) => !c.downloaded && !c.unavailable && !seen.has(c.number) && !!seen.add(c.number)
  )
}

// the chapters exactly as listed (by url, else number and title): one download job
export const chapterRef = (c: ProviderChapter): ChapterRef => ({
  number: c.number,
  title: c.title,
  url: c.url
})
export function downloadChapters(provider: string, mangaId: string, list: ProviderChapter[]) {
  return ok(
    client.POST('/v1/downloads', {
      body: { provider, manga_id: mangaId, chapter_refs: list.map(chapterRef) }
    })
  )
}

export interface MissingOptions {
  // the manga's provider chapters (useProviderChapters' get)
  list: () => Promise<ProviderChapter[]>
  provider: string
  mangaId: string
  title: string
  folder: string
  // the plan of this one chapter (its number), titled so
  one?: number
}

// "Download all missing" as the plan dialog's spec (no hash), its plan the fetch's view: the
// chapters, the folder, format and processing (the
// server's, DownloadProcessingBadge); applied, one download job of the planned
// chapters, no new list (the job skips what the library got meanwhile: download.skip_if_exists)
export function downloadMissingSpec(o: MissingOptions): PlanSpec {
  const providers = useProviders()
  let planned: { todo: ProviderChapter[]; plan: NonNullable<ChangeResponse['plan']> } | undefined
  async function run(apply: boolean): Promise<ChangeResponse> {
    if (!apply || !planned) planned = await makePlan()
    const { todo, plan } = planned
    const job =
      apply && todo.length ? await downloadChapters(o.provider, o.mangaId, todo) : undefined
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
  async function makePlan() {
    const list = await o.list()
    const todo = missingChapters(list)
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
      found: todo.map((c) => ({ number: c.number, title: c.title, url: c.url })),
      not_found: [],
      downloaded: [],
      lines: todo.map((c) =>
        t('plan.download_missing.line', { n: c.number, title: JSON.stringify(c.title) })
      ),
      format: what.format
    }
    return {
      todo,
      plan: {
        kind: 'download-missing',
        hash: '',
        summary: t('plan.fill.summary', { from: providers.name(o.provider) }, todo.length),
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
    run
  }
}
