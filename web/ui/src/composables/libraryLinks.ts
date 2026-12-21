import { t } from '@/i18n'
import type { Binding, MetadataID } from '@/api/schemas'
import { defaultWhy, type MetaID } from '@/components/MetaIDs.vue'

// a library manga's links as one row of badges, the same on its page and on its sources'
// pages: its sources' bindings and its own ids, one badge per site and id. Where each came
// from is the badge's origin: a binding's (picked, provided, automatic) or, kept only with
// the library manga, "folder" (its .libmangal.json, its name's tags, or an older pick). Two
// ids for one site are the sources disagreeing: both say so (conflict)
export function libraryBadges(
  bindings: Binding[],
  own: MetadataID[],
  providerName: (id: string) => string
): MetaID[] {
  type Row = MetaID & { on: string[]; primary: boolean; default: boolean }
  const out: Row[] = []
  const first = bindings.find((b) => b.default)
  const add = (source: string, id: string) => {
    let m = out.find((x) => x.source === source && x.id === id)
    if (!m) out.push((m = { source, id, default: false, primary: false, on: [] }))
    return m
  }
  for (const b of bindings) {
    const m = add(b.source, b.id)
    m.default ||= b === first
    m.primary ||= b === first && !!b.primary
    if (b.provider) m.on.push(`${providerName(b.provider)} ${b.manga_id}`)
    // a search's binding nobody approved yet wins: it's the one to look at
    if (b.origin && (!m.origin || (b.origin === 'automatic' && !b.approved)))
      Object.assign(m, { origin: b.origin, score: b.score, approved: b.approved })
  }
  for (const x of own) add(x.source, x.id)
  for (const m of out) m.origin ??= 'folder'
  // no source binds one (a folder of its own): the first of the server's order is the default
  if (!out.some((m) => m.default)) {
    const d =
      ['al', 'kt', 'mal'].map((src) => out.find((m) => m.source === src)).find(Boolean) ?? out[0]
    if (d) d.default = true
  }
  return out.map(({ on, ...m }) => {
    const conflict = out.some((o) => o.source === m.source && o.id !== m.id)
    const ownID = own.some((i) => i.source === m.source && i.id === m.id)
    return {
      ...m,
      own: ownID,
      conflict,
      why: [
        conflict && on.length ? t('metadata.conflict_on', { sources: on.join(', ') }) : '',
        m.default ? defaultWhy(m.primary) : ''
      ]
        .filter(Boolean)
        .join(' · ')
    }
  })
}
