import client, { ok } from '@/api/client'
import type { useAction } from './useAction'

// scanLibrary queues the library scan, the same everywhere (the library's Scan, health's
// fixes): new folders, moved ones and the publication statuses
export function scanLibrary(action: ReturnType<typeof useAction>) {
  return action.run(
    () => ok(client.POST('/v1/library/scan', { body: { statuses: true } })),
    (j) => `Scan queued (job ${j.id}): it adds the new folders and finds the ones that moved`
  )
}
