<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import { chapterFileURL, coverURL, mangaZipURL } from '@/api/urls'
import type { LibraryChapter, LibrarySource, MetadataResult } from '@/api/schemas'
import FormModal from '@/components/FormModal.vue'
import HoldDialog from '@/components/HoldDialog.vue'
import MetadataPicker from '@/components/MetadataPicker.vue'
import OriginDialog from '@/components/OriginDialog.vue'
import LoadState from '@/components/LoadState.vue'
import PagerNav from '@/components/PagerNav.vue'
import PublicationBadge from '@/components/PublicationBadge.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import SortTh from '@/components/SortTh.vue'
import TrackingPanel from '@/components/TrackingPanel.vue'
import { usePager } from '@/composables/usePager'
import DropMenu from '@/components/DropMenu.vue'
import MangaHeader from '@/components/MangaHeader.vue'
import { useLoad } from '@/composables/useLoad'
import { useAction } from '@/composables/useAction'
import { useTable, type Table } from '@/composables/useTable'
import { openLookedUp } from '@/composables/openLookedUp'
import { chapter, markReads, marked, numbers } from '@/composables/markReads'
import { date, num, size, sourceNames, sourceURL } from '@/composables/format'
import { crumbs } from '@/stores/crumbs'
import { useChanges } from '@/stores/changes'
import { useJobs } from '@/stores/jobs'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'
import { useToasts } from '@/stores/toasts'

const route = useRoute()
const router = useRouter()
const id = computed(() => Number(route.params.id))
const changes = useChanges()
const jobs = useJobs()
const plan = usePlan()
const action = useAction()
const st = useStatus()

const detail = useLoad(() => ok(client.GET('/v1/library/mangas/{id}', { params: { path: { id: id.value } } })), [id, () => changes.version])
const chapters = useLoad(
  () => ok(client.GET('/v1/library/mangas/{id}/chapters', { params: { path: { id: id.value } } })),
  [id, () => changes.version, () => jobs.finished]
)
const providers = useLoad(() => ok(client.GET('/v1/providers')))
const providerOf = (id: string) => providers.data.value?.find((p) => p.id === id)
const providerName = (id: string) => providerOf(id)?.name ?? id

const info = computed(() => detail.data.value?.info)
const canRemove = computed(() => (detail.data.value?.missing ? st.allows('POST /v1/library/forget') : st.allows('POST /v1/library/delete')))
const moreActions = computed(
  () =>
    canRemove.value ||
    ['POST /v1/library/move', 'POST /v1/library/mangas/{id}/retitle', 'POST /v1/library/mangas/{id}/hold', 'POST /v1/library/merge', 'POST /v1/library/rename', 'POST /v1/library/mark'].some((op) =>
      st.allows(op as Parameters<typeof st.allows>[0])
    )
)
// the current source, when it isn't watched yet
const watchable = computed(() => {
  const d = detail.data.value
  if (!d || !st.allows('POST /v1/watches')) return undefined
  const s = d.manga.sources.find((s) => s.current)
  return s && !d.watches.some((w) => w.provider === s.provider && w.manga_id === s.manga_id) ? s : undefined
})
// the metadata ids, one badge each: the sources' bindings and the manga's own ids (the
// default ★ is the downloads' metadata), where each comes from in the tooltip
const metaBadges = computed(() => {
  const out: { source: string; id: string; default: boolean; why: string[] }[] = []
  for (const b of detail.data.value?.bindings ?? []) {
    let m = out.find((x) => x.source === b.source && x.id === b.id)
    if (!m) out.push((m = { source: b.source, id: b.id, default: false, why: [] }))
    m.default ||= b.default
    m.why.push(b.provider ? `bound on ${providerName(b.provider)} ${b.manga_id}` : "this manga's own id")
  }
  for (const x of manga.value?.metadata_ids ?? []) {
    if (!out.some((m) => m.source === x.source && m.id === x.id)) out.push({ source: x.source, id: x.id, default: false, why: ["this manga's own id"] })
  }
  return out.map((m) => ({ ...m, why: [...m.why, ...(m.default ? ["the default: the downloads' metadata"] : [])].join(' · ') }))
})

