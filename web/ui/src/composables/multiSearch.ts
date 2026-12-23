import { onScopeDispose, ref } from 'vue'
import client, { ok } from '@/api/client'
import { errorLine, errorMessage } from '@/api/errors'
import type { Manga, Provider } from '@/api/schemas'

// ProviderResults is a provider's part of a search.
export interface ProviderResults {
  loading: boolean
  // the whole error, and its line
  error: string
  line?: string
  mangas: Manga[]
}

// what each provider answered lately ("id/query"), wherever it was searched. The server keeps the
// results found; a site that fails or finds nothing would be asked, and waited for, every time
const KEEP = 5 * 60_000
const kept = new Map<string, { at: number; error: string; line?: string; mangas: Manga[] }>()
export const forgetSearches = () => kept.clear()

const searchProvider = (provider: string, q: string, signal: AbortSignal): Promise<Manga[]> =>
  ok(
    client.GET('/v1/providers/{provider}/search', {
      params: { path: { provider }, query: { q } },
      signal
    })
  )
export const searchSite = async (source: string, q: string, signal: AbortSignal) =>
  (
    await ok(
      client.GET('/v1/metadata/{source}/search', {
        params: { path: { source }, query: { q } },
        signal
      })
    )
  ).map((r): Manga => ({ id: r.id, title: r.title, cover: r.cover, url: r.url }))

// useMultiSearch searches providers, one request each: every provider's results (by its id)
// fill in as it answers, the ones before kept until then. A new search aborts the one before, searchOne only that provider's.
// The same search again asks the site, any other takes what it answered in the last 5 minutes.
// ask: what asks one of them (a metadata site's search: searchSite)
export function useMultiSearch(ask = searchProvider) {
  const results = ref<Record<string, ProviderResults>>({})
  const aborts = new Map<string, AbortController>()
  const last = new Map<string, string>()

  async function searchOne(id: string, q: string) {
    aborts.get(id)?.abort()
    const key = `${id}/${q.trim().toLowerCase()}`
    const had = kept.get(key)
    const again = last.get(id) === key
    last.set(id, key)
    if (had && !again && Date.now() - had.at < KEEP) {
      results.value[id] = { loading: false, error: had.error, line: had.line, mangas: had.mangas }
      return
    }
    const ctl = new AbortController()
    aborts.set(id, ctl)
    results.value[id] = {
      loading: true,
      error: '',
      mangas: results.value[id]?.mangas ?? []
    }
    const r = results.value[id]!
    try {
      r.mangas = await ask(id, q, ctl.signal)
    } catch (e) {
      if (ctl.signal.aborted) return
      r.error = errorMessage(e)
      r.line = errorLine(e)
      r.mangas = []
    }
    r.loading = false
    kept.set(key, { at: Date.now(), error: r.error, line: r.line, mangas: r.mangas })
  }
  function clear() {
    aborts.forEach((ctl) => ctl.abort())
    last.clear()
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

  // the requests still going stop, what's found stays
  function stop() {
    aborts.forEach((ctl) => ctl.abort())
  }

  onScopeDispose(clear)
  return { results, search, searchOne, clear, stop }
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
