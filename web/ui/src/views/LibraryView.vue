<script setup lang="ts">
import SelectAllCheckbox from '@/components/SelectAllCheckbox.vue'
import FilterBox from '@/components/FilterBox.vue'
import TickList from '@/components/TickList.vue'
import { useQueryRef } from '@/composables/useQueryRef'
import { scanLibrary } from '@/composables/scan'
import SourceBadge from '@/components/SourceBadge.vue'
import CoverImg from '@/components/CoverImg.vue'
import PagerNav from '@/components/PagerNav.vue'
import WatchBadge from '@/components/WatchBadge.vue'
import { computed, ref, watch } from 'vue'
import FoldBar, { type BarItem } from '@/components/FoldBar.vue'
import { usePinned } from '@/composables/usePinned'
import FolderNamesDialog from '@/components/FolderNamesDialog.vue'
import ColumnsMenu from '@/components/ColumnsMenu.vue'
import { useColumns } from '@/composables/useColumns'
import { RouterLink, useRouter } from 'vue-router'
import client, { ok } from '@/api/client'
import { change } from '@/api/changes'
import type { operations } from '@/api/mangal'
import type { LibraryManga } from '@/api/schemas'
import { coverURL } from '@/api/urls'
import LoadState from '@/components/LoadState.vue'
import MetaIDs from '@/components/MetaIDs.vue'
import PublicationBadge from '@/components/PublicationBadge.vue'
import SortTh from '@/components/SortTh.vue'
import SizeWithVersions from '@/components/SizeWithVersions.vue'
import { date, publicationLabels } from '@/composables/format'
import { useLoad } from '@/composables/useLoad'
import { useAction } from '@/composables/useAction'
import { useTable, type Table } from '@/composables/useTable'
import { crumbs } from '@/stores/crumbs'
import { useChanges } from '@/stores/changes'
import { useJobs } from '@/stores/jobs'
import { usePlan } from '@/stores/plan'
import { rewriteMetadata } from '@/composables/rewriteMetadata'
import { useSelection } from '@/composables/useSelection'
import { vClickNotSelect } from '@/composables/clickNotSelect'
import { useStatus, type Operation } from '@/stores/status'
import { useProviders } from '@/stores/providers'

crumbs(() => [{ title: 'Library' }])

const router = useRouter()
const changes = useChanges()
const jobs = useJobs()
const plan = usePlan()
const action = useAction()
const st = useStatus()

const pageSize = 100
// the filters and page, in the query
const q = useQueryRef('q')
const dupQuery = useQueryRef('duplicates')
const duplicates = computed({ get: () => dupQuery.value === 'true', set: (v: boolean) => (dupQuery.value = v ? 'true' : '') })
const offsetQuery = useQueryRef('offset')
const offset = computed({ get: () => Number(offsetQuery.value || 0), set: (v: number) => (offsetQuery.value = v ? String(v) : '') })

const filters = computed(() => ({
  q: q.value || undefined,
  duplicates: duplicates.value || undefined,
  limit: pageSize,
  offset: offset.value || undefined
}))

const providers = useProviders()
const providerName = providers.name
const statuses = Object.keys(publicationLabels)

// the server sorts and filters the whole library by the columns, and pages it
const table: Table<LibraryManga> = useTable(
  computed(() => data.value?.mangas),
  {
    title: { sort: (m) => m.title },
    chapters: { sort: (m) => m.chapters },
    latest: { sort: (m) => m.latest },
    last_download: { sort: (m) => m.last_download },
    size: { sort: (m) => m.size },
    start_date: { sort: (m) => m.start_date },
    end_date: { sort: (m) => m.end_date },
    status: { sort: (m) => m.status, filter: (m) => m.status ?? 'unknown', label: (s) => publicationLabels[s] ?? s, all: () => statuses },
    sources: { filter: (m) => m.sources?.map((s) => s.provider), label: providerName, all: () => data.value?.providers, provider: true },
    // the server's watched=true/false: one of the two hidden
    watched: { filter: (m) => (m.watched ? 'watched' : 'not watched'), all: () => ['watched', 'not watched'] },
    // the server's added=true/false, the same way
    added: { filter: (m) => (m.state === 'added' ? 'added' : 'with chapters'), all: () => ['added', 'with chapters'] }
  },
  '',
  true,
  'title'
)
type LibrarySort = NonNullable<operations['listLibraryMangas']['parameters']['query']>['sort']
const params = computed(() => {
  const { sort, hide } = table.server.value
  const watched = hide.watched?.length === 1 ? hide.watched[0] === 'not watched' : undefined
  const added = hide.added?.length === 1 ? hide.added[0] === 'with chapters' : undefined
  return { ...filters.value, watched, added, sort: sort as LibrarySort, hide_status: hide.status, hide_provider: hide.sources }
})
watch(() => JSON.stringify(table.server.value), () => (offset.value = 0))

