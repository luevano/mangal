import type { HealthAction, HealthFinding } from '@/api/schemas'
import type { RouteLocationRaw } from 'vue-router'
import { sourceNames } from '@/composables/format'

// the health fixes as the TUI labels them (tui/state/health applyLabel)

export function choiceList(f: HealthFinding): string[] {
  const a = f.fix.action
  if (!a) return []
  if ((a.kind === 'link' || a.kind === 'pick' || a.kind === 'sources') && a.ids && a.ids.length > 1) return a.ids
  if (a.kind === 'merge' && a.mangas && a.mangas.length > 1) return a.mangas.map(String)
  return []
}

export function choiceLabel(f: HealthFinding, choice: string): string {
  const a = f.fix.action
  if (a?.kind === 'merge') return `keep ${choice}${choice === String(a.mangas?.[0]) ? ' (suggested)' : ''}`
  // a pick of MangaDex mangas: its details are the candidates, in the ids' order
  if (a?.kind === 'sources') return f.details?.[a.ids?.indexOf(choice) ?? -1] ?? choice
  return `${sourceNames[a?.source ?? ''] ?? a?.source ?? ''} ${choice}`
}

export function applyLabel(f: HealthFinding): string {
  const a = f.fix.action
  if (!a) return ''
  const source = sourceNames[a.source ?? ''] ?? a.source ?? ''
  switch (a.kind) {
    case 'resume':
      return 'Resume'
    case 'watch':
      return 'Watch it'
    case 'link':
      return a.ids?.length === 1 ? `Link ${source} ${a.ids[0]}` : `Link ${source}`
    case 'pick':
      return `Pick ${source}`
    case 'merge':
      return 'Merge'
    case 'mark':
      return 'Mark'
    case 'forget':
      return 'Scan or forget'
    case 'scan':
      return 'Scan'
    case 'rename':
      return 'Rename'
    case 'empty-trash':
      return 'Empty the trash'
    case 'sources':
      return a.ids && a.ids.length > 1 ? 'Link the one picked' : 'Link to MangaDex'
  }
  return 'Fix'
}

// stepLink is the page that does a finding's step (health.Action), labelled with the step;
// undefined for one the web UI has no page for (a file to delete by hand).
export function stepLink(a: HealthAction): { label: string; to: RouteLocationRaw } | undefined {
  const manga = (label: string) => (a.manga ? { label, to: { name: 'library-manga', params: { id: a.manga } } } : { label, to: { name: 'library' } })
  const watch = (label: string) => ({ label, to: { name: 'watch', params: { id: a.watch ?? 0 } } })
  const source = sourceNames[a.source ?? ''] ?? a.source ?? ''
  switch (a.kind) {
    case 'link':
    case 'pick':
      return manga(a.ids?.length ? `Link ${source} ${a.ids[0]}` : source ? `Link ${source}` : 'Links')
    case 'unlink':
      return manga(`Remove ${source}`)
    case 'dismiss-pick':
      return manga('Dismiss the pick')
    case 'backups':
      return manga('Set the backup ids')
    case 'sources':
      return manga('Link to MangaDex')
    case 'move':
      return manga(a.provider ? `Change provider to ${a.provider}` : 'Change provider')
    case 'mark':
      return manga('Mark')
    case 'forget':
      return manga('Delete (forget it)')
    case 'rename':
      return manga('Rename')
    case 'scan':
    case 'check-ids':
      return { label: 'Scan the library', to: { name: 'library' } }
    case 'migrate':
      return { label: 'Provider renamed', to: { name: 'library' } }
    case 'origin':
      return manga('Set provider manga')
    case 'look-up-ids':
      return { label: 'Look up ids', to: { name: 'upgrade' } }
    case 'upgrade':
      return { label: 'Upgrade', to: { name: 'upgrade' } }
    case 'merge':
      return { label: 'Duplicates', to: { name: 'duplicates' } }
    case 'trash':
    case 'empty-trash':
      return { label: 'Trash', to: { name: 'trash' } }
    case 'hold':
      if (!a.watch) return manga(a.mark ? `Hold: ${a.mark}` : 'Clear the hold')
      return watch(a.mark ? `Hold: ${a.mark}` : 'Clear the hold')
    case 'resume':
      return watch('Resume')
    case 'pause':
      return watch('Pause')
    case 'relink':
      return watch(a.provider ? `Re-link on ${a.provider}` : 'Re-link')
    case 'edit':
      return watch(`Edit (${(a.key ?? '').replace('-', ' ')})`)
    case 'check':
      if (!a.watch) return { label: `Check ${a.provider}'s watches`, to: { name: 'watches' } }
      return watch(a.gaps ? 'Check (fill gaps)' : 'Check')
    case 'log':
      if (!a.watch) return { label: 'Checks', to: { name: 'runs' } }
      return watch('Checks')
    case 'watch':
      if (a.manga_id && a.provider) return { label: 'Watch it', to: { name: 'provider-manga', params: { provider: a.provider, manga: a.manga_id } } }
      if (a.provider) return { label: `Search on ${a.provider}`, to: { name: 'search', params: { provider: a.provider }, query: { q: a.title } } }
      return { label: 'Search it', to: { name: 'multi-search', query: { q: a.title } } }
    case 'findings':
      return { label: `${a.network ? 'Network check' : 'Check'}: ${(a.checks ?? []).join(', ')}`, to: { name: 'health' } }
    case 'config-clean':
      return { label: 'Config', to: { name: 'config' } }
    case 'config-set':
      return { label: `Set ${a.key}`, to: { name: 'config', query: { q: a.key } } }
    case 'login':
      return { label: `Log in to ${source}`, to: { name: 'accounts' } }
    case 'webhook':
      return { label: 'Set the webhook', to: { name: 'accounts' } }
    case 'update-providers':
      return { label: 'Providers', to: { name: 'providers' } }
  }
  return undefined
}

// stepLinks are the finding's steps the web UI has a page for, without the one its fix
// button applies, once each.
export function stepLinks(f: HealthFinding): { label: string; to: RouteLocationRaw }[] {
  const out: { label: string; to: RouteLocationRaw }[] = []
  for (const a of f.fix.steps ?? []) {
    if (f.fix.action && a.kind === f.fix.action.kind) continue
    const l = stepLink(a)
    if (l && !out.some((o) => o.label === l.label)) out.push(l)
  }
  return out
}
