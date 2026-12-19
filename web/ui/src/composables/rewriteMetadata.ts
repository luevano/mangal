import { t } from '@/i18n'
import { change } from '@/api/changes'
import type { PlanSpec } from '@/stores/plan'

// the plan of rewriting the metadata in the library mangas' files from their primary link;
// the fields the new metadata lacks are dropped unless ticked to keep
export function rewriteMetadata(mangas: number[], title?: string): PlanSpec {
  const kept: string[] = []
  return {
    title: mangas.length === 1 && title ? `Rewrite the files' metadata of ${title}` : `Rewrite the files' metadata of ${mangas.length} manga`,
    verb: t('plan.verb.rewrite'),
    run: (apply, fields) => change('POST', '/library/rewrite-metadata', kept.length ? { mangas, keep: kept } : { mangas })(apply, fields),
    keep: {
      label: "The new metadata lacks these, so they're removed from the ComicInfo.xml; tick the ones to keep:",
      options: (plan) => (plan.detail as { Removable?: string[] } | undefined)?.Removable ?? [],
      kept
    }
  }
}

// the plan's detail (core.RewriteMetadataDetail, Go's JSON: nil slices are null)
interface RewriteDownload {
  Path: string
  Format: string
}
export interface MetadataRewrite {
  Manga: { ID: number; Title: string; Slug?: string }
  ID: { raw: string; code: string }
  Title: string
  Binding?: { origin?: string; score?: number; approved?: boolean } | null
  Note: string
  Fields: { Name: string; Old: string[] | null; New: string; Files: number }[] | null
  Chapters: RewriteDownload[] | null
  Unchanged: number
  Kept: string[] | null
  Skipped: { Download: RewriteDownload; Why: string }[] | null
  SeriesJSON: boolean
  Cover: boolean
  Marker: boolean
  Warnings: string[] | null
}

// the files a rewrite writes: its chapters' and series.json, cover.jpg, .libmangal.json
export const rewriteFiles = (r: MetadataRewrite) => (r.Chapters?.length ?? 0) + Number(r.SeriesJSON) + Number(r.Cover) + Number(r.Marker)

export function rewriteSummary(rs: MetadataRewrite[]) {
  const n = { mangas: rs.length, files: 0, unchanged: 0, skipped: 0, none: 0 }
  for (const r of rs) {
    n.files += rewriteFiles(r)
    n.unchanged += r.Unchanged
    n.skipped += r.Skipped?.length ?? 0
    if (r.Note) n.none++
  }
  return n
}
