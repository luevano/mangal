import { defineStore } from 'pinia'
import { computed, reactive } from 'vue'
import { storedProviders, storeProviders } from '@/composables/multiSearch'
import { useProviders } from './providers'

// the switches of the providers page
export const searchPicksKey = 'mangal.search.providers'

// which providers a search asks, per storage key, remembered in this browser and kept in step
// across tabs. Nothing stored yet: all of them. A dialog's search starts with a copy of the
// providers page's: its own until it closes, never stored.
export const useSearchPicks = defineStore('searchPicks', () => {
  const stored = reactive(new Map<string, string[] | undefined>())
  function read(key: string) {
    if (!stored.has(key)) stored.set(key, storedProviders(key))
    return stored.get(key)
  }
  const isOn = (key: string, id: string) => read(key)?.includes(id) ?? true
  function set(key: string, ids: string[]) {
    stored.set(key, ids)
    if (!copies.has(key)) storeProviders(key, ids)
  }
  const copies = new Set<string>()
  let copied = 0
  function copy(from: string) {
    const key = `copy:${copied++}`
    copies.add(key)
    stored.set(key, read(from))
    return key
  }
  // among: every provider the key's search can ask
  function toggle(key: string, id: string, among: string[]) {
    const on = among.filter((x) => isOn(key, x))
    set(key, isOn(key, id) ? on.filter((x) => x !== id) : [...on, id])
  }
  window.addEventListener('storage', (e) => {
    if (e.key && stored.has(e.key)) stored.set(e.key, storedProviders(e.key))
  })
  return { isOn, set, toggle, copy }
})

// useProviderPicks is a search's provider picks under key: the ones it may ask (ids, else
// every enabled one), those on, and the funnel's count ("2/5", none while all are on)
export function useProviderPicks(key: () => string, ids: () => string[] | undefined) {
  const providers = useProviders()
  const picks = useSearchPicks()
  const among = computed(() => ids() ?? providers.enabled.map((p) => p.id))
  const on = computed(() => among.value.filter((id) => picks.isOn(key(), id)))
  const count = computed(() =>
    on.value.length < among.value.length ? `${on.value.length}/${among.value.length}` : undefined
  )
  return { among, on, count, name: providers.name, set: (ids: string[]) => picks.set(key(), ids) }
}
