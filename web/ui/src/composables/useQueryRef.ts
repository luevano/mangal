import { computed, type WritableComputedRef } from 'vue'
import { useRoute, useRouter, type LocationQuery, type Router } from 'vue-router'

// the query last asked for, until the router has it: two writes in a row each start from it
// (from the router's, the second would undo the first)
let latest: LocationQuery | undefined

// patchQuery changes some keys of the page's query ('', undefined or [] drops one), keeping the rest
export function patchQuery(router: Router, changes: Record<string, string | string[] | undefined>) {
  const query: LocationQuery = { ...(latest ?? router.currentRoute.value.query) }
  for (const [k, v] of Object.entries(changes)) {
    if (v === undefined || v === '' || (Array.isArray(v) && !v.length)) delete query[k]
    else query[k] = v
  }
  latest = query
  Promise.resolve(router.replace({ query })).finally(() => {
    if (latest === query) latest = undefined
  })
}

// useQueryRef is a page's filter kept in the URL (a reload or a shared link keeps it): the
// query key's value, '' (or the default) when it's not there
export function useQueryRef(key: string, fallback = ''): WritableComputedRef<string> {
  const route = useRoute()
  const router = useRouter()
  return computed({
    get: () => {
      const v = route.query[key]
      return typeof v === 'string' ? v : fallback
    },
    set: (v: string) => patchQuery(router, { [key]: v === fallback ? undefined : v })
  })
}