// a source's page: its url when known, else looked up (and kept); a gone one says so
// instead, refresh asks the site again (a stale or gone link)
const looking = ref('')
const sourceKey = (s: LibrarySource) => `${s.provider} ${s.manga_id}`
async function openSource(s: LibrarySource, refresh = false) {
  const name = providerName(s.provider)
  if (s.gone && !refresh) {
    useToasts().push('warning', `"${s.title}" isn't on ${name} any more (found ${date(s.gone)}), it may have been removed; ↻ asks again`, 8000)
    return
  }
  looking.value = sourceKey(s)
  const toast = useToasts().push('info', `Looking up the address on ${name}…`, 0)
  try {
    await action.run(() =>
      openLookedUp(async () => {
        const r = await ok(client.GET('/v1/library/mangas/{id}/source-url', { params: { path: { id: id.value }, query: { provider: s.provider, manga_id: s.manga_id, refresh } } }))
        return r.url
      })
    )
  } finally {
    useToasts().dismiss(toast)
    looking.value = ''
    detail.load()
  }
}

const manga = computed(() => detail.data.value?.manga)
crumbs(() => [{ title: 'Library', to: { name: 'library' } }, { title: manga.value?.title ?? `#${id.value}` }])

const sorted = computed(() =>
  [...(chapters.data.value ?? [])].sort((a, b) => a.download.volume - b.download.volume || a.download.chapter - b.download.chapter)
)
// the shown order and filters, in the query with a prefix; marks go by chapter (and volume) whatever the order
const table: Table<LibraryChapter> = useTable(
  sorted,
  {
    // volumes are small: volume then chapter, the default (sorted's) order
    number: { sort: (c) => c.download.volume * 1e6 + c.download.chapter },
    title: { sort: (c) => c.download.chapter_title },
    provider: { sort: (c) => c.download.provider, filter: (c) => c.download.provider, label: providerName },
    format: { sort: (c) => c.download.format, filter: (c) => c.download.format },
    size: { sort: (c) => c.download.size },
    downloaded: { sort: (c) => c.download.downloaded },
    read: { sort: (c) => c.reads, filter: (c) => (c.reads ? 'read' : 'unread') }
  },
  'ch.',
  false,
  'number'
)
const pager = usePager(table.rows, 100)
// continue: the first chapter above the highest read (the server's), none when all are read
const next = computed<LibraryChapter | undefined>(() => sorted.value.find((c) => c.next))
// next is the first chapter: nothing to continue
const starting = computed(() => !!next.value && !sorted.value.some((c) => c.download.chapter < next.value!.download.chapter))

// read marks: of the selected chapters, a row's, or up to a row's ("-12")
const canMark = computed(() => st.allows('POST /v1/history/mark'))
const selected = ref(new Set<string>())
const allSelected = computed(() => table.rows.value.length > 0 && table.rows.value.every((c) => selected.value.has(c.download.path)))
// the selection is of the rows shown: a filter drops the ones it hides
watch(table.rows, (rows) => {
  const shown = new Set(rows.map((c) => c.download.path))
  if ([...selected.value].some((p) => !shown.has(p))) selected.value = new Set([...selected.value].filter((p) => shown.has(p)))
})
function toggle(c: LibraryChapter) {
  const s = new Set(selected.value)
  if (!s.delete(c.download.path)) s.add(c.download.path)
  selected.value = s
}
function toggleAll() {
  selected.value = allSelected.value ? new Set() : new Set(table.rows.value.map((c) => c.download.path))
}
// trackingKey reloads the tracking panel: a mark read counts there
const trackingKey = ref(0)
async function markChapters(sel: string, unread = false) {
  if (await action.run(() => markReads({ library_manga: id.value }, sel, unread), (r) => marked(r, unread))) {
    selected.value = new Set()
    chapters.load()
    trackingKey.value++
  }
}
// the site manga of the selected chapters, all from one provider (library origin)
const originOpen = ref(false)
const selectedChapters = computed(() => sorted.value.filter((c) => selected.value.has(c.download.path)))
const selectedProviders = computed(() => [...new Set(selectedChapters.value.map((c) => c.download.provider))])
const markSelected = (unread: boolean) => markChapters(numbers(sorted.value.filter((c) => selected.value.has(c.download.path)).map((c) => chapter(c.download.volume, c.download.chapter))), unread)

