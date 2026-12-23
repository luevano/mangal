import { defineStore } from 'pinia'
import { reactive } from 'vue'
import client, { ok } from '@/api/client'
import { useStatus } from '@/stores/status'

// mangas: the providers' searches; metadata: the metadata sites'
export type SearchKind = 'mangas' | 'metadata'

// your last searches, the newest first: the server keeps them for you, the TUI's with them.
// They only help: one that can't be loaded or saved is no error to show
export const useRecentSearches = defineStore('recentSearches', () => {
  const lists = reactive<Record<SearchKind, string[]>>({ mangas: [], metadata: [] })
  const path = (kind: SearchKind) => ({ params: { path: { kind } } })
  // counts the changes, sent and saved: a list asked before one is older than what's shown (the
  // provider searches take the browser's connections, so a list can arrive much later)
  let changes = 0
  const saved = () => void changes++
  async function load(kind: SearchKind) {
    if (!useStatus().allows('GET /v1/me/searches/{kind}')) return
    const before = changes
    try {
      const list = await ok(client.GET('/v1/me/searches/{kind}', path(kind)))
      if (changes === before) lists[kind] = list
    } catch {
      // what's shown stays
    }
  }
  function add(kind: SearchKind, query: string) {
    if (!useStatus().allows('POST /v1/me/searches/{kind}')) return
    changes++
    lists[kind] = [query, ...lists[kind].filter((q) => q !== query)]
    client.POST('/v1/me/searches/{kind}', { ...path(kind), body: { query } }).then(saved, saved)
  }
  // one, or all of the kind
  async function remove(kind: SearchKind, query?: string) {
    changes++
    lists[kind] = query === undefined ? [] : lists[kind].filter((q) => q !== query)
    await client
      .DELETE('/v1/me/searches/{kind}', {
        params: { path: { kind }, query: { q: query } }
      })
      .then(saved, saved)
  }
  return { lists, load, add, remove }
})
