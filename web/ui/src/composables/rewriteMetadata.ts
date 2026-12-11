import { change } from '@/api/changes'
import type { PlanSpec } from '@/stores/plan'

// the plan of rewriting the metadata in the library mangas' files from their primary link;
// the fields the new metadata lacks are dropped unless ticked to keep
export function rewriteMetadata(mangas: number[], title?: string): PlanSpec {
  const kept: string[] = []
  return {
    title: mangas.length === 1 && title ? `Rewrite the files' metadata of ${title}` : `Rewrite the files' metadata of ${mangas.length} manga`,
    verb: 'Rewrite',
    run: (apply, fields) => change('POST', '/library/rewrite-metadata', kept.length ? { mangas, keep: kept } : { mangas })(apply, fields),
    keep: {
      label: "The new metadata lacks these, so they're removed from the ComicInfo.xml; tick the ones to keep:",
      options: (plan) => (plan.detail as { Removable?: string[] } | undefined)?.Removable ?? [],
      kept
    }
  }
}