function read(c: LibraryChapter) {
  router.push({ name: 'read-library', params: { id: id.value }, query: { path: c.download.path } })
}

function deleteChapter(c: LibraryChapter) {
  plan.open({ title: `Delete chapter ${num(c.download.chapter)}`, verb: 'Delete', run: change('POST', '/library/delete', { manga: id.value, chapter: c.download.path }) })
}

function deleteManga() {
  plan.open({ title: `Delete ${manga.value?.title}`, verb: 'Delete', run: change('POST', '/library/delete', { manga: id.value }), onApplied: () => router.push({ name: 'library' }) })
}

function forget() {
  plan.open({ title: `Forget ${manga.value?.title}`, verb: 'Forget', run: change('POST', '/library/forget', { mangas: [id.value] }), onApplied: () => router.push({ name: 'library' }) })
}

function mark() {
  plan.open({ title: `Mark ${manga.value?.title}`, run: change('POST', '/library/mark', { mangas: [id.value] }) })
}

function rename() {
  plan.open({ title: `Rename ${manga.value?.title}`, verb: 'Rename', run: change('POST', '/library/rename', { paths: [manga.value?.path], chapters: true }) })
}

// links
const linksOpen = ref(false)
const links = reactive<Record<string, string>>({ al: '', mal: '', kt: '', mu: '' })
const linkRename = ref(false)
const linkWatches = ref(true)
function openLinks() {
  for (const k of Object.keys(links)) links[k] = manga.value?.metadata_ids.find((i) => i.source === k)?.id ?? ''
  linksOpen.value = true
}
// the metadata search for a link's id (the TUI's links pick)
const pickSource = ref<string>()
function pickedLink(r: MetadataResult) {
  links[r.source] = r.id
  pickSource.value = undefined
}
function planLinks() {
  linksOpen.value = false
  const current = Object.fromEntries((manga.value?.metadata_ids ?? []).map((i) => [i.source, i.id]))
  const changed: Record<string, string> = {}
  for (const [k, v] of Object.entries(links)) if ((current[k] ?? '') !== v.trim()) changed[k] = v.trim()
  plan.open({ title: `Links of ${manga.value?.title}`, run: change('POST', '/library/links', { manga: id.value, links: changed, rename: linkRename.value, watches: linkWatches.value }) })
}

// move
const moveOpen = ref(false)
const move = reactive({ provider: '', manga_id: '', query: '', full: false })
function planMove() {
  moveOpen.value = false
  const body: Record<string, unknown> = { manga: id.value, provider: move.provider, full: move.full }
  if (move.manga_id) body.manga_id = move.manga_id
  if (move.query) body.query = move.query
  plan.open({ title: `Move ${manga.value?.title} to ${move.provider}`, verb: 'Move', run: change('POST', '/library/move', body) })
}

// retitle: the titles of another provider's manga (the current source's by default)
const retitleOpen = ref(false)
const retitle = reactive({ provider: '', manga_id: '', query: '' })
function planRetitle() {
  retitleOpen.value = false
  const body: Record<string, unknown> = {}
  for (const [k, v] of Object.entries(retitle)) if (v) body[k] = v
  const from = retitle.provider || 'the current source'
  plan.open({ title: `Retitle the chapters of ${manga.value?.title} from ${from}`, verb: 'Retitle', run: change('POST', `/library/mangas/${id.value}/retitle`, body) })
}

