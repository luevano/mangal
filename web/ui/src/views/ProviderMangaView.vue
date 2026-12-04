<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import client, { ok, fetchJSON } from '@/api/client'
import { errorMessage, mangaGone } from '@/api/errors'
import { change } from '@/api/changes'
import { imageURL } from '@/api/urls'
import type { ApplyFields, Binding, ChangeResponse, Job, MetadataResult, MetadataSource, ProviderChapter } from '@/api/schemas'
import FillDialog from '@/components/FillDialog.vue'
import MangaHeader from '@/components/MangaHeader.vue'
import DropMenu from '@/components/DropMenu.vue'
import WatchItem from '@/components/WatchItem.vue'
import MetaIDBadge from '@/components/MetaIDBadge.vue'
import ReadNextButton from '@/components/ReadNextButton.vue'
import SelectionBar from '@/components/SelectionBar.vue'
import WatchBadge from '@/components/WatchBadge.vue'
import MetadataPicker from '@/components/MetadataPicker.vue'
import LoadState from '@/components/LoadState.vue'
import PagerNav from '@/components/PagerNav.vue'
import PublicationBadge from '@/components/PublicationBadge.vue'
import SiteIcon from '@/components/SiteIcon.vue'
import SortTh from '@/components/SortTh.vue'
import TrackingPanel from '@/components/TrackingPanel.vue'
import { usePager } from '@/composables/usePager'
import { useAction } from '@/composables/useAction'
import { useLoad } from '@/composables/useLoad'
import { useTable, type Table } from '@/composables/useTable'
import { num, size, sourceNames } from '@/composables/format'
import { chapter, markReads, marked, numbers } from '@/composables/markReads'
import { crumbs } from '@/stores/crumbs'
import { useChanges } from '@/stores/changes'
import { useJobs } from '@/stores/jobs'
import { usePlan } from '@/stores/plan'
import { useStatus } from '@/stores/status'
import { useToasts } from '@/stores/toasts'
import RefreshDataButton from '@/components/RefreshDataButton.vue'
import ProviderDisabled from '@/components/ProviderDisabled.vue'
import { useProviders } from '@/stores/providers'

const route = useRoute()
const router = useRouter()
const provider = computed(() => String(route.params.provider))
const mangaID = computed(() => String(route.params.manga))
const providers = useProviders()
const changes = useChanges()
const jobs = useJobs()
const plan = usePlan()
const action = useAction()
const st = useStatus()

// gone: the provider doesn't have the manga (any more), said as such; another error of the
// provider is said with its reason
const gone = ref(false)
const pm = useLoad(async () => {
  gone.value = false
  try {
    return await ok(client.GET('/v1/providers/{provider}/manga', { params: { path: { provider: provider.value }, query: { manga_id: mangaID.value } } }))
  } catch (e) {
    gone.value = mangaGone(e)
    throw new Error(gone.value ? errorMessage(e) : `Couldn't get it from ${provider.value}: ${errorMessage(e)}`)
  }
}, [provider, mangaID, () => changes.version])
const chapters = useLoad(
  () => ok(client.GET('/v1/providers/{provider}/chapters', { params: { path: { provider: provider.value }, query: { manga_id: mangaID.value } } })),
  [provider, mangaID, () => jobs.finished]
)
const info = useLoad(() => ok(client.GET('/v1/providers/{provider}', { params: { path: { provider: provider.value } } })), [provider])
const providerName = computed(() => info.data.value?.name ?? provider.value)
// opened from a search or a library manga: their trail, and back to them
crumbs(
  () => [
    { title: 'Providers', to: { name: 'providers' } },
    { title: providerName.value, to: { name: 'search', params: { provider: provider.value } } },
    { title: pm.data.value?.manga.title ?? mangaID.value }
  ],
  { search: 1, 'multi-search': 1, 'library-manga': 2 }
)

