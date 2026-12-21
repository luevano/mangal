<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import ProfilesPane from '@/components/ProfilesPane.vue'
import FilterBox from '@/components/FilterBox.vue'
import { useQueryRef } from '@/composables/useQueryRef'
import { usePinned } from '@/composables/usePinned'
import TimeText from '@/components/TimeText.vue'
import { computed, nextTick, reactive, ref } from 'vue'
import client, { ok } from '@/api/client'
import type { ConfigChange, ConfigEntry } from '@/api/schemas'
import LoadState from '@/components/LoadState.vue'
import { useLoad } from '@/composables/useLoad'
import { useAction } from '@/composables/useAction'
import { renameAll } from '@/composables/renames'
import { crumbs } from '@/stores/crumbs'
import { useStatus } from '@/stores/status'
import { useToasts } from '@/stores/toasts'
import { useConfirm } from '@/stores/confirm'
import ProviderToggleList from '@/components/ProviderToggleList.vue'
import { useProviders } from '@/stores/providers'
import ProcessingPicker from '@/components/ProcessingPicker.vue'
import { useProfiles } from '@/stores/profiles'

const { t, te } = useI18n()

crumbs(() => [{ title: t('config.title') }])
const profiles = useProfiles()
void profiles.load()
const st = useStatus()
const toasts = useToasts()
const { busy, run } = useAction()
const { data, loading, error, load } = useLoad(() => ok(client.GET('/v1/config')))
const history = useLoad(() =>
  ok(client.GET('/v1/config/history', { params: { query: { limit: 100 } } }))
)
const filter = useQueryRef('q')
// the edited values by key, as typed
const drafts = reactive<Record<string, string>>({})

// the settings as a tree, two levels at most: a section (a key's first part, a provider's
// settings under providers, the server machine's own mangal under client), then a group of a
// section's keys sharing their next part when two do at least (download.process, a provider,
// client's tui); a section's other keys are its own
interface Node {
  id: string
  // what's cut off the keys shown under it (download.process. for format)
  prefix: string
  entries: ConfigEntry[]
  children: Node[]
}
const SECTION_ICONS: Record<string, string> = {
  auth: 'bi-key',
  cache: 'bi-lightning',
  client: 'bi-terminal',
  data: 'bi-database',
  display: 'bi-display',
  download: 'bi-download',
  health: 'bi-heart-pulse',
  jobs: 'bi-list-task',
  log: 'bi-journal-text',
  metadata: 'bi-tags',
  notification: 'bi-bell',
  providers: 'bi-plug',
  read: 'bi-book',
  serve: 'bi-hdd-network',
  theme: 'bi-palette',
  tools: 'bi-tools',
  watch: 'bi-eye'
}
// the sections by what they're about, in the order one looks for them; a section mangal adds
// later goes to Maintenance until it's placed
const CLUSTERS: [string, string[]][] = [
  ['library', ['download', 'metadata', 'read']],
  ['sources', ['providers', 'watch', 'jobs', 'notification']],
  ['interface', ['display', 'theme']],
  ['server', ['serve', 'auth']],
  ['maintenance', ['data', 'cache', 'log', 'health', 'tools']],
  ['machine', ['client']]
]
const clusterOf = (s: string) => CLUSTERS.findIndex(([, ids]) => ids.includes(s))
// a key's place as mangal declares it (an older server doesn't say: after the others, by key)
const rank = (e: ConfigEntry) => e.order ?? Number.MAX_SAFE_INTEGER
const byRank = (a: ConfigEntry, b: ConfigEntry) => rank(a) - rank(b) || a.key.localeCompare(b.key)
const sectionLabel = (id: string) => (te(`config.sections.${id}`) ? t(`config.sections.${id}`) : id)

// a key's section and, under it, its group's name (a provider's for its settings)
function placeOf(e: ConfigEntry): [string, string | undefined] {
  const parts = e.key.split('.')
  if (e.side === 'client') return ['client', parts.length > 1 ? parts[0] : undefined]
  if (e.provider) return ['providers', e.provider]
  return [parts[0] ?? '', parts.length > 2 ? parts[1] : undefined]
}

