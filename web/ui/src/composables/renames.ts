import { t } from '@/i18n'
import { change } from '@/api/changes'
import type { components } from '@/api/mangal'
import { usePlan } from '@/stores/plan'

export type RenameFolder = components['schemas']['RenameFolder']
export type TemplateProblem = components['schemas']['TemplateProblem']

// the rename to the name templates of every folder and chapter file (library rename)
export function renameAll() {
  usePlan().open({
    title: t('rename.plan_title'),
    verb: t('plan.verb.rename'),
    run: change('POST', '/library/rename', { chapters: true })
  })
}

// to split around the part that differs from from: [same start, changed, same end]
export function changed(from: string, to: string): [string, string, string] {
  let p = 0
  while (p < from.length && p < to.length && from[p] === to[p]) p++
  let s = 0
  while (
    s < from.length - p &&
    s < to.length - p &&
    from[from.length - 1 - s] === to[to.length - 1 - s]
  )
    s++
  return [to.slice(0, p), to.slice(p, to.length - s), to.slice(to.length - s)]
}

// a relative path's folder (the provider's, '' at the top) and name
export function splitPath(path: string): [string, string] {
  const i = path.lastIndexOf('/')
  return i < 0 ? ['', path] : [path.slice(0, i), path.slice(i + 1)]
}

// a folder that changes: a new name, another provider folder or chapter files renamed
export function changes(f: RenameFolder): boolean {
  return !f.skip && (!!f.renamed || !!f.moved || !!f.chapters?.some((c) => !c.skip))
}

export function hasGaps(f: RenameFolder): boolean {
  return !!f.gaps?.length || !!f.skip
}

export type FolderFilter = 'changes' | 'gaps' | 'all'

export function filterFolders(folders: RenameFolder[], by: FolderFilter): RenameFolder[] {
  if (by === 'all') return folders
  return folders.filter(by === 'changes' ? changes : hasGaps)
}

// the preview's counts: folders renamed (in place), moved (another provider folder, maybe
// renamed too), only their chapter files renamed, with gaps, unchanged
export function folderSummary(folders: RenameFolder[]) {
  const n = { renamed: 0, moved: 0, chapters: 0, gaps: 0, unchanged: 0 }
  for (const f of folders) {
    if (!changes(f)) n.unchanged++
    else if (f.moved) n.moved++
    else if (f.renamed) n.renamed++
    else n.chapters++
    if (hasGaps(f)) n.gaps++
  }
  return n
}

// where a problem is, "line 2, col 5: ", empty when unknown
export function problemText(p: TemplateProblem): string {
  const at = [
    p.line && t('rename.at_line', { n: p.line }),
    p.col && t('rename.at_col', { n: p.col })
  ]
    .filter(Boolean)
    .join(', ')
  return at ? t('rename.problem', { at, message: p.message }) : p.message
}

// text with snippet in place of its selection start..end, and the caret after it
export function insertAt(
  text: string,
  start: number,
  end: number,
  snippet: string
): [string, number] {
  return [text.slice(0, start) + snippet + text.slice(end), start + snippet.length]
}
