import type { RouteLocationRaw } from 'vue-router'

// a manga's page, the same rule everywhere: the library manga when it's in the library, else
// the provider's manga, else none
export function mangaRoute(
  library?: number | null,
  provider?: string,
  mangaId?: string
): RouteLocationRaw | undefined {
  if (library) return { name: 'library-manga', params: { id: library } }
  if (provider && mangaId) return { name: 'provider-manga', params: { provider, manga: mangaId } }
  return undefined
}
