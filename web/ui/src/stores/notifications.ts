import { defineStore } from 'pinia'
import { ref } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import client, { ok } from '@/api/client'
import type { Notification } from '@/api/schemas'
import { useEvents } from './events'
import { useStatus, type Operation } from './status'

// the notifications picked: the ids, or all of them
export type NotificationsPick = { ids: number[] } | { all: true }

// the page a notification is about, by its category (a notification carries no manga, watch or
// job id): the watches, downloads, jobs, health or operations; none without its permission
const pages: Record<Notification['category'], { name: string; op?: Operation }> = {
  watch: { name: 'watches' },
  download: { name: 'downloads' },
  job: { name: 'jobs' },
  health: { name: 'health', op: 'GET /v1/health' },
  change: { name: 'ops', op: 'GET /v1/ops' }
}
export function notificationTo(x: Notification): RouteLocationRaw | undefined {
  const p = pages[x.category]
  return p && (!p.op || useStatus().allows(p.op)) ? { name: p.name } : undefined
}
export const notificationPage: Record<Notification['category'], string> = { watch: 'Watches', download: 'Downloads', job: 'Jobs', health: 'Health', change: 'Operations' }

// how many the bell lists
export const bellSize = 10

// the user's notifications, kept by the server (the last 500): the bell's latest and unread
// count, version for the page to reload; the notifications topic says when they changed (a
// job done, a watch's new chapters, another tab). Not yours (audience): the server's.
export const useNotifications = defineStore('notifications', () => {
  const unread = ref(0)
  const latest = ref<Notification[]>([])
  const total = ref(0)
  const version = ref(0)

  async function load() {
    if (!useStatus().allows('GET /v1/notifications')) return
    try {
      const [list, count] = await Promise.all([
        ok(client.GET('/v1/notifications', { params: { query: { limit: bellSize } } })),
        ok(client.GET('/v1/notifications/unread'))
      ])
      latest.value = list.notifications
      total.value = list.total
      unread.value = count.count
    } catch {
      // the status says when the server is down
    }
  }

  function changed() {
    version.value++
    return load()
  }

  async function mark(pick: NotificationsPick, read: boolean) {
    await ok(client.POST('/v1/notifications/mark', { body: { ...pick, read } }))
    await changed()
  }

  async function clear(pick: NotificationsPick) {
    await ok(client.POST('/v1/notifications/clear', { body: pick }))
    await changed()
  }

  let off: (() => void) | undefined
  function listen() {
    if (off) return
    off = useEvents().on('notifications', changed)
  }

  return { unread, latest, total, version, load, mark, clear, listen }
})