const tree = computed<Node[]>(() => {
  const sections = new Map<string, Map<string | undefined, ConfigEntry[]>>()
  for (const e of data.value ?? []) {
    const [s, g] = placeOf(e)
    if (!sections.has(s)) sections.set(s, new Map())
    const groups = sections.get(s)!
    if (!groups.has(g)) groups.set(g, [])
    groups.get(g)!.push(e)
  }
  return [...sections.entries()]
    .map(([s, groups]) => {
      const own: ConfigEntry[] = [...(groups.get(undefined) ?? [])]
      const children: Node[] = []
      for (const [g, entries] of groups) {
        if (g === undefined) continue
        // a lone key stays with its section; a provider's settings are always their own group
        if (entries.length < 2 && s !== 'providers') {
          own.push(...entries)
          continue
        }
        const prefix = s === 'client' ? `${g}.` : `${s}.${g}.`
        children.push({ id: `${s}/${g}`, prefix, entries, children: [] })
      }
      // keys as mangal declares them, a group where its first key is
      for (const c of children) c.entries.sort(byRank)
      children.sort((a, b) => byRank(a.entries[0]!, b.entries[0]!))
      own.sort(byRank)
      return { id: s, prefix: s === 'client' ? '' : `${s}.`, entries: own, children }
    })
    .sort((a, b) => {
      const ca = clusterOf(a.id)
      const cb = clusterOf(b.id)
      const at = (c: number) => (c < 0 ? CLUSTERS.length - 2 : c)
      if (at(ca) !== at(cb)) return at(ca) - at(cb)
      const ia = ca < 0 ? Infinity : CLUSTERS[ca]![1].indexOf(a.id)
      const ib = cb < 0 ? Infinity : CLUSTERS[cb]![1].indexOf(b.id)
      return ia - ib || sectionLabel(a.id).localeCompare(sectionLabel(b.id))
    })
})
// the cluster a section opens in the tree (its heading), undefined inside one
function clusterHead(i: number): string | undefined {
  const at = (n: Node) => {
    const c = clusterOf(n.id)
    return c < 0 ? CLUSTERS.length - 2 : c
  }
  const n = tree.value[i]!
  const prev = tree.value[i - 1]
  if (prev && at(prev) === at(n)) return undefined
  return CLUSTERS[at(n)]![0]
}
// a cluster's sections fold under its heading; which are folded is kept for the next visit
const clusterName = (n: Node) =>
  CLUSTERS[clusterOf(n.id) < 0 ? CLUSTERS.length - 2 : clusterOf(n.id)]![0]
const FOLDED_KEY = 'mangal.config.folded'
const folded = reactive(new Set<string>(JSON.parse(localStorage.getItem(FOLDED_KEY) ?? '[]')))
function fold(c: string) {
  if (folded.has(c)) folded.delete(c)
  else folded.add(c)
  localStorage.setItem(FOLDED_KEY, JSON.stringify([...folded]))
}
const shown = (n: Node) => searching.value || !folded.has(clusterName(n))
const nodes = computed(() => tree.value.flatMap((n) => [n, ...n.children]))
const count = (n: Node): number =>
  n.entries.filter(matches).length + n.children.reduce((c, x) => c + count(x), 0)
const nodeName = (n: Node) => (n.id.includes('/') ? n.id.split('/')[1]! : sectionLabel(n.id))

