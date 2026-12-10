import { change } from '@/api/changes'
import { usePlan } from '@/stores/plan'

// the rename to the name templates of every folder and chapter file (library rename)
export function renameAll() {
  usePlan().open({ title: 'Rename folders and chapters', verb: 'Rename', run: change('POST', '/library/rename', { chapters: true }) })
}

// a folder rename of a plan: changed is to split around the part that differs from from
export interface RenameRow {
  from: string
  to: string
  changed: [string, string, string]
}

// the "from -> to" lines of the folder renames, to's changed middle split out
export function renameRows(lines: string[]): RenameRow[] {
  const out: RenameRow[] = []
  for (const line of lines) {
    const m = /^(?!skip |remove )(.+?) -> (.+)$/.exec(line)
    if (!m) continue
    const from = m[1]!.split('/').pop()!
    const to = m[2]!.split('/').pop()!
    let p = 0
    while (p < from.length && p < to.length && from[p] === to[p]) p++
    let s = 0
    while (s < from.length - p && s < to.length - p && from[from.length - 1 - s] === to[to.length - 1 - s]) s++
    out.push({ from: m[1]!, to: m[2]!, changed: [to.slice(0, p), to.slice(p, to.length - s), to.slice(to.length - s)] })
  }
  return out
}
