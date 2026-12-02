import { defineStore } from 'pinia'
import { ref } from 'vue'
import { useNotifications } from './notifications'

export interface Toast {
  id: number
  kind: 'info' | 'success' | 'warning' | 'danger'
  text: string
}

// the TUI's rule (tui/base/notifications.go): a minimum plus the time to read it, longer
// for a warning or an error, at most toastMax
export const toastMin = 4000
export const toastPerChar = 60
export const toastMax = 30000

export function readableMs(kind: Toast['kind'], text: string) {
  let ms = toastMin + [...text].length * toastPerChar
  if (kind === 'warning' || kind === 'danger') ms *= 1.5
  return Math.min(ms, toastMax)
}

export const useToasts = defineStore('toasts', () => {
  const list = ref<Toast[]>([])
  const timers = new Map<number, { timer?: ReturnType<typeof setTimeout>; left: number; since: number }>()
  let next = 1

  // push shows a result of an action and keeps it in the user's notifications
  function push(kind: Toast['kind'], text: string, ms?: number) {
    useNotifications().add(kind === 'danger' ? 'error' : kind, text)
    return flash(kind, text, ms)
  }

  // flash only shows it (UI feedback: copied, a form's check); ms is at least the readable
  // time, 0 keeps it until dismissed
  function flash(kind: Toast['kind'], text: string, ms?: number) {
    const id = next++
    list.value.push({ id, kind, text })
    if (ms !== 0) {
      timers.set(id, { left: Math.max(ms ?? 0, readableMs(kind, text)), since: 0 })
      resume(id)
    }
    return id
  }

  function dismiss(id: number) {
    clearTimeout(timers.get(id)?.timer)
    timers.delete(id)
    list.value = list.value.filter((t) => t.id !== id)
  }

  // while the pointer is on it
  function pause(id: number) {
    const t = timers.get(id)
    if (!t?.timer) return
    clearTimeout(t.timer)
    t.timer = undefined
    t.left -= Date.now() - t.since
  }

  function resume(id: number) {
    const t = timers.get(id)
    if (!t || t.timer) return
    t.since = Date.now()
    t.timer = setTimeout(() => dismiss(id), Math.max(t.left, 0))
  }

  return { list, push, flash, dismiss, pause, resume }
})
