import { defineStore } from 'pinia'
import { ref, watchEffect } from 'vue'
import { useRoute, type RouteLocationRaw, type RouteRecordNameGeneric } from 'vue-router'
import router from '@/router'

export interface Crumb {
  title: string
  to?: RouteLocationRaw
}

// the breadcrumbs of the shown view (the TUI's window titles); the page title follows.
// Each page's trail is kept by its path, so a page opened from another can continue it.
export const useCrumbs = defineStore('crumbs', () => {
  const list = ref<Crumb[]>([])
  // the last change was the shown page's own (not another page): AppCrumbs slides it
  const inPage = ref(false)
  const trails = new Map<string, Crumb[]>()
  function set(c: Crumb[], path?: string) {
    list.value = c
    if (path) trails.set(path, c)
    document.title = c.length ? `${c[c.length - 1]!.title} · mangal` : 'mangal'
  }
  return { list, inPage, trails, set }
})

// the page the browser's back goes to, as vue-router keeps it
export const backPath = () => (window.history.state?.back as string | null | undefined) ?? undefined

// crumbs sets the view's breadcrumbs, again when what they read changes. from: the pages
// (route names) whose trail it continues when opened from one of them, with how many of
// its own last crumbs (a manga opened from a search: the search's trail and the manga).
export function crumbs(
  fn: () => Crumb[],
  from: Partial<Record<Exclude<RouteRecordNameGeneric, symbol | undefined | null>, number>> = {}
) {
  const c = useCrumbs()
  const route = useRoute()
  let first = true
  watchEffect(() => {
    const own = fn()
    c.inPage = !first
    first = false
    const back = backPath()
    const prev = back ? c.trails.get(back) : undefined
    const name = back ? router.resolve(back).name : undefined
    const tail = typeof name === 'string' ? from[name] : undefined
    if (prev?.length && tail) {
      const last = prev[prev.length - 1]!
      c.set([...prev.slice(0, -1), { ...last, to: back }, ...own.slice(-tail)], route.fullPath)
      return
    }
    c.set(own, route.fullPath)
  })
}