const { data, loading, error } = useLoad(
  () => ok(client.GET('/v1/library/mangas', { params: { query: params.value } })),
  [params, () => changes.version, () => jobs.finished]
)

// a new filter starts at the first page
watch([q, duplicates], () => (offset.value = 0))

function scan() {
  scanLibrary(action)
}

// the toolbar: a group per permission (its colour), folding into one menu when narrow
const canFolderNames = computed(() => st.allows('POST /v1/library/rename') && st.allows('PUT /v1/config/{key}'))
const folderNames = ref(false)
const bar = computed(() =>
  (
    [
      { key: 'duplicates', label: 'Duplicates', kind: 'page', to: { name: 'duplicates' }, op: 'GET /v1/library/duplicates' },
      { key: 'trash', label: 'Trash', kind: 'page', to: { name: 'trash' }, op: 'GET /v1/library/trash' },
      { key: 'upgrade', label: 'Upgrade', kind: 'page', to: { name: 'upgrade' }, op: 'GET /v1/library/upgrade' },
      { key: 'ops', label: 'Operations', kind: 'page', to: { name: 'ops' }, op: 'GET /v1/ops' },
      { key: 'scan', label: 'Scan', kind: 'change', run: scan, disabled: action.busy.value, op: 'POST /v1/library/scan' },
      { key: 'mark', label: 'Write markers', kind: 'change', opens: true, op: 'POST /v1/library/mark', run: () => planAll('Write the missing markers, update the stale ones', 'Write', '/library/mark') },
      { key: 'backups', label: 'Backups', kind: 'change', opens: true, op: 'POST /v1/library/backups', run: () => planAll('Fill the backup links', 'Fill', '/library/backups') },
      // the name template, its preview, the rename (folders and chapters)
      { key: 'folder-names-open', label: 'Rename', kind: 'admin', opens: true, ok: canFolderNames.value, run: () => (folderNames.value = true) },
      { key: 'migrate', label: 'Provider renamed', kind: 'admin', opens: true, op: 'POST /v1/library/migrate', run: () => planAll('Provider renamed: move the data of the old ids', 'Move the data', '/library/migrate') }
    ] as (BarItem & { op?: Operation; ok?: boolean })[]
  ).filter((it) => (it.op ? st.allows(it.op) : it.ok))
)

// the columns, as the user set them
const columns = useColumns('library', [
  { id: 'cover', label: 'Cover', class: 'col-cover' },
  { id: 'title', label: 'Title', fixed: true },
  { id: 'chapters', label: 'Chapters', class: 'text-end col-fit' },
  { id: 'latest', label: 'Latest', class: 'text-end col-fit', optional: true },
  { id: 'last_download', label: 'Downloaded', class: 'col-fit', optional: true },
  { id: 'size', label: 'Size', class: 'text-end col-fit', optional: true },
  { id: 'status', label: 'Status', class: 'd-none d-md-table-cell col-fit' },
  { id: 'start_date', label: 'Start', class: 'col-fit', optional: true },
  { id: 'end_date', label: 'End', class: 'col-fit', optional: true },
  { id: 'sources', label: 'Providers', class: 'd-none d-lg-table-cell col-fit' },
  { id: 'ids', label: 'Metadata', class: 'd-none d-lg-table-cell' },
  // the server's own paths: only for who has them (manage)
  { id: 'path', label: 'Path', class: 'small text-secondary text-break', optional: true, perm: 'GET /v1/library/duplicates' }
])
const head = ref<HTMLElement>()
usePinned(head, '--bar-h')

// the ticked mangas: what can be done to several at once
const canSelect = computed(() => st.allows('POST /v1/library/rewrite-metadata'))
const sel = useSelection(table.rows, (m) => m.id)
const selected = sel.selected

function planAll(title: string, verb: string, path: string, body: object = {}) {
  plan.open({ title, verb, run: change('POST', path, body) })
}
</script>

