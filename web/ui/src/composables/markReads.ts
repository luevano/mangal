import client, { ok } from '@/api/client'
import type { MarkReadsResult as Result } from '@/api/schemas'
import { loadIncognito } from '@/reader/reader'
import { t } from '@/i18n'

// the manga whose chapters are marked: a library manga, or a provider's manga
// (with one of its sources, also the chapters it lists that the library lacks)
export type MarkTarget =
  | { library_manga: number; provider?: string; manga_id?: string }
  | { provider: string; manga_id: string }

// markReads marks the chapters the selector picks ("-12": every one up to 12, "-v2:5" up to
// volume 2's 5) read, or
// unread, in the user's read history; sync false doesn't count it on the trackers, nor does
// the reader's incognito (mangal's own history only).
export function markReads(
  target: MarkTarget,
  chapters: string,
  unread = false,
  sync = !loadIncognito()
): Promise<Result> {
  return ok(client.POST('/v1/history/mark', { body: { ...target, chapters, unread, sync } }))
}

// numbers is the selector of these chapters (numbers, or chapter()'s).
export const numbers = (list: (number | string)[]) => [...new Set(list.map(String))].join(',')

// chapter is the selector of a chapter of a volume ("v2:5"), the number alone without one.
export const chapter = (volume: number, number: number) =>
  volume ? `v${volume}:${number}` : String(number)

// marked says what a mark did, for a toast.
export function marked(r: Result, unread = false): string {
  let s = t(unread ? 'app.marked.unread' : 'app.marked.read', r.changed)
  if (r.synced.length) s += t('app.marked.synced', { trackers: r.synced.join(', ') })
  if (r.error) s += t('app.marked.error', { error: r.error })
  return s
}
