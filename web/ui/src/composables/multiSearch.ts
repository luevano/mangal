import { onScopeDispose, ref } from 'vue'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { Manga, Provider } from '@/api/schemas'

// ProviderResults is a provider's part of a search.
export interface ProviderResults {
  loading: boolean
  error: string
  mangas: Manga[]
}

// useMultiSearch searches providers, one request each: every provider's results (by its id)
// fill in as it answers, the ones before kept until then. A new search aborts the one before, searchOne only that provider's.
export function useMultiSearch() {
  const results = ref<Record<string, ProviderResults>>({})
  const aborts = new Map<string, AbortController>()

  async function searchOne(id: string, q: string) {
    aborts.get(id)?.abort()
    const ctl = new AbortController()
    aborts.set(id, ctl)
    results.value[id] = {
      loading: true,
      error: '',
      mangas: results.value[id]?.mangas ?? []
    }
    const r = results.value[id]!
    try {
      r.mangas = await ok(
        client.GET('/v1/providers/{provider}/search', {
          params: { path: { provider: id }, query: { q } },
          signal: ctl.signal
        })
      )
    } catch (e) {
      if (ctl.signal.aborted) return
      r.error = errorMessage(e)
      r.mangas = []
    }
    r.loading = false
  }
  function clear() {
    aborts.forEach((ctl) => ctl.abort())
    results.value = {}
  }
  function search(providers: Provider[], q: string) {
    for (const id of Object.keys(results.value)) {
      if (providers.some((p) => p.id === id)) continue
      aborts.get(id)?.abort()
      delete results.value[id]
    }
    providers.forEach((p) => void searchOne(p.id, q))
  }

  onScopeDispose(clear)
  return { results, search, searchOne, clear }
}

// storedProviders are the provider ids ticked last under the key, undefined when none
// were (or the storage can't be read).
export function storedProviders(key: string): string[] | undefined {
  try {
    const v = JSON.parse(localStorage.getItem(key) ?? 'null')
    return Array.isArray(v) ? v.filter((x) => typeof x === 'string') : undefined
  } catch {
    return undefined
  }
}

// storeProviders remembers the provider ids ticked under the key, in this browser.
export function storeProviders(key: string, ids: string[]) {
  try {
    localStorage.setItem(key, JSON.stringify(ids))
  } catch {
    // private mode: not remembered
  }
}
