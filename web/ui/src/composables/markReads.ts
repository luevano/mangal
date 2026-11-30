import client, { ok } from '@/api/client'
import type { MarkReadsResult as Result } from '@/api/schemas'
import { loadIncognito } from '@/reader/reader'

// the manga whose chapters are marked: a library manga, or a provider's manga
export type MarkTarget = { library_manga: number } | { provider: string; manga_id: string }

// markReads marks the chapters the selector picks ("-12": every one up to 12) read, or
// unread, in the user's read history; sync false doesn't count it on the trackers, nor does
// the reader's incognito (mangal's own history only).
export function markReads(
  target: MarkTarget,
  chapters: string,
  unread = false,
  sync = !loadIncognito()
): Promise<Result> {
  return ok(client.POST('/v1/history/mark', { body: { ...target, chapters, unread, sync } })).then((r) => {
    // nothing marked because every chapter was skipped is a failure, not a success
    if (!r.changed && r.skipped) throw new Error(marked(r, unread))
    return r
  })
}

// numbers is the selector of these chapter numbers.
export const numbers = (list: number[]) => [...new Set(list)].map(String).join(',')

// marked says what a mark did, for a toast.
export function marked(r: Result, unread = false): string {
  let s = `Marked ${r.changed} ${r.changed === 1 ? 'chapter' : 'chapters'} ${unread ? 'unread' : 'read'}`
  if (r.synced.length) s += `, sent to ${r.synced.join(', ')}`
  if (r.skipped) s += ` (${r.skipped} without a provider's manga skipped)`
  if (r.error) s += ` (${r.error})`
  return s
}
