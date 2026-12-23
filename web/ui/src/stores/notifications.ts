import { defineStore } from 'pinia'
import { ref } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import client, { ok } from '@/api/client'
import type { Notification } from '@/api/schemas'
import { t } from '@/i18n'
import { useEvents } from './events'
import { useStatus, type Operation } from './status'

// the notifications picked: the ids, or all of them
export type NotificationsPick = { ids: number[] } | { all: true }

// the page of a notification's category, for one without a subject (older ones): the watches,
// downloads, jobs, health or operations
const pages: Record<Notification['category'], { name: string; op?: Operation }> = {
  watch: { name: 'watches' },
  download: { name: 'downloads' },
  job: { name: 'jobs' },
  health: { name: 'health', op: 'GET /v1/health' },
  change: { name: 'ops', op: 'GET /v1/ops' }
}
export const notificationPage = Object.fromEntries(
  (['watch', 'download', 'job', 'health', 'change'] as const).map((c) => [
    c,
    t(`app.notification_page.${c}`)
  ])
) as Record<Notification['category'], string>

type Subject = NonNullable<Notification['subject']>
// the job kinds with a page of their own (the rest go to Jobs)
const kindPages = ['check', 'sources', 'urls', 'readers', 'scan', 'health']
// where a subject is: its page, a job on its kind's page, an operation or a health finding on
// their list (picked)
function subjectTo(s: Subject): { to: RouteLocationRaw; op?: Operation } {
  switch (s.kind) {
    case 'manga':
      return {
        to: { name: 'library-manga', params: { id: s.id, slug: s.manga?.slug || undefined } }
      }
    case 'watch':
      return { to: { name: 'watch', params: { id: s.id } } }
    case 'job':
      if (s.of === 'download') return { to: { name: 'downloads' } }
      return {
        to: kindPages.includes(s.of ?? '')
          ? { name: 'job-kind', params: { kind: s.of }, query: { job: s.id } }
          : { name: 'jobs' }
      }
    case 'op':
      return { to: { name: 'ops', query: { op: s.id } }, op: 'GET /v1/ops' }
    case 'health':
      return { to: { name: 'health', query: { q: s.id } }, op: 'GET /v1/health' }
    case 'provider-manga':
      return { to: { name: 'provider-manga', params: { provider: s.of ?? '', manga: s.id } } }
  }
}
export const subjectName = Object.fromEntries(
  (['manga', 'watch', 'job', 'op', 'health', 'provider-manga'] as const).map((k) => [
    k,
    t(`app.notification_subject.${k.replace('-', '_')}`)
  ])
) as Record<Subject['kind'], string>

// where a click on a notification goes: what it's about, else its category's page; none when
// it's gone or without its permission
export function notificationTo(x: Notification): RouteLocationRaw | undefined {
  if (x.subject?.gone) return undefined
  const p = x.subject
    ? subjectTo(x.subject)
    : { to: { name: pages[x.category].name }, op: pages[x.category].op }
  return !p.op || useStatus().allows(p.op) ? p.to : undefined
}
// what notificationTo goes to, for its label
export function notificationTarget(x: Notification): string {
  return x.subject ? subjectName[x.subject.kind] : notificationPage[x.category]
}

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