const selected = ref(new Set<string>())
const key = (c: ProviderChapter) => `${c.volume}/${c.number}`
// the shown order and filters, in the query with a prefix; marks and downloads go by chapter
// number whatever the order
const table: Table<ProviderChapter> = useTable(
  computed(() => chapters.data.value),
  {
    number: { sort: (c) => c.number },
    title: { sort: (c) => c.title },
    volume: { sort: (c) => c.volume, filter: (c) => (c.volume ? num(c.volume) : '') },
    downloaded: { sort: (c) => !!c.downloaded, filter: (c) => (c.downloaded ? 'downloaded' : 'not downloaded') },
    size: { sort: (c) => c.size },
    read: { sort: (c) => c.reads, filter: (c) => (c.reads ? 'read' : 'unread') }
  },
  'ch.',
  false,
  'number'
)
const pager = usePager(table.rows, 100)
// the selection is of the rows shown: a filter drops the ones it hides
watch(table.rows, (rows) => {
  const shown = new Set(rows.map(key))
  if ([...selected.value].some((k) => !shown.has(k))) selected.value = new Set([...selected.value].filter((k) => shown.has(k)))
})
function toggle(c: ProviderChapter) {
  const s = new Set(selected.value)
  if (s.has(key(c))) s.delete(key(c))
  else s.add(key(c))
  selected.value = s
}
const available = computed(() => table.rows.value.filter((c) => !c.unavailable))
const allSelected = computed(() => available.value.length > 0 && available.value.every((c) => selected.value.has(key(c))))
function toggleAll() {
  selected.value = allSelected.value ? new Set() : new Set(available.value.map(key))
}
// continue: the first chapter above the highest read (the server's), none when all are read
const next = computed(() => chapters.data.value?.find((c) => c.next))
// next is the first chapter: nothing to continue
const starting = computed(() => !!next.value && !chapters.data.value?.some((c) => c.number < next.value!.number))

// read marks: of the selected chapters, a row's, or up to a row's ("-12")
const canMark = computed(() => st.allows('POST /v1/history/mark'))
const canSelect = computed(() => canMark.value || st.allows('POST /v1/downloads'))
const trackingKey = ref(0)
async function markChapters(sel: string, unread = false) {
  if (await action.run(() => markReads({ provider: provider.value, manga_id: mangaID.value }, sel, unread), (r) => marked(r, unread))) {
    selected.value = new Set()
    chapters.load()
    trackingKey.value++
  }
}
const markSelected = (unread: boolean) => markChapters(numbers((chapters.data.value ?? []).filter((c) => selected.value.has(key(c))).map((c) => chapter(c.volume, c.number))), unread)

// selectMissing skips the unavailable chapters, saying how many when there are any.
function selectMissing() {
  const missing = table.rows.value.filter((c) => !c.downloaded)
  const available = missing.filter((c) => !c.unavailable)
  selected.value = new Set(available.map(key))
  const skipped = missing.length - available.length
  if (skipped) useToasts().push('info', `Selected ${available.length} chapters (${skipped} unavailable skipped)`)
}

// selectorRanges are the chapter selectors (from-to) of the runs of selected chapters, in
// the list's order: one download each.
function selectorRanges(): string[] {
  const list = chapters.data.value ?? []
  const ranges: string[] = []
  let start: ProviderChapter | undefined
  let last: ProviderChapter | undefined
  for (const c of list) {
    if (selected.value.has(key(c))) {
      start ??= c
      last = c
    } else if (start && last) {
      ranges.push(start === last ? num(start.number) : `${num(start.number)}-${num(last.number)}`)
      start = last = undefined
    }
  }
  if (start && last) ranges.push(start === last ? num(start.number) : `${num(start.number)}-${num(last.number)}`)
  return ranges
}

async function download(selectors: string[]) {
  for (const chapters of selectors) {
    await action.run(() => ok(client.POST('/v1/downloads', { body: { provider: provider.value, manga_id: mangaID.value, chapters } })), (j) => `Queued: ${j.title}`)
  }
  selected.value = new Set()
}

// fill: the unavailable chapters from another provider
const fillOpen = ref(false)
const hasUnavailable = computed(() => (chapters.data.value ?? []).some((c) => c.unavailable))
function queued(j: Job) {
  useToasts().push('success', `Queued: ${j.title}`)
}

function read(c: ProviderChapter) {
  const lib = pm.data.value?.library
  if (c.downloaded && c.path && lib) {
    router.push({ name: 'read-library', params: { id: lib }, query: { path: c.path } })
    return
  }
  router.push({ name: 'read-online', params: { provider: provider.value, manga: mangaID.value }, query: { chapter: String(c.number), volume: String(c.volume) } })
}

// bindings
const bindOpen = ref(false)
const bindSource = ref<string>()
function openBind(source?: string) {
  bindSource.value = source
  bindOpen.value = true
}
function planBind(r: MetadataResult, src: MetadataSource) {
  bindOpen.value = false
  const current = pm.data.value?.bindings.find((b) => b.source === r.source)
  const verb = current ? 'Replace' : 'Bind'
  plan.open({
    title: `${verb} ${current ? `${src.name} ${current.id} with ${r.id}` : `to ${src.name} ${r.id}`}: ${r.title}`,
    verb,
    run: change('PUT', '/bindings', { provider: provider.value, manga_id: mangaID.value, source: r.source, id: r.id })
  })
}
function unbind(b: Binding) {
  plan.open({
    title: `Unbind ${sourceNames[b.source] ?? b.source} ${b.id}`,
    verb: 'Unbind',
    run: async (apply: boolean, fields: ApplyFields) => {
      const q = new URLSearchParams({ provider: provider.value, manga_id: mangaID.value, source: b.source })
      if (apply) {
        q.set('apply', '1')
        if (fields.expect) q.set('expect', fields.expect)
      }
      return (await fetchJSON<ChangeResponse>(`/api/v1/bindings?${q}`, { method: 'DELETE' })).data
    }
  })
}
</script>