// ?q= filters every section (a link to one setting); ?s= is the node shown
const selected = useQueryRef('s')
const HISTORY = 'history'
const PROFILES = 'profiles'
const PANES = [HISTORY, PROFILES]
const searching = computed(() => !!filter.value.trim())
function matches(e: ConfigEntry): boolean {
  const q = filter.value.trim().toLowerCase()
  return !q || e.key.toLowerCase().includes(q) || e.description.toLowerCase().includes(q)
}
const current = computed(
  () =>
    nodes.value.find((n) => n.id === selected.value) ??
    (PANES.includes(selected.value as string) ? undefined : tree.value[0])
)
// phones: the tree folds behind a button naming the open section, opened to pick another
const treeOpen = ref(false)
const shownLabel = computed(() => {
  if (selected.value === HISTORY) return t('config.history')
  if (selected.value === PROFILES) return t('config.profiles')
  const c = current.value
  return c
    ? c.id.includes('/')
      ? `${sectionLabel(c.id.split('/')[0]!)} › ${nodeName(c)}`
      : sectionLabel(c.id)
    : ''
})
function pick(id: string) {
  treeOpen.value = false
  filter.value = ''
  selected.value = id
  const s = id.split('/')[0]!
  if (!PANES.includes(s)) open.add(s)
  // the picked settings from their top: on a phone under the tree, beside it otherwise (the
  // page back up only when it was scrolled past the layout's top, so nothing jumps)
  void nextTick(() => {
    const phone = window.matchMedia?.('(max-width: 767.98px)').matches
    const el = phone ? main.value : layout.value
    if (!el) return
    const pinned =
      parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--nav-h') || '0') +
      parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--bar-h') || '0')
    if (phone || el.getBoundingClientRect().top < pinned)
      window.scrollTo({ top: window.scrollY + el.getBoundingClientRect().top - pinned })
  })
}
const main = ref<HTMLElement>()
const layout = ref<HTMLElement>()
// the intro stays pinned under the tabs, the tree and the pane's title under it
const intro = ref<HTMLElement>()
usePinned(intro, '--bar-h')
// the sections whose groups are listed in the tree: the shown one's, and the ones opened
const open = reactive(new Set<string>())
const isOpen = (n: Node) =>
  open.has(n.id) || current.value?.id.split('/')[0] === n.id || searching.value

// the cards the main pane shows: a section's own keys then each group's, or one group's, or
// (searching) every match by where it is
const cards = computed(() => {
  const keep = (n: Node) => ({ node: n, entries: n.entries.filter(matches) })
  if (searching.value) return nodes.value.map(keep).filter((c) => c.entries.length)
  const n = current.value
  if (!n) return []
  return [keep(n), ...n.children.map(keep)].filter((c) => c.entries.length)
})
const matchCount = computed(() => cards.value.reduce((n, c) => n + c.entries.length, 0))
function cardTitle(n: Node): string {
  if (!n.id.includes('/')) return searching.value ? sectionLabel(n.id) : t('config.general')
  const [s, g] = n.id.split('/')
  return searching.value || current.value?.id !== n.id ? `${sectionLabel(s!)} › ${g}` : g!
}

// the key inside its node (image_format under download), the full one on hover and copy
function shortKey(e: ConfigEntry, n: Node): string {
  return e.key.startsWith(n.prefix) ? e.key.slice(n.prefix.length) : e.key
}

async function copyKey(key: string) {
  try {
    await navigator.clipboard.writeText(key)
    toasts.push('success', t('config.copied', { key }))
  } catch {
    // not over plain HTTP off localhost: the full key is the cell's title
    toasts.push('warning', t('config.copy_failed', { key }))
  }
}

function show(v: unknown): string {
  if (v === undefined || v === null || v === '') return '—'
  return typeof v === 'string' ? v : JSON.stringify(v)
}

function text(e: ConfigEntry): string {
  return e.key in drafts
    ? drafts[e.key]!
    : typeof e.value === 'string'
      ? e.value
      : JSON.stringify(e.value)
}

// only an admin changes the settings, everyone else sees them read only; a user setting is
// each user's own, changed by them
const canSet = computed(() => st.allows('PUT /v1/config/{key}'))
// a user setting needs its permission (config.UserSettings' Perm): read.history.* progress,
// which a read-only token hasn't, the others read
function canSetMine(e: ConfigEntry): boolean {
  return (
    st.allows('PUT /v1/me/settings/{key}') &&
    st.scopes.includes(e.key.startsWith('read.history.') ? 'progress' : 'read')
  )
}
function editable(e: ConfigEntry): boolean {
  return !e.secret && !e.machine && (e.stored === 'user' ? canSetMine(e) : canSet.value)
}

// the time zone settings pick from the browser's zones; the user's own may be "device"
const zoneKeys = ['display.timezone', 'display.user_timezone']
// (the vitest config's lib lacks supportedValuesOf)
const zones: string[] =
  (Intl as { supportedValuesOf?: (key: string) => string[] }).supportedValuesOf?.('timeZone') ?? []

// an enum's value as listed (the file may have it in another case)
function enumValue(e: ConfigEntry): string {
  const v = String(e.value)
  return e.values?.find((x) => x.toLowerCase() === v.toLowerCase()) ?? v
}

