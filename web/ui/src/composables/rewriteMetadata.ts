import { change } from '@/api/changes'
import type { PlanSpec } from '@/stores/plan'

// the plan of rewriting the metadata in the library mangas' files from their primary link
export function rewriteMetadata(mangas: number[], title?: string): PlanSpec {
  return {
    title: mangas.length === 1 && title ? `Rewrite the files' metadata of ${title}` : `Rewrite the files' metadata of ${mangas.length} manga`,
    verb: 'Rewrite',
    run: change('POST', '/library/rewrite-metadata', { mangas })
  }
}
