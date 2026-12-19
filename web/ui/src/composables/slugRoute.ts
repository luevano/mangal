import { watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'

// useSlugRoute keeps a manga route's :slug the manga's: the id decides, a missing or stale
// slug is replaced in the URL (router.replace, no history entry). slug is undefined until
// the manga is loaded.
export function useSlugRoute(slug: () => string | undefined) {
  const route = useRoute()
  const router = useRouter()
  watch(
    // the route's too: the same page opened again with another slug
    () => [slug(), route.params.slug] as const,
    ([s]) => {
      if (s === undefined) return
      const want = s || undefined
      if ((route.params.slug || undefined) === want) return
      void router.replace({
        name: route.name ?? undefined,
        params: { ...route.params, slug: want },
        query: route.query,
        hash: route.hash
      })
    },
    { immediate: true }
  )
}