// merge
const mergeOpen = ref(false)
const mergeQ = ref('')
const mergeOther = ref<number>()
const mergeKeepThis = ref(true)
const candidates = useLoad(
  () => (mergeOpen.value ? ok(client.GET('/v1/library/mangas', { params: { query: { q: mergeQ.value || undefined, limit: 30 } } })) : Promise.resolve(undefined)),
  [mergeOpen, mergeQ]
)
function planMerge() {
  if (!mergeOther.value) return
  mergeOpen.value = false
  const [keep, other] = mergeKeepThis.value ? [id.value, mergeOther.value] : [mergeOther.value, id.value]
  plan.open({
    title: 'Merge',
    verb: 'Merge',
    run: change('POST', '/library/merge', { keep, other }),
    onApplied: () => keep !== id.value && router.push({ name: 'library-manga', params: { id: keep } })
  })
}

// hold marks
const holdOpen = ref(false)
const watchCoverage = computed(() => detail.data.value?.watches.find((w) => w.coverage && !w.needs_relink)?.coverage)
const needsProvider = computed(() => !!manga.value?.new_provider || !!detail.data.value?.watches.some((w) => w.needs_relink && w.relink_kind === 'provider'))

// watch a source
function watchSource(provider: string, mangaID: string) {
  action.run(() => ok(client.POST('/v1/watches', { body: { provider, manga_id: mangaID } })), (w) => `Watching ${w.title}`).then(() => detail.load())
}
</script>

