import type { HealthAction, HealthFinding } from '@/api/schemas'
import type { RouteLocationRaw } from 'vue-router'
import { sourceNames } from '@/composables/format'
import { t } from '@/i18n'

// the health fixes as the TUI labels them (tui/state/health applyLabel); the words are
// health.fix.* and health.step.* in the wording dictionary

export function choiceList(f: HealthFinding): string[] {
  const a = f.fix.action
  if (!a) return []
  if ((a.kind === 'link' || a.kind === 'pick' || a.kind === 'sources') && a.ids && a.ids.length > 1)
    return a.ids
  if (a.kind === 'merge' && a.mangas && a.mangas.length > 1) return a.mangas.map(String)
  if (a.kind === 'use-version') return [...(a.ids ?? []), 'all']
  if (a.kind === 'version-files') return ['restore', 'delete']
  return []
}

export function choiceLabel(f: HealthFinding, choice: string): string {
  const a = f.fix.action
  if (a?.kind === 'use-version') {
    if (choice === 'all') return t('health.fix.delete_all_versions')
    return t(
      choice === a.ids?.[0] ? 'health.fix.use_version_newest' : 'health.fix.use_version_id',
      { id: choice }
    )
  }
  if (a?.kind === 'version-files')
    return t(choice === 'delete' ? 'health.fix.delete' : 'health.fix.restore')
  if (a?.kind === 'merge')
    return t(choice === String(a.mangas?.[0]) ? 'health.fix.keep_suggested' : 'health.fix.keep', {
      id: choice
    })
  // a pick of MangaDex mangas: its details are the candidates, in the ids' order
  if (a?.kind === 'sources') return f.details?.[a.ids?.indexOf(choice) ?? -1] ?? choice
  return `${sourceNames[a?.source ?? ''] ?? a?.source ?? ''} ${choice}`
}

export function applyLabel(f: HealthFinding): string {
  const a = f.fix.action
  if (!a) return ''
  const source = sourceNames[a.source ?? ''] ?? a.source ?? ''
  switch (a.kind) {
    case 'link':
      return a.ids?.length === 1
        ? t('health.fix.link_id', { source, id: a.ids[0] })
        : t('health.fix.link', { source })
    case 'pick':
      return t('health.fix.pick', { source })
    case 'sources':
      return t(a.ids && a.ids.length > 1 ? 'health.fix.sources_pick' : 'health.fix.sources')
    case 'resume':
    case 'watch':
    case 'merge':
    case 'mark':
    case 'forget':
    case 'scan':
    case 'rename':
    case 'empty-trash':
    case 'use-version':
    case 'version-files':
      return t(`health.fix.${a.kind.replace(/-/g, '_')}`)
  }
  return t('health.fix.default')
}

// step is a step's label without placeholders (health.step.<kind>)
const step = (kind: string) => t(`health.step.${kind.replace(/-/g, '_')}`)

// stepLink is the page that does a finding's step (health.Action), labelled with the step;
// undefined for one the web UI has no page for (a file to delete by hand).
export function stepLink(a: HealthAction): { label: string; to: RouteLocationRaw } | undefined {
  const manga = (label: string) =>
    a.manga
      ? { label, to: { name: 'library-manga', params: { id: a.manga } } }
      : { label, to: { name: 'library' } }
  const watch = (label: string) => ({ label, to: { name: 'watch', params: { id: a.watch ?? 0 } } })
  const source = sourceNames[a.source ?? ''] ?? a.source ?? ''
  switch (a.kind) {
    case 'link':
    case 'pick':
      return manga(
        a.ids?.length
          ? t('health.step.link_id', { source, id: a.ids[0] })
          : source
            ? t('health.step.link', { source })
            : t('health.step.links')
      )
    case 'unlink':
      return manga(t('health.step.unlink', { source }))
    case 'dismiss-pick':
    case 'backups':
    case 'sources':
    case 'mark':
    case 'forget':
    case 'rename':
    case 'origin':
    case 'use-version':
    case 'version-files':
      return manga(step(a.kind))
    case 'move':
      return manga(
        a.provider ? t('health.step.move_to', { provider: a.provider }) : t('health.step.move')
      )
    case 'scan':
    case 'check-ids':
      return { label: step('scan'), to: { name: 'library' } }
    case 'migrate':
      return { label: step('migrate'), to: { name: 'library' } }
    case 'look-up-ids':
    case 'upgrade':
      return { label: step(a.kind), to: { name: 'upgrade' } }
    case 'merge':
      return { label: step('merge'), to: { name: 'duplicates' } }
    case 'trash':
    case 'empty-trash':
      return { label: step('trash'), to: { name: 'trash' } }
    case 'hold': {
      const label = a.mark ? t('health.step.hold', { mark: a.mark }) : step('clear_hold')
      return a.watch ? watch(label) : manga(label)
    }
    case 'resume':
    case 'pause':
      return watch(step(a.kind))
    case 'relink':
      return watch(
        a.provider ? t('health.step.relink_on', { provider: a.provider }) : step('relink')
      )
    case 'edit':
      return watch(t('health.step.edit', { key: (a.key ?? '').replace('-', ' ') }))
    case 'check':
      if (!a.watch)
        return {
          label: t('health.step.check_provider', { provider: a.provider ?? '' }),
          to: { name: 'watches' }
        }
      return watch(step(a.gaps ? 'check_gaps' : 'check'))
    case 'log':
      return a.watch ? watch(step('log')) : { label: step('log'), to: { name: 'runs' } }
    case 'watch':
      if (a.manga_id && a.provider)
        return {
          label: step('watch'),
          to: { name: 'provider-manga', params: { provider: a.provider, manga: a.manga_id } }
        }
      if (a.provider)
        return {
          label: t('health.step.search_on', { provider: a.provider }),
          to: { name: 'providers', query: { q: a.title, p: a.provider } }
        }
      return { label: step('search'), to: { name: 'providers', query: { q: a.title } } }
    case 'findings':
      return {
        label: t(a.network ? 'health.step.findings_network' : 'health.step.findings', {
          checks: (a.checks ?? []).join(', ')
        }),
        to: { name: 'health' }
      }
    case 'config-clean':
      return { label: step('config_clean'), to: { name: 'config' } }
    case 'config-set':
      return {
        label: t('health.step.config_set', { key: a.key ?? '' }),
        to: { name: 'config', query: { q: a.key } }
      }
    case 'login':
      return { label: t('health.step.login', { source }), to: { name: 'accounts' } }
    case 'webhook':
      return { label: step('webhook'), to: { name: 'accounts' } }
    case 'update-providers':
      return { label: step('update_providers'), to: { name: 'providers' } }
  }
  return undefined
}

// stepLinks are the finding's steps the web UI has a page for, without the one its fix
// button applies, once each.
export function stepLinks(f: HealthFinding): { label: string; to: RouteLocationRaw }[] {
  const out: { label: string; to: RouteLocationRaw }[] = []
  for (const a of f.fix.steps ?? []) {
    if (f.fix.action && a.kind === f.fix.action.kind) continue
    // L12's Link chapters button does both
    if (a.kind === 'origin' || a.kind === 'look-up-ids') continue
    const l = stepLink(a)
    if (l && !out.some((o) => o.label === l.label)) out.push(l)
  }
  return out
}