function storedLabel(e: ConfigEntry): string {
  return t(
    e.stored === 'user'
      ? 'config.stored.user'
      : e.stored === 'db'
        ? 'config.stored.db'
        : 'config.stored.file'
  )
}

const userTitle = t('config.stored.user_tip')

function sourceLabel(e: ConfigEntry): string {
  switch (e.source.kind) {
    case 'env':
    case 'flag':
      return t('config.source.from', { name: e.source.name })
    case 'run':
      return t('config.source.run')
    case 'default':
      return t('config.source.default')
    case 'user':
      return t('config.source.user')
  }
  return t('config.source.stored')
}

// the keys whose change may cut the browser off the server once it restarts
const lockout = [
  'serve.host',
  'serve.port',
  'serve.tls_cert',
  'serve.tls_key',
  'serve.auth',
  'serve.web'
]

async function save(e: ConfigEntry, value: unknown) {
  if (
    lockout.includes(e.key) &&
    !(await useConfirm().ask({
      title: t('config.lockout.title', { key: e.key }),
      body: t('config.lockout.body'),
      verb: t('plan.verb.save'),
      danger: true
    }))
  )
    return
  const params = { path: { key: e.key } }
  const r = await run(() =>
    e.stored === 'user'
      ? ok(client.PUT('/v1/me/settings/{key}', { params, body: { value } }))
      : ok(client.PUT('/v1/config/{key}', { params, body: { value } }))
  )
  if (!r) return
  delete drafts[e.key]
  if (r.applies === 'restart') toasts.push('warning', t('config.saved_restart', { key: e.key }))
  else if (r.applies === 'reload') toasts.push('success', t('config.saved_reload', { key: e.key }))
  else toasts.push('success', t('config.saved', { key: e.key }))
  await Promise.all([load(), history.load(), st.refresh(), zoneKeys.includes(e.key) && st.loadMe()])
  // the folders follow a new name template: what it renames (the Library's Rename too)
  if (e.key.startsWith('download.manga.name_template') && st.allows('POST /v1/library/rename'))
    renameAll()
}

function parse(e: ConfigEntry, s: string): unknown {
  if (e.kind === 'int') return Number(s)
  if (e.kind === 'map') return JSON.parse(s || '{}')
  if (e.kind === 'list') return JSON.parse(s || '[]')
  return s
}

async function saveDraft(e: ConfigEntry) {
  let value: unknown
  try {
    value = parse(e, drafts[e.key] ?? '')
  } catch {
    toasts.push('danger', t('config.not_json', { key: e.key }))
    return
  }
  await save(e, value)
}

function changed(c?: string | null): string {
  return c == null ? t('config.default') : c
}

const canUndo = computed(() => st.allows('POST /v1/config/history/{id}/undo'))
async function undo(c: ConfigChange) {
  if (
    !(await useConfirm().ask({
      title: t('config.undo.title', { n: c.id, key: c.key }),
      body: t('config.undo.body'),
      verb: t('plan.verb.undo')
    }))
  )
    return
  const r = await run(
    () => ok(client.POST('/v1/config/history/{id}/undo', { params: { path: { id: c.id } } })),
    (r) => t('config.undo.done', { key: r.key, n: c.id })
  )
  if (r) await Promise.all([load(), history.load(), st.refresh()])
}
</script>

