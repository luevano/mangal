import client, { ok } from '@/api/client'
import type { ChangeResponse, ChapterRef, Processing, ProviderChapter } from '@/api/schemas'
import type { FillPlan } from '@/components/plan/types'
import type { PlanSpec } from '@/stores/plan'
import { useProviders } from '@/stores/providers'
import { defaultFormat } from './versions'
import { hasSteps } from './processing'

// a library manga's chapters on its provider, as the provider page lists them: downloaded
// is the library's match by number (the same as the watches'), one request per manga
export function providerChapters(provider: string, mangaId: string) {
  return ok(client.GET('/v1/providers/{provider}/chapters', { params: { path: { provider }, query: { manga_id: mangaId } } }))
}

// the ones the library lacks that can be downloaded, the first of each number
export function missingChapters(list: ProviderChapter[]): ProviderChapter[] {
  const seen = new Set<number>()
  return list.filter((c) => !c.downloaded && !c.unavailable && !seen.has(c.number) && !!seen.add(c.number))
}

// the chapters exactly as listed (by url, else number and title): one download job
export const chapterRef = (c: ProviderChapter): ChapterRef => ({ number: c.number, title: c.title, url: c.url })
export function downloadChapters(provider: string, mangaId: string, list: ProviderChapter[]) {
  return ok(client.POST('/v1/downloads', { body: { provider, manga_id: mangaId, chapter_refs: list.map(chapterRef) } }))
}

export interface MissingOptions {
  provider: string
  mangaId: string
  title: string
  folder: string
  // the manga's processing (its own, else the server's default) and its profile's name
  processing?: Processing
  profile?: string
}

// "Download all missing" as the plan dialog's spec (no hash: the list is asked again on
// apply, like the fill), its plan the fetch's view: the chapters, the folder, format and
// processing; applied, one download job
export function downloadMissingSpec(o: MissingOptions): PlanSpec {
  const providers = useProviders()
  async function run(apply: boolean): Promise<ChangeResponse> {
    const list = await providerChapters(o.provider, o.mangaId)
    const todo = missingChapters(list)
    const unavailable = new Set(list.filter((c) => !c.downloaded && c.unavailable).map((c) => c.number)).size
    const config = await ok(client.GET('/v1/config')).catch(() => undefined)
    const detail: FillPlan = {
      provider: o.provider,
      manga_id: o.mangaId,
      manga_title: o.title,
      from: o.provider,
      folder: o.folder,
      found: todo.map((c) => ({ number: c.number, title: c.title, url: c.url })),
      not_found: [],
      downloaded: [],
      lines: todo.map((c) => `download chapter ${c.number} ${JSON.stringify(c.title)}`),
      format: defaultFormat(config)
    }
    if (hasSteps(o.processing)) Object.assign(detail, { processing: o.processing, processing_profile: o.profile })
    const job = apply && todo.length ? await downloadChapters(o.provider, o.mangaId, todo) : undefined
    return {
      applied: apply,
      plan: {
        kind: 'download-missing',
        hash: '',
        summary: `${todo.length} chapters from ${providers.name(o.provider)}`,
        lines: detail.lines,
        warnings: unavailable ? [`${unavailable} unavailable on ${providers.name(o.provider)}, skipped: From another provider gets them.`] : undefined,
        nothing: !todo.length,
        detail
      },
      result: apply ? { kind: 'download-missing', summary: job ? `Queued: ${job.title}` : 'Nothing to get.' } : undefined
    }
  }
  return { title: `Download the missing chapters of ${o.title}`, verb: 'Download', run }
}
