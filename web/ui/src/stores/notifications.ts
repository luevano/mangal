import { defineStore } from 'pinia'
import { ref } from 'vue'
import client, { ok } from '@/api/client'
import type { Notification } from '@/api/schemas'
import { useEvents } from './events'
import { useStatus } from './status'

// the notifications picked: the ids, or all of them
export type NotificationsPick = { ids: number[] } | { all: true }

// the user's notifications, kept on the server (the last 500, the TUI's too): the bell's
// unread count, and version for the page to reload; the notifications topic says when
// another tab or a TUI changed them.
export const useNotifications = defineStore('notifications', () => {
  const unread = ref(0)
  const version = ref(0)

  async function count() {
    if (!useStatus().allows('GET /v1/notifications/unread')) return
    try {
      unread.value = (await ok(client.GET('/v1/notifications/unread'))).count
    } catch {
      // the status says when the server is down
    }
  }

  function changed() {
    version.value++
    return count()
  }

  // add keeps a notification; without the permission it's a toast only
  async function add(level: Notification['level'], text: string) {
    if (!useStatus().allows('POST /v1/notifications')) return
    try {
      await ok(client.POST('/v1/notifications', { body: { level, text } }))
      await changed()
    } catch {
      // the toast was shown, the server down or the login gone: nothing more to tell
    }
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

  return { unread, version, count, add, mark, clear, listen }
})