<template>
  <div ref="intro" class="pinned-bar config-intro">
    <i18n-t keypath="config.intro" tag="p" class="small text-secondary mb-2" scope="global">
      <template #file><b>mangal.toml</b></template>
      <template #database
        ><b>{{ t('config.stored.db') }}</b></template
      >
      <template #command><code>mangal config set</code></template>
      <template #user
        ><b>{{ t('config.stored.user') }}</b></template
      >
    </i18n-t>
  </div>
  <LoadState :loading="loading && !data" :error="error" />
  <div ref="layout" class="config-layout">
    <nav
      class="config-side"
      :class="{ 'tree-folded': !treeOpen && !searching }"
      :aria-label="t('config.sections_label')"
      data-test="config-tree"
    >
      <FilterBox v-model="filter" class="mb-2" fields="key, description" />
      <button
        type="button"
        class="btn btn-outline-secondary w-100 d-md-none tree-fold mb-2"
        :aria-expanded="treeOpen || searching"
        data-test="tree-fold"
        @click="treeOpen = !treeOpen"
      >
        <i class="bi bi-list me-2" /><span class="text-truncate me-auto">{{ shownLabel }}</span
        ><i class="bi" :class="treeOpen ? 'bi-chevron-up' : 'bi-chevron-down'" />
      </button>
      <div class="tree-scroll">
        <ul class="config-tree list-unstyled mb-0">
          <li v-for="(n, i) in tree" :key="n.id" v-show="!searching || count(n)">
            <button
              v-if="clusterHead(i) && !searching"
              type="button"
              class="tree-cluster"
              :aria-expanded="!folded.has(clusterHead(i)!)"
              :data-test="`cluster-${clusterHead(i)}`"
              @click="fold(clusterHead(i)!)"
            >
              <i
                class="bi me-1"
                :class="folded.has(clusterHead(i)!) ? 'bi-chevron-right' : 'bi-chevron-down'"
              />{{ t(`config.clusters.${clusterHead(i)}`) }}
            </button>
            <div v-if="shown(n)" class="d-flex align-items-center">
              <button
                v-if="n.children.length"
                type="button"
                class="btn btn-sm tree-caret"
                :aria-expanded="isOpen(n)"
                :aria-label="t('config.expand', { name: sectionLabel(n.id) })"
                :data-test="`toggle-${n.id}`"
                @click="open.has(n.id) ? open.delete(n.id) : open.add(n.id)"
              >
                <i class="bi" :class="isOpen(n) ? 'bi-chevron-down' : 'bi-chevron-right'" />
              </button>
              <span v-else class="tree-caret" />
              <button
                type="button"
                class="tree-item"
                :class="{ 'tree-on': !searching && current?.id === n.id }"
                :aria-current="!searching && current?.id === n.id ? 'page' : undefined"
                :data-test="`node-${n.id}`"
                @click="pick(n.id)"
              >
                <i class="bi me-2" :class="SECTION_ICONS[n.id] ?? 'bi-gear'" />
                <span class="text-truncate">{{ sectionLabel(n.id) }}</span>
                <span class="tree-count">{{ count(n) }}</span>
              </button>
            </div>
            <ul
              v-if="n.children.length && isOpen(n)"
              v-show="shown(n)"
              class="list-unstyled tree-sub"
            >
              <li v-for="c in n.children" :key="c.id" v-show="!searching || count(c)">
                <button
                  type="button"
                  class="tree-item mono"
                  :class="{ 'tree-on': !searching && current?.id === c.id }"
                  :aria-current="!searching && current?.id === c.id ? 'page' : undefined"
                  :data-test="`node-${c.id}`"
                  @click="pick(c.id)"
                >
                  <span class="text-truncate">{{ nodeName(c) }}</span>
                  <span class="tree-count">{{ count(c) }}</span>
                </button>
              </li>
            </ul>
          </li>
        </ul>
        <hr class="my-2" />
        <ul class="config-tree list-unstyled mb-0">
          <li class="d-flex">
            <span class="tree-caret" />
            <button
              type="button"
              class="tree-item"
              :class="{ 'tree-on': !searching && selected === HISTORY }"
              data-test="node-history"
              @click="pick(HISTORY)"
            >
              <i class="bi bi-clock-history me-2" /><span>{{ t('config.history') }}</span>
            </button>
          </li>
          <li class="d-flex">
            <span class="tree-caret" />
            <button
              type="button"
              class="tree-item"
              :class="{ 'tree-on': !searching && selected === PROFILES }"
              data-test="profiles-card"
              @click="pick(PROFILES)"
            >
              <i class="bi bi-sliders me-2" /><span class="text-truncate">{{
                t('config.profiles')
              }}</span>
              <span class="tree-count">{{ profiles.list.length }}</span>
            </button>
          </li>
        </ul>
      </div>
    </nav>

    <main ref="main" class="config-main">
      <template v-if="!searching && selected === PROFILES">
        <h5 class="config-title" data-test="section-profiles">
          <i class="bi bi-sliders me-2" />{{ t('config.profiles') }}
        </h5>
        <ProfilesPane />
      </template>
      <template v-else-if="!searching && selected === HISTORY">
        <h5 class="config-title">
          <i class="bi bi-clock-history me-2" />{{ t('config.history') }}
        </h5>
        <p class="small text-secondary">{{ t('config.history_intro') }}</p>
        <LoadState
          :loading="history.loading.value && !history.data.value"
          :error="history.error.value"
        />
        <table v-if="history.data.value?.length" class="table table-sm small" data-test="history">
          <tbody>
            <tr v-for="c in history.data.value" :key="c.id">
              <td class="text-nowrap"><TimeText :at="c.at" mode="date" /></td>
              <td class="mono">{{ c.key }}</td>
              <td class="mono">{{ changed(c.old) }} → {{ changed(c.new) }}</td>
              <td class="text-secondary">{{ c.who }}</td>
              <td>
                <button
                  v-if="canUndo"
                  class="opens btn btn-outline-secondary btn-sm py-0"
                  :disabled="busy"
                  @click="undo(c)"
                >
                  {{ t('plan.verb.undo') }}
                </button>
              </td>
            </tr>
          </tbody>
        </table>
        <LoadState v-else :empty="!!history.data.value" :empty-text="t('config.no_changes')" />
      </template>
      <template v-else>
        <h5 v-if="searching" class="config-title">
          <i class="bi bi-search me-2" />{{
            t('config.matches', { n: matchCount, q: filter }, matchCount)
          }}
        </h5>
        <h5 v-else-if="current" class="config-title" :data-test="`section-${current.id}`">
          <i class="bi me-2" :class="SECTION_ICONS[current.id.split('/')[0]!] ?? 'bi-gear'" />
          <template v-if="current.id.includes('/')"
            ><button
              type="button"
              class="btn btn-link p-0 config-up"
              @click="pick(current.id.split('/')[0]!)"
            >
              {{ sectionLabel(current.id.split('/')[0]!) }}
            </button>
            <span class="text-secondary mx-1">›</span
            ><span class="mono">{{ nodeName(current) }}</span></template
          >
          <template v-else>{{ sectionLabel(current.id) }}</template>
          <span class="config-prefix mono">{{ `${current.prefix}*` }}</span>
        </h5>
        <LoadState v-if="data && !cards.length" :empty="true" :empty-text="t('config.no_match')" />
        <section
          v-for="c in cards"
          :key="c.node.id"
          class="card mb-3 config-card"
          :data-test="`card-${c.node.id}`"
        >
          <h6
            v-if="searching || cards.length > 1 || c.node.id !== current?.id"
            class="card-header config-card-head"
          >
            <button
              v-if="searching || c.node.id !== current?.id"
              type="button"
              class="btn btn-link p-0 text-reset fw-semibold text-decoration-none config-card-go"
              @click="pick(c.node.id)"
            >
              {{ cardTitle(c.node) }}<i class="bi bi-chevron-right ms-1 goto-chevron" />
            </button>
            <span v-else class="fw-semibold">{{ cardTitle(c.node) }}</span>
          </h6>
          <div class="list-group list-group-flush">
            <div
              v-for="e in c.entries"
              :key="e.key"
              class="list-group-item config-row"
              :data-test="`key-${e.key}`"
            >
              <div class="config-info">
                <div class="mono fw-semibold" :title="e.key" data-test="setting-name">
                  <span data-test="short-key">{{ shortKey(e, c.node) }}</span>
                  <button
                    class="btn btn-link btn-sm p-0 ms-1 text-secondary config-copy"
                    type="button"
                    :title="t('config.copy', { key: e.key })"
                    :aria-label="t('config.copy', { key: e.key })"
                    :data-test="`copy-${e.key}`"
                    @click="copyKey(e.key)"
                  >
                    <i class="bi bi-clipboard" />
                  </button>
                </div>
                <div class="small text-secondary">{{ e.description }}</div>
                <div class="mt-1 small">
                  <span
                    class="badge me-1"
                    :class="e.stored === 'user' ? 'text-bg-primary' : 'text-bg-light border'"
                    :title="e.stored === 'user' ? userTitle : t('config.stored.tip')"
                    :data-test="`stored-${e.key}`"
                    >{{ storedLabel(e) }}</span
                  >
                  <span
                    class="badge me-1"
                    :class="
                      e.source.kind === 'env' || e.source.kind === 'flag'
                        ? 'text-bg-info'
                        : 'text-bg-light border'
                    "
                    :title="t('config.source.tip')"
                    >{{ sourceLabel(e) }}</span
                  >
                  <span class="badge text-bg-light border me-1" :title="t('config.applies_tip')"
                    ><i class="bi bi-clock me-1" />{{ e.applies }}</span
                  >
                  <span v-if="e.restart" class="badge text-bg-warning me-1">{{
                    t('config.restart')
                  }}</span>
                  <span
                    v-if="e.risky"
                    class="badge text-bg-danger me-1"
                    :title="t('config.risky_tip')"
                    >{{ t('config.risky') }}</span
                  >
                  <button
                    v-if="
                      editable(e) &&
                      (e.source.kind === 'file' ||
                        e.source.kind === 'db' ||
                        e.source.kind === 'user') &&
                      e.kind !== 'map' &&
                      e.kind !== 'list'
                    "
                    class="btn btn-link btn-sm p-0 ms-1"
                    :disabled="busy"
                    @click="save(e, e.default)"
                  >
                    {{ t('config.reset') }}
                  </button>
                </div>
              </div>
              <div class="config-control">
                <ProviderToggleList
                  v-if="e.provider_ids"
                  :entry="e"
                  :editable="editable(e)"
                  @change="(ids) => save(e, ids).then(() => useProviders().reload())"
                />
                <ProcessingPicker
                  v-else-if="e.key === 'download.process.profile' && editable(e)"
                  :model-value="
                    Number(e.value)
                      ? { pick: 'profile', profile: Number(e.value) }
                      : { pick: 'none' }
                  "
                  :choices="['none', 'profile']"
                  global-only
                  :none-label="t('config.profile_none')"
                  id-prefix="cfg-profile"
                  @update:model-value="(c) => c.pick !== 'custom' && save(e, c.profile ?? 0)"
                />
                <template v-else-if="editable(e)">
                  <div v-if="e.kind === 'bool'" class="form-check form-switch mb-0">
                    <input
                      type="checkbox"
                      role="switch"
                      class="form-check-input"
                      :checked="e.value === true"
                      :disabled="busy"
                      :aria-label="e.key"
                      :data-test="`edit-${e.key}`"
                      @change="save(e, !e.value)"
                    />
                  </div>
                  <select
                    v-else-if="e.values?.length"
                    class="form-select form-select-sm"
                    :value="enumValue(e)"
                    :disabled="busy"
                    :aria-label="e.key"
                    @change="save(e, ($event.target as HTMLSelectElement).value)"
                  >
                    <option v-for="v in e.values" :key="v" :value="v">{{ v }}</option>
                  </select>
                  <div v-else class="input-group input-group-sm">
                    <input
                      class="form-control form-control-sm mono"
                      :value="text(e)"
                      :aria-label="e.key"
                      :list="zoneKeys.includes(e.key) ? `zones-${e.key}` : undefined"
                      :placeholder="
                        zoneKeys.includes(e.key)
                          ? e.stored === 'user'
                            ? t('config.zone_search_user')
                            : t('config.zone_search')
                          : undefined
                      "
                      :data-test="`edit-${e.key}`"
                      @input="drafts[e.key] = ($event.target as HTMLInputElement).value"
                      @keyup.enter="saveDraft(e)"
                    />
                    <datalist v-if="zoneKeys.includes(e.key)" :id="`zones-${e.key}`">
                      <option v-if="e.stored === 'user'" value="device">
                        {{ t('config.zone_device') }}
                      </option>
                      <option v-for="z in zones" :key="z" :value="z" />
                    </datalist>
                    <button
                      v-if="e.key in drafts"
                      class="btn btn-outline-primary"
                      :disabled="busy"
                      @click="saveDraft(e)"
                    >
                      {{ t('plan.verb.save') }}
                    </button>
                  </div>
                </template>
                <span
                  v-else
                  class="mono text-break"
                  :class="{ 'text-secondary': e.source.kind === 'default' }"
                  >{{ show(e.value) }}</span
                >
              </div>
            </div>
          </div>
        </section>
      </template>
    </main>
  </div>
