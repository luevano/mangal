import { ref, watch } from 'vue'
import client, { ok } from '@/api/client'
import { errorMessage } from '@/api/errors'
import { t } from '@/i18n'

export interface ChapterPageInfo {
  n: number
  key?: string
  error?: string
}

// the pages of a volume's chapters, by path: one chapter after another, front to back; none
// while closed (no paths)
export function useChapterPages(manga: () => number, paths: () => string[]) {
  const pages = ref<Record<string, ChapterPageInfo>>({})
  let round = 0
  watch(
    () => paths().join('\n'),
    async () => {
      const mine = ++round
      pages.value = {}
      for (const path of paths()) {
        let p: ChapterPageInfo
        try {
          const r = await ok(
            client.GET('/v1/library/mangas/{id}/pages', {
              params: { path: { id: manga() }, query: { path } }
            })
          )
          p = r.pdf ? { n: 0, error: t('repack.pdf') } : { n: r.pages.length, key: r.key }
        } catch (e) {
          p = { n: 0, error: errorMessage(e) }
        }
        if (mine !== round) return
        pages.value[path] = p
      }
    },
    { immediate: true }
  )
  return pages
}