<template>
  <LoadState :loading="detail.loading.value && !detail.data.value" :error="detail.error.value" />
  <template v-if="manga && detail.data.value">
    <MangaHeader :title="manga.title" :cover="coverURL(manga.id)" :description="info?.description" :genres="info?.genres" :tags="info?.tags">
      <template #actions>
        <button v-if="next" class="btn btn-sm btn-primary" data-test="read-next" title="The first chapter above the highest read" @click="read(next)">
          <i class="bi bi-book" /> {{ starting ? 'Start' : 'Continue' }}: chapter {{ num(next.download.chapter) }}<span v-if="next.download.chapter_title" class="d-none d-lg-inline"> ({{ next.download.chapter_title }})</span>
        </button>
        <a v-if="sorted.length" class="btn btn-sm btn-outline-secondary" :href="mangaZipURL(manga.id)" title="Every downloaded chapter in one zip"><i class="bi bi-file-earmark-zip" /> Zip</a>
        <button v-if="st.allows('POST /v1/library/links')" class="btn btn-sm btn-outline-secondary" @click="openLinks"><i class="bi bi-link-45deg" /> Links</button>
        <DropMenu v-if="moreActions || watchable" align="end" label="More" data-test="more-actions">
          <button v-if="watchable" class="dropdown-item" data-test="more-watch" @click="watchSource(watchable.provider, watchable.manga_id)">
            <i class="bi bi-eye me-2" />Watch on <SiteIcon :provider="watchable.provider" /> {{ providerName(watchable.provider) }}
          </button>
          <div v-if="watchable && moreActions" class="dropdown-divider" />
          <button v-if="st.allows('POST /v1/library/move')" class="dropdown-item" @click="moveOpen = true">Move…</button>
          <button v-if="st.allows('POST /v1/library/mangas/{id}/retitle')" class="dropdown-item" data-test="retitle" title="Give the chapters another provider's titles" @click="retitleOpen = true">Retitle…</button>
          <button v-if="st.allows('POST /v1/library/mangas/{id}/hold')" class="dropdown-item" data-test="hold" @click="holdOpen = true">Hold…</button>
          <button v-if="st.allows('POST /v1/library/merge')" class="dropdown-item" data-test="merge" @click="mergeOpen = true">Merge…</button>
          <button v-if="st.allows('POST /v1/library/rename')" class="dropdown-item" @click="rename">Rename</button>
          <button v-if="!detail.data.value.marker && !detail.data.value.missing && st.allows('POST /v1/library/mark')" class="dropdown-item" @click="mark">Mark</button>
          <template v-if="canRemove">
            <div class="dropdown-divider" />
            <button v-if="detail.data.value.missing" class="dropdown-item text-danger" @click="forget">Forget</button>
            <button v-else class="dropdown-item text-danger" data-test="delete-manga" @click="deleteManga">Delete…</button>
          </template>
        </DropMenu>
      </template>
      <template #subtitle>
        <span class="mono">{{ manga.path }}</span><span v-if="manga.size" data-test="manga-size"> · {{ size(manga.size) }}</span>
      </template>
      <template #badges>
        <PublicationBadge v-if="manga.status || info?.publication_run || info?.year" :status="manga.status" :dates="info?.publication_run || info?.year" />
        <span v-if="detail.data.value.missing" class="badge text-bg-danger">folder missing</span>
        <span v-if="!detail.data.value.marker && !detail.data.value.missing" class="badge text-bg-warning" title="No .libmangal.json in the folder: Mark writes it">no marker</span>
        <span v-if="manga.hold" class="badge text-bg-secondary" data-test="hold-badge">on hold: {{ manga.hold }}</span>
        <span v-if="needsProvider" class="badge text-bg-warning" :title="manga.new_provider">needs a new provider</span>
        <span v-if="!manga.sources.length" class="badge text-bg-warning" title="A scanned folder: Move links it to a provider">no source</span>
        <DropMenu
          v-for="s in manga.sources"
          :key="s.provider + s.manga_id"
          :toggle-class="`badge ${s.gone ? 'text-bg-warning' : 'text-bg-secondary'} border-0`"
          :title="`${providerName(s.provider)}: ${s.title} (${s.manga_id})${s.current ? ', the current source' : ''}`"
          data-test="source"
        >
          <template #toggle>
            <SiteIcon :provider="s.provider" /> {{ providerName(s.provider) }}<i v-if="s.current && manga.sources.length > 1" class="bi bi-star-fill" title="current source" />
          </template>
          <h6 class="dropdown-header text-wrap" style="max-width: 22rem">
            {{ s.title }}<br /><span class="fw-normal">{{ s.manga_id }}<span v-if="s.moved"> · moved {{ date(s.moved) }}</span></span>
          </h6>
          <div v-if="s.gone" class="dropdown-item-text small text-warning">Not on {{ providerName(s.provider) }} any more (found {{ date(s.gone) }})</div>
          <a v-if="s.url && !s.gone" class="dropdown-item" :href="s.url" target="_blank" rel="noopener noreferrer" data-test="source-url"><i class="bi bi-box-arrow-up-right me-2" />Open on {{ providerName(s.provider) }}</a>
          <button v-else-if="!s.gone" class="dropdown-item" :disabled="!!looking" data-test="source-lookup" @click="openSource(s)"><i class="bi bi-box-arrow-up-right me-2" />Open on {{ providerName(s.provider) }}</button>
          <button v-if="s.url || s.gone" class="dropdown-item" :disabled="!!looking" title="A stale or gone link" data-test="source-refresh" @click="openSource(s, true)"><i class="bi bi-arrow-repeat me-2" />Look the address up again</button>
          <RouterLink class="dropdown-item" :to="{ name: 'provider-manga', params: { provider: s.provider, manga: s.manga_id } }"><i class="bi bi-broadcast me-2" />View live in mangal</RouterLink>
          <button v-if="watchable === s" class="dropdown-item" @click="watchSource(s.provider, s.manga_id)"><i class="bi bi-eye me-2" />Watch</button>
        </DropMenu>
        <RouterLink
          v-for="w in detail.data.value.watches"
          :key="'w' + w.id"
          :to="{ name: 'watch', params: { id: w.id } }"
          class="badge"
          :class="w.needs_relink ? 'text-bg-warning' : w.hold || !w.enabled ? 'text-bg-secondary' : 'text-bg-primary'"
          :title="`Watch ${w.id} on ${providerName(w.provider)}${w.coverage && !w.needs_relink ? ` · another provider? ${w.coverage}` : ''}`"
          data-test="watch-badge"
        >
          <i class="bi bi-eye" /> {{ w.needs_relink ? (w.relink_kind === 'provider' ? 'watch needs a new provider' : 'watch needs a re-link') : w.hold ? `watch on hold: ${w.hold}` : w.enabled ? 'watched' : 'watch paused' }}
        </RouterLink>
        <component
          :is="sourceURL(m.source, m.id) ? 'a' : 'span'"
          v-for="m in metaBadges"
          :key="m.source + m.id"
          class="badge text-bg-secondary"
          :href="sourceURL(m.source, m.id) || undefined"
          target="_blank"
          rel="noopener noreferrer"
          :title="m.why"
          data-test="meta-badge"
        >
          <SiteIcon :source="m.source" /> {{ sourceNames[m.source] ?? m.source }} {{ m.id }}<i v-if="m.default && metaBadges.length > 1" class="bi bi-star-fill" />
        </component>
      </template>
      <TrackingPanel v-if="st.allows('GET /v1/library/mangas/{id}/tracking')" :key="trackingKey" :manga="manga.id" :title="manga.title" @marked="chapters.load()" />
    </MangaHeader>

    <section>
        <h5 class="mt-2">Chapters</h5>
        <div v-if="selected.size" class="d-flex flex-wrap align-items-center gap-2 mb-2" data-test="selection-bar">
          <span class="small">{{ selected.size }} selected:</span>
          <button class="btn btn-sm btn-outline-primary py-0" :disabled="action.busy.value" data-test="mark-selected-read" @click="markSelected(false)"><i class="bi bi-check2-circle me-1" />Mark read</button>
          <button class="btn btn-sm btn-outline-secondary py-0" :disabled="action.busy.value" data-test="mark-selected-unread" @click="markSelected(true)"><i class="bi bi-eye-slash me-1" />Mark unread</button>
          <button
            v-if="st.allows('POST /v1/library/mangas/{id}/origin')"
            class="btn btn-sm btn-outline-primary py-0"
            :disabled="selectedProviders.length !== 1 || !selectedProviders[0]"
            :title="selectedProviders.length === 1 ? `The ${selectedProviders[0]} manga they came from` : 'Select the chapters of one provider'"
            data-test="origin-selected"
            @click="originOpen = true"
          >
            Set source manga…
          </button>
          <button class="btn btn-sm btn-link py-0" @click="selected = new Set()">Unselect</button>
        </div>
        <LoadState :loading="chapters.loading.value && !chapters.data.value" :error="chapters.error.value" :empty="!sorted.length" empty-text="No chapters downloaded." />
        <table v-if="sorted.length" class="table table-sm table-hover" data-test="chapters-table">
          <thead>
            <tr>
              <th v-if="canMark" style="width: 2rem">
                <input class="form-check-input" type="checkbox" title="Select all" data-test="select-all" :checked="allSelected" :indeterminate="selected.size > 0 && !allSelected" @change="toggleAll" />
              </th>
              <SortTh :t="table" col="number">#</SortTh>
              <SortTh :t="table" col="title">Title</SortTh>
              <SortTh :t="table" col="provider" class="d-none d-md-table-cell">Provider</SortTh>
              <SortTh :t="table" col="format" class="d-none d-md-table-cell">Format</SortTh>
              <SortTh :t="table" col="size" class="d-none d-md-table-cell">Size</SortTh>
              <SortTh :t="table" col="downloaded" class="d-none d-lg-table-cell">Downloaded</SortTh>
              <SortTh :t="table" col="read">Read</SortTh>
              <th></th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="c in pager.items.value" :key="c.download.path" :class="{ 'table-active': selected.has(c.download.path) }">
              <td v-if="canMark"><input class="form-check-input" type="checkbox" data-test="select-chapter" :checked="selected.has(c.download.path)" @change="toggle(c)" /></td>
              <td>{{ num(c.download.chapter) }}<span v-if="c.download.volume" class="text-secondary small"> v{{ num(c.download.volume) }}</span></td>
              <td><a href="#" class="text-decoration-none" @click.prevent="read(c)">{{ c.download.chapter_title }}</a></td>
              <td class="d-none d-md-table-cell small">{{ c.download.provider }}</td>
              <td class="d-none d-md-table-cell small">{{ c.download.format }}<span v-if="c.download.page_format" class="text-secondary" data-test="page-format"> ({{ c.download.page_format }})</span></td>
              <td class="d-none d-md-table-cell small text-nowrap" data-test="chapter-size">{{ c.download.size ? size(c.download.size) : '' }}</td>
              <td class="d-none d-lg-table-cell small">{{ date(c.download.downloaded) }}</td>
              <td>
                <span v-if="c.reads" class="text-success" :title="`read ${c.reads}×, last ${date(c.last_read)}`"><i class="bi bi-check2" />{{ c.reads > 1 ? c.reads : '' }}</span>
              </td>
              <td class="text-end text-nowrap">
                <button class="btn btn-sm btn-link py-0" title="Read" data-test="read-chapter" @click="read(c)"><i class="bi bi-book" /></button>
                <template v-if="canMark">
                  <button class="btn btn-sm btn-link py-0" :title="c.reads ? 'Mark unread' : 'Mark read'" data-test="mark-chapter" :disabled="action.busy.value" @click="markChapters(chapter(c.download.volume, c.download.chapter), !!c.reads)">
                    <i :class="c.reads ? 'bi bi-eye-slash' : 'bi bi-check2-circle'" />
                  </button>
                  <button class="btn btn-sm btn-link py-0" :title="`Mark read up to ${num(c.download.chapter)}`" data-test="mark-up-to" :disabled="action.busy.value" @click="markChapters(`-${chapter(c.download.volume, c.download.chapter)}`)"><i class="bi bi-check2-all" /></button>
                </template>
                <a class="btn btn-sm btn-link py-0" title="Download the file" :href="chapterFileURL(manga.id, c.download.path)"><i class="bi bi-file-earmark-arrow-down" /></a>
                <button v-if="st.allows('POST /v1/library/delete')" class="btn btn-sm btn-link text-danger py-0" title="Delete" @click="deleteChapter(c)"><i class="bi bi-trash" /></button>
              </td>
            </tr>
          </tbody>
        </table>
        <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
    </section>
  </template>

  <HoldDialog
    :open="holdOpen"
    :title="manga?.title ?? ''"
    :manga="id"
    :hold="manga?.hold"
    :provider="needsProvider"
    :status="manga?.status"
    :coverage="watchCoverage"
    @close="holdOpen = false"
    @done="detail.load()"
  />

  <FormModal title="Links" :open="linksOpen" submit-text="Plan" @close="linksOpen = false" @submit="planLinks">
    <div v-for="(_, k) in links" :key="k" class="mb-2">
      <label class="form-label small mb-0">{{ sourceNames[k] ?? k }} id</label>
      <div class="input-group input-group-sm">
        <input v-model="links[k]" class="form-control" :placeholder="`empty removes it`" />
        <button type="button" class="btn btn-outline-secondary" :title="`Search ${sourceNames[k] ?? k}`" :data-test="`search-link-${k}`" @click="pickSource = k"><i class="bi bi-search" /></button>
      </div>
    </div>
    <div class="form-check"><input id="lr" v-model="linkRename" class="form-check-input" type="checkbox" /><label class="form-check-label" for="lr">rename the folder</label></div>
    <div class="form-check"><input id="lw" v-model="linkWatches" class="form-check-input" type="checkbox" /><label class="form-check-label" for="lw">update the watches' AniList binding</label></div>
  </FormModal>

  <MetadataPicker :open="!!pickSource" :title="`Link ${manga?.title ?? ''}`" :query="manga?.title" :source="pickSource" :sources="pickSource ? [pickSource] : undefined" @close="pickSource = undefined" @pick="pickedLink" />

  <FormModal title="Move to another provider" :open="moveOpen" submit-text="Plan" :disabled="!move.provider || (!move.manga_id && !move.query)" @close="moveOpen = false" @submit="planMove">
    <label class="form-label small mb-0">Provider</label>
    <select v-model="move.provider" class="form-select form-select-sm mb-2">
      <option v-for="p in providers.data.value ?? []" :key="p.id" :value="p.id">{{ p.name }}</option>
    </select>
    <label class="form-label small mb-0">Manga id</label>
    <input v-model.trim="move.manga_id" class="form-control form-control-sm mb-2" placeholder="the provider's manga id" />
    <label class="form-label small mb-0">or a search</label>
    <input v-model.trim="move.query" class="form-control form-control-sm mb-2" :placeholder="manga?.title" />
    <div class="form-check"><input id="mf" v-model="move.full" class="form-check-input" type="checkbox" /><label class="form-check-label" for="mf">adopt the new provider's title and folder name</label></div>
  </FormModal>

  <FormModal title="Retitle the chapters" :open="retitleOpen" submit-text="Plan" @close="retitleOpen = false" @submit="planRetitle">
    <p class="small text-secondary">The titles the provider's manga has for the same chapter numbers (retired and unavailable chapters too): the files get new names, CBZs a new ComicInfo.xml title, the originals go to the trash.</p>
    <label class="form-label small mb-0">Provider</label>
    <select v-model="retitle.provider" class="form-select form-select-sm mb-2">
      <option value="">the current source</option>
      <option v-for="p in providers.data.value ?? []" :key="p.id" :value="p.id">{{ p.name }}</option>
    </select>
    <label class="form-label small mb-0">Manga id</label>
    <input v-model.trim="retitle.manga_id" class="form-control form-control-sm mb-2" placeholder="the provider's manga id" />
    <label class="form-label small mb-0">or a search</label>
    <input v-model.trim="retitle.query" class="form-control form-control-sm mb-2" :placeholder="manga?.title" />
  </FormModal>

  <OriginDialog
    :open="originOpen"
    :manga="id"
    :title="manga?.title ?? ''"
    :provider="selectedProviders[0] ?? ''"
    :paths="selectedChapters.map((c) => c.download.path)"
    @close="originOpen = false"
  />

  <FormModal title="Merge" :open="mergeOpen" submit-text="Plan" :disabled="!mergeOther" size="lg" @close="mergeOpen = false" @submit="planMerge">
    <input v-model.trim="mergeQ" class="form-control form-control-sm mb-2" placeholder="find the other manga" />
    <div class="list-group mb-2" style="max-height: 40vh; overflow: auto">
      <label v-for="m in (candidates.data.value?.mangas ?? []).filter((x) => x.id !== id)" :key="m.id" class="list-group-item list-group-item-action d-flex gap-2">
        <input v-model="mergeOther" class="form-check-input" type="radio" :value="m.id" />
        <span>{{ m.title }} <span class="small text-secondary">#{{ m.id }} · {{ m.chapters }} chapters</span></span>
      </label>
    </div>
    <div class="form-check"><input id="mk" v-model="mergeKeepThis" class="form-check-input" type="checkbox" /><label class="form-check-label" for="mk">keep this one (the other merges into it)</label></div>
  </FormModal>
</template>