</template>

<style scoped>
/* a settings page: the sections' tree on the left (sticky), the shown one's settings on the
   right; one column on a narrow screen, the tree first */
.config-layout {
  display: grid;
  grid-template-columns: minmax(13rem, 17rem) minmax(0, 1fr);
  gap: 1.25rem;
  align-items: start;
}
.config-side {
  position: sticky;
  top: calc(var(--nav-h, 0px) + var(--bar-h, 0px) + 0.5rem);
  max-height: calc(100vh - var(--nav-h, 0px) - var(--bar-h, 0px) - 1rem);
  display: flex;
  flex-direction: column;
}
/* the filter stays, the tree scrolls on its own */
.tree-scroll {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  overflow-x: hidden;
  scrollbar-width: thin;
  padding-right: 0.25rem;
}
@media (max-width: 767.98px) {
  .config-layout {
    grid-template-columns: minmax(0, 1fr);
  }
  .config-side {
    position: static;
    max-height: none;
  }
  /* phones: the intro scrolls away (pinned it'd take the screen), the title under the tabs */
  .config-intro {
    position: static;
  }
  .config-main .config-title {
    top: var(--nav-h, 0px);
  }
  .tree-folded .config-tree,
  .tree-folded hr {
    display: none;
  }
}
.tree-fold {
  display: flex;
  align-items: center;
  text-align: start;
}
.tree-cluster {
  display: flex;
  align-items: center;
  text-align: start;
  border: 0;
  background: none;
  padding: 0;
  margin: 0.6rem 0 0.15rem 0.6rem;
  font-size: 0.7rem;
  font-weight: 600;
  letter-spacing: 0.06em;
  text-transform: uppercase;
  color: var(--bs-secondary-color);
}
li:first-child > .tree-cluster {
  margin-top: 0;
}
.tree-caret {
  flex: 0 0 1.5rem;
  width: 1.5rem;
  padding: 0;
  color: var(--bs-secondary-color);
}
.tree-item {
  display: flex;
  align-items: center;
  flex: 1 1 auto;
  min-width: 0;
  padding: 0.25rem 0.5rem;
  border: 0;
  border-radius: var(--bs-border-radius);
  background: none;
  color: var(--bs-body-color);
  text-align: start;
}
.tree-item:hover {
  background: var(--bs-tertiary-bg);
}
.tree-on,
.tree-on:hover {
  background: var(--bs-primary-bg-subtle);
  color: var(--bs-primary-text-emphasis);
  font-weight: 600;
}
.tree-sub {
  margin: 0 0 0.25rem 1.5rem;
  padding-left: 0.5rem;
  border-left: 1px solid var(--bs-border-color);
}
.tree-sub .tree-item {
  width: 100%;
  font-size: 0.875em;
  padding-block: 0.15rem;
}
.tree-count {
  margin-left: auto;
  padding-left: 0.5rem;
  font-size: 0.8em;
  color: var(--bs-secondary-color);
  font-weight: normal;
}
.goto-chevron {
  opacity: 0;
  font-size: 0.8em;
  transition: opacity 0.15s;
}
.config-card-go:hover .goto-chevron {
  opacity: 1;
}
.config-title {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  margin-bottom: 0.75rem;
  /* pinned over the settings it heads */
  position: sticky;
  top: calc(var(--nav-h, 0px) + var(--bar-h, 0px));
  z-index: 5;
  padding: 0.5rem 0;
  background-color: var(--bs-body-bg);
}
.config-up {
  font-size: inherit;
  text-decoration: none;
}
.config-prefix {
  margin-left: auto;
  font-size: 0.75em;
  font-weight: normal;
  color: var(--bs-secondary-color);
}
.config-card-head {
  margin-bottom: 0;
  padding: 0.4rem 0.75rem;
  font-size: 0.9rem;
}
/* a setting: what it is on the left, its control on the right; stacked when narrow */
.config-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(12rem, 22rem);
  gap: 0.5rem 1.25rem;
  align-items: center;
}
@media (max-width: 991.98px) {
  .config-row {
    grid-template-columns: minmax(0, 1fr);
  }
}
.config-copy {
  opacity: 0;
  transition: opacity 0.15s;
}
.config-row:hover .config-copy,
.config-copy:focus {
  opacity: 1;
}
.config-control {
  min-width: 0;
}
</style>
