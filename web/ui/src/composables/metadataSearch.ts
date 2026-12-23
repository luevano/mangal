import { computed, onScopeDispose, ref } from 'vue'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import type { MetadataResult, MetadataSource } from '@/api/schemas'

export interface SourceResults {
  source: MetadataSource
  loading: boolean
  error: string
  results?: MetadataResult[]
}

// useMetadataSearch searches metadata sites, one request each, so each fills in as it answers.
// A new search aborts the one before.
export function useMetadataSearch() {
  const searches = ref<SourceResults[]>([])
  let abort: AbortController | undefined

  function search(sources: MetadataSource[], q: string) {
    abort?.abort()
    const query = q.trim()
    if (!query) return
    const ctl = (abort = new AbortController())
    searches.value = sources.map((source) => ({ source, loading: true, error: '' }))
    searches.value.forEach(async (s) => {
      try {
        s.results = await ok(
          client.GET('/v1/metadata/{source}/search', {
            params: { path: { source: s.source.code }, query: { q: query } },
            signal: ctl.signal
          })
        )
      } catch (e) {
        if (ctl.signal.aborted) return
        s.error = errorMessage(e)
      }
      s.loading = false
    })
  }

  const stop = () => abort?.abort()
  onScopeDispose(stop)
  return {
    searches,
    searching: computed(() => searches.value.some((s) => s.loading)),
    search,
    stop,
    // the running search's, for requests that end with it
    signal: () => abort?.signal
  }
}