<template>
  <div ref="head" class="pinned-bar d-flex flex-wrap gap-2 align-items-center pb-3">
    <FilterBox
      v-model="q"
      fields="title, folder, provider"
      :table="table"
      :cols="[{ col: 'status', title: 'Status' }, { col: 'sources', title: 'Providers' }, { col: 'watched', title: 'Watched' }, { col: 'added', title: 'Added' }]"
      :active="duplicates ? 1 : 0"
      class="narrowing"
      data-test="library-filter"
      @clear="duplicates = false"
    >
      <h6 class="dropdown-header px-0">Duplicates</h6>
      <TickList :options="[{ value: 'only', label: 'only the duplicates' }]" :off="duplicates ? [] : ['only']" :all-none="false" @set="(off) => (duplicates = !off.includes('only'))" />
    </FilterBox>
    <!-- the count stays, the ticked mangas' actions after it (the header checkbox clears them); nowrap: the list doesn't move -->
    <span class="d-flex flex-nowrap align-items-center gap-2 small text-secondary text-nowrap" data-test="library-count">
      <template v-if="data">{{ data.total }} manga</template>
      <template v-if="selected.size">
        · {{ selected.size }} selected
        <button class="opens btn btn-sm btn-outline-primary py-0" data-test="rewrite-selected" title="ComicInfo.xml, series.json, cover and marker from each one's primary metadata link" @click="plan.open(rewriteMetadata([...selected] as number[]))">
          Rewrite metadata
        </button>
      </template>
    </span>
    <!-- the actions on the right, folding into one menu as the page narrows -->
    <FoldBar :items="bar" class="fold-min" data-test="library-bar" />
  </div>
  <!-- outside the pinned bar: a sticky area keeps what's in it under the pinned tabs -->
  <FolderNamesDialog :open="folderNames" @close="folderNames = false" />

  <LoadState :loading="loading && !data" :error="error" :empty="data && !data.mangas.length" empty-text="No mangas match." />

  <table v-if="data?.mangas.length || table.filtering.value" class="table table-sm table-hover" data-test="library-table">
    <thead class="pinned-head">
      <tr>
        <th v-if="canSelect" class="col-select">
          <SelectAllCheckbox :sel="sel" />
        </th>
        <SortTh v-for="c in columns.shown.value" :key="c.id" :t="table" :col="c.id" :columns="columns" :class="c.class">
          {{ c.id === 'cover' ? '' : c.label }}
        </SortTh>
        <!-- its own column: there whichever columns the screen's width hides -->
        <th class="col-fit text-end"><ColumnsMenu :cols="columns" /></th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="m in table.rows.value" :key="m.id" v-click-not-select class="clickable" :class="{ 'table-active': selected.has(m.id) }" @click="router.push({ name: 'library-manga', params: { id: m.id } })">
        <td v-if="canSelect" @click.stop><input class="form-check-input" type="checkbox" data-test="select-manga" :checked="sel.has(m)" @change="sel.toggle(m)" /></td>
        <template v-for="c in columns.shown.value" :key="c.id">
          <td v-if="c.id === 'cover'"><CoverImg size="thumb" :src="coverURL(m.id)" /></td>
          <td v-else-if="c.id === 'title'" class="text-break">
            <RouterLink :to="{ name: 'library-manga', params: { id: m.id } }" class="text-decoration-none" @click.stop>{{ m.title }}</RouterLink>
            <WatchBadge v-if="m.watched" class="ms-1" />
            <span v-if="m.state === 'added'" class="badge text-bg-info ms-1" title="Added before downloading: its folder is made by its first download" data-test="added-badge">added</span>
            <div v-if="m.dir && m.dir !== m.title" class="small text-secondary">{{ m.dir }}</div>
          </td>
          <td v-else-if="c.id === 'chapters'" class="text-end">{{ m.chapters }}</td>
          <td v-else-if="c.id === 'latest'" class="text-end">{{ m.latest }}</td>
          <td v-else-if="c.id === 'last_download'" class="text-nowrap small">{{ date(m.last_download) }}</td>
          <td v-else-if="c.id === 'size'" class="text-end text-nowrap small"><SizeWithVersions :size="m.size" :all="m.size_with_versions" /></td>
          <td v-else-if="c.id === 'start_date' || c.id === 'end_date'" class="text-nowrap small">{{ m[c.id] }}</td>
          <td v-else-if="c.id === 'path'" :class="c.class" :title="m.path">{{ m.library_path ?? m.path }}</td>
          <td v-else-if="c.id === 'status'" :class="c.class"><PublicationBadge :status="m.status" /></td>
          <!-- menus: their clicks don't open the manga -->
          <td v-else-if="c.id === 'sources'" :class="c.class" @click.stop>
            <SourceBadge v-for="s in m.sources" :key="s.provider + s.manga_id" class="me-1" :source="s" :star="s.current && m.sources.length > 1" :manga="m.id" />
          </td>
          <td v-else-if="c.id === 'ids'" :class="c.class" @click.stop><MetaIDs :ids="m.metadata_ids" :library="m.id" :title="m.title" :folder="m.dir" unbound compact /></td>
        </template>
        <td />
      </tr>
    </tbody>
  </table>

  <PagerNav v-if="data" v-model="offset" :total="data.total" :size="pageSize" />
</template>

<style scoped>
/* the filter box narrows before the bar wraps: a selection's count and actions don't move the list */
.narrowing {
  flex: 1 1 10rem;
  max-width: 22rem;
}
/* room for the Tools menu at least: below that the bar wraps rather than overlap */
.fold-min {
  min-width: 5rem;
}
</style>
