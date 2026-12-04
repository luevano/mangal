import { defineStore } from 'pinia'
import { reactive } from 'vue'
import { storedProviders, storeProviders } from '@/composables/multiSearch'

// which providers a search asks, per storage key (the providers page and the search share
// one; each dialog has its own), remembered in this browser and kept in step across tabs.
// Nothing stored yet: all of them.
export const useSearchPicks = defineStore('searchPicks', () => {
  const stored = reactive(new Map<string, string[] | undefined>())
  function read(key: string) {
    if (!stored.has(key)) stored.set(key, storedProviders(key))
    return stored.get(key)
  }
  const isOn = (key: string, id: string) => read(key)?.includes(id) ?? true
  function set(key: string, ids: string[]) {
    stored.set(key, ids)
    storeProviders(key, ids)
  }
  // among: every provider the key's search can ask
  function toggle(key: string, id: string, among: string[]) {
    const on = among.filter((x) => isOn(key, x))
    set(key, isOn(key, id) ? on.filter((x) => x !== id) : [...on, id])
  }
  window.addEventListener('storage', (e) => {
    if (e.key && stored.has(e.key)) stored.set(e.key, storedProviders(e.key))
  })
  return { isOn, set, toggle }
})