<template>
  <div v-if="gone" class="alert alert-warning" data-test="manga-gone">
    This manga isn't on {{ providerName }} anymore (it may have been removed). Its downloaded chapters stay in the library; moving the library manga to another provider gets it a new source.
    <div class="small text-secondary mt-1">{{ pm.error.value }}</div>
  </div>
  <ProviderDisabled v-else-if="providers.isDisabled(provider)" :provider="provider" @enabled="(pm.load(), chapters.load())" />
  <LoadState v-else :loading="pm.loading.value && !pm.data.value" :error="pm.error.value" />
  <template v-if="pm.data.value">
    <MangaHeader
      :title="pm.data.value.manga.title"
      :description="pm.data.value.info?.description"
      :genres="pm.data.value.info?.genres"
      :tags="pm.data.value.info?.tags"
      :cover="pm.data.value.manga.cover ? imageURL(pm.data.value.manga.cover, pm.data.value.manga.url) : undefined">
      <template #actions>
        <ReadNextButton v-if="next" :chapter="next.number" :title="next.title" :start="starting" @click="read(next)" />
        <button v-if="st.allows('PUT /v1/bindings')" class="opens btn btn-sm btn-outline-secondary" data-test="bind" @click="openBind()"><i class="bi bi-link-45deg" /> Bind</button>
      </template>
      <template #badges>
        <PublicationBadge v-if="pm.data.value.info?.status || pm.data.value.info?.year" :status="pm.data.value.info.status" :dates="pm.data.value.info.publication_run || pm.data.value.info.year" />
        <DropMenu toggle-class="badge text-bg-info border-0" title="The site's data right now, not the library's" data-test="live-source">
          <template #toggle><SiteIcon :provider="provider" /> {{ providerName }} · live<span class="live-dot" aria-hidden="true" /></template>
          <h6 class="dropdown-header user-select-all">{{ mangaID }}</h6>
          <a v-if="pm.data.value.manga.url || info.data.value?.preferred" class="dropdown-item" :href="pm.data.value.manga.url || info.data.value?.preferred" target="_blank" rel="noopener noreferrer" data-test="open-site"><i class="bi bi-box-arrow-up-right me-2" />Open on {{ providerName }}</a>
          <WatchItem :provider="provider" :manga-id="mangaID" :watch="pm.data.value.watch" :title="pm.data.value.manga.title" @changed="pm.load()" />
          <RefreshDataButton :provider="provider" :manga-id="mangaID" item @refreshed="(pm.load(), chapters.load())" />
        </DropMenu>
        <RouterLink v-if="pm.data.value.library" class="badge text-bg-secondary" :to="{ name: 'library-manga', params: { id: pm.data.value.library } }"><i class="bi bi-collection" /> in the library</RouterLink>
        <WatchBadge v-if="pm.data.value.watch" :id="pm.data.value.watch" />
        <MetaIDBadge
          v-for="b in pm.data.value.bindings"
          :key="b.source"
          :source="b.source"
          :id="b.id"
          :star="b.default && pm.data.value.bindings.length > 1"
          :note="b.default ? `the default: the downloads' metadata` : undefined"
          data-test="binding"
        >
          <button v-if="st.allows('PUT /v1/bindings')" class="opens dropdown-item" @click="openBind(b.source)"><i class="bi bi-arrow-repeat me-2" />Replace</button>
          <button v-if="st.allows('DELETE /v1/bindings')" class="dropdown-item text-danger" @click="unbind(b)"><i class="bi bi-x-lg me-2" />Unbind</button>
        </MetaIDBadge>
      </template>
      <!-- the ids come from the bindings: a new one reloads it -->
      <TrackingPanel
        v-if="st.allows('GET /v1/providers/{provider}/tracking')"
        :key="pm.data.value.bindings.map((b) => b.source + b.id).join() + trackingKey"
        :provider="provider"
        :manga-id="mangaID"
        :title="pm.data.value.manga.title"
        @marked="chapters.load()"
      />
    </MangaHeader>

    <div class="d-flex flex-wrap gap-2 align-items-center mb-2">
      <h5 class="me-auto mb-0">Chapters <small v-if="chapters.data.value" class="text-secondary">{{ chapters.data.value.length }}</small></h5>
      <button v-if="hasUnavailable && st.allows('POST /v1/providers/{provider}/fill')" class="btn btn-sm btn-outline-primary" data-test="fill" @click="fillOpen = true">Get unavailable chapters from another provider</button>
      <template v-if="st.allows('POST /v1/downloads')">
        <button class="btn btn-sm btn-outline-secondary" @click="selectMissing">Select the missing</button>
        <button class="btn btn-sm btn-outline-secondary" :disabled="!selected.size" @click="selected = new Set()">Unselect</button>
        <button class="btn btn-sm btn-primary" :disabled="!selected.size || action.busy.value" data-test="download-selected" @click="download(selectorRanges())">Download {{ selected.size || '' }}</button>
      </template>
    </div>
    <SelectionBar v-if="selected.size && canMark" :count="selected.size" :busy="action.busy.value" @mark="markSelected" />
    <LoadState :loading="chapters.loading.value && !chapters.data.value" :error="chapters.error.value" :empty="chapters.data.value && !chapters.data.value.length" empty-text="No chapters. Unavailable ones (external, licensed, 0 pages) are hidden unless providers.filter.show_unavailable_chapters is on." />
    <table v-if="chapters.data.value?.length" class="table table-sm table-hover" data-test="provider-chapters">
      <thead>
        <tr>
          <th style="width: 2rem">
            <input v-if="canSelect" class="form-check-input" type="checkbox" title="Select all" data-test="select-all" :checked="allSelected" :indeterminate="selected.size > 0 && !allSelected" @change="toggleAll" />
          </th>
          <SortTh :t="table" col="number">#</SortTh>
          <SortTh :t="table" col="title">Title</SortTh>
          <SortTh :t="table" col="volume">Vol</SortTh>
          <SortTh :t="table" col="downloaded"><i class="bi bi-download" title="Downloaded" /></SortTh>
          <SortTh :t="table" col="size" class="d-none d-md-table-cell">Size</SortTh>
          <SortTh :t="table" col="read"><i class="bi bi-check2" title="Read" /></SortTh>
          <th></th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="c in pager.items.value" :key="key(c)" :class="{ 'table-active': selected.has(key(c)), 'text-secondary': c.unavailable }">
          <td><input v-if="canSelect" class="form-check-input" type="checkbox" data-test="select-chapter" :checked="selected.has(key(c))" :disabled="!!c.unavailable" @change="toggle(c)" /></td>
          <td>{{ num(c.number) }}</td>
          <td v-if="c.unavailable" data-test="unavailable" :title="`Chapter unavailable: ${c.unavailable}`">{{ c.title }} [{{ c.unavailable }}]</td>
          <td v-else><a href="#" class="text-decoration-none" @click.prevent="read(c)">{{ c.title }}</a></td>
          <td class="small">{{ num(c.volume) || '' }}</td>
          <td><i v-if="c.downloaded" class="bi bi-download text-success" title="downloaded" /></td>
          <td class="d-none d-md-table-cell small text-nowrap" data-test="chapter-size">{{ c.size ? size(c.size) : '' }}</td>
          <td><i v-if="c.reads" class="bi bi-check2 text-success" :title="`read ${c.reads}×`" /></td>
          <td class="text-end text-nowrap">
            <button v-if="!c.unavailable" class="btn btn-sm btn-link py-0" :title="c.downloaded ? 'Read (downloaded)' : 'Read online'" data-test="read-online" @click="read(c)"><i class="bi bi-book" /></button>
            <button v-if="!c.downloaded && !c.unavailable && st.allows('POST /v1/downloads')" class="btn btn-sm btn-link py-0" title="Download" @click="download([num(c.number)])"><i class="bi bi-download" /></button>
            <template v-if="canMark">
              <button class="btn btn-sm btn-link py-0" :title="c.reads ? 'Mark unread' : 'Mark read'" data-test="mark-chapter" :disabled="action.busy.value" @click="markChapters(chapter(c.volume, c.number), !!c.reads)">
                <i :class="c.reads ? 'bi bi-eye-slash' : 'bi bi-check2-circle'" />
              </button>
              <button class="btn btn-sm btn-link py-0" :title="`Mark read up to ${num(c.number)}`" data-test="mark-up-to" :disabled="action.busy.value" @click="markChapters(`-${chapter(c.volume, c.number)}`)"><i class="bi bi-check2-all" /></button>
            </template>
          </td>
        </tr>
      </tbody>
    </table>
    <PagerNav v-model="pager.offset.value" :total="pager.total.value" :size="pager.size" />
  </template>

  <FillDialog :open="fillOpen" :provider="provider" :manga-id="mangaID" :title="pm.data.value?.manga.title ?? mangaID" @close="fillOpen = false" @queued="queued" />
  <MetadataPicker :open="bindOpen" :title="`Bind ${pm.data.value?.manga.title ?? ''}`" :query="pm.data.value?.manga.title" :source="bindSource" @close="bindOpen = false" @pick="planBind" />
</template>
